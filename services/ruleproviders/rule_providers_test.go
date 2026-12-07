package ruleproviders

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"

	"gorm.io/gorm"
)

type testTransport func(*http.Request) (*http.Response, error)

func (f testTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func setupRuleProviders(t *testing.T) {
	t.Helper()
	old := database.DB
	database.DB = testutil.OpenMemoryDB(t, t.Name())
	if err := database.DB.AutoMigrate(&models.RuleProvider{}, &models.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	if err := models.InitSettingCache(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.DB = old })
}

func TestRefreshAllPreservesFailedContentAndSkipsManual(t *testing.T) {
	setupRuleProviders(t)
	rows := []models.RuleProvider{
		{Name: "manual.yaml", Source: "manual", Content: "manual", ContentAvailable: true},
		{Name: "good.yaml", Source: "remote", RemoteURL: "https://rules.example/good", RefreshMinutes: 5},
		{Name: "bad.yaml", Source: "remote", RemoteURL: "https://rules.example/bad", RefreshMinutes: 5, Content: "previous", ContentAvailable: true},
	}
	for i := range rows {
		if err := database.DB.Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/bad" {
			return nil, errors.New("upstream unavailable")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("updated")), Header: http.Header{}}, nil
	})}
	result, err := refreshAll(context.Background(), false, client)
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 2 || result.Succeeded != 1 || result.Failed != 1 || result.Results[0].ID != rows[1].ID || result.Results[1].ID != rows[2].ID {
		t.Fatalf("批量结果错误: %+v", result)
	}
	for i, want := range []string{"manual", "updated", "previous"} {
		row, err := models.GetRuleProvider(rows[i].ID)
		if err != nil {
			t.Fatal(err)
		}
		if row.Content != want {
			t.Fatalf("内容被意外修改: %+v", row)
		}
		if i == 2 && row.LastFetchError == "" {
			t.Fatal("失败原因未保存")
		}
	}
	longInterval := models.RuleProvider{Name: "long-interval.yaml", Source: "remote", RemoteURL: "https://rules.example/good", RefreshMinutes: 2_000_000_000}
	if err := database.DB.Create(&longInterval).Error; err != nil {
		t.Fatal(err)
	}
	// 刚完成的尝试（包括失败）在更新周期内不应再次请求。
	again, err := refreshAll(context.Background(), true, client)
	if err != nil || again.Total != 0 {
		t.Fatalf("周期内发生重复更新: %+v %v", again, err)
	}
}

func TestRefreshDoesNotOverwriteEditedConfiguration(t *testing.T) {
	setupRuleProviders(t)
	row := models.RuleProvider{Name: "rules.yaml", Source: "remote", RemoteURL: "https://rules.example/old", RefreshMinutes: 5, Content: "existing", ContentAvailable: true}
	if err := database.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: testTransport(func(_ *http.Request) (*http.Response, error) {
		err := database.DB.Model(&row).Updates(map[string]any{"remote_url": "https://rules.example/new", "updated_at": time.Now().Add(time.Second)}).Error
		if err != nil {
			t.Fatal(err)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("stale")), Header: http.Header{}}, nil
	})}
	if err := refresh(context.Background(), row.ID, client); err == nil {
		t.Fatal("旧抓取不应覆盖编辑后的记录")
	}
	saved, err := models.GetRuleProvider(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.Content != "existing" || saved.RemoteURL != "https://rules.example/new" {
		t.Fatalf("新配置被覆盖: %+v", saved)
	}
}

func TestSafeDownloadRejectsNonPublicDestinations(t *testing.T) {
	for _, host := range []string{"127.0.0.1", "::1", "10.1.2.3", "169.254.169.254", "100.100.100.200", "0.0.0.1", "192.0.2.1", "198.18.0.1", "198.51.100.1", "203.0.113.1", "2001:2::1", "2001:db8::1"} {
		t.Run(host, func(t *testing.T) {
			if _, err := publicAddresses(context.Background(), host); err == nil {
				t.Fatal("不应允许私网、元数据或保留地址")
			}
		})
	}
	for _, raw := range []string{"file:///etc/passwd", "ftp://example.com/x", "https://user:pass@example.com/x", "http:///missing"} {
		if _, err := parseRemoteURL(raw); err == nil {
			t.Fatalf("不应允许地址 %s", raw)
		}
	}
}

func TestManualSaveAndValidation(t *testing.T) {
	setupRuleProviders(t)
	providedTime := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	row, err := Save(context.Background(), models.RuleProvider{Name: "empty.yaml", Source: "manual", CreatedAt: providedTime, UpdatedAt: providedTime})
	if err != nil {
		t.Fatal(err)
	}
	if row.CreatedAt.Equal(providedTime) || row.UpdatedAt.Equal(providedTime) {
		t.Fatal("新增规则的时间应由服务器生成")
	}
	createdAt := row.CreatedAt
	if err := database.DB.Model(&row).UpdateColumn("updated_at", providedTime).Error; err != nil {
		t.Fatal(err)
	}
	row.CreatedAt, row.UpdatedAt = providedTime, providedTime
	saved, err := Save(context.Background(), row)
	if err != nil {
		t.Fatal(err)
	}
	if !saved.CreatedAt.Equal(createdAt) || saved.UpdatedAt.Equal(providedTime) {
		t.Fatal("更新规则应保留创建时间，并由服务器推进更新时间")
	}
	if !row.ContentAvailable || row.Content != "" {
		t.Fatal("有效空手工文件应可下载")
	}
	remote, err := Save(context.Background(), models.RuleProvider{Name: "blocked.yaml", Source: "remote", RemoteURL: "http://127.0.0.1/private", RefreshMinutes: 5})
	if err != nil || remote.LastFetchError == "" || remote.ContentAvailable {
		t.Fatalf("首次抓取失败应保存配置和错误，不发布无效正文: %+v %v", remote, err)
	}
	if _, err = Save(context.Background(), models.RuleProvider{Name: "empty.yaml", Source: "manual"}); err == nil {
		t.Fatal("不应允许重名")
	}
	if _, err = Save(context.Background(), models.RuleProvider{ID: row.ID + 100, Name: "missing.yaml", Source: "manual"}); err == nil {
		t.Fatal("更新不存在的规则不应创建新记录")
	}
	if _, err = Save(context.Background(), models.RuleProvider{Name: "../rules.yaml", Source: "manual"}); err == nil {
		t.Fatal("不应允许路径穿越名称")
	}
}

func TestSaveRemoteDoesNotOverwriteRefreshedContent(t *testing.T) {
	setupRuleProviders(t)
	row := models.RuleProvider{Name: "concurrent.yaml", Source: "remote", RemoteURL: "https://rules.example/old", RefreshMinutes: 5, LastFetchError: "old failure"}
	if err := database.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}

	fetchedAt := time.Now().Add(-time.Minute).UTC().Truncate(time.Second)
	injected := false
	const callback = "test:refresh_before_rule_config_update"
	err := database.DB.Callback().Update().Before("gorm:update").Register(callback, func(tx *gorm.DB) {
		if injected || tx.Statement.Table != "rule_providers" {
			return
		}
		injected = true
		// 在写入配置前，模拟另一轮抓取已保存新缓存。
		update := tx.Session(&gorm.Session{NewDB: true, SkipHooks: true}).Model(&models.RuleProvider{}).Where("id = ?", row.ID).UpdateColumns(map[string]any{
			"content": "fresh rules", "size": len("fresh rules"), "content_available": true,
			"last_fetch_at": fetchedAt, "last_fetch_error": "", "updated_at": time.Now(),
		})
		if update.Error != nil {
			_ = tx.AddError(update.Error)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.DB.Callback().Update().Remove(callback) })

	row.RemoteURL = "http://127.0.0.1/private"
	saved, err := Save(context.Background(), row)
	if err != nil {
		t.Fatal(err)
	}
	if !injected {
		t.Fatal("未模拟到配置写入前的抓取更新")
	}
	if saved.Content != "fresh rules" || saved.Size != int64(len("fresh rules")) || !saved.ContentAvailable || saved.LastFetchAt == nil || !saved.LastFetchAt.Equal(fetchedAt) {
		t.Fatalf("保存远程配置回滚了并发抓取的新缓存: %+v", saved)
	}
	if saved.RemoteURL != row.RemoteURL || saved.LastFetchError == "" {
		t.Fatalf("新配置和本轮抓取失败状态未保存: %+v", saved)
	}
}

func TestBinaryRemoteRefreshAndFormatChanges(t *testing.T) {
	setupRuleProviders(t)
	original := []byte{0x4d, 0x52, 0x53, 0, 0xff, 0xfe, 0x80}
	row, err := Save(context.Background(), models.RuleProvider{Name: "remote.mrs", Source: "manual", ContentKind: "binary", BinaryContent: original})
	if err != nil {
		t.Fatal(err)
	}
	row.Source, row.RemoteURL, row.RefreshMinutes = "remote", "https://raw.githubusercontent.com/owner/repo/main/rules.mrs", 5
	if err := database.DB.Save(&row).Error; err != nil {
		t.Fatal(err)
	}
	replacement := []byte{0xff, 0x80, 0, 0x41}
	body := replacement
	client := &http.Client{Transport: testTransport(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	for _, server := range []string{"", proxyPresets[1], "auto"} {
		if _, err := SetProxyServer(server); err != nil {
			t.Fatal(err)
		}
		if err := refresh(context.Background(), row.ID, client); err != nil {
			t.Fatalf("二进制抓取失败，代理=%q: %v", server, err)
		}
		saved, err := models.GetRuleProvider(row.ID)
		if err != nil || !bytes.Equal(saved.BinaryContent, replacement) || saved.Content != "" || saved.Size != int64(len(replacement)) {
			t.Fatalf("二进制抓取损坏: %+v %v", saved, err)
		}
	}
	body = []byte("<html>proxy failure</html>")
	if err := refresh(context.Background(), row.ID, client); err == nil {
		t.Fatal("二进制抓取也必须拒绝代理HTML错误页")
	}
	saved, err := models.GetRuleProvider(row.ID)
	if err != nil || !bytes.Equal(saved.BinaryContent, replacement) || saved.LastFetchError == "" {
		t.Fatal("抓取失败应保留二进制缓存及错误")
	}
	// 变更远程格式失败时，原文件与原格式必须一起保留。
	saved.ContentKind, saved.RemoteURL = "text", "http://127.0.0.1/blocked"
	if _, err := Save(context.Background(), saved); err == nil {
		t.Fatal("格式切换抓取失败不应保存新格式")
	}
	unchanged, err := models.GetRuleProvider(row.ID)
	if err != nil || unchanged.ContentKind != "binary" || unchanged.RemoteURL != row.RemoteURL || !bytes.Equal(unchanged.BinaryContent, replacement) {
		t.Fatal("格式切换失败破坏了旧配置或文件")
	}
	unchanged.Source, unchanged.ContentKind, unchanged.Content = "manual", "text", "payload:\n  - example.org\n"
	unchanged.BinaryContent = nil
	text, err := Save(context.Background(), unchanged)
	if err != nil || len(text.BinaryContent) != 0 || text.Content != unchanged.Content {
		t.Fatal("切换文本后应删除二进制正文")
	}
	text.ContentKind, text.BinaryContent = "binary", original
	binary, err := Save(context.Background(), text)
	if err != nil || binary.Content != "" || !bytes.Equal(binary.BinaryContent, original) {
		t.Fatal("切换二进制后应删除文本正文")
	}
}

func TestRemoteContentSizeAndEncoding(t *testing.T) {
	body := []byte{0xff, 0x80, 0}
	client := &http.Client{Transport: testTransport(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	if _, err := fetchContent(context.Background(), client, "https://rules.example/file", false, "text"); err == nil {
		t.Fatal("文本抓取仍须拒绝非UTF8内容")
	}
	for _, size := range []int{0, MaxContentBytes, MaxContentBytes + 1} {
		body = bytes.Repeat([]byte{0xff}, size)
		_, err := fetchContent(context.Background(), client, "https://rules.example/file", false, "binary")
		if (err == nil) != (size == MaxContentBytes) {
			t.Fatalf("二进制大小限制错误: size=%d err=%v", size, err)
		}
	}
}

func TestCanceledRefreshPreservesRetryTime(t *testing.T) {
	setupRuleProviders(t)
	previous := time.Now().Add(-48 * time.Hour)
	for i := 0; i < 12; i++ {
		row := models.RuleProvider{Name: fmt.Sprintf("cancel-%d", i), Source: "remote", RemoteURL: "https://rules.example/file", RefreshMinutes: 1440, UpdatedAt: previous}
		if err := database.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := &http.Client{Transport: testTransport(func(_ *http.Request) (*http.Response, error) { cancel(); return nil, context.Canceled })}
	if _, err := refreshAll(ctx, false, client); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消应返回context.Canceled: %v", err)
	}
	rows, err := models.ListRuleProviders()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if !row.UpdatedAt.Equal(previous) || row.LastFetchError != "" {
			t.Fatalf("取消不应推进刷新周期或写入上游错误: %+v", row)
		}
	}
}

func TestCDNErrorPagePreservesCachedRules(t *testing.T) {
	setupRuleProviders(t)
	for _, kind := range []string{"text", "binary"} {
		row := models.RuleProvider{Name: kind + ".mrs", Source: "remote", ContentKind: kind, RemoteURL: "https://testingcf.jsdelivr.net/gh/owner/repo@main/file", RefreshMinutes: 360, Content: "previous", ContentAvailable: true, BinaryContent: []byte{255, 128}}
		if err := database.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
		client := &http.Client{Transport: testTransport(func(_ *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader("<html>upstream unavailable</html>"))}, nil
		})}
		if err := refresh(context.Background(), row.ID, client); err == nil {
			t.Fatal("CDN错误页不得发布为规则")
		}
		saved, err := models.GetRuleProvider(row.ID)
		if err != nil || saved.Content != row.Content || !bytes.Equal(saved.BinaryContent, row.BinaryContent) || saved.LastFetchError == "" {
			t.Fatalf("错误页破坏了缓存: %+v %v", saved, err)
		}
	}
}
