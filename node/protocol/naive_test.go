package protocol

import (
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestNaiveShareLinks(t *testing.T) {
	for _, test := range []struct {
		link, transport, address string
	}{
		{"NAIVE+HTTPS://u%40ser:p%3A%40%26@[2001:db8::10]#Naive%20%E6%B5%8B%E8%AF%95", "https", "[2001:db8::10]:443"},
		{"naive+quic://edge.example:8443", "quic", "edge.example:8443"},
		{"naive+http://edge.example/", "http", "edge.example:80"},
		{"naive://edge.example", "https", "edge.example:443"},
		{"naiveproxy://edge.example", "https", "edge.example:443"},
	} {
		t.Run(test.link, func(t *testing.T) {
			identity, err := ExtractLinkIdentity(test.link)
			if err != nil || identity.Protocol != "naive" || identity.Address != test.address {
				t.Fatalf("unexpected NaiveProxy identity: %+v, %v", identity, err)
			}
			proxy, err := LinkToProxy(Urls{Url: test.link}, OutputConfig{Udp: true})
			if err != nil {
				t.Fatal(err)
			}
			if proxy.Type != "naive" || proxy.Protocol != test.transport || proxy.Udp {
				t.Fatal("unexpected proxy type, transport or default UDP setting")
			}
			if test.transport == "https" && strings.Contains(test.link, "@") &&
				(proxy.Username != "u@ser" || proxy.Password != "p:@&" || proxy.Name != "Naive 测试") {
				t.Fatal("escaped credentials or name did not decode")
			}
			canonical, err := EncodeProxyLink(proxy)
			if err != nil || !strings.HasPrefix(canonical, "naive+"+test.transport+"://") {
				t.Fatalf("unexpected canonical NaiveProxy link: %v", err)
			}
			if !SupportsClientForLink(test.link, ClientMihomo) || !SupportsClientForLink(test.link, ClientClash) ||
				SupportsClientForLink(test.link, ClientSurge) {
				t.Fatal("NaiveProxy client compatibility was not registered")
			}
		})
	}

	meta := GetProtocolMeta("naive")
	if meta == nil || !slices.Contains(meta.Aliases, "naive+https://") || !slices.Contains(meta.Aliases, "naive+quic://") {
		t.Fatal("NaiveProxy share schemes are missing from UI metadata")
	}
	for _, name := range []string{"Password", "Options.ExtraHeaders"} {
		if !slices.ContainsFunc(meta.Fields, func(field FieldMeta) bool { return field.Name == name && field.Secret }) {
			t.Fatalf("NaiveProxy field %s must be masked in the editor", name)
		}
	}
}

func TestNaiveV2rayLinkFormat(t *testing.T) {
	if !ProtocolSupportsClient("naive", ClientV2ray) {
		t.Fatal("NaiveProxy v2ray subscription support was not registered")
	}
	for _, test := range []struct {
		name string
		link string
		want string
	}{
		{
			name: "HTTPS alias and escaped credentials",
			link: "NAIVEPROXY://alice:pass%3A%26@[2001:db8::10]#HTTPS",
			want: "naive+https://alice:pass%3A&@[2001:db8::10]:443?security=tls#HTTPS",
		},
		{
			name: "QUIC connection options",
			link: "naive+quic://edge.example:8443?sni=tls.example&insecure-concurrency=2&udp=true&udp-over-tcp=true#QUIC",
			want: "naive+quic://edge.example:8443?insecure-concurrency=2&security=tls&sni=tls.example&udp=true&udp-over-tcp=true#QUIC",
		},
		{
			name: "v2rayN URI defaults",
			link: "naive+https://edge.example?security=tls&type=tcp&headerType=none#HTTPS",
			want: "naive+https://edge.example:443?security=tls#HTTPS",
		},
		{name: "plaintext transport", link: "naive+http://edge.example"},
		{name: "custom trust root", link: "naive+https://edge.example?ca=fixture"},
		{name: "enabled ECH", link: "naive+https://edge.example?ech=true"},
		{name: "custom headers", link: "naive+https://edge.example?extra-headers=X-Fixture%3A%20value"},
		{name: "invalid security", link: "naive+https://edge.example?security=reality"},
	} {
		t.Run(test.name, func(t *testing.T) {
			link, ok := FormatLinkForClient(test.link, ClientV2ray)
			if link != test.want || ok != (test.want != "") {
				t.Fatalf("v2ray link = %q, supported = %t, want %q", link, ok, test.want)
			}
			if !ok {
				return
			}
			before, err := decodeNaiveLink(test.link)
			if err != nil {
				t.Fatal(err)
			}
			after, err := decodeNaiveLink(link)
			if err != nil || after != before {
				t.Fatalf("v2ray link failed to preserve NaiveProxy settings: %v", err)
			}
		})
	}
}

func TestNaiveYAMLRoundTrip(t *testing.T) {
	const config = `name: Naive node
type: naive
server: "2001:db8::10"
port: 8443
username: alice
password: "p:@&"
protocol: quic
sni: edge.example
ca: |
  -----BEGIN CERTIFICATE-----
  Example
  -----END CERTIFICATE-----
ech-opts: {enable: true, config: AAE=, query-server-name: ech.example}
extra-headers: |
  X-Example: one
  X-Other: two
insecure-concurrency: 2
idle-timeout: 600
tunnel-timeout: 1800
udp: true
udp-over-tcp: "true"
udp-over-tcp-version: 2
tfo: true
mptcp: true
interface-name: eth0
routing-mark: 7
ip-version: ipv6-prefer
dialer-proxy: upstream
future-option: retained
`
	var imported Proxy
	if err := yaml.Unmarshal([]byte(config), &imported); err != nil {
		t.Fatal(err)
	}
	stored, err := EncodeProxyLink(imported)
	if err != nil {
		t.Fatal(err)
	}
	extra, err := EncodeClashExtra(imported)
	if err != nil || extra != "future-option: retained\n" {
		t.Fatalf("unexpected retained options: %q, %v", extra, err)
	}
	proxy, err := LinkToProxy(Urls{Url: stored, ClashExtra: extra}, OutputConfig{})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := yaml.Marshal(proxy)
	if err != nil {
		t.Fatal(err)
	}
	var exported Proxy
	if err := yaml.Unmarshal(encoded, &exported); err != nil {
		t.Fatal(err)
	}
	want, err := naiveNodeFromProxy(imported)
	if err != nil {
		t.Fatal(err)
	}
	got, err := naiveNodeFromProxy(exported)
	if err != nil || got != want || !strings.Contains(string(encoded), "future-option: retained") {
		t.Fatalf("NaiveProxy settings changed during YAML round trip: %v", err)
	}
	if GenerateProxyContentHash(exported) != GenerateProxyContentHash(imported) {
		t.Fatal("equivalent NaiveProxy settings must have the same content hash")
	}

	edited, err := UpdateNodeLinkFields(stored, `{"Name":"Edited","Transport":"https","Options.ExtraHeaders":"X-Test: updated\nX-Other: two"}`)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := ParseNodeLink(edited)
	if err != nil || fields.Fields["Name"] != "Edited" || fields.Fields["Transport"] != "https" ||
		fields.Fields["Options.ExtraHeaders"] != "X-Test: updated\r\nX-Other: two" || fields.Fields["ECHEnabled"] != true {
		t.Fatalf("raw edit failed to preserve NaiveProxy settings: %v", err)
	}
	override, err := LinkToProxy(Urls{Url: edited, DialerProxyName: "override"}, OutputConfig{})
	if err != nil || override.Dialer_proxy != "override" {
		t.Fatalf("configured dialer did not override the NaiveProxy link: %v", err)
	}
	omitted, err := LinkToProxy(Urls{Url: edited, OmitDialerProxy: true}, OutputConfig{})
	if err != nil || omitted.Dialer_proxy != "" {
		t.Fatalf("adapter could not omit the NaiveProxy dialer: %v", err)
	}
	if GenerateProxyContentHash(override) == GenerateProxyContentHash(imported) {
		t.Fatal("a transport or header edit must affect the content hash")
	}
}

func TestNaiveRejectsInvalidSettings(t *testing.T) {
	for _, link := range []string{
		"naive+https://user:fixture-secret@",
		"naive+https://user:fixture-secret@edge.example:",
		"naive+https://edge.example:0",
		"naive+https://edge.example:65536",
		"naive+https://2001:db8::10:443",
		"naive+https://edge.example/path",
		"naive+https://edge.example?extra-headers=X%3A%20a%00b",
		"naive+https://edge.example?extra-headers=%ZZ",
		"naive+https://edge.example?udp=bad",
		"naive+https://edge.example?udp=true&udp=false",
		"naive+https://edge.example?udp-over-tcp-version=3",
		"naive+https://edge.example?idle-timeout=-1",
		"naive+https://edge.example?insecure=1",
		"naive+http://edge.example?ech=true",
	} {
		if _, err := ExtractLinkIdentity(link); err == nil || strings.Contains(err.Error(), "fixture-secret") {
			t.Errorf("invalid link accepted or credentials leaked: %v", err)
		}
	}
	if _, err := UpdateNodeLinkFields("naive+https://edge.example", `{"Transport":"socks5"}`); err == nil {
		t.Fatal("raw edit accepted an invalid transport")
	}
	if _, err := EncodeProxyLink(Proxy{Type: "naive", Server: "edge.example", Port: 443, Skip_cert_verify: true}); err == nil {
		t.Fatal("YAML import accepted an unsupported verification setting")
	}
}

func TestNaiveClashHostReplacementPreservesSNI(t *testing.T) {
	config := OutputConfig{ReplaceServerWithHost: true, HostMap: map[string]string{"edge.example": "192.0.2.10"}}
	for _, test := range []struct {
		query, wantSNI string
	}{
		{"", "edge.example"},
		{"?sni=tls.example", "tls.example"},
	} {
		link := "naive+https://edge.example" + test.query + "#Naive"
		proxy, err := LinkToProxy(Urls{Url: link}, config)
		if err != nil || proxy.Sni != test.wantSNI {
			t.Fatalf("NaiveProxy SNI with host replacement = %q, want %q, error: %v", proxy.Sni, test.wantSNI, err)
		}
	}
}
