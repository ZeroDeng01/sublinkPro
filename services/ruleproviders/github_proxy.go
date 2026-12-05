package ruleproviders

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"sublink/models"

	"gorm.io/gorm"
)

const proxySettingKey = "rule_provider_github_proxy"
const proxyTestURL = "https://raw.githubusercontent.com/github/gitignore/main/Go.gitignore"

var proxyPresets = []string{
	"https://fastly.jsdelivr.net/",
	"https://testingcf.jsdelivr.net/",
	"https://cdn.jsdelivr.net/",
	"https://ghfast.top/",
	"https://cdn.akaere.online/",
	"https://gh-proxy.com/",
	"https://ghm.078465.xyz/",
	"https://gh.monlor.com/",
}

type ProxyConfig struct {
	Server  string   `json:"server"`
	Presets []string `json:"presets"`
}

func validProxyServer(server string) bool {
	if server == "" || server == "auto" {
		return true
	}
	for _, preset := range proxyPresets {
		if server == preset {
			return true
		}
	}
	return false
}

func GetProxyConfig() (ProxyConfig, error) {
	server, err := models.GetSetting(proxySettingKey)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		server = ""
	} else if err != nil {
		return ProxyConfig{}, err
	}
	if !validProxyServer(server) {
		return ProxyConfig{}, errors.New("已保存的GitHub抓取代理不在内置列表中")
	}
	return ProxyConfig{Server: server, Presets: append([]string(nil), proxyPresets...)}, nil
}

func SetProxyServer(server string) (ProxyConfig, error) {
	server = strings.TrimSpace(server)
	if !validProxyServer(server) {
		return ProxyConfig{}, errors.New("请选择直连、自动或内置GitHub抓取代理")
	}
	if err := models.SetSetting(proxySettingKey, server); err != nil {
		return ProxyConfig{}, err
	}
	return GetProxyConfig()
}

// 只识别 GitHub 仓库文件；blob 页面统一转到 raw，不能把网页当作规则正文。
func githubFile(target string) (raw, cdnPath string, github bool, err error) {
	u, err := parseRemoteURL(target)
	if err != nil {
		return "", "", false, err
	}
	host := strings.ToLower(u.Hostname())
	if host != "raw.githubusercontent.com" && host != "github.com" {
		return target, "", false, nil
	}
	parts := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	if host == "github.com" {
		if len(parts) < 5 || (parts[2] != "raw" && parts[2] != "blob") {
			return "", "", true, errors.New("GitHub规则地址必须指向raw或blob仓库文件")
		}
		parts = append(parts[:2], parts[3:]...)
	}
	if len(parts) >= 4 && parts[2] == "refs" && parts[3] == "heads" {
		parts = append(parts[:2], parts[4:]...)
	}
	if len(parts) < 4 {
		return "", "", true, errors.New("GitHub规则文件地址缺少仓库、分支或文件路径")
	}
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return "", "", true, errors.New("GitHub规则文件路径无效")
		}
	}
	raw = "https://raw.githubusercontent.com/" + strings.Join(parts, "/")
	cdnPath = "gh/" + parts[0] + "/" + parts[1] + "@" + parts[2] + "/" + strings.Join(parts[3:], "/")
	if u.RawQuery != "" {
		raw += "?" + u.RawQuery
		cdnPath += "?" + u.RawQuery
	}
	return raw, cdnPath, true, nil
}

func proxiedURL(server, raw, cdnPath string) string {
	u, _ := url.Parse(server)
	switch u.Hostname() {
	case "fastly.jsdelivr.net", "testingcf.jsdelivr.net", "cdn.jsdelivr.net":
		return server + cdnPath
	default:
		return server + raw
	}
}

func htmlPage(content string) bool {
	head := strings.TrimLeft(content, "\ufeff \t\r\n")
	if len(head) > 512 {
		head = head[:512]
	}
	head = strings.ToLower(head)
	return strings.HasPrefix(head, "<!doctype html") || strings.HasPrefix(head, "<html") || strings.HasPrefix(head, "<head") || strings.HasPrefix(head, "<body")
}

// 只改写本次 GitHub 抓取地址，保留记录中的原始来源，普通远程链接不走加速站。
func fetch(ctx context.Context, client *http.Client, target string) (string, error) {
	raw, cdnPath, github, err := githubFile(target)
	if err != nil {
		return "", err
	}
	if !github {
		return fetchContent(ctx, client, target, false)
	}
	cfg, err := GetProxyConfig()
	if err != nil {
		return "", err
	}
	if cfg.Server == "" {
		return fetchContent(ctx, client, raw, true)
	}
	if cfg.Server != "auto" {
		return fetchContent(ctx, client, proxiedURL(cfg.Server, raw, cdnPath), true)
	}
	return fetchAuto(ctx, client, raw, cdnPath)
}

type ProxyProbe struct {
	Server string `json:"server"`
	OK     bool   `json:"ok"`
	Ms     int64  `json:"ms"`
	Error  string `json:"error,omitempty"`
}

type proxyAttempt struct {
	ProxyProbe
	content string
}

// 自动抓取与检测共用有界并发；自动模式成功后取消其余请求。
func proxyAttempts(ctx context.Context, client *http.Client, raw, cdnPath string) <-chan proxyAttempt {
	jobs := make(chan string, len(proxyPresets))
	// 缓冲覆盖全部结果，让自动模式提前返回后，剩余任务仍能退出而不阻塞。
	results := make(chan proxyAttempt, len(proxyPresets))
	for _, server := range proxyPresets {
		jobs <- server
	}
	close(jobs)
	var workers sync.WaitGroup
	for range 4 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for server := range jobs {
				started := time.Now()
				attemptCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				content, err := fetchContent(attemptCtx, client, proxiedURL(server, raw, cdnPath), true)
				cancel()
				result := proxyAttempt{ProxyProbe: ProxyProbe{Server: server, OK: err == nil, Ms: time.Since(started).Milliseconds()}, content: content}
				if err != nil {
					result.Error = err.Error()
				}
				results <- result
			}
		}()
	}
	go func() { workers.Wait(); close(results) }()
	return results
}

func fetchAuto(ctx context.Context, client *http.Client, raw, cdnPath string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for result := range proxyAttempts(ctx, client, raw, cdnPath) {
		if result.OK {
			return result.content, nil
		}
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "", fmt.Errorf("%d个内置GitHub抓取代理均未取得有效文件", len(proxyPresets))
}

func ProbeProxies(ctx context.Context) []ProxyProbe {
	client := newHTTPClient()
	defer client.CloseIdleConnections()
	return probeProxies(ctx, client)
}

func probeProxies(ctx context.Context, client *http.Client) []ProxyProbe {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	raw, cdnPath, _, _ := githubFile(proxyTestURL)
	results := make([]ProxyProbe, 0, len(proxyPresets))
	for result := range proxyAttempts(ctx, client, raw, cdnPath) {
		results = append(results, result.ProxyProbe)
	}
	sort.Slice(results, func(i, j int) bool {
		if results[i].OK != results[j].OK {
			return results[i].OK
		}
		if results[i].Ms != results[j].Ms {
			return results[i].Ms < results[j].Ms
		}
		return results[i].Server < results[j].Server
	})
	return results
}
