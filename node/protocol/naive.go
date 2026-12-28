package protocol

import (
	"encoding/base64"
	"errors"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"sublink/internal/yamlutil"

	"golang.org/x/net/http/httpguts"
	"gopkg.in/yaml.v3"
)

const naiveType = "naive"

var (
	naiveYAMLFields = yamlFieldNames(reflect.TypeFor[naiveProxyOptions]())
	naiveHostname   = regexp.MustCompile(`^[a-zA-Z0-9._-]{1,254}$`)
)

type naiveProtocol struct{ *ProtocolSpec }

type naiveProxyOptions struct {
	ExtraHeaders        string `yaml:"extra-headers,omitempty"`
	InsecureConcurrency int    `yaml:"insecure-concurrency,omitempty"`
	IdleTimeout         int    `yaml:"idle-timeout,omitempty"`
	TunnelTimeout       int    `yaml:"tunnel-timeout,omitempty"`
	UDPOverTCP          bool   `yaml:"udp-over-tcp,omitempty"`
	UDPOverTCPVersion   int    `yaml:"udp-over-tcp-version,omitempty"`
}

type naiveNode struct {
	Name          string
	Server        string
	Port          int
	Username      string
	Password      string
	Transport     string
	SNI           string
	CA            string
	ECHEnabled    bool
	ECHConfig     string
	ECHQueryName  string
	UDP           bool
	TFO           bool
	MPTCP         bool
	InterfaceName string
	RoutingMark   int
	IPVersion     string
	DialerProxy   string
	Options       naiveProxyOptions
}

func init() {
	spec := newProtocolSpec(naiveType, []string{"naive+https://", "naive+quic://", "naive+http://", "naiveproxy://"},
		"NaiveProxy", "#5d4037", "N", naiveNode{}, "Name", decodeNaiveLink, encodeNaiveLink,
		func(node naiveNode) LinkIdentity {
			return buildIdentity(naiveType, node.Name, node.Server, strconv.Itoa(node.Port))
		},
		FieldMeta{Name: "Name", Label: "节点名称", Type: "string", Group: "basic"},
		FieldMeta{Name: "Server", Label: "服务器地址", Type: "string", Group: "basic"},
		FieldMeta{Name: "Port", Label: "端口", Type: "int", Group: "basic"},
		FieldMeta{Name: "Username", Label: "用户名", Type: "string", Group: "auth"},
		FieldMeta{Name: "Password", Label: "密码", Type: "string", Group: "auth", Secret: true},
		FieldMeta{Name: "Transport", Label: "传输协议", Type: "string", Group: "transport", Options: []string{"https", "quic", "http"}},
		FieldMeta{Name: "UDP", Label: "允许 UDP", Type: "bool", Group: "transport"},
		FieldMeta{Name: "Options.UDPOverTCP", Label: "UDP over TCP", Type: "bool", Group: "transport"},
		FieldMeta{Name: "Options.UDPOverTCPVersion", Label: "UDP over TCP 版本", Type: "int", Group: "transport", Advanced: true},
		FieldMeta{Name: "SNI", Label: "SNI", Type: "string", Group: "tls"},
		FieldMeta{Name: "CA", Label: "CA 证书 PEM", Type: "string", Group: "tls", Multiline: true, Advanced: true},
		FieldMeta{Name: "ECHEnabled", Label: "启用 ECH", Type: "bool", Group: "tls", Advanced: true},
		FieldMeta{Name: "ECHConfig", Label: "ECH 配置", Type: "string", Group: "tls", Advanced: true},
		FieldMeta{Name: "ECHQueryName", Label: "ECH 查询域名", Type: "string", Group: "tls", Advanced: true},
		FieldMeta{Name: "Options.ExtraHeaders", Label: "额外请求头", Type: "string", Group: "advanced", Multiline: true, Secret: true, Advanced: true},
		FieldMeta{Name: "Options.InsecureConcurrency", Label: "并发隧道数", Type: "int", Group: "advanced", Advanced: true},
		FieldMeta{Name: "Options.IdleTimeout", Label: "空闲超时（秒）", Type: "int", Group: "advanced", Advanced: true},
		FieldMeta{Name: "Options.TunnelTimeout", Label: "隧道轮换周期（秒）", Type: "int", Group: "advanced", Advanced: true},
		FieldMeta{Name: "TFO", Label: "TCP Fast Open", Type: "bool", Group: "advanced", Advanced: true},
		FieldMeta{Name: "MPTCP", Label: "MPTCP", Type: "bool", Group: "advanced", Advanced: true},
		FieldMeta{Name: "InterfaceName", Label: "本地网卡", Type: "string", Group: "advanced", Advanced: true},
		FieldMeta{Name: "RoutingMark", Label: "路由标记", Type: "int", Group: "advanced", Advanced: true},
		FieldMeta{Name: "IPVersion", Label: "IP 版本偏好", Type: "string", Group: "advanced",
			Options: []string{"dual", "ipv4", "ipv6", "ipv4-prefer", "ipv6-prefer"}, Advanced: true},
		FieldMeta{Name: "DialerProxy", Label: "前置代理", Type: "string", Group: "advanced", Advanced: true},
	).WithClientSupport(ClientClash, ClientMihomo, ClientV2ray)
	MustRegisterProtocol(naiveProtocol{spec})
}

func (p naiveProtocol) EncodeLink(value any) (string, error) {
	node, ok := value.(naiveNode)
	if !ok {
		return "", errors.New("invalid NaiveProxy node")
	}
	if err := node.normalize(); err != nil {
		return "", err
	}
	return p.ProtocolSpec.EncodeLink(node)
}

func (naiveProtocol) formatLinkForClient(link, client string) (string, bool) {
	if client != ClientV2ray {
		return link, true
	}
	node, err := decodeNaiveLink(link)
	// v2rayN's share parser cannot carry plaintext Naive, a custom trust
	// root, our ECH settings, or CONNECT headers into the outbound.
	if err != nil || node.Transport == "http" || node.CA != "" || node.ECHEnabled || node.Options.ExtraHeaders != "" {
		return "", false
	}
	// v2rayN reads its TLS setting from the query even on naive+ links.
	return node.encodeLink(url.Values{"security": {"tls"}}), true
}

func (naiveProtocol) CanHandleProxy(proxy Proxy) bool {
	return proxyTypeMatches(proxy, naiveType)
}

func (naiveProtocol) FromProxy(proxy Proxy) (string, error) {
	node, err := naiveNodeFromProxy(proxy)
	if err != nil {
		return "", err
	}
	return encodeNaiveLink(node), nil
}

func (naiveProtocol) ToProxy(link Urls, config OutputConfig) (Proxy, error) {
	node, err := decodeNaiveLink(link.Url)
	if err != nil {
		return Proxy{}, err
	}
	if link.DialerProxyName != "" {
		node.DialerProxy = link.DialerProxyName
	}
	if mappedIP := config.HostMap[node.Server]; config.ReplaceServerWithHost && mappedIP != "" && node.SNI == "" {
		// Keep the proxy's TLS name when the YAML renderer replaces its dial address.
		node.SNI = node.Server
	}
	// UDP requires both node settings. The subscription's generic UDP flag
	// cannot establish whether the server supports UoT.
	return node.toProxy(), nil
}

func (naiveProtocol) decodeProxyYAML(value *yaml.Node, proxy *Proxy) error {
	var options naiveProxyOptions
	if err := yamlutil.DecodeWithStringBools(value, &options); err != nil {
		return errors.New("invalid NaiveProxy YAML options")
	}
	proxy.NaiveOptions = &options
	return nil
}

func (naiveProtocol) encodeProxyYAML(proxy Proxy) any {
	return struct {
		proxyYAML `yaml:",inline"`
		Options   *naiveProxyOptions `yaml:",inline"`
	}{proxyYAML(proxy), proxy.NaiveOptions}
}

func (naiveProtocol) proxyYAMLFieldNames() map[string]struct{} {
	return naiveYAMLFields
}

func (naiveProtocol) normalizeProxyForHash(proxy Proxy) Proxy {
	node, err := naiveNodeFromProxy(proxy)
	if err != nil {
		return proxy
	}
	if node.Options.UDPOverTCPVersion == 1 {
		node.Options.UDPOverTCPVersion = 0
	}
	normalized := node.toProxy()
	normalized.ClashExtra = proxy.ClashExtra
	return normalized
}

func decodeNaiveLink(link string) (naiveNode, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u.Opaque != "" || (u.Path != "" && u.Path != "/") ||
		(!strings.HasPrefix(u.Host, "[") && strings.Count(u.Host, ":") > 1) {
		return naiveNode{}, errors.New("invalid NaiveProxy URL")
	}
	node := naiveNode{Name: u.Fragment, Server: u.Hostname(), Port: 443}
	switch u.Scheme {
	case "naive+https", "naive", "naiveproxy":
		node.Transport = "https"
	case "naive+quic":
		node.Transport = "quic"
	case "naive+http":
		node.Transport, node.Port = "http", 80
	default:
		return naiveNode{}, errors.New("invalid NaiveProxy scheme")
	}
	if port := u.Port(); port != "" {
		node.Port, err = strconv.Atoi(port)
		if err != nil {
			return naiveNode{}, errors.New("invalid NaiveProxy port")
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return naiveNode{}, errors.New("invalid NaiveProxy port")
	}
	if u.User != nil {
		node.Username = u.User.Username()
		node.Password, _ = u.User.Password()
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return naiveNode{}, errors.New("invalid NaiveProxy query")
	}
	if err := node.readQuery(query); err != nil {
		return naiveNode{}, err
	}
	if err := node.normalize(); err != nil {
		return naiveNode{}, err
	}
	return node, nil
}

func (n *naiveNode) queryFields() (map[string]*string, map[string]*int, map[string]*bool) {
	return map[string]*string{
		"extra-headers": &n.Options.ExtraHeaders, "sni": &n.SNI, "ca": &n.CA,
		"ech-config": &n.ECHConfig, "ech-query-server-name": &n.ECHQueryName,
		"ip-version": &n.IPVersion, "interface-name": &n.InterfaceName, "dialer-proxy": &n.DialerProxy,
	}, map[string]*int{
		"insecure-concurrency": &n.Options.InsecureConcurrency, "idle-timeout": &n.Options.IdleTimeout,
		"tunnel-timeout": &n.Options.TunnelTimeout, "udp-over-tcp-version": &n.Options.UDPOverTCPVersion,
		"routing-mark": &n.RoutingMark,
	}, map[string]*bool{
		"ech": &n.ECHEnabled, "udp": &n.UDP, "udp-over-tcp": &n.Options.UDPOverTCP, "tfo": &n.TFO, "mptcp": &n.MPTCP,
	}
}

func (n *naiveNode) readQuery(query url.Values) error {
	text, integers, flags := n.queryFields()
	for key, values := range query {
		if len(values) != 1 {
			return errors.New("duplicate NaiveProxy query option")
		}
		raw := values[0]
		switch {
		case key == "security" && raw == "tls" && n.Transport != "http",
			key == "type" && (raw == "tcp" || raw == "raw"),
			key == "headerType" && raw == "none":
			// v2rayN writes these defaults alongside the NaiveProxy scheme.
		case text[key] != nil:
			*text[key] = raw
		case integers[key] != nil:
			value, err := strconv.Atoi(raw)
			if err != nil {
				return fmt.Errorf("invalid NaiveProxy %s", key)
			}
			*integers[key] = value
		case flags[key] != nil:
			value, err := strconv.ParseBool(raw)
			if err != nil {
				return fmt.Errorf("invalid NaiveProxy %s", key)
			}
			*flags[key] = value
		default:
			return errors.New("unsupported NaiveProxy query option")
		}
	}
	return nil
}

func encodeNaiveLink(node naiveNode) string {
	return node.encodeLink(url.Values{})
}

func (node naiveNode) encodeLink(query url.Values) string {
	text, integers, flags := node.queryFields()
	for key, value := range text {
		if *value != "" {
			query.Set(key, *value)
		}
	}
	for key, value := range integers {
		if *value != 0 {
			query.Set(key, strconv.Itoa(*value))
		}
	}
	for key, value := range flags {
		if *value {
			query.Set(key, "true")
		}
	}
	u := url.URL{
		Scheme: "naive+" + node.Transport, Host: formatURLHostPort(node.Server, strconv.Itoa(node.Port)),
		RawQuery: query.Encode(), Fragment: node.Name,
	}
	if node.Username != "" || node.Password != "" {
		u.User = url.UserPassword(node.Username, node.Password)
	}
	return u.String()
}

func (n *naiveNode) normalize() error {
	n.Transport = strings.ToLower(strings.TrimSpace(n.Transport))
	if n.Transport == "" {
		n.Transport = "https"
	}
	switch n.Transport {
	case "http", "https", "quic":
	default:
		return errors.New("unsupported NaiveProxy transport")
	}
	if strings.HasPrefix(n.Server, "[") && strings.HasSuffix(n.Server, "]") {
		n.Server = strings.TrimSuffix(strings.TrimPrefix(n.Server, "["), "]")
	}
	if !validNaiveHost(n.Server) || n.Port < 1 || n.Port > 65535 {
		return errors.New("invalid NaiveProxy server or port")
	}
	if n.SNI != "" && !validNaiveHost(n.SNI) {
		return errors.New("invalid NaiveProxy SNI")
	}
	if strings.Contains(n.Username, ":") || strings.ContainsFunc(n.Username+n.Password, unicode.IsControl) {
		return errors.New("invalid NaiveProxy credentials")
	}
	if n.ECHEnabled && n.Transport == "http" {
		return errors.New("NaiveProxy ECH requires HTTPS or QUIC")
	}
	if n.ECHEnabled && n.ECHConfig != "" {
		if _, err := base64.StdEncoding.DecodeString(n.ECHConfig); err != nil {
			return errors.New("invalid NaiveProxy ECH configuration")
		}
	}
	switch n.Options.UDPOverTCPVersion {
	case 0, 1, 2:
	default:
		return errors.New("invalid NaiveProxy udp-over-tcp-version")
	}
	for key, value := range map[string]int{
		"insecure-concurrency": n.Options.InsecureConcurrency,
		"idle-timeout":         n.Options.IdleTimeout,
		"tunnel-timeout":       n.Options.TunnelTimeout,
	} {
		if value < 0 || value > math.MaxInt32 {
			return fmt.Errorf("invalid NaiveProxy %s", key)
		}
	}
	headers := strings.TrimRight(strings.ReplaceAll(n.Options.ExtraHeaders, "\r\n", "\n"), "\n")
	if headers != "" {
		for line := range strings.SplitSeq(headers, "\n") {
			name, value, found := strings.Cut(line, ":")
			if !found || !httpguts.ValidHeaderFieldName(name) || !httpguts.ValidHeaderFieldValue(value) {
				return errors.New("invalid NaiveProxy extra header")
			}
		}
	}
	n.Options.ExtraHeaders = strings.ReplaceAll(headers, "\n", "\r\n")
	return nil
}

func validNaiveHost(host string) bool {
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Zone() == ""
	}
	return naiveHostname.MatchString(host)
}

func naiveNodeFromProxy(p Proxy) (naiveNode, error) {
	node := naiveNode{
		Name: p.Name, Server: p.Server, Port: p.Port.Int(), Username: p.Username, Password: p.Password,
		Transport: p.Protocol, SNI: p.Sni, CA: p.Ca, UDP: p.Udp, TFO: p.Tfo, MPTCP: p.Mptcp,
		InterfaceName: p.Interface_name, RoutingMark: p.Routing_mark, IPVersion: p.Ip_version, DialerProxy: p.Dialer_proxy,
	}
	if p.NaiveOptions != nil {
		node.Options = *p.NaiveOptions
	}
	for key, value := range p.ECH_opts {
		switch key {
		case "enable":
			flag, err := strconv.ParseBool(fmt.Sprint(value))
			if err != nil {
				return naiveNode{}, errors.New("invalid NaiveProxy ECH enable flag")
			}
			node.ECHEnabled = flag
		case "config", "query-server-name":
			text, ok := value.(string)
			if !ok {
				return naiveNode{}, errors.New("invalid NaiveProxy ECH configuration")
			}
			if key == "config" {
				node.ECHConfig = text
			} else {
				node.ECHQueryName = text
			}
		default:
			return naiveNode{}, errors.New("unsupported NaiveProxy ECH option")
		}
	}
	if p.Skip_cert_verify || p.Fingerprint != "" {
		return naiveNode{}, errors.New("unsupported NaiveProxy certificate verification option")
	}
	if err := node.normalize(); err != nil {
		return naiveNode{}, err
	}
	return node, nil
}

func (n naiveNode) toProxy() Proxy {
	var ech map[string]any
	if n.ECHEnabled || n.ECHConfig != "" || n.ECHQueryName != "" {
		ech = map[string]any{"enable": n.ECHEnabled}
		if n.ECHConfig != "" {
			ech["config"] = n.ECHConfig
		}
		if n.ECHQueryName != "" {
			ech["query-server-name"] = n.ECHQueryName
		}
	}
	return Proxy{
		Name: n.Name, Type: naiveType, Server: n.Server, Port: FlexPort(n.Port),
		Username: n.Username, Password: n.Password, Protocol: n.Transport, Sni: n.SNI, Ca: n.CA,
		ECH_opts: ech, Udp: n.UDP, Tfo: n.TFO, Mptcp: n.MPTCP, Interface_name: n.InterfaceName,
		Routing_mark: n.RoutingMark, Ip_version: n.IPVersion, Dialer_proxy: n.DialerProxy, NaiveOptions: &n.Options,
	}
}
