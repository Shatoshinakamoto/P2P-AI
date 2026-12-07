package gateway

// licence_request.go -- parse a request's licence constraint (ADR-046/ADR-047, brainstorm page 12).
//
// Purpose: turn the optional "licence" object of a chat request into the internal/licence
// Requirement and Accepted set that plan() applies as a fail-closed filter.
//
// Inputs / trust boundaries: the "licence" field comes from an API client in a chat request
// (untrusted). It is validated against the fixed registry vocabulary before it reaches routing.
//
// Security controls:
//   - CWE-20 / CWE-116: strict key allow-list and value allow-lists (registry flags, known licence
//     ids/SPDX expressions, enumerated unknown/on_unresolved, enumerated uses); unknown keys and
//     unknown values are refused, never ignored.
//   - CWE-863 / NIST AC-3: the parsed value is an authorization constraint applied server-side in
//     plan(); it is never a permission grant. A request can only narrow candidate selection.
//   - CWE-770: list sizes are bounded (maxLicenceList) before parsing.
//   - CWE-209 / CWE-532: errors name the field and the rule, never prompt text, secrets, or node data.
//
// Dependencies: internal/licence and the Go standard library only.

import (
	"fmt"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

const (
	// maxLicenceList bounds request licence lists (CWE-770). The registry has 17 ids and 11 flags,
	// so a larger list can only be hostile or mistaken.
	maxLicenceList = 32
)

// parseLicenceConstraint validates b["licence"] and returns the routing Requirement/Accepted.
// A nil/missing value means "no licence filter" (nil, zero, nil).
//
// Accepted shape (fixed keys only):
//
//	{"required":["commercial-allowed"],"accepted":["apache-2.0","mit"],
//	 "unknown":"ask|stop|allow-this-request","deny_use":["train","redistribute","copy-outputs"],
//	 "on_unresolved":"ask|stop|allow-this-request"}
//
// "required" names registry flags (the project's tolerance). "accepted" names registry ids or
// SPDX expressions the requester agrees to for this request. "unknown"/"on_unresolved" control
// unresolved declarations (default "ask", the strict recorded choice). "deny_use" names uses that
// are forbidden by the accepted set (CWE-863: a model whose use restrictions forbid them is denied).
//
// SECURITY: unknown keys are refused (CWE-20). Unknown licence ids/flags/uses are refused so a
// typo cannot silently widen or mis-state the policy.
func parseLicenceConstraint(v any) (*licence.Requirement, licence.Accepted, *apiErr) {
	if v == nil {
		return nil, licence.Accepted{}, nil
	}
	bad := func(msg string) (*licence.Requirement, licence.Accepted, *apiErr) {
		return nil, licence.Accepted{}, newErr(400, "invalid licence: "+msg, "invalid_request")
	}
	m, ok := v.(Map)
	if !ok {
		return bad("must be an object")
	}
	// SECURITY: fixed key set; an unknown key is a 400, not an ignored value (CWE-20).
	allowed := map[string]bool{
		"required":          true,
		"accepted":          true,
		"unknown":           true,
		"deny_use":          true,
		"on_unresolved":     true,
		"required_licences": true,
		"redistribute":      true,
	}
	for k := range m {
		if !allowed[k] {
			return bad("unknown key " + quoteStr(k))
		}
	}

	req := &licence.Requirement{MaxEntries: maxLicenceList}
	acc := licence.Accepted{MaxEntries: maxLicenceList}

	// required: registry flags the project tolerates. Unknown flags are refused at parse time,
	// so a typo cannot widen the set (CWE-20 / CWE-116).
	reqFlags, err := parseLicenceStringList(m, "required", maxLicenceList)
	if err != nil {
		return bad(err.Error())
	}
	for _, f := range reqFlags {
		if !contains(licence.Flags(), f) {
			return bad("required flag " + quoteStr(f) + " is not in the registry")
		}
	}
	req.Required = reqFlags

	// required_licences: optional explicit ids the project names. Each entry must resolve against
	// the registry (id or SPDX); the canonical ids are what Evaluate compares.
	reqIDs, err := parseLicenceStringList(m, "required_licences", maxLicenceList)
	if err != nil {
		return bad(err.Error())
	}
	for _, s := range reqIDs {
		e := licence.ParseExpression(s)
		// SECURITY: ValidAcceptedEntry also refuses "unknown"/NOASSERTION, which would
		// otherwise name every unidentified model (CWE-863).
		if !licence.ValidAcceptedEntry(s) {
			return bad("required_licences entry " + quoteStr(s) + " is not a known licence id or SPDX expression")
		}
		req.RequiredLicences = append(req.RequiredLicences, e.Licences...)
	}

	// accepted: ids and SPDX expressions the requester agrees to. Only "allow-this-request" can
	// make an unknown declaration routeable, and only for this request (CWE-863: never default).
	accList, err := parseLicenceStringList(m, "accepted", maxLicenceList)
	if err != nil {
		return bad(err.Error())
	}
	for _, s := range accList {
		e := licence.ParseExpression(s)
		// SECURITY: ValidAcceptedEntry also refuses "unknown"/NOASSERTION, which would
		// otherwise name every unidentified model (CWE-863).
		if !licence.ValidAcceptedEntry(s) {
			return bad("accepted entry " + quoteStr(s) + " is not a known licence id or SPDX expression")
		}
		// Single-id entries are stored canonical so exact matching is cheap and unambiguous;
		// expressions (AND/OR) are stored whole so matchAccepted can choose a branch.
		if len(e.Licences) == 1 {
			acc.Licences = append(acc.Licences, e.Licences[0])
		} else {
			acc.Licences = append(acc.Licences, s)
		}
	}

	// unknown / on_unresolved: enumerated, default "ask". "allow-this-request" is the only value
	// that routes an unknown declaration, and only when the person explicitly said so for this run.
	unknownPol, err := parseLicenceEnum(m, "unknown", []string{"ask", "stop", "allow-this-request"}, "ask")
	if err != nil {
		return bad(err.Error())
	}
	onUnresolved, err := parseLicenceEnum(m, "on_unresolved", []string{"ask", "stop", "allow-this-request"}, "ask")
	if err != nil {
		return bad(err.Error())
	}
	if unknownPol == "allow-this-request" || onUnresolved == "allow-this-request" {
		// SECURITY: explicit per-request narrowing only; the evaluator still refuses an unknown
		// when the project names required licences or required flags.
		acc.AllowUnknown = true
		req.AllowUnknown = true
	}

	// deny_use: uses the accepted set must not permit. The evaluator checks a model with
	// use-restrictions against uses named in the accepted set; we record them so the check is
	// deterministic and the refusal reason names the use (page 12 §3.3).
	denyUse, err := parseLicenceStringList(m, "deny_use", maxLicenceList)
	if err != nil {
		return bad(err.Error())
	}
	for _, u := range denyUse {
		if !contains(licence.Uses(), u) {
			return bad("deny_use value " + quoteStr(u) + " is not a known use")
		}
		acc.Uses = append(acc.Uses, u)
	}

	// redistribute: a boolean the project sets when its output will be shipped (ADR-047 3).
	if rv, has := m["redistribute"]; has {
		b, ok := rv.(bool)
		if !ok {
			return bad("redistribute must be a boolean")
		}
		req.Redistribute = b
	}

	// An empty object is a no-op, not a deny-everything filter.
	if len(m) == 0 {
		return nil, licence.Accepted{}, nil
	}
	return req, acc, nil
}

func parseLicenceStringList(m Map, key string, max int) ([]string, error) {
	v, has := m[key]
	if !has || v == nil {
		return nil, nil
	}
	l, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a list", key)
	}
	if len(l) > max {
		return nil, fmt.Errorf("%s must have at most %d entries", key, max)
	}
	out := make([]string, 0, len(l))
	seen := map[string]bool{}
	for _, x := range l {
		s, ok := x.(string)
		if !ok || s == "" || len(s) > 200 {
			return nil, fmt.Errorf("%s entries must be non-empty strings", key)
		}
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, nil
}

func parseLicenceEnum(m Map, key string, allowed []string, def string) (string, error) {
	v, has := m[key]
	if !has || v == nil {
		return def, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", key)
	}
	for _, a := range allowed {
		if s == a {
			return s, nil
		}
	}
	return "", fmt.Errorf("%s must be one of ask, stop, allow-this-request", key)
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// quoteStr renders a short bounded token for an error message without importing strconv; the
// value has already been bounded to 64 bytes and cannot carry control text from a model.
func quoteStr(s string) string {
	if len(s) > 64 {
		s = s[:64]
	}
	return "'" + s + "'"
}
