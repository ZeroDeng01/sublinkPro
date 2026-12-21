package unlock

import (
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sublink/models"
)

// Netflix title pages reach ~970 KB with requestCountry around the 680 KB
// mark; a smaller limit truncates the region before it can be parsed.
const netflixProbeBodyLimit = 2 * 1024 * 1024

// Region extraction patterns, in priority order. Each one is anchored inside a
// single {...} object so it never spans into the unrelated locale objects
// ("id":"en") that precede requestCountry in the page.
var netflixRegionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`"requestCountry"\s*:\s*\{[^{}]*"id"\s*:\s*"([A-Za-z]{2})"`),
	regexp.MustCompile(`"geo"\s*:\s*\{[^{}]*"country"\s*:\s*"([A-Za-z]{2})"`),
	// The unanchored fallback only accepts uppercase two-letter ISO codes so the
	// locale entries ("id":"en") are never mistaken for a country.
	regexp.MustCompile(`\{[^{}]*"id"\s*:\s*"([A-Z]{2})"[^{}]*"countryName"\s*:\s*"[^"]*"`),
}

// Netflix localises paths as /jp-en/title/... or /us/title/...; the locale
// prefix before the first dash is the request country.
var netflixPathRegionPattern = regexp.MustCompile(`(?i)^([a-z]{2})(?:-[a-z]{2,3})?$`)

// netflixTitleMarkers are positive signs that a 2xx body is a real title page
// rather than an empty shell, a login form or an interstitial.
var netflixTitleMarkers = []string{`property="og:video"`, `data-uia="episodes"`, "playablevideo", "requestcountry", `"countryname":`}

type netflixUnlockChecker struct{}

func (netflixUnlockChecker) Key() string { return models.UnlockProviderNetflix }

func (netflixUnlockChecker) Aliases() []string { return []string{"netflix"} }

func (netflixUnlockChecker) Meta() models.UnlockProviderMeta {
	return models.UnlockProviderMeta{Value: models.UnlockProviderNetflix, Label: "Netflix", Description: "检测是否支持完整区服或仅 Originals", Category: "streaming"}
}

func (netflixUnlockChecker) RenameVariableMeta() models.UnlockRenameVariableMeta {
	return models.UnlockRenameVariableMeta{Provider: models.UnlockProviderNetflix}
}

func (netflixUnlockChecker) Check(runtime UnlockRuntime) models.UnlockProviderResult {
	primary, err := fetchUnlockProbeWithBodyLimit(runtime, "https://www.netflix.com/title/81280792", netflixHeaders(), netflixProbeBodyLimit)
	if err != nil {
		return models.UnlockProviderResult{Provider: models.UnlockProviderNetflix, Status: models.UnlockStatusError, Reason: err.Error()}
	}
	fallback, fallbackErr := fetchUnlockProbeWithBodyLimit(runtime, "https://www.netflix.com/title/70143836", netflixHeaders(), netflixProbeBodyLimit)
	if fallbackErr != nil {
		return models.UnlockProviderResult{Provider: models.UnlockProviderNetflix, Status: models.UnlockStatusError, Reason: fallbackErr.Error()}
	}
	return evaluateNetflixUnlockProbe(primary, fallback)
}

func evaluateNetflixUnlockProbe(primary *unlockHTTPResponse, fallback *unlockHTTPResponse) models.UnlockProviderResult {
	if strings.Contains(primary.Body, "nsez-403") || strings.Contains(primary.FinalURL, "nsez-403") || strings.Contains(fallback.Body, "nsez-403") || strings.Contains(fallback.FinalURL, "nsez-403") {
		return models.UnlockProviderResult{Provider: models.UnlockProviderNetflix, Status: models.UnlockStatusRestricted, Reason: "nsez_403"}
	}
	// A failed probe (403, 5xx, ...) carries no verdict and must be decided
	// before any body inspection: error pages can echo "oh no!" too.
	if isNetflixProbeFailed(primary) || isNetflixProbeFailed(fallback) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderNetflix, Status: models.UnlockStatusRestricted, Reason: fmt.Sprintf("status_%d_%d", primary.StatusCode, fallback.StatusCode)}
	}
	primaryBlocked, fallbackBlocked := isNetflixPageBlocked(primary), isNetflixPageBlocked(fallback)
	if primaryBlocked && fallbackBlocked {
		region := extractNetflixRegion(primary)
		if region == "" {
			region = extractNetflixRegion(fallback)
		}
		return models.UnlockProviderResult{Provider: models.UnlockProviderNetflix, Status: models.UnlockStatusPartial, Region: region, Detail: "originals_only"}
	}
	region := extractNetflixRegion(primary)
	if region == "" {
		region = extractNetflixRegion(fallback)
	}
	if isNetflixTitleAvailable(primary) || isNetflixTitleAvailable(fallback) {
		return models.UnlockProviderResult{Provider: models.UnlockProviderNetflix, Status: models.UnlockStatusAvailable, Region: region}
	}
	return models.UnlockProviderResult{Provider: models.UnlockProviderNetflix, Status: models.UnlockStatusUnknown, Region: region, Reason: "page_marker_missing"}
}

// isNetflixPageBlocked reports whether a title page hides the title from the
// current region: Netflix answers 404 or renders "oh no!" for a non-Original
// that is not offered to the requesting country.
func isNetflixPageBlocked(resp *unlockHTTPResponse) bool {
	if resp.StatusCode == http.StatusNotFound {
		return true
	}
	return resp.StatusCode >= 200 && resp.StatusCode < 300 && strings.Contains(resp.Body, "oh no!")
}

// isNetflixTitleAvailable positively confirms a playable title page: a 2xx
// response that stayed on netflix.com under /title/ and renders title markers.
// Empty shells, the login redirect and exhausted 3xx hops fail this check.
func isNetflixTitleAvailable(resp *unlockHTTPResponse) bool {
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || strings.Contains(resp.Body, "oh no!") {
		return false
	}
	if resp.FinalURL != "" {
		parsed, err := url.Parse(resp.FinalURL)
		if err != nil {
			return false
		}
		if !isNetflixHost(parsed.Hostname()) || !strings.Contains(strings.ToLower(parsed.Path), "/title/") {
			return false
		}
	}
	return containsAny(resp.Body, netflixTitleMarkers)
}

func isNetflixHost(hostname string) bool {
	host := strings.ToLower(hostname)
	return host == "netflix.com" || strings.HasSuffix(host, ".netflix.com")
}

// isNetflixProbeFailed reports whether the probe itself failed (403, 5xx, ...)
// without conveying a region verdict. A single 404 next to a healthy page is
// not a failure: it is the originals-only signal handled above.
func isNetflixProbeFailed(resp *unlockHTTPResponse) bool {
	return resp.StatusCode >= http.StatusBadRequest && resp.StatusCode != http.StatusNotFound
}

func netflixHeaders() map[string]string {
	return map[string]string{"Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,image/apng,*/*;q=0.8,application/signed-exchange;v=b3;q=0.7"}
}

func extractNetflixRegion(resp *unlockHTTPResponse) string {
	for _, pattern := range netflixRegionPatterns {
		if matches := pattern.FindStringSubmatch(resp.RawBody); len(matches) >= 2 {
			return strings.ToUpper(strings.TrimSpace(matches[1]))
		}
	}
	parsed, err := url.Parse(resp.FinalURL)
	if err != nil || !isNetflixHost(parsed.Hostname()) {
		return ""
	}
	// Only a /<locale>/title/... segment yields a region; other paths such as
	// /my-list or /tv-shows would otherwise be read as country codes.
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || !strings.EqualFold(parts[1], "title") {
		return ""
	}
	if !netflixPathRegionPattern.MatchString(parts[0]) {
		return ""
	}
	return strings.ToUpper(strings.SplitN(parts[0], "-", 2)[0])
}

func init() {
	RegisterUnlockChecker(netflixUnlockChecker{})
}
