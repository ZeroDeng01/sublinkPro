package unlock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sublink/models"
)

var openAIComplianceHeaders = map[string]string{
	"Accept":        "*/*",
	"Authorization": "Bearer null",
	"Content-Type":  "application/json",
	"Origin":        "https://platform.openai.com",
	"Referer":       "https://platform.openai.com/",
}

type openAIUnlockChecker struct{}

func (openAIUnlockChecker) Key() string { return models.UnlockProviderOpenAI }

func (openAIUnlockChecker) Aliases() []string { return []string{"openai", "chatgpt"} }

func (openAIUnlockChecker) Meta() models.UnlockProviderMeta {
	return models.UnlockProviderMeta{Value: models.UnlockProviderOpenAI, Label: "OpenAI", Description: "检测 OpenAI / ChatGPT 服务地区可访问性", Category: "ai"}
}

func (openAIUnlockChecker) RenameVariableMeta() models.UnlockRenameVariableMeta {
	return models.UnlockRenameVariableMeta{Provider: models.UnlockProviderOpenAI}
}

func (openAIUnlockChecker) Check(runtime UnlockRuntime) models.UnlockProviderResult {
	complianceResp, err := fetchUnlockProbe(runtime, "https://api.openai.com/compliance/cookie_requirements", openAIComplianceHeaders)
	if err != nil {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusError, Region: runtime.LandingCountry, Reason: err.Error()}
	}
	iosResp, err := fetchUnlockProbe(runtime, "https://ios.chat.openai.com/", map[string]string{"Accept": "*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"})
	if err != nil {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusError, Region: runtime.LandingCountry, Reason: err.Error()}
	}
	return evaluateOpenAIUnlockProbe(runtime, complianceResp, iosResp)
}

func evaluateOpenAIUnlockProbe(runtime UnlockRuntime, complianceResp *unlockHTTPResponse, iosResp *unlockHTTPResponse) models.UnlockProviderResult {
	complianceCountryBlocked := isOpenAICountryBlocked(complianceResp)
	iosCountryBlocked := isOpenAICountryBlocked(iosResp)
	iosBlocked := iosCountryBlocked || isOpenAIMobileBlocked(iosResp)

	// Both endpoints rejecting the region is a hard block, even when they also
	// report a data-center or WAF failure (the ios endpoint does so with 403).
	if complianceCountryBlocked && (iosBlocked || !isOpenAISuccess(iosResp)) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "unsupported_country"}
	}
	if complianceCountryBlocked {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusPartial, Region: runtime.LandingCountry, Detail: "mobile_app_only"}
	}
	if iosCountryBlocked {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "unsupported_country"}
	}

	// The compliance endpoint is the web signal; a challenge or server error
	// there says nothing about availability and must not read as Available.
	// A plain compliance 403 without the ios endpoint confirming a healthy
	// mobile session is a hard block; a healthy ios page keeps the web-only
	// severity ordering consistent with unsupported_country -> mobile_app_only.
	if complianceResp.StatusCode == http.StatusForbidden && !isCloudflareChallenge(complianceResp) {
		if iosBlocked || !isOpenAISuccess(iosResp) {
			return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "status_403"}
		}
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "status_403_200"}
	}
	if !isOpenAISuccess(complianceResp) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: openAIProbeReason(complianceResp, iosResp)}
	}
	if iosBlocked {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusPartial, Region: runtime.LandingCountry, Detail: "web_only"}
	}
	if !isOpenAISuccess(iosResp) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: openAIProbeReason(complianceResp, iosResp)}
	}
	return models.UnlockProviderResult{Provider: models.UnlockProviderOpenAI, Status: models.UnlockStatusAvailable, Region: runtime.LandingCountry}
}

// isOpenAISuccess reports whether the endpoint answered with a real 2xx/3xx
// page rather than a WAF challenge or an error status.
func isOpenAISuccess(resp *unlockHTTPResponse) bool {
	return resp.StatusCode >= 200 && resp.StatusCode < 400 && !isCloudflareChallenge(resp)
}

func isOpenAICountryBlocked(resp *unlockHTTPResponse) bool {
	return strings.Contains(resp.Body, "unsupported_country") || resp.StatusCode == http.StatusUnavailableForLegalReasons
}

// isOpenAIMobileBlocked reports whether the ios endpoint refused the client as
// a VPN/data-center exit (a vpn marker, or a 401/403 carrying a "type":"dc"
// cf_details payload). The web product is still usable from such exits.
func isOpenAIMobileBlocked(resp *unlockHTTPResponse) bool {
	// A challenge page carries random base64 that can happen to contain "vpn";
	// it is a WAF verdict, never a mobile block.
	if isCloudflareChallenge(resp) {
		return false
	}
	if strings.Contains(resp.Body, "vpn") {
		return true
	}
	if resp.StatusCode != http.StatusForbidden && resp.StatusCode != http.StatusUnauthorized {
		return false
	}
	var payload struct {
		Type      string `json:"type"`
		CFDetails string `json:"cf_details"`
	}
	if json.Unmarshal([]byte(resp.RawBody), &payload) == nil {
		return strings.EqualFold(strings.TrimSpace(payload.Type), "dc") && strings.TrimSpace(payload.CFDetails) != ""
	}
	return false
}

func openAIProbeReason(complianceResp *unlockHTTPResponse, iosResp *unlockHTTPResponse) string {
	if isCloudflareChallenge(complianceResp) || isCloudflareChallenge(iosResp) {
		return "cloudflare_challenge"
	}
	return fmt.Sprintf("status_%d_%d", complianceResp.StatusCode, iosResp.StatusCode)
}

func init() {
	RegisterUnlockChecker(openAIUnlockChecker{})
}
