package protocol

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"sublink/internal/testutil"

	"gopkg.in/yaml.v3"
)

func TestMasqueShareLinkCompatibility(t *testing.T) {
	key, privateKey, publicKey := testutil.GenerateECDSAKey(t)
	pkcs8, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8URL := base64.RawURLEncoding.EncodeToString(pkcs8)
	publicDER, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil {
		t.Fatal(err)
	}
	publicKeyPin := sha256.Sum256(publicDER)

	testCases := []struct {
		name, link, server, network string
		port                        int
	}{
		{
			name: "userinfo and IPv6", server: "2001:db8::10", network: "h2", port: 8443,
			link: "masque://" + url.User(pkcs8URL).String() + "@[2001:db8::10]:8443/?publickey=" + url.QueryEscape(publicKey) +
				"&address=192.0.2.2%2F24%2C2001%3Adb8%3A%3A2&vhttp=h2#M%C3%A1sque",
		},
		{
			name: "camel case query and implicit port", server: "edge.example", network: "h3", port: 443,
			link: "MASQUE://edge.example?privateKey=" + privateKey + "&publicKey=" + publicKey +
				"&ip=192.0.2.2/24,%202001:db8::2&cc=cubic&keepalive=30&udp=1&flag=CDN#M%C3%A1sque",
		},
		{
			name: "explicit public key with matching pin", server: "192.0.2.40", network: "h3", port: 500,
			link: "masque://" + url.User(privateKey).String() + "@192.0.2.40:500?address=192.0.2.2/24,2001:db8::2" +
				"&publickey=" + url.QueryEscape(publicKey) + "&transport=h3&insecure=0&packets=1242&pin=" + hex.EncodeToString(publicKeyPin[:]) + "#M%C3%A1sque",
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := DecodeMasqueURL(tc.link)
			if err != nil {
				t.Fatal(err)
			}
			if got.Name != "Másque" || got.Server != tc.server || got.Port != tc.port || got.Network != tc.network ||
				got.PrivateKey != privateKey || got.PublicKey != publicKey || got.IPv4 != "192.0.2.2/24" || got.IPv6 != "2001:db8::2/128" {
				t.Fatalf("unexpected MASQUE node fields")
			}
			canonical := EncodeMasqueURL(got)
			decoded, err := DecodeMasqueURL(canonical)
			if err != nil || decoded != got {
				t.Fatalf("canonical link failed to round trip: %v", err)
			}
		})
	}
}

func TestMasqueYAMLAndRawFieldsRoundTrip(t *testing.T) {
	_, privateKey, _ := testutil.GenerateECDSAKey(t)
	_, _, publicKey := testutil.GenerateECDSAKey(t)
	config := fmt.Sprintf(
		"name: masqué\ntype: masque\nserver: 2001:db8::5\nport: 500\nprivate-key: %s\npublic-key: %s\n", privateKey, publicKey) +
		"ip: 192.0.2.2\nipv6: 2001:db8::2/128\nnetwork: h2\nmtu: 1400\nudp: true\n" +
		"sni: edge.example\nuri: https://edge.example/masque?q=a%25b\n" +
		"name-cert-verify: legacy\nskip-cert-verify: true\nhandshake-timeout: 11\n" +
		"congestion-controller: bbr\ncwnd: 77\nbbr-profile: conservative\n" +
		"ip-stack: {mode: mips, congestion-controller: bbr3}\n" +
		"remote-dns-resolve: true\ndns: ['https://dns.example/dns-query', '192.0.2.53']\n" +
		"tfo: true\nmptcp: true\ninterface-name: eth0\nrouting-mark: 77\nip-version: ipv6-prefer\n" +
		"dialer-proxy: gateway\nfuture-flag: true\n"
	var imported Proxy
	if err := yaml.Unmarshal([]byte(config), &imported); err != nil {
		t.Fatal(err)
	}
	link, err := EncodeProxyLink(imported)
	if err != nil {
		t.Fatal(err)
	}
	extra, err := EncodeClashExtra(imported)
	if err != nil {
		t.Fatal(err)
	}
	rebuilt, err := LinkToProxy(Urls{Url: link, ClashExtra: extra}, OutputConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if GenerateProxyContentHash(imported) != GenerateProxyContentHash(rebuilt) {
		t.Fatal("equivalent YAML and share link have different hashes")
	}
	encoded, err := yaml.Marshal(rebuilt)
	if err != nil {
		t.Fatal(err)
	}
	encodedJSON, err := json.Marshal(rebuilt)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "masqueoptions:") || strings.Contains(string(encodedJSON), "\"MasqueOptions\"") {
		t.Fatal("the codec's internal options must not appear as a serialized container")
	}
	var roundTrip Proxy
	if err := yaml.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatal(err)
	}
	expected := convertProxyToMasque(imported)
	if err := expected.normalize(); err != nil {
		t.Fatal(err)
	}
	if convertProxyToMasque(roundTrip) != expected ||
		!strings.Contains(string(encoded), "future-flag: true") || !strings.Contains(string(encoded), "name-cert-verify: legacy") {
		t.Fatal("Mihomo fields were lost during YAML export")
	}
	changed := expected
	changed.CWND++
	if GenerateProxyContentHash(changed.toProxy()) == GenerateProxyContentHash(expected.toProxy()) {
		t.Fatal("MASQUE-specific YAML settings must be part of the content hash")
	}
	parsed, err := ParseNodeLink(link)
	if err != nil || parsed.Protocol != "masque" || parsed.Fields["IPStackMode"] != "mips" || parsed.Fields["PrivateKey"] != privateKey {
		t.Fatalf("unexpected raw fields: %v", err)
	}
	edited, err := UpdateNodeLinkFields(link, `{"Server":"2001:db8::6","Port":8443,"Name":"renamed","DNS":"198.51.100.53\n192.0.2.53"}`)
	if err != nil {
		t.Fatal(err)
	}
	editedProxy, err := LinkToProxy(Urls{Url: edited}, OutputConfig{})
	if err != nil {
		t.Fatal(err)
	}
	expected.Server, expected.Port, expected.Name, expected.DNS = "2001:db8::6", 8443, "renamed", "198.51.100.53\n192.0.2.53"
	if convertProxyToMasque(editedProxy) != expected || GenerateProxyContentHash(editedProxy) == GenerateProxyContentHash(rebuilt) {
		t.Fatal("editing raw fields failed to preserve MASQUE settings or change the hash")
	}
	if _, err := UpdateNodeLinkFields(link, "{\"PrivateKey\":\"invalid-secret\"}"); err == nil || strings.Contains(err.Error(), "invalid-secret") {
		t.Fatalf("invalid private key result: %v", err)
	}
}

func TestMasqueOutputAndValidation(t *testing.T) {
	_, privateKey, publicKey := testutil.GenerateECDSAKey(t)
	link := EncodeMasqueURL(Masque{Server: "test.example", Port: 443, PrivateKey: privateKey, PublicKey: publicKey,
		IPv4: "192.0.2.2", DialerProxy: "link-dialer"})
	withoutDialer, err := LinkToProxy(Urls{Url: link, OmitDialerProxy: true}, OutputConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if withoutDialer.Dialer_proxy != "" {
		t.Fatalf("embedded dialer was retained: %q", withoutDialer.Dialer_proxy)
	}
	for _, mode := range []string{"h2", "h3", masqueL4} {
		t.Run(mode, func(t *testing.T) {
			for _, enableUDP := range []bool{false, true} {
				edited, err := UpdateNodeLinkFields(link, fmt.Sprintf("{\"Network\":%q,\"UDP\":%t}", mode, enableUDP))
				if err != nil {
					t.Fatal(err)
				}
				got, err := LinkToProxy(Urls{Url: edited, DialerProxyName: "selected-dialer"},
					OutputConfig{Cert: true, Udp: true})
				if err != nil {
					t.Fatal(err)
				}
				if got.Skip_cert_verify || got.Udp != (enableUDP && mode != masqueL4) || got.Dialer_proxy != "selected-dialer" {
					t.Fatalf("incorrect output settings for node UDP=%t", enableUDP)
				}
			}
		})
	}
	for _, edit := range []string{
		"{\"Network\":\"auto\"}", "{\"IPv4\":\"\"}", "{\"IPv4\":\"2001:db8::2\"}", "{\"Port\":65536}", "{\"MTU\":-1}",
		"{\"HandshakeTimeout\":-1}", "{\"URI\":\"https://edge.example/{target}\"}", "{\"URI\":\"http://edge.example/\"}",
	} {
		if _, err := UpdateNodeLinkFields(link, edit); err == nil {
			t.Errorf("accepted invalid edit %s", edit)
		}
	}
	linkWithoutName, _, _ := strings.Cut(link, "#")
	for _, raw := range []string{
		"masque://private-secret@[broken", "masque://private-secret@edge.example?%",
		"masque://" + url.User(privateKey).String() + "@edge.example?ip=192.0.2.2",
		strings.Replace(link, "vhttp=h3", "vhttp=h3&transport=h2", 1),
		linkWithoutName + "&pin=incorrect", linkWithoutName + "&inner=unsupported",
	} {
		if _, err := DecodeMasqueURL(raw); err == nil || strings.Contains(err.Error(), "private-secret") || strings.Contains(err.Error(), privateKey) {
			t.Errorf("invalid input returned an unsafe or missing error: %v", err)
		}
	}
	if !SupportsClientForLink(link, ClientClash) || !SupportsClientForLink(link, ClientMihomo) ||
		SupportsClientForLink(link, ClientV2ray) || SupportsClientForLink(link, ClientSurge) {
		t.Fatal("unexpected MASQUE client support")
	}
}
