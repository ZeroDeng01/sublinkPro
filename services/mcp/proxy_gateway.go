package mcp

import (
	"context"
	"errors"
	"slices"
	"time"

	"sublink/services/socks5"

	"gorm.io/gorm"
)

type gatewayStatus struct {
	Config    socks5.PublicConfig     `json:"config"`
	Listeners []socks5.ListenerStatus `json:"listeners"`
	Stats     socks5.GatewaySnapshot  `json:"stats"`
	Health    socks5.HealthSummary    `json:"health"`
}

type gatewayProbeInput struct {
	ListenerID string `json:"listenerId,omitempty"`
	ProfileID  string `json:"profileId,omitempty"`
}

type gatewayProbeResult struct {
	Started bool `json:"started"`
}

type gatewayConnection struct {
	ID        string    `json:"id"`
	Listener  string    `json:"listenerId"`
	Profile   string    `json:"profileId"`
	Node      string    `json:"nodeName"`
	Phase     string    `json:"phase"`
	StartedAt time.Time `json:"startedAt"`
}

type gatewayConnectionID struct {
	ID string `json:"id"`
}

type gatewayProfiles struct {
	Items []socks5.RoutingProfile `json:"items"`
}

type gatewayAccounts struct {
	Items []socks5.PublicAccount `json:"items"`
}

type gatewayRoutingQuery struct {
	pageInput
	gatewayProbeInput
	AllProfiles bool   `json:"allProfiles,omitempty"`
	Keyword     string `json:"keyword,omitempty"`
	Status      string `json:"status,omitempty"`
	SortBy      string `json:"sortBy,omitempty"`
	SortOrder   string `json:"sortOrder,omitempty"`
}

func (s *Server) registerProxyGateway() {
	const module = "proxy_gateway"
	addRead(s, "proxy_gateway_status", "Read gateway settings, listener status, health and traffic summaries.", module,
		func(context.Context, requestState, noArguments) (gatewayStatus, error) {
			cfg, err := socks5.LoadConfig()
			if err != nil {
				return gatewayStatus{}, err
			}
			return getGatewayStatus(cfg), nil
		})
	addRead(s, "proxy_gateway_health", "Read recent health results for the proxy gateway's nodes.", module,
		func(context.Context, requestState, noArguments) (socks5.HealthSnapshot, error) {
			return socks5.DefaultManager().HealthSnapshot(), nil
		})
	addRead(s, "proxy_gateway_profiles", "List the configured gateway routing profiles.", module,
		func(context.Context, requestState, noArguments) (gatewayProfiles, error) {
			cfg, err := socks5.LoadConfig()
			if err != nil {
				return gatewayProfiles{}, err
			}
			items, err := socks5.ListRoutingProfiles(cfg)
			return gatewayProfiles{Items: items}, err
		})
	addRead(s, "proxy_gateway_accounts", "List gateway accounts and routing assignments without credentials.", module,
		func(context.Context, requestState, noArguments) (gatewayAccounts, error) {
			cfg, err := socks5.LoadConfig()
			if err != nil {
				return gatewayAccounts{}, err
			}
			items, err := socks5.ListAccounts(cfg)
			return gatewayAccounts{Items: items}, err
		})
	addRead(s, "proxy_gateway_connections", "List current gateway connections without source or destination addresses.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[gatewayConnection], error) {
			if err := input.normalize(); err != nil {
				return pageResult[gatewayConnection]{}, err
			}
			connections := socks5.DefaultManager().Connections()
			items := make([]gatewayConnection, 0, len(connections))
			for _, row := range connections {
				items = append(items, gatewayConnection{row.ID, row.ListenerID, row.ProfileID, row.NodeName, row.Phase, row.StartedAt})
			}
			return memoryPage(input, items), nil
		})
	addRead(s, "proxy_gateway_routing", "Query gateway routing and node runtime statistics.", module,
		func(_ context.Context, _ requestState, input gatewayRoutingQuery) (socks5.RoutingSnapshotPage, error) {
			if err := input.normalize(); err != nil {
				return socks5.RoutingSnapshotPage{}, err
			}
			page, err := socks5.DefaultManager().RoutingSnapshot(socks5.RoutingSnapshotQuery{
				ListenerID: input.ListenerID, AllProfiles: input.AllProfiles, ProfileID: input.ProfileID,
				Keyword: input.Keyword, Status: input.Status, SortBy: input.SortBy, SortOrder: input.SortOrder,
				Page: input.Page, PageSize: input.PageSize,
			})
			return page, gatewayError(err)
		})
	addTool(s, "proxy_gateway_start", "Start the enabled gateway using its saved listeners and routing configuration.", requirement{module, "write"}, toolEffects{idempotent: true, openWorld: true},
		startGateway)
	addTool(s, "proxy_gateway_stop", "Stop the running gateway and disconnect its active connections.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			defer socks5.LockConfiguration()()
			socks5.DefaultManager().Stop()
			return changeResult{OK: true}, nil
		})
	addTool(s, "proxy_gateway_probe", "Start a health probe using saved gateway listeners and routing profiles.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(_ context.Context, _ requestState, input gatewayProbeInput) (gatewayProbeResult, error) {
			started, available, err := socks5.DefaultManager().TriggerHealthProbe(input.ListenerID, input.ProfileID)
			if err != nil {
				return gatewayProbeResult{}, gatewayError(err)
			}
			if !available {
				return gatewayProbeResult{}, errConflict
			}
			return gatewayProbeResult{Started: started}, nil
		})
	addTool(s, "proxy_gateway_disconnect", "Disconnect one active gateway connection by ID.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input gatewayConnectionID) (changeResult, error) {
			if input.ID == "" || len(input.ID) > 64 {
				return changeResult{}, errArgument
			}
			if !socks5.DefaultManager().CloseConnection(input.ID) {
				return changeResult{}, gorm.ErrRecordNotFound
			}
			return changeResult{OK: true}, nil
		})
	addTool(s, "proxy_gateway_disconnect_all", "Disconnect all active gateway connections.", requirement{module, "write"}, toolEffects{destructive: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			socks5.DefaultManager().CloseAllConnections()
			return changeResult{OK: true}, nil
		})
	addTool(s, "proxy_gateway_reset_totals", "Reset the gateway's cumulative traffic and connection statistics.", requirement{module, "write"}, toolEffects{destructive: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			defer socks5.LockConfiguration()()
			if !socks5.DefaultManager().ResetGatewayStats() {
				return changeResult{}, errConflict
			}
			return changeResult{OK: true}, nil
		})
	addTool(s, "proxy_gateway_reset_node_stats", "Reset the gateway's per-node runtime statistics.", requirement{module, "write"}, toolEffects{destructive: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			defer socks5.LockConfiguration()()
			socks5.DefaultManager().ResetNodeRuntimeStats()
			return changeResult{OK: true}, nil
		})
}

func getGatewayStatus(cfg socks5.Config) gatewayStatus {
	manager := socks5.DefaultManager()
	running, address := manager.Status()
	return gatewayStatus{Config: socks5.ToPublicConfig(cfg, running, address),
		Listeners: manager.ListenerStatuses(), Stats: manager.GatewaySnapshot(), Health: manager.HealthSummary()}
}

func startGateway(context.Context, requestState, noArguments) (gatewayStatus, error) {
	defer socks5.LockConfiguration()()
	cfg, err := socks5.LoadConfig()
	if err != nil {
		return gatewayStatus{}, err
	}
	listeners, err := socks5.LoadListeners(cfg)
	if err != nil {
		return gatewayStatus{}, err
	}
	if !cfg.Enabled || !slices.ContainsFunc(listeners, func(listener socks5.ListenerSpec) bool { return listener.Enabled }) {
		return gatewayStatus{}, errConflict
	}
	if err := socks5.DefaultManager().ApplyListeners(cfg, listeners); err != nil {
		return gatewayStatus{}, err
	}
	return getGatewayStatus(cfg), nil
}

func gatewayError(err error) error {
	if errors.Is(err, socks5.ErrListenerNotRunning) {
		return gorm.ErrRecordNotFound
	}
	return err
}
