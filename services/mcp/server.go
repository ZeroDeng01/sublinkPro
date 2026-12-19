package mcp

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"sublink/models"
	"sublink/utils"

	"github.com/google/uuid"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/time/rate"
)

const messageLimit = 1 << 20

type requestState struct {
	identity
	ctx        context.Context
	request    string
	origin     string
	toolBudget rateBudget
}

type requestStateKey struct{}

type Server struct {
	handler    http.Handler
	settingsMu sync.Mutex
	tools      map[string]tool
	names      []string
	modules    map[string]bool
	attempts   limiter
	oauthLimit limiter
	requests   limiter
	calls      limiter
	writeMu    sync.Mutex
	writing    map[string]struct{}
}

func New(version string) *Server {
	s := &Server{
		tools: make(map[string]tool), modules: make(map[string]bool),
		attempts: newLimiter(), oauthLimit: newLimiter(),
		requests: newLimiter(), calls: newLimiter(), writing: make(map[string]struct{}),
	}
	s.registerDashboard()
	s.registerNodes()
	s.registerNodeCatalog()
	s.registerNodeLinks()
	s.registerGeoIP()
	s.registerNodeWrites()
	s.registerSubscriptions()
	s.registerSubscriptionWrites()
	s.registerSubscriptionChains()
	s.registerShares()
	s.registerShareBatches()
	s.registerAirports()
	s.registerAirportActions()
	s.registerNodeChecks()
	s.registerHosts()
	s.registerCountryRules()
	s.registerGroupSort()
	s.registerScripts()
	s.registerTemplates()
	s.registerTags()
	s.registerTasks()
	s.registerRuleProviders()
	s.registerProxyGateway()
	s.registerProxyGatewayConfiguration()
	s.registerCloudflared()
	s.registerTelegram()
	s.registerAssistantSettings()
	s.registerSubStore()
	s.registerWebhooks()
	s.registerBackups()
	s.registerProfile()
	s.registerSettings(version)
	slices.Sort(s.names)

	protocol := sdk.NewServer(&sdk.Implementation{Name: "SublinkPro", Version: version}, &sdk.ServerOptions{
		Capabilities: &sdk.ServerCapabilities{Tools: &sdk.ToolCapabilities{}},
	})
	for _, name := range s.names {
		entry := s.tools[name]
		protocol.AddTool(entry.tool, entry.run)
	}
	protocol.AddReceivingMiddleware(s.authorizeTools)
	s.handler = sdk.NewStreamableHTTPHandler(func(*http.Request) *sdk.Server { return protocol }, &sdk.StreamableHTTPOptions{
		Stateless: true, JSONResponse: true, MaxRequestBodyBytes: messageLimit, PropagateRequestCancellation: true,
	})
	return s
}

func (s *Server) Modules() []Module {
	modules := make([]Module, 0, len(s.modules))
	for name, write := range s.modules {
		explicit := name == "sensitive_export" || name == "recovery" || name == "backup_transfer"
		modules = append(modules, Module{Name: name, Write: write, Explicit: explicit})
	}
	slices.SortFunc(modules, func(a, b Module) int { return strings.Compare(a.Name, b.Name) })
	return modules
}

func (s *Server) validPermissions(permissions Permissions) bool {
	if len(permissions) == 0 {
		return false
	}
	for module, access := range permissions {
		write, exists := s.modules[module]
		if !exists || (access != "read" && (access != "write" || !write)) {
			return false
		}
	}
	return true
}

func (s *Server) Serve(w http.ResponseWriter, r *http.Request, source string) {
	w.Header().Set("Cache-Control", "no-store")
	settings, err := GetSettings()
	if err != nil {
		http.Error(w, "MCP settings unavailable", http.StatusServiceUnavailable)
		return
	}
	if !settings.Enabled {
		http.NotFound(w, r)
		return
	}
	oauthEnabled := settings.oauthEnabled()
	if (oauthEnabled && !SecureTransport(r)) || (!oauthEnabled && !settings.allowsLocalRequest(r, source)) {
		http.Error(w, "MCP requires HTTPS or a matching local HTTP endpoint", http.StatusForbidden)
		return
	}
	if !validOrigin(r.Header, settings.PublicOrigin) {
		http.Error(w, "invalid origin", http.StatusForbidden)
		return
	}
	token, ok := requestToken(r.Header)
	usesKey := ok && strings.HasPrefix(token, keyPrefix)
	usesOAuth := ok && oauthEnabled && len(r.Header.Values("X-API-Key")) == 0 && strings.HasPrefix(token, oauthTokenPrefix)
	if !usesKey && !usesOAuth {
		writeAuthenticationChallenge(w, settings)
		return
	}
	if s.attempts.blocked(source) {
		retryLater(w, "authentication")
		return
	}
	var actor identity
	if usesKey {
		actor, err = authenticateKey(r.Context(), token)
	} else {
		actor, err = authenticateOAuth(r.Context(), settings, token)
	}
	if errors.Is(err, ErrInvalidCredential) {
		if !s.attempts.allow(source, authenticationBudget) {
			retryLater(w, "authentication")
			return
		}
		writeAuthenticationChallenge(w, settings)
		return
	}
	if err != nil {
		http.Error(w, "MCP authentication unavailable", http.StatusServiceUnavailable)
		return
	}
	if models.IsDemoMode() {
		http.Error(w, "MCP is unavailable in demo mode", http.StatusForbidden)
		return
	}
	if !s.requests.allow(actor.id, settings.RateLimits.Transport) {
		retryLater(w, "transport")
		return
	}
	requestID, err := uuid.NewRandom()
	if err != nil {
		http.Error(w, "MCP request unavailable", http.StatusServiceUnavailable)
		return
	}
	state := requestState{
		identity: actor, ctx: r.Context(), request: requestID.String(), origin: settings.PublicOrigin, toolBudget: settings.RateLimits.Tools,
	}
	w.Header().Set("X-Request-ID", state.request)
	s.handler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestStateKey{}, state)))
}

func requestToken(header http.Header) (string, bool) {
	auth, keys := header.Values("Authorization"), header.Values("X-API-Key")
	switch {
	case len(auth) == 1 && len(keys) == 0:
		scheme, value, ok := strings.Cut(auth[0], " ")
		return value, ok && strings.EqualFold(scheme, "Bearer")
	case len(auth) == 0 && len(keys) == 1:
		return keys[0], true
	default:
		return "", false
	}
}

func writeAuthenticationChallenge(w http.ResponseWriter, settings Settings) {
	challenge := `Bearer realm="SublinkPro MCP"`
	if settings.oauthEnabled() {
		challenge += `, resource_metadata="` + settings.PublicOrigin + MetadataPath + `", scope="mcp:connect"`
	}
	w.Header().Set("WWW-Authenticate", challenge)
	http.Error(w, "MCP authentication required", http.StatusUnauthorized)
}

func retryLater(w http.ResponseWriter, limit string) {
	w.Header().Set("X-Sublink-MCP-Rate-Limit", limit)
	w.Header().Set("Retry-After", "1")
	http.Error(w, "MCP rate limit exceeded", http.StatusTooManyRequests)
}

func (s *Server) beginWrite(id string) bool {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	if _, exists := s.writing[id]; exists {
		return false
	}
	s.writing[id] = struct{}{}
	return true
}

func (s *Server) endWrite(id string) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	delete(s.writing, id)
}

type rateEntry struct {
	limiter *rate.Limiter
	budget  rateBudget
	touched time.Time
}

type limiter struct {
	mu      sync.Mutex
	entries map[string]rateEntry
	sweepAt time.Time
}

var authenticationBudget = rateBudget{PerSecond: 2, Burst: 20}

func newLimiter() limiter {
	return limiter{entries: make(map[string]rateEntry)}
}

func (l *limiter) blocked(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry, ok := l.entries[key]
	return ok && entry.limiter.Tokens() < 1
}

func (l *limiter) allow(key string, budget rateBudget) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if !now.Before(l.sweepAt) {
		for key, entry := range l.entries {
			if now.Sub(entry.touched) > 5*time.Minute {
				delete(l.entries, key)
			}
		}
		l.sweepAt = now.Add(time.Minute)
	}
	entry, ok := l.entries[key]
	if !ok {
		if len(l.entries) >= 8192 {
			return false
		}
		entry.limiter = rate.NewLimiter(rate.Limit(budget.PerSecond), budget.Burst)
	} else if budget != entry.budget {
		entry.limiter.SetLimitAt(now, rate.Limit(budget.PerSecond))
		entry.limiter.SetBurstAt(now, budget.Burst)
	}
	entry.budget = budget
	entry.touched = now
	l.entries[key] = entry
	return entry.limiter.AllowN(now, 1)
}

func audit(state requestState, toolName, code, taskID string, started time.Time) {
	utils.Info("MCP request=%s user=%d credential=%s tool=%s result=%s task=%s duration_ms=%d",
		state.request, state.user.ID, state.id, toolName, code, taskID, time.Since(started).Milliseconds())
}
