package mcp

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"sublink/config"
	"sublink/models"

	"github.com/google/uuid"
	"github.com/ory/fosite"
	"gorm.io/gorm"
)

type ConsentSummary struct {
	ClientName  string      `json:"clientName"`
	RedirectURI string      `json:"redirectUri"`
	Permissions Permissions `json:"permissions"`
	ExpiresAt   time.Time   `json:"expiresAt"`
}

type ConsentDecision struct {
	Approve     bool        `json:"approve"`
	Permissions Permissions `json:"permissions"`
}

func (s *Server) Authorize(w http.ResponseWriter, r *http.Request, source string) {
	settings, ok := oauthSettings(w, r, false)
	if !ok {
		return
	}
	if !s.oauthLimit.allow(source, authenticationBudget) {
		retryLater(w, "oauth")
		return
	}
	if len(r.URL.RawQuery) > oauthBodyLimit {
		http.Error(w, "invalid OAuth authorization request", http.StatusBadRequest)
		return
	}
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !uniqueParams(params) || !validUUID(params.Get("client_id")) {
		http.Error(w, "invalid OAuth authorization request", http.StatusBadRequest)
		return
	}
	db := models.OpenMCPOAuth(r.Context())
	client, err := db.Client(params.Get("client_id"))
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (client.RevokedAt != nil || params.Get("redirect_uri") != client.RedirectURI)) {
		http.Error(w, "invalid OAuth client or callback", http.StatusBadRequest)
		return
	}
	if err != nil {
		http.Error(w, "OAuth authorization unavailable", http.StatusServiceUnavailable)
		return
	}
	if models.IsDemoMode() {
		http.Error(w, "OAuth authorization unavailable in demo mode", http.StatusForbidden)
		return
	}
	// After exact callback validation, OAuth errors can safely return to it.
	fail := func(code string) {
		http.Redirect(w, r, oauthRedirect(client.RedirectURI, settings.PublicOrigin, params.Get("state"), url.Values{"error": {code}}), http.StatusSeeOther)
	}
	resource := settings.PublicOrigin + ResourcePath
	if params.Get("resource") != resource {
		fail("invalid_target")
		return
	}
	if params.Get("scope") != connectScope {
		fail("invalid_scope")
		return
	}
	if params.Get("response_type") != "code" {
		fail("unsupported_response_type")
		return
	}
	challenge, err := base64.RawURLEncoding.Strict().DecodeString(params.Get("code_challenge"))
	if err != nil || len(challenge) != 32 || params.Get("code_challenge_method") != "S256" ||
		(params.Get("response_mode") != "" && params.Get("response_mode") != "query") || len(params.Get("state")) < fosite.MinParameterEntropy || len(params.Get("state")) > 2048 {
		fail("invalid_request")
		return
	}
	// Only parameters supported by this flow reach Fosite. In particular, no
	// client-provided request object, audience, or URI is dereferenced.
	flow := url.Values{"audience": {resource}}
	for _, field := range []string{"client_id", "redirect_uri", "response_type", "scope", "state", "code_challenge", "code_challenge_method"} {
		flow.Set(field, params.Get(field))
	}

	id, err := uuid.NewRandom()
	if err != nil {
		fail("server_error")
		return
	}
	consent := models.MCPConsent{
		ID: id.String(), ClientID: client.ID, Epoch: settings.Epoch,
		Params: flow, ExpiresAt: time.Now().UTC().Add(10 * time.Minute),
	}
	if err := db.CreateConsent(&consent); err != nil {
		fail("server_error")
		return
	}
	page := settings.PublicOrigin + config.GetWebBasePath() + "/accesskey/mcp/consent?id=" + url.QueryEscape(consent.ID)
	http.Redirect(w, r, page, http.StatusSeeOther)
}

func oauthRedirect(callback, issuer, state string, parameters url.Values) string {
	uri, _ := url.Parse(callback) // callback was validated at client registration and matched exactly
	query := uri.Query()
	for key, values := range parameters {
		if len(values) != 0 {
			query.Set(key, values[0])
		}
	}
	query.Set("iss", issuer)
	if state != "" {
		query.Set("state", state)
	}
	uri.RawQuery = query.Encode()
	return uri.String()
}

func consentDetails(db models.MCPOAuthStore, settings Settings, id string) (models.MCPConsent, models.MCPOAuthClient, error) {
	if !settings.oauthEnabled() || !validUUID(id) {
		return models.MCPConsent{}, models.MCPOAuthClient{}, ErrConsent
	}
	consent, err := db.Consent(id)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil &&
		(consent.Epoch != settings.Epoch || consent.ConsumedAt != nil || !consent.ExpiresAt.After(time.Now()))) {
		return consent, models.MCPOAuthClient{}, ErrConsent
	}
	if err != nil {
		return consent, models.MCPOAuthClient{}, err
	}
	client, err := db.Client(consent.ClientID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && client.RevokedAt != nil) {
		return consent, client, ErrConsent
	}
	return consent, client, err
}

func ReadConsent(ctx context.Context, id string, user models.User, webToken string) (ConsentSummary, error) {
	settings, err := GetSettings()
	if err != nil {
		return ConsentSummary{}, err
	}
	db := models.OpenMCPOAuth(ctx)
	consent, client, err := consentDetails(db, settings, id)
	if err != nil {
		return ConsentSummary{}, err
	}
	session := digest(webToken)
	if consent.SessionDigest == "" {
		if err := db.BindConsent(id, user.ID, session, time.Now().UTC()); err != nil {
			return ConsentSummary{}, err
		}
		consent, _, err = consentDetails(db, settings, id)
		if err != nil {
			return ConsentSummary{}, err
		}
	}
	if consent.UserID != user.ID || consent.SessionDigest != session {
		return ConsentSummary{}, ErrConsent
	}
	return ConsentSummary{ClientName: client.Name, RedirectURI: client.RedirectURI, Permissions: client.Permissions, ExpiresAt: consent.ExpiresAt}, nil
}

func (s *Server) DecideConsent(ctx context.Context, id string, user models.User, webToken string, decision ConsentDecision) (string, error) {
	settings, err := GetSettings()
	if err != nil {
		return "", err
	}
	db := models.OpenMCPOAuth(ctx)
	consent, _, err := consentDetails(db, settings, id)
	if err != nil {
		return "", err
	}
	var redirect string
	err = db.Transaction(func(tx models.MCPOAuthStore) error {
		if err := tx.LockClient(consent.ClientID); err != nil {
			return err
		}
		consent, client, err := consentDetails(tx, settings, id)
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if err := tx.ConsumeConsent(id, user.ID, digest(webToken), now); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrConsent
			}
			return err
		}

		params := url.Values(consent.Params)
		if !decision.Approve {
			redirect = oauthRedirect(client.RedirectURI, settings.PublicOrigin, params.Get("state"), url.Values{"error": {"access_denied"}})
			return nil
		}
		granted := intersect(decision.Permissions, client.Permissions)
		if !s.validPermissions(decision.Permissions) || len(granted) != len(decision.Permissions) {
			return ErrInvalidKey
		}
		for module, access := range granted {
			if access != decision.Permissions[module] {
				return ErrInvalidKey
			}
		}
		adapter := &oauthStorage{db: tx, settings: settings, clientID: client.ID}
		provider := oauthProvider(adapter)
		// The authorize endpoint accepted a fixed code flow and matched the
		// exact registered callback before storing these form parameters.
		req := fosite.NewAuthorizeRequest()
		req.Client, err = adapter.GetClient(ctx, client.ID)
		if err != nil {
			return err
		}
		req.RedirectURI, err = url.Parse(client.RedirectURI)
		if err != nil {
			return err
		}
		req.Form = params
		req.State = params.Get("state")
		req.ResponseMode = fosite.ResponseModeQuery
		req.ResponseTypes = fosite.Arguments{"code"}
		req.AppendRequestedScope(connectScope)
		req.AppendRequestedAudience(params.Get("audience"))
		grant := models.MCPOAuthGrant{
			ID: req.GetID(), ClientID: client.ID, UserID: user.ID,
			CredentialSign: models.GenerateCredentialSign(user.Username, user.Password),
			Epoch:          settings.Epoch, Resource: params.Get("audience"), Permissions: granted,
			CreatedAt: now, ExpiresAt: now.Add(grantLifetime),
		}
		if err := tx.CreateGrant(&grant); err != nil {
			return err
		}
		req.GrantScope(connectScope)
		req.GrantAudience(grant.Resource)
		res, err := provider.NewAuthorizeResponse(ctx, req, &fosite.DefaultSession{
			Subject: strconv.Itoa(user.ID),
		})
		if err != nil {
			return err
		}
		redirect = oauthRedirect(client.RedirectURI, settings.PublicOrigin, params.Get("state"), res.GetParameters())
		return nil
	})
	return redirect, err
}
