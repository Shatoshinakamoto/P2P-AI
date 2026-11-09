package gateway

// Tests for open enrollment (GATEWAY_NODE_OPEN_ENROLLMENT): tokenless attach, public trust only,
// the cap, and no downgrade of a token session. SECURITY: CWE-306, CWE-770, CWE-269.

import (
	"strings"
	"testing"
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
