// missions_best_of_n_test.go -- tests of best-of-N attempts for small models (missions_best_of_n.go).
//
// Covers: N applies only to models under 8B with rollback on; a task that did not improve the score gets up to N runs,
// each after a restore of the best state; then the mission plans again as before.
package gateway

import (
	"context"
	"strings"
	"testing"
)

func TestBestOfNOnlyForSmallModels(t *testing.T) {
	g := &Gateway{Cfg: Config{AutopilotRollback: true, AutopilotBestOfN: 3, AutopilotModelSizes: parseModelSizes("small=3,big=70")}}
	if n := g.bestOfN(&mission{Model: "small"}); n != 3 {
		t.Fatalf("small model: %d", n)
	}
	if n := g.bestOfN(&mission{Model: "big"}); n != 1 {
		t.Fatalf("large model: %d", n)
	}
	g.Cfg.AutopilotRollback = false
	if n := g.bestOfN(&mission{Model: "small"}); n != 1 {
		t.Fatalf("without rollback: %d", n)
	}
}

func TestAutopilotBestOfNRetriesTask(t *testing.T) {
	x := apSetup(t)
	x.answerChecks(func() bool { return true }) // the checks keep failing the same way
	x.gw.Cfg.AutopilotModelSizes = parseModelSizes("m=3")
	x.gw.Cfg.AutopilotRollback, x.gw.Cfg.AutopilotBestOfN = true, 3
	s := x.gw.missions
	f := &fakeSnaps{codes: map[string]string{}}
	s.snapTool = f.call
	plans := 0
	s.ask = func(_ context.Context, _ *APIKey, _ Trust, _ string, _ []Map) (string, int, *apiErr) {
		plans++
		return `{"tasks":[{"title":"First try"},{"title":"Second try"}]}`, 10, nil
	}
	id := x.start(t)
	for i := 0; i < 4; i++ {
		runCycleNow(t, x.env, id)
	}
	var titles []string
	for _, st := range x.started {
		titles = append(titles, strings.SplitN(st, "|", 2)[0])
	}
	// Three candidates of the first task, each after a restore of the best state; then a new plan.
	if len(titles) < 4 || titles[0] != "First try" || titles[1] != "First try" || titles[2] != "First try" || plans != 2 {
		t.Fatalf("runs %v, plans %d", titles, plans)
	}
	restores := 0
	for _, c := range f.calls {
		if strings.HasPrefix(c, "workspace_restore:") {
			restores++
		}
	}
	if restores < 2 {
		t.Fatalf("each later candidate starts from the best state: %v", f.calls)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cands := 0
	for _, ev := range s.byID[id].Events {
		if ev.Type == "candidate" {
			cands++
		}
	}
	if cands != 2 {
		t.Fatalf("candidate events: %d", cands)
	}
}
