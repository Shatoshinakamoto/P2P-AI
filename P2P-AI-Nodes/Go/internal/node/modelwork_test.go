package node

// modelwork_test.go — load_model/unload_model run on the model worker (modelwork.go, NODE-SPEC 3.2 "Model
// commands"): heartbeats go on during a long pull, the queue is bounded, and shutdown stops a running pull.
// Same cases as the Python node's tests/test_model_worker.py.

import (
	"strings"
	"testing"
	"time"
)

// slowPull makes the mock's next pull stream `lines` progress lines 50 ms apart (about lines/20 seconds), then succeed.
func slowPull(ol *MockOllama, lines int) {
	la := strings.Repeat("a", 64)
	ev := []map[string]any{{"status": "pulling manifest"}}
	for i := 0; i < lines; i++ {
		ev = append(ev, pullLayer(la, 1000, int64(i)))
	}
	ol.mu.Lock()
	ol.PullEvents, ol.PullSize, ol.PullDelay = append(ev, map[string]any{"status": "success"}), 1000, 50*time.Millisecond
	ol.mu.Unlock()
}

func heartbeats(gw *MockGateway) int {
	gw.mu.Lock()
	defer gw.mu.Unlock()
	return len(gw.Heartbeats)
}

func pullCmd(id string) map[string]any {
	return cmd(id, "load_model", map[string]any{"model": map[string]any{"name": "llama3.1:8b", "digest": strings.Repeat("e", 64)}})
}

// TestHeartbeatsContinueDuringPull: a cycle that receives a long load_model returns at once, later cycles still
// heartbeat while the download runs, and the result arrives when it ends.
func TestHeartbeatsContinueDuringPull(t *testing.T) {
	gw, ol, n := pullNode(t, 100, 0)
	slowPull(ol, 30) // about 1.5 s
	cycle(t, n)
	gw.Send(pullCmd("p"), EnvOpts{})
	start := time.Now()
	if err := n.Cycle(); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("cycle waited for the pull: %v", d)
	}
	before := heartbeats(gw)
	for i := 0; i < 3; i++ {
		if err := n.Cycle(); err != nil {
			t.Fatal(err)
		}
	}
	if heartbeats(gw) != before+3 || gw.Result("p") != nil {
		t.Fatalf("heartbeats %d -> %d, result %v", before, heartbeats(gw), gw.Result("p"))
	}
	if !n.modelBusy.Load() {
		t.Fatal("model worker not busy during the pull")
	}
	waitFor(t, func() bool { return gw.Result("p") != nil })
	if gw.Result("p")["ok"] != true {
		t.Fatal(gw.Result("p"))
	}
	waitFor(t, func() bool { return !n.modelBusy.Load() })
}

// TestModelQueueBounded: behind a running pull at most maxModelQueue model commands wait; the next one is refused
// with resource_exhausted, and the queued ones still run in order afterwards.
func TestModelQueueBounded(t *testing.T) {
	gw, ol, n := pullNode(t, 100, 0)
	slowPull(ol, 20)
	cycle(t, n)
	gw.Send(pullCmd("p"), EnvOpts{})
	if err := n.Cycle(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { // the worker has taken "p" off the queue
		n.modelQMu.Lock()
		defer n.modelQMu.Unlock()
		return len(n.modelQ) == 0
	})
	for i := 0; i <= maxModelQueue; i++ {
		gw.Send(cmd("u"+string(rune('a'+i)), "unload_model", map[string]any{"digest": d1}), EnvOpts{})
	}
	if err := n.Cycle(); err != nil {
		t.Fatal(err)
	}
	last := "u" + string(rune('a'+maxModelQueue))
	if r := gw.Result(last); errCode(r) != "resource_exhausted" || errMsg(r) != "model queue full" {
		t.Fatalf("over the bound: %v", r)
	}
	waitFor(t, func() bool { return !n.modelBusy.Load() })
	if gw.Result("p")["ok"] != true || gw.Result("ua") == nil || gw.Result("u"+string(rune('a'+maxModelQueue-1))) == nil {
		t.Fatalf("%v", gw.Results)
	}
}

// TestShutdownStopsPull: shutdown during a pull closes the download at its next progress line and answers
// unavailable / shutting down; a model command queued behind it never starts.
func TestShutdownStopsPull(t *testing.T) {
	gw, ol, n := pullNode(t, 100, 0)
	slowPull(ol, 200) // about 10 s if it ran to the end
	cycle(t, n)
	gw.Send(pullCmd("p"), EnvOpts{})
	gw.Send(cmd("u", "unload_model", map[string]any{"digest": d1}), EnvOpts{})
	if err := n.Cycle(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // the download is under way
	start := time.Now()
	n.Shutdown()
	if !n.waitModelIdle(3 * time.Second) {
		t.Fatal("pull did not stop")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("stop took %v", d)
	}
	for _, id := range []string{"p", "u"} {
		if r := gw.Result(id); errCode(r) != "unavailable" || errMsg(r) != "shutting down" {
			t.Fatalf("%s: %v", id, r)
		}
	}
	waitFor(t, func() bool { ol.mu.Lock(); defer ol.mu.Unlock(); return ol.PullCancelled })
	ol.mu.Lock()
	defer ol.mu.Unlock()
	if _, ok := ol.Installed["llama3.1:8b"]; ok {
		t.Fatal("a stopped pull was installed")
	}
}

// TestEnqueueAfterShutdown: a model command that arrives after shutdown began is refused at once.
func TestEnqueueAfterShutdown(t *testing.T) {
	gw, _, n := pullNode(t, 100, 0)
	cycle(t, n)
	n.Shutdown()
	n.enqueueModel(pullCmd("late"))
	if r := gw.Result("late"); errCode(r) != "unavailable" || n.modelBusy.Load() {
		t.Fatalf("%v", r)
	}
}
