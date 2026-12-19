package routers

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"sublink/api"
	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"

	"github.com/gin-gonic/gin"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const testOrigin = "https://mcp.example.test"

func setupMCP(t *testing.T) (*gin.Engine, models.User, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv("SUBLINK_JWT_SECRET", "test-only-mcp-jwt-secret")
	db := testutil.OpenMemoryDB(t, "mcp")
	previousDB := database.DB
	database.DB = db
	t.Cleanup(func() {
		database.DB = previousDB
		if previousDB != nil {
			_ = models.InitSettingCache()
			_ = models.InitUserCache()
		}
		testutil.CloseDB(t, db)
	})
	if err := db.AutoMigrate(&models.User{}, &models.SystemSetting{}, &models.MCPKey{}, &models.MCPOAuthClient{},
		&models.MCPOAuthGrant{}, &models.MCPConsent{}, &models.MCPOAuthToken{}, &models.Node{},
		&models.Subcription{}, &models.SubcriptionNode{}, &models.SubcriptionGroup{}, &models.SubcriptionAirport{},
		&models.SubcriptionScript{}, &models.SubscriptionShare{}, &models.ShareDevice{}, &models.SubscriptionChainRule{}, &models.SubLogs{}); err != nil {
		t.Fatal(err)
	}
	if err := models.InitSettingCache(); err != nil {
		t.Fatal(err)
	}
	user := models.User{Username: "mcp-admin", Role: "admin", Password: "test-password-hash"}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	if err := models.InitUserCache(); err != nil {
		t.Fatal(err)
	}
	webToken, err := api.GetToken(&user)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	MCP(router, "test")
	Version(router, "test")
	Subcription(router)
	Settings(router)
	return router, user, webToken
}

func mcpRequest(t *testing.T, router http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, testOrigin+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	response := httptest.NewRecorder()
	router.ServeHTTP(response, req)
	return response
}

func webMCP(t *testing.T, router http.Handler, method, path, webToken string, input any, status int) json.RawMessage {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	response := mcpRequest(t, router, method, "/api/v1/mcp"+path, string(body), map[string]string{"Authorization": "Bearer " + webToken})
	if response.Code != status {
		t.Fatalf("%s %s returned %d, want %d: %s", method, path, response.Code, status, response.Body)
	}
	if status != http.StatusOK {
		return nil
	}
	var envelope struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || envelope.Code != 200 {
		t.Fatalf("unexpected response to %s %s: %s", method, path, response.Body)
	}
	return envelope.Data
}

func enableMCP(t *testing.T, router *gin.Engine, webToken, origin string) {
	t.Helper()
	webMCP(t, router, http.MethodPut, "/settings", webToken, map[string]any{"enabled": true, "publicOrigin": origin}, http.StatusOK)
}

func createMCPKey(t *testing.T, router *gin.Engine, webToken string, permissions map[string]string) (string, string) {
	t.Helper()
	raw := webMCP(t, router, http.MethodPost, "/keys", webToken, map[string]any{"name": "test", "permissions": permissions}, http.StatusOK)
	var issued struct {
		Key   models.MCPKey `json:"key"`
		Token string        `json:"token"`
	}
	if err := json.Unmarshal(raw, &issued); err != nil || issued.Token == "" || issued.Key.ID == "" {
		t.Fatalf("invalid issued key: %s", raw)
	}
	return issued.Key.ID, issued.Token
}

type mcpTestTransport struct {
	next  http.RoundTripper
	token string
}

func (a mcpTestTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	copy := request.Clone(request.Context())
	copy.Header.Set("Authorization", "Bearer "+a.token)
	return a.next.RoundTrip(copy)
}

func connectMCP(t *testing.T, router http.Handler, token string) *sdk.ClientSession {
	t.Helper()
	server := httptest.NewTLSServer(router)
	t.Cleanup(server.Close)
	return connectMCPServer(t, server, token)
}

func connectMCPServer(t *testing.T, server *httptest.Server, token string) *sdk.ClientSession {
	t.Helper()
	client := server.Client()
	client.Transport = mcpTestTransport{next: client.Transport, token: token}
	session, err := sdk.NewClient(&sdk.Implementation{Name: "integration", Version: "1"}, nil).
		Connect(t.Context(), &sdk.StreamableClientTransport{Endpoint: server.URL + "/api/mcp", HTTPClient: client}, nil)
	if err != nil {
		t.Fatalf("connect MCP: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func TestMCPKeyAccess(t *testing.T) {
	router, user, webToken := setupMCP(t)
	const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	if res := mcpRequest(t, router, http.MethodPost, "/api/mcp", initialize, nil); res.Code != http.StatusNotFound {
		t.Fatalf("MCP must default to disabled: %d", res.Code)
	}
	enableMCP(t, router, webToken, testOrigin)
	id, key := createMCPKey(t, router, webToken, map[string]string{"nodes": "read", "profile": "read"})
	node := models.Node{Link: "ss://node-private-credential@example.test:1234#Public", Name: "Public", LinkName: "Public", Protocol: "ss", Group: "edge"}
	if err := node.Add(); err != nil {
		t.Fatal(err)
	}

	listed := webMCP(t, router, http.MethodGet, "/keys", webToken, nil, http.StatusOK)
	if bytes.Contains(listed, []byte(key)) || bytes.Contains(listed, []byte("digest")) {
		t.Fatalf("key list leaks credentials: %s", listed)
	}

	for name, test := range map[string]struct {
		headers map[string]string
		status  int
	}{
		"missing":     {nil, http.StatusUnauthorized},
		"web JWT":     {map[string]string{"Authorization": "Bearer " + webToken}, http.StatusUnauthorized},
		"REST key":    {map[string]string{"X-API-Key": "ak_rest_example"}, http.StatusUnauthorized},
		"ambiguous":   {map[string]string{"Authorization": "Bearer " + key, "X-API-Key": key}, http.StatusUnauthorized},
		"origin":      {map[string]string{"Authorization": "Bearer " + key, "Origin": "https://other.example.test"}, http.StatusForbidden},
		"x-api-key":   {map[string]string{"X-API-Key": key}, http.StatusOK},
		"same-origin": {map[string]string{"Authorization": "Bearer " + key, "Origin": testOrigin}, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			res := mcpRequest(t, router, http.MethodPost, "/api/mcp", initialize, test.headers)
			if res.Code != test.status {
				t.Fatalf("HTTP %d, want %d: %s", res.Code, test.status, res.Body)
			}
			if test.status == http.StatusUnauthorized && !strings.Contains(res.Header().Get("WWW-Authenticate"), "resource_metadata") {
				t.Fatal("missing protected resource discovery challenge")
			}
		})
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, testOrigin+"/api/mcp", strings.NewReader(initialize))
	request.Header.Add("Authorization", "Bearer "+key)
	request.Header.Add("Authorization", "Bearer "+key)
	duplicated := httptest.NewRecorder()
	router.ServeHTTP(duplicated, request)
	if duplicated.Code != http.StatusUnauthorized {
		t.Fatalf("duplicate authorization was accepted: %d", duplicated.Code)
	}

	client := connectMCP(t, router, key)
	list, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	if !slices.Equal(names, []string{"nodes_catalog", "nodes_get", "nodes_ids", "nodes_ip_cache_stats", "nodes_list", "nodes_lookup_ip", "nodes_protocol_metadata", "nodes_select_by_ids", "profile_get", "profiles_list", "web_action_open"}) {
		t.Fatalf("incorrect access filtered tool list: %v", names)
	}
	for name, args := range map[string]map[string]any{
		"nodes_list":      {"group": "edge", "pageSize": 1},
		"profile_get":     {},
		"web_action_open": {"action": "access_credentials"},
	} {
		call, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
		if err != nil || call.IsError {
			t.Fatalf("call %s: %+v %v", name, call, err)
		}
		if name == "nodes_list" {
			got, _ := json.Marshal(call.StructuredContent)
			if !bytes.Contains(got, []byte(`"name":"Public"`)) || bytes.Contains(got, []byte("node-private-credential")) {
				t.Fatalf("unexpected node summary: %s", got)
			}
		}
	}
	for name, test := range map[string]struct {
		args map[string]any
		code string
	}{
		"profile_update_nickname": {map[string]any{"nickname": "denied"}, "PERMISSION_DENIED"},
		"dashboard_overview":      {map[string]any{}, "PERMISSION_DENIED"},
		"nodes_list":              {map[string]any{"unexpected": "value"}, "INVALID_ARGUMENT"},
		"nodes_get":               {map[string]any{"id": -1}, "INVALID_ARGUMENT"},
	} {
		call, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: test.args})
		if err != nil || !call.IsError {
			t.Fatalf("call %s: %+v %v", name, call, err)
		}
		got, _ := json.Marshal(call.StructuredContent)
		if !bytes.Contains(got, []byte(test.code)) {
			t.Fatalf("incorrect tool error: %s", got)
		}
	}

	webMCP(t, router, http.MethodDelete, "/keys/"+id, webToken, nil, http.StatusOK)
	headers := map[string]string{"Authorization": "Bearer " + key}
	if response := mcpRequest(t, router, http.MethodPost, "/api/mcp", initialize, headers); response.Code != http.StatusUnauthorized {
		t.Fatalf("revoked key returned %d", response.Code)
	}

	id, key = createMCPKey(t, router, webToken, map[string]string{"profile": "write"})
	writer := connectMCP(t, router, key)
	call, err := writer.CallTool(t.Context(), &sdk.CallToolParams{Name: "profile_update_nickname", Arguments: map[string]any{"nickname": "New name"}})
	if err != nil || call.IsError {
		t.Fatalf("authorized profile write: %+v %v", call, err)
	}
	current, err := models.FindMCPUser(t.Context(), user.ID)
	if err != nil || current.Nickname != "New name" {
		t.Fatalf("profile write failed to persist: %+v %v", current, err)
	}
	headers["Authorization"] = "Bearer " + key
	if err := database.DB.Model(&models.MCPKey{}).Where("id = ?", id).Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	if response := mcpRequest(t, router, http.MethodPost, "/api/mcp", initialize, headers); response.Code != http.StatusUnauthorized {
		t.Fatalf("expired key returned %d", response.Code)
	}

	_, newKey := createMCPKey(t, router, webToken, map[string]string{"profile": "read"})
	headers["Authorization"] = "Bearer " + newKey
	if err := database.DB.Model(&models.User{}).Where("id = ?", user.ID).Update("role", "member").Error; err != nil {
		t.Fatal(err)
	}
	if response := mcpRequest(t, router, http.MethodPost, "/api/mcp", initialize, headers); response.Code != http.StatusUnauthorized {
		t.Fatalf("credential of former administrator returned %d", response.Code)
	}
}

func TestMCPOAuthFlow(t *testing.T) {
	router, user, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	callback := "https://client.example.test/return?client=custom"
	raw := webMCP(t, router, http.MethodPost, "/oauth-clients", webToken, map[string]any{
		"name": "ChatGPT", "redirectUri": callback, "permissions": map[string]string{"profile": "write"},
	}, http.StatusOK)
	var issued struct {
		Client models.MCPOAuthClient `json:"client"`
		Secret string                `json:"secret"`
	}
	if err := json.Unmarshal(raw, &issued); err != nil || issued.Secret == "" || issued.Client.ID == "" {
		t.Fatalf("could not register client: %v", err)
	}
	if res := mcpRequest(t, router, http.MethodGet, "/.well-known/oauth-authorization-server", "", nil); res.Code != http.StatusOK ||
		!bytes.Contains(res.Body.Bytes(), []byte(`"issuer":"`+testOrigin+`"`)) {
		t.Fatalf("invalid authorization discovery: %d %s", res.Code, res.Body)
	}

	verifier := strings.Repeat("a", 48)
	sum := sha256.Sum256([]byte(verifier))
	params := url.Values{
		"client_id": {issued.Client.ID}, "redirect_uri": {callback}, "scope": {"mcp:connect"}, "resource": {testOrigin + "/api/mcp"},
		"response_type": {"code"}, "state": {"client-state"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	authorize := func() *httptest.ResponseRecorder {
		return mcpRequest(t, router, http.MethodGet, "/api/mcp/oauth/authorize?"+params.Encode(), "", nil)
	}
	params.Set("redirect_uri", "https://elsewhere.example.test")
	if res := authorize(); res.Code != http.StatusBadRequest || res.Header().Get("Location") != "" {
		t.Fatalf("incorrect redirect accepted: %d %s", res.Code, res.Header().Get("Location"))
	}
	params.Set("redirect_uri", callback)

	consentID := func() string {
		t.Helper()
		res := authorize()
		if res.Code != http.StatusSeeOther {
			t.Fatalf("authorization did not redirect: %d %s", res.Code, res.Body)
		}
		location, err := url.Parse(res.Header().Get("Location"))
		if err != nil || location.Path != "/accesskey/mcp/consent" || location.Query().Get("id") == "" {
			t.Fatalf("invalid consent location: %s", res.Header().Get("Location"))
		}
		id := location.Query().Get("id")
		path := "/consents/" + id
		webMCP(t, router, http.MethodGet, path, webToken, nil, http.StatusOK)
		otherToken, err := api.GetToken(&user)
		if err != nil {
			t.Fatal(err)
		}
		webMCP(t, router, http.MethodGet, path, otherToken, nil, http.StatusNotFound)
		return path
	}

	finishConsent := func(path string, approve bool) url.Values {
		t.Helper()
		decision := map[string]any{"approve": approve, "permissions": map[string]string{"profile": "read"}}
		var response struct {
			RedirectURL string `json:"redirectUrl"`
		}
		raw := webMCP(t, router, http.MethodPost, path, webToken, decision, http.StatusOK)
		if err := json.Unmarshal(raw, &response); err != nil {
			t.Fatal(err)
		}
		location, err := url.Parse(response.RedirectURL)
		if err != nil || location.Host != "client.example.test" || location.Query().Get("iss") != testOrigin ||
			location.Query().Get("state") != "client-state" || location.Query().Get("client") != "custom" {
			t.Fatalf("invalid callback: %v %v", location, err)
		}
		webMCP(t, router, http.MethodPost, path, webToken, decision, http.StatusNotFound)
		return location.Query()
	}
	if denied := finishConsent(consentID(), false); denied.Get("error") != "access_denied" {
		t.Fatal("consent refusal was not sent to the callback")
	}
	code := finishConsent(consentID(), true).Get("code")
	if code == "" {
		t.Fatal("OAuth callback missing code")
	}

	tokenRequest := func(form url.Values, status int) map[string]string {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, testOrigin+"/api/mcp/oauth/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.RemoteAddr = "192.0.2.34:1234"
		req.SetBasicAuth(issued.Client.ID, issued.Secret)
		res := httptest.NewRecorder()
		router.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("token request returned %d, want %d: %s", res.Code, status, res.Body)
		}
		var data struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
			Error   string `json:"error"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil {
			t.Fatal(err)
		}
		return map[string]string{"access": data.Access, "refresh": data.Refresh, "error": data.Error}
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {callback},
		"code_verifier": {strings.Repeat("b", 48)}, "resource": {testOrigin + "/api/mcp"},
	}
	if invalid := tokenRequest(form, http.StatusBadRequest); invalid["error"] != "invalid_grant" {
		t.Fatalf("unexpected failed PKCE result %v", invalid)
	}
	form.Set("code_verifier", verifier)
	tokens := tokenRequest(form, http.StatusOK)
	if tokens["access"] == "" || tokens["refresh"] == "" {
		t.Fatal("no tokens issued")
	}
	if res := mcpRequest(t, router, http.MethodGet, "/api/mcp", "", map[string]string{"X-API-Key": tokens["access"]}); res.Code != http.StatusUnauthorized {
		t.Fatalf("OAuth accepted as API key: %d", res.Code)
	}

	client := connectMCP(t, router, tokens["access"])
	if res, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: "profile_get"}); err != nil || res.IsError {
		t.Fatalf("profile read over OAuth failed: %v %v", res, err)
	}
	if res, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: "profile_update_nickname", Arguments: map[string]string{"nickname": "denied"}}); err != nil || !res.IsError {
		t.Fatalf("authorization was not narrowed by consent: %v %v", res, err)
	}

	form = url.Values{"grant_type": {"refresh_token"}, "refresh_token": {tokens["refresh"]}, "resource": {testOrigin + "/api/mcp"}}
	rotated := tokenRequest(form, http.StatusOK)
	if rotated["refresh"] == "" || rotated["refresh"] == tokens["refresh"] {
		t.Fatal("refresh token failed to rotate")
	}
	tokenRequest(form, http.StatusBadRequest)
	if res := mcpRequest(t, router, http.MethodGet, "/api/mcp", "", map[string]string{"Authorization": "Bearer " + rotated["access"]}); res.Code != http.StatusUnauthorized {
		t.Fatalf("refresh reuse did not revoke chain: %d", res.Code)
	}
}

func TestMCPWriteModules(t *testing.T) {
	router, _, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	_, key := createMCPKey(t, router, webToken, map[string]string{
		"nodes": "write", "subscriptions": "write", "settings": "write", "profile": "read",
	})
	session := connectMCP(t, router, key)
	call := func(name string, arguments any) *sdk.CallToolResult {
		t.Helper()
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: arguments})
		if err != nil {
			t.Fatalf("call %s: %v", name, err)
		}
		return result
	}
	success := func(name string, args any) json.RawMessage {
		t.Helper()
		result := call(name, args)
		if result.IsError {
			t.Fatalf("call %s: %+v", name, result.StructuredContent)
		}
		body, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}

	var imported struct {
		Node struct {
			ID int `json:"id"`
		} `json:"node"`
	}
	if err := json.Unmarshal(success("nodes_import", map[string]string{
		"link": "ss://YWVzLTEyOC1nY206dGVzdC1vbmx5@node.example.test:1234#demo",
		"name": "write-test-node", "group": "before",
	}), &imported); err != nil || imported.Node.ID == 0 {
		t.Fatalf("node was not imported: %v", err)
	}
	success("nodes_update_group", map[string]any{"ids": []int{imported.Node.ID}, "group": "MCP group"})
	success("nodes_update_country", map[string]any{"ids": []int{imported.Node.ID}, "country": "jp"})
	current := models.Node{ID: imported.Node.ID}
	if err := current.GetByID(); err != nil || current.Group != "MCP group" || current.LinkCountry != "JP" {
		t.Fatalf("node updates did not reach persistence: %v", err)
	}
	if !call("profile_update_nickname", map[string]string{"nickname": "denied"}).IsError {
		t.Fatal("write in unrelated modules granted profile write")
	}

	var created struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(success("subscriptions_create", map[string]any{
		"name": "MCP write test", "nodeIds": []int{imported.Node.ID},
	}), &created); err != nil || created.ID == 0 {
		t.Fatalf("subscription was not created: %v", err)
	}
	if result := call("subscriptions_update", map[string]any{"id": created.ID, "name": "must roll back", "nodeIds": []int{}}); !result.IsError {
		t.Fatal("subscription update accepted an empty result selection")
	}
	data := success("subscriptions_get", map[string]int{"id": created.ID})
	if !bytes.Contains(data, []byte(`"name":"MCP write test"`)) {
		t.Fatalf("name update survived a failed selection change: %s", data)
	}
	success("subscriptions_update", map[string]any{"id": created.ID, "name": "MCP renamed", "groups": []string{"MCP group"}})
	data = success("subscriptions_get", map[string]int{"id": created.ID})
	if !bytes.Contains(data, []byte(`"name":"MCP renamed"`)) || !bytes.Contains(data, []byte(`"groups":["MCP group"]`)) ||
		bytes.Contains(data, []byte(`"nodeIds":[]`)) {
		t.Fatalf("subscription patch failed to preserve omitted fields: %s", data)
	}

	success("settings_update", map[string]any{"systemDomain": "https://subscriptions.example.test", "crossAirportDedupEnabled": false})
	domain, err := models.GetSetting(models.SystemDomainSetting)
	if err != nil || domain != "https://subscriptions.example.test" {
		t.Fatalf("system domain was not persisted: %q %v", domain, err)
	}
	data = success("settings_get", nil)
	if !bytes.Contains(data, []byte(`"crossAirportDedupEnabled":false`)) {
		t.Fatalf("unexpected settings: %s", data)
	}
	success("settings_set_node_processing", map[string]string{
		"nodeNameWhitelist": "", "nodeNameBlacklist": "", "protocolWhitelist": "", "protocolBlacklist": "", "nodeNamePreprocess": "",
	})
	success("settings_get_node_processing", nil)
	success("settings_set_base_template", map[string]string{"category": "clash", "content": "mode: rule"})
	success("settings_get_base_template", map[string]string{"category": "clash"})
	success("subscriptions_sort", map[string]any{"id": created.ID, "sortBy": "name", "sortOrder": "asc"})
	var copy struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(success("subscriptions_copy", map[string]int{"id": created.ID}), &copy); err != nil || copy.ID == created.ID {
		t.Fatalf("subscription copy failed: %v", err)
	}
	success("subscriptions_delete", map[string]int{"id": copy.ID})
	success("nodes_update_source", map[string]any{"ids": []int{imported.Node.ID}, "source": "manual"})
	success("nodes_update_dialer", map[string]any{"ids": []int{imported.Node.ID}, "dialerProxyMode": "off"})
	success("nodes_delete", map[string][]int{"ids": {imported.Node.ID}})

	_, readToken := createMCPKey(t, router, webToken, map[string]string{"nodes": "read", "subscriptions": "read", "settings": "read"})
	reader := connectMCP(t, router, readToken)
	tools, err := reader.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		if !tool.Annotations.ReadOnlyHint {
			t.Fatalf("read-only key discovered write tool %q", tool.Name)
		}
	}
	for _, name := range []string{"nodes_update_group", "subscriptions_create", "settings_update"} {
		result, err := reader.CallTool(t.Context(), &sdk.CallToolParams{Name: name})
		if err != nil || !result.IsError {
			t.Fatalf("direct call to %s was not denied: %+v %v", name, result, err)
		}
	}
}

func TestMCPDomainReads(t *testing.T) {
	router, _, webToken := setupMCP(t)
	if err := database.DB.AutoMigrate(&models.Airport{}, &models.RuleProvider{}, &models.Task{}); err != nil {
		t.Fatal(err)
	}
	airport := models.Airport{Name: "Test airport", URL: "https://airport.example.test/subscription?token=PRIVATE", Enabled: true}
	if err := database.DB.Create(&airport).Error; err != nil {
		t.Fatal(err)
	}
	rule := models.RuleProvider{Name: "example.yaml", Source: "manual", ContentAvailable: true, Content: "payload: []"}
	if err := rule.Add(); err != nil {
		t.Fatal(err)
	}
	task := models.Task{Type: models.TaskTypeSubUpdate, Name: "PRIVATE-task-input", Status: models.TaskStatusCompleted, Total: 2, Progress: 2}
	if err := task.Create(); err != nil {
		t.Fatal(err)
	}
	enableMCP(t, router, webToken, testOrigin)
	_, key := createMCPKey(t, router, webToken, map[string]string{
		"dashboard": "read", "airports": "read", "rule_providers": "read", "tasks": "read", "settings": "read",
	})
	session := connectMCP(t, router, key)

	for _, test := range []struct {
		name  string
		input any
	}{
		{"dashboard_overview", nil},
		{"dashboard_countries", nil},
		{"dashboard_groups", nil},
		{"dashboard_quality", nil},
		{"dashboard_system", nil},
		{"airports_list", nil},
		{"airports_get", map[string]int{"id": airport.ID}},
		{"tasks_list", map[string]string{"status": "completed"}},
		{"tasks_get", map[string]string{"taskId": task.ID}},
		{"tasks_stats", nil},
		{"rule_providers_list", nil},
		{"rule_providers_get", map[string]int{"id": rule.ID}},
		{"settings_version", nil},
	} {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: test.name, Arguments: test.input})
		if err != nil || result.IsError {
			t.Fatalf("call %s: %+v %v", test.name, result, err)
		}
		data, _ := json.Marshal(result.StructuredContent)
		if bytes.Contains(data, []byte("PRIVATE")) {
			t.Fatalf("call %s exposed internal or sensitive data", test.name)
		}
	}
	for _, name := range []string{"airports_pull", "tasks_stop", "rule_providers_refresh"} {
		result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name})
		if err != nil || !result.IsError {
			t.Fatalf("direct call to %s was not denied: %+v %v", name, result, err)
		}
	}
}

func TestMCPDemoModeRestrictions(t *testing.T) {
	if os.Getenv("SUBLINK_DEMO_MODE") != "true" {
		t.Skip("run separately with SUBLINK_DEMO_MODE=true")
	}
	router, user, webToken := setupMCP(t)
	if err := models.SetSettings([]models.SystemSetting{
		{Key: models.MCPEnabledSetting, Value: "true"},
		{Key: models.MCPOriginSetting, Value: testOrigin},
	}); err != nil {
		t.Fatal(err)
	}
	id := "1b2149c5-ceeb-4103-8d6c-9e34e816a8d2"
	key := "slm_" + id + "." + strings.Repeat("a", 43)
	hash := sha256.Sum256([]byte(key))
	row := models.MCPKey{
		ID: id, UserID: user.ID, CredentialSign: models.GenerateCredentialSign(user.Username, user.Password),
		Digest: hex.EncodeToString(hash[:]), Name: "demo test fixture", Permissions: map[string]string{"nodes": "write"},
		ExpiresAt: new(time.Now().Add(time.Hour)),
	}
	if err := row.Create(t.Context()); err != nil {
		t.Fatal(err)
	}
	if res := mcpRequest(t, router, http.MethodPost, "/api/mcp", "{}", map[string]string{"X-API-Key": key}); res.Code != http.StatusForbidden {
		t.Fatalf("valid credential reached the MCP protocol in demo mode: %d", res.Code)
	}
	if res := mcpRequest(t, router, http.MethodPost, "/api/mcp", "{}", nil); res.Code != http.StatusUnauthorized {
		t.Fatalf("demo-mode restriction ran before credential authentication: %d", res.Code)
	}
	res := mcpRequest(t, router, http.MethodPut, "/api/v1/mcp/settings", `{"enabled":false}`,
		map[string]string{"Authorization": "Bearer " + webToken})
	if !bytes.Contains(res.Body.Bytes(), []byte("演示模式")) {
		t.Fatalf("demo-mode restriction failed for Web management: %d", res.Code)
	}
	for _, collection := range []string{"keys", "oauth-clients", "grants"} {
		res := mcpRequest(t, router, http.MethodDelete, "/api/v1/mcp/"+collection+"/"+id+"/record", "",
			map[string]string{"Authorization": "Bearer " + webToken})
		if !bytes.Contains(res.Body.Bytes(), []byte("演示模式")) {
			t.Fatalf("demo-mode restriction failed for deleting %s records: %d", collection, res.Code)
		}
	}
}
