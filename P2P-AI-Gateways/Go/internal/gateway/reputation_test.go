package gateway

// reputation_test.go -- reputation, slow start and quarantine of public nodes (reputation.go, rank 9a).
// SECURITY tests: only public nodes are scored, a bad record quarantines until an admin clears it, a strike's
// weight and reason are allow-listed, the record table is bounded, and the state file fails closed.

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// repRegistry is a test registry with reputation on (half-life 1 day, threshold 0.25).
func repRegistry(t *testing.T) (*Registry, *float64) {
	t.Helper()
	r, now := testRegistry(t)
	r.repCfg = ReputationConfig{On: true, HalfLifeSec: 86400, Threshold: 0.25}
	return r, now
}

// publicNode registers a public-level GPU node.
func publicNode(t *testing.T, r *Registry, name string) *Node {
	t.Helper()
	n := addTestNode(t, r, &Node{Name: name, VRAMGB: 24})
	n.SetTrust(TrustPublic)
	return n
}

// serve runs one request on n with outcome o.
func serve(t *testing.T, r *Registry, n *Node, o Outcome) {
	t.Helper()
	l, ok := r.Acquire(n, "m", 4)
	if !ok {
		t.Fatalf("%s did not take a request (state %s)", n.Name, r.State(n))
	}
	r.Release(l, o)
}

func repStatus(r *Registry, n *Node) Map {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.repStatusLocked(n, r.clock())
}

// A new public node starts at 0.2 and ranks below one with a record (slow start, design 4); a trusted node gets
// the full weight, so reputation never reorders it.
func TestReputationSlowStart(t *testing.T) {
	r, _ := repRegistry(t)
	old := publicNode(t, r, "old")
	fresh := publicNode(t, r, "fresh")
	for i := 0; i < 30; i++ {
		serve(t, r, old, Outcome{})
	}
	if c := r.Candidates("m", 4, TrustPublic); names(c) != "old,fresh" {
		t.Fatalf("order %s, want the node with a record first", names(c))
	}
	if s := repStatus(r, fresh); s["score"] != 0.2 || s["new"] != true {
		t.Fatalf("a new node's record: %v", s)
	}
	if s := repStatus(r, old); s["score"].(float64) < 0.85 || s["new"] != false {
		t.Fatalf("a good record: %v", s)
	}
	cands := r.Explain("m", 4, TrustPublic)["candidates"].([]Map)
	if c := cands[0]["components"].(Map)["reputation"].(float64); c < 25 {
		t.Fatalf("reputation component %v", c)
	}
	tr := addTestNode(t, r, &Node{Name: "trusted", VRAMGB: 24})
	tr.SetTrust(TrustTrusted)
	if s := repStatus(r, tr); s != nil {
		t.Fatalf("a trusted node has a reputation: %v", s)
	}
	r.mu.Lock()
	full := r.repScoreLocked(tr, r.clock())
	r.mu.Unlock()
	if full != 1 {
		t.Fatalf("a trusted node's reputation weight is %v, want the full weight", full)
	}
}

// SECURITY: a public node with a bad record is quarantined until an admin clears it (NIST SI-17); a heartbeat or
// time does not lift it, and the clear starts its record again from the prior.
func TestReputationQuarantineAndClear(t *testing.T) {
	r, now := repRegistry(t)
	n := publicNode(t, r, "flaky")
	// Two failures then a success, so the 3-in-a-row quarantine never fires; reputation sees the pattern. After
	// f, f, s the record is good 1, bad 6 (evidence 7, under repMinEvidence): still in service.
	serve(t, r, n, Outcome{Fault: true})
	serve(t, r, n, Outcome{Fault: true})
	serve(t, r, n, Outcome{})
	eq(t, r.State(n), StateReady, "not enough record yet")
	// One more failure: evidence 10, score 2/15 = 0.13 < 0.25.
	serve(t, r, n, Outcome{Fault: true})
	eq(t, r.State(n), StateQuarantined, "state after a bad record")
	if s := repStatus(r, n); s["quarantined"] != true || s["last_reason"] != "low_score" {
		t.Fatalf("status: %v", s)
	}
	*now += 7200
	if err := r.Heartbeat(n, nil); err != nil {
		t.Fatal(err)
	}
	eq(t, r.State(n), StateQuarantined, "a heartbeat or time must not lift a reputation quarantine")
	if len(r.Candidates("m", 4, TrustPublic)) != 0 {
		t.Fatal("a quarantined node is a candidate")
	}
	if !setAdmin(r, "flaky", StateReady) {
		t.Fatal("admin ready")
	}
	eq(t, r.State(n), StateReady, "admin clears it")
	if s := repStatus(r, n); s["score"] != 0.2 || s["quarantined"] != nil {
		t.Fatalf("the record must start again from the prior: %v", s)
	}
	if r.repQuarantines != 1 {
		t.Fatalf("quarantine counter %d", r.repQuarantines)
	}
	// One failure on a fresh record is not enough evidence to quarantine.
	serve(t, r, n, Outcome{Fault: true})
	eq(t, r.State(n), StateReady, "one failure on a new record")
}

// Reputation off, or a trusted node: nothing is scored or quarantined by it.
func TestReputationOffAndTrustedUntouched(t *testing.T) {
	r, _ := testRegistry(t)
	n := publicNode(t, r, "p")
	for i := 0; i < 6; i++ {
		serve(t, r, n, Outcome{Fault: i%3 != 2})
	}
	if s := repStatus(r, n); s != nil || r.repQuarantinedLocked(n) || len(r.rep) != 0 {
		t.Fatalf("reputation off kept a record: %v", s)
	}
	if c := r.Explain("m", 4, TrustPublic)["candidates"].([]Map); c[0]["components"].(Map)["reputation"] != 0.0 {
		t.Fatalf("reputation off still scores: %v", c[0]["components"])
	}
	r2, _ := repRegistry(t)
	tr := addTestNode(t, r2, &Node{Name: "t", VRAMGB: 24})
	tr.SetTrust(TrustTrusted)
	for i := 0; i < 9; i++ {
		serve(t, r2, tr, Outcome{Fault: i%3 != 2})
	}
	eq(t, r2.State(tr), StateReady, "a trusted node is never quarantined by reputation")
	if r2.Strike("t", 10, "canary_mismatch", true) {
		t.Fatal("a strike against a trusted node was taken")
	}
}

// SECURITY: Strike takes only bounded weights and fixed reasons (CWE-20, CWE-117); immediate quarantines at once.
func TestReputationStrike(t *testing.T) {
	r, _ := repRegistry(t)
	n := publicNode(t, r, "s")
	for _, bad := range []struct {
		w   float64
		why string
	}{{0, "x"}, {-1, "x"}, {maxStrikeWeight + 1, "x"}, {1, ""}, {1, "Has Space"}, {1, "line\nbreak"}, {1, strings.Repeat("a", 41)}} {
		if r.Strike("s", bad.w, bad.why, false) {
			t.Errorf("strike %v %q was taken", bad.w, bad.why)
		}
	}
	if r.Strike("nobody", 1, "x", false) {
		t.Fatal("a strike against an unknown node was taken")
	}
	if !r.Strike("s", 20, "canary_mismatch", false) {
		t.Fatal("strike refused")
	}
	eq(t, r.State(n), StateQuarantined, "a heavy strike on a new record (bad 20 >= evidence, score < threshold)")
	setAdmin(r, "s", StateReady)
	if !r.Strike("s", 1, "digest_mismatch", true) {
		t.Fatal("immediate strike refused")
	}
	eq(t, r.State(n), StateQuarantined, "immediate strike")
	if s := repStatus(r, n); s["last_reason"] != "digest_mismatch" || s["strikes"] != 1 {
		t.Fatalf("status: %v", s)
	}
}

// Old behaviour fades with the half-life.
func TestReputationDecay(t *testing.T) {
	r, now := repRegistry(t)
	n := publicNode(t, r, "d")
	for i := 0; i < 40; i++ {
		serve(t, r, n, Outcome{})
	}
	before := repStatus(r, n)["good"].(float64)
	*now += 86400
	if err := r.Heartbeat(n, nil); err != nil {
		t.Fatal(err)
	}
	if after := repStatus(r, n)["good"].(float64); after < before/2-0.1 || after > before/2+0.1 {
		t.Fatalf("good %v after one half-life, was %v", after, before)
	}
}

// SECURITY: the record table is bounded (CWE-770); a quarantine is never the record that gives way.
func TestReputationBounded(t *testing.T) {
	r, now := repRegistry(t)
	r.mu.Lock()
	defer r.mu.Unlock()
	q := r.repLocked("q0", *now)
	q.QuarantinedAt = *now
	for i := 1; i < maxRepEntries+50; i++ {
		*now++
		r.repLocked("n"+strconv.Itoa(i), *now)
	}
	if len(r.rep) != maxRepEntries {
		t.Fatalf("%d records, cap %d", len(r.rep), maxRepEntries)
	}
	if r.rep["q0"] == nil {
		t.Fatal("a quarantine record was evicted")
	}
}

// The state file keeps records and quarantines across a restart; a bad file stops start-up (CWE-636); it is
// written owner-only (CWE-732).
func TestReputationFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "rep.json")
	r, _ := repRegistry(t)
	r.repCfg.File = path
	if err := r.LoadReputation(); err != nil {
		t.Fatalf("a missing file is an empty record: %v", err)
	}
	n := publicNode(t, r, "keep")
	for i := 0; i < 12; i++ {
		serve(t, r, n, Outcome{})
	}
	r.Strike("keep", 1, "digest_mismatch", true)
	r.SaveReputation()
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm()&0o077 != 0 {
			t.Fatalf("file mode %v %v", fi.Mode(), err)
		}
	}
	r2, _ := repRegistry(t)
	r2.repCfg.File = path
	if err := r2.LoadReputation(); err != nil {
		t.Fatal(err)
	}
	n2 := publicNode(t, r2, "keep")
	eq(t, r2.State(n2), StateQuarantined, "a quarantine survives a restart")
	if s := repStatus(r2, n2); s["strikes"] != 1 || s["good"].(float64) < 11.9 {
		t.Fatalf("restored record: %v", s)
	}
	for name, body := range map[string]string{
		"not json":       "{",
		"wrong version":  `{"version":2,"saved_unix":0,"nodes":{}}`,
		"bad name":       `{"version":1,"saved_unix":0,"nodes":{"bad name!":{"good":1,"bad":0,"strikes":0}}}`,
		"negative":       `{"version":1,"saved_unix":0,"nodes":{"a":{"good":-1,"bad":0,"strikes":0}}}`,
		"reason markup":  `{"version":1,"saved_unix":0,"nodes":{"a":{"good":1,"bad":0,"strikes":0,"last_reason":"<b>"}}}`,
		"too big":        `{"version":1,"saved_unix":0,"nodes":{},"pad":"` + strings.Repeat("x", maxRepFileBytes) + `"}`,
		"strikes below0": `{"version":1,"saved_unix":0,"nodes":{"a":{"good":1,"bad":0,"strikes":-2}}}`,
	} {
		p := filepath.Join(dir, "bad.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		r3, _ := repRegistry(t)
		r3.repCfg.File = p
		if err := r3.LoadReputation(); err == nil {
			t.Errorf("%s: a bad file was accepted", name)
		}
	}
}
