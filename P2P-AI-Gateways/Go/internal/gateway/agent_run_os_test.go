package gateway

// agent_run_os_test.go -- the "os" field of POST /v1/agents/runs (agent_runs_api.go runOSFromBody): a run that asks for
// Windows starts only on a project copied into a Windows runner, one that asks for Linux only on a copy elsewhere,
// other values are refused, and the run's view names the system it asked for.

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
		// SECURITY: an allow-list of two exact values (CWE-20).
		{Map{"os": "Windows"}, true, "", 400, "invalid_request"},
		{Map{"os": "macos"}, false, "", 400, "invalid_request"},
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
	plain := startRun(t, ae, owner, runBody(pid, "read_file"))
	if v := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+plain, owner, nil), 200, "get run").json; v["os"] != nil {
		t.Fatalf("a run that names no os shows one: %v", v["os"])
	}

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
	wid := startRun(t, we, wOwner, withOS(wPid, "windows"))
	eq(t, mustStatus(t, we.call("GET", "/v1/agents/runs/"+wid, wOwner, nil), 200, "get run").json["os"], "windows", "run view os")
}
