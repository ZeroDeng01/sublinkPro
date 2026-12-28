package socks5

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"sublink/database"
	"sublink/models"
	"sublink/node"
)

func TestGatewayStateFollowsOutboundConfigAcrossSubscriptionRefresh(t *testing.T) {
	setupSocks5SettingsDB(t)
	if err := database.DB.AutoMigrate(&models.Node{}, &models.Airport{}, &models.CountryRule{}, &models.SubcriptionNode{}); err != nil {
		t.Fatal(err)
	}
	for _, initCache := range []func() error{models.InitNodeCache, models.InitAirportCache, models.InitCountryRuleCache} {
		if err := initCache(); err != nil {
			t.Fatal(err)
		}
	}

	var body atomic.Pointer[string]
	body.Store(new(string))
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, *body.Load())
	}))
	t.Cleanup(upstream.Close)
	airport := &models.Airport{Name: "Gateway refresh fixture", URL: upstream.URL}
	if err := airport.Add(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.DB.Where("source_id = ?", airport.ID).Delete(&models.Node{}).Error; err != nil {
			t.Error(err)
		}
		if err := database.DB.Delete(airport).Error; err != nil {
			t.Error(err)
		}
		for _, initCache := range []func() error{models.InitNodeCache, models.InitAirportCache} {
			if err := initCache(); err != nil {
				t.Error(err)
			}
		}
	})

	const edge = "  - {name: Edge, type: trojan, server: edge.example.test, port: 443, password: fixture}\n"
	const backup = "  - {name: Backup, type: trojan, server: backup.example.test, port: 443, password: fixture}\n"
	refresh := func(proxies string) {
		t.Helper()
		payload := "proxies:\n" + proxies
		body.Store(&payload)
		if _, _, err := node.LoadClashConfigFromURLWithReporter(t.Context(), airport.ID, airport.URL, airport.Name, false, "", "", nil, nil, false, false); err != nil {
			t.Fatal(err)
		}
	}
	refresh(edge + backup)
	cfg := Config{Selection: "round_robin", MaxAttempts: 2, StickySessionEnabled: true, CandidateSources: []string{airport.Name}}
	nodes, err := listCandidateNodes(cfg)
	if err != nil || len(nodes) != 2 || nodes[0].LinkName != "Edge" {
		t.Fatalf("could not load ordered subscription candidates: %v", err)
	}
	original := nodes[0]
	readNode := func() models.Node {
		t.Helper()
		current, ok := models.GetNodeByID(original.ID)
		if !ok {
			t.Fatal("original node ID disappeared")
		}
		return *current
	}

	var selected models.Node
	server, err := NewServer(cfg, func(_ context.Context, candidate models.Node, _ string, _ uint16) (net.Conn, error) {
		selected = candidate
		conn, peer := net.Pipe()
		t.Cleanup(func() { _ = peer.Close() })
		return conn, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	manager := &Manager{listeners: map[string]*listenerRuntime{
		"fixture": {spec: ListenerSpec{ID: "fixture"}, server: server},
	}}
	dial := func() func() {
		t.Helper()
		session := &connectionInfo{ClientAddress: "192.0.2.5"}
		conn, release, err := server.dialTarget(t.Context(), session, routingIdentity{ProfileID: defaultProfileID}, "target.example.test", 443, ProtocolSOCKS5)
		if err != nil {
			t.Fatal(err)
		}
		closeConn := func() {
			_ = conn.Close()
			release()
		}
		t.Cleanup(closeConn)
		return closeConn
	}
	closeOriginal := dial()
	if selected.ID != original.ID {
		t.Fatal("first connection did not use the original node")
	}
	router := server.router
	router.health.recordProbeSuccess(original, 23)
	router.runtime.recordFailure(original)

	snapshot := func() NodeRoutingSnapshot {
		t.Helper()
		page, err := server.RoutingSnapshot(RoutingSnapshotQuery{})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			if item.NodeID == original.ID {
				return item
			}
		}
		t.Fatal("node missing from the routing snapshot")
		return NodeRoutingSnapshot{}
	}
	withExtra := strings.Replace(edge, "}", ", smux: {enabled: true}}", 1)
	refresh(backup + withExtra)
	metadata := readNode()
	if metadata.SourceSort == original.SourceSort || metadata.ClashExtra == original.ClashExtra || metadata.LinkHash != original.LinkHash {
		t.Fatal("fixture did not update only sort order and export metadata")
	}
	if item := snapshot(); item.Status != "healthy" || item.ActiveConnections != 1 || item.FailedConnections != 1 {
		t.Fatalf("sort or export metadata update lost the node observation: %+v", item)
	}
	refresh(backup + strings.Replace(withExtra, "name: Edge", "name: Renamed", 1))
	renamed := readNode()
	if renamed.LinkHash == original.LinkHash || stateKey(renamed) != stateKey(original) {
		t.Fatal("rename did not update the raw link while keeping the outbound configuration")
	}
	item := snapshot()
	if item.NodeName != "Renamed" || item.Status != "healthy" || item.LatencyMs != 23 || item.ActiveConnections != 1 || item.SuccessfulConnections != 1 || item.FailedConnections != 1 || item.LastSelectedAt == nil {
		t.Fatalf("rename lost the node observation: %+v", item)
	}
	if health := manager.HealthSnapshot(); len(health.Nodes) != 1 || health.Nodes[0].NodeName != "Renamed" || health.Nodes[0].LatencyMs != 23 {
		t.Fatalf("health view did not follow the current node name: %+v", health)
	}
	closeSecond := dial()
	if selected.ID != original.ID || selected.EffectiveName() != "Renamed" {
		t.Fatal("second connection did not keep the sticky outbound after the rename")
	}
	closeSecond()
	const failure = "fixture dial failure"
	router.health.recordFailureReason(renamed, time.Minute, failure)
	refresh(backup + strings.Replace(withExtra, "name: Edge", "name: Final", 1))
	item = snapshot()
	if item.NodeName != "Final" || item.Status != "cooling" || item.LastError != failure || item.CooldownUntil == nil || item.ConsecutiveFailures != 1 {
		t.Fatalf("rename lost the cooldown: %+v", item)
	}
	if candidates, err := router.candidates(cfg); err != nil || len(candidates) != 1 || candidates[0].ID != nodes[1].ID {
		t.Fatalf("renamed node bypassed cooling: %v", err)
	}

	updated := readNode()
	updated.Link = strings.Replace(updated.Link, ":443", ":444", 1)
	if err := updated.Update(false); err != nil {
		t.Fatal(err)
	}
	updated = readNode()
	item = snapshot()
	if item.Status != "unknown" || item.CooldownUntil != nil || item.ActiveConnections != 0 || item.SuccessfulConnections != 0 {
		t.Fatalf("real outbound change inherited the previous configuration: %+v", item)
	}
	const affinity = "client_ip:192.0.2.5"
	if _, hit := router.sticky.promote(affinity, []models.Node{updated, nodes[1]}); hit {
		t.Fatal("old sticky lease matched the changed outbound configuration")
	}
	dial()
	if selected.Link != updated.Link {
		t.Fatal("new connection did not dial the updated configuration")
	}
	router.health.recordProbeFailureReason(renamed, time.Minute, "late old probe")
	closeOriginal()
	item = snapshot()
	if old := router.runtime.metrics(original); old.ActiveConnections != 0 || item.ActiveConnections != 1 || item.Status != "healthy" || item.LastError != "" {
		t.Fatal("old connection closed against the current outbound configuration")
	}
	if health := manager.HealthSnapshot(); health.TotalNodes != 1 || health.HealthyNodes != 1 {
		t.Fatalf("monitoring reported the obsolete configuration: %+v", health)
	}
}
