package models

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"sublink/database"
	"sublink/internal/testutil"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"gorm.io/gorm"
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

func TestResolveOrCreatePasskeyUserHandleStableForEmptyAccount(t *testing.T) {
	user := setupPasskeyModelTestDB(t)

	const workers = 8
	start := make(chan struct{})
	results := make([]string, workers)
	errs := make([]error, workers)

	var wg sync.WaitGroup
	for i := range workers {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			h, raw, err := ResolveOrCreatePasskeyUserHandle(user.ID)
			if err != nil {
				errs[idx] = err
				return
			}
			if len(raw) != passkeyUserHandleByteLength {
				errs[idx] = fmt.Errorf("unexpected handle length %d", len(raw))
				return
			}
			results[idx] = h
		}(i)
	}
	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d failed: %v", i, err)
		}
	}
	want := results[0]
	if want == "" {
		t.Fatal("expected non-empty user handle")
	}
	for i, got := range results {
		if got != want {
			t.Fatalf("worker %d got handle %q, want %q", i, got, want)
		}
	}

	// Clearing caches and resolving again still returns the persisted user handle
	if err := InitUserCache(); err != nil {
		t.Fatalf("reload user cache: %v", err)
	}
	afterReload, _, err := ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil || afterReload != want {
		t.Fatalf("expected persisted handle %q after cache reload, got %q err=%v", want, afterReload, err)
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

	if err := user.UpdateProfile("renamed-admin", user.Nickname); err != nil {
		t.Fatalf("sync username failed: %v", err)
	}
	if !PasskeyExistsForUser("renamed-admin", pk.ID) {
		t.Fatal("expected passkey cache to reflect updated username")
	}
	lateCredential := &webauthn.Credential{ID: []byte("late-registration")}
	if _, err := CreateUserPasskey(user, handleStr, "Pending registration", lateCredential); !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("register Passkey using the old username: got %v, want record not found", err)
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

func TestUserRenameRollsBackWhenPasskeyUpdateFails(t *testing.T) {
	user := setupPasskeyModelTestDB(t)
	handle, _, err := ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil {
		t.Fatalf("resolve user handle: %v", err)
	}
	passkey, err := CreateUserPasskey(user, handle, "Test key", &webauthn.Credential{ID: []byte("rename-rollback")})
	if err != nil {
		t.Fatalf("create Passkey: %v", err)
	}
	if err := database.DB.Exec(`CREATE TRIGGER reject_passkey_username_update
		BEFORE UPDATE OF username ON user_passkeys
		BEGIN SELECT RAISE(ABORT, 'passkey username update blocked'); END`).Error; err != nil {
		t.Fatalf("create failure trigger: %v", err)
	}
	if err := user.UpdateProfile("new-name", "New nickname"); err == nil {
		t.Fatal("expected user rename to fail with the Passkey update")
	}

	var stored User
	if err := database.DB.First(&stored, user.ID).Error; err != nil {
		t.Fatalf("load persisted user: %v", err)
	}
	if stored.Username != user.Username || stored.Nickname != user.Nickname {
		t.Fatal("failed rename modified the persisted user")
	}
	cached, err := FindUserByID(user.ID)
	if err != nil || cached.Username != user.Username || cached.Nickname != user.Nickname {
		t.Fatalf("failed rename changed the cached user: %v", err)
	}
	if !PasskeyExistsForUser(user.Username, passkey.ID) || PasskeyExistsForUser("new-name", passkey.ID) {
		t.Fatal("failed rename changed Passkey ownership in the cache")
	}
}

func TestDeletePasskeyNotResurrectedByConcurrentRenameOrUsageUpdate(t *testing.T) {
	user := setupPasskeyModelTestDB(t)

	handleStr, _, err := ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil {
		t.Fatalf("resolve handle: %v", err)
	}

	for round := range 40 {
		rawCredID := []byte(fmt.Sprintf("cred-race-round-%d", round))
		cred := &webauthn.Credential{
			ID:        rawCredID,
			PublicKey: []byte("fake-public-key"),
		}
		pk, err := CreateUserPasskey(user, handleStr, fmt.Sprintf("Key-%d", round), cred)
		if err != nil {
			t.Fatalf("round %d create passkey: %v", round, err)
		}

		start := make(chan struct{})
		var (
			wg        sync.WaitGroup
			deleteErr error
		)

		wg.Add(4)
		go func() {
			defer wg.Done()
			<-start
			deleteErr = DeleteUserPasskey(user.ID, pk.ID)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, _ = RenameUserPasskey(user.ID, pk.ID, fmt.Sprintf("Renamed-%d", round))
		}()
		go func() {
			defer wg.Done()
			<-start
			updated := *cred
			updated.Authenticator.SignCount = uint32(round + 1)
			_ = UpdatePasskeyUsage(pk.ID, &updated, time.Now())
		}()
		go func() {
			defer wg.Done()
			<-start
			_ = PasskeyExistsForUser(user.Username, pk.ID)
		}()

		close(start)
		wg.Wait()

		if deleteErr != nil {
			t.Fatalf("round %d delete failed: %v", round, deleteErr)
		}
		if PasskeyExistsForUser(user.Username, pk.ID) {
			t.Fatalf("round %d deleted passkey %d resurrected in auth check", round, pk.ID)
		}
		if _, exists := passkeyCache.Get(pk.ID); exists {
			t.Fatalf("round %d deleted passkey %d resurrected in cache", round, pk.ID)
		}

		// Subsequent rename/usage updates after delete must fail and leave cache clean
		if _, err := RenameUserPasskey(user.ID, pk.ID, "AfterDelete"); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("round %d expected ErrRecordNotFound renaming deleted passkey, got %v", round, err)
		}
		if err := UpdatePasskeyUsage(pk.ID, cred, time.Now()); !errors.Is(err, gorm.ErrRecordNotFound) {
			t.Fatalf("round %d expected ErrRecordNotFound updating deleted passkey, got %v", round, err)
		}
		if PasskeyExistsForUser(user.Username, pk.ID) {
			t.Fatalf("round %d deleted passkey %d became valid after post-delete updates", round, pk.ID)
		}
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
