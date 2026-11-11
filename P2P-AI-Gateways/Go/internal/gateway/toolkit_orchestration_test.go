package gateway

// toolkit_orchestration_test.go -- tests of context_symbols, the orchestration `environments`
// tool, the OS-environment note and the tool-call statistics (tool_stats.go).

import (
	"strings"
	"testing"
)

func TestContextSymbolsAndToolStats(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c); c.MCPEndpoint = true })
	newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	mustStatus(t, commitTo(ae.env, owner, pid, 1,
		Map{"path": "pkg/auth.go", "file_id": simpleUpload(t, ae.env, owner, "auth.go", []byte(poolFiles["pkg/auth.go"]))},
		Map{"path": "pkg/store.go", "file_id": simpleUpload(t, ae.env, owner, "store.go", []byte(poolFiles["pkg/store.go"]))}), 200, "commit")
	buildPool(t, ae.env, owner, pid)

	// Through the project tool route (no model needed).
	run := func(args Map) resp {
		return ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/context_symbols", viewer, Map{"arguments": args})
	}
	r := mustStatus(t, run(Map{"name": "authenticate"}), 200, "symbols")
	if !strings.Contains(r.text, `"path":"pkg/auth.go"`) || !strings.Contains(r.text, `"name":"Authenticate"`) || !strings.Contains(r.text, `"untrusted":true`) {
		t.Fatalf("symbols: %s", r.text)
	}
	if r := run(Map{"name": "Save", "kind": "nonexistent"}); strings.Contains(r.text, "SaveRecord") {
		t.Fatalf("kind filter ignored: %s", r.text)
	}
	if r := run(Map{"name": "authenticate", "exact": true, "path_prefix": "pkg/store.go"}); strings.Contains(r.text, "Authenticate") {
		t.Fatalf("prefix ignored: %s", r.text)
	}
	for name, a := range map[string]Map{"no name": {}, "long name": {"name": strings.Repeat("a", 129)}, "bad max": {"name": "x", "max_results": 99.0}, "bad exact": {"name": "x", "exact": "yes"}} {
		if r := run(a); !strings.Contains(r.text, "invalid_argument") && r.status < 400 {
			t.Errorf("%s accepted: %d %s", name, r.status, r.text)
		}
	}

	// The statistics saw the calls and hold no arguments or results.
	st := mustStatus(t, ae.call("GET", "/v1/toolkits/stats", adminKey, nil), 200, "stats")
	var found map[string]any
	for _, x := range st.json["tools"].([]any) {
		if x.(map[string]any)["tool"] == "context_symbols" {
			found = x.(map[string]any)
		}
	}
	if found == nil || found["calls"].(float64) < 4 || found["toolkit"] != "context-pool" {
		t.Fatalf("stats: %s", st.text)
	}
	if strings.Contains(st.text, "Authenticate") || strings.Contains(st.text, pid) {
		t.Fatal("statistics hold project data")
	}
	if len(st.json["recent"].([]any)) == 0 {
		t.Fatal("no recent calls")
	}
	// Admin only.
	if r := ae.call("GET", "/v1/toolkits/stats", viewer, nil); r.status != 403 && r.status != 401 {
		t.Fatalf("stats for a non-admin key: %d", r.status)
	}
}

func TestOrchestrationEnvironments(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c); c.MCPEndpoint = true; c.OrchestrationTools = true })
	// A node that reports a capability record with two toolkits and languages.
	plat := samplePlatform()
	plat["mcp_toolkits"] = []any{Map{"name": "fs-workspace", "version": "1.2.0"}, Map{"name": "git", "version": "0.1.0"}}
	f, _ := newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	f.sendCapsWithPlatform(plat)

	m := newScript(f, callTools(toolCallOf("environments", Map{})))
	id := startRun(t, ae, viewer, runBody(pid, "environments"))
	if run := waitRun(t, ae, viewer, id); run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	msgs := m.body(1)["messages"].([]any)
	last := msgs[len(msgs)-1].(map[string]any)
	content, _ := last["content"].(string)
	for _, want := range []string{"linux debian 12 amd64", "p2p-node:go-dev-debian12", "python 3.13.1", "fs-workspace 1.2.0", `"untrusted":true`} {
		if !strings.Contains(content, want) {
			t.Errorf("environments answer lacks %q: %s", want, content)
		}
	}
	if strings.Contains(content, "docker-live-node") || strings.Contains(content, f.peer) {
		t.Fatalf("a node name or peer id was shown: %s", content)
	}
	// The answer says which environment is the project's own and that it is the only one (agent_environment.go).
	for _, want := range []string{`"single_environment":true`, `"current":"linux debian 12 amd64 (image p2p-node:go-dev-debian12)"`, "No other operating-system environment is available"} {
		if !strings.Contains(content, want) {
			t.Errorf("environments answer lacks %q: %s", want, content)
		}
	}
	// The system note tells the model about OS environments.
	sys := msgs[0].(map[string]any)["content"].(string)
	if !strings.Contains(sys, "environments tool") {
		t.Fatalf("system note: %s", sys)
	}
}

func TestOrchestrationOffByDefault(t *testing.T) {
	ae := agentEnv(t, nil)
	newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	if r := ae.call("POST", "/v1/agents/runs", viewer, runBody(pid, "environments")); r.status != 400 || errCode(r) != "unknown_tool" {
		t.Fatalf("run with a switched-off tool: %d %s", r.status, r.text)
	}
	if r := ae.call("GET", "/v1/toolkits", viewer, nil); strings.Contains(r.text, "orchestration") {
		t.Fatal("a switched-off toolkit is listed")
	}
}

// context_imports lists a file's imports; context_symbols with kind import finds the importers;
// the outline keeps to definitions.
func TestContextImports(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c) })
	newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	src := "package pkg\n\nimport \"fmt\"\n\nimport (\n\t\"os\"\n\tlog \"log/slog\"\n)\n\nvar s = \"not/an/import\"\n\nfunc Run() { fmt.Println(os.Args, log.Default()) }\n"
	py := "import json\nfrom a.b import c\n\ndef f():\n    pass\n"
	mustStatus(t, commitTo(ae.env, owner, pid, 1,
		Map{"path": "pkg/run.go", "file_id": simpleUpload(t, ae.env, owner, "run.go", []byte(src))},
		Map{"path": "tool.py", "file_id": simpleUpload(t, ae.env, owner, "tool.py", []byte(py))}), 200, "commit")
	buildPool(t, ae.env, owner, pid)
	call := func(tool string, args Map) resp {
		return ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/"+tool, viewer, Map{"arguments": args})
	}
	r := mustStatus(t, call("context_imports", Map{"path": "pkg/run.go"}), 200, "imports")
	for _, want := range []string{`"fmt"`, `"os"`, `"log/slog"`} {
		if !strings.Contains(r.text, want) {
			t.Errorf("missing %s: %s", want, r.text)
		}
	}
	if strings.Contains(r.text, "not/an/import") {
		t.Errorf("a string outside an import block was listed: %s", r.text)
	}
	if r := mustStatus(t, call("context_imports", Map{"path": "tool.py"}), 200, "py"); !strings.Contains(r.text, `"a.b"`) || !strings.Contains(r.text, `"json"`) {
		t.Errorf("python imports: %s", r.text)
	}
	if r := call("context_symbols", Map{"name": "log/slog", "kind": "import"}); !strings.Contains(r.text, "pkg/run.go") {
		t.Errorf("importers: %s", r.text)
	}
	if r := mustStatus(t, call("context_outline", Map{"path": "pkg/run.go"}), 200, "outline"); strings.Contains(r.text, `"import"`) || !strings.Contains(r.text, "Run") {
		t.Errorf("outline: %s", r.text)
	}
	for _, a := range []Map{{}, {"path": "nope.go"}, {"path": "pkg"}} {
		if r := call("context_imports", a); !strings.Contains(r.text, "invalid_argument") && !strings.Contains(r.text, "not_found") && r.status < 400 {
			t.Errorf("%v accepted: %s", a, r.text)
		}
	}
}

// context_tasks lists TODO-style markers; the outline does not show them.
func TestContextTasks(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c) })
	newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	src := "package pkg\n\n// TODO: rotate the signing key\nfunc A() {}\n\nvar s = \"TODO not a comment\"\n\n/* FIXME(bob) handle EOF */\nfunc B() {}\n"
	mustStatus(t, commitTo(ae.env, owner, pid, 1,
		Map{"path": "pkg/a.go", "file_id": simpleUpload(t, ae.env, owner, "a.go", []byte(src))},
		Map{"path": "other/b.py", "file_id": simpleUpload(t, ae.env, owner, "b.py", []byte("# HACK: temporary\nx = 1\n"))}), 200, "commit")
	buildPool(t, ae.env, owner, pid)
	call := func(tool string, args Map) resp {
		return ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/"+tool, viewer, Map{"arguments": args})
	}
	r := mustStatus(t, call("context_tasks", Map{}), 200, "tasks")
	for _, want := range []string{"TODO: rotate the signing key", "handle EOF", "HACK: temporary", `"untrusted":true`} {
		if !strings.Contains(r.text, want) {
			t.Errorf("missing %q: %s", want, r.text)
		}
	}
	if strings.Contains(r.text, "not a comment") {
		t.Errorf("a string literal was listed: %s", r.text)
	}
	if r := mustStatus(t, call("context_tasks", Map{"path_prefix": "other"}), 200, "prefix"); strings.Contains(r.text, "rotate") || !strings.Contains(r.text, "HACK") {
		t.Errorf("prefix: %s", r.text)
	}
	if r := mustStatus(t, call("context_outline", Map{"path": "pkg/a.go"}), 200, "outline"); strings.Contains(r.text, "todo") {
		t.Errorf("outline shows markers: %s", r.text)
	}
	if r := call("context_tasks", Map{"max_results": 99.0}); !strings.Contains(r.text, "invalid_argument") && r.status < 400 {
		t.Errorf("bad max accepted: %s", r.text)
	}
}

// suggest_tools ranks the offered tools by word match, leaves out what the caller cannot use,
// and rejects bad input.
func TestOrchestrationSuggestTools(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c); c.OrchestrationTools = true })
	newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	call := func(args Map) resp {
		return ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/suggest_tools", owner, Map{"arguments": args})
	}
	r := mustStatus(t, call(Map{"task": "find where the function Authenticate is defined"}), 200, "suggest")
	if !strings.Contains(r.text, "context_symbols") || !strings.Contains(r.text, `"untrusted":true`) {
		t.Fatalf("suggestions: %s", r.text)
	}
	// SECURITY: GATEWAY_EXEC is off, so sandbox tools are not suggested.
	if r := mustStatus(t, call(Map{"task": "run the tests and show git status"}), 200, "exec"); strings.Contains(r.text, "run_tests") || strings.Contains(r.text, "git_status") {
		t.Fatalf("sandbox tools suggested without GATEWAY_EXEC: %s", r.text)
	}
	if r := mustStatus(t, call(Map{"task": "zzzz qqqq"}), 200, "none"); !strings.Contains(r.text, `"suggestions":[]`) {
		t.Fatalf("expected no suggestions: %s", r.text)
	}
	for name, a := range map[string]Map{"missing": {}, "empty": {"task": " "}, "long": {"task": strings.Repeat("a", 501)}, "number": {"task": 5.0}, "filler": {"task": "the and for"}} {
		if r := call(a); !strings.Contains(r.text, "invalid_argument") && r.status < 400 {
			t.Errorf("%s accepted: %s", name, r.text)
		}
	}
}
