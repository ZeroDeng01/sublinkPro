package mcp

import (
	"context"
	"strings"

	"sublink/models"
	"sublink/services/ai"
	"sublink/services/cloudflared"
	"sublink/services/substore"
	"sublink/services/telegram"
)

type enabledInput struct {
	Enabled bool `json:"enabled"`
}

type tunnelStatus struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	Running   bool   `json:"running"`
	Retrying  bool   `json:"retrying"`
	Enabled   bool   `json:"enabled"`
	HasToken  bool   `json:"hasToken"`
	HasError  bool   `json:"hasError"`
}

func currentTunnelStatus() tunnelStatus {
	state := cloudflared.DefaultManager().Status()
	return tunnelStatus{state.Installed, state.Version, state.Running, state.Retrying, state.Enabled, state.HasToken, state.LastError != ""}
}

func (s *Server) registerCloudflared() {
	const module = "cloudflared"
	addRead(s, "cloudflared_status", "Read Cloudflare Tunnel installation, credential availability and runtime status.", module,
		func(context.Context, requestState, noArguments) (tunnelStatus, error) {
			return currentTunnelStatus(), nil
		})
	addTool(s, "cloudflared_set_autostart", "Change whether the saved Cloudflare Tunnel starts with the application.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input enabledInput) (tunnelStatus, error) {
			if err := cloudflared.SaveEnabled(input.Enabled); err != nil {
				return tunnelStatus{}, err
			}
			return currentTunnelStatus(), nil
		})
	addTool(s, "cloudflared_start", "Start Cloudflare Tunnel using its saved connector token.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(context.Context, requestState, noArguments) (tunnelStatus, error) {
			if err := cloudflared.DefaultManager().Start("", nil); err != nil {
				return tunnelStatus{}, err
			}
			return currentTunnelStatus(), nil
		})
	addTool(s, "cloudflared_stop", "Stop the tunnel and turn off its autostart setting.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(context.Context, requestState, noArguments) (tunnelStatus, error) {
			if err := cloudflared.DefaultManager().Stop(); err != nil {
				return tunnelStatus{}, err
			}
			return currentTunnelStatus(), nil
		})
}

type telegramStatus struct {
	Enabled     bool     `json:"enabled"`
	Configured  bool     `json:"configured"`
	UsesProxy   bool     `json:"usesProxy"`
	EventKeys   []string `json:"eventKeys"`
	Connected   bool     `json:"connected"`
	BotUsername string   `json:"botUsername"`
	HasError    bool     `json:"hasError"`
}

func getTelegramStatus(context.Context, requestState, noArguments) (telegramStatus, error) {
	cfg, err := telegram.LoadConfig()
	if err != nil {
		return telegramStatus{}, err
	}
	state := telegram.GetStatus()
	connected, _ := state["connected"].(bool)
	username, _ := state["botUsername"].(string)
	lastError, _ := state["error"].(string)
	return telegramStatus{cfg.Enabled, cfg.BotToken != "", cfg.UseProxy, cfg.EventKeys, connected, username, lastError != ""}, nil
}

func (s *Server) registerTelegram() {
	const module = "telegram"
	addRead(s, "telegram_status", "Read Telegram connection status and active event subscriptions.", module, getTelegramStatus)
	addTool(s, "telegram_reconnect", "Reconnect Telegram using the saved bot settings.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, state requestState, args noArguments) (telegramStatus, error) {
			if err := telegram.Reconnect(); err != nil {
				return telegramStatus{}, err
			}
			return getTelegramStatus(ctx, state, args)
		})
	addTool(s, "telegram_test", "Check whether the saved Telegram bot credentials can connect.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(context.Context, requestState, noArguments) (changeResult, error) {
			cfg, err := telegram.LoadConfig()
			if err != nil {
				return changeResult{}, err
			}
			if cfg.BotToken == "" {
				return changeResult{}, errConflict
			}
			bot, err := telegram.CreateTestBot(cfg)
			if err != nil {
				return changeResult{}, err
			}
			bot.Stop()
			return changeResult{OK: true}, nil
		})
}

type assistantSettings struct {
	Enabled     bool    `json:"enabled"`
	Configured  bool    `json:"configured"`
	HasKey      bool    `json:"hasKey"`
	Model       string  `json:"model"`
	RequestType string  `json:"requestType"`
	Temperature float64 `json:"temperature"`
	MaxTokens   int     `json:"maxTokens"`
}

type assistantUpdate struct {
	Enabled     bool    `json:"enabled"`
	Model       string  `json:"model"`
	RequestType string  `json:"requestType"`
	Temperature float64 `json:"temperature"`
	MaxTokens   int     `json:"maxTokens"`
}

func readAssistantSettings(context.Context, requestState, noArguments) (assistantSettings, error) {
	settings, err := models.GetSystemAISettings()
	return assistantSettings{settings.Enabled, settings.Configured, settings.HasKey,
		settings.Model, settings.RequestType, settings.Temperature, settings.MaxTokens}, err
}

func (s *Server) registerAssistantSettings() {
	const module = "ai_assistant"
	addRead(s, "ai_assistant_settings", "Read AI assistant preferences and configuration status.", module, readAssistantSettings)
	addTool(s, "ai_assistant_update", "Update AI assistant preferences while using the saved endpoint and credentials.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(ctx context.Context, state requestState, input assistantUpdate) (assistantSettings, error) {
			settings, err := models.GetSystemAISettings()
			if err != nil {
				return assistantSettings{}, err
			}
			model := strings.TrimSpace(input.Model)
			if (input.Enabled && (model == "" || settings.BaseURL == "" || !settings.HasKey)) ||
				input.Temperature < 0 || input.Temperature > 2 || input.MaxTokens < 0 || input.MaxTokens > 1_000_000 ||
				input.RequestType != models.NormalizeSystemAIRequestType(input.RequestType) || len(model) > 255 {
				return assistantSettings{}, errArgument
			}
			if err := models.SaveSystemAIPreferences(input.Enabled, model, input.RequestType, input.Temperature, input.MaxTokens); err != nil {
				return assistantSettings{}, err
			}
			return readAssistantSettings(ctx, state, noArguments{})
		})
	addTool(s, "ai_assistant_models", "Discover models advertised by the configured AI provider.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, _ noArguments) (namesResult, error) {
			cfg, err := savedAssistantConfig()
			if err != nil {
				return namesResult{}, err
			}
			items, err := ai.DiscoverModels(ctx, cfg)
			return namesResult{Items: items}, err
		})
	addTool(s, "ai_assistant_test", "Test the saved AI assistant configuration with a short provider request.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, _ noArguments) (changeResult, error) {
			cfg, err := savedAssistantConfig()
			if err != nil {
				return changeResult{}, err
			}
			client, err := ai.NewClient(cfg)
			if err != nil {
				return changeResult{}, err
			}
			_, err = client.TestConnection(ctx)
			return changeResult{OK: err == nil}, err
		})
}

func savedAssistantConfig() (ai.ClientConfig, error) {
	cfg, err := models.GetSystemAISettings()
	if err != nil {
		return ai.ClientConfig{}, err
	}
	if !cfg.HasKey || cfg.BaseURL == "" {
		return ai.ClientConfig{}, errConflict
	}
	return ai.ClientConfig{BaseURL: cfg.BaseURL, Model: cfg.Model, APIKey: cfg.RawAPIKey, RequestType: cfg.RequestType,
		Temperature: cfg.Temperature, MaxTokens: cfg.MaxTokens, ExtraHeaders: cfg.ExtraHeaders}, nil
}

type subStoreSummary struct {
	Configured       bool                          `json:"configured"`
	SupportedTargets []string                      `json:"supportedTargets"`
	Enabled          substore.FieldValue[bool]     `json:"enabled"`
	TimeoutSeconds   substore.FieldValue[int]      `json:"timeoutSeconds"`
	AllowedTargets   substore.FieldValue[[]string] `json:"allowedTargets"`
	MaxResponseBytes substore.FieldValue[int64]    `json:"maxResponseBytes"`
}

func (s *Server) registerSubStore() {
	const module = "substore"
	addRead(s, "substore_settings", "Read the effective Sub-Store configuration and whether it is connected.", module,
		func(context.Context, requestState, noArguments) (subStoreSummary, error) {
			cfg := substore.ResolveEffectiveSettings()
			return subStoreSummary{cfg.Configured, cfg.SupportedTargets, cfg.Enabled, cfg.TimeoutSeconds, cfg.AllowedTargets, cfg.MaxResponseBytes}, nil
		})
	addTool(s, "substore_test", "Test conversion using the saved Sub-Store connection.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, _ noArguments) (substore.ConnectionTest, error) {
			cfg, err := substore.ConfigFromSettings(substore.LoadSettings())
			if err != nil {
				return substore.ConnectionTest{}, err
			}
			return substore.TestConnection(ctx, cfg)
		})
}
