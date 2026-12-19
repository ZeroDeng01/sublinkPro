package mcp

import (
	"context"
	"strings"

	"sublink/services/socks5"

	"gorm.io/gorm"
)

type gatewayConfigUpdate struct {
	Enabled                      *bool `json:"enabled,omitempty"`
	HealthCheckEnabled           *bool `json:"healthCheckEnabled,omitempty"`
	MaxConnections               *int  `json:"maxConnections,omitempty"`
	MaxConnectionsPerClient      *int  `json:"maxConnectionsPerClient,omitempty"`
	IdleTimeoutSeconds           *int  `json:"idleTimeoutSeconds,omitempty"`
	MaxConnectionDurationSeconds *int  `json:"maxConnectionDurationSeconds,omitempty"`
}

type gatewayResourceID struct {
	ID string `json:"id"`
}

type gatewayListenerSave struct {
	Listener socks5.ListenerSpec `json:"listener"`
	Create   bool                `json:"create"`
}

type gatewayProfileSave struct {
	Profile socks5.RoutingProfile `json:"profile"`
	Create  bool                  `json:"create"`
}

type gatewayAccountUpdate struct {
	gatewayResourceID
	Username  *string `json:"username,omitempty"`
	Enabled   *bool   `json:"enabled,omitempty"`
	ProfileID *string `json:"profileId,omitempty"`
}

func (s *Server) registerProxyGatewayConfiguration() {
	const module = "proxy_gateway"
	addTool(s, "proxy_gateway_configure", "Change non-credential gateway settings and apply them to its runtime.", requirement{module, "write"}, toolEffects{openWorld: true, idempotent: true},
		configureGateway)
	addTool(s, "proxy_gateway_listener_save", "Create or replace a gateway listener and apply the configuration.", requirement{module, "write"}, toolEffects{openWorld: true},
		saveGatewayListener)
	addTool(s, "proxy_gateway_listener_delete", "Delete a gateway listener and close its sessions.", requirement{module, "write"}, toolEffects{destructive: true},
		deleteGatewayListener)
	addTool(s, "proxy_gateway_profile_save", "Create or replace a gateway routing profile.", requirement{module, "write"}, toolEffects{},
		saveGatewayProfile)
	addTool(s, "proxy_gateway_profile_delete", "Delete a gateway routing profile that has no listener or account references.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input gatewayResourceID) (changeResult, error) {
			if !validGatewayID(input.ID) {
				return changeResult{}, errArgument
			}
			defer socks5.LockConfiguration()()
			cfg, err := socks5.LoadConfig()
			if err != nil {
				return changeResult{}, err
			}
			if err := socks5.DeleteRoutingProfile(cfg, input.ID); err != nil {
				return changeResult{}, err
			}
			err = socks5.DefaultManager().ReloadRoutingProfiles()
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "proxy_gateway_account_update", "Change a gateway account's username, routing profile or enabled status while retaining its password.", requirement{module, "write"}, toolEffects{idempotent: true},
		updateGatewayAccount)
	addTool(s, "proxy_gateway_account_delete", "Delete a gateway account and prevent it from opening new connections.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input gatewayResourceID) (changeResult, error) {
			if !validGatewayID(input.ID) {
				return changeResult{}, errArgument
			}
			defer socks5.LockConfiguration()()
			cfg, err := socks5.LoadConfig()
			if err != nil {
				return changeResult{}, err
			}
			if err := socks5.DeleteAccount(cfg, input.ID); err != nil {
				return changeResult{}, err
			}
			err = socks5.DefaultManager().ReloadAccounts()
			return changeResult{OK: err == nil}, err
		})
}

func configureGateway(_ context.Context, _ requestState, input gatewayConfigUpdate) (gatewayStatus, error) {
	defer socks5.LockConfiguration()()
	cfg, err := socks5.LoadConfig()
	if err != nil {
		return gatewayStatus{}, err
	}
	previous := cfg
	if input.Enabled != nil {
		cfg.Enabled = *input.Enabled
	}
	if input.HealthCheckEnabled != nil {
		cfg.HealthCheckEnabled = *input.HealthCheckEnabled
	}
	if input.MaxConnections != nil {
		cfg.MaxConnections = *input.MaxConnections
	}
	if input.MaxConnectionsPerClient != nil {
		cfg.MaxConnectionsPerClient = *input.MaxConnectionsPerClient
	}
	if input.IdleTimeoutSeconds != nil {
		cfg.IdleTimeoutSeconds = *input.IdleTimeoutSeconds
	}
	if input.MaxConnectionDurationSeconds != nil {
		cfg.MaxConnectionDurationSeconds = *input.MaxConnectionDurationSeconds
	}

	cfg, err = socks5.DefaultManager().SaveAndApplyConfig(cfg, previous)
	if err != nil {
		return gatewayStatus{}, err
	}
	return getGatewayStatus(cfg), nil
}

func saveGatewayListener(_ context.Context, _ requestState, input gatewayListenerSave) (socks5.ListenerSpec, error) {
	listener := input.Listener
	if !validGatewayID(listener.ID) {
		return socks5.ListenerSpec{}, errArgument
	}
	defer socks5.LockConfiguration()()
	cfg, err := socks5.LoadConfig()
	if err != nil {
		return socks5.ListenerSpec{}, err
	}
	previous, err := socks5.LoadListeners(cfg)
	if err != nil {
		return socks5.ListenerSpec{}, err
	}
	if input.Create {
		listener, err = socks5.CreateListener(cfg, listener)
	} else {
		listener, err = socks5.UpdateListener(cfg, listener.ID, listener)
	}
	if err != nil {
		return socks5.ListenerSpec{}, err
	}
	return listener, socks5.DefaultManager().ApplyListenerChange(cfg, previous)
}

func deleteGatewayListener(_ context.Context, _ requestState, input gatewayResourceID) (changeResult, error) {
	if !validGatewayID(input.ID) {
		return changeResult{}, errArgument
	}
	defer socks5.LockConfiguration()()
	cfg, err := socks5.LoadConfig()
	if err != nil {
		return changeResult{}, err
	}
	previous, err := socks5.LoadListeners(cfg)
	if err != nil {
		return changeResult{}, err
	}
	if err := socks5.DeleteListener(cfg, input.ID); err != nil {
		return changeResult{}, err
	}
	err = socks5.DefaultManager().ApplyListenerChange(cfg, previous)
	return changeResult{OK: err == nil}, err
}

func saveGatewayProfile(_ context.Context, _ requestState, input gatewayProfileSave) (socks5.RoutingProfile, error) {
	profile := input.Profile
	if !validGatewayID(profile.ID) || profile.IsDefault || profile.CandidateCount != 0 {
		return socks5.RoutingProfile{}, errArgument
	}
	defer socks5.LockConfiguration()()
	cfg, err := socks5.LoadConfig()
	if err != nil {
		return socks5.RoutingProfile{}, err
	}
	if input.Create {
		profile, err = socks5.CreateRoutingProfile(cfg, profile)
	} else {
		profile, err = socks5.UpdateRoutingProfile(cfg, profile.ID, profile)
	}
	if err != nil {
		return socks5.RoutingProfile{}, err
	}
	return profile, socks5.DefaultManager().ReloadRoutingProfiles()
}

func updateGatewayAccount(_ context.Context, _ requestState, input gatewayAccountUpdate) (socks5.PublicAccount, error) {
	if !validGatewayID(input.ID) || (input.Enabled == nil && input.Username == nil && input.ProfileID == nil) {
		return socks5.PublicAccount{}, errArgument
	}
	defer socks5.LockConfiguration()()
	cfg, err := socks5.LoadConfig()
	if err != nil {
		return socks5.PublicAccount{}, err
	}
	accounts, err := socks5.ListAccounts(cfg)
	if err != nil {
		return socks5.PublicAccount{}, err
	}
	for _, row := range accounts {
		if !strings.EqualFold(row.ID, input.ID) {
			continue
		}
		account := socks5.Account{ID: row.ID, Username: row.Username, ProfileID: row.ProfileID, Enabled: row.Enabled}
		if input.Username != nil {
			account.Username = *input.Username
		}
		if input.ProfileID != nil {
			account.ProfileID = *input.ProfileID
		}
		if input.Enabled != nil {
			account.Enabled = *input.Enabled
		}
		updated, err := socks5.UpdateAccount(cfg, row.ID, account, false)
		if err != nil {
			return socks5.PublicAccount{}, err
		}
		return updated, socks5.DefaultManager().ReloadAccounts()
	}
	return socks5.PublicAccount{}, gorm.ErrRecordNotFound
}

func validGatewayID(id string) bool {
	return strings.TrimSpace(id) != "" && len(id) <= 32
}
