package routers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"sublink/database"
	"sublink/models"

	"github.com/google/uuid"
)

func TestMCPDeleteInactiveRecords(t *testing.T) {
	router, user, webToken := setupMCP(t)
	enableMCP(t, router, webToken, testOrigin)
	const recordSuffix = "/record"
	const nowExpires = 10 * time.Minute

	keyID, _ := createMCPKey(t, router, webToken, map[string]string{"profile": "read"})
	keyPath := "/keys/" + keyID
	webMCP(t, router, http.MethodDelete, keyPath+recordSuffix, webToken, nil, http.StatusConflict)
	webMCP(t, router, http.MethodDelete, keyPath, webToken, nil, http.StatusOK)
	webMCP(t, router, http.MethodDelete, keyPath+recordSuffix, webToken, nil, http.StatusOK)
	if response := webMCP(t, router, http.MethodGet, "/keys", webToken, nil, http.StatusOK); bytes.Contains(response, []byte(keyID)) {
		t.Fatal("deleted key remains in list")
	}

	var issued struct {
		Client models.MCPOAuthClient `json:"client"`
	}
	body := webMCP(t, router, http.MethodPost, "/oauth-clients", webToken, map[string]any{
		"name": "fixture client", "redirectUri": "https://client.example.test/callback", "permissions": map[string]string{"profile": "read"},
	}, http.StatusOK)
	if err := json.Unmarshal(body, &issued); err != nil || issued.Client.ID == "" {
		t.Fatalf("invalid client fixture: %v", err)
	}
	clientID := issued.Client.ID
	clientPath := "/oauth-clients/" + clientID
	webMCP(t, router, http.MethodDelete, clientPath+recordSuffix, webToken, nil, http.StatusConflict)

	store := models.OpenMCPOAuth(t.Context())
	epoch, err := models.GetSetting(models.MCPOAuthEpochSetting)
	if err != nil {
		t.Fatal(err)
	}
	sign := models.GenerateCredentialSign(user.Username, user.Password)
	createGrant := func(owner int) models.MCPOAuthGrant {
		t.Helper()
		grant := models.MCPOAuthGrant{
			ID: uuid.NewString(), ClientID: clientID, UserID: owner, Epoch: epoch, CredentialSign: sign,
			Resource: testOrigin + "/api/mcp", Permissions: map[string]string{"profile": "read"},
			ExpiresAt: time.Now().UTC().Add(nowExpires),
		}
		if err := store.CreateGrant(&grant); err != nil {
			t.Fatal(err)
		}
		token := models.MCPOAuthToken{
			ID: "fixture:" + grant.ID, Kind: "access_token", GrantID: grant.ID, ClientID: clientID, ExpiresAt: grant.ExpiresAt,
		}
		if err := store.CreateToken(&token); err != nil {
			t.Fatal(err)
		}
		return grant
	}

	grant := createGrant(user.ID)
	grantPath := "/grants/" + grant.ID
	webMCP(t, router, http.MethodDelete, grantPath+recordSuffix, webToken, nil, http.StatusConflict)
	other := createGrant(user.ID + 1)
	webMCP(t, router, http.MethodDelete, "/grants/"+other.ID+recordSuffix, webToken, nil, http.StatusNotFound)
	webMCP(t, router, http.MethodDelete, grantPath, webToken, nil, http.StatusOK)
	webMCP(t, router, http.MethodDelete, grantPath+recordSuffix, webToken, nil, http.StatusOK)

	var tokens int64
	if err := database.DB.Model(&models.MCPOAuthToken{}).Where("grant_id = ?", grant.ID).Count(&tokens).Error; err != nil || tokens != 0 {
		t.Fatalf("deleted grant left token rows: %d, %v", tokens, err)
	}
	consent := models.MCPConsent{
		ID: uuid.NewString(), ClientID: clientID, Epoch: epoch, Params: map[string][]string{}, ExpiresAt: time.Now().UTC().Add(nowExpires),
	}
	if err := store.CreateConsent(&consent); err != nil {
		t.Fatal(err)
	}

	webMCP(t, router, http.MethodDelete, clientPath, webToken, nil, http.StatusOK)
	webMCP(t, router, http.MethodDelete, clientPath+recordSuffix, webToken, nil, http.StatusOK)
	for _, table := range []any{&models.MCPConsent{}, &models.MCPOAuthGrant{}, &models.MCPOAuthToken{}} {
		var count int64
		if err := database.DB.Model(table).Where("client_id = ?", clientID).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("deleted client left %d rows in %T: %v", count, table, err)
		}
	}
	if response := webMCP(t, router, http.MethodGet, "/oauth-clients", webToken, nil, http.StatusOK); bytes.Contains(response, []byte(clientID)) {
		t.Fatal("deleted OAuth client remains in list")
	}
}
