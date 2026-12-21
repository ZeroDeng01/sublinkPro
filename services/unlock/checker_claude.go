package unlock

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sublink/models"
)

const claudeAppUnavailablePath = "/app-unavailable-in-region"

var claudeAPIProbeHeaders = map[string]string{
	"Accept":            "application/json",
	"anthropic-version": "2023-06-01",
}

type claudeUnlockChecker struct{}

func (claudeUnlockChecker) Key() string { return models.UnlockProviderClaude }

func (claudeUnlockChecker) Aliases() []string { return []string{"claude"} }

func (claudeUnlockChecker) Meta() models.UnlockProviderMeta {
	return models.UnlockProviderMeta{Value: models.UnlockProviderClaude, Label: "Claude", Description: "检测 Anthropic Claude 服务地区可访问性", Category: "ai"}
}

func (claudeUnlockChecker) RenameVariableMeta() models.UnlockRenameVariableMeta {
	return models.UnlockRenameVariableMeta{Provider: models.UnlockProviderClaude}
}

func (claudeUnlockChecker) Check(runtime UnlockRuntime) models.UnlockProviderResult {
	resp, err := fetchUnlockProbe(runtime, "https://claude.ai/", nil)
	if err != nil {
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusError, Region: runtime.LandingCountry, Reason: err.Error()}
	}
	result := evaluateClaudeUnlockProbe(runtime, resp)
	if result.Reason != "cloudflare_challenge" {
		return result
	}
	// The web frontend answers supported regions with a Cloudflare TLS-fingerprint
	// challenge. The API endpoint has no challenge and still encodes the regional
	// verdict (401 for supported regions, 403/451 for blocked ones).
	apiResp, err := fetchUnlockProbe(runtime, "https://api.anthropic.com/v1/models", claudeAPIProbeHeaders)
	if err != nil {
		return result
	}
	return evaluateClaudeAPIProbe(runtime, apiResp)
}

func evaluateClaudeUnlockProbe(runtime UnlockRuntime, resp *unlockHTTPResponse) models.UnlockProviderResult {
	if isClaudeAppUnavailable(resp.FinalURL) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "app_unavailable_in_region"}
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		// Redirect hops are followed automatically; a 3xx that reaches us means the
		// hop budget ran out. Only the unavailable redirect is a verdict.
		if isClaudeAppUnavailable(resp.Header.Get("Location")) {
			return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "app_unavailable_in_region"}
		}
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "unexpected_final_url", Detail: resp.FinalURL}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons {
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "status_451"}
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		if isCloudflareChallenge(resp) {
			return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "cloudflare_challenge"}
		}
		if isClaudeLandingURL(resp.FinalURL) {
			return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusAvailable, Region: runtime.LandingCountry}
		}
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "unexpected_final_url", Detail: resp.FinalURL}
	}
	if resp.StatusCode == http.StatusForbidden {
		if isCloudflareChallenge(resp) {
			return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "cloudflare_challenge"}
		}
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "status_403"}
	}
	return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: fmt.Sprintf("status_%d", resp.StatusCode)}
}

// evaluateClaudeAPIProbe maps the api.anthropic.com/v1/models answer to a
// regional verdict. An unauthenticated call is expected to fail with 401 on a
// supported region; 403 or 451 means the region is not served. Anything else
// (gateway HTML, challenge page) is inconclusive.
func evaluateClaudeAPIProbe(runtime UnlockRuntime, resp *unlockHTTPResponse) models.UnlockProviderResult {
	if isCloudflareChallenge(resp) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "cloudflare_challenge"}
	}
	if resp.StatusCode == http.StatusUnauthorized && strings.Contains(resp.Body, "authentication_error") {
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusAvailable, Region: runtime.LandingCountry}
	}
	if resp.StatusCode == http.StatusForbidden && isClaudeAPIRegionBlock(resp.RawBody) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "status_403"}
	}
	if resp.StatusCode == http.StatusUnavailableForLegalReasons {
		return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusRestricted, Region: runtime.LandingCountry, Reason: "status_451"}
	}
	return models.UnlockProviderResult{Provider: models.UnlockProviderClaude, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "cloudflare_challenge"}
}

// isClaudeAPIRegionBlock reports whether a 403 body is Anthropic's regional
// refusal rather than an unrelated gateway "403 Forbidden" page.
func isClaudeAPIRegionBlock(rawBody string) bool {
	if strings.Contains(strings.ToLower(rawBody), "request not allowed") || strings.Contains(strings.ToLower(rawBody), "unsupported_country") {
		return true
	}
	var payload struct {
		Error struct {
			Type string `json:"type"`
		} `json:"error"`
	}
	return json.Unmarshal([]byte(rawBody), &payload) == nil && payload.Error.Type == "forbidden"
}

func isClaudeAppUnavailable(location string) bool {
	parsed, err := url.Parse(strings.TrimSpace(location))
	if err != nil {
		return false
	}
	switch strings.ToLower(parsed.Hostname()) {
	case "claude.com", "www.claude.com", "claude.ai", "www.claude.ai", "anthropic.com", "www.anthropic.com":
	default:
		return false
	}
	path := strings.TrimRight(strings.ToLower(parsed.Path), "/")
	return path == claudeAppUnavailablePath || strings.HasSuffix(path, claudeAppUnavailablePath)
}

func isClaudeLandingURL(finalURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(finalURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host != "claude.ai" && host != "www.claude.ai" {
		return false
	}
	if parsed.Query().Has("error") || strings.Contains(strings.ToLower(parsed.RawQuery), "unavailable") {
		return false
	}
	path := strings.TrimRight(strings.ToLower(parsed.Path), "/")
	return path == "" || path == "/login"
}

func init() {
	RegisterUnlockChecker(claudeUnlockChecker{})
}
