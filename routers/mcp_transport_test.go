package routers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sublink/config"
)

const transportInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`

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
