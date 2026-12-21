package api

import (
	"fmt"
	"strings"

	"sublink/models"
)

// A resolved dialer carries its rule so the preview and exporter use the same result.
type clashDialer struct {
	name  string
	rule  *models.SubscriptionChainRule
	entry string
}

type clashDialerPlan struct {
	names         map[int]string
	aliases       map[string]string
	intermediates map[string]clashDialer
	targets       map[int]clashDialer
	groups        []models.CustomProxyGroup
}

func buildClashDialerPlan(nodes []models.Node, rules []models.SubscriptionChainRule, names map[int]string) clashDialerPlan {
	plan := clashDialerPlan{
		names:         names,
		aliases:       buildDialerProxyNameMap(nodes, names),
		intermediates: make(map[string]clashDialer),
		targets:       make(map[int]clashDialer),
	}
	groups := make(map[string]models.CustomProxyGroup)
	for _, node := range nodes {
		result, rule := models.MatchSubscriptionChainRule(node, rules, nodes, names)
		if result == nil {
			if name := plan.nodeDefault(node); len(rules) > 0 && name != "" {
				plan.targets[node.ID] = clashDialer{name: name}
			}
			continue
		}
		entry := result.Links[0].ProxyName
		plan.targets[node.ID] = clashDialer{name: result.FinalDialer, rule: rule, entry: entry}
		for _, link := range result.Links {
			if !link.IsGroup && link.DialerProxy != "" {
				plan.addIntermediate(link.ProxyName, clashDialer{name: link.DialerProxy, rule: rule, entry: entry})
			}
		}
		for _, group := range result.CustomGroups {
			if _, exists := groups[group.Name]; !exists {
				groups[group.Name] = group
			}
		}
		for name, dialer := range result.GroupMemberDialerMap {
			plan.addIntermediate(name, clashDialer{name: dialer, rule: rule, entry: entry})
		}
	}
	for _, group := range models.CollectCustomProxyGroups(rules, nodes, names) {
		if resolved, ok := groups[group.Name]; ok {
			group = resolved
		} else if len(group.Proxies) == 0 {
			continue
		}
		plan.groups = append(plan.groups, group)
	}
	return plan
}

func (p clashDialerPlan) addIntermediate(name string, dialer clashDialer) {
	if _, exists := p.intermediates[name]; !exists {
		p.intermediates[name] = dialer
	}
}

func (p clashDialerPlan) resolve(node models.Node, name string) clashDialer {
	result, found := p.intermediates[name]
	if !found {
		result, found = p.targets[node.ID]
	}
	if !found {
		result.name = p.nodeDefault(node)
	}
	result.name = normalizeDialerProxyName(result.name, p.aliases)
	return result
}

func (p clashDialerPlan) nodeDefault(node models.Node) string {
	if node.DialerProxyNodeID > 0 && !node.OmitsSubscriptionDialer() {
		if finalName, ok := p.names[node.DialerProxyNodeID]; ok {
			return finalName
		}
		return fmt.Sprintf("#%d", node.DialerProxyNodeID)
	}
	return node.SubscriptionDialerName()
}

func addDialerProxyNameAlias(aliasToFinal map[string]string, conflicts map[string]bool, alias, finalName string) {
	alias = strings.TrimSpace(alias)
	finalName = strings.TrimSpace(finalName)
	if alias == "" || finalName == "" || conflicts[alias] {
		return
	}
	if existing, exists := aliasToFinal[alias]; exists && existing != finalName {
		delete(aliasToFinal, alias)
		conflicts[alias] = true
		return
	}
	aliasToFinal[alias] = finalName
}

func buildDialerProxyNameMap(nodes []models.Node, nodeNameMap map[int]string) map[string]string {
	aliasToFinal := make(map[string]string)
	conflicts := make(map[string]bool)
	for _, n := range nodes {
		finalName := nodeNameMap[n.ID]
		addDialerProxyNameAlias(aliasToFinal, conflicts, finalName, finalName)
		addDialerProxyNameAlias(aliasToFinal, conflicts, n.EffectiveName(), finalName)
		addDialerProxyNameAlias(aliasToFinal, conflicts, n.Name, finalName)
		addDialerProxyNameAlias(aliasToFinal, conflicts, n.LinkName, finalName)
	}
	return aliasToFinal
}

func normalizeDialerProxyName(name string, dialerProxyNameMap map[string]string) string {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" {
		return ""
	}
	if finalName, ok := dialerProxyNameMap[trimmedName]; ok {
		return finalName
	}
	return trimmedName
}
