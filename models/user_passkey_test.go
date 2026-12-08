package models

import (
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

func setupPasskeyModelTestDB(t *testing.T) *User {
	t.Helper()

	oldDB := database.DB
	oldDialect := database.Dialect
	oldInitialized := database.IsInitialized

	db := testutil.OpenMemoryDB(t, "user_passkey_model_test")
	if err := db.AutoMigrate(&User{}, &SystemSetting{}, &UserPasskey{}, &PasskeyChallenge{}); err != nil {
		t.Fatalf("auto migrate passkey tables: %v", err)
	}
	database.DB = db
	database.Dialect = database.DialectSQLite
	database.IsInitialized = false

	if err := InitSettingCache(); err != nil {
		t.Fatalf("init setting cache: %v", err)
	}
	if err := InitUserCache(); err != nil {
		t.Fatalf("init user cache: %v", err)
	}
	if err := InitPasskeyCache(); err != nil {
		t.Fatalf("init passkey cache: %v", err)
	}

	user := &User{Username: "passkey-admin", Password: "password123", Nickname: "Admin"}
	if err := user.Create(); err != nil {
		t.Fatalf("create user: %v", err)
	}

	t.Cleanup(func() {
		database.DB = oldDB
		database.Dialect = oldDialect
		database.IsInitialized = oldInitialized
		if oldDB != nil {
			_ = InitSettingCache()
			_ = InitUserCache()
			_ = InitPasskeyCache()
		}
	})

	return user
}

func TestPasskeySessionTTLSettingDefaultsAndValidation(t *testing.T) {
	setupPasskeyModelTestDB(t)

	if got := GetPasskeySessionTTLDays(); got != 0 {
		t.Fatalf("expected default passkey session TTL 0 (permanent), got %d", got)
	}

	if err := SetPasskeySessionTTLDays(30); err != nil {
		t.Fatalf("set 30 days failed: %v", err)
	}
	if got := GetPasskeySessionTTLDays(); got != 30 {
		t.Fatalf("expected 30 days, got %d", got)
	}

	if err := SetPasskeySessionTTLDays(0); err != nil {
		t.Fatalf("set 0 (permanent) failed: %v", err)
	}
	if got := GetPasskeySessionTTLDays(); got != 0 {
		t.Fatalf("expected 0 (permanent), got %d", got)
	}

	if err := SetPasskeySessionTTLDays(-1); err == nil {
		t.Fatal("expected error for negative TTL days")
	}
	if err := SetPasskeySessionTTLDays(MaxPasskeySessionTTLDays + 1); err == nil {
		t.Fatal("expected error for TTL days exceeding maximum")
	}
}

func TestUserPasskeyCRUDCacheAndRevocation(t *testing.T) {
	user := setupPasskeyModelTestDB(t)

	if HasAnyPasskeys() {
		t.Fatal("expected no passkeys initially")
	}

	handleStr, handleBytes, err := ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil || handleStr == "" || len(handleBytes) != passkeyUserHandleByteLength {
		t.Fatalf("unexpected handle result: %q len=%d err=%v", handleStr, len(handleBytes), err)
	}

	rawCredID := []byte("cred-id-1234567890")
	cred := &webauthn.Credential{
		ID:        rawCredID,
		PublicKey: []byte("fake-public-key"),
		Transport: []protocol.AuthenticatorTransport{protocol.Internal, protocol.Hybrid},
		Flags:     webauthn.CredentialFlags{BackupEligible: true, BackupState: true},
	}

	pk, err := CreateUserPasskey(user, handleStr, "MacBook Touch ID", cred)
	if err != nil {
		t.Fatalf("create passkey: %v", err)
	}

	if !HasAnyPasskeys() {
		t.Fatal("expected HasAnyPasskeys to return true")
	}
	if !PasskeyExistsForUser(user.Username, pk.ID) {
		t.Fatal("expected PasskeyExistsForUser to return true")
	}
	if PasskeyExistsForUser("other-user", pk.ID) {
		t.Fatal("expected PasskeyExistsForUser to reject other user")
	}

	found, err := FindUserPasskeyByCredentialID(rawCredID)
	if err != nil || found.ID != pk.ID {
		t.Fatalf("find by credential ID failed: found=%+v err=%v", found, err)
	}

	foundUser, err := FindUserByPasskeyHandle(handleBytes)
	if err != nil || foundUser.ID != user.ID {
		t.Fatalf("find user by handle failed: user=%+v err=%v", foundUser, err)
	}

	// Same user handle is reused for subsequent passkeys
	handleStr2, _, err := ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil || handleStr2 != handleStr {
		t.Fatalf("expected stable user handle %q, got %q err=%v", handleStr, handleStr2, err)
	}

	renamed, err := RenameUserPasskey(user.ID, pk.ID, "Office Mac")
	if err != nil || renamed.Name != "Office Mac" {
		t.Fatalf("rename passkey failed: %+v err=%v", renamed, err)
	}

	if err := SyncPasskeyUsername(user.ID, "renamed-admin"); err != nil {
		t.Fatalf("sync username failed: %v", err)
	}
	if !PasskeyExistsForUser("renamed-admin", pk.ID) {
		t.Fatal("expected passkey cache to reflect updated username")
	}

	if err := DeleteUserPasskey(user.ID, pk.ID); err != nil {
		t.Fatalf("delete passkey failed: %v", err)
	}
	if PasskeyExistsForUser("renamed-admin", pk.ID) {
		t.Fatal("expected deleted passkey to fail existence check immediately")
	}
	if HasAnyPasskeys() {
		t.Fatal("expected HasAnyPasskeys to return false after deleting last passkey")
	}
}

func TestPasskeyChallengeAtomicSingleUseAndExpiry(t *testing.T) {
	setupPasskeyModelTestDB(t)

	now := time.Now()
	ch := &PasskeyChallenge{
		ChallengeID:     "test-challenge-001",
		Username:        "passkey-admin",
		Purpose:         "register",
		SessionDataJSON: `{"challenge":"abc"}`,
		ExpiresAt:       now.Add(5 * time.Minute).Unix(),
	}
	if err := CreatePasskeyChallenge(ch); err != nil {
		t.Fatalf("create challenge: %v", err)
	}

	if _, err := ConsumePasskeyChallenge("test-challenge-001", "login", now); err == nil {
		t.Fatal("expected wrong purpose to fail")
	}

	got, err := ConsumePasskeyChallenge("test-challenge-001", "register", now)
	if err != nil || got.ChallengeID != ch.ChallengeID {
		t.Fatalf("consume valid challenge failed: %+v err=%v", got, err)
	}

	if _, err := ConsumePasskeyChallenge("test-challenge-001", "register", now); err == nil {
		t.Fatal("expected replay of consumed challenge to fail")
	}

	expired := &PasskeyChallenge{
		ChallengeID:     "test-challenge-expired",
		Username:        "passkey-admin",
		Purpose:         "login",
		SessionDataJSON: `{"challenge":"xyz"}`,
		ExpiresAt:       now.Add(-1 * time.Minute).Unix(),
	}
	if err := CreatePasskeyChallenge(expired); err != nil {
		t.Fatalf("create expired challenge: %v", err)
	}
	if _, err := ConsumePasskeyChallenge("test-challenge-expired", "login", now); err == nil {
		t.Fatal("expected expired challenge to fail")
	}
}
