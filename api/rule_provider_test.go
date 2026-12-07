package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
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
		{Name: "untrusted.js", Source: "manual", Content: "<script>window.ruleFileExecuted=true</script>", ContentAvailable: true},
		{Name: "pending.yaml", Source: "remote"},
	} {
		if err := database.DB.Create(&row).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := models.InitRuleProviderCache(); err != nil {
		t.Fatal(err)
	}
	var queries atomic.Int32
	if err := database.DB.Callback().Query().Before("gorm:query").Register("test:count_rule_download_queries", func(_ *gorm.DB) { queries.Add(1) }); err != nil {
		t.Fatal(err)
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
	script := get(http.MethodGet, "/ruleset/untrusted.js")
	if script.Code != 200 || script.Header().Get("Content-Type") != "text/plain; charset=utf-8" || script.Header().Get("X-Content-Type-Options") != "nosniff" || script.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
		t.Fatal("脚本后缀的规则也只能按受限纯文本返回，不能作为同源脚本执行")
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
	if n := queries.Load(); n != 0 {
		t.Fatalf("GET/HEAD/304下载已预加载的规则集不应查询数据库，实际%d次", n)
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

func TestRuleProviderBinaryUploadAndDownload(t *testing.T) {
	old := database.DB
	database.DB = testutil.OpenMemoryDB(t, t.Name())
	t.Cleanup(func() { database.DB = old })
	if err := database.DB.AutoMigrate(&models.RuleProvider{}); err != nil {
		t.Fatal(err)
	}
	if err := models.InitRuleProviderCache(); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.POST("/api/v1/rule-providers/add", RuleProviderSave)
	router.POST("/api/v1/rule-providers/update", RuleProviderSave)
	router.GET("/ruleset/:name", RuleProviderDownload)
	router.HEAD("/ruleset/:name", RuleProviderDownload)
	request := func(path string, metadata models.RuleProvider, content []byte) (int, models.RuleProvider) {
		t.Helper()
		encoded, err := json.Marshal(metadata)
		if err != nil {
			t.Fatal(err)
		}
		var body bytes.Buffer
		contentType := "application/json"
		if content == nil {
			body.Write(encoded)
		} else {
			writer := multipart.NewWriter(&body)
			if err := writer.WriteField("metadata", string(encoded)); err != nil {
				t.Fatal(err)
			}
			file, err := writer.CreateFormFile("file", metadata.Name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write(content); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			contentType = writer.FormDataContentType()
		}
		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, &body)
		req.Header.Set("Content-Type", contentType)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		var response struct {
			Code int
			Data models.RuleProvider
		}
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(recorder.Body.Bytes(), []byte("binary_content")) || response.Data.Content != "" {
			t.Fatal("二进制正文不应进入JSON响应")
		}
		return response.Code, response.Data
	}
	original := []byte{0x4d, 0x52, 0x53, 0, 0xff, 0xfe, 0x80, 0x0a}
	metadata := models.RuleProvider{Name: "binary.mrs", Source: "manual", ContentKind: "binary"}
	if code, _ := request("/api/v1/rule-providers/add", metadata, nil); code == 200 {
		t.Fatal("新二进制规则必须上传文件")
	}
	code, row := request("/api/v1/rule-providers/add", metadata, original)
	if code != 200 || row.Size != int64(len(original)) || !row.ContentAvailable {
		t.Fatalf("上传二进制失败: code=%d row=%+v", code, row)
	}
	row.DisplayName = "修改备注，保留原文件"
	if code, _ := request("/api/v1/rule-providers/update", row, nil); code != 200 {
		t.Fatal("只修改元数据应保留原文件")
	}
	get := func(method string, modifiedSince string) *httptest.ResponseRecorder {
		req := httptest.NewRequestWithContext(context.Background(), method, "/ruleset/binary.mrs", nil)
		if modifiedSince != "" {
			req.Header.Set("If-Modified-Since", modifiedSince)
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, req)
		return recorder
	}
	response := get(http.MethodGet, "")
	if response.Code != 200 || !bytes.Equal(response.Body.Bytes(), original) || response.Header().Get("Content-Type") != "application/octet-stream" {
		t.Fatal("二进制下载必须原字节返回")
	}
	if response.Header().Get("Content-Disposition") != `attachment; filename="binary.mrs"` || response.Header().Get("Content-Security-Policy") != "default-src 'none'; sandbox" || response.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("托管二进制必须强制下载且禁止嗅探和网页执行")
	}
	if head := get(http.MethodHead, ""); head.Code != 200 || head.Body.Len() != 0 {
		t.Fatal("二进制HEAD不应返回正文")
	}
	if cached := get(http.MethodGet, response.Header().Get("Last-Modified")); cached.Code != 304 {
		t.Fatal("二进制应支持条件下载")
	}
	for _, invalid := range [][]byte{{}, bytes.Repeat([]byte{0xff}, (4<<20)+1)} {
		if code, _ := request("/api/v1/rule-providers/update", row, invalid); code == 200 {
			t.Fatal("不应允许空文件或超大文件")
		}
		if got := get(http.MethodGet, ""); !bytes.Equal(got.Body.Bytes(), original) {
			t.Fatal("上传失败不得破坏旧文件")
		}
	}
	replacement := bytes.Repeat([]byte{0xff}, 4<<20)
	if code, _ := request("/api/v1/rule-providers/update", row, replacement); code != 200 {
		t.Fatal("应允许4MiB文件替换")
	}
	if got := get(http.MethodGet, ""); !bytes.Equal(got.Body.Bytes(), replacement) {
		t.Fatal("替换文件未原字节保存")
	}
}
