package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"sublink/config"
	"sublink/database"
	"sublink/internal/testutil"
	"sublink/middlewares"
	"sublink/models"

	"github.com/gin-gonic/gin"
	"github.com/go-webauthn/webauthn/webauthn"
)

func setupAuthPasskeyTestDB(t *testing.T) *models.User {
	t.Helper()

	oldDB := database.DB
	oldDialect := database.Dialect
	oldInitialized := database.IsInitialized
	oldCfg := *config.Get()

	db := testutil.OpenMemoryDB(t, "auth_passkey_test")
	if err := db.AutoMigrate(
		&models.User{},
		&models.MFALoginChallenge{},
		&models.SystemSetting{},
		&models.UserPasskey{},
		&models.PasskeyChallenge{},
	); err != nil {
		t.Fatalf("auto migrate passkey tables: %v", err)
	}

	database.DB = db
	database.Dialect = database.DialectSQLite
	database.IsInitialized = false
	config.UpdateConfig(func(cfg *config.AppConfig) {
		cfg.APIEncryptionKey = "test-api-encryption-key-0123456789abcd"
		cfg.JwtSecret = "test-passkey-jwt-secret"
		cfg.CaptchaMode = config.CaptchaModeDisabled
	})
	if err := models.InitSettingCache(); err != nil {
		t.Fatalf("init setting cache: %v", err)
	}
	if err := models.InitUserCache(); err != nil {
		t.Fatalf("init user cache: %v", err)
	}
	if err := models.InitPasskeyCache(); err != nil {
		t.Fatalf("init passkey cache: %v", err)
	}

	user := &models.User{Username: "alice", Password: "Password123!", Nickname: "Alice"}
	if err := user.Create(); err != nil {
		t.Fatalf("create user: %v", err)
	}

	t.Cleanup(func() {
		database.DB = oldDB
		database.Dialect = oldDialect
		database.IsInitialized = oldInitialized
		config.UpdateConfig(func(cfg *config.AppConfig) {
			*cfg = oldCfg
		})
		if oldDB != nil {
			_ = models.InitSettingCache()
			_ = models.InitUserCache()
			_ = models.InitPasskeyCache()
		}
	})

	return user
}

func newPasskeyTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	authGroup := r.Group("/api/v1/auth")
	{
		authGroup.GET("/passkey/status", GetPasskeyAuthStatus)
		authGroup.POST("/passkey/login/begin", BeginPasskeyLogin)
		authGroup.POST("/passkey/login/finish", FinishPasskeyLogin)
	}
	userGroup := r.Group("/api/v1/users")
	userGroup.Use(middlewares.AuthToken)
	{
		userGroup.GET("/me", UserMe)
		userGroup.GET("/mfa", GetMFAStatus)
		userGroup.GET("/mfa/passkeys", ListUserPasskeys)
		userGroup.POST("/mfa/passkeys/register/begin", middlewares.DemoModeRestrict, BeginPasskeyRegistration)
		userGroup.POST("/mfa/passkeys/register/finish", middlewares.DemoModeRestrict, FinishPasskeyRegistration)
		userGroup.PATCH("/mfa/passkeys/:id", middlewares.DemoModeRestrict, RenameUserPasskey)
		userGroup.DELETE("/mfa/passkeys/:id", middlewares.DemoModeRestrict, DeleteUserPasskey)
		userGroup.PUT("/mfa/passkeys/settings", middlewares.DemoModeRestrict, UpdatePasskeySettings)
	}
	return r
}

func TestPasskeyTokenLifetimeDefaultPermanentAndCustomTTL(t *testing.T) {
	user := setupAuthPasskeyTestDB(t)

	handleStr, _, err := models.ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil {
		t.Fatalf("resolve handle: %v", err)
	}
	pk, err := models.CreateUserPasskey(user, handleStr, "Laptop", &webauthn.Credential{
		ID:        []byte("cred-permanent-test"),
		PublicKey: []byte("pub-key"),
	})
	if err != nil {
		t.Fatalf("create passkey: %v", err)
	}

	// Default TTL is 0 (permanent -> ExpiresAt == nil)
	tok, exp, ttlDays, err := GetPasskeyToken(user, pk.ID)
	if err != nil {
		t.Fatalf("GetPasskeyToken failed: %v", err)
	}
	if ttlDays != 0 || exp != nil {
		t.Fatalf("expected permanent token (ttl=0, exp=nil), got ttl=%d exp=%v", ttlDays, exp)
	}
	claims, err := middlewares.ParseToken(tok)
	if err != nil {
		t.Fatalf("ParseToken failed for permanent token: %v", err)
	}
	if claims.ExpiresAt != nil {
		t.Fatalf("expected nil ExpiresAt claim for permanent passkey token, got %v", claims.ExpiresAt)
	}
	if claims.AuthMethod != "passkey" || claims.PasskeyID != pk.ID {
		t.Fatalf("unexpected claims: authMethod=%q passkeyID=%d", claims.AuthMethod, claims.PasskeyID)
	}

	// Custom TTL (e.g. 30 days)
	if err := models.SetPasskeySessionTTLDays(30); err != nil {
		t.Fatalf("set 30 days: %v", err)
	}
	tok30, exp30, ttl30, err := GetPasskeyToken(user, pk.ID)
	if err != nil {
		t.Fatalf("GetPasskeyToken(30d) failed: %v", err)
	}
	if ttl30 != 30 || exp30 == nil {
		t.Fatalf("expected 30d expiry, got ttl=%d exp=%v", ttl30, exp30)
	}
	claims30, err := middlewares.ParseToken(tok30)
	if err != nil {
		t.Fatalf("ParseToken(30d) failed: %v", err)
	}
	if claims30.ExpiresAt == nil {
		t.Fatal("expected non-nil ExpiresAt for 30d passkey token")
	}
	diffHours := time.Until(claims30.ExpiresAt.Time).Hours()
	if diffHours < 29*24 || diffHours > 31*24 {
		t.Fatalf("expected expiry ~30 days, got %.1f hours", diffHours)
	}
}

func TestPasskeyPermanentJWTRevokedImmediatelyOnDelete(t *testing.T) {
	user := setupAuthPasskeyTestDB(t)
	r := newPasskeyTestRouter()

	handleStr, _, err := models.ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil {
		t.Fatalf("resolve handle: %v", err)
	}
	pk, err := models.CreateUserPasskey(user, handleStr, "YubiKey", &webauthn.Credential{
		ID:        []byte("cred-revoke-test"),
		PublicKey: []byte("pub-key"),
	})
	if err != nil {
		t.Fatalf("create passkey: %v", err)
	}

	pkToken, _, _, err := GetPasskeyToken(user, pk.ID)
	if err != nil {
		t.Fatalf("GetPasskeyToken: %v", err)
	}
	pwdToken, err := GetToken(user)
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}

	// Permanent Passkey JWT works before deletion
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users/mfa/passkeys", nil)
	req.Header.Set("Authorization", "Bearer "+pkToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 before delete, got %d body=%s", w.Code, w.Body.String())
	}

	// Delete the passkey via API (with password reauth)
	delBody, _ := json.Marshal(map[string]string{"password": "Password123!"})
	delReq := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/v1/users/mfa/passkeys/"+strconv.Itoa(pk.ID), bytes.NewReader(delBody))
	delReq.Header.Set("Content-Type", "application/json")
	delReq.Header.Set("Authorization", "Bearer "+pwdToken)
	delW := httptest.NewRecorder()
	r.ServeHTTP(delW, delReq)
	if delW.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting passkey, got %d body=%s", delW.Code, delW.Body.String())
	}

	// Permanent Passkey JWT MUST now be rejected immediately
	reqAfter := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users/me", nil)
	reqAfter.Header.Set("Authorization", "Bearer "+pkToken)
	wAfter := httptest.NewRecorder()
	r.ServeHTTP(wAfter, reqAfter)
	if wAfter.Code == http.StatusOK {
		t.Fatalf("expected deleted passkey JWT to be rejected, got 200 body=%s", wAfter.Body.String())
	}

	// Password JWT still works
	reqPwd := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users/me", nil)
	reqPwd.Header.Set("Authorization", "Bearer "+pwdToken)
	wPwd := httptest.NewRecorder()
	r.ServeHTTP(wPwd, reqPwd)
	if wPwd.Code != http.StatusOK {
		t.Fatalf("expected password JWT to remain valid, got %d body=%s", wPwd.Code, wPwd.Body.String())
	}
}

func TestPasskeyBeginRegistrationLoginAndSettingsAPI(t *testing.T) {
	user := setupAuthPasskeyTestDB(t)
	r := newPasskeyTestRouter()

	token, err := GetToken(user)
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}

	// Status should report enabled=false before any passkey exists
	wStatus := httptest.NewRecorder()
	r.ServeHTTP(wStatus, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/auth/passkey/status", nil))
	if wStatus.Code != http.StatusOK {
		t.Fatalf("status HTTP %d", wStatus.Code)
	}
	var statusResp struct {
		Data struct {
			Enabled bool `json:"enabled"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wStatus.Body.Bytes(), &statusResp); err != nil {
		t.Fatalf("unmarshal status: %v", err)
	}
	if statusResp.Data.Enabled {
		t.Fatal("expected enabled=false when no passkeys exist")
	}

	// Update Passkey session TTL settings
	setBody := bytes.NewBufferString(`{"sessionTtlDays":90}`)
	setReq := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/v1/users/mfa/passkeys/settings", setBody)
	setReq.Header.Set("Content-Type", "application/json")
	setReq.Header.Set("Authorization", "Bearer "+token)
	wSet := httptest.NewRecorder()
	r.ServeHTTP(wSet, setReq)
	if wSet.Code != http.StatusOK || models.GetPasskeySessionTTLDays() != 90 {
		t.Fatalf("update settings failed: code=%d ttl=%d body=%s", wSet.Code, models.GetPasskeySessionTTLDays(), wSet.Body.String())
	}

	// Reset back to permanent (0)
	resetReq := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/v1/users/mfa/passkeys/settings", bytes.NewBufferString(`{"sessionTtlDays":0}`))
	resetReq.Header.Set("Content-Type", "application/json")
	resetReq.Header.Set("Authorization", "Bearer "+token)
	wReset := httptest.NewRecorder()
	r.ServeHTTP(wReset, resetReq)
	if wReset.Code != http.StatusOK || models.GetPasskeySessionTTLDays() != 0 {
		t.Fatalf("reset to permanent failed: code=%d ttl=%d", wReset.Code, models.GetPasskeySessionTTLDays())
	}

	// Begin registration fails with wrong password
	badReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/users/mfa/passkeys/register/begin", bytes.NewBufferString(`{"password":"wrong"}`))
	badReq.Header.Set("Content-Type", "application/json")
	badReq.Header.Set("Authorization", "Bearer "+token)
	badReq.Header.Set("Origin", "https://sub.example.com")
	badReq.Host = "sub.example.com"
	wBad := httptest.NewRecorder()
	r.ServeHTTP(wBad, badReq)
	var badResp struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(wBad.Body.Bytes(), &badResp)
	if badResp.Code == 200 {
		t.Fatalf("expected failure for wrong password, got 200 body=%s", wBad.Body.String())
	}

	// Begin registration succeeds with HTTPS origin & correct password
	beginReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/users/mfa/passkeys/register/begin", bytes.NewBufferString(`{"password":"Password123!"}`))
	beginReq.Header.Set("Content-Type", "application/json")
	beginReq.Header.Set("Authorization", "Bearer "+token)
	beginReq.Header.Set("Origin", "https://sub.example.com")
	beginReq.Host = "sub.example.com"
	wBegin := httptest.NewRecorder()
	r.ServeHTTP(wBegin, beginReq)
	var beginResp struct {
		Code int `json:"code"`
		Data struct {
			ChallengeID string `json:"challengeId"`
			Options     struct {
				PublicKey struct {
					RP struct {
						ID string `json:"id"`
					} `json:"rp"`
				} `json:"publicKey"`
			} `json:"options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wBegin.Body.Bytes(), &beginResp); err != nil {
		t.Fatalf("unmarshal begin response: %v body=%s", err, wBegin.Body.String())
	}
	if beginResp.Code != 200 || beginResp.Data.ChallengeID == "" || beginResp.Data.Options.PublicKey.RP.ID != "sub.example.com" {
		t.Fatalf("unexpected begin registration response: %+v raw=%s", beginResp, wBegin.Body.String())
	}

	// Cross-origin spoofing is rejected
	spoofReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/users/mfa/passkeys/register/begin", bytes.NewBufferString(`{"password":"Password123!"}`))
	spoofReq.Header.Set("Content-Type", "application/json")
	spoofReq.Header.Set("Authorization", "Bearer "+token)
	spoofReq.Header.Set("Origin", "https://evil.example.net")
	spoofReq.Host = "sub.example.com"
	wSpoof := httptest.NewRecorder()
	r.ServeHTTP(wSpoof, spoofReq)
	var spoofResp struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(wSpoof.Body.Bytes(), &spoofResp)
	if spoofResp.Code == 200 {
		t.Fatalf("expected cross-origin RPID spoof to be rejected, got 200")
	}

	// Plain HTTP non-localhost is rejected
	httpReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/users/mfa/passkeys/register/begin", bytes.NewBufferString(`{"password":"Password123!"}`))
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+token)
	httpReq.Header.Set("Origin", "http://sub.example.com")
	httpReq.Host = "sub.example.com"
	wHTTP := httptest.NewRecorder()
	r.ServeHTTP(wHTTP, httpReq)
	var httpResp struct {
		Code int `json:"code"`
	}
	_ = json.Unmarshal(wHTTP.Body.Bytes(), &httpResp)
	if httpResp.Code == 200 {
		t.Fatalf("expected plain HTTP non-localhost to be rejected, got 200")
	}

	// Add a passkey and verify discoverable login begin succeeds
	handleStr, _, err := models.ResolveOrCreatePasskeyUserHandle(user.ID)
	if err != nil {
		t.Fatalf("resolve handle: %v", err)
	}
	if _, err := models.CreateUserPasskey(user, handleStr, "Phone", &webauthn.Credential{
		ID:        []byte("cred-login-begin"),
		PublicKey: []byte("pub-key"),
	}); err != nil {
		t.Fatalf("create passkey: %v", err)
	}

	loginReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/auth/passkey/login/begin", bytes.NewBufferString(`{}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("Origin", "https://sub.example.com")
	loginReq.Host = "sub.example.com"
	wLogin := httptest.NewRecorder()
	r.ServeHTTP(wLogin, loginReq)
	var loginResp struct {
		Code int `json:"code"`
		Data struct {
			ChallengeID string `json:"challengeId"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wLogin.Body.Bytes(), &loginResp); err != nil {
		t.Fatalf("unmarshal login begin: %v", err)
	}
	if loginResp.Code != 200 || loginResp.Data.ChallengeID == "" {
		t.Fatalf("unexpected login begin response: %+v raw=%s", loginResp, wLogin.Body.String())
	}
}
