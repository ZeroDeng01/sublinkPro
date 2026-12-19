package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"sublink/config"
	"sublink/models"

	"github.com/google/uuid"
	"github.com/ory/fosite"
	"github.com/ory/fosite/compose"
	oauth2 "github.com/ory/fosite/handler/oauth2"
	"github.com/ory/fosite/handler/pkce"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

const oauthTokenPrefix = "ory_at_"

const (
	connectScope   = "mcp:connect"
	oauthPath      = ResourcePath + "/oauth"
	authorizePath  = oauthPath + "/authorize"
	tokenPath      = oauthPath + "/token"
	revokePath     = oauthPath + "/revoke"
	discoveryPath  = "/.well-known/oauth-authorization-server"
	oauthBodyLimit = 16 << 10
	accessLifetime = 15 * time.Minute
	codeLifetime   = 5 * time.Minute
	grantLifetime  = 30 * 24 * time.Hour
)

var (
	ErrInvalidClient = errors.New("provide a name, an exact HTTPS callback, and supported permissions")
	ErrConsent       = errors.New("authorization request is unavailable")
)

type NewOAuthClient struct {
	Name        string      `json:"name"`
	RedirectURI string      `json:"redirectUri"`
	Permissions Permissions `json:"permissions"`
}

type IssuedClient struct {
	Client models.MCPOAuthClient `json:"client"`
	Secret string                `json:"secret"`
}

func (s *Server) CreateOAuthClient(ctx context.Context, input NewOAuthClient) (IssuedClient, error) {
	name := strings.TrimSpace(input.Name)
	callback := strings.TrimSpace(input.RedirectURI)
	if name == "" || utf8.RuneCountInString(name) > 120 || !validCallback(callback) || !s.validPermissions(input.Permissions) {
		return IssuedClient{}, ErrInvalidClient
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return IssuedClient{}, err
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return IssuedClient{}, err
	}
	secret := base64.RawURLEncoding.EncodeToString(buf)
	hash, err := bcrypt.GenerateFromPassword([]byte(secret), 12)
	if err != nil {
		return IssuedClient{}, err
	}
	client := models.MCPOAuthClient{
		ID: id.String(), Name: name, RedirectURI: callback, Permissions: input.Permissions, SecretHash: hash,
	}
	if err := models.OpenMCPOAuth(ctx).CreateClient(&client); err != nil {
		return IssuedClient{}, err
	}
	return IssuedClient{Client: client, Secret: secret}, nil
}

func validCallback(raw string) bool {
	if len(raw) > 2048 || strings.Contains(raw, "#") {
		return false
	}
	uri, err := url.Parse(raw)
	if err != nil || uri.Scheme != "https" || uri.User != nil || uri.Opaque != "" || uri.Fragment != "" {
		return false
	}
	if _, err := normalizeOrigin(uri.Scheme + "://" + uri.Host); err != nil {
		return false
	}
	query, err := url.ParseQuery(uri.RawQuery)
	if err != nil {
		return false
	}
	for _, key := range []string{"code", "error", "error_description", "error_uri", "state", "iss"} {
		if query.Has(key) {
			return false
		}
	}
	return true
}

func oauthConfig(settings Settings) *fosite.Config {
	secret := sha256.Sum256([]byte("sublink-mcp-oauth\x00" + config.GetJwtSecret() + "\x00" + settings.Epoch))
	return &fosite.Config{
		GlobalSecret: secret[:], AccessTokenLifespan: accessLifetime, AuthorizeCodeLifespan: codeLifetime,
		RefreshTokenLifespan: grantLifetime, RefreshTokenScopes: []string{connectScope},
		EnforcePKCE: true, ScopeStrategy: fosite.ExactScopeStrategy, AccessTokenIssuer: settings.PublicOrigin,
		TokenURL: settings.PublicOrigin + tokenPath, OmitRedirectScopeParam: true,
	}
}

func oauthProvider(store *oauthStorage) *fosite.Fosite {
	cfg := oauthConfig(store.settings)
	strategy := compose.NewOAuth2HMACStrategy(cfg)
	code := &oauth2.AuthorizeExplicitGrantHandler{
		AccessTokenStrategy: strategy, RefreshTokenStrategy: strategy, AuthorizeCodeStrategy: strategy,
		CoreStorage: store, TokenRevocationStorage: store, Config: cfg,
	}
	proof := &pkce.Handler{AuthorizeCodeStrategy: strategy, Storage: store, Config: cfg}
	refresh := &oauth2.RefreshTokenGrantHandler{
		AccessTokenStrategy: strategy, RefreshTokenStrategy: strategy, TokenRevocationStorage: store, Config: cfg,
	}
	cfg.AuthorizeEndpointHandlers.Append(code)
	cfg.AuthorizeEndpointHandlers.Append(proof)
	cfg.TokenEndpointHandlers.Append(code)
	cfg.TokenEndpointHandlers.Append(refresh)
	cfg.TokenEndpointHandlers.Append(proof)
	cfg.RevocationHandlers.Append(&oauth2.TokenRevocationHandler{
		TokenRevocationStorage: store, AccessTokenStrategy: strategy, RefreshTokenStrategy: strategy,
	})
	return fosite.NewOAuth2Provider(store, cfg)
}

// exchangeOAuth invokes the installed Fosite handlers on an already
// authenticated request. This server offers only the two registered grants.
func exchangeOAuth(ctx context.Context, provider *fosite.Fosite, client fosite.Client, form url.Values) (*fosite.AccessRequest, error) {
	request := fosite.NewAccessRequest(&fosite.DefaultSession{})
	grant := form.Get("grant_type")
	if grant != "authorization_code" && grant != "refresh_token" {
		return request, fosite.ErrUnsupportedGrantType
	}
	request.Client = client
	request.Form = form
	request.GrantTypes = fosite.Arguments{grant}
	request.SetRequestedScopes(strings.Fields(form.Get("scope")))
	request.SetRequestedAudience([]string{form.Get("resource")})

	for _, handler := range provider.Config.GetTokenEndpointHandlers(ctx) {
		if handler.CanHandleTokenEndpointRequest(ctx, request) {
			if err := handler.HandleTokenEndpointRequest(ctx, request); err != nil {
				return request, err
			}
		}
	}
	return request, nil
}

func authenticateOAuth(ctx context.Context, settings Settings, token string) (identity, error) {
	if len(token) > 512 || !strings.HasPrefix(token, oauthTokenPrefix) {
		return identity{}, ErrInvalidCredential
	}
	storage := oauthStorage{db: models.OpenMCPOAuth(ctx), settings: settings}
	strategy := compose.NewOAuth2HMACStrategy(oauthConfig(settings))
	request, err := storage.GetAccessTokenSession(ctx, strategy.AccessTokenSignature(ctx, token), nil)
	if errors.Is(err, fosite.ErrNotFound) || errors.Is(err, fosite.ErrInactiveToken) {
		return identity{}, ErrInvalidCredential
	}
	if err != nil {
		return identity{}, err
	}
	if strategy.ValidateAccessToken(ctx, request, token) != nil || !request.GetGrantedScopes().Has(connectScope) ||
		!request.GetGrantedAudience().Has(settings.PublicOrigin+ResourcePath) {
		return identity{}, ErrInvalidCredential
	}
	grant, user, err := storage.activeGrant(request.GetID())
	if errors.Is(err, fosite.ErrNotFound) {
		return identity{}, ErrInvalidCredential
	}
	if err != nil {
		return identity{}, err
	}
	client, err := storage.db.Client(grant.ClientID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && client.RevokedAt != nil) {
		return identity{}, ErrInvalidCredential
	}
	if err != nil {
		return identity{}, err
	}
	permissions := intersect(grant.Permissions, client.Permissions)
	return identity{user: user, id: grant.ID, permissions: permissions}, nil
}

func intersect(granted, ceiling Permissions) Permissions {
	effective := make(Permissions)
	for module, access := range granted {
		if ceiling.allows(module, access) {
			effective[module] = access
		} else if ceiling.allows(module, "read") {
			effective[module] = "read"
		}
	}
	return effective
}

func (s *Server) Metadata(w http.ResponseWriter, r *http.Request) {
	settings, ok := oauthSettings(w, r, false)
	if !ok {
		return
	}
	origin := settings.PublicOrigin
	if r.URL.Path == MetadataPath {
		writeOAuthJSON(w, http.StatusOK, map[string]any{
			"resource": origin + ResourcePath, "authorization_servers": []string{origin},
			"scopes_supported": []string{connectScope}, "bearer_methods_supported": []string{"header"},
		})
		return
	}
	writeOAuthJSON(w, http.StatusOK, map[string]any{
		"issuer": origin, "authorization_endpoint": origin + authorizePath, "token_endpoint": origin + tokenPath,
		"revocation_endpoint": origin + revokePath, "response_types_supported": []string{"code"},
		"response_modes_supported": []string{"query"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
		"token_endpoint_auth_methods_supported":      []string{"client_secret_basic"},
		"revocation_endpoint_auth_methods_supported": []string{"client_secret_basic"},
		"code_challenge_methods_supported":           []string{"S256"}, "scopes_supported": []string{connectScope},
		"authorization_response_iss_parameter_supported": true,
	})
}

func oauthSettings(w http.ResponseWriter, r *http.Request, checkOrigin bool) (Settings, bool) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	settings, err := GetSettings()
	switch {
	case err != nil:
		writeOAuthJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "temporarily_unavailable"})
	case !settings.oauthEnabled():
		http.NotFound(w, r)
	case !SecureTransport(r) || (checkOrigin && !validOrigin(r.Header, settings.PublicOrigin)):
		writeOAuthJSON(w, http.StatusForbidden, map[string]string{"error": "invalid_request"})
	default:
		return settings, true
	}
	return Settings{}, false
}

func validOrigin(header http.Header, origin string) bool {
	values := header.Values("Origin")
	return len(values) == 0 || (len(values) == 1 && values[0] == origin)
}

func writeOAuthJSON(w http.ResponseWriter, status int, result any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(result)
}

func (s *Server) Token(w http.ResponseWriter, r *http.Request, source string) {
	s.oauthToken(w, r, source, false)
}

func (s *Server) Revoke(w http.ResponseWriter, r *http.Request, source string) {
	s.oauthToken(w, r, source, true)
}

func (s *Server) oauthToken(w http.ResponseWriter, r *http.Request, source string, revoke bool) {
	settings, ok := oauthSettings(w, r, true)
	if !ok {
		return
	}
	if !s.oauthLimit.allow(source, authenticationBudget) {
		retryLater(w, "oauth")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, oauthBodyLimit)
	contentType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if contentType != "application/x-www-form-urlencoded" || r.URL.RawQuery != "" || r.ParseForm() != nil || !uniqueParams(r.PostForm) {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	clientID, secret, basic := r.BasicAuth()
	if !basic || len(r.Header.Values("Authorization")) != 1 || len(r.Header.Values("X-API-Key")) != 0 ||
		!validUUID(clientID) || len(secret) != 43 || r.PostForm.Has("client_assertion_type") ||
		r.PostForm.Has("client_assertion") || r.PostForm.Has("client_id") || r.PostForm.Has("client_secret") {
		w.Header().Set("WWW-Authenticate", `Basic realm="SublinkPro MCP"`)
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if !revoke && r.PostForm.Get("resource") != settings.PublicOrigin+ResourcePath {
		writeOAuthJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_target"})
		return
	}

	ctx := r.Context()
	store := models.OpenMCPOAuth(ctx)
	client, lookupErr := store.Client(clientID)
	if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
		writeOAuthJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "temporarily_unavailable"})
		return
	}
	if lookupErr != nil || client.RevokedAt != nil || bcrypt.CompareHashAndPassword(client.SecretHash, []byte(secret)) != nil {
		w.Header().Set("WWW-Authenticate", `Basic realm="SublinkPro MCP"`)
		writeOAuthJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	if models.IsDemoMode() {
		writeOAuthJSON(w, http.StatusForbidden, map[string]string{"error": "access_denied"})
		return
	}

	var protocolErr error
	var request fosite.AccessRequester
	var response fosite.AccessResponder
	var provider *fosite.Fosite
	dbErr := store.Transaction(func(tx models.MCPOAuthStore) error {
		if err := tx.LockClient(clientID); err != nil {
			return err
		}
		adapter := &oauthStorage{db: tx, settings: settings, clientID: clientID}
		provider = oauthProvider(adapter)
		current, err := adapter.GetClient(ctx, clientID)
		switch {
		case errors.Is(err, fosite.ErrNotFound):
			protocolErr = fosite.ErrInvalidClient
		case err != nil:
			return err
		case revoke:
			token := r.PostForm.Get("token")
			if token == "" {
				protocolErr = fosite.ErrInvalidRequest
				break
			}
			handler := provider.Config.GetRevocationHandlers(ctx)[0]
			protocolErr = handler.RevokeToken(ctx, token, fosite.TokenType(r.PostForm.Get("token_type_hint")), current)
		default:
			request, protocolErr = exchangeOAuth(ctx, provider, current, r.PostForm)
			if protocolErr == nil {
				response, protocolErr = provider.NewAccessResponse(ctx, request)
			}
		}
		if adapter.failure != nil {
			return adapter.failure
		}
		if protocolErr != nil && (!adapter.revoked || !errors.Is(protocolErr, fosite.ErrInvalidGrant)) {
			return protocolErr
		}
		return nil
	})
	switch {
	case dbErr != nil && dbErr != protocolErr:
		writeOAuthJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "temporarily_unavailable"})
	case revoke:
		provider.WriteRevocationResponse(ctx, w, protocolErr)
	case protocolErr != nil:
		provider.WriteAccessError(ctx, w, request, protocolErr)
	default:
		provider.WriteAccessResponse(ctx, w, request, response)
	}
}

func uniqueParams(form url.Values) bool {
	for _, values := range form {
		if len(values) != 1 {
			return false
		}
	}
	return true
}

func validUUID(id string) bool {
	return len(id) == 36 && uuid.Validate(id) == nil
}

var _ oauth2.CoreStorage = (*oauthStorage)(nil)
