package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"sublink/services/cloudflared"
	"sublink/utils"

	"github.com/gin-gonic/gin"
)

func TestCloudflaredProtocolSettings(t *testing.T) {
	setupSettingAPITestDB(t)
	const token = "test-cloudflare-connector-token"
	t.Setenv("SUBLINK_API_ENCRYPTION_KEY", "test-api-encryption-key-0123456789abcd")

	readStatus := func(method string, handler gin.HandlerFunc, body any) cloudflared.Status {
		t.Helper()
		response := decodeAPIResponse(t, performJSONRequest(t, handler, method, body))
		if response.Code != utils.SUCCESS {
			t.Fatalf("%s returned code %d: %s", method, response.Code, response.Msg)
		}
		var status cloudflared.Status
		if err := json.Unmarshal(response.Data, &status); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(response.Data), token) {
			t.Fatal("status exposed the raw connector token")
		}
		return status
	}
	getStatus := func() cloudflared.Status {
		return readStatus(http.MethodGet, GetCloudflaredStatus, nil)
	}
	assertProtocol := func(status cloudflared.Status, protocol string) {
		t.Helper()
		if status.Protocol != protocol || status.CommandLabel != "cloudflared tunnel --no-autoupdate --protocol "+protocol+" run" {
			t.Fatalf("protocol = %q, command = %q, want protocol %q in both", status.Protocol, status.CommandLabel, protocol)
		}
	}

	assertProtocol(getStatus(), "auto")
	var maskedToken string
	for _, protocol := range []string{"quic", "auto", "http2"} {
		status := readStatus(http.MethodPost, UpdateCloudflaredConfig, map[string]any{"protocol": protocol, "token": token})
		assertProtocol(status, protocol)
		assertProtocol(getStatus(), protocol)
		if !status.HasToken || status.MaskedToken == "" {
			t.Fatal("expected a masked saved token")
		}
		maskedToken = status.MaskedToken
	}
	assertProtocol(readStatus(http.MethodPost, UpdateCloudflaredConfig, map[string]any{"enabled": true}), "http2")

	for name, handler := range map[string]gin.HandlerFunc{"save": UpdateCloudflaredConfig, "start": StartCloudflared} {
		t.Run(name, func(t *testing.T) {
			for _, protocol := range []string{"", "--token"} {
				response := performJSONRequest(t, handler, http.MethodPost, map[string]any{"protocol": protocol, "token": "replacement-token"})
				var result utils.Response
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if result.Code != utils.ERROR || result.I18nKey != "settings.cloudflareTunnel.messages.invalidProtocol" {
					t.Fatalf("invalid protocol %q returned code %d, key %q", protocol, result.Code, result.I18nKey)
				}
			}
		})
	}
	status := getStatus()
	assertProtocol(status, "http2")
	if !status.Enabled || status.MaskedToken != maskedToken || status.Running || status.Retrying {
		t.Fatalf("invalid input changed Cloudflare Tunnel settings or started the connector: %+v", status)
	}
}
