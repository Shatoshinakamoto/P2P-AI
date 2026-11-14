package gateway

// desktop_commander_tools_test.go -- toolkit dc-upstream (desktop_commander_tools.go): the four read-only tools of the
// upstream Desktop Commander server reach only a runner that lists the desktop-commander tool, run the image's fixed
// client with JSON the gateway built from checked values, and refuse hostile arguments before any job is sent.

import (
	"encoding/json"
	"strings"
	"testing"
)

// dcRecord is a workspace runner record whose probe lists the opt-in image's desktop-commander tool.
func dcRecord() Map {
	rec := workspaceRecord()
	plat := samplePlatform()
	plat["toolchains"] = []any{
		Map{"language": "python", "version": "3.13.1", "tools": []any{"pytest"}},
		Map{"language": "javascript", "runtime": "node", "version": "22.23.4", "tools": []any{"npm", "desktop-commander"}},
	}
	rec["platform"] = plat
	return rec
}

func TestDesktopCommanderToolsNeedTheOptInRunner(t *testing.T) {
	// SECURITY: deny by default (NIST CM-7): a runner without the server gets no job, the call is a clear 409.
	ae, _, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	r := ae.call("POST", toolPath(pid, "dc_read_file"), owner, Map{"arguments": Map{"path": "a.txt"}})
	if r.status != 409 || !strings.Contains(r.text, "tool_unavailable") || !strings.Contains(r.text, "desktop-commander") {
		t.Fatalf("runner without the server: %d %s", r.status, r.text)
	}
	if sn.count() != 0 {
		t.Fatalf("a job reached a runner without the server: %d", sn.count())
	}
}

func TestDesktopCommanderToolsBuildTheFixedStep(t *testing.T) {
	ae, _, sn, owner, viewer, pid := sandboxToolsSetup(t, "all", dcRecord())
	call := func(key, tool string, args Map) resp {
		return ae.call("POST", toolPath(pid, tool), key, Map{"arguments": args, "timeout_ms": 5000})
	}
	cases := []struct {
		tool, sub  string
		args, want Map
	}{
		{"dc_read_file", "read_file", Map{"path": "a.txt", "offset": -20.0}, Map{"path": "a.txt", "offset": -20.0, "length": 1000.0}},
		{"dc_read_file", "read_file", Map{"path": "data/x.xlsx", "sheet": "Q3"}, Map{"path": "data/x.xlsx", "offset": 0.0, "length": 1000.0, "sheet": "Q3"}},
		{"dc_list_directory", "list_directory", Map{}, Map{"path": "", "depth": 2.0}},
		{"dc_get_file_info", "get_file_info", Map{"path": "a.txt"}, Map{"path": "a.txt"}},
		{"dc_search", "search", Map{"pattern": "TODO", "search_type": "files", "literal": true},
			Map{"path": "", "pattern": "TODO", "search_type": "files", "literal": true, "max_results": 50.0}},
	}
	for i, c := range cases {
		r := mustStatus(t, call(owner, c.tool, c.args), 200, c.tool)
		if r.json["untrusted"] != true || r.json["tool"] != c.tool {
			t.Fatalf("%s answer: %s", c.tool, r.text)
		}
		eq(t, sn.count(), i+1, "jobs")
		job := sn.last()
		argv := toolArgv(job)
		if len(argv) != 3 || argv[0] != "desktop-commander" || argv[1] != c.sub {
			t.Fatalf("%s argv: %v", c.tool, argv)
		}
		var got Map
		if err := json.Unmarshal([]byte(argv[2]), &got); err != nil {
			t.Fatalf("%s: arguments are not JSON: %q", c.tool, argv[2])
		}
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(c.want)
		if string(gj) != string(wj) {
			t.Fatalf("%s arguments: %s, want %s", c.tool, gj, wj)
		}
		if steps := job["steps"].([]any); steps[0].(Map)["cwd"] != "" {
			t.Fatalf("%s cwd: %v", c.tool, steps[0])
		}
	}

	// SECURITY: the editor role, the argument allow-list and every bound, checked before a job (CWE-20, CWE-22,
	// CWE-88, NIST AC-3). Nothing the caller writes becomes a JSON key or an upstream argument of its own.
	n := sn.count()
	if r := call(viewer, "dc_get_file_info", Map{"path": "a.txt"}); r.status != 403 {
		t.Fatalf("viewer: %d %s", r.status, r.text)
	}
	bad := []struct {
		tool string
		args Map
	}{
		{"dc_read_file", Map{}},                                  // path is required
		{"dc_read_file", Map{"path": "../etc/passwd"}},           // path escape
		{"dc_read_file", Map{"path": "/etc/passwd"}},             // absolute path
		{"dc_read_file", Map{"path": "a.txt", "isUrl": true}},    // upstream's URL mode
		{"dc_read_file", Map{"path": "a.txt", "length": 5001.0}}, // over the line cap
		{"dc_read_file", Map{"path": "a.txt", "offset": 1.5}},    // not a whole number
		{"dc_read_file", Map{"path": "a.txt", "sheet": strings.Repeat("s", 129)}},
		{"dc_list_directory", Map{"depth": 6.0}},                   // too deep
		{"dc_get_file_info", Map{}},                                // path is required
		{"dc_search", Map{}},                                       // pattern is required
		{"dc_search", Map{"pattern": strings.Repeat("p", 257)}},    // pattern too long
		{"dc_search", Map{"pattern": "x", "search_type": "regex"}}, // not in the enum
		{"dc_search", Map{"pattern": "x", "max_results": 201.0}},   // too many results
		{"dc_search", Map{"pattern": "x", "includeHidden": true}},  // an upstream argument
		{"dc_search", Map{"pattern": "x\x00y"}},                    // NUL
		{"dc_search", Map{"pattern": "x", "ignore_case": "yes"}},   // not a boolean
		{"dc_search", Map{"pattern": "x", "path": "src/../.."}},    // path escape
	}
	for _, b := range bad {
		if r := call(owner, b.tool, b.args); r.status != 400 {
			t.Fatalf("%s %v: %d %s", b.tool, b.args, r.status, r.text)
		}
	}
	if sn.count() != n {
		t.Fatalf("refused calls reached the node: %d", sn.count()-n)
	}
	// The upstream server's own tool names are not tools here.
	for _, name := range []string{"read_file_dc", "dc_write_file", "dc_start_process", "dc_set_config_value"} {
		if r := call(owner, name, Map{}); r.status != 404 {
			t.Fatalf("%s: %d %s", name, r.status, r.text)
		}
	}
}

func TestDesktopCommanderToolsAreReadClass(t *testing.T) {
	for _, n := range []string{"dc_read_file", "dc_list_directory", "dc_get_file_info", "dc_search"} {
		tool, known := workspaceTools[n]
		if !known || tool.Toolkit != dcToolkit || !tool.Exec || !tool.ExecFixed || tool.Write || tool.Kind != toolKindSandbox {
			t.Fatalf("%s: %+v", n, tool)
		}
		if windowsSandboxTool(n) {
			t.Fatalf("%s would run on a Windows runner", n)
		}
	}
}
