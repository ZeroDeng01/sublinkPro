package socks5

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"

	"sublink/models"
)

const maxStickySessionLeases = 10000

type stickySessionLease struct {
	nodeKey   nodeStateKey
	expiresAt time.Time
}

type stickySessionTable struct {
	mu      sync.Mutex
	leases  map[string]stickySessionLease
	pending map[string]chan struct{}
	now     func() time.Time
}

func newStickySessionTable() *stickySessionTable {
	return &stickySessionTable{leases: make(map[string]stickySessionLease), pending: make(map[string]chan struct{}), now: time.Now}
}

// awaitBinding lets one request choose the first node for a target. Requests
// with an existing lease can dial in parallel, as can requests for other targets.
func (t *stickySessionTable) awaitBinding(ctx context.Context, key string) (func(), error) {
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		t.mu.Lock()
		if t.leases[key].expiresAt.After(t.now()) {
			t.mu.Unlock()
			return nil, nil
		}
		pending, exists := t.pending[key]
		if !exists {
			pending = make(chan struct{})
			t.pending[key] = pending
			t.mu.Unlock()
			return func() {
				t.mu.Lock()
				delete(t.pending, key)
				close(pending)
				t.mu.Unlock()
			}, nil
		}
		t.mu.Unlock()
		select {
		case <-pending:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (t *stickySessionTable) promote(key string, nodes []models.Node) ([]models.Node, bool) {
	if key == "" || len(nodes) == 0 {
		return nodes, false
	}
	now := t.now()
	t.mu.Lock()
	lease, ok := t.leases[key]
	if ok && !lease.expiresAt.After(now) {
		delete(t.leases, key)
		ok = false
	}
	t.mu.Unlock()
	if !ok {
		return nodes, false
	}

	for index, node := range nodes {
		if node.ID != lease.nodeKey.nodeID || stateKey(node) != lease.nodeKey {
			continue
		}
		if index == 0 {
			return nodes, true
		}
		promoted := make([]models.Node, 0, len(nodes))
		promoted = append(promoted, node)
		promoted = append(promoted, nodes[:index]...)
		promoted = append(promoted, nodes[index+1:]...)
		return promoted, true
	}

	t.mu.Lock()
	if t.leases[key] == lease {
		delete(t.leases, key)
	}
	t.mu.Unlock()
	return nodes, false
}

func (t *stickySessionTable) bind(key string, node models.Node, ttl time.Duration) {
	if key == "" || ttl <= 0 {
		return
	}
	nodeKey := stateKey(node)
	now := t.now()
	t.mu.Lock()
	_, refreshing := t.leases[key]
	if !refreshing && len(t.leases) >= maxStickySessionLeases {
		t.pruneLocked(now)
	}
	if !refreshing && len(t.leases) >= maxStickySessionLeases {
		var oldestKey string
		var oldestExpiry time.Time
		for candidateKey, lease := range t.leases {
			if oldestExpiry.IsZero() || lease.expiresAt.Before(oldestExpiry) {
				oldestKey = candidateKey
				oldestExpiry = lease.expiresAt
			}
		}
		delete(t.leases, oldestKey)
	}
	t.leases[key] = stickySessionLease{nodeKey: nodeKey, expiresAt: now.Add(ttl)}
	t.mu.Unlock()
}

func (t *stickySessionTable) remove(key string) {
	if key == "" {
		return
	}
	t.mu.Lock()
	delete(t.leases, key)
	t.mu.Unlock()
}

func (t *stickySessionTable) pruneLocked(now time.Time) {
	for key, lease := range t.leases {
		if !lease.expiresAt.After(now) {
			delete(t.leases, key)
		}
	}
}

func stickySessionKey(cfg Config, clientAddress, username string) string {
	if !cfg.StickySessionEnabled || cfg.Selection == "specific" {
		return ""
	}
	switch cfg.StickySessionMode {
	case "username":
		if username == "" {
			return ""
		}
		return "username:" + username
	default:
		if clientAddress == "" {
			return ""
		}
		return "client_ip:" + clientAddress
	}
}

func targetHostStickyKey(profileID, host string) string {
	host = strings.TrimSuffix(host, ".")
	if host == "" || len(host) > 253 {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		host = ip.String()
	} else {
		host = strings.ToLower(host)
	}
	return "profile:" + profileID + ":target_host:" + host
}
