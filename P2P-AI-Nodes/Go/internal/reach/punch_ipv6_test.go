package reach

// punch_ipv6_test.go: tests of the IPv6 direct path (rank 8, punch.go interfaceCands, socketTakesIPv6,
// publicPerFamily, punchTargets, punchServer.answer): a host's global IPv6 addresses become candidates (at most 2,
// never link-local, unique-local or loopback, never on an IPv4-only socket); the gateway accepts one public address
// per family and refuses two of one family (R4, CWE-406); the same-NAT rule looks at IPv4 only, so IPv6 candidates
// never unlock someone's LAN. Documentation ranges (RFC 3849, RFC 5737) stand in for real addresses.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestInterfaceCandsIPv6(t *testing.T) {
	pfx := func(ss ...string) []netip.Prefix {
		var out []netip.Prefix
		for _, s := range ss {
			out = append(out, netip.MustParsePrefix(s))
		}
		return out
	}
	addrs := pfx("127.0.0.1/8", "::1/128", "fe80::1/64", "fd12:3456::1/64", "192.168.1.9/24", "203.0.113.5/24",
		"2001:db8:1::10/64", "2001:db8:1::11/64", "2001:db8:1::12/64", "ff02::1/128", "10.0.0.2/8")
	got := candText(interfaceCands(addrs, 4000, true))
	want := []string{"[2001:db8:1::10]:4000", "[2001:db8:1::11]:4000", "192.168.1.9:4000", "10.0.0.2:4000"}
	if !slices.Equal(got, want) {
		t.Fatalf("dual-stack socket: %v, want %v", got, want)
	}
	// SECURITY: an IPv4-only socket offers no IPv6 address; a public IPv4 interface address is never a host
	// candidate (STUN finds the public address), and loopback, link-local, ULA and multicast never appear (CWE-918).
	got = candText(interfaceCands(addrs, 4000, false))
	if !slices.Equal(got, []string{"192.168.1.9:4000", "10.0.0.2:4000"}) {
		t.Fatalf("IPv4 socket: %v", got)
	}
}

func TestSocketTakesIPv6(t *testing.T) {
	for _, c := range []struct {
		ip   net.IP
		want bool
	}{{net.IPv6unspecified, true}, {nil, true}, {net.ParseIP("2001:db8::1"), true}, {net.IPv4zero, false},
		{net.IPv4(127, 0, 0, 1), false}, {net.IP{127, 0, 0, 1}, false}} {
		if got := socketTakesIPv6(&net.UDPAddr{IP: c.ip, Port: 1}); got != c.want {
			t.Errorf("%v: %t", c.ip, got)
		}
	}
	if socketTakesIPv6(nil) {
		t.Error("nil address")
	}
	// The agent's default bind is dual-stack where the system allows it.
	c, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil {
		t.Skip(err)
	}
	defer c.Close()
	t.Logf("default bind %v takes IPv6: %t", c.LocalAddr(), socketTakesIPv6(c.LocalAddr().(*net.UDPAddr)))
}

func TestPunchTargetsIPv6(t *testing.T) {
	ap := func(ss ...string) []netip.AddrPort {
		var out []netip.AddrPort
		for _, s := range ss {
			out = append(out, netip.MustParseAddrPort(s))
		}
		return out
	}
	peer := ap("[2001:db8:2::7]:4000", "203.0.113.7:4000", "192.168.1.5:4000")
	// Same public IPv4 (the same NAT), and each side also has its own IPv6: the LAN address is used, IPv6 too.
	if got := punchTargets(peer, ap("[2001:db8:3::9]:9", "203.0.113.7:9", "192.168.1.9:9"), false); len(got) != 3 {
		t.Errorf("same NAT with IPv6: %v", got)
	}
	// SECURITY: different IPv4 NATs: IPv6 does not count as "the same NAT", so the peer's LAN address is not probed.
	got := punchTargets(peer, ap("[2001:db8:2::8]:9", "198.51.100.1:9"), false)
	if len(got) != 2 || slices.Contains(got, netip.MustParseAddrPort("192.168.1.5:4000")) {
		t.Errorf("other NAT: %v", got)
	}
	if v4, v6 := publicPerFamily(peer); v4 != 1 || v6 != 1 {
		t.Errorf("per family: %d %d", v4, v6)
	}
}

func TestPunchAnswerOnePublicPerFamily(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	logs := &logSink{}
	cfg, err := tunnelDefaults(TunnelConfig{RelayAddr: "127.0.0.1:1", RelayName: testRelayName, Key: key,
		Forward: map[int]string{1: "127.0.0.1:1"}, Logf: logs.logf, PunchBind: "127.0.0.1:0", Punch: true,
		AllowLoopback: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ps, err := startPunchServer(ctx, cfg, make(chan struct{}, 1))
	if err != nil {
		t.Fatal(err)
	}
	ask := func(c ...string) bool {
		_, ok := ps.answer(ctx, controlMsg{T: "punch", ID: strings.Repeat("ab", 16), Nonce: strings.Repeat("ab", 32),
			Cands: c}, nil)
		return ok
	}
	if !ask("203.0.113.7:1", "[2001:db8::7]:1") {
		t.Fatalf("one IPv4 and one IPv6 public address refused: %s", logs.all())
	}
	// SECURITY: two public addresses of one family are refused, for IPv6 as for IPv4 (R4, CWE-406).
	if ask("[2001:db8::7]:1", "[2001:db8::8]:1") {
		t.Error("two public IPv6 addresses answered")
	}
	if ask("203.0.113.7:1", "198.51.100.7:1", "[2001:db8::7]:1") {
		t.Error("two public IPv4 addresses answered")
	}
}
