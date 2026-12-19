package mcp

import (
	"context"
	"encoding/base64"
	"time"

	"sublink/models"
	"sublink/services/ruleproviders"
)

type ruleProviderID struct {
	ID int `json:"id"`
}

type ruleProviderSummary struct {
	ID          int        `json:"id"`
	Name        string     `json:"name"`
	DisplayName string     `json:"displayName"`
	Source      string     `json:"source"`
	ContentKind string     `json:"contentKind"`
	Available   bool       `json:"available"`
	Size        int64      `json:"size"`
	LastFetch   *time.Time `json:"lastFetch,omitempty"`
}

func summarizeRuleProvider(row models.RuleProvider) ruleProviderSummary {
	return ruleProviderSummary{
		ID: row.ID, Name: row.Name, DisplayName: row.DisplayName, Source: row.Source,
		ContentKind: row.ContentKind, Available: row.ContentAvailable, Size: row.Size, LastFetch: row.LastFetchAt,
	}
}

type ruleProviderContent struct {
	ruleProviderSummary
	Content     string `json:"content,omitempty"`
	DownloadURL string `json:"downloadUrl,omitempty"`
}

type ruleProviderInput struct {
	ID             int    `json:"id,omitempty" jsonschema:"Omit to create a rule set"`
	Name           string `json:"name"`
	DisplayName    string `json:"displayName,omitempty"`
	Source         string `json:"source" jsonschema:"manual or remote"`
	RemoteURL      string `json:"remoteUrl,omitempty"`
	RefreshMinutes int    `json:"refreshMinutes,omitempty"`
	ContentKind    string `json:"contentKind" jsonschema:"text or binary"`
	Content        string `json:"content,omitempty"`
	BinaryBase64   string `json:"binaryBase64,omitempty"`
}

type ruleProxyInput struct {
	Server string `json:"server" jsonschema:"Empty for direct, auto, or a preset returned by rule_providers_proxy_get"`
}

type ruleRefreshCounts struct {
	Total     int `json:"total"`
	Succeeded int `json:"succeeded"`
	Failed    int `json:"failed"`
}

type ruleProxyProbes struct {
	Items []ruleproviders.ProxyProbe `json:"items"`
}

func (s *Server) registerRuleProviders() {
	const module = "rule_providers"
	addRead(s, "rule_providers_list", "List rule set summaries.", module,
		func(_ context.Context, _ requestState, input pageInput) (pageResult[ruleProviderSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[ruleProviderSummary]{}, err
			}
			rows, err := models.ListRuleProviders()
			if err != nil {
				return pageResult[ruleProviderSummary]{}, err
			}
			start := min((input.Page-1)*input.PageSize, len(rows))
			end := min(start+input.PageSize, len(rows))
			items := make([]ruleProviderSummary, 0, end-start)
			for _, row := range rows[start:end] {
				items = append(items, summarizeRuleProvider(row))
			}
			return pageResult[ruleProviderSummary]{Items: items, Total: int64(len(rows)), Page: input.Page, PageSize: input.PageSize}, nil
		})
	addRead(s, "rule_providers_get", "Read a rule set and its text content or published download URL.", module,
		func(_ context.Context, state requestState, input ruleProviderID) (ruleProviderContent, error) {
			if input.ID <= 0 {
				return ruleProviderContent{}, errArgument
			}
			row, err := models.GetRuleProvider(input.ID)
			result := ruleProviderContent{ruleProviderSummary: summarizeRuleProvider(row), Content: row.Content}
			if row.ContentAvailable {
				result.DownloadURL = state.origin + "/ruleset/" + row.Name
			}
			return result, err
		})
	addTool(s, "rule_providers_refresh", "Refresh a rule set using its saved source.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, input ruleProviderID) (ruleProviderSummary, error) {
			if input.ID <= 0 {
				return ruleProviderSummary{}, errArgument
			}
			if err := ruleproviders.Refresh(ctx, input.ID); err != nil {
				return ruleProviderSummary{}, err
			}
			row, err := models.GetRuleProviderMetadata(input.ID)
			return summarizeRuleProvider(row), err
		})
	addTool(s, "rule_providers_save", "Create or replace a manual or remote rule set.", requirement{module, "write"}, toolEffects{destructive: true, openWorld: true},
		func(ctx context.Context, _ requestState, input ruleProviderInput) (ruleProviderSummary, error) {
			if input.ID < 0 || len(input.Content)+len(input.BinaryBase64) > messageLimit/2 ||
				(input.BinaryBase64 != "" && (input.Source != "manual" || input.ContentKind != "binary")) ||
				(input.Content != "" && (input.Source != "manual" || input.ContentKind != "text")) {
				return ruleProviderSummary{}, errArgument
			}
			var binary []byte
			if input.BinaryBase64 != "" {
				var err error
				binary, err = base64.StdEncoding.DecodeString(input.BinaryBase64)
				if err != nil {
					return ruleProviderSummary{}, errArgument
				}
			}
			row, err := ruleproviders.Save(ctx, models.RuleProvider{
				ID: input.ID, Name: input.Name, DisplayName: input.DisplayName, Source: input.Source,
				RemoteURL: input.RemoteURL, RefreshMinutes: input.RefreshMinutes, ContentKind: input.ContentKind,
				Content: input.Content, BinaryContent: binary,
			})
			return summarizeRuleProvider(row), err
		})
	addTool(s, "rule_providers_delete", "Delete a rule set and its published content.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input ruleProviderID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			err := models.DeleteRuleProvider(input.ID)
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "rule_providers_refresh_all", "Refresh all remote rule sets from their saved sources.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, _ noArguments) (ruleRefreshCounts, error) {
			result, err := ruleproviders.RefreshAll(ctx, false)
			return ruleRefreshCounts{result.Total, result.Succeeded, result.Failed}, err
		})
	addRead(s, "rule_providers_proxy_get", "Read GitHub fetching proxy configuration and presets.", module,
		func(context.Context, requestState, noArguments) (ruleproviders.ProxyConfig, error) {
			return ruleproviders.GetProxyConfig()
		})
	addTool(s, "rule_providers_proxy_set", "Use direct fetching, automatic selection, or a built-in GitHub proxy.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input ruleProxyInput) (ruleproviders.ProxyConfig, error) {
			return ruleproviders.SetProxyServer(input.Server)
		})
	addTool(s, "rule_providers_proxy_probe", "Test the built-in GitHub fetching proxy endpoints.", requirement{module, "write"}, toolEffects{openWorld: true},
		func(ctx context.Context, _ requestState, _ noArguments) (ruleProxyProbes, error) {
			return ruleProxyProbes{Items: ruleproviders.ProbeProxies(ctx)}, nil
		})

}
