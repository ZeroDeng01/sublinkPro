package unlock

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"sublink/models"
)

const claudeChallengePage = `<!DOCTYPE html><html><head><title>Just a moment...</title></head><body><script src="/cdn-cgi/challenge-platform/h/b/orchestrate/jsch/v1"></script></body></html>`

const claudePassiveJSDPage = `<!DOCTYPE html><html><head><script src="/cdn-cgi/challenge-platform/scripts/jsd/main.js" defer></script><title>Claude</title></head><body></body></html>`

func TestEvaluateClaudeUnlockProbe(t *testing.T) {
	runtime := UnlockRuntime{LandingCountry: "US"}
	tests := []struct {
		name       string
		resp       *unlockHTTPResponse
		wantStatus string
		wantReason string
		wantDetail string
	}{
		{name: "available final URL", resp: unlockTestResponse(http.StatusOK, "https://claude.ai/", ""), wantStatus: models.UnlockStatusAvailable},
		{name: "available login URL with query and fragment", resp: unlockTestResponse(http.StatusOK, "https://claude.ai/login?return=/chat#_", ""), wantStatus: models.UnlockStatusAvailable},
		{name: "passive cloudflare JSD script on a 200 page is not a challenge", resp: unlockTestResponse(http.StatusOK, "https://claude.ai/", claudePassiveJSDPage), wantStatus: models.UnlockStatusAvailable},
		{name: "unavailable redirect", resp: unlockTestResponse(http.StatusOK, "https://www.anthropic.com/app-unavailable-in-region", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "app_unavailable_in_region"},
		{name: "unavailable redirect on claude.com with fragment", resp: unlockTestResponse(http.StatusFound, "https://claude.com/app-unavailable-in-region#_", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "app_unavailable_in_region"},
		{name: "unavailable redirect on claude.ai with trailing slash and mixed case path", resp: unlockTestResponse(http.StatusFound, "https://claude.ai/App-Unavailable-In-Region/", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "app_unavailable_in_region"},
		{name: "unavailable path on unrelated host is not a restriction signal", resp: unlockTestResponse(http.StatusOK, "https://example.com/app-unavailable-in-region", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "unexpected_final_url", wantDetail: "https://example.com/app-unavailable-in-region"},
		{name: "exhausted redirect hop whose Location is the unavailable page is restricted", resp: &unlockHTTPResponse{StatusCode: http.StatusFound, FinalURL: "https://claude.ai/login", Header: http.Header{"Location": []string{"https://claude.ai/app-unavailable-in-region"}}}, wantStatus: models.UnlockStatusRestricted, wantReason: "app_unavailable_in_region"},
		{name: "exhausted redirect hop is not available", resp: unlockTestResponse(http.StatusFound, "https://claude.ai/login", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "unexpected_final_url", wantDetail: "https://claude.ai/login"},
		{name: "unexpected success URL", resp: unlockTestResponse(http.StatusOK, "https://example.com/", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "unexpected_final_url", wantDetail: "https://example.com/"},
		{name: "landing URL carrying an error query is not available", resp: unlockTestResponse(http.StatusOK, "https://claude.ai/login?error=access_denied", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "unexpected_final_url", wantDetail: "https://claude.ai/login?error=access_denied"},
		{name: "landing URL mentioning unavailable in query is not available", resp: unlockTestResponse(http.StatusOK, "https://claude.ai/?hint=unavailable+region", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "unexpected_final_url", wantDetail: "https://claude.ai/?hint=unavailable+region"},
		{name: "cloudflare challenge on landing url is not available", resp: unlockTestResponse(http.StatusForbidden, "https://claude.ai/", claudeChallengePage), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "cloudflare challenge by header", resp: &unlockHTTPResponse{StatusCode: http.StatusForbidden, FinalURL: "https://claude.ai/", Header: http.Header{"Cf-Mitigated": []string{"challenge"}}}, wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "cloudflare challenge served with 200 triggers the api fallback", resp: unlockTestResponse(http.StatusOK, "https://claude.ai/", claudeChallengePage), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "plain forbidden on landing url is restricted", resp: unlockTestResponse(http.StatusForbidden, "https://claude.ai/", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403"},
		{name: "forbidden", resp: unlockTestResponse(http.StatusForbidden, "https://claude.ai/blocked", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403"},
		{name: "unavailable for legal reasons", resp: unlockTestResponse(http.StatusUnavailableForLegalReasons, "https://claude.ai/", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_451"},
		{name: "server error", resp: unlockTestResponse(http.StatusInternalServerError, "https://claude.ai/", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "status_500"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluateClaudeUnlockProbe(runtime, tt.resp)
			assertUnlockResult(t, result, models.UnlockProviderClaude, tt.wantStatus, runtime.LandingCountry, tt.wantReason, tt.wantDetail)
		})
	}
}

func TestEvaluateClaudeAPIProbe(t *testing.T) {
	runtime := UnlockRuntime{LandingCountry: "US"}
	tests := []struct {
		name       string
		resp       *unlockHTTPResponse
		wantStatus string
		wantReason string
	}{
		{name: "authentication error means region is served", resp: unlockTestResponse(http.StatusUnauthorized, "https://api.anthropic.com/v1/models", `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`), wantStatus: models.UnlockStatusAvailable},
		{name: "request not allowed means region is blocked", resp: unlockTestResponse(http.StatusForbidden, "https://api.anthropic.com/v1/models", `{"error":{"type":"forbidden","message":"Request not allowed"}}`), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403"},
		{name: "unsupported country means region is blocked", resp: unlockTestResponse(http.StatusForbidden, "https://api.anthropic.com/v1/models", `{"error":{"type":"unsupported_country"}}`), wantStatus: models.UnlockStatusRestricted, wantReason: "status_403"},
		{name: "gateway html 403 forbidden is inconclusive", resp: unlockTestResponse(http.StatusForbidden, "https://api.anthropic.com/v1/models", `<html><body><h1>403 Forbidden</h1></body></html>`), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "json without forbidden type is inconclusive", resp: unlockTestResponse(http.StatusForbidden, "https://api.anthropic.com/v1/models", `{"error":{"type":"rate_limit_error"}}`), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "legal reasons means region is blocked", resp: unlockTestResponse(http.StatusUnavailableForLegalReasons, "https://api.anthropic.com/v1/models", ""), wantStatus: models.UnlockStatusRestricted, wantReason: "status_451"},
		{name: "unauthorized without authentication_error body is inconclusive", resp: unlockTestResponse(http.StatusUnauthorized, "https://api.anthropic.com/v1/models", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "cloudflare challenge on api is inconclusive", resp: unlockTestResponse(http.StatusForbidden, "https://api.anthropic.com/v1/models", claudeChallengePage), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "server error is inconclusive", resp: unlockTestResponse(http.StatusInternalServerError, "https://api.anthropic.com/v1/models", ""), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := evaluateClaudeAPIProbe(runtime, tt.resp)
			assertUnlockResult(t, result, models.UnlockProviderClaude, tt.wantStatus, runtime.LandingCountry, tt.wantReason, "")
		})
	}
}

// claudeRoutingTransport routes the fixed probe hosts to a local test server
// so the real Check() flow can be exercised end to end.
type claudeRoutingTransport struct {
	server *httptest.Server
	apiErr error
}

func (t claudeRoutingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	switch req.URL.Hostname() {
	case "claude.ai", "api.anthropic.com":
		target := *req.URL
		target.Scheme = "http"
		target.Host = t.server.Listener.Addr().String()
		clone := req.Clone(req.Context())
		clone.URL = &target
		clone.Host = target.Host
		if t.apiErr != nil && req.URL.Hostname() == "api.anthropic.com" {
			return nil, t.apiErr
		}
		resp, err := http.DefaultTransport.RoundTrip(clone)
		// Keep the original URL so the checker evaluates the real FinalURL.
		if resp != nil && resp.Request != nil {
			resp.Request.URL = req.URL
		}
		return resp, err
	}
	return http.DefaultTransport.RoundTrip(req)
}

func TestClaudeUnlockCheckRoutesProbesThroughRealFlow(t *testing.T) {
	tests := []struct {
		name           string
		pageStatus     int
		pageBody       string
		pageHeaders    http.Header
		apiStatus      int
		apiBody        string
		apiErr         error
		wantStatus     string
		wantReason     string
		wantDetail     string
		wantAPIHeaders bool
		skipAPIProbe   bool
	}{
		{name: "page 403 challenge then api 401 is available", pageStatus: http.StatusForbidden, pageBody: claudeChallengePage, apiStatus: http.StatusUnauthorized, apiBody: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, wantStatus: models.UnlockStatusAvailable, wantAPIHeaders: true},
		{name: "page 200 challenge then api 401 is available", pageStatus: http.StatusOK, pageBody: claudeChallengePage, apiStatus: http.StatusUnauthorized, apiBody: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`, wantStatus: models.UnlockStatusAvailable, wantAPIHeaders: true},
		{name: "page 403 challenge then api 403 forbidden json is restricted", pageStatus: http.StatusForbidden, pageBody: claudeChallengePage, apiStatus: http.StatusForbidden, apiBody: `{"error":{"type":"forbidden","message":"Request not allowed"}}`, wantStatus: models.UnlockStatusRestricted, wantReason: "status_403", wantAPIHeaders: true},
		{name: "page 403 challenge then api html 403 is unknown", pageStatus: http.StatusForbidden, pageBody: claudeChallengePage, apiStatus: http.StatusForbidden, apiBody: `<html><body><h1>403 Forbidden</h1></body></html>`, wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge", wantAPIHeaders: true},
		{name: "page 403 challenge then api network error falls back to page result", pageStatus: http.StatusForbidden, pageBody: claudeChallengePage, apiErr: errors.New("connection reset"), wantStatus: models.UnlockStatusUnknown, wantReason: "cloudflare_challenge"},
		{name: "page 200 with passive jsd script is available without api probe", pageStatus: http.StatusOK, pageBody: claudePassiveJSDPage, apiStatus: http.StatusUnauthorized, apiBody: `{"type":"error","error":{"type":"authentication_error"}}`, wantStatus: models.UnlockStatusAvailable, skipAPIProbe: true},
		{name: "page 403 challenge with mitigated header then api 451 is restricted", pageStatus: http.StatusForbidden, pageHeaders: http.Header{"Cf-Mitigated": []string{"challenge"}}, apiStatus: http.StatusUnavailableForLegalReasons, wantStatus: models.UnlockStatusRestricted, wantReason: "status_451", wantAPIHeaders: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotAPIHeaders http.Header
			apiCalled := false
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/v1/models" {
					apiCalled = true
					gotAPIHeaders = r.Header.Clone()
					w.WriteHeader(tt.apiStatus)
					_, _ = w.Write([]byte(tt.apiBody))
					return
				}
				for key, values := range tt.pageHeaders {
					for _, value := range values {
						w.Header().Add(key, value)
					}
				}
				w.WriteHeader(tt.pageStatus)
				_, _ = w.Write([]byte(tt.pageBody))
			}))
			t.Cleanup(server.Close)

			transport := claudeRoutingTransport{server: server}
			if tt.apiErr != nil {
				transport.apiErr = tt.apiErr
			}
			client := &http.Client{Transport: transport, Timeout: 5 * time.Second}
			runtime := UnlockRuntime{Client: client, Timeout: 5 * time.Second, LandingCountry: "US"}
			result := claudeUnlockChecker{}.Check(runtime)
			assertUnlockResult(t, result, models.UnlockProviderClaude, tt.wantStatus, runtime.LandingCountry, tt.wantReason, tt.wantDetail)
			if tt.skipAPIProbe && apiCalled {
				t.Fatalf("api probe must not run when the page is a clean 200 landing")
			}
			if tt.wantAPIHeaders {
				if !apiCalled {
					t.Fatalf("api probe was not called")
				}
				if got := gotAPIHeaders.Get("anthropic-version"); got != "2023-06-01" {
					t.Fatalf("anthropic-version header = %q, want 2023-06-01", got)
				}
				if got := gotAPIHeaders.Get("Accept"); got != "application/json" {
					t.Fatalf("Accept header = %q, want application/json", got)
				}
			}
		})
	}
}
