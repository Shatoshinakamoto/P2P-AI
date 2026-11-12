package node

// Tests for instant pickup (node.go cycle and Run, NODE-SPEC 4): Run asks the gateway to hold each heartbeat
// (wait_ms) and, when the gateway did, sends the next one without sleeping; Cycle never asks. Security: a gateway
// that claims a hold but answers at once with nothing cannot make the node spin, and a held heartbeat does not
// delay shutdown (CWE-400, CWE-835).

import (
	"sync"
	"testing"
	"time"
)

// runFor runs n.Run in the background until stop returns true for the heartbeats seen, then shuts the node down.
// It returns the sleeps Run asked for.
func runFor(t *testing.T, gw *MockGateway, n *Node, stop func(hb int) bool) []float64 {
	t.Helper()
	var mu sync.Mutex
	var sleeps []float64
	old := nodeSleep
	nodeSleep = func(n *Node, s float64) bool {
		mu.Lock()
		sleeps = append(sleeps, s)
		mu.Unlock()
		select {
		case <-n.stop:
			return false
		case <-time.After(time.Duration(s * float64(time.Second))):
			return true
		}
	}
	t.Cleanup(func() { nodeSleep = old })
	done := make(chan int, 1)
	go func() { done <- n.Run(false) }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		gw.mu.Lock()
		hb := len(gw.Heartbeats)
		gw.mu.Unlock()
		if stop(hb) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d heartbeats in 10 s", hb)
		}
		time.Sleep(5 * time.Millisecond)
	}
	n.Shutdown()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after Shutdown")
	}
	mu.Lock()
	defer mu.Unlock()
	return append([]float64{}, sleeps...)
}

func TestRunAsksForHoldAndSkipsTheSleep(t *testing.T) {
	gw, _, n := setup(t)
	n.Cfg.HeartbeatIntervalS = 0.2
	gw.Hold, gw.HoldDelay = true, 150*time.Millisecond // at least half the interval: a real hold
	sleeps := runFor(t, gw, n, func(hb int) bool { return hb >= 4 })
	gw.mu.Lock()
	defer gw.mu.Unlock()
	for i, b := range gw.Heartbeats {
		if v, ok := b["wait_ms"].(float64); !ok || v != 200 {
			t.Fatalf("heartbeat %d wait_ms = %v, want 200", i, b["wait_ms"])
		}
	}
	if len(sleeps) != 0 {
		t.Fatalf("the node slept %v between held heartbeats", sleeps)
	}
}

func TestRunSleepsWhenTheGatewayDoesNotHold(t *testing.T) {
	gw, _, n := setup(t)
	n.Cfg.HeartbeatIntervalS = 0.2 // an old gateway: wait_ms is ignored and no held comes back
	sleeps := runFor(t, gw, n, func(hb int) bool { return hb >= 3 })
	if len(sleeps) < 2 {
		t.Fatalf("want a sleep after each heartbeat, got %v", sleeps)
	}
	for _, s := range sleeps {
		if s <= 0 || s > 0.2 {
			t.Fatalf("sleep %v outside (0, interval]", s)
		}
	}
}

func TestRunDoesNotSpinOnAnEarlyHeldAnswer(t *testing.T) {
	gw, _, n := setup(t)
	n.Cfg.HeartbeatIntervalS = 0.2
	gw.Hold = true // held: true at once, with no command: not a real hold
	start := time.Now()
	sleeps := runFor(t, gw, n, func(hb int) bool { return hb >= 3 })
	if len(sleeps) < 2 {
		t.Fatalf("the node did not sleep after early held answers: %v", sleeps)
	}
	if time.Since(start) < 300*time.Millisecond {
		t.Fatalf("3 heartbeats in %v: the node spun", time.Since(start))
	}
}

func TestCycleNeverAsksForHold(t *testing.T) {
	gw, _, n := setup(t)
	gw.Hold, gw.HoldDelay = true, time.Second
	start := time.Now()
	if err := n.Cycle(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("Cycle waited %v", time.Since(start))
	}
	gw.mu.Lock()
	defer gw.mu.Unlock()
	if _, asked := gw.Heartbeats[len(gw.Heartbeats)-1]["wait_ms"]; asked {
		t.Fatal("Cycle sent wait_ms")
	}
}

func TestShutdownCutsAHeldHeartbeatShort(t *testing.T) {
	gw, _, n := setup(t)
	n.Cfg.HeartbeatIntervalS = 5
	gw.Hold, gw.HoldDelay = true, 5*time.Second
	done := make(chan int, 1)
	go func() { done <- n.Run(false) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		gw.mu.Lock()
		hb := len(gw.Heartbeats)
		gw.mu.Unlock()
		if hb >= 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no heartbeat")
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond) // the heartbeat is now held by the gateway
	start := time.Now()
	n.Shutdown()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Run waited for the held heartbeat after Shutdown")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("shutdown took %v", d)
	}
}

func TestWaitMs(t *testing.T) {
	for _, c := range []struct {
		in   float64
		want int
	}{{5, 5000}, {0.2, 200}, {30, maxWaitMs}, {0, 0}, {-1, -1000}} {
		if got := waitMs(c.in); got != c.want {
			t.Errorf("waitMs(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}
