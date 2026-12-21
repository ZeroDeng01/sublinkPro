package unlock

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sublink/models"
)

func TestEvaluateNetflixUnlockProbe(t *testing.T) {
	const titlePage = `<meta property="og:video"> <div data-uia="episodes">`

	tests := []struct {
		name       string
		primary    *unlockHTTPResponse
		fallback   *unlockHTTPResponse
		wantStatus string
		wantRegion string
		wantReason string
		wantDetail string
	}{
		{name: "available", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/us/title/81280792", `{"requestCountry":{"id":"US"}} `+titlePage), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", "Oh no!"), wantStatus: models.UnlockStatusAvailable, wantRegion: "US"},
		{name: "available with region read from fallback title page", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", "Oh no!"), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/jp/title/70143836", titlePage), wantStatus: models.UnlockStatusAvailable, wantRegion: "JP"},
		{name: "originals only", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", "Oh no!"), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", "Oh no!"), wantStatus: models.UnlockStatusPartial, wantDetail: "originals_only"},
		{name: "primary 404 next to fallback 200 oh no is originals only", primary: unlockTestResponse(http.StatusNotFound, "https://www.netflix.com/title/81280792", ""), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", "Oh no!"), wantStatus: models.UnlockStatusPartial, wantDetail: "originals_only"},
		{name: "nsez restricted", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/nsez-403", titlePage), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", titlePage), wantStatus: models.UnlockStatusRestricted, wantReason: "nsez_403"},
		{name: "http restricted", primary: unlockTestResponse(http.StatusForbidden, "", ""), fallback: unlockTestResponse(http.StatusOK, "", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403_200"},
		{name: "double 500 error pages containing oh no are a failed probe, not originals only", primary: unlockTestResponse(http.StatusInternalServerError, "https://www.netflix.com/title/81280792", "Oh no!"), fallback: unlockTestResponse(http.StatusInternalServerError, "https://www.netflix.com/title/70143836", "Oh no!"), wantStatus: models.UnlockStatusRestricted, wantReason: "status_500_500"},
		{name: "originals only via double 404 with region from primary", primary: unlockTestResponse(http.StatusNotFound, "https://www.netflix.com/jp-en/title/81280792", ""), fallback: unlockTestResponse(http.StatusNotFound, "https://www.netflix.com/jp/title/70143836", ""), wantStatus: models.UnlockStatusPartial, wantRegion: "JP", wantDetail: "originals_only"},
		{name: "originals only via double 404 with region from fallback", primary: unlockTestResponse(http.StatusNotFound, "https://www.netflix.com/title/81280792", ""), fallback: unlockTestResponse(http.StatusNotFound, "https://www.netflix.com/kr-en/title/70143836", ""), wantStatus: models.UnlockStatusPartial, wantRegion: "KR", wantDetail: "originals_only"},
		{name: "404 next to healthy page is available, not an error", primary: unlockTestResponse(http.StatusNotFound, "https://www.netflix.com/us/title/81280792", ""), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", `"requestCountry":{"id":"US"} `+titlePage), wantStatus: models.UnlockStatusAvailable, wantRegion: "US"},
		{name: "404 next to 403 is a failed probe", primary: unlockTestResponse(http.StatusNotFound, "", ""), fallback: unlockTestResponse(http.StatusForbidden, "", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_404_403"},
		{name: "404 next to 500 is a failed probe", primary: unlockTestResponse(http.StatusInternalServerError, "", ""), fallback: unlockTestResponse(http.StatusNotFound, "", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_500_404"},
		{name: "single blocked page next to healthy page is available", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", titlePage), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", "Oh no!"), wantStatus: models.UnlockStatusAvailable},
		{name: "empty 200 body is not available", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", ""), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "page_marker_missing"},
		{name: "login redirect is not available", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/login", `<html>Sign In</html>`), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/login", `<meta property="og:video">`), wantStatus: models.UnlockStatusUnknown, wantReason: "page_marker_missing"},
		{name: "unrelated host echoing title markers is not available", primary: unlockTestResponse(http.StatusOK, "https://example.com/title/81280792", titlePage), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/login", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "page_marker_missing"},
		{name: "redirect hop exhausted on 302 is not available", primary: unlockTestResponse(http.StatusFound, "https://www.netflix.com/title/81280792", titlePage), fallback: unlockTestResponse(http.StatusFound, "https://www.netflix.com/login", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "page_marker_missing"},
		{name: "json body carrying only requestCountry counts as a title marker", primary: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `{"requestCountry":{"id":"US"}}`), fallback: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/70143836", `{}`), wantStatus: models.UnlockStatusAvailable, wantRegion: "US"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluateNetflixUnlockProbe(tt.primary, tt.fallback)
			assertUnlockResult(t, result, models.UnlockProviderNetflix, tt.wantStatus, tt.wantRegion, tt.wantReason, tt.wantDetail)
		})
	}
}

func TestIsNetflixTitleAvailable(t *testing.T) {
	tests := []struct {
		name          string
		resp          *unlockHTTPResponse
		wantAvailable bool
	}{
		{name: "og:video marker", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `<meta property="og:video">`), wantAvailable: true},
		{name: "episodes marker", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `<div data-uia="episodes">`), wantAvailable: true},
		{name: "playablevideo marker", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `playableVideo`), wantAvailable: true},
		{name: "compact requestCountry json", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `{"requestCountry":{"id":"US"}}`), wantAvailable: true},
		{name: "compact countryName json", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `{"id":"US","countryName":"United States"}`), wantAvailable: true},
		{name: "empty body", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", ""), wantAvailable: false},
		{name: "empty json object", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `{}`), wantAvailable: false},
		{name: "sign in page", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/login", `<html>Sign In</html>`), wantAvailable: false},
		{name: "oh no page", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `Oh no! <meta property="og:video">`), wantAvailable: false},
		{name: "not found with markers", resp: unlockTestResponse(http.StatusNotFound, "https://www.netflix.com/title/81280792", `<meta property="og:video">`), wantAvailable: false},
		{name: "browse path with markers", resp: unlockTestResponse(http.StatusOK, "https://www.netflix.com/browse", `<meta property="og:video">`), wantAvailable: false},
		{name: "third party host with markers", resp: unlockTestResponse(http.StatusOK, "https://netflix.com.example.com/title/81280792", `<meta property="og:video">`), wantAvailable: false},
		{name: "unparseable final url", resp: unlockTestResponse(http.StatusOK, "://bad url", `<meta property="og:video">`), wantAvailable: false},
		{name: "no final url only needs markers", resp: unlockTestResponse(http.StatusOK, "", `<meta property="og:video">`), wantAvailable: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isNetflixTitleAvailable(tt.resp); got != tt.wantAvailable {
				t.Fatalf("isNetflixTitleAvailable() = %v, want %v", got, tt.wantAvailable)
			}
		})
	}
}

func TestExtractNetflixRegion(t *testing.T) {
	tests := []struct {
		name       string
		response   *unlockHTTPResponse
		wantRegion string
	}{
		{
			// Regression: the old greedy pattern spanned objects and picked up
			// the locale entry ("id":"en") that precedes requestCountry.
			name:       "requestCountry wins over preceding locale object",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", `{"locales":[{"id":"en","countryName":"English"},{"id":"ja"}],"requestCountry":{"id":"US","countryName":"United States"}}`),
			wantRegion: "US",
		},
		{
			name:       "requestCountry with whitespace",
			response:   unlockTestResponse(http.StatusOK, "", `{ "requestCountry" : { "id" : "JP" , "countryName":"Japan" } }`),
			wantRegion: "JP",
		},
		{
			name:       "geo country fallback",
			response:   unlockTestResponse(http.StatusOK, "", `{"geo":{"country":"kr","city":"Seoul"}}`),
			wantRegion: "KR",
		},
		{
			name:       "simple object backwards compatibility",
			response:   unlockTestResponse(http.StatusOK, "", `{"id":"US","countryName":"United States"}`),
			wantRegion: "US",
		},
		{
			name:       "id and countryName in different objects do not match",
			response:   unlockTestResponse(http.StatusOK, "", `{"id":"zh","name":"Chinese"},{"countryName":"Hong Kong"}`),
			wantRegion: "",
		},
		{
			name:       "path region from /us/ prefix",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/us/title/81280792", ""),
			wantRegion: "US",
		},
		{
			name:       "path region from /jp-en/ locale prefix",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/jp-en/title/81280792", ""),
			wantRegion: "JP",
		},
		{
			name:       "path region from /kr-en/ locale prefix",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/kr-en/title/70143836", ""),
			wantRegion: "KR",
		},
		{
			name:       "path word title is not a region",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/title/81280792", ""),
			wantRegion: "",
		},
		{
			name:       "nested requestCountry fallback never picks locale id en",
			response:   unlockTestResponse(http.StatusOK, "", `{"locales":[{"id":"en","countryName":"English"}],"requestCountry":{"id":"US","countryName":"United States"}}`),
			wantRegion: "US",
		},
		{
			name:       "lowercase locale object alone yields no region",
			response:   unlockTestResponse(http.StatusOK, "", `{"locales":[{"id":"en","countryName":"English"}]}`),
			wantRegion: "",
		},
		{
			name:       "my-list path is not a region",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/my-list", ""),
			wantRegion: "",
		},
		{
			name:       "tv-shows path is not a region",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/tv-shows", ""),
			wantRegion: "",
		},
		{
			name:       "co-watching path is not a region",
			response:   unlockTestResponse(http.StatusOK, "https://www.netflix.com/co-watching", ""),
			wantRegion: "",
		},
		{
			name:       "locale prefix on non-netflix host yields no region",
			response:   unlockTestResponse(http.StatusOK, "https://example.com/us/title/81280792", ""),
			wantRegion: "",
		},
		{
			name:       "invalid url yields no region",
			response:   unlockTestResponse(http.StatusOK, "://bad url", ""),
			wantRegion: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractNetflixRegion(tt.response); got != tt.wantRegion {
				t.Fatalf("extractNetflixRegion() = %q, want %q", got, tt.wantRegion)
			}
		})
	}
}

func TestNetflixProbeBodyLimitCoversCurrentMarkerOffset(t *testing.T) {
	if netflixProbeBodyLimit < 2*1024*1024 {
		t.Fatalf("netflixProbeBodyLimit = %d, want at least 2 MiB to cover the observed ~968 KB pages", netflixProbeBodyLimit)
	}
}

func TestNetflixUnlockCheckReadsRequestCountryBeyondLegacyLimit(t *testing.T) {
	// requestCountry sits around the 680 KB mark on live pages; the legacy
	// 512 KiB limit cut the page off before it.
	marker := `"requestCountry":{"id":"US","countryName":"United States"}`
	body := strings.Repeat("x", 700*1024) + marker
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	runtime := UnlockRuntime{Client: server.Client(), Timeout: 5 * time.Second, LandingCountry: "US"}
	resp, err := fetchUnlockProbeWithBodyLimit(runtime, server.URL, netflixHeaders(), netflixProbeBodyLimit)
	if err != nil {
		t.Fatalf("fetchUnlockProbeWithBodyLimit returned error: %v", err)
	}
	if got := extractNetflixRegion(resp); got != "US" {
		t.Fatalf("extractNetflixRegion() = %q, want US read from beyond 512 KiB", got)
	}
}
