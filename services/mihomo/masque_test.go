package mihomo

import (
	"context"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"sublink/internal/testutil"
	"sublink/node/protocol"

	"github.com/metacubex/http"
	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/transport/masque"
	"github.com/metacubex/quic-go/http3"
	"github.com/metacubex/tls"
)

func TestMasqueAdapterModes(t *testing.T) {
	_, privateKey, publicKey := testutil.GenerateECDSAKey(t)
	for _, network := range []string{"h2", "h3", "h3-l4proxy"} {
		t.Run(network, func(t *testing.T) {
			link := protocol.EncodeMasqueURL(protocol.Masque{
				Server: "2001:db8::5", Port: 500, IPv4: "192.0.2.2", IPv6: "2001:db8::2",
				Network: network, PrivateKey: privateKey, PublicKey: publicKey, UDP: true,
				RemoteDNSResolve: true, DNS: "192.0.2.53\n2001:db8::53",
			})
			adapter, err := GetMihomoAdapter(link)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = adapter.Close() }()
			if adapter.Type() != constant.Masque || adapter.Addr() != "[2001:db8::5]:500" ||
				adapter.SupportUDP() != (network != "h3-l4proxy") {
				t.Fatal("adapter does not reflect the imported MASQUE configuration")
			}
		})
	}
}

func TestMasqueL4AdapterChecksPeerAndForwardsTCP(t *testing.T) {
	_, clientPrivate, wrongPublic := testutil.GenerateECDSAKey(t)
	serverKey, _, serverPublic := testutil.GenerateECDSAKey(t)
	cert, err := masque.GenerateCert(serverKey)
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	_, port, err := net.SplitHostPort(listener.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	endpointPort, err := strconv.Atoi(port)
	if err != nil {
		t.Fatal(err)
	}
	const payload = "test MASQUE CONNECT stream"
	server := &http3.Server{
		TLSConfig: &tls.Config{
			Certificates: []tls.Certificate{{Certificate: cert, PrivateKey: serverKey}},
			ClientAuth:   tls.RequireAnyClientCert,
			MinVersion:   tls.VersionTLS13,
		},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			streamer, ok := w.(http3.HTTPStreamer)
			if !ok || r.Method != http.MethodConnect || r.Host != "192.0.2.3:80" || r.TLS == nil || len(r.TLS.PeerCertificates) != 1 {
				http.Error(w, "unexpected CONNECT", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusOK)
			stream := streamer.HTTPStream()
			defer func() { _ = stream.Close() }()
			_ = stream.SetDeadline(time.Now().Add(3 * time.Second))
			data := make([]byte, len(payload))
			if _, err := io.ReadFull(stream, data); err == nil {
				_, _ = stream.Write(data)
			}
		}),
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		_ = server.Close()
		_ = listener.Close()
		<-done
	})

	for _, tc := range []struct {
		name, pin string
		insecure  bool
		wantError bool
	}{
		{name: "wrong pin", pin: wrongPublic, wantError: true},
		{name: "matching pin", pin: serverPublic},
		{name: "explicit insecure", pin: wrongPublic, insecure: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			link := protocol.EncodeMasqueURL(protocol.Masque{
				Server: "127.0.0.1", Port: endpointPort,
				Network: "h3-l4proxy", PrivateKey: clientPrivate, PublicKey: tc.pin, SkipCertVerify: tc.insecure,
			})
			adapter, err := GetMihomoAdapter(link)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = adapter.Close() })
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			destination := constant.Metadata{DstIP: netip.MustParseAddr("192.0.2.3"), DstPort: 80}
			if packetConn, err := adapter.ListenPacketContext(ctx, &destination); err == nil {
				_ = packetConn.Close()
				t.Fatal("the L4 adapter accepted UDP")
			}
			conn, err := adapter.DialContext(ctx, &destination)
			if err != nil {
				if tc.wantError && strings.Contains(err.Error(), "different public key") {
					return
				}
				t.Fatalf("dial: %v", err)
			}
			defer func() { _ = conn.Close() }()
			if tc.wantError {
				t.Fatal("adapter accepted an untrusted server key")
			}
			if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(conn, payload); err != nil {
				t.Fatal(err)
			}
			got := make([]byte, len(payload))
			if _, err := io.ReadFull(conn, got); err != nil || string(got) != payload {
				t.Fatalf("CONNECT TCP echo failed: %v", err)
			}
		})
	}
}
