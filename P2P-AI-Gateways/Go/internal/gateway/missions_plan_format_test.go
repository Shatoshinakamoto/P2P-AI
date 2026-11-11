// missions_plan_format_test.go -- tests of the constrained plan call (missions_plan_format.go).
//
// Covers: the schema is sent when the setting is on and not when it is off; a failed constrained call is retried once
// without the schema and recorded; final errors are not retried; the schema fits the node's bounds (16 KiB, depth 8)
// and matches what parseTasks reads. Uses the Autopilot test harness (missions_autopilot_test.go); no network.
package gateway

import (
	"context"
	"encoding/json"
	"testing"
)

// schemaDepth mirrors the node's jsonDepth (P2P-AI-Nodes/Go/internal/node/ollama.go): the root object is depth 1.
func schemaDepth(v any, d int) int {
	deep := d
	switch t := v.(type) {
	case Map:
		for _, c := range t {
			if x := schemaDepth(c, d+1); x > deep {
				deep = x
			}
		}
	case []any:
		for _, c := range t {
			if x := schemaDepth(c, d+1); x > deep {
				deep = x
			}
		}
	}
	return deep
}

func TestPlanFormatFitsNodeBounds(t *testing.T) {
	b, err := json.Marshal(planFormat)
	if err != nil || len(b) > 16<<10 {
		t.Fatalf("schema size %d err %v", len(b), err)
	}
	if d := schemaDepth(planFormat, 1); d > 8 {
		t.Fatalf("schema depth %d is above the node's bound of 8", d)
	}
	// An answer of exactly the schema's shape is a valid plan for parseTasks.
	if tasks, code := parseTasks(`{"tasks":[{"title":"Fix add","detail":"in calc.py"}]}`); code != "" || len(tasks) != 1 {
		t.Fatalf("parseTasks: %v %q", tasks, code)
	}
}

func TestAskPlanSendsFormatAndFallsBack(t *testing.T) {
	x := apSetup(t)
	s := x.gw.missions
	plain, formatted := 0, 0
	var got Map
	fail := ""
	s.ask = func(_ context.Context, _ *APIKey, _ Trust, _ string, _ []Map) (string, int, *apiErr) {
		plain++
		return `{"tasks":[{"title":"Plain"}]}`, 7, nil
	}
	s.askFormat = func(_ context.Context, _ *APIKey, _ Trust, _ string, _ []Map, f Map) (string, int, *apiErr) {
		formatted++
		got = f
		if fail != "" {
			return "", 3, newErr(502, "x", fail)
		}
		return `{"tasks":[{"title":"Shaped"}]}`, 5, nil
	}
	ctx := context.Background()

	// On: the schema goes out, no second call.
	x.gw.Cfg.AutopilotPlanFormat = true
	text, tk, fell, e := s.askPlan(ctx, nil, TrustPublic, "m", nil)
	if e != nil || fell != "" || tk != 5 || formatted != 1 || plain != 0 || got["type"] != "object" || text == "" {
		t.Fatalf("on: %q %d %q %v formatted=%d plain=%d", text, tk, fell, e, formatted, plain)
	}
	// A rejected constrained call: one plain call, both token counts, the code reported.
	fail = "upstream_error"
	text, tk, fell, e = s.askPlan(ctx, nil, TrustPublic, "m", nil)
	if e != nil || fell != "upstream_error" || tk != 10 || plain != 1 || text != `{"tasks":[{"title":"Plain"}]}` {
		t.Fatalf("fallback: %q %d %q %v plain=%d", text, tk, fell, e, plain)
	}
	// Final errors are not asked again.
	for _, code := range []string{"model_not_found", "no_capacity", "no_eligible_node", "client_closed"} {
		fail = code
		if _, _, fell, e = s.askPlan(ctx, nil, TrustPublic, "m", nil); e == nil || e.code != code || fell != "" || plain != 1 {
			t.Fatalf("%s: fell=%q e=%v plain=%d", code, fell, e, plain)
		}
	}
	// Off: only the plain call.
	x.gw.Cfg.AutopilotPlanFormat = false
	before := formatted
	if _, _, fell, e = s.askPlan(ctx, nil, TrustPublic, "m", nil); e != nil || fell != "" || formatted != before || plain != 2 {
		t.Fatalf("off: fell=%q e=%v formatted=%d plain=%d", fell, e, formatted, plain)
	}
}

// A mission whose constrained plan call fails still gets its plan, and the event log says what happened.
func TestAutopilotPlanFormatFallbackEvent(t *testing.T) {
	x := apSetup(t)
	x.answerChecks(func() bool { return true })
	s := x.gw.missions
	x.gw.Cfg.AutopilotPlanFormat = true
	s.ask = func(_ context.Context, _ *APIKey, _ Trust, _ string, _ []Map) (string, int, *apiErr) {
		return `{"tasks":[{"title":"Work on it"}]}`, 10, nil
	}
	s.askFormat = func(_ context.Context, _ *APIKey, _ Trust, _ string, _ []Map, _ Map) (string, int, *apiErr) {
		return "", 0, newErr(502, "upstream rejected request (400)", "upstream_error")
	}
	id := x.start(t)
	runCycleNow(t, x.env, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.byID[id]
	seen := false
	for _, ev := range m.Events {
		if ev.Type == "plan_format_fallback" && ev.Text == "upstream_error" {
			seen = true
		}
	}
	if !seen || len(m.Tasks) != 1 {
		t.Fatalf("fallback event %v, tasks %d", seen, len(m.Tasks))
	}
}
