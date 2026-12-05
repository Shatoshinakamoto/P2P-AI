package gateway

// route_ladder.go — routing modes over the VRAM tier ladder (brainstorm/08 routing studio, owner request
// 2026-12-05): climb the ladder up, climb it down, or follow a custom list of (tier, engine) steps.
// Opt-in: only read when GATEWAY_ENGINE_ROUTING=auto (engine_routing.go).
//
// Header X-P2P-Route (untrusted):
//   climb-up                     smallest capable tier first, bigger tiers as failover (today's climb order)
//   climb-down                   biggest tier first, smaller tiers as failover (best quality first)
//   custom:STEP[,STEP...]        STEP = TIER | TIER/POLICY | */POLICY, at most 8 steps, e.g.
//                                custom:edge/ollama,mid/nexus,apex   (small Ollama first, then NEXUS, then apex)
//
// A node is placed at the first step it matches; nodes that match no step are dropped (custom only NARROWS the set
// plan() already filtered by trust, licence and capacity, NIST AC-4). Failover then walks the list in that order,
// so "climb" means "try the next rung when a node refuses or fails".
//
// Security controls: strict grammar, tier names must be configured tiers, policies must be allow-listed engine
// policies, at most 8 steps and 256 bytes (CWE-20, CWE-400); the header is never logged or echoed (CWE-117).
// Not here yet (documented in docs/restructure/NEXUS-NODES-RESTRUCTURE.md): "until-solved" escalation on a failed
// answer check, which belongs to agent runs (their repair loop already verifies answers).
// Dependencies: standard library only.

import (
	"sort"
	"strings"
)

const (
	routeClimbUp   = "climb-up"
	routeClimbDown = "climb-down"
	routeCustom    = "custom"

	maxRouteSteps  = 8
	maxRouteHeader = 256
)

// routeStep is one rung of a custom route. tier "" = any tier; policy "" = any engine.
type routeStep struct{ tier, policy string }

// routeSpec is a parsed X-P2P-Route header. mode "" = no route given.
type routeSpec struct {
	mode  string
	steps []routeStep
}

// tierNames lists the configured tier names (GATEWAY_CLUSTERS).
func (r *Registry) tierNames() map[string]bool {
	m := map[string]bool{}
	for _, c := range r.Clusters {
		m[c.Name] = true
	}
	return m
}

// parseRoute validates the header. It returns a refusal text ("" = valid) that holds no header text.
func parseRoute(v string, tiers map[string]bool) (routeSpec, string) {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		return routeSpec{}, ""
	case len(v) > maxRouteHeader:
		return routeSpec{}, "X-P2P-Route is too long"
	case v == routeClimbUp || v == routeClimbDown:
		return routeSpec{mode: v}, ""
	case !strings.HasPrefix(v, routeCustom+":"):
		return routeSpec{}, "X-P2P-Route must be climb-up, climb-down or custom:STEP[,STEP...]"
	}
	parts := strings.Split(strings.TrimPrefix(v, routeCustom+":"), ",")
	if len(parts) == 0 || len(parts) > maxRouteSteps {
		return routeSpec{}, "X-P2P-Route custom takes 1 to 8 steps"
	}
	spec := routeSpec{mode: routeCustom}
	for _, p := range parts {
		tier, policy, _ := strings.Cut(strings.TrimSpace(p), "/")
		if tier == "*" {
			tier = ""
		} else if !tiers[tier] {
			return routeSpec{}, "X-P2P-Route custom step names an unknown tier"
		}
		if policy != "" {
			if pol, ok := parseEnginePolicy(policy); !ok || pol == policyAuto || pol == policyMixed {
				return routeSpec{}, "X-P2P-Route custom step engine must be ollama, nexus, nexus-proxy, nexus-native or nexus-slice"
			}
		}
		if tier == "" && policy == "" {
			return routeSpec{}, "X-P2P-Route custom step must name a tier, an engine or both"
		}
		spec.steps = append(spec.steps, routeStep{tier: tier, policy: policy})
	}
	return spec, ""
}

// applyRoute orders (and for custom, narrows) finals. order maps tier name to its index (Registry.TierIndex).
// Stable: inside one tier or one step the incoming order (the scheduler's ranking and engine routing) is kept.
func applyRoute(finals []*Node, spec routeSpec, order map[string]int) []*Node {
	switch spec.mode {
	case routeClimbUp, routeClimbDown:
		out := append([]*Node(nil), finals...)
		down := spec.mode == routeClimbDown
		sort.SliceStable(out, func(i, j int) bool {
			a, b := order[out[i].Cluster], order[out[j].Cluster]
			if down {
				return a > b
			}
			return a < b
		})
		return out
	case routeCustom:
		type placed struct {
			n    *Node
			step int
		}
		var ps []placed
		for _, n := range finals {
			for i, s := range spec.steps {
				if (s.tier == "" || s.tier == n.Cluster) && (s.policy == "" || laneMatches(n, s.policy)) {
					ps = append(ps, placed{n, i})
					break
				}
			}
		}
		sort.SliceStable(ps, func(i, j int) bool { return ps[i].step < ps[j].step })
		out := make([]*Node, 0, len(ps))
		for _, p := range ps {
			out = append(out, p.n)
		}
		return out
	}
	return finals
}
