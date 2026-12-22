package node

import (
	"fmt"
	"slices"
	"sublink/database"
	"sublink/models"
	"sublink/node/protocol"
	"testing"
	"time"
)

func TestAirportNodeRetentionConditions(t *testing.T) {
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local)
	limit := now.Add(-24 * time.Hour).Format(time.DateTime)
	fresh := now.Format(time.DateTime)
	expired := now.Add(-24*time.Hour - time.Second).Format(time.DateTime)
	policy := models.AirportNodeRetention{
		DelayMode: models.AirportRetentionBelow, MaxDelayMs: 250,
		SpeedMode: models.AirportRetentionAbove, MinSpeedMBps: 5,
		Match: models.AirportRetentionAny, MaxAgeHours: 24,
	}
	for _, tt := range []struct {
		name                     string
		delay                    int
		speed                    float64
		delayStatus, speedStatus string
		delayTime, speedTime     string
		match                    string
		maxAgeHours              int32
		want                     bool
	}{
		{"latency passed on boundary", 200, 0, "success", "untested", limit, "", "any", 24, true},
		{"speed passes independently", 200, 8, "timeout", "success", fresh, limit, "any", 24, true},
		{"both thresholds are strict", 250, 5, "success", "success", fresh, fresh, "any", 24, false},
		{"both fresh", 249, 5.1, "success", "success", limit, fresh, "all", 24, true},
		{"stale latency with fresh speed", 110, 8, "success", "success", expired, fresh, "all", 24, false},
		{"failed speed despite numeric value", 100, 8, "success", "error", fresh, fresh, "all", 24, false},
		{"past and future times", 200, 8, "success", "success", expired, now.Add(time.Second).Format(time.DateTime), "any", 24, false},
		{"missing and invalid times", 100, 8, "success", "success", "", "invalid", "any", 24, false},
		{"unlimited accepts legacy results", 100, 8, "success", "success", "", "", "all", 0, true},
		{"untested with old measurements", 1, 10, "untested", "untested", fresh, fresh, "any", 24, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			policy := policy
			policy.Match, policy.MaxAgeHours = tt.match, tt.maxAgeHours
			node := models.Node{
				DelayStatus: tt.delayStatus, DelayTime: tt.delay, LatencyCheckAt: tt.delayTime,
				SpeedStatus: tt.speedStatus, Speed: tt.speed, SpeedCheckAt: tt.speedTime,
			}
			if got := matchesAirportNodeRetention(policy, &node, now); got != tt.want {
				t.Fatalf("retention match = %t, want %t", got, tt.want)
			}
		})
	}
	policy.DelayMode, policy.SpeedMode = models.AirportRetentionPassed, models.AirportRetentionOff
	if !matchesAirportNodeRetention(policy, &models.Node{DelayStatus: "success", DelayTime: 500, LatencyCheckAt: fresh}, now) {
		t.Fatal("passing latency without a threshold should qualify")
	}
	policy.DelayMode, policy.SpeedMode = models.AirportRetentionOff, models.AirportRetentionPassed
	if !matchesAirportNodeRetention(policy, &models.Node{SpeedStatus: "success", Speed: 0.5, SpeedCheckAt: fresh}, now) {
		t.Fatal("passing download speed without a threshold should qualify")
	}
}

func TestAirportSyncRetentionKeepsMissingNodesAndTheirSelections(t *testing.T) {
	setupSubscriptionCountryBackfillTestDB(t)
	policy := models.DefaultAirportNodeRetention()
	policy.DelayMode = models.AirportRetentionPassed
	airport := &models.Airport{Name: "Retain", URL: "https://example.test/retain", NodeRetention: policy}
	if err := airport.Add(); err != nil {
		t.Fatal(err)
	}
	proxy := func(name string) protocol.Proxy {
		return protocol.Proxy{Type: "trojan", Name: name, Server: name + ".example.com", Port: 443, Password: "fixture"}
	}
	current, retained, untested, blocked, added := proxy("current"), proxy("retained"), proxy("untested"), proxy("blocked"), proxy("added")
	sync := func(incomplete bool, upstream ...protocol.Proxy) ([]int, map[string]any) {
		t.Helper()
		reporter := &airportSyncTestReporter{}
		ids, err := scheduleClashToNodeLinks(t.Context(), airport.ID, upstream, airport.Name, reporter, nil, incomplete)
		if err != nil {
			t.Fatal(err)
		}
		result, ok := reporter.result.(map[string]any)
		if !ok {
			t.Fatalf("unexpected subscription task result: %v", reporter.result)
		}
		return ids, result
	}
	sync(false, current, retained, untested, blocked)
	before := fetchAirportSyncTestRows(t, airport.ID)
	if len(before) != 4 {
		t.Fatalf("first pull has %d nodes, want 4", len(before))
	}
	keptID, blockedID := before[1].ID, before[3].ID
	if err := database.DB.Model(&models.Node{}).Where("id IN ?", []int{keptID, blockedID}).UpdateColumns(map[string]any{
		"delay_status": "success", "delay_time": 85, "latency_check_at": time.Now().Format(time.DateTime),
	}).Error; err != nil {
		t.Fatal(err)
	}
	selection := models.SubcriptionNode{SubcriptionID: 1, NodeID: keptID}
	if err := database.DB.Create(&selection).Error; err != nil {
		t.Fatal(err)
	}

	// The same name restriction excludes a current upstream entry but does not
	// re-filter the historical copy of an actually missing node.
	airport.NodeNameBlacklist = `[{"matchMode":"text","pattern":"blocked","enabled":true},{"matchMode":"text","pattern":"retained","enabled":true}]`
	if err := airport.Update(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, result := sync(true, current, added, blocked); result["retained"] != nil {
		t.Fatalf("incomplete pull evaluated retention: %v", result)
	}
	trigger := fmt.Sprintf(`CREATE TRIGGER fail_retained_sort BEFORE UPDATE OF source_sort ON nodes
		WHEN OLD.id = %d AND NEW.source_sort = 0 BEGIN SELECT RAISE(ABORT, 'sort failed'); END`, keptID)
	if err := database.DB.Exec(trigger).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := scheduleClashToNodeLinks(t.Context(), airport.ID, []protocol.Proxy{current, added, blocked}, airport.Name, nil, nil, false); err == nil {
		t.Fatal("expected the failed historical sort update to roll back the pull")
	}
	if rows := fetchAirportSyncTestRows(t, airport.ID); len(rows) != 5 || rows[1].SourceSort != before[1].SourceSort {
		t.Fatalf("failed update did not roll back deletion and reordering: %+v", rows)
	}
	if err := database.DB.Exec("DROP TRIGGER fail_retained_sort").Error; err != nil {
		t.Fatal(err)
	}
	ids, result := sync(false, current, added, blocked)
	after := fetchAirportSyncTestRows(t, airport.ID)
	if len(after) != 3 || after[1].ID != keptID || after[1].SourceSort != 0 || after[1].DelayTime != 85 {
		t.Fatalf("complete pull did not preserve the historical node: %+v", after)
	}
	if len(ids) != 0 || result["retained"] != 1 || result["deleted"] != 2 {
		t.Fatalf("unexpected history or change tracking: IDs %v, result %v", ids, result)
	}
	if err := database.DB.First(&selection).Error; err != nil {
		t.Fatalf("downstream selection was lost: %v", err)
	}
	airport.NodeNameBlacklist = ""
	if err := airport.Update(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	_, returned := sync(false, current, retained, added)
	after = fetchAirportSyncTestRows(t, airport.ID)
	if after[1].ID != keptID || after[1].SourceSort != 2 || returned["retained"] != 0 {
		t.Fatalf("returned upstream node did not resume normal sync: node %+v, result %v", after[1], returned)
	}
	if err := database.DB.Model(&models.Node{}).Where("id = ?", keptID).UpdateColumn("delay_status", "timeout").Error; err != nil {
		t.Fatal(err)
	}
	sync(false, current, added)
	if slices.ContainsFunc(fetchAirportSyncTestRows(t, airport.ID), func(node models.Node) bool { return node.ID == keptID }) {
		t.Fatal("failed retest should release the old node on the next full pull")
	}
}

func TestAirportSyncRetentionHonorsCrossAirportDeduplication(t *testing.T) {
	setupSubscriptionCountryBackfillTestDB(t)
	if err := models.SetSetting("cross_airport_dedup_enabled", "false"); err != nil {
		t.Fatal(err)
	}
	airport := &models.Airport{Name: "Local history", NodeRetention: models.AirportNodeRetention{
		DelayMode: models.AirportRetentionPassed,
	}}
	foreign := &models.Airport{Name: "Other airport"}
	for _, source := range []*models.Airport{airport, foreign} {
		if err := source.Add(); err != nil {
			t.Fatal(err)
		}
	}
	past := protocol.Proxy{Type: "trojan", Name: "Historical alias", Server: "same.example.com", Port: 443, Password: "fixture"}
	otherAlias := past
	otherAlias.Name = "Foreign alias"
	current := protocol.Proxy{Type: "trojan", Name: "Current", Server: "new.example.com", Port: 443, Password: "fixture"}
	sync := func(source *models.Airport, proxy protocol.Proxy) {
		t.Helper()
		if _, err := scheduleClashToNodeLinks(t.Context(), source.ID, []protocol.Proxy{proxy}, source.Name, nil, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	sync(airport, past)
	sync(foreign, otherAlias)
	if err := database.DB.Model(&models.Node{}).Where("source_id = ?", airport.ID).
		UpdateColumns(map[string]any{"delay_status": "success", "delay_time": 85}).Error; err != nil {
		t.Fatal(err)
	}
	sync(airport, current)
	if rows := fetchAirportSyncTestRows(t, airport.ID); len(rows) != 2 {
		t.Fatalf("cross-airport deduplication is off, want 2 local nodes, got %d", len(rows))
	}
	if err := models.SetSetting("cross_airport_dedup_enabled", "true"); err != nil {
		t.Fatal(err)
	}
	sync(airport, current)
	if rows := fetchAirportSyncTestRows(t, airport.ID); len(rows) != 1 || rows[0].LinkName != current.Name {
		t.Fatal("local duplicate should be pruned when cross-airport deduplication is enabled")
	}
	if rows := fetchAirportSyncTestRows(t, foreign.ID); len(rows) != 1 || rows[0].LinkName != otherAlias.Name {
		t.Fatal("the other airport must keep its node")
	}
}

func TestAirportSyncRetentionIgnoresDedupKeysOfSkippedUpstreamNodes(t *testing.T) {
	setupSubscriptionCountryBackfillTestDB(t)
	if err := models.SetSetting("cross_airport_dedup_enabled", "true"); err != nil {
		t.Fatal(err)
	}
	policy := models.DefaultAirportNodeRetention()
	policy.DelayMode = models.AirportRetentionPassed
	airport := &models.Airport{
		Name: "Local history", NodeRetention: policy,
		DeduplicationRule: `{"mode":"protocol","protocolRules":{"trojan":["Hostname","Port"]}}`,
	}
	foreign := &models.Airport{Name: "Other airport"}
	for _, source := range []*models.Airport{airport, foreign} {
		if err := source.Add(); err != nil {
			t.Fatal(err)
		}
	}

	historical := protocol.Proxy{Type: "trojan", Name: "Historical", Server: "shared.example.com", Port: 443, Password: "historical-fixture"}
	incoming := historical
	incoming.Name, incoming.Password = "Incoming", "incoming-fixture"
	sync := func(source *models.Airport, proxy protocol.Proxy) *airportSyncTestReporter {
		t.Helper()
		reporter := &airportSyncTestReporter{}
		if _, err := scheduleClashToNodeLinks(t.Context(), source.ID, []protocol.Proxy{proxy}, source.Name, reporter, nil, false); err != nil {
			t.Fatal(err)
		}
		return reporter
	}
	sync(airport, historical)
	sync(foreign, incoming)
	old := fetchAirportSyncTestRows(t, airport.ID)[0]
	if err := database.DB.Model(&models.Node{}).Where("id = ?", old.ID).UpdateColumns(map[string]any{
		"delay_status": "success", "delay_time": 80, "latency_check_at": time.Now().Format(time.DateTime),
	}).Error; err != nil {
		t.Fatal(err)
	}
	selection := models.SubcriptionNode{SubcriptionID: 1, NodeID: old.ID}
	if err := database.DB.Create(&selection).Error; err != nil {
		t.Fatal(err)
	}

	reporter := sync(airport, incoming)
	if rows := fetchAirportSyncTestRows(t, airport.ID); len(rows) != 1 || rows[0].ID != old.ID {
		t.Fatalf("a skipped upstream node must not displace eligible history: got %d nodes, task %v", len(rows), reporter.result)
	}
	if err := database.DB.First(&selection).Error; err != nil {
		t.Fatalf("downstream selection was lost: %v", err)
	}
}

func TestAirportSyncRetentionUsesSavedMatchWhenIncomingLinkConflicts(t *testing.T) {
	setupSubscriptionCountryBackfillTestDB(t)
	if err := models.SetSetting("cross_airport_dedup_enabled", "false"); err != nil {
		t.Fatal(err)
	}
	policy := models.DefaultAirportNodeRetention()
	policy.DelayMode = models.AirportRetentionPassed
	airport := &models.Airport{Name: "Local history", NodeRetention: policy}
	foreign := &models.Airport{Name: "Other airport"}
	for _, source := range []*models.Airport{airport, foreign} {
		if err := source.Add(); err != nil {
			t.Fatal(err)
		}
	}
	saved := protocol.Proxy{Type: "trojan", Name: "Saved name", Server: "matched.example.com", Port: 443, Password: "fixture"}
	incoming := saved
	incoming.Name = "Incoming name"
	missing := incoming
	missing.Server = "historical.example.com"
	duplicate := saved
	duplicate.Server = "duplicate.example.com"
	sync := func(source *models.Airport, upstream ...protocol.Proxy) {
		t.Helper()
		if _, err := scheduleClashToNodeLinks(t.Context(), source.ID, upstream, source.Name, nil, nil, false); err != nil {
			t.Fatal(err)
		}
	}
	sync(airport, saved, missing, duplicate)
	sync(foreign, incoming)
	before := fetchAirportSyncTestRows(t, airport.ID)
	if len(before) != 3 {
		t.Fatalf("seeded %d local nodes, want 3", len(before))
	}
	if err := database.DB.Model(&models.Node{}).Where("source_id = ?", airport.ID).UpdateColumns(map[string]any{
		"delay_status": "success", "delay_time": 80, "latency_check_at": time.Now().Format(time.DateTime),
	}).Error; err != nil {
		t.Fatal(err)
	}
	airport.DeduplicationRule = `{"mode":"protocol","protocolRules":{"trojan":["Name"]}}`
	if err := airport.Update(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := models.SetSetting("cross_airport_dedup_enabled", "true"); err != nil {
		t.Fatal(err)
	}

	sync(airport, incoming)
	after := fetchAirportSyncTestRows(t, airport.ID)
	if len(after) != 2 || after[0].ID != before[0].ID || after[0].LinkName != saved.Name || after[1].ID != before[1].ID {
		t.Fatalf("expected the saved match and history that only shares the rejected name, got %+v", after)
	}
}

func TestAirportSyncRetentionDeduplicatesHistoricalNodes(t *testing.T) {
	setupSubscriptionCountryBackfillTestDB(t)
	policy := models.DefaultAirportNodeRetention()
	policy.SpeedMode, policy.MaxAgeHours = models.AirportRetentionPassed, 0
	airport := &models.Airport{Name: "Deduplication", NodeRetention: policy, NodeNameUniquify: true}
	if err := airport.Add(); err != nil {
		t.Fatal(err)
	}
	first := protocol.Proxy{Type: "trojan", Name: "First alias", Server: "historical.example.com", Port: 443, Password: "fixture"}
	second := first
	second.Name = "Second alias"
	oldEndpoint := protocol.Proxy{Type: "trojan", Name: "Old credentials", Server: "current.example.com", Port: 443, Password: "old"}
	newEndpoint := oldEndpoint
	newEndpoint.Name, newEndpoint.Password = "New credentials", "new"
	if _, err := scheduleClashToNodeLinks(t.Context(), airport.ID, []protocol.Proxy{first, second, oldEndpoint}, airport.Name, nil, nil, false); err != nil {
		t.Fatal(err)
	}
	before := fetchAirportSyncTestRows(t, airport.ID)
	if len(before) != 3 {
		t.Fatalf("seeded %d nodes, want 3", len(before))
	}
	if err := database.DB.Model(&models.Node{}).Where("source_id = ?", airport.ID).
		UpdateColumns(map[string]any{"speed_status": "success", "speed": 8}).Error; err != nil {
		t.Fatal(err)
	}
	airport.DeduplicationRule = `{"mode":"protocol","protocolRules":{"trojan":["Hostname","Port"]}}`
	if err := airport.Update(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := scheduleClashToNodeLinks(t.Context(), airport.ID, []protocol.Proxy{newEndpoint}, airport.Name, nil, nil, false); err != nil {
		t.Fatal(err)
	}
	after := fetchAirportSyncTestRows(t, airport.ID)
	currentName := fmt.Sprintf("[A%d]%s", airport.ID, newEndpoint.Name)
	if len(after) != 2 || after[0].ID != before[0].ID || after[1].LinkName != currentName {
		t.Fatalf("want the oldest distinct historical node and the new endpoint, got %+v", after)
	}
	oldID := after[1].ID
	if err := database.DB.Model(&models.Node{}).Where("id = ?", oldID).
		UpdateColumns(map[string]any{"speed_status": "success", "speed": 8}).Error; err != nil {
		t.Fatal(err)
	}
	airport.DeduplicationRule = `{"mode":"protocol","protocolRules":{"trojan":["Name"]}}`
	if err := airport.Update(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	newEndpoint.Password = "rotated"
	if _, err := scheduleClashToNodeLinks(t.Context(), airport.ID, []protocol.Proxy{newEndpoint}, airport.Name, nil, nil, false); err != nil {
		t.Fatal(err)
	}
	if rows := fetchAirportSyncTestRows(t, airport.ID); len(rows) != 2 || rows[1].ID == oldID || rows[1].LinkName != currentName {
		t.Fatalf("stored and upstream names must use the same deduplication rule: %+v", rows)
	}
}

func BenchmarkAirportRetentionSelection(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			now := time.Now()
			reconstructed := make(map[int]string, n)
			matched := make(map[int]bool, n/2)
			existing := make([]models.Node, n)
			for i := range existing {
				id := i + 1
				hash := fmt.Sprintf("%064x", id)
				existing[i] = models.Node{ID: id, ContentHash: hash, DelayStatus: "success", DelayTime: 120, LatencyCheckAt: now.Format(time.DateTime)}
				reconstructed[id] = hash
				if i%2 == 0 {
					matched[id] = true
				}
			}
			airport := &models.Airport{NodeRetention: models.DefaultAirportNodeRetention()}
			airport.NodeRetention.DelayMode = models.AirportRetentionPassed
			input := &airportNodeRetentionInput{}
			b.ReportAllocs()
			for b.Loop() {
				retained, err := input.selectNodes(b.Context(), airport, existing, matched, nil, nil, reconstructed, false, now)
				if err != nil || len(retained) != n/2 {
					b.Fatalf("retained %d nodes, want %d: %v", len(retained), n/2, err)
				}
			}
		})
	}
}
