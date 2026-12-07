package node

// slot_split.go — NR-7 (P2P-AI docs/brainstorm/04 section 4, NX-3): one memory budget, two engines.
//
// Purpose: a volunteer that runs Ollama and the native NEXUS runtime (native_lane.go) on one machine must not promise
// two full budgets. While both engines serve models, the node splits its parallel slots between them: it picks
// s_ollama and s_nexus to maximise the expected served value
//
//	v_nexus · s_nexus · T(s_nexus) + v_ollama · s_ollama · T(s_ollama)
//	s.t. kv_nexus · ctx · s_nexus + kv_ollama · ctx · s_ollama ≤ free memory,
//	     s_nexus + s_ollama ≤ max_concurrent_jobs, s ≤ the ADR-039 class caps,
//
// by enumerating every pair (at most 41 × 41). T(s) = 1 / (1 + β·(s−1)) is the per-slot throughput left when s
// requests share the engine (β = slotContention, a starting point to tune on the PC, like the gateway's heaviness
// weights). v is the network's demand share per engine from the gateway's heartbeat answer (`engine_demand`), 0.5 /
// 0.5 until one arrives; each engine that serves a model keeps at least one slot when memory allows, so a quiet
// engine is never starved out of the demand count. The node advertises the result as `slots` on its `ollama` and
// `nexus-native` lanes (the gateway caps its per-engine in-flight requests by them, engine_ledger.go there) and
// enforces it itself before a job is accepted.
//
// Inputs: config slot_split (memory_gb, kv_bytes_per_token, context_tokens), max_concurrent_jobs, the node's model
// class (model_class.go), live free memory (RAM + cuda/rocm VRAM, mem.go), the gateway's engine_demand (untrusted,
// bounded). Outputs: the two slot counts and their use in capabilities and run_inference admission.
// Security controls: the split can only lower what the node accepts (max_concurrent_jobs stays the hard cap,
// NIST AC-6, CWE-770); gateway shares are clamped to [0, 1] and anything else is ignored (CWE-20); enumeration is
// bounded (CWE-400); counts never go below 0 (CWE-191). Dependencies: standard library only.

import (
	"math"
	"sync"
	"sync/atomic"
)

// slotContention is β in T(s) = 1 / (1 + β·(s−1)).
const slotContention = 0.15

// minDemandShare is the floor of an engine's demand weight, so an engine with no recent traffic keeps a slot.
const minDemandShare = 0.05

// ADR-039 class caps per engine (gateway orchestrator.go GATEWAY_ORCH_SLOTS_*): the optimiser chooses below them.
var classSlotCaps = map[string][2]int{ // class -> {nexus, ollama}
	"big": {10, 5}, "medium": {20, 10}, "small": {40, 20},
}

// SlotSplitConfig is config slot_split.
type SlotSplitConfig struct {
	// MemoryGB is the memory both engines share for context (KV cache); 0 = measure free RAM + cuda/rocm VRAM.
	MemoryGB float64 `json:"memory_gb"`
	// KVBytesPerToken is the KV cache per context token per slot, per engine: {"ollama": n, "nexus_native": n}.
	// Defaults 131072 (128 KiB, an 8B transformer at f16); hybrid (Mamba) NEXUS models need far less (16 KiB).
	KVBytesPerToken map[string]int64 `json:"kv_bytes_per_token"`
	// ContextTokens is the context each slot is sized for; 0 = max_context_tokens.
	ContextTokens int `json:"context_tokens"`
}

// SlotInput is one optimiser run.
type SlotInput struct {
	FreeBytes             int64   // memory left for context
	KVNexus, KVOllama     int64   // bytes per slot (kv per token × context)
	VNexus, VOllama       float64 // demand weights
	CapNexus, CapOllama   int     // class caps
	MaxJobs               int     // max_concurrent_jobs
	NeedNexus, NeedOllama bool    // the engine serves at least one model (keeps a slot when memory allows)
}

// SplitSlots solves the NX-3 slot split by enumeration. It returns (s_nexus, s_ollama).
func SplitSlots(in SlotInput) (int, int) {
	capN, capO := clampInt(in.CapNexus, 0, 40), clampInt(in.CapOllama, 0, 40)
	if !in.NeedNexus {
		capN = 0
	}
	if !in.NeedOllama {
		capO = 0
	}
	vn, vo := math.Max(in.VNexus, minDemandShare), math.Max(in.VOllama, minDemandShare)
	value := func(v float64, s int) float64 {
		if s == 0 {
			return 0
		}
		return v * float64(s) / (1 + slotContention*float64(s-1))
	}
	fits := func(sn, so int) bool {
		if sn+so > in.MaxJobs {
			return false
		}
		// SECURITY: overflow-safe memory check (CWE-190): bytes per slot are bounded by the config validation.
		return float64(in.KVNexus)*float64(sn)+float64(in.KVOllama)*float64(so) <= float64(max(in.FreeBytes, 0))
	}
	bestN, bestO, best := 0, 0, -1.0
	// Pass 1 keeps one slot for each engine that serves a model; pass 2 drops that rule when memory is too small.
	for pass := 0; pass < 2 && best < 0; pass++ {
		minN, minO := 0, 0
		if pass == 0 {
			if in.NeedNexus && capN > 0 {
				minN = 1
			}
			if in.NeedOllama && capO > 0 {
				minO = 1
			}
		}
		for sn := minN; sn <= capN; sn++ {
			for so := minO; so <= capO; so++ {
				if !fits(sn, so) {
					continue
				}
				// Ties go to fewer slots in total (less memory promised), then to fewer NEXUS slots.
				if v := value(vn, sn) + value(vo, so); v > best+1e-12 {
					bestN, bestO, best = sn, so, v
				}
			}
		}
	}
	return bestN, bestO
}

func clampInt(v, lo, hi int) int { return min(max(v, lo), hi) }

// slotGate is the node's own enforcement of the split: in-flight run_inference jobs per engine.
type slotGate struct {
	mu            sync.Mutex
	nexus, ollama int  // current split (valid while active)
	active        bool // a split is in force: each engine takes at most its count, which may be 0
	inN, inO      atomic.Int32
	vNexus        float64 // last gateway demand share for nexus, -1 = none yet
}

// split returns the current split and whether one is in force.
func (g *slotGate) split() (int, int, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.nexus, g.ollama, g.active
}

// set stores a split (active) or clears it.
func (g *slotGate) set(sn, so int, active bool) {
	g.mu.Lock()
	g.nexus, g.ollama, g.active = sn, so, active
	g.mu.Unlock()
}

// acquire counts one job on the engine of model and reports whether it fits the split.
func (g *slotGate) acquire(model string) bool {
	sn, so, active := g.split()
	c, cap := &g.inO, so
	if IsNativeModel(model) {
		c, cap = &g.inN, sn
	}
	for {
		cur := c.Load()
		if active && int(cur) >= cap {
			return false
		}
		if c.CompareAndSwap(cur, cur+1) {
			return true
		}
	}
}

// release ends the count of one job on the engine of model.
func (g *slotGate) release(model string) {
	c := &g.inO
	if IsNativeModel(model) {
		c = &g.inN
	}
	for {
		cur := c.Load()
		if cur <= 0 || c.CompareAndSwap(cur, cur-1) {
			return
		}
	}
}

// noteDemand reads the heartbeat answer's engine_demand {"ollama": x, "nexus": y}. Values outside [0, 1] or of the
// wrong type are ignored (SECURITY: CWE-20). It reports whether the nexus share changed by 0.05 or more.
func (g *slotGate) noteDemand(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	x, ok := m["nexus"].(float64)
	if !ok || x < 0 || x > 1 || math.IsNaN(x) {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.vNexus >= 0 && math.Abs(g.vNexus-x) < 0.05 {
		return false
	}
	g.vNexus = x
	return true
}

// recomputeSlots runs the optimiser for the node's current state and stores the split. Without a native lane in use
// (or with no native model, or no Ollama model) there is no split: (0, 0), and nothing changes for single-engine
// nodes.
func (n *Node) recomputeSlots() (int, int) {
	g := &n.slots
	native := n.Ol.NativeModels()
	ollama := n.loaded()
	if n.Ol.NativeInfo() == nil || len(native) == 0 || len(ollama) == 0 {
		g.set(0, 0, false)
		return 0, 0
	}
	cfg := n.Cfg.SlotSplit
	ctx := cfg.ContextTokens
	if ctx <= 0 {
		ctx = n.Cfg.MaxContextTokens
	}
	kv := func(k string) int64 {
		if v := cfg.KVBytesPerToken[k]; v > 0 {
			return v
		}
		return 131072
	}
	kvN, kvO := kv("nexus_native")*int64(ctx), kv("ollama")*int64(ctx)
	free := int64(cfg.MemoryGB * gb)
	if free <= 0 {
		_, avail := ramStatus(int64(n.HW.RAMGB * gb))
		_, _, _, live := n.liveGPUs()
		if free = memFreeBytes(avail, int64(n.HW.RAMGB*gb), live); free < 0 {
			g.set(0, 0, false) // memory unknown: no split rather than a wrong one
			return 0, 0
		}
		// The live reading already lacks the context memory of running jobs; give it back so the split does not
		// shrink just because the node is busy.
		free += int64(g.inN.Load())*kvN + int64(g.inO.Load())*kvO
	}
	class := "medium"
	modelSizes.mu.Lock()
	if modelSizes.class != "" {
		class = modelSizes.class
	}
	modelSizes.mu.Unlock()
	caps := classSlotCaps[class]
	g.mu.Lock()
	vn := g.vNexus
	g.mu.Unlock()
	if vn < 0 {
		vn = 0.5
	}
	sn, so := SplitSlots(SlotInput{FreeBytes: free, KVNexus: kvN, KVOllama: kvO,
		VNexus: vn, VOllama: 1 - vn, CapNexus: caps[0], CapOllama: caps[1], MaxJobs: n.Cfg.MaxConcurrentJobs,
		NeedNexus: true, NeedOllama: true})
	g.set(sn, so, true)
	return sn, so
}

// validateSlotSplit checks config slot_split (called from ParseConfig).
//
// Security: bounded numbers and a fixed key set, so a typo cannot make the optimiser promise unbounded memory
// (CWE-20, CWE-1287); the split itself can only lower what the node accepts.
func validateSlotSplit(c SlotSplitConfig) error {
	if c.MemoryGB < 0 || c.MemoryGB > 65536 || math.IsNaN(c.MemoryGB) {
		return cfgErr("slot_split.memory_gb must be 0 to 65536")
	}
	if c.ContextTokens < 0 || c.ContextTokens > 1048576 {
		return cfgErr("slot_split.context_tokens must be 0 to 1048576")
	}
	for k, v := range c.KVBytesPerToken {
		if k != "ollama" && k != "nexus_native" {
			return cfgErr("slot_split.kv_bytes_per_token keys are ollama and nexus_native")
		}
		if v < 1024 || v > 16<<20 {
			return cfgErr("slot_split.kv_bytes_per_token values must be 1024 to 16777216")
		}
	}
	return nil
}

// withSlots sets `slots` on the ollama and nexus-native lanes of an engines list (in place) when a split is in force.
func withSlots(lanes []map[string]any, sn, so int) {
	for _, l := range lanes {
		switch l["kind"] {
		case ModelEngineOllama:
			if so > 0 {
				l["slots"] = so
			}
		case laneNexusNative:
			if sn > 0 {
				l["slots"] = sn
			}
		}
	}
}
