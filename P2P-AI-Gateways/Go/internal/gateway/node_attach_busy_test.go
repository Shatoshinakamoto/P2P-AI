package gateway

// node_attach_busy_test.go -- a node that is busy with a slow (real) model job stays routed and its jobs succeed even
// when its next heartbeat comes seconds late (node_attach.go: lastContact, busyLocked, silentGrace). Found by the
// first real-model load runs of 2026-11-17 (HistoryTest/runs/2026-11-17_124415Z_load_119d06e: Python nodes, 9 of 103
// requests answered; 2026-11-17_130730Z_load_119d06e: Go nodes, 2 of 50): after a held heartbeat answer carried a
// job, the node's next heartbeat came about 20 s later, past the 6 s grace (acknowledgement timeout 5 s plus the
// 1 s hold), so the gateway failed the job with 502 and took the node out of routing although it was streaming.
// The older partition tests (node_attach_ack_test.go) still hold: a node that says nothing at all leaves routing.
// Security: liveness is decided by the gateway's own clock and by authenticated requests only (CWE-306, NIST SC-5);
// a node's claims (active_jobs) never extend a grace.

import (
	"context"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// slowNode heartbeats with wait_ms like a real node and runs each run_inference job off its loop: it acknowledges,
// then waits silent for silence, then streams tokens one every gap. With pauseLoop the heartbeat loop stops for the
// whole job (what the real-model runs showed); otherwise it keeps heartbeating. It stops with stop.
type slowNode struct {
	*fakeNode
	silence, gap time.Duration
	tokens       int
	pauseLoop    bool
	beats        atomic.Int64
}

func (s *slowNode) loop() {
	go func() {
		defer close(s.done)
		for {
			select {
			case <-s.stop:
				return
			default:
			}
			st, m := s.post("/v1/node/heartbeat", s.token, Map{"wait_ms": 200, "status": Map{"active_jobs": 0,
				"loaded": []Map{{"name": "m", "digest": strings.Repeat("a", 64), "vram_bytes": 0}}}})
			s.beats.Add(1)
			if st != 200 {
				time.Sleep(50 * time.Millisecond)
				continue
			}
			cmds, _ := m["commands"].([]any)
			var jobDone chan struct{}
			for _, c := range cmds {
				cmd, err := s.verify(c.(Map))
				if err != nil || cmd["type"] != "run_inference" {
					continue
				}
				cid := cmd["command_id"].(string)
				job := cmd["run_inference"].(Map)["job_id"].(string)
				s.post("/v1/node/command_result", s.token, Map{"command_id": cid, "ok": true})
				jobDone = make(chan struct{})
				go func(done chan struct{}) {
					defer close(done)
					time.Sleep(s.silence) // prompt evaluation: no token yet
					for i := 0; i < s.tokens; i++ {
						s.post("/v1/node/events", s.token, Map{"job_id": job, "event": Map{"type": "token", "token": "x"}})
						time.Sleep(s.gap)
					}
					s.post("/v1/node/events", s.token, Map{"job_id": job, "event": Map{"type": "completed", "tokens": s.tokens}})
				}(jobDone)
			}
			if jobDone != nil && s.pauseLoop {
				<-jobDone // the heartbeat loop is held up for the whole job
			}
		}
	}()
}

// runSlowJob dispatches one chat to the slow node and returns its status and how long it took.
func runSlowJob(t *testing.T, ae *attachEnv, s *slowNode) (int, string, time.Duration) {
	t.Helper()
	p := peerOf(ae, s.fakeNode)
	ae.gw.attach.mu.Lock()
	n := p.node
	ae.gw.attach.mu.Unlock()
	if n == nil {
		t.Fatal("no routing entry")
	}
	start := time.Now()
	resp, err := ae.gw.attach.dispatch(context.Background(), n, Map{"model": "m",
		"messages": []any{Map{"role": "user", "content": "hi"}}})
	took := time.Since(start)
	if err != nil || resp == nil {
		t.Fatalf("dispatch: %v", err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp.StatusCode, string(b), took
}

// The real-model case: the node streams its tokens while its heartbeat loop is held up for the whole job (here 4 s,
// four times the 1 s acknowledgement timeout plus the hold). Before the fix the job failed after about 1.2 s.
func TestBusyNodeWithLateHeartbeatFinishesItsJob(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeTimeoutSec = 60; c.NodeAckTimeoutSec = 1 })
	s := &slowNode{fakeNode: newFakeNode(t, ae), silence: 300 * time.Millisecond, gap: 250 * time.Millisecond,
		tokens: 15, pauseLoop: true}
	s.attach(enroll)
	s.loop()
	defer s.shutdown()
	st, body, took := runSlowJob(t, ae, s)
	if st != 200 || !strings.Contains(body, strings.Repeat("x", 15)) {
		t.Fatalf("busy node's job = %d %q after %v, want 200 with every token", st, body, took)
	}
	if took < 3*time.Second {
		t.Fatalf("the job took %v; the slow node should have needed about 4 s", took)
	}
	if !routed(ae, s.fakeNode) {
		t.Fatal("a busy node that kept streaming left routing")
	}
}

// The pattern of the real-model runs: a second job is queued for the node while its first one runs and its
// heartbeat loop is held up. Before the fix the second job's wait counted the late heartbeat as a lost connection
// (after 1.2 s here, 6 s with the defaults), took the node out of routing, and that failed the first, streaming job
// too (both 502). Now the second job waits for the node's next heartbeat and both succeed.
func TestSecondJobForABusyNodeDoesNotFailTheFirst(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeTimeoutSec = 60; c.NodeAckTimeoutSec = 1 })
	s := &slowNode{fakeNode: newFakeNode(t, ae), silence: 200 * time.Millisecond, gap: 250 * time.Millisecond,
		tokens: 12, pauseLoop: true}
	s.attach(enroll)
	s.loop()
	defer s.shutdown()
	type res struct {
		st   int
		body string
	}
	first := make(chan res, 1)
	go func() {
		st, body, _ := runSlowJob(t, ae, s)
		first <- res{st, body}
	}()
	p := peerOf(ae, s.fakeNode)
	waitFor(t, func() bool {
		ae.gw.attach.mu.Lock()
		defer ae.gw.attach.mu.Unlock()
		return busyLocked(p)
	}, "the first job is acknowledged")
	st2, body2, took2 := runSlowJob(t, ae, s)
	r1 := <-first
	if r1.st != 200 || !strings.Contains(r1.body, strings.Repeat("x", 12)) {
		t.Fatalf("first job = %d %q, want 200 (the second job must not take the node for gone)", r1.st, r1.body)
	}
	if st2 != 200 || !strings.Contains(body2, strings.Repeat("x", 12)) {
		t.Fatalf("second job = %d %q after %v, want 200 once the node heartbeats again", st2, body2, took2)
	}
	if !routed(ae, s.fakeNode) {
		t.Fatal("the busy node left routing")
	}
}

// Prompt evaluation of a long prompt: the node acknowledged and then says nothing at all (no heartbeat, no token) for
// 3 s, three times the idle grace. A busy node gets the heartbeat timeout instead, so the job still succeeds.
func TestBusyNodeSilentDuringPromptEvaluationKeepsItsJob(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeTimeoutSec = 60; c.NodeAckTimeoutSec = 1 })
	s := &slowNode{fakeNode: newFakeNode(t, ae), silence: 3 * time.Second, gap: 10 * time.Millisecond, tokens: 3,
		pauseLoop: true}
	s.attach(enroll)
	s.loop()
	defer s.shutdown()
	st, body, took := runSlowJob(t, ae, s)
	if st != 200 || !strings.Contains(body, "xxx") {
		t.Fatalf("job after a 3 s silent prompt evaluation = %d %q after %v, want 200", st, body, took)
	}
	if !routed(ae, s.fakeNode) {
		t.Fatal("a busy node left routing during its prompt evaluation")
	}
}

// A busy node that goes silent for good (crash, pulled cable) still fails over: after the heartbeat timeout its job
// ends with a node error (503), so the gateway can try the next node, and the node is out of routing.
func TestBusyNodeThatGoesSilentForGoodFailsOver(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 3; c.NodeTimeoutSec = 60; c.NodeAckTimeoutSec = 1 })
	s := &slowNode{fakeNode: newFakeNode(t, ae), silence: time.Hour, pauseLoop: true}
	s.attach(enroll)
	s.loop()
	defer func() {
		close(s.stop) // the job goroutine sleeps an hour; the loop is held by it, so do not wait for done
	}()
	st, _, took := runSlowJob(t, ae, s)
	if st != 503 {
		t.Fatalf("job of a node that went silent = %d, want 503", st)
	}
	if took < 2*time.Second || took > 8*time.Second {
		t.Fatalf("failed over after %v; the heartbeat timeout is 3 s (checked every second)", took)
	}
}

// An idle node that asked to be held keeps the short grace: busyLocked only counts jobs the node acknowledged, so a
// claim of active_jobs in a heartbeat does not stretch it (the partition case of node_attach_ack_test.go).
func TestNodeActiveJobsClaimDoesNotExtendTheGrace(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.HeartbeatTimeoutSec = 30; c.NodeAckTimeoutSec = 1 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	st, _ := f.post("/v1/node/heartbeat", f.token, Map{"wait_ms": 200, "status": Map{"active_jobs": 5}})
	if st != 200 {
		t.Fatalf("held heartbeat = %d", st)
	}
	p := peerOf(ae, f)
	ae.gw.attach.mu.Lock()
	busy, grace := busyLocked(p), ae.gw.attach.silentGrace(p, time.Second)
	ae.gw.attach.mu.Unlock()
	if busy || grace > 2*time.Second {
		t.Fatalf("busy=%v grace=%v for a node that only claimed active_jobs; want the idle grace (1.2 s)", busy, grace)
	}
	time.Sleep(1500 * time.Millisecond)
	if !ae.gw.attach.silentAfterAnswer(f.peer, time.Second) {
		t.Fatal("a silent idle node was not taken for gone after its grace")
	}
}

// Any authenticated request counts as contact; an unauthenticated one does not (CWE-306).
func TestOnlyAuthenticatedRequestsCountAsContact(t *testing.T) {
	ae := setupAttach(t, nil)
	f := newFakeNode(t, ae)
	f.attach(enroll)
	p := peerOf(ae, f)
	ae.gw.attach.mu.Lock()
	p.lastContact = time.Time{}
	ae.gw.attach.mu.Unlock()
	if st, _ := f.post("/v1/node/events", "not-a-session-token", Map{"job_id": "j", "event": Map{"type": "token"}}); st != 401 {
		t.Fatalf("event with a wrong token = %d, want 401", st)
	}
	ae.gw.attach.mu.Lock()
	zero := p.lastContact.IsZero()
	ae.gw.attach.mu.Unlock()
	if !zero {
		t.Fatal("an unauthenticated request was counted as the node's contact")
	}
	if st, _ := f.post("/v1/node/events", f.token, Map{"job_id": "unknown", "event": Map{"type": "token"}}); st != 200 {
		t.Fatalf("event = %d", st)
	}
	ae.gw.attach.mu.Lock()
	zero = p.lastContact.IsZero()
	ae.gw.attach.mu.Unlock()
	if zero {
		t.Fatal("an authenticated event did not count as contact")
	}
}

// ADR-055: a node's batched token event (up to 16 KiB of encoded text) is accepted even when the operator lowered
// GATEWAY_MAX_BODY_BYTES for clients; the event bound has a 64 KiB floor and stays fixed above it (CWE-770).
func TestNodeEventBodyFloor(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.MaxBodyBytes = 2048 })
	f := newFakeNode(t, ae)
	f.attach(enroll)
	if st, _ := f.post("/v1/node/events", f.token, Map{"job_id": "unknown", "event": Map{"type": "token", "token": strings.Repeat("a", 16<<10)}}); st != 200 {
		t.Fatalf("16 KiB token event = %d, want 200", st)
	}
	if st, _ := f.post("/v1/node/events", f.token, Map{"job_id": "unknown", "event": Map{"type": "token", "token": strings.Repeat("a", attachEventMinBytes)}}); st != 413 {
		t.Fatalf("event over the floor = %d, want 413", st)
	}
	// Unauthenticated callers never reach the larger read.
	if st, _ := f.post("/v1/node/events", "not-a-session-token", Map{"job_id": "j", "event": Map{"type": "token"}}); st != 401 {
		t.Fatalf("unauthenticated = %d, want 401", st)
	}
}
