package protocol

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"sublink/internal/proxygraph"
	"sublink/utils"

	"github.com/dlclark/regexp2/v2"
	"gopkg.in/yaml.v3"
)

type clashDependencyProxy struct {
	Name   string
	Type   string
	Dialer string `yaml:"dialer-proxy"`
}

type clashMemberFilter struct {
	Filter        string
	ExcludeFilter string `yaml:"exclude-filter"`
	ExcludeType   string `yaml:"exclude-type"`
}

type clashDependencyGroup struct {
	clashMemberFilter   `yaml:",inline"`
	Name                string
	Proxies             []string
	Use                 []string
	UseURL              []string `yaml:"use-url"`
	IncludeAll          any      `yaml:"include-all"`
	IncludeAllProxies   any      `yaml:"include-all-proxies"`
	IncludeAllProviders any      `yaml:"include-all-providers"`
	EmptyFallback       string   `yaml:"empty-fallback"`
}

type clashDependencyProvider struct {
	clashMemberFilter `yaml:",inline"`
	Type              string
	Proxy             string
	Dialer            string `yaml:"dialer-proxy"`
	Payload           []clashDependencyProxy
	Override          struct {
		Dialer      *string                            `yaml:"dialer-proxy"`
		Prefix      string                             `yaml:"additional-prefix"`
		Suffix      string                             `yaml:"additional-suffix"`
		Expressions []string                           `yaml:"override-expr"`
		Rename      []struct{ Pattern, Target string } `yaml:"proxy-name"`
	}
}

type clashAutomaticMembers struct {
	start, count      int
	syntheticFallback bool
}

type clashDependencyConfig struct {
	Proxies   []clashDependencyProxy
	Groups    []clashDependencyGroup             `yaml:"proxy-groups"`
	Providers map[string]clashDependencyProvider `yaml:"proxy-providers"`
}

// CheckClashDependencies verifies output from scripts and converters, whose
// member lists are explicit because their generation provenance is unavailable.
func CheckClashDependencies(data []byte) error {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return err
	}
	return checkClashDocument(&document, nil, nil)
}

type clashDependencyGraph struct {
	*proxygraph.Graph
	names       map[string]bool
	dialers     []string
	missing     map[string]error
	unavailable map[string]string
	providers   map[string]clashExpandedProvider
}

type clashExpandedProvider struct {
	members []clashDependencyProxy
	opaque  bool
}

func (g *clashDependencyGraph) addDialer(name, dialer string) {
	g.Add(name, dialer)
	if dialer != "" {
		g.dialers = append(g.dialers, name)
		if !g.names[dialer] {
			g.missing[name] = proxygraph.Missing(name, dialer)
		}
	}
}

func checkClashDocument(document, groupNodes *yaml.Node, automatic map[int]clashAutomaticMembers) error {
	var config clashDependencyConfig
	if err := document.Decode(&config); err != nil {
		return err
	}
	g := clashDependencyGraph{
		Graph: proxygraph.New(), names: make(map[string]bool),
		missing: make(map[string]error), unavailable: make(map[string]string),
		providers: make(map[string]clashExpandedProvider),
	}
	for _, name := range []string{"DIRECT", "REJECT", "REJECT-DROP", "COMPATIBLE", "PASS", "PASS-RULE"} {
		g.names[name] = true
	}
	for _, proxy := range config.Proxies {
		g.names[proxy.Name] = true
	}
	for _, group := range config.Groups {
		g.names[group.Name] = true
	}
	for _, proxy := range config.Proxies {
		g.addDialer(proxy.Name, proxy.Dialer)
	}

	providerNames := make([]string, 0, len(config.Providers))
	for name := range config.Providers {
		providerNames = append(providerNames, name)
	}
	slices.Sort(providerNames)
	allProxies := slices.Clone(config.Proxies)
	slices.SortStableFunc(allProxies, func(a, b clashDependencyProxy) int { return strings.Compare(a.Name, b.Name) })

	candidates := make([][]string, len(config.Groups))
	explicit := make([][]string, len(config.Groups))
	providerMembers := make([]bool, len(config.Groups))
	for i, group := range config.Groups {
		g.Add(group.Name, group.EmptyFallback)
		auto := automatic[i]
		for j, member := range group.Proxies {
			switch {
			case auto.syntheticFallback:
				// The renderer's legacy fallback is only used outside dialer chains.
			case j >= auto.start && j < auto.start+auto.count:
				candidates[i] = append(candidates[i], member)
			default:
				explicit[i] = append(explicit[i], member)
				g.Add(group.Name, member)
				if !g.names[member] {
					g.missing[group.Name] = proxygraph.Missing(group.Name, member)
				}
			}
		}
		if err := config.expandGroup(&g, group, allProxies, providerNames, &candidates[i], &providerMembers[i]); err != nil {
			return err
		}
		if groupNodes == nil {
			for _, member := range candidates[i] {
				g.Add(group.Name, member)
			}
		}
	}
	if err := g.Check(); err != nil {
		return err
	}

	// Inserting outgoing edges from a group cannot change which vertices
	// already reach that group. One reverse traversal checks all its candidates.
	firstCycles := make([]proxygraph.Cycle, len(config.Groups))
	if groupNodes != nil {
		for i, group := range config.Groups {
			if len(candidates[i]) == 0 {
				continue
			}
			ancestors := g.PathsTo(group.Name)
			candidates[i] = slices.DeleteFunc(candidates[i], func(member string) bool {
				if _, closes := ancestors[member]; closes {
					if firstCycles[i] == nil {
						firstCycles[i] = proxygraph.ClosingCycle(group.Name, member, ancestors)
					}
					return true
				}
				g.Add(group.Name, member)
				return false
			})
		}
	}

	reachable := make(map[string]bool)
	if err := g.Walk(g.dialers, func(name string) error {
		reachable[name] = true
		if err := g.missing[name]; err != nil {
			return err
		}
		if provider, ok := g.unavailable[name]; ok {
			return fmt.Errorf("无法验证前置代理使用的动态代理提供者 %q 的成员，请配置固定前置或使用内联成员", provider)
		}
		return nil
	}); err != nil {
		return err
	}
	rewritten := false
	for i, group := range config.Groups {
		_, generated := automatic[i]
		includeProxies := isTruthyConfigValue(group.IncludeAll) || isTruthyConfigValue(group.IncludeAllProxies)
		empty := len(explicit[i])+len(candidates[i]) == 0 && !providerMembers[i]
		if empty && (reachable[group.Name] || firstCycles[i] != nil) {
			if group.EmptyFallback == "" || !g.names[group.EmptyFallback] || slices.ContainsFunc(config.Groups, func(other clashDependencyGroup) bool {
				return other.Name == group.EmptyFallback
			}) {
				if firstCycles[i] != nil {
					return fmt.Errorf("前置代理组 %q 过滤后没有可用成员，请配置安全兜底: %w", group.Name, firstCycles[i])
				}
				return fmt.Errorf("前置代理组 %q 没有可用成员，请配置有效的 empty-fallback 或显式兜底成员", group.Name)
			}
			if groupNodes != nil {
				if err := updateClashSafeMembers(groupNodes.Content[i], group, nil, group.EmptyFallback, firstCycles[i]); err != nil {
					return err
				}
				rewritten = true
			} else if len(group.Proxies) == 0 && !includeProxies {
				return fmt.Errorf("前置代理组 %q 没有可用成员，请将 %q 加入 proxies", group.Name, group.EmptyFallback)
			}
			continue
		}
		if groupNodes == nil || firstCycles[i] == nil {
			continue
		}
		// Both expansion modes insert a contiguous run of candidates. Keeping
		// explicit members on either side also keeps the template's priority.
		safe := candidates[i]
		if generated && !includeProxies {
			at := automatic[i].start
			safe = slices.Concat(explicit[i][:at], safe, explicit[i][at:])
		} else {
			safe = slices.Concat(explicit[i], safe)
		}
		if err := updateClashSafeMembers(groupNodes.Content[i], group, safe, "", firstCycles[i]); err != nil {
			return err
		}
		rewritten = true
	}
	if rewritten {
		// A shared YAML anchor can affect groups other than the one rewritten.
		return checkClashDocument(document, nil, nil)
	}
	return nil
}

func updateClashSafeMembers(node *yaml.Node, group clashDependencyGroup, names []string, fallback string, cycle proxygraph.Cycle) error {
	if node.Kind == yaml.AliasNode {
		var fields map[string]any
		if err := node.Decode(&fields); err != nil {
			return err
		}
		if err := replaceClashNode(node, fields); err != nil {
			return err
		}
	}
	list, err := clashSequence(node, "proxies", group.Proxies)
	if err != nil {
		return err
	}
	if fallback != "" {
		names = []string{fallback}
		list.HeadComment = fmt.Sprintf("前置代理组 %q 没有可用成员，使用已配置的兜底 %q", group.Name, fallback)
		utils.Warn("%s", list.HeadComment)
	}
	if cycle != nil {
		utils.Debug("前置代理组 %q 已过滤成环成员: %s", group.Name, cycle)
	}
	// Reuse member nodes to retain existing quoting and comments.
	entries := make(map[string][]*yaml.Node)
	for _, entry := range list.Content {
		entries[entry.Value] = append(entries[entry.Value], entry)
	}
	list.Content = nil
	for _, name := range names {
		if existing := entries[name]; len(existing) > 0 {
			list.Content = append(list.Content, existing[0])
			entries[name] = existing[1:]
		} else {
			list.Content = append(list.Content, clashMemberNodes([]string{name})...)
		}
	}
	if isTruthyConfigValue(group.IncludeAll) || isTruthyConfigValue(group.IncludeAllProxies) {
		if isTruthyConfigValue(group.IncludeAll) {
			setClashGroupFlag(node, "include-all-providers", true)
		}
		setClashGroupFlag(node, "include-all", false)
		setClashGroupFlag(node, "include-all-proxies", false)
	}
	return nil
}

func setClashGroupFlag(node *yaml.Node, key string, enabled bool) {
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			node.Content[i+1].SetString(fmt.Sprint(enabled))
			node.Content[i+1].Tag, node.Content[i+1].Style = "!!bool", 0
			return
		}
	}
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: fmt.Sprint(enabled)}
	node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}

func (c clashDependencyConfig) expandGroup(g *clashDependencyGraph, group clashDependencyGroup, proxies []clashDependencyProxy, providerNames []string, candidates *[]string, providerMembers *bool) error {
	includeAll := isTruthyConfigValue(group.IncludeAll)
	includeProxies := includeAll || isTruthyConfigValue(group.IncludeAllProxies)
	providers := group.Use
	if includeAll || isTruthyConfigValue(group.IncludeAllProviders) {
		providers = providerNames
	}
	if !includeProxies && len(providers) == 0 && len(group.UseURL) == 0 {
		return nil
	}
	// Group type exclusions use the client's adapter type names, which can
	// differ from the YAML protocol name. Keep those edges conservatively.
	filter := group.clashMemberFilter
	filter.ExcludeType = ""
	match, err := filter.matcher()
	if err != nil {
		return fmt.Errorf("代理组 %q: %w", group.Name, err)
	}
	if includeProxies {
		for _, proxy := range proxies {
			selected, err := match(proxy)
			if err != nil {
				return fmt.Errorf("代理组 %q: %w", group.Name, err)
			}
			if selected {
				*candidates = append(*candidates, proxy.Name)
			}
		}
	}
	for _, name := range providers {
		source, exists := c.Providers[name]
		if !exists {
			g.missing[group.Name] = proxygraph.Missing(group.Name, name)
			continue
		}
		available, err := source.addMembers(g, group.Name, name, match)
		if err != nil {
			return err
		}
		*providerMembers = *providerMembers || available
	}
	if len(group.UseURL) > 0 {
		id := group.Name + " [use-url]"
		g.Add(group.Name, id)
		g.unavailable[id] = id
		*providerMembers = true
	}
	return nil
}

func (p clashDependencyProvider) addMembers(g *clashDependencyGraph, group, name string, groupFilter func(clashDependencyProxy) (bool, error)) (bool, error) {
	id := "提供者[" + name + "]"
	expanded, exists := g.providers[name]
	if !exists {
		var err error
		expanded, err = p.expand(g, id, name)
		if err != nil {
			return false, fmt.Errorf("代理提供者 %q: %w", name, err)
		}
		g.providers[name] = expanded
	}
	available := expanded.opaque
	if expanded.opaque {
		g.Add(group, id)
	}
	for _, member := range expanded.members {
		selected, err := groupFilter(member)
		if err != nil {
			return false, fmt.Errorf("代理组 %q: %w", group, err)
		}
		if selected {
			g.Add(group, id+"/"+member.Name)
			available = true
		}
	}
	return available, nil
}

func (p clashDependencyProvider) expand(g *clashDependencyGraph, id, name string) (clashExpandedProvider, error) {
	dialer := p.Dialer
	if p.Override.Dialer != nil {
		dialer = *p.Override.Dialer
	}
	expanded := clashExpandedProvider{opaque: p.Type != "inline" || len(p.Override.Expressions) > 0}
	if expanded.opaque {
		g.Add(id, p.Proxy)
		g.addDialer(id, dialer)
		if (p.Override.Dialer == nil && p.Dialer == "") || len(p.Override.Expressions) > 0 {
			g.unavailable[id] = name
		}
	}
	match, err := p.matcher()
	if err != nil {
		return expanded, err
	}
	renames := make([]*regexp2.Regexp, len(p.Override.Rename))
	for i, rename := range p.Override.Rename {
		renames[i], err = compileClashFilter(rename.Pattern)
		if err != nil {
			return expanded, err
		}
	}
	members := make(map[string]string, len(p.Payload))
	seen := make(map[string]bool, len(p.Payload))
	for _, proxy := range p.Payload {
		selected, err := match(proxy)
		if err != nil {
			return expanded, err
		}
		if !selected || seen[proxy.Name] {
			continue
		}
		seen[proxy.Name] = true
		for i, rename := range p.Override.Rename {
			proxy.Name, err = renames[i].Replace(proxy.Name, rename.Target, -1, -1)
			if err != nil {
				return expanded, err
			}
		}
		proxy.Name = p.Override.Prefix + proxy.Name + p.Override.Suffix
		memberID := id + "/" + proxy.Name
		members[proxy.Name] = memberID
		g.names[memberID] = true
		expanded.members = append(expanded.members, proxy)
	}
	for _, proxy := range expanded.members {
		upstream := proxy.Dialer
		if dialer != "" || p.Override.Dialer != nil {
			upstream = dialer
		}
		if local, ok := members[upstream]; ok {
			g.addDialer(members[proxy.Name], local)
			if !g.names[upstream] {
				continue
			}
		}
		g.addDialer(members[proxy.Name], upstream)
	}
	return expanded, nil
}

func compileClashFilter(pattern string) (*regexp2.Regexp, error) {
	re, err := regexp2.Compile(pattern)
	if err != nil {
		return nil, err
	}
	re.MatchTimeout = 50 * time.Millisecond
	return re, nil
}

func (f clashMemberFilter) matcher() (func(clashDependencyProxy) (bool, error), error) {
	compile := func(list string) ([]*regexp2.Regexp, error) {
		if list == "" {
			return nil, nil
		}
		var patterns []*regexp2.Regexp
		for _, pattern := range strings.Split(list, "`") {
			p, err := compileClashFilter(pattern)
			if err != nil {
				return nil, err
			}
			patterns = append(patterns, p)
		}
		return patterns, nil
	}
	include, err := compile(f.Filter)
	if err != nil {
		return nil, err
	}
	exclude, err := compile(f.ExcludeFilter)
	if err != nil {
		return nil, err
	}
	types := strings.Split(f.ExcludeType, "|")
	matchAny := func(patterns []*regexp2.Regexp, name string) (bool, error) {
		for _, pattern := range patterns {
			if matched, err := pattern.MatchString(name); matched || err != nil {
				return matched, err
			}
		}
		return false, nil
	}
	return func(proxy clashDependencyProxy) (bool, error) {
		if slices.ContainsFunc(types, func(typ string) bool { return typ != "" && strings.EqualFold(typ, proxy.Type) }) {
			return false, nil
		}
		if excluded, err := matchAny(exclude, proxy.Name); excluded || err != nil {
			return false, err
		}
		if len(include) == 0 {
			return true, nil
		}
		return matchAny(include, proxy.Name)
	}, nil
}
