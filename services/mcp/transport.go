package mcp

import (
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"sublink/config"
)

func localAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	return addr.IsLoopback() || addr.IsPrivate()
}

func immediatePeer(r *http.Request) netip.Addr {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	addr, _ := netip.ParseAddr(host)
	return addr
}

// SecureTransport accepts forwarded HTTPS only from a configured reverse proxy.
func SecureTransport(r *http.Request) bool {
	proto := r.Header.Values("X-Forwarded-Proto")
	if len(proto) == 0 || !trustedProxy(immediatePeer(r)) {
		return r.TLS != nil
	}
	return len(proto) == 1 && strings.EqualFold(strings.TrimSpace(proto[0]), "https")
}

func trustedProxy(peer netip.Addr) bool {
	if !peer.IsValid() {
		return false
	}
	for _, address := range config.Get().TrustedProxies {
		if prefix, err := netip.ParsePrefix(address); err == nil {
			if prefix.Contains(peer) || prefix.Contains(peer.Unmap()) {
				return true
			}
		} else if addr, err := netip.ParseAddr(address); err == nil && addr.Unmap() == peer.Unmap() {
			return true
		}
	}
	return false
}

func (settings Settings) oauthEnabled() bool {
	return settings.Enabled && strings.HasPrefix(settings.PublicOrigin, "https://")
}

func (settings Settings) allowsLocalRequest(r *http.Request, source string) bool {
	requestOrigin, err := normalizeOrigin("http://" + r.Host)
	if err != nil || requestOrigin != settings.PublicOrigin || !localAddress(immediatePeer(r)) {
		return false
	}
	client, err := netip.ParseAddr(source)
	if err != nil || !localAddress(client) {
		return false
	}
	// A loopback endpoint is available only to clients on the same machine.
	origin, _ := url.Parse(requestOrigin)
	host := origin.Hostname()
	addr, _ := netip.ParseAddr(host)
	return (host != "localhost" && !addr.Unmap().IsLoopback()) || client.Unmap().IsLoopback()
}
