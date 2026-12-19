package mcp

import (
	"encoding/json"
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
	ErrInvalidOrigin     = errors.New("enter an HTTP or HTTPS address containing only the scheme, host, and optional port")
	ErrHTTPSRequired     = errors.New("HTTPS is required for public addresses and hostnames other than localhost")
	ErrInvalidRateLimits = errors.New("MCP rate limits must be positive integers within the supported ranges")
)

var dnsName = regexp.MustCompile(`^[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

type Settings struct {
	Enabled      bool        `json:"enabled"`
	PublicOrigin string      `json:"publicOrigin"`
	RateLimits   *rateLimits `json:"rateLimits,omitempty"`
	Epoch        string      `json:"-"`
}

type rateBudget struct {
	PerSecond int `json:"perSecond"`
	Burst     int `json:"burst"`
}

type rateLimits struct {
	Transport rateBudget `json:"transport"`
	Tools     rateBudget `json:"tools"`
}

var defaultRateLimits = rateLimits{Transport: rateBudget{30, 120}, Tools: rateBudget{5, 30}}

func (limits rateLimits) valid() bool {
	return limits.Transport.PerSecond >= 1 && limits.Transport.PerSecond <= 120 &&
		limits.Transport.Burst >= 1 && limits.Transport.Burst <= 480 &&
		limits.Tools.PerSecond >= 1 && limits.Tools.PerSecond <= 60 &&
		limits.Tools.Burst >= 1 && limits.Tools.Burst <= 240
}

func GetSettings() (Settings, error) {
	values, err := models.GetSettings([]string{models.MCPEnabledSetting, models.MCPOriginSetting, models.MCPOAuthEpochSetting, models.MCPRateLimitsSetting})
	if err != nil {
		return Settings{}, err
	}
	limits := defaultRateLimits
	if saved := values[models.MCPRateLimitsSetting]; saved != "" {
		if err := json.Unmarshal([]byte(saved), &limits); err != nil || !limits.valid() {
			return Settings{}, ErrInvalidRateLimits
		}
	}
	return Settings{
		Enabled: values[models.MCPEnabledSetting] == "true", PublicOrigin: values[models.MCPOriginSetting],
		Epoch: values[models.MCPOAuthEpochSetting], RateLimits: &limits,
	}, nil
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
	if settings.RateLimits == nil {
		settings.RateLimits = previous.RateLimits
	}
	if !settings.RateLimits.valid() {
		return Settings{}, ErrInvalidRateLimits
	}
	encodedLimits, err := json.Marshal(settings.RateLimits)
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
		{Key: models.MCPRateLimitsSetting, Value: string(encodedLimits)},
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
