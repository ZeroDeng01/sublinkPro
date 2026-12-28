package socks5

import (
	"sort"
	"sync"
	"time"

	"sublink/models"
)

const maxNodeRuntimeEntries = 10000

type nodeRuntimeState struct {
	ActiveConnections     int
	SuccessfulConnections uint64
	FailedConnections     uint64
	LastSelectedAt        time.Time
}

type nodeRuntimeTable struct {
	mu       sync.Mutex
	states   map[nodeStateKey]*nodeRuntimeState
	versions trackedNodeVersions
	now      func() time.Time
}

func newNodeRuntimeTable() *nodeRuntimeTable {
	return &nodeRuntimeTable{states: make(map[nodeStateKey]*nodeRuntimeState), versions: make(trackedNodeVersions), now: time.Now}
}

func (t *nodeRuntimeTable) stateLocked(node models.Node, key nodeStateKey) *nodeRuntimeState {
	state := t.states[key]
	if state == nil {
		if len(t.states) >= maxNodeRuntimeEntries && !t.evictIdleLocked() {
			return nil
		}
		state = &nodeRuntimeState{}
		t.states[key] = state
		t.versions.add(key.nodeID)
	}
	t.versions.remember(node, key)
	return state
}

func (t *nodeRuntimeTable) start(node models.Node) func() {
	key := stateKey(node)
	t.mu.Lock()
	state := t.stateLocked(node, key)
	if state == nil {
		t.mu.Unlock()
		return func() {}
	}
	state.ActiveConnections++
	state.SuccessfulConnections++
	state.LastSelectedAt = t.now()
	t.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			t.mu.Lock()
			state.ActiveConnections--
			t.mu.Unlock()
		})
	}
}

func (t *nodeRuntimeTable) recordFailure(node models.Node) {
	key := stateKey(node)
	t.mu.Lock()
	state := t.stateLocked(node, key)
	if state != nil {
		state.FailedConnections++
	}
	t.mu.Unlock()
}

func (t *nodeRuntimeTable) metrics(node models.Node) nodeRuntimeState {
	t.mu.Lock()
	key, tracked := t.versions.lookup(node)
	if key.config == "" {
		t.mu.Unlock()
		if !tracked {
			return nodeRuntimeState{}
		}
		key = stateKey(node)
		t.mu.Lock()
		t.versions.remember(node, key)
	}
	defer t.mu.Unlock()
	state := t.states[key]
	if state == nil {
		return nodeRuntimeState{}
	}
	return *state
}

func (t *nodeRuntimeTable) snapshot(keys []nodeStateKey) map[nodeStateKey]nodeRuntimeState {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.states) == 0 {
		return nil
	}
	result := make(map[nodeStateKey]nodeRuntimeState, min(len(keys), len(t.states)))
	for _, key := range keys {
		if state := t.states[key]; state != nil {
			result[key] = *state
		}
	}
	return result
}

func (t *nodeRuntimeTable) reset() {
	t.mu.Lock()
	for key, state := range t.states {
		if state.ActiveConnections == 0 {
			delete(t.states, key)
			t.versions.remove(key.nodeID)
			continue
		}
		state.SuccessfulConnections = 0
		state.FailedConnections = 0
		state.LastSelectedAt = time.Time{}
	}
	t.mu.Unlock()
}

func (t *nodeRuntimeTable) retain(allowed map[int]nodeStateKey) {
	t.mu.Lock()
	for key, state := range t.states {
		if state.ActiveConnections == 0 && !stateAllowed(allowed, key) {
			delete(t.states, key)
			t.versions.remove(key.nodeID)
		}
	}
	t.mu.Unlock()
}

func (t *nodeRuntimeTable) evictIdleLocked() bool {
	type candidate struct {
		key      nodeStateKey
		selected time.Time
	}
	candidates := make([]candidate, 0, len(t.states))
	for key, state := range t.states {
		if state.ActiveConnections == 0 {
			candidates = append(candidates, candidate{key: key, selected: state.LastSelectedAt})
		}
	}
	if len(candidates) == 0 {
		return false
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].selected.Before(candidates[j].selected) })
	delete(t.states, candidates[0].key)
	t.versions.remove(candidates[0].key.nodeID)
	return true
}
