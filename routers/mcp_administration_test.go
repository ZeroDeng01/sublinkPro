package routers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"sublink/database"
	"sublink/models"
	"sublink/services/notifications"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type expiringMCPKeySchema struct {
	ExpiresAt time.Time `gorm:"not null"`
}

func (expiringMCPKeySchema) TableName() string { return "mcp_keys" }

func TestMCPPermanentKey(t *testing.T) {
	router, _, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	db := database.DB
	if err := db.Migrator().AlterColumn(&expiringMCPKeySchema{}, "ExpiresAt"); err != nil {
		t.Fatal(err)
	}
	id, expiringToken := createMCPKey(t, router, webToken, map[string]string{"profile": "read"})
	before, err := models.FindMCPKey(t.Context(), id)
	if err != nil || before.ExpiresAt == nil || time.Until(*before.ExpiresAt) < 89*24*time.Hour {
		t.Fatalf("default expiry was not saved: %v %v", before.ExpiresAt, err)
	}
	if err := db.AutoMigrate(&models.MCPKey{}); err != nil {
		t.Fatal(err)
	}
	after, err := models.FindMCPKey(t.Context(), id)
	if err != nil || after.ExpiresAt == nil || !after.ExpiresAt.Equal(*before.ExpiresAt) {
		t.Fatalf("upgrade changed the existing expiration: %v %v", after.ExpiresAt, err)
	}
	connectMCP(t, router, expiringToken)

	payload := map[string]any{"name": "Permanent key", "permissions": map[string]string{"profile": "read"}, "permanent": true}
	payload["expiresAt"] = time.Now().Add(time.Hour)
	webMCP(t, router, http.MethodPost, "/keys", webToken, payload, http.StatusBadRequest)
	delete(payload, "expiresAt")
	raw := webMCP(t, router, http.MethodPost, "/keys", webToken, payload, http.StatusOK)
	var issued struct {
		Key   models.MCPKey `json:"key"`
		Token string        `json:"token"`
	}
	if err := json.Unmarshal(raw, &issued); err != nil || issued.Key.ID == "" || issued.Key.ExpiresAt != nil {
		t.Fatalf("permanent key is invalid: %v", err)
	}
	saved, err := models.FindMCPKey(t.Context(), issued.Key.ID)
	if err != nil || saved.ExpiresAt != nil {
		t.Fatalf("permanent expiry was not saved: %v %v", saved.ExpiresAt, err)
	}
	session := connectMCP(t, router, issued.Token)
	mcpToolResponse(t, session, "profile_get", nil, "")
	webMCP(t, router, http.MethodDelete, "/keys/"+issued.Key.ID, webToken, nil, http.StatusOK)
	const initialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
	if res := mcpRequest(t, router, http.MethodPost, "/api/mcp", initialize, map[string]string{"Authorization": "Bearer " + issued.Token}); res.Code != http.StatusUnauthorized {
		t.Fatalf("revoked permanent key returned %d", res.Code)
	}
}

func mcpToolResponse(t *testing.T, session *sdk.ClientSession, name string, args any, code string) json.RawMessage {
	t.Helper()
	result, err := session.CallTool(t.Context(), &sdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	body, err := json.Marshal(result.StructuredContent)
	if err != nil {
		t.Fatal(err)
	}
	if code == "" && result.IsError || code != "" && (!result.IsError || !bytes.Contains(body, []byte(code))) {
		t.Fatalf("%s returned %s, expected error code %q", name, body, code)
	}
	return body
}

func TestMCPAdministrationTools(t *testing.T) {
	router, _, webToken := setupMCP(t)
	db := database.DB
	if err := db.AutoMigrate(&models.Host{}, &models.CountryRule{}, &models.NodeCheckProfile{},
		&models.NodeCheckJob{}, &models.Airport{}, &models.Webhook{}, &models.Tag{}, &models.TagRule{}, &models.Script{}, &models.RuleProvider{}); err != nil {
		t.Fatal(err)
	}
	for _, initCache := range []func() error{
		models.InitHostCache, models.InitCountryRuleCache, models.InitNodeCheckProfileCache,
		models.InitTagCache, models.InitTagRuleCache, models.InitScriptCache, models.InitRuleProviderCache,
	} {
		if err := initCache(); err != nil {
			t.Fatal(err)
		}
	}
	enableMCP(t, router, webToken, testOrigin)
	_, readKey := createMCPKey(t, router, webToken, map[string]string{"hosts": "read", "webhooks": "read", "recovery": "read"})
	reader := connectMCP(t, router, readKey)

	list, err := reader.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	visible := make(map[string]bool, len(list.Tools))
	for _, tool := range list.Tools {
		visible[tool.Name] = true
	}
	if !visible["hosts_list"] || !visible["recovery_status"] || visible["hosts_create"] || visible["recovery_restore"] {
		t.Fatalf("unexpected read-only tool list: %v", visible)
	}
	mcpToolResponse(t, reader, "hosts_create", map[string]any{"hostname": "edge.example.test", "ip": "192.0.2.4"}, "PERMISSION_DENIED")
	mcpToolResponse(t, reader, "recovery_restore", nil, "PERMISSION_DENIED")
	mcpToolResponse(t, reader, "recovery_status", nil, "")
	url := "https://hooks.example.test/secret-webhook-key"
	cfg, err := notifications.CreateWebhookConfig(&notifications.WebhookConfig{
		Name: "MCP test webhook", URL: url, Headers: `{"Authorization":"secret-token"}`, Body: "secret-body", Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	hooks := mcpToolResponse(t, reader, "webhooks_list", nil, "")
	if bytes.Contains(hooks, []byte("secret-")) || !bytes.Contains(hooks, []byte(cfg.Name)) {
		t.Fatalf("invalid webhook result: %s", hooks)
	}

	_, writeKey := createMCPKey(t, router, webToken, map[string]string{
		"hosts": "write", "country_rules": "write", "scripts": "write", "tags": "write",
		"node_checks": "write", "webhooks": "write", "recovery": "write", "rule_providers": "write",
	})
	writer := connectMCP(t, router, writeKey)
	mcpToolResponse(t, writer, "hosts_create", map[string]any{"hostname": "edge.example.test", "ip": "bad-address"}, "INVALID_ARGUMENT")
	mcpToolResponse(t, writer, "hosts_create", map[string]any{"hostname": "edge.example.test", "ip": "192.0.2.4"}, "")
	if data := mcpToolResponse(t, reader, "hosts_list", nil, ""); !bytes.Contains(data, []byte("edge.example.test")) {
		t.Fatalf("new host missing: %s", data)
	}
	mcpToolResponse(t, writer, "country_rules_save", map[string]any{
		"countryCode": "ZZ", "countryName": "Test country", "pattern": "^Edge", "enabled": true, "priority": 1,
	}, "")
	if data := mcpToolResponse(t, writer, "country_rules_test", map[string]any{"pattern": "^Edge", "names": []string{"Edge 01", "Other"}}, ""); !bytes.Contains(data, []byte("[true,false]")) {
		t.Fatalf("incorrect match result: %s", data)
	}
	mcpToolResponse(t, writer, "scripts_save", map[string]any{"name": "test", "content": "function main(config) { return config; }"}, "")
	mcpToolResponse(t, writer, "rule_providers_save", map[string]any{"name": "mcp-test", "source": "manual", "contentKind": "text", "content": "DOMAIN,example.test"}, "")
	mcpToolResponse(t, writer, "tags_create", map[string]any{"name": "MCP edge"}, "")
	rule := mcpToolResponse(t, writer, "tag_rules_save", map[string]any{
		"tagName": "MCP edge", "name": "MCP rule", "enabled": false, "triggerType": "subscription_update",
		"conditions": map[string]any{"logic": "and", "conditions": []map[string]any{{"field": "name", "operator": "contains", "value": "Edge"}}},
	}, "")
	if !bytes.Contains(rule, []byte(`"enabled":false`)) {
		t.Fatalf("disabled tag rule was enabled: %s", rule)
	}

	var profile struct {
		ID int `json:"id"`
	}
	if err := json.Unmarshal(mcpToolResponse(t, writer, "node_check_profiles_save", map[string]any{
		"name": "MCP schedule profile", "mode": "tcp", "timeoutSeconds": 5, "scheduled": false,
	}, ""), &profile); err != nil || profile.ID == 0 {
		t.Fatalf("profile was not created: %v", err)
	}
	job := map[string]any{
		"name": "Nightly detection", "profileId": profile.ID, "enabled": false, "trigger": "scheduled", "cronExpr": "0 3 * * *", "scope": "all",
	}
	mcpToolResponse(t, writer, "node_check_jobs_save", job, "")
	if result := mcpToolResponse(t, writer, "node_check_jobs_list", nil, ""); !bytes.Contains(result, []byte("Nightly detection")) {
		t.Fatalf("saved job was not visible: %s", result)
	}
	mcpToolResponse(t, writer, "node_check_profiles_delete", map[string]any{"id": profile.ID}, "CONFLICT")
	job["updateBeforeCheck"] = true
	mcpToolResponse(t, writer, "node_check_jobs_save", job, "PERMISSION_DENIED")
	mcpToolResponse(t, writer, "node_checks_run", map[string]any{"profileId": profile.ID, "scope": "filtered"}, "INVALID_ARGUMENT")
	mcpToolResponse(t, writer, "webhooks_update_preferences", map[string]any{
		"id": cfg.ID, "name": "MCP renamed", "enabled": false, "eventKeys": []string{},
	}, "")
	saved, err := notifications.GetWebhookConfig(cfg.ID)
	if err != nil || saved.Enabled || saved.URL != url || saved.Headers != cfg.Headers || saved.Body != cfg.Body {
		t.Fatalf("updating webhook preferences affected connection settings: %v", err)
	}
	mcpToolResponse(t, writer, "recovery_restore", map[string]any{
		"storage": "local", "filename": "example.zip", "confirmReplace": false, "includeSubLogs": false, "includeAccessKeys": false,
	}, "INVALID_ARGUMENT")
}

func TestMCPShareExportsAndPolicy(t *testing.T) {
	router, _, webToken := setupMCP(t)
	db := database.DB
	if err := models.InitSubscriptionShareCache(); err != nil {
		t.Fatal(err)
	}
	sub := models.Subcription{ID: 9001, Name: "Share test subscription", DefaultMaxDevices: 3}
	if err := db.Create(&sub).Error; err != nil {
		t.Fatal(err)
	}
	node := models.Node{ID: 9001, Name: "Export test node", Link: "ss://fixture-only@example.test:443#example"}
	if err := db.Create(&node).Error; err != nil {
		t.Fatal(err)
	}
	enableMCP(t, router, webToken, testOrigin)
	_, writeKey := createMCPKey(t, router, webToken, map[string]string{"sharing": "write", "nodes": "read"})
	writer := connectMCP(t, router, writeKey)
	var share struct {
		ID         int `json:"id"`
		MaxDevices int `json:"maxDevices"`
	}
	created := mcpToolResponse(t, writer, "shares_create", map[string]any{
		"subscriptionId": sub.ID, "name": "Test share", "expiry": map[string]int{"type": 0},
	}, "")
	if err := json.Unmarshal(created, &share); err != nil || share.ID == 0 || share.MaxDevices != sub.DefaultMaxDevices {
		t.Fatalf("share was not created with inherited device limits: %v", err)
	}
	saved := models.SubscriptionShare{ID: share.ID}
	if err := saved.Find(); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(created, []byte(saved.Token)) {
		t.Fatal("share creation returned a private token")
	}
	if listed := mcpToolResponse(t, writer, "shares_list", map[string]any{"subscriptionId": sub.ID}, ""); bytes.Contains(listed, []byte(saved.Token)) || !bytes.Contains(listed, []byte("Test share")) {
		t.Fatal("share listing returned an invalid public summary")
	}
	filtered := mcpToolResponse(t, writer, "shares_list", map[string]any{"subscriptionId": sub.ID, "keyword": saved.Token}, "")
	if !bytes.Contains(filtered, []byte(`"total":0`)) {
		t.Fatal("ordinary share search matched a private token")
	}
	mcpToolResponse(t, writer, "shares_export_link", map[string]any{"id": share.ID}, "PERMISSION_DENIED")
	mcpToolResponse(t, writer, "nodes_export_link", map[string]any{"id": node.ID}, "PERMISSION_DENIED")

	_, exportOnlyKey := createMCPKey(t, router, webToken, map[string]string{"sensitive_export": "read"})
	exportOnly := connectMCP(t, router, exportOnlyKey)
	mcpToolResponse(t, exportOnly, "shares_export_link", map[string]any{"id": share.ID}, "PERMISSION_DENIED")

	_, exportKey := createMCPKey(t, router, webToken, map[string]string{"sharing": "read", "nodes": "read", "sensitive_export": "read"})
	exporter := connectMCP(t, router, exportKey)
	exported := mcpToolResponse(t, exporter, "shares_export_link", map[string]any{"id": share.ID}, "")
	if !bytes.Contains(exported, []byte(saved.Token)) {
		t.Fatal("authorized link export omitted the subscription token")
	}
	if exported := mcpToolResponse(t, exporter, "nodes_export_link", map[string]any{"id": node.ID}, ""); !bytes.Contains(exported, []byte(node.Link)) {
		t.Fatal("authorized node export omitted its connection link")
	}
	mcpToolResponse(t, writer, "shares_update", map[string]any{"id": share.ID, "enabled": false}, "")
	mcpToolResponse(t, exporter, "shares_export_link", map[string]any{"id": share.ID}, "CONFLICT")
	mcpToolResponse(t, writer, "shares_delete", map[string]any{"id": share.ID}, "")
}
