package protocol

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"

	"sublink/internal/yamlutil"

	"github.com/metacubex/mihomo/transport/masque"
	"github.com/yosida95/uritemplate/v3"
	"gopkg.in/yaml.v3"
)

const (
	masqueScheme = "masque"
	masqueL4     = "h3-l4proxy"
	// Consumer WARP's endpoint key, as published in Mihomo's v1.19.34 configuration example.
	warpMasquePublicKey = "MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEIaU7MToJm9NKp8YfGxR6r+/h4mcG7SxI8tsW8OR1A5tv/zCzVbCRRh2t87/kxnP6lAy0lkr7qYwu+ox+k3dr6w=="
)

var (
	masqueYAMLFields = yamlFieldNames(reflect.TypeFor[MasqueProxyOptions]())
	warpMasqueIPv4   = netip.MustParsePrefix("162.159.198.0/24")
	warpMasqueIPv6   = netip.MustParsePrefix("2606:4700:103::/64")
)

type masqueProtocol struct{ *ProxyProtocolSpec }

func init() {
	base := newProtocolSpec(masqueScheme, []string{"masque://"}, "MASQUE", "#176b87", "M", Masque{}, "Name",
		DecodeMasqueURL, EncodeMasqueURL, func(m Masque) LinkIdentity {
			return buildIdentity(masqueScheme, m.Name, m.Server, strconv.Itoa(m.Port))
		},
		FieldMeta{Name: "Name", Label: "节点名称", Type: "string", Group: "basic"},
		FieldMeta{Name: "Server", Label: "服务器地址", Type: "string", Group: "basic"},
		FieldMeta{Name: "Port", Label: "端口", Type: "int", Group: "basic"},
		FieldMeta{Name: "PrivateKey", Label: "客户端私钥", Type: "string", Group: "auth", Secret: true},
		FieldMeta{Name: "PublicKey", Label: "服务端公钥", Type: "string", Group: "auth"},
		FieldMeta{Name: "IPv4", Label: "隧道 IPv4", Type: "string", Group: "transport"},
		FieldMeta{Name: "IPv6", Label: "隧道 IPv6", Type: "string", Group: "transport"},
		FieldMeta{Name: "Network", Label: "传输协议", Type: "string", Group: "transport", Options: []string{"h3", "h2", masqueL4}},
		FieldMeta{Name: "UDP", Label: "允许 UDP", Type: "bool", Group: "transport"},
		FieldMeta{Name: "MTU", Label: "MTU", Type: "int", Group: "transport"},
		FieldMeta{Name: "SNI", Label: "SNI", Type: "string", Group: "tls"},
		FieldMeta{Name: "SkipCertVerify", Label: "跳过公钥校验", Type: "bool", Group: "tls"},
		FieldMeta{Name: "URI", Label: "CONNECT-IP URI", Type: "string", Group: "advanced", Advanced: true},
		FieldMeta{Name: "HandshakeTimeout", Label: "握手超时（秒）", Type: "int", Group: "advanced", Advanced: true},
		FieldMeta{Name: "CongestionController", Label: "QUIC 拥塞控制", Type: "string", Group: "advanced", Advanced: true},
		FieldMeta{Name: "CWND", Label: "QUIC 拥塞窗口", Type: "int", Group: "advanced", Advanced: true},
		FieldMeta{Name: "BBRProfile", Label: "BBR 配置", Type: "string", Group: "advanced", Advanced: true},
		FieldMeta{Name: "IPStackMode", Label: "IP 栈模式", Type: "string", Group: "advanced", Options: []string{"auto", "mips", "gvisor"}, Advanced: true},
		FieldMeta{Name: "IPStackCongestionController", Label: "IP 栈拥塞控制", Type: "string", Group: "advanced", Options: []string{"cubic", "reno", "bbr", "bbr3"}, Advanced: true},
		FieldMeta{Name: "RemoteDNSResolve", Label: "远端 DNS 解析", Type: "bool", Group: "advanced", Advanced: true},
		FieldMeta{Name: "DNS", Label: "DNS 服务器（每行一个）", Type: "string", Group: "advanced", Multiline: true, Advanced: true},
		FieldMeta{Name: "TFO", Label: "TCP Fast Open", Type: "bool", Group: "advanced", Advanced: true},
		FieldMeta{Name: "MPTCP", Label: "MPTCP", Type: "bool", Group: "advanced", Advanced: true},
		FieldMeta{Name: "InterfaceName", Label: "本地网卡", Type: "string", Group: "advanced", Advanced: true},
		FieldMeta{Name: "RoutingMark", Label: "路由标记", Type: "int", Group: "advanced", Advanced: true},
		FieldMeta{Name: "IPVersion", Label: "IP 版本偏好", Type: "string", Group: "advanced", Advanced: true},
		FieldMeta{Name: "DialerProxy", Label: "前置代理", Type: "string", Group: "advanced", Advanced: true},
	).WithClientSupport(ClientClash, ClientMihomo)

	base.encode = func(value any) (string, error) {
		m, ok := value.(Masque)
		if !ok {
			return "", errors.New("invalid MASQUE node")
		}
		return encodeMasqueLink(m)
	}
	spec := newProxyProtocolSpec(base, buildMasqueProxy, func(proxy Proxy) bool {
		return proxyTypeMatches(proxy, masqueScheme)
	}, convertProxyToMasque, EncodeMasqueURL)
	spec.fromProxy = func(proxy Proxy) (string, error) {
		return encodeMasqueLink(convertProxyToMasque(proxy))
	}
	MustRegisterProtocol(masqueProtocol{spec})
}

// Masque holds the editable settings of a Mihomo MASQUE outbound.
type Masque struct {
	Name                        string
	Server                      string
	Port                        int
	PrivateKey                  string
	PublicKey                   string
	IPv4                        string
	IPv6                        string
	URI                         string
	SNI                         string
	Network                     string
	MTU                         int
	UDP                         bool
	HandshakeTimeout            int
	SkipCertVerify              bool
	CongestionController        string
	CWND                        int
	BBRProfile                  string
	IPStackMode                 string
	IPStackCongestionController string
	RemoteDNSResolve            bool
	DNS                         string
	TFO                         bool
	MPTCP                       bool
	InterfaceName               string
	RoutingMark                 int
	IPVersion                   string
	DialerProxy                 string
}

// MasqueProxyOptions contains the fields owned by the MASQUE YAML codec.
type MasqueProxyOptions struct {
	URI        string `yaml:"uri,omitempty"`
	CWND       int    `yaml:"cwnd,omitempty"`
	BBRProfile string `yaml:"bbr-profile,omitempty"`
}

func (masqueProtocol) decodeProxyYAML(value *yaml.Node, proxy *Proxy) error {
	var options MasqueProxyOptions
	if err := yamlutil.DecodeWithStringBools(value, &options); err != nil {
		return errors.New("MASQUE YAML has invalid uri, cwnd or bbr-profile")
	}
	proxy.MasqueOptions = &options
	return nil
}

func (masqueProtocol) encodeProxyYAML(proxy Proxy) any {
	return struct {
		proxyYAML           `yaml:",inline"`
		*MasqueProxyOptions `yaml:",inline"`
	}{proxyYAML(proxy), proxy.MasqueOptions}
}

func (masqueProtocol) proxyYAMLFieldNames() map[string]struct{} {
	return masqueYAMLFields
}

func (masqueProtocol) normalizeProxyForHash(proxy Proxy) Proxy {
	m := convertProxyToMasque(proxy)
	if m.normalize() != nil {
		return proxy
	}
	// Mihomo treats the explicit values and these omitted settings identically.
	if m.MTU == 1280 {
		m.MTU = 0
	}
	if m.IPStackMode == "auto" || m.IPStackMode == "mips" {
		m.IPStackMode = ""
	}
	if m.URI == masque.ConnectURI {
		m.URI = ""
	}
	if m.SNI == m.defaultSNI() {
		m.SNI = ""
	}
	normalized := m.toProxy()
	normalized.ClashExtra = proxy.ClashExtra
	return normalized
}

var masqueQueryAliases = map[string]string{
	"key": "privatekey", "private-key": "privatekey", "public-key": "publickey",
	"transport": "network", "vhttp": "network", "cc": "congestion-controller",
	"insecure": "skip-cert-verify",
}

func DecodeMasqueURL(link string) (Masque, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || !strings.EqualFold(u.Scheme, masqueScheme) || u.Opaque != "" || (u.Path != "" && u.Path != "/") {
		return Masque{}, errors.New("invalid MASQUE URL")
	}
	params, err := parseMasqueQuery(u.RawQuery)
	if err != nil {
		return Masque{}, err
	}
	m := Masque{
		Name: u.Fragment, Server: u.Hostname(), Port: 443,
		PrivateKey: params.Get("privatekey"), PublicKey: params.Get("publickey"),
		URI: params.Get("uri"), SNI: params.Get("sni"),
		Network: params.Get("network"), CongestionController: params.Get("congestion-controller"),
		BBRProfile: params.Get("bbr-profile"), IPStackMode: params.Get("ip-stack.mode"),
		IPStackCongestionController: params.Get("ip-stack.congestion-controller"),
		DNS:                         strings.Join(params["dns"], "\n"), InterfaceName: params.Get("interface-name"),
		IPVersion: params.Get("ip-version"), DialerProxy: params.Get("dialer-proxy"),
	}
	if u.Port() != "" {
		m.Port, err = strconv.Atoi(u.Port())
		if err != nil {
			return Masque{}, errors.New("invalid MASQUE port")
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return Masque{}, errors.New("invalid MASQUE port")
	}
	if u.User != nil {
		if _, hasPassword := u.User.Password(); hasPassword {
			return Masque{}, errors.New("invalid MASQUE private-key userinfo")
		}
		userinfo := u.User.Username()
		if m.PrivateKey != "" && m.PrivateKey != userinfo {
			return Masque{}, errors.New("conflicting MASQUE private-key parameters")
		}
		m.PrivateKey = userinfo
	}
	if err := m.readLinkOptions(params); err != nil {
		return Masque{}, err
	}
	if m.PublicKey == "" && m.isConsumerWARPEndpoint() {
		m.PublicKey = warpMasquePublicKey
	}
	if err := m.normalize(); err != nil {
		return Masque{}, err
	}
	if pin := params.Get("pin"); pin != "" && !masquePinMatches(pin, m.PublicKey) {
		return Masque{}, errors.New("MASQUE pin does not match the endpoint public key")
	}
	return m, nil
}

func parseMasqueQuery(raw string) (url.Values, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return nil, errors.New("invalid MASQUE query")
	}
	params := make(url.Values, len(values))
	for rawKey, entries := range values {
		key := strings.ToLower(rawKey)
		if alias, ok := masqueQueryAliases[key]; ok {
			key = alias
		}
		switch key {
		case "dns":
			params[key] = append(params[key], entries...)
		case "privatekey", "publickey", "address", "ip", "ipv6", "network", "udp", "mtu", "uri", "sni",
			"skip-cert-verify", "handshake-timeout", "congestion-controller", "cwnd",
			"bbr-profile", "ip-stack.mode", "ip-stack.congestion-controller", "remote-dns-resolve",
			"tfo", "mptcp", "interface-name", "routing-mark", "ip-version", "dialer-proxy", "pin", "keepalive", "packets":
			if len(entries) != 1 || params.Has(key) && params.Get(key) != entries[0] {
				return nil, fmt.Errorf("conflicting MASQUE %s parameters", key)
			}
			params.Set(key, entries[0])
		case "flag":
			// Display metadata used by some sharing clients.
		case "ech", "inner", "fm":
			if len(entries) != 1 || entries[0] != "" {
				return nil, fmt.Errorf("unsupported MASQUE %s option", key)
			}
		default:
			for _, value := range entries {
				if value != "" {
					return nil, errors.New("MASQUE link contains an unsupported option")
				}
			}
		}
	}
	return params, nil
}

func (m *Masque) readLinkOptions(params url.Values) error {
	for key, dest := range map[string]*int{
		"mtu": &m.MTU, "handshake-timeout": &m.HandshakeTimeout, "cwnd": &m.CWND, "routing-mark": &m.RoutingMark,
	} {
		if raw := params.Get(key); raw != "" {
			value, err := strconv.Atoi(raw)
			if err != nil {
				return fmt.Errorf("invalid MASQUE %s", key)
			}
			*dest = value
		}
	}
	for key, dest := range map[string]*bool{
		"udp": &m.UDP, "skip-cert-verify": &m.SkipCertVerify, "remote-dns-resolve": &m.RemoteDNSResolve,
		"tfo": &m.TFO, "mptcp": &m.MPTCP,
	} {
		if raw := params.Get(key); raw != "" {
			value, err := strconv.ParseBool(raw)
			if err != nil {
				return fmt.Errorf("invalid MASQUE %s", key)
			}
			*dest = value
		}
	}
	// These values are fixed by the embedded Mihomo transport.
	if keepalive := params.Get("keepalive"); keepalive != "" && keepalive != "30" && keepalive != "30s" {
		return errors.New("MASQUE keepalive must match the Mihomo default of 30 seconds")
	}
	if packets := params.Get("packets"); packets != "" && packets != "1242" {
		return errors.New("MASQUE packets must match the Mihomo default of 1242 bytes")
	}
	for _, key := range []string{"address", "ip", "ipv6"} {
		for _, raw := range strings.Split(params.Get(key), ",") {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			prefix, err := parseMasquePrefix(raw)
			if err != nil {
				return err
			}
			dest := &m.IPv6
			if prefix.Addr().Is4() {
				if key == "ipv6" {
					return errors.New("MASQUE ipv6 must contain an IPv6 address")
				}
				dest = &m.IPv4
			}
			if *dest != "" && *dest != prefix.String() {
				return errors.New("conflicting MASQUE tunnel addresses")
			}
			*dest = prefix.String()
		}
	}
	return nil
}

func (m Masque) defaultSNI() string {
	if strings.EqualFold(strings.TrimSpace(m.Network), masqueL4) {
		return masque.L4ConnectSNI
	}
	return masque.ConnectSNI
}

func (m Masque) isConsumerWARPEndpoint() bool {
	server := strings.TrimSuffix(strings.ToLower(m.Server), ".")
	sni := strings.TrimSuffix(strings.ToLower(m.SNI), ".")
	if (sni != "" && sni != m.defaultSNI()) || (m.URI != "" && m.URI != masque.ConnectURI) {
		return false
	}
	if server == m.defaultSNI() {
		return true
	}
	addr, err := netip.ParseAddr(server)
	return err == nil && (warpMasqueIPv4.Contains(addr) || warpMasqueIPv6.Contains(addr))
}

func (m *Masque) normalize() error {
	m.Server = strings.Trim(strings.TrimSpace(m.Server), "[]")
	if addr, err := netip.ParseAddr(m.Server); err == nil {
		m.Server = addr.String()
	} else if m.Server == "" || strings.ContainsAny(m.Server, ":/?#@[%\\]") ||
		strings.ContainsFunc(m.Server, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return errors.New("invalid MASQUE server")
	} else {
		m.Server = strings.ToLower(m.Server)
	}
	if m.Port < 1 || m.Port > 65535 {
		return errors.New("invalid MASQUE port")
	}
	if strings.TrimSpace(m.Name) == "" {
		m.Name = formatURLHostPort(m.Server, strconv.Itoa(m.Port))
	}
	var err error
	if m.PrivateKey, err = normalizeMasquePrivateKey(m.PrivateKey); err != nil {
		return err
	}
	if m.PublicKey, err = normalizeMasquePublicKey(m.PublicKey); err != nil {
		return err
	}
	m.Network = strings.ToLower(strings.TrimSpace(m.Network))
	switch m.Network {
	case "":
		m.Network = "h3"
	case "h3", "h2", masqueL4:
	default:
		return errors.New("MASQUE network must be h2, h3 or h3-l4proxy")
	}
	if err := m.normalizeTunnel(); err != nil {
		return err
	}
	if m.URI != "" && !validMasqueURI(m.URI) {
		return errors.New("MASQUE uri must be a fixed absolute HTTPS URL without userinfo or fragment")
	}
	if m.HandshakeTimeout < 0 || int64(m.HandshakeTimeout) > math.MaxInt64/int64(time.Second) {
		return errors.New("invalid MASQUE handshake-timeout")
	}
	if m.CWND < 0 {
		return errors.New("invalid MASQUE cwnd")
	}
	m.SNI = strings.ToLower(strings.TrimSpace(m.SNI))
	m.DialerProxy = strings.TrimSpace(m.DialerProxy)
	m.CongestionController = strings.ToLower(strings.TrimSpace(m.CongestionController))
	switch m.CongestionController {
	case "", "cubic", "new_reno", "bbr", "bbr_meta_v1", "bbr_meta_v2":
	default:
		return errors.New("invalid MASQUE congestion-controller")
	}
	m.BBRProfile = strings.ToLower(strings.TrimSpace(m.BBRProfile))
	switch m.BBRProfile {
	case "", "standard", "conservative", "aggressive":
	default:
		return errors.New("invalid MASQUE bbr-profile")
	}
	m.IPStackMode = strings.ToLower(strings.TrimSpace(m.IPStackMode))
	switch m.IPStackMode {
	case "", "auto", "mips", "gvisor":
	default:
		return errors.New("invalid MASQUE ip-stack.mode")
	}
	m.IPStackCongestionController = strings.ToLower(strings.TrimSpace(m.IPStackCongestionController))
	switch m.IPStackCongestionController {
	case "", "cubic", "reno", "bbr", "bbr3":
	default:
		return errors.New("invalid MASQUE ip-stack.congestion-controller")
	}
	return nil
}

func (m *Masque) normalizeTunnel() error {
	for _, field := range []struct {
		value *string
		ipv4  bool
	}{{&m.IPv4, true}, {&m.IPv6, false}} {
		*field.value = strings.TrimSpace(*field.value)
		if *field.value == "" {
			continue
		}
		prefix, err := parseMasquePrefix(*field.value)
		if err != nil || prefix.Addr().Is4() != field.ipv4 {
			return errors.New("invalid MASQUE tunnel address or address family")
		}
		*field.value = prefix.String()
	}
	if m.Network == masqueL4 {
		m.UDP = false
		return nil
	}
	if m.IPv4 == "" && m.IPv6 == "" {
		return errors.New("MASQUE h2 and h3 require a local tunnel address")
	}
	if m.MTU != 0 && (m.MTU < 68 || m.MTU > 65535 || m.IPv6 != "" && m.MTU < 1280) {
		return errors.New("invalid MASQUE MTU for the tunnel address family")
	}
	return nil
}

func parseMasquePrefix(raw string) (netip.Prefix, error) {
	raw = strings.TrimSpace(raw)
	if prefix, err := netip.ParsePrefix(raw); err == nil && !prefix.Addr().Is4In6() {
		return prefix, nil
	}
	if addr, err := netip.ParseAddr(raw); err == nil && addr.Zone() == "" && !addr.Is4In6() {
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	return netip.Prefix{}, errors.New("invalid MASQUE tunnel address")
}

func validMasqueURI(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || strings.Contains(raw, "#") {
		return false
	}
	// A concrete URI is needed by both Mihomo transports. Ensure the value is
	// also safe to pass to the core's URI-template parser, which can panic.
	template, err := uritemplate.New(raw)
	return err == nil && len(template.Varnames()) == 0 && !strings.ContainsAny(raw, "{}")
}

func decodeMasqueKey(raw string) []byte {
	raw = strings.TrimSpace(raw)
	if block, _ := pem.Decode([]byte(raw)); block != nil {
		return block.Bytes
	}
	// Some URI producers leave the plus signs of standard Base64 unescaped.
	raw = strings.ReplaceAll(raw, " ", "+")
	for _, encoding := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		if der, err := encoding.DecodeString(raw); err == nil {
			return der
		}
	}
	return nil
}

func normalizeMasquePrivateKey(raw string) (string, error) {
	der := decodeMasqueKey(raw)
	key, err := x509.ParseECPrivateKey(der)
	if err != nil {
		candidate, _ := x509.ParsePKCS8PrivateKey(der)
		key, _ = candidate.(*ecdsa.PrivateKey)
	}
	if key == nil {
		return "", errors.New("MASQUE private-key must be an ECDSA private key")
	}
	der, err = x509.MarshalECPrivateKey(key)
	if err != nil {
		return "", errors.New("invalid MASQUE private-key")
	}
	return base64.StdEncoding.EncodeToString(der), nil
}

func normalizeMasquePublicKey(raw string) (string, error) {
	key, err := x509.ParsePKIXPublicKey(decodeMasqueKey(raw))
	if _, ok := key.(*ecdsa.PublicKey); !ok || err != nil {
		return "", errors.New("MASQUE public-key must be the ECDSA public key of the server")
	}
	der, err := x509.MarshalPKIXPublicKey(key)
	if err != nil {
		return "", errors.New("invalid MASQUE public-key")
	}
	return base64.StdEncoding.EncodeToString(der), nil
}

func masquePinMatches(pin, publicKey string) bool {
	hash := sha256.Sum256(decodeMasqueKey(publicKey))
	pin = strings.TrimSpace(strings.TrimPrefix(pin, "sha256/"))
	return strings.EqualFold(strings.ReplaceAll(pin, ":", ""), hex.EncodeToString(hash[:])) ||
		bytes.Equal(decodeMasqueKey(pin), hash[:])
}

func EncodeMasqueURL(m Masque) string {
	link, _ := encodeMasqueLink(m)
	return link
}

func encodeMasqueLink(m Masque) (string, error) {
	if err := m.normalize(); err != nil {
		return "", err
	}
	query := url.Values{"publickey": {m.PublicKey}}
	if addresses := strings.Trim(m.IPv4+","+m.IPv6, ","); addresses != "" {
		query.Set("address", addresses)
	}
	if m.Network == masqueL4 {
		query.Set("network", m.Network)
	} else {
		query.Set("vhttp", m.Network)
	}
	for key, value := range map[string]string{
		"uri": m.URI, "sni": m.SNI,
		"congestion-controller": m.CongestionController, "bbr-profile": m.BBRProfile,
		"ip-stack.mode": m.IPStackMode, "ip-stack.congestion-controller": m.IPStackCongestionController,
		"interface-name": m.InterfaceName, "ip-version": m.IPVersion, "dialer-proxy": m.DialerProxy,
	} {
		if value != "" {
			query.Set(key, value)
		}
	}
	for key, value := range map[string]int{
		"mtu": m.MTU, "handshake-timeout": m.HandshakeTimeout, "cwnd": m.CWND, "routing-mark": m.RoutingMark,
	} {
		if value != 0 {
			query.Set(key, strconv.Itoa(value))
		}
	}
	for key, value := range map[string]bool{
		"udp": m.UDP, "skip-cert-verify": m.SkipCertVerify, "remote-dns-resolve": m.RemoteDNSResolve,
		"tfo": m.TFO, "mptcp": m.MPTCP,
	} {
		if value {
			query.Set(key, "1")
		}
	}
	for _, server := range splitMasqueDNS(m.DNS) {
		query.Add("dns", server)
	}
	u := url.URL{
		Scheme: masqueScheme, User: url.User(m.PrivateKey), Host: formatURLHostPort(m.Server, strconv.Itoa(m.Port)),
		RawQuery: query.Encode(), Fragment: m.Name,
	}
	return u.String(), nil
}

func buildMasqueProxy(link Urls, _ OutputConfig) (Proxy, error) {
	m, err := DecodeMasqueURL(link.Url)
	if err != nil {
		return Proxy{}, err
	}
	// MASQUE's TLS option controls endpoint public-key pinning. Use the
	// node's TLS and UDP settings for both YAML output and the built-in core.
	if link.DialerProxyName != "" {
		m.DialerProxy = link.DialerProxyName
	}
	return m.toProxy(), nil
}

func convertProxyToMasque(p Proxy) Masque {
	options := p.MasqueOptions
	if options == nil {
		options = &MasqueProxyOptions{}
	}
	mode, _ := p.Ip_stack["mode"].(string)
	cc, _ := p.Ip_stack["congestion-controller"].(string)
	return Masque{
		Name: p.Name, Server: p.Server, Port: p.Port.Int(), PrivateKey: p.Private_key, PublicKey: p.Public_key,
		IPv4: p.Ip, IPv6: p.Ipv6, URI: options.URI, SNI: p.Sni,
		Network: p.Network, MTU: p.Mtu, UDP: p.Udp, HandshakeTimeout: p.Handshake_timeout,
		SkipCertVerify: p.Skip_cert_verify, CongestionController: p.Congestion_controller, CWND: options.CWND, BBRProfile: options.BBRProfile,
		IPStackMode: mode, IPStackCongestionController: cc, RemoteDNSResolve: p.Remote_dns_resolve, DNS: strings.Join(p.Dns, "\n"),
		TFO: p.Tfo, MPTCP: p.Mptcp, InterfaceName: p.Interface_name, RoutingMark: p.Routing_mark,
		IPVersion: p.Ip_version, DialerProxy: p.Dialer_proxy,
	}
}

func (m Masque) toProxy() Proxy {
	var ipStack map[string]any
	if m.IPStackMode != "" || m.IPStackCongestionController != "" {
		ipStack = make(map[string]any, 2)
		if m.IPStackMode != "" {
			ipStack["mode"] = m.IPStackMode
		}
		if m.IPStackCongestionController != "" {
			ipStack["congestion-controller"] = m.IPStackCongestionController
		}
	}
	return Proxy{
		Name: m.Name, Type: masqueScheme, Server: m.Server, Port: FlexPort(m.Port),
		Private_key: m.PrivateKey, Public_key: m.PublicKey, Ip: m.IPv4, Ipv6: m.IPv6, Sni: m.SNI,
		Network: m.Network, Mtu: m.MTU, Udp: m.UDP, Handshake_timeout: m.HandshakeTimeout,
		Skip_cert_verify: m.SkipCertVerify, Congestion_controller: m.CongestionController,
		Ip_stack: ipStack, Remote_dns_resolve: m.RemoteDNSResolve, Dns: splitMasqueDNS(m.DNS),
		Tfo: m.TFO, Mptcp: m.MPTCP, Interface_name: m.InterfaceName, Routing_mark: m.RoutingMark,
		Ip_version: m.IPVersion, Dialer_proxy: m.DialerProxy,
		MasqueOptions: &MasqueProxyOptions{URI: m.URI, CWND: m.CWND, BBRProfile: m.BBRProfile},
	}
}

func splitMasqueDNS(raw string) []string {
	var servers []string
	for _, line := range strings.Split(raw, "\n") {
		if server := strings.TrimSpace(line); server != "" {
			servers = append(servers, server)
		}
	}
	return servers
}
