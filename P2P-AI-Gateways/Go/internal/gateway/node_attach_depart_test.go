package gateway

// Tests for a node that departs during a held heartbeat (node_attach.go heartbeat, alive, dispatch; NODE-SPEC 3
// "Instant pickup" and 11 "Shutdown"). A node that closes its held heartbeat is out of routing at once instead of
// for the whole heartbeat timeout, work queued for it fails over within a second, and its next heartbeat routes it
// again. Found by the layout comparison runs (2026-11-12): requests sent to a node that had just stopped waited up
// to 30 s and then failed. Security: an absent node gets no new work (fail closed, NIST SC-5, CWE-400).

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// cutHeartbeat posts a held heartbeat and closes it from the client side after cutAfter, as a stopping node does.
func cutHeartbeat(t *testing.T, f *fakeNode, cutAfter time.Duration) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	b, _ := json.Marshal(Map{"status": Map{"active_jobs": 0}, "wait_ms": 8000})
	req, _ := http.NewRequestWithContext(ctx, "POST", f.url+"/v1/node/heartbeat", bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+f.token)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if r, err := http.DefaultClient.Do(req); err == nil {
			r.Body.Close()
		}
	}()
	time.Sleep(cutAfter)
	cancel()
	<-done
}

func routed(ae *attachEnv, f *fakeNode) bool {
	p := peerOf(ae, f)
	ae.gw.attach.mu.Lock()
	defer ae.gw.attach.mu.Unlock()
	return p != nil && p.node != nil
}

func TestPeerThatClosesItsHeldHeartbeatLeavesRouting(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	offline := 30 * time.Second
	if !routed(ae, f) || !ae.gw.attach.alive(f.peer, offline) {
		t.Fatal("the attached node is not routed")
	}
	cutHeartbeat(t, f, 150*time.Millisecond)
	waitFor(t, func() bool { return !routed(ae, f) }, "the departed node is out of routing")
	if ae.gw.attach.alive(f.peer, offline) {
		t.Fatal("a departed node still counts as alive")
	}
	// Its next heartbeat brings it back.
	if st, _ := f.post("/v1/node/heartbeat", f.token, Map{"status": Map{"active_jobs": 0}}); st != 200 {
		t.Fatalf("heartbeat after departure = %d", st)
	}
	if !routed(ae, f) || !ae.gw.attach.alive(f.peer, offline) {
		t.Fatal("the node is not routed again after its next heartbeat")
	}
}

func TestHoldThatEndsNormallyKeepsThePeerRouted(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	if r := <-heldHeartbeat(f, 200); r.status != 200 || r.body["held"] != true {
		t.Fatalf("held heartbeat = %d %v", r.status, r.body)
	}
	if !routed(ae, f) || !ae.gw.attach.alive(f.peer, 5*time.Second) {
		t.Fatal("a node whose hold ended normally left routing")
	}
}

func TestWorkQueuedForADepartedPeerFailsOverQuickly(t *testing.T) {
	// Long timeouts: before the change the request would wait the full 30 s for the node's acknowledgement.
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeTimeoutSec = 30 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	p := peerOf(ae, f)
	ae.gw.attach.mu.Lock()
	n := p.node
	ae.gw.attach.mu.Unlock()
	if n == nil {
		t.Fatal("no routing entry")
	}
	type result struct {
		status int
		took   time.Duration
	}
	out := make(chan result, 1)
	go func() {
		start := time.Now()
		resp, err := ae.gw.attach.dispatch(context.Background(), n, Map{"model": "m",
			"messages": []any{Map{"role": "user", "content": "hi"}}})
		st := -1
		if err == nil && resp != nil {
			st = resp.StatusCode
			resp.Body.Close()
		}
		out <- result{st, time.Since(start)}
	}()
	// The node takes the command with an ordinary heartbeat and never answers it, then stops during its next,
	// held heartbeat.
	waitFor(t, func() bool {
		ae.gw.attach.mu.Lock()
		defer ae.gw.attach.mu.Unlock()
		return len(p.queue) > 0
	}, "the command is queued")
	if st, _ := f.post("/v1/node/heartbeat", f.token, Map{"status": Map{"active_jobs": 0}}); st != 200 {
		t.Fatalf("heartbeat = %d", st)
	}
	cutHeartbeat(t, f, 100*time.Millisecond)
	select {
	case r := <-out:
		if r.status != 503 {
			t.Fatalf("dispatch to a departed node = %d, want 503 (a node error, so the next node is tried)", r.status)
		}
		if r.took > 5*time.Second {
			t.Fatalf("dispatch took %v to give up on a departed node", r.took)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("dispatch still waiting 10 s after the node departed")
	}
}
