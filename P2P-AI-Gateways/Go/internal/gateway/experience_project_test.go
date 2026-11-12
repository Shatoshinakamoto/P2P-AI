// experience_project_test.go -- the owner's per-project experience switch (ADR-023 slice S3b, added 2026-11-12).
//
// Purpose: `share_experience: false` on a project (PUT /v1/projects/{id}/experimental) keeps that project's runs out
// of the experience store, so nothing of the project can reach another gateway either (sharing reads only that
// store). These tests drive a real Autopilot mission through the test fakes of missions_autopilot_test.go and count
// the records it leaves. Security checks pinned here: the default stays on (documented), only the owner changes it,
// only a JSON boolean is accepted (CWE-20), switching it keeps the other flags (no accidental opt-in), and an opted
// out project adds neither the run's route/recipe record nor the mission-passed evidence. Dependencies: the standard
// library and the package's test helpers. Nothing leaves the test process.
package gateway

import (
	"os"
	"strings"
	"testing"
)

// apExperience turns the experience store on for an Autopilot test gateway and gives every fake run a small tool
// log (and a copy in the run store), so a finished task yields a route and a recipe record and a passed mission adds
// evidence to the recipe.
func apExperience(t *testing.T, x *apEnv) {
	t.Helper()
	x.gw.Cfg.Experience = true
	if err := x.gw.initExperience(); err != nil || x.gw.experience == nil {
		t.Fatalf("experience store: %v", err)
	}
	s := x.gw.missions
	start := s.startRun
	s.startRun = func(m *mission, key *APIKey, need Trust, title, detail, failText string, level int) (*agentRun, string) {
		r, reason := start(m, key, need, title, detail, failText, level)
		if r != nil {
			log := `{"sequence":1,"type":"tool.completed","payload":{"tool":"read_file"}}` + "\n" +
				`{"sequence":2,"type":"tool.completed","payload":{"tool":"run_tests"}}` + "\n"
			if err := os.WriteFile(x.gw.agents.eventsPath(r.ID), []byte(log), 0o600); err != nil {
				t.Errorf("tool log: %v", err)
			}
			// The mission-passed step looks the run up in the run store; the fake keeps its own copy there too.
			c := *r
			x.gw.agents.mu.Lock()
			x.gw.agents.runs[r.ID] = &c
			x.gw.agents.mu.Unlock()
		}
		return r, reason
	}
}

// completeOne runs one Autopilot mission to completion (cycle 1 fails the check and starts a run, cycle 2 passes).
func completeOne(t *testing.T, x *apEnv) {
	t.Helper()
	failing := true
	x.answerChecks(func() bool { return failing })
	x.script.answers = []string{`{"tasks":[{"title":"Fix the parser","detail":"handle empty input"}]}`}
	id := x.start(t)
	runCycleNow(t, x.env, id)
	failing = false
	runCycleNow(t, x.env, id)
	if m := missionState(t, x.env, x.owner, id); m["state"] != "completed" {
		t.Fatalf("mission did not complete: %v", m)
	}
}

func TestExperienceProjectSwitchAPI(t *testing.T) {
	x := apSetup(t)
	url := "/v1/projects/" + x.pid + "/experimental"
	r := mustStatus(t, x.call("GET", url, x.owner, nil), 200, "get")
	if r.json["share_experience"] != true {
		t.Fatalf("default must be on (documented in section 4.3): %s", r.text)
	}
	mustStatus(t, x.call("PUT", url, x.owner, Map{"share_experience": "false"}), 400, "string is not a boolean")
	mustStatus(t, x.call("PUT", url, x.owner, Map{"share_experience": 0}), 400, "number is not a boolean")
	mustStatus(t, x.call("PUT", url, x.owner, Map{"share_experience": false}), 200, "owner opts out")
	r = mustStatus(t, x.call("GET", url, x.owner, nil), 200, "get after")
	if r.json["share_experience"] != false || r.json["autopilot"] != true || r.json["resource_scope"] != "public" {
		t.Fatalf("opt-out must keep the other flags: %s", r.text)
	}
	// Switching another flag keeps the opt-out.
	mustStatus(t, x.call("PUT", url, x.owner, Map{"resource_scope": "own"}), 200, "scope")
	if r = mustStatus(t, x.call("GET", url, x.owner, nil), 200, "get"); r.json["share_experience"] != false {
		t.Fatalf("scope change undid the opt-out: %s", r.text)
	}
	if !strings.Contains(r.text, `"share_experience":false`) {
		t.Fatalf("view: %s", r.text)
	}
	// The stored form is inverted, so a project without stored flags (or an older file without the field) is on.
	ms := x.gw.missions
	ms.mu.Lock()
	unknown, optedOut := ms.experienceOnLocked("prj_"+randHex(8)), ms.experienceOnLocked(x.pid)
	ms.mu.Unlock()
	if !unknown || optedOut {
		t.Fatalf("experienceOnLocked: no flags = %v (want true), opted out = %v (want false)", unknown, optedOut)
	}
}

func TestExperienceProjectOptOutKeepsRunsOut(t *testing.T) {
	x := apSetup(t)
	apExperience(t, x)
	url := "/v1/projects/" + x.pid + "/experimental"
	mustStatus(t, x.call("PUT", url, x.owner, Map{"share_experience": false}), 200, "opt out")
	completeOne(t, x)
	if recs, total := x.gw.experience.list("", "", 100); total != 0 {
		t.Fatalf("an opted-out project left %d records: %+v", total, recs)
	}

	// Back on: the next mission leaves a route and a recipe, and the passed checks add evidence to the recipe.
	mustStatus(t, x.call("PUT", url, x.owner, Map{"share_experience": true}), 200, "opt in")
	completeOne(t, x)
	recs, total := x.gw.experience.list("", "", 100)
	kinds := map[string]expRecord{}
	for _, r := range recs {
		kinds[r.Kind] = r
	}
	if total != 2 || kinds["route"].Kind == "" || kinds["recipe"].Kind == "" {
		t.Fatalf("records after opt-in: %d %+v", total, recs)
	}
	if kinds["recipe"].Evidence.Passed != 2 {
		t.Fatalf("recipe evidence (run done + mission passed) = %+v", kinds["recipe"].Evidence)
	}
}
