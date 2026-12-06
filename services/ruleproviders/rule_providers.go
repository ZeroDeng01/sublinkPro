package ruleproviders

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"sublink/database"
	"sublink/models"
)

const MaxContentBytes = 4 << 20

// IsGlobalUnicast 仍包含文档和基准测试网段，抓取时需额外排除这些非公网地址。
var blockedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:2::/48"),
	netip.MustParsePrefix("2001:db8::/32"),
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

func validate(row *models.RuleProvider) error {
	row.Name = strings.TrimSpace(row.Name)
	row.DisplayName = strings.TrimSpace(row.DisplayName)
	if !namePattern.MatchString(row.Name) {
		return errors.New("文件名须以字母或数字开头，仅允许字母、数字、点、下划线和减号，最长64字符")
	}
	if len(row.DisplayName) > 128 {
		return errors.New("显示名称过长")
	}
	if row.ContentKind != "text" && row.ContentKind != "binary" {
		return errors.New("内容类型必须是text或binary")
	}
	switch row.Source {
	case "manual":
		row.RemoteURL, row.RefreshMinutes = "", 0
		if row.ContentKind == "binary" {
			if row.BinaryContent != nil && (len(row.BinaryContent) == 0 || len(row.BinaryContent) > MaxContentBytes) {
				return errors.New("二进制文件不能为空且不超过4 MiB")
			}
		} else if len(row.Content) > MaxContentBytes || !utf8.ValidString(row.Content) {
			return errors.New("规则内容必须是UTF-8文本且不超过4 MiB")
		}
	case "remote":
		row.RemoteURL = strings.TrimSpace(row.RemoteURL)
		if _, err := parseRemoteURL(row.RemoteURL); err != nil {
			return err
		}
		if row.RefreshMinutes < 5 {
			return errors.New("远程更新间隔不能小于5分钟")
		}
	default:
		return errors.New("规则来源必须是manual或remote")
	}
	return nil
}

func parseRemoteURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return nil, errors.New("远程地址须为不含账号密码的HTTP或HTTPS链接")
	}
	return u, nil
}

func publicAddresses(ctx context.Context, host string) ([]net.IPAddr, error) {
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, errors.New("远程域名没有可用地址")
	}
	for _, ip := range ips {
		if !ip.IP.IsGlobalUnicast() || ip.IP.IsPrivate() || ip.IP.IsLoopback() || ip.IP.IsLinkLocalUnicast() || ip.IP.IsUnspecified() {
			return nil, errors.New("远程地址不能指向本机、内网或保留地址")
		}
		address, _ := netip.AddrFromSlice(ip.IP)
		for _, prefix := range blockedNetworks {
			if prefix.Contains(address.Unmap()) {
				return nil, errors.New("远程地址不能指向共享或保留地址网段")
			}
		}
	}
	return ips, nil
}

func newHTTPClient() *http.Client {
	transport := &http.Transport{}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := publicAddresses(ctx, host)
		if err != nil {
			return nil, err
		}
		// 连接已验证的IP，不能让HTTP客户端再次解析域名而绕过私网限制。
		return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	}
	return &http.Client{Transport: transport, Timeout: 20 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("远程地址重定向过多")
		}
		_, err := parseRemoteURL(req.URL.String())
		return err
	}}
}

func fetchContent(ctx context.Context, client *http.Client, raw string, rejectHTML bool, kind string) ([]byte, error) {
	if _, err := parseRemoteURL(raw); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "SublinkPro")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("远程服务器返回HTTP %d", resp.StatusCode)
	}
	contentType := strings.ToLower(resp.Header.Get("Content-Type"))
	if rejectHTML && (strings.HasPrefix(contentType, "text/html") || strings.HasPrefix(contentType, "application/xhtml+xml")) {
		return nil, errors.New("GitHub抓取返回了HTML网页，不是规则文件")
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxContentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxContentBytes {
		return nil, errors.New("远程规则不能超过4 MiB")
	}
	if kind != "binary" && !utf8.Valid(b) {
		return nil, errors.New("远程文本规则必须为UTF-8")
	}
	if len(b) == 0 {
		return nil, errors.New("远程规则内容为空")
	}
	if rejectHTML && htmlPage(string(b)) {
		return nil, errors.New("GitHub抓取返回了HTML网页，不是规则文件")
	}
	return b, nil
}

func Save(ctx context.Context, row models.RuleProvider) (models.RuleProvider, error) {
	var old models.RuleProvider
	if row.ID != 0 {
		if err := database.DB.Omit("content", "binary_content").First(&old, row.ID).Error; err != nil {
			return row, err
		}
	}
	if row.ContentKind == "" {
		row.ContentKind = old.ContentKind
		if row.ContentKind == "" {
			row.ContentKind = "text"
		}
	}
	if err := validate(&row); err != nil {
		return row, err
	}
	var count int64
	if err := database.DB.Model(&models.RuleProvider{}).Where("name = ? AND id <> ?", row.Name, row.ID).Count(&count).Error; err != nil {
		return row, err
	}
	if count > 0 {
		return row, errors.New("文件名已被占用")
	}
	writeContent := row.Source == "manual"
	if row.Source == "manual" {
		if row.ContentKind == "binary" && row.BinaryContent == nil {
			if old.ContentKind != "binary" || !old.ContentAvailable {
				return row, errors.New("请上传二进制文件")
			}
			// 只编辑名称等配置时不回写文件，避免把未上传误当成清空正文。
			writeContent = false
		} else {
			setContent(&row, row.BinaryContent)
		}
		row.LastFetchAt, row.LastFetchError = nil, ""
	} else if row.ID != 0 && old.ContentKind != row.ContentKind {
		// 切换格式必须先取到新文件；失败时保留原格式和缓存，不能把旧文件当成新格式发布。
		client := newHTTPClient()
		defer client.CloseIdleConnections()
		content, err := fetch(ctx, client, row.RemoteURL, row.ContentKind)
		if err != nil {
			return row, err
		}
		setContent(&row, content)
		now := time.Now()
		row.LastFetchAt, row.LastFetchError = &now, ""
		writeContent = true
	} else if row.ID == 0 {
		row.Content, row.BinaryContent, row.Size, row.LastFetchAt, row.LastFetchError, row.ContentAvailable = "", nil, 0, nil, "", false
	}
	var err error
	if row.ID == 0 {
		// 时间由服务器生成，避免请求中的旧时间影响公开文件的缓存判断。
		row.CreatedAt, row.UpdatedAt = time.Time{}, time.Time{}
		err = database.DB.Create(&row).Error
	} else {
		columns := []string{"name", "display_name", "source", "remote_url", "refresh_minutes", "content_kind"}
		if row.Source == "manual" || writeContent {
			columns = append(columns, "last_fetch_at", "last_fetch_error")
		}
		// 保存远程配置不回写缓存；手动替换文件或成功切换格式时才写正文。
		if writeContent {
			columns = append(columns, "content", "binary_content", "content_available", "size")
		}
		query := database.DB.Model(&models.RuleProvider{}).Where("id = ? AND content_kind = ?", row.ID, old.ContentKind)
		if old.ContentKind != row.ContentKind {
			query = query.Where("updated_at = ?", old.UpdatedAt)
		}
		result := query.Select(columns).Updates(&row)
		err = result.Error
		if err == nil && result.RowsAffected == 0 {
			err = errors.New("规则集已变更，请重新保存")
		}
	}
	if err != nil {
		return row, err
	}
	if row.Source == "remote" && !writeContent {
		if err := Refresh(ctx, row.ID); err != nil {
			var downloadErr downloadFailure
			if !errors.As(err, &downloadErr) {
				return row, err
			}
		}
	}
	return models.GetRuleProvider(row.ID)
}

// 两种正文互斥，切换类型时同时清理旧正文，避免残留第二份文件。
func setContent(row *models.RuleProvider, content []byte) {
	if row.ContentKind == "binary" {
		row.BinaryContent, row.Content = content, ""
		row.Size = int64(len(content))
	} else {
		if content != nil {
			row.Content = string(content)
		}
		row.BinaryContent = nil
		row.Size = int64(len(row.Content))
	}
	row.ContentAvailable = true
}

func Delete(id int) error {
	result := database.DB.Delete(&models.RuleProvider{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("规则集不存在")
	}
	return nil
}

// 下载失败已写入记录，保存配置仍算成功；数据库失败则必须交给调用者处理。
type downloadFailure struct{ error }

func Refresh(ctx context.Context, id int) error {
	client := newHTTPClient()
	defer client.CloseIdleConnections()
	return refresh(ctx, id, client)
}

func refresh(ctx context.Context, id int, client *http.Client) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	row, err := models.GetRuleProvider(id)
	if err != nil {
		return err
	}
	if row.Source != "remote" {
		return errors.New("手工规则集无需远程更新")
	}
	content, fetchErr := fetch(ctx, client, row.RemoteURL, row.ContentKind)
	// 调用者取消不算一次上游抓取失败，不能推迟下一轮定时更新。
	if err := ctx.Err(); err != nil {
		return err
	}
	updates := map[string]any{"last_fetch_error": ""}
	if fetchErr != nil {
		// Updates会推进UpdatedAt，使普通上游失败也按配置周期重试，而非每分钟重试。
		updates["last_fetch_error"] = fetchErr.Error()
	} else {
		setContent(&row, content)
		updates["content"], updates["binary_content"], updates["size"], updates["last_fetch_at"], updates["content_available"] = row.Content, row.BinaryContent, row.Size, time.Now(), true
	}
	// 抓取期间用户可能编辑或删除记录，旧请求不能覆盖新配置。
	result := database.DB.Model(&models.RuleProvider{}).Where("id = ? AND updated_at = ?", row.ID, row.UpdatedAt).Updates(updates)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("规则集已变更，请重新更新")
	}
	if fetchErr != nil {
		return downloadFailure{fetchErr}
	}
	return nil
}

type RefreshResult struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

type RefreshSummary struct {
	Total     int             `json:"total"`
	Succeeded int             `json:"succeeded"`
	Failed    int             `json:"failed"`
	Results   []RefreshResult `json:"results"`
}

var refreshAllMu sync.Mutex

func RefreshAll(ctx context.Context, dueOnly bool) (RefreshSummary, error) {
	client := newHTTPClient()
	defer client.CloseIdleConnections()
	return refreshAll(ctx, dueOnly, client)
}

func refreshAll(ctx context.Context, dueOnly bool, client *http.Client) (RefreshSummary, error) {
	if !refreshAllMu.TryLock() {
		return RefreshSummary{}, errors.New("远程规则集正在更新，请稍后再试")
	}
	defer refreshAllMu.Unlock()
	rows := []models.RuleProvider{}
	if err := database.DB.Omit("content", "binary_content").Where("source = ?", "remote").Order("id ASC").Find(&rows).Error; err != nil {
		return RefreshSummary{}, err
	}
	now := time.Now()
	selected := []models.RuleProvider{}
	for _, row := range rows {
		// 先换算经过的分钟数，避免超长更新周期乘以 time.Minute 时溢出。
		if !dueOnly || int(now.Sub(row.UpdatedAt)/time.Minute) >= row.RefreshMinutes {
			selected = append(selected, row)
		}
	}
	summary := RefreshSummary{Total: len(selected), Results: make([]RefreshResult, len(selected))}
	// 限制并发，避免一键更新同时向所有上游发起请求。
	jobs := make(chan int)
	var workers sync.WaitGroup
	for range 4 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				row := selected[i]
				err := refresh(ctx, row.ID, client)
				r := RefreshResult{ID: row.ID, Name: row.Name, Success: err == nil}
				if err != nil {
					r.Error = err.Error()
				}
				// 按原索引写入，各任务互不覆盖，返回顺序不受请求完成先后影响。
				summary.Results[i] = r
			}
		}()
	}
enqueue:
	for i := range selected {
		select {
		case <-ctx.Done():
			break enqueue
		case jobs <- i:
		}
	}
	close(jobs)
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return summary, err
	}
	for _, r := range summary.Results {
		if r.Success {
			summary.Succeeded++
		} else {
			summary.Failed++
		}
	}
	return summary, nil
}
