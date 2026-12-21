package unlock

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sublink/models"
)

var youtubePremiumRegionPattern = regexp.MustCompile(`(?i)"INNERTUBE_CONTEXT_GL"\s*:\s*"([^"]+)"`)
var youtubePremiumContentRegionPattern = regexp.MustCompile(`(?i)"contentRegion"\s*:\s*"([A-Za-z]{2})"`)

// The premium page is now ~1 MB with the ad-free marker near the 887 KB mark;
// keep headroom so the tail of the document is not truncated.
const youtubePremiumProbeBodyLimit = 2 * 1024 * 1024
const youtubePremiumCookie = "YSC=FSCWhKo2Zgw; VISITOR_PRIVACY_METADATA=CgJERRIEEgAgYQ%3D%3D; PREF=f7=4000; __Secure-YEC=CgtRWTBGTFExeV9Iayjele2yBjIKCgJERRIEEgAgYQ%3D%3D; SOCS=CAISOAgDEitib3FfaWRlbnRpZnlmcm9udGVuZHVpc2VydmVyXzIwMjQwNTI2LjAxX3AwGgV6aC1DTiACGgYIgMnpsgY; VISITOR_INFO1_LIVE=Di84mAIbgKY; __Secure-BUCKET=CGQ"

type youTubePremiumUnlockChecker struct{}

func (youTubePremiumUnlockChecker) Key() string { return models.UnlockProviderYouTube }

func (youTubePremiumUnlockChecker) Aliases() []string {
	return []string{"youtube", "youtube_premium", "ytpremium", "youtubepremium"}
}

func (youTubePremiumUnlockChecker) Meta() models.UnlockProviderMeta {
	return models.UnlockProviderMeta{Value: models.UnlockProviderYouTube, Label: "YouTube Premium", Description: "检测 YouTube Premium 是否属于支持地区", Category: "streaming"}
}

func (youTubePremiumUnlockChecker) RenameVariableMeta() models.UnlockRenameVariableMeta {
	return models.UnlockRenameVariableMeta{Provider: models.UnlockProviderYouTube}
}

func (youTubePremiumUnlockChecker) Check(runtime UnlockRuntime) models.UnlockProviderResult {
	resp, err := fetchUnlockProbeWithBodyLimit(runtime, "https://www.youtube.com/premium", map[string]string{"Cookie": youtubePremiumCookie}, youtubePremiumProbeBodyLimit)
	if err != nil {
		return models.UnlockProviderResult{Provider: models.UnlockProviderYouTube, Status: models.UnlockStatusError, Region: runtime.LandingCountry, Reason: err.Error()}
	}
	return evaluateYouTubePremiumUnlockProbe(runtime, resp)
}

func evaluateYouTubePremiumUnlockProbe(runtime UnlockRuntime, resp *unlockHTTPResponse) models.UnlockProviderResult {
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		if isYouTubeConsentURL(resp.FinalURL) {
			return models.UnlockProviderResult{Provider: models.UnlockProviderYouTube, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: "consent_required"}
		}
		if strings.Contains(resp.Body, "www.google.cn") {
			return models.UnlockProviderResult{Provider: models.UnlockProviderYouTube, Status: models.UnlockStatusRestricted, Region: "CN", Reason: "google_cn"}
		}
		if strings.Contains(resp.Body, "premium is not available in your country") {
			return models.UnlockProviderResult{Provider: models.UnlockProviderYouTube, Status: models.UnlockStatusUnsupported, Region: runtime.LandingCountry, Reason: "unsupported_country"}
		}
		region := extractYouTubePremiumRegion(resp.RawBody)
		if strings.Contains(resp.Body, "ad-free") {
			if region == "" {
				region = runtime.LandingCountry
			}
			return models.UnlockProviderResult{Provider: models.UnlockProviderYouTube, Status: models.UnlockStatusAvailable, Region: region}
		}
		return models.UnlockProviderResult{Provider: models.UnlockProviderYouTube, Status: models.UnlockStatusUnknown, Region: region, Reason: "page_marker_missing"}
	}
	return models.UnlockProviderResult{Provider: models.UnlockProviderYouTube, Status: models.UnlockStatusUnknown, Region: runtime.LandingCountry, Reason: fmt.Sprintf("status_%d", resp.StatusCode)}
}

func extractYouTubePremiumRegion(body string) string {
	for _, pattern := range []*regexp.Regexp{youtubePremiumRegionPattern, youtubePremiumContentRegionPattern} {
		if matches := pattern.FindStringSubmatch(body); len(matches) >= 2 {
			return strings.ToUpper(strings.TrimSpace(matches[1]))
		}
	}
	return ""
}

// isYouTubeConsentURL reports whether the probe landed on the EU consent
// interstitial instead of the premium page.
func isYouTubeConsentURL(finalURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(finalURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "consent.youtube.com" || host == "consent.google.com"
}

func init() {
	RegisterUnlockChecker(youTubePremiumUnlockChecker{})
}
