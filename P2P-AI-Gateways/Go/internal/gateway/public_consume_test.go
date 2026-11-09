package gateway

// Tests for open joining on the federation hub (GATEWAY_FEDERATION_HUB_OPEN), the consume side of
// the public network. SECURITY: CWE-306, CWE-770, CWE-269.

import "testing"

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
