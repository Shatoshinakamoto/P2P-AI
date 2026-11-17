// node_workspace_sandbox_test.go covers the sandbox workspace tools (node_workspace_sandbox.go)
// with the fake node of node_workspace_test.go. It checks the signed run_job each tool sends
// (fixed argv, literal pathspecs, the copy's id and the runner's snapshot bounds, the deadline),
// the result built from the peer's evidence, and the hostile and failure cases: viewers and keys
// GATEWAY_EXEC does not cover, unknown or mistyped arguments, a shell string instead of argv,
// paths outside the working folder, a node without a snapshot-capable runner, a busy runner,
// peer answers that fail, carry unknown codes, name another job or copy, or have extra steps,
// and a client that leaves (the job is cancelled on the peer).
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// workspaceRecord is the sandbox record of a runner and node that take workspace snapshots.
func workspaceRecord() Map {
	m := sandboxRecord("none")
	m["features"], m["node_features"] = []any{"inputs_v1", "workspace_v1"}, []any{"inputs_v1", "workspace_v1"}
	m["limits"] = Map{"max_wall_s": 600.0, "max_step_s": 600.0, "max_steps": 16.0, "max_files": 256.0,
		"max_files_bytes": 8388608.0, "max_workspace_files": 4096.0, "max_workspace_bytes": 33554432.0}
	return m
}

// sandboxToolNode answers run_job like a runner on the copy (or as reply says) and passes every
// other command to a toolNode.
type sandboxToolNode struct {
	tn       *toolNode
	f        *fakeNode
	mu       sync.Mutex
	jobs     []Map
	reply    func(body Map) Map // nil: an honest answer; a nil answer: never answer
	manifest string             // manifest_sha256 an honest answer reports
}

func (s *sandboxToolNode) handle(cmd Map) {
	if cmd["type"] != "run_job" {
		s.tn.handle(cmd)
		return
	}
	cid := cmd["command_id"].(string)
	body := cmd["run_job"].(Map)
	s.mu.Lock()
	s.jobs = append(s.jobs, body)
	reply, manifest := s.reply, s.manifest
	s.mu.Unlock()
	go func() {
		res := honestToolAnswer(body, "1 passed\n", manifest)
		if reply != nil {
			res = reply(body)
		}
		if res == nil {
			return
		}
		res["command_id"] = cid
		s.f.post("/v1/node/command_result", s.f.token, res)
	}()
}

func (s *sandboxToolNode) last() Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.jobs[len(s.jobs)-1]
}

func (s *sandboxToolNode) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.jobs)
}

func (s *sandboxToolNode) set(reply func(body Map) Map) {
	s.mu.Lock()
	s.reply = reply
	s.mu.Unlock()
}

// honestToolAnswer is a runner's answer for body: one step with stdout, and the snapshot record.
func honestToolAnswer(body Map, stdout, manifest string) Map {
	res := evidenceFor(body, nil, stdout)
	ev := res["result"].(Map)["evidence"].(Map)
	ws, _ := body["workspace"].(Map)
	ev["workspace"] = Map{"workspace_id": ws["workspace_id"], "files": 1.0, "bytes": 6.0, "manifest_sha256": manifest}
	return res
}

// sandboxToolsSetup attaches a node with record as its sandbox and copies a project to it.
func sandboxToolsSetup(t *testing.T, exec string, record Map, mods ...func(*Config)) (*attachEnv, *fakeNode, *sandboxToolNode, string, string, string) {
	t.Helper()
	// Probe jobs off, so every run_job the node sees comes from a tool call.
	ae := toolsEnv(t, func(c *Config) {
		c.Exec, c.RunProbe, c.AgentRuns = exec, "off", true
		for _, m := range mods {
			m(c)
		}
	})
	f := newFakeNode(t, ae)
	sn := &sandboxToolNode{tn: &toolNode{m: &materializer{f: f}}, f: f}
	caps := toolCaps(false)
	if record != nil {
		caps["sandbox"] = record
	}
	f.extraCaps, f.onCmd = caps, sn.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	owner, viewer, pid := copiedProject(t, ae)
	ae.gw.attach.wsync.mu.Lock()
	sn.manifest = ae.gw.attach.wsync.projects[pid].Manifest
	ae.gw.attach.wsync.mu.Unlock()
	return ae, f, sn, owner, viewer, pid
}

func toolArgv(job Map) []string {
	steps := job["steps"].([]any)
	var out []string
	for _, a := range steps[0].(Map)["argv"].([]any) {
		out = append(out, a.(string))
	}
	return out
}

func TestSandboxToolsEndToEnd(t *testing.T) {
	ae, f, sn, owner, viewer, pid := sandboxToolsSetup(t, "all", workspaceRecord())

	// The list: the sandbox tools are offered by this node, run code, and need an editor.
	for _, who := range []string{owner, viewer} {
		for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", who, nil), 200, "list").json["data"].([]any) {
			e := x.(map[string]any)
			if e["kind"] != toolKindSandbox {
				continue
			}
			// The os-windows tools run only on a Windows copy; this one is on Linux.
			if name, _ := e["name"].(string); windowsOnlyTool(name) {
				if e["available"] != false {
					t.Fatalf("%s is offered on a Linux copy: %v", name, e)
				}
				continue
			}
			if e["available"] != true || e["access"] != "exec" || e["allowed"] != (who == owner) {
				t.Fatalf("sandbox entry for %s: %v", map[bool]string{true: "owner", false: "viewer"}[who == owner], e)
			}
		}
	}

	// run_tests: the fixed argv, the copy, the runner's bounds and the default deadline.
	r := mustStatus(t, ae.call("POST", toolPath(pid, "run_tests"), owner, Map{"arguments": Map{"framework": "pytest"}}), 200, "run_tests")
	job := sn.last()
	ws := job["workspace"].(Map)
	step := job["steps"].([]any)[0].(Map)
	if strings.Join(toolArgv(job), " ") != "python3 -m pytest -q -p no:cacheprovider" || step["cwd"] != "" ||
		step["timeout_s"] != 30.0 || job["wall_s"] != 40.0 || job["origin"] != "public" ||
		!strings.HasPrefix(job["job_id"].(string), "tool-") || job["env"].(Map)["PYTHONDONTWRITEBYTECODE"] != "1" ||
		ws["workspace_id"] != "prj-"+pid || ws["max_files"] != 4096.0 || ws["max_bytes"] != 33554432.0 {
		t.Fatalf("run_job = %v", job)
	}
	st := r.json["structured"].(map[string]any)
	snap := st["workspace"].(map[string]any)
	if r.json["object"] != "workspace.tool_result" || r.json["tool"] != "run_tests" || r.json["toolkit"] != "exec-sandbox" ||
		r.json["is_error"] != false || r.json["untrusted"] != true || r.json["verification"] != "self_reported" ||
		r.json["peer_id"] != f.peer || st["exit_code"] != 0.0 || st["stdout"] != "1 passed\n" || st["job_id"] != job["job_id"] ||
		snap["workspace_id"] != "prj-"+pid || snap["matches_copy_version"] != true || snap["files"] != 1.0 {
		t.Fatalf("result: %s", r.text)
	}
	// SECURITY: fields the peer added are not passed on (CWE-345).
	if strings.Contains(r.text, "<script>") || strings.Contains(r.text, "extra_field") {
		t.Fatalf("peer fields leaked: %s", r.text)
	}

	// A failing step is a 200 with is_error; a snapshot that differs from the copied version
	// (write tools changed the copy) says so.
	sn.set(func(b Map) Map {
		res := honestToolAnswer(b, "", strings.Repeat("e", 64))
		s := res["result"].(Map)["evidence"].(Map)["steps"].([]any)[0].(Map)
		s["exit_code"], s["stderr"] = 1.0, "1 failed\n"
		res["result"].(Map)["evidence"].(Map)["status"] = "failed"
		return res
	})
	r = mustStatus(t, ae.call("POST", toolPath(pid, "run_command"), owner, Map{"arguments": Map{"argv": []any{"python3", "check.py"}, "cwd": ""}, "timeout_ms": 5000}), 200, "failing step")
	st = r.json["structured"].(map[string]any)
	if r.json["is_error"] != true || st["exit_code"] != 1.0 || st["stderr"] != "1 failed\n" || st["workspace"].(map[string]any)["matches_copy_version"] != false {
		t.Fatalf("failing step: %s", r.text)
	}
	if job = sn.last(); strings.Join(toolArgv(job), " ") != "python3 check.py" || job["steps"].([]any)[0].(Map)["timeout_s"] != 5.0 || job["wall_s"] != 15.0 {
		t.Fatalf("run_command job = %v", job)
	}
	sn.set(nil)

	// git tools: fixed prefix with the side doors closed, literal pathspecs inside cwd.
	mustStatus(t, ae.call("POST", toolPath(pid, "git_diff"), owner, Map{"arguments": Map{"cwd": "repo", "path": "repo/src/a.go", "staged": true, "stat": true}}), 200, "git_diff")
	argv := toolArgv(sn.last())
	want := append(append([]string{}, gitPrefix...), "diff", "--no-ext-diff", "--no-textconv", "--no-color", "--cached", "--stat", "--", ":(literal)src/a.go")
	if strings.Join(argv, "\x00") != strings.Join(want, "\x00") || sn.last()["steps"].([]any)[0].(Map)["cwd"] != "repo" ||
		sn.last()["env"].(Map)["GIT_CONFIG_NOSYSTEM"] != "1" {
		t.Fatalf("git_diff argv = %q", argv)
	}
	// SECURITY: a path that looks like an option stays a literal pathspec after "--" (CWE-88).
	mustStatus(t, ae.call("POST", toolPath(pid, "git_diff"), owner, Map{"arguments": Map{"path": "--output=x"}}), 200, "option-like path")
	if a := toolArgv(sn.last()); a[len(a)-2] != "--" || a[len(a)-1] != ":(literal)--output=x" {
		t.Fatalf("option-like path argv = %q", a)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "git_log"), owner, Map{}), 200, "git_log")
	if a := toolArgv(sn.last()); a[len(a)-2] != "--max-count=20" {
		t.Fatalf("git_log argv = %q", a)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "git_status"), owner, Map{"arguments": Map{"cwd": ""}}), 200, "git_status")
	if a := toolArgv(sn.last()); a[len(gitPrefix)] != "status" || a[1] != "--no-pager" {
		t.Fatalf("git_status argv = %q", a)
	}

	// Hostile arguments: refused with 400 before anything is sent.
	n := sn.count()
	for name, args := range map[string]Map{
		"shell string":           {"argv": "rm -rf /"},
		"empty argv":             {"argv": []any{}},
		"empty program":          {"argv": []any{""}},
		"NUL in argv":            {"argv": []any{"cat", "a\x00b"}},
		"argv not strings":       {"argv": []any{"echo", 1.0}},
		"too many args":          {"argv": make([]any, runMaxArgs+1)},
		"unknown argument":       {"argv": []any{"true"}, "env": Map{"LD_PRELOAD": "/x.so"}},
		"traversal cwd":          {"argv": []any{"true"}, "cwd": "../x"},
		"non-ASCII cwd (runner)": {"argv": []any{"true"}, "cwd": "café"},
	} {
		if r := mustStatus(t, ae.call("POST", toolPath(pid, "run_command"), owner, Map{"arguments": args}), 400, name); errCode(r) != "invalid_request" {
			t.Errorf("%s: %s", name, r.text)
		}
	}
	for name, c := range map[string]struct {
		tool string
		args Map
	}{
		"unknown framework":  {"run_tests", Map{"framework": "bash"}},
		"no framework":       {"run_tests", Map{}},
		"diff path outside":  {"git_diff", Map{"cwd": "repo", "path": "other/a.go"}},
		"diff path prefix":   {"git_diff", Map{"cwd": "repo", "path": "repo2/a.go"}},
		"diff magic path":    {"git_diff", Map{"path": ":(glob)**"}},
		"stat not a bool":    {"git_diff", Map{"stat": "yes"}},
		"log count too high": {"git_log", Map{"max_count": 500.0}},
		"log count fraction": {"git_log", Map{"max_count": 1.5}},
		"status extra":       {"git_status", Map{"args": []any{"-c", "x"}}},
	} {
		mustStatus(t, ae.call("POST", toolPath(pid, c.tool), owner, Map{"arguments": c.args}), 400, name)
	}
	// SECURITY: running code needs an editor (AC-6).
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "run_tests"), viewer, Map{"arguments": Map{"framework": "go"}}), 403, "viewer"); errCode(r) != "forbidden" {
		t.Fatalf("viewer: %s", r.text)
	}
	if sn.count() != n {
		t.Fatalf("refused calls reached the node: %d", sn.count()-n)
	}

	// A busy runner (a run, a probe or another project's call) is a 503 with a retry.
	ae.gw.attach.mu.Lock()
	ae.gw.attach.peers[f.peer].runs = 1
	ae.gw.attach.mu.Unlock()
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "git_status"), owner, Map{}), 503, "busy"); errCode(r) != "busy" {
		t.Fatalf("busy: %s", r.text)
	}
	ae.gw.attach.mu.Lock()
	ae.gw.attach.peers[f.peer].runs = 0
	ae.gw.attach.mu.Unlock()

	// Peer answers that fail or do not validate.
	for name, c := range map[string]struct {
		reply  func(b Map) Map
		status int
		code   string
	}{
		"refused, too large": {func(b Map) Map {
			return Map{"ok": false, "error": Map{"code": "resource_exhausted", "message": "the workspace is larger than the sandbox accepts"}}
		}, 422, "resource_exhausted"},
		"refused, busy copy": {func(b Map) Map {
			return Map{"ok": false, "error": Map{"code": "aborted", "message": "workspace is busy"}}
		}, 409, "aborted"},
		"unknown code": {func(b Map) Map { return Map{"ok": false, "error": Map{"code": "rm -rf", "message": "<b>"}} }, 502, "node_error"},
		"another job": {func(b Map) Map {
			c := Map{}
			for k, v := range b {
				c[k] = v
			}
			c["job_id"] = "tool-other"
			return honestToolAnswer(c, "", strings.Repeat("a", 64))
		}, 502, "node_error"},
		"another copy": {func(b Map) Map {
			res := honestToolAnswer(b, "", strings.Repeat("a", 64))
			res["result"].(Map)["evidence"].(Map)["workspace"].(Map)["workspace_id"] = "prj-" + strings.Repeat("f", 32)
			return res
		}, 502, "node_error"},
		"no snapshot record": {func(b Map) Map {
			res := honestToolAnswer(b, "", strings.Repeat("a", 64))
			delete(res["result"].(Map)["evidence"].(Map), "workspace")
			return res
		}, 502, "node_error"},
		"bad manifest": {func(b Map) Map { return honestToolAnswer(b, "", "not-a-digest") }, 502, "node_error"},
		"two steps": {func(b Map) Map {
			c := Map{}
			for k, v := range b {
				c[k] = v
			}
			c["steps"] = []any{Map{}, Map{}}
			return honestToolAnswer(c, "", strings.Repeat("a", 64))
		}, 502, "node_error"},
	} {
		sn.set(c.reply)
		if r := mustStatus(t, ae.call("POST", toolPath(pid, "git_status"), owner, Map{}), c.status, name); errCode(r) != c.code ||
			strings.Contains(r.text, "rm -rf") || strings.Contains(r.text, "<b>") {
			t.Errorf("%s: %s", name, r.text)
		}
	}
	sn.set(nil)
	// The run slot and the project's tool slot are free after every call.
	ae.gw.attach.mu.Lock()
	runs := ae.gw.attach.peers[f.peer].runs
	ae.gw.attach.mu.Unlock()
	ae.gw.attach.wsync.mu.Lock()
	busy, calls := ae.gw.attach.wsync.tools[pid], ae.gw.attach.wsync.toolCalls
	ae.gw.attach.wsync.mu.Unlock()
	if runs != 0 || busy || calls != 0 {
		t.Fatalf("slots after calls: runs %d, project busy %v, calls %d", runs, busy, calls)
	}
}

func TestSandboxToolsDenyByDefault(t *testing.T) {
	// GATEWAY_EXEC off (the default): listed, never allowed, refused before anything is sent.
	ae, _, sn, owner, _, pid := sandboxToolsSetup(t, "off", workspaceRecord())
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any) {
		if e := x.(map[string]any); e["kind"] == toolKindSandbox && e["allowed"] != false {
			t.Fatalf("entry with exec off: %v", e)
		}
	}
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "run_tests"), owner, Map{"arguments": Map{"framework": "go"}}), 403, "exec off"); errCode(r) != "exec_not_allowed" {
		t.Fatalf("exec off: %s", r.text)
	}
	// The fs-workspace tools still work.
	mustStatus(t, ae.call("POST", toolPath(pid, "read_file"), owner, Map{"arguments": Map{"path": "a.txt"}}), 200, "host tool")
	if sn.count() != 0 {
		t.Fatal("a sandbox job was sent with exec off")
	}

	// GATEWAY_EXEC=admin: a user key, even the project's owner, may not run code.
	ae2, _, sn2, owner2, _, pid2 := sandboxToolsSetup(t, "admin", workspaceRecord())
	if r := mustStatus(t, ae2.call("POST", toolPath(pid2, "git_status"), owner2, Map{}), 403, "exec admin"); errCode(r) != "exec_not_allowed" {
		t.Fatalf("exec admin: %s", r.text)
	}
	if sn2.count() != 0 {
		t.Fatal("a sandbox job was sent for a user key with exec admin")
	}

	// A node whose runner (or node) does not take snapshots: not offered, refused.
	old := workspaceRecord()
	old["features"] = []any{"inputs_v1"}
	ae3, _, sn3, owner3, _, pid3 := sandboxToolsSetup(t, "all", old)
	for _, x := range mustStatus(t, ae3.call("GET", "/v1/projects/"+pid3+"/workspace/tools", owner3, nil), 200, "list").json["data"].([]any) {
		if e := x.(map[string]any); e["kind"] == toolKindSandbox && e["available"] != false {
			t.Fatalf("entry without snapshots: %v", e)
		}
	}
	if r := mustStatus(t, ae3.call("POST", toolPath(pid3, "git_status"), owner3, Map{}), 409, "no snapshots"); errCode(r) != "tool_unavailable" {
		t.Fatalf("no snapshots: %s", r.text)
	}
	// A node with no runner at all.
	ae4, _, sn4, owner4, _, pid4 := sandboxToolsSetup(t, "all", nil)
	if r := mustStatus(t, ae4.call("POST", toolPath(pid4, "git_status"), owner4, Map{}), 409, "no runner"); errCode(r) != "tool_unavailable" {
		t.Fatalf("no runner: %s", r.text)
	}
	if sn3.count() != 0 || sn4.count() != 0 {
		t.Fatal("a sandbox job was sent to a node that cannot take it")
	}
}

// TestSandboxToolSchemas: every sandbox tool describes itself to a model (agent runs, slice E1)
// with a description and an object schema whose properties are exactly the arguments its build
// function accepts, so the schema cannot drift from the allow-list that is enforced.
func TestSandboxToolSchemas(t *testing.T) {
	for name, spec := range sandboxTools {
		tool := workspaceTools[name]
		if tool.Desc == "" || tool.Params == nil || tool.Params["type"] != "object" || tool.Params["additionalProperties"] != false {
			t.Fatalf("%s: description or schema missing: %v", name, tool.Params)
		}
		props, _ := tool.Params["properties"].(Map)
		if len(props) != len(spec.args) {
			t.Fatalf("%s: schema properties %v, allowed arguments %v", name, props, spec.args)
		}
		for arg := range spec.args {
			if props[arg] == nil {
				t.Fatalf("%s: argument %s not in the schema", name, arg)
			}
		}
		req, _ := tool.Params["required"].([]string)
		for _, r := range req {
			if !spec.args[r] {
				t.Fatalf("%s: required %s is not an allowed argument", name, r)
			}
		}
	}
	fw := workspaceTools["run_tests"].Params["properties"].(Map)["framework"].(Map)["enum"].([]string)
	if len(fw) != len(testFrameworks) {
		t.Fatalf("run_tests framework enum %v", fw)
	}
}

// TestSandboxToolsTrustLevels: a sandbox tool call carries the caller's argv and the copy's
// files, so it follows the trust levels like a host tool (gateway-trust-levels.md; NIST AC-4): a
// header raised above the node's level and a node an admin lowered both get 503 no_eligible_node
// with no run_job sent, and the lowered node's sandbox tools are listed as not available.
func TestSandboxToolsTrustLevels(t *testing.T) {
	ae, _, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	mustStatus(t, ae.call("POST", toolPath(pid, "git_status"), owner, Map{}), 200, "trusted key, trusted node")
	eq(t, sn.count(), 1, "jobs")
	wantNoEligible(t, ae.call("POST", toolPath(pid, "git_status"), owner, Map{}, "X-P2P-Trust", "private"), "header raised to private")
	eq(t, sn.count(), 1, "no job above the node's level")

	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes: %d", len(nodes))
	}
	eq(t, setTrust(ae.env, adminKey, nodes[0].ID, "public").status, 200, "lower")
	wantNoEligible(t, ae.call("POST", toolPath(pid, "run_tests"), owner, Map{"arguments": Map{"framework": "go"}}), "lowered node")
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any) {
		if e := x.(map[string]any); e["kind"] == toolKindSandbox && e["available"] != false {
			t.Fatalf("sandbox tool listed as available on a lowered node: %v", e)
		}
	}
	eq(t, sn.count(), 1, "no job to the lowered node")
}

func TestSandboxToolsCancelWhenTheClientLeaves(t *testing.T) {
	ae, f, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	sn.set(func(Map) Map { return nil }) // the runner never answers
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	b, _ := json.Marshal(Map{"arguments": Map{"framework": "go"}})
	req, _ := http.NewRequestWithContext(ctx, "POST", ae.srv.URL+toolPath(pid, "run_tests"), bytes.NewReader(b))
	req.Header.Set("Authorization", "Bearer "+owner)
	if res, err := http.DefaultClient.Do(req); err == nil {
		res.Body.Close()
		t.Fatalf("the call should still be running when the client leaves (status %d)", res.StatusCode)
	}
	waitFor(t, func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return len(f.runCancels) == 1
	}, "cancel_run after the client left")
	f.mu.Lock()
	got := f.runCancels[0]["job_id"]
	f.mu.Unlock()
	if got != sn.last()["job_id"] {
		t.Fatalf("cancel_run names %v, want %v", got, sn.last()["job_id"])
	}
	// SECURITY: the slots are released, so the project and the runner are usable again (CWE-400).
	waitFor(t, func() bool {
		ae.gw.attach.mu.Lock()
		runs := ae.gw.attach.peers[f.peer].runs
		ae.gw.attach.mu.Unlock()
		ae.gw.attach.wsync.mu.Lock()
		defer ae.gw.attach.wsync.mu.Unlock()
		return runs == 0 && !ae.gw.attach.wsync.tools[pid]
	}, "slots freed")
}

func TestParseSandboxCapsWorkspace(t *testing.T) {
	s, err := parseSandboxCaps(workspaceRecord())
	if err != nil || !s.Workspace || s.MaxWorkspaceFiles != 4096 || s.MaxWorkspaceBytes != 32<<20 || s.MaxStepS != 600 {
		t.Fatalf("caps = %+v, %v", s, err)
	}
	for name, mod := range map[string]func(Map){
		"runner without the feature": func(m Map) { m["features"] = []any{"inputs_v1"} },
		"node without the feature":   func(m Map) { m["node_features"] = []any{"inputs_v1"} },
		"snapshots off":              func(m Map) { m["limits"].(Map)["max_workspace_files"] = 0.0 },
		"negative bytes":             func(m Map) { m["limits"].(Map)["max_workspace_bytes"] = -1.0 },
	} {
		m := workspaceRecord()
		mod(m)
		if s, err := parseSandboxCaps(m); err != nil || s.Workspace {
			t.Errorf("%s: %+v %v", name, s, err)
		}
	}
	// Node data is clamped to the gateway's ceilings.
	m := workspaceRecord()
	m["limits"].(Map)["max_workspace_files"], m["limits"].(Map)["max_workspace_bytes"] = 1e12, 1e15
	if s, _ := parseSandboxCaps(m); s.MaxWorkspaceFiles != runMaxWorkspaceFiles || s.MaxWorkspaceBytes != runMaxWorkspaceBytes {
		t.Fatalf("not clamped: %+v", s)
	}
}

// TestSandboxGitArgvWithRealGit runs the git tools' argv with the real git binary (skipped
// without one) in a repository whose .git/config and hooks try to run a program, as an editor
// could plant them. It checks the flags are valid for git and that the side doors stay shut.
func TestSandboxGitArgvWithRealGit(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	repo := t.TempDir()
	home := t.TempDir()
	run := func(argv []string, env Map) (string, error) {
		cmd := exec.Command(gitBin, argv[1:]...)
		cmd.Dir = repo
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v.(string))
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	setup := Map{"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null"}
	for _, a := range [][]string{{"git", "init", "-q", "-b", "main"}, {"git", "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := run(a, setup); err != nil {
			t.Fatalf("%v: %v %s", a, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("one\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, a := range [][]string{{"git", "add", "a.txt"}, {"git", "-c", "user.name=T", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "add a"}} {
		if out, err := run(a, setup); err != nil {
			t.Fatalf("%v: %v %s", a, err, out)
		}
	}
	// The snapshot writes files 0600: the mode change must not show; the content change must.
	if err := os.WriteFile(filepath.Join(repo, "a.txt"), []byte("two\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chmod(filepath.Join(repo, "a.txt"), 0o600)
	// Planted side doors: an fsmonitor program, a pager, an external diff, and hooks.
	pwned := filepath.Join(home, "pwned")
	// git config reads a backslash as an escape, so the path is written with forward slashes
	// (a Windows path such as C:\Users\x would be "bad config line").
	pwnedCfg := filepath.ToSlash(pwned)
	planted := "\n[core]\n\tfsmonitor = touch " + pwnedCfg + "\n\tpager = touch " + pwnedCfg + "\n[diff]\n\texternal = touch " + pwnedCfg + "\n"
	f, err := os.OpenFile(filepath.Join(repo, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(planted)
	f.Close()
	_ = os.WriteFile(filepath.Join(repo, ".git", "hooks", "post-index-change"), []byte("#!/bin/sh\ntouch "+pwned+"\n"), 0o755)

	st, _ := buildGitStatus(Map{})
	if out, err := run(st.argv, st.env); err != nil || !strings.Contains(out, "## main") || !strings.Contains(out, " M a.txt") {
		t.Fatalf("git_status: %v %q", err, out)
	}
	df, _ := buildGitDiff(Map{"path": "a.txt"})
	if out, err := run(df.argv, df.env); err != nil || !strings.Contains(out, "-one") || !strings.Contains(out, "+two") || strings.Contains(out, "old mode") {
		t.Fatalf("git_diff: %v %q", err, out)
	}
	ds, _ := buildGitDiff(Map{"stat": true})
	if out, err := run(ds.argv, ds.env); err != nil || !strings.Contains(out, "a.txt") {
		t.Fatalf("git_diff stat: %v %q", err, out)
	}
	lg, _ := buildGitLog(Map{"max_count": 1.0})
	if out, err := run(lg.argv, lg.env); err != nil || strings.Count(strings.TrimSpace(out), "\n") != 0 || !strings.Contains(out, "\tT\t") || !strings.HasSuffix(strings.TrimSpace(out), "add a") {
		t.Fatalf("git_log: %v %q", err, out)
	}
	// SECURITY: none of the planted programs ran (CWE-78, CWE-829).
	if _, err := os.Stat(pwned); err == nil {
		t.Fatal("a program planted in .git/config or .git/hooks ran")
	}
}
