// missions_improve_quality_test.go -- tests of the Auto Improve backlog quality helpers (missions_improve_quality.go).
//
// Covers: the answer schema fits the node's bounds; near-duplicate titles are found and different ideas kept apart;
// a dismissed idea does not come back and is named in the next prompt; the constrained call falls back and records it.
package gateway

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestImproveFormatFitsNodeBounds(t *testing.T) {
	b, err := json.Marshal(improveFormat)
	if err != nil || len(b) > 16<<10 {
		t.Fatalf("schema size %d err %v", len(b), err)
	}
	if d := schemaDepth(improveFormat, 1); d > 8 {
		t.Fatalf("schema depth %d is above the node's bound of 8", d)
	}
	// The words the schema allows are the ones parseProposals accepts.
	items := improveFormat["properties"].(Map)["proposals"].(Map)["items"].(Map)["properties"].(Map)
	for _, k := range items["kind"].(Map)["enum"].([]any) {
		if !propKinds[k.(string)] {
			t.Fatalf("kind %v is not accepted by parseProposals", k)
		}
	}
	for _, k := range items["effort"].(Map)["enum"].([]any) {
		if !propEfforts[k.(string)] {
			t.Fatalf("effort %v is not accepted by parseProposals", k)
		}
	}
}

func TestSimilarTitles(t *testing.T) {
	same := [][2]string{
		{"Add a CLI quick start", "Add CLI quick start guide"},
		{"Add rate limiting to the API", "Rate limit the API"},
		{"Support CI webhooks", "Support a CI webhook"},
	}
	for _, c := range same {
		if !similarTitles(titleWords(c[0]), titleWords(c[1])) {
			t.Errorf("should be the same idea: %q / %q", c[0], c[1])
		}
	}
	different := [][2]string{
		{"Add unit tests for the parser", "Add unit tests for the lexer"},
		{"Add logging", "Add structured logging"},
		{"Support a CI webhook", "Add a CLI quick start"},
		{"Docs", "Docs"}, // one word: left to the exact-title check
	}
	for _, c := range different {
		if similarTitles(titleWords(c[0]), titleWords(c[1])) {
			t.Errorf("should be different ideas: %q / %q", c[0], c[1])
		}
	}
}

func TestDismissedIdeaDoesNotComeBack(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	s := e.gw.missions
	var prompt string
	answers := []string{goodAnswer,
		`{"proposals":[{"title":"Add CLI quick start guide","kind":"feature","rationale":"again","effort":"small"},{"title":"Write a changelog","kind":"feature","rationale":"new","effort":"small"}]}`}
	n := 0
	s.ask = func(_ context.Context, _ *APIKey, _ Trust, _ string, msgs []Map) (string, int, *apiErr) {
		prompt = msgs[1]["content"].(string)
		a := answers[n]
		n++
		return a, 10, nil
	}
	id := startMission(t, e, owner, pid, nil)
	runCycleNow(t, e, id)
	props := mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/proposals", owner, nil), 200, "proposals").json["data"].([]any)
	for _, p := range props {
		pm := p.(map[string]any)
		if pm["title"] == "Add a CLI quick start" {
			mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/proposals/"+pm["id"].(string)+"/dismiss", owner, nil), 200, "dismiss")
		}
	}
	runCycleNow(t, e, id)
	// The second prompt names the rejected idea apart from the others.
	i, j := strings.Index(prompt, "Ideas the owner rejected"), strings.Index(prompt, "Ideas already proposed")
	if i < 0 || j < i || !strings.Contains(prompt[i:j], "Add a CLI quick start") || strings.Contains(prompt[j:], "Add a CLI quick start") {
		t.Fatalf("prompt: %q", prompt)
	}
	// The reworded copy of the dismissed idea is not stored; the new idea is.
	m := missionState(t, e, owner, id)
	if m["proposals_created"] != float64(3) {
		t.Fatalf("want 3 stored proposals: %v", m)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	last := s.byID[id].Events[len(s.byID[id].Events)-1]
	if last.Type != "cycle_done" || !strings.Contains(last.Text, "1 new proposal(s), 1 already known") {
		t.Fatalf("event: %+v", last)
	}
}

func TestImproveFormatFallbackEvent(t *testing.T) {
	e := missionEnv(t, nil)
	owner, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	s := e.gw.missions
	var sent Map
	s.ask = (&missionScript{answers: []string{goodAnswer}, tokens: 10}).ask
	s.askFormat = func(_ context.Context, _ *APIKey, _ Trust, _ string, _ []Map, f Map) (string, int, *apiErr) {
		sent = f
		return "", 0, newErr(502, "upstream rejected request (400)", "upstream_error")
	}
	id := startMission(t, e, owner, pid, nil)
	runCycleNow(t, e, id)
	if _, isSchema := sent["properties"]; !isSchema {
		t.Fatalf("the constrained call must carry the schema: %v", sent)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m, seen := s.byID[id], false
	for _, ev := range m.Events {
		seen = seen || (ev.Type == "proposal_format_fallback" && ev.Text == "upstream_error")
	}
	if !seen || m.Proposed != 2 {
		t.Fatalf("fallback event %v, proposals %d", seen, m.Proposed)
	}
}
