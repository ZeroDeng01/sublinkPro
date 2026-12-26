package mihomo

import (
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sublink/internal/testutil"
	"sublink/models"

	"github.com/metacubex/mihomo/constant"
)

func TestGetMihomoAdapterSudoku(t *testing.T) {
	const payload = `{"n":"Sudoku adapter","h":"2001:db8::1","p":443,"k":"example-key","e":"aes-128-gcm","a":"entropy","x":true,"hm":"ws","ht":true,"hx":"on","ts":["xpxvvpvv","vxpvxvvp"]}`
	link := "sudoku://" + base64.RawURLEncoding.EncodeToString([]byte(payload))
	adapter, err := GetMihomoAdapter(link)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adapter.Close() })
	if adapter.Type() != constant.Sudoku || adapter.Addr() != "[2001:db8::1]:443" || !adapter.SupportUDP() {
		t.Fatalf("unexpected adapter: %v %s", adapter.Type(), adapter.Addr())
	}
}

func TestSpeedTestEOFReleasesConnections(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 16*1024))
	}))
	connections := testutil.TrackHTTPConnections(server)
	server.Start()
	t.Cleanup(server.Close)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect {
			http.Error(w, "CONNECT required", http.StatusMethodNotAllowed)
			return
		}
		dialer := &net.Dialer{Timeout: time.Second}
		upstream, err := dialer.DialContext(r.Context(), "tcp", r.Host)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		defer func() { _ = upstream.Close() }()
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			http.Error(w, "hijacking unavailable", http.StatusInternalServerError)
			return
		}
		client, buffer, err := hijacker.Hijack()
		if err != nil {
			return
		}
		defer func() { _ = client.Close() }()
		if _, err := buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		if err := buffer.Flush(); err != nil {
			return
		}
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(upstream, buffer)
			_ = upstream.Close()
			close(done)
		}()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	t.Cleanup(proxy.Close)
	for range 3 {
		_, _, downloaded, _, _, err := MihomoSpeedTest(proxy.URL+"#test", server.URL, time.Second, false, "", false, "", "average", 100, CheckDialer{})
		if err != nil || downloaded != 16*1024 {
			t.Fatalf("downloaded %d bytes: %v", downloaded, err)
		}
		connections.WaitForClosed(t)
	}
}

func TestQualityAndLandingIPReleaseBorrowedConnections(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ip" {
			_, _ = io.WriteString(w, "1.2.3.4")
			return
		}
		_, _ = io.WriteString(w, `{"ip":"1.2.3.4","isBroadcast":false,"isResidential":true,"fraudScore":0}`)
	}))
	connections := testutil.TrackHTTPConnections(server)
	server.Start()
	t.Cleanup(server.Close)
	proxy := testutil.NewTrackingProxy(t, "")
	for range 3 {
		if got := fetchLandingIPWithAdapter(proxy, server.URL+"/ip"); got != "1.2.3.4" {
			t.Fatalf("landing IP = %q", got)
		}
		connections.WaitForClosed(t)
		quality := FetchQualityWithAdapter(proxy, server.URL+"/quality")
		if quality == nil || quality.IP != "1.2.3.4" {
			t.Fatalf("unexpected quality: %+v", quality)
		}
		connections.WaitForClosed(t)
	}
	if proxy.CloseCount.Load() != 0 {
		t.Fatal("helper closed a borrowed adapter")
	}
}

func TestParseQualityResponse(t *testing.T) {
	tests := []struct {
		name            string
		body            string
		wantStatus      string
		wantBroadcast   bool
		wantResidential bool
		wantFraudScore  int
		wantFamily      string
		wantReason      string
	}{
		{
			name:            "ippure format",
			body:            `{"ip":"1.2.3.4","isBroadcast":false,"isResidential":true,"fraudScore":12}`,
			wantStatus:      models.QualityStatusSuccess,
			wantResidential: true,
			wantFraudScore:  12,
			wantFamily:      models.QualityFamilyIPv4,
		},
		{
			name:           "ip.net.coffee native",
			body:           `{"ip":"1.1.1.1","countryCode":"us","registered_country_code":"US","trust_score":87,"isResidential":false}`,
			wantStatus:     models.QualityStatusSuccess,
			wantFraudScore: 13,
			wantFamily:     models.QualityFamilyIPv4,
		},
		{
			name:            "ip.net.coffee broadcast ipv6",
			body:            `{"ip":"2a00:1450:4001:81b::200e","countryCode":"de","registered_country_code":"ie","trust_score":63,"isResidential":true}`,
			wantStatus:      models.QualityStatusSuccess,
			wantBroadcast:   true,
			wantResidential: true,
			wantFraudScore:  37,
			wantFamily:      models.QualityFamilyIPv6,
		},
		{
			name:       "missing derived fields",
			body:       `{"ip":"1.2.3.4","countryCode":"us","isResidential":false}`,
			wantStatus: models.QualityStatusPartial,
			wantFamily: models.QualityFamilyIPv4,
			wantReason: "missing_quality_fields",
		},
		{
			name:       "invalid json",
			body:       `{`,
			wantStatus: models.QualityStatusFailed,
			wantReason: "invalid_json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := parseQualityResponse([]byte(tt.body))
			if result == nil {
				t.Fatal("parseQualityResponse returned nil")
			}
			if result.Status != tt.wantStatus {
				t.Fatalf("status = %q, want %q", result.Status, tt.wantStatus)
			}
			if result.Family != tt.wantFamily {
				t.Fatalf("family = %q, want %q", result.Family, tt.wantFamily)
			}
			if result.Reason != tt.wantReason {
				t.Fatalf("reason = %q, want %q", result.Reason, tt.wantReason)
			}
			if tt.wantStatus != models.QualityStatusSuccess {
				return
			}
			if result.IsBroadcast != tt.wantBroadcast {
				t.Fatalf("isBroadcast = %v, want %v", result.IsBroadcast, tt.wantBroadcast)
			}
			if result.IsResidential != tt.wantResidential {
				t.Fatalf("isResidential = %v, want %v", result.IsResidential, tt.wantResidential)
			}
			if result.FraudScore != tt.wantFraudScore {
				t.Fatalf("fraudScore = %d, want %d", result.FraudScore, tt.wantFraudScore)
			}
		})
	}
}

func TestIsIPNetCoffeeLookupURL(t *testing.T) {
	tests := []struct {
		name       string
		qualityURL string
		want       bool
	}{
		{name: "base", qualityURL: "https://ip.net.coffee/api/ip/lookup", want: true},
		{name: "template", qualityURL: "https://ip.net.coffee/api/ip/lookup/${ip}", want: true},
		{name: "trailing slash", qualityURL: "https://ip.net.coffee/api/ip/lookup/", want: true},
		{name: "query", qualityURL: "https://ip.net.coffee/api/ip/lookup?ip=1.2.3.4", want: true},
		{name: "other host", qualityURL: "https://example.com/api/ip/lookup/${ip}", want: false},
		{name: "lookalike path", qualityURL: "https://ip.net.coffee/api/ip/lookup-other", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isIPNetCoffeeLookupURL(tt.qualityURL); got != tt.want {
				t.Fatalf("isIPNetCoffeeLookupURL(%q) = %v, want %v", tt.qualityURL, got, tt.want)
			}
		})
	}
}

func TestFetchQualityForNodeResolvesIPNetCoffeeLookupURL(t *testing.T) {
	const landingIP = "203.0.113.10"
	payload := `{"padding":"` + strings.Repeat("x", 4096) + `","ip":"` + landingIP + `","countryCode":"de","registered_country_code":"ie","trust_score":63,"isResidential":false}`
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.Host, "api.ipify.org"):
			_, _ = io.WriteString(w, landingIP)
		case strings.HasPrefix(r.Host, "ip.net.coffee"):
			if r.URL.Path != "/api/ip/lookup/"+landingIP {
				t.Errorf("unexpected quality request path %q", r.URL.Path)
				http.NotFound(w, r)
				return
			}
			_, _ = io.WriteString(w, payload)
		default:
			t.Errorf("unexpected request host %q path %q", r.Host, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	proxy := testutil.NewTrackingProxy(t, server.Listener.Addr().String())
	quality := fetchQualityForNode(proxy, "https://ip.net.coffee/api/ip/lookup/${ip}", "", "https://api.ipify.org")
	if quality == nil {
		t.Fatal("fetchQualityForNode returned nil")
	}
	if quality.Status != models.QualityStatusSuccess || quality.IP != landingIP || quality.Family != models.QualityFamilyIPv4 {
		t.Fatalf("unexpected quality result: %+v", quality)
	}
	if !quality.IsBroadcast || quality.IsResidential || quality.FraudScore != 37 {
		t.Fatalf("unexpected derived quality fields: %+v", quality)
	}
}

func TestFetchQualityForNodeRejectsInvalidIPNetCoffeeLandingIP(t *testing.T) {
	quality := fetchQualityForNode(nil, "https://ip.net.coffee/api/ip/lookup/${ip}", "example.com/other", "")
	if quality == nil {
		t.Fatal("fetchQualityForNode returned nil")
	}
	if quality.Status != models.QualityStatusFailed || quality.Reason != "invalid_ip" {
		t.Fatalf("unexpected quality result: %+v", quality)
	}
}

type closeErrorProxy struct {
	constant.Proxy
	err    error
	closes int
}

func (p *closeErrorProxy) Close() error { p.closes++; return p.err }

func TestDialerProxyClosesBothAdaptersOnceEvenOnError(t *testing.T) {
	mainError, dialerError := errors.New("main close failed"), errors.New("dialer close failed")
	main := &closeErrorProxy{err: mainError}
	dialer := &closeErrorProxy{err: dialerError}
	proxy := &dialerProxy{Proxy: main, dialer: dialer}
	for range 2 {
		err := proxy.Close()
		if !errors.Is(err, mainError) || !errors.Is(err, dialerError) {
			t.Fatalf("close error lost: %v", err)
		}
	}
	if main.closes != 1 || dialer.closes != 1 {
		t.Fatalf("close counts: main=%d dialer=%d", main.closes, dialer.closes)
	}
}
