package gateway

// phase_routing.go — P11-5 and P11-7 (arena-nexus-engine P2P-AI/09-agent-locality-exact-decoding-escalation-and-
// credit.md sections 4 and 7): with GATEWAY_PHASE_ROUTING=on, each tier of the planned node list is reordered by two
// owner-declared node hints (Go node phase_hints.go):
//
//   - power_mode "eco" (P11-7): the owner capped the GPU's power. Decode barely slows (memory-bound), prefill slows
//     more. Short prompts (decode-heavy, under phaseShortPrompt tokens) prefer eco nodes; long prompts (prefill-heavy,
//     phaseLongPrompt tokens or more) put eco nodes last; anything in between is left alone.
//   - draftless_spec (P11-5): exact, model-free speed-ups. An agent step right after a read_file (the next answer
//     usually copies from that file: high draft acceptance) prefers nodes with ngram / prompt_lookup / mtp; a request
//     that offers tools prefers grammar_jump (about 63 % of a tool call's characters are fixed by its schema).
//
// Order of steps: draft match first, then the eco rule, stable inside each tier. It runs after fit routing (NR-15)
// for plain requests, and before run-node affinity (P11-2) for agent runs, so a warm prompt cache still wins.
//
// Security controls:
//   - Ordering only, inside each tier, after every trust, licence and origin filter: a hint never adds or drops a node
//     and never moves one across tiers, so a false hint grants nothing (NIST AC-4, AC-6). Fit routing's own timing
//     still measures each node (CWE-345 for the claims themselves).
//   - Hints are allow-listed and bounded when parsed (CWE-20, CWE-400); the per-run "last tool" note is a fixed tool
//     name from the gateway's own tool table, in a bounded map dropped at run end (CWE-770). No hint is logged.
// Dependencies: standard library only.

import (
	"context"
	"sync"
	"time"
)

const (
	phaseShortPrompt = 2048 // tokens: below this a request is decode-heavy
	phaseLongPrompt  = 8192 // tokens: from this a request is prefill-heavy
)

// phaseRoutingOn reports GATEWAY_PHASE_ROUTING=on.
func (f FabricConfig) phaseRoutingOn() bool { return f.PhaseRouting == "on" }

// phaseHintsOf reads caps power_mode and draftless_spec (allow-listed; anything else ignored, never echoed).
func phaseHintsOf(caps Map) (eco bool, draft []string) {
	eco = caps["power_mode"] == "eco"
	if list, ok := caps["draftless_spec"].([]any); ok && len(list) <= 8 {
		seen := map[string]bool{}
		for _, x := range list {
			if s, ok := x.(string); ok && !seen[s] {
				switch s {
				case "ngram", "prompt_lookup", "mtp", "grammar_jump":
					seen[s] = true
					draft = append(draft, s)
				}
			}
		}
	}
	return eco, draft
}

// phaseNeed is what one request wants from a node.
type phaseNeed struct {
	prompt    int  // estimated prompt tokens
	copyHeavy bool // agent step right after a read_file
	tools     bool // the request offers tools
}

// hasDraft reports whether n advertises any of the given modes. Caller holds no lock (Draftless is set once when
// the entry is built and never changed).
func hasDraft(n *Node, modes ...string) bool {
	for _, d := range n.Draftless {
		for _, m := range modes {
			if d == m {
				return true
			}
		}
	}
	return false
}

// phaseOrder reorders finals inside each tier for need (stable; never drops or adds a node).
func phaseOrder(finals []*Node, need phaseNeed) []*Node {
	if len(finals) < 2 {
		return finals
	}
	return reorderInTiers(finals, func(n *Node) int {
		draft := 1
		if (need.copyHeavy && hasDraft(n, "ngram", "prompt_lookup", "mtp")) || (need.tools && hasDraft(n, "grammar_jump")) {
			draft = 0
		}
		eco := 1
		switch {
		case n.PowerEco && need.prompt < phaseShortPrompt:
			eco = 0
		case n.PowerEco && need.prompt >= phaseLongPrompt:
			eco = 2
		}
		return draft*3 + eco
	})
}

// phaseRoute applies phase routing to a plain request when GATEWAY_PHASE_ROUTING=on.
func (g *Gateway) phaseRoute(c *Canon, finals []*Node) []*Node {
	if !g.Cfg.Fabric.phaseRoutingOn() || len(finals) < 2 {
		return finals
	}
	return phaseOrder(finals, phaseNeed{prompt: EstimateTokens(msgText(c.Messages)), tools: len(c.Tools) > 0})
}

// Per-run last tool, for the copy-heavy rule.
var (
	runLastToolMu sync.Mutex
	runLastTool   = map[string]runToolNote{}
)

type runToolNote struct {
	tool string
	at   time.Time
}

// noteRunLastTool records the name of the run's latest tool call (a name from the gateway's tool table).
func noteRunLastTool(id, tool string) {
	if id == "" {
		return
	}
	now := time.Now()
	runLastToolMu.Lock()
	defer runLastToolMu.Unlock()
	if _, ok := runLastTool[id]; !ok {
		for k, v := range runLastTool { // SECURITY: bounded, pruned map (CWE-770)
			if now.Sub(v.at) > runRouteTTL {
				delete(runLastTool, k)
			}
		}
		if len(runLastTool) >= maxRunRoutes {
			return
		}
	}
	runLastTool[id] = runToolNote{tool: tool, at: now}
}

// forgetRunLastTool drops the run's note (called when the run ends).
func forgetRunLastTool(id string) {
	runLastToolMu.Lock()
	delete(runLastTool, id)
	runLastToolMu.Unlock()
}

// phaseRouteRun applies phase routing to a model call of the agent run in ctx.
func (g *Gateway) phaseRouteRun(ctx context.Context, finals []*Node, promptTokens, tools int) []*Node {
	if !g.Cfg.Fabric.phaseRoutingOn() || len(finals) < 2 {
		return finals
	}
	id, _ := ctx.Value(runIDKey{}).(string)
	runLastToolMu.Lock()
	last := runLastTool[id].tool
	runLastToolMu.Unlock()
	return phaseOrder(finals, phaseNeed{prompt: promptTokens, copyHeavy: last == "read_file", tools: tools > 0})
}
