package protocol

import (
	"slices"

	"gopkg.in/yaml.v3"
)

// CompleteClashProxyList restores dialer groups when a converter returns only
// the proxies section. Converter-supplied groups and proxy fields are preserved.
func CompleteClashProxyList(source, converted []byte) ([]byte, error) {
	var result map[string]any
	if err := yaml.Unmarshal(converted, &result); err != nil {
		return nil, err
	}
	if _, hasGroups := result["proxy-groups"]; hasGroups {
		return converted, CheckClashDependencies(converted)
	}

	var output clashDependencyConfig
	if err := yaml.Unmarshal(converted, &output); err != nil {
		return nil, err
	}
	var pending []string
	for _, proxy := range output.Proxies {
		if proxy.Dialer != "" {
			pending = append(pending, proxy.Dialer)
		}
	}
	if len(pending) == 0 {
		return converted, nil
	}

	var config clashDependencyConfig
	if err := yaml.Unmarshal(source, &config); err != nil {
		return nil, err
	}
	groups := make(map[string]clashDependencyGroup, len(config.Groups))
	for _, group := range config.Groups {
		groups[group.Name] = group
	}
	neededGroups := make(map[string]bool)
	neededProviders := make(map[string]bool)
	for len(pending) > 0 {
		name := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		group, found := groups[name]
		if !found || neededGroups[name] {
			continue
		}
		neededGroups[name] = true
		pending = append(pending, group.Proxies...)
		providers := group.Use
		if isTruthyConfigValue(group.IncludeAll) || isTruthyConfigValue(group.IncludeAllProviders) {
			providers = make([]string, 0, len(config.Providers))
			for provider := range config.Providers {
				providers = append(providers, provider)
			}
		}
		for _, provider := range providers {
			if neededProviders[provider] {
				continue
			}
			definition, exists := config.Providers[provider]
			if !exists {
				continue
			}
			neededProviders[provider] = true
			pending = append(pending, definition.Proxy, definition.Dialer)
			if definition.Override.Dialer != nil {
				pending = append(pending, *definition.Override.Dialer)
			} else {
				for _, member := range definition.Payload {
					pending = append(pending, member.Dialer)
				}
			}
		}
	}

	if len(neededGroups) == 0 {
		return converted, CheckClashDependencies(converted)
	}
	var raw map[string]any
	if err := yaml.Unmarshal(source, &raw); err != nil {
		return nil, err
	}
	sourceGroups, _ := raw["proxy-groups"].([]any)
	result["proxy-groups"] = slices.DeleteFunc(sourceGroups, func(entry any) bool {
		fields, _ := entry.(map[string]any)
		name, _ := fields["name"].(string)
		return !neededGroups[name]
	})
	if _, hasProviders := result["proxy-providers"]; !hasProviders && len(neededProviders) > 0 {
		sourceProviders, _ := raw["proxy-providers"].(map[string]any)
		providers := make(map[string]any, len(neededProviders))
		for name := range neededProviders {
			providers[name] = sourceProviders[name]
		}
		result["proxy-providers"] = providers
	}
	body, err := yaml.Marshal(result)
	if err != nil {
		return nil, err
	}
	if err := CheckClashDependencies(body); err != nil {
		return nil, err
	}
	return body, nil
}
