package api

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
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
	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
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
		cfg.ExpireDays = config.DefaultExpireDays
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
		userGroup.POST("/update", middlewares.DemoModeRestrict, UserSet)
		userGroup.POST("/update-profile", middlewares.DemoModeRestrict, UserUpdateProfile)
		userGroup.GET("/mfa", GetMFAStatus)
		userGroup.GET("/mfa/passkeys", ListUserPasskeys)
		userGroup.POST("/mfa/passkeys/register/begin", middlewares.DemoModeRestrict, BeginPasskeyRegistration)
		userGroup.POST("/mfa/passkeys/register/finish", middlewares.DemoModeRestrict, FinishPasskeyRegistration)
		userGroup.PATCH("/mfa/passkeys/:id", middlewares.DemoModeRestrict, RenameUserPasskey)
		userGroup.DELETE("/mfa/passkeys/:id", middlewares.DemoModeRestrict, DeleteUserPasskey)
	}
	return r
}

type virtualWebAuthnKey struct {
	rpID       string
	origin     string
	credID     []byte
	userHandle []byte
	priv       *ecdsa.PrivateKey
	signCount  uint32
}

func newVirtualWebAuthnKey(t *testing.T, rpID, origin string, userHandle []byte) *virtualWebAuthnKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate P-256 key: %v", err)
	}
	credID := make([]byte, 32)
	if _, err := rand.Read(credID); err != nil {
		t.Fatalf("generate credID: %v", err)
	}
	return &virtualWebAuthnKey{
		rpID:       rpID,
		origin:     origin,
		credID:     credID,
		userHandle: append([]byte(nil), userHandle...),
		priv:       priv,
	}
}

func (k *virtualWebAuthnKey) makeRegistrationCredential(t *testing.T, challenge string) json.RawMessage {
	t.Helper()
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.create",
		"challenge":   challenge,
		"origin":      k.origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("marshal clientData: %v", err)
	}

	pubBytes, err := k.priv.PublicKey.Bytes()
	if err != nil || len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		t.Fatalf("encode P-256 public key bytes: len=%d err=%v", len(pubBytes), err)
	}
	coseKeyBytes, err := webauthncbor.Marshal(map[int]any{
		1:  2,               // EC2
		3:  -7,              // ES256
		-1: 1,               // P-256
		-2: pubBytes[1:33],  // X
		-3: pubBytes[33:65], // Y
	})
	if err != nil {
		t.Fatalf("marshal COSE key: %v", err)
	}

	k.signCount++
	rpHash := sha256.Sum256([]byte(k.rpID))
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(0x01 | 0x04 | 0x40) // UP | UV | AT
	var countBuf [4]byte
	binary.BigEndian.PutUint32(countBuf[:], k.signCount)
	authData.Write(countBuf[:])
	authData.Write(make([]byte, 16)) // AAGUID
	var lenBuf [2]byte
	binary.BigEndian.PutUint16(lenBuf[:], uint16(len(k.credID)))
	authData.Write(lenBuf[:])
	authData.Write(k.credID)
	authData.Write(coseKeyBytes)

	attObjBytes, err := webauthncbor.Marshal(map[string]any{
		"fmt":      "none",
		"attStmt":  map[string]any{},
		"authData": authData.Bytes(),
	})
	if err != nil {
		t.Fatalf("marshal attestationObject: %v", err)
	}

	encodedID := base64.RawURLEncoding.EncodeToString(k.credID)
	payload, err := json.Marshal(map[string]any{
		"id":    encodedID,
		"rawId": encodedID,
		"type":  "public-key",
		"response": map[string]any{
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"attestationObject": base64.RawURLEncoding.EncodeToString(attObjBytes),
			"transports":        []string{"internal"},
		},
	})
	if err != nil {
		t.Fatalf("marshal registration credential: %v", err)
	}
	return payload
}

func (k *virtualWebAuthnKey) makeAssertionCredential(t *testing.T, challenge string, userVerified bool) json.RawMessage {
	t.Helper()
	clientData, err := json.Marshal(map[string]any{
		"type":        "webauthn.get",
		"challenge":   challenge,
		"origin":      k.origin,
		"crossOrigin": false,
	})
	if err != nil {
		t.Fatalf("marshal assertion clientData: %v", err)
	}

	k.signCount++
	rpHash := sha256.Sum256([]byte(k.rpID))
	flags := byte(0x01) // UP
	if userVerified {
		flags |= 0x04 // UV
	}
	var authData bytes.Buffer
	authData.Write(rpHash[:])
	authData.WriteByte(flags)
	var countBuf [4]byte
	binary.BigEndian.PutUint32(countBuf[:], k.signCount)
	authData.Write(countBuf[:])

	clientDataHash := sha256.Sum256(clientData)
	signedData := append(append([]byte{}, authData.Bytes()...), clientDataHash[:]...)
	digest := sha256.Sum256(signedData)
	sig, err := ecdsa.SignASN1(rand.Reader, k.priv, digest[:])
	if err != nil {
		t.Fatalf("sign assertion: %v", err)
	}

	encodedID := base64.RawURLEncoding.EncodeToString(k.credID)
	payload, err := json.Marshal(map[string]any{
		"id":    encodedID,
		"rawId": encodedID,
		"type":  "public-key",
		"response": map[string]any{
			"authenticatorData": base64.RawURLEncoding.EncodeToString(authData.Bytes()),
			"clientDataJSON":    base64.RawURLEncoding.EncodeToString(clientData),
			"signature":         base64.RawURLEncoding.EncodeToString(sig),
			"userHandle":        base64.RawURLEncoding.EncodeToString(k.userHandle),
		},
	})
	if err != nil {
		t.Fatalf("marshal assertion credential: %v", err)
	}
	return payload
}

func registerPasskeyForEmptyUser(t *testing.T, r *gin.Engine, authToken, rpID, origin string) (*virtualWebAuthnKey, int) {
	t.Helper()

	beginReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/users/mfa/passkeys/register/begin", bytes.NewBufferString(`{"password":"Password123!"}`))
	beginReq.Header.Set("Content-Type", "application/json")
	beginReq.Header.Set("Authorization", "Bearer "+authToken)
	beginReq.Header.Set("Origin", origin)
	beginReq.Host = rpID
	wBegin := httptest.NewRecorder()
	r.ServeHTTP(wBegin, beginReq)

	var beginResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			ChallengeID string `json:"challengeId"`
			Options     struct {
				PublicKey struct {
					Challenge string `json:"challenge"`
					RP        struct {
						ID string `json:"id"`
					} `json:"rp"`
					User struct {
						ID string `json:"id"`
					} `json:"user"`
					AuthenticatorSelection struct {
						UserVerification string `json:"userVerification"`
					} `json:"authenticatorSelection"`
				} `json:"publicKey"`
			} `json:"options"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wBegin.Body.Bytes(), &beginResp); err != nil {
		t.Fatalf("unmarshal begin register response: %v body=%s", err, wBegin.Body.String())
	}
	if beginResp.Code != 200 || beginResp.Data.ChallengeID == "" {
		t.Fatalf("begin registration failed: %+v raw=%s", beginResp, wBegin.Body.String())
	}
	if beginResp.Data.Options.PublicKey.AuthenticatorSelection.UserVerification != "required" {
		t.Fatalf("expected registration userVerification=required, got %q", beginResp.Data.Options.PublicKey.AuthenticatorSelection.UserVerification)
	}

	userHandle, err := base64.RawURLEncoding.DecodeString(beginResp.Data.Options.PublicKey.User.ID)
	if err != nil || len(userHandle) == 0 {
		t.Fatalf("decode user handle %q: %v", beginResp.Data.Options.PublicKey.User.ID, err)
	}

	vkey := newVirtualWebAuthnKey(t, rpID, origin, userHandle)
	credJSON := vkey.makeRegistrationCredential(t, beginResp.Data.Options.PublicKey.Challenge)

	finishBody, err := json.Marshal(map[string]any{
		"challengeId": beginResp.Data.ChallengeID,
		"name":        "Test Device",
		"credential":  credJSON,
	})
	if err != nil {
		t.Fatalf("marshal finish register body: %v", err)
	}
	finishReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/users/mfa/passkeys/register/finish", bytes.NewReader(finishBody))
	finishReq.Header.Set("Content-Type", "application/json")
	finishReq.Header.Set("Authorization", "Bearer "+authToken)
	finishReq.Header.Set("Origin", origin)
	finishReq.Host = rpID
	wFinish := httptest.NewRecorder()
	r.ServeHTTP(wFinish, finishReq)

	var finishResp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			Passkey struct {
				ID int `json:"id"`
			} `json:"passkey"`
		} `json:"data"`
	}
	if err := json.Unmarshal(wFinish.Body.Bytes(), &finishResp); err != nil {
		t.Fatalf("unmarshal finish register response: %v body=%s", err, wFinish.Body.String())
	}
	if finishResp.Code != 200 || finishResp.Data.Passkey.ID <= 0 {
		t.Fatalf("finish registration from empty account failed: %+v raw=%s", finishResp, wFinish.Body.String())
	}

	return vkey, finishResp.Data.Passkey.ID
}

func TestGetPasskeyTokenUsesConfiguredExpiration(t *testing.T) {
	previousConfig := *config.Get()
	t.Cleanup(func() {
		config.UpdateConfig(func(cfg *config.AppConfig) {
			*cfg = previousConfig
		})
	})
	t.Setenv("SUBLINK_DB_PATH", t.TempDir())

	for _, tt := range []struct {
		name       string
		expireDays string
		want       time.Duration
	}{
		{name: "default", want: 14 * 24 * time.Hour},
		{name: "environment override", expireDays: "5", want: 5 * 24 * time.Hour},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("SUBLINK_EXPIRE_DAYS", tt.expireDays)
			config.LoadBootstrap()
			config.UpdateConfig(func(cfg *config.AppConfig) {
				cfg.JwtSecret = "test-passkey-jwt-secret"
			})

			token, err := GetPasskeyToken(&models.User{Username: "test-user"}, 42)
			if err != nil {
				t.Fatalf("sign passkey token: %v", err)
			}
			claims, err := middlewares.ParseToken(token)
			if err != nil {
				t.Fatalf("parse passkey token: %v", err)
			}
			if claims.IssuedAt == nil || claims.ExpiresAt == nil {
				t.Fatal("passkey token is missing an issuance or expiration time")
			}
			if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != tt.want {
				t.Errorf("passkey token lifetime = %s, want %s", got, tt.want)
			}
			if claims.AuthMethod != "passkey" || claims.PasskeyID != 42 {
				t.Errorf("unexpected passkey claims: authMethod=%q passkeyID=%d", claims.AuthMethod, claims.PasskeyID)
			}
		})
	}
}

func TestPasskeyEmptyAccountRegisterAndLoginRoundTrip(t *testing.T) {
	user := setupAuthPasskeyTestDB(t)
	r := newPasskeyTestRouter()

	const (
		rpID   = "sub.example.com"
		origin = "https://sub.example.com"
	)

	pwdToken, err := GetToken(user)
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}

	// Empty account registers its first passkey end-to-end
	vkey, passkeyID := registerPasskeyForEmptyUser(t, r, pwdToken, rpID, origin)

	// Verify both discoverable (empty body) and username-scoped login round-trips succeed
	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "discoverable", body: `{}`},
		{name: "username-scoped", body: `{"username":"alice"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			token := signInWithTestPasskey(t, r, vkey, tc.body)
			claims, err := middlewares.ParseToken(token)
			if err != nil {
				t.Fatalf("parse issued passkey JWT: %v", err)
			}
			if claims.AuthMethod != "passkey" || claims.PasskeyID != passkeyID {
				t.Fatalf("unexpected JWT claims: am=%q pkid=%d want=%d", claims.AuthMethod, claims.PasskeyID, passkeyID)
			}
			if claims.IssuedAt == nil || claims.ExpiresAt == nil {
				t.Fatal("issued passkey JWT missing iat/exp")
			}
			if got := claims.ExpiresAt.Sub(claims.IssuedAt.Time); got != 14*24*time.Hour {
				t.Fatalf("issued passkey JWT lifetime = %s, want %s", got, 14*24*time.Hour)
			}

			meReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users/me", nil)
			meReq.Header.Set("Authorization", "Bearer "+token)
			wMe := httptest.NewRecorder()
			r.ServeHTTP(wMe, meReq)
			if wMe.Code != http.StatusOK {
				t.Fatalf("GET /api/v1/users/me with passkey JWT returned %d body=%s", wMe.Code, wMe.Body.String())
			}
		})
	}
}

func signInWithTestPasskey(t *testing.T, r *gin.Engine, vkey *virtualWebAuthnKey, beginBody string) string {
	t.Helper()
	post := func(path string, payload []byte) apiJSONResponse {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", vkey.origin)
		req.Host = vkey.rpID
		response := httptest.NewRecorder()
		r.ServeHTTP(response, req)
		result := decodeAPIResponse(t, response)
		if result.Code != http.StatusOK {
			t.Fatalf("%s failed: %s", path, response.Body.String())
		}
		return result
	}

	begin := post("/api/v1/auth/passkey/login/begin", []byte(beginBody))
	var challenge struct {
		ID      string `json:"challengeId"`
		Options struct {
			PublicKey struct {
				Challenge        string `json:"challenge"`
				UserVerification string `json:"userVerification"`
			} `json:"publicKey"`
		} `json:"options"`
	}
	if err := json.Unmarshal(begin.Data, &challenge); err != nil {
		t.Fatalf("decode login challenge: %v", err)
	}
	if challenge.ID == "" || challenge.Options.PublicKey.UserVerification != "required" {
		t.Fatalf("unexpected login challenge: %+v", challenge)
	}
	finishBody, err := json.Marshal(map[string]any{
		"challengeId": challenge.ID,
		"credential":  vkey.makeAssertionCredential(t, challenge.Options.PublicKey.Challenge, true),
	})
	if err != nil {
		t.Fatalf("encode login assertion: %v", err)
	}
	finish := post("/api/v1/auth/passkey/login/finish", finishBody)
	var login struct {
		Token      string `json:"accessToken"`
		AuthMethod string `json:"authMethod"`
	}
	if err := json.Unmarshal(finish.Data, &login); err != nil {
		t.Fatalf("decode Passkey login: %v", err)
	}
	if login.Token == "" || login.AuthMethod != "passkey" {
		t.Fatalf("unexpected login result: method=%q, token present=%t", login.AuthMethod, login.Token != "")
	}
	return login.Token
}

func TestDiscoverablePasskeyLoginAfterUsernameChange(t *testing.T) {
	const newUsername = "alice-renamed"
	tests := []struct {
		name, path, contentType, body string
	}{
		{
			name:        "profile",
			path:        "/api/v1/users/update-profile",
			contentType: "application/json",
			body:        `{"username":"alice-renamed","nickname":"","password":"Password123!"}`,
		},
		{
			name:        "legacy account update",
			path:        "/api/v1/users/update",
			contentType: "application/x-www-form-urlencoded",
			body:        "username=alice-renamed&password=NewPassword123",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			user := setupAuthPasskeyTestDB(t)
			r := newPasskeyTestRouter()
			passwordToken, err := GetToken(user)
			if err != nil {
				t.Fatalf("issue password JWT: %v", err)
			}
			vkey, _ := registerPasskeyForEmptyUser(t, r, passwordToken, "sub.example.com", "https://sub.example.com")
			oldPasskeyToken := signInWithTestPasskey(t, r, vkey, `{}`)

			renameReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tt.path, bytes.NewBufferString(tt.body))
			renameReq.Header.Set("Content-Type", tt.contentType)
			renameReq.Header.Set("Authorization", "Bearer "+passwordToken)
			renameResponse := httptest.NewRecorder()
			r.ServeHTTP(renameResponse, renameReq)
			if result := decodeAPIResponse(t, renameResponse); result.Code != http.StatusOK {
				t.Fatalf("rename failed: %s", renameResponse.Body.String())
			}

			getProfile := func(token string) *httptest.ResponseRecorder {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users/me", nil)
				req.Header.Set("Authorization", "Bearer "+token)
				response := httptest.NewRecorder()
				r.ServeHTTP(response, req)
				return response
			}

			newToken := signInWithTestPasskey(t, r, vkey, `{}`)
			profile := getProfile(newToken)
			if profile.Code != http.StatusOK {
				t.Fatalf("new Passkey JWT rejected after rename: HTTP %d, %s", profile.Code, profile.Body.String())
			}
			var data struct {
				UserID   int    `json:"userId"`
				Username string `json:"username"`
				Nickname string `json:"nickname"`
			}
			if err := json.Unmarshal(decodeAPIResponse(t, profile).Data, &data); err != nil {
				t.Fatalf("decode renamed profile: %v", err)
			}
			if data.UserID != user.ID || data.Username != newUsername {
				t.Fatalf("unexpected renamed profile: %+v", data)
			}
			if tt.name == "profile" && data.Nickname != "" {
				t.Fatalf("profile update did not clear nickname: %q", data.Nickname)
			}
			if oldProfile := getProfile(oldPasskeyToken); oldProfile.Code != http.StatusForbidden {
				t.Errorf("old Passkey JWT after rename returned HTTP %d, want 403", oldProfile.Code)
			}
			if oldProfile := getProfile(passwordToken); oldProfile.Code != http.StatusForbidden {
				t.Errorf("old password JWT after rename returned HTTP %d, want 403", oldProfile.Code)
			}
		})
	}
}

func TestPasskeyLoginRejectsMissingUserVerification(t *testing.T) {
	user := setupAuthPasskeyTestDB(t)
	r := newPasskeyTestRouter()

	const (
		rpID   = "sub.example.com"
		origin = "https://sub.example.com"
	)

	pwdToken, err := GetToken(user)
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}
	vkey, _ := registerPasskeyForEmptyUser(t, r, pwdToken, rpID, origin)

	for _, tc := range []struct {
		name string
		body string
	}{
		{name: "username-scoped without UV", body: `{"username":"alice"}`},
		{name: "discoverable without UV", body: `{}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			beginReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/auth/passkey/login/begin", bytes.NewBufferString(tc.body))
			beginReq.Header.Set("Content-Type", "application/json")
			beginReq.Header.Set("Origin", origin)
			beginReq.Host = rpID
			wBegin := httptest.NewRecorder()
			r.ServeHTTP(wBegin, beginReq)

			var beginResp struct {
				Code int `json:"code"`
				Data struct {
					ChallengeID string `json:"challengeId"`
					Options     struct {
						PublicKey struct {
							Challenge        string `json:"challenge"`
							UserVerification string `json:"userVerification"`
						} `json:"publicKey"`
					} `json:"options"`
				} `json:"data"`
			}
			if err := json.Unmarshal(wBegin.Body.Bytes(), &beginResp); err != nil {
				t.Fatalf("unmarshal login begin: %v", err)
			}
			if beginResp.Code != 200 || beginResp.Data.Options.PublicKey.UserVerification != "required" {
				t.Fatalf("unexpected login begin: %+v raw=%s", beginResp, wBegin.Body.String())
			}

			// Valid ECDSA signature, UP=1, but UV=0 -> MUST be rejected!
			assertionNoUV := vkey.makeAssertionCredential(t, beginResp.Data.Options.PublicKey.Challenge, false)
			finishBody, err := json.Marshal(map[string]any{
				"challengeId": beginResp.Data.ChallengeID,
				"credential":  assertionNoUV,
			})
			if err != nil {
				t.Fatalf("marshal login finish: %v", err)
			}
			finishReq := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/auth/passkey/login/finish", bytes.NewReader(finishBody))
			finishReq.Header.Set("Content-Type", "application/json")
			finishReq.Header.Set("Origin", origin)
			finishReq.Host = rpID
			wFinish := httptest.NewRecorder()
			r.ServeHTTP(wFinish, finishReq)

			var finishResp struct {
				Code int `json:"code"`
				Data struct {
					AccessToken string `json:"accessToken"`
				} `json:"data"`
			}
			if err := json.Unmarshal(wFinish.Body.Bytes(), &finishResp); err != nil {
				t.Fatalf("unmarshal login finish: %v body=%s", err, wFinish.Body.String())
			}
			if finishResp.Code == 200 || finishResp.Data.AccessToken != "" {
				t.Fatalf("expected assertion without UV flag to be rejected, got code=%d body=%s", finishResp.Code, wFinish.Body.String())
			}
		})
	}
}

func TestPasskeyJWTRevokedImmediatelyOnDelete(t *testing.T) {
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

	pkToken, err := GetPasskeyToken(user, pk.ID)
	if err != nil {
		t.Fatalf("GetPasskeyToken: %v", err)
	}
	pwdToken, err := GetToken(user)
	if err != nil {
		t.Fatalf("GetToken: %v", err)
	}

	// Passkey JWT works before deletion
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/users/mfa/passkeys", nil)
	req.Header.Set("Authorization", "Bearer "+pkToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 before delete, got %d body=%s", w.Code, w.Body.String())
	}

	// Delete the passkey via API (with password reauth)
	delBody, err := json.Marshal(map[string]string{"password": "Password123!"})
	if err != nil {
		t.Fatalf("marshal delete body: %v", err)
	}
	delReq := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/v1/users/mfa/passkeys/"+strconv.Itoa(pk.ID), bytes.NewReader(delBody))
	delReq.Header.Set("Content-Type", "application/json")
	delReq.Header.Set("Authorization", "Bearer "+pwdToken)
	delW := httptest.NewRecorder()
	r.ServeHTTP(delW, delReq)
	if delW.Code != http.StatusOK {
		t.Fatalf("expected 200 deleting passkey, got %d body=%s", delW.Code, delW.Body.String())
	}

	// Passkey JWT MUST now be rejected immediately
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

func TestPasskeyOriginValidationAndStatusAPI(t *testing.T) {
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
	if err := json.Unmarshal(wBad.Body.Bytes(), &badResp); err != nil {
		t.Fatalf("unmarshal bad password resp: %v", err)
	}
	if badResp.Code == 200 {
		t.Fatalf("expected failure for wrong password, got 200 body=%s", wBad.Body.String())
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
	if err := json.Unmarshal(wSpoof.Body.Bytes(), &spoofResp); err != nil {
		t.Fatalf("unmarshal spoof resp: %v", err)
	}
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
	if err := json.Unmarshal(wHTTP.Body.Bytes(), &httpResp); err != nil {
		t.Fatalf("unmarshal http resp: %v", err)
	}
	if httpResp.Code == 200 {
		t.Fatalf("expected plain HTTP non-localhost to be rejected, got 200")
	}
}
