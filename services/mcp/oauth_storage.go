package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"time"

	"sublink/models"

	"github.com/ory/fosite"
	"gorm.io/gorm"
)

// oauthStorage maps Fosite's protocol records to the grant and transaction that
// own them. Only whitelisted form fields persist, and token IDs are signatures.
type oauthStorage struct {
	db       models.MCPOAuthStore
	settings Settings
	clientID string
	revoked  bool
	failure  error
}

func (s *oauthStorage) GetClient(_ context.Context, id string) (fosite.Client, error) {
	client, err := s.db.Client(id)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && client.RevokedAt != nil) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &fosite.DefaultOpenIDConnectClient{
		DefaultClient: &fosite.DefaultClient{
			ID: client.ID, Secret: client.SecretHash, RedirectURIs: []string{client.RedirectURI},
			GrantTypes: []string{"authorization_code", "refresh_token"}, ResponseTypes: []string{"code"},
			Scopes: []string{connectScope}, Audience: []string{s.settings.PublicOrigin + ResourcePath},
		},
		TokenEndpointAuthMethod: "client_secret_basic",
	}, nil
}

func (*oauthStorage) ClientAssertionJWTValid(context.Context, string) error {
	return fosite.ErrInvalidClient
}

func (*oauthStorage) SetClientAssertionJWT(context.Context, string, time.Time) error {
	return fosite.ErrInvalidClient
}

type storedRequest struct {
	RequestedAt       time.Time             `json:"requestedAt"`
	RequestedScope    fosite.Arguments      `json:"requestedScope"`
	GrantedScope      fosite.Arguments      `json:"grantedScope"`
	RequestedAudience fosite.Arguments      `json:"requestedAudience"`
	GrantedAudience   fosite.Arguments      `json:"grantedAudience"`
	Form              url.Values            `json:"form"`
	Session           fosite.DefaultSession `json:"session"`
}

func (s *oauthStorage) put(kind, signature string, req fosite.Requester) error {
	session, ok := req.GetSession().(*fosite.DefaultSession)
	if !ok {
		return fosite.ErrServerError
	}
	expires := session.GetExpiresAt(fosite.TokenType(kind))
	if kind == "pkce" {
		expires = session.GetExpiresAt(fosite.AuthorizeCode)
	}
	grant, err := s.db.Grant(req.GetID())
	if err != nil {
		return err
	}
	// Retain used refresh signatures until the grant expires to detect reuse.
	if kind == string(fosite.RefreshToken) || expires.IsZero() || expires.After(grant.ExpiresAt) {
		expires = grant.ExpiresAt
	}
	form := url.Values{}
	for _, field := range []string{"redirect_uri", "code_challenge", "code_challenge_method"} {
		if value := req.GetRequestForm().Get(field); value != "" {
			form.Set(field, value)
		}
	}
	encoded, err := json.Marshal(storedRequest{
		RequestedAt: req.GetRequestedAt(), RequestedScope: req.GetRequestedScopes(), GrantedScope: req.GetGrantedScopes(),
		RequestedAudience: req.GetRequestedAudience(), GrantedAudience: req.GetGrantedAudience(), Form: form, Session: *session,
	})
	if err != nil {
		return err
	}
	return s.db.CreateToken(&models.MCPOAuthToken{
		ID: kind + ":" + signature, Kind: kind, GrantID: grant.ID, ClientID: req.GetClient().GetID(),
		Request: encoded, ExpiresAt: expires,
	})
}

func (s *oauthStorage) get(ctx context.Context, kind, signature string) (fosite.Requester, error) {
	token, err := s.db.Token(kind + ":" + signature)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (!token.ExpiresAt.After(time.Now()) || (s.clientID != "" && token.ClientID != s.clientID))) {
		return nil, fosite.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if _, _, err := s.activeGrant(token.GrantID); err != nil {
		return nil, err
	}
	var data storedRequest
	if err := json.Unmarshal(token.Request, &data); err != nil {
		return nil, err
	}
	client, err := s.GetClient(ctx, token.ClientID)
	if err != nil {
		return nil, err
	}
	req := &fosite.Request{
		ID: token.GrantID, Client: client, RequestedAt: data.RequestedAt, RequestedScope: data.RequestedScope,
		GrantedScope: data.GrantedScope, RequestedAudience: data.RequestedAudience, GrantedAudience: data.GrantedAudience,
		Form: data.Form, Session: &data.Session,
	}
	if token.ConsumedAt != nil {
		if kind == string(fosite.AuthorizeCode) {
			return req, fosite.ErrInvalidatedAuthorizeCode
		}
		return req, fosite.ErrInactiveToken
	}
	return req, nil
}

func (s *oauthStorage) activeGrant(id string) (models.MCPOAuthGrant, models.User, error) {
	grant, err := s.db.Grant(id)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil &&
		(grant.RevokedAt != nil || !grant.ExpiresAt.After(time.Now()) ||
			grant.Epoch != s.settings.Epoch || grant.Resource != s.settings.PublicOrigin+ResourcePath)) {
		return grant, models.User{}, fosite.ErrNotFound
	}
	if err != nil {
		return grant, models.User{}, err
	}
	user, err := s.db.User(grant.UserID)
	if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && (!IsAdmin(user) ||
		models.GenerateCredentialSign(user.Username, user.Password) != grant.CredentialSign)) {
		return grant, user, fosite.ErrNotFound
	}
	return grant, user, err
}

func (s *oauthStorage) CreateAuthorizeCodeSession(_ context.Context, signature string, req fosite.Requester) error {
	return s.put(string(fosite.AuthorizeCode), signature, req)
}

func (s *oauthStorage) GetAuthorizeCodeSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, string(fosite.AuthorizeCode), signature)
}

func (s *oauthStorage) InvalidateAuthorizeCodeSession(_ context.Context, signature string) error {
	return s.db.ConsumeToken(string(fosite.AuthorizeCode)+":"+signature, time.Now().UTC())
}

func (s *oauthStorage) CreateAccessTokenSession(_ context.Context, signature string, req fosite.Requester) error {
	return s.put(string(fosite.AccessToken), signature, req)
}

func (s *oauthStorage) GetAccessTokenSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, string(fosite.AccessToken), signature)
}

func (s *oauthStorage) DeleteAccessTokenSession(_ context.Context, signature string) error {
	return s.db.ConsumeToken(string(fosite.AccessToken)+":"+signature, time.Now().UTC())
}

func (s *oauthStorage) CreateRefreshTokenSession(_ context.Context, signature, _ string, req fosite.Requester) error {
	return s.put(string(fosite.RefreshToken), signature, req)
}

func (s *oauthStorage) GetRefreshTokenSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, string(fosite.RefreshToken), signature)
}

func (s *oauthStorage) DeleteRefreshTokenSession(context.Context, string) error {
	// An inactive refresh token must remain recognizable until the grant ends.
	return nil
}

func (s *oauthStorage) RotateRefreshToken(_ context.Context, grantID string, signature string) error {
	if err := s.db.ConsumeToken(string(fosite.RefreshToken)+":"+signature, time.Now().UTC()); err != nil {
		return err
	}
	return s.db.DeleteAccessTokens(grantID)
}

func (s *oauthStorage) RevokeRefreshToken(_ context.Context, grantID string) error {
	return s.revoke(grantID)
}

func (s *oauthStorage) RevokeAccessToken(_ context.Context, grantID string) error {
	return s.revoke(grantID)
}

func (s *oauthStorage) revoke(grantID string) error {
	if err := s.db.RevokeGrant(grantID, 0, time.Now().UTC()); err != nil {
		s.failure = err
		return err
	}
	s.revoked = true
	return nil
}

func (s *oauthStorage) CreatePKCERequestSession(_ context.Context, signature string, req fosite.Requester) error {
	return s.put("pkce", signature, req)
}

func (s *oauthStorage) GetPKCERequestSession(ctx context.Context, signature string, _ fosite.Session) (fosite.Requester, error) {
	return s.get(ctx, "pkce", signature)
}

func (*oauthStorage) DeletePKCERequestSession(context.Context, string) error {
	// Fosite calls this before checking the verifier. The code's atomic
	// consumption and the PKCE record's expiry govern reuse.
	return nil
}
