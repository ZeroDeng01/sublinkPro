package unlock

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sublink/models"
)

func TestEvaluateYouTubePremiumUnlockProbe(t *testing.T) {
	runtime := UnlockRuntime{LandingCountry: "US"}
	tests := []struct {
		name       string
		resp       *unlockHTTPResponse
		wantStatus string
		wantRegion string
		wantReason string
	}{
		{name: "cn redirect", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", "https://www.google.cn"), wantStatus: models.UnlockStatusRestricted, wantRegion: "CN", wantReason: "google_cn"},
		{name: "not available", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", "Premium is not available in your country"), wantStatus: models.UnlockStatusUnsupported, wantRegion: "US", wantReason: "unsupported_country"},
		// Live unsupported pages (HK/SG) still carry INNERTUBE_CONTEXT_GL:"US" because
		// the fallback context defaults to US; the unsupported check must win.
		{name: "not available wins over US context fallback", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", `premium is not available in your country "INNERTUBE_CONTEXT_GL":"US" ad-free`), wantStatus: models.UnlockStatusUnsupported, wantRegion: "US", wantReason: "unsupported_country"},
		{name: "available with region", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", `"INNERTUBE_CONTEXT_GL":"JP" ad-free`), wantStatus: models.UnlockStatusAvailable, wantRegion: "JP"},
		{name: "available with contentRegion fallback", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", `"contentRegion":"tw" ad-free`), wantStatus: models.UnlockStatusAvailable, wantRegion: "TW"},
		{name: "INNERTUBE_CONTEXT_GL preferred over contentRegion", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", `"contentRegion":"KR" "INNERTUBE_CONTEXT_GL":"JP" ad-free`), wantStatus: models.UnlockStatusAvailable, wantRegion: "JP"},
		{name: "region falls back to landing country", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", `ad-free`), wantStatus: models.UnlockStatusAvailable, wantRegion: "US"},
		{name: "missing marker", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", `"INNERTUBE_CONTEXT_GL":"HK"`), wantStatus: models.UnlockStatusUnknown, wantRegion: "HK", wantReason: "page_marker_missing"},
		{name: "missing marker without region keeps empty region instead of landing country", resp: unlockTestResponse(http.StatusOK, "https://www.youtube.com/premium", `generic shell`), wantStatus: models.UnlockStatusUnknown, wantRegion: "", wantReason: "page_marker_missing"},
		{name: "consent interstitial", resp: unlockTestResponse(http.StatusOK, "https://consent.youtube.com/m?continue=https%3A%2F%2Fwww.youtube.com%2Fpremium", ""), wantStatus: models.UnlockStatusUnknown, wantRegion: "US", wantReason: "consent_required"},
		{name: "google consent interstitial", resp: unlockTestResponse(http.StatusOK, "https://consent.google.com/v?gl=DE", ""), wantStatus: models.UnlockStatusUnknown, wantRegion: "US", wantReason: "consent_required"},
		{name: "server error", resp: unlockTestResponse(http.StatusInternalServerError, "https://www.youtube.com/premium", ""), wantStatus: models.UnlockStatusUnknown, wantRegion: "US", wantReason: "status_500"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluateYouTubePremiumUnlockProbe(runtime, tt.resp)
			assertUnlockResult(t, result, models.UnlockProviderYouTube, tt.wantStatus, tt.wantRegion, tt.wantReason, "")
		})
	}
}

func TestYouTubePremiumProbeBodyLimitCoversCurrentMarkerOffset(t *testing.T) {
	if youtubePremiumProbeBodyLimit < 2*1024*1024 {
		t.Fatalf("youtubePremiumProbeBodyLimit = %d, want at least 2 MiB to cover observed 1,022,033-byte pages", youtubePremiumProbeBodyLimit)
	}
}

func TestYouTubePremiumUnlockCheckReadsMarkerBeyondLegacyLimit(t *testing.T) {
	// The live page is now ~1,022 KB with ad-free near the 887 KB mark; the
	// legacy 1 MiB limit had only ~26 KB of headroom left before truncation.
	marker := "ad-free"
	body := strings.Repeat("x", 1024*1024+64*1024) + marker
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	runtime := UnlockRuntime{Client: server.Client(), Timeout: 5 * time.Second, LandingCountry: "US"}
	resp, err := fetchUnlockProbeWithBodyLimit(runtime, server.URL, nil, youtubePremiumProbeBodyLimit)
	if err != nil {
		t.Fatalf("fetchUnlockProbeWithBodyLimit returned error: %v", err)
	}
	if !strings.Contains(resp.Body, marker) {
		t.Fatalf("probe did not read ad-free marker at offset %d", len(body)-len(marker))
	}
}
