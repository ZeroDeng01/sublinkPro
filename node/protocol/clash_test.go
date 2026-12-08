package protocol

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	mihomoconfig "github.com/metacubex/mihomo/config"
	// config.Parse 通过 go:linkname 引用 hub/executor 中的实现，需要一并链接
	_ "github.com/metacubex/mihomo/hub/executor"
	"gopkg.in/yaml.v3"
)

func TestProxyBandwidthYAMLUnmarshal(t *testing.T) {
	tests := []struct {
		name     string
		yamlDoc  string
		wantUp   int
		wantDown int
		wantErr  string
	}{
		{name: "integer", yamlDoc: "up: 30\n", wantUp: 30},
		{name: "bare string", yamlDoc: "up: \"30\"\n", wantUp: 30},
		{name: "provider bare string pair", yamlDoc: "up: \"500\"\ndown: \"1000\"\n", wantUp: 500, wantDown: 1000},
		{name: "mbps string", yamlDoc: "up: \"30 Mbps\"\n", wantUp: 30},
		{name: "invalid suffix", yamlDoc: "up: \"30 bananas\"\n", wantErr: "无法解析带宽值"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var proxy Proxy
			err := yaml.Unmarshal([]byte(tt.yamlDoc), &proxy)
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("yaml.Unmarshal error = %v, want contains %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("yaml.Unmarshal failed: %v", err)
			}
			if got := int(proxy.Up); got != tt.wantUp {
				t.Fatalf("proxy.Up = %d, want %d", got, tt.wantUp)
			}
			if tt.wantDown != 0 {
				if got := int(proxy.Down); got != tt.wantDown {
					t.Fatalf("proxy.Down = %d, want %d", got, tt.wantDown)
				}
			}
		})
	}
}

// TestLinkToProxy_SS 测试 SS 链接转换为 Proxy 结构体
func TestLinkToProxy_SS(t *testing.T) {
	link := Urls{
		Url:             "ss://YWVzLTI1Ni1nY206dGVzdC1wYXNzd29yZA@example.com:8388#测试节点-SS",
		DialerProxyName: "",
	}
	config := OutputConfig{
		Udp:  true,
		Cert: true,
	}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "ss", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 8388, proxy.Port)
	assertEqualBool(t, "Udp", true, proxy.Udp)

	t.Logf("✓ SS LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_VMess 测试 VMess 链接转换为 Proxy 结构体
func TestLinkToProxy_VMess(t *testing.T) {
	// 创建一个 VMess 节点并编码
	vmess := Vmess{
		Add:  "example.com",
		Port: "443",
		Id:   "12345678-1234-1234-1234-123456789abc",
		Net:  "ws",
		Path: "/vmess",
		Tls:  "tls",
		Ps:   "测试节点-VMess",
		V:    "2",
	}
	encoded := EncodeVmessURL(vmess)

	link := Urls{Url: encoded}
	config := OutputConfig{Udp: true, Cert: true}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "vmess", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 443, proxy.Port)
	assertEqualString(t, "Uuid", vmess.Id, proxy.Uuid)

	t.Logf("✓ VMess LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_VLESS 测试 VLESS 链接转换为 Proxy 结构体
func TestLinkToProxy_VLESS(t *testing.T) {
	vless := VLESS{
		Name:   "测试节点-VLESS",
		Uuid:   "12345678-1234-1234-1234-123456789abc",
		Server: "example.com",
		Port:   443,
		Query: VLESSQuery{
			Security: "tls",
			Type:     "ws",
			Path:     "/vless",
		},
	}
	encoded := EncodeVLESSURL(vless)

	link := Urls{Url: encoded}
	config := OutputConfig{Udp: true, Cert: true}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "vless", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 443, proxy.Port)
	assertEqualString(t, "Uuid", vless.Uuid, proxy.Uuid)

	t.Logf("✓ VLESS LinkToProxy 测试通过，名称: %s", proxy.Name)
}

func TestLinkToProxy_VLESSXHTTP(t *testing.T) {
	vless := VLESS{
		Name:   "测试节点-VLESS-XHTTP",
		Uuid:   "12345678-1234-1234-1234-123456789abc",
		Server: "example.com",
		Port:   443,
		Query: VLESSQuery{
			Security:   "tls",
			Encryption: "mlkem768x25519plus.native.0rtt.test-key",
			Type:       "xhttp",
			Host:       "cdn.example.com",
			Path:       "/xhttp",
			Mode:       "stream-up",
			Extra:      `{"headers":{"User-Agent":"curl/8.0"},"noGRPCHeader":true,"downloadSettings":{"path":"/download"}}`,
		},
	}
	encoded := EncodeVLESSURL(vless)

	link := Urls{Url: encoded}
	config := OutputConfig{Udp: true, Cert: true}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "vless", proxy.Type)
	assertEqualString(t, "Network", "xhttp", proxy.Network)
	assertEqualString(t, "Encryption", vless.Query.Encryption, proxy.Encryption)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 443, proxy.Port)
	assertEqualString(t, "Uuid", vless.Uuid, proxy.Uuid)
	assertEqualString(t, "XHTTPPath", "/xhttp", mustString(t, "XHTTPPath", proxy.XHTTP_opts["path"]))
	assertEqualString(t, "XHTTPHost", "cdn.example.com", mustString(t, "XHTTPHost", proxy.XHTTP_opts["host"]))
	assertEqualString(t, "XHTTPMode", "stream-up", mustString(t, "XHTTPMode", proxy.XHTTP_opts["mode"]))
	headers := mustMap(t, "XHTTPHeader headers", proxy.XHTTP_opts["headers"])
	assertEqualString(t, "XHTTPHeader", "curl/8.0", mustString(t, "XHTTPHeader User-Agent", headers["User-Agent"]))
	downloadSettings := mustMap(t, "XHTTPDownloadPath download-settings", proxy.XHTTP_opts["download-settings"])
	assertEqualString(t, "XHTTPDownloadPath", "/download", mustString(t, "XHTTPDownloadPath path", downloadSettings["path"]))

	data, err := yaml.Marshal(proxy)
	if err != nil {
		t.Fatalf("YAML 编码失败: %v", err)
	}
	if !strings.Contains(string(data), "encryption: "+vless.Query.Encryption) {
		t.Fatalf("VLESS encryption 应出现在 YAML 输出中: %s", string(data))
	}

	t.Logf("✓ VLESS XHTTP LinkToProxy 测试通过，名称: %s", proxy.Name)
}

func TestLinkToProxy_VLESSPreservesTopLevelECH(t *testing.T) {
	vless := VLESS{
		Name:   "测试节点-VLESS-ECH",
		Uuid:   "12345678-1234-1234-1234-123456789abc",
		Server: "example.com",
		Port:   443,
		Query: VLESSQuery{
			Security: "tls",
			Type:     "ws",
			Path:     "/vless",
			Ech:      "BASE64_ECH_CONFIG",
		},
	}

	proxy, err := LinkToProxy(Urls{Url: EncodeVLESSURL(vless)}, OutputConfig{})
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualBool(t, "ECHEnable", true, mustBool(t, "ECHEnable", proxy.ECH_opts["enable"]))
	assertEqualString(t, "ECHConfig", vless.Query.Ech, mustString(t, "ECHConfig", proxy.ECH_opts["config"]))
	if len(proxy.XHTTP_opts) != 0 {
		t.Fatalf("顶层 ECH 不应被静默写入 xhttp-opts, 实际: %#v", proxy.XHTTP_opts)
	}
}

func TestLinkToProxy_VLESSDNSStyleECHUsesBestEffortECHOpts(t *testing.T) {
	vless := VLESS{
		Name:   "测试节点-VLESS-ECH-DNS",
		Uuid:   "12345678-1234-1234-1234-123456789abc",
		Server: "example.com",
		Port:   443,
		Query: VLESSQuery{
			Security: "tls",
			Type:     "ws",
			Path:     "/vless",
			Ech:      "encryptedsni.com+https://dns.alidns.com/dns-query",
		},
	}

	proxy, err := LinkToProxy(Urls{Url: EncodeVLESSURL(vless)}, OutputConfig{})
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualBool(t, "ECHEnable", true, mustBool(t, "ECHEnable", proxy.ECH_opts["enable"]))
	assertEqualString(t, "ECHQueryServerName", "encryptedsni.com", mustString(t, "ECHQueryServerName", proxy.ECH_opts["query-server-name"]))
	if _, exists := proxy.ECH_opts["config"]; exists {
		t.Fatalf("DNS 风格 ech 不应被错误写入 config: %#v", proxy.ECH_opts)
	}
}

func TestProxyYAMLMapsTopLevelECHToECHOpts(t *testing.T) {
	proxy := Proxy{
		Name:       "测试节点-VLESS-ECH-YAML",
		Type:       "vless",
		Server:     "example.com",
		Port:       443,
		Uuid:       "12345678-1234-1234-1234-123456789abc",
		Network:    "xhttp",
		Tls:        true,
		Servername: "example.com",
		ECH_opts: map[string]any{
			"enable": true,
			"config": "BASE64_ECH_CONFIG",
		},
		XHTTP_opts: map[string]any{
			"download-settings": map[string]any{
				"ech-opts": map[string]any{
					"config":            "base64-ech",
					"query-server-name": "dns.example.com",
				},
			},
		},
	}

	data, err := yaml.Marshal(proxy)
	if err != nil {
		t.Fatalf("YAML 编码失败: %v", err)
	}

	encoded := string(data)
	if !strings.Contains(encoded, "ech-opts") {
		t.Fatalf("顶层 ECH 应映射为 ech-opts: %s", encoded)
	}
	if !strings.Contains(encoded, "config: BASE64_ECH_CONFIG") {
		t.Fatalf("顶层 ECH config 应出现在 YAML 输出中: %s", encoded)
	}
	if !strings.Contains(encoded, "query-server-name") {
		t.Fatalf("ech-opts 子字段应保留在 YAML 输出中: %s", encoded)
	}
}

// TestLinkToProxy_Trojan 测试 Trojan 链接转换为 Proxy 结构体
func TestLinkToProxy_Trojan(t *testing.T) {
	trojan := Trojan{
		Name:     "测试节点-Trojan",
		Password: "test-password",
		Hostname: "example.com",
		Port:     443,
		Query: TrojanQuery{
			Security: "tls",
			Sni:      "sni.example.com",
		},
	}
	encoded := EncodeTrojanURL(trojan)

	link := Urls{Url: encoded}
	config := OutputConfig{Udp: true, Cert: true}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "trojan", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 443, proxy.Port)
	assertEqualString(t, "Password", trojan.Password, proxy.Password)

	t.Logf("✓ Trojan LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_HY2 测试 Hysteria2 链接转换为 Proxy 结构体
func TestLinkToProxy_HY2(t *testing.T) {
	hy2 := HY2{
		Name:     "测试节点-HY2",
		Host:     "example.com",
		Port:     443,
		Password: "test-password",
		Sni:      "sni.example.com",
	}
	encoded := EncodeHY2URL(hy2)

	link := Urls{Url: encoded}
	config := OutputConfig{Udp: true, Cert: true}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "hysteria2", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 443, proxy.Port)
	assertEqualString(t, "Password", hy2.Password, proxy.Password)

	t.Logf("✓ Hysteria2 LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_TUIC 测试 TUIC 链接转换为 Proxy 结构体
func TestLinkToProxy_TUIC(t *testing.T) {
	tuic := Tuic{
		Name:     "测试节点-TUIC",
		Host:     "example.com",
		Port:     443,
		Uuid:     "12345678-1234-1234-1234-123456789abc",
		Password: "test-password",
	}
	encoded := EncodeTuicURL(tuic)

	link := Urls{Url: encoded}
	config := OutputConfig{Udp: true, Cert: true}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "tuic", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 443, proxy.Port)

	t.Logf("✓ TUIC LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_Socks5 测试 Socks5 链接转换为 Proxy 结构体
func TestLinkToProxy_Socks5(t *testing.T) {
	socks5 := Socks5{
		Name:     "测试节点-Socks5",
		Server:   "example.com",
		Port:     1080,
		Username: "user",
		Password: "pass",
	}
	encoded := EncodeSocks5URL(socks5)

	link := Urls{Url: encoded}
	config := OutputConfig{}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "socks5", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 1080, proxy.Port)
	assertEqualString(t, "Username", socks5.Username, proxy.Username)

	t.Logf("✓ Socks5 LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_AnyTLS 测试 AnyTLS 链接转换为 Proxy 结构体
func TestLinkToProxy_AnyTLS(t *testing.T) {
	anytls := AnyTLS{
		Name:     "测试节点-AnyTLS",
		Server:   "example.com",
		Port:     443,
		Password: "test-password",
		SNI:      "sni.example.com",
	}
	encoded := EncodeAnyTLSURL(anytls)

	link := Urls{Url: encoded}
	config := OutputConfig{}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "anytls", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 443, proxy.Port)
	assertEqualString(t, "Password", anytls.Password, proxy.Password)

	t.Logf("✓ AnyTLS LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_SSR 测试 SSR 链接转换为 Proxy 结构体
func TestLinkToProxy_SSR(t *testing.T) {
	ssr := Ssr{
		Server:   "example.com",
		Port:     8388,
		Method:   "aes-256-cfb",
		Password: "test-password",
		Protocol: "origin",
		Obfs:     "plain",
		Qurey: Ssrquery{
			Remarks: "测试节点-SSR",
		},
	}
	encoded := EncodeSSRURL(ssr)

	link := Urls{Url: encoded}
	config := OutputConfig{Udp: true, Cert: true}

	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "ssr", proxy.Type)
	assertEqualString(t, "Server", "example.com", proxy.Server)
	assertEqualFlexPort(t, "Port", 8388, proxy.Port)
	assertEqualString(t, "Cipher", ssr.Method, proxy.Cipher)
	assertEqualString(t, "Password", ssr.Password, proxy.Password)
	assertEqualString(t, "Protocol", ssr.Protocol, proxy.Protocol)

	t.Logf("✓ SSR LinkToProxy 测试通过，名称: %s", proxy.Name)
}

// TestLinkToProxy_Hysteria 测试 Hysteria 链接转换为 Proxy 结构体
func TestLinkToProxy_Hysteria(t *testing.T) {
	hy := HY{
		Name:     "测试节点-HY",
		Host:     "example.com",
		Port:     443,
		Auth:     "auth-token",
		Peer:     "sni.example.com",
		Protocol: "udp",
		Insecure: 1,
		UpMbps:   50,
		DownMbps: 100,
		ALPN:     []string{"h3"},
	}

	link := Urls{Url: EncodeHYURL(hy)}
	proxy, err := LinkToProxy(link, OutputConfig{Cert: false})
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "hysteria", proxy.Type)
	assertEqualString(t, "Server", hy.Host, proxy.Server)
	assertEqualString(t, "Auth", hy.Auth, proxy.Auth_str)
	assertEqualString(t, "Peer", hy.Peer, proxy.Peer)
	assertEqualBool(t, "Udp", true, proxy.Udp)
	assertEqualBool(t, "SkipCertVerify", true, proxy.Skip_cert_verify)
}

// TestLinkToProxy_HTTP 测试 HTTP/HTTPS 链接转换为 Proxy 结构体
func TestLinkToProxy_HTTP(t *testing.T) {
	tests := []struct {
		name     string
		url      string
		tls      bool
		skipCert bool
		username string
		password string
		port     int
		sni      string
	}{
		{
			name:     "HTTP",
			url:      "http://user:pass@example.com:8080#HTTP节点",
			tls:      false,
			skipCert: false,
			username: "user",
			password: "pass",
			port:     8080,
			sni:      "",
		},
		{
			name:     "HTTPS",
			url:      "https://user:pass@example.com:8443?skip-cert-verify=true&sni=sni.example.com#HTTPS节点",
			tls:      true,
			skipCert: true,
			username: "user",
			password: "pass",
			port:     8443,
			sni:      "sni.example.com",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			proxy, err := LinkToProxy(Urls{Url: tt.url}, OutputConfig{})
			if err != nil {
				t.Fatalf("LinkToProxy 失败: %v", err)
			}

			assertEqualString(t, "Type", "http", proxy.Type)
			assertEqualString(t, "Server", "example.com", proxy.Server)
			assertEqualFlexPort(t, "Port", tt.port, proxy.Port)
			assertEqualString(t, "Username", tt.username, proxy.Username)
			assertEqualString(t, "Password", tt.password, proxy.Password)
			assertEqualBool(t, "Tls", tt.tls, proxy.Tls)
			assertEqualBool(t, "SkipCertVerify", tt.skipCert, proxy.Skip_cert_verify)
			assertEqualString(t, "Sni", tt.sni, proxy.Sni)
		})
	}
}

// TestLinkToProxy_WireGuard 测试 WireGuard 链接转换为 Proxy 结构体
func TestLinkToProxy_WireGuard(t *testing.T) {
	wg := WireGuard{
		Name:         "测试节点-WireGuard",
		Server:       "162.159.192.127",
		Port:         7152,
		PrivateKey:   "OOrigZsSjw2YaY4urjbbU4/BNOZKXqW6EYNm8XKLtkU=",
		PublicKey:    "bmXOC+F1FxEMF9dyiK2H5/1SUtzH0JuVo51h2wPfgyo=",
		PreSharedKey: "31aIhAPwktDGpH4JDhA8GNvjFXEf/a6+UaQRyOAiyfM=",
		IP:           "172.16.0.2",
		IPv6:         "2606:4700:110:82ce:bdeb:e72d:572a:e280",
		MTU:          1280,
		Reserved:     []int{1, 2, 3},
	}

	proxy, err := LinkToProxy(Urls{Url: EncodeWireGuardURL(wg)}, OutputConfig{})
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	assertEqualString(t, "Type", "wireguard", proxy.Type)
	assertEqualString(t, "Server", wg.Server, proxy.Server)
	assertEqualFlexPort(t, "Port", 7152, proxy.Port)
	assertEqualString(t, "PrivateKey", wg.PrivateKey, proxy.Private_key)
	assertEqualString(t, "PublicKey", wg.PublicKey, proxy.Public_key)
	assertEqualString(t, "PreSharedKey", wg.PreSharedKey, proxy.Pre_shared_key)
	assertEqualString(t, "IP", wg.IP, proxy.Ip)
	assertEqualString(t, "IPv6", wg.IPv6, proxy.Ipv6)
	assertEqualInt(t, "MTU", wg.MTU, proxy.Mtu)
	assertEqualBool(t, "Udp", true, proxy.Udp)
}

// TestLinkToProxy_UnsupportedScheme 测试不支持的协议
func TestLinkToProxy_UnsupportedScheme(t *testing.T) {
	link := Urls{Url: "unknown://example.com:443"}
	config := OutputConfig{}

	_, err := LinkToProxy(link, config)
	if err == nil {
		t.Error("应该返回错误，因为协议不支持")
	}

	if !strings.Contains(err.Error(), "unsupported") {
		t.Errorf("错误信息应该包含 'unsupported', 实际: %s", err.Error())
	}

	t.Log("✓ 不支持协议测试通过")
}

// TestLinkToProxy_HostReplacement 测试 Host 替换功能
func TestLinkToProxy_HostReplacement(t *testing.T) {
	ss := Ss{
		Name:   "测试节点",
		Server: "original.example.com",
		Port:   8388,
		Param: Param{
			Cipher:   "aes-256-gcm",
			Password: "password",
		},
	}
	encoded := EncodeSSURL(ss)

	link := Urls{Url: encoded}
	config := OutputConfig{
		ReplaceServerWithHost: true,
		HostMap: map[string]string{
			"original.example.com": "1.2.3.4",
		},
	}

	// 注意：LinkToProxy 本身不做替换，EncodeClash 中才做替换
	proxy, err := LinkToProxy(link, config)
	if err != nil {
		t.Fatalf("LinkToProxy 失败: %v", err)
	}

	// LinkToProxy 返回原始服务器地址
	assertEqualString(t, "Server", "original.example.com", proxy.Server)

	t.Log("✓ Host 替换配置测试通过")
}

// TestEncodeClash 使用真实模板验证 Clash 配置输出
func TestEncodeClash(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-template.yaml")
	template := "proxies: []\nproxy-groups:\n  - name: Proxy\n    type: select\n    proxies: []\n"
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	ss := Ss{
		Name:   "Clash-SS",
		Server: "original.example.com",
		Port:   8388,
		Param: Param{
			Cipher:   "aes-256-gcm",
			Password: "password",
		},
	}

	data, err := EncodeClash([]Urls{{Url: EncodeSSURL(ss)}}, OutputConfig{
		Clash:                 templatePath,
		Udp:                   true,
		ReplaceServerWithHost: true,
		HostMap: map[string]string{
			"original.example.com": "1.2.3.4",
		},
	})
	if err != nil {
		t.Fatalf("EncodeClash 失败: %v", err)
	}

	output := string(data)
	assertContains(t, "Clash代理名", output, "name: Clash-SS")
	assertContains(t, "Clash服务地址", output, "server: 1.2.3.4")
	assertContains(t, "Clash代理组", output, "- Clash-SS")
}

func TestDecodeClashWritesReadableFlags(t *testing.T) {
	const name = "[Crosswall]🇯🇵 日本AA1"
	const template = `# 示例 "\U0001F1EF" 不应替换
proxies: []
proxy-groups:
  - name: 🇯🇵 日本
    type: select
    proxies: [__ALL_PROXIES__]
dns:
  nameserver-policy: {"+.example.org": ["system"]}
pattern: &pattern "🇯🇵\\bJP\\b\\U0001F1EF"
alias: *pattern
labels: ["東京", "🚀", "🇸🇬"]
invisible: "node\U000E0061"
note: |
  字面 "\U0001F1EF"
port-as-text: "443"
`
	path := filepath.Join(t.TempDir(), "readable-flags.yaml")
	if err := os.WriteFile(path, []byte(template), 0o600); err != nil {
		t.Fatal(err)
	}
	data, err := DecodeClash([]Proxy{{Name: name, Type: "ss"}}, path)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	assertContains(t, "节点名称", out, `name: "[Crosswall]🇯🇵 日本AA1"`)
	assertContains(t, "组内引用", out, `proxies: ["[Crosswall]🇯🇵 日本AA1"]`)
	assertContains(t, "保留注释", out, `# 示例 "\U0001F1EF" 不应替换`)
	assertContains(t, "不可见标签", out, `invisible: "node\U000E0061"`)
	assertContains(t, "保留块文本", out, `字面 "\U0001F1EF"`)
	assertContains(t, "保留 DNS 格式", out, `{"+.example.org": ["system"]}`)
	assertContains(t, "保留字符串类型", out, `port-as-text: "443"`)
	assertContains(t, "行内多字节字符", out, `["東京", "🚀", "🇸🇬"]`)

	var fields map[string]any
	if err := yaml.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["alias"] != `🇯🇵\bJP\b\U0001F1EF` {
		t.Fatalf("正则或别名被改变: %q", fields["alias"])
	}
}

func TestReadableClashYAMLCommentLineBreaks(t *testing.T) {
	for _, sep := range []string{"\r", "\r\n", "\n", "\u0085", "\u2028", "\u2029"} {
		comment := "# 示例" + sep + "# note\n"
		input := comment + `name: "\U0001F1EF\U0001F1F5"` + "\n"
		want := comment + `name: "🇯🇵"` + "\n"
		assertEqualString(t, "注释换行后的位置", want, string(readableClashYAML([]byte(input))))
	}
}

func TestEncodeClashPreservesProviderGroupsAndEmoji(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-provider-template.yaml")
	template := `proxies: []
proxy-groups:
  - name: 🛠️ 手选单一节点
    type: select
    use: [Airport-A, Airport-B]
  - name: 🇭🇰 香港全自动
    type: url-test
    use: [Airport-A, Airport-B]
    filter: '(?i)(🇭🇰|香港|Hong Kong|\bHK\b)'
    url: https://cp.cloudflare.com/generate_204
    interval: 300
    tolerance: 80
`
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	ss := Ss{
		Name:   "Hong Kong-01",
		Server: "provider.example.com",
		Port:   8388,
		Param: Param{
			Cipher:   "aes-256-gcm",
			Password: "password",
		},
	}

	data, err := EncodeClash([]Urls{{Url: EncodeSSURL(ss)}}, OutputConfig{
		Clash: templatePath,
		Udp:   true,
	})
	if err != nil {
		t.Fatalf("EncodeClash 失败: %v", err)
	}

	output := string(data)
	assertContains(t, "provider组use字段", output, "Airport-A")

	var config map[string]any
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatalf("解析输出 YAML 失败: %v", err)
	}

	rawGroups, ok := config["proxy-groups"].([]any)
	if !ok || len(rawGroups) != 2 {
		t.Fatalf("proxy-groups 解析失败: %#v", config["proxy-groups"])
	}

	firstGroup, ok := rawGroups[0].(map[string]any)
	if !ok {
		t.Fatalf("第一个代理组类型错误: %#v", rawGroups[0])
	}
	if firstGroup["name"] != "🛠️ 手选单一节点" {
		t.Fatalf("第一个代理组名称错误: %#v", firstGroup["name"])
	}
	if _, exists := firstGroup["proxies"]; exists {
		t.Fatalf("use 组不应被强行注入 proxies: %#v", firstGroup)
	}
	if use, ok := firstGroup["use"].([]any); !ok || len(use) != 2 {
		t.Fatalf("use 组 providers 丢失: %#v", firstGroup["use"])
	}

	secondGroup, ok := rawGroups[1].(map[string]any)
	if !ok {
		t.Fatalf("第二个代理组类型错误: %#v", rawGroups[1])
	}
	if secondGroup["name"] != "🇭🇰 香港全自动" {
		t.Fatalf("第二个代理组名称错误: %#v", secondGroup["name"])
	}
	if _, exists := secondGroup["proxies"]; exists {
		t.Fatalf("带 filter 的 provider 组不应被强行注入 proxies: %#v", secondGroup)
	}
	if secondGroup["filter"] != "(?i)(🇭🇰|香港|Hong Kong|\\bHK\\b)" {
		t.Fatalf("filter 被意外改写: %#v", secondGroup["filter"])
	}
}

func TestEncodeClashPreservesMihomoDynamicGroups(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-mihomo-dynamic-template.yaml")
	template := `proxies: []
proxy-groups:
  - name: ♻️ 自动选择
    type: url-test
    url: http://www.gstatic.com/generate_204
    interval: 300
    tolerance: 50
    include-all-proxies: true
  - name: ⚖️ 负载均衡
    type: load-balance
    url: https://www.gstatic.com/generate_204
    interval: 300
    strategy: round-robin
    include-all-proxies: true
    filter: '(BWG|bwg)'
  - name: 📦 Provider全集
    type: select
    include-all-providers: true
`
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	ss := Ss{
		Name:   "BWG-HK-01",
		Server: "provider.example.com",
		Port:   8388,
		Param: Param{
			Cipher:   "aes-256-gcm",
			Password: "password",
		},
	}

	data, err := EncodeClash([]Urls{{Url: EncodeSSURL(ss)}}, OutputConfig{
		Clash: templatePath,
		Udp:   true,
	})
	if err != nil {
		t.Fatalf("EncodeClash 失败: %v", err)
	}

	var config map[string]any
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatalf("解析输出 YAML 失败: %v", err)
	}

	rawGroups, ok := config["proxy-groups"].([]any)
	if !ok || len(rawGroups) != 3 {
		t.Fatalf("proxy-groups 解析失败: %#v", config["proxy-groups"])
	}

	firstGroup, ok := rawGroups[0].(map[string]any)
	if !ok {
		t.Fatalf("第一个代理组类型错误: %#v", rawGroups[0])
	}
	if _, exists := firstGroup["proxies"]; exists {
		t.Fatalf("include-all-proxies 组不应被强行注入 proxies: %#v", firstGroup)
	}
	if includeAllProxies, ok := firstGroup["include-all-proxies"].(bool); !ok || !includeAllProxies {
		t.Fatalf("include-all-proxies 丢失: %#v", firstGroup["include-all-proxies"])
	}

	secondGroup, ok := rawGroups[1].(map[string]any)
	if !ok {
		t.Fatalf("第二个代理组类型错误: %#v", rawGroups[1])
	}
	if _, exists := secondGroup["proxies"]; exists {
		t.Fatalf("动态负载均衡组不应被强行注入 proxies: %#v", secondGroup)
	}
	if includeAllProxies, ok := secondGroup["include-all-proxies"].(bool); !ok || !includeAllProxies {
		t.Fatalf("load-balance 组 include-all-proxies 丢失: %#v", secondGroup["include-all-proxies"])
	}

	thirdGroup, ok := rawGroups[2].(map[string]any)
	if !ok {
		t.Fatalf("第三个代理组类型错误: %#v", rawGroups[2])
	}
	if _, exists := thirdGroup["proxies"]; exists {
		t.Fatalf("include-all-providers 组不应被强行注入 proxies: %#v", thirdGroup)
	}
	if includeAllProviders, ok := thirdGroup["include-all-providers"].(bool); !ok || !includeAllProviders {
		t.Fatalf("include-all-providers 丢失: %#v", thirdGroup["include-all-providers"])
	}
}

func TestEncodeClashSkipsNodeWithInvalidSNI(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-invalid-sni-template.yaml")
	template := "proxies: []\nproxy-groups:\n  - name: Proxy\n    type: select\n    proxies: []\n"
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	validHY2 := HY2{
		Name:     "Valid-HY2",
		Host:     "valid.example.com",
		Port:     443,
		Password: "secret",
		Sni:      "example.com",
	}
	badHY2 := HY2{
		Name:     "Bad-HY2-SNI",
		Host:     "bad.example.com",
		Port:     443,
		Password: "secret",
		Sni:      "https://t.me/wangcai2ð\x9F\x87ð\x9F\x87",
	}
	emojiPunycodeHY2 := HY2{
		Name:     "🇭🇰 Emoji-Punycode-HY2",
		Host:     "idn.example.com",
		Port:     443,
		Password: "secret",
		Sni:      "xn--bcher-kva.example",
	}
	ipSNIHY2 := HY2{
		Name:     "IP-SNI-HY2",
		Host:     "1.2.3.4",
		Port:     443,
		Password: "secret",
		Sni:      "1.2.3.4",
	}
	emptySNIHY2 := HY2{
		Name:     "Empty-SNI-HY2",
		Host:     "empty.example.com",
		Port:     443,
		Password: "secret",
	}
	badVLESS := VLESS{
		Name:   "Bad-VLESS-Servername",
		Uuid:   "12345678-1234-1234-1234-123456789abc",
		Server: "vless.example.com",
		Port:   443,
		Query: VLESSQuery{
			Security: "tls",
			Type:     "ws",
			Sni:      "bad\xff.example.com",
		},
	}

	data, err := EncodeClash([]Urls{
		{Url: EncodeHY2URL(validHY2)},
		{Url: EncodeHY2URL(badHY2)},
		{Url: EncodeHY2URL(emojiPunycodeHY2)},
		{Url: EncodeHY2URL(ipSNIHY2)},
		{Url: EncodeHY2URL(emptySNIHY2)},
		{Url: EncodeVLESSURL(badVLESS)},
	}, OutputConfig{
		Clash: templatePath,
		Udp:   true,
	})
	if err != nil {
		t.Fatalf("EncodeClash 失败: %v", err)
	}

	output := string(data)
	assertContains(t, "合法 HY2 节点", output, validHY2.Name)
	assertContains(t, "IP SNI 节点", output, ipSNIHY2.Name)
	assertContains(t, "空 SNI 节点", output, emptySNIHY2.Name)
	if strings.Contains(output, badHY2.Name) {
		t.Fatalf("非法 SNI 的节点不应出现在 Clash 输出中: %s", output)
	}
	if strings.Contains(output, badVLESS.Name) {
		t.Fatalf("非法 Servername 的节点不应出现在 Clash 输出中: %s", output)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("解析输出 YAML 失败: %v", err)
	}
	gotNames := make(map[string]bool, len(cfg.Proxies))
	for _, p := range cfg.Proxies {
		gotNames[p.Name] = true
	}
	for _, wantName := range []string{validHY2.Name, emojiPunycodeHY2.Name, ipSNIHY2.Name, emptySNIHY2.Name} {
		if !gotNames[wantName] {
			t.Fatalf("期望输出包含节点 %q, 实际节点集合: %#v", wantName, gotNames)
		}
	}
	for _, unwantedName := range []string{badHY2.Name, badVLESS.Name} {
		if gotNames[unwantedName] {
			t.Fatalf("非法节点 %q 不应出现在输出中, 实际节点集合: %#v", unwantedName, gotNames)
		}
	}

	t.Run("all invalid nodes returns empty proxy list", func(t *testing.T) {
		onlyBadData, err := EncodeClash([]Urls{
			{Url: EncodeHY2URL(badHY2)},
			{Url: EncodeVLESSURL(badVLESS)},
		}, OutputConfig{
			Clash: templatePath,
			Udp:   true,
		})
		if err != nil {
			t.Fatalf("全部节点被跳过时 EncodeClash 不应返回错误: %v", err)
		}

		var cfg map[string]any
		if err := yaml.Unmarshal(onlyBadData, &cfg); err != nil {
			t.Fatalf("解析输出 YAML 失败: %v", err)
		}
		proxies, ok := cfg["proxies"].([]any)
		if !ok {
			t.Fatalf("proxies 字段类型错误: %#v", cfg["proxies"])
		}
		if len(proxies) != 0 {
			t.Fatalf("全部节点非法时 proxies 应为空, 实际: %#v", proxies)
		}
	})
}

// loadClashWithMihomo 使用项目依赖中的 mihomo（config.Parse，与客户端加载配置走同一解析流程）解析生成的配置，
// 解析过程会校验代理组成员、空代理组以及 dialer-proxy 引用。
func loadClashWithMihomo(t *testing.T, data []byte) *mihomoconfig.Config {
	t.Helper()
	cfg, err := mihomoconfig.Parse(data)
	if err != nil {
		t.Fatalf("mihomo 拒绝加载生成的配置: %v\n%s", err, data)
	}
	return cfg
}

func clashGroupMembers(t *testing.T, data []byte) map[string][]string {
	t.Helper()
	var out struct {
		Groups []struct {
			Name    string   `yaml:"name"`
			Proxies []string `yaml:"proxies"`
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(data, &out); err != nil {
		t.Fatalf("解析输出 YAML 失败: %v", err)
	}
	groups := make(map[string][]string, len(out.Groups))
	for _, g := range out.Groups {
		groups[g.Name] = g.Proxies
	}
	return groups
}

func TestEncodeClashInvalidSNICleansReferencesAndLoadsInMihomo(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-invalid-sni-refs-template.yaml")
	template := `mode: rule
proxies: []
proxy-groups:
  - name: Proxy
    type: select
    proxies:
      - Auto
      - __ALL_PROXIES__
  - name: Auto
    type: url-test
    url: http://www.gstatic.com/generate_204
    interval: 300
    proxies:
      - __ALL_PROXIES__
  - name: Fixed-Mixed
    type: select
    proxies:
      - Bad-HY2
      - Good-HY2
  - name: Fixed-Only-Bad
    type: select
    proxies:
      - Bad-HY2
  - name: Fixed-Only-Dependent
    type: select
    proxies:
      - Via-Bad
      - Via-Via-Bad
rules:
  - MATCH,Proxy
`
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	hy2 := func(name, host, sni string) string {
		return EncodeHY2URL(HY2{Name: name, Host: host, Port: 443, Password: "secret", Sni: sni})
	}
	badSNI := "https://t.me/wangcai2\xc3\xb0\x9F\x87\xc3\xb0\x9F\x87"
	urls := []Urls{
		{Url: hy2("Good-HY2", "good.example.com", "example.com")},
		{Url: hy2("Bad-HY2", "bad.example.com", badSNI)},
		// 通过 dialer-proxy 依赖非法节点，以及二级依赖
		{Url: hy2("Via-Bad", "via.example.com", "example.com"), DialerProxyName: "Bad-HY2"},
		{Url: hy2("Via-Via-Bad", "via2.example.com", "example.com"), DialerProxyName: "Via-Bad"},
		// 依赖合法节点的 dialer-proxy 保持不变
		{Url: hy2("Via-Good", "via3.example.com", "example.com"), DialerProxyName: "Good-HY2"},
	}

	data, err := EncodeClash(urls, OutputConfig{
		Clash: templatePath,
		Udp:   true,
		CustomProxyGroups: []CustomProxyGroup{
			{Name: "Chain-Mixed", Type: "select", Proxies: []string{"Bad-HY2", "Good-HY2"}},
			{Name: "Chain-Only-Bad", Type: "url-test", Proxies: []string{"Bad-HY2", "Via-Bad"}},
		},
	})
	if err != nil {
		t.Fatalf("EncodeClash 失败: %v", err)
	}

	cfg := loadClashWithMihomo(t, data)
	for _, name := range []string{"Good-HY2", "Via-Good"} {
		if _, ok := cfg.Proxies[name]; !ok {
			t.Fatalf("期望 mihomo 加载节点 %q", name)
		}
	}
	for _, name := range []string{"Bad-HY2", "Via-Bad", "Via-Via-Bad"} {
		if _, ok := cfg.Proxies[name]; ok {
			t.Fatalf("节点 %q 应被移除", name)
		}
	}

	groups := clashGroupMembers(t, data)
	want := map[string]string{
		"Proxy":                "Auto,Good-HY2,Via-Good",
		"Auto":                 "Good-HY2,Via-Good",
		"Fixed-Mixed":          "Good-HY2",
		"Fixed-Only-Bad":       "REJECT",
		"Fixed-Only-Dependent": "REJECT",
		"Chain-Mixed":          "Good-HY2",
		"Chain-Only-Bad":       "REJECT",
	}
	for name, members := range want {
		if got := strings.Join(groups[name], ","); got != members {
			t.Fatalf("代理组 %q 成员错误: got %q, want %q", name, got, members)
		}
	}

	t.Run("all nodes filtered still loads", func(t *testing.T) {
		allBadTemplate := filepath.Join(tempDir, "clash-all-bad-template.yaml")
		tpl := `mode: rule
proxies: []
proxy-groups:
  - name: Proxy
    type: select
    proxies:
      - __ALL_PROXIES__
  - name: Empty
    type: select
    proxies: []
  - name: Fixed
    type: select
    proxies:
      - Bad-HY2
rules:
  - MATCH,Proxy
`
		if err := os.WriteFile(allBadTemplate, []byte(tpl), 0o600); err != nil {
			t.Fatalf("写入模板失败: %v", err)
		}
		data, err := EncodeClash([]Urls{
			{Url: hy2("Bad-HY2", "bad.example.com", badSNI)},
			{Url: hy2("Via-Bad", "via.example.com", "example.com"), DialerProxyName: "Bad-HY2"},
		}, OutputConfig{
			Clash:             allBadTemplate,
			Udp:               true,
			CustomProxyGroups: []CustomProxyGroup{{Name: "Chain", Type: "select", Proxies: []string{"Via-Bad"}}},
		})
		if err != nil {
			t.Fatalf("全部节点被跳过时 EncodeClash 不应返回错误: %v", err)
		}

		loadClashWithMihomo(t, data)
		groups := clashGroupMembers(t, data)
		for _, name := range []string{"Proxy", "Empty", "Fixed", "Chain"} {
			if got := strings.Join(groups[name], ","); got != "REJECT" {
				t.Fatalf("代理组 %q 应以 REJECT 兜底, 实际: %q", name, got)
			}
		}
	})
}

func TestEncodeClashPreservesCommentsAndOrder(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-comments-template.yaml")
	template := `# Clash template
mixed-port: 7890
dns:
  nameserver-policy:
    "+.z.example": ["system",  "223.5.5.5"] # DNS list
    "+.a.example": ['system']
    "+.linux.do": "https://example.com/query-dns"
proxies: null # generated proxies
proxy-groups:
  - type: select
    name: Select
    proxies:
      - "DIRECT" # built-in choice
      - __ALL_PROXIES__ # subscription nodes
      - 'Node 1' # same name, original member
      # - 'REJECT'
    hidden: false
rules:
  # - DOMAIN,a.example,DIRECT
  - MATCH,Select  # default
`
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	var urls []Urls
	for _, name := range []string{"Node 1", "Node 2"} {
		ss := Ss{
			Name:   name,
			Server: "example.com",
			Port:   8388,
			Param: Param{
				Cipher:   "aes-256-gcm",
				Password: "password",
			},
		}
		urls = append(urls, Urls{Url: EncodeSSURL(ss)})
	}
	data, err := EncodeClash(urls, OutputConfig{Clash: templatePath})
	if err != nil {
		t.Fatalf("EncodeClash 失败: %v", err)
	}

	// 逐段检查后续输出，验证注释、引号、行内列表和字段顺序。
	output := string(data)
	for _, part := range []string{
		"# Clash template", "mixed-port:", "dns:", "nameserver-policy:",
		"\"+.z.example\": [\"system\", \"223.5.5.5\"] # DNS list",
		"\"+.a.example\": ['system']", "\"+.linux.do\":", "proxies: # generated proxies",
		"name: Node 1", "name: Node 2", "proxy-groups:", "type: select", "name: Select",
		"\"DIRECT\" # built-in choice", "Node 1 # subscription nodes", "Node 2",
		"'Node 1' # same name, original member", "# - 'REJECT'", "hidden: false", "rules:",
		"# - DOMAIN,a.example,DIRECT", "MATCH,Select # default",
	} {
		assertContains(t, "模板注释和字段顺序", output, part)
		index := strings.Index(output, part)
		if index < 0 {
			return
		}
		output = output[index+len(part):]
	}
}

func TestDecodeClashPreservesCRLFComments(t *testing.T) {
	template := "# template\n# second line\nmode: rule\ndns:\n  # optional DNS\n  # fallback:\n  #   - 223.5.5.5\n  enable: false # disabled\nproxies: []\nproxy-groups: []\nrules: [MATCH,DIRECT]\n"
	var outputs []string
	for _, ending := range []struct {
		name string
		text string
	}{
		{name: "lf", text: template},
		{name: "crlf", text: strings.ReplaceAll(template, "\n", "\r\n")},
	} {
		templatePath := filepath.Join(t.TempDir(), "clash-comments-"+ending.name+".yaml")
		if err := os.WriteFile(templatePath, []byte(ending.text), 0o600); err != nil {
			t.Fatalf("写入模板失败: %v", err)
		}
		data, err := DecodeClash(nil, templatePath)
		if err != nil {
			t.Fatalf("DecodeClash 失败: %v", err)
		}
		output := string(data)
		assertContains(t, "连续模板注释", output, "# template\n# second line\nmode: rule")
		assertContains(t, "注释中的备用 DNS 配置", output, "  # optional DNS\n  # fallback:\n  #   - 223.5.5.5\n  enable: false # disabled")
		outputs = append(outputs, output)
	}
	assertEqualString(t, "LF 与 CRLF 转换结果", outputs[0], outputs[1])
}

func TestDecodeClashPreservesUTF16Scalar(t *testing.T) {
	// UTF-16BE 的 "x: ഊ" 中，字符 ഊ (U+0D0A) 的两个字节看起来像 CRLF。
	data := []byte("\xfe\xff\x00x\x00:\x00 \x0d\x0a\x00\n")
	path := filepath.Join(t.TempDir(), "clash-utf16.yaml")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := DecodeClash(nil, path)
	if err != nil {
		t.Fatal(err)
	}
	assertContains(t, "UTF-16 字段值", string(out), "x: ഊ")
}

func TestEncodeClashPreservesFlowStyle(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-flow-template.yaml")
	template := `proxies: [] # generated proxies
proxy-groups: [{name: Client, type: select, proxies: ["DIRECT", __ALL_PROXIES__, 'REJECT']}] # inline
# original rule
rules: ['MATCH,Client']
`
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	ss := Ss{
		Name:   "Node 1",
		Server: "example.com",
		Port:   8388,
		Param: Param{
			Cipher:   "aes-256-gcm",
			Password: "password",
		},
	}
	data, err := EncodeClash([]Urls{{Url: EncodeSSURL(ss)}}, OutputConfig{
		Clash: templatePath,
		CustomProxyGroups: []CustomProxyGroup{
			{Name: "Chain", Type: "select", Proxies: []string{"Node 1"}},
		},
	})
	if err != nil {
		t.Fatalf("EncodeClash 失败: %v", err)
	}

	output := string(data)
	assertContains(t, "新增代理及空列表注释", output, "proxies: # generated proxies\n  - name: Node 1")
	assertContains(t, "代理组行内列表", output, "proxies: [\"DIRECT\", Node 1, 'REJECT']")
	assertContains(t, "规则注释和行内列表", output, "# original rule\nrules: ['MATCH,Client']")
	assertContains(t, "自定义代理组", output, "name: Chain")

	var config map[string]any
	if err := yaml.Unmarshal(data, &config); err != nil {
		t.Fatalf("解析输出 YAML 失败: %v", err)
	}
	rawGroups, ok := config["proxy-groups"].([]any)
	if !ok || len(rawGroups) != 2 {
		t.Fatalf("proxy-groups 解析失败: %#v", config["proxy-groups"])
	}
	customGroup := mustMap(t, "自定义代理组", rawGroups[1])
	assertEqualString(t, "自定义代理组名称", "Chain", mustString(t, "name", customGroup["name"]))
}

func TestDecodeClashEmptyPlaceholderKeepsComment(t *testing.T) {
	tempDir := t.TempDir()
	templatePath := filepath.Join(tempDir, "clash-empty-placeholder.yaml")
	template := `proxy-groups:
  - name: manual
    type: select
    proxies:
      - __ALL_PROXIES__ # local nodes
`
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	data, err := DecodeClash(nil, templatePath)
	if err != nil {
		t.Fatalf("DecodeClash 失败: %v", err)
	}

	output := string(data)
	assertContains(t, "空占位符注释", output, "# local nodes")
	assertContains(t, "空占位符拒绝策略", output, "- REJECT")
	loadClashWithMihomo(t, data)
	if strings.Contains(output, "__ALL_PROXIES__") {
		t.Errorf("空占位符应被移除，实际: %s", output)
	}
}

func TestDecodeClashEmptyTemplate(t *testing.T) {
	tests := []struct {
		name     string
		template string
	}{
		{name: "empty", template: ""},
		{name: "comment", template: "# empty template\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			templatePath := filepath.Join(t.TempDir(), "clash-empty-"+tt.name+".yaml")
			if err := os.WriteFile(templatePath, []byte(tt.template), 0o600); err != nil {
				t.Fatalf("写入模板失败: %v", err)
			}

			data, err := DecodeClash(nil, templatePath)
			if err != nil {
				t.Fatalf("DecodeClash 失败: %v", err)
			}

			output := string(data)
			assertContains(t, "空模板代理列表", output, "proxies: []")
			assertContains(t, "空模板代理组", output, "proxy-groups: []")
		})
	}
}

func TestDecodeClashPreservesFilteredMemberComments(t *testing.T) {
	templatePath := filepath.Join(t.TempDir(), "clash-filtered-comments.yaml")
	template := `proxy-groups:
  - name: Partial
    type: select
    proxies:
      - Bad Node # filtered partial
      - "DIRECT" # built-in choice
  - name: Empty
    type: select
    proxies:
      - Bad Node # filtered all
`
	if err := os.WriteFile(templatePath, []byte(template), 0o600); err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	// 不连续的 Mieru 端口会被 Clash 转换过滤，代理组中对应的引用也要删除。
	proxy := Proxy{
		Name:      "Bad Node",
		Type:      "mieru",
		Port:      6666,
		Transport: "TCP",
		MieruBindings: []MieruBinding{
			{Port: "6690", Transport: "TCP"},
		},
	}
	data, err := DecodeClash([]Proxy{proxy}, templatePath)
	if err != nil {
		t.Fatalf("DecodeClash 失败: %v", err)
	}

	output := string(data)
	assertContains(t, "保留有效成员及注释", output, `- "DIRECT" # built-in choice`)
	assertContains(t, "部分过滤成员的注释", output, "# filtered partial")
	assertContains(t, "全部过滤后的代理组", output, "- REJECT")
	assertContains(t, "全部过滤成员的注释", output, "# filtered all")
	loadClashWithMihomo(t, data)
	if strings.Contains(output, "Bad Node") {
		t.Errorf("被过滤节点及代理组引用应被移除，实际: %s", output)
	}
}
