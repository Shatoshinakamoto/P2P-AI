package gateway

// licence_request_test.go -- tests for the request licence parser (page 12 §3.2/§3.3).
//
// Security focus: strict keys and values; a request can only add a constraint, never widen or
// bypass one; unknown ids/flags/uses/refusals are refused; empty objects are a no-op.
// CWE-20, CWE-863, NIST AC-3.

import (
	"encoding/json"
	"testing"
)

func TestParseLicenceConstraintEmptyNoOp(t *testing.T) {
	req, acc, e := parseLicenceConstraint(nil)
	if e != nil {
		t.Fatalf("nil should be a no-op, got %v", e)
	}
	if req != nil || len(acc.Licences) != 0 || len(acc.Uses) != 0 || acc.AllowUnknown {
		t.Fatalf("nil should yield no filter: req=%v acc=%+v", req, acc)
	}
	// Empty object is also a no-op.
	req, acc, e = parseLicenceConstraint(Map{})
	if e != nil {
		t.Fatalf("empty should be a no-op, got %v", e)
	}
	if req != nil {
		t.Fatalf("empty object should yield nil req: %+v", req)
	}
}

func TestParseLicenceConstraintValid(t *testing.T) {
	body := `{"licence":{"required":["permissive","commercial-allowed"],
		"accepted":["Apache-2.0","MIT","BSD-3-Clause","CC0-1.0","Apache-2.0 OR MIT"],
		"unknown":"ask","deny_use":["train","redistribute"],"on_unresolved":"stop",
		"required_licences":["AGPL-3.0-or-later"],"redistribute":true}}`
	var m Map
	if err := json.Unmarshal([]byte(body), &m); err != nil {
		t.Fatal(err)
	}
	req, acc, e := parseLicenceConstraint(m["licence"])
	if e != nil {
		t.Fatalf("unexpected: %v", e)
	}
	if req == nil {
		t.Fatal("nil requirement")
	}
	if len(req.Required) != 2 || req.Required[0] != "permissive" || req.Required[1] != "commercial-allowed" {
		t.Fatalf("required = %v", req.Required)
	}
	if !req.Redistribute {
		t.Fatalf("redistribute should be true")
	}
	// "ask"/"stop" do not set AllowUnknown (only explicit allow-this-request does).
	if acc.AllowUnknown || req.AllowUnknown {
		t.Fatalf("allow-unknown should be false for ask/stop: req=%v acc=%v", req.AllowUnknown, acc.AllowUnknown)
	}
	if len(acc.Licences) == 0 {
		t.Fatal("accepted set empty")
	}
	// The OR expression is kept whole for branch evidence; single ids canonical.
	foundOr := false
	foundApache := false
	for _, a := range acc.Licences {
		if a == "Apache-2.0 OR MIT" {
			foundOr = true
		}
		if a == "apache-2.0" {
			foundApache = true
		}
	}
	if !foundOr {
		t.Fatalf("OR expression not preserved: %v", acc.Licences)
	}
	if !foundApache {
		t.Fatalf("canonical id expected: %v", acc.Licences)
	}
	if len(acc.Uses) != 2 {
		t.Fatalf("deny_use = %v", acc.Uses)
	}
}

func TestParseLicenceConstraintRejectsBadValues(t *testing.T) {
	cases := []string{
		`{"licence":{"accepted":["totally-unknown-license"]}}`,
		`{"licence":{"required":["not-a-flag"]}}`,
		`{"licence":{"deny_use":["compile"]}}`,
		`{"licence":{"unknown":"maybe"}}`,
		`{"licence":{"on_unresolved":"maybe"}}`,
		`{"licence":{"accepted":"mit"}}`,
		`{"licence":{"extra":1}}`,
		`{"licence":{"redistribute":"yes"}}`,
		`{"licence":{"required_licences":["NOT-A-REAL-LICENCE-XYZ"]}}`,
		// 2026-12-07: "unknown"/NOASSERTION is refused as an accepted or required licence (CWE-863).
		`{"licence":{"accepted":["unknown"]}}`,
		`{"licence":{"accepted":["NOASSERTION"]}}`,
		`{"licence":{"accepted":["MIT OR NOASSERTION"]}}`,
		`{"licence":{"required_licences":["unknown"]}}`,
	}
	for _, body := range cases {
		var m Map
		if err := json.Unmarshal([]byte(body), &m); err != nil {
			t.Fatal(err)
		}
		_, _, e := parseLicenceConstraint(m["licence"])
		if e == nil {
			t.Fatalf("should refuse %s", body)
		}
		if e.status != 400 {
			t.Fatalf("%s: status %d, want 400", body, e.status)
		}
	}
}

func TestParseLicenceConstraintAllowUnknownExplicit(t *testing.T) {
	var m Map
	_ = json.Unmarshal([]byte(`{"licence":{"unknown":"allow-this-request"}}`), &m)
	req, acc, e := parseLicenceConstraint(m["licence"])
	if e != nil {
		t.Fatal(e)
	}
	if !acc.AllowUnknown || req == nil || !req.AllowUnknown {
		t.Fatalf("expected AllowUnknown on both sides: req=%v acc=%+v", req, acc)
	}
}

func TestParseLicenceConstraintCap(t *testing.T) {
	// 33 accepted entries must be refused (CWE-770).
	arr := make([]string, 33)
	for i := range arr {
		arr[i] = "mit"
	}
	body := map[string]any{"licence": map[string]any{"accepted": arr}}
	b, _ := json.Marshal(body)
	var m Map
	_ = json.Unmarshal(b, &m)
	_, _, e := parseLicenceConstraint(m["licence"])
	if e == nil {
		t.Fatal("expected 400 for too many entries")
	}
	if e.status != 400 {
		t.Fatalf("status %d", e.status)
	}
}
