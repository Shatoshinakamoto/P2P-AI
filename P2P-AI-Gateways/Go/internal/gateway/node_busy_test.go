// node_busy_test.go -- a node that refuses jobs because it is full must not be quarantined.
//
// Found by the load test of 2026-11-12 (scripts/load_test.py, docs/commands/load-test.md): two
// Python nodes at their own rate limit (60 jobs a minute) answered resource_exhausted, the gateway
// counted each refusal as a fault, quarantined both nodes after three in a row, and the model
// answered 503 no_capacity for 30 s at a time, so throughput fell to about a tenth of what the two
// nodes could serve. These tests pin the fix: a capacity refusal (Outcome.Busy) fails over to the
// next node, is answered 503 with Retry-After when every node is full, and never quarantines.
// Security: quarantine for real failures is unchanged (NIST SI-17); the busy mark is set only by
// the gateway on answers it builds itself (CWE-345).
package gateway

import (
	"testing"
)

// TestSchedulerBusyIsNotAFault: busy releases never quarantine and do not reset a failure run.
func TestSchedulerBusyIsNotAFault(t *testing.T) {
	r, _ := testRegistry(t)
	n := addTestNode(t, r, &Node{Name: "full", VRAMGB: 24})
	for i := 0; i < 10; i++ {
		l, ok := r.Acquire(n, "m", 4)
		if !ok {
			t.Fatalf("busy node not leasable after %d busy refusals", i)
		}
		r.Release(l, Outcome{Busy: true})
	}
	eq(t, r.State(n), StateReady, "state after 10 busy refusals")
	eq(t, n.Inflight, 0, "in-flight count after busy releases")
	// Two faults, a busy refusal, one more fault: the busy answer neither resets nor extends the run.
	for i := 0; i < 2; i++ {
		l, _ := r.Acquire(n, "m", 4)
		r.Release(l, Outcome{Fault: true})
	}
	l, _ := r.Acquire(n, "m", 4)
	r.Release(l, Outcome{Busy: true})
	l, _ = r.Acquire(n, "m", 4)
	r.Release(l, Outcome{Fault: true})
	eq(t, r.State(n), StateQuarantined, "three faults in a row still quarantine")
	r.mu.Lock()
	busy := r.busyRefusals
	r.mu.Unlock()
	eq(t, busy, uint64(11), "busy refusal counter")
}

// TestNodeAttachBusyNodeNotQuarantined: a node that keeps answering resource_exhausted gets 503
// no_capacity with Retry-After for every request, stays ready, and serves as soon as it has room.
func TestNodeAttachBusyNodeNotQuarantined(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.reject = true // resource_exhausted, as a node at its concurrency or rate limit answers
	f.attach(enroll)
	f.run()
	defer f.shutdown()
	k := ae.userKey(-1)
	for i := 0; i < 6; i++ {
		body := chat("hi", nil)
		if i%2 == 1 {
			body = chat("hi", Map{"stream": false})
		}
		r := ae.call("POST", "/v1/chat/completions", k, body)
		eq(t, r.status, 503, r.text)
		e, _ := r.json["error"].(Map)
		eq(t, e["code"], "no_capacity", "error code for a full node")
		if r.h.Get("Retry-After") == "" {
			t.Fatal("no Retry-After on the busy answer")
		}
	}
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes: %d", len(nodes))
	}
	eq(t, ae.gw.Reg.State(nodes[0]), StateReady, "a full node is not quarantined")
	f.mu.Lock()
	f.reject = false
	f.mu.Unlock()
	r := ae.call("POST", "/v1/chat/completions", k, chat("hi", Map{"stream": false}))
	eq(t, r.status, 200, r.text)
}

// TestNodeAttachBusyNodeFailsOver: with one full node and one with room, every request is served
// by the one with room and the full one stays ready.
func TestNodeAttachBusyNodeFailsOver(t *testing.T) {
	ae := setupAttach(t, nil)
	full := newFakeNode(t, ae)
	full.reject = true
	full.attach(enroll)
	full.run()
	defer full.shutdown()
	ok := newFakeNode(t, ae)
	ok.attach(enroll)
	ok.run()
	defer ok.shutdown()
	k := ae.userKey(-1)
	for i := 0; i < 8; i++ {
		body := chat("hi", nil)
		if i%2 == 1 {
			body = chat("hi", Map{"stream": false})
		}
		r := ae.call("POST", "/v1/chat/completions", k, body)
		eq(t, r.status, 200, r.text)
	}
	for _, n := range attachedNodes(ae.gw) {
		eq(t, ae.gw.Reg.State(n), StateReady, "state of "+n.Name)
	}
}
