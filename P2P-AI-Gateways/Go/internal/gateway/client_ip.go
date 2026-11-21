package gateway

// client_ip.go -- the client address the gateway uses for per-address limits and logs, also behind a reverse proxy
// or a tunnel (ADR-032 phase 3: the master hub runs behind a Cloudflare Tunnel, where every request arrives from
// the tunnel container's address).
//
// Settings:
//
//	GATEWAY_TRUSTED_PROXIES   empty (default: the connection's own address is always used) or up to 32 IP addresses
//	                          or CIDR prefixes, comma-separated: the proxies whose forwarded client address is believed.
//	GATEWAY_CLIENT_IP_HEADER  x-forwarded-for (default) | cf-connecting-ip | x-real-ip: where a trusted proxy puts it.
//
// Inputs / trust boundaries: the forwarded header is attacker-controlled unless the connection itself comes from a
// trusted proxy, so it is read only then (CWE-348, CWE-290). Proxies the operator names are trusted.
//
// Security:
//   - Default off: without GATEWAY_TRUSTED_PROXIES nothing a client sends changes its address (fail closed, CWE-636).
//   - X-Forwarded-For is read from the right: the first entry that is not itself a trusted proxy is the client, so a
//     client cannot hide behind entries it typed in front (OWASP ASVS V14; the usual "rightmost untrusted" rule).
//   - A header longer than 1024 bytes, with more than 32 entries or with any entry that is not an IP address is
//     ignored and the proxy's own address is used (CWE-20, CWE-400). Ports, zones and brackets are refused.
// Dependencies: Go standard library (net/netip).

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

const (
	maxTrustedProxies   = 32
	maxForwardedBytes   = 1024
	maxForwardedEntries = 32
)

// parseTrustedProxies reads GATEWAY_TRUSTED_PROXIES. raw: comma-separated IPs or CIDR prefixes (empty = none).
// Returns the prefixes, or an error naming the problem (never echoing more than the setting name).
func parseTrustedProxies(raw string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		var p netip.Prefix
		if strings.Contains(part, "/") {
			q, err := netip.ParsePrefix(part)
			if err != nil {
				return nil, errors.New("GATEWAY_TRUSTED_PROXIES must be IP addresses or CIDR prefixes, comma-separated")
			}
			p = q.Masked()
		} else {
			a, err := netip.ParseAddr(part)
			if err != nil || a.Zone() != "" {
				return nil, errors.New("GATEWAY_TRUSTED_PROXIES must be IP addresses or CIDR prefixes, comma-separated")
			}
			p = netip.PrefixFrom(a.Unmap(), a.Unmap().BitLen())
		}
		// SECURITY: trusting every address would let any client choose its own address (CWE-348).
		if p.Bits() == 0 {
			return nil, errors.New("GATEWAY_TRUSTED_PROXIES must not trust every address (/0)")
		}
		out = append(out, p)
	}
	if len(out) > maxTrustedProxies {
		return nil, errors.New("GATEWAY_TRUSTED_PROXIES: at most 32 entries")
	}
	return out, nil
}

// trusted reports whether a is inside one of the prefixes.
func trusted(list []netip.Prefix, a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// forwardedAddr parses one header entry: a bare IPv4 or IPv6 address, nothing else.
func forwardedAddr(s string) (netip.Addr, bool) {
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || a.Zone() != "" {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

// clientIP returns the address used for this request's per-address limits and logs: the connection's own address,
// or, when that address is a trusted proxy, the client address the proxy forwarded (see the file header).
func (g *Gateway) clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	if g == nil || len(g.Cfg.TrustedProxies) == 0 {
		return h
	}
	remote, err := netip.ParseAddr(h)
	if err != nil || !trusted(g.Cfg.TrustedProxies, remote) {
		return h
	}
	vals := r.Header.Values(http.CanonicalHeaderKey(g.Cfg.ClientIPHeader))
	joined := strings.Join(vals, ",")
	if joined == "" || len(joined) > maxForwardedBytes {
		return h
	}
	if g.Cfg.ClientIPHeader != "x-forwarded-for" {
		// Single-value headers (cf-connecting-ip, x-real-ip): exactly one address, set by the proxy itself.
		if len(vals) != 1 {
			return h
		}
		if a, ok := forwardedAddr(vals[0]); ok {
			return a.String()
		}
		return h
	}
	parts := strings.Split(joined, ",")
	if len(parts) > maxForwardedEntries {
		return h
	}
	// SECURITY: right to left; the first address that is not a trusted proxy is the client (CWE-348).
	for i := len(parts) - 1; i >= 0; i-- {
		a, ok := forwardedAddr(parts[i])
		if !ok {
			return h
		}
		if !trusted(g.Cfg.TrustedProxies, a) {
			return a.String()
		}
	}
	return h // every entry is a trusted proxy: use the connection's own address
}
