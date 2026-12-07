// run_affinity.go — keep an agent run's steps on the node that already holds its prompt prefix (P11-2), and
// report per step whether the run moved and how long the node spent reading the prompt (P11-3 measurement).
//
// Purpose: an agent step re-sends the whole conversation. A node that served the run's previous step keeps that
// conversation in its KV cache, so its next step reads only the new tail; any other node re-reads everything
// (P2P-AI capacity model section 18: the prefix cache is the 5-22x lever on agent steps). NR-6 keeps a run in its
// home shard, but inside the shard the scheduler's queue term could move steps between nodes. A 12k-token run on an
// RTX 3060 loses about 18 s per move (arena-nexus-engine P2P-AI chapter 09, finding F3).
//
// What it does: after every served model call of an agent run, the gateway remembers the run's node id. On the
// run's next call, applyRunRoute puts that node first inside its own tier, but only while the node can take work
// now (routable, under GATEWAY_NODE_MAX_INFLIGHT and inside the free slots it reported, ADR-039 M2). A busy or gone
// node gives no preference, so a run never waits on its old node. It is ordering only: no node is added or dropped.
// The step's "inference.completed" event gains `node_changed` (bool) and `prefill_s` (the node-reported Ollama
// prompt_eval_duration). Node identity never leaves the gateway.
//
// Inputs / trust boundaries: the run id comes from the gateway's own context (runIDKey); the node id from the
// gateway's registry; prompt_eval_duration from the node (untrusted, clamped). Output: a reordered node list and two
// event fields.
// Security controls:
//   - Ordering only, after every trust, licence and engine filter, so it can never widen where a run's data goes
//     (NIST AC-4, AC-6).
//   - Bounded state: at most maxRunRoutes entries, pruned by runRouteTTL, dropped when the run ends (CWE-770).
//   - The event says only whether the node changed, never which node (CWE-200), the same rule as job.Tier.
//   - The node-reported duration is range-checked: NaN, negative and values over one hour are ignored (CWE-20).
//
// Switch: GATEWAY_RUN_AFFINITY (default true; false turns the preference off; the event fields stay).
// Dependencies: standard library only.
package gateway

import (
	"context"
	"math"
	"sync"
	"time"
)

// runNode is what the gateway remembers about one run's serving node.
type runNode struct {
	node    string    // registry id of the node that served the run's latest step
	seen    time.Time // when it was recorded, for pruning
	changed bool      // the latest step ran on a different node than the step before it
	prefill float64   // node-reported prompt evaluation seconds of the latest step (-1 = not reported)
}

var (
	runNodesMu sync.Mutex
	runNodes   = map[string]runNode{}
)

// maxPrefillReportS caps the node-reported prompt evaluation time we accept (one hour); larger is treated as absent.
const maxPrefillReportS = 3600.0

// noteRunNode records that node n served a model call of the run in ctx (no-op outside agent runs). res is the
// node's answer; its prompt_eval_duration (nanoseconds, untrusted) becomes the step's prefill seconds.
func noteRunNode(ctx context.Context, n *Node, res Map) {
	id, _ := ctx.Value(runIDKey{}).(string)
	if id == "" || n == nil {
		return
	}
	prefill := -1.0
	if d, ok := res["prompt_eval_duration"].(float64); ok {
		// SECURITY: node-reported; only a finite, non-negative value under the cap is kept (CWE-20).
		if s := d / 1e9; !math.IsNaN(s) && s >= 0 && s <= maxPrefillReportS {
			prefill = s
		}
	}
	now := time.Now()
	runNodesMu.Lock()
	defer runNodesMu.Unlock()
	prev, had := runNodes[id]
	if !had {
		for k, v := range runNodes { // SECURITY: bounded map, stale entries pruned first (CWE-770)
			if now.Sub(v.seen) > runRouteTTL {
				delete(runNodes, k)
			}
		}
		if len(runNodes) >= maxRunRoutes {
			return // full: the run simply gets no preference (fail-safe, ordering only)
		}
	}
	runNodes[id] = runNode{node: n.ID, seen: now, changed: had && prev.node != n.ID, prefill: prefill}
}

// runStepInfo returns whether the run's latest step moved to another node and its prefill seconds (-1 = unknown).
func runStepInfo(id string) (changed bool, prefill float64) {
	runNodesMu.Lock()
	defer runNodesMu.Unlock()
	rn, ok := runNodes[id]
	if !ok {
		return false, -1
	}
	return rn.changed, rn.prefill
}

// forgetRunNode drops a finished run's entry.
func forgetRunNode(id string) {
	runNodesMu.Lock()
	delete(runNodes, id)
	runNodesMu.Unlock()
}

// stickToRunNode puts the run's previous node first inside its tier when that node can start the step now.
// Returns finals unchanged when the feature is off, the run has no previous node, or the node is busy or absent.
func (g *Gateway) stickToRunNode(id string, finals []*Node) []*Node {
	if !g.Cfg.RunAffinity || len(finals) < 2 {
		return finals
	}
	runNodesMu.Lock()
	rn, ok := runNodes[id]
	runNodesMu.Unlock()
	if !ok {
		return finals
	}
	var home *Node
	for _, n := range finals {
		if n.ID == rn.node {
			home = n
			break
		}
	}
	if home == nil {
		return finals
	}
	g.Reg.mu.Lock()
	// The node must be able to start now: in service, under the in-flight cap and inside its reported free slots.
	// A busy node gives no preference, so the step goes to the best free node instead of waiting (fail-safe).
	free := g.Reg.routableLocked(home) && upstreamReasonLocked(home) == ""
	g.Reg.mu.Unlock()
	if !free {
		return finals
	}
	return reorderInTiers(finals, func(n *Node) int {
		if n == home {
			return 0
		}
		return 1
	})
}
