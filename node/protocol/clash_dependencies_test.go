package protocol

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"sublink/internal/proxygraph"

	mihomoconfig "github.com/metacubex/mihomo/config"
	"gopkg.in/yaml.v3"
)

func TestClashFiltersAutomaticDialerGroupsAfterDynamicUpdates(t *testing.T) {
	template := `proxy-groups:
  - name: IPWO前置
    type: select
    proxies: [__ALL_PROXIES__]
  - name: 超级前置
    type: select
    proxies: [IPWO-US]
  - name: 动态前置
    type: select
    include-all-proxies: true
    filter: '^(BASE|DYNAMIC)$'
`
	urls := []Urls{
		{Url: "socks5://user:pass@base.example:1080#BASE"},
		{Url: "socks5://us.example:1080#IPWO-US", DialerProxyName: "IPWO前置"},
		{Url: "socks5://hk.example:1080#IPWO-HK", DialerProxyName: "IPWO前置"},
		{Url: "socks5://bwg.example:1080#BWG-SOCKS", DialerProxyName: "超级前置"},
		{Url: "socks5://dynamic.example:1080#DYNAMIC", DialerProxyName: "动态前置"},
	}
	// Model an airport refresh which introduces an additional recursive member.
	for _, input := range [][]Urls{urls[:4], urls} {
		body, err := EncodeClash(input, clashDependencyTemplate(t, template))
		if err != nil {
			t.Fatal(err)
		}
		if err := CheckClashDependencies(body); err != nil {
			t.Fatal(err)
		}
		if _, err := mihomoconfig.Parse(body); err != nil {
			t.Fatalf("Mihomo rejected generated YAML: %v\n%s", err, body)
		}
		var parsed clashDependencyConfig
		if err := yaml.Unmarshal(body, &parsed); err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(parsed.Groups[0].Proxies, "BASE") || !slices.Equal(parsed.Groups[1].Proxies, []string{"IPWO-US"}) {
			t.Fatalf("lost a valid chain:\n%s", body)
		}
		for _, forbidden := range []string{"IPWO-US", "IPWO-HK", "BWG-SOCKS"} {
			if slices.Contains(parsed.Groups[0].Proxies, forbidden) {
				t.Fatalf("%q still forms a cycle:\n%s", forbidden, body)
			}
		}
		if len(input) == len(urls) && (isTruthyConfigValue(parsed.Groups[2].IncludeAllProxies) ||
			!slices.Equal(parsed.Groups[2].Proxies, []string{"BASE"})) {
			t.Fatalf("dynamic inclusion can re-add DYNAMIC:\n%s", body)
		}
		if len(parsed.Proxies) != len(input) || parsed.Proxies[1].Dialer != "IPWO前置" || parsed.Proxies[3].Dialer != "超级前置" {
			t.Fatalf("export changed original nodes or their valid dialers:\n%s", body)
		}
	}
}

func TestClashReportsExplicitProxyDependencyPaths(t *testing.T) {
	tests := []struct{ name, config, path string }{
		{"self", "proxies: [{name: A, dialer-proxy: A}]", "A → A"},
		{"two nodes", "proxies: [{name: A, dialer-proxy: B}, {name: B, dialer-proxy: A}]", "A → B → A"},
		{"explicit group", "proxies: [{name: A, dialer-proxy: Group}]\nproxy-groups: [{name: Group, type: select, proxies: [A]}]", "A → Group → A"},
		{"nested groups", "proxy-groups: [{name: G1, proxies: [G2]}, {name: G2, proxies: [G3]}, {name: G3, proxies: [G1]}]", "G1 → G2 → G3 → G1"},
		{"provider", `proxies: [{name: A, dialer-proxy: Group}]
proxy-groups: [{name: Group, use: [inline]}]
proxy-providers:
  inline:
    type: inline
    override: {dialer-proxy: A}
    payload: [{name: B, type: socks5}]
`, "A → Group → 提供者[inline]/B → A"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var cycle proxygraph.Cycle
			err := CheckClashDependencies([]byte(test.config))
			if !errors.As(err, &cycle) || strings.Join(cycle, " → ") != test.path {
				t.Fatalf("got %v, want %s", err, test.path)
			}
		})
	}
}

func TestClashDialerGroupRequiresConfiguredFallback(t *testing.T) {
	const group = "proxy-groups: [{name: upstream, type: select, proxies: [__ALL_PROXIES__], %s}]"
	urls := []Urls{{Url: "socks5://a.example:1080#A", DialerProxyName: "upstream"}}
	withoutFallback := fmt.Sprintf(group, "hidden: true")
	if body, err := EncodeClash(urls, clashDependencyTemplate(t, withoutFallback)); body != nil || err == nil || !strings.Contains(err.Error(), "upstream → A → upstream") {
		t.Fatalf("expected a full path and no output, got %s, %v", body, err)
	}
	withFallback := fmt.Sprintf(group, "empty-fallback: REJECT")
	body, err := EncodeClash(urls, clashDependencyTemplate(t, withFallback))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "兜底") || strings.Contains(string(body), "DIRECT") {
		t.Fatalf("missing configured fallback notice or unexpected direct route:\n%s", body)
	}
	if err := CheckClashDependencies(body); err != nil {
		t.Fatal(err)
	}
	if _, err := mihomoconfig.Parse(body); err != nil {
		t.Fatalf("Mihomo rejected safe fallback: %v", err)
	}
}

func TestClashChecksUnexpandedProviderOnDialerPath(t *testing.T) {
	const config = `proxies: [{name: A, dialer-proxy: Group}, {name: Base}]
proxy-groups: [{name: Group, use: [remote]}]
proxy-providers:
  remote:
    type: http
%s
`
	if err := CheckClashDependencies([]byte(fmt.Sprintf(config, ""))); err == nil || !strings.Contains(err.Error(), "remote") {
		t.Fatalf("expected unverifiable provider error, got %v", err)
	}
	if err := CheckClashDependencies([]byte(fmt.Sprintf(config, "    override: {dialer-proxy: Base}"))); err != nil {
		t.Fatal(err)
	}
}

func TestClashDialerGroupCanUseFallbackWhenInlineProviderHasNoMatchingMembers(t *testing.T) {
	template := `proxies: [{name: BASE, type: socks5, server: base.example, port: 1080}]
proxy-groups:
  - name: upstream
    type: select
    use: [local]
    filter: '^NO MATCH$'
    empty-fallback: BASE
proxy-providers:
  local:
    type: inline
    payload: [{name: available, type: socks5, server: inline.example, port: 1080}]
`
	body, err := EncodeClash([]Urls{{Url: "socks5://a.example:1080#A", DialerProxyName: "upstream"}}, clashDependencyTemplate(t, template))
	if err != nil {
		t.Fatal(err)
	}
	var config clashDependencyConfig
	if err := yaml.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(config.Groups[0].Proxies, []string{"BASE"}) {
		t.Fatalf("the configured fallback wasn't exported:\n%s", body)
	}
	if err := CheckClashDependencies(body); err != nil {
		t.Fatal(err)
	}
}

func clashDependencyTemplate(t *testing.T, template string) OutputConfig {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "clash-dependencies-*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	_, writeErr := file.WriteString(template)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		t.Fatal(err)
	}
	return OutputConfig{Clash: file.Name()}
}
