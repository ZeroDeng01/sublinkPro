package socks5

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"sublink/models"
)

const (
	defaultRoutingSnapshotPageSize = 25
	maxRoutingSnapshotPageSize     = 100
)

type RoutingSnapshotQuery struct {
	ListenerID  string
	AllProfiles bool
	ProfileID   string
	Keyword     string
	Status      string
	SortBy      string
	SortOrder   string
	Page        int
	PageSize    int
}

type NodeRoutingSnapshot struct {
	HealthListenerID      string     `json:"healthListenerId,omitempty"`
	ProfileID             string     `json:"profileId"`
	ProfileName           string     `json:"profileName"`
	NodeID                int        `json:"nodeId"`
	NodeName              string     `json:"nodeName"`
	Group                 string     `json:"group,omitempty"`
	Source                string     `json:"source,omitempty"`
	Protocol              string     `json:"protocol,omitempty"`
	Country               string     `json:"country,omitempty"`
	Status                string     `json:"status"`
	LatencyMs             int        `json:"latencyMs"`
	LatencySource         string     `json:"latencySource"`
	ActiveConnections     int        `json:"activeConnections"`
	SuccessfulConnections uint64     `json:"successfulConnections"`
	FailedConnections     uint64     `json:"failedConnections"`
	ConsecutiveFailures   int        `json:"consecutiveFailures"`
	SmartScore            float64    `json:"smartScore"`
	LastSelectedAt        *time.Time `json:"lastSelectedAt,omitempty"`
	CooldownUntil         *time.Time `json:"cooldownUntil,omitempty"`
	LastError             string     `json:"lastError,omitempty"`
	ExcludedFromRouting   bool       `json:"excludedFromRouting"`
}

type RoutingSnapshotSummary struct {
	TotalNodes            int    `json:"totalNodes"`
	HealthyNodes          int    `json:"healthyNodes"`
	UnhealthyNodes        int    `json:"unhealthyNodes"`
	CheckingNodes         int    `json:"checkingNodes"`
	UnknownNodes          int    `json:"unknownNodes"`
	CoolingNodes          int    `json:"coolingNodes"`
	ActiveNodes           int    `json:"activeNodes"`
	ActiveConnections     int    `json:"activeConnections"`
	SuccessfulConnections uint64 `json:"successfulConnections"`
	FailedConnections     uint64 `json:"failedConnections"`
}

type RoutingSnapshotPage struct {
	ProfileID    string                 `json:"profileId"`
	ProfileName  string                 `json:"profileName"`
	ProbeRunning bool                   `json:"probeRunning"`
	Items        []NodeRoutingSnapshot  `json:"items"`
	Total        int                    `json:"total"`
	Page         int                    `json:"page"`
	PageSize     int                    `json:"pageSize"`
	TotalPages   int                    `json:"totalPages"`
	Summary      RoutingSnapshotSummary `json:"summary"`
}

func emptyRoutingSnapshot(query RoutingSnapshotQuery) RoutingSnapshotPage {
	query = normalizeRoutingSnapshotQuery(query)
	return RoutingSnapshotPage{Items: []NodeRoutingSnapshot{}, Page: query.Page, PageSize: query.PageSize}
}

func normalizeRoutingSnapshotQuery(query RoutingSnapshotQuery) RoutingSnapshotQuery {
	query.ProfileID = strings.ToLower(strings.TrimSpace(query.ProfileID))
	if query.ProfileID == "" {
		query.ProfileID = defaultProfileID
	}
	query.Keyword = strings.TrimSpace(query.Keyword)
	query.Status = strings.ToLower(strings.TrimSpace(query.Status))
	query.SortBy = strings.TrimSpace(query.SortBy)
	query.SortOrder = strings.ToLower(strings.TrimSpace(query.SortOrder))
	if query.Page < 1 {
		query.Page = 1
	}
	if query.PageSize < 1 {
		query.PageSize = defaultRoutingSnapshotPageSize
	} else if query.PageSize > maxRoutingSnapshotPageSize {
		query.PageSize = maxRoutingSnapshotPageSize
	}
	if query.SortBy == "" {
		query.SortBy = "smartScore"
	}
	if query.SortOrder != "desc" {
		query.SortOrder = "asc"
	}
	return query
}

func (s *Server) RoutingSnapshot(query RoutingSnapshotQuery) (RoutingSnapshotPage, error) {
	return routingSnapshot(query, []*Server{s})
}

func routingSnapshot(query RoutingSnapshotQuery, servers []*Server) (RoutingSnapshotPage, error) {
	query = normalizeRoutingSnapshotQuery(query)
	if len(servers) == 0 {
		return emptyRoutingSnapshot(query), nil
	}
	var profile RoutingProfile
	var nodes []models.Node
	var err error
	if query.AllProfiles {
		nodes = servers[0].profiles.monitoringCandidates()
	} else {
		profile, nodes, err = servers[0].candidateNodesForProfile(query.ProfileID)
	}
	if err != nil {
		return emptyRoutingSnapshot(query), err
	}

	keys := newCandidateStateKeys(len(nodes))
	for _, server := range servers {
		server.router.collectStateKeys(nodes, keys)
	}
	changed := keys.resolve(nodes)
	runtimes := make([]map[nodeStateKey]nodeRuntimeState, 0, len(servers))
	health := make([]map[nodeStateKey]nodeHealthState, 0, len(servers))
	probeRunning := false
	for _, server := range servers {
		if changed {
			server.router.rememberStateKeys(nodes, keys)
		}
		runtimes = append(runtimes, server.router.runtime.snapshot(keys.values))
		health = append(health, server.routingHealthStates(keys.values))
		probeRunning = probeRunning || server.probeSchedule().Running
	}
	now := servers[0].router.health.now()
	keyword := strings.ToLower(query.Keyword)
	var items []NodeRoutingSnapshot
	if keyword == "" && (query.Status == "" || query.Status == "all") {
		items = make([]NodeRoutingSnapshot, 0, len(nodes))
	}
	summary := RoutingSnapshotSummary{TotalNodes: len(nodes)}
	for index, node := range nodes {
		key := keys.values[index]
		var totals nodeRuntimeState
		var source int
		for index, states := range runtimes {
			state := states[key]
			totals.ActiveConnections += state.ActiveConnections
			totals.SuccessfulConnections += state.SuccessfulConnections
			totals.FailedConnections += state.FailedConnections
			if state.LastSelectedAt.After(totals.LastSelectedAt) {
				totals.LastSelectedAt = state.LastSelectedAt
			}
			if preferMonitoringHealth(health[index][key], health[source][key], now) {
				source = index
			}
		}
		item := buildNodeRoutingSnapshot(profile, node, health[source][key], runtimes[source][key], now)
		if health[source][key].NodeID != 0 {
			item.HealthListenerID = servers[source].listenerID
		}
		item.ActiveConnections = totals.ActiveConnections
		item.SuccessfulConnections = totals.SuccessfulConnections
		item.FailedConnections = totals.FailedConnections
		item.LastSelectedAt = timePointer(totals.LastSelectedAt)
		accumulateRoutingSummary(&summary, item)
		if matchesRoutingSnapshot(item, keyword, query.Status) {
			items = append(items, item)
		}
	}

	sortRoutingSnapshots(items, query.SortBy, query.SortOrder)
	total := len(items)
	totalPages := 0
	if total > 0 {
		totalPages = (total + query.PageSize - 1) / query.PageSize
		if query.Page > totalPages {
			query.Page = totalPages
		}
	}
	start := (query.Page - 1) * query.PageSize
	if start > total {
		start = total
	}
	end := start + query.PageSize
	if end > total {
		end = total
	}
	pageItems := append([]NodeRoutingSnapshot(nil), items[start:end]...)
	return RoutingSnapshotPage{
		ProfileID: profile.ID, ProfileName: profile.Name, ProbeRunning: probeRunning,
		Items: pageItems, Total: total, Page: query.Page, PageSize: query.PageSize,
		TotalPages: totalPages, Summary: summary,
	}, nil
}

func (s *Server) routingHealthStates(keys []nodeStateKey) map[nodeStateKey]nodeHealthState {
	health := s.router.health
	health.mu.Lock()
	defer health.mu.Unlock()
	if len(health.states) == 0 {
		return nil
	}
	states := make(map[nodeStateKey]nodeHealthState, min(len(keys), len(health.states)))
	for _, key := range keys {
		if state := health.states[key]; state != nil {
			states[key] = *state
		}
	}
	return states
}

func buildNodeRoutingSnapshot(profile RoutingProfile, node models.Node, health nodeHealthState, runtime nodeRuntimeState, now time.Time) NodeRoutingSnapshot {
	status := health.Status
	if status == "" {
		status = "unknown"
	}
	latency := health.LatencyMs
	latencySource := "probe"
	if latency <= 0 {
		latency = node.DelayTime
		latencySource = "stored"
	}
	if latency <= 0 {
		latency = 500
		latencySource = "fallback"
	}
	cooldownUntil := timePointer(health.CooldownUntil)
	if cooldownUntil != nil && !cooldownUntil.After(now) {
		cooldownUntil = nil
	}
	if cooldownUntil != nil {
		status = "cooling"
	}
	return NodeRoutingSnapshot{
		ProfileID: profile.ID, ProfileName: profile.Name,
		NodeID: node.ID, NodeName: node.EffectiveName(), Group: node.Group, Source: node.Source,
		Protocol: node.Protocol, Country: node.LinkCountry, Status: status, LatencyMs: latency,
		LatencySource: latencySource, ActiveConnections: runtime.ActiveConnections,
		SuccessfulConnections: runtime.SuccessfulConnections, FailedConnections: runtime.FailedConnections,
		ConsecutiveFailures: health.ConsecutiveFailures,
		SmartScore:          float64(latency)*(1+float64(runtime.ActiveConnections)*0.5) + float64(health.ConsecutiveFailures)*100,
		LastSelectedAt:      timePointer(runtime.LastSelectedAt), CooldownUntil: cooldownUntil,
		LastError: health.LastError, ExcludedFromRouting: health.ExcludeFromRouting,
	}
}

func accumulateRoutingSummary(summary *RoutingSnapshotSummary, item NodeRoutingSnapshot) {
	switch item.Status {
	case "healthy":
		summary.HealthyNodes++
	case "unhealthy":
		summary.UnhealthyNodes++
	case "checking":
		summary.CheckingNodes++
	case "cooling":
		summary.CoolingNodes++
	default:
		summary.UnknownNodes++
	}
	if item.ActiveConnections > 0 {
		summary.ActiveNodes++
	}
	summary.ActiveConnections += item.ActiveConnections
	summary.SuccessfulConnections += item.SuccessfulConnections
	summary.FailedConnections += item.FailedConnections
}

func matchesRoutingSnapshot(item NodeRoutingSnapshot, keyword, status string) bool {
	if status != "" && status != "all" && item.Status != status {
		return false
	}
	if keyword == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		item.ProfileID, item.ProfileName, item.NodeName, strconv.Itoa(item.NodeID), item.Group, item.Source, item.Protocol, item.Country,
	}, " "))
	return strings.Contains(haystack, keyword)
}

func sortRoutingSnapshots(items []NodeRoutingSnapshot, sortBy, sortOrder string) {
	descending := sortOrder == "desc"
	sort.SliceStable(items, func(i, j int) bool {
		comparison := compareRoutingSnapshots(items[i], items[j], sortBy)
		if comparison == 0 {
			comparison = strings.Compare(strings.ToLower(items[i].NodeName), strings.ToLower(items[j].NodeName))
		}
		if comparison == 0 {
			comparison = compareInt(items[i].NodeID, items[j].NodeID)
		}
		if descending {
			return comparison > 0
		}
		return comparison < 0
	})
}

func compareRoutingSnapshots(left, right NodeRoutingSnapshot, sortBy string) int {
	switch sortBy {
	case "nodeName":
		return strings.Compare(strings.ToLower(left.NodeName), strings.ToLower(right.NodeName))
	case "status":
		return strings.Compare(left.Status, right.Status)
	case "latencyMs":
		return compareInt(left.LatencyMs, right.LatencyMs)
	case "activeConnections":
		return compareInt(left.ActiveConnections, right.ActiveConnections)
	case "successfulConnections":
		return compareUint64(left.SuccessfulConnections, right.SuccessfulConnections)
	case "failedConnections":
		return compareUint64(left.FailedConnections, right.FailedConnections)
	case "consecutiveFailures":
		return compareInt(left.ConsecutiveFailures, right.ConsecutiveFailures)
	case "lastSelectedAt":
		return compareTimes(left.LastSelectedAt, right.LastSelectedAt)
	default:
		if left.SmartScore < right.SmartScore {
			return -1
		}
		if left.SmartScore > right.SmartScore {
			return 1
		}
		return 0
	}
}

func compareInt(left, right int) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func compareUint64(left, right uint64) int {
	if left < right {
		return -1
	}
	if left > right {
		return 1
	}
	return 0
}

func compareTimes(left, right *time.Time) int {
	if left == nil && right == nil {
		return 0
	}
	if left == nil {
		return -1
	}
	if right == nil {
		return 1
	}
	if left.Before(*right) {
		return -1
	}
	if left.After(*right) {
		return 1
	}
	return 0
}
