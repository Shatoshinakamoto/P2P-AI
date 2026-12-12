// guardrail_test.go — tests for the shared agent guardrail (port of nexus-engine mcp_nx::guardrail).
//
// The vector test pins the exact action/chain hashes the Rust code produces (sent by the nexus-engine
// Artex thread, 2026-12-08), so the Go and Rust audit trails stay byte-compatible (NIST AU-10).
// The other tests feed hostile inputs: out-of-scope hosts and IP literals, path traversal (CWE-22),
// shell-style argv tricks (CWE-78), budget exhaustion (CWE-400) and trail tampering.
package guardrail

import (
	"testing"
)

func netProfile() Profile {
	p := LockedDown()
	if err := p.Scope.AllowHost("api.example.com"); err != nil {
		panic(err)
	}
	return p
}

// TestRustVectors checks the cross-language vectors from the nexus-engine guardrail.
func TestRustVectors(t *testing.T) {
	r := NewRun(netProfile())
	v0, e0, err := r.Check(Action{Kind: KindNet, Host: "api.example.com", Port: 443}, 1000)
	if err != nil || v0.Code != "allow" {
		t.Fatalf("seq0: %v %v", v0, err)
	}
	if got := (Action{Kind: KindNet, Host: "api.example.com", Port: 443}).canonical(); got != `{"host":"api.example.com","k":"net","port":443}` {
		t.Fatalf("canonical: %s", got)
	}
	if e0.ActionSHA256 != "75849fa73a318d7e4cb757c9469800ee9a69b0d7e059c56d115a5efa40a29f88" ||
		e0.ChainSHA256 != "d119c982f1a56d8c2836a5913dd6ed8d703dd0559f8807fdda973e9658de5ed0" {
		t.Fatalf("seq0 hashes: %+v", e0)
	}
	v1, e1, _ := r.Check(Action{Kind: KindNet, Host: "evil.com", Port: 443}, 1001)
	if v1.Code != "out_of_scope" {
		t.Fatalf("seq1: %v", v1)
	}
	if e1.ActionSHA256 != "7faaf549c9f9785c7a9649444603d9afb90c93bee5073d4214e46330eed97cb5" ||
		e1.ChainSHA256 != "c47c9388178b9ed5fdb7da32da5c0996ea23cc74258e60483f13ed685ce55895" {
		t.Fatalf("seq1 hashes: %+v", e1)
	}
	if !VerifyAudit(r.Audit()) {
		t.Fatal("trail should verify")
	}
}

func TestCanonicalForms(t *testing.T) {
	cases := map[string]Action{
		`{"est":12,"k":"tool","level":"write","tool":"fs:write_file"}`: {Kind: KindTool, Tool: "fs:write_file", ToolLevel: Write, EstTokens: 12},
		`{"argv":["git","status"],"k":"exec"}`:                         {Kind: KindExec, Argv: []string{"git", "status"}},
		`{"k":"read","path":"/srv/a\"b\n"}`:                            {Kind: KindRead, Path: "/srv/a\"b\n"},
		`{"k":"write","path":"/srv/\u0001"}`:                           {Kind: KindWrite, Path: "/srv/\x01"},
	}
	for want, a := range cases {
		if got := a.canonical(); got != want {
			t.Errorf("got %s want %s", got, want)
		}
	}
}

func TestHostScope(t *testing.T) {
	var s Scope
	if err := s.AllowHost("*.corp.example"); err != nil {
		t.Fatal(err)
	}
	for h, want := range map[string]bool{
		"corp.example": true, "a.corp.example": true, "A.Corp.Example": true,
		"evilcorp.example": false, "corp.example.evil.com": false, "10.0.0.1": false, "::1": false, "": false,
	} {
		if got := s.HostInScope(h); got != want {
			t.Errorf("%q: got %v", h, got)
		}
	}
	for _, bad := range []string{"", "*", "1.2.3.4", "a b", "*.", "x/y"} {
		if s.AllowHost(bad) == nil {
			t.Errorf("AllowHost(%q) should fail", bad)
		}
	}
}

func TestPathScope(t *testing.T) {
	var s Scope
	if err := s.AllowRoot("/srv/project"); err != nil {
		t.Fatal(err)
	}
	if s.AllowRoot("relative") == nil {
		t.Fatal("relative root accepted")
	}
	for p, want := range map[string]bool{
		"/srv/project": true, "/srv/project/a/b.txt": true, "/srv/project/../etc/passwd": false,
		"/srv/projectX/a": false, "relative/a": false, "/srv/project/./x/../y": true,
	} {
		if got := s.PathInScope(p); got != want {
			t.Errorf("%q: got %v", p, got)
		}
	}
}

func TestArgvRules(t *testing.T) {
	var r ArgvRules
	if err := r.AllowPrefix([]string{"git", "status"}); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		argv []string
		ok   bool
	}{
		{[]string{"git", "status"}, true},
		{[]string{"git", "status", "--short"}, true},
		{[]string{"git", "push"}, false},
		{[]string{"git", "status;rm -rf /"}, false},
		{[]string{"git"}, false},
		{nil, false},
	} {
		if got := r.ArgvAllowed(c.argv); got != c.ok {
			t.Errorf("%q: got %v", c.argv, got)
		}
	}
}

func TestToolChecks(t *testing.T) {
	p := LockedDown()
	p.Budget.MaxSideEffects = 1
	r := NewRun(p)
	if v, _, _ := r.Check(Action{Kind: KindTool, Tool: "bad tool"}, 0); v.Code != "bad_tool_id" {
		t.Fatalf("got %v", v)
	}
	if v, _, _ := r.Check(Action{Kind: KindTool, Tool: "read_file", ToolLevel: Readonly, EstTokens: 5}, 0); v.Code != "allow" {
		t.Fatalf("got %v", v)
	}
	if v, _, _ := r.Check(Action{Kind: KindTool, Tool: "fs:rm", ToolLevel: Destructive}, 0); v.Code != "needs_approval" || v.Level != "destructive" {
		t.Fatalf("got %v", v)
	}
	if v, _, _ := r.Check(Action{Kind: KindTool, Tool: "fs:write", ToolLevel: Write}, 0); v.Code != "side_effect_budget" {
		t.Fatalf("got %v", v)
	}
	if _, tok, se := r.Spent(); tok != 5 || se != 1 {
		t.Fatalf("spent tok=%d se=%d", tok, se)
	}
}

func TestBudgets(t *testing.T) {
	p := LockedDown()
	p.Budget = Budget{MaxTurns: 2, MaxTokens: 10, MaxSideEffects: 5}
	r := NewRun(p)
	if v, _, _ := r.Check(Action{Kind: KindTool, Tool: "t", EstTokens: 11}, 0); v.Code != "token_budget" {
		t.Fatalf("got %v", v)
	}
	if v, _, _ := r.Check(Action{Kind: KindTool, Tool: "t", EstTokens: 10}, 0); v.Code != "allow" {
		t.Fatalf("got %v", v)
	}
	if v, _, _ := r.Check(Action{Kind: KindTool, Tool: "t"}, 0); v.Code != "turn_budget" {
		t.Fatalf("got %v", v)
	}
}

func TestNoiseBucket(t *testing.T) {
	p := netProfile()
	p.Noise = Noise{Capacity: 2, RefillPerSec: 1}
	r := NewRun(p)
	a := Action{Kind: KindNet, Host: "api.example.com", Port: 443}
	for i, want := range []string{"allow", "allow", "target_rate"} {
		if v, _, _ := r.Check(a, 0); v.Code != want {
			t.Fatalf("call %d: %v", i, v)
		}
	}
	if v, _, _ := r.Check(a, 1000); v.Code != "allow" {
		t.Fatalf("after refill: %v", v)
	}
}

func TestApprovalThreshold(t *testing.T) {
	p := LockedDown()
	p.ApprovalAt = Write
	if err := p.Scope.AllowRoot("/w"); err != nil {
		t.Fatal(err)
	}
	r := NewRun(p)
	if v, _, _ := r.Check(Action{Kind: KindWrite, Path: "/w/x"}, 0); v.Code != "needs_approval" || v.Level != "write" {
		t.Fatalf("got %v", v)
	}
	if v, _, _ := r.Check(Action{Kind: KindRead, Path: "/w/x"}, 0); v.Code != "allow" {
		t.Fatalf("got %v", v)
	}
}

func TestVerifyDetectsTampering(t *testing.T) {
	r := NewRun(netProfile())
	for i := 0; i < 3; i++ {
		r.Check(Action{Kind: KindNet, Host: "api.example.com", Port: 443}, uint64(i))
	}
	trail := r.Audit()
	trail[1].Verdict = "allow_all"
	if VerifyAudit(trail) {
		t.Fatal("edited verdict accepted")
	}
	trail = r.Audit()
	trail[0], trail[1] = trail[1], trail[0]
	if VerifyAudit(trail) {
		t.Fatal("reordered trail accepted")
	}
	if VerifyAudit(r.Audit()[1:]) {
		t.Fatal("truncated head accepted")
	}
}

func TestLevelsAndCodes(t *testing.T) {
	for _, s := range []string{"readonly", "write", "destructive"} {
		l, err := ParseLevel(s)
		if err != nil || l.String() != s {
			t.Errorf("%s: %v %v", s, l, err)
		}
	}
	if _, err := ParseLevel("root"); err == nil {
		t.Error("bad level accepted")
	}
	seen := map[string]bool{}
	for _, c := range sortedCodes() {
		if seen[c] {
			t.Errorf("dup %s", c)
		}
		seen[c] = true
	}
	if len(seen) != 9 {
		t.Errorf("codes: %d", len(seen))
	}
}
