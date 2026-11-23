package gateway

// Tests for open enrollment (GATEWAY_NODE_OPEN_ENROLLMENT): tokenless attach, public trust only,
// the cap, and no downgrade of a token session. SECURITY: CWE-306, CWE-770, CWE-269.

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func openCfg(c *Config) { c.NodeOpenEnrollment, c.NodeOpenMax = true, 2 }

func TestOpenEnrollmentOffByDefault(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	if st, _, _ := f.hello(""); st != 401 {
		t.Fatalf("tokenless hello = %d, want 401 when open enrollment is off", st)
	}
}

func TestOpenEnrollmentPublicTrustOnly(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { openCfg(c); c.NodeTrust = "trusted" })
	open := newFakeNode(t, ae)
	open.attach("") // no token
	tok := newFakeNode(t, ae)
	tok.attach(enroll)
	var gotOpen, gotTok Trust = TrustPrivate, TrustPublic
	for _, n := range attachedNodes(ae.gw) {
		if n.Attached && n.attachPeer == open.peer {
			gotOpen = n.Trust()
		}
		if n.attachPeer == tok.peer {
			gotTok = n.Trust()
		}
	}
	if gotOpen != TrustPublic {
		t.Fatalf("open node trust = %v, want public", gotOpen)
	}
	if gotTok != TrustTrusted {
		t.Fatalf("token node trust = %v, want trusted (GATEWAY_NODE_TRUST)", gotTok)
	}
}

func TestOpenEnrollmentCap(t *testing.T) {
	ae := setupAttach(t, openCfg)
	a, b, c := newFakeNode(t, ae), newFakeNode(t, ae), newFakeNode(t, ae)
	a.attach("")
	b.attach("")
	if st, _, _ := c.hello(""); st != 503 {
		t.Fatalf("third open hello = %d, want 503", st)
	}
	// A token holder is not limited by the open cap.
	c.attach(enroll)
	// A known open peer re-attaching keeps its slot.
	if st, _, _ := a.hello(""); st != 200 {
		t.Fatalf("re-hello of an open peer = %d, want 200", st)
	}
}

func TestOpenEnrollmentNoDowngradeOfTokenSession(t *testing.T) {
	ae := setupAttach(t, openCfg)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	if st, _, _ := f.hello(""); st != 401 {
		t.Fatalf("tokenless hello for a token peer = %d, want 401", st)
	}
}

func TestOpenEnrollmentConfig(t *testing.T) {
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		c.NodeListen, c.NodeKeyFile = "127.0.0.1:8090", "/tmp/k"
		c.NodeOpenEnrollment = true
		return c
	}
	if c := base(); c.Validate() != nil {
		t.Fatalf("valid open enrollment config rejected: %v", c.Validate())
	}
	for name, mutate := range map[string]func(*Config){
		"no node port":    func(c *Config) { c.NodeListen = "" },
		"with allow-list": func(c *Config) { c.NodeAllowedPeers = []string{strings.Repeat("a", 40)} },
		"cap zero":        func(c *Config) { c.NodeOpenMax = 0 },
		"cap too large":   func(c *Config) { c.NodeOpenMax = 5000 },
	} {
		c := base()
		mutate(&c)
		if c.Validate() == nil {
			t.Fatalf("%s accepted", name)
		}
	}
	// Advertised enrollment must match the real door in both directions.
	cfg := discCfg()
	cfg.NodeOpenEnrollment, cfg.DiscoveryEnrollment = true, "open"
	if err := validDiscoveryConfig(&cfg); err != nil {
		t.Fatalf("open + advertise refused: %v", err)
	}
	cfg.DiscoveryEnrollment = "closed"
	if err := validDiscoveryConfig(&cfg); err == nil {
		t.Fatal("advertising closed while the door is open must be refused")
	}
	cfg = discCfg()
	cfg.DiscoveryEnrollment = "open"
	if err := validDiscoveryConfig(&cfg); err == nil {
		t.Fatal("advertising open while the door is closed must be refused")
	}
}

// SECURITY (rank 9c, Sybil cost): each address may bring only a few NEW open keys a day (CWE-770); a key already
// counted reconnects freely, token holders are not limited, and a new day starts a new window.
func TestOpenEnrollmentPerAddressLimit(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { openCfg(c); c.NodeOpenMax, c.NodeOpenPerAddressDay = 20, 2 })
	a, b, c := newFakeNode(t, ae), newFakeNode(t, ae), newFakeNode(t, ae)
	a.attach("")
	b.attach("")
	if st, _, _ := c.hello(""); st != 429 {
		t.Fatalf("third new key from one address = %d, want 429", st)
	}
	if st, _, _ := a.hello(""); st != 200 {
		t.Fatalf("a counted key reconnecting = %d, want 200", st)
	}
	c.attach(enroll) // token holders are not limited
	d := newFakeNode(t, ae)
	ae.gw.attach.mu.Lock()
	later := time.Now().Add(enrollWindow + time.Minute)
	ae.gw.attach.now = func() time.Time { return later }
	ae.gw.attach.mu.Unlock()
	if st, _, _ := d.hello(""); st != 200 {
		t.Fatalf("a new key the next day = %d, want 200", st)
	}
}

func TestEnrollLimiterRanges(t *testing.T) {
	now := time.Now()
	l := newEnrollLimiter(2, 3)
	steps := []struct {
		ip, pid string
		ok      bool
		why     string
	}{
		{"203.0.113.1", "k1", true, ""},
		{"203.0.113.1", "k1", true, ""}, // the same key again
		{"203.0.113.1", "k2", true, ""},
		{"203.0.113.1", "k3", false, "address"},
		{"203.0.113.2", "k3", true, ""},       // same /24: the range's third key
		{"203.0.113.3", "k4", false, "range"}, // the /24 is full
		{"198.51.100.1", "k4", true, ""},      // another range
		{"2001:db8:1:1::1", "v1", true, ""},
		{"2001:db8:1:1::2", "v2", true, ""}, // same /64 = same address
		{"2001:db8:1:1::3", "v3", false, "address"},
		{"2001:db8:1:2::1", "v3", true, ""},          // other /64, same /56
		{"2001:db8:1:3::1", "v4", false, "range"},    // the /56 is full
		{"::ffff:203.0.113.9", "k9", false, "range"}, // IPv4-mapped is the IPv4 range
		{"not-an-ip", "x", false, "bad_address"},
	}
	for _, s := range steps {
		if ok, why := l.admit(s.ip, s.pid, now); ok != s.ok || why != s.why {
			t.Errorf("%s %s: got %v %q, want %v %q", s.ip, s.pid, ok, why, s.ok, s.why)
		}
	}
	// SECURITY: the window table is bounded; when full of live windows a new address is refused (CWE-400).
	l2 := newEnrollLimiter(1000, 1000)
	for i := 0; len(l2.wins) < maxEnrollWindows-1; i++ {
		l2.admit(fmt.Sprintf("10.%d.%d.1", i/256, i%256), "k", now)
	}
	if ok, why := l2.admit("192.0.2.200", "z", now); ok || why != "full" {
		t.Fatalf("a full table admitted a new address: %v %q", ok, why)
	}
	if ok, _ := l2.admit("192.0.2.200", "z", now.Add(enrollWindow+time.Second)); !ok {
		t.Fatal("expired windows were not pruned")
	}
}
