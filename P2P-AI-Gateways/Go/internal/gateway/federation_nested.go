package gateway

// federation_nested.go -- nested Federation Hubs, "gateways of gateways" (platform roadmap slice
// 7g, docs/features/federation-design.md section 9.3).
//
// Purpose: a Go gateway may run as a hub and as a member of another hub at once. The child hub's
// member client reports its pool upward like any member; its capacity record adds `gateways`
// (leaf gateways under it), `depth` (0 for a plain gateway, 1 + the deepest member for a hub) and
// `kind`. Every fed_infer carries `hub_path`, the ids of the hubs it passed (root first), so a
// loop between hubs is refused before any routing. This file holds the shared rules: the limits,
// the hub_path check, the request chain carried in the context from a member's fed_infer to its
// own hub's dispatch, and the nested facts a hub-member reports.
//
// Inputs / trust boundaries: hub_path in a signed fed_infer (from the hub above, verified by
// the member's strict verifier) and gateways/depth/kind in a member's capacity record (member
// data, self-reported). Both are bounded and pattern-checked before use.
//
// Security controls:
//   - CWE-835, CWE-400: a hub refuses a request whose hub_path holds its own id or already has 4
//     entries (failed_precondition / federation_loop), and a member record with depth above
//     MaxFederationDepth gets no routing entry, so a request crosses at most 4 hubs.
//   - CWE-20: hub_path is 1-4 distinct ids of [A-Za-z0-9._:-]{1,64}; gateways 1-100000, depth a
//     whole number, kind go, decentralized or hub; anything else refuses the command or record.
//   - NIST AC-4, CWE-807: nothing here raises trust. A child hub plans its members' work at the
//     level the request needs, raised to its own member minimum, so the effective level is the
//     lowest along the chain.
//   - Compatibility fail-safe: a hub announces "nested_v1" in its hello answer; a member adds the
//     new record fields only then, and a hub sends hub_path only to members whose record carried
//     depth, so older hubs and members keep working unchanged.
//
// Dependencies: Go standard library only.

import (
	"context"
	"slices"
)

const (
	// MaxFederationDepth is the deepest member record a hub routes (federation-design.md 9.3).
	MaxFederationDepth = 3
	// fedMaxHubPath bounds hub_path: at most 4 hubs on one request.
	fedMaxHubPath = 4
	// hubMaxGateways caps the gateways a member may report.
	hubMaxGateways = 100000
	// fedNestedFeature is the hello answer feature of a hub that takes the nested record fields.
	fedNestedFeature = "nested_v1"
	// fedTraceFeature is the hello answer feature of a hub that sends its trace context
	// ("traceparent") in fed_infer to members whose record carries trace_context (tracing.go).
	fedTraceFeature = "trace_v1"
	// fedLoopCode is the refusal code of a request that would loop between hubs.
	fedLoopCode = "federation_loop"
)

// hubKinds are the allowed `kind` values of a capacity record (display only).
var hubKinds = []string{"go", "decentralized", "hub"}

// fedChain is what a member's fed_infer passes to its own hub's dispatch: the hubs the request
// already crossed and the hub user's pseudonym at the level above.
type fedChain struct {
	path []string
	user string
}

type fedChainKey struct{}

// withFedChain returns ctx carrying the chain of a federated request.
func withFedChain(ctx context.Context, c fedChain) context.Context {
	return context.WithValue(ctx, fedChainKey{}, c)
}

// fedChainFrom returns the chain in ctx (empty for a request from this hub's own users).
func fedChainFrom(ctx context.Context) fedChain {
	c, _ := ctx.Value(fedChainKey{}).(fedChain)
	return c
}

// parseHubPath checks a fed_infer hub_path: absent is nil; otherwise 1-4 distinct hub ids.
//
// SECURITY: an allow-list check on hub data (CWE-20); duplicates are a loop already (CWE-835).
func parseHubPath(v any, has bool) ([]string, bool) {
	if !has {
		return nil, true
	}
	l, ok := v.([]any)
	if !ok || len(l) == 0 || len(l) > fedMaxHubPath {
		return nil, false
	}
	out := make([]string, 0, len(l))
	for _, x := range l {
		s, _ := x.(string)
		if !fedIDRe.MatchString(s) || slices.Contains(out, s) {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// loops reports whether a hub with id self may not forward a request that crossed path.
func loops(path []string, self string) bool {
	return len(path) >= fedMaxHubPath || slices.Contains(path, self)
}

// nestedFacts is what this hub reports upward as a member: the leaf gateways under it (itself
// plus the sum over its approved members with a routing entry, capped) and its depth (1 + the
// deepest such member, or 0 while it has none).
func (h *fedHub) nestedFacts() (gateways, depth int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	deepest, gateways := -1, 1
	for mid, l := range h.links {
		if h.members[mid].Status != "approved" || len(l.nodes) == 0 || l.capacity == nil {
			continue
		}
		gateways = min(hubMaxGateways, gateways+l.capacity.gateways)
		deepest = max(deepest, l.capacity.depth)
	}
	return gateways, deepest + 1
}
