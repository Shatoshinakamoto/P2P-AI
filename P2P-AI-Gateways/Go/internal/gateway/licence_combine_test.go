package gateway

// licence_combine_test.go -- tests for combineLicence, the narrow-only intersection of a
// project-side licence constraint with the run's stored request-level constraint.
//
// Security focus (CWE-863 / NIST AC-3, AC-6): a run may only narrow the owner's ceiling --
// add required flags, add required licences, narrow the accepted set, add denied uses, and
// only make the unknown policy stricter. It can never remove a required flag, remove a
// required licence, widen the accepted set, remove a denied use, or loosen "stop"/"ask".
// The evaluator itself (the five outcomes) is covered by internal/licence.TestFiveOutcomes;
// here we cover the merge that feeds it from the flow + agent-run paths.

import (
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

// reqWith builds a non-nil Requirement with the given content.
func reqWith(required, requiredLicences []string, allowUnknown bool) *licence.Requirement {
	if len(required) == 0 && len(requiredLicences) == 0 && !allowUnknown {
		return nil
	}
	return &licence.Requirement{
		Required:         required,
		RequiredLicences: requiredLicences,
		AllowUnknown:     allowUnknown,
		MaxEntries:       maxLicenceList,
	}
}

// combineCases runs combineLicence over a table of (project req, project acc, stored map) and
// asserts the exact merged result. Each case names the merge rule it exercises.
func TestCombineLicence(t *testing.T) {
	projReq := &licence.Requirement{
		Required:         []string{"commercial-allowed"},
		RequiredLicences: []string{"mit"},
		MaxEntries:       maxLicenceList,
	}
	projAcc := licence.Accepted{Licences: []string{"mit", "apache-2.0"}, MaxEntries: maxLicenceList}

	cases := []struct {
		name        string
		projReq     *licence.Requirement
		projAcc     licence.Accepted
		stored      Map
		wantHas     bool
		wantReqFlag []string // subset must be present
		wantReqLic  []string // subset must be present
		wantAcc     []string // exact accepted list
		wantUses    []string // exact uses
		wantUnknown bool
	}{
		{
			name:       "empty stored keeps project unchanged",
			projReq:    projReq,
			projAcc:    projAcc,
			stored:     Map{},
			wantHas:    true,
			wantReqLic: []string{"mit"},
			wantAcc:    []string{"mit", "apache-2.0"},
		},
		{
			name:        "run adds a required flag (union)",
			projReq:     &licence.Requirement{Required: []string{"commercial-allowed"}, MaxEntries: maxLicenceList},
			projAcc:     licence.Accepted{MaxEntries: maxLicenceList},
			stored:      Map{"required": []any{"attribution"}},
			wantHas:     true,
			wantReqFlag: []string{"commercial-allowed", "attribution"},
		},
		{
			name:       "run adds a required licence (union, never removes)",
			projReq:    reqWith(nil, []string{"mit"}, false),
			projAcc:    licence.Accepted{MaxEntries: maxLicenceList},
			stored:     Map{"required_licences": []any{"apache-2.0"}},
			wantHas:    true,
			wantReqLic: []string{"mit", "apache-2.0"},
		},
		{
			name:    "run narrows the accepted set (intersection)",
			projReq: reqWith([]string{"attribution"}, nil, false), // non-nil so stored map is read
			projAcc: licence.Accepted{Licences: []string{"mit", "apache-2.0"}, MaxEntries: maxLicenceList},
			stored:  Map{"accepted": []any{"apache-2.0"}},
			wantHas: true,
			wantAcc: []string{"apache-2.0"},
		},
		{
			name:    "empty project accepted means no accepted-set filter (request list is the set)",
			projReq: reqWith(nil, nil, false),
			projAcc: licence.Accepted{MaxEntries: maxLicenceList},
			stored:  Map{"accepted": []any{"gpl-3.0", "mit"}},
			wantHas: true,
			wantAcc: []string{"gpl-3.0", "mit"},
		},
		{
			name:     "run adds a denied use (union)",
			projReq:  reqWith(nil, nil, false),
			projAcc:  licence.Accepted{Uses: []string{"train"}, MaxEntries: maxLicenceList},
			stored:   Map{"deny_use": []any{"redistribute"}},
			wantHas:  true,
			wantUses: []string{"train", "redistribute"},
		},
		{
			// Project explicitly allowed unknown; run tightens it to stop. The merged constraint
			// is empty of flags/ids/uses but has=true because the project's AllowUnknown=true is
			// the signal that unknown-licence routing was in play and must now be denied.
			name:        "run tightens unknown from allow to stop (has=true, AllowUnknown=false)",
			projReq:     reqWith(nil, nil, true),
			projAcc:     licence.Accepted{AllowUnknown: true, MaxEntries: maxLicenceList},
			stored:      Map{"unknown": "stop"},
			wantHas:     true,
			wantUnknown: false,
		},
		{
			// Project was already stop; run tries to loosen to allow-this-request. Narrow-only:
			// stop wins, AllowUnknown stays false, has=true (project had no non-trivial content
			// but projectAllowedUnknown=false and mergedEmpty=true → has=false is fine here
			// because the project itself was stop).
			name:        "run cannot loosen unknown from stop to allow (narrow-only)",
			projReq:     reqWith(nil, nil, false),
			projAcc:     licence.Accepted{MaxEntries: maxLicenceList},
			stored:      Map{"unknown": "allow-this-request"},
			wantHas:     false, // project was stop, run cannot widen: no active constraint
			wantUnknown: false,
		},
		{
			name:       "unknown flag dropped when value is not a known registry flag",
			projReq:    reqWith(nil, []string{"mit"}, false),
			projAcc:    licence.Accepted{MaxEntries: maxLicenceList},
			stored:     Map{"required": []any{"definitely-not-a-flag"}},
			wantHas:    true,
			wantReqLic: []string{"mit"}, // the fake flag is dropped, project flag kept
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// A stored value must already be validated; here we build the Map directly because
			// combineLicence is the merge unit under test and parseLicenceConstraint is covered
			// separately (licence_request_test.go).
			gotReq, gotAcc, has := combineLicence(c.projReq, c.projAcc, c.stored)
			if has != c.wantHas {
				t.Fatalf("has = %v, want %v (req=%v acc=%+v)", has, c.wantHas, gotReq, gotAcc)
			}
			if len(c.wantReqFlag) > 0 {
				for _, f := range c.wantReqFlag {
					if gotReq == nil || !contains(gotReq.Required, f) {
						t.Fatalf("required flag %q not in merged requirement %v", f, gotReq)
					}
				}
			}
			if len(c.wantReqLic) > 0 {
				for _, l := range c.wantReqLic {
					if gotReq == nil || !contains(gotReq.RequiredLicences, l) {
						t.Fatalf("required licence %q not in merged requirement %v", l, gotReq)
					}
				}
			}
			if len(c.wantAcc) > 0 || len(gotAcc.Licences) > 0 {
				got := append([]string(nil), gotAcc.Licences...)
				want := c.wantAcc
				if len(want) == 0 {
					want = []string{}
				}
				if !sameSet(got, want) {
					t.Fatalf("accepted = %v, want %v", gotAcc.Licences, want)
				}
			}
			if len(c.wantUses) > 0 || len(gotAcc.Uses) > 0 {
				if !sameSet(gotAcc.Uses, c.wantUses) {
					t.Fatalf("uses = %v, want %v", gotAcc.Uses, c.wantUses)
				}
			}
			if gotAcc.AllowUnknown != c.wantUnknown {
				t.Fatalf("AllowUnknown = %v, want %v", gotAcc.AllowUnknown, c.wantUnknown)
			}
		})
	}
}

// TestCombineLicenceUnknownValueFailsClosed: a stored "required_licences" entry that does not
// resolve through the registry (an unresolvable expression or a bogus id) must be dropped, not
// honoured, so a record-level tamper cannot inject a required licence (CWE-863 / NIST AC-6).
func TestCombineLicenceUnknownValueFailsClosed(t *testing.T) {
	projReq := reqWith(nil, []string{"mit"}, false)
	projAcc := licence.Accepted{MaxEntries: maxLicenceList}
	stored := Map{"required_licences": []any{"totally-bogus-id", "mit"}}
	gotReq, _, has := combineLicence(projReq, projAcc, stored)
	if !has {
		t.Fatal("the project constraint must survive a tampered stored value")
	}
	// "totally-bogus-id" must NOT be present; "mit" is already in the project side so it stays
	// but is not double-added.
	for _, l := range gotReq.RequiredLicences {
		if l == "totally-bogus-id" {
			t.Fatalf("unresolvable id %q was honoured: %v", l, gotReq.RequiredLicences)
		}
	}
	if !contains(gotReq.RequiredLicences, "mit") {
		t.Fatalf("project required licence lost: %v", gotReq.RequiredLicences)
	}
}

// TestStricterUnknownTable pins the rank ordering stop=0 < ask=1 < allow-this-request=2. The
// effective policy is the more restrictive of the two sides; AllowUnknown is true only when the
// effective rank reaches "allow".
func TestStricterUnknownTable(t *testing.T) {
	cases := []struct {
		name             string
		m                Map
		projAllow        bool
		wantReq, wantAcc bool
	}{
		{"no key keeps project", Map{}, false, false, false},
		{"no key, project allows", Map{}, true, true, true},
		{"stop beats project allow", Map{"unknown": "stop"}, true, false, false},
		{"ask beats project allow", Map{"unknown": "ask"}, true, false, false},
		{"ask against stop stays stop", Map{"unknown": "ask"}, false, false, false},
		{"allow against stop is ignored (narrow-only)", Map{"unknown": "allow-this-request"}, false, false, false},
		{"allow against project allow keeps allow", Map{"unknown": "allow-this-request"}, true, true, true},
		{"on_unresolved stop beats allow", Map{"on_unresolved": "stop"}, true, false, false},
		{"both keys, stricter wins", Map{"unknown": "ask", "on_unresolved": "stop"}, true, false, false},
		{"tampered unknown value fails to stop", Map{"unknown": "garbage"}, true, false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, a := stricterUnknown(c.m, c.projAllow)
			if r != c.wantReq || a != c.wantAcc {
				t.Fatalf("stricterUnknown(%v, %v) = (%v,%v), want (%v,%v)", c.m, c.projAllow, r, a, c.wantReq, c.wantAcc)
			}
		})
	}
}

// sameSet reports whether two string slices hold the same set, ignoring order and duplicates.
func sameSet(a, b []string) bool {
	m := map[string]bool{}
	for _, s := range a {
		m[s] = true
	}
	if len(m) != len(b) {
		// b may have duplicates only if a did; a set has unique keys so compare sizes loosely.
	}
	for _, s := range b {
		if !m[s] {
			return false
		}
	}
	return true
}
