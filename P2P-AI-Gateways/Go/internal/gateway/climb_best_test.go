package gateway

// climb_best_test.go — ADR-052 climb-best: the cost maths, the per-class counts and the run-route wiring.

import (
	"math"
	"net/http/httptest"
	"testing"
)

// resetClimbBest gives a test clean counters and restores the old ones afterwards.
func resetClimbBest(t *testing.T) {
	t.Helper()
	climbBestMu.Lock()
	old := climbBestStats
	climbBestStats = map[string]map[string]*rungCount{}
	climbBestMu.Unlock()
	t.Cleanup(func() { climbBestMu.Lock(); climbBestStats = old; climbBestMu.Unlock() })
}

// The expected-cost formula matches scripts/capacity_model.py climb_cost, and the start choice follows it.
func TestClimbBestMaths(t *testing.T) {
	cost := []float64{1, 4, 16, 64}
	hard := []float64{0.05, 0.15, 0.50, 0.90}
	easy := []float64{0.90, 0.95, 0.97, 0.99}
	// climb_cost(P_HARD, 0, 0) = 1 + .95*4 + .95*.85*16 + .95*.85*.5*64 = 43.56
	if c := climbCostFrom(hard, cost, 0, 0); math.Abs(c-43.56) > 1e-9 {
		t.Fatalf("climb cost %v", c)
	}
	if s := bestStartRung(easy, cost, 4); s != 0 {
		t.Fatalf("easy start %d, want 0", s)
	}
	if s := bestStartRung(hard, cost, 0); s != 0 {
		t.Fatalf("hard start at V=0: %d, want 0 (43.56 < 44.8)", s)
	}
	if s := bestStartRung(hard, cost, 4); s != 1 {
		t.Fatalf("hard start at V=4: %d, want 1 (53.9 < 54.0 < 56.2)", s)
	}
}

// Real results move one class's start and leave the other classes on the prior; counts decay, never clear.
func TestClimbBestCounts(t *testing.T) {
	resetClimbBest(t)
	ladder := []string{"edge", "mid", "apex", "dist"}
	before := climbBestStart("code", ladder)
	for i := 0; i < 200; i++ {
		noteClimbBestOutcome("code", "edge", false)
		noteClimbBestOutcome("code", "mid", false)
	}
	after := climbBestStart("code", ladder)
	if after <= before {
		t.Fatalf("code start %d -> %d: failures on the small rungs must move it up", before, after)
	}
	if got := climbBestStart("docs", ladder); got != before {
		t.Fatalf("docs start %d, want the prior start %d", got, before)
	}
	climbBestMu.Lock()
	climbBestStats["code"]["edge"] = &rungCount{pass: climbBestCountCap - 1, fail: 0}
	climbBestMu.Unlock()
	noteClimbBestOutcome("code", "edge", false)
	climbBestMu.Lock()
	c := *climbBestStats["code"]["edge"]
	climbBestMu.Unlock()
	if c.pass+c.fail >= climbBestCountCap || c.pass == 0 || c.fail != 0.5 {
		t.Fatalf("decay: %+v", c)
	}
	for _, v := range []string{"", "code", " Docs "} {
		if _, ok := parseTaskClass(v); !ok {
			t.Fatalf("%q refused", v)
		}
	}
	for _, v := range []string{"deploy", "code;rm", "any"} {
		if _, ok := parseTaskClass(v); ok {
			t.Fatalf("%q accepted", v)
		}
	}
}

// End to end through the run-route state: start on the best rung, climb on failures, count the solving rung.
func TestClimbBestRunRoute(t *testing.T) {
	resetClimbBest(t)
	tiers := []string{"edge", "mid", "apex"}
	if _, ladder, bounce, msg := parseRunRoute("climb-best:mid,apex", tiers); msg != "" || len(ladder) != 2 || bounce {
		t.Fatalf("parse: %v %v %q", ladder, bounce, msg)
	}
	g := &Gateway{Cfg: Config{}, Reg: &Registry{Clusters: []Cluster{{Name: "edge"}, {Name: "mid"}, {Name: "apex"}}}}
	g.Cfg.Fabric.EngineRouting = "auto"
	bad := httptest.NewRequest("POST", "/v1/agent/runs", nil)
	bad.Header.Set("X-P2P-Route", "climb-best")
	bad.Header.Set("X-P2P-Task-Class", "deploy")
	if e := g.rememberRunRoute("run-best-bad", bad); e == nil || e.status != 400 {
		t.Fatalf("bad class accepted: %v", e)
	}
	req := httptest.NewRequest("POST", "/v1/agent/runs", nil)
	req.Header.Set("X-P2P-Route", "climb-best")
	req.Header.Set("X-P2P-Task-Class", "code")
	const id = "run-best-1"
	defer forgetRunRoute(id)
	if e := g.rememberRunRoute(id, req); e != nil {
		t.Fatalf("remember: %v", e)
	}
	rr := runRouteOf(id)
	if rr == nil || !rr.best || rr.class != "code" || rr.rung != climbBestStart("code", tiers) {
		t.Fatalf("start state: %+v", rr)
	}
	start := rr.rung
	if start < len(tiers)-1 {
		noteRunTestOutcome(id, "run_tests", true)
		if tier, dir := noteRunTestOutcome(id, "run_tests", true); dir != "up" || tier != tiers[start+1] {
			t.Fatalf("climb: %q %q", tier, dir)
		}
	}
	solved := runRouteOf(id).rung
	noteRunTestOutcome(id, "run_tests", false)
	climbBestMu.Lock()
	c := climbBestStats["code"][tiers[solved]]
	climbBestMu.Unlock()
	if c == nil || c.pass != 1 {
		t.Fatalf("solving rung not counted: %+v", c)
	}
}
