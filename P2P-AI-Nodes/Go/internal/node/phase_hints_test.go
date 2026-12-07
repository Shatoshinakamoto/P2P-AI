package node

// phase_hints_test.go — P11-5 / P11-7: allow-list and wire shape of the owner-declared decode hints.

import (
	"reflect"
	"testing"
)

func TestPhaseHintsValidateAndWire(t *testing.T) {
	c := Config{PowerMode: "eco", DraftlessSpec: []string{"ngram", "grammar_jump"}}
	if err := validatePhaseHints(&c); err != nil {
		t.Fatal(err)
	}
	caps := map[string]any{}
	phaseHintsWire(&c, caps)
	if caps["power_mode"] != "eco" || !reflect.DeepEqual(caps["draftless_spec"], []string{"grammar_jump", "ngram"}) {
		t.Fatalf("wire %v", caps)
	}
	empty := map[string]any{}
	phaseHintsWire(&Config{}, empty)
	if len(empty) != 0 {
		t.Fatalf("no hints must send nothing: %v", empty)
	}
	for _, bad := range []Config{
		{PowerMode: "turbo"}, {PowerMode: "ECO"},
		{DraftlessSpec: []string{"ngram", "ngram"}}, {DraftlessSpec: []string{"eagle"}},
		{DraftlessSpec: []string{"ngram", "mtp", "prompt_lookup", "grammar_jump", "x"}},
	} {
		b := bad
		if validatePhaseHints(&b) == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}
