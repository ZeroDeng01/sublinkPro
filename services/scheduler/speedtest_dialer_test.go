package scheduler

import (
	"testing"

	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"
)

func TestResolveTestDialer(t *testing.T) {
	oldDB := database.DB
	db := testutil.OpenMemoryDB(t, "test_dialer")
	database.DB = db
	t.Cleanup(func() {
		database.DB = oldDB
		if oldDB != nil {
			_ = models.InitNodeCache()
		}
		testutil.CloseDB(t, db)
	})
	if err := db.AutoMigrate(&models.Node{}); err != nil {
		t.Fatal(err)
	}
	if err := models.InitNodeCache(); err != nil {
		t.Fatal(err)
	}
	front := models.Node{Name: "new-name", LinkName: "new-name", Link: "socks5://front.example:1080#new-name"}
	if err := front.Add(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name, mode, legacyName string
		id, nodeID             int
		airportID              int
		wantFront              bool
		wantFailure            bool
	}{
		{name: "no airport default", mode: models.NodeDialerInherit},
		{name: "name-only front", mode: models.NodeDialerShared, legacyName: front.Name, wantFront: true},
		{name: "node name overrides airport", mode: models.NodeDialerShared, legacyName: front.Name, airportID: 999, wantFront: true},
		{name: "inherited", mode: models.NodeDialerInherit, airportID: front.ID, wantFront: true},
		{name: "test only", mode: models.NodeDialerTestOnly, id: front.ID, wantFront: true},
		{name: "shared", mode: models.NodeDialerShared, id: front.ID, wantFront: true},
		{name: "explicit direct", mode: models.NodeDialerOff, airportID: front.ID},
		{name: "inherited self", mode: models.NodeDialerInherit, airportID: front.ID, nodeID: front.ID},
		{name: "missing inherited front", mode: models.NodeDialerInherit, airportID: 999, wantFailure: true},
		{name: "missing explicit front", mode: models.NodeDialerTestOnly, id: 999, airportID: front.ID, wantFailure: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := models.Node{ID: test.nodeID, DialerProxyMode: test.mode, DialerProxyNodeID: test.id, DialerProxyName: test.legacyName}
			got, err := resolveTestDialer(node, test.airportID)
			if (err != nil) != test.wantFailure {
				t.Fatalf("resolve error = %v, want error %v", err, test.wantFailure)
			}
			if test.wantFront && (got.Name != front.EffectiveName() || got.Link != front.Link) {
				t.Fatal("the selected node should be found by ID and use its current name and link")
			}
			if !test.wantFront && got.Link != "" {
				t.Fatal("an unexpected dialer was selected")
			}
		})
	}
}
