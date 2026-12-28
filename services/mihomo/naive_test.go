//go:build !no_naive

package mihomo

import (
	"context"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/metacubex/mihomo/constant"
)

func TestGetMihomoAdapterDialsNaiveHTTPS(t *testing.T) {
	const target = "target.example:443"
	const payload = "NaiveProxy CONNECT payload"

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != target || r.Header.Get("X-Fixture") != "naive" {
			http.Error(w, "unexpected CONNECT request", http.StatusBadRequest)
			return
		}
		if r.Header.Get("Proxy-Authorization") != "Basic YWxpY2U6Zml4dHVyZQ==" {
			w.Header().Set("Proxy-Authenticate", `Basic realm="fixture"`)
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer func() { _ = conn.Close() }()
		if err := conn.SetDeadline(deadline); err != nil {
			t.Error(err)
			return
		}
		if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
			t.Error(err)
			return
		}
		if _, err := io.CopyN(conn, rw, int64(len(payload))); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()

	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	query := url.Values{"ca": {string(ca)}, "extra-headers": {"X-Fixture: naive"}, "udp": {"true"}}
	link := "naive+https://alice:fixture@" + strings.TrimPrefix(server.URL, "https://") + "?" + query.Encode() + "#Naive"
	adapter, err := GetMihomoAdapter(link)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = adapter.Close() }()
	if adapter.Type() != constant.Naive || adapter.SupportUDP() {
		t.Fatal("expected NaiveProxy with UDP disabled until UoT is configured")
	}
	conn, err := adapter.DialContext(ctx, &constant.Metadata{Host: "target.example", DstPort: 443})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(conn, payload); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, reply); err != nil || string(reply) != payload {
		t.Fatalf("CONNECT did not relay payload: %v", err)
	}
}

func TestGetMihomoAdapterNaiveQUICWithUoT(t *testing.T) {
	const link = "naive+quic://alice:fixture@[2001:db8::10]?udp=true&udp-over-tcp=true&udp-over-tcp-version=2#Naive"
	adapter, err := GetMihomoAdapter(link)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = adapter.Close() }()
	if adapter.Type() != constant.Naive || adapter.Addr() != "[2001:db8::10]:443" || !adapter.SupportUDP() {
		t.Fatal("NaiveProxy QUIC adapter did not enable UoT")
	}
}
