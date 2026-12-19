package mcp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"sublink/models"
	"sublink/services"

	"gopkg.in/yaml.v3"
)

type chainReference struct {
	subscriptionID
	RuleID int `json:"ruleId"`
}

type chainRuleListInput struct {
	subscriptionID
	pageInput
}

type chainRuleSummary struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	Sort    int    `json:"sort"`
}

type chainSaveInput struct {
	subscriptionID
	RuleID  int                     `json:"ruleId,omitempty"`
	Name    string                  `json:"name"`
	Enabled bool                    `json:"enabled"`
	Hops    []models.ChainProxyItem `json:"hops"`
	Target  models.TargetConfig     `json:"target"`
}

type chainEnableInput struct {
	chainReference
	Enabled bool `json:"enabled"`
}

type chainSortInput struct {
	subscriptionID
	RuleIDs []int `json:"ruleIds"`
}

type chainOptions struct {
	Nodes          pageResult[nodeSummary]         `json:"nodes"`
	Conditions     []models.NodeConditionFieldMeta `json:"conditionFields"`
	GroupTypes     []string                        `json:"groupTypes"`
	TemplateGroups []string                        `json:"templateGroups"`
}

func summarizeChainRule(rule models.SubscriptionChainRule) chainRuleSummary {
	return chainRuleSummary{rule.ID, rule.Name, rule.Enabled, rule.Sort}
}

func (s *Server) registerSubscriptionChains() {
	const module = "subscriptions"
	addRead(s, "subscription_chains_list", "List chain rule names, precedence and status.", module,
		func(_ context.Context, _ requestState, input chainRuleListInput) (pageResult[chainRuleSummary], error) {
			if err := input.normalize(); err != nil {
				return pageResult[chainRuleSummary]{}, err
			}
			if _, err := lookupSubscription(input.ID); err != nil {
				return pageResult[chainRuleSummary]{}, err
			}
			rules := models.GetChainRulesBySubscriptionID(input.ID)
			items := make([]chainRuleSummary, 0, len(rules))
			for _, rule := range rules {
				items = append(items, summarizeChainRule(rule))
			}
			return memoryPage(input.pageInput, items), nil
		})
	addRead(s, "subscription_chains_options", "List selectable nodes, conditions, group types, and groups in a local template.", module, subscriptionChainOptions)
	addRead(s, "subscription_chains_preview", "Preview saved chain rules and the nodes they affect.", module,
		func(_ context.Context, _ requestState, input subscriptionID) (services.SubscriptionChainPreviewResult, error) {
			sub, err := lookupSubscription(input.ID)
			if err != nil {
				return services.SubscriptionChainPreviewResult{}, err
			}
			if err := sub.GetSub("none"); err != nil {
				return services.SubscriptionChainPreviewResult{}, err
			}
			return services.BuildSubscriptionChainPreview(*sub), nil
		})
	addTool(s, "subscription_chains_save", "Create or replace a subscription chain rule. Omit ruleId to create.", requirement{module, "write"}, toolEffects{destructive: true},
		saveChainRule)
	addTool(s, "subscription_chains_set_enabled", "Enable or disable a saved chain rule.", requirement{module, "write"}, toolEffects{idempotent: true},
		func(_ context.Context, _ requestState, input chainEnableInput) (chainRuleSummary, error) {
			rule, err := lookupChainRule(input.chainReference)
			if err != nil {
				return chainRuleSummary{}, err
			}
			rule.Enabled = input.Enabled
			err = rule.Update()
			return summarizeChainRule(rule), err
		})
	addTool(s, "subscription_chains_delete", "Delete a saved chain rule.", requirement{module, "write"}, toolEffects{destructive: true},
		func(_ context.Context, _ requestState, input chainReference) (changeResult, error) {
			rule, err := lookupChainRule(input)
			if err != nil {
				return changeResult{}, err
			}
			err = rule.Delete()
			return changeResult{OK: err == nil}, err
		})
	addTool(s, "subscription_chains_sort", "Set rule precedence using the complete ordered list of rule IDs.", requirement{module, "write"}, toolEffects{idempotent: true},
		sortChainRules)
}

func lookupChainRule(input chainReference) (models.SubscriptionChainRule, error) {
	var rule models.SubscriptionChainRule
	if input.ID <= 0 || input.RuleID <= 0 {
		return rule, errArgument
	}
	if err := rule.GetByID(input.RuleID); err != nil {
		return rule, err
	}
	if rule.SubscriptionID != input.ID {
		return rule, errDenied
	}
	return rule, nil
}

func saveChainRule(_ context.Context, _ requestState, input chainSaveInput) (chainRuleSummary, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 100 || input.RuleID < 0 || len(input.Hops) == 0 || len(input.Hops) > 16 ||
		!slices.Contains([]string{"all", "conditions", "specified_node"}, input.Target.Type) ||
		(input.Target.Type == "specified_node" && input.Target.NodeID <= 0) ||
		(input.Target.Type == "conditions" && input.Target.Conditions == nil) ||
		!availableChainConditions(input.Target.Conditions) {
		return chainRuleSummary{}, errArgument
	}
	for _, hop := range input.Hops {
		if !slices.Contains([]string{"template_group", "custom_group", "dynamic_node", "specified_node"}, hop.Type) ||
			(hop.Type == "specified_node" && hop.NodeID <= 0) ||
			(strings.HasSuffix(hop.Type, "_group") && strings.TrimSpace(hop.GroupName) == "") ||
			!availableChainConditions(hop.NodeConditions) {
			return chainRuleSummary{}, errArgument
		}
	}
	if _, err := lookupSubscription(input.ID); err != nil {
		return chainRuleSummary{}, err
	}
	hops, err := json.Marshal(input.Hops)
	if err != nil {
		return chainRuleSummary{}, errArgument
	}
	target, err := json.Marshal(input.Target)
	if err != nil || len(hops)+len(target) > 65536 {
		return chainRuleSummary{}, errArgument
	}
	rule := models.SubscriptionChainRule{SubscriptionID: input.ID}
	if input.RuleID != 0 {
		rule, err = lookupChainRule(chainReference{subscriptionID: input.subscriptionID, RuleID: input.RuleID})
		if err != nil {
			return chainRuleSummary{}, err
		}
	}
	rule.Name, rule.Enabled, rule.ChainConfig, rule.TargetConfig = name, input.Enabled, string(hops), string(target)
	if input.RuleID == 0 {
		err = rule.Append()
	} else {
		err = rule.Update()
	}
	return summarizeChainRule(rule), err
}

func availableChainConditions(conditions *models.TagConditions) bool {
	return conditions == nil || (len(conditions.Conditions) <= 64 && !slices.ContainsFunc(conditions.Conditions, func(c models.TagCondition) bool {
		return strings.EqualFold(strings.TrimSpace(c.Field), "link")
	}))
}

func sortChainRules(_ context.Context, _ requestState, input chainSortInput) (changeResult, error) {
	if !validIDs(input.RuleIDs) {
		return changeResult{}, errArgument
	}
	rules := models.GetChainRulesBySubscriptionID(input.ID)
	if len(rules) != len(input.RuleIDs) {
		return changeResult{}, errConflict
	}
	pending := make(map[int]bool, len(rules))
	for _, rule := range rules {
		pending[rule.ID] = true
	}
	for _, id := range input.RuleIDs {
		if !pending[id] {
			return changeResult{}, errArgument
		}
		delete(pending, id)
	}
	err := models.UpdateChainRulesSort(input.RuleIDs)
	return changeResult{OK: err == nil}, err
}

func subscriptionChainOptions(_ context.Context, _ requestState, input chainRuleListInput) (chainOptions, error) {
	if err := input.normalize(); err != nil {
		return chainOptions{}, err
	}
	sub, err := lookupSubscription(input.ID)
	if err != nil {
		return chainOptions{}, err
	}
	if err := sub.GetSub("none"); err != nil {
		return chainOptions{}, err
	}
	nodes := make([]nodeSummary, 0, len(sub.Nodes))
	for _, node := range sub.Nodes {
		nodes = append(nodes, summarizeNode(node))
	}
	fields := slices.DeleteFunc(slices.Clone(models.GetNodeConditionFields()), func(field models.NodeConditionFieldMeta) bool {
		return field.Value == "link" || field.Value == "dialer_proxy_name"
	})
	groups, err := savedTemplateGroupNames(sub.Config)
	return chainOptions{memoryPage(input.pageInput, nodes), fields, []string{"select", "url-test", "fallback", "load-balance"}, groups}, err
}

func savedTemplateGroupNames(config string) ([]string, error) {
	names := []string{}
	if config == "" {
		return names, nil
	}
	var settings struct {
		Clash string `json:"clash"`
	}
	if err := json.Unmarshal([]byte(config), &settings); err != nil {
		return nil, err
	}
	if settings.Clash == "" || strings.Contains(settings.Clash, "://") {
		return names, nil
	}
	content, err := services.ReadTemplateFile(templateDirectory, filepath.Base(settings.Clash), messageLimit)
	if err != nil {
		return nil, err
	}
	var template struct {
		Groups []struct{ Name string } `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal([]byte(content), &template); err != nil {
		return nil, err
	}
	for _, group := range template.Groups {
		if group.Name != "" {
			names = append(names, group.Name)
		}
	}
	return names, nil
}
