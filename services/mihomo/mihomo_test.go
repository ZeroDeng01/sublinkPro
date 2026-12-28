package mihomo

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"sublink/internal/testutil"
	"sublink/node/protocol"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/sudoku"
)

func TestOutboundConfigDigest(t *testing.T) {
	const trojan = "trojan://fixture@edge.example.test:443?alpn=h2,http%2F1.1&sni=tls.example.test#Edge"
	vmess := protocol.Vmess{Add: "edge.example.test", Port: 443, Id: "01234567-89ab-cdef-0123-456789abcdef", Net: "ws", Path: "/ws", Ps: "Edge"}
	vmessLink := protocol.EncodeVmessURL(vmess)
	vmess.Ps = "Renamed"
	for _, test := range []struct {
		name, oldLink, newLink string
		wantEqual              bool
	}{
		{"Trojan name and query order", trojan, "trojan://fixture@edge.example.test:443?sni=tls.example.test&alpn=h2,http%2F1.1#Renamed", true},
		{"VMess embedded name", vmessLink, protocol.EncodeVmessURL(vmess), true},
		{"port", trojan, strings.Replace(trojan, ":443", ":444", 1), false},
		{"password", trojan, strings.Replace(trojan, "fixture@", "changed@", 1), false},
		{"TLS SNI", trojan, strings.Replace(trojan, "tls.example", "other.example", 1), false},
		{"ALPN order", trojan, strings.Replace(trojan, "h2,http%2F1.1", "http%2F1.1,h2", 1), false},
		{"client fingerprint", trojan, strings.Replace(trojan, "#Edge", "&fp=chrome#Edge", 1), false},
		{"WebSocket path", vmessLink, protocol.EncodeVmessURL(protocol.Vmess{Add: vmess.Add, Port: vmess.Port, Id: vmess.Id, Net: vmess.Net, Path: "/changed", Ps: vmess.Ps}), false},
	} {
		t.Run(test.name, func(t *testing.T) {
			oldDigest, err := OutboundConfigDigest(test.oldLink)
			if err != nil {
				t.Fatal(err)
			}
			newDigest, err := OutboundConfigDigest(test.newLink)
			if err != nil {
				t.Fatal(err)
			}
			if equal := oldDigest == newDigest; equal != test.wantEqual {
				t.Fatalf("equal digests = %t, want %t", equal, test.wantEqual)
			}
		})
	}
}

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

func TestGetMihomoAdapterDialsStoredSudokuV1Link(t *testing.T) {
	const key = "sudoku-loopback-key"
	const destination = "target.example:443"
	const payload = "Sudoku v1 loopback"

	cfg := sudoku.DefaultConfig()
	cfg.Key = key
	cfg.DisableHTTPMask = true
	cfg.PaddingRate = 0.10
	tables, err := sudoku.NewServerTablesWithCustomPatterns(sudoku.ServerAEADSeed(key), "prefer_ascii", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Tables = tables

	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	deadline, _ := ctx.Deadline()

	serve := func() error {
		raw, err := listener.AcceptTCP()
		if err != nil {
			return err
		}
		defer func() { _ = raw.Close() }()
		conn, meta, err := sudoku.ServerHandshake(raw, cfg)
		if err != nil {
			return err
		}
		defer func() { _ = conn.Close() }()
		if err := conn.SetDeadline(deadline); err != nil {
			return err
		}
		session, err := sudoku.ReadServerSession(conn, meta)
		if err != nil {
			return err
		}
		if session.Type != sudoku.SessionTypeTCP || session.Target != destination {
			return fmt.Errorf("unexpected Sudoku session: %v to %s", session.Type, session.Target)
		}
		request := make([]byte, len(payload))
		if _, err := io.ReadFull(session.Conn, request); err != nil {
			return err
		}
		_, err = session.Conn.Write(request)
		return err
	}
	serverErr := make(chan error, 1)
	go func() { serverErr <- serve() }()

	// Store the legacy link shape, before padding-rate was introduced.
	legacy := fmt.Sprintf(`{"h":"127.0.0.1","p":%s,"k":%q,"e":"chacha20-poly1305","a":"ascii","hd":true,"padding-min":5,"padding-max":20}`, port, key)
	link := "sudoku://" + base64.RawURLEncoding.EncodeToString([]byte(legacy))
	adapter, err := GetMihomoAdapter(link)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = adapter.Close() }()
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
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatal(err)
	}
	if string(reply) != payload {
		t.Fatalf("unexpected response: %q", reply)
	}
	if err := <-serverErr; err != nil {
		t.Fatal(err)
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
