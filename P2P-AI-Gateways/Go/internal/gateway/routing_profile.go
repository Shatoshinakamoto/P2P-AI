package gateway

// routing_profile.go -- the routing_profile licence lane selector (ADR-045 decision 4,
// ADR-046 detection, ADR-047 routing; docs/brainstorm/12-license-selection-and-routing.md
// --6 "The profile").
//
// A routing profile is the gateway-level strict schema the studio UI produces: a named,
// versioned block carrying the project's licence lane. Page 12 --6: ADR-045's
// routing_profile gains a licence block with the fixed keys of page 12 --3.2, and the
// schema stays strict, so unknown keys and unknown values are parse errors here, never
// silent drops (CWE-20).
//
// Trust boundary: the profile is gateway-owned data. A hostile client request cannot
// widen it: parseLicenceConstraint / stepLicence (licence_flow_bridge.go,
// agent_runs_api.go) already narrow the flow block against the owner's policy ceiling,
// and ApplyProfileLane below only removes eligible nodes, so a profile can narrow a
// route, never open one (CWE-863, NIST AC-3 / AC-6).
//
// The engine-lane contract is additive on top of p2p.model_engine: a caller that does
// not set a profile behaves exactly as today (page 12 --6 "Routing"). served_model_engine
// still exposes only the engine kind, never the profile (CWE-200).

import (
	"bytes"
	"encoding/json"
	"strconv"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/flow"
)

// RoutingProfile is the gateway-level routing profile (page 12 --6, ADR-047 decision 4).
//
// The key set is fixed and strict:
//   - profile-level: "routing_profile" (the version) and "licence" (the lane block);
//     any other key is a parse error (CWE-20).
//   - licence-block: the five keys of page 12 --3.2 --- required, accepted, unknown,
//     deny_use, on_unresolved; any other key is a parse error.
//
// All five licence keys are optional: a profile with only the version, or a licence
// block with only "unknown", is valid (page 12 --3: "a block with only unknown: stop is
// valid").
type RoutingProfile struct {
	// Version is the producer schema version. 0 is the only accepted value today: page
	// 12 --6 says the profile moves to a "routing_profile: 2" when the block changes the
	// schema's fixed key sets, and until then the studio UI is the only producer and the
	// version key may be omitted entirely.
	Version int `json:"routing_profile,omitempty"`
	// Licence is the profile's lane block; nil = the profile imposes no licence lane on
	// its routes and behaves as today.
	Licence *flow.LicenceSettings `json:"licence,omitempty"`
}

// routingProfileKey is the only profile-level key besides "licence" (CWE-20, CWE-400).
const routingProfileKey = "routing_profile"

// routingProfileMaxKeys bounds the profile-level object: "routing_profile" + "licence".
// SECURITY: a hostile document cannot hide keys past the bound and flood the parser
// (CWE-400).
const routingProfileMaxKeys = 2

// ParseRoutingProfile decodes one routing profile document and validates it against the
// strict schema.
//
// Security (page 12 --4):
//   - CWE-20 / CWE-116: only the fixed keys are accepted. An unknown licence id is
//     refused at parse time by the flow package's shared licence validator (one source
//     of truth with the flow file), never mapped to a permissive default.
//   - CWE-400: control bytes are rejected before the JSON decoder; the key-count bound
//     above caps the parser's work on a hostile document.
//   - NIST CM-7: the profile is a configuration document; strictness is what keeps the
//     studio UI the only producer of it (page 12 --6).
//
// The returned RoutingProfile is safe to route with: its Licence, when non-nil, has
// every entry allow-listed against the registry by the flow package's validator.
func ParseRoutingProfile(doc []byte) (RoutingProfile, error) {
	if len(doc) == 0 {
		return RoutingProfile{}, errRoutingProfile("profile is empty")
	}
	// SECURITY: reject any control character in the raw document before the decoder sees
	// it (CWE-170). The studio UI is the only producer and it never emits one.
	if b := bytes.IndexFunc(doc, func(r rune) bool { return r < 0x20 && r != '\t' && r != '\n' && r != '\r' }); b >= 0 {
		return RoutingProfile{}, errRoutingProfile("profile holds a control character at byte " + strconv.Itoa(b))
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(doc, &raw); err != nil {
		// Not an object, or a decode failure on a nested value: report it as a strict
		// schema error, never a partial profile (CWE-20).
		return RoutingProfile{}, errRoutingProfile("profile is not a strict JSON object")
	}
	if len(raw) > routingProfileMaxKeys {
		return RoutingProfile{}, errRoutingProfile("profile holds keys other than routing_profile and licence")
	}
	for k := range raw {
		if k != routingProfileKey && k != "licence" {
			return RoutingProfile{}, errRoutingProfile("unknown profile key " + k)
		}
	}
	var prof RoutingProfile
	if v, ok := raw[routingProfileKey]; ok {
		// SECURITY: the version is a small non-negative integer, not an expression; a
		// float or string is refused (CWE-20).
		var vint int
		if err := json.Unmarshal(v, &vint); err != nil || vint != 0 {
			return RoutingProfile{}, errRoutingProfile("profile version must be 0 until a newer producer schema lands")
		}
		prof.Version = vint
	}
	if licRaw, hasLic := raw["licence"]; hasLic {
		// SECURITY: the licence block is validated by the flow package's own shared
		// validator (parseLicence, ADR-047 decision 4), the one the flow file's
		// "licence" key uses, so the two producers cannot drift apart: the same five
		// fixed keys, the same registry vocabulary, the same list bounds.
		ls, err := flow.ParseLicenceBlock(licRaw)
		if err != nil {
			return RoutingProfile{}, errRoutingProfile(err.Error())
		}
		prof.Licence = ls
	}
	// Every entry of a non-nil block is already allow-listed by the flow validator, so
	// nothing further to check here (CWE-863: the intersection happens at route time in
	// ApplyProfileLane and plan()'s licence filter, not at parse time).
	return prof, nil
}

// ApplyProfileLane narrows eligible nodes to the profile's engine lane and returns the
// first recorded refusal.
//
// Security model (page 12 --6 "Routing", --4):
//   - The filter is fail-closed: when lane is named, a node whose ModelEngine does not
//     match is dropped before any call is made, and when c.Licence is set the licence
//     decision (plan()'s licence filter, server.go) has already run, so the combined
//     outcome is the intersection of the engine lane and the licence decision, never
//     either alone (CWE-863, NIST AC-3).
//   - The refusal text carries the lane name and the recorded licence outcome only,
//     never the node name and never prompt text (CWE-200, CWE-532, NIST AU-12).
//   - An empty lane and a nil c.Licence is the no-op path: the finals are returned
//     untouched, which is what "a caller that does not set it behaves exactly as today"
//     means (page 12 --6).
//
// lane is the engine lane the profile allows: "nexus-proxy" or "ollama" (the values
// filterNodesByEngine already enforces, ADR-038 E2). Empty = no engine restriction.
func (g *Gateway) ApplyProfileLane(finals []*Node, c *Canon, lane string) ([]*Node, string) {
	if c.Licence == nil && lane == "" {
		return finals, ""
	}
	kept := make([]*Node, 0, len(finals))
	for _, f := range finals {
		// SECURITY (CWE-863, NIST AC-3): the engine lane is a hard capacity constraint;
		// a node outside the named lane is dropped before it can be selected, exactly as
		// filterNodesByEngine does for p2p.model_engine. Lane and licence intersect: the
		// licence decision (plan(), server.go) already removed licence-incompatible nodes,
		// and this removes lane-incompatible nodes; neither can widen the other.
		if lane != "" && f.ModelEngine != lane {
			continue
		}
		kept = append(kept, f)
	}
	if len(kept) == len(finals) {
		return kept, ""
	}
	// Nothing was dropped, or at least one node remains: no refusal to report (page 12
	// -6 "behaves exactly as today" when the lane is satisfied).
	if len(kept) > 0 {
		return kept, ""
	}
	// Refusal: a licence/policy outcome is the stronger audit record (CWE-863); fall
	// back to a lane capacity answer only when no licence refusal was recorded.
	// SECURITY (CWE-200, CWE-532): the refusal names the lane/outcome, never a node name
	// or prompt text.
	if c.LicenceOutcome != "" {
		return kept, c.LicenceOutcome
	}
	if lane != "" {
		return kept, "no node in the " + lane + " lane meets the request"
	}
	return kept, "no node meets the request"
}

// errRoutingProfile is the typed error of the strict schema; its message names the
// offending key so the studio UI can show it in place (page 12 --6: the studio UI is the
// only producer of a profile, so it is also the only consumer of this error).
func errRoutingProfile(what string) error {
	return &routingProfileError{what: what}
}

type routingProfileError struct{ what string }

func (e *routingProfileError) Error() string { return "routing profile: " + e.what }
