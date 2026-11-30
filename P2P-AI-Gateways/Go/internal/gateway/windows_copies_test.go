package gateway

// windows_copies_test.go -- Windows project copies on request (Windows VM release, part 3c;
// docs/features/volunteer-windows-vm.md): POST .../workspace/sync with {"os": "windows"} places the copy on
// a node whose runner the probe confirmed as Windows, and only there (node_workspace.go startSync); a copy
// asked for without it never goes there; the body is an allow-list. On a Windows copy only run_command and
// the process tools run (node_workspace_sandbox.go windowsSandboxTool), the tool list says so, and bundles
// and agent runs leave the Linux-only tools out. Hostile bodies, a failed or pending probe and the copy's
// refresh after a delta are covered too.

import (
	"strings"
	"testing"
	"time"
)

// windowsWorkspaceRecord is the sandbox record of p2psandbox.exe in the VM behind a node that takes
// snapshots and keeps sessions.
func windowsWorkspaceRecord() Map {
	m := sessionRecord()
	m["version"] = "0.4.0"
	m["platform"] = windowsRecord()
	return m
}

// winCopyNode attaches a node that holds copies and whose runner is Windows: probe jobs get pa's answers,
// tool jobs an honest answer for the copy.
func winCopyNode(t *testing.T, ae *attachEnv, pa probeAnswers) (*fakeNode, *sandboxToolNode) {
	t.Helper()
	f := newFakeNode(t, ae)
	sn := &sandboxToolNode{tn: &toolNode{m: &materializer{f: f}}, f: f}
	sn.reply = func(body Map) Map {
		if strings.HasPrefix(body["job_id"].(string), "probe-") {
			return probeEvidence(body, pa)
		}
		sn.mu.Lock()
		manifest := sn.manifest
		sn.mu.Unlock()
		return honestToolAnswer(body, "Microsoft Windows\r\n", manifest)
	}
	caps := toolCaps(false)
	caps["sandbox"] = windowsWorkspaceRecord()
	f.extraCaps, f.onCmd = caps, sn.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	return f, sn
}

// toolJobs counts the run_job commands a node got for tool calls (not probes).
func toolJobs(sn *sandboxToolNode) int {
	sn.mu.Lock()
	defer sn.mu.Unlock()
	n := 0
	for _, j := range sn.jobs {
		if strings.HasPrefix(j["job_id"].(string), "tool-") {
			n++
		}
	}
	return n
}

// winProject makes a project with one file and returns its owner's key, the key's id and the project id.
func winProject(t *testing.T, ae *attachEnv) (string, string, string) {
	t.Helper()
	owner, ownerID := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Win")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}), 200, "commit")
	return owner, ownerID, pid
}

func syncPath(pid string) string { return "/v1/projects/" + pid + "/workspace/sync" }

func TestWindowsCopyOnRequest(t *testing.T) {
	ae := toolsEnv(t, func(c *Config) { c.Exec, c.AgentRuns = "all", true })
	wf, wsn := winCopyNode(t, ae, winAnswers("Win32NT\r\nX64\r\n"))
	owner, ownerID, pid := winProject(t, ae)
	waitProbesDone(t, ae, ae.userKey(-1), 1)
	// SECURITY: a copy asked for without "os" never goes to the Windows runner, even when it is the only
	// node that could hold it.
	if r := ae.call("POST", syncPath(pid), owner, nil); r.status != 503 || errCode(r) != "no_capacity" {
		t.Fatalf("plain copy with only a Windows node: %d %s", r.status, r.text)
	}
	lf, lm := newSyncNode(t, ae, toolCaps(false)) // a node without a runner

	// SECURITY: the body is an allow-list: unknown fields, other values and other types are 400 and
	// nothing is copied.
	for _, bad := range []any{Map{"os": "linux"}, Map{"os": "Windows"}, Map{"os": 1}, Map{"os": "windows", "peer_id": wf.peer},
		Map{"node": "x"}, []any{"windows"}, "windows"} {
		r := ae.call("POST", syncPath(pid), owner, bad)
		if r.status != 400 || errCode(r) != "invalid_request" {
			t.Fatalf("body %v: %d %s", bad, r.status, r.text)
		}
	}
	big := Map{"os": strings.Repeat("w", 2048)}
	eq(t, ae.call("POST", syncPath(pid), owner, big).status, 413, "a body over 1 KiB")
	eq(t, ae.call("GET", syncPath(pid), owner, nil).json["state"], "none", "nothing copied")

	// With {"os": "windows"}: the Windows copy goes to the Windows node, and the view says so. With no
	// default copy yet, requests that name no "os" mean this copy (resolveLocked).
	r := mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"os": "windows"}), 202, "windows copy")
	eq(t, r.json["peer_id"], wf.peer, "windows copy on the Windows node")
	eq(t, r.json["os"], "windows", "view names the os")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["os"] != "windows" {
		t.Fatalf("windows copy: %v", st)
	}
	wsn.mu.Lock()
	wsn.manifest = ae.gw.attach.wsync.projects[copyKey(pid, syncOSWindows)].Manifest
	wsn.mu.Unlock()
	eq(t, ae.call("POST", syncPath(pid), owner, Map{"os": "windows"}).status, 200, "windows copy already there")

	// On the Windows copy: run_command runs on the Windows runner; Linux-only tools are refused before
	// anything is sent, and the tool list says which ones are there.
	list := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any)
	avail := map[string]bool{}
	for _, x := range list {
		e := x.(map[string]any)
		avail[e["name"].(string)] = e["available"] == true
	}
	if !avail["run_command"] || !avail["read_file"] {
		t.Fatalf("run_command and read_file must be available on a Windows copy: %v", avail)
	}
	for _, n := range []string{"run_tests", "git_status", "git_diff", "lookup_docs"} {
		if avail[n] {
			t.Fatalf("%s must not be available on a Windows copy", n)
		}
	}
	rc := mustStatus(t, ae.call("POST", toolPath(pid, "run_command"), owner,
		Map{"arguments": Map{"argv": []any{"cmd.exe", "/d", "/c", "ver"}}}), 200, "run_command on Windows")
	if !strings.Contains(rc.text, "Microsoft Windows") {
		t.Fatalf("run_command result: %s", rc.text)
	}
	eq(t, toolJobs(wsn), 1, "one tool job on the Windows runner")
	for _, n := range []string{"run_tests", "git_status"} {
		args := Map{}
		if n == "run_tests" {
			args["framework"] = "pytest"
		}
		r := ae.call("POST", toolPath(pid, n), owner, Map{"arguments": args})
		if r.status != 409 || errCode(r) != "tool_unavailable" {
			t.Fatalf("%s on a Windows copy: %d %s", n, r.status, r.text)
		}
	}
	eq(t, toolJobs(wsn), 1, "nothing more sent to the Windows runner")

	// Agent runs on the Windows copy: a Linux-only tool is refused at the start; bundles leave those
	// tools out with the reason not_on_windows and keep Desktop Commander's.
	if r := ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "read_file", "run_tests")); r.status != 409 ||
		errCode(r) != "tool_unavailable" || !strings.Contains(r.text, "Windows") {
		t.Fatalf("run with run_tests on a Windows copy: %d %s", r.status, r.text)
	}
	k := ae.gw.Keys.lookup(ownerID)
	for _, b := range toolBundles {
		_, skipped := ae.gw.bundleTools(b, k, roleOwner, true)
		for _, s := range skipped {
			n := s["tool"].(string)
			if s["reason"] == "not_on_windows" && (windowsSandboxTool(n) || workspaceTools[n].Kind != toolKindSandbox) {
				t.Fatalf("bundle %s: %s left out on Windows but it can run there", b.Name, n)
			}
		}
		if b.Name == "review" && !skippedFor(skipped, "git_diff", "not_on_windows") {
			t.Fatalf("review bundle on Windows keeps git_diff: %v", skipped)
		}
		if b.Name == "desktop-commander" {
			for _, s := range skipped {
				if s["reason"] == "not_on_windows" {
					t.Fatalf("desktop-commander on Windows leaves out %v", s)
				}
			}
		}
	}

	// ADR-035 U1b: a copy without "os" goes to the node with no runner, never the Windows one, and the
	// Windows copy stays where it is: one copy per kind.
	r = mustStatus(t, ae.call("POST", syncPath(pid), owner, nil), 202, "plain copy")
	eq(t, r.json["peer_id"], lf.peer, "plain copy not on Windows")
	if _, has := r.json["os"]; has {
		t.Fatalf("a plain copy names no os: %v", r.json)
	}
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["peer_id"] != lf.peer {
		t.Fatalf("plain copy: %v", st)
	}
	copies := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/copies", owner, nil), 200, "copies").json["data"].([]any)
	if len(copies) != 2 {
		t.Fatalf("want two copies, got %v", copies)
	}
	c0, c1 := copies[0].(map[string]any), copies[1].(map[string]any)
	if c0["kind"] != "default" || c0["peer_id"] != lf.peer || c1["kind"] != "windows" || c1["peer_id"] != wf.peer ||
		c1["state"] != "ready" || c1["runner_os"] != "windows" || c0["behind_main"] != false {
		t.Fatalf("copies: %v", copies)
	}
	ws := mustStatus(t, ae.call("GET", syncPath(pid)+"?os=windows", owner, nil), 200, "windows copy state").json
	eq(t, ws["peer_id"], wf.peer, "windows copy still on the Windows node")
	eq(t, ae.call("GET", syncPath(pid)+"?os=linux", owner, nil).status, 400, "unknown os in a query")
	eq(t, ae.call("POST", syncPath(pid), owner, Map{"os": "windows"}).status, 200, "windows copy not moved")
	// Tool calls name their copy: with "os": "windows" the Windows runner; without it, and with two
	// copies, the call must name one.
	wl := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools?os=windows", owner, nil), 200, "windows list").json["data"].([]any)
	for _, x := range wl {
		if e := x.(map[string]any); e["name"] == "run_command" && e["available"] != true {
			t.Fatalf("run_command missing from the Windows copy's list: %v", e)
		}
	}
	jobs := toolJobs(wsn)
	mustStatus(t, ae.call("POST", toolPath(pid, "run_command"), owner,
		Map{"os": "windows", "arguments": Map{"argv": []any{"cmd.exe", "/d", "/c", "ver"}}}), 200, "run_command on the Windows copy")
	eq(t, toolJobs(wsn), jobs+1, "the call named the Windows copy")
	// ADR-035 U1: with two copies a plain call must name one (os_prefix_required), so it never
	// runs on the wrong OS by accident (tool_names.go).
	if r := ae.call("POST", toolPath(pid, "run_command"), owner, Map{"arguments": Map{"argv": []any{"true"}}}); r.status != 409 ||
		errCode(r) != "os_prefix_required" || !strings.Contains(r.text, "windows.exec.run_command") {
		t.Fatalf("plain run_command with two copies: %d %s", r.status, r.text)
	}
	eq(t, toolJobs(wsn), jobs+1, "nothing sent to Windows for the default copy")
	eq(t, ae.call("POST", toolPath(pid, "read_file"), owner, Map{"os": "macos", "arguments": Map{"path": "a.txt"}}).status, 400, "unknown os on a tool call")

	// SECURITY: deleting the project drops every kind's copy, on each node that holds one (NIST SI-12).
	mustStatus(t, ae.call("DELETE", "/v1/projects/"+pid, owner, nil), 200, "delete project")
	wm := wsn.tn.m
	dropped := func(m *materializer) int {
		m.mu.Lock()
		defer m.mu.Unlock()
		return len(m.drops)
	}
	for end := time.Now().Add(5 * time.Second); (dropped(lm) < 1 || dropped(wm) < 1) && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
	}
	if dropped(lm) != 1 || dropped(wm) != 1 {
		t.Fatalf("drops: default node %d, Windows node %d", dropped(lm), dropped(wm))
	}
	ae.gw.attach.wsync.mu.Lock()
	left := len(ae.gw.attach.wsync.projects)
	ae.gw.attach.wsync.mu.Unlock()
	eq(t, left, 0, "no copy state left")
}

// skippedFor reports whether tool is in skipped with reason.
func skippedFor(skipped []Map, tool, reason string) bool {
	for _, s := range skipped {
		if s["tool"] == tool && s["reason"] == reason {
			return true
		}
	}
	return false
}

func TestWindowsCopyNeedsConfirmedRunner(t *testing.T) {
	// The runner claims amd64 and answers Arm64: the probe fails, so no Windows copy (deny by default,
	// CWE-345), and the answer names the reason.
	ae := toolsEnv(t, func(c *Config) { c.Exec = "all" })
	_, wsn := winCopyNode(t, ae, winAnswers("Win32NT\r\nArm64\r\n"))
	owner, _, pid := winProject(t, ae)
	waitProbesDone(t, ae, ae.userKey(-1), 1)
	r := ae.call("POST", syncPath(pid), owner, Map{"os": "windows"})
	if r.status != 503 || !strings.Contains(r.text, "confirmed Windows") {
		t.Fatalf("windows copy on a failed probe: %d %s", r.status, r.text)
	}
	eq(t, wsn.tn.m.count(), 0, "nothing copied to the unconfirmed runner")
	// No Windows node at all: the same answer.
	ae2 := toolsEnv(t, func(c *Config) { c.Exec = "all" })
	newSyncNode(t, ae2, toolCaps(false))
	owner2, _, pid2 := winProject(t, ae2)
	r = ae2.call("POST", syncPath(pid2), owner2, Map{"os": "windows"})
	if r.status != 503 || !strings.Contains(r.text, "confirmed Windows") {
		t.Fatalf("windows copy with no Windows node: %d %s", r.status, r.text)
	}
}

func TestWindowsCopyStaysOnWindowsAfterDelta(t *testing.T) {
	// A committed delta refreshes the copy to the new version (node_workspace_delta.go); the refresh keeps
	// the copy's system, so a Windows copy stays on the Windows node although a plain node is there.
	ae := toolsEnv(t, func(c *Config) { c.Exec = "all" })
	wf, wsn := winCopyNode(t, ae, winAnswers("Win32NT\r\nX64\r\n"))
	newSyncNode(t, ae, toolCaps(false))
	owner, _, pid := winProject(t, ae)
	waitProbesDone(t, ae, ae.userKey(-1), 1)
	mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"os": "windows"}), 202, "windows copy")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["peer_id"] != wf.peer {
		t.Fatalf("windows copy: %v", st)
	}
	m := wsn.tn.m
	m.setTree(func(tree map[string]string) { tree["a.txt"] = "ALPHA\n" })
	mustStatus(t, ae.call("POST", syncPath(pid)+"/delta", owner, nil), 202, "delta")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "committed" || d["version"] != float64(2) {
		t.Fatalf("delta: %v", d)
	}
	for end := time.Now().Add(5 * time.Second); m.count() < 2 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	st := waitSync(t, ae, owner, pid)
	if st["state"] != "ready" || st["version"] != float64(2) || st["peer_id"] != wf.peer || st["os"] != "windows" {
		t.Fatalf("refreshed copy left Windows: %v", st)
	}
}
