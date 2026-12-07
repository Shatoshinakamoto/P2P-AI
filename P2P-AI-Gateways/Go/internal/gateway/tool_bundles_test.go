package gateway

// tool_bundles_test.go -- named tool bundles for agent runs (tool_bundles.go).
// SECURITY tests: a bundle never gives a key a tool it could not name itself (switched-off
// toolkits, GATEWAY_EXEC, the editor role), bad names are refused, and the run records what was
// left out.

import (
	"strings"
	"testing"
)

func TestToolBundlesTable(t *testing.T) {
	names := map[string]bool{}
	for _, b := range toolBundles {
		if !bundleNameRe.MatchString(b.Name) || names[b.Name] || b.Version == "" || b.Title == "" || b.Note == "" {
			t.Fatalf("bundle %+v", b)
		}
		names[b.Name] = true
		if len(b.Tools) == 0 || len(b.Tools) > agentMaxRunTools {
			t.Fatalf("bundle %s has %d tools", b.Name, len(b.Tools))
		}
		seen := map[string]bool{}
		for _, n := range b.Tools {
			tool, known := workspaceTools[n]
			if !known || seen[n] || !runToolKindOK(tool.Kind) {
				t.Fatalf("bundle %s: tool %s (known %v, twice %v)", b.Name, n, known, seen[n])
			}
			seen[n] = true
		}
		if got, found := bundleByName(b.Name); !found || got.Name != b.Name {
			t.Fatalf("lookup of %s", b.Name)
		}
	}
	for _, bad := range []string{"", "Dev-Core", "dev core", "../review", strings.Repeat("a", 33), "nope"} {
		if _, found := bundleByName(bad); found {
			t.Fatalf("bundle name %q accepted", bad)
		}
	}
}

// bundleRun starts a run that names a bundle and returns its view and the system note the model got.
func bundleRun(t *testing.T, ae *attachEnv, f *fakeNode, key, pid string, extra Map) (Map, string) {
	t.Helper()
	m := newScript(f, func(Map) []Map { return answer("done") })
	b := runBody(pid)
	for k, v := range extra {
		b[k] = v
	}
	run := waitRun(t, ae, key, startRun(t, ae, key, b))
	if run["state"] != agentCompleted || m.count() != 1 {
		t.Fatalf("run: %v", run)
	}
	msgs, _ := m.body(0)["messages"].([]any)
	first, _ := msgs[0].(map[string]any)
	note, _ := first["content"].(string)
	return run, note
}

func skippedOf(run Map) map[string]string {
	out := map[string]string{}
	bundle, _ := run["bundle"].(map[string]any)
	list, _ := bundle["skipped"].([]any)
	for _, x := range list {
		s := x.(map[string]any)
		out[s["tool"].(string)] = s["reason"].(string)
	}
	return out
}

func TestToolBundleRuns(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { c.Exec = "all" })
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)

	// The owner names review and one more tool: the bundle's usable tools first, then the extra one (review 0.2.0:
	// 16 tools, the two context pool tools are off here, plus stat_file).
	run, note := bundleRun(t, ae, f, owner, pid, Map{"bundle": "review", "tools": []string{"stat_file", "read_file"}})
	tools := run["tools"].([]any)
	if tools[0] != "read_file" || tools[len(tools)-1] != "stat_file" || len(tools) != 15 {
		t.Fatalf("tools: %v", tools)
	}
	bundle := run["bundle"].(map[string]any)
	sk := skippedOf(run)
	// The context pool is off in this gateway, so its two tools are left out (its gate).
	if bundle["name"] != "review" || bundle["version"] != "0.2.0" || len(sk) != 2 ||
		sk["context_search"] != "off_on_gateway" || sk["context_outline"] != "off_on_gateway" {
		t.Fatalf("bundle view: %v", bundle)
	}
	if !strings.Contains(note, "Bundle review:") || strings.Contains(note, "process_start starts") {
		t.Fatalf("system note: %q", note)
	}

	// SECURITY: a viewer naming dev-core gets the read tools only; nothing that writes or runs code.
	run, _ = bundleRun(t, ae, f, viewer, pid, Map{"bundle": "dev-core"})
	sk = skippedOf(run)
	for _, x := range run["tools"].([]any) {
		tool := workspaceTools[x.(string)]
		if tool.Write || tool.Exec || tool.Kind == toolKindSandbox {
			t.Fatalf("viewer got %s", x)
		}
	}
	for _, n := range []string{"write_file", "apply_patch", "run_tests", "run_command", "git_diff", "workspace_snapshot"} {
		if sk[n] != "needs_editor" {
			t.Fatalf("viewer skip of %s: %v", n, sk)
		}
	}

	// Request checks: unknown or malformed names, a tools field that is not a list, too many tools.
	for _, c := range []struct {
		body Map
		code string
	}{
		{Map{"bundle": "nope"}, "unknown_bundle"},
		{Map{"bundle": "Dev-Core"}, "unknown_bundle"},
		{Map{"bundle": 7}, "unknown_bundle"},
		{Map{"bundle": "dev-core", "tools": "read_file"}, "invalid_request"},
		{Map{"bundle": "dev-core", "tools": []string{"stat_file"}}, "invalid_request"}, // 16 + 1
		{Map{"bundle": "review", "tools": []string{"stat_file", "stat_file"}}, "invalid_request"},
	} {
		b := runBody(pid)
		for k, v := range c.body {
			b[k] = v
		}
		r := ae.call("POST", "/v1/agents/runs", owner, b)
		if r.status != 400 || errCode(r) != c.code || strings.Contains(r.text, "<") {
			t.Fatalf("%v: %d %s", c.body, r.status, r.text)
		}
	}
}

func TestToolBundlesFollowGatewayPolicy(t *testing.T) {
	// GATEWAY_EXEC off and shell sessions off: the listing and the runs leave those tools out.
	ae := agentEnv(t, nil)
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	list := mustStatus(t, ae.call("GET", "/v1/agents/bundles", owner, nil), 200, "bundles").json["data"].([]any)
	// Sorted by name: browser, then desktop-commander before dev-core.
	if len(list) != len(toolBundles) || list[0].(map[string]any)["name"] != "browser" || list[1].(map[string]any)["name"] != "desktop-commander" {
		t.Fatalf("bundles: %v", list)
	}
	for _, x := range list {
		b := x.(map[string]any)
		if b["name"] != "dev-services" {
			continue
		}
		sk := skippedOf(Map{"bundle": b})
		if sk["process_start"] != "off_on_gateway" || sk["run_command"] != "exec_not_allowed" || sk["read_file"] != "" {
			t.Fatalf("dev-services listing: %v", b)
		}
	}
	if r := ae.call("POST", "/v1/agents/bundles", owner, Map{}); r.status != 405 {
		t.Fatalf("POST bundles: %d", r.status)
	}
	run, _ := bundleRun(t, ae, f, owner, pid, Map{"bundle": "dev-services"})
	for _, x := range run["tools"].([]any) {
		if tool := workspaceTools[x.(string)]; tool.Exec || tool.Kind == toolKindSandbox {
			t.Fatalf("run got %s with GATEWAY_EXEC off", x)
		}
	}

	// A bundle with no tool this key may use is refused, not started empty.
	setVar(t, &toolBundles, append(append([]toolBundle{}, toolBundles...),
		toolBundle{Name: "only-sessions", Version: "0", Title: "t", Note: "n", Tools: []string{"process_start"}}))
	r := ae.call("POST", "/v1/agents/runs", owner, Map{"project_id": pid, "model": "m", "bundle": "only-sessions",
		"messages": []Map{{"role": "user", "content": "x"}}})
	if r.status != 403 || errCode(r) != "bundle_unavailable" {
		t.Fatalf("empty bundle: %d %s", r.status, r.text)
	}

	// Agent runs off: the listing is off too.
	off := toolsEnv(t, nil)
	k, _ := projectKey(t, off.env)
	if r := off.call("GET", "/v1/agents/bundles", k, nil); r.status != 503 {
		t.Fatalf("bundles with runs off: %d", r.status)
	}
}

func TestToolBundleProcessNote(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { c.Exec, c.ShellSessions = "all", true })
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	run, note := bundleRun(t, ae, f, owner, pid, Map{"bundle": "dev-services"})
	if len(run["tools"].([]any)) != 14 || len(skippedOf(run)) != 0 {
		t.Fatalf("dev-services run: %v", run)
	}
	if !strings.Contains(note, "process_start starts a program") || !strings.Contains(note, "Bundle dev-services:") ||
		!strings.Contains(note, "session_close") {
		t.Fatalf("system note: %q", note)
	}
}

// TestToolBundleDesktopCommander checks the Desktop Commander bundle: with shell sessions and
// GATEWAY_EXEC on, an editor gets all 16 tools and the name map; a viewer gets the read tools only;
// Desktop Commander's own names are not tool names.
func TestToolBundleDesktopCommander(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { c.Exec, c.ShellSessions = "all", true })
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	run, note := bundleRun(t, ae, f, owner, pid, Map{"bundle": "desktop-commander"})
	if len(run["tools"].([]any)) != 16 || len(skippedOf(run)) != 0 {
		t.Fatalf("desktop-commander run: %v", run)
	}
	for _, want := range []string{"Bundle desktop-commander:", "start_process is process_start",
		"edit_block is replace_in_file", "not on anyone's desktop", "process_start starts a program"} {
		if !strings.Contains(note, want) {
			t.Fatalf("system note lacks %q: %q", want, note)
		}
	}

	// SECURITY: a viewer gets reading and searching only; nothing that writes, runs code or starts processes.
	run, _ = bundleRun(t, ae, f, viewer, pid, Map{"bundle": "desktop-commander"})
	got := []string{}
	for _, x := range run["tools"].([]any) {
		got = append(got, x.(string))
	}
	if strings.Join(got, ",") != "read_file,list_files,stat_file,find_files,search_text" {
		t.Fatalf("viewer tools: %v", got)
	}
	sk := skippedOf(run)
	for _, n := range []string{"write_file", "make_directory", "move_path", "replace_in_file", "run_command",
		"process_start", "process_write", "session_close"} {
		if sk[n] != "needs_editor" {
			t.Fatalf("viewer skip of %s: %v", n, sk)
		}
	}

	// SECURITY: the names in the note are text for the model, not aliases (CWE-20).
	b := runBody(pid)
	b["tools"] = []string{"start_process"}
	if r := ae.call("POST", "/v1/agents/runs", owner, b); r.status != 400 || errCode(r) != "unknown_tool" {
		t.Fatalf("Desktop Commander name as a tool: %d %s", r.status, r.text)
	}
}

// TestToolBundleDesktopCommanderSessionsOff checks that without GATEWAY_SHELL_SESSIONS and
// GATEWAY_EXEC the bundle keeps the file tools and leaves every process tool out.
func TestToolBundleDesktopCommanderSessionsOff(t *testing.T) {
	ae := agentEnv(t, nil)
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	run, _ := bundleRun(t, ae, f, owner, pid, Map{"bundle": "desktop-commander"})
	sk := skippedOf(run)
	for _, n := range []string{"process_start", "process_read", "process_write", "process_stop", "process_list", "session_close"} {
		if sk[n] != "off_on_gateway" {
			t.Fatalf("skip of %s with sessions off: %v", n, sk)
		}
	}
	if sk["run_command"] != "exec_not_allowed" || len(run["tools"].([]any)) != 9 {
		t.Fatalf("sessions off: tools %v skipped %v", run["tools"], sk)
	}
}
