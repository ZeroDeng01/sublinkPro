package socks5

import (
	"context"
	"errors"
	"fmt"
	"net"
	"reflect"
	"testing"
	"time"

	"sublink/models"
)

func TestStickySessionTablePromotesAndExpiresLease(t *testing.T) {
	table := newStickySessionTable()
	now := time.Unix(100, 0)
	table.now = func() time.Time { return now }
	nodes := []models.Node{{ID: 1, Link: "a"}, {ID: 2, Link: "b"}}
	table.bind("client_ip:127.0.0.1", nodes[1], 30*time.Second)

	promoted, hit := table.promote("client_ip:127.0.0.1", nodes)
	if !hit || !reflect.DeepEqual([]int{promoted[0].ID, promoted[1].ID}, []int{2, 1}) {
		t.Fatalf("sticky lease was not promoted: hit=%v nodes=%+v", hit, promoted)
	}

	now = now.Add(31 * time.Second)
	promoted, hit = table.promote("client_ip:127.0.0.1", nodes)
	if hit || !reflect.DeepEqual(promoted, nodes) {
		t.Fatalf("expired sticky lease was reused: hit=%v nodes=%+v", hit, promoted)
	}
}

func TestStickySessionRefreshAtCapacityDoesNotEvictAnotherLease(t *testing.T) {
	table := newStickySessionTable()
	now := time.Unix(100, 0)
	table.now = func() time.Time { return now }
	node := models.Node{ID: 1, Link: "a"}
	for index := 0; index < maxStickySessionLeases; index++ {
		table.leases[fmt.Sprintf("client_ip:%d", index)] = stickySessionLease{nodeKey: adapterKey(node), expiresAt: now.Add(time.Hour)}
	}
	table.bind("client_ip:0", node, 2*time.Hour)
	if len(table.leases) != maxStickySessionLeases {
		t.Fatalf("refresh changed lease count: %d", len(table.leases))
	}
	if _, ok := table.leases["client_ip:1"]; !ok {
		t.Fatal("refresh evicted another lease")
	}
}

func TestStickySessionLeaseInvalidatesWhenNodeLinkChanges(t *testing.T) {
	table := newStickySessionTable()
	table.bind("client_ip:127.0.0.1", models.Node{ID: 1, Link: "a"}, time.Minute)
	nodes := []models.Node{{ID: 1, Link: "changed"}, {ID: 2, Link: "b"}}
	promoted, hit := table.promote("client_ip:127.0.0.1", nodes)
	if hit || promoted[0].ID != 1 {
		t.Fatalf("link-changed lease was reused: hit=%v nodes=%+v", hit, promoted)
	}
	if _, exists := table.leases["client_ip:127.0.0.1"]; exists {
		t.Fatal("link-changed lease was not removed")
	}
}

func TestNodeRouterStickyRoundRobinDoesNotAdvanceOnLeaseHit(t *testing.T) {
	nodes := []models.Node{{ID: 1, Link: "a"}, {ID: 2, Link: "b"}, {ID: 3, Link: "c"}}
	withCandidateNodes(t, nodes)
	router := newNodeRouter()
	cfg := Config{Selection: "round_robin", MaxAttempts: 3, StickySessionEnabled: true, StickySessionMode: "client_ip", StickySessionTTLSeconds: 1800}
	key := "client_ip:127.0.0.1"

	first, err := router.candidatesFor(cfg, key)
	if err != nil {
		t.Fatal(err)
	}
	router.sticky.bind(key, first[0], 30*time.Minute)
	second, err := router.candidatesFor(cfg, key)
	if err != nil {
		t.Fatal(err)
	}
	third, err := router.candidatesFor(cfg, "client_ip:127.0.0.2")
	if err != nil {
		t.Fatal(err)
	}
	if first[0].ID != 1 || second[0].ID != 1 || third[0].ID != 2 {
		t.Fatalf("unexpected sticky rotation: first=%v second=%v third=%v", first, second, third)
	}
}

func TestNodeRouterStickyLeaseRespectsHealthExclusion(t *testing.T) {
	nodes := []models.Node{{ID: 1, Link: "a"}, {ID: 2, Link: "b"}}
	withCandidateNodes(t, nodes)
	router := newNodeRouter()
	cfg := Config{Selection: "round_robin", MaxAttempts: 2, StickySessionEnabled: true, StickySessionMode: "client_ip", StickySessionTTLSeconds: 1800}
	key := "client_ip:127.0.0.1"
	router.sticky.bind(key, nodes[0], 30*time.Minute)
	router.health.recordProbeFailureReason(nodes[0], 0, "probe failed")

	candidates, err := router.candidatesFor(cfg, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(candidates) == 0 || candidates[0].ID != 2 {
		t.Fatalf("excluded sticky node remained first: %+v", candidates)
	}
}

func TestStickySessionKeyModes(t *testing.T) {
	cfg := Config{StickySessionEnabled: true, StickySessionMode: "client_ip", Selection: "best"}
	if got := stickySessionKey(cfg, "192.0.2.10", "alice"); got != "client_ip:192.0.2.10" {
		t.Fatalf("client IP key = %q", got)
	}
	cfg.StickySessionMode = "username"
	if got := stickySessionKey(cfg, "192.0.2.10", "alice"); got != "username:alice" {
		t.Fatalf("username key = %q", got)
	}
	cfg.Selection = "specific"
	if got := stickySessionKey(cfg, "192.0.2.10", "alice"); got != "" {
		t.Fatalf("specific selection should not create sticky key: %q", got)
	}
}

func TestDestinationStickySessionRefreshesExpiresAndFallsBack(t *testing.T) {
	withCandidateNodes(t, []models.Node{{ID: 1, Link: "a"}, {ID: 2, Link: "b"}})
	var dialedNodes []int
	failNode := 0
	server, err := NewServer(Config{
		Selection: "round_robin", MaxAttempts: 2, StickySessionEnabled: true,
		StickySessionMode: stickySessionModeTargetHost, StickySessionTTLSeconds: 60,
	}, func(_ context.Context, node models.Node, _ string, _ uint16) (net.Conn, error) {
		dialedNodes = append(dialedNodes, node.ID)
		if node.ID == failNode {
			return nil, errors.New("node unavailable")
		}
		upstream, peer := net.Pipe()
		_ = peer.Close()
		return upstream, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	now := time.Unix(100, 0)
	server.router.sticky.now = func() time.Time { return now }

	for _, step := range []struct {
		advance  time.Duration
		failNode int
		want     []int
	}{
		{0, 0, []int{1}},
		{45 * time.Second, 0, []int{1}},
		{16 * time.Second, 0, []int{1}},
		{61 * time.Second, 0, []int{2}},
		{0, 2, []int{2, 1}},
		{0, 0, []int{1}},
	} {
		now = now.Add(step.advance)
		failNode = step.failNode
		dialedNodes = nil
		session := &connectionInfo{ClientAddress: "192.0.2.10"}
		upstream, release, err := server.dialTarget(t.Context(), session, defaultRoutingIdentity(), "example.com", 443, ProtocolSOCKS5)
		if err != nil {
			t.Fatal(err)
		}
		release()
		_ = upstream.Close()
		if !reflect.DeepEqual(dialedNodes, step.want) {
			t.Fatalf("dials at %s = %v, want %v", now, dialedNodes, step.want)
		}
	}
}

func TestDestinationStickySessionSerializesFirstBinding(t *testing.T) {
	table := newStickySessionTable()
	const key = "profile:default:target_host:example.com"
	finish, err := table.awaitBinding(t.Context(), key)
	if err != nil || finish == nil {
		t.Fatalf("first request did not acquire the unbound target: %v", err)
	}
	defer finish()

	ctx, cancel := context.WithCancel(t.Context())
	waiting := make(chan error, 1)
	go func() {
		// A different target can start while the first dial is in progress.
		otherFinish, err := table.awaitBinding(ctx, "profile:default:target_host:other.example.com")
		if err != nil {
			waiting <- err
			return
		}
		otherFinish()
		waiting <- nil
	}()
	select {
	case err := <-waiting:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		cancel()
		t.Fatal("unrelated target waited for first binding")
	}
	defer cancel()

	go func() {
		unexpectedFinish, err := table.awaitBinding(ctx, key)
		if unexpectedFinish != nil {
			unexpectedFinish()
			err = errors.New("second request acquired the same unbound target")
		}
		waiting <- err
	}()
	select {
	case err := <-waiting:
		t.Fatalf("second request returned before first binding: %v", err)
	case <-time.After(20 * time.Millisecond):
	}

	table.bind(key, models.Node{ID: 1, Link: "a"}, time.Minute)
	// New requests should take the existing lease without waiting for cleanup.
	if existingFinish, err := table.awaitBinding(t.Context(), key); err != nil || existingFinish != nil {
		t.Fatalf("bound target did not allow parallel dials: %v", err)
	}
	cancel()
	if err := <-waiting; !errors.Is(err, context.Canceled) {
		t.Fatalf("waiting request returned %v, want cancellation", err)
	}
}
