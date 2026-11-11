package egress

// policy_test.go: the address, host-name and mode rules of the egress proxy.
// Security tests: every refused address class has a row here (CWE-918, NIST SC-7).

import (
	"net/netip"
	"testing"
)

func TestIsPublic(t *testing.T) {
	cases := []struct {
		addr string
		want bool
		why  string
	}{
		// Public addresses that must pass.
		{"8.8.8.8", true, "public IPv4"},
		{"1.1.1.1", true, "public IPv4"},
		{"93.184.216.34", true, "public IPv4"},
		{"172.15.255.255", true, "just below 172.16/12"},
		{"172.32.0.1", true, "just above 172.16/12"},
		{"100.63.255.255", true, "just below carrier NAT"},
		{"100.128.0.1", true, "just above carrier NAT"},
		{"2606:4700:4700::1111", true, "public IPv6"},
		{"2a00:1450:4001:81b::200e", true, "public IPv6"},
		{"::ffff:8.8.8.8", true, "IPv4-mapped public"},
		{"64:ff9b::808:808", true, "NAT64 of a public IPv4"},
		// The volunteer's LAN and host.
		{"10.0.0.1", false, "private 10/8"},
		{"10.255.255.255", false, "private 10/8"},
		{"172.16.0.1", false, "private 172.16/12 (Docker bridges)"},
		{"172.17.0.1", false, "Docker default gateway"},
		{"172.31.255.255", false, "private 172.16/12"},
		{"192.168.0.1", false, "home router"},
		{"192.168.65.254", false, "Docker Desktop host address"},
		{"127.0.0.1", false, "loopback"},
		{"127.255.255.254", false, "loopback"},
		{"0.0.0.0", false, "unspecified, reaches the local host"},
		{"0.1.2.3", false, "this network"},
		{"100.64.0.1", false, "carrier NAT"},
		{"100.100.100.200", false, "Alibaba metadata"},
		{"169.254.169.254", false, "cloud metadata"},
		{"169.254.0.1", false, "link-local"},
		{"168.63.129.16", false, "Azure wire server"},
		// Not unicast or not routable.
		{"224.0.0.251", false, "multicast (mDNS)"},
		{"239.255.255.250", false, "multicast (SSDP)"},
		{"240.0.0.1", false, "reserved"},
		{"255.255.255.255", false, "broadcast"},
		{"192.0.0.8", false, "IETF protocol assignments"},
		{"192.0.2.1", false, "documentation"},
		{"198.18.0.1", false, "benchmarking"},
		{"198.51.100.7", false, "documentation"},
		{"203.0.113.9", false, "documentation"},
		{"192.88.99.1", false, "6to4 relay"},
		// IPv6.
		{"::", false, "unspecified"},
		{"::1", false, "loopback"},
		{"fe80::1", false, "link-local"},
		{"fc00::1", false, "unique local"},
		{"fd12:3456:789a::1", false, "unique local"},
		{"fd00:ec2::254", false, "AWS metadata over IPv6"},
		{"ff02::1", false, "multicast"},
		{"2001:db8::1", false, "documentation"},
		{"2001::1", false, "Teredo"},
		{"2002:c0a8:101::1", false, "6to4 that carries 192.168.1.1"},
		{"3fff::1", false, "documentation"},
		{"64:ff9b:1::a00:1", false, "local-use NAT64"},
		{"::ffff:192.168.1.1", false, "IPv4-mapped private"},
		{"::ffff:127.0.0.1", false, "IPv4-mapped loopback"},
		{"::ffff:169.254.169.254", false, "IPv4-mapped metadata"},
		{"64:ff9b::a00:1", false, "NAT64 of 10.0.0.1"},
		{"64:ff9b::7f00:1", false, "NAT64 of 127.0.0.1"},
		{"::192.168.1.1", false, "IPv4-compatible (deprecated)"},
	}
	for _, c := range cases {
		a, err := netip.ParseAddr(c.addr)
		if err != nil {
			t.Fatalf("bad test address %q: %v", c.addr, err)
		}
		if got := IsPublic(a); got != c.want {
			t.Errorf("IsPublic(%s) = %v, want %v (%s)", c.addr, got, c.want, c.why)
		}
	}
	if IsPublic(netip.Addr{}) {
		t.Error("the zero address must not be public")
	}
	if IsPublic(netip.MustParseAddr("fe80::1%eth0")) || IsPublic(netip.MustParseAddr("2606:4700::1%eth0")) {
		t.Error("an address with a zone must not be public")
	}
}

func TestNormalizeHost(t *testing.T) {
	good := map[string]string{
		"docs.python.org":    "docs.python.org",
		"Docs.Python.ORG":    "docs.python.org",
		"example.com.":       "example.com",
		"xn--bcher-kva.de":   "xn--bcher-kva.de",
		"a-b.example.co.uk":  "a-b.example.co.uk",
		"1password.com":      "1password.com",
		"sub.123.example.io": "sub.123.example.io",
	}
	for in, want := range good {
		got, ref := NormalizeHost(in)
		if ref != nil || got != want {
			t.Errorf("NormalizeHost(%q) = %q, %v; want %q", in, got, ref, want)
		}
	}
	bad := map[string]string{
		// IP literals in every spelling a resolver might accept.
		"127.0.0.1":       CodeIPLiteral,
		"192.168.1.1":     CodeIPLiteral,
		"8.8.8.8":         CodeIPLiteral,
		"127.1":           CodeIPLiteral,
		"2130706433":      CodeIPLiteral,
		"0x7f.0.0.1":      CodeIPLiteral,
		"0x7f000001":      CodeIPLiteral,
		"010.0.0.1":       CodeIPLiteral,
		"[::1]":           CodeIPLiteral,
		"::1":             CodeIPLiteral,
		"::ffff:10.0.0.1": CodeIPLiteral,
		"example.com.1":   CodeIPLiteral,
		"fe80::1%eth0":    CodeIPLiteral,
		// Names of a private network.
		"localhost":                CodeLocalName,
		"router":                   CodeLocalName,
		"nas":                      CodeLocalName,
		"nas.local":                CodeLocalName,
		"printer.lan":              CodeLocalName,
		"host.docker.internal":     CodeLocalName,
		"gateway.docker.internal":  CodeLocalName,
		"metadata.google.internal": CodeLocalName,
		"foo.localhost":            CodeLocalName,
		"pc.home.arpa":             CodeLocalName,
		"hidden.onion":             CodeLocalName,
		// Not a host name.
		"":                    CodeInvalidTarget,
		"exa mple.com":        CodeInvalidTarget,
		"example.com/path":    CodeInvalidTarget,
		"user@example.com":    CodeInvalidTarget,
		"-bad.example.com":    CodeInvalidTarget,
		"bad-.example.com":    CodeInvalidTarget,
		"a..example.com":      CodeInvalidTarget,
		"under_score.example": CodeInvalidTarget,
		"bücher.de":           CodeInvalidTarget,
		"example.com\r\nx-y":  CodeInvalidTarget,
		"example.com%00":      CodeInvalidTarget,
	}
	for in, code := range bad {
		got, ref := NormalizeHost(in)
		if ref == nil || ref.Code != code || got != "" {
			t.Errorf("NormalizeHost(%q) = %q, %v; want refusal %s", in, got, ref, code)
		}
	}
	long := ""
	for len(long) < 260 {
		long += "abcdefgh."
	}
	if _, ref := NormalizeHost(long + "com"); ref == nil {
		t.Error("a name over 253 bytes must be refused")
	}
}

func TestHostList(t *testing.T) {
	l, err := ParseHostList("docs.python.org, .Example.org\n pkg.go.dev")
	if err != nil {
		t.Fatal(err)
	}
	if l.Len() != 3 {
		t.Fatalf("Len = %d, want 3", l.Len())
	}
	for host, want := range map[string]bool{
		"docs.python.org":      true,
		"evil.docs.python.org": false, // an exact entry covers only itself
		"python.org":           false,
		"example.org":          true,
		"a.b.example.org":      true,
		"evilexample.org":      false, // the dot before the suffix is required
		"example.org.evil.io":  false,
		"pkg.go.dev":           true,
	} {
		if got := l.Match(host); got != want {
			t.Errorf("Match(%q) = %v, want %v", host, got, want)
		}
	}
	// SECURITY: a bad entry is a configuration error, not a skipped line (fail closed).
	for _, bad := range []string{"10.0.0.1", "localhost", "exa mple..com", "*.example.org", "http://example.org"} {
		if _, err := ParseHostList("docs.python.org " + bad); err == nil {
			t.Errorf("ParseHostList accepted %q", bad)
		}
	}
	empty, err := ParseHostList("  ")
	if err != nil || empty.Len() != 0 || empty.Match("example.org") {
		t.Errorf("empty list: %v, %d", err, empty.Len())
	}
	// The built-in list must parse, or mode docs could not start.
	def, err := ParseHostList(DefaultDocsHosts)
	if err != nil || def.Len() < 10 {
		t.Fatalf("DefaultDocsHosts: %v, %d entries", err, def.Len())
	}
	for _, h := range []string{"github.com", "raw.githubusercontent.com", "pastebin.com", "gist.github.com"} {
		if def.Match(h) {
			t.Errorf("the built-in docs list must not hold a site of arbitrary user content: %s", h)
		}
	}
}

func TestPolicyCheckHost(t *testing.T) {
	allow, _ := ParseHostList("docs.python.org .example.org")
	block, _ := ParseHostList("bad.example.org .tracker.io")
	docs := Policy{Mode: ModeDocs, Allow: allow, Block: block}
	open := Policy{Mode: ModeOpen, Block: block}
	check := func(p Policy, host, want string) {
		t.Helper()
		ref := p.CheckHost(host)
		got := ""
		if ref != nil {
			got = ref.Code
		}
		if got != want {
			t.Errorf("mode %s CheckHost(%q) = %q, want %q", p.Mode, host, got, want)
		}
	}
	check(docs, "docs.python.org", "")
	check(docs, "www.example.org", "")
	check(docs, "news.ycombinator.com", CodeHostNotListed)
	check(docs, "bad.example.org", CodeHostBlocked) // a block wins over the allow-list
	check(open, "news.ycombinator.com", "")
	check(open, "x.tracker.io", CodeHostBlocked)
	// SECURITY: deny by default for a mode nobody chose.
	check(Policy{}, "docs.python.org", CodeHostNotListed)
	check(Policy{Mode: "everything"}, "docs.python.org", CodeHostNotListed)
}
