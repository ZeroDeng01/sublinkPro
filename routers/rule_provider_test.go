package routers

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestRuleProviderManagementRequiresAuthentication(t *testing.T) {
	router := gin.New()
	RuleProviders(router)
	for _, request := range []struct{ method, path string }{
		{"GET", "/api/v1/rule-providers/list"},
		{"POST", "/api/v1/rule-providers/refresh-all"},
		{"DELETE", "/api/v1/rule-providers/delete?id=1"},
		{"GET", "/api/v1/rule-providers/proxy"},
		{"PUT", "/api/v1/rule-providers/proxy"},
		{"POST", "/api/v1/rule-providers/proxy/test"},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequestWithContext(context.Background(), request.method, request.path, nil))
		if !strings.Contains(response.Body.String(), "请求未携带token") {
			t.Fatalf("管理接口未拒绝未登录请求: %s %s", request.method, response.Body.String())
		}
	}
}
