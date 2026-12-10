package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"
)

func TestS3Signature(t *testing.T) {
	client := &S3Client{config: S3Config{
		Region: "us-east-1", AccessKeyID: "dummy-id", SecretAccessKey: "dummy-secret",
	}}
	// Fixed signature independently calculated from the canonical AWS request.
	target := "https://storage.example.com/bucket/backup/%E5%A4%87%E4%BB%BD.zip?delimiter=%2F&list-type=2&prefix=A%20B%2F"
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, target, nil)
	if err != nil {
		t.Fatal(err)
	}
	client.sign(request, s3Hash(nil), time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	want := "AWS4-HMAC-SHA256 Credential=dummy-id/20261209/us-east-1/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=a56013a31d0cf56cc64522aa3f8c9790dce55e9bb5f6e689ed7ecd2d94a96311"
	if actual := request.Header.Get("Authorization"); actual != want {
		t.Fatalf("signature = %q, want %q", actual, want)
	}
}

func TestS3UploadListDownload(t *testing.T) {
	const name = "sublink-pro-backup-20261209.zip"
	const prefix = "private/备份 A"
	const token = "+/= next"
	var mu sync.Mutex
	var stored []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=dummy-id/") ||
			r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
			t.Error("request missing SigV4 authorization")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.URL.Query().Get("list-type") == "2" {
			if r.URL.Path != "/s3/mybucket" || r.URL.Query().Get("prefix") != prefix+"/" || r.URL.Query().Get("delimiter") != "/" ||
				strings.Contains(r.URL.RawQuery, "+") {
				t.Errorf("unexpected list URL %q", r.URL.String())
			}
			if r.URL.Query().Get("continuation-token") == "" {
				_, _ = io.WriteString(w, "<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>"+token+"</NextContinuationToken><Contents><Key>"+prefix+"/subdir/ignored.zip</Key><Size>1</Size></Contents></ListBucketResult>")
				return
			}
			if r.URL.Query().Get("continuation-token") != token {
				t.Error("continuation token changed")
			}
			_, _ = fmt.Fprintf(w, "<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>%s/%s</Key><Size>7</Size><LastModified>2026-12-09T12:00:00Z</LastModified></Contents><Contents><Key>other/ignored.zip</Key><Size>1</Size></Contents><Contents><Key>%s/ignored.txt</Key><Size>1</Size></Contents></ListBucketResult>", prefix, name, prefix)
			return
		}
		if r.URL.Path == "/s3/mybucket/"+prefix+"/connection-test.txt" {
			body, err := io.ReadAll(r.Body)
			if err != nil || r.Method != http.MethodPut || len(body) == 0 || r.Header.Get("Content-Type") != "text/plain; charset=utf-8" || r.Header.Get("X-Amz-Content-Sha256") != s3Hash(body) {
				t.Error("invalid connection test object")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		if r.URL.Path != "/s3/mybucket/"+prefix+"/"+name || !strings.Contains(r.URL.EscapedPath(), "%E5%A4%87%E4%BB%BD%20A") {
			t.Errorf("unexpected object URL %q", r.URL.String())
			w.WriteHeader(http.StatusNotFound)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			stored = body
			if r.ContentLength != 7 || r.Header.Get("Content-Type") != "application/zip" || r.Header.Get("X-Amz-Content-Sha256") != s3Hash(body) {
				t.Error("incorrect signed upload payload metadata")
			}
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			_, _ = w.Write(stored)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()

	client, err := NewS3Client(S3Config{
		Endpoint: server.URL + "/s3", Bucket: "mybucket", Prefix: prefix,
		PublicBaseURL: "https://cdn.example.org/files/",
		AccessKeyID:   "dummy-id", SecretAccessKey: "dummy-secret",
		PathStyle: true, AllowInsecureHTTP: true, AllowPrivateNetwork: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for range 2 {
		if err := client.Test(ctx); err != nil {
			t.Fatalf("Test: %v", err)
		}
	}
	filename := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(filename, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := Archive{Path: filename, Name: name, Size: 7, Modified: time.Now()}
	wantPublicURL := "https://cdn.example.org/files/private/%E5%A4%87%E4%BB%BD%20A/" + name
	if uploaded, err := client.Upload(ctx, archive); err != nil || uploaded.PublicURL != wantPublicURL {
		t.Fatalf("Upload: %v, %v", uploaded, err)
	}
	files, err := client.List(ctx)
	if err != nil || len(files) != 1 || files[0].Name != archive.Name || files[0].Size != 7 || files[0].ModifiedAt.IsZero() || files[0].PublicURL != wantPublicURL {
		t.Fatalf("List: %v, %v", files, err)
	}
	var downloaded bytes.Buffer
	if n, err := client.Download(ctx, name, &downloaded); err != nil || n != 7 || downloaded.String() != "content" {
		t.Fatalf("Download: %d, %q, %v", n, downloaded.String(), err)
	}
	for _, invalid := range []string{"../outside.zip", "subdir/name.zip", "name.txt", "quote\".zip", "line\nbreak.zip"} {
		if _, err := client.Download(ctx, invalid, io.Discard); err == nil {
			t.Fatalf("accepted invalid filename %q", invalid)
		}
	}
}

func TestS3EndpointAndRedirectSecurity(t *testing.T) {
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("signed request followed redirect")
		w.WriteHeader(http.StatusOK)
	}))
	defer destination.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	cfg := S3Config{Endpoint: redirect.URL, Bucket: "mybucket", AccessKeyID: "dummy-id", SecretAccessKey: "dummy-secret", PathStyle: true}
	if _, err := NewS3Client(cfg); err == nil {
		t.Fatal("accepted HTTP without explicit permission")
	}
	cfg.AllowInsecureHTTP = true
	client, err := NewS3Client(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "私有或保留地址") {
		t.Fatalf("expected private network rejection, got %v", err)
	}
	cfg.AllowPrivateNetwork = true
	client, err = NewS3Client(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Test(context.Background()); err == nil || !strings.Contains(err.Error(), "HTTP 307") {
		t.Fatalf("expected redirect rejection, got %v", err)
	}
	cfg.Endpoint = "https://storage.example.org"
	cfg.PathStyle = false
	client, err = NewS3Client(cfg)
	if err != nil || client.base.Host != "mybucket.storage.example.org" {
		t.Fatalf("virtual-host style endpoint: %v, %v", client, err)
	}
}

func TestS3ProviderPresets(t *testing.T) {
	for _, tc := range []struct {
		name                             string
		cfg                              S3Config
		provider, region, endpoint, host string
	}{
		{"Aliyun default", S3Config{Provider: "aliyun"}, "aliyun", "cn-beijing", "https://s3.oss-cn-beijing.aliyuncs.com", "mybucket.s3.oss-cn-beijing.aliyuncs.com"},
		{"Aliyun region", S3Config{Provider: "aliyun", Region: "cn-shanghai"}, "aliyun", "cn-shanghai", "https://s3.oss-cn-shanghai.aliyuncs.com", "mybucket.s3.oss-cn-shanghai.aliyuncs.com"},
		{"Aliyun explicit endpoint", S3Config{Provider: "aliyun", Region: "cn-hangzhou", Endpoint: "https://s3.oss-cn-hangzhou.aliyuncs.com"}, "aliyun", "cn-hangzhou", "https://s3.oss-cn-hangzhou.aliyuncs.com", "mybucket.s3.oss-cn-hangzhou.aliyuncs.com"},
		{"legacy custom", S3Config{Endpoint: "https://s3.example.org", Region: "eu-central-1"}, "s3", "eu-central-1", "https://s3.example.org", "mybucket.s3.example.org"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.cfg.Bucket, tc.cfg.AccessKeyID, tc.cfg.SecretAccessKey = "mybucket", "test-id", "test-secret"
			client, err := NewS3Client(tc.cfg)
			if err != nil {
				t.Fatal(err)
			}
			if client.config.Provider != tc.provider || client.config.Region != tc.region || client.config.Endpoint != tc.endpoint || client.base.Host != tc.host {
				t.Fatalf("unexpected provider routing: %s %s %s %s", client.config.Provider, client.config.Region, client.config.Endpoint, client.base.Host)
			}
		})
	}
	if _, err := normalizeS3Config(S3Config{Provider: "unknown"}, false); err == nil {
		t.Fatal("unknown storage provider accepted")
	}
	for _, endpoint := range []string{"https://mybucket.oss-cn-beijing.aliyuncs.com", "https://MYBUCKET.storage.example.com"} {
		if _, err := normalizeS3Config(S3Config{Endpoint: endpoint, Bucket: "mybucket"}, false); err == nil || !strings.Contains(err.Error(), "不能包含 Bucket 前缀") {
			t.Fatalf("expected bucket-prefixed Endpoint rejection: %v", err)
		}
	}
	for _, invalid := range []string{"javascript:alert(1)", "https://user:pass@example.org", "https://example.org?secret=test"} {
		if _, err := normalizeS3Config(S3Config{PublicBaseURL: invalid}, false); err == nil {
			t.Errorf("invalid public access prefix accepted: %q", invalid)
		}
	}
}

func TestS3ConfigStoresEncryptedSecretAndSupportsClear(t *testing.T) {
	t.Setenv("SUBLINK_API_ENCRYPTION_KEY", "test-api-encryption-key-0123456789abcd")
	oldDB, oldDialect := database.DB, database.Dialect
	db := testutil.OpenMemoryDB(t, "s3_settings_test")
	if err := db.AutoMigrate(&models.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	database.DB, database.Dialect = db, database.DialectSQLite
	if err := models.InitSettingCache(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		database.DB, database.Dialect = oldDB, oldDialect
		if oldDB != nil {
			_ = models.InitSettingCache()
		}
		testutil.CloseDB(t, db)
	})
	fresh, err := LoadS3Config()
	if err != nil || fresh.Provider != "s3" || fresh.Region != "us-east-1" || fresh.Endpoint != "" {
		t.Fatalf("unexpected default config: %v", err)
	}
	update := S3ConfigUpdate{Provider: "aliyun", Region: "cn-shanghai", Bucket: "mybucket", PublicBaseURL: "https://mybucket.oss-cn-shanghai.aliyuncs.com/", AccessKeyID: "dummy-id", SecretAccessKey: "dummy-not-a-real-key"}
	cfg, err := ResolveS3Config(update)
	if err != nil {
		t.Fatal(err)
	}
	if err := SaveS3Config(cfg); err != nil {
		t.Fatal(err)
	}
	encrypted := settingValue(settingS3SecretEncrypted)
	if encrypted == "" || strings.Contains(encrypted, update.SecretAccessKey) {
		t.Fatal("secret was not encrypted")
	}
	loaded, err := LoadS3Config()
	if err != nil || loaded.SecretAccessKey != update.SecretAccessKey || loaded.Provider != update.Provider || loaded.Endpoint != "https://s3.oss-cn-shanghai.aliyuncs.com" || loaded.PublicBaseURL != "https://mybucket.oss-cn-shanghai.aliyuncs.com" {
		t.Fatalf("load config failed: %v", err)
	}
	t.Run("failed batch save preserves database and cache", func(t *testing.T) {
		readSettings := func() []models.SystemSetting {
			t.Helper()
			var settings []models.SystemSetting
			if err := db.Where("key IN ?", S3PreservedSettingKeys()).Order("key").Find(&settings).Error; err != nil {
				t.Fatal(err)
			}
			return settings
		}
		beforeDB := readSettings()
		beforeCache := models.GetAllSettings()
		// Simulate a storage failure at the Bucket field after earlier fields have been submitted.
		if err := db.Exec(`CREATE TRIGGER fail_s3_bucket BEFORE INSERT ON system_settings
			WHEN NEW.key = 'backup_s3_bucket' AND NEW.value = 'new-bucket'
			BEGIN SELECT RAISE(ABORT, 'fixture bucket write failed'); END`).Error; err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := db.Exec("DROP TRIGGER fail_s3_bucket").Error; err != nil {
				t.Error(err)
			}
		})
		next := loaded
		next.Endpoint = "https://s3.example.com"
		next.Bucket = "new-bucket"
		next.SecretAccessKey = "dummy-new-secret"
		next.RetentionCount = 5
		if err := SaveS3Config(next); err == nil {
			t.Fatal("expected simulated write failure")
		}
		if !reflect.DeepEqual(readSettings(), beforeDB) {
			t.Fatal("failed save changed persisted S3 settings")
		}
		if !reflect.DeepEqual(models.GetAllSettings(), beforeCache) {
			t.Fatal("failed save changed cached S3 settings")
		}
		if got, err := LoadS3Config(); err != nil || got != loaded {
			t.Fatal("failed save did not retain the last complete S3 configuration")
		}
	})
	public := ToPublicS3Config(loaded)
	serialized, err := json.Marshal(public)
	if err != nil || !public.Configured || !public.HasSecretAccessKey || strings.Contains(string(serialized), update.SecretAccessKey) {
		t.Fatal("public config returned wrong credential metadata")
	}
	update.SecretAccessKey = ""
	if cfg, err := ResolveS3Config(update); err != nil || cfg.SecretAccessKey != loaded.SecretAccessKey {
		t.Fatal("empty secret should retain existing credential")
	}
	update.ClearSecretAccessKey = true
	cfg, err = ResolveS3Config(update)
	if err != nil || cfg.SecretAccessKey != "" {
		t.Fatal("clear secret failed")
	}
	if err := SaveS3Config(cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err = LoadS3Config()
	if err != nil || ToPublicS3Config(loaded).Configured || loaded.SecretAccessKey != "" {
		t.Fatal("cleared secret should leave S3 unconfigured")
	}
	update.ScheduleEnabled, update.CronExpr = true, "0 3 * * *"
	if _, err := ResolveS3Config(update); err == nil {
		t.Fatal("allowed schedule without complete credentials")
	}
}

func TestS3RetentionUsesAllPages(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	generated := func(i int) string {
		return backupArchivePrefix + now.Add(time.Duration(i)*time.Second).Format(backupArchiveTimeLayout) + ".zip"
	}
	newest := generated(204)
	name := filepath.Join(t.TempDir(), newest)
	if err := os.WriteFile(name, []byte("archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	var deleted []string
	pages := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			_, _ = io.Copy(io.Discard, r.Body)
		case http.MethodGet:
			pages++
			start, end := 0, 103
			truncated := true
			if r.URL.Query().Get("continuation-token") == "next" {
				start, end, truncated = 103, 205, false
			}
			_, _ = fmt.Fprintf(w, "<ListBucketResult><IsTruncated>%t</IsTruncated><NextContinuationToken>next</NextContinuationToken>", truncated)
			for i := start; i < end; i++ {
				_, _ = fmt.Fprintf(w, "<Contents><Key>backups/%s</Key><Size>7</Size><LastModified>%s</LastModified></Contents>", generated(i), now.Add(time.Duration(i)*time.Second).Format(time.RFC3339))
			}
			_, _ = io.WriteString(w, "<Contents><Key>backups/manual.zip</Key></Contents><Contents><Key>backups/connection-test.txt</Key></Contents><Contents><Key>other/"+generated(0)+"</Key></Contents><Contents><Key>backups/nested/"+generated(0)+"</Key></Contents></ListBucketResult>")
		case http.MethodDelete:
			if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=dummy-id/") {
				t.Error("S3 retention DELETE must be signed")
			}
			deleted = append(deleted, strings.TrimPrefix(r.URL.Path, "/mybucket/backups/"))
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	client, err := NewS3Client(S3Config{Endpoint: server.URL, Region: "us-east-1", Bucket: "mybucket", AccessKeyID: "dummy-id", SecretAccessKey: "dummy-secret",
		Prefix: "backups", PathStyle: true, AllowInsecureHTTP: true, AllowPrivateNetwork: true, RetentionCount: 201})
	if err != nil {
		t.Fatal(err)
	}
	files, err := client.List(ctx)
	if err != nil || len(files) != 200 {
		t.Fatalf("UI list: %d, %v", len(files), err)
	}
	pages = 0
	result, err := client.Upload(ctx, Archive{Path: name, Name: newest, Size: 7, Modified: now})
	if err != nil || result.Name != newest {
		t.Fatalf("Upload: %+v, %v", result, err)
	}
	want := []string{generated(3), generated(2), generated(1), generated(0)}
	if pages != 2 || !reflect.DeepEqual(deleted, want) {
		t.Fatalf("pages=%d, deleted=%v, want %v", pages, deleted, want)
	}
}
