package models

import (
	"context"
	"time"

	"sublink/database"

	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	MCPEnabledSetting = "mcp_enabled"
	MCPOriginSetting  = "mcp_public_origin"
)

// MCPKey stores the public grant and the digest of a randomly generated secret.
type MCPKey struct {
	ID             string            `gorm:"primaryKey;size:36" json:"id"`
	UserID         int               `gorm:"not null;index" json:"-"`
	CredentialSign string            `gorm:"size:16;not null" json:"-"`
	Digest         string            `gorm:"size:64;not null" json:"-"`
	Name           string            `gorm:"size:120;not null" json:"name"`
	Permissions    map[string]string `gorm:"serializer:json;type:text;not null" json:"permissions"`
	CreatedAt      time.Time         `json:"createdAt"`
	ExpiresAt      *time.Time        `json:"expiresAt"`
	RevokedAt      *time.Time        `json:"revokedAt,omitempty"`
}

func mcpDB(ctx context.Context) *gorm.DB {
	db := database.DB.WithContext(ctx)
	return db.Session(&gorm.Session{Logger: db.Logger.LogMode(logger.Silent)})
}

func (key *MCPKey) Create(ctx context.Context) error {
	return mcpDB(ctx).Create(key).Error
}

func FindMCPKey(ctx context.Context, id string) (MCPKey, error) {
	var key MCPKey
	err := mcpDB(ctx).Take(&key, "id = ?", id).Error
	return key, err
}

func ListMCPKeys(ctx context.Context, userID int) ([]MCPKey, error) {
	keys := make([]MCPKey, 0)
	err := mcpDB(ctx).Where("user_id = ?", userID).Order("created_at DESC, id").Find(&keys).Error
	return keys, err
}

func RevokeMCPKey(ctx context.Context, userID int, id string, now time.Time) error {
	return mcpDB(ctx).Model(&MCPKey{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).
		Update("revoked_at", now).Error
}

// FindMCPUser deliberately reads the current database role and credential state.
func FindMCPUser(ctx context.Context, id int) (User, error) {
	var user User
	err := mcpDB(ctx).Select("id", "username", "password", "role", "nickname").Take(&user, id).Error
	return user, err
}
