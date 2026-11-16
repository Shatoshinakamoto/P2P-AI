package gateway

// failover_wait_test.go -- after a node fault, a chat request waits briefly for a node that is only full instead of
// being answered 502 (failover_wait.go). Found by the backend-crash chaos runs of 2026-11-15: the one node with room
// failed and the other node was at its own job limit for a few milliseconds.
// Security: the wait is bounded, never picks a node the first plan's filters would refuse, and never asks a node
// twice (CWE-400, CWE-770, NIST AC-4).

import (
	"testing"
	"time"
)

// shortFailoverWait sets the failover wait for one test.
func shortFailoverWait(t *testing.T, wait time.Duration) {
	t.Helper()
	ow, op := failoverWait, failoverPoll
	failoverWait, failoverPoll = wait, 10*time.Millisecond
	t.Cleanup(func() { failoverWait, failoverPoll = ow, op })
}

// fillNode gives the registered node `name` a job limit of 1 and takes its one slot; the returned function frees it.
func fillNode(t *testing.T, gw *Gateway, name string) func() {
	t.Helper()
	var n *Node
	gw.Reg.mu.Lock()
	for _, x := range gw.Reg.Nodes {
		if x.Name == name {
			n = x
			x.JobLimit = 1
		}
	}
	gw.Reg.mu.Unlock()
	if n == nil {
		t.Fatalf("no node %q", name)
	}
	l, ok := gw.Reg.Acquire(n, "m", 4)
	if !ok {
		t.Fatalf("could not take the slot of %q", name)
	}
	return func() { gw.Reg.Release(l, Outcome{}) }
}

// The chaos case: node a fails, node b is at its own job limit and frees its slot 100 ms later. The request is
// served by b, streamed or not, instead of 502.
func TestFailoverWaitsForAFullNodeAfterAFault(t *testing.T) {
	shortFailoverWait(t, 2*time.Second)
	for _, stream := range []bool{false, true} {
		e, buf := withLog(t, nil)
		a := e.addNode("a", 24, nil)
		b := e.addNode("b", 24, nil)
		k := e.userKey(-1)
		free := fillNode(t, e.gw, "b")
		a.fail = true
		go func() { time.Sleep(100 * time.Millisecond); free() }()
		r := e.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": stream}))
		eq(t, r.status, 200, r.text)
		eq(t, a.hits, 1, "the failing node was asked once")
		eq(t, b.hits, 1, "the node that was full served the request")
		// The access log says the request waited and found a node (NIST AU-2).
		l := buf.lineFor(t, r.h.Get("X-Request-Id"))
		eq(t, l["failover_wait"], "node_found", "failover_wait on the access log")
		if ms, _ := l["failover_wait_ms"].(float64); ms < 50 || ms > 2000 {
			t.Fatalf("failover_wait_ms = %v, want about 100", l["failover_wait_ms"])
		}
		eq(t, l["node_attempts"], 2.0, "node attempts")
	}
}

// The re-plan pause starts small: a node that frees its slot after about 10 ms is found within a few milliseconds of
// that, not after a whole failoverPoll (a flat 50 ms pause added 50 ms to such requests in the chaos runs).
func TestFailoverWaitFindsAShortlyFullNodeQuickly(t *testing.T) {
	ow, omin, op := failoverWait, failoverPollMin, failoverPoll
	failoverWait, failoverPollMin, failoverPoll = 2*time.Second, 5*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() { failoverWait, failoverPollMin, failoverPoll = ow, omin, op })
	e, buf := withLog(t, nil)
	a := e.addNode("a", 24, nil)
	b := e.addNode("b", 24, nil)
	k := e.userKey(-1)
	free := fillNode(t, e.gw, "b")
	a.fail = true
	go func() { time.Sleep(10 * time.Millisecond); free() }()
	r := e.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
	eq(t, b.hits, 1, "the node that was full served the request")
	l := buf.lineFor(t, r.h.Get("X-Request-Id"))
	eq(t, l["failover_wait"], "node_found", "failover_wait on the access log")
	if ms, _ := l["failover_wait_ms"].(float64); ms >= 45 {
		t.Fatalf("failover_wait_ms = %v: the first re-plan pauses were not short", ms)
	}
}

// The other node stays full for the whole wait: a retryable 503 no_capacity with Retry-After, not 502, and the
// request is not held longer than the wait.
func TestFailoverWaitEndsWithARetryable503(t *testing.T) {
	shortFailoverWait(t, 200*time.Millisecond)
	for _, stream := range []bool{false, true} {
		e, buf := withLog(t, nil)
		a := e.addNode("a", 24, nil)
		b := e.addNode("b", 24, nil)
		k := e.userKey(-1)
		free := fillNode(t, e.gw, "b")
		a.fail = true
		t0 := time.Now()
		r := e.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": stream}))
		took := time.Since(t0)
		free()
		eq(t, r.status, 503, r.text)
		er, _ := r.json["error"].(Map)
		eq(t, er["code"], "no_capacity", "error code")
		if r.h.Get("Retry-After") == "" {
			t.Fatal("no Retry-After on the answer after the wait")
		}
		if took < 200*time.Millisecond || took > 2*time.Second {
			t.Fatalf("the request took %s; the wait is 200 ms", took)
		}
		eq(t, b.hits, 0, "the full node was never asked")
		eq(t, buf.lineFor(t, r.h.Get("X-Request-Id"))["failover_wait"], "gave_up", "failover_wait on the access log")
	}
}

// No node is merely full: a node fault is answered 502 at once, as before; the request does not wait.
func TestFailoverDoesNotWaitWithoutAFullNode(t *testing.T) {
	shortFailoverWait(t, 5*time.Second)
	e, buf := withLog(t, nil)
	a := e.addNode("a", 24, nil)
	b := e.addNode("b", 24, nil)
	k := e.userKey(-1)
	a.fail, b.fail = true, true
	t0 := time.Now()
	r := e.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": false}))
	eq(t, r.status, 502, r.text)
	if took := time.Since(t0); took > time.Second {
		t.Fatalf("a request with no full node waited %s", took)
	}
	eq(t, a.hits, 1, "a asked once")
	eq(t, b.hits, 1, "b asked once")
	if _, has := buf.lineFor(t, r.h.Get("X-Request-Id"))["failover_wait"]; has {
		t.Fatal("a request that did not wait logged failover_wait")
	}
}

// Saturated lists only nodes that would serve the model at the trust level and are at a capacity limit.
func TestRegistrySaturated(t *testing.T) {
	r, _ := testRegistry(t)
	full := addTestNode(t, r, &Node{Name: "full", VRAMGB: 12, JobLimit: 1})
	addTestNode(t, r, &Node{Name: "idle", VRAMGB: 12, JobLimit: 1})
	other := addTestNode(t, r, &Node{Name: "other", VRAMGB: 12, JobLimit: 1, Models: []string{"x"}})
	sick := addTestNode(t, r, &Node{Name: "sick", VRAMGB: 12, JobLimit: 1})
	// sick: three faults in a row quarantine it; a quarantined node is not worth waiting for.
	for i := 0; i < 3; i++ {
		l, ok := r.Acquire(sick, "m", 4)
		if !ok {
			t.Fatalf("acquire sick %d", i)
		}
		r.Release(l, Outcome{Fault: true})
	}
	eq(t, r.State(sick), StateQuarantined, "sick is quarantined")
	var held []*NodeLease
	for n, model := range map[*Node]string{full: "m", other: "x"} { // other is at its limit too, but does not serve "m"
		l, ok := r.Acquire(n, model, 4)
		if !ok {
			t.Fatalf("acquire %s", n.Name)
		}
		held = append(held, l)
	}
	defer func() {
		for _, l := range held {
			r.Release(l, Outcome{})
		}
	}()
	got := r.Saturated("m", TrustPublic)
	if len(got) != 1 || got[0] != full {
		t.Fatalf("saturated: %s, want only full", names(got))
	}
	if got := r.Saturated("m", TrustPrivate); len(got) != 0 {
		t.Fatalf("a node below the trust level was listed: %s", names(got))
	}
}
