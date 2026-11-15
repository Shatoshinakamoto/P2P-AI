// node_limits_test.go -- the gateway sends an attached node no more work than its own job limits allow
// (capabilities "limits": max_concurrent_jobs and rate_limit_per_min, NODE-SPEC 7), added 2026-11-15 after the PC
// load runs, where most refusals were jobs a node had to turn down. Security: the limits are bounded on input and
// only ever reduce a node's own share of work (CWE-20).
package gateway

import "testing"

func TestJobLimitsOf(t *testing.T) {
	for _, c := range []struct {
		in    any
		jobs  int
		rate  float64
		label string
	}{
		{Map{"max_concurrent_jobs": 2.0, "rate_limit_per_min": 60.0}, 2, 60, "both"},
		{Map{"max_concurrent_jobs": 1024.0, "rate_limit_per_min": 100000.0}, 1024, 100000, "at the top of the range"},
		{Map{"max_concurrent_jobs": 1025.0, "rate_limit_per_min": 100001.0}, 0, 0, "above the range"},
		{Map{"max_concurrent_jobs": 0.0, "rate_limit_per_min": -5.0}, 0, 0, "zero and negative"},
		{Map{"max_concurrent_jobs": 2.5, "rate_limit_per_min": "60"}, 0, 0, "not a whole number, a string"},
		{nil, 0, 0, "missing"},
		{"limits", 0, 0, "not an object"},
	} {
		j, r := jobLimitsOf(c.in)
		if j != c.jobs || r != c.rate {
			t.Fatalf("%s: got %d, %v; want %d, %v", c.label, j, r, c.jobs, c.rate)
		}
	}
}

// A node at its own concurrency limit is skipped until a job ends.
func TestSchedulerRespectsTheNodesJobLimit(t *testing.T) {
	r, _ := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "n", VRAMGB: 12, JobLimit: 2})
	a, ok1 := r.Acquire(n, "m", 4)
	b, ok2 := r.Acquire(n, "m", 4)
	if !ok1 || !ok2 {
		t.Fatal("the first two jobs must be accepted")
	}
	if _, ok := r.Acquire(n, "m", 4); ok {
		t.Fatal("a third job was sent to a node whose max_concurrent_jobs is 2")
	}
	ex := r.Explain("m", 4, TrustPublic)
	if xs, _ := ex["excluded"].([]Map); len(xs) != 1 || xs[0]["reason"] != "node is at its own job limit (max_concurrent_jobs)" {
		t.Fatalf("explain: %v", ex["excluded"])
	}
	r.Release(a, Outcome{})
	if l, ok := r.Acquire(n, "m", 4); !ok {
		t.Fatal("a slot is free again after a job ended")
	} else {
		r.Release(l, Outcome{})
	}
	r.Release(b, Outcome{})
}

// The gateway mirrors the node's token bucket: rate_limit_per_min jobs at once, then one per 60/rate seconds.
func TestSchedulerRespectsTheNodesRateLimit(t *testing.T) {
	r, now := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "n", VRAMGB: 12, RatePerMin: 2})
	for i := 0; i < 2; i++ {
		l, ok := r.Acquire(n, "m", 4)
		if !ok {
			t.Fatalf("job %d refused within the bucket", i+1)
		}
		r.Release(l, Outcome{})
	}
	if _, ok := r.Acquire(n, "m", 4); ok {
		t.Fatal("a third job within the same moment exceeds rate_limit_per_min 2")
	}
	*now += 29 // 2 a minute refill one token every 30 s
	if _, ok := r.Acquire(n, "m", 4); ok {
		t.Fatal("refilled too early")
	}
	*now += 1
	l, ok := r.Acquire(n, "m", 4)
	if !ok {
		t.Fatal("one token is back after 30 s")
	}
	r.Release(l, Outcome{})
}

// A busy refusal means the node's own bucket is empty: the mirror is emptied too.
func TestSchedulerBusyEmptiesTheRateMirror(t *testing.T) {
	r, now := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "n", VRAMGB: 12, RatePerMin: 60})
	l, _ := r.Acquire(n, "m", 4)
	r.Release(l, Outcome{Busy: true})
	if _, ok := r.Acquire(n, "m", 4); ok {
		t.Fatal("a job was sent right after the node said it was full")
	}
	*now += 1 // 60 a minute: one token a second
	if l, ok := r.Acquire(n, "m", 4); !ok {
		t.Fatal("no job after the bucket refilled")
	} else {
		r.Release(l, Outcome{})
	}
}

// A node without reported limits is routed as before.
func TestSchedulerWithoutReportedLimits(t *testing.T) {
	r, _ := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "n", VRAMGB: 12})
	var ls []*NodeLease
	for i := 0; i < 10; i++ {
		l, ok := r.Acquire(n, "m", 4)
		if !ok {
			t.Fatalf("job %d refused without any limit", i+1)
		}
		ls = append(ls, l)
	}
	for _, l := range ls {
		r.Release(l, Outcome{})
	}
}

// End to end on the attach path: the limits in a node's capabilities reach its routing entry.
func TestNodeAttachReadsTheNodesJobLimits(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.extraCaps = Map{"limits": Map{"max_concurrent_jobs": 3, "rate_limit_per_min": 90}}
	f.attach(enroll)
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 || nodes[0].JobLimit != 3 || nodes[0].RatePerMin != 90 {
		t.Fatalf("attached node limits: %+v", nodes)
	}
}
