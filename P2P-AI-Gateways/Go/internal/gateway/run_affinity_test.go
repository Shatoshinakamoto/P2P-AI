// run_affinity_test.go — tests for P11-1 (long prompts count as long context) and P11-2/P11-3 (agent-run node
// affinity and the step's node_changed / prefill_s fields), run_affinity.go and engine_routing.go.
//
// Security checks covered: affinity is ordering only (never adds or drops a node, never crosses a tier), a busy or
// draining node gives no preference (fail-safe), node-reported durations are range-checked (CWE-20), the state map
// is bounded and cleared with the run (CWE-770).
package gateway

import (
	"context"
	"fmt"
	"math"
	"testing"
)

func TestLongPromptCountsAsLongContext(t *testing.T) {
	// P11-1: a prompt past longContextTokens is long context even with the default num_ctx.
	if c := classify(heaviness(requestFeatures{PromptTokens: 100_000})); c != classHeavy {
		t.Fatalf("100k-token prompt should be heavy, got %s", c)
	}
	if c := classify(heaviness(requestFeatures{PromptTokens: 30_000})); c != classNeutral {
		t.Fatalf("30k-token prompt should stay neutral, got %s", c)
	}
	// The boundary: one token below is unchanged from before.
	below := heaviness(requestFeatures{PromptTokens: longContextTokens - 1})
	at := heaviness(requestFeatures{PromptTokens: longContextTokens})
	if at-below < 0.099 {
		t.Fatalf("the long-context term must start at %d tokens: %v -> %v", longContextTokens, below, at)
	}
	// Not counted twice when the request also asks for a large window.
	both := heaviness(requestFeatures{PromptTokens: longContextTokens, ContextTokens: 131072})
	if math.Abs(both-at) > 1e-12 {
		t.Fatalf("long context counted twice: %v vs %v", both, at)
	}
}

// affinityGateway returns a gateway whose registry holds the given nodes (all online), with a fixed clock.
func affinityGateway(t *testing.T, names ...string) (*Gateway, []*Node) {
	t.Helper()
	g := &Gateway{Cfg: DefaultConfig()}
	g.Reg = NewRegistry(g.Cfg.Clusters, 1e9, func() float64 { return 1000 })
	var ns []*Node
	for _, name := range names {
		n := &Node{Name: name, Kind: "gpu", VRAMGB: 20}
		n.SetTrust(TrustTrusted)
		if _, err := g.Reg.Register(n); err != nil {
			t.Fatal(err)
		}
		ns = append(ns, n)
	}
	return g, ns
}

func TestRunAffinityPrefersPreviousNodeWhileFree(t *testing.T) {
	g, ns := affinityGateway(t, "a", "b", "c")
	const id = "run_affinity_test"
	ctx := withRunID(context.Background(), id)
	defer forgetRunRoute(id)

	// No previous step: unchanged.
	if got := fabNames(g.applyRunRoute(ctx, []*Node{ns[0], ns[1], ns[2]}, 10, 0)); got != "a,b,c" {
		t.Fatalf("first step reordered: %s", got)
	}
	noteRunNode(ctx, ns[1], Map{"prompt_eval_duration": float64(2.5e9)})
	if moved, pf := runStepInfo(id); moved || pf != 2.5 {
		t.Fatalf("first record: moved=%v prefill=%v", moved, pf)
	}
	// Next step: b first, nothing dropped.
	if got := fabNames(g.applyRunRoute(ctx, []*Node{ns[0], ns[1], ns[2]}, 10, 0)); got != "b,a,c" {
		t.Fatalf("affinity: %s", got)
	}
	// Busy node (at the in-flight cap): no preference, so the step does not wait for it.
	g.Reg.sched.MaxInflight = 1
	g.Reg.AddInflight(ns[1], 1)
	if got := fabNames(g.applyRunRoute(ctx, []*Node{ns[0], ns[1], ns[2]}, 10, 0)); got != "a,b,c" {
		t.Fatalf("busy node still preferred: %s", got)
	}
	g.Reg.AddInflight(ns[1], -1)
	// Switched off: no preference.
	g.Cfg.RunAffinity = false
	if got := fabNames(g.applyRunRoute(ctx, []*Node{ns[0], ns[1], ns[2]}, 10, 0)); got != "a,b,c" {
		t.Fatalf("off still reorders: %s", got)
	}
	g.Cfg.RunAffinity = true
	// The node left the plan (filtered by trust or licence): nothing is added back.
	if got := fabNames(g.applyRunRoute(ctx, []*Node{ns[0], ns[2]}, 10, 0)); got != "a,c" {
		t.Fatalf("filtered node came back: %s", got)
	}
	// Another call of a different run, or a plain request, is untouched.
	if got := fabNames(g.applyRunRoute(context.Background(), []*Node{ns[0], ns[1]}, 10, 0)); got != "a,b" {
		t.Fatalf("non-run call changed: %s", got)
	}
	// The next step lands elsewhere: node_changed is reported.
	noteRunNode(ctx, ns[2], Map{})
	if moved, pf := runStepInfo(id); !moved || pf != -1 {
		t.Fatalf("move not reported: moved=%v prefill=%v", moved, pf)
	}
	// The run ends: its state is gone.
	forgetRunRoute(id)
	if _, pf := runStepInfo(id); pf != -1 {
		t.Fatal("state kept after the run ended")
	}
}

func TestRunAffinityStaysInsideItsTier(t *testing.T) {
	g := &Gateway{Cfg: DefaultConfig()}
	g.Reg = NewRegistry(g.Cfg.Clusters, 1e9, func() float64 { return 1000 })
	const id = "run_affinity_tier"
	ctx := withRunID(context.Background(), id)
	defer forgetRunRoute(id)
	e, m, a := mk("e", "edge"), mk("m", "mid"), mk("a", "apex")
	m2 := mk("m2", "mid")
	for _, n := range []*Node{e, m, a, m2} {
		n.ID = n.Name
		n.SetTrust(TrustTrusted)
		tier := n.Cluster
		if _, err := g.Reg.Register(n); err != nil {
			t.Fatal(err)
		}
		n.Cluster = tier // Register derives the tier from VRAM; the test pins the tiers it needs
	}
	noteRunNode(ctx, m2, nil)
	// The ladder put edge first: affinity must not lift a mid node above it, only reorder inside mid.
	if got := fabNames(g.applyRunRoute(ctx, []*Node{e, m, m2, a}, 10, 0)); got != "e,m2,m,a" {
		t.Fatalf("crossed a tier: %s", got)
	}
}

func TestRunAffinityHostileDurationsAndBound(t *testing.T) {
	const id = "run_affinity_hostile"
	ctx := withRunID(context.Background(), id)
	defer forgetRunNode(id)
	n := &Node{ID: "n"}
	for _, bad := range []any{math.NaN(), -1.0, 4000e9, "12", nil} {
		noteRunNode(ctx, n, Map{"prompt_eval_duration": bad})
		if _, pf := runStepInfo(id); pf != -1 {
			t.Fatalf("bad duration %v accepted as %v", bad, pf)
		}
	}
	// Bounded: once the map is full, new runs get no entry (and no preference), existing ones still update.
	runNodesMu.Lock()
	saved := runNodes
	runNodes = map[string]runNode{}
	runNodesMu.Unlock()
	defer func() { runNodesMu.Lock(); runNodes = saved; runNodesMu.Unlock() }()
	for i := 0; i < maxRunRoutes; i++ {
		noteRunNode(withRunID(context.Background(), fmt.Sprintf("r%d", i)), n, nil)
	}
	noteRunNode(withRunID(context.Background(), "one_too_many"), n, nil)
	runNodesMu.Lock()
	size := len(runNodes)
	_, extra := runNodes["one_too_many"]
	runNodesMu.Unlock()
	if size != maxRunRoutes || extra {
		t.Fatalf("map not bounded: %d entries, extra=%v", size, extra)
	}
}

func TestRunAffinityConfig(t *testing.T) {
	if !DefaultConfig().RunAffinity {
		t.Fatal("RunAffinity should default to true")
	}
	c, err := ConfigFromEnv(func(k string) string {
		switch k {
		case "GATEWAY_RUN_AFFINITY":
			return "false"
		case "GATEWAY_ADMIN_KEY":
			return "test-admin-key-0123456789"
		}
		return ""
	})
	if err != nil {
		t.Fatal(err)
	}
	if c.RunAffinity {
		t.Fatal("GATEWAY_RUN_AFFINITY=false ignored")
	}
}
