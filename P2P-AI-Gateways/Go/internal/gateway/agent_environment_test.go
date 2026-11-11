package gateway

// agent_environment_test.go -- an agent run that can run code is told where the code runs and whether another
// operating-system environment exists; the `environments` tool says the same (agent_environment.go).

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAgentEventTypesCoverEveryEmit: every event type the gateway emits for an agent run is in the allow-list of the
// event log. A type missing there is dropped silently (appendLocked), which hid run.small_model, tools.shortlisted,
// tool.cleaned and tool.repair until 2026-11-11.
func TestAgentEventTypesCoverEveryEmit(t *testing.T) {
	re := regexp.MustCompile(`agents\.emit\([^,\n]+,\s*"([a-z_.]+)"`)
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source files: %v", err)
	}
	found := 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllSubmatch(src, -1) {
			found++
			if typ := string(m[1]); !agentEventTypes[typ] {
				t.Errorf("%s emits %q, which agentEventTypes does not list: the event would be dropped", f, typ)
			}
		}
	}
	if found < 10 {
		t.Fatalf("the scan found only %d emit calls; the pattern no longer matches the code", found)
	}
}

func TestAgentEnvironmentNote(t *testing.T) {
	if agentEnvironmentNote("", []string{"windows 11 amd64"}) != "" {
		t.Fatal("unknown environment: nothing is claimed")
	}
	one := agentEnvironmentNote("linux debian 12 amd64", nil)
	for _, want := range []string{agentEnvMarker, "execute on linux debian 12 amd64 and nowhere else", "No other operating-system environment is available", "do not claim"} {
		if !strings.Contains(one, want) {
			t.Errorf("single-environment note lacks %q: %s", want, one)
		}
	}
	two := agentEnvironmentNote("linux debian 12 amd64", []string{"linux ubuntu 26.04 amd64", "windows 11 amd64"})
	if !strings.Contains(two, "cannot test on them: linux ubuntu 26.04 amd64; windows 11 amd64.") || strings.Contains(two, "No other") {
		t.Fatalf("multi-environment note: %s", two)
	}
	// The mission's own line counts as a note, so a mission run does not get a second one.
	if !hasEnvironmentNote([]Map{{"role": "user", "content": "task\n" + environmentNote("linux debian 12 amd64", nil)}}) {
		t.Fatal("the mission note was not recognised")
	}
	if hasEnvironmentNote([]Map{{"role": "user", "content": "the environment is nice"}, {"role": "user"}}) {
		t.Fatal("a note was seen where there is none")
	}
	if !runsCode([]workspaceTool{workspaceTools["read_file"], workspaceTools["run_tests"]}) || !runsCode([]workspaceTool{workspaceTools["git_status"]}) ||
		runsCode([]workspaceTool{workspaceTools["read_file"], workspaceTools["write_file"]}) || runsCode(nil) {
		t.Fatal("runsCode")
	}
}

func TestEnvironmentSummary(t *testing.T) {
	none := environmentSummary("", []string{"x"})
	if none["single_environment"] != false || none["current"] != nil || !strings.Contains(none["note"].(string), "not known yet") {
		t.Fatalf("unknown: %v", none)
	}
	one := environmentSummary("linux debian 12 amd64", nil)
	if one["single_environment"] != true || one["current"] != "linux debian 12 amd64" || one["other_environments"] != nil ||
		!strings.Contains(one["note"].(string), "No other operating-system environment is available") {
		t.Fatalf("single: %v", one)
	}
	two := environmentSummary("linux debian 12 amd64", []string{"windows 11 amd64"})
	if two["single_environment"] != false || len(two["other_environments"].([]string)) != 1 || !strings.Contains(two["note"].(string), "current environment only") {
		t.Fatalf("multi: %v", two)
	}
}

// TestAgentRunEnvironmentNote: a run with a tool that runs on the sandbox gets the line in its system note and a
// run.environment event; a run with file tools only does not.
func TestAgentRunEnvironmentNote(t *testing.T) {
	ae, f, _, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	// The sandbox runner of the node that holds the copy reports its image; that is where the code runs.
	here, others := ae.gw.missionEnvironment(pid, TrustPublic)
	if !strings.HasPrefix(here, "linux debian 12 amd64") || len(others) != 0 {
		t.Fatalf("fixture environment: %q %v", here, others)
	}
	sysNote := func(m *scripted) string {
		return m.body(0)["messages"].([]any)[0].(map[string]any)["content"].(string)
	}
	done := func(Map) []Map { return answer("done") }
	m := newScript(f, done)
	id := startRun(t, ae, owner, runBody(pid, "git_status"))
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	note := sysNote(m)
	if !strings.Contains(note, agentEnvMarker+" the commands and tests of this run execute on "+here+" and nowhere else.") ||
		!strings.Contains(note, "No other operating-system environment is available") {
		t.Fatalf("system note: %s", note)
	}
	var ev Map
	for _, e := range openEvents(t, ae, owner, id, "").all(t) {
		if e.typ == "run.environment" {
			ev = e.data
		}
	}
	if ev == nil {
		t.Fatal("no run.environment event")
	}
	if pl, _ := ev["payload"].(map[string]any); pl["environment"] != here || pl["single"] != true || pl["others"] != float64(0) {
		t.Fatalf("run.environment event: %v", ev)
	}

	m = newScript(f, done)
	id = startRun(t, ae, owner, runBody(pid, "read_file"))
	if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	if strings.Contains(sysNote(m), agentEnvMarker) {
		t.Fatalf("a run that cannot run code got the line: %s", sysNote(m))
	}
}
