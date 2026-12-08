package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"sublink/config"
	"sublink/database"
	"sublink/internal/testutil"
	"sublink/models"

	"github.com/gin-gonic/gin"
)

func setupUserAPITestDB(t *testing.T) {
	t.Helper()
	oldDB := database.DB
	oldDialect := database.Dialect
	oldInitialized := database.IsInitialized
	oldCfg := *config.Get()

	db := testutil.OpenMemoryDB(t, "user_ai_api_test")
	if err := db.AutoMigrate(&models.User{}, &models.MFALoginChallenge{}, &models.SystemSetting{}); err != nil {
		t.Fatalf("auto migrate users: %v", err)
	}
	database.DB = db
	database.Dialect = database.DialectSQLite
	database.IsInitialized = false
	config.UpdateConfig(func(cfg *config.AppConfig) {
		cfg.APIEncryptionKey = "test-api-encryption-key-0123456789abcd"
		cfg.JwtSecret = "test-jwt-secret"
	})
	if err := models.InitUserCache(); err != nil {
		t.Fatalf("init user cache: %v", err)
	}
	if err := models.InitSettingCache(); err != nil {
		t.Fatalf("init setting cache: %v", err)
	}
	t.Cleanup(func() {
		database.DB = oldDB
		database.Dialect = oldDialect
		database.IsInitialized = oldInitialized
		config.UpdateConfig(func(cfg *config.AppConfig) { *cfg = oldCfg })
		if oldDB != nil {
			_ = models.InitUserCache()
			_ = models.InitSettingCache()
		}
		testutil.CloseDB(t, db)
	})
}

func TestUserGetAISettingsReturnsMaskedKey(t *testing.T) {
	setupUserAPITestDB(t)
	user := &models.User{Username: "admin", Password: "123456", Role: "admin", Nickname: "管理员"}
	if err := user.Create(); err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := user.UpdateAISettings(models.UserAISettings{Enabled: true, BaseURL: "https://api.openai.com/v1", Model: "gpt-4.1-mini", RawAPIKey: "sk-test-1234567890", Temperature: 0.2, MaxTokens: 512}); err != nil {
		t.Fatalf("update ai settings: %v", err)
	}
	recorder := performJSONRequest(t, func(c *gin.Context) {
		c.Set("username", "admin")
		UserGetAISettings(c)
	}, "GET", nil)
	response := decodeAPIResponse(t, recorder)
	if response.Code != 200 {
		t.Fatalf("expected response code 200, got %d", response.Code)
	}
	var data map[string]any
	if err := json.Unmarshal(response.Data, &data); err != nil {
		t.Fatalf("unmarshal response data: %v", err)
	}
	if data["maskedKey"] == "sk-test-1234567890" {
		t.Fatal("expected API key to be masked")
	}
}

func TestAISettingsCanReplaceUnreadableKey(t *testing.T) {
	setupUserAPITestDB(t)
	const newKey = "synthetic-replacement-ai-key"
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+newKey {
			t.Error("AI provider did not receive the replacement key")
			http.Error(w, "invalid key", http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"test-model"}]}`))
		case "/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(provider.Close)

	saved := models.UserAISettings{
		Enabled: true, BaseURL: provider.URL, Model: "test-model", RequestType: models.SystemAIRequestTypeChatCompletions,
		RawAPIKey: "synthetic-original-ai-key", Temperature: 0.3, MaxTokens: 900,
	}
	if err := models.UpdateSystemAISettings(saved); err != nil {
		t.Fatal(err)
	}
	config.UpdateConfig(func(cfg *config.AppConfig) {
		cfg.APIEncryptionKey = "synthetic-different-instance-key-1234"
	})

	loaded := decodeAPIResponse(t, performJSONRequest(t, UserGetAISettings, http.MethodGet, nil))
	if loaded.Code != 200 {
		t.Fatalf("load settings: %s", loaded.Msg)
	}
	var settings models.UserAISettings
	if err := json.Unmarshal(loaded.Data, &settings); err != nil {
		t.Fatal(err)
	}
	if !settings.Enabled || settings.BaseURL != saved.BaseURL || settings.Model != saved.Model ||
		settings.RequestType != saved.RequestType || settings.Temperature != saved.Temperature || settings.MaxTokens != saved.MaxTokens ||
		settings.HasKey || settings.Configured || settings.MaskedKey != "" {
		t.Fatalf("unexpected AI settings after losing the key: %+v", settings)
	}

	payload := gin.H{"enabled": true, "baseUrl": saved.BaseURL, "model": saved.Model, "requestType": saved.RequestType}
	rejected := decodeAPIResponse(t, performJSONRequest(t, UserUpdateAISettings, http.MethodPost, payload))
	if rejected.Code != 500 || rejected.Msg != "启用 AI 时请提供 API Key" {
		t.Fatalf("expected the enabled configuration to require a new key: %+v", rejected)
	}
	payload["apiKey"] = newKey
	for name, handler := range map[string]gin.HandlerFunc{"models": UserListAIModels, "test": UserTestAISettings} {
		response := decodeAPIResponse(t, performJSONRequest(t, handler, http.MethodPost, payload))
		if response.Code != 200 {
			t.Fatalf("%s with replacement key: %s", name, response.Msg)
		}
	}
	updated := decodeAPIResponse(t, performJSONRequest(t, UserUpdateAISettings, http.MethodPost, payload))
	if updated.Code != 200 {
		t.Fatalf("save replacement key: %s", updated.Msg)
	}

	persisted, err := models.GetSystemAISettings()
	if err != nil || persisted.RawAPIKey != newKey || !persisted.Configured {
		t.Fatalf("replacement key did not become usable: %v", err)
	}
}
