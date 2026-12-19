package mcp

import (
	"context"
	"strings"
	"time"

	"sublink/services/notifications"
)

type webhookSummary struct {
	ID         uint       `json:"id"`
	Name       string     `json:"name"`
	Method     string     `json:"method"`
	Enabled    bool       `json:"enabled"`
	Configured bool       `json:"configured"`
	EventKeys  []string   `json:"eventKeys"`
	LastTestAt *time.Time `json:"lastTestAt"`
}

type webhookPreferences struct {
	resourceID
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	EventKeys []string `json:"eventKeys"`
}

func (s *Server) registerWebhooks() {
	const module = "webhooks"
	addRead(s, "webhooks_list", "List Webhooks and active events without exposing destinations, headers or bodies.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[webhookSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[webhookSummary]{}, err
			}
			rows, err := notifications.ListWebhookConfigs()
			items := make([]webhookSummary, 0, len(rows))
			for _, row := range rows {
				items = append(items, webhookSummary{row.ID, row.Name, row.Method, row.Enabled, row.URL != "", row.EventKeys, row.LastTestAt})
			}
			return memoryPage(input, items), err
		})
	addTool(s, "webhooks_update_preferences", "Change a saved Webhook's name, enabled status and selected events.", requirement{module, "write"}, toolEffects{idempotent: true, openWorld: true},
		func(_ context.Context, _ requestState, input webhookPreferences) (changeResult, error) {
			if input.ID <= 0 || strings.TrimSpace(input.Name) == "" || len(input.Name) > 255 || len(input.EventKeys) > 100 {
				return changeResult{}, errArgument
			}
			err := notifications.UpdateWebhookPreferences(uint(input.ID), input.Name, input.Enabled, input.EventKeys)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "webhooks_test", "Send the standard test event to an existing Webhook.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			cfg, err := notifications.GetWebhookConfig(uint(input.ID))
			if err != nil {
				return changeResult{}, err
			}
			err = notifications.TestWebhook(ctx, cfg)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "webhooks_delete", "Delete a configured Webhook.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			err := notifications.DeleteWebhookConfig(uint(input.ID))
			return changeResult{OK: err == nil}, err
		})
}
