package models

import (
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"
)

func TestMigrateNodeDialerModesFromOldSchema(t *testing.T) {
	db := testutil.OpenMemoryDB(t, "node_dialer_mode_migration")
	t.Cleanup(func() { testutil.CloseDB(t, db) })
	if err := db.Exec("CREATE TABLE nodes (id integer PRIMARY KEY, dialer_proxy_name text, updated_at datetime)").Error; err != nil {
		t.Fatal(err)
	}
	oldTime := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := db.Exec("INSERT INTO nodes (id, dialer_proxy_name, updated_at) VALUES (1, ?, ?), (2, '', ?), (3, NULL, ?), (4, '', ?), (5, ?, ?)",
		"existing front", oldTime, oldTime, oldTime, oldTime, "policy group", oldTime).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Node{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&Node{}).Where("id = ?", 4).UpdateColumns(map[string]any{
		"dialer_proxy_mode": NodeDialerTestOnly, "dialer_proxy_node_id": 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&Node{}).Where("id = ?", 5).UpdateColumn("dialer_proxy_mode", "").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := migrateNodeDialerModes(db); err != nil {
			t.Fatal(err)
		}
	}
	var nodes []Node
	if err := db.Order("id").Find(&nodes).Error; err != nil {
		t.Fatal(err)
	}
	wantModes := []string{NodeDialerShared, NodeDialerInherit, NodeDialerInherit, NodeDialerTestOnly, NodeDialerShared}
	wantNames := []string{"existing front", "", "", "", "policy group"}
	if len(nodes) != len(wantModes) {
		t.Fatalf("migrated %d nodes, want %d", len(nodes), len(wantModes))
	}
	for i, node := range nodes {
		if node.DialerProxyMode != wantModes[i] || node.DialerProxyName != wantNames[i] || !node.UpdatedAt.Equal(oldTime) {
			t.Fatalf("node %d: mode %q, dialer %q, timestamp %v", node.ID, node.DialerProxyMode, node.DialerProxyName, node.UpdatedAt)
		}
	}
	if nodes[3].DialerProxyNodeID != 1 {
		t.Fatal("the already configured detection dialer must be retained")
	}
}

func TestLegacyBatchDialerUpdateKeepsTestOnly(t *testing.T) {
	setupNodeInfoBatchTestDB(t)
	front := createNodeForBatchUpdateTest(t, Node{Name: "front", LinkName: "front", Link: "socks5://front.example:1080#front"})
	target := createNodeForBatchUpdateTest(t, Node{Name: "target", Link: "socks5://target.example:1080#target", DialerProxyMode: NodeDialerTestOnly})
	shared := createNodeForBatchUpdateTest(t, Node{Name: "shared", Link: "socks5://shared.example:1080#shared", UpdatedAt: time.Unix(100, 0)})
	if err := BatchUpdateDialerProxy([]int{target.ID, shared.ID}, NodeDialerUpdate{Name: &front.Name}); err != nil {
		t.Fatal(err)
	}
	for _, load := range []func(int) Node{
		func(id int) Node {
			cached, _ := GetNodeByID(id)
			return *cached
		},
		func(id int) Node {
			var node Node
			if err := database.DB.First(&node, id).Error; err != nil {
				t.Fatal(err)
			}
			return node
		},
	} {
		stored := load(target.ID)
		if stored.DialerProxyMode != NodeDialerTestOnly || stored.DialerProxyNodeID != front.ID || stored.DialerProxyName != "" {
			t.Fatal("legacy batch update exposed a test-only dialer")
		}
		if load(shared.ID).SubscriptionDialerName() != front.Name {
			t.Fatal("legacy batch update did not set the shared dialer")
		}
	}
	mode := NodeDialerTestOnly
	if err := BatchUpdateDialerProxy([]int{shared.ID, front.ID}, NodeDialerUpdate{Mode: &mode, NodeID: &front.ID}); err == nil {
		t.Fatal("batch containing the chosen front should reject a self reference")
	}
	var stored Node
	if err := database.DB.First(&stored, shared.ID).Error; err != nil || stored.DialerProxyMode != NodeDialerShared {
		t.Fatalf("rejected batch applied a partial update: mode %q, error %v", stored.DialerProxyMode, err)
	}
	if !stored.UpdatedAt.After(shared.UpdatedAt) {
		t.Fatal("successful legacy batch update must still advance the database timestamp")
	}
	empty := ""
	if err := BatchUpdateDialerProxy([]int{target.ID, shared.ID}, NodeDialerUpdate{Name: &empty}); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{target.ID, shared.ID} {
		cached, ok := GetNodeByID(id)
		if !ok {
			t.Fatalf("node %d missing from cache", id)
		}
		var row Node
		if err := database.DB.First(&row, id).Error; err != nil {
			t.Fatal(err)
		}
		for _, node := range []*Node{cached, &row} {
			if node.DialerProxyMode != NodeDialerInherit || node.DialerProxyNodeID != 0 || node.DialerProxyName != "" {
				t.Fatalf("legacy clear left dialer settings for node %d", id)
			}
		}
	}
}

func TestSubscriptionScriptDoesNotSeeInternalDialer(t *testing.T) {
	nodes := []Node{{ID: 1, Name: "target", Link: "socks5://target.example:1080#target", DialerProxyMode: NodeDialerTestOnly, DialerProxyNodeID: 17}}
	PrepareSubscriptionDialers(nodes)
	scripts := []ScriptWithSort{{Script: Script{Content: `function filterNode(nodes) {
		const input = nodes[0];
		if (input.DialerProxyNodeID || input.DialerProxyMode || input.DialerProxyName) return [];
		const link = input.Link.replace('#target', '#renamed');
		return [{ID: input.ID, Link: link}, {Link: link}];
	}`}}}
	var sub Subcription
	result := sub.ApplyNodeFilterScripts(nodes, scripts, "clash")
	if len(result) != 2 || result[0].Link == nodes[0].Link || !result[0].OmitsSubscriptionDialer() || result[1].OmitsSubscriptionDialer() {
		t.Fatalf("script-generated nodes must inherit the dialer policy by ID only: %#v", result)
	}
}

func TestSubscriptionScriptSetsDialerForInheritingNode(t *testing.T) {
	nodes := []Node{{ID: 1, Name: "target", DialerProxyMode: NodeDialerInherit}}
	scripts := []ScriptWithSort{{Script: Script{Content: `function filterNode(nodes) {
		nodes[0].DialerProxyName = 'public group';
		return nodes;
	}`}}}
	var sub Subcription
	result := sub.ApplyNodeFilterScripts(nodes, scripts, "clash")
	if len(result) != 1 || result[0].SubscriptionDialerName() != "public group" {
		t.Fatalf("the script's public dialer should still apply: %#v", result)
	}
}
