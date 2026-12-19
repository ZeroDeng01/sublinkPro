package routers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sublink/config"
	"sublink/models"
)

const transportInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`

func TestMCPDiscoversAllAllowedToolsInOneResponse(t *testing.T) {
	router, _, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	var settings struct {
		Modules []struct {
			Name     string `json:"name"`
			Explicit bool   `json:"explicit"`
		} `json:"modules"`
	}
	if err := json.Unmarshal(webMCP(t, router, http.MethodGet, "/settings", webToken, nil, http.StatusOK), &settings); err != nil {
		t.Fatal(err)
	}
	permissions := make(map[string]string)
	for _, module := range settings.Modules {
		if !module.Explicit {
			permissions[module.Name] = "read"
		}
	}
	_, key := createMCPKey(t, router, webToken, permissions)
	auth := map[string]string{"Authorization": "Bearer " + key}
	if res := mcpRequest(t, router, http.MethodPost, "/api/mcp", transportInitialize, auth); res.Code != http.StatusOK {
		t.Fatalf("MCP initialize returned %d: %s", res.Code, res.Body)
	}
	auth["MCP-Protocol-Version"] = "2025-11-25"
	initialized := `{"jsonrpc":"2.0","method":"notifications/initialized"}`
	if res := mcpRequest(t, router, http.MethodPost, "/api/mcp", initialized, auth); res.Code != http.StatusAccepted {
		t.Fatalf("MCP initialized notification returned %d: %s", res.Code, res.Body)
	}

	// GoLand starts discovery with no params and expects a complete catalog.
	list := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	res := mcpRequest(t, router, http.MethodPost, "/api/mcp", list, auth)
	if res.Code != http.StatusOK {
		t.Fatalf("MCP tool discovery returned %d: %s", res.Code, res.Body)
	}
	var payload struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
			NextCursor *string `json:"nextCursor"`
		} `json:"result"`
	}
	if err := json.Unmarshal(res.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Result.Tools) <= 50 || payload.Result.NextCursor != nil {
		t.Fatalf("expected more than 50 tools in one response without a continuation cursor, got %d", len(payload.Result.Tools))
	}
	names := make(map[string]bool, len(payload.Result.Tools))
	for _, item := range payload.Result.Tools {
		names[item.Name] = true
	}
	if !names["nodes_list"] || !names["webhooks_list"] || names["nodes_update"] || names["nodes_export_link"] {
		t.Fatal("discovery did not respect the key's ordinary read-only permissions")
	}
	t.Logf("discovered %d tools in one %d-byte response", len(payload.Result.Tools), res.Body.Len())
}

func TestMCPAuthenticationChallengeAvailableDuringDiscovery(t *testing.T) {
	router, _, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	_, key := createMCPKey(t, router, webToken, map[string]string{"profile": "read"})
	const endpoint = testOrigin + "/api/mcp"
	const source = "198.51.100.7:41400"
	for range 35 {
		response := mcpTransportRequest(t, router, http.MethodPost, endpoint, source, nil)
		if response.Code != http.StatusUnauthorized || !strings.Contains(response.Header().Get("WWW-Authenticate"), "resource_metadata") {
			t.Fatalf("discovery returned HTTP %d, want 401 with a discovery challenge", response.Code)
		}
	}
	response := mcpTransportRequest(t, router, http.MethodPost, endpoint, source, map[string]string{"Authorization": "Bearer " + key})
	if response.Code != http.StatusOK {
		t.Fatalf("authenticated initialization returned HTTP %d, want 200", response.Code)
	}
	// Invalid credentials still consume the authentication quota.
	bad := map[string]string{"Authorization": "Bearer slm_invalid"}
	for range 35 {
		response = mcpTransportRequest(t, router, http.MethodPost, endpoint, source, bad)
		if response.Code == http.StatusTooManyRequests {
			if response.Header().Get("X-Sublink-MCP-Rate-Limit") != "authentication" || response.Header().Get("Retry-After") == "" {
				t.Fatal("authentication limit must provide its source and retry interval")
			}
			return
		}
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("invalid credential returned unexpected HTTP %d", response.Code)
		}
	}
	t.Fatal("invalid credential attempts were never rate-limited")
}

func TestMCPConfigurableRateLimits(t *testing.T) {
	router, _, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	webAuth := map[string]string{"Authorization": "Bearer " + webToken}
	const settingsPath = "/api/v1/mcp/settings"
	initial := mcpRequest(t, router, http.MethodGet, settingsPath, "", webAuth)
	if initial.Code != http.StatusOK || !bytes.Contains(initial.Body.Bytes(), []byte(`"transport":{"perSecond":30,"burst":120}`)) {
		t.Fatal("MCP settings did not include the default request limits")
	}
	epoch, err := models.GetSetting(models.MCPOAuthEpochSetting)
	if err != nil {
		t.Fatal(err)
	}

	_, key := createMCPKey(t, router, webToken, map[string]string{"profile": "read"})
	auth := map[string]string{"Authorization": "Bearer " + key}
	const endpoint = testOrigin + "/api/mcp"
	const source = "198.51.100.7:41400"
	if res := mcpTransportRequest(t, router, http.MethodPost, endpoint, source, auth); res.Code != http.StatusOK {
		t.Fatalf("initial MCP request returned %d", res.Code)
	}
	const updated = `{"enabled":true,"publicOrigin":"` + testOrigin + `","rateLimits":{"transport":{"perSecond":1,"burst":2},"tools":{"perSecond":2,"burst":4}}}`
	if res := mcpRequest(t, router, http.MethodPut, settingsPath, updated, webAuth); res.Code != http.StatusOK {
		t.Fatalf("saving MCP request limits returned %d: %s", res.Code, res.Body)
	}
	if got, err := models.GetSetting(models.MCPOAuthEpochSetting); err != nil || got != epoch {
		t.Fatalf("saving rates changed the OAuth epoch: %v", err)
	}
	invalid := strings.Replace(updated, `"burst":4`, `"burst":241`, 1)
	if res := mcpRequest(t, router, http.MethodPut, settingsPath, invalid, webAuth); res.Code != http.StatusBadRequest || !bytes.Contains(res.Body.Bytes(), []byte("mcp.errors.rateLimits")) {
		t.Fatalf("invalid request limits did not return a validation error: %d %s", res.Code, res.Body)
	}
	enableMCP(t, router, webToken, testOrigin)
	saved := mcpRequest(t, router, http.MethodGet, settingsPath, "", webAuth)
	if !bytes.Contains(saved.Body.Bytes(), []byte(`"rateLimits":{"transport":{"perSecond":1,"burst":2},"tools":{"perSecond":2,"burst":4}}`)) {
		t.Fatalf("invalid or legacy settings update replaced saved limits: %s", saved.Body)
	}
	for range 6 {
		response := mcpTransportRequest(t, router, http.MethodPost, endpoint, source, auth)
		if response.Code == http.StatusTooManyRequests && response.Header().Get("X-Sublink-MCP-Rate-Limit") == "transport" {
			return
		}
		if response.Code != http.StatusOK {
			t.Fatalf("MCP initialize with custom limits returned %d", response.Code)
		}
	}
	t.Fatal("the already active credential did not pick up the newly saved transport limit")
}

func TestMCPLocalHTTP(t *testing.T) {
	router, _, webToken := setupMCP(t)
	if err := router.SetTrustedProxies(config.Get().TrustedProxies); err != nil {
		t.Fatal(err)
	}
	local := httptest.NewServer(router)
	t.Cleanup(local.Close)
	enableMCP(t, router, webToken, local.URL)
	_, key := createMCPKey(t, router, webToken, map[string]string{"profile": "read"})
	session := connectMCPServer(t, local, key)
	mcpToolResponse(t, session, "profile_get", nil, "")

	for _, route := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/.well-known/oauth-protected-resource/api/mcp"},
		{http.MethodGet, "/.well-known/oauth-authorization-server"},
		{http.MethodGet, "/api/mcp/oauth/authorize"},
		{http.MethodPost, "/api/mcp/oauth/token"},
		{http.MethodPost, "/api/mcp/oauth/revoke"},
	} {
		response := mcpTransportRequest(t, router, route.method, local.URL+route.path, "127.0.0.1:41400", nil)
		if response.Code != http.StatusNotFound {
			t.Errorf("local HTTP OAuth %s returned %d", route.path, response.Code)
		}
	}
	challenge := mcpTransportRequest(t, router, http.MethodPost, local.URL+"/api/mcp", "127.0.0.1:41400", nil)
	if challenge.Code != http.StatusUnauthorized || strings.Contains(challenge.Header().Get("WWW-Authenticate"), "resource_metadata") {
		t.Fatalf("local HTTP returned an OAuth challenge: %d %s", challenge.Code, challenge.Header())
	}
	auth := map[string]string{"Authorization": "Bearer " + key}
	for _, test := range []struct {
		name, target, source string
		headers              map[string]string
	}{
		{"outside client", local.URL, "198.51.100.7:41400", nil},
		{"LAN client on loopback entry", local.URL, "192.168.1.8:41400", nil},
		{"different host", "http://outside.example.test", "127.0.0.1:41400", nil},
		{"public client through trusted proxy", local.URL, "127.0.0.1:41400", map[string]string{"X-Forwarded-For": "198.51.100.7"}},
		{"public browser origin", local.URL, "127.0.0.1:41400", map[string]string{"Origin": "https://outside.example.test"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			headers := map[string]string{"Authorization": auth["Authorization"]}
			for key, value := range test.headers {
				headers[key] = value
			}
			response := mcpTransportRequest(t, router, http.MethodPost, test.target+"/api/mcp", test.source, headers)
			if response.Code != http.StatusForbidden {
				t.Fatalf("HTTP %d, want 403: %s", response.Code, response.Body)
			}
		})
	}

	const lan = "http://192.168.1.20:8000"
	enableMCP(t, router, webToken, lan)
	auth["Origin"] = lan
	if response := mcpTransportRequest(t, router, http.MethodPost, lan+"/api/mcp", "192.168.1.8:41400", auth); response.Code != http.StatusOK {
		t.Fatalf("LAN client returned %d: %s", response.Code, response.Body)
	}
}

func TestMCPPublicTransportRequiresHTTPS(t *testing.T) {
	router, _, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	_, key := createMCPKey(t, router, webToken, map[string]string{"profile": "read"})
	for _, test := range []struct {
		name, origin, remote, forwarded string
		status                          int
	}{
		{"direct HTTPS", testOrigin, "198.51.100.7:41400", "", http.StatusOK},
		{"direct public HTTP", "http://mcp.example.test", "198.51.100.7:41400", "", http.StatusForbidden},
		{"public peer declaration", "http://mcp.example.test", "198.51.100.7:41400", "https", http.StatusForbidden},
		{"TLS terminating proxy", "http://mcp.example.test", "127.0.0.1:41400", "https", http.StatusOK},
		{"plaintext at proxy", "http://mcp.example.test", "127.0.0.1:41400", "http", http.StatusForbidden},
		{"ambiguous proxy protocol", "http://mcp.example.test", "127.0.0.1:41400", "http, https", http.StatusForbidden},
	} {
		t.Run(test.name, func(t *testing.T) {
			headers := map[string]string{"Authorization": "Bearer " + key}
			if test.forwarded != "" {
				headers["X-Forwarded-Proto"] = test.forwarded
			}
			response := mcpTransportRequest(t, router, http.MethodPost, test.origin+"/api/mcp", test.remote, headers)
			if response.Code != test.status {
				t.Fatalf("HTTP %d, want %d: %s", response.Code, test.status, response.Body)
			}
		})
	}
	for _, test := range []struct {
		origin, code string
	}{
		{"http://mcp.example.test", "mcp.errors.httpsRequired"},
		{"http://localhost:3000/api/mcp", "mcp.errors.origin"},
	} {
		body := `{"enabled":true,"publicOrigin":"` + test.origin + `"}`
		response := mcpRequest(t, router, http.MethodPut, "/api/v1/mcp/settings", body,
			map[string]string{"Authorization": "Bearer " + webToken})
		if response.Code != http.StatusBadRequest || !bytes.Contains(response.Body.Bytes(), []byte(test.code)) {
			t.Fatalf("incorrect settings error for %s: %d %s", test.origin, response.Code, response.Body)
		}
	}
}

func mcpTransportRequest(t *testing.T, router http.Handler, method, target, remote string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(transportInitialize))
	req.RemoteAddr = remote
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	return response
}
