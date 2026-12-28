package protocol

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestSudokuOfficialShortLinkAndRawEdit(t *testing.T) {
	const payload = `{"n":"数独节点","h":"2001:db8::1","p":8443,"k":"example-key","a":"ascii","m":1081,"x":true,"hm":"ws","ht":true,"hh":"edge.example","hx":"auto","hy":"proxy"}`
	link := "SUDOKU://" + base64.URLEncoding.EncodeToString([]byte(payload))
	identity, err := ExtractLinkIdentity(link)
	if err != nil || identity.Protocol != "sudoku" || identity.Name != "数独节点" || identity.Address != "[2001:db8::1]:8443" {
		t.Fatalf("unexpected Sudoku identity: %+v, %v", identity, err)
	}
	parsed, err := ParseNodeLink(link)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Fields["CustomTables"] != "" || parsed.Fields["AEADMethod"] != "none" || parsed.Fields["TableType"] != "prefer_ascii" {
		t.Fatal("short-link defaults and editable fields were not resolved")
	}
	updated, err := UpdateNodeLinkFields(link, `{"Name":"renamed","PaddingMin":0,"CustomTables":"xpxvvpvv, vxpvxvvp"}`)
	if err != nil {
		t.Fatal(err)
	}
	target, err := DecodeSudokuURL(updated)
	if err != nil || target.Name != "renamed" || target.LocalPort != 1081 || target.PaddingMin != 0 || target.PaddingMax != 15 ||
		!target.PackedDownlink || !target.HTTPMaskTLS || target.HTTPMaskHost != "edge.example" || target.CustomTables != "xpxvvpvv, vxpvxvvp" {
		t.Fatalf("Sudoku edit lost node settings, decode error: %v", err)
	}
	if !SupportsClientForLink(updated, ClientClash) || !SupportsClientForLink(updated, ClientMihomo) ||
		SupportsClientForLink(updated, ClientV2ray) || SupportsClientForLink(updated, ClientSurge) {
		t.Fatal("unexpected Sudoku client support")
	}
}

func TestSudokuClashRoundTrip(t *testing.T) {
	const document = `
name: original
type: sudoku
server: 2001:db8::2
port: 443
key: example-key
padding-min: 0
padding-max: 0
table-type: up_entropy_down_ascii
custom-tables: [xpxvvpvv, vxpvxvvp]
enable-pure-downlink: false
multiplex: "off"
http-mask: false
http-mask-mode: poll
http-mask-multiplex: auto
path-root: legacy
httpmask:
  mode: ws
  tls: true
  host: front.example:443
  multiplex: "on"
mptcp: true
dialer-proxy: base
additional-field: keep
`
	var imported Proxy
	if err := yaml.Unmarshal([]byte(document), &imported); err != nil {
		t.Fatal(err)
	}
	link, err := EncodeProxyLink(imported)
	if err != nil {
		t.Fatal(err)
	}
	extra, err := EncodeClashExtra(imported)
	if err != nil || strings.TrimSpace(extra) != "additional-field: keep" {
		t.Fatalf("unexpected retained fields: %q, %v", extra, err)
	}
	rebuilt, err := LinkToProxy(Urls{Url: link, ClashExtra: extra}, OutputConfig{Udp: true})
	if err != nil {
		t.Fatal(err)
	}
	if GenerateProxyContentHash(imported) != GenerateProxyContentHash(rebuilt) {
		t.Fatal("Sudoku content hash changed during YAML round trip")
	}
	data, err := yaml.Marshal(rebuilt)
	if err != nil {
		t.Fatal(err)
	}
	var exported map[string]any
	if err := yaml.Unmarshal(data, &exported); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"name": "original", "type": "sudoku", "server": "2001:db8::2", "port": 443, "key": "example-key",
		"padding-min": 0, "padding-max": 0, "padding-rate": 0, "table-type": "up_entropy_down_ascii", "aead-method": "chacha20-poly1305",
		"custom-tables": []any{"xpxvvpvv", "vxpvxvvp"}, "enable-pure-downlink": false, "multiplex": "on",
		"httpmask": map[string]any{"mode": "ws", "tls": true, "host": "front.example:443", "path-root": "legacy"},
		"udp":      true, "mptcp": true, "dialer-proxy": "base", "additional-field": "keep",
	}
	if !reflect.DeepEqual(exported, want) {
		t.Fatalf("unexpected Sudoku export:\n%s", data)
	}
}

func TestSudokuPaddingYAMLRoundTrip(t *testing.T) {
	const baseYAML = "name: sudoku\ntype: sudoku\nserver: example.org\nport: 443\nkey: example-key\n"
	for _, test := range []struct {
		name, padding string
		min, max      int
		rate          float64
	}{
		{"legacy defaults", "", 10, 30, 0.30},
		{"legacy range", "padding-min: 5\npadding-max: 25\n", 5, 25, 0.25},
		{"legacy maximum only", "padding-max: 0\n", 0, 0, 0},
		{"legacy minimum only", "padding-min: 40\n", 40, 40, 0.40},
		{"new format only", "padding-rate: 0.125\n", 0, 13, 0.125},
		{"zero overrides legacy range", "padding-min: 5\npadding-max: 25\npadding-rate: 0\n", 5, 25, 0},
		{"full rate", "padding-rate: 1\n", 0, 100, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			var imported Proxy
			if err := yaml.Unmarshal([]byte(baseYAML+test.padding), &imported); err != nil {
				t.Fatal(err)
			}
			link, err := EncodeProxyLink(imported)
			if err != nil {
				t.Fatal(err)
			}
			rebuilt, err := LinkToProxy(Urls{Url: link}, OutputConfig{})
			if err != nil {
				t.Fatal(err)
			}
			data, err := yaml.Marshal(rebuilt)
			if err != nil {
				t.Fatal(err)
			}
			if err := yaml.Unmarshal(data, &rebuilt); err != nil {
				t.Fatal(err)
			}
			padding := rebuilt.SudokuOptions
			if padding.PaddingRate == nil || *padding.PaddingRate != test.rate ||
				padding.PaddingMin == nil || *padding.PaddingMin != test.min ||
				padding.PaddingMax == nil || *padding.PaddingMax != test.max {
				t.Fatalf("unexpected exported padding:\n%s", data)
			}
			if GenerateProxyContentHash(imported) != GenerateProxyContentHash(rebuilt) {
				t.Fatal("Sudoku content hash changed during padding round trip")
			}
		})
	}
}

func TestSudokuPaddingEditAndRetainedYAML(t *testing.T) {
	const payload = `{"h":"example.org","p":443,"k":"example-key"}`
	link := sudokuURLPrefix + base64.RawURLEncoding.EncodeToString([]byte(payload))
	output, err := LinkToProxy(Urls{Url: link}, OutputConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if rate := output.SudokuOptions.PaddingRate; rate == nil || *rate != 0.15 {
		t.Fatalf("official short link did not retain the legacy maximum: %v", rate)
	}

	const extra = "padding-rate: 0.125\n"
	fromExtra, err := LinkToProxy(Urls{Url: link, ClashExtra: extra}, OutputConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if rate := fromExtra.SudokuOptions.PaddingRate; rate == nil || *rate != 0.125 {
		t.Fatalf("retained padding-rate was not restored: %v", rate)
	}

	for _, edit := range []struct {
		fields string
		rate   float64
	}{
		{`{"PaddingRate":"0.375"}`, 0.375},
		{`{"PaddingRate":0}`, 0},
		{`{"PaddingRate":""}`, 0.125},
	} {
		link, err = UpdateNodeLinkFields(link, edit.fields)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := ParseNodeLink(link)
		if err != nil {
			t.Fatal(err)
		}
		edited, err := LinkToProxy(Urls{Url: link, ClashExtra: extra}, OutputConfig{})
		if err != nil {
			t.Fatal(err)
		}
		rate := edited.SudokuOptions.PaddingRate
		if rate == nil || *rate != edit.rate {
			t.Fatalf("edit %s: unexpected padding rate %v", edit.fields, rate)
		}
		if edit.fields != `{"PaddingRate":""}` && parsed.Fields["PaddingRate"] != edit.rate {
			t.Fatalf("edit %s: unexpected raw field %v", edit.fields, parsed.Fields["PaddingRate"])
		}
	}
	for _, fields := range []string{`{"PaddingRate":-0.1}`, `{"PaddingRate":1.1}`, `{"PaddingRate":"NaN"}`} {
		if _, err := UpdateNodeLinkFields(link, fields); err == nil {
			t.Fatalf("accepted invalid padding edit %s", fields)
		}
	}
}

func TestSudokuRejectsInvalidLinks(t *testing.T) {
	for _, payload := range []string{
		`{"h":"example.org","p":443}`,
		`{"p":443,"k":"key"}`,
		`{"h":"example.org","p":65536,"k":"key"}`,
		`{"h":"example.org","p":443,"k":"key","padding-min":16}`,
		`{"h":"example.org","p":443,"k":"key","hm":"unknown"}`,
		`{"h":"example.org","p":443,"k":"key","a":"invalid"}`,
	} {
		if _, err := DecodeSudokuURL(sudokuURLPrefix + base64.RawURLEncoding.EncodeToString([]byte(payload))); err == nil {
			t.Fatalf("accepted invalid Sudoku payload %s", payload)
		}
	}
	if _, err := DecodeSudokuURL("sudoku://not+base64url"); err == nil {
		t.Fatal("accepted invalid Sudoku encoding")
	}
}

func TestSudokuClashFieldsDoNotCaptureOtherProtocolExtras(t *testing.T) {
	var proxy Proxy
	if err := yaml.Unmarshal([]byte("type: vless\nmultiplex: {enabled: true}\npath-root: custom\n"), &proxy); err != nil {
		t.Fatal(err)
	}
	extra, err := EncodeClashExtra(proxy)
	if err != nil || !strings.Contains(extra, "multiplex: {enabled: true}") || !strings.Contains(extra, "path-root: custom") {
		t.Fatalf("expected both unknown attributes, got %q, %v", extra, err)
	}
}
