package gateway

// engine_lanes.go — NX-1 (docs/brainstorm/04 section 2, ADR-041 proposed): which engine lanes a node offers.
//
// Purpose: a volunteer can run plain Ollama ("bruteforce" dense models), the NEXUS Engine proxy in front of that
// same Ollama, the native NEXUS runtime (ternary / Mamba hybrid models), and NEXUS slice swarms. The gateway keeps
// these apart so it can (a) advertise NEXUS capacity distinctly from Ollama capacity, (b) send heavy work to NEXUS
// lanes and light work to Ollama lanes (engine_routing.go), and (c) build automatic clusters per engine pool
// (autocluster.go).
//
// Inputs: the node's capabilities message (untrusted, from an authenticated, approved node session): the new
// optional `engines` list and the older `model_engine` string (ADR-038 E1).
// Outputs: Node.Lanes (bounded, allow-listed) and the derived engine pool ("ollama", "nexus", "mixed", "tools").
// Trust boundary: everything here is a node CLAIM. It is used only to order or narrow nodes that already passed
// trust, approval, licence and capacity filters; it never widens what a node may do (NIST AC-4, AC-6). The claim
// that a model is equivalent to its Ollama original still comes only from the gateway's own parity list
// (nexus_parity.go), never from a lane.
// Security controls: strict types; fixed allow-list of lane kinds; feature words matched by an anchored regexp
// with a length cap; at most maxEngineLanes lanes and maxLaneFeatures features each; duplicates dropped (CWE-20,
// CWE-400, CWE-117 for the admin view and logs).
// Dependencies: standard library only.

import (
	"regexp"
	"sort"
)

// Engine lane kinds. "nexus-native" and "nexus-swarm" are accepted in adverts so a node can announce them, but
// the Go node still refuses the native backend until ADR-038 E4 lands; the gateway therefore treats them as
// routing hints only.
const (
	laneOllama      = "ollama"
	laneNexusProxy  = "nexus-proxy"
	laneNexusNative = "nexus-native"
	laneNexusSwarm  = "nexus-swarm"

	// Engine pools (autocluster.go shard keys, engine_routing.go classes).
	poolOllama = "ollama"
	poolNexus  = "nexus"
	poolMixed  = "mixed"
	poolTools  = "tools"

	maxEngineLanes  = 4
	maxLaneFeatures = 16
	maxLaneSlots    = 256
)

// laneFeatureRe is the allow-list for a lane feature word (e.g. "toolcards", "inject-native", "infinite-context").
var laneFeatureRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// EngineLane is one execution engine a node offers. All fields are bounded node claims.
type EngineLane struct {
	// Kind is one of the lane constants above.
	Kind string `json:"kind"`
	// FrontOf is set for nexus-proxy: the lane whose resident weights it reuses ("ollama"), so the proxy adds no
	// model memory (brainstorm/04 NX-3). Empty otherwise.
	FrontOf string `json:"front_of,omitempty"`
	// Slots is the node's own parallel-slot claim for the lane (0 = not reported). Advisory only: the scheduler's
	// per-node inflight cap and the node's job limits still apply.
	Slots int `json:"slots,omitempty"`
	// Features are allow-listed feature words, sorted, without duplicates.
	Features []string `json:"features,omitempty"`
}

// engineLanesOf reads the node's lanes. When the node sends no valid `engines` list, the lanes are derived from
// modelEngine (the ADR-038 E1 field), so every node that predates this file keeps working:
// "nexus-proxy" -> [nexus-proxy fronting ollama, ollama]; anything else -> [ollama].
//
// Security: unknown kinds, wrong types, duplicates and over-long lists are dropped silently (fail closed to the
// legacy derivation), never echoed (CWE-20, CWE-117).
func engineLanesOf(caps Map, modelEngine string) []EngineLane {
	if list, ok := caps["engines"].([]any); ok && len(list) > 0 {
		if lanes := parseEngineLanes(list); len(lanes) > 0 {
			return lanes
		}
	}
	if modelEngine == laneNexusProxy {
		return []EngineLane{{Kind: laneOllama}, {Kind: laneNexusProxy, FrontOf: laneOllama}}
	}
	return []EngineLane{{Kind: laneOllama}}
}

// parseEngineLanes validates the raw `engines` list. It returns nil when nothing valid is left.
func parseEngineLanes(list []any) []EngineLane {
	if len(list) > maxEngineLanes*2 { // SECURITY: refuse a flood outright instead of scanning it (CWE-400)
		return nil
	}
	seen := map[string]bool{}
	out := []EngineLane{}
	for _, x := range list {
		m, ok := x.(Map)
		if !ok {
			continue
		}
		kind, _ := m["kind"].(string)
		switch kind {
		case laneOllama, laneNexusProxy, laneNexusNative, laneNexusSwarm:
		default:
			continue // SECURITY: allow-listed kinds only (CWE-20)
		}
		if seen[kind] || len(out) >= maxEngineLanes {
			continue
		}
		seen[kind] = true
		l := EngineLane{Kind: kind}
		if kind == laneNexusProxy {
			// The proxy can only front Ollama today (ADR-038 E1); any other value is ignored.
			l.FrontOf = laneOllama
		}
		if s, ok := m["slots"].(float64); ok && s >= 1 && s <= maxLaneSlots && s == float64(int(s)) {
			l.Slots = int(s)
		}
		if fl, ok := m["features"].([]any); ok && len(fl) <= maxLaneFeatures*2 {
			fs := map[string]bool{}
			for _, f := range fl {
				if w, ok := f.(string); ok && laneFeatureRe.MatchString(w) && !fs[w] && len(fs) < maxLaneFeatures {
					fs[w] = true
					l.Features = append(l.Features, w)
				}
			}
			sort.Strings(l.Features)
		}
		out = append(out, l)
	}
	// A proxy lane implies the Ollama it fronts; add it when the node left it out, so pool math stays honest.
	if seen[laneNexusProxy] && !seen[laneOllama] && len(out) < maxEngineLanes {
		out = append(out, EngineLane{Kind: laneOllama})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	if len(out) == 0 {
		return nil
	}
	return out
}

// HasLane reports whether n offers a lane of this kind.
func (n *Node) HasLane(kind string) bool {
	for _, l := range n.Lanes {
		if l.Kind == kind {
			return true
		}
	}
	return false
}

// hasNexusLane reports whether n offers any NEXUS lane (proxy, native or swarm).
func (n *Node) hasNexusLane() bool {
	return n.HasLane(laneNexusProxy) || n.HasLane(laneNexusNative) || n.HasLane(laneNexusSwarm)
}

// lanesOrLegacy returns n.Lanes, or the legacy derivation for nodes built before lanes were set (HTTP nodes,
// federation members, nodes from Redis). Never nil.
func (n *Node) lanesOrLegacy() []EngineLane {
	if len(n.Lanes) > 0 {
		return n.Lanes
	}
	return engineLanesOf(nil, n.ModelEngine)
}

// EnginePool is the node's engine pool for automatic clusters and engine routing:
//   - "tools":  the node says it serves tools only (ADR-037 role "tools"); it holds no model.
//   - "mixed":  a separate NEXUS residency (native or swarm) next to plain Ollama on one host. It is ONE pool
//     member, never two, because both share one memory budget (brainstorm/04 NX-3; CWE-400 double counting).
//   - "nexus":  any NEXUS lane (a proxy in front of Ollama counts here: same weights, NEXUS savings).
//   - "ollama": plain Ollama only (also every legacy node).
func (n *Node) EnginePool() string {
	if n.Role == roleTools {
		return poolTools
	}
	lanes := n.lanesOrLegacy()
	has := func(k string) bool {
		for _, l := range lanes {
			if l.Kind == k {
				return true
			}
		}
		return false
	}
	native := has(laneNexusNative) || has(laneNexusSwarm)
	switch {
	case native && has(laneOllama):
		return poolMixed
	case native || has(laneNexusProxy):
		return poolNexus
	}
	return poolOllama
}

// laneKinds lists n's lane kinds (sorted), for the admin status.
func laneKinds(lanes []EngineLane) []string {
	out := make([]string, 0, len(lanes))
	for _, l := range lanes {
		out = append(out, l.Kind)
	}
	return out
}
