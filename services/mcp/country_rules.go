package mcp

import (
	"context"
	"errors"
	"strings"

	"sublink/models"
)

type countryRuleList struct {
	pageInput
	Keyword string `json:"keyword,omitempty"`
}

type countryRuleInput struct {
	ID          int    `json:"id,omitempty" jsonschema:"Omit to create a rule or specify an existing ID to update it"`
	CountryCode string `json:"countryCode"`
	CountryName string `json:"countryName"`
	Pattern     string `json:"pattern"`
	Enabled     bool   `json:"enabled"`
	Priority    int    `json:"priority"`
}

type countryRuleTest struct {
	Pattern string   `json:"pattern"`
	Names   []string `json:"names" jsonschema:"Node names to match against the regular expression"`
}

type countrySyncInput struct {
	Text           string `json:"text"`
	ConfirmReplace bool   `json:"confirmReplace" jsonschema:"Confirm removal of rules absent from the imported text"`
}

type countryRuleTestResult struct {
	Matches []bool `json:"matches"`
}

type countryRuleImport struct {
	Mode           string             `json:"mode" jsonschema:"Use import to add missing codes or replace to replace all rules"`
	Rules          []countryRuleInput `json:"rules"`
	ConfirmReplace bool               `json:"confirmReplace,omitempty"`
}

func (s *Server) registerCountryRules() {
	const module = "country_rules"
	addTool(s, "country_rules_import", "Import missing country rules or replace the complete set with explicit confirmation.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input countryRuleImport) (models.CountryRuleImportResult, error) {
			if len(input.Rules) == 0 || len(input.Rules) > 1000 || (input.Mode == "replace" && !input.ConfirmReplace) {
				return models.CountryRuleImportResult{}, errArgument
			}
			rules := make([]models.CountryRule, 0, len(input.Rules))
			for _, item := range input.Rules {
				if item.ID != 0 || len(item.CountryName) > 100 || len(item.Pattern) > 4096 {
					return models.CountryRuleImportResult{}, errArgument
				}
				rules = append(rules, models.CountryRule{
					CountryCode: item.CountryCode, CountryName: item.CountryName, Pattern: item.Pattern, Enabled: item.Enabled, Priority: item.Priority,
				})
			}
			result, err := models.ImportCountryRules(input.Mode, rules)
			if errors.Is(err, models.ErrInvalidCountryRuleImport) {
				err = errArgument
			}
			return result, err
		})
	addRead(s, "country_rules_list", "List installed country rules by priority, with an optional code or name search.", module,
		func(_ context.Context, _ requestState, input countryRuleList) (pageResult[models.CountryRule], error) {
			if err := input.normalize(); err != nil {
				return pageResult[models.CountryRule]{}, err
			}
			items, total, err := (&models.CountryRule{}).ListWithFilter(input.Page, input.PageSize, input.Keyword)
			return pageResult[models.CountryRule]{Items: items, Total: total, Page: input.Page, PageSize: input.PageSize}, err
		})
	addRead(s, "country_rules_export", "Export country rules in the application's text format.", module,
		func(context.Context, requestState, noArguments) (textResult, error) {
			return textResult{Text: models.ExportCountryRulesToText()}, nil
		})
	addRead(s, "country_rules_test", "Test a country rule expression against one or more node names without saving it.", module,
		func(_ context.Context, _ requestState, input countryRuleTest) (countryRuleTestResult, error) {
			if len(input.Names) == 0 || len(input.Names) > 100 || len(input.Pattern) > 4096 {
				return countryRuleTestResult{}, errArgument
			}
			matches := make([]bool, 0, len(input.Names))
			for _, name := range input.Names {
				matched, err := models.TestPattern(input.Pattern, name)
				if err != nil {
					return countryRuleTestResult{}, errArgument
				}
				matches = append(matches, matched)
			}
			return countryRuleTestResult{Matches: matches}, nil
		})
	addTool(s, "country_rules_save", "Create or replace a country rule.", requirement{module, "write"}, toolEffects{},
		func(_ context.Context, _ requestState, input countryRuleInput) (models.CountryRule, error) {
			rule := models.CountryRule{
				ID: input.ID, CountryCode: strings.TrimSpace(input.CountryCode), CountryName: strings.TrimSpace(input.CountryName),
				Pattern: input.Pattern, Enabled: input.Enabled, Priority: input.Priority,
			}
			if input.ID < 0 || len(rule.CountryName) > 100 || len(rule.Pattern) > 4096 || rule.Validate() != nil {
				return models.CountryRule{}, errArgument
			}
			if input.ID == 0 {
				err := rule.Add()
				return rule, err
			}
			if err := rule.Update(); err != nil {
				return models.CountryRule{}, err
			}
			err := rule.GetByID()
			return rule, err
		})
	addTool(s, "country_rules_sync", "Replace the country rules using the application's text import format.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input countrySyncInput) (syncCounts, error) {
			if !input.ConfirmReplace || len(input.Text) > messageLimit/2 {
				return syncCounts{}, errArgument
			}
			added, updated, deleted, err := models.SyncCountryRulesFromText(input.Text)
			return syncCounts{added, updated, deleted}, err
		})

	addTool(s, "country_rules_delete", "Delete a country rule by ID.", requirement{module, "write"}, toolEffects{destructive: true, idempotent: true},
		func(_ context.Context, _ requestState, input resourceID) (changeResult, error) {
			if input.ID <= 0 {
				return changeResult{}, errArgument
			}
			err := (&models.CountryRule{ID: input.ID}).Delete()
			return changeResult{OK: err == nil}, err
		})
}
