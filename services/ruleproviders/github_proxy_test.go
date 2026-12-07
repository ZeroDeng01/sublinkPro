package ruleproviders

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sublink/database"
	"sublink/models"
)

func TestGitHubFileURLs(t *testing.T) {
	for _, source := range []string{
		"https://raw.githubusercontent.com/owner/repo/main/path/rules.yaml",
		"https://raw.githubusercontent.com/owner/repo/refs/heads/main/path/rules.yaml",
		"https://github.com/owner/repo/raw/main/path/rules.yaml",
		"https://github.com/owner/repo/blob/refs/heads/main/path/rules.yaml",
	} {
		raw, cdn, github, err := githubFile(source)
		if err != nil || !github || raw != "https://raw.githubusercontent.com/owner/repo/main/path/rules.yaml" || cdn != "gh/owner/repo@main/path/rules.yaml" {
			t.Fatalf("GitHub地址解析错误: %s => %s %s %v", source, raw, cdn, err)
		}
		if got := proxiedURL(proxyPresets[1], raw, cdn); got != "https://testingcf.jsdelivr.net/gh/owner/repo@main/path/rules.yaml" {
			t.Fatalf("CDN转换错误: %s", got)
		}
		if got := proxiedURL(proxyPresets[3], raw, cdn); got != proxyPresets[3]+raw {
			t.Fatalf("前缀代理转换错误: %s", got)
		}
	}
	for _, source := range []string{"https://github.com.evil.example/owner/repo/raw/main/file", "https://testingcf.jsdelivr.net/gh/owner/repo@main/file"} {
		raw, _, github, err := githubFile(source)
		if err != nil || github || raw != source {
			t.Fatalf("不应改写普通源: %s", source)
		}
	}
	if _, _, _, err := githubFile("https://user:password@github.com/owner/repo/raw/main/file"); err == nil {
		t.Fatal("不应允许带凭据的源")
	}
}

func TestProxySettingMissingAndDatabaseErrors(t *testing.T) {
	setupRuleProviders(t)
	config, err := GetProxyConfig()
	if err != nil || config.Server != "" || len(config.Presets) != 8 {
		t.Fatalf("默认配置错误: %+v %v", config, err)
	}
	for _, server := range []string{"http://127.0.0.1/", "https://cdn.jsdelivr.net.evil.example/", "https://custom.example/"} {
		if _, err := SetProxyServer(server); err == nil {
			t.Fatalf("不应允许自定义站: %s", server)
		}
	}
	if err := database.DB.Migrator().DropTable(&models.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	if _, err := GetProxyConfig(); err == nil {
		t.Fatal("数据库失败不能当作缺失配置")
	}
	if _, err := SetProxyServer("auto"); err == nil {
		t.Fatal("写入失败不能返回成功")
	}
}

func TestFixedProxyPreservesCacheOnHTMLResponse(t *testing.T) {
	setupRuleProviders(t)
	if _, err := SetProxyServer(proxyPresets[1]); err != nil {
		t.Fatal(err)
	}
	row := models.RuleProvider{Name: "github.yaml", Source: "remote", RemoteURL: "https://github.com/owner/repo/blob/main/rules.yaml", Content: "previous", ContentAvailable: true, RefreshMinutes: 5}
	if err := database.DB.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
	var calls int
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.String() != "https://testingcf.jsdelivr.net/gh/owner/repo@main/rules.yaml" {
			t.Errorf("固定代理请求错误: %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"text/html"}}, Body: io.NopCloser(strings.NewReader("proxy error page"))}, nil
	})}
	if err := refresh(context.Background(), row.ID, client); err == nil {
		t.Fatal("200 HTML不应被当成规则文件")
	}
	saved, err := models.GetRuleProvider(row.ID)
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || saved.Content != "previous" || saved.RemoteURL != row.RemoteURL || saved.LastFetchError == "" {
		t.Fatalf("旧缓存或原始来源被破坏: %+v，requests=%d", saved, calls)
	}
}

func TestAutoProxyUsesValidTextWithBoundedConcurrency(t *testing.T) {
	setupRuleProviders(t)
	if _, err := SetProxyServer("auto"); err != nil {
		t.Fatal(err)
	}
	var active, peak, direct atomic.Int32
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Hostname() == "raw.githubusercontent.com" {
			direct.Add(1)
		}
		current := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); current > old; old = peak.Load() {
			if peak.CompareAndSwap(old, current) {
				break
			}
		}
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(time.Millisecond):
		}
		body := "<!doctype html><html>blocked</html>"
		if r.URL.Hostname() == "cdn.jsdelivr.net" {
			body = "payload:\n  - example.com\n"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	body, err := fetch(context.Background(), client, "https://raw.githubusercontent.com/owner/repo/main/rules.yaml", "text")
	if err != nil || string(body) != "payload:\n  - example.com\n" {
		t.Fatalf("自动代理未取到有效正文: %q %v", body, err)
	}
	if direct.Load() != 0 || peak.Load() > 4 {
		t.Fatalf("发生隐式直连或超并发: direct=%d peak=%d", direct.Load(), peak.Load())
	}
}

func TestAutoProxyHonorsCancellationAndDoesNotFallBack(t *testing.T) {
	setupRuleProviders(t)
	if _, err := SetProxyServer("auto"); err != nil {
		t.Fatal(err)
	}
	var direct atomic.Int32
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Hostname() == "raw.githubusercontent.com" {
			direct.Add(1)
		}
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := fetch(ctx, client, "https://raw.githubusercontent.com/owner/repo/main/rules.yaml", "text")
	if err == nil || time.Since(started) > time.Second || direct.Load() != 0 {
		t.Fatalf("取消或直连策略错误: %v direct=%d", err, direct.Load())
	}
}

func TestProxyProbeAndOrdinarySources(t *testing.T) {
	setupRuleProviders(t)
	client := &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		body := "# Go.gitignore\n*.exe\n"
		if r.URL.Hostname() == "fastly.jsdelivr.net" {
			body = "<html>error</html>"
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	results := probeProxies(context.Background(), client)
	if len(results) != 8 || !results[0].OK || results[len(results)-1].OK || results[len(results)-1].Error == "" {
		t.Fatalf("检测结果错误: %+v", results)
	}
	// 普通源不读取Github代理设置，也不改变既有文本下载行为。
	if err := database.DB.Migrator().DropTable(&models.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	if _, err := fetch(context.Background(), client, "https://rules.example/rules.list", "text"); err != nil {
		t.Fatalf("普通源不应被代理设置失败影响: %v", err)
	}
}
