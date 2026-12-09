package backup

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

type S3Client struct {
	config S3Config
	base   *url.URL
	http   *http.Client
}

func NewS3Client(cfg S3Config) (*S3Client, error) {
	cfg, err := normalizeS3Config(cfg, true)
	if err != nil {
		return nil, err
	}
	base, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	if cfg.PathStyle {
		base.Path = strings.TrimRight(base.Path, "/") + "/" + cfg.Bucket
	} else {
		base.Host = cfg.Bucket + "." + base.Host
	}
	timeout := time.Duration(cfg.TimeoutSeconds) * time.Second
	return &S3Client{
		config: cfg, base: base,
		http: &http.Client{
			Timeout: timeout,
			Transport: &http.Transport{
				DialContext:           safeDialContext(cfg.AllowPrivateNetwork),
				ForceAttemptHTTP2:     true,
				IdleConnTimeout:       30 * time.Second,
				TLSHandshakeTimeout:   10 * time.Second,
				ResponseHeaderTimeout: timeout,
			},
			// SigV4 signs a specific authority; credentials must never follow a redirect.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Test overwrites the same test object to verify PutObject permissions without accumulating test files.
func (c *S3Client) Test(ctx context.Context) error {
	const content = "SublinkPro S3 connection test\n"
	resp, err := c.request(ctx, http.MethodPut, "connection-test.txt", nil, strings.NewReader(content), int64(len(content)), s3Hash([]byte(content)), "text/plain; charset=utf-8")
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	return nil
}

func (c *S3Client) List(ctx context.Context) ([]RemoteFile, error) {
	return c.list(ctx, false)
}

func (c *S3Client) list(ctx context.Context, retention bool) ([]RemoteFile, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(c.config.TimeoutSeconds)*time.Second)
	defer cancel()
	files := []RemoteFile{}
	prefix := c.config.Prefix + "/"
	token := ""
	for {
		page, err := c.listPage(ctx, token)
		if err != nil {
			return nil, err
		}
		for _, object := range page.Contents {
			name, ok := strings.CutPrefix(object.Key, prefix)
			if ok && validateS3Filename(name) == nil && (!retention || isGeneratedBackupName(name)) {
				files = append(files, RemoteFile{Name: name, Size: object.Size, ModifiedAt: object.Modified, PublicURL: c.publicURL(name)})
			}
		}
		// The UI only exposes the latest 200; retention must examine all pages.
		if !retention {
			sortBackupFiles(files)
			if len(files) > 200 {
				files = files[:200]
			}
		}
		if !page.Truncated {
			return files, nil
		}
		if page.NextToken == "" || page.NextToken == token {
			return nil, errors.New("S3 文件列表分页标记无效")
		}
		token = page.NextToken
	}
}

type s3ListPage struct {
	XMLName   xml.Name `xml:"ListBucketResult"`
	Truncated bool     `xml:"IsTruncated"`
	NextToken string   `xml:"NextContinuationToken"`
	Contents  []struct {
		Key      string    `xml:"Key"`
		Size     int64     `xml:"Size"`
		Modified time.Time `xml:"LastModified"`
	} `xml:"Contents"`
}

func (c *S3Client) listPage(ctx context.Context, token string) (s3ListPage, error) {
	query := url.Values{
		"list-type": {"2"}, "prefix": {c.config.Prefix + "/"},
		"delimiter": {"/"}, "max-keys": {"1000"},
	}
	if token != "" {
		query.Set("continuation-token", token)
	}
	resp, err := c.request(ctx, http.MethodGet, "", query, nil, 0, s3Hash(nil), "")
	if err != nil {
		return s3ListPage{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	// ListObjectsV2 returns up to 1000 objects. Limit a single response.
	const maxListResponse = 4 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxListResponse+1))
	if err != nil {
		return s3ListPage{}, err
	}
	if len(body) > maxListResponse {
		return s3ListPage{}, errors.New("S3 文件列表响应过大")
	}
	var page s3ListPage
	if err := xml.Unmarshal(body, &page); err != nil {
		return s3ListPage{}, errors.New("解析 S3 文件列表失败")
	}
	return page, nil
}

func (c *S3Client) Upload(ctx context.Context, archive Archive) (RemoteFile, error) {
	if err := validateS3Filename(archive.Name); err != nil {
		return RemoteFile{}, err
	}
	if archive.Size <= 0 || archive.Size > MaxBackupArchiveBytes {
		return RemoteFile{}, fmt.Errorf("备份大小必须在 1 字节到 %d 字节之间", MaxBackupArchiveBytes)
	}
	file, err := os.Open(archive.Path)
	if err != nil {
		return RemoteFile{}, fmt.Errorf("打开备份文件失败: %w", err)
	}
	defer func() { _ = file.Close() }()
	// SigV4 requires a SHA-256 digest of the exact payload. Read from disk instead of keeping the ZIP in memory.
	hash := sha256.New()
	size, err := io.Copy(hash, s3ContextReader{ctx, io.LimitReader(file, MaxBackupArchiveBytes+1)})
	if err != nil {
		return RemoteFile{}, err
	}
	if size != archive.Size {
		return RemoteFile{}, errors.New("备份文件大小已变更")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return RemoteFile{}, err
	}
	resp, err := c.request(ctx, http.MethodPut, archive.Name, nil, file, size, hex.EncodeToString(hash.Sum(nil)), "application/zip")
	if err != nil {
		return RemoteFile{}, err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	result := RemoteFile{Name: archive.Name, Size: size, ModifiedAt: archive.Modified, PublicURL: c.publicURL(archive.Name)}
	if c.config.RetentionCount > 0 {
		files, err := c.list(ctx, true)
		if err == nil {
			err = rotateRemoteBackups(ctx, files, c.config.RetentionCount, result.Name, c.deleteBackup)
		}
		if err != nil {
			return result, fmt.Errorf("备份已上传，但清理旧备份失败: %w", err)
		}
	}
	return result, nil
}

func (c *S3Client) deleteBackup(ctx context.Context, name string) error {
	if !isGeneratedBackupName(name) {
		return errors.New("仅允许清理系统生成的备份文件")
	}
	resp, err := c.request(ctx, http.MethodDelete, name, nil, nil, 0, s3Hash(nil), "")
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.Body.Close()
}

// Public links do not grant access: the object's existing permissions determine whether they are usable.
func (c *S3Client) publicURL(name string) string {
	if c.config.PublicBaseURL == "" {
		return ""
	}
	u, _ := url.Parse(c.config.PublicBaseURL) // Validated when the client is created.
	u.RawPath = strings.TrimRight(u.EscapedPath(), "/") + "/" + s3EscapedPath(c.config.Prefix+"/"+name)
	u.Path = strings.TrimRight(u.Path, "/") + "/" + c.config.Prefix + "/" + name
	return u.String()
}

func (c *S3Client) Download(ctx context.Context, name string, dst io.Writer) (int64, error) {
	if err := validateS3Filename(name); err != nil {
		return 0, err
	}
	resp, err := c.request(ctx, http.MethodGet, name, nil, nil, 0, s3Hash(nil), "")
	if err != nil {
		return 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > MaxBackupArchiveBytes {
		return 0, fmt.Errorf("远程备份超过 %d 字节限制", MaxBackupArchiveBytes)
	}
	written, err := io.Copy(dst, io.LimitReader(resp.Body, MaxBackupArchiveBytes+1))
	if err != nil {
		return written, err
	}
	if written > MaxBackupArchiveBytes {
		return written, fmt.Errorf("远程备份超过 %d 字节限制", MaxBackupArchiveBytes)
	}
	return written, nil
}

func validateS3Filename(name string) error {
	if err := validateBackupFilename(name); err != nil || strings.ContainsAny(name, "\"") || strings.IndexFunc(name, func(r rune) bool { return r < ' ' || r == 127 }) >= 0 {
		return errors.New("S3 备份文件名无效")
	}
	return nil
}

func (c *S3Client) request(ctx context.Context, method, filename string, query url.Values, body io.Reader, size int64, payloadHash, contentType string) (*http.Response, error) {
	target := *c.base
	if filename != "" {
		target.Path = strings.TrimRight(target.Path, "/") + "/" + c.config.Prefix + "/" + filename
	}
	if target.Path == "" {
		target.Path = "/"
	}
	// SigV4 uses percent-encoded path and query (spaces are %20, never '+').
	target.RawPath = s3EscapedPath(target.Path)
	target.RawQuery = strings.ReplaceAll(query.Encode(), "+", "%20")
	req, err := http.NewRequestWithContext(ctx, method, target.String(), body)
	if err != nil {
		return nil, errors.New("创建 S3 请求失败")
	}
	req.ContentLength = size
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	c.sign(req, payloadHash, time.Now().UTC())
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("S3 请求失败: %w", err)
	}
	if resp.StatusCode != http.StatusOK && ((method != http.MethodPut && method != http.MethodDelete) || resp.StatusCode < 200 || resp.StatusCode >= 300) {
		_ = resp.Body.Close()
		// Never echo a remote error body: it could contain request credentials or backup content.
		return nil, fmt.Errorf("S3 请求失败 (HTTP %d)", resp.StatusCode)
	}
	return resp, nil
}

// s3EscapedPath implements the AWS SigV4 URI encoding rules, preserving slash separators.
func s3EscapedPath(value string) string {
	const hexDigits = "0123456789ABCDEF"
	var result strings.Builder
	for i := 0; i < len(value); i++ {
		char := value[i]
		if char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || strings.ContainsRune("-_.~/", rune(char)) {
			result.WriteByte(char)
		} else {
			result.WriteByte('%')
			result.WriteByte(hexDigits[char>>4])
			result.WriteByte(hexDigits[char&15])
		}
	}
	return result.String()
}

func (c *S3Client) sign(req *http.Request, payloadHash string, now time.Time) {
	date := now.Format("20060102")
	amzDate := now.Format("20060102T150405Z")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadHash)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	headers := "host:" + req.URL.Host + "\nx-amz-content-sha256:" + payloadHash + "\nx-amz-date:" + amzDate + "\n"
	if contentType := req.Header.Get("Content-Type"); contentType != "" {
		headers = "content-type:" + contentType + "\n" + headers
		signedHeaders = "content-type;" + signedHeaders
	}
	canonical := req.Method + "\n" + req.URL.EscapedPath() + "\n" + req.URL.RawQuery + "\n" + headers + "\n" + signedHeaders + "\n" + payloadHash
	scope := date + "/" + c.config.Region + "/s3/aws4_request"
	stringToSign := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + s3Hash([]byte(canonical))
	key := s3HMAC([]byte("AWS4"+c.config.SecretAccessKey), date)
	key = s3HMAC(s3HMAC(s3HMAC(key, c.config.Region), "s3"), "aws4_request")
	signature := hex.EncodeToString(s3HMAC(key, stringToSign))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.config.AccessKeyID+"/"+scope+", SignedHeaders="+signedHeaders+", Signature="+signature)
}

func s3Hash(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func s3HMAC(key []byte, value string) []byte {
	digest := hmac.New(sha256.New, key)
	_, _ = digest.Write([]byte(value))
	return digest.Sum(nil)
}

type s3ContextReader struct {
	ctx context.Context
	io.Reader
}

func (r s3ContextReader) Read(buffer []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(buffer)
}

var s3BackupMu sync.Mutex

func CreateAndUploadS3(ctx context.Context, cfg S3Config) (RemoteFile, error) {
	if !s3BackupMu.TryLock() {
		return RemoteFile{}, errors.New("S3 备份正在运行")
	}
	defer s3BackupMu.Unlock()
	client, err := NewS3Client(cfg)
	if err != nil {
		return RemoteFile{}, err
	}
	archive, err := createArchiveFile(ctx, true)
	if err != nil {
		return RemoteFile{}, err
	}
	defer func() { _ = os.Remove(archive.Path) }()
	return client.Upload(ctx, archive)
}
