package gateway

// phase_routing_test.go — P11-5 / P11-7: hint parsing (allow-list, hostile input), the in-tier order rules, the
// run's copy-heavy step, and that nothing ever crosses a tier or is dropped.

import (
	"context"
	"reflect"
	"testing"
)

func phaseNames(ns []*Node) []string {
	out := make([]string, len(ns))
	for i, n := range ns {
		out[i] = n.Name
	}
	return out
}

func TestPhaseHintsOfAllowList(t *testing.T) {
	eco, d := phaseHintsOf(Map{"power_mode": "eco", "draftless_spec": []any{"ngram", "eagle", "ngram", 7, "grammar_jump"}})
	if !eco || !reflect.DeepEqual(d, []string{"ngram", "grammar_jump"}) {
		t.Fatalf("%v %v", eco, d)
	}
	for _, caps := range []Map{{"power_mode": "ECO"}, {"power_mode": true}, {"draftless_spec": "ngram"},
		{"draftless_spec": []any{"a", "b", "c", "d", "e", "f", "g", "h", "ngram"}}} {
		if eco, d := phaseHintsOf(caps); eco || len(d) != 0 {
			t.Fatalf("%v gave %v %v", caps, eco, d)
		}
	}
}

func TestPhaseOrderRules(t *testing.T) {
	plain := &Node{Name: "plain", Cluster: "mid"}
	eco := &Node{Name: "eco", Cluster: "mid", PowerEco: true}
	ngram := &Node{Name: "ngram", Cluster: "mid", Draftless: []string{"ngram"}}
	gj := &Node{Name: "gj", Cluster: "mid", Draftless: []string{"grammar_jump"}}
	apex := &Node{Name: "apex", Cluster: "apex", PowerEco: true}
	in := []*Node{plain, eco, ngram, gj, apex}
	cases := []struct {
		need phaseNeed
		want []string
	}{
		{phaseNeed{prompt: 500}, []string{"eco", "plain", "ngram", "gj", "apex"}},                   // decode-heavy: eco first
		{phaseNeed{prompt: 20000}, []string{"plain", "ngram", "gj", "eco", "apex"}},                 // prefill-heavy: eco last
		{phaseNeed{prompt: 4000}, []string{"plain", "eco", "ngram", "gj", "apex"}},                  // middle: unchanged
		{phaseNeed{prompt: 4000, copyHeavy: true}, []string{"ngram", "plain", "eco", "gj", "apex"}}, // copy step: ngram
		{phaseNeed{prompt: 500, tools: true}, []string{"gj", "eco", "plain", "ngram", "apex"}},      // tools: grammar_jump
	}
	for _, c := range cases {
		got := phaseNames(phaseOrder(in, c.need))
		if !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%+v: got %v want %v", c.need, got, c.want)
		}
	}
	if !reflect.DeepEqual(phaseNames(in), []string{"plain", "eco", "ngram", "gj", "apex"}) {
		t.Fatal("phaseOrder must not change its input")
	}
}

func TestPhaseRouteRunCopyHeavyAndOff(t *testing.T) {
	plain := &Node{Name: "plain", Cluster: "mid"}
	ngram := &Node{Name: "ngram", Cluster: "mid", Draftless: []string{"prompt_lookup"}}
	in := []*Node{plain, ngram}
	g := &Gateway{}
	ctx := withRunID(context.Background(), "run-phase-1")
	defer forgetRunLastTool("run-phase-1")
	noteRunLastTool("run-phase-1", "read_file")
	if got := phaseNames(g.phaseRouteRun(ctx, in, 100, 0)); got[0] != "plain" {
		t.Fatalf("phase routing off must not reorder: %v", got)
	}
	g.Cfg.Fabric.PhaseRouting = "on"
	if got := phaseNames(g.phaseRouteRun(ctx, in, 100, 0)); got[0] != "ngram" {
		t.Fatalf("after read_file the drafting node goes first: %v", got)
	}
	noteRunLastTool("run-phase-1", "run_tests")
	if got := phaseNames(g.phaseRouteRun(ctx, in, 100, 0)); got[0] != "plain" {
		t.Fatalf("after run_tests no copy preference: %v", got)
	}
	forgetRunLastTool("run-phase-1")
	runLastToolMu.Lock()
	_, left := runLastTool["run-phase-1"]
	runLastToolMu.Unlock()
	if left {
		t.Fatal("note not dropped")
	}
}

func TestPhaseRoutingConfig(t *testing.T) {
	f := defaultFabric()
	f.PhaseRouting = "maybe"
	if f.validate() == nil {
		t.Fatal("bad GATEWAY_PHASE_ROUTING accepted")
	}
}
