package gateway

// node_attach_ack_test.go -- a job a heartbeat answer carried to a node that then goes silent fails over after
// GATEWAY_NODE_ACK_TIMEOUT_SEC, and the node is out of routing until it heartbeats again (node_attach.go,
// unacknowledged). Found by the network-partition chaos runs of 2026-11-15 (load-soak.sh --chaos partition): a
// disconnected node's held heartbeat never closes, so the gateway handed it a job and waited the whole heartbeat
// timeout (30 s) for the acknowledgement. Security: fail closed for routing after a silent connection loss (NIST
// SC-5, CWE-400); the decision uses only the gateway's own clock.

import (
	"context"
	"testing"
	"time"
)

func TestJobThatASilentNodeNeverAcknowledgesFailsOver(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeTimeoutSec = 30; c.NodeAckTimeoutSec = 1 })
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
	waitFor(t, func() bool {
		ae.gw.attach.mu.Lock()
		defer ae.gw.attach.mu.Unlock()
		return len(p.queue) > 0
	}, "the command is queued")
	// The node takes the command with a heartbeat and then says nothing more: no result, no heartbeat, no closed
	// connection (what a pulled cable looks like from the gateway).
	if st, _ := f.post("/v1/node/heartbeat", f.token, Map{"status": Map{"active_jobs": 0}}); st != 200 {
		t.Fatalf("heartbeat = %d", st)
	}
	select {
	case r := <-out:
		if r.status != 503 {
			t.Fatalf("dispatch to a silent node = %d, want 503 (a node error, so the next node is tried)", r.status)
		}
		if r.took < time.Second || r.took > 4*time.Second {
			t.Fatalf("dispatch gave up after %v; the acknowledgement timeout is 1 s (checked every second)", r.took)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("dispatch still waiting 10 s after the node went silent")
	}
	if routed(ae, f) {
		t.Fatal("a node that did not acknowledge its job is still routed")
	}
	ae.gw.attach.mu.Lock()
	left := len(p.delivered)
	ae.gw.attach.mu.Unlock()
	eq(t, left, 0, "delivery records left after the job ended")
	// Its next heartbeat brings it back.
	if st, _ := f.post("/v1/node/heartbeat", f.token, Map{"status": Map{"active_jobs": 0}}); st != 200 {
		t.Fatalf("heartbeat after the timeout = %d", st)
	}
	if !routed(ae, f) {
		t.Fatal("the node is not routed again after its next heartbeat")
	}
}

// The partition case: the node's held heartbeat ends normally, the node never sends the next one (its network is
// gone, the answer went nowhere), and a job is queued for it. Before, the job waited the whole heartbeat timeout
// (30 s); now it fails over once the acknowledgement timeout plus the requested hold have passed.
func TestJobForANodeThatDidNotComeBackAfterItsHoldFailsOver(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeTimeoutSec = 30; c.NodeAckTimeoutSec = 1 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	p := peerOf(ae, f)
	ae.gw.attach.mu.Lock()
	n := p.node
	ae.gw.attach.mu.Unlock()
	if n == nil {
		t.Fatal("no routing entry")
	}
	if r := <-heldHeartbeat(f, 200); r.status != 200 || r.body["held"] != true {
		t.Fatalf("held heartbeat = %d %v", r.status, r.body)
	}
	// From here the node is silent. A job is sent to it.
	start := time.Now()
	resp, err := ae.gw.attach.dispatch(context.Background(), n, Map{"model": "m",
		"messages": []any{Map{"role": "user", "content": "hi"}}})
	took := time.Since(start)
	if err != nil || resp == nil {
		t.Fatalf("dispatch: %v", err)
	}
	resp.Body.Close()
	eq(t, resp.StatusCode, 503, "a node error, so the next node is tried")
	if took > 4*time.Second {
		t.Fatalf("dispatch took %v; the grace is 1 s plus the 200 ms hold (checked every second)", took)
	}
	if routed(ae, f) {
		t.Fatal("a node that did not come back after its hold is still routed")
	}
	if st, _ := f.post("/v1/node/heartbeat", f.token, Map{"status": Map{"active_jobs": 0}}); st != 200 {
		t.Fatalf("heartbeat = %d", st)
	}
	if !routed(ae, f) {
		t.Fatal("the node is not routed again after its next heartbeat")
	}
}

// A node that keeps heartbeating after its held answers stays routed, however long it runs.
func TestNodeThatComesBackAfterEachHoldStaysRouted(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.NodeAckTimeoutSec = 1 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	end := time.Now().Add(2500 * time.Millisecond)
	for time.Now().Before(end) {
		if r := <-heldHeartbeat(f, 300); r.status != 200 {
			t.Fatalf("held heartbeat = %d", r.status)
		}
		if ae.gw.attach.silentAfterAnswer(f.peer, time.Second) {
			t.Fatal("a node that heartbeats right after each answer counted as silent")
		}
	}
	if !routed(ae, f) {
		t.Fatal("a node that keeps heartbeating left routing")
	}
}

// A command still waiting in the queue (no heartbeat has carried it yet) is not timed by the acknowledgement
// timeout: an old node without instant pickup may pick it up only at its next heartbeat.
func TestQueuedCommandIsNotTimedBeforeDelivery(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeAckTimeoutSec = 1 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	if ae.gw.attach.unacknowledged(f.peer, "never-sent", time.Millisecond) {
		t.Fatal("a command no heartbeat carried counted as unacknowledged")
	}
	if !routed(ae, f) {
		t.Fatal("the check took the node out of routing")
	}
}

func TestNodeAckTimeoutConfig(t *testing.T) {
	for _, v := range []string{"0", "0.5", "3601", "NaN"} {
		env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_NODE_ACK_TIMEOUT_SEC": v}
		if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil {
			t.Fatalf("GATEWAY_NODE_ACK_TIMEOUT_SEC=%s accepted", v)
		}
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey}
	c, err := ConfigFromEnv(func(s string) string { return env[s] })
	if err != nil || c.NodeAckTimeoutSec != 5 {
		t.Fatalf("default: %v %v", err, c.NodeAckTimeoutSec)
	}
}
