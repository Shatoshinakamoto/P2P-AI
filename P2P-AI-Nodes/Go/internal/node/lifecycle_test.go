package node

// Tests for the node lifecycle (NODE-SPEC section 11): the shared "backoff" vectors, the retry rule, and integration
// tests for cancel_job, graceful shutdown, abandoned jobs, retried terminal events and the jittered reconnect.

import (
	"encoding/json"
	"errors"
	"math"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBackoffVectors(t *testing.T) {
	b, err := os.ReadFile("../../../spec/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		B struct {
			Delay []struct {
				Bs float64 `json:"backoff_s"`
				Rr float64 `json:"r"`
				Ds float64 `json:"delay_s"`
			} `json:"delay"`
			Next []struct {
				B float64 `json:"backoff_s"`
				N float64 `json:"next_s"`
			} `json:"next"`
			Retry []struct {
				S int  `json:"status"`
				R bool `json:"retry"`
			} `json:"retry"`
			Attempts int       `json:"attempts"`
			Delays   []float64 `json:"retry_delays_s"`
			Grace    float64   `json:"shutdown_grace_s"`
		} `json:"backoff"`
	}
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.B.Delay {
		if got := BackoffDelay(c.Bs, c.Rr); math.Abs(got-c.Ds) > 1e-9 {
			t.Errorf("delay(%v,%v)=%v want %v", c.Bs, c.Rr, got, c.Ds)
		}
	}
	for _, c := range v.B.Next {
		if got := NextBackoff(c.B); got != c.N {
			t.Errorf("next(%v)=%v want %v", c.B, got, c.N)
		}
	}
	for _, c := range v.B.Retry {
		if Retryable(c.S) != c.R {
			t.Errorf("retryable(%d) want %v", c.S, c.R)
		}
	}
	if RetryAttempts != v.B.Attempts || !reflect.DeepEqual(RetryDelaysS, v.B.Delays) || ShutdownGraceS != v.B.Grace {
		t.Fatal("constants differ from the vectors")
	}
	if len(v.B.Delay) == 0 || len(v.B.Retry) == 0 {
		t.Fatal("vectors missing")
	}
	for i := 0; i < 200; i++ {
		if d := jittered(60); d < 30 || d >= 60 {
			t.Fatal(d)
		}
	}
}

func TestSendWithRetry(t *testing.T) {
	old := retrySleep
	retrySleep = func(float64) {}
	t.Cleanup(func() { retrySleep = old })
	run := func(statuses []int, stopping bool) (int, int) {
		calls := 0
		err := sendWithRetry(func() error {
			calls++
			if calls <= len(statuses) {
				if statuses[calls-1] == 0 {
					return errors.New("connection refused")
				}
				return &HTTPError{Status: statuses[calls-1]}
			}
			return nil
		}, func() bool { return stopping })
		if err == nil {
			return 200, calls
		}
		return statusOf(err), calls
	}
	cases := []struct {
		in             []int
		stopping       bool
		status, called int
	}{
		{[]int{503}, false, 200, 2}, {[]int{0, 429}, false, 200, 3}, {[]int{503, 503, 503}, false, 503, 3},
		{[]int{404}, false, 404, 1}, {[]int{401}, false, 401, 1}, {[]int{503}, true, 503, 1},
	}
	for _, c := range cases {
		if s, n := run(c.in, c.stopping); s != c.status || n != c.called {
			t.Errorf("%v stopping=%v: got %d after %d calls", c.in, c.stopping, s, n)
		}
	}
}

// Non-terminal job events are sent again only after a 429 (node.go postEvent): the gateway is up and asked for a
// slower pace. Other failures are not retried, so a gateway that is down does not stall every token for 1.5 s.
func TestSendWithRetryIfOnly429(t *testing.T) {
	old := retrySleep
	retrySleep = func(float64) {}
	t.Cleanup(func() { retrySleep = old })
	only429 := func(s int) bool { return s == 429 }
	for _, c := range []struct {
		in     []int
		called int
		ok     bool
	}{
		{[]int{429}, 2, true}, {[]int{429, 429}, 3, true}, {[]int{429, 429, 429}, 3, false},
		{[]int{503}, 1, false}, {[]int{0}, 1, false}, {[]int{401}, 1, false},
	} {
		calls := 0
		err := sendWithRetryIf(func() error {
			calls++
			if calls <= len(c.in) {
				if c.in[calls-1] == 0 {
					return errors.New("connection refused")
				}
				return &HTTPError{Status: c.in[calls-1]}
			}
			return nil
		}, func() bool { return false }, only429)
		if calls != c.called || (err == nil) != c.ok {
			t.Errorf("%v: %d calls, err %v", c.in, calls, err)
		}
	}
}

func lastEvent(gw *MockGateway, id string) map[string]any {
	ev := gw.EventsFor(id)
	if len(ev) == 0 {
		return nil
	}
	return ev[len(ev)-1]
}

func hasEvent(gw *MockGateway, id, typ string) bool {
	for _, e := range gw.EventsFor(id) {
		if e["type"] == typ {
			return true
		}
	}
	return false
}

var manyWords = strings.TrimSpace(strings.Repeat("w ", 200))

func TestCancelJobEndsRunningJob(t *testing.T) {
	gw, ol, n := setup(t)
	ol.setLoaded("llama3.2:1b")
	ol.mu.Lock()
	ol.ChunkDelay = 50 * time.Millisecond
	ol.mu.Unlock()
	cycle(t, n)
	gw.Send(cmd("r", "run_inference", map[string]any{"job_id": "jc", "model_digest": d1, "prompt": manyWords}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return hasEvent(gw, "jc", "token") })
	gw.Send(cmd("c", "cancel_job", map[string]any{"job_id": "jc"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { e := lastEvent(gw, "jc"); return e != nil && e["type"] == "error" })
	if e := lastEvent(gw, "jc"); errCode(e) != "cancelled" || errMsg(e) != "job cancelled" {
		t.Fatal(e)
	}
}

func TestShutdownEndsRunningJobsWithUnavailable(t *testing.T) {
	gw, ol, n := setup(t)
	ol.setLoaded("llama3.2:1b")
	ol.mu.Lock()
	ol.ChunkDelay = 50 * time.Millisecond
	ol.mu.Unlock()
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	_ = ln.Close()
	n.Cfg.StatusListen, n.Cfg.HeartbeatIntervalS = addr, 0.05
	gw.Send(cmd("r", "run_inference", map[string]any{"job_id": "js", "model_digest": d1, "prompt": manyWords}), EnvOpts{})
	done := make(chan int, 1)
	go func() { done <- n.Run(false) }()
	waitFor(t, func() bool { return hasEvent(gw, "js", "token") })
	t0 := time.Now()
	n.Shutdown()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatal(code)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("Run did not return")
	}
	if time.Since(t0) > 3*time.Second || !n.Drained() {
		t.Fatal("job not stopped at its next chunk")
	}
	if e := lastEvent(gw, "js"); errCode(e) != "unavailable" || errMsg(e) != "node shutting down" {
		t.Fatal(e)
	}
	gw.mu.Lock()
	beats := len(gw.Heartbeats)
	gw.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	gw.mu.Lock()
	if len(gw.Heartbeats) != beats {
		t.Fatal("heartbeat after shutdown")
	}
	gw.mu.Unlock()
	if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		_ = c.Close()
		t.Fatal("status server still open")
	}
	// A command still being handled after shutdown began starts no job.
	env := gw.Envelope(cmd("late", "run_inference", map[string]any{"job_id": "jl", "model_digest": d1, "prompt": "x"}), EnvOpts{})
	n.HandleEnvelope(&env)
	if errCode(gw.Result("late")) != "unavailable" || errCode(lastEvent(gw, "jl")) != "unavailable" {
		t.Fatal(gw.Result("late"))
	}
}

// A job still waiting for Ollama's first chunk (a long prefill) used to be abandoned at shutdown. Since ADR-053 (A9)
// the job's context closes the Ollama request, so the job ends with unavailable inside the grace period and the
// node drains; the abandon path stays only as a fallback for a backend that ignores a closed request.
func TestShutdownStopsJobsStuckInOllama(t *testing.T) {
	gw, ol, n := setup(t)
	old := shutdownGrace
	shutdownGrace = 0.3
	t.Cleanup(func() { shutdownGrace = old })
	ol.setLoaded("llama3.2:1b")
	ol.mu.Lock()
	ol.Hang = 2 * time.Second
	ol.mu.Unlock()
	n.Cfg.HeartbeatIntervalS = 0.05
	gw.Send(cmd("r", "run_inference", map[string]any{"job_id": "jh", "model_digest": d1, "prompt": "x"}), EnvOpts{})
	done := make(chan int, 1)
	go func() { done <- n.Run(false) }()
	waitFor(t, func() bool { return hasEvent(gw, "jh", "scheduled") })
	t0 := time.Now()
	n.Shutdown()
	if code := <-done; code != 0 || time.Since(t0) > 2*time.Second {
		t.Fatal(code, time.Since(t0))
	}
	if !n.Drained() || n.Exec.ActiveJobs() != 0 {
		t.Fatal("job stuck in prefill was not stopped")
	}
	if e := lastEvent(gw, "jh"); errCode(e) != "unavailable" || errMsg(e) != "node shutting down" {
		t.Fatal(e)
	}
}

func TestTerminalEventsAndResultsAreRetried(t *testing.T) {
	old := retrySleep
	retrySleep = func(float64) {}
	t.Cleanup(func() { retrySleep = old })
	gw, ol, n := setup(t)
	ol.setLoaded("llama3.2:1b")
	cycle(t, n)
	set := func(term, res, status int) {
		gw.mu.Lock()
		gw.FailTerminal, gw.FailResults, gw.FailStatus = term, res, status
		gw.mu.Unlock()
	}
	attempts := func(job string) int { gw.mu.Lock(); defer gw.mu.Unlock(); return gw.TerminalAttempts[job] }
	set(1, 1, 503)
	gw.Send(cmd("r1", "run_inference", map[string]any{"job_id": "j1", "model_digest": d1, "prompt": "a b"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return hasEvent(gw, "j1", "completed") })
	gw.mu.Lock()
	if gw.TerminalAttempts["j1"] != 2 || gw.ResultAttempts["r1"] != 2 {
		t.Fatal(gw.TerminalAttempts, gw.ResultAttempts)
	}
	gw.mu.Unlock()
	set(5, 0, 503)
	gw.Send(cmd("r2", "run_inference", map[string]any{"job_id": "j2", "model_digest": d1, "prompt": "a b"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return attempts("j2") == 3 })
	time.Sleep(200 * time.Millisecond)
	if attempts("j2") != 3 || hasEvent(gw, "j2", "completed") {
		t.Fatal("at most 3 attempts")
	}
	set(1, 0, 404)
	gw.Send(cmd("r3", "run_inference", map[string]any{"job_id": "j3", "model_digest": d1, "prompt": "a b"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return attempts("j3") == 1 })
	time.Sleep(200 * time.Millisecond)
	if attempts("j3") != 1 {
		t.Fatal("a 404 is final")
	}
	set(0, 0, 503)
}

func TestReconnectBackoffIsJittered(t *testing.T) {
	gw, _, n := setup(t)
	gw.Close() // gateway down: every cycle fails
	var waits []float64
	oldJ, oldS := jittered, nodeSleep
	jittered = func(b float64) float64 { return BackoffDelay(b, 0.5) }
	nodeSleep = func(n *Node, s float64) bool {
		waits = append(waits, s)
		if len(waits) >= 4 {
			n.Shutdown()
		}
		return !n.stopping()
	}
	t.Cleanup(func() { jittered, nodeSleep = oldJ, oldS })
	if code := n.Run(false); code != 0 {
		t.Fatal(code)
	}
	if !reflect.DeepEqual(waits, []float64{0.75, 1.5, 3, 6}) {
		t.Fatal(waits)
	}
}
