package node

// slot_split_test.go — NR-7: the dual-engine slot split (optimiser, enforcement, gateway demand input, config).

import (
	"strings"
	"testing"
)

const kib = 1024

func TestSplitSlotsOptimiser(t *testing.T) {
	ctx := int64(8192)
	base := SlotInput{FreeBytes: 8 << 30, KVNexus: 128 * kib * ctx, KVOllama: 128 * kib * ctx, VNexus: 0.5, VOllama: 0.5,
		CapNexus: 20, CapOllama: 10, MaxJobs: 40, NeedNexus: true, NeedOllama: true}
	// 8 GiB / 1 GiB per slot = 8 slots in total, shared evenly at equal demand and equal kv.
	sn, so := SplitSlots(base)
	if sn+so != 8 || sn != 4 || so != 4 {
		t.Fatalf("even split = %d/%d", sn, so)
	}
	// Hybrid NEXUS model (16 KiB per token): NEXUS gets many more slots for the same memory.
	h := base
	h.KVNexus = 16 * kib * ctx
	if sn, so = SplitSlots(h); sn <= so || sn > 20 {
		t.Fatalf("hybrid split = %d/%d", sn, so)
	}
	// Demand moves to Ollama: Ollama gets more, NEXUS keeps one.
	d := base
	d.VNexus, d.VOllama = 0, 1
	if sn, so = SplitSlots(d); sn != 1 || so != 7 {
		t.Fatalf("ollama-heavy split = %d/%d", sn, so)
	}
	// max_concurrent_jobs stays the hard cap; class caps bound each engine.
	j := base
	j.MaxJobs = 2
	if sn, so = SplitSlots(j); sn+so > 2 || sn < 1 || so < 1 {
		t.Fatalf("job cap split = %d/%d", sn, so)
	}
	c := base
	c.FreeBytes, c.CapNexus, c.CapOllama = 1<<50, 10, 5
	if sn, so = SplitSlots(c); sn > 10 || so > 5 {
		t.Fatalf("class caps = %d/%d", sn, so)
	}
	// Memory for one slot only: the floor is dropped and the better engine wins.
	m := base
	m.FreeBytes = 1 << 30
	if sn, so = SplitSlots(m); sn+so != 1 {
		t.Fatalf("one-slot memory = %d/%d", sn, so)
	}
	// No memory, or an engine without models: no slots for it.
	z := base
	z.FreeBytes = -5
	if sn, so = SplitSlots(z); sn != 0 || so != 0 {
		t.Fatalf("no memory = %d/%d", sn, so)
	}
	o := base
	o.NeedNexus = false
	if sn, _ = SplitSlots(o); sn != 0 {
		t.Fatalf("nexus without models got %d", sn)
	}
	// Hostile caps are clamped (bounded enumeration).
	hc := base
	hc.CapNexus, hc.CapOllama, hc.FreeBytes = 1<<30, -3, 1<<50
	if sn, so = SplitSlots(hc); sn > 40 || so != 0 {
		t.Fatalf("hostile caps = %d/%d", sn, so)
	}
}

func TestSlotGateEnforces(t *testing.T) {
	var g slotGate
	for i := 0; i < 5; i++ {
		if !g.acquire("m") {
			t.Fatal("no split: no per-engine cap")
		}
	}
	g = slotGate{}
	g.set(1, 0, true)
	if !g.acquire("nexus/a") || g.acquire("nexus/b") {
		t.Fatal("nexus slot 1 not enforced")
	}
	if g.acquire("llama3.2:1b") {
		t.Fatal("ollama slot 0 must refuse")
	}
	g.release("nexus/a")
	if !g.acquire("nexus/b") {
		t.Fatal("release did not free the slot")
	}
	g.release("nexus/b")
	g.release("nexus/b") // extra release never goes below 0
	if g.inN.Load() != 0 {
		t.Fatalf("count %d", g.inN.Load())
	}
}

func TestNoteDemandIsStrict(t *testing.T) {
	g := slotGate{vNexus: -1}
	for _, bad := range []any{nil, "0.5", map[string]any{"nexus": "0.5"}, map[string]any{"nexus": 1.5},
		map[string]any{"nexus": -0.1}, map[string]any{"ollama": 0.5}} {
		if g.noteDemand(bad) {
			t.Fatalf("accepted %v", bad)
		}
	}
	if !g.noteDemand(map[string]any{"ollama": 0.3, "nexus": 0.7}) || g.vNexus != 0.7 {
		t.Fatal("good share refused")
	}
	if g.noteDemand(map[string]any{"nexus": 0.72}) {
		t.Fatal("a change under 0.05 must not trigger a re-split")
	}
}

func TestValidateSlotSplit(t *testing.T) {
	if validateSlotSplit(SlotSplitConfig{}) != nil {
		t.Fatal("empty config refused")
	}
	if validateSlotSplit(SlotSplitConfig{MemoryGB: 24, ContextTokens: 32768,
		KVBytesPerToken: map[string]int64{"ollama": 131072, "nexus_native": 16384}}) != nil {
		t.Fatal("good config refused")
	}
	for name, c := range map[string]SlotSplitConfig{
		"negative memory": {MemoryGB: -1},
		"huge context":    {ContextTokens: 1 << 30},
		"unknown key":     {KVBytesPerToken: map[string]int64{"vllm": 4096}},
		"tiny kv":         {KVBytesPerToken: map[string]int64{"ollama": 1}},
		"huge kv":         {KVBytesPerToken: map[string]int64{"ollama": 1 << 40}},
	} {
		if validateSlotSplit(c) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestDualEngineNodeAdvertisesAndEnforcesTheSplit(t *testing.T) {
	gw, ol, n := setup(t)
	ol.setLoaded("llama3.2:1b")
	f := newFakeRuntime(t)
	n.parity = nativeParity(t)
	attachRuntime(t, n.Ol, f, n.parity, nil)
	// 2 GiB for context at 8192 tokens × 128 KiB = 1 GiB per slot: two slots, one per engine.
	n.Cfg.SlotSplit = SlotSplitConfig{MemoryGB: 2}
	n.handshakeNexusNow()
	caps := n.Capabilities()
	lanes := toJSON(caps["engines"])
	if !strings.Contains(lanes, `"kind":"nexus-native","slots":1`) || !strings.Contains(lanes, `"kind":"ollama","slots":1`) {
		t.Fatalf("engines = %s", lanes)
	}
	// Hold the only NEXUS slot, then a second native job is refused as busy.
	if !n.slots.acquire("nexus/qwen-t") {
		t.Fatal("first slot")
	}
	cycle(t, n)
	gw.Send(cmd("ns1", "run_inference", map[string]any{"job_id": "jns1", "model_digest": rtDigestA, "prompt": "x"}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("ns1") != nil })
	if r := gw.Result("ns1"); r["ok"] != false || !strings.Contains(toJSON(r), "resource_exhausted") {
		t.Fatalf("result %v", r)
	}
	n.slots.release("nexus/qwen-t")
	// A single-engine node has no split and no slots on its lanes.
	_, _, n2 := setup(t)
	if strings.Contains(toJSON(n2.Capabilities()["engines"]), "slots") {
		t.Fatal("single-engine node advertised slots")
	}
	if _, _, active := n2.slots.split(); active {
		t.Fatal("single-engine node has a split")
	}
}
