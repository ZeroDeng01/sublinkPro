package unlock

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sublink/models"
)

func TestEvaluateGeminiUnlockProbe(t *testing.T) {
	runtime := UnlockRuntime{LandingCountry: "JP"}

	tests := []struct {
		name       string
		response   *unlockHTTPResponse
		wantStatus string
		wantReason string
	}{
		{
			name:       "current experiment 45617354 true (escaped in inline JS)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix \"45617354\":true suffix`},
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "current experiment 45617354 true (unescaped JSON)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix "45617354":true suffix`},
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "current experiment 45617354 true (legacy WIZ array)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix 45617354,null,true suffix`},
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "current experiment 45617354 true (JSON with space)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix "45617354": true suffix`},
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "current experiment 45617354 false (escaped)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix \"45617354\":false suffix`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "current experiment 45617354 false (unescaped)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix "45617354":false suffix`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "current experiment 45617354 false (legacy WIZ array)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix 45617354,null,false suffix`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "current experiment 45617354 false (JSON with space)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix "45617354": false suffix`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "legacy experiment 45631641 true consulted only when current flag is absent",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix \"45631641\":true suffix`},
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "legacy experiment 45631641 false consulted only when current flag is absent",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix "45631641":false suffix`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "legacy experiment 45631641 false (legacy WIZ array)",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix 45631641,null,false suffix`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "active gating flag 45617354:false outranks graduated legacy 45631641:true",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix "45617354":false ... "45631641":true suffix`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "active gating flag 45617354:true outranks stale legacy 45631641:false",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `prefix "45617354":true ... "45631641":false suffix`},
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "explicit restriction notice outranks experiment flags",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: `"45617354":true gemini isn't available in your country`},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "restricted body",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: "gemini isn't available in your country"},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "region fallback: supported region on genuine Gemini page",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `<title>Gemini</title> bardchatui ,2,1,200,"USA" tail`),
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "region fallback: supported region JP with escaped quotes in inline JS",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `bardchatui ,2,1,200,\"JPN\" tail`),
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "region fallback: unsupported region HKG",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `bardchatui ,2,1,200,"HKG" tail`),
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "region fallback: unsupported region CHN",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `bardchatui ,2,1,200,"CHN" tail`),
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "region fallback ignored when page lacks the bardchatui signature",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `gemini ,2,1,200,"HKG" tail`),
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "gemini_marker_missing",
		},
		{
			name:       "region fallback ignored when the final host is not gemini.google.com",
			response:   unlockTestResponse(http.StatusOK, "https://accounts.google.com/ServiceLogin?continue=https://gemini.google.com/", `bardchatui ,2,1,200,"HKG" tail`),
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "gemini_marker_missing",
		},
		{
			name:       "accounts.google.com login page mentioning gemini is not a Gemini page",
			response:   unlockTestResponse(http.StatusOK, "https://accounts.google.com/ServiceLogin?continue=https://gemini.google.com/", `<html>Sign in to continue to Gemini</html>`),
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "gemini_marker_missing",
		},
		{
			name:       "support.google.com gemini page is not a Gemini page",
			response:   unlockTestResponse(http.StatusOK, "https://support.google.com/gemini/answer/13594961", `Gemini is not available in your country`),
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "region_blocked",
		},
		{
			name:       "unrelated numeric substring matching experiment ID does not panic or block fallback",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `bardchatui ts=1745617354 ,2,1,200,"USA" tail`),
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "non-boolean experiment value falls through to region fallback without panic",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `bardchatui "45617354":null ,2,1,200,"USA" tail`),
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "longer experiment ID ending with current ID does not shadow legacy true",
			response:   unlockTestResponse(http.StatusOK, "https://gemini.google.com/", `"145617354":false [145617354,null,false] "45631641":true`),
			wantStatus: models.UnlockStatusAvailable,
		},
		{
			name:       "consent interstitial is inconclusive",
			response:   unlockTestResponse(http.StatusOK, "https://consent.google.com/m?continue=https://gemini.google.com/", `bardchatui "45617354":true`),
			wantStatus: models.UnlockStatusUnknown,
			wantReason: "consent_required",
		},
		{
			name:       "successful response without marker",
			response:   &unlockHTTPResponse{StatusCode: http.StatusOK, Body: "generic google shell"},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "gemini_marker_missing",
		},
		{
			name:       "forbidden",
			response:   &unlockHTTPResponse{StatusCode: http.StatusForbidden},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "status_403",
		},
		{
			name:       "unavailable for legal reasons",
			response:   &unlockHTTPResponse{StatusCode: http.StatusUnavailableForLegalReasons},
			wantStatus: models.UnlockStatusRestricted,
			wantReason: "status_451",
		},
		{
			name:       "server error",
			response:   &unlockHTTPResponse{StatusCode: http.StatusInternalServerError},
			wantStatus: models.UnlockStatusUnknown,
			wantReason: "status_500",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluateGeminiUnlockProbe(runtime, tt.response)
			if result.Provider != models.UnlockProviderGemini {
				t.Fatalf("provider = %q, want %q", result.Provider, models.UnlockProviderGemini)
			}
			if result.Region != runtime.LandingCountry {
				t.Fatalf("region = %q, want %q", result.Region, runtime.LandingCountry)
			}
			if result.Status != tt.wantStatus {
				t.Fatalf("status = %q, want %q", result.Status, tt.wantStatus)
			}
			if result.Reason != tt.wantReason {
				t.Fatalf("reason = %q, want %q", result.Reason, tt.wantReason)
			}
		})
	}
}

func TestIsGeminiPageRejectsNonGeminiHosts(t *testing.T) {
	tests := []struct {
		name     string
		resp     *unlockHTTPResponse
		wantPage bool
	}{
		{name: "gemini host with signature", resp: unlockTestResponse(http.StatusOK, "https://gemini.google.com/app", "bardchatui"), wantPage: true},
		{name: "host is case-insensitive", resp: unlockTestResponse(http.StatusOK, "https://GEMINI.Google.com/app", "bardchatui"), wantPage: true},
		{name: "empty final url only needs signature", resp: unlockTestResponse(http.StatusOK, "", "bardchatui"), wantPage: true},
		{name: "accounts.google.com is rejected even with signature", resp: unlockTestResponse(http.StatusOK, "https://accounts.google.com/ServiceLogin?continue=https://gemini.google.com/", "bardchatui"), wantPage: false},
		{name: "support.google.com is rejected", resp: unlockTestResponse(http.StatusOK, "https://support.google.com/gemini/", "bardchatui gemini"), wantPage: false},
		{name: "gemini host without signature", resp: unlockTestResponse(http.StatusOK, "https://gemini.google.com/", "gemini"), wantPage: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isGeminiPage(tt.resp); got != tt.wantPage {
				t.Fatalf("isGeminiPage() = %v, want %v", got, tt.wantPage)
			}
		})
	}
}

func TestGeminiUnlockProbeTruncatesAtDefaultBodyLimit(t *testing.T) {
	// The default probe must stop at 32 KiB: a marker past that offset is not
	// read, which is why the Gemini checker raises the limit explicitly.
	marker := `,2,1,200,"USA"`
	body := strings.Repeat("x", 32*1024) + marker
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	runtime := UnlockRuntime{Client: server.Client(), Timeout: 5 * time.Second, LandingCountry: "US"}
	resp, err := fetchUnlockProbe(runtime, server.URL, nil)
	if err != nil {
		t.Fatalf("fetchUnlockProbe returned error: %v", err)
	}
	if got := len(resp.RawBody); got != 32*1024 {
		t.Fatalf("fetchUnlockProbe read %d bytes, want exactly 32 KiB", got)
	}
	if strings.Contains(resp.RawBody, marker) {
		t.Fatalf("fetchUnlockProbe read past the 32 KiB default limit")
	}

	resp, err = fetchUnlockProbeWithBodyLimit(runtime, server.URL, nil, geminiUnlockProbeBodyLimit)
	if err != nil {
		t.Fatalf("fetchUnlockProbeWithBodyLimit returned error: %v", err)
	}
	if !strings.Contains(resp.RawBody, marker) {
		t.Fatalf("fetchUnlockProbeWithBodyLimit did not read the marker beyond 32 KiB")
	}
}

func TestGeminiUnlockProbeBodyLimitCoversCurrentPageSize(t *testing.T) {
	if geminiUnlockProbeBodyLimit < 2*1024*1024 {
		t.Fatalf("geminiUnlockProbeBodyLimit = %d, want at least 2 MiB to cover observed 941 KB pages with headroom", geminiUnlockProbeBodyLimit)
	}
}

func TestGeminiUnlockCheckReadsRegionMarkerBeyondLegacyLimit(t *testing.T) {
	// Observed pages are ~870-940 KB with the region code near the tail. The
	// legacy 1 MiB limit left ~80 KB of headroom; make sure the probe reads the
	// marker at an offset that would have been truncated by a smaller buffer.
	marker := `,2,1,200,"USA"`
	body := strings.Repeat("x", 1024*1024+128*1024) + marker
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)

	runtime := UnlockRuntime{Client: server.Client(), Timeout: 5 * time.Second, LandingCountry: "US"}
	resp, err := fetchUnlockProbeWithBodyLimit(runtime, server.URL, nil, geminiUnlockProbeBodyLimit)
	if err != nil {
		t.Fatalf("fetchUnlockProbeWithBodyLimit returned error: %v", err)
	}
	if !strings.Contains(resp.RawBody, marker) {
		t.Fatalf("probe did not read region marker at offset %d", len(body)-len(marker))
	}
}

func TestGeminiUnlockCheckCNLandingCountryShortCircuits(t *testing.T) {
	result := geminiUnlockChecker{}.Check(UnlockRuntime{LandingCountry: "CN"})
	assertUnlockResult(t, result, models.UnlockProviderGemini, models.UnlockStatusRestricted, "CN", "workspace_only_region", "")
}
