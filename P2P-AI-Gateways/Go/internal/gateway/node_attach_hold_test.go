package gateway

// Tests for instant pickup (node_attach.go heartbeat, holdFor, wakePeer; NODE-SPEC 4): a heartbeat that carries
// wait_ms is held until a command is queued or the wait ends, and is answered with held: true. Security: the hold
// is bounded and validated (CWE-20, CWE-400), ends when the gateway stops, and a node that sends no wait_ms gets
// the old, immediate answer.

import (
	"testing"
	"time"
)

type hbResult struct {
	status int
	body   Map
	took   time.Duration
}

// heldHeartbeat posts one heartbeat with wait_ms in the background.
func heldHeartbeat(f *fakeNode, waitMs any) chan hbResult {
	out := make(chan hbResult, 1)
	go func() {
		body := Map{"status": Map{"active_jobs": 0}}
		if waitMs != nil {
			body["wait_ms"] = waitMs
		}
		start := time.Now()
		st, m := f.post("/v1/node/heartbeat", f.token, body)
		out <- hbResult{st, m, time.Since(start)}
	}()
	return out
}

func peerOf(ae *attachEnv, f *fakeNode) *attachedPeer {
	ae.gw.attach.mu.Lock()
	defer ae.gw.attach.mu.Unlock()
	return ae.gw.attach.peers[f.peer]
}

func TestHeldHeartbeatReturnsWhenWorkIsQueued(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	res := heldHeartbeat(f, 3000)
	time.Sleep(150 * time.Millisecond) // the heartbeat is held now
	p := peerOf(ae, f)
	ae.gw.attach.mu.Lock()
	_, _, ok := ae.gw.attach.enqueueLocked(p, "health_check", Map{}, false)
	ae.gw.attach.mu.Unlock()
	if !ok {
		t.Fatal("enqueue failed")
	}
	r := <-res
	eq(t, r.status, 200, "status")
	if cmds, _ := r.body["commands"].([]any); len(cmds) != 1 {
		t.Fatalf("commands = %v", r.body["commands"])
	}
	eq(t, r.body["held"], true, "held")
	if r.took < 100*time.Millisecond || r.took > 2*time.Second {
		t.Fatalf("held heartbeat took %v: want it answered when the command was queued", r.took)
	}
}

func TestHeldHeartbeatEndsAfterWaitMs(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	r := <-heldHeartbeat(f, 200)
	eq(t, r.status, 200, "status")
	eq(t, r.body["held"], true, "held")
	if cmds, _ := r.body["commands"].([]any); len(cmds) != 0 {
		t.Fatalf("commands = %v", r.body["commands"])
	}
	if r.took < 180*time.Millisecond || r.took > 2*time.Second {
		t.Fatalf("hold took %v, want about 200 ms", r.took)
	}
}

func TestHeldHeartbeatAnsweredAtOnceWhenWorkIsWaiting(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	p := peerOf(ae, f)
	ae.gw.attach.mu.Lock()
	ae.gw.attach.enqueueLocked(p, "health_check", Map{}, false)
	ae.gw.attach.mu.Unlock()
	// The wake signal of this command must not end a later hold early either: the next heartbeat waits.
	r := <-heldHeartbeat(f, 3000)
	if cmds, _ := r.body["commands"].([]any); len(cmds) != 1 || r.took > time.Second {
		t.Fatalf("queued work: %v commands after %v", r.body["commands"], r.took)
	}
	r = <-heldHeartbeat(f, 300)
	if r.took < 250*time.Millisecond {
		t.Fatalf("a stale wake-up ended the next hold after %v", r.took)
	}
}

func TestHeartbeatWithoutWaitMsIsNotHeld(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	r := <-heldHeartbeat(f, nil)
	eq(t, r.status, 200, "status")
	if _, ok := r.body["held"]; ok || r.took > time.Second {
		t.Fatalf("old-style heartbeat held (%v) or slow (%v)", r.body["held"], r.took)
	}
	for _, bad := range []any{"3000", -5, 0.5, true} {
		if r := <-heldHeartbeat(f, bad); r.body["held"] != nil || r.took > time.Second {
			t.Fatalf("wait_ms %v was accepted", bad)
		}
	}
}

func TestHeldHeartbeatEndsWhenTheGatewayStops(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	res := heldHeartbeat(f, 5000)
	time.Sleep(100 * time.Millisecond)
	ae.gw.Close()
	select {
	case r := <-res:
		if r.took > 2*time.Second {
			t.Fatalf("hold lasted %v after the gateway stopped", r.took)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("held heartbeat not released when the gateway stopped")
	}
}

func TestHoldFor(t *testing.T) {
	off := 30 * time.Second
	for _, c := range []struct {
		v    any
		off  time.Duration
		want time.Duration
	}{
		{float64(5000), off, 5 * time.Second},
		{float64(1), off, time.Millisecond},
		{float64(60000), off, maxHoldMs * time.Millisecond}, // capped
		{float64(9000), 6 * time.Second, 2 * time.Second},   // at most a third of the heartbeat timeout
		{float64(0), off, 0},
		{float64(-1), off, 0},
		{2.5, off, 0},
		{"5000", off, 0},
		{nil, off, 0},
		{true, off, 0},
	} {
		if got := holdFor(c.v, c.off); got != c.want {
			t.Errorf("holdFor(%v, %v) = %v, want %v", c.v, c.off, got, c.want)
		}
	}
}

// A peer cannot hold more than one heartbeat open: a second one at the same time is answered at once (CWE-400).
func TestOnlyOneHeldHeartbeatPerPeer(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	first := heldHeartbeat(f, 1500)
	time.Sleep(100 * time.Millisecond)
	second := <-heldHeartbeat(f, 1500)
	if second.took > 500*time.Millisecond || second.body["held"] != true {
		t.Fatalf("second concurrent heartbeat: held=%v after %v, want an answer at once", second.body["held"], second.took)
	}
	if r := <-first; r.took < time.Second {
		t.Fatalf("first heartbeat ended after %v", r.took)
	}
}
