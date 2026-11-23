package gateway

// credits_test.go -- contributor credits and the contributor terms version (credits.go, node_approval.go; rank 9c).
// SECURITY tests: credits wait out the holding period and a strike voids them (no reward without a record); a
// node's token counts are capped by the request (CWE-20); the ledger is bounded (CWE-770) and its file fails closed
// (CWE-636); a contributor key must be an existing non-admin key; a key sees only its own credits (CWE-359); an
// approval under old terms gives no work; credits refuse settings that would leave them unaudited or unshared.

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ledgerAt is a ledger whose clock the test moves.
func ledgerAt(hold float64, file string) (*creditLedger, *time.Time) {
	now := time.Unix(1_800_000_000, 0)
	l := newCreditLedger(hold, file)
	l.now = func() time.Time { return now }
	return l, &now
}

func TestCreditLedgerHoldVoidAndCover(t *testing.T) {
	l, now := ledgerAt(7, "")
	l.served("k1", "node-a", 100)
	l.served("k1", "node-b", 50)
	v := l.view("k1")
	if v["pending"] != int64(150) || v["balance"] != int64(0) {
		t.Fatalf("before the holding period: %v", v)
	}
	// SECURITY: nothing is spendable before the holding period (design 5).
	if l.cover("k1", 1) {
		t.Fatal("pending credits were spent")
	}
	// A strike of node-b voids only its pending credits.
	l.void("node-b")
	if v = l.view("k1"); v["pending"] != int64(100) || v["voided"] != int64(50) {
		t.Fatalf("after a strike: %v", v)
	}
	*now = now.Add(7*24*time.Hour + time.Second)
	if v = l.view("k1"); v["balance"] != int64(100) || v["pending"] != int64(0) || v["earned"] != int64(100) {
		t.Fatalf("after the holding period: %v", v)
	}
	// A strike after maturing does not take earned credits back.
	l.void("node-a")
	if v = l.view("k1"); v["balance"] != int64(100) {
		t.Fatalf("a late strike took earned credits: %v", v)
	}
	// Overage 30: covered, 70 left. The same overage again is not charged twice.
	if !l.cover("k1", 30) || !l.cover("k1", 30) {
		t.Fatal("overage 30 not covered")
	}
	if v = l.view("k1"); v["balance"] != int64(70) || v["spent"] != int64(30) {
		t.Fatalf("after spending: %v", v)
	}
	// Overage 100 needs 70 more: only 70 are left, so the cap applies (and the balance is used up).
	if l.cover("k1", 100) {
		t.Fatal("an overage beyond the balance was covered")
	}
	if v = l.view("k1"); v["balance"] != int64(0) {
		t.Fatalf("balance after running out: %v", v)
	}
	if l.cover("nobody", 0) || l.view("nobody") != nil {
		t.Fatal("a key without a record has credits")
	}
}

// SECURITY: bounded ledger (CWE-770) and allow-listed keys (CWE-20).
func TestCreditLedgerBounds(t *testing.T) {
	l, now := ledgerAt(1, "")
	for i := 0; i < maxPendingCredits+50; i++ {
		*now = now.Add(2 * time.Hour) // no merging by time
		l.served("k", "n", 1)
	}
	if n := len(l.recs["k"].Pending); n > maxPendingCredits {
		t.Fatalf("%d pending entries", n)
	}
	total := int64(0)
	for _, p := range l.recs["k"].Pending {
		total += p.Tokens
	}
	if total+l.recs["k"].Balance != int64(maxPendingCredits+50) {
		t.Fatalf("tokens were lost: %d + %d", total, l.recs["k"].Balance)
	}
	l.served("bad key;", "n", 5)
	l.served("k", "n", -5)
	if l.recs["bad key;"] != nil {
		t.Fatal("an invalid key got a record")
	}
	for i := 0; i < maxContributors+5; i++ {
		l.recs[fmt.Sprintf("x%d", i)] = &contribRecord{}
	}
	l.served("newcomer", "n", 5)
	if l.recs["newcomer"] != nil {
		t.Fatal("the record table grew past its cap")
	}
}

// SECURITY: a node's own counts never become credits unchecked (CWE-20).
func TestCreditTokensCapped(t *testing.T) {
	body := Map{"messages": []Map{{"role": "user", "content": "hi"}}, "options": Map{"num_predict": 100.0}}
	if n := creditTokens(body, Map{"eval_count": 1e12, "prompt_eval_count": 1e12}); n > int64(100+2*EstimateTokens("hi")+64) {
		t.Fatalf("an inflated claim earned %d", n)
	}
	if n := creditTokens(body, Map{"eval_count": 40, "prompt_eval_count": 3}); n != 43 {
		t.Fatalf("ints from an attached node: %d", n)
	}
	for _, bad := range []any{-5.0, math.NaN(), math.Inf(1), "100", nil} {
		if n := creditTokens(body, Map{"eval_count": bad}); n != 0 {
			t.Errorf("%v earned %d", bad, n)
		}
	}
	if n := creditTokens(Map{}, Map{"eval_count": 1e9}); n != defaultCreditOutput {
		t.Fatalf("no num_predict: %d", n)
	}
	if n := creditTokens(Map{"options": Map{"num_predict": 1e9}}, Map{"eval_count": 1e9}); n != maxCreditOutput {
		t.Fatalf("huge num_predict: %d", n)
	}
	if creditTokens(body, nil) != 0 {
		t.Fatal("no answer earned credits")
	}
}

// SECURITY: the ledger file fails closed (CWE-636) and round-trips.
func TestCreditLedgerFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "credits.json")
	l, now := ledgerAt(1, p)
	l.served("k", "n", 10)
	*now = now.Add(48 * time.Hour)
	l.view("k") // matures
	l.save()
	l2, _ := ledgerAt(1, p)
	if err := l2.load(); err != nil || l2.view("k")["balance"] != int64(10) {
		t.Fatalf("round trip: %v %v", err, l2.view("k"))
	}
	if st, err := os.Stat(p); err == nil && st.Mode().Perm()&0o077 != 0 && !isWindows() {
		t.Fatalf("ledger mode %v", st.Mode())
	}
	for name, body := range map[string]string{
		"not json":         "{",
		"version":          `{"version":2,"records":{}}`,
		"bad key":          `{"version":1,"records":{"bad key":{"balance":1}}}`,
		"negative balance": `{"version":1,"records":{"k":{"balance":-1}}}`,
		"negative pending": `{"version":1,"records":{"k":{"pending":[{"node":"n","tokens":-1,"at":1}]}}}`,
		"null record":      `{"version":1,"records":{"k":null}}`,
	} {
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		l3, _ := ledgerAt(1, p)
		if err := l3.load(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	l4, _ := ledgerAt(1, filepath.Join(dir, "missing.json"))
	if err := l4.load(); err != nil {
		t.Fatalf("a missing file is an empty ledger: %v", err)
	}
}

func isWindows() bool { return os.PathSeparator == '\\' }

// creditsEnv is an attach gateway with approval, reputation and credits on.
func creditsEnv(t *testing.T, mod func(*Config)) *attachEnv {
	return setupAttach(t, func(c *Config) {
		c.NodeRequireApproval, c.Reputation, c.Credits, c.CreditsHoldDays = true, true, true, 1
		c.DefaultMinTrust = "public"
		if mod != nil {
			mod(c)
		}
	})
}

// End to end: a node approved for a contributor earns credits that carry the contributor's capped key past its cap
// once the holding period is over; a strike voids pending credits; a key sees only its own credits.
func TestContributorCreditsEndToEnd(t *testing.T) {
	ae := creditsEnv(t, nil)
	g := ae.gw
	contrib := ae.call("POST", "/v1/admin/keys", adminKey, Map{"name": "contributor", "monthly_token_cap": 0})
	eq(t, contrib.status, 201, contrib.text)
	cid, ckey := contrib.json["id"].(string), contrib.json["key"].(string)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	// SECURITY: the contributor must be an existing non-admin key.
	for _, bad := range []any{"no-such-key", "admin-root", "bad key;", 7.0} {
		if r := ae.call("POST", "/v1/admin/nodes/approve", adminKey, Map{"peer_id": f.peer, "trust": "public", "contributor_key": bad}); r.status != 400 {
			t.Errorf("contributor_key %v: %d", bad, r.status)
		}
	}
	a := ae.call("POST", "/v1/admin/nodes/approve", adminKey, Map{"peer_id": f.peer, "trust": "public", "contributor_key": cid})
	eq(t, a.status, 200, a.text)

	// Before any credits the capped key (cap 0) is refused.
	eq(t, ae.call("POST", "/api/chat", ckey, chat("hi", Map{"stream": false})).status, 429, "capped key without credits")
	user := ae.userKey(-1)
	eq(t, ae.call("POST", "/api/chat", user, chat("hi", Map{"stream": false})).status, 200, "chat")
	u := ae.call("GET", "/v1/usage", ckey, nil)
	c, _ := u.json["credits"].(Map)
	if c == nil || c["pending"].(float64) <= 0 || c["balance"].(float64) != 0 {
		t.Fatalf("pending credits after served work: %v", u.json)
	}
	// SECURITY: another key sees no credits of the contributor (CWE-359).
	if o := ae.call("GET", "/v1/usage", user, nil); o.json["credits"] != nil {
		t.Fatalf("another key sees credits: %v", o.json)
	}
	// Still pending: the cap applies.
	eq(t, ae.call("POST", "/api/chat", ckey, chat("hi", Map{"stream": false})).status, 429, "pending credits are not spendable")

	// After the holding period they carry the key past its cap.
	later := time.Now().Add(25 * time.Hour)
	g.credits.mu.Lock()
	g.credits.now = func() time.Time { return later }
	g.credits.mu.Unlock()
	eq(t, ae.call("POST", "/api/chat", ckey, chat("hi", Map{"stream": false})).status, 200, "credits cover the cap")
	adm := ae.call("GET", "/v1/admin/usage", adminKey, nil)
	found := false
	for _, r := range adm.json["usage"].([]any) {
		if r.(Map)["key_id"] == cid && r.(Map)["credits"] != nil {
			found = true
		}
	}
	if !found {
		t.Fatalf("admin usage lacks the credits: %s", adm.text)
	}

	// A strike voids what is pending now.
	eq(t, ae.call("POST", "/api/chat", user, chat("hi", Map{"stream": false})).status, 200, "chat")
	n := attachedNodes(g)[0]
	if !g.Reg.Strike(n.Name, 1, "canary_mismatch", false) {
		t.Fatal("strike not applied")
	}
	v := g.credits.view(cid)
	if v["pending"] != int64(0) || v["voided"].(int64) <= 0 {
		t.Fatalf("a strike did not void pending credits: %v", v)
	}

	// Checks earn nothing.
	before := g.credits.view(cid)["pending"]
	g.creditServed(n, chat("hi", nil), Map{"eval_count": 5.0}, true)
	if g.credits.view(cid)["pending"] != before {
		t.Fatal("a check earned credits")
	}
}

// SECURITY: after the contributor terms change, approvals under the old version give no work (NIST AC-3).
func TestContributorTermsVersion(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.NodeRequireApproval, c.ContributorTermsVersion = true, "2026-11" })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	for _, tv := range []any{nil, "2026-10", 1.0} {
		b := Map{"peer_id": f.peer}
		if tv != nil {
			b["terms_version"] = tv
		}
		if r := ae.call("POST", "/v1/admin/nodes/approve", adminKey, b); r.status != 400 {
			t.Errorf("terms_version %v: %d", tv, r.status)
		}
	}
	a := ae.call("POST", "/v1/admin/nodes/approve", adminKey, Map{"peer_id": f.peer, "terms_version": "2026-11"})
	eq(t, a.status, 200, a.text)
	eq(t, a.json["approved"].(Map)["terms_version"], "2026-11", "recorded terms")
	k := ae.userKey(-1)
	eq(t, ae.call("POST", "/api/chat", k, chat("hi", Map{"stream": false})).status, 200, "chat under current terms")
	// The operator publishes new terms.
	ae.gw.Cfg.ContributorTermsVersion = "2026-12"
	f.sendCaps(0, 16, 4) // the next capabilities re-sync drops it from routing
	if n := attachedNodes(ae.gw); len(n) != 0 {
		t.Fatalf("a node under old terms is still routed: %+v", n)
	}
	l := ae.call("GET", "/v1/admin/nodes/attached", adminKey, nil)
	n0 := l.json["nodes"].([]any)[0].(Map)
	if n0["approved"] != false || n0["terms_outdated"] != true {
		t.Fatalf("listing: %v", n0)
	}
	if r := ae.call("POST", "/api/chat", k, chat("hi", Map{"stream": false})); r.status < 400 {
		t.Fatalf("chat with only an outdated approval = %d", r.status)
	}
}

// Credits need audited work from approved nodes and a single ledger.
func TestCreditsConfig(t *testing.T) {
	for name, mod := range map[string]func(*Config){
		"without reputation": func(c *Config) { c.Credits, c.NodeRequireApproval, c.NodeListen = true, true, "127.0.0.1:0" },
		"without approval":   func(c *Config) { c.Credits, c.Reputation = true, true },
		"with redis": func(c *Config) {
			c.Credits, c.Reputation, c.NodeRequireApproval, c.NodeListen, c.RedisURL = true, true, true, "127.0.0.1:0", "redis://127.0.0.1:6379"
		},
		"hold zero":       func(c *Config) { c.CreditsHoldDays = 0 },
		"hold too long":   func(c *Config) { c.CreditsHoldDays = 91 },
		"file without on": func(c *Config) { c.CreditsFile = "/x.json" },
		"bad terms": func(c *Config) {
			c.ContributorTermsVersion, c.NodeRequireApproval, c.NodeListen = "v 1", true, "127.0.0.1:0"
		},
		"terms no approval": func(c *Config) { c.ContributorTermsVersion = "v1" },
	} {
		c := DefaultConfig()
		c.AdminKey, c.EnrollToken, c.SigningKey = adminKey, enroll, signKey
		mod(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
