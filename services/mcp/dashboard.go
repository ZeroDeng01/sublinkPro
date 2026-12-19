package mcp

import (
	"context"

	"sublink/models"
	"sublink/services/monitor"
)

type dashboardOverview struct {
	Nodes             models.NodeTotals `json:"nodes"`
	SubscriptionCount int               `json:"subscriptionCount"`
	Fastest           *nodeSummary      `json:"fastest,omitempty"`
	LowestDelay       *nodeSummary      `json:"lowestDelay,omitempty"`
}

type countriesResult struct {
	Items []models.CountryDashboardStat `json:"items"`
}

type systemStats struct {
	CPUPercent         float64 `json:"cpuPercent"`
	CPUCount           int     `json:"cpuCount"`
	HeapAllocatedBytes uint64  `json:"heapAllocatedBytes"`
	UptimeSeconds      int64   `json:"uptimeSeconds"`
	Goroutines         int     `json:"goroutines"`
}

func (s *Server) registerDashboard() {
	addRead(s, "dashboard_overview", "Read node and subscription totals, the fastest node, and the lowest latency node.", "dashboard",
		func(_ context.Context, _ requestState, _ noArguments) (dashboardOverview, error) {
			totals, err := models.GetNodeTotals()
			if err != nil {
				return dashboardOverview{}, err
			}
			var subscription models.Subcription
			subscriptions, err := subscription.List()
			if err != nil {
				return dashboardOverview{}, err
			}
			result := dashboardOverview{Nodes: totals, SubscriptionCount: len(subscriptions)}
			if fastest := models.GetFastestSpeedNode(); fastest != nil {
				result.Fastest = new(summarizeNode(*fastest))
			}
			if lowest := models.GetLowestDelayNode(); lowest != nil {
				result.LowestDelay = new(summarizeNode(*lowest))
			}
			return result, nil
		})
	addRead(s, "dashboard_countries", "Read the node map's counts by country and unique IP counts.", "dashboard",
		func(_ context.Context, _ requestState, _ noArguments) (countriesResult, error) {
			return countriesResult{Items: models.GetDashboardCountryStats()}, nil
		})
	addRead(s, "dashboard_groups", "Read counts by protocol, tag, group, and source.", "dashboard",
		func(_ context.Context, _ requestState, _ noArguments) (models.DashboardGroupedStats, error) {
			return models.GetDashboardGroupedStats(), nil
		})
	addRead(s, "dashboard_quality", "Read node quality and IP quality statistics.", "dashboard",
		func(_ context.Context, _ requestState, _ noArguments) (models.DashboardQualityStats, error) {
			return models.GetDashboardQualityStats(), nil
		})
	addRead(s, "dashboard_system", "Read basic CPU, memory, uptime, and goroutine statistics.", "dashboard",
		func(_ context.Context, _ requestState, _ noArguments) (systemStats, error) {
			stats := monitor.GetSystemStats()
			return systemStats{stats.CPUUsage, stats.NumCPU, stats.HeapAlloc, stats.Uptime, stats.NumGoroutine}, nil
		})
}
