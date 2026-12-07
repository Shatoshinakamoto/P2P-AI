package flow

// licence_test.go -- the "licence" block of a flow file: parsing, narrow-only policy and
// convert round-trip. Modelled on TestWindowsBackends.
//
// SECURITY: every test asserts that a flow file cannot widen the owner's licence ceiling,
// not only that the happy path works (CWE-15, NIST AC-6).

import (
	"testing"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/licence"
)

// basePolicyWithLicence returns the standard test policy plus a licence ceiling, so the
// narrow-only matrix runs against a non-nil p.Licence.
func basePolicyWithLicence() Policy {
	p := basePolicy()
	p.Licence = &LicenceSettings{
		Required:     []string{licence.FlagPermissive, licence.FlagCommercialOK},
		Accepted:     []string{licence.LicenceApache2, licence.LicenceMIT, "Apache-2.0 OR MIT"},
		Unknown:      LicenceStop,
		DenyUse:      []string{"train", "redistribute", "copy-outputs"},
		OnUnresolved: LicenceStop,
	}
	return p
}

// TestLicenceBlockParse checks that a valid block parses and that each invalid shape is
// refused as flow_invalid with the right key path.
func TestLicenceBlockParse(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"valid full block", `
p2p_flow: 1
licence:
  required: [permissive, commercial-allowed]
  accepted: [apache-2.0, mit, "Apache-2.0 OR MIT"]
  unknown: ask
  deny_use: [train, redistribute, copy-outputs]
  on_unresolved: stop
`, ""},
		{"empty block is legal", `
p2p_flow: 1
licence: {}
`, ""},
		{"unknown key is refused", `
p2p_flow: 1
licence:
  required: [permissive]
  other: true
`, "flow_invalid"},
		{"not a mapping", `
p2p_flow: 1
licence: permissive
`, "flow_invalid"},
		{"required flag not in registry", `
p2p_flow: 1
licence:
  required: [no-such-flag]
`, "flow_invalid"},
		{"required not a list", `
p2p_flow: 1
licence:
  required: permissive
`, "flow_invalid"},
		{"accepted id not in registry", `
p2p_flow: 1
licence:
  accepted: [no-such-licence]
`, "flow_invalid"},
		{"accepted expression with unknown id", `
p2p_flow: 1
licence:
  accepted: ["Apache-2.0 OR no-such-licence"]
`, "flow_invalid"},
		// 2026-12-07: "unknown"/NOASSERTION is never an accepted licence (CWE-863).
		{"accepted names unknown", `
p2p_flow: 1
licence:
  accepted: [unknown]
`, "flow_invalid"},
		{"accepted expression names NOASSERTION", `
p2p_flow: 1
licence:
  accepted: ["MIT OR NOASSERTION"]
`, "flow_invalid"},
		{"unknown value not enumerated", `
p2p_flow: 1
licence:
  unknown: allow
`, "flow_invalid"},
		{"deny_use value not enumerated", `
p2p_flow: 1
licence:
  deny_use: [sell]
`, "flow_invalid"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p, err := Parse(FormatYAML, []byte(c.body))
			if c.wantErr != "" {
				if err == nil || code(err) != c.wantErr {
					t.Fatalf("want %s, got %v (flow %+v)", c.wantErr, err, p)
				}
				return
			}
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
		})
	}
}

// TestLicencePolicyNarrow checks the narrow-only matrix: the flow's block may only narrow the
// owner's ceiling.
func TestLicencePolicyNarrow(t *testing.T) {
	pol := basePolicyWithLicence()

	// A flow whose block is within the ceiling resolves with the source recorded.
	f, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
licence:
  required: [permissive]
  accepted: [apache-2.0]
  deny_use: [train, redistribute, copy-outputs]
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	// deny_use here lists exactly the ceiling's uses: the flow may name them all, and the
	// merge fills the rest, so it resolves with the source recorded as file+policy.
	eff, err := Resolve(pol, f.Flow, "")
	if err != nil {
		t.Fatalf("resolve within ceiling: %v", err)
	}
	// The owner's ceiling fills the flow's empty keys, so the source is the merge tag.
	if src := eff.Sources["licence"]; src != "file+policy" {
		t.Errorf("licence source = %q, want file+policy", src)
	}

	// A flow that widens accepted is refused.
	fWiden, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
licence:
  accepted: [gpl-3.0]
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Resolve(pol, fWiden.Flow, ""); err == nil || code(err) != "policy_narrow_only" {
		t.Errorf("widening accepted: want policy_narrow_only, got %v", err)
	}

	// A flow that names a required flag the ceiling does not allow is refused.
	fSubset, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
licence:
  required: [copyleft]
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Resolve(pol, fSubset.Flow, ""); err == nil || code(err) != "policy_narrow_only" {
		t.Errorf("required flag outside ceiling: want policy_narrow_only, got %v", err)
	}

	// A flow that makes unknown more permissive than the ceiling's "stop" is refused.
	fPermissive, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
licence:
  unknown: allow-this-request
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Resolve(pol, fPermissive.Flow, ""); err == nil || code(err) != "policy_narrow_only" {
		t.Errorf("unknown more permissive than ceiling: want policy_narrow_only, got %v", err)
	}

	// A flow that makes unknown as strict as the ceiling's "stop" is allowed. The deny_use
	// superset rule still applies: the flow may omit deny_use (the ceiling's fill applies,
	// which is the safe direction) but may not name a set that drops the owner's.
	fStricter, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
licence:
  unknown: stop
  deny_use: [train, redistribute, copy-outputs]
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Resolve(pol, fStricter.Flow, ""); err != nil {
		t.Errorf("unknown equal to ceiling: %v", err)
	}

	// A flow that drops a deny_use the owner named is refused.
	fDropUse, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
licence:
  deny_use: [train]
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Resolve(pol, fDropUse.Flow, ""); err == nil || code(err) != "policy_narrow_only" {
		t.Errorf("dropping a deny_use the owner named: want policy_narrow_only, got %v", err)
	}

	// A nil ceiling: the flow's block stands unchallenged (owner set no limit).
	polNil := basePolicy()
	polNil.Licence = nil
	fUnbounded, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
licence:
  required: [copyleft]
  accepted: [gpl-3.0, agpl-3.0]
  unknown: allow-this-request
  on_unresolved: allow-this-request
`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, err := Resolve(polNil, fUnbounded.Flow, ""); err != nil {
		t.Errorf("nil ceiling with any block: %v", err)
	}
}

// TestLicenceBlockRoundTrip checks that a licence block survives Convert to every format and
// back, matching the convert round-trip for the windows backends.
func TestLicenceBlockRoundTrip(t *testing.T) {
	f, err := Parse(FormatYAML, []byte(`
p2p_flow: 1
preset: universal-first
licence:
  required: [permissive, commercial-allowed]
  accepted: [apache-2.0, "Apache-2.0 OR MIT"]
  unknown: ask
  deny_use: [train, copy-outputs]
  on_unresolved: stop
`))
	if err != nil {
		t.Fatalf("parse base: %v", err)
	}
	for _, to := range []Format{FormatMarkdownTOML, FormatYAML, FormatJSON} {
		t.Run(string(to), func(t *testing.T) {
			out, err := Convert(f.Flow, "", to)
			if err != nil {
				t.Fatalf("convert to %s: %v", to, err)
			}
			back, err := Parse(to, []byte(out.Text))
			if err != nil {
				t.Fatalf("re-parse %s: %v", to, err)
			}
			if back.Flow.Licence == nil {
				t.Fatalf("licence block lost in %s round-trip", to)
			}
			// The re-parsed flow must carry the same accepted entries; Convert already
			// re-parses and compares the whole struct, so a missing key would have failed
			// above. This assertion guards the shape of the accepted list itself.
			if len(back.Flow.Licence.Accepted) != 2 {
				t.Errorf("accepted entries = %d, want 2: %v", len(back.Flow.Licence.Accepted), back.Flow.Licence.Accepted)
			}
		})
	}
}
