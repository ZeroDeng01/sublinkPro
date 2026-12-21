package unlock

import (
	"net/http"
	"testing"

	"sublink/models"
)

func TestEvaluateOpenAIUnlockProbe(t *testing.T) {
	runtime := UnlockRuntime{LandingCountry: "US"}
	dcBody := `{"cf_details":"Request is not allowed. Please try again later.","type":"dc"}`
	unsupportedBody := `{"error":{"code":"unsupported_country_region_territory","message":"Unsupported country"}}`
	challenge := `<!DOCTYPE html><html><head><title>Just a moment...</title></head></html>`

	tests := []struct {
		name       string
		compliance *unlockHTTPResponse
		ios        *unlockHTTPResponse
		wantStatus string
		wantReason string
		wantDetail string
	}{
		{name: "available", compliance: unlockTestResponse(http.StatusOK, "", ""), ios: unlockTestResponse(http.StatusOK, "", ""), wantStatus: models.UnlockStatusAvailable},
		{name: "blocked both", compliance: unlockTestResponse(http.StatusOK, "", "unsupported_country"), ios: unlockTestResponse(http.StatusOK, "", "VPN"), wantStatus: models.UnlockStatusRestricted, wantReason: "unsupported_country"},
		{name: "web only", compliance: unlockTestResponse(http.StatusOK, "", ""), ios: unlockTestResponse(http.StatusOK, "", "VPN"), wantStatus: models.UnlockStatusPartial, wantDetail: "web_only"},
		{name: "mobile app only", compliance: unlockTestResponse(http.StatusOK, "", "unsupported_country"), ios: unlockTestResponse(http.StatusOK, "", ""), wantStatus: models.UnlockStatusPartial, wantDetail: "mobile_app_only"},
		{name: "double 403 unsupported country is restricted, not mobile app only", compliance: unlockTestResponse(http.StatusForbidden, "", unsupportedBody), ios: unlockTestResponse(http.StatusForbidden, "", unsupportedBody), wantStatus: models.UnlockStatusRestricted, wantReason: "unsupported_country"},
		{name: "compliance unsupported with ios 403 is restricted", compliance: unlockTestResponse(http.StatusOK, "", unsupportedBody), ios: unlockTestResponse(http.StatusForbidden, "", dcBody), wantStatus: models.UnlockStatusRestricted, wantReason: "unsupported_country"},
		{name: "compliance unsupported with ios 451 is restricted", compliance: unlockTestResponse(http.StatusOK, "", unsupportedBody), ios: unlockTestResponse(http.StatusUnavailableForLegalReasons, "", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "unsupported_country"},
		{name: "ios unsupported country alone is restricted", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: unlockTestResponse(http.StatusForbidden, "", unsupportedBody), wantStatus: models.UnlockStatusRestricted, wantReason: "unsupported_country"},
		{name: "generic ios device challenge on clean compliance is available", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: unlockTestResponse(http.StatusForbidden, "", dcBody), wantStatus: models.UnlockStatusAvailable},
		{name: "generic ios device challenge unauthorized on clean compliance is available", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: unlockTestResponse(http.StatusUnauthorized, "", dcBody), wantStatus: models.UnlockStatusAvailable},
		{name: "ios device challenge with spaced json on clean compliance is available", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":true}`), ios: unlockTestResponse(http.StatusForbidden, "", `{ "cf_details": "Request is not allowed.", "type": "dc" }`), wantStatus: models.UnlockStatusAvailable},
		{name: "ios disallowed isp code 1 is web only", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: unlockTestResponse(http.StatusForbidden, "", `{"cf_details":"Something went wrong. (1)","type":"dc"}`), wantStatus: models.UnlockStatusPartial, wantDetail: "web_only"},
		{name: "ios disallowed isp code 2 is web only", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: unlockTestResponse(http.StatusForbidden, "", `{"cf_details":"Something went wrong. (2)","type":"dc"}`), wantStatus: models.UnlockStatusPartial, wantDetail: "web_only"},
		{name: "ios disallowed isp keyword is web only", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: unlockTestResponse(http.StatusForbidden, "", `{"cf_details":"Disallowed ISP","type":"dc"}`), wantStatus: models.UnlockStatusPartial, wantDetail: "web_only"},
		{name: "dc type without cf_details is not a device challenge", compliance: unlockTestResponse(http.StatusOK, "", ""), ios: unlockTestResponse(http.StatusForbidden, "", `{"type":"dc"}`), wantStatus: models.UnlockStatusUnknown, wantReason: "status_200_403"},
		{name: "non-dc json type with cf_details is not a device challenge", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: unlockTestResponse(http.StatusForbidden, "", `{"cf_details":"Request is not allowed.","type":"other"}`), wantStatus: models.UnlockStatusUnknown, wantReason: "status_200_403"},
		{name: "ios cf-mitigated header overrides dc json payload", compliance: unlockTestResponse(http.StatusOK, "", `{"cookie_consent_required":false}`), ios: &unlockHTTPResponse{StatusCode: http.StatusForbidden, Header: http.Header{"Cf-Mitigated": []string{"challenge"}}, Body: dcBody, RawBody: dcBody}, wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "compliance plain 403 next to healthy ios 200 is unknown, not restricted", compliance: unlockTestResponse(http.StatusForbidden, "", ""), ios: unlockTestResponse(http.StatusOK, "", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "status_403_200"},
		{name: "compliance plain 403 next to ios device challenge is restricted", compliance: unlockTestResponse(http.StatusForbidden, "", ""), ios: unlockTestResponse(http.StatusForbidden, "", dcBody), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403"},
		{name: "compliance plain 403 next to ios 500 is restricted", compliance: unlockTestResponse(http.StatusForbidden, "", ""), ios: unlockTestResponse(http.StatusInternalServerError, "", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403"},
		{name: "compliance plain 403 next to ios vpn marker is restricted", compliance: unlockTestResponse(http.StatusForbidden, "", ""), ios: unlockTestResponse(http.StatusOK, "", "VPN"), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403"},
		{name: "ios cloudflare challenge containing random vpn text is not a mobile block", compliance: unlockTestResponse(http.StatusOK, "", ""), ios: unlockTestResponse(http.StatusForbidden, "", `<title>Just a moment...</title><script src="/cdn-cgi/challenge-platform/h/b/orchestrate/jsch/v1"></script>vpnZQ==`), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "compliance cloudflare 403 is not available", compliance: unlockTestResponse(http.StatusForbidden, "", challenge), ios: unlockTestResponse(http.StatusOK, "", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "compliance server error is not available", compliance: unlockTestResponse(http.StatusInternalServerError, "", ""), ios: unlockTestResponse(http.StatusOK, "", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "status_500_200"},
		{name: "compliance rate limited is not available", compliance: unlockTestResponse(http.StatusTooManyRequests, "", ""), ios: unlockTestResponse(http.StatusOK, "", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "status_429_200"},
		{name: "ios server error is not available", compliance: unlockTestResponse(http.StatusOK, "", ""), ios: unlockTestResponse(http.StatusBadGateway, "", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "status_200_502"},
		{name: "ios cloudflare 403 is not available", compliance: unlockTestResponse(http.StatusOK, "", ""), ios: unlockTestResponse(http.StatusForbidden, "", challenge), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluateOpenAIUnlockProbe(runtime, tt.compliance, tt.ios)
			assertUnlockResult(t, result, models.UnlockProviderOpenAI, tt.wantStatus, runtime.LandingCountry, tt.wantReason, tt.wantDetail)
		})
	}
}

func TestIsCloudflareChallenge(t *testing.T) {
	tests := []struct {
		name       string
		resp       *unlockHTTPResponse
		challenged bool
	}{
		{name: "cf-mitigated header", resp: &unlockHTTPResponse{Header: http.Header{"Cf-Mitigated": []string{"challenge"}}}, challenged: true},
		{name: "just a moment body", resp: unlockTestResponse(http.StatusForbidden, "", "<title>Just a moment...</title>"), challenged: true},
		{name: "cf-chl body", resp: unlockTestResponse(http.StatusForbidden, "", `<script src="/cdn-cgi/challenge-platform/cf-chl/main.js"></script>`), challenged: true},
		{name: "checking your browser body", resp: unlockTestResponse(http.StatusForbidden, "", "Checking your browser before accessing"), challenged: true},
		{name: "orchestrate chl page body", resp: unlockTestResponse(http.StatusForbidden, "", `<script src="/cdn-cgi/challenge-platform/h/b/orchestrate/chl_page/v1"></script>`), challenged: true},
		{name: "cf_chl_opt body", resp: unlockTestResponse(http.StatusForbidden, "", `window._cf_chl_opt={cvId:'3'};`), challenged: true},
		{name: "passive jsd detector script on a 200 page is not a challenge", resp: unlockTestResponse(http.StatusOK, "", `<script src="/cdn-cgi/challenge-platform/scripts/jsd/main.js" defer></script>`), challenged: false},
		{name: "plain json body", resp: unlockTestResponse(http.StatusForbidden, "", `{"type":"dc"}`), challenged: false},
		{name: "empty response", resp: unlockTestResponse(http.StatusOK, "", ""), challenged: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isCloudflareChallenge(tt.resp); got != tt.challenged {
				t.Fatalf("isCloudflareChallenge() = %v, want %v", got, tt.challenged)
			}
		})
	}
}
