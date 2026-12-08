package models

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sublink/cache"
	"sublink/database"
	"sublink/utils"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"gorm.io/gorm"
)

const (
	PasskeyChallengeTTL         = 5 * time.Minute
	PasskeyMaxNameLength        = 128
	PasskeyMaxPerUser           = 20
	passkeyUserHandleByteLength = 32
)

// UserPasskey 存储用户绑定的 WebAuthn Passkey 凭证
type UserPasskey struct {
	ID             int        `gorm:"primaryKey" json:"id"`
	UserID         int        `gorm:"index;not null" json:"userId"`
	Username       string     `gorm:"index;size:255;not null" json:"username"`
	UserHandle     string     `gorm:"index;size:128;not null" json:"-"`
	Name           string     `gorm:"size:128;not null" json:"name"`
	CredentialID   string     `gorm:"uniqueIndex;size:512;not null" json:"credentialId"`
	CredentialJSON string     `gorm:"type:text;not null" json:"-"`
	Transports     string     `gorm:"size:255" json:"transports"`
	BackupEligible bool       `json:"backupEligible"`
	BackupState    bool       `json:"backupState"`
	SignCount      uint32     `json:"signCount"`
	LastUsedAt     *time.Time `json:"lastUsedAt"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// PasskeyChallenge 持久化一次性 WebAuthn 注册/登录挑战
type PasskeyChallenge struct {
	ID              int    `gorm:"primaryKey"`
	ChallengeID     string `gorm:"uniqueIndex;size:64;not null"`
	Username        string `gorm:"index;size:255"`
	Purpose         string `gorm:"size:32;not null"` // register | login
	SessionDataJSON string `gorm:"type:text;not null"`
	ExpiresAt       int64  `gorm:"index;not null"`
	ConsumedAt      int64  `gorm:"default:0"`
	CreatedAt       time.Time
}

// PasskeyWebAuthnUser 适配 go-webauthn 的 webauthn.User 接口
type PasskeyWebAuthnUser struct {
	User        *User
	Handle      []byte
	Credentials []webauthn.Credential
}

func (u *PasskeyWebAuthnUser) WebAuthnID() []byte {
	return u.Handle
}

func (u *PasskeyWebAuthnUser) WebAuthnName() string {
	return u.User.Username
}

func (u *PasskeyWebAuthnUser) WebAuthnDisplayName() string {
	if name := strings.TrimSpace(u.User.Nickname); name != "" {
		return name
	}
	return u.User.Username
}

func (u *PasskeyWebAuthnUser) WebAuthnCredentials() []webauthn.Credential {
	return u.Credentials
}

var (
	passkeyCache    *cache.MapCache[int, UserPasskey]
	passkeyMu       sync.RWMutex
	passkeyHandleMu sync.Mutex
)

func init() {
	passkeyCache = cache.NewMapCache(func(p UserPasskey) int { return p.ID })
	passkeyCache.AddIndex("user_id", func(p UserPasskey) string { return strconv.Itoa(p.UserID) })
	passkeyCache.AddIndex("username", func(p UserPasskey) string { return p.Username })
	passkeyCache.AddIndex("credential_id", func(p UserPasskey) string { return p.CredentialID })
	passkeyCache.AddIndex("user_handle", func(p UserPasskey) string { return p.UserHandle })
}

// InitPasskeyCache 初始化 Passkey 缓存
func InitPasskeyCache() error {
	if database.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}
	passkeyMu.Lock()
	defer passkeyMu.Unlock()

	var passkeys []UserPasskey
	if err := database.DB.Find(&passkeys).Error; err != nil {
		return err
	}
	passkeyCache.LoadAll(passkeys)
	utils.Info("Passkey 缓存初始化完成，共加载 %d 个通行密钥", passkeyCache.Count())
	cache.Manager.Register("user_passkey", passkeyCache)
	return nil
}

// EncodeCredentialID 将原始凭证 ID 编码为 base64url 字符串
func EncodeCredentialID(raw []byte) string {
	return base64.RawURLEncoding.EncodeToString(raw)
}

// HasAnyPasskeys 检查系统中是否至少存在一个已注册的 Passkey
func HasAnyPasskeys() bool {
	passkeyMu.RLock()
	if passkeyCache.Count() > 0 {
		passkeyMu.RUnlock()
		return true
	}
	passkeyMu.RUnlock()
	if database.DB == nil {
		return false
	}
	var count int64
	if err := database.DB.Model(&UserPasskey{}).Count(&count).Error; err != nil {
		return false
	}
	return count > 0
}

// ListUserPasskeys 获取指定用户的全部 Passkey
func ListUserPasskeys(userID int) ([]UserPasskey, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}
	var passkeys []UserPasskey
	if err := database.DB.Where("user_id = ?", userID).Order("id ASC").Find(&passkeys).Error; err != nil {
		return nil, err
	}
	return passkeys, nil
}

// CountUserPasskeys 统计指定用户的 Passkey 数量
func CountUserPasskeys(userID int) int {
	passkeyMu.RLock()
	cached := passkeyCache.GetByIndex("user_id", strconv.Itoa(userID))
	passkeyMu.RUnlock()
	if len(cached) > 0 {
		return len(cached)
	}
	if database.DB == nil {
		return 0
	}
	var count int64
	if err := database.DB.Model(&UserPasskey{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return 0
	}
	return int(count)
}

// PasskeyExistsForUser 校验指定 Passkey 是否仍归属于该用户（用于 JWT 即时吊销）
func PasskeyExistsForUser(username string, passkeyID int) bool {
	if passkeyID <= 0 {
		return false
	}
	passkeyMu.RLock()
	if pk, ok := passkeyCache.Get(passkeyID); ok {
		passkeyMu.RUnlock()
		return pk.Username == username
	}
	passkeyMu.RUnlock()

	if database.DB == nil {
		return false
	}

	passkeyMu.Lock()
	defer passkeyMu.Unlock()
	if pk, ok := passkeyCache.Get(passkeyID); ok {
		return pk.Username == username
	}
	var pk UserPasskey
	if err := database.DB.Where("id = ? AND username = ?", passkeyID, username).First(&pk).Error; err != nil {
		return false
	}
	passkeyCache.Set(pk.ID, pk)
	return true
}

// FindUserPasskeyByCredentialID 根据原始凭证 ID 查找 Passkey
func FindUserPasskeyByCredentialID(rawID []byte) (*UserPasskey, error) {
	encoded := EncodeCredentialID(rawID)
	passkeyMu.RLock()
	if items := passkeyCache.GetByIndex("credential_id", encoded); len(items) > 0 {
		pk := items[0]
		passkeyMu.RUnlock()
		return &pk, nil
	}
	passkeyMu.RUnlock()

	if database.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	passkeyMu.Lock()
	defer passkeyMu.Unlock()
	if items := passkeyCache.GetByIndex("credential_id", encoded); len(items) > 0 {
		pk := items[0]
		return &pk, nil
	}
	var pk UserPasskey
	if err := database.DB.Where("credential_id = ?", encoded).First(&pk).Error; err != nil {
		return nil, err
	}
	passkeyCache.Set(pk.ID, pk)
	return &pk, nil
}

// FindUserByID 按 ID 查找用户
func FindUserByID(userID int) (*User, error) {
	if u, ok := userCache.Get(userID); ok {
		return &u, nil
	}
	if database.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}
	var u User
	if err := database.DB.Where("id = ?", userID).First(&u).Error; err != nil {
		return nil, err
	}
	userCache.Set(u.ID, u)
	return &u, nil
}

// ResolveOrCreatePasskeyUserHandle 获取或持久化用户稳定的不透明 WebAuthn UserHandle
func ResolveOrCreatePasskeyUserHandle(userID int) (string, []byte, error) {
	if u, ok := userCache.Get(userID); ok {
		if handleStr := strings.TrimSpace(u.PasskeyUserHandle); handleStr != "" {
			if raw, decodeErr := base64.RawURLEncoding.DecodeString(handleStr); decodeErr == nil && len(raw) > 0 {
				return handleStr, raw, nil
			}
		}
	}
	if database.DB == nil {
		return "", nil, fmt.Errorf("数据库未初始化")
	}

	passkeyHandleMu.Lock()
	defer passkeyHandleMu.Unlock()

	var user User
	if err := database.DB.Where("id = ?", userID).First(&user).Error; err != nil {
		return "", nil, err
	}
	if handleStr := strings.TrimSpace(user.PasskeyUserHandle); handleStr != "" {
		if raw, decodeErr := base64.RawURLEncoding.DecodeString(handleStr); decodeErr == nil && len(raw) > 0 {
			userCache.Set(user.ID, user)
			return handleStr, raw, nil
		}
	}

	// 兼容旧数据：若已有 Passkey 记录携带了 UserHandle，优先回填复用
	var candidate string
	if passkeys, err := ListUserPasskeys(userID); err == nil {
		for _, pk := range passkeys {
			if existing := strings.TrimSpace(pk.UserHandle); existing != "" {
				if raw, decodeErr := base64.RawURLEncoding.DecodeString(existing); decodeErr == nil && len(raw) > 0 {
					candidate = existing
					break
				}
			}
		}
	}
	if candidate == "" {
		raw, err := generateRandomBytes(passkeyUserHandleByteLength)
		if err != nil {
			return "", nil, err
		}
		candidate = base64.RawURLEncoding.EncodeToString(raw)
	}

	if err := database.DB.Model(&User{}).
		Where("id = ? AND (passkey_user_handle = '' OR passkey_user_handle IS NULL)", userID).
		Update("passkey_user_handle", candidate).Error; err != nil {
		return "", nil, err
	}

	var refreshed User
	if err := database.DB.Where("id = ?", userID).First(&refreshed).Error; err != nil {
		return "", nil, err
	}
	handleStr := strings.TrimSpace(refreshed.PasskeyUserHandle)
	raw, err := base64.RawURLEncoding.DecodeString(handleStr)
	if err != nil || len(raw) == 0 {
		return "", nil, fmt.Errorf("生成用户 Passkey 标识失败")
	}
	userCache.Set(refreshed.ID, refreshed)
	return handleStr, raw, nil
}

// BuildPasskeyWebAuthnUser 构造用户的 WebAuthn 适配器对象
func BuildPasskeyWebAuthnUser(user *User) (*PasskeyWebAuthnUser, string, error) {
	handleStr, handleBytes, err := ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil {
		return nil, "", err
	}
	passkeys, err := ListUserPasskeys(user.ID)
	if err != nil {
		return nil, "", err
	}
	creds := make([]webauthn.Credential, 0, len(passkeys))
	for _, pk := range passkeys {
		var cred webauthn.Credential
		if err := json.Unmarshal([]byte(pk.CredentialJSON), &cred); err != nil {
			continue
		}
		creds = append(creds, cred)
	}
	return &PasskeyWebAuthnUser{
		User:        user,
		Handle:      handleBytes,
		Credentials: creds,
	}, handleStr, nil
}

// FindUserByPasskeyHandle 通过 WebAuthn userHandle 反查用户
func FindUserByPasskeyHandle(rawHandle []byte) (*User, error) {
	handleStr := base64.RawURLEncoding.EncodeToString(rawHandle)
	passkeyMu.RLock()
	if items := passkeyCache.GetByIndex("user_handle", handleStr); len(items) > 0 {
		userID := items[0].UserID
		passkeyMu.RUnlock()
		return FindUserByID(userID)
	}
	passkeyMu.RUnlock()

	if database.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}

	passkeyMu.Lock()
	if items := passkeyCache.GetByIndex("user_handle", handleStr); len(items) > 0 {
		userID := items[0].UserID
		passkeyMu.Unlock()
		return FindUserByID(userID)
	}
	var pk UserPasskey
	if err := database.DB.Where("user_handle = ?", handleStr).First(&pk).Error; err != nil {
		passkeyMu.Unlock()
		return nil, err
	}
	passkeyCache.Set(pk.ID, pk)
	userID := pk.UserID
	passkeyMu.Unlock()
	return FindUserByID(userID)
}

// CreateUserPasskey 保存新注册的 Passkey (Write-Through)
func CreateUserPasskey(user *User, userHandle, name string, cred *webauthn.Credential) (*UserPasskey, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}
	if cred == nil || len(cred.ID) == 0 {
		return nil, fmt.Errorf("无效的 Passkey 凭证")
	}
	credBytes, err := json.Marshal(cred)
	if err != nil {
		return nil, err
	}
	transports := make([]string, 0, len(cred.Transport))
	for _, t := range cred.Transport {
		if s := strings.TrimSpace(string(t)); s != "" {
			transports = append(transports, s)
		}
	}
	pk := &UserPasskey{
		UserID:         user.ID,
		Username:       user.Username,
		UserHandle:     userHandle,
		Name:           strings.TrimSpace(name),
		CredentialID:   EncodeCredentialID(cred.ID),
		CredentialJSON: string(credBytes),
		Transports:     strings.Join(transports, ","),
		BackupEligible: cred.Flags.BackupEligible,
		BackupState:    cred.Flags.BackupState,
		SignCount:      cred.Authenticator.SignCount,
	}

	passkeyMu.Lock()
	defer passkeyMu.Unlock()

	// Reject a registration that is still using the username from before a rename.
	var current User
	if err := database.DB.Select("username").First(&current, user.ID).Error; err != nil {
		return nil, err
	}
	if current.Username != user.Username {
		return nil, gorm.ErrRecordNotFound
	}

	if err := database.DB.Create(pk).Error; err != nil {
		return nil, err
	}
	passkeyCache.Set(pk.ID, *pk)
	return pk, nil
}

// RenameUserPasskey 重命名用户自己的 Passkey (Write-Through，与删除互斥避免并发回写复活)
func RenameUserPasskey(userID, passkeyID int, name string) (*UserPasskey, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > PasskeyMaxNameLength {
		return nil, fmt.Errorf("通行密钥名称长度须在 1 到 %d 个字符之间", PasskeyMaxNameLength)
	}

	passkeyMu.Lock()
	defer passkeyMu.Unlock()

	var pk UserPasskey
	if err := database.DB.Where("id = ? AND user_id = ?", passkeyID, userID).First(&pk).Error; err != nil {
		passkeyCache.Delete(passkeyID)
		return nil, err
	}
	if err := database.DB.Model(&UserPasskey{}).Where("id = ? AND user_id = ?", passkeyID, userID).Update("name", name).Error; err != nil {
		return nil, err
	}
	var refreshed UserPasskey
	if err := database.DB.Where("id = ? AND user_id = ?", passkeyID, userID).First(&refreshed).Error; err != nil {
		passkeyCache.Delete(passkeyID)
		return nil, err
	}
	passkeyCache.Set(refreshed.ID, refreshed)
	return &refreshed, nil
}

// DeleteUserPasskey 删除用户自己的 Passkey (Write-Through，立即吊销对应 JWT)
func DeleteUserPasskey(userID, passkeyID int) error {
	if database.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}

	passkeyMu.Lock()
	defer passkeyMu.Unlock()

	res := database.DB.Where("id = ? AND user_id = ?", passkeyID, userID).Delete(&UserPasskey{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	passkeyCache.Delete(passkeyID)
	return nil
}

// UpdatePasskeyUsage 更新 Passkey 最近使用时间与计数器状态 (Write-Through，与删除互斥避免并发回写复活)
func UpdatePasskeyUsage(passkeyID int, cred *webauthn.Credential, usedAt time.Time) error {
	if database.DB == nil || cred == nil {
		return nil
	}
	credBytes, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	updates := map[string]any{
		"credential_json": string(credBytes),
		"sign_count":      cred.Authenticator.SignCount,
		"backup_eligible": cred.Flags.BackupEligible,
		"backup_state":    cred.Flags.BackupState,
		"last_used_at":    usedAt,
	}

	passkeyMu.Lock()
	defer passkeyMu.Unlock()

	var existing UserPasskey
	if err := database.DB.Where("id = ?", passkeyID).First(&existing).Error; err != nil {
		passkeyCache.Delete(passkeyID)
		return err
	}
	if err := database.DB.Model(&UserPasskey{}).Where("id = ?", passkeyID).Updates(updates).Error; err != nil {
		return err
	}
	var updated UserPasskey
	if err := database.DB.Where("id = ?", passkeyID).First(&updated).Error; err != nil {
		passkeyCache.Delete(passkeyID)
		return err
	}
	passkeyCache.Set(updated.ID, updated)
	return nil
}

// updatePasskeyUsername updates Passkeys within the account rename transaction.
func updatePasskeyUsername(tx *gorm.DB, userID int, newUsername string) ([]UserPasskey, error) {
	if err := tx.Model(&UserPasskey{}).Where("user_id = ?", userID).Update("username", newUsername).Error; err != nil {
		return nil, err
	}
	var passkeys []UserPasskey
	if err := tx.Where("user_id = ?", userID).Find(&passkeys).Error; err != nil {
		return nil, err
	}
	return passkeys, nil
}

// CreatePasskeyChallenge 持久化一次性 WebAuthn 挑战并顺带清理过期记录
func CreatePasskeyChallenge(challenge *PasskeyChallenge) error {
	if database.DB == nil {
		return fmt.Errorf("数据库未初始化")
	}
	_ = database.DB.Where("expires_at < ? OR consumed_at > 0", time.Now().Add(-10*time.Minute).Unix()).Delete(&PasskeyChallenge{}).Error
	return database.DB.Create(challenge).Error
}

// ConsumePasskeyChallenge 原子消费指定用途且未过期的 WebAuthn 挑战
func ConsumePasskeyChallenge(challengeID, purpose string, now time.Time) (*PasskeyChallenge, error) {
	if database.DB == nil {
		return nil, fmt.Errorf("数据库未初始化")
	}
	var challenge PasskeyChallenge
	if err := database.DB.Where("challenge_id = ? AND purpose = ?", challengeID, purpose).First(&challenge).Error; err != nil {
		return nil, err
	}
	nowUnix := now.Unix()
	if challenge.ConsumedAt > 0 || challenge.ExpiresAt < nowUnix {
		return nil, fmt.Errorf("验证会话已过期，请重试")
	}
	res := database.DB.Model(&PasskeyChallenge{}).
		Where("id = ? AND consumed_at = 0 AND expires_at >= ?", challenge.ID, nowUnix).
		UpdateColumn("consumed_at", nowUnix)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected != 1 {
		return nil, fmt.Errorf("验证会话已失效，请重试")
	}
	challenge.ConsumedAt = nowUnix
	return &challenge, nil
}

// SplitPasskeyTransports 解析 Passkey 传输方式列表
func SplitPasskeyTransports(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// BuildExcludedCredentials 构造已注册凭证排除列表，避免同一认证器重复注册
func BuildExcludedCredentials(creds []webauthn.Credential) []protocol.CredentialDescriptor {
	descriptors := make([]protocol.CredentialDescriptor, 0, len(creds))
	for _, cred := range creds {
		descriptors = append(descriptors, cred.Descriptor())
	}
	return descriptors
}
