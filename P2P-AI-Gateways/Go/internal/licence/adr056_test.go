package licence

// adr056_test.go — ADR-056 on the existing registry: the shared-network serving rule (L0) and receipts (D59).

import (
	"reflect"
	"strings"
	"testing"
)

func TestServingRuleNoHost(t *testing.T) {
	if r := ServingReason("mnpl-0.1", true); r == "" {
		t.Fatal("a no-host licence was served on a shared network")
	}
	if r := ServingReason("LicenseRef-MNPL-0.1", true); r == "" {
		t.Fatal("the SPDX spelling of MNPL was served on a shared network")
	}
	for _, c := range []struct {
		decl   string
		shared bool
	}{{"mnpl-0.1", false}, {"apache-2.0", true}, {"", true}, {"something-unrecognised", true}} {
		if r := ServingReason(c.decl, c.shared); r != "" {
			t.Errorf("%q shared=%v refused: %s", c.decl, c.shared, r)
		}
	}
	// OR leaves the operator a free branch; AND does not.
	if r := ServingReason("mnpl-0.1 OR apache-2.0", true); r != "" {
		t.Errorf("an OR with a hostable branch was refused: %s", r)
	}
	if r := ServingReason("mnpl-0.1 AND apache-2.0", true); r == "" {
		t.Error("an AND with a no-host term was served")
	}
	if r := ServingReason("(mnpl-0.1 AND mit) OR (mnpl-0.1 AND apache-2.0)", true); r == "" {
		t.Error("a mixed expression whose every branch is no-host was served")
	}
	// Inside Evaluate the rule holds even when the person accepts the licence by name.
	d := Evaluate("codestral:22b", "mnpl-0.1", Requirement{SharedNetwork: true}, Accepted{Licences: []string{"mnpl-0.1"}})
	if d.Outcome != LicenceConflict || !strings.Contains(d.Reason, "hosted service") {
		t.Fatalf("shared evaluate: %+v", d)
	}
	d = Evaluate("codestral:22b", "mnpl-0.1", Requirement{}, Accepted{Licences: []string{"mnpl-0.1"}})
	if d.Outcome != Routed {
		t.Fatalf("private evaluate: %+v", d)
	}
}

func TestReceipts(t *testing.T) {
	r, ok := ReceiptOf("apache-2.0")
	if !ok || r.SPDX != "Apache-2.0" || !reflect.DeepEqual(r.Obligations, []string{FlagAttribution}) {
		t.Fatalf("apache: %+v %v", r, ok)
	}
	r, ok = ReceiptOf("gemma")
	want := []string{FlagAttribution, FlagDistillDeriv, FlagHostIsDist}
	if !ok || r.SPDX != "LicenseRef-Gemma-Terms" || !reflect.DeepEqual(r.Obligations, want) {
		t.Fatalf("gemma: %+v", r)
	}
	r, _ = ReceiptOf("qwen-research")
	if !reflect.DeepEqual(r.Obligations, []string{FlagAttribution, FlagOutputNaming}) {
		t.Fatalf("qwen-research: %+v", r)
	}
	if r, _ = ReceiptOf("cc0-1.0"); r.SPDX != "CC0-1.0" || len(r.Obligations) != 0 {
		t.Fatalf("cc0: %+v", r)
	}
	for _, bad := range []string{"", "unknown", "no such licence\r\nX-Evil: 1"} {
		if _, ok := ReceiptOf(bad); ok {
			t.Errorf("receipt for %q", bad)
		}
	}
	// A receipt never carries anything but registry strings (safe for a response header, CWE-113).
	for _, id := range LicenceIds() {
		if r, ok := ReceiptOf(id); ok && strings.ContainsAny(r.SPDX+strings.Join(r.Obligations, ","), "\r\n") {
			t.Fatalf("%s: header-unsafe receipt", id)
		}
	}
}
