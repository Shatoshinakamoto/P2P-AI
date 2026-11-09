package gateway

// Tests for open joining on the federation hub (GATEWAY_FEDERATION_HUB_OPEN), the consume side of
// the public network. SECURITY: CWE-306, CWE-770, CWE-269.

import (
	"context"
	"strings"
	"testing"
)

func openHub(c *Config) { c.FederationHubOpen, c.FederationHubOpenMax = true, 2 }

func TestHubOpenOffByDefault(t *testing.T) {
	he := newHubEnv(t, nil)
	if st := he.rawMember(t, "").join(); st != 401 {
		t.Fatalf("tokenless join = %d, want 401 when open joining is off", st)
	}
}

func TestHubOpenJoinAutoApprovedPublicOnly(t *testing.T) {
	he := newHubEnv(t, openHub)
	rm := he.rawMember(t, "")
	if st := rm.join(); st != 200 {
		t.Fatalf("tokenless join = %d, want 200", st)
	}
	m := he.member(t, rm.id)
	if m["status"] != "approved" || m["trust"] != "public" {
		t.Fatalf("open member = %v, want approved at public", m)
	}
	// Its capacity is offered only at the public level: no trusted entry may appear.
	if st, _ := rm.beat(capRec(Map{"public": 1}, nil)); st != 200 {
		t.Fatalf("beat = %d", st)
	}
	he.env.gw.Reg.mu.Lock()
	defer he.env.gw.Reg.mu.Unlock()
	for _, n := range he.env.gw.Reg.Nodes {
		if n.Trust() != TrustPublic {
			t.Fatalf("open member produced a %v entry", n.Trust())
		}
	}
}

func TestHubOpenCapAndNoDowngrade(t *testing.T) {
	he := newHubEnv(t, openHub)
	a, b, c := he.rawMember(t, ""), he.rawMember(t, ""), he.rawMember(t, "")
	if a.join() != 200 || b.join() != 200 {
		t.Fatal("first two open joins must succeed")
	}
	if st := c.join(); st != 503 {
		t.Fatalf("third open join = %d, want 503", st)
	}
	// A token holder is not limited by the open cap.
	tc := he.rawMember(t, he.token(t, "tok"))
	if st := tc.join(); st != 200 {
		t.Fatalf("token join = %d, want 200", st)
	}
	// The token member starts pending: a token never gets auto-approval.
	if m := he.member(t, tc.id); m["status"] != "pending" {
		t.Fatalf("token member = %v, want pending", m)
	}
	// A token member cannot be re-joined tokenless (no downgrade or hijack of its record).
	tc.token = ""
	if st := tc.join(); st != 403 {
		t.Fatalf("tokenless rejoin of a token member = %d, want 403", st)
	}
	// A revoked open member stays out.
	if _, e := he.h.revokeMember(a.id, "test"); e != nil {
		t.Fatal(e)
	}
	if st := a.join(); st != 403 {
		t.Fatalf("revoked open member rejoin = %d, want 403", st)
	}
}

func TestHubOpenConfig(t *testing.T) {
	dir := t.TempDir()
	for _, max := range []int{0, 5000} {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		hubConfig(dir)(&c)
		c.FederationHubOpen, c.FederationHubOpenMax = true, max
		if c.Validate() == nil {
			t.Fatalf("open cap %d accepted", max)
		}
	}
}

func TestAdvertCarriesHubOnlyWhenOpen(t *testing.T) {
	cfg := discCfg()
	cfg.FederationHub, cfg.FederationHubOpen, cfg.FederationHubOpenMax = "on", true, 5
	cfg.NodeOpenEnrollment, cfg.DiscoveryEnrollment = true, "open"
	cfg.NodeRequireApproval = false
	cfg.DiscoveryHubURL = "https://gw.example.org:8443"
	if err := validDiscoveryConfig(&cfg); err != nil {
		t.Fatalf("good open hub config refused: %v", err)
	}
	pub := make([]byte, 32)
	pub[0] = 7
	d := testDiscovery(t, &Gateway{Cfg: cfg, hub: &fedHub{pub: pub}})
	text, err := d.buildAdvert(1, 1800000000, "gw-1", strings.Repeat("11", 32), nil, map[string]any{"private": 0, "trusted": 0, "public": 0})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"offers_public":true`, `"hub_url":"https://gw.example.org:8443/"`, `"hub_public_key":"07` + strings.Repeat("00", 31) + `"`} {
		if !strings.Contains(text, want) {
			t.Fatalf("advertisement lacks %s: %s", want, text)
		}
	}
	// Rules that keep the advertisement honest.
	bad := map[string]func(c *Config){
		"url without open hub": func(c *Config) { c.FederationHubOpen = false },
		"open hub without url": func(c *Config) { c.DiscoveryHubURL = "" },
		"private url":          func(c *Config) { c.DiscoveryHubURL = "https://10.0.0.5:8443" },
		"http url":             func(c *Config) { c.DiscoveryHubURL = "http://gw.example.org" },
	}
	for name, mod := range bad {
		c := cfg
		mod(&c)
		if validDiscoveryConfig(&c) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// An offering member joins an open hub with no token. Its work runs only on nodes that opted in
// (serve_public_network); a node that did not is never used, even when it is the only one.
func TestOfferingMemberOnlyUsesOptedInNodes(t *testing.T) {
	he := newHubEnv(t, openHub)
	mg := he.realMemberWith(t, "", func(c *Config) {
		c.FederationOpen, c.FederationTokenFile, c.FederationMinNodeTrust = true, "", "public"
	})
	if err := mg.m.connect(context.Background()); err != nil {
		t.Fatalf("open connect: %v", err)
	}
	if err := mg.m.heartbeat(context.Background()); err != nil {
		t.Fatalf("heartbeat: %v", err)
	}
	if m := he.member(t, mg.m.memberID); m == nil || m["status"] != "approved" || m["trust"] != "public" {
		t.Fatalf("open member: %v", m)
	}
	user := he.keyWithTrust(t, "public")
	// The node did not opt in: the request fails and the node gets no work.
	r := mg.drive(t, he.chatAsync(user, chat("stranger", nil)))
	if r.status == 200 {
		t.Fatalf("a node that did not opt in served public work: %s", r.text)
	}
	mg.node.mu.Lock()
	hits := mg.node.hits
	mg.node.mu.Unlock()
	if hits != 0 {
		t.Fatalf("non-opted node got %d request(s)", hits)
	}
	// Once the node opts in, the same request is served.
	mg.env.gw.Reg.mu.Lock()
	for _, n := range mg.env.gw.Reg.Nodes {
		n.ServesPublic = true
	}
	mg.env.gw.Reg.mu.Unlock()
	r = mg.drive(t, he.chatAsync(user, chat("stranger", nil)))
	if r.status != 200 {
		t.Fatalf("opted-in node did not serve: %d %s", r.status, r.text)
	}
}

func TestFederationOpenConfig(t *testing.T) {
	base := func() Config {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		c.Federation, c.FederationURL = "on", "https://hub.example.org"
		c.FederationHubKeys = []string{strings.Repeat("ab", 32)}
		c.FederationKeyFile = "/tmp/fk"
		c.FederationOpen = true
		return c
	}
	if c := base(); c.Validate() != nil {
		t.Fatalf("open member config refused: %v", c.Validate())
	}
	c := base()
	c.FederationTokenFile = "/tmp/t"
	if c.Validate() == nil {
		t.Fatal("open join with a token file must be refused")
	}
	c = base()
	c.FederationOpen = false
	if c.Validate() == nil {
		t.Fatal("a closed member without a token file must be refused")
	}
}

// serve_public_network comes from the node's capabilities as a strict boolean; the gateway never
// sends public-network work to a node that did not say true, and the command carries the origin.
func TestAttachedNodePublicNetworkOptIn(t *testing.T) {
	for name, tc := range map[string]struct {
		caps Map
		want bool
	}{"absent": {nil, false}, "false": {Map{"serve_public_network": false}, false}, "string": {Map{"serve_public_network": "true"}, false}, "true": {Map{"serve_public_network": true}, true}} {
		ae := setupAttach(t, nil)
		f := newFakeNode(t, ae)
		f.extraCaps = tc.caps
		f.attach(enroll)
		nodes := attachedNodes(ae.gw)
		if len(nodes) != 1 {
			t.Fatalf("%s: %d nodes", name, len(nodes))
		}
		want := tc.want
		if name == "false" {
			want = false
		}
		if nodes[0].ServesPublic != want {
			t.Fatalf("%s: ServesPublic = %v, want %v", name, nodes[0].ServesPublic, want)
		}
		if !want {
			resp, err := ae.gw.attach.dispatchOrigin(context.Background(), nodes[0], Map{"model": "m", "messages": []any{Map{"role": "user", "content": "x"}}}, originPublicNetwork)
			if err != nil || resp.StatusCode != 503 {
				t.Fatalf("%s: dispatch to a non-serving node = %v %v, want 503", name, resp, err)
			}
		}
	}
}
