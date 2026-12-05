package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"

	"github.com/gin-gonic/gin"
)

func TestRuleProviderPublicDownload(t *testing.T) {
	old := database.DB
	database.DB = testutil.OpenMemoryDB(t, t.Name())
	t.Cleanup(func() { database.DB = old })
	if err := database.DB.AutoMigrate(&models.RuleProvider{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []models.RuleProvider{
		{Name: "rules.yaml", Source: "manual", Content: "payload:\n  - example.com\n", ContentAvailable: true},
		{Name: "empty.txt", Source: "manual", ContentAvailable: true},
		{Name: "pending.yaml", Source: "remote"},
	} {
		if err := database.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	router.GET("/ruleset/:name", RuleProviderDownload)
	router.HEAD("/ruleset/:name", RuleProviderDownload)
	get := func(method, path string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequestWithContext(context.Background(), method, path, nil))
		return r
	}
	response := get(http.MethodGet, "/ruleset/rules.yaml")
	if response.Code != 200 || response.Body.String() != "payload:\n  - example.com\n" {
		t.Fatalf("公开下载错误: %d %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Content-Type") != "text/plain; charset=utf-8" || response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("规则内容必须以不可嗅探的纯文本返回")
	}
	head := get(http.MethodHead, "/ruleset/rules.yaml")
	if head.Code != 200 || head.Body.Len() != 0 {
		t.Fatal("HEAD不应返回正文")
	}
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/ruleset/rules.yaml", nil)
	request.Header.Set("If-Modified-Since", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
	notModified := httptest.NewRecorder()
	router.ServeHTTP(notModified, request)
	if notModified.Code != 304 {
		t.Fatalf("条件下载应返回304，实际%d", notModified.Code)
	}
	for path, want := range map[string]int{"/ruleset/empty.txt": 200, "/ruleset/pending.yaml": 503, "/ruleset/missing.yaml": 404} {
		if got := get(http.MethodGet, path).Code; got != want {
			t.Fatalf("%s状态%d，期望%d", path, got, want)
		}
	}
}

func TestRuleProviderProxyConfigurationAPI(t *testing.T) {
	old := database.DB
	database.DB = testutil.OpenMemoryDB(t, t.Name())
	t.Cleanup(func() { database.DB = old })
	if err := database.DB.AutoMigrate(&models.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	if err := models.InitSettingCache(); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/proxy", RuleProviderProxyGet)
	router.PUT("/proxy", RuleProviderProxyPut)
	type proxyResponse struct {
		Code int
		Data struct {
			Server  string
			Presets []string
		}
	}
	request := func(method, body string) proxyResponse {
		req := httptest.NewRequestWithContext(context.Background(), method, "/proxy", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		var result proxyResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	if r := request("GET", ""); r.Code != 200 || r.Data.Server != "" || len(r.Data.Presets) != 8 {
		t.Fatalf("默认配置错误: %+v", r)
	}
	if r := request("PUT", `{"server":"auto"}`); r.Code != 200 || r.Data.Server != "auto" {
		t.Fatalf("保存自动代理失败: %+v", r)
	}
	if r := request("GET", ""); r.Data.Server != "auto" {
		t.Fatalf("代理配置没有保存: %+v", r)
	}
	for _, body := range []string{`{}`, `{"server":"https://custom.example/"}`} {
		if r := request("PUT", body); r.Code == 200 {
			t.Fatalf("不应保存非法配置: %s", body)
		}
	}
	if r := request("PUT", `{"server":""}`); r.Code != 200 || r.Data.Server != "" {
		t.Fatalf("不能关闭代理: %+v", r)
	}
}
