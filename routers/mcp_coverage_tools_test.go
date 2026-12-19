package routers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"sublink/database"
	"sublink/models"
	"sublink/services"
)

func TestMCPExpandedCoverage(t *testing.T) {
	router, _, webToken := setupMCP(t)
	if err := database.DB.AutoMigrate(&models.Airport{}, &models.CountryRule{}, &models.Task{}, &models.GroupAirportSort{}, &models.Script{}); err != nil {
		t.Fatal(err)
	}
	for _, initCache := range []func() error{
		models.InitAirportCache, models.InitCountryRuleCache, models.InitChainRuleCache, models.InitSubLogsCache,
	} {
		if err := initCache(); err != nil {
			t.Fatal(err)
		}
	}
	enableMCP(t, router, webToken, testOrigin)
	settings := mcpRequest(t, router, http.MethodGet, "/api/v1/mcp/settings", "", map[string]string{"Authorization": "Bearer " + webToken})
	var metadata struct {
		Data struct {
			Modules []struct {
				Name     string `json:"name"`
				Write    bool   `json:"write"`
				Explicit bool   `json:"explicit"`
			} `json:"modules"`
		} `json:"data"`
	}
	if settings.Code != http.StatusOK || json.Unmarshal(settings.Body.Bytes(), &metadata) != nil {
		t.Fatalf("failed to read permission module metadata: %d", settings.Code)
	}
	explicitModules := map[string]bool{"sensitive_export": true, "recovery": true, "backup_transfer": true}
	if len(metadata.Data.Modules) <= len(explicitModules) {
		t.Fatal("missing permission module metadata")
	}
	for _, module := range metadata.Data.Modules {
		if module.Explicit != explicitModules[module.Name] {
			t.Errorf("wrong permission preset eligibility for %s", module.Name)
		}
		delete(explicitModules, module.Name)
	}
	if len(explicitModules) != 0 {
		t.Errorf("missing explicit permission modules: %v", explicitModules)
	}

	_, writerKey := createMCPKey(t, router, webToken, map[string]string{
		"airports": "write", "country_rules": "write", "nodes": "write", "subscriptions": "write",
		"sharing": "write", "templates": "read", "profile": "read",
	})
	writer := connectMCP(t, router, writerKey)
	_, readerKey := createMCPKey(t, router, webToken, map[string]string{"nodes": "read", "subscriptions": "read", "sensitive_export": "read", "geoip": "read"})
	reader := connectMCP(t, router, readerKey)
	call := func(name string, arguments any) json.RawMessage {
		t.Helper()
		return mcpToolResponse(t, writer, name, arguments, "")
	}
	requireContent := func(data json.RawMessage, expected string) {
		t.Helper()
		if !bytes.Contains(data, []byte(expected)) {
			t.Fatalf("result missing %q: %s", expected, data)
		}
	}
	record := models.Node{Name: "Fixture Edge", LinkName: "Original", Link: "trojan://mcp-fixture-password@198.51.100.3:443#Original", Protocol: "trojan"}
	if err := record.Add(); err != nil {
		t.Fatal(err)
	}
	mcpToolResponse(t, writer, "nodes_raw_get", map[string]any{"id": record.ID}, "PERMISSION_DENIED")
	raw := mcpToolResponse(t, reader, "nodes_raw_get", map[string]any{"id": record.ID}, "")
	requireContent(raw, "mcp-fixture-password")
	mcpToolResponse(t, reader, "nodes_raw_update", map[string]any{"id": record.ID, "fields": map[string]any{"Port": 8443}}, "PERMISSION_DENIED")
	update := call("nodes_update", map[string]any{"id": record.ID, "name": "Fixture Edge", "group": "fixture"})
	requireContent(update, `"group":"fixture"`)
	requireContent(update, `"name":"Fixture Edge"`)
	result := call("nodes_raw_update", map[string]any{"id": record.ID, "fields": map[string]any{"Port": 8443}})
	if bytes.Contains(result, []byte("mcp-fixture-password")) {
		t.Fatal("node write leaked its stored credential")
	}
	if err := record.GetByID(); err != nil || record.LinkPort != "8443" {
		t.Fatalf("node metadata was not refreshed: %v", err)
	}

	rules := []any{map[string]any{"countryCode": "JP", "countryName": "Japan", "pattern": "^Fixture Edge$", "enabled": true, "priority": 10}}
	requireContent(call("country_rules_import", map[string]any{"mode": "import", "rules": rules}), `"imported":1`)
	requireContent(call("nodes_fill_country", map[string]any{"onlyEmpty": true}), `"updated":1`)
	requireContent(call("nodes_select_by_ids", map[string]any{"ids": []int{record.ID}}), `"country":"JP"`)

	var subscription struct{ ID int }
	if err := json.Unmarshal(call("subscriptions_create", map[string]any{
		"name": "Fixture subscription", "nodeIds": []int{record.ID},
	}), &subscription); err != nil || subscription.ID <= 0 {
		t.Fatalf("subscription was not created: %v", err)
	}
	call("subscriptions_set_order", map[string]any{"id": subscription.ID, "items": []any{map[string]any{"kind": "node", "id": record.ID, "sort": 8}}})
	requireContent(call("subscriptions_preview", map[string]any{"id": subscription.ID}), "Fixture Edge")
	var chain struct{ ID int }
	if err := json.Unmarshal(call("subscription_chains_save", map[string]any{
		"id": subscription.ID, "name": "Fixture chain", "enabled": false,
		"hops": []any{map[string]any{"type": "specified_node", "nodeId": record.ID}}, "target": map[string]any{"type": "all"},
	}), &chain); err != nil || chain.ID <= 0 {
		t.Fatalf("chain rule was not created: %v", err)
	}
	requireContent(call("subscription_chains_list", map[string]any{"id": subscription.ID}), `"enabled":false`)
	requireContent(call("subscription_chains_set_enabled", map[string]any{"id": subscription.ID, "ruleId": chain.ID, "enabled": true}), `"enabled":true`)
	requireContent(call("subscription_chains_preview", map[string]any{"id": subscription.ID}), "Fixture chain")
	call("subscription_chains_sort", map[string]any{"id": subscription.ID, "ruleIds": []int{chain.ID}})
	call("subscription_chains_delete", map[string]any{"id": subscription.ID, "ruleId": chain.ID})

	var shares struct{ Items []struct{ ID int } }
	if err := json.Unmarshal(call("shares_create_batch", map[string]any{"items": []any{
		map[string]any{"subscriptionId": subscription.ID, "name": "Fixture share", "expiry": map[string]any{"type": 0}},
	}}), &shares); err != nil || len(shares.Items) != 1 || shares.Items[0].ID <= 0 {
		t.Fatalf("share was not created: %v", err)
	}
	id := shares.Items[0].ID
	call("shares_update_batch", map[string]any{"items": []any{map[string]any{"id": id, "enabled": false}}})
	log := models.SubLogs{ShareID: id, IP: "198.51.100.25", Addr: "JP", Count: 4}
	if err := log.Add(); err != nil {
		t.Fatal(err)
	}
	result = call("shares_access_logs", map[string]any{"shareId": id})
	requireContent(result, `"count":4`)
	if bytes.Contains(result, []byte(log.IP)) {
		t.Fatal("share logs exposed the client IP address")
	}
	call("shares_delete_batch", map[string]any{"ids": []int{id}})

	requireContent(call("templates_convert_inline", map[string]any{"acl": "ruleset=DIRECT,[]FINAL", "category": "clash", "template": "proxies: []"}), "MATCH,DIRECT")
	mcpToolResponse(t, writer, "templates_convert_inline", map[string]any{
		"acl": "ruleset=DIRECT,https://example.test/rules", "category": "clash",
	}, "INVALID_ARGUMENT")
	for action, path := range map[string]string{
		"airport_credentials": "/subscription/airports", "gateway_credentials": "/system/proxy-gateway",
		"template_ai": "/subscription/templates", "account_security": "/system/settings",
	} {
		requireContent(call("web_action_open", map[string]any{"action": action}), path)
	}
	requireContent(call("profiles_list", nil), "mcp-admin")

	airport := models.Airport{Name: "Fixture airport", URL: "https://example.test/sub"}
	if err := airport.Add(); err != nil {
		t.Fatal(err)
	}
	call("airports_update_batch", map[string]any{"ids": []int{airport.ID}, "group": "fixture"})
	call("airports_delete", map[string]any{"id": airport.ID})

	listener := map[string]any{"id": "mcp-fixture", "protocol": "socks5", "enabled": false, "listenAddress": "127.0.0.1", "port": 19981, "defaultProfileId": "default"}
	_, gatewayKey := createMCPKey(t, router, webToken, map[string]string{"proxy_gateway": "write", "tasks": "read"})
	gateway := connectMCP(t, router, gatewayKey)
	requireContent(mcpToolResponse(t, gateway, "proxy_gateway_listener_save", map[string]any{"listener": listener, "create": true}, ""), "mcp-fixture")
	listener["port"] = 19982
	requireContent(mcpToolResponse(t, gateway, "proxy_gateway_listener_save", map[string]any{"listener": listener, "create": false}, ""), "19982")
	mcpToolResponse(t, gateway, "proxy_gateway_listener_delete", map[string]any{"id": "mcp-fixture"}, "")

	task := models.Task{ID: "mcp-traffic-fixture", Result: `{"traffic":{"byNode":{` + strconv.Quote(strconv.Itoa(record.ID)) + `:9007199254740993}}}`}
	if err := database.DB.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	requireContent(mcpToolResponse(t, gateway, "tasks_traffic", map[string]any{"taskId": task.ID}, ""), "9007199254740993")
}

func TestMCPGeoIPBackgroundCancellation(t *testing.T) {
	router, _, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	_, writerKey := createMCPKey(t, router, webToken, map[string]string{"geoip": "write"})
	writer := connectMCP(t, router, writerKey)
	dbPath := filepath.Join(t.TempDir(), "fixture.mmdb")
	t.Setenv("SUBLINK_GEOIP_PATH", dbPath)
	started := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		<-r.Context().Done()
	}))
	defer upstream.Close()
	if err := services.SaveGeoIPConfig(services.GeoIPConfig{DownloadURL: upstream.URL + "/fixture-token"}); err != nil {
		t.Fatal(err)
	}
	opts := mcpToolResponse(t, writer, "geoip_settings", nil, "")
	if bytes.Contains(opts, []byte("fixture-token")) {
		t.Fatal("GeoIP settings exposed the stored URL")
	}
	mcpToolResponse(t, writer, "geoip_set_use_proxy", map[string]any{"enabled": false}, "")
	mcpToolResponse(t, writer, "geoip_download", nil, "")
	defer services.CancelGeoIPDownload()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("GeoIP download did not start")
	}
	mcpToolResponse(t, writer, "geoip_download", nil, "CONFLICT")
	mcpToolResponse(t, writer, "geoip_cancel_download", nil, "")
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, status := services.ReadGeoIPStatus()
		if !status.Downloading {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("GeoIP download remained active after cancellation")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(dbPath); !os.IsNotExist(err) {
		t.Fatalf("cancelled GeoIP download did not leave the destination untouched: %v", err)
	}
	mcpToolResponse(t, writer, "geoip_status", nil, "")
}
