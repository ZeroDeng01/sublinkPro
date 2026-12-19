package models

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const MCPOAuthEpochSetting = "mcp_oauth_epoch"

type MCPOAuthClient struct {
	ID          string            `gorm:"primaryKey;size:36" json:"id"`
	Name        string            `gorm:"size:120;not null" json:"name"`
	SecretHash  []byte            `json:"-"`
	RedirectURI string            `gorm:"type:text;not null" json:"redirectUri"`
	Permissions map[string]string `gorm:"serializer:json;type:text;not null" json:"permissions"`
	CreatedAt   time.Time         `json:"createdAt"`
	RevokedAt   *time.Time        `json:"revokedAt,omitempty"`
}

type MCPConsent struct {
	ID            string              `gorm:"primaryKey;size:36"`
	ClientID      string              `gorm:"size:36;not null"`
	Epoch         string              `gorm:"size:36;not null"`
	Params        map[string][]string `gorm:"serializer:json;type:text;not null"`
	UserID        int
	SessionDigest string    `gorm:"size:64;not null"`
	ExpiresAt     time.Time `gorm:"index;not null"`
	ConsumedAt    *time.Time
}

type MCPOAuthGrant struct {
	ID             string            `gorm:"primaryKey;size:36" json:"id"`
	ClientID       string            `gorm:"size:36;not null;index" json:"clientId"`
	UserID         int               `gorm:"not null;index" json:"-"`
	CredentialSign string            `gorm:"size:16;not null" json:"-"`
	Epoch          string            `gorm:"size:36;not null" json:"-"`
	Resource       string            `gorm:"type:text;not null" json:"-"`
	Permissions    map[string]string `gorm:"serializer:json;type:text;not null" json:"permissions"`
	CreatedAt      time.Time         `json:"createdAt"`
	ExpiresAt      time.Time         `gorm:"index;not null" json:"expiresAt"`
	RevokedAt      *time.Time        `json:"revokedAt,omitempty"`
}

type MCPOAuthToken struct {
	ID         string `gorm:"primaryKey;size:80"`
	Kind       string `gorm:"size:20;not null"`
	GrantID    string `gorm:"size:36;not null;index"`
	ClientID   string `gorm:"size:36;not null"`
	Request    []byte
	ExpiresAt  time.Time `gorm:"index;not null"`
	ConsumedAt *time.Time
}

type MCPOAuthStore struct {
	db *gorm.DB
}

func OpenMCPOAuth(ctx context.Context) MCPOAuthStore {
	return MCPOAuthStore{db: mcpDB(ctx)}
}

func (s MCPOAuthStore) Transaction(fn func(MCPOAuthStore) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error { return fn(MCPOAuthStore{db: tx}) })
}

// LockClient serializes code exchanges, refreshes and revocations across processes.
// An UPDATE obtains a write lock even in SQLite, which has no SELECT FOR UPDATE.
func (s MCPOAuthStore) LockClient(id string) error {
	return s.db.Model(&MCPOAuthClient{}).Where("id = ?", id).UpdateColumn("id", gorm.Expr("id")).Error
}

func (s MCPOAuthStore) Client(id string) (MCPOAuthClient, error) {
	var client MCPOAuthClient
	err := s.db.Take(&client, "id = ?", id).Error
	return client, err
}

func (s MCPOAuthStore) Clients() ([]MCPOAuthClient, error) {
	clients := make([]MCPOAuthClient, 0)
	err := s.db.Order("created_at DESC, id").Find(&clients).Error
	return clients, err
}

func (s MCPOAuthStore) CreateClient(client *MCPOAuthClient) error {
	return s.db.Create(client).Error
}

func (s MCPOAuthStore) RevokeClient(id string, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&MCPOAuthClient{}).Where("id = ? AND revoked_at IS NULL", id).Update("revoked_at", now).Error; err != nil {
			return err
		}
		return tx.Model(&MCPOAuthGrant{}).Where("client_id = ? AND revoked_at IS NULL", id).Update("revoked_at", now).Error
	})
}

func (s MCPOAuthStore) DeleteRevokedClient(id string) error {
	return s.Transaction(func(tx MCPOAuthStore) error {
		if err := tx.LockClient(id); err != nil {
			return err
		}
		client, err := tx.Client(id)
		if err != nil {
			return err
		}
		if client.RevokedAt == nil {
			return ErrMCPRecordActive
		}
		for _, related := range []any{&MCPOAuthToken{}, &MCPConsent{}, &MCPOAuthGrant{}} {
			if err := tx.db.Where("client_id = ?", id).Delete(related).Error; err != nil {
				return err
			}
		}
		return tx.db.Delete(&client).Error
	})
}

func (s MCPOAuthStore) CreateConsent(consent *MCPConsent) error {
	return s.Transaction(func(tx MCPOAuthStore) error {
		if err := tx.LockClient(consent.ClientID); err != nil {
			return err
		}
		client, err := tx.Client(consent.ClientID)
		if err != nil {
			return err
		}
		if client.RevokedAt != nil {
			return gorm.ErrRecordNotFound
		}
		return tx.db.Create(consent).Error
	})
}

func (s MCPOAuthStore) Consent(id string) (MCPConsent, error) {
	var consent MCPConsent
	err := s.db.Take(&consent, "id = ?", id).Error
	return consent, err
}

func (s MCPOAuthStore) BindConsent(id string, userID int, session string, now time.Time) error {
	result := s.db.Model(&MCPConsent{}).
		Where("id = ? AND consumed_at IS NULL AND expires_at > ? AND session_digest = ''", id, now).
		Updates(map[string]any{"user_id": userID, "session_digest": session})
	return result.Error
}

func (s MCPOAuthStore) ConsumeConsent(id string, userID int, session string, now time.Time) error {
	result := s.db.Model(&MCPConsent{}).
		Where("id = ? AND user_id = ? AND session_digest = ? AND consumed_at IS NULL AND expires_at > ?", id, userID, session, now).
		Update("consumed_at", now)
	return consumedRow(result)
}

func consumedRow(result *gorm.DB) error {
	if result.Error == nil && result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return result.Error
}

func (s MCPOAuthStore) CreateGrant(grant *MCPOAuthGrant) error {
	return s.db.Create(grant).Error
}

func (s MCPOAuthStore) Grant(id string) (MCPOAuthGrant, error) {
	var grant MCPOAuthGrant
	err := s.db.Take(&grant, "id = ?", id).Error
	return grant, err
}

func (s MCPOAuthStore) Grants(userID int) ([]MCPOAuthGrant, error) {
	grants := make([]MCPOAuthGrant, 0)
	err := s.db.Where("user_id = ?", userID).Order("created_at DESC, id").Find(&grants).Error
	return grants, err
}

func (s MCPOAuthStore) RevokeGrant(id string, userID int, now time.Time) error {
	query := s.db.Model(&MCPOAuthGrant{}).Where("id = ? AND revoked_at IS NULL", id)
	if userID > 0 {
		query = query.Where("user_id = ?", userID)
	}
	return query.Update("revoked_at", now).Error
}

func (grant MCPOAuthGrant) Active(now time.Time, epoch, credentialSign string) bool {
	return grant.RevokedAt == nil && grant.ExpiresAt.After(now) && grant.Epoch == epoch && grant.CredentialSign == credentialSign
}

func (s MCPOAuthStore) DeleteInactiveGrant(id string, userID int, now time.Time, epoch, credentialSign string) error {
	return s.Transaction(func(tx MCPOAuthStore) error {
		var grant MCPOAuthGrant
		if err := tx.db.Take(&grant, "id = ? AND user_id = ?", id, userID).Error; err != nil {
			return err
		}
		if grant.Active(now, epoch, credentialSign) {
			return ErrMCPRecordActive
		}
		// A token exchange takes the same lock before reading the grant.
		if err := tx.LockClient(grant.ClientID); err != nil {
			return err
		}
		if err := tx.db.Where("grant_id = ?", id).Delete(&MCPOAuthToken{}).Error; err != nil {
			return err
		}
		return tx.db.Delete(&grant).Error
	})
}

func (s MCPOAuthStore) User(id int) (User, error) {
	var user User
	err := s.db.Select("id", "username", "password", "role", "nickname").Take(&user, id).Error
	return user, err
}

func (s MCPOAuthStore) CreateToken(token *MCPOAuthToken) error {
	return s.db.Create(token).Error
}

func (s MCPOAuthStore) Token(id string) (MCPOAuthToken, error) {
	var token MCPOAuthToken
	err := s.db.Take(&token, "id = ?", id).Error
	return token, err
}

func (s MCPOAuthStore) ConsumeToken(id string, now time.Time) error {
	result := s.db.Model(&MCPOAuthToken{}).
		Where("id = ? AND consumed_at IS NULL AND expires_at > ?", id, now).
		Update("consumed_at", now)
	return consumedRow(result)
}

func (s MCPOAuthStore) DeleteAccessTokens(grantID string) error {
	return s.db.Where("grant_id = ? AND kind = ?", grantID, "access_token").Delete(&MCPOAuthToken{}).Error
}

func (s MCPOAuthStore) Cleanup(now time.Time) error {
	return s.Transaction(func(tx MCPOAuthStore) error {
		for _, record := range []any{&MCPConsent{}, &MCPOAuthToken{}, &MCPOAuthGrant{}} {
			if err := tx.db.Where("expires_at <= ?", now).Delete(record).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

// PurgeMCPGrants invalidates credentials and pending authorizations inside a
// database replacement transaction. Client registrations belong to the target.
func PurgeMCPGrants(tx *gorm.DB) error {
	for _, model := range []any{&MCPOAuthToken{}, &MCPConsent{}, &MCPOAuthGrant{}, &MCPKey{}} {
		if tx.Migrator().HasTable(model) {
			if err := tx.Clauses(clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "1 = 1"}}}).Delete(model).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
