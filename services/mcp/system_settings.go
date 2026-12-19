package mcp

import (
	"context"
	"net/url"
	"strings"

	"sublink/config"
	"sublink/models"
)

type versionResult struct {
	Version  string   `json:"version"`
	Features []string `json:"features"`
}

type subscriptionSettings struct {
	SystemDomain             string `json:"systemDomain"`
	CrossAirportDedupEnabled bool   `json:"crossAirportDedupEnabled"`
}

type settingsUpdate struct {
	SystemDomain             *string `json:"systemDomain,omitempty" jsonschema:"An HTTP or HTTPS origin for generated subscription URLs. Empty restores automatic detection."`
	CrossAirportDedupEnabled *bool   `json:"crossAirportDedupEnabled,omitempty"`
}

type baseTemplateInput struct {
	Category string `json:"category" jsonschema:"Either clash or surge"`
}

type baseTemplateUpdate struct {
	baseTemplateInput
	Content string `json:"content"`
}

func (s *Server) registerSettings(version string) {
	const module = "settings"
	addRead(s, "settings_version", "Read the installed SublinkPro version and enabled features.", module,
		func(_ context.Context, _ requestState, _ noArguments) (versionResult, error) {
			return versionResult{Version: version, Features: config.GetEnabledFeatures()}, nil
		})
	addRead(s, "settings_get", "Read the system domain and cross-airport deduplication setting.", module,
		func(_ context.Context, _ requestState, _ noArguments) (subscriptionSettings, error) {
			return readSubscriptionSettings()
		})
	addTool(s, "settings_update", "Update the subscription domain or cross-airport deduplication setting.",
		requirement{module, "write"}, toolEffects{idempotent: true}, writeSubscriptionSettings)
	addRead(s, "settings_get_node_processing", "Read global node filtering and naming rules.", module,
		func(_ context.Context, _ requestState, _ noArguments) (models.GlobalNodeProcessing, error) {
			return models.GetGlobalNodeProcessing()
		})
	addTool(s, "settings_set_node_processing", "Replace the global node filtering and naming rules. Supply all fields.",
		requirement{module, "write"}, toolEffects{idempotent: true, destructive: true},
		func(_ context.Context, _ requestState, input models.GlobalNodeProcessing) (models.GlobalNodeProcessing, error) {
			return input, input.Save()
		})
	addRead(s, "settings_get_base_template", "Read the configured Clash or Surge base template.", module,
		func(_ context.Context, _ requestState, input baseTemplateInput) (baseTemplateUpdate, error) {
			if !validTemplateCategory(input.Category) {
				return baseTemplateUpdate{}, errArgument
			}
			key := "base_template_" + input.Category
			values, err := models.GetSettings([]string{key})
			return baseTemplateUpdate{baseTemplateInput: input, Content: values[key]}, err
		})
	addTool(s, "settings_set_base_template", "Replace the configured Clash or Surge base template.",
		requirement{module, "write"}, toolEffects{idempotent: true, destructive: true},
		func(_ context.Context, _ requestState, input baseTemplateUpdate) (baseTemplateInput, error) {
			if !validTemplateCategory(input.Category) {
				return baseTemplateInput{}, errArgument
			}
			return input.baseTemplateInput, models.SetSetting("base_template_"+input.Category, input.Content)
		})
}

func readSubscriptionSettings() (subscriptionSettings, error) {
	values, err := models.GetSettings([]string{models.SystemDomainSetting, models.CrossAirportDedupSetting})
	return subscriptionSettings{
		SystemDomain: values[models.SystemDomainSetting], CrossAirportDedupEnabled: values[models.CrossAirportDedupSetting] != "false",
	}, err
}

func writeSubscriptionSettings(_ context.Context, _ requestState, input settingsUpdate) (subscriptionSettings, error) {
	var changes []models.SystemSetting
	if input.SystemDomain != nil {
		domain := strings.TrimSpace(*input.SystemDomain)
		if domain != "" {
			parsed, err := url.Parse(domain)
			if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") ||
				parsed.Hostname() == "" || parsed.User != nil || parsed.ForceQuery || parsed.RawQuery != "" ||
				strings.Contains(domain, "#") || (parsed.Path != "/" && parsed.Path != "") {
				return subscriptionSettings{}, errArgument
			}
			domain = parsed.Scheme + "://" + parsed.Host
		}
		changes = append(changes, models.SystemSetting{Key: models.SystemDomainSetting, Value: domain})
	}
	if input.CrossAirportDedupEnabled != nil {
		value := "false"
		if *input.CrossAirportDedupEnabled {
			value = "true"
		}
		changes = append(changes, models.SystemSetting{Key: models.CrossAirportDedupSetting, Value: value})
	}
	if len(changes) == 0 {
		return subscriptionSettings{}, errArgument
	}
	if err := models.SetSettings(changes); err != nil {
		return subscriptionSettings{}, err
	}
	return readSubscriptionSettings()
}

func validTemplateCategory(category string) bool {
	return category == "clash" || category == "surge"
}
