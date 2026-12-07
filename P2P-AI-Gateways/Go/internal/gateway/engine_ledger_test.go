package gateway

// engine_ledger_test.go — NR-7: per-engine slot caps from a dual-engine node's own split, the demand shares sent
// back to native nodes, and the admin ledger view.

import (
	"path/filepath"
	"strings"
	"testing"
)

func dualNode(slotsOllama, slotsNative int) *Node {
	return &Node{Name: "dual", VRAMGB: 24, Models: []string{"llama3.2:1b", "nexus/qwen-t"},
		Lanes: []EngineLane{{Kind: laneNexusNative, Slots: slotsNative}, {Kind: laneOllama, Slots: slotsOllama}}}
}

func TestMemBucket(t *testing.T) {
	if memBucket("nexus/qwen-t") != bucketNative || memBucket("llama3.2:1b") != bucketOllama || memBucket("hf.co/nexus/x") != bucketOllama {
		t.Fatal("buckets")
	}
}

func TestSlotSplitCapsEachEngine(t *testing.T) {
	r, now := testRegistry(t)
	n := addTestNode(t, r, dualNode(2, 1))
	l1, ok := r.Acquire(n, "nexus/qwen-t", 1)
	if !ok {
		t.Fatal("first native request")
	}
	if _, ok := r.Acquire(n, "nexus/qwen-t", 1); ok {
		t.Fatal("second native request passed the node's 1-slot split")
	}
	r.mu.Lock()
	why := r.excludeReason(n, "nexus/qwen-t", *now)
	r.mu.Unlock()
	if !strings.Contains(why, "nexus-native slot split") {
		t.Fatalf("reason %q", why)
	}
	if len(r.Saturated("nexus/qwen-t", TrustPublic)) != 1 {
		t.Fatal("a full engine must count as saturated (failover waits for it)")
	}
	// The Ollama engine has its own slots.
	a, ok1 := r.Acquire(n, "llama3.2:1b", 2)
	b, ok2 := r.Acquire(n, "llama3.2:1b", 2)
	if !ok1 || !ok2 {
		t.Fatal("ollama slots")
	}
	if _, ok := r.Acquire(n, "llama3.2:1b", 2); ok {
		t.Fatal("third ollama request passed the 2-slot split")
	}
	r.Release(l1, Outcome{})
	r.Release(l1, Outcome{}) // a second release changes nothing
	if _, ok := r.Acquire(n, "nexus/qwen-t", 1); !ok {
		t.Fatal("native slot not freed")
	}
	r.Release(a, Outcome{})
	r.Release(b, Outcome{})
	r.mu.Lock()
	st := laneStatusLocked(n)
	r.mu.Unlock()
	if st == nil || st[bucketNative].(Map)["inflight"] != 1 || st[bucketOllama].(Map)["inflight"] != 0 || st[bucketNative].(Map)["slots"] != 1 {
		t.Fatalf("ledger status %v", st)
	}
	// A node without slot claims is not capped per engine.
	m := addTestNode(t, r, &Node{Name: "plain", VRAMGB: 24, Models: []string{"llama3.2:1b"}})
	for i := 0; i < 5; i++ {
		if _, ok := r.Acquire(m, "llama3.2:1b", 1); !ok {
			t.Fatalf("plain node request %d", i)
		}
	}
	r.mu.Lock()
	if laneStatusLocked(m) != nil {
		t.Fatal("plain node shows an engine ledger")
	}
	r.mu.Unlock()
}

func TestEngineDemandShares(t *testing.T) {
	r, now := testRegistry(t)
	if r.EngineDemand() != nil {
		t.Fatal("no traffic: no shares")
	}
	n := addTestNode(t, r, dualNode(0, 0))
	for i := 0; i < 3; i++ {
		l, _ := r.Acquire(n, "nexus/qwen-t", 1)
		r.Release(l, Outcome{})
	}
	l, _ := r.Acquire(n, "llama3.2:1b", 1)
	r.Release(l, Outcome{})
	d := r.EngineDemand()
	if d["nexus"] != 0.75 || d["ollama"] != 0.25 {
		t.Fatalf("shares %v", d)
	}
	// Old traffic fades: after many half-lives there is too little left to report.
	*now += 20 * demandHalfLife
	if r.EngineDemand() != nil {
		t.Fatal("stale shares still reported")
	}
}

func TestHeartbeatSendsDemandToNativeNodesOnly(t *testing.T) {
	ae := setupAttach(t, func(c *Config) { c.NexusParityListFile = filepath.Join(parityVectors, "valid-native-pin.json") })
	ae.gw.Reg.mu.Lock()
	ae.gw.Reg.demand = engineDemand{ollama: 1, native: 3, at: ae.gw.Reg.clock()}
	ae.gw.Reg.mu.Unlock()
	nat := newFakeNode(t, ae)
	nat.extraCaps = nativeCaps(nil)
	nat.attach(enroll)
	plain := newFakeNode(t, ae)
	plain.attach(enroll)
	_, a := nat.post("/v1/node/heartbeat", nat.token, Map{"status": Map{"active_jobs": 0}})
	_, b := plain.post("/v1/node/heartbeat", plain.token, Map{"status": Map{"active_jobs": 0}})
	d, _ := a["engine_demand"].(Map)
	if d == nil || d["nexus"] != 0.75 {
		t.Fatalf("native node answer %v", a)
	}
	if _, has := b["engine_demand"]; has {
		t.Fatalf("plain node got engine_demand: %v", b)
	}
}
