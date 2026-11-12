package gateway

// node_workspace_tools_documents_test.go covers the gateway side of the fs-workspace 1.1.0
// tools (find_files, file_info, extract_text; MASTER-TODO section 4, slice H2; guide
// docs/features/text-extraction-and-search.md): their path checks, a node that still runs
// toolkit 1.0.0 (the tools are listed as unavailable and calls never reach it), and the
// size caps agent runs put on them.

import (
	"testing"
)

func TestWorkspaceToolsDocumentTools(t *testing.T) {
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)

	// Read tools: a viewer may run them; the node gets the arguments unchanged.
	for _, c := range []struct {
		tool string
		args Map
	}{
		{"find_files", Map{"pattern": "**/*.docx", "path": ""}},
		{"find_files", Map{"pattern": "*.md"}},
		{"file_info", Map{"path": "a.txt"}},
		{"extract_text", Map{"path": "docs/report.docx", "offset": float64(10), "max_chars": float64(500)}},
	} {
		r := mustStatus(t, ae.call("POST", toolPath(pid, c.tool), viewer, Map{"arguments": c.args}), 200, c.tool)
		if r.json["tool"] != c.tool || r.json["untrusted"] != true {
			t.Fatalf("%s: %s", c.tool, r.text)
		}
		if got := tn.last(); got["tool"] != c.tool || len(got["arguments"].(map[string]any)) != len(c.args) {
			t.Fatalf("%s command: %v", c.tool, got)
		}
	}
	sent := tn.count()
	// SECURITY: the gateway's own path checks run before the node sees a call (CWE-22):
	// traversal, absolute and backslash paths, and the workspace root where a file is needed.
	for _, c := range []struct {
		tool string
		args Map
	}{
		{"find_files", Map{"pattern": "*", "path": "../x"}},
		{"find_files", Map{"pattern": "*", "path": "/etc"}},
		{"file_info", Map{"path": ""}},
		{"file_info", Map{"path": "a\\b"}},
		{"extract_text", Map{"path": ""}},
		{"extract_text", Map{"path": "docs/../../x"}},
		{"extract_text", Map{"path": 7}},
	} {
		if r := mustStatus(t, ae.call("POST", toolPath(pid, c.tool), viewer, Map{"arguments": c.args}), 400, c.tool); errCode(r) != "invalid_request" {
			t.Fatalf("%s %v: %s", c.tool, c.args, r.text)
		}
	}
	if tn.count() != sent {
		t.Fatalf("refused calls reached the node: %d", tn.count()-sent)
	}
}

// TestWorkspaceToolsOlderToolkit: a node that still runs fs-workspace 1.0.0 does not offer
// the tools added later (1.1.0 documents, 1.3.0 snapshots, 1.4.0 workspace_diff). The list marks them unavailable and a call gets 409 tool_unavailable
// without reaching the node; the older tools keep working.
func TestWorkspaceToolsOlderToolkit(t *testing.T) {
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCapsOf("1.0.0", fsWorkspace10Tools, false))
	owner, _, pid := copiedProject(t, ae)
	added := map[string]bool{}
	for _, n := range append(append(append([]string{}, fsWorkspace11Added...), fsWorkspace13Added...), fsWorkspace14Added...) {
		added[n] = true
	}
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any) {
		e := x.(map[string]any)
		if e["kind"] == toolKindSandbox {
			continue // sandbox tools depend on the node's runner, not on the fs-workspace version
		}
		if e["available"] == added[e["name"].(string)] {
			t.Fatalf("entry on a 1.0.0 node: %v", e)
		}
	}
	for _, n := range fsWorkspace11Added {
		if r := mustStatus(t, ae.call("POST", toolPath(pid, n), owner, Map{"arguments": Map{"path": "a.txt", "pattern": "*"}}), 409, n); errCode(r) != "tool_unavailable" {
			t.Fatalf("%s on a 1.0.0 node: %s", n, r.text)
		}
	}
	if tn.count() != 0 {
		t.Fatalf("calls to tools the node lacks reached it: %d", tn.count())
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "read_file"), owner, Map{"arguments": Map{"path": "a.txt"}}), 200, "read on a 1.0.0 node")
}

// TestAgentReadCapsDocumentTools: agent runs lower the size arguments of the new read tools,
// so one result fits agentMaxToolResultBytes; smaller values and non-numbers stay as given.
func TestAgentReadCapsDocumentTools(t *testing.T) {
	tools := builtinWorkspaceTools()
	for _, c := range []struct {
		tool, arg string
		in        any
		want      any
	}{
		{"extract_text", "max_chars", nil, float64(12000)},
		{"extract_text", "max_chars", float64(262144), float64(12000)},
		{"extract_text", "max_chars", float64(100), float64(100)},
		{"extract_text", "max_chars", "many", "many"},
		{"find_files", "max_results", nil, float64(200)},
		{"find_files", "max_results", float64(1000), float64(200)},
		{"find_files", "max_results", float64(5), float64(5)},
	} {
		args := Map{"path": "a.txt"}
		if c.in != nil {
			args[c.arg] = c.in
		}
		got := agentCapArgs(tools[c.tool], args)
		if got[c.arg] != c.want || got["path"] != "a.txt" {
			t.Fatalf("%s %s=%v: got %v", c.tool, c.arg, c.in, got)
		}
		if c.in == nil {
			if _, changed := args[c.arg]; changed {
				t.Fatal("agentCapArgs changed the caller's map")
			}
		}
	}
	// file_info has no size argument to lower.
	if got := agentCapArgs(tools["file_info"], Map{"path": "a.txt"}); len(got) != 1 {
		t.Fatalf("file_info: %v", got)
	}
}
