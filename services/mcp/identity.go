package mcp

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"sublink/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

const keyPrefix = "slm_"

var (
	ErrInvalidCredential = errors.New("invalid MCP credential")
	ErrInvalidKey        = errors.New("provide a name, supported permissions and a future expiry")
)

// Permissions maps module names to read or write. Write includes read.
type Permissions map[string]string

func (p Permissions) allows(module, access string) bool {
	value := p[module]
	return value == access || (value == "write" && access == "read")
}

type Module struct {
	Name     string `json:"name"`
	Write    bool   `json:"write"`
	Explicit bool   `json:"explicit,omitempty"`
}

type NewKey struct {
	Name        string      `json:"name"`
	Permissions Permissions `json:"permissions"`
	ExpiresAt   *time.Time  `json:"expiresAt"`
	Permanent   bool        `json:"permanent"`
}

type IssuedKey struct {
	Key   models.MCPKey `json:"key"`
	Token string        `json:"token"`
}

type identity struct {
	user        models.User
	id          string
	permissions Permissions
}

func IsAdmin(user models.User) bool {
	return strings.EqualFold(user.Role, "admin")
}

func (s *Server) CreateKey(ctx context.Context, user models.User, input NewKey) (IssuedKey, error) {
	now := time.Now().UTC()
	var expiry *time.Time
	if !input.Permanent {
		expiresAt := now.AddDate(0, 0, 90)
		if input.ExpiresAt != nil {
			expiresAt = input.ExpiresAt.UTC()
		}
		expiry = &expiresAt
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 120 || !s.validPermissions(input.Permissions) ||
		(input.Permanent && input.ExpiresAt != nil) || (expiry != nil && !expiry.After(now)) {
		return IssuedKey{}, ErrInvalidKey
	}
	id, err := uuid.NewRandom()
	if err != nil {
		return IssuedKey{}, err
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return IssuedKey{}, err
	}
	token := keyPrefix + id.String() + "." + base64.RawURLEncoding.EncodeToString(secret)
	key := models.MCPKey{
		ID: id.String(), UserID: user.ID, Name: name, Permissions: input.Permissions,
		CredentialSign: models.GenerateCredentialSign(user.Username, user.Password),
		Digest:         digest(token), CreatedAt: now, ExpiresAt: expiry,
	}
	if err := key.Create(ctx); err != nil {
		return IssuedKey{}, err
	}
	return IssuedKey{Key: key, Token: token}, nil
}

func authenticateKey(ctx context.Context, token string) (identity, error) {
	if !strings.HasPrefix(token, keyPrefix) {
		return identity{}, ErrInvalidCredential
	}
	id, secret, ok := strings.Cut(token[len(keyPrefix):], ".")
	if !ok || len(id) != 36 || len(secret) != 43 || uuid.Validate(id) != nil {
		return identity{}, ErrInvalidCredential
	}
	key, err := models.FindMCPKey(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return identity{}, ErrInvalidCredential
	}
	if err != nil {
		return identity{}, err
	}
	if key.RevokedAt != nil || (key.ExpiresAt != nil && !key.ExpiresAt.After(time.Now())) || subtle.ConstantTimeCompare([]byte(key.Digest), []byte(digest(token))) != 1 {
		return identity{}, ErrInvalidCredential
	}
	user, err := checkOwner(ctx, key.UserID, key.CredentialSign)
	return identity{user: user, id: key.ID, permissions: key.Permissions}, err
}

func checkOwner(ctx context.Context, id int, credentialSign string) (models.User, error) {
	user, err := models.FindMCPUser(ctx, id)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return models.User{}, ErrInvalidCredential
	}
	if err != nil {
		return models.User{}, err
	}
	if !IsAdmin(user) || models.GenerateCredentialSign(user.Username, user.Password) != credentialSign {
		return models.User{}, ErrInvalidCredential
	}
	return user, nil
}

func digest(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}
