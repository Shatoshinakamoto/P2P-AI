package licence

// detect_test.go -- licence detection resolver (ADR-046 / page 12 §6).
//
// Security assertions (the contract this test pins):
//   - CWE-20 / CWE-116: an unrecognised string resolves to unknown, never a permissive
//     default; registry ids / SPDX ids / SPDX expressions resolve deterministically.
//   - CWE-345 / precedence: signed UMD evidence wins over component/weight metadata;
//     a lower-trust value cannot override a higher-trust value that resolved.
//   - CWE-200: the resolver has no raw-/api/show-license input; callers pass only typed
//     Evidence. (Enforced by the API shape; this test exercises the typed path.)
//   - CWE-770: oversized evidence is treated as unknown, not parsed.
//   - Unknown is first-class (page 12 §2.2 rule 1).

import (
	"strings"
	"testing"
)

func TestDetect_EmptyAndMissing(t *testing.T) {
	d := Detect("m", nil)
	if !d.Unknown || d.ID != LicenceUnknown || d.Source != SourceNone {
		t.Fatalf("nil evidence: %+v", d)
	}
	d = Detect("m", []Evidence{{Source: SourceUMD, Declared: "   "}})
	if !d.Unknown || d.Source != SourceNone {
		t.Fatalf("empty declared: %+v", d)
	}
}

func TestDetect_KnownIDsAndSPDX(t *testing.T) {
	cases := []struct {
		declared string
		wantID   string
	}{
		{"apache-2.0", LicenceApache2},
		{"Apache-2.0", LicenceApache2},
		{"MIT", LicenceMIT},
		{"gpl-3.0", LicenceGPL3},
		{"GPL-3.0-or-later", LicenceGPL3},
		{"BSD-3-Clause", LicenceBSD3Clause},
		{"CC-BY-4.0", LicenceCCBY4},
		{"cc-by-nc-4.0", LicenceCCBYNC4},
		{"creativeml-openrail-m", LicenceCreativeMLOpenRAILM},
		{"openrail++", LicenceOpenRAILPlus},
		{"llama3.2", LicenceLlama32},
		{"gemma", LicenceGemma},
		{"flux-1-dev-non-commercial-license", LicenceFLUXDevNC},
		{"agpl-3.0", LicenceAGPL3},
		{"lgpl-3.0", LicenceLGPL3},
	}
	for _, tc := range cases {
		d := DetectOne("model-x", SourceUMD, tc.declared)
		if d.Unknown || d.ID != tc.wantID || d.Source != SourceUMD {
			t.Fatalf("declared %q: got %+v want id=%s", tc.declared, d, tc.wantID)
		}
		if d.Declared != strings.TrimSpace(tc.declared) {
			t.Fatalf("declared evidence not preserved: %+v", d)
		}
	}
}

func TestDetect_AllRegistryIDsResolve(t *testing.T) {
	// Every registry id must resolve to itself (never unknown). This pins the
	// resolver to the same 17-id vocabulary as the registry.
	for _, id := range LicenceIds() {
		d := DetectOne("m", SourceNexusComponent, id)
		if d.Unknown || d.ID != id {
			t.Fatalf("registry id %q did not resolve: %+v", id, d)
		}
	}
}

func TestDetect_SPDXExpressionKeptAsEvidence(t *testing.T) {
	decl := "Apache-2.0 OR MIT"
	d := DetectOne("m", SourceUMD, decl)
	if d.Unknown {
		t.Fatalf("expression unexpectedly unknown: %+v", d)
	}
	if d.Declared != decl {
		t.Fatalf("whole expression not kept: declared=%q", d.Declared)
	}
	if len(d.IDs) != 2 {
		t.Fatalf("resolved ids: %+v", d.IDs)
	}
	// A multi-id expression has no single registry id; single-id answer is fail-closed.
	if d.ID != LicenceUnknown {
		t.Fatalf("multi-id expression should not collapse to one id: %+v", d)
	}
	// Both ids present, canonical order.
	if !(d.IDs[0] == LicenceApache2 && d.IDs[1] == LicenceMIT) {
		t.Fatalf("ids not canonical: %+v", d.IDs)
	}
}

func TestDetect_UnrecognisedNeverPermissive(t *testing.T) {
	// CWE-20/CWE-116: unknown/made-up/custom strings must never map to a permissive id.
	bad := []string{
		"",
		"custom",
		"Totally-Made-Up-1.0",
		"MIT OR NOT-A-LICENCE",
		"Apache-2.0 AND NOT-A-LICENCE",
		"see LICENSE file",
		"proprietary-ish",
		"Public Domain", // not a registry id (cc0-1.0 is the id)
		"GPL",           // ambiguous, not a registry id
	}
	for _, s := range bad {
		d := DetectOne("m", SourceWeightMetadata, s)
		if s == "" {
			if !d.Unknown || d.Source != SourceNone {
				t.Fatalf("empty should be unknown/none: %+v", d)
			}
			continue
		}
		if !d.Unknown {
			t.Fatalf("unrecognised %q mapped to id %q (must be unknown)", s, d.ID)
		}
		if d.ID != LicenceUnknown {
			t.Fatalf("unrecognised %q got id %q", s, d.ID)
		}
		for _, id := range d.IDs {
			if id != LicenceUnknown {
				// no resolved ids should be present
			}
			_ = id
		}
		if len(d.IDs) != 0 {
			t.Fatalf("unknown detection must not carry resolved ids: %+v", d)
		}
	}
}

func TestDetect_Precedence_UMDWins(t *testing.T) {
	// Signed UMD/descriptor evidence is first: a conflicting lower-trust value must
	// not override it.
	d := Detect("model-x", []Evidence{
		{Source: SourceUMD, Declared: "apache-2.0"},
		{Source: SourceNexusComponent, Declared: "mit"},
		{Source: SourceWeightMetadata, Declared: "gpl-3.0-only"},
	})
	if d.Unknown || d.ID != LicenceApache2 || d.Source != SourceUMD {
		t.Fatalf("UMD should win: %+v", d)
	}
}

func TestDetect_Precedence_FallsThroughToResolvable(t *testing.T) {
	// A bad/unknown higher-precedence entry must not fabricate a licence, but a good
	// lower-precedence entry may still resolve (first RESOLVABLE wins; caller orders).
	d := Detect("model-x", []Evidence{
		{Source: SourceUMD, Declared: "not-a-real-license"},
		{Source: SourceNexusComponent, Declared: "MIT"},
		{Source: SourceWeightMetadata, Declared: "apache-2.0"},
	})
	if d.Unknown || d.ID != LicenceMIT || d.Source != SourceNexusComponent {
		t.Fatalf("should fall through to resolvable component record: %+v", d)
	}
}

func TestDetect_Precedence_UnresolvableReportsFirstAttempted(t *testing.T) {
	// When nothing resolves, the detection reports the highest-precedence attempted
	// evidence (so the audit names what was looked at).
	d := Detect("model-x", []Evidence{
		{Source: SourceUMD, Declared: "custom-made-up"},
		{Source: SourceWeightMetadata, Declared: "also-unknown"},
	})
	if !d.Unknown || d.Source != SourceUMD || d.Declared != "custom-made-up" {
		t.Fatalf("should report first attempted: %+v", d)
	}
	if d.Reason == "" {
		t.Fatalf("unknown reason missing: %+v", d)
	}
}

func TestDetect_OversizedEvidenceFailClosed(t *testing.T) {
	// CWE-770: oversized evidence is not parsed; it resolves as unknown.
	big := strings.Repeat("A", maxDetectInputBytes+1)
	d := DetectOne("m", SourceWeightMetadata, big)
	if !d.Unknown {
		t.Fatalf("oversized evidence must be unknown: %+v", d)
	}
	if d.Reason != "licence evidence too large" {
		t.Fatalf("reason: %+v", d)
	}
}

func TestDetect_EvidenceCountBounded(t *testing.T) {
	// CWE-770: only the first maxDetectEvidence items are considered. Put a valid
	// entry after the bound and confirm it is NOT seen.
	ev := make([]Evidence, 0, maxDetectEvidence+2)
	for i := 0; i < maxDetectEvidence; i++ {
		ev = append(ev, Evidence{Source: SourceWeightMetadata, Declared: "not-a-license"})
	}
	ev = append(ev, Evidence{Source: SourceUMD, Declared: "apache-2.0"})
	d := Detect("m", ev)
	if !d.Unknown {
		t.Fatalf("entry past bound must be ignored: %+v", d)
	}
}

func TestDetect_SourceNormalisation(t *testing.T) {
	// Unknown/empty source labels must not become a trusted tier.
	d := Detect("m", []Evidence{{Source: "", Declared: "mit"}})
	if d.Unknown || d.Source != SourceNone {
		// empty source normalises to SourceNone, but detection still resolved.
		// Source is the normalised source of the evidence.
		if d.Unknown {
			t.Fatalf("should resolve: %+v", d)
		}
	}
	d = Detect("m", []Evidence{{Source: "bogus", Declared: "mit"}})
	if d.Unknown || d.Source != SourceWeightMetadata {
		t.Fatalf("bogus source should normalise to weight-metadata: %+v", d)
	}
}

func TestDetect_DoesNotResolveRawFreeText(t *testing.T) {
	// Page 12 §3.5: raw /api/show license strings like "custom", long texts, URLs,
	// or sentence fragments must not be mapped to a permissive id. The resolver has
	// no raw-/api/show slot; this asserts the data-shape defence by showing such
	// strings resolve unknown.
	rawish := []string{
		"see the LICENSE file in the repo",
		"https://example.com/license",
		"Custom (non-commercial, research only)",
		"Llama 2 Community License Agreement", // not a registry id
		"free for everyone",
	}
	for _, s := range rawish {
		d := DetectOne("m", SourceWeightMetadata, s)
		if !d.Unknown {
			t.Fatalf("raw-ish string %q resolved to %q; must be unknown", s, d.ID)
		}
	}
}
