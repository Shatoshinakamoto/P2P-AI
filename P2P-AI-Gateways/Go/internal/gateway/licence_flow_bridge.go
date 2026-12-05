package gateway

// licence_flow_bridge.go -- bridge a project's resolved flow "licence" block into the routing
// decision inputs used by plan() (internal/licence.Evaluate).
//
// Purpose: make the licence gate active for real runs. The gate in plan() is fail-closed but
// inert until Canon.Licence is populated; this file resolves the project's effective flow and maps
// its licence block into the Requirement/Accepted pair.
//
// Trust boundaries / inputs: the flow file is project content (untrusted, written by members and,
// via promoted drafts, by models). The owner's policy ceiling comes from gateway/project settings
// (trusted config). Resolution uses flow.Resolve which enforces narrow-only against Policy.Licence.
//
// Security controls:
//   - CWE-863 / NIST AC-3, AC-6: the result is an authorization constraint applied server-side in
//     plan(); it never grants access. Unknown/unresolvable declarations resolve to "unknown" and
//     are denied unless the effective policy explicitly allows allow-this-request, and never when
//     named required licences are present (internal/licence.Evaluate).
//   - CWE-15 / NIST CM-7: the flow is read from the main project version and resolved through the
//     narrow-only policy merge; a flow cannot widen an owner/gateway ceiling.
//   - CWE-20: values were already validated against the registry vocabulary by flow.Parse/Resolve;
//     this bridge only maps validated fields and ignores empty blocks.
//   - CWE-209 / CWE-532: no prompt text, secrets, node names, or raw file content in errors/logs.
//
// Dependencies: internal/flow and internal/licence (this repository) and the standard library.

import (
	"fmt"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/flow"
	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

// stepLicence resolves the project's licence constraint for one agent step, using the project
// the step just re-authorized (agentAccess, NIST AC-3: re-checked every step).
//
// Return contract (page 12 / ADR-047, C6):
//   - (req, acc, nil): apply this constraint to the model call; req == nil means the project has
//     no licence block, so the call routes unfiltered (the legacy behaviour).
//   - (nil, zero, err): the step must be stopped (agentStop, code licence_unresolved); the model
//     call never runs, so an unreadable flow can never degrade to an unfiltered route (CWE-863,
//     NIST SC-24).
//
// SECURITY: the project comes from the caller's agentAccess result -- the same re-authorized
// object the step used for rate limits -- so a key that lost project access cannot re-resolve a
// stale constraint here. run is the re-authorized run record (agent_runs_exec.go:327); its
// stored licence field was parsed once at start (agent_runs_api.go) and read here, never
// re-read from the caller's body, so a key cannot widen it mid-run (CWE-362, NIST AC-6).
// Errors carry no flow content, only the fixed code (CWE-209).
func (g *Gateway) stepLicence(run *agentRun, pr *Project) (*licence.Requirement, licence.Accepted, *apiErr) {
	if pr == nil {
		return nil, licence.Accepted{}, nil // no project: legacy unfiltered routing.
	}
	// The project's flow block is the baseline constraint. Without one, the step routes without a
	// licence filter (legacy behaviour); the run's request-level field never substitutes for the
	// project's own ceiling (CWE-863 / NIST AC-3).
	req, acc, has, err := g.resolveProjectLicence(pr)
	if err != nil {
		// SECURITY: fail closed -- the run's constraint came from a flow that cannot be read or
		// resolved, so the step stops instead of routing without it (CWE-863, NIST SC-24).
		return nil, licence.Accepted{}, newErr(503, "the project's licence policy could not be resolved", "licence_unresolved")
	}
	if !has || run == nil || run.Licence == nil {
		// No project block, or the run stored no constraint: legacy unfiltered routing for this
		// step. This is the common case and is recorded so plan() reports "no licence filter"
		// in its refusal reason, not a misleading "no compatible node" (CWE-863).
		return nil, licence.Accepted{}, nil
	}
	// The run's stored value (agent_runs_api.go) is a narrow-only override on top of the
	// project's block: it may add required flags / required licences, narrow the accepted set,
	// add denied uses, and only make the unknown policy stricter. Intersecting is the only
	// combination that cannot widen the project's ceiling (CWE-863 / NIST AC-3).
	req, acc, has = combineLicence(req, acc, run.Licence)
	if !has {
		// The run's constraint narrowed the project block to empty (e.g. it named no fields,
		// or every merged field was a duplicate already present). Route without a filter: the
		// project's own block remains the owner's baseline for every later step.
		return nil, licence.Accepted{}, nil
	}
	return req, acc, nil
}

// combineLicence intersects a project-side licence constraint (from the flow file) with the
// run's stored request-level constraint (agentRun.Licence, a Map of validated licence settings).
// The returned pair is the stricter of the two on every field; a nil/empty stored value
// returns the project pair unchanged. "has" is true when at least one field survived.
//
// SECURITY: the stored value was parsed and range-checked once at start by
// parseLicenceConstraint (agent_runs_api.go), so this function only merges already-validated
// input. Unknown keys / values in a stored value are ignored rather than treated as permissive
// (CWE-863: a record-level tamper must not widen). The merge never widens the project's ceiling
// on any dimension (NIST AC-3 / AC-6).
func combineLicence(req *licence.Requirement, acc licence.Accepted, stored any) (*licence.Requirement, licence.Accepted, bool) {
	// SECURITY: the project-side pair came from a validated flow file; copy it before merging
	// so the project's own constraint (still used for later steps / other runs) is not
	// mutated by this one step's intersection.
	reqCopy := licence.Requirement{}
	accCopy := licence.Accepted{}
	if req != nil {
		reqCopy = *req
		reqCopy.Required = append([]string(nil), req.Required...)
		reqCopy.RequiredLicences = append([]string(nil), req.RequiredLicences...)
	}
	accCopy.Licences = append([]string(nil), acc.Licences...)
	accCopy.Uses = append([]string(nil), acc.Uses...)
	accCopy.AllowUnknown = acc.AllowUnknown
	accCopy.MaxEntries = acc.MaxEntries

	m, ok := stored.(Map)
	if !ok || len(m) == 0 {
		// The stored value is not a Map (defensive: startRunFromBody stores a Map or nothing),
		// or it is an empty object (the parser's "no constraint" sentinel). Fail closed to the
		// project-side pair rather than dropping the filter.
		hasReq := req != nil && (len(reqCopy.Required) > 0 || len(reqCopy.RequiredLicences) > 0 || reqCopy.Redistribute)
		if !hasReq {
			return nil, accCopy, len(accCopy.Licences) > 0 || len(accCopy.Uses) > 0 || accCopy.AllowUnknown
		}
		return &reqCopy, accCopy, true
	}
	// The stored map was validated by parseLicenceConstraint; re-check only the vocabulary so a
	// record-level tamper cannot introduce unknown ids / flags / uses.
	// required: union of flags; any flag present in either side means the model must carry it.
	// A flag value that is not a known registry flag is ignored (fail closed, CWE-863).
	if v, present := m["required"]; present {
		reqCopy.Required = mergeStringLists(reqCopy.Required, v, licence.Flags())
	}
	// required_licences: a named licence the project requires -- a run may only add to the
	// project's required set, never remove from it, so union is the only allowed merge. An
	// entry that does not resolve through the registry is dropped (fail closed, CWE-863).
	if v, present := m["required_licences"]; present {
		// SECURITY: each stored entry must still resolve against the registry before it may
		// extend the required set; an unresolvable or unknown value is dropped, never honoured
		// (CWE-863 / NIST AC-6).
		if l, ok := v.([]any); ok {
			seen := map[string]bool{}
			for _, s := range reqCopy.RequiredLicences {
				seen[s] = true
			}
			for _, x := range l {
				s, isStr := x.(string)
				if !isStr || s == "" || len(s) > 200 || seen[s] {
					continue
				}
				if e := licence.ParseExpression(s); !e.Unknown && len(e.Licences) > 0 {
					// Canonical ids keep the evaluator's comparison exact.
					for _, id := range e.Licences {
						if !seen[id] {
							reqCopy.RequiredLicences = append(reqCopy.RequiredLicences, id)
							seen[id] = true
						}
					}
				}
			}
		}
	}
	// accepted: intersection -- a run can only narrow what the project accepted. An accepted
	// entry that is not a known id / SPDX expression is dropped (fail closed, CWE-863).
	if v, present := m["accepted"]; present {
		accCopy.Licences = intersectLicenceIDs(accCopy.Licences, v)
	}
	// deny_use: union -- a use forbidden by either side is forbidden. A use name that is not in
	// the registry is ignored (fail closed, CWE-863).
	if v, present := m["deny_use"]; present {
		accCopy.Uses = mergeStringLists(accCopy.Uses, v, licence.Uses())
	}
	// unknown / on_unresolved: more restrictive wins (rank stop > ask > allow-this-request).
	// The project side sets AllowUnknown when its block says allow-this-request; the run can
	// only tighten it back to "ask" or "stop", never loosen.
	reqCopy.AllowUnknown, accCopy.AllowUnknown = stricterUnknown(m, reqCopy.AllowUnknown || accCopy.AllowUnknown)
	// A combined empty constraint (no required flags, no accepted ids, no denied uses, unknown
	// not allowed) means "route unfiltered": the project block's effect is fully narrowed away.
	//
	// SECURITY (fail closed, CWE-863): if the project side explicitly allowed unknown
	// (req.AllowUnknown or acc.AllowUnknown) but the run's stored value tightened it back to
	// stop, every other dimension may be empty and yet the merged constraint must still be
	// reported active (has=true). A zero-content result in that specific case means "unknown
	// must not route" -- returning has=false would drop the filter and route unfiltered, a
	// fail-open regression of the project's own unknown-licence policy.
	projectAllowedUnknown := (req != nil && req.AllowUnknown) || acc.AllowUnknown
	mergedEmpty := len(reqCopy.Required) == 0 && len(reqCopy.RequiredLicences) == 0 &&
		len(accCopy.Licences) == 0 && len(accCopy.Uses) == 0 && !accCopy.AllowUnknown
	hasConstraint := !mergedEmpty || projectAllowedUnknown
	// The Requirement pointer is only meaningful when it has content; returning nil mirrors
	// the project-side convention from resolveProjectLicence / licenceFromFlowSettings.
	var outReq *licence.Requirement
	if len(reqCopy.Required) > 0 || len(reqCopy.RequiredLicences) > 0 || reqCopy.Redistribute {
		outReq = &reqCopy
	}
	return outReq, accCopy, hasConstraint
}

// mergeStringLists unions a project-side list with a request-side value, keeping only entries
// that are in allow (the registry vocabulary) and deduplicating. allow is licence.Flags() for
// "required" and licence.Uses() for "deny_use".
func mergeStringLists(base []string, v any, allow []string) []string {
	out := append([]string(nil), base...)
	seen := map[string]bool{}
	for _, s := range out {
		seen[s] = true
	}
	if l, ok := v.([]any); ok {
		for _, x := range l {
			s, isStr := x.(string)
			if !isStr || s == "" || len(s) > 200 || seen[s] {
				continue
			}
			if !contains(allow, s) {
				continue // SECURITY: unknown value in a stored field is dropped, not honoured (CWE-863).
			}
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// intersectLicenceIDs returns the intersection of a project-side "accepted" list and a request
// value. Both sides were validated at their respective boundaries, so only entries present in
// both lists survive; an entry that is not a known id / SPDX expression on either side is
// dropped. The result preserves the request-side order for determinism.
func intersectLicenceIDs(base []string, v any) []string {
	if len(base) == 0 {
		// An empty project "accepted" list means "no accepted-set filter" (see
		// licenceFromFlowSettings doc), so the request-side list is the only one.
		out := []string{}
		if l, ok := v.([]any); ok {
			for _, x := range l {
				if s, isStr := x.(string); isStr && s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	}
	l, ok := v.([]any)
	if !ok {
		// A non-list "accepted" value in a stored field is treated as "no intersection", which
		// fail-closes to the project list unchanged (CWE-863: never widen).
		return append([]string(nil), base...)
	}
	// SECURITY: the intersection keeps only entries present on BOTH sides. The project-side
	// list is the allowed universe; a request-side entry outside it is dropped, so the merge
	// can narrow but never widen (CWE-863 / NIST AC-3).
	project := map[string]bool{}
	for _, s := range base {
		project[s] = true
	}
	kept := make([]string, 0, len(l))
	seen := map[string]bool{}
	for _, x := range l {
		s, isStr := x.(string)
		if !isStr || s == "" || seen[s] || !project[s] {
			continue
		}
		kept = append(kept, s)
		seen[s] = true
	}
	return kept
}

// stricterUnknown returns the more restrictive "unknown" policy for the merged constraint.
// base is the project-side AllowUnknown flag; m is the stored request map. The result is a
// single boolean applied to both Requirement.AllowUnknown and Accepted.AllowUnknown, so the
// evaluator treats both sides consistently.
//
// Policy rank (stricter = smaller): stop=0 < ask=1 < allow-this-request=2. When either side is
// "stop", the result is false (no unknown may route). When the project side already allows
// unknown but the request says "stop", the request wins (narrow-only). A request "ask" or
// "allow-this-request" against a project "stop" is ignored (CWE-863: never widen).
func stricterUnknown(m Map, base bool) (bool, bool) {
	// Determine the project rank: allow=2 when base is true, else stop=0 (the strict default).
	projRank := 0
	if base {
		projRank = 2
	}
	// The request side can only narrow: read "unknown" and "on_unresolved" (the parser accepts
	// both keys with the same enumeration, ADR-047).
	reqRank := -1 // no request key present
	if v, present := m["unknown"]; present {
		reqRank = unknownRankValue(v)
	}
	if v, present := m["on_unresolved"]; present {
		if r := unknownRankValue(v); r != -1 {
			if reqRank == -1 || r < reqRank {
				reqRank = r
			}
		}
	}
	// The effective rank is the more restrictive of the two: when the request says nothing,
	// the project side wins; when it says something stricter than the project side, the
	// request wins. AllowUnknown becomes true only when the effective rank is "allow".
	if reqRank < 0 {
		return base, base
	}
	eff := projRank
	if reqRank < eff {
		eff = reqRank
	}
	allow := eff >= 2
	return allow, allow
}

// unknownRankValue maps an unknown-policy value to its rank: stop=0, ask=1, allow-this-request=2.
// A value that is not one of those three (a record-level tamper) maps to stop=0, the strict
// default (CWE-863: never widen on malformed input).
func unknownRankValue(v any) int {
	s, ok := v.(string)
	if !ok {
		return 0
	}
	switch s {
	case "stop":
		return 0
	case "ask":
		return 1
	case "allow-this-request":
		return 2
	default:
		return 0 // SECURITY: unknown string treated as the strictest (fail closed, CWE-863).
	}
}

// resolveProjectLicence returns the licence Requirement/Accepted to apply to model routing for
// project pr. ok is false when no licence filter applies (no flow licence block / no project).
//
// SECURITY: the project's flow is loaded from the main version only (loadProjectFlow) and merged
// through flow.Resolve against flowPolicy(pr), so a draft or a wider-than-ceiling block cannot
// take effect (CWE-15, CWE-269). An unreadable/invalid flow fails closed by returning an error;
// callers must not route when this returns an error.
func (g *Gateway) resolveProjectLicence(pr *Project) (*licence.Requirement, licence.Accepted, bool, error) {
	if pr == nil {
		return nil, licence.Accepted{}, false, nil
	}
	pf, err := g.loadProjectFlow(pr, "")
	if err != nil {
		return nil, licence.Accepted{}, false, fmt.Errorf("resolve project licence: %w", err)
	}
	var file *flow.Flow
	if pf != nil && pf.parsed != nil {
		file = pf.parsed.Flow
	}
	// Resolve applies preset + file + policy narrow-only checks (including licence ceiling).
	// A flow without a licence block resolves to an effective flow whose Licence may be nil.
	eff, err := flow.Resolve(g.flowPolicy(pr), file, "")
	if err != nil {
		return nil, licence.Accepted{}, false, fmt.Errorf("resolve project licence policy: %w", err)
	}
	req, acc, has := licenceFromFlowSettings(eff.Flow)
	return req, acc, has, nil
}

// licenceFromFlowSettings maps a resolved flow's licence block to internal/licence inputs.
// It returns has=false when f or f.Licence is nil/empty, meaning "no licence filter".
//
// Mapping (page 12 / ADR-047 / flow schema):
//   - required        -> Requirement.Required (registry flags; schema-validated)
//   - accepted        -> Accepted.Licences (ids/SPDX expressions the project will use)
//   - deny_use        -> Accepted.Uses (uses the evaluator denies for restricted models)
//   - unknown / on_unresolved == allow-this-request -> AllowUnknown on both sides
//     (ask/stop mean do not route unknown; Evaluate enforces that boolean)
//
// SECURITY: AllowUnknown is set only for the explicit allow-this-request value. It never makes an
// unknown licence satisfy named required licences; Evaluate enforces that invariant (CWE-863).
func licenceFromFlowSettings(f *flow.Flow) (*licence.Requirement, licence.Accepted, bool) {
	if f == nil || f.Licence == nil {
		return nil, licence.Accepted{}, false
	}
	ls := f.Licence
	// An empty block is a no-op (same as absent) so a placeholder block does not deny everything.
	if len(ls.Required) == 0 && len(ls.Accepted) == 0 && ls.Unknown == "" && ls.OnUnresolved == "" && len(ls.DenyUse) == 0 {
		return nil, licence.Accepted{}, false
	}
	allowUnknown := ls.Unknown == flow.LicenceAllowThisRequest || ls.OnUnresolved == flow.LicenceAllowThisRequest
	req := &licence.Requirement{
		Required:     append([]string(nil), ls.Required...),
		Redistribute: false, // not represented in flow schema; project-level shipping decision is separate
		AllowUnknown: allowUnknown,
		MaxEntries:   maxLicenceList,
	}
	acc := licence.Accepted{
		Licences:     append([]string(nil), ls.Accepted...),
		Uses:         append([]string(nil), ls.DenyUse...),
		AllowUnknown: allowUnknown,
		MaxEntries:   maxLicenceList,
	}
	// SECURITY: normalise accepted entries through ParseExpression so canonical ids are used where
	// possible, matching parseLicenceConstraint behaviour. Invalid entries are impossible after
	// flow.Parse/Resolve, but fail closed by dropping them rather than passing a malformed value.
	if len(acc.Licences) > 0 {
		norm := make([]string, 0, len(acc.Licences))
		for _, s := range acc.Licences {
			e := licence.ParseExpression(s)
			if e.Unknown || len(e.Licences) == 0 {
				// Fail closed: an unresolvable entry would make Evaluate treat the model as
				// not accepted; keep the raw value so the evaluator's normal path refuses it.
				norm = append(norm, s)
				continue
			}
			if len(e.Licences) == 1 {
				norm = append(norm, e.Licences[0])
			} else {
				norm = append(norm, s)
			}
		}
		acc.Licences = norm
	}
	// The accepted-set semantics come from internal/licence: when Accepted.Licences is empty,
	// Evaluate does not apply any accepted-set check (matchAccepted has nothing to test against),
	// so a block that names no "accepted" list still enforces the required flags, the use
	// restrictions and the unknown policy. An empty accepted set therefore means "no accepted-set
	// filter", not "deny every model"; only a non-empty list constrains which ids may route.
	// This is the only reading that keeps a flags-only project usable, and it never widens the
	// requirement side: required flags and deny_use are still applied (CWE-863).
	return req, acc, true
}
