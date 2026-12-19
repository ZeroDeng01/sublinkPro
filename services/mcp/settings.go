package mcp

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"sublink/models"

	"github.com/google/uuid"
)

const (
	ResourcePath = "/api/mcp"
	MetadataPath = "/.well-known/oauth-protected-resource" + ResourcePath
)

var (
	ErrInvalidOrigin = errors.New("enter an HTTP or HTTPS address containing only the scheme, host, and optional port")
	ErrHTTPSRequired = errors.New("HTTPS is required for public addresses and hostnames other than localhost")
)

var dnsName = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

type Settings struct {
	Enabled      bool   `json:"enabled"`
	PublicOrigin string `json:"publicOrigin"`
	Epoch        string `json:"-"`
}

func GetSettings() (Settings, error) {
	values, err := models.GetSettings([]string{models.MCPEnabledSetting, models.MCPOriginSetting, models.MCPOAuthEpochSetting})
	if err != nil {
		return Settings{}, err
	}
	return Settings{Enabled: values[models.MCPEnabledSetting] == "true", PublicOrigin: values[models.MCPOriginSetting], Epoch: values[models.MCPOAuthEpochSetting]}, nil
}

func (s *Server) SaveSettings(settings Settings) (Settings, error) {
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	if settings.Enabled || settings.PublicOrigin != "" {
		origin, err := normalizeOrigin(settings.PublicOrigin)
		if err != nil {
			return Settings{}, err
		}
		settings.PublicOrigin = origin
	}
	previous, err := GetSettings()
	if err != nil {
		return Settings{}, err
	}
	settings.Epoch = previous.Epoch
	if previous.PublicOrigin != settings.PublicOrigin || settings.Epoch == "" {
		next, err := uuid.NewRandom()
		if err != nil {
			return Settings{}, err
		}
		settings.Epoch = next.String()
	}
	return settings, models.SetSettings([]models.SystemSetting{
		{Key: models.MCPEnabledSetting, Value: strconv.FormatBool(settings.Enabled)},
		{Key: models.MCPOriginSetting, Value: settings.PublicOrigin},
		{Key: models.MCPOAuthEpochSetting, Value: settings.Epoch},
	})
}

func normalizeOrigin(raw string) (string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.User != nil ||
		(parsed.Path != "" && parsed.Path != "/") || parsed.RawPath != "" ||
		parsed.ForceQuery || parsed.RawQuery != "" || strings.Contains(raw, "#") ||
		len(parsed.Host) > 260 || strings.HasSuffix(parsed.Host, ":") {
		return "", ErrInvalidOrigin
	}
	host := strings.ToLower(parsed.Hostname())
	addr, addrErr := netip.ParseAddr(host)
	isIP := addrErr == nil && addr.Zone() == ""
	if (!dnsName.MatchString(host) || strings.HasPrefix(parsed.Host, "[")) && !isIP {
		return "", ErrInvalidOrigin
	}
	port := parsed.Port()
	if port != "" {
		number, err := strconv.ParseUint(port, 10, 16)
		if err != nil || number == 0 {
			return "", ErrInvalidOrigin
		}
		port = strconv.FormatUint(number, 10)
	}
	defaultPort := "443"
	if parsed.Scheme == "http" {
		if host != "localhost" && (!isIP || !localAddress(addr)) {
			return "", ErrHTTPSRequired
		}
		if isIP {
			host = addr.String()
		}
		defaultPort = "80"
	}
	if port != "" && port != defaultPort {
		host = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return parsed.Scheme + "://" + host, nil
}
