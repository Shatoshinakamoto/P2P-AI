package gateway

// agent_run_os_test.go -- the "os" field of POST /v1/agents/runs (agent_runs_api.go runOSFromBody): a run that asks for
// Windows starts only on a project copied into a Windows runner, one that asks for Linux only on a copy elsewhere, one
// that asks for macOS runs on that Linux copy as a labelled baseline (told in its system note, shown in its view and
// its events), other values are refused, and the run's view names the system it asked for.

import (
	"strings"
	"testing"
)

func TestRunOSFromBody(t *testing.T) {
	for _, c := range []struct {
		body      Map
		onWindows bool
		want      string
		status    int
		code      string
	}{
		{Map{}, false, "", 0, ""},
		{Map{}, true, "", 0, ""},
		{Map{"os": "windows"}, true, "windows", 0, ""},
		{Map{"os": "linux"}, false, "linux", 0, ""},
		{Map{"os": "windows"}, false, "", 409, "copy_os_mismatch"},
		{Map{"os": "linux"}, true, "", 409, "copy_os_mismatch"},
		// macOS is a Linux baseline: the same copy as "linux", never a Windows one.
		{Map{"os": "macos"}, false, "macos", 0, ""},
		{Map{"os": "macos"}, true, "", 409, "copy_os_mismatch"},
		// SECURITY: an allow-list of three exact values (CWE-20).
		{Map{"os": "Windows"}, true, "", 400, "invalid_request"},
		{Map{"os": "macOS"}, false, "", 400, "invalid_request"},
		{Map{"os": "darwin"}, false, "", 400, "invalid_request"},
		{Map{"os": ""}, false, "", 400, "invalid_request"},
		{Map{"os": 1}, false, "", 400, "invalid_request"},
		{Map{"os": nil}, false, "", 400, "invalid_request"},
	} {
		got, e := runOSFromBody(c.body, c.onWindows)
		switch {
		case c.status == 0 && (e != nil || got != c.want):
			t.Fatalf("%v on windows=%v: %q %v", c.body, c.onWindows, got, e)
		case c.status != 0 && (e == nil || e.status != c.status || e.code != c.code):
			t.Fatalf("%v on windows=%v: want %d %s, got %q %+v", c.body, c.onWindows, c.status, c.code, got, e)
		}
	}
}

func TestAgentRunOSOnCopies(t *testing.T) {
	withOS := func(pid, os string) Map {
		b := runBody(pid, "read_file")
		b["os"] = os
		return b
	}
	// A Linux copy: "windows" is refused with the request that moves the copy; "linux" starts and is shown.
	ae, _, _, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	r := ae.call("POST", "/v1/agents/runs", owner, withOS(pid, "windows"))
	if r.status != 409 || errCode(r) != "copy_os_mismatch" || !strings.Contains(r.text, "workspace/sync") {
		t.Fatalf("windows run on a Linux copy: %d %s", r.status, r.text)
	}
	if r := ae.call("POST", "/v1/agents/runs", owner, withOS(pid, "solaris")); r.status != 400 {
		t.Fatalf("unknown os: %d %s", r.status, r.text)
	}
	id := startRun(t, ae, owner, withOS(pid, "linux"))
	eq(t, mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id, owner, nil), 200, "get run").json["os"], "linux", "run view os")
	if v := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id, owner, nil), 200, "get run").json; v["os_baseline"] != nil {
		t.Fatalf("a linux run shows a baseline: %v", v["os_baseline"])
	}
	plain := startRun(t, ae, owner, runBody(pid, "read_file"))
	if v := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+plain, owner, nil), 200, "get run").json; v["os"] != nil || v["os_baseline"] != nil {
		t.Fatalf("a run that names no os shows one: %v %v", v["os"], v["os_baseline"])
	}
	// "macos" on this Linux copy: TestAgentRunMacOSBaselineNote (it waits for each run, so the key's run limit holds).

	// A Windows copy: "windows" starts and is shown; "linux" is refused.
	we := toolsEnv(t, func(c *Config) { c.Exec, c.AgentRuns = "all", true })
	winCopyNode(t, we, winAnswers("Win32NT\r\nX64\r\n"))
	wOwner, _, wPid := winProject(t, we)
	waitProbesDone(t, we, we.userKey(-1), 1)
	mustStatus(t, we.call("POST", syncPath(wPid), wOwner, Map{"os": "windows"}), 202, "windows copy")
	waitSync(t, we, wOwner, wPid)
	r = we.call("POST", "/v1/agents/runs", wOwner, withOS(wPid, "linux"))
	if r.status != 409 || errCode(r) != "copy_os_mismatch" || !strings.Contains(r.text, "Windows runner") {
		t.Fatalf("linux run on a Windows copy: %d %s", r.status, r.text)
	}
	r = we.call("POST", "/v1/agents/runs", wOwner, withOS(wPid, "macos"))
	if r.status != 409 || errCode(r) != "copy_os_mismatch" || !strings.Contains(r.text, "baseline") {
		t.Fatalf("macos run on a Windows copy: %d %s", r.status, r.text)
	}
	wid := startRun(t, we, wOwner, withOS(wPid, "windows"))
	eq(t, mustStatus(t, we.call("GET", "/v1/agents/runs/"+wid, wOwner, nil), 200, "get run").json["os"], "windows", "run view os")
}

// TestAgentRunMacOSBaselineNote: a macOS run is told that it is a Linux baseline, in the system note of a run with
// tools (after the environment line) and as its own system message without tools, and records run.os_baseline. A
// Linux run gets neither.
func TestAgentRunMacOSBaselineNote(t *testing.T) {
	ae, f, _, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	sysNote := func(m *scripted) string {
		return m.body(0)["messages"].([]any)[0].(map[string]any)["content"].(string)
	}
	done := func(Map) []Map { return answer("done") }
	withOS := func(os string, tools ...string) Map {
		b := runBody(pid, tools...)
		b["os"] = os
		return b
	}
	for _, c := range []struct {
		name  string
		body  Map
		note  bool
		event bool
	}{
		{"macos with a sandbox tool", withOS("macos", "git_status"), true, true},
		{"macos without tools", withOS("macos"), true, true},
		{"linux with a sandbox tool", withOS("linux", "git_status"), false, false},
	} {
		m := newScript(f, done)
		id := startRun(t, ae, owner, c.body)
		run := waitRun(t, ae, owner, id)
		if run["state"] != agentCompleted {
			t.Fatalf("%s: run %v", c.name, run)
		}
		// The view of a macOS run says it was tested on Linux, not on macOS; a Linux run shows no baseline.
		if b, _ := run["os_baseline"].(map[string]any); c.note && (b["tested_on"] != "linux" || b["requested"] != "macos" ||
			b["requested_os_tested"] != false || b["reason"] != "no_macos_environment") {
			t.Fatalf("%s: run view baseline: %v", c.name, run["os_baseline"])
		} else if !c.note && run["os_baseline"] != nil {
			t.Fatalf("%s: a linux run shows a baseline: %v", c.name, run["os_baseline"])
		}
		note := sysNote(m)
		if got := strings.Contains(note, agentMacOSNote); got != c.note {
			t.Fatalf("%s: macOS line in the system note = %v: %s", c.name, got, note)
		}
		if c.note && strings.Contains(c.name, "sandbox") && !strings.Contains(note, agentEnvMarker) {
			t.Fatalf("%s: the environment line is missing: %s", c.name, note)
		}
		var ev Map
		for _, e := range openEvents(t, ae, owner, id, "").all(t) {
			if e.typ == "run.os_baseline" {
				ev = e.data
			}
		}
		if (ev != nil) != c.event {
			t.Fatalf("%s: run.os_baseline event = %v", c.name, ev)
		}
		if ev != nil {
			if pl, _ := ev["payload"].(map[string]any); pl["requested"] != "macos" || pl["tested_on"] != "linux" {
				t.Fatalf("%s: run.os_baseline payload: %v", c.name, ev)
			}
		}
	}
}
