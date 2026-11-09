package node

// netpolicy.go — `ollama_url` network policy (NODE-SPEC section 10.1; conformance vectors `ollama_url`).
//
// Purpose: a node must only talk to its own provider Ollama. Without this policy a config value (or the
// environment variable a container fills it from) could point the node at cloud metadata (169.254.169.254),
// other host services or any internet host, and the node would send prompts there (SSRF, CWE-918).
//
// Inputs / trust boundaries: `ollama_url` + `ollama_allow_remote` from the operator config; resolver answers.
// Outputs: CheckOllamaURL returns an error; AddressAllowed a bool; policyControl is a net.Dialer Control hook.
//
// Security controls:
//   - Own strict URL grammar instead of net/url so all five node languages accept exactly the same strings
//     (`127.1`, `0x7f.0.0.1`, userinfo and %-escapes are refused, CWE-20).
//   - Address classes blocked / local / remote; remote only with ollama_allow_remote *and* https. IPv4-mapped and
//     NAT64 addresses are checked as their embedded IPv4 address (NIST SP 800-53 SC-7, OWASP SSRF prevention).
//   - policyControl runs on the already-resolved address right before connect(2), so DNS answers cannot change
//     between check and use (DNS rebinding / TOCTOU, CWE-367). The Go dialer tries the next address on refusal.
//
// Dependencies: Go standard library only (net/netip, syscall).

import (
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"syscall"
)

// ErrPolicy marks an ollama_url or resolved address refused by the NODE-SPEC 10.1 policy.
var ErrPolicy = errors.New("ollama_url policy")

var blockedNames = map[string]bool{"metadata": true, "metadata.google.internal": true, "metadata.goog": true,
	"instance-data": true, "instance-data.ec2.internal": true}

func prefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(ss))
	for _, s := range ss {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// SECURITY: always blocked, even with ollama_allow_remote (metadata / wire servers / non-unicast).
var blockedNets = prefixes("0.0.0.0/8", "169.254.0.0/16", "224.0.0.0/4", "240.0.0.0/4", "100.100.100.200/32",
	"168.63.129.16/32", "::/128", "fe80::/10", "ff00::/8", "fd00:ec2::254/128")

// Local: loopback, RFC 1918 private, IPv6 unique-local (Docker networks, host.docker.internal).
var localNets = prefixes("127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128", "fc00::/7")

var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// ClassifyAddr returns "blocked", "local" or "remote" for an address.
func ClassifyAddr(a netip.Addr) string {
	a = a.WithZone("")
	if a.Is4In6() {
		a = a.Unmap() // SECURITY: ::ffff:169.254.169.254 is checked as 169.254.169.254
	} else if a.Is6() && nat64.Contains(a) {
		b := a.As16()
		a = netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]})
	}
	for _, p := range blockedNets {
		if p.Contains(a) {
			return "blocked"
		}
	}
	for _, p := range localNets {
		if p.Contains(a) {
			return "local"
		}
	}
	return "remote"
}

// AddressAllowed is the connect-time rule: local always; remote only with allowRemote and https; never blocked.
func AddressAllowed(a netip.Addr, scheme string, allowRemote bool) bool {
	switch ClassifyAddr(a) {
	case "local":
		return true
	case "remote":
		return allowRemote && scheme == "https" // SECURITY: no clear-text prompts across the internet
	}
	return false
}

func strictIPv4(h string) (netip.Addr, bool) {
	parts := strings.Split(h, ".")
	if len(parts) != 4 {
		return netip.Addr{}, false
	}
	var b [4]byte
	for i, p := range parts {
		if len(p) == 0 || len(p) > 3 || (len(p) > 1 && p[0] == '0') {
			return netip.Addr{}, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 || n > 255 {
			return netip.Addr{}, false
		}
		b[i] = byte(n)
	}
	return netip.AddrFrom4(b), true
}

func validHostName(h string) bool {
	if len(h) < 1 || len(h) > 253 {
		return false
	}
	for _, l := range strings.Split(h, ".") {
		if len(l) < 1 || len(l) > 63 || l[0] == '-' || l[len(l)-1] == '-' {
			return false
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
				return false
			}
		}
	}
	return true
}

func isDigitsDots(h string) bool {
	if h == "" {
		return false
	}
	for _, c := range h {
		if !(c >= '0' && c <= '9' || c == '.') {
			return false
		}
	}
	return true
}

// ParsedOllamaURL is the result of the NODE-SPEC 10.1 grammar.
type ParsedOllamaURL struct {
	Scheme, Host string
	Port         int
	Addr         netip.Addr // valid only for IP literals
}

func policyErr(msg string) error { return errors.Join(ErrPolicy, errors.New(msg)) }

// ParseOllamaURL parses ollama_url with the NODE-SPEC 10.1 grammar (not net/url; see the file header).
func ParseOllamaURL(u string) (ParsedOllamaURL, error) {
	var p ParsedOllamaURL
	var rest string
	switch {
	case strings.HasPrefix(u, "http://"):
		p.Scheme, rest = "http", u[7:]
	case strings.HasPrefix(u, "https://"):
		p.Scheme, rest = "https", u[8:]
	default:
		return p, policyErr("ollama_url must start with http:// or https://")
	}
	// SECURITY: no userinfo, query, fragment, escapes, whitespace or control/non-ASCII bytes (CWE-20).
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if strings.IndexByte("@?#%\\", c) >= 0 || c <= 0x20 || c >= 0x7f {
			return p, policyErr("ollama_url contains a forbidden character")
		}
	}
	authority, path := rest, ""
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		authority, path = rest[:i], rest[i:]
	}
	if path != "" && path != "/" {
		return p, policyErr("ollama_url must not have a path")
	}
	portText, hasPort := "", false
	if strings.HasPrefix(authority, "[") {
		end := strings.IndexByte(authority, ']')
		if end < 0 {
			return p, policyErr("ollama_url has an unterminated IPv6 literal")
		}
		p.Host = strings.ToLower(authority[1:end])
		after := authority[end+1:]
		if after != "" {
			if after[0] != ':' {
				return p, policyErr("ollama_url has junk after the IPv6 literal")
			}
			portText, hasPort = after[1:], true
		}
		a, err := netip.ParseAddr(p.Host)
		if err != nil || !a.Is6() || a.Zone() != "" {
			return p, policyErr("ollama_url has an invalid IPv6 literal")
		}
		p.Addr = a
	} else {
		if strings.Count(authority, ":") > 1 {
			return p, policyErr("ollama_url IPv6 hosts must use [brackets]")
		}
		host := authority
		if i := strings.IndexByte(authority, ':'); i >= 0 {
			host, portText, hasPort = authority[:i], authority[i+1:], true
		}
		host = strings.TrimSuffix(strings.ToLower(host), ".")
		p.Host = host
		if strings.HasPrefix(host, "0x") || isDigitsDots(host) {
			// SECURITY: only strict dotted quads; 127.1 / 2130706433 / 0x7f.. / 010.. are ambiguous (CWE-20).
			a, ok := strictIPv4(host)
			if !ok {
				return p, policyErr("ollama_url has an ambiguous numeric host")
			}
			p.Addr = a
		} else if !validHostName(host) {
			return p, policyErr("ollama_url has an invalid host name")
		}
	}
	p.Port = 80
	if p.Scheme == "https" {
		p.Port = 443
	}
	if hasPort {
		n, err := strconv.Atoi(portText)
		if len(portText) < 1 || len(portText) > 5 || err != nil || n < 1 || n > 65535 || strings.TrimLeft(portText, "0123456789") != "" {
			return p, policyErr("ollama_url has an invalid port")
		}
		p.Port = n
	}
	return p, nil
}

// CheckOllamaURL is the config-time check of ollama_url (NODE-SPEC 10.1).
func CheckOllamaURL(u string, allowRemote bool) (ParsedOllamaURL, error) {
	p, err := ParseOllamaURL(u)
	if err != nil {
		return p, err
	}
	// SECURITY: well-known metadata names are refused before any DNS lookup.
	if blockedNames[p.Host] {
		return p, policyErr("ollama_url points at a cloud metadata service")
	}
	if p.Addr.IsValid() && !AddressAllowed(p.Addr, p.Scheme, allowRemote) {
		return p, policyErr("ollama_url address is not allowed (set ollama_allow_remote with https for a remote Ollama)")
	}
	return p, nil
}

// policyControl returns a net.Dialer Control hook that refuses any resolved address the policy forbids.
// SECURITY: runs after resolution, right before connect(2), on the exact address used (CWE-918, CWE-367).
func policyControl(scheme string, allowRemote bool) func(network, address string, _ syscall.RawConn) error {
	return func(_ string, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return policyErr("unparsable dial address")
		}
		a, err := netip.ParseAddr(host)
		if err != nil || !AddressAllowed(a, scheme, allowRemote) {
			return policyErr("ollama_url resolved to an address the node policy does not allow")
		}
		return nil
	}
}
