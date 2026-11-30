package gateway

// tool_names_test.go -- OS-named workspace tools (ADR-035 U1 with ADR-033 N5, tool_names.go):
// linux.<toolkit>.<tool> and windows.<toolkit>.<tool> run on that copy only and never fall back;
// a missing copy is copy_os_unavailable; with two copies a plain call is os_prefix_required; the
// names are a strict grammar matched against the gateway's own table; GET .../workspace/tools?names=os
// lists each copy tool once per ready copy and the other tools once with the gateway prefix.

import (
	"strings"
	"testing"
	"time"
)

func TestQualifiedToolNames(t *testing.T) {
	rf := workspaceTools["read_file"]
	if got := qualifiedToolName(rf, ""); got != "linux.filesystem.read_file" {
		t.Fatalf("linux name: %s", got)
	}
	if got := qualifiedToolName(rf, syncOSWindows); got != "windows.filesystem.read_file" {
		t.Fatalf("windows name: %s", got)
	}
	// Every tool's OS-named form parses back to it (round trip), and no name is ambiguous.
	seen := map[string]string{}
	for n, tool := range workspaceTools {
		for _, osName := range []string{"", syncOSWindows, syncOSUniversal} {
			q := qualifiedToolName(tool, osName)
			if len(q) > 64 {
				t.Errorf("%s: %q is longer than an MCP tool name may be", n, q)
			}
			back, _, ok := parseQualifiedTool(q)
			if !ok || back.Name != n {
				t.Errorf("%s: %q does not parse back", n, q)
			}
			if prev, dup := seen[q]; dup && prev != n {
				t.Errorf("%q names both %s and %s", q, prev, n)
			}
			seen[q] = n
		}
	}
	// SECURITY: a strict grammar against the gateway's table (CWE-20).
	for _, bad := range []string{
		"linux.fs-workspace.read_file", // registry name instead of the alias
		"gateway.filesystem.read_file", // a copy tool under the gateway prefix
		"linux.web.web_fetch",          // a tool that uses no copy under an OS prefix
		"macos.filesystem.read_file", "Linux.filesystem.read_file", "universal.web.web_fetch",
		"linux.filesystem.no_such_tool", "linux.git.read_file", "linux.filesystem.read_file.x",
		"linux..read_file", ".filesystem.read_file", "linux.filesystem.", "linux.filesystem.read_file ",
		"linux.filesystem.READ_FILE", "linux.filesystem.read-file", "linux.file system.read_file",
	} {
		if _, _, ok := parseQualifiedTool(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestOSNamedToolRouting(t *testing.T) {
	ae := toolsEnv(t, func(c *Config) { c.Exec, c.AgentRuns = "all", true })
	_, wsn := winCopyNode(t, ae, winAnswers("Win32NT\r\nX64\r\n"))
	owner, _, pid := winProject(t, ae)
	waitProbesDone(t, ae, ae.userKey(-1), 1)
	lf, ltn := newToolNode(t, ae, toolCaps(false))
	readArgs := Map{"arguments": Map{"path": "a.txt"}}

	// Only the default copy: plain names work as before; windows. names find no copy.
	mustStatus(t, ae.call("POST", syncPath(pid), owner, nil), 202, "default copy")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["peer_id"] != lf.peer {
		t.Fatalf("default copy: %v", st)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "read_file"), owner, readArgs), 200, "plain read with one copy")
	mustStatus(t, ae.call("POST", toolPath(pid, "linux.filesystem.read_file"), owner, readArgs), 200, "linux read")
	r := ae.call("POST", toolPath(pid, "windows.exec.run_command"), owner, Map{"arguments": Map{"argv": []any{"cmd.exe", "/c", "ver"}}})
	if r.status != 409 || errCode(r) != "copy_os_unavailable" {
		t.Fatalf("windows tool without a Windows copy: %d %s", r.status, r.text)
	}
	eq(t, toolJobs(wsn), 0, "SECURITY: nothing sent to the Windows runner without its copy")

	// Both copies: plain copy tools must name one; prefixed calls go only where they say.
	mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"os": "windows"}), 202, "windows copy")
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		st := mustStatus(t, ae.call("GET", syncPath(pid)+"?os=windows", owner, nil), 200, "windows state").json
		if st["state"] == "ready" {
			break
		}
		if st["state"] != "pending" || time.Now().After(end) {
			t.Fatalf("windows copy: %v", st)
		}
	}
	wsn.mu.Lock()
	wsn.manifest = ae.gw.attach.wsync.projects[copyKey(pid, syncOSWindows)].Manifest
	wsn.mu.Unlock()
	r = ae.call("POST", toolPath(pid, "read_file"), owner, readArgs)
	if r.status != 409 || errCode(r) != "os_prefix_required" ||
		!strings.Contains(r.text, "linux.filesystem.read_file or windows.filesystem.read_file") {
		t.Fatalf("plain read with two copies: %d %s", r.status, r.text)
	}
	// The older "os" field still picks the copy for a plain name.
	jobs := toolJobs(wsn)
	mustStatus(t, ae.call("POST", toolPath(pid, "run_command"), owner,
		Map{"os": "windows", "arguments": Map{"argv": []any{"cmd.exe", "/c", "ver"}}}), 200, "plain name with os")
	eq(t, toolJobs(wsn), jobs+1, "os field went to Windows")
	rc := mustStatus(t, ae.call("POST", toolPath(pid, "windows.exec.run_command"), owner,
		Map{"arguments": Map{"argv": []any{"cmd.exe", "/c", "ver"}}}), 200, "windows.exec.run_command")
	if !strings.Contains(rc.text, "Microsoft Windows") {
		t.Fatalf("windows result: %s", rc.text)
	}
	eq(t, toolJobs(wsn), jobs+2, "prefixed call went to Windows")
	// SECURITY: a linux. call never reaches the Windows runner, even when the Linux copy cannot run it.
	if r := ae.call("POST", toolPath(pid, "linux.exec.run_command"), owner, Map{"arguments": Map{"argv": []any{"true"}}}); r.status == 200 {
		t.Fatalf("run_command on the runner-less Linux copy ran: %s", r.text)
	}
	eq(t, toolJobs(wsn), jobs+2, "linux call not sent to Windows")
	before := ltn.count()
	mustStatus(t, ae.call("POST", toolPath(pid, "linux.filesystem.read_file"), owner, readArgs), 200, "linux read with two copies")
	eq(t, ltn.count(), before+1, "linux read went to the Linux node")
	// A prefixed name and "os" together are refused; so are names the gateway does not have.
	eq(t, ae.call("POST", toolPath(pid, "linux.filesystem.read_file"), owner,
		Map{"os": "windows", "arguments": Map{"path": "a.txt"}}).status, 400, "prefix plus os")
	for _, bad := range []string{"linux.fs-workspace.read_file", "macos.filesystem.read_file", "gateway.filesystem.read_file"} {
		if r := ae.call("POST", toolPath(pid, bad), owner, readArgs); r.status != 404 || errCode(r) != "unknown_tool" {
			t.Fatalf("%s: %d %s", bad, r.status, r.text)
		}
	}

	// The OS-named list: copy tools once per copy, the rest once under gateway.
	l := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools?names=os", owner, nil), 200, "names=os").json
	if c := l["copies"].([]any); len(c) != 2 || c[0].(map[string]any)["os"] != "linux" || c[1].(map[string]any)["os"] != "windows" {
		t.Fatalf("copies: %v", l["copies"])
	}
	names := map[string]map[string]any{}
	for _, x := range l["data"].([]any) {
		e := x.(map[string]any)
		names[e["name"].(string)] = e
	}
	for _, want := range []string{"linux.filesystem.read_file", "windows.filesystem.read_file", "windows.exec.run_command"} {
		if names[want] == nil {
			t.Fatalf("%s missing from the list", want)
		}
	}
	if e := names["windows.exec.run_command"]; e["available"] != true || e["os"] != "windows" || e["tool"] != "run_command" {
		t.Fatalf("windows run_command entry: %v", e)
	}
	if e := names["windows.git.git_status"]; e != nil && e["available"] == true {
		t.Fatalf("git_status offered on Windows: %v", e)
	}
	for n := range names {
		if !strings.HasPrefix(n, "linux.") && !strings.HasPrefix(n, "windows.") && !strings.HasPrefix(n, "gateway.") {
			t.Fatalf("unprefixed name in names=os: %s", n)
		}
	}
	eq(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools?names=all", owner, nil).status, 400, "unknown names value")
	eq(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools?names=os&os=windows", owner, nil).status, 400, "names=os with os")
}
