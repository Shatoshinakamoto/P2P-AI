// upstream_load_test.go - ADR-039 M2: the gateway reads an attached node's available_slots / queued / standby.
//
// Covers strict parsing of the untrusted heartbeat fields (CWE-20), that the claims only narrow routing (a node on
// standby or with no free slot gets no new job, stays in the failover wait's "busy" list and stays listed in the
// catalog without counting as capacity), and the end-to-end attach path. Older nodes that send none of the fields are
// routed exactly as before.
package gateway

import "testing"

func TestParseUpstreamLoad(t *testing.T) {
	for _, c := range []struct {
		label string
		in    Map
		want  upstreamLoad
	}{
		{"all three", Map{"available_slots": 2.0, "queued": 3.0, "standby": false}, upstreamLoad{Known: true, Available: 2, Queued: 3}},
		{"standby", Map{"available_slots": 0.0, "queued": 1.0, "standby": true}, upstreamLoad{Known: true, Queued: 1, Standby: true}},
		{"missing (older node)", Map{"active_jobs": 0.0}, upstreamLoad{}},
		{"nil status", nil, upstreamLoad{}},
		{"slots as a string", Map{"available_slots": "2", "standby": true}, upstreamLoad{}},
		{"fractional slots", Map{"available_slots": 1.5}, upstreamLoad{}},
		{"negative slots", Map{"available_slots": -1.0}, upstreamLoad{}},
		{"too many slots", Map{"available_slots": 65536.0}, upstreamLoad{}},
		{"standby not a bool", Map{"available_slots": 1.0, "standby": "true"}, upstreamLoad{Known: true, Available: 1}},
		{"standby as 1", Map{"available_slots": 1.0, "standby": 1.0}, upstreamLoad{Known: true, Available: 1}},
		{"bad queued", Map{"available_slots": 1.0, "queued": -4.0}, upstreamLoad{Known: true, Available: 1}},
	} {
		if got := parseUpstreamLoad(c.in); got != c.want {
			t.Fatalf("%s: got %+v, want %+v", c.label, got, c.want)
		}
	}
}

// A node on standby for its main upstream gets no new job here; once it reports free slots again it does.
func TestSchedulerSkipsANodeOnStandby(t *testing.T) {
	r, _ := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "n", VRAMGB: 12, Attached: true, Models: []string{"m"}})
	r.SetUpstreamLoad(n, upstreamLoad{Known: true, Standby: true, Queued: 1})
	if _, ok := r.Acquire(n, "m", 4); ok {
		t.Fatal("a job was sent to a node on standby")
	}
	ex := r.Explain("m", 4, TrustPublic)
	if xs, _ := ex["excluded"].([]Map); len(xs) != 1 || xs[0]["reason"] != "node is on standby: its main upstream is busy (ADR-039 main-first)" {
		t.Fatalf("explain: %v", ex["excluded"])
	}
	if s := r.Saturated("m", TrustPublic); len(s) != 1 || s[0] != n {
		t.Fatalf("a node on standby must count as busy for the failover wait, got %v", s)
	}
	r.SetUpstreamLoad(n, upstreamLoad{Known: true, Available: 1})
	l, ok := r.Acquire(n, "m", 4)
	if !ok {
		t.Fatal("no job after the node left standby")
	}
	r.Release(l, Outcome{})
}

// The free slots the node reports cap new work: the jobs already running here are counted in by the node.
func TestSchedulerRespectsTheNodesFreeSlots(t *testing.T) {
	r, _ := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "n", VRAMGB: 12, Attached: true, Models: []string{"m"}})
	first, ok := r.Acquire(n, "m", 4)
	if !ok {
		t.Fatal("first job refused")
	}
	// The heartbeat arrives while that job runs: the node has 1 more free slot for this gateway.
	r.SetUpstreamLoad(n, upstreamLoad{Known: true, Available: 1})
	second, ok := r.Acquire(n, "m", 4)
	if !ok {
		t.Fatal("the one free slot was not used")
	}
	if _, ok := r.Acquire(n, "m", 4); ok {
		t.Fatal("a job was sent beyond the node's available_slots")
	}
	ex := r.Explain("m", 4, TrustPublic)
	if xs, _ := ex["excluded"].([]Map); len(xs) != 1 || xs[0]["reason"] != "node has no free slot for this gateway (available_slots)" {
		t.Fatalf("explain: %v", ex["excluded"])
	}
	r.Release(second, Outcome{})
	if l, ok := r.Acquire(n, "m", 4); !ok {
		t.Fatal("a slot is free again after a job ended")
	} else {
		r.Release(l, Outcome{})
	}
	r.Release(first, Outcome{})
	// An unknown report (an older node, or a malformed one) clears the cap.
	r.SetUpstreamLoad(n, upstreamLoad{})
	var ls []*NodeLease
	for i := 0; i < 5; i++ {
		l, ok := r.Acquire(n, "m", 4)
		if !ok {
			t.Fatalf("job %d refused without a report", i+1)
		}
		ls = append(ls, l)
	}
	for _, l := range ls {
		r.Release(l, Outcome{})
	}
}

// A report never lifts the node's own job limit (claims only narrow routing).
func TestUpstreamSlotsNeverRaiseTheJobLimit(t *testing.T) {
	r, _ := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "n", VRAMGB: 12, Attached: true, Models: []string{"m"}, JobLimit: 1})
	r.SetUpstreamLoad(n, upstreamLoad{Known: true, Available: 100})
	l, ok := r.Acquire(n, "m", 4)
	if !ok {
		t.Fatal("first job refused")
	}
	if _, ok := r.Acquire(n, "m", 4); ok {
		t.Fatal("available_slots raised max_concurrent_jobs")
	}
	r.Release(l, Outcome{})
}

// End to end: the heartbeat fields reach routing, the admin status and the catalog's capacity count.
func TestNodeAttachReadsUpstreamLoad(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.hbExtra = Map{"available_slots": 0, "queued": 2, "standby": true}
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	g := ae.gw
	standby := func() bool {
		ns := attachedNodes(g)
		if len(ns) != 1 {
			return false
		}
		g.Reg.mu.Lock()
		defer g.Reg.mu.Unlock()
		return ns[0].upKnown && ns[0].upStandby && ns[0].upQueued == 2
	}
	waitFor(t, standby, "the heartbeat's standby report to reach the registry")
	n := attachedNodes(g)[0]
	g.Reg.mu.Lock()
	up, _ := g.Reg.schedStatusLocked(n)["upstream"].(Map)
	g.Reg.mu.Unlock()
	if up["standby"] != true || up["available_slots"] != 0 || up["queued"] != 2 {
		t.Fatalf("admin status upstream record: %v", up)
	}
	cat := g.catalog(nil)
	if len(cat) != 1 || cat[0].ID != "m" || cat[0].Providers != 0 {
		t.Fatalf("a node on standby must stay listed but not count as capacity: %+v", cat)
	}
	f.mu.Lock()
	f.hbExtra = Map{"available_slots": 2, "queued": 0, "standby": false}
	f.mu.Unlock()
	waitFor(t, func() bool { c := g.catalog(nil); return len(c) == 1 && c[0].Providers == 1 }, "the node to count again")
}
