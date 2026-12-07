package gateway

// engine_routing.go — NX-2 (docs/brainstorm/04 section 3): send heavy work to NEXUS lanes and light work to Ollama
// lanes, and let a client pick an engine policy. Opt-in: GATEWAY_ENGINE_ROUTING=auto (default off).
//
// Purpose: a volunteer (or a whole network) that offers both plain Ollama ("bruteforce") and NEXUS (proxy, native
// ternary / Mamba hybrids, slice swarms) should spend NEXUS capacity where it pays off (long prompts, many tools,
// agent runs, steering, contexts past a model's window) and keep short chats on the cheap Ollama lane.
//
// How: after plan() has applied trust, approval, requirement, licence and federation filters, this file only
// REORDERS the eligible nodes inside each VRAM tier (heavy -> NEXUS first, light -> Ollama first) or, for an explicit
// policy, NARROWS them to the lanes asked for. It never adds a node, never crosses a tier boundary when reordering,
// and never lowers trust (NIST AC-4, CWE-636; same rule as preferNexusInCluster in agent_runs_exec.go).
//
// Inputs: the canonical request (prompt size, tools, options) and two request headers, both untrusted:
//   X-P2P-Engine-Policy: auto | ollama | nexus | nexus-proxy | nexus-native | nexus-slice | mixed
//   X-P2P-Route:         see route_ladder.go
// Outputs: the reordered or narrowed node list, and the class ("heavy", "light", "neutral") for logs and tests.
// Security controls: allow-listed header words (anything else is refused with 400 by the caller); header text is
// never logged or echoed (CWE-117); the heaviness score uses counts only, never prompt text (CWE-532).
// Dependencies: standard library only.

import (
	"math"
	"net/http"
	"sort"
	"strings"
)

// Engine policies a request may ask for.
const (
	policyAuto        = "auto"
	policyOllama      = "ollama"
	policyNexus       = "nexus"
	policyNexusProxy  = "nexus-proxy"
	policyNexusNative = "nexus-native"
	policyNexusSlice  = "nexus-slice"
	policyMixed       = "mixed"

	// Classifier thresholds (brainstorm/04 NX-2). Between them is a hysteresis band: the order is left alone, so
	// a run does not bounce between engines from step to step. Starting points; EV-1 tunes them on traces.
	heavyAt  = 0.45
	classEps = 1e-9
	lightAt  = 0.30

	classHeavy   = "heavy"
	classLight   = "light"
	classNeutral = "neutral"
)

// requestFeatures are the counts the classifier looks at. They come from the request, never its text.
type requestFeatures struct {
	PromptTokens  int  // estimated prompt tokens
	Tools         int  // tool definitions sent with the request
	AgentRun      bool // a multi-step agent run or mission step
	NeedsSteering bool // mid-prompt injection / MPX asked for (only NEXUS does it natively)
	LongContext   bool // the requested context is past what plain dense models serve well
	ContextTokens int  // requested context window (0 = default)
}

// longContextTokens: a requested window at or above this counts as "past the model's native window" until nodes
// report per-model windows (open item E8 in docs/features/nexus-network-runtime-plan.md).
const longContextTokens = 32768

// heaviness is the NX-2 score in [0, 1]:
//
//	h = 0.35 * min(1, log2(1 + prompt/2048) / 4)  long prompts and documents (saturates at 30k tokens)
//	  + 0.25 * min(1, tools/8)                     tool-bearing runs (ToolCards saves 47-52 % measured, ADR-038 E2)
//	  + 0.20 * [agent run]                         many steps: prefix reuse and native MPI pay off
//	  + 0.10 * [needs steering]                    only NEXUS injects natively
//	  + 0.10 * [long context]                      sweep / hybrid context needed
//
// The log term is normalised (divided by 4 and capped) so the sum stays in [0, 1]; the brainstorm formula left it
// unbounded. Pure function: same features, same score.
func heaviness(f requestFeatures) float64 {
	p := math.Max(0, float64(f.PromptTokens))
	h := 0.35 * math.Min(1, math.Log2(1+p/2048)/4)
	h += 0.25 * math.Min(1, math.Max(0, float64(f.Tools))/8)
	if f.AgentRun {
		h += 0.20
	}
	if f.NeedsSteering {
		h += 0.10
	}
	// A prompt that is itself past longContextTokens needs a window that large, whatever num_ctx was asked for.
	// Before P11-1 only the requested window counted, so a 100k-token document with the default num_ctx scored at
	// most 0.35 and could never be classed heavy (arena-nexus-engine P2P-AI chapter 09, finding F1).
	if f.LongContext || f.ContextTokens >= longContextTokens || f.PromptTokens >= longContextTokens {
		h += 0.10
	}
	return math.Min(1, h)
}

// classify maps a heaviness score to a class.
func classify(h float64) string {
	switch {
	// classEps absorbs float rounding: 0.35 + 0.10 is 0.44999999999999996 in binary64, which put a saturated prompt
	// term plus the long-context term just under heavyAt (P11-1). The epsilon is far below any real score step.
	case h >= heavyAt-classEps:
		return classHeavy
	case h <= lightAt+classEps:
		return classLight
	}
	return classNeutral
}

// featuresOf extracts the classifier features from a canonical chat request.
func featuresOf(c *Canon) requestFeatures {
	f := requestFeatures{PromptTokens: EstimateTokens(msgText(c.Messages)), Tools: len(c.Tools), ContextTokens: contextTokens(c.Options)}
	return f
}

// parseEnginePolicy validates the X-P2P-Engine-Policy header. "" means none given.
func parseEnginePolicy(v string) (string, bool) {
	switch v = strings.TrimSpace(v); v {
	case "", policyAuto, policyOllama, policyNexus, policyNexusProxy, policyNexusNative, policyNexusSlice, policyMixed:
		return v, true
	}
	return "", false
}

// laneMatches reports whether n can serve under an explicit policy.
func laneMatches(n *Node, policy string) bool {
	switch policy {
	case policyOllama:
		// Plain Ollama: a node with an Ollama lane that is not forced through the proxy. A proxy node still has the
		// Ollama weights but answers through NEXUS, so it is not "plain".
		return n.hasLaneLegacy(laneOllama) && !n.hasLaneLegacy(laneNexusProxy) || n.EnginePool() == poolMixed
	case policyNexus:
		return n.hasNexusLaneLegacy()
	case policyNexusProxy:
		return n.hasLaneLegacy(laneNexusProxy)
	case policyNexusNative:
		return n.hasLaneLegacy(laneNexusNative)
	case policyNexusSlice:
		return n.hasLaneLegacy(laneNexusSwarm)
	}
	return true
}

func (n *Node) hasLaneLegacy(kind string) bool {
	for _, l := range n.lanesOrLegacy() {
		if l.Kind == kind {
			return true
		}
	}
	return false
}

func (n *Node) hasNexusLaneLegacy() bool {
	return n.hasLaneLegacy(laneNexusProxy) || n.hasLaneLegacy(laneNexusNative) || n.hasLaneLegacy(laneNexusSwarm)
}

// nexusRank orders nodes for heavy work inside one tier: native/swarm NEXUS first (largest models per GB), then the
// proxy (same weights, ToolCards/Airlock savings), then plain Ollama. Lower is preferred.
func nexusRank(n *Node) int {
	switch {
	case n.hasLaneLegacy(laneNexusNative) || n.hasLaneLegacy(laneNexusSwarm):
		return 0
	case n.hasLaneLegacy(laneNexusProxy):
		return 1
	}
	return 2
}

// ollamaRank orders nodes for light work inside one tier: plain Ollama first, then mixed hosts (their Ollama lane
// is free while NEXUS does heavy work), then NEXUS-only nodes. Lower is preferred.
func ollamaRank(n *Node) int {
	switch n.EnginePool() {
	case poolOllama:
		return 0
	case poolMixed:
		return 1
	}
	return 2
}

// reorderInTiers stably sorts each contiguous run of same-tier nodes by rank. Tier order and the scheduler's
// order between equal ranks are kept.
func reorderInTiers(finals []*Node, rank func(*Node) int) []*Node {
	out := append([]*Node(nil), finals...)
	for i := 0; i < len(out); {
		j := i + 1
		for j < len(out) && out[j].Cluster == out[i].Cluster {
			j++
		}
		if j-i > 1 {
			tier := out[i:j]
			sort.SliceStable(tier, func(a, b int) bool { return rank(tier[a]) < rank(tier[b]) })
		}
		i = j
	}
	return out
}

// interleaveInTiers alternates NEXUS and Ollama nodes inside each tier ("mixed" policy): the failover list then
// tries the other engine next, which spreads one client's load across both kinds.
func interleaveInTiers(finals []*Node) []*Node {
	out := make([]*Node, 0, len(finals))
	for i := 0; i < len(finals); {
		j := i + 1
		for j < len(finals) && finals[j].Cluster == finals[i].Cluster {
			j++
		}
		var nx, ol []*Node
		for _, n := range finals[i:j] {
			if n.hasNexusLaneLegacy() {
				nx = append(nx, n)
			} else {
				ol = append(ol, n)
			}
		}
		for len(nx) > 0 || len(ol) > 0 {
			if len(nx) > 0 {
				out, nx = append(out, nx[0]), nx[1:]
			}
			if len(ol) > 0 {
				out, ol = append(out, ol[0]), ol[1:]
			}
		}
		i = j
	}
	return out
}

// applyEnginePolicy is the pure core: policy "" or "auto" reorders by class; any other policy narrows.
func applyEnginePolicy(finals []*Node, policy string, f requestFeatures) ([]*Node, string) {
	class := classify(heaviness(f))
	switch policy {
	case "", policyAuto:
		switch class {
		case classHeavy:
			return reorderInTiers(finals, nexusRank), class
		case classLight:
			return reorderInTiers(finals, ollamaRank), class
		}
		return finals, class
	case policyMixed:
		return interleaveInTiers(finals), class
	}
	kept := make([]*Node, 0, len(finals))
	for _, n := range finals {
		if laneMatches(n, policy) {
			kept = append(kept, n)
		}
	}
	if policy == policyNexus {
		kept = reorderInTiers(kept, nexusRank)
	}
	return kept, class
}

// engineRoute applies X-P2P-Engine-Policy and X-P2P-Route to finals when GATEWAY_ENGINE_ROUTING=auto. With the
// setting off it returns finals unchanged and ignores both headers (exactly today's behaviour). A header with a word
// outside the allow-list gives a 400 error.
func (g *Gateway) engineRoute(r *http.Request, c *Canon, finals []*Node) ([]*Node, *apiErr) {
	if g.Cfg.Fabric.engineShadowOn() {
		g.engineShadow(c, finals) // NR-14: record what auto would do, route as today (engine_shadow.go)
		return finals, nil
	}
	if !g.Cfg.Fabric.engineRoutingOn() {
		return finals, nil
	}
	policy, ok := parseEnginePolicy(r.Header.Get("X-P2P-Engine-Policy"))
	if !ok {
		return nil, newErr(400, "X-P2P-Engine-Policy must be auto, ollama, nexus, nexus-proxy, nexus-native, nexus-slice or mixed", "invalid_request")
	}
	route, rerr := parseRoute(r.Header.Get("X-P2P-Route"), g.Reg.tierNames())
	if rerr != "" {
		return nil, newErr(400, rerr, "invalid_request")
	}
	out, _ := applyEnginePolicy(finals, policy, featuresOf(c))
	return applyRoute(out, route, g.Reg.TierIndex()), nil
}
