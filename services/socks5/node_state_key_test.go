package socks5

import (
	"testing"

	"sublink/models"
)

func TestNodeStateKeySeparatesNodeIDsAndUnparseableLinks(t *testing.T) {
	node := models.Node{ID: 18001, Link: "trojan://fixture@edge.example.test:443#Edge"}
	other := node
	other.ID++
	if stateKey(node) == stateKey(other) {
		t.Fatal("distinct database nodes shared a gateway state key")
	}
	broken := models.Node{ID: node.ID, Link: "trojan://%invalid"}
	brokenKey := stateKey(broken)
	broken.Link = "trojan://%also-invalid"
	if brokenKey == stateKey(broken) || brokenKey == stateKey(node) {
		t.Fatal("invalid links shared another version's state key")
	}
}

func TestOutboundConfigCacheSlotReplacementPreservesStateIdentity(t *testing.T) {
	node := models.Node{ID: 18003, Link: "trojan://fixture@edge.example.test:443#Edge"}
	state := stateKey(node)
	health := newNodeHealth()
	health.recordProbeSuccess(node, 20)
	other := models.Node{ID: node.ID + maxCachedOutboundConfigs, Link: "trojan://fixture@backup.example.test:443#Backup"}
	_ = stateKey(other)
	if outboundVersionCached(node) {
		t.Fatal("old cache entry survived a slot replacement")
	}
	if ranked := health.rank([]models.Node{other, node}, true); len(ranked) != 2 || ranked[0].ID != node.ID || outboundVersionCached(node) {
		t.Fatal("observed link required reparsing after the shared cache entry was replaced")
	}
	if got := stateKey(node); got != state {
		t.Fatal("eviction changed the node's runtime state key")
	}
}

func TestHealthRankingSkipsConfigResolutionForUnobservedCandidates(t *testing.T) {
	observed := models.Node{ID: 18004, Link: "trojan://fixture@edge.example.test:443#Observed"}
	unobserved := models.Node{ID: 18005, Link: "trojan://fixture@backup.example.test:443#Unobserved"}
	health := newNodeHealth()
	health.recordProbeSuccess(observed, 20)
	ranked := health.rank([]models.Node{unobserved, observed}, true)
	if len(ranked) != 2 || ranked[0].ID != observed.ID {
		t.Fatal("known healthy candidate was not ranked first")
	}
	if outboundVersionCached(unobserved) {
		t.Fatal("ranking resolved an outbound configuration without any observation")
	}
}

func outboundVersionCached(node models.Node) bool {
	entry := gatewayOutboundConfigs[uint(node.ID)%maxCachedOutboundConfigs].Load()
	return entry != nil && entry.linkHash == rawLinkHash(node)
}
