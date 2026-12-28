package socks5

import (
	"errors"
	"math/rand"
	"sort"
	"strings"
	"sync"
	"time"

	"sublink/models"
)

const candidateUngroupedValue = "__ungrouped__"

type nodeHealthState struct {
	NodeID              int
	NodeName            string
	Status              string
	LatencyMs           int
	LastCheckedAt       time.Time
	LastSuccessAt       time.Time
	LastFailureAt       time.Time
	ConsecutiveFailures int
	CooldownUntil       time.Time
	LastError           string
	ExcludeFromRouting  bool
}

type nodeHealth struct {
	mu       sync.Mutex
	states   map[nodeStateKey]*nodeHealthState
	versions trackedNodeVersions
	now      func() time.Time
}

func newNodeHealth() *nodeHealth {
	return &nodeHealth{states: make(map[nodeStateKey]*nodeHealthState), versions: make(trackedNodeVersions), now: time.Now}
}

func (h *nodeHealth) stateLocked(key nodeStateKey, node models.Node) *nodeHealthState {
	state := h.states[key]
	if state == nil {
		state = &nodeHealthState{NodeID: node.ID, Status: "unknown"}
		h.states[key] = state
		h.versions.add(key.nodeID)
	}
	h.versions.remember(node, key)
	state.NodeName = node.EffectiveName()
	return state
}

func (h *nodeHealth) markChecking(node models.Node) {
	key := stateKey(node)
	h.mu.Lock()
	state := h.stateLocked(key, node)
	state.Status = "checking"
	h.mu.Unlock()
}

func (h *nodeHealth) retain(allowed map[int]nodeStateKey) {
	h.mu.Lock()
	for key := range h.states {
		if !stateAllowed(allowed, key) {
			delete(h.states, key)
			h.versions.remove(key.nodeID)
		}
	}
	h.mu.Unlock()
}

func (h *nodeHealth) recordFailure(node models.Node, cooldown time.Duration) {
	h.recordFailureReason(node, cooldown, "")
}

func (h *nodeHealth) recordFailureReason(node models.Node, cooldown time.Duration, reason string) {
	h.recordFailureState(node, cooldown, reason, false)
}

func (h *nodeHealth) recordProbeFailureReason(node models.Node, cooldown time.Duration, reason string) {
	h.recordFailureState(node, cooldown, reason, true)
}

func (h *nodeHealth) recordFailureState(node models.Node, cooldown time.Duration, reason string, excludeFromRouting bool) {
	key := stateKey(node)
	h.mu.Lock()
	now := h.now()
	state := h.stateLocked(key, node)
	state.Status = "unhealthy"
	state.LastCheckedAt = now
	state.LastFailureAt = now
	state.ConsecutiveFailures++
	state.LastError = sanitizeHealthError(reason)
	if excludeFromRouting {
		state.ExcludeFromRouting = true
	}
	if cooldown > 0 {
		backoff := cooldown
		for i := 1; i < state.ConsecutiveFailures && backoff < time.Hour; i++ {
			backoff *= 2
		}
		if backoff > time.Hour {
			backoff = time.Hour
		}
		state.CooldownUntil = now.Add(backoff)
	}
	h.mu.Unlock()
}

func (h *nodeHealth) recordSuccess(node models.Node) {
	key := stateKey(node)
	h.mu.Lock()
	now := h.now()
	state := h.stateLocked(key, node)
	state.Status = "healthy"
	state.LastCheckedAt = now
	state.LastSuccessAt = now
	state.ConsecutiveFailures = 0
	state.CooldownUntil = time.Time{}
	state.LastError = ""
	state.ExcludeFromRouting = false
	h.mu.Unlock()
}

func (h *nodeHealth) recordProbeSuccess(node models.Node, latency int) {
	key := stateKey(node)
	h.mu.Lock()
	now := h.now()
	state := h.stateLocked(key, node)
	state.Status = "healthy"
	state.LatencyMs = latency
	state.LastCheckedAt = now
	state.LastSuccessAt = now
	state.ConsecutiveFailures = 0
	state.CooldownUntil = time.Time{}
	state.LastError = ""
	state.ExcludeFromRouting = false
	h.mu.Unlock()
}

func (h *nodeHealth) routingMetrics(node models.Node) (int, int) {
	h.mu.Lock()
	key, tracked := h.versions.lookup(node)
	if key.config == "" {
		h.mu.Unlock()
		if !tracked {
			return 0, 0
		}
		key = stateKey(node)
		h.mu.Lock()
		h.versions.remember(node, key)
	}
	defer h.mu.Unlock()
	state := h.states[key]
	if state == nil {
		return 0, 0
	}
	return state.LatencyMs, state.ConsecutiveFailures
}

type rankedNode struct {
	status     string
	latencyMs  int
	excluded   bool
	originalAt int
}

func (h *nodeHealth) filter(nodes []models.Node) []models.Node {
	return h.rank(nodes, false)
}

func (h *nodeHealth) rank(nodes []models.Node, preferLatency bool) []models.Node {
	if len(nodes) == 0 {
		return nil
	}
	now := h.now()
	h.mu.Lock()
	if len(h.states) == 0 {
		h.mu.Unlock()
		return nodes
	}
	keys := newCandidateStateKeys(len(nodes))
	h.versions.collect(nodes, keys)
	h.mu.Unlock()
	changed := keys.resolve(nodes)
	h.mu.Lock()
	if changed {
		h.versions.rememberCandidates(nodes, keys)
	}
	available := make([]rankedNode, 0, len(nodes))
	var probeIndex int
	var probeAt time.Time
	for index := range nodes {
		candidate := rankedNode{status: "unknown", originalAt: index}
		if state := h.states[keys.values[index]]; state != nil {
			if until := state.CooldownUntil; until.After(now) {
				if probeAt.IsZero() || until.Before(probeAt) {
					probeIndex, probeAt = index, until
				}
				continue
			}
			state.CooldownUntil = time.Time{}
			candidate.status = state.Status
			candidate.latencyMs = state.LatencyMs
			candidate.excluded = state.ExcludeFromRouting
		}
		available = append(available, candidate)
	}
	h.mu.Unlock()
	if len(available) == 0 {
		// Avoid a permanently dead pool: when every node is cooling down, probe
		// the node whose cooldown expires first.
		return []models.Node{nodes[probeIndex]}
	}

	hasRoutable := false
	for _, candidate := range available {
		if !candidate.excluded {
			hasRoutable = true
			break
		}
	}
	if hasRoutable {
		filtered := available[:0]
		for _, candidate := range available {
			if !candidate.excluded {
				filtered = append(filtered, candidate)
			}
		}
		available = filtered
	}

	if preferLatency {
		sort.SliceStable(available, func(i, j int) bool {
			leftRank := healthCandidateRank(available[i])
			rightRank := healthCandidateRank(available[j])
			if leftRank != rightRank {
				return leftRank < rightRank
			}
			if leftRank == 0 && available[i].latencyMs != available[j].latencyMs {
				return available[i].latencyMs < available[j].latencyMs
			}
			return available[i].originalAt < available[j].originalAt
		})
	}

	result := make([]models.Node, 0, len(available))
	for _, candidate := range available {
		result = append(result, nodes[candidate.originalAt])
	}
	return result
}

func healthCandidateRank(candidate rankedNode) int {
	switch candidate.status {
	case "healthy":
		if candidate.latencyMs > 0 {
			return 0
		}
		return 1
	case "checking":
		if candidate.latencyMs > 0 {
			return 0
		}
		return 2
	case "unknown", "":
		return 2
	default:
		return 3
	}
}

type nodeRouter struct {
	health       *nodeHealth
	sticky       *stickySessionTable
	runtime      *nodeRuntimeTable
	randomIndex  func(int) int
	roundRobinMu sync.Mutex
	roundRobin   map[string]uint64
}

func newNodeRouter() *nodeRouter {
	return &nodeRouter{health: newNodeHealth(), sticky: newStickySessionTable(), runtime: newNodeRuntimeTable(), randomIndex: rand.Intn, roundRobin: make(map[string]uint64)}
}

func (r *nodeRouter) collectStateKeys(nodes []models.Node, keys candidateStateKeys) {
	r.health.mu.Lock()
	r.health.versions.collect(nodes, keys)
	r.health.mu.Unlock()
	r.runtime.mu.Lock()
	r.runtime.versions.collect(nodes, keys)
	r.runtime.mu.Unlock()
}

func (r *nodeRouter) rememberStateKeys(nodes []models.Node, keys candidateStateKeys) {
	r.health.mu.Lock()
	r.health.versions.rememberCandidates(nodes, keys)
	r.health.mu.Unlock()
	r.runtime.mu.Lock()
	r.runtime.versions.rememberCandidates(nodes, keys)
	r.runtime.mu.Unlock()
}

var listCandidateNodesFunc = listCandidateNodes

func (r *nodeRouter) candidates(cfg Config) ([]models.Node, error) {
	return r.candidatesFor(cfg, "")
}

func (r *nodeRouter) candidatesFor(cfg Config, stickyKey string) ([]models.Node, error) {
	return r.candidatesForScope(cfg, stickyKey, defaultProfileID)
}

func (r *nodeRouter) candidatesForScope(cfg Config, stickyKey, scope string) ([]models.Node, error) {
	nodes, err := listCandidateNodesFunc(cfg)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return nil, errors.New("no proxy nodes are available")
	}

	if cfg.Selection == "best" {
		nodes = r.health.rank(nodes, true)
	} else {
		nodes = r.health.filter(nodes)
	}

	stickyHit := false
	if cfg.StickySessionEnabled && stickyKey != "" && cfg.Selection != "specific" {
		nodes, stickyHit = r.sticky.promote(stickyKey, nodes)
	}

	switch cfg.Selection {
	case "smart":
		nodes = r.smartOrder(nodes, stickyHit, cfg.MaxAttempts)
	case "random":
		start := 0
		if stickyHit {
			start = 1
		}
		rand.Shuffle(len(nodes)-start, func(i, j int) {
			i += start
			j += start
			nodes[i], nodes[j] = nodes[j], nodes[i]
		})
	case "round_robin":
		if !stickyHit {
			start := r.nextRoundRobin(scope, len(nodes))
			nodes = append(append(make([]models.Node, 0, len(nodes)), nodes[start:]...), nodes[:start]...)
		}
	}
	if cfg.MaxAttempts < len(nodes) {
		nodes = nodes[:cfg.MaxAttempts]
	}
	return nodes, nil
}

func (r *nodeRouter) nextRoundRobin(scope string, count int) int {
	if count <= 0 {
		return 0
	}
	scope = strings.ToLower(strings.TrimSpace(scope))
	if scope == "" {
		scope = defaultProfileID
	}
	r.roundRobinMu.Lock()
	value := r.roundRobin[scope]
	r.roundRobin[scope] = value + 1
	r.roundRobinMu.Unlock()
	return int(value % uint64(count))
}

func (r *nodeRouter) smartOrder(nodes []models.Node, stickyHit bool, maxAttempts int) []models.Node {
	if len(nodes) < 2 {
		return nodes
	}
	if !stickyHit {
		count := len(nodes)
		left := r.randomIndex(count)
		right := r.randomIndex(count - 1)
		if right >= left {
			right++
		}
		if r.smartScore(nodes[right]) < r.smartScore(nodes[left]) {
			left = right
		}
		nodes[0], nodes[left] = nodes[left], nodes[0]
	}
	const fallbackStart = 1
	limit := maxAttempts
	if limit <= 0 || limit > len(nodes) {
		limit = len(nodes)
	}
	for position := fallbackStart; position < limit; position++ {
		best := position
		bestScore := r.smartScore(nodes[best])
		for candidate := position + 1; candidate < len(nodes); candidate++ {
			candidateScore := r.smartScore(nodes[candidate])
			if candidateScore < bestScore || candidateScore == bestScore && nodes[candidate].ID < nodes[best].ID {
				best = candidate
				bestScore = candidateScore
			}
		}
		nodes[position], nodes[best] = nodes[best], nodes[position]
	}
	return nodes
}

func (r *nodeRouter) smartScore(node models.Node) float64 {
	latency, failures := r.health.routingMetrics(node)
	if latency <= 0 {
		latency = node.DelayTime
	}
	if latency <= 0 {
		latency = 500
	}
	runtime := r.runtime.metrics(node)
	return float64(latency)*(1+float64(runtime.ActiveConnections)*0.5) + float64(failures)*100
}

func listCandidateNodes(cfg Config) ([]models.Node, error) {
	pool, err := newCandidatePool(cfg)
	if err != nil {
		return nil, err
	}
	var nodes []models.Node
	if pool.filter != nil && pool.filter.unrestricted() {
		nodes = make([]models.Node, 0, models.CachedNodeCount())
	}
	pool.visit(func(node models.Node) {
		nodes = append(nodes, node)
	})

	start := 0
	if pool.fixed != nil {
		start = 1
	}
	ordered := nodes[start:]
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	if cfg.Selection == "best" {
		if index := bestCandidateIndex(nodes); index > 0 {
			best := nodes[index]
			copy(nodes[1:index+1], nodes[:index])
			nodes[0] = best
		}
	}
	return nodes, nil
}

type candidatePool struct {
	fixed  *models.Node
	filter *candidateFilter
}

func newCandidatePool(cfg Config) (candidatePool, error) {
	var pool candidatePool
	if cfg.Selection == "specific" {
		specific, ok := models.GetNodeByID(cfg.NodeID)
		if !ok || strings.TrimSpace(specific.Link) == "" {
			return candidatePool{}, errors.New("configured SOCKS5 node was not found")
		}
		pool.fixed = specific
		if !cfg.SpecificFallback {
			return pool, nil
		}
	}
	filter := newCandidateFilter(cfg)
	pool.filter = &filter
	return pool, nil
}

func (p candidatePool) visit(visit func(models.Node)) {
	if p.fixed != nil {
		visit(*p.fixed)
	}
	if p.filter == nil {
		return
	}
	models.VisitCachedNodes(func(node models.Node) {
		if (p.fixed == nil || node.ID != p.fixed.ID) && p.filter.matches(node) {
			visit(node)
		}
	})
}

type candidateFilter struct {
	groups, sources, protocols, countries []string
	tags                                  map[string]struct{}
}

func newCandidateFilter(cfg Config) candidateFilter {
	tags := make(map[string]struct{}, len(cfg.CandidateTags))
	for _, tag := range cfg.CandidateTags {
		if tag = strings.TrimSpace(tag); tag != "" {
			tags[tag] = struct{}{}
		}
	}
	return candidateFilter{
		groups: cfg.CandidateGroups, sources: cfg.CandidateSources,
		protocols: cfg.CandidateProtocols, countries: cfg.CandidateCountries, tags: tags,
	}
}

func (f candidateFilter) unrestricted() bool {
	return len(f.groups)+len(f.sources)+len(f.protocols)+len(f.countries)+len(f.tags) == 0
}

func (f candidateFilter) matches(node models.Node) bool {
	if strings.TrimSpace(node.Link) == "" ||
		!matchesCandidateGroup(node.Group, f.groups) ||
		!matchesCandidateSource(node.Source, f.sources) ||
		!matchesCandidateValue(node.Protocol, f.protocols) ||
		!matchesCandidateValue(node.LinkCountry, f.countries) {
		return false
	}
	if len(f.tags) == 0 {
		return true
	}
	for tag := range strings.SplitSeq(node.Tags, ",") {
		if _, ok := f.tags[strings.TrimSpace(tag)]; ok {
			return true
		}
	}
	return false
}

func matchesCandidateGroup(group string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if (strings.EqualFold(candidate, candidateUngroupedValue) || candidate == "未分组") && strings.TrimSpace(group) == "" {
			return true
		}
		if strings.EqualFold(group, candidate) {
			return true
		}
	}
	return false
}

func matchesCandidateSource(source string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if (candidate == "手动添加" || strings.EqualFold(candidate, "manual")) && (strings.TrimSpace(source) == "" || strings.EqualFold(source, "manual")) {
			return true
		}
		if strings.EqualFold(source, candidate) {
			return true
		}
	}
	return false
}

func matchesCandidateValue(value string, allowed []string) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if strings.EqualFold(value, candidate) {
			return true
		}
	}
	return false
}

func bestCandidateIndex(nodes []models.Node) int {
	best := -1
	for index, node := range nodes {
		if node.DelayTime <= 0 || node.Speed <= 0 {
			continue
		}
		if best < 0 || node.DelayTime < nodes[best].DelayTime {
			best = index
		}
	}
	return best
}
