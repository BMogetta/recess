// Package clientip finds the address of the visitor behind a request that
// came through Cloudflare, cloudflared and Traefik. game-server keys its
// anonymous rate limit on it and auth-service records it on each session,
// so both read the same address.
package clientip

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// DefaultTrustedProxies are the networks whose X-Forwarded-For entries
// FromRequest skips: the private ranges Docker assigns to the compose
// proxy_network (no fixed subnet) and the cluster's pod network, plus
// loopback.
const DefaultTrustedProxies = "10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,127.0.0.0/8,::1/128,fc00::/7"

// ParseTrustedProxies parses a comma-separated list of CIDR prefixes
// (TRUSTED_PROXY_CIDRS).
func ParseTrustedProxies(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for p := range strings.SplitSeq(s, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q: %w", p, err)
		}
		out = append(out, prefix.Masked())
	}
	return out, nil
}

// FromRequest returns the address of the client that sent r, in this order:
//
//  1. Cf-Connecting-Ip. In production only cloudflared reaches Traefik, and
//     Cloudflare sets this header to the address that opened the
//     connection, replacing any value the client sent.
//  2. The rightmost X-Forwarded-For entry outside trusted. Traefik appends
//     the address it received the request from, so walking from the right
//     past the trusted proxies reaches the first address no proxy of ours
//     vouches for; entries further left come from the client and can be
//     forged. When every entry is trusted (a client on a private network),
//     the rightmost one, which Traefik appended, is used.
//  3. RemoteAddr, for a request without either header (internal network).
func FromRequest(r *http.Request, trusted []netip.Prefix) string {
	if v := strings.TrimSpace(r.Header.Get("Cf-Connecting-Ip")); v != "" {
		if ip, err := netip.ParseAddr(v); err == nil {
			return ip.Unmap().String()
		}
	}
	var entries []netip.Addr
	for _, v := range r.Header.Values("X-Forwarded-For") {
		for e := range strings.SplitSeq(v, ",") {
			if ip, err := netip.ParseAddr(strings.TrimSpace(e)); err == nil {
				entries = append(entries, ip.Unmap())
			}
		}
	}
	for i := len(entries) - 1; i >= 0; i-- {
		if !isTrusted(entries[i], trusted) {
			return entries[i].String()
		}
	}
	if len(entries) > 0 {
		return entries[len(entries)-1].String()
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func isTrusted(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
