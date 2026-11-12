// shell_session_tools_test.go covers the shell-session toolkit (shell_session_tools.go) with the fake
// node of node_workspace_test.go and a fake runner that keeps sessions. It checks the signed
// session_open (the copy, the snapshot bounds, the limits) and session_op commands, the results built
// from the node's answers, the runner slot a session holds and frees (close, idle, run end), and the
// hostile and failure cases: deny by default, shell strings and NUL in argv, bad ids and sizes, unknown
// arguments, nodes without sessions, refusals with unknown codes or texts, invalid answers, and a
// session the runner already ended.
package gateway

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// sessionRecord is the sandbox record of a runner and node that keep process sessions.
func sessionRecord() Map {
	m := workspaceRecord()
	m["features"], m["node_features"] = []any{"inputs_v1", "workspace_v1", "sessions_v1"}, []any{"inputs_v1", "workspace_v1", "sessions_v1"}
	m["limits"].(Map)["max_session_s"] = 1200.0
	return m
}

// sessionNode answers session_open and session_op like a runner (or as reply says) and passes
// everything else to a sandboxToolNode.
type sessionNode struct {
	sn    *sandboxToolNode
	mu    sync.Mutex
	cmds  []Map // every session command, with "type"
	reply func(typ string, body Map) Map
}

func (s *sessionNode) handle(cmd Map) {
	typ, _ := cmd["type"].(string)
	if typ != "session_open" && typ != "session_op" {
		s.sn.handle(cmd)
		return
	}
	body := cmd[typ].(Map)
	rec := Map{"type": typ}
	for k, v := range body {
		rec[k] = v
	}
	s.mu.Lock()
	s.cmds = append(s.cmds, rec)
	reply := s.reply
	s.mu.Unlock()
	cid, _ := cmd["command_id"].(string)
	if cid == "" {
		return
	}
	go func() {
		res := honestSession(typ, body, s.sn.manifest)
		if reply != nil {
			if r := reply(typ, body); r != nil {
				res = r
			}
		}
		res["command_id"] = cid
		s.sn.f.post("/v1/node/command_result", s.sn.f.token, res)
	}()
}

func (s *sessionNode) got() []Map {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Map{}, s.cmds...)
}

func (s *sessionNode) set(reply func(typ string, body Map) Map) {
	s.mu.Lock()
	s.reply = reply
	s.mu.Unlock()
}

func fakeProc(id, state string) Map {
	return Map{"proc_id": id, "argv": []any{"python3", "-m", "http.server"}, "cwd": "", "state": state, "exit_code": -1.0,
		"started_at": "2026-11-12T03:00:00Z", "duration_ms": 12.0, "output_bytes": 6.0, "stdin_open": true}
}

// honestSession is a runner's answer to a session command.
func honestSession(typ string, body Map, manifest string) Map {
	if typ == "session_open" {
		ws := body["workspace"].(Map)
		return Map{"ok": true, "result": Map{"session": Map{"session_id": body["session_id"], "idle_s": 300.0,
			"workspace": Map{"workspace_id": ws["workspace_id"], "files": 1.0, "bytes": 6.0, "manifest_sha256": manifest}}}}
	}
	switch body["op"] {
	case "start", "stop":
		return Map{"ok": true, "result": Map{"proc": fakeProc("p1", map[bool]string{true: "running", false: "stopped"}[body["op"] == "start"])}}
	case "read":
		return Map{"ok": true, "result": Map{"proc": fakeProc("p1", "running"), "data": "ready\n", "offset": body["offset"],
			"next_offset": body["offset"].(float64) + 6, "dropped_bytes": 0.0, "eof": false, "extra_field": "<script>"}}
	case "write":
		return Map{"ok": true, "result": Map{"written": float64(len(body["data"].(string))), "stdin_full": false, "stdin_open": true}}
	case "list", "close":
		return Map{"ok": true, "result": Map{"procs": []any{fakeProc("p1", "running")}, "closed": body["op"] == "close"}}
	}
	return Map{"ok": false, "error": Map{"code": "invalid_argument", "message": "op must be start, read, write, stop, list or close"}}
}

func sessionSetup(t *testing.T, on bool, record Map) (*attachEnv, *sessionNode, string, string, string) {
	t.Helper()
	ae := toolsEnv(t, func(c *Config) { c.Exec, c.RunProbe, c.AgentRuns, c.ShellSessions = "all", "off", true, on })
	f := newFakeNode(t, ae)
	sn := &sandboxToolNode{tn: &toolNode{m: &materializer{f: f}}, f: f}
	ss := &sessionNode{sn: sn}
	caps := toolCaps(false)
	if record != nil {
		caps["sandbox"] = record
	}
	f.extraCaps, f.onCmd = caps, ss.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	owner, viewer, pid := copiedProject(t, ae)
	ae.gw.attach.wsync.mu.Lock()
	sn.manifest = ae.gw.attach.wsync.projects[pid].Manifest
	ae.gw.attach.wsync.mu.Unlock()
	return ae, ss, owner, viewer, pid
}

// peerRuns is the run slot count of the only attached peer.
func peerRuns(ae *attachEnv) int {
	a := ae.gw.attach
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.peers {
		return p.runs
	}
	return -1
}

func openSessions(ae *attachEnv) []*procSession {
	a := ae.gw.attach
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []*procSession{}
	for _, s := range a.procSessions {
		out = append(out, s)
	}
	return out
}

func TestShellSessionEndToEnd(t *testing.T) {
	ae, ss, owner, viewer, pid := sessionSetup(t, true, sessionRecord())

	// The list: offered by this node; start and write run code, the rest are read class; editors only.
	seen := 0
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list").json["data"].([]any) {
		e := x.(map[string]any)
		if e["toolkit"] != shellSessionToolkit {
			continue
		}
		seen++
		// The project list shows every tool that runs in the runner as exec (editor role, GATEWAY_EXEC);
		// the registry class and the approval rule tell start and write apart from the rest.
		want := map[bool]string{true: "exec", false: "read"}[e["name"] == "process_start" || e["name"] == "process_write"]
		tool := workspaceTools[e["name"].(string)]
		if e["available"] != true || e["access"] != "exec" || e["allowed"] != true || toolAccessClass(tool) != want ||
			toolApproval(tool) != map[string]string{"exec": "required", "read": "auto"}[want] {
			t.Fatalf("entry %v class %s approval %s", e, toolAccessClass(tool), toolApproval(tool))
		}
	}
	if seen != 6 {
		t.Fatalf("listed %d shell-session tools", seen)
	}
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "process_list"), viewer, Map{}), 403, "viewer"); r.json == nil {
		t.Fatal("viewer allowed")
	}

	// Nothing open yet: reads say so, a close is a no-op, nothing reaches the node.
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "process_read"), owner, Map{"arguments": Map{"proc_id": "p1"}}), 409, "no session"); errCode(r) != "no_session" {
		t.Fatalf("read without a session: %s", r.text)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "session_close"), owner, Map{}), 200, "close without a session")
	if len(ss.got()) != 0 {
		t.Fatal("a session command was sent with no session open")
	}

	// process_start opens the session on the copy, then starts the program.
	r := mustStatus(t, ae.call("POST", toolPath(pid, "process_start"), owner, Map{"arguments": Map{
		"argv": []any{"python3", "-m", "http.server"}, "cwd": "", "timeout_s": 600}}), 200, "start")
	cmds := ss.got()
	if len(cmds) != 2 || cmds[0]["type"] != "session_open" || cmds[1]["type"] != "session_op" || cmds[1]["op"] != "start" {
		t.Fatalf("commands: %v", cmds)
	}
	open, start := cmds[0], cmds[1]
	ws := open["workspace"].(Map)
	sid, _ := open["session_id"].(string)
	if !strings.HasPrefix(sid, "ses-") || len(sid) != 20 || open["idle_s"] != 300.0 || open["wall_s"] != 1200.0 || open["origin"] != "public" ||
		ws["workspace_id"] != "prj-"+pid || ws["max_files"] != 4096.0 || ws["max_bytes"] != 33554432.0 || open["steps"] != nil {
		t.Fatalf("session_open = %v", open)
	}
	if start["session_id"] != sid || strings.Join(toolArgvOf(start["argv"]), " ") != "python3 -m http.server" || start["timeout_s"] != 600.0 || start["origin"] != "public" {
		t.Fatalf("start op = %v", start)
	}
	st := r.json["structured"].(map[string]any)
	proc := st["proc"].(map[string]any)
	snap := st["snapshot"].(map[string]any)
	if r.json["untrusted"] != true || r.json["verification"] != "self_reported" || r.json["toolkit"] != shellSessionToolkit ||
		proc["proc_id"] != "p1" || proc["state"] != "running" || proc["command"] != "python3 -m http.server" ||
		st["session_id"] != sid || snap["matches_copy_version"] != true || snap["workspace_id"] != "prj-"+pid {
		t.Fatalf("start result: %s", r.text)
	}
	// The session holds the node's runner: other sandbox tools wait, with a hint.
	if peerRuns(ae) != 1 {
		t.Fatalf("runs = %d with a session open", peerRuns(ae))
	}
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "run_tests"), owner, Map{"arguments": Map{"framework": "go"}}), 503, "busy"); !strings.Contains(r.text, "session_close") {
		t.Fatalf("run_tests during a session: %s", r.text)
	}

	// read, write, list, stop: one signed op each, answers rebuilt from allow-listed fields.
	r = mustStatus(t, ae.call("POST", toolPath(pid, "process_read"), owner, Map{"arguments": Map{"proc_id": "p1", "offset": 0, "wait_ms": 2000}}), 200, "read")
	st = r.json["structured"].(map[string]any)
	if st["data"] != "ready\n" || st["next_offset"] != 6.0 || st["eof"] != false || strings.Contains(r.text, "<script>") || strings.Contains(r.text, "extra_field") {
		t.Fatalf("read result: %s", r.text)
	}
	if op := ss.got()[2]; op["op"] != "read" || op["wait_ms"] != 2000.0 || op["max_bytes"] != float64(procReadDefault) || op["proc_id"] != "p1" {
		t.Fatalf("read op = %v", op)
	}
	r = mustStatus(t, ae.call("POST", toolPath(pid, "process_write"), owner, Map{"arguments": Map{"proc_id": "p1", "data": "print(1)\n"}}), 200, "write")
	if r.json["structured"].(map[string]any)["written"] != 9.0 {
		t.Fatalf("write result: %s", r.text)
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "process_list"), owner, Map{}), 200, "list")
	r = mustStatus(t, ae.call("POST", toolPath(pid, "process_stop"), owner, Map{"arguments": Map{"proc_id": "p1"}}), 200, "stop")
	if r.json["structured"].(map[string]any)["proc"].(map[string]any)["state"] != "stopped" {
		t.Fatalf("stop result: %s", r.text)
	}
	if n := len(ss.got()); n != 6 || ss.got()[1]["session_id"] != ss.got()[5]["session_id"] {
		t.Fatalf("one session for the calls: %v", ss.got())
	}

	// close: the runner is freed and the next start opens a new session.
	r = mustStatus(t, ae.call("POST", toolPath(pid, "session_close"), owner, Map{}), 200, "close")
	if r.json["structured"].(map[string]any)["closed"] != true || peerRuns(ae) != 0 || len(openSessions(ae)) != 0 {
		t.Fatalf("close: %s runs %d", r.text, peerRuns(ae))
	}
	mustStatus(t, ae.call("POST", toolPath(pid, "run_tests"), owner, Map{"arguments": Map{"framework": "go"}}), 200, "run_tests after close")
	mustStatus(t, ae.call("POST", toolPath(pid, "process_start"), owner, Map{"arguments": Map{"argv": []any{"sleep", "60"}}}), 200, "second start")
	cmds = ss.got()
	if cmds[len(cmds)-2]["type"] != "session_open" || cmds[len(cmds)-2]["session_id"] == sid {
		t.Fatalf("second session: %v", cmds[len(cmds)-2:])
	}

	// The runner ended the session (its idle limit): the next call frees the slot and says so.
	ss.set(func(typ string, body Map) Map {
		return Map{"ok": false, "error": Map{"code": "not_found", "message": "the session ended (idle)"}}
	})
	if r := mustStatus(t, ae.call("POST", toolPath(pid, "process_list"), owner, Map{}), 409, "ended"); errCode(r) != "session_ended" {
		t.Fatalf("ended on the runner: %s", r.text)
	}
	if peerRuns(ae) != 0 || len(openSessions(ae)) != 0 {
		t.Fatal("slot held after the runner ended the session")
	}
	ss.set(nil)
}

func toolArgvOf(v any) []string {
	out := []string{}
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestShellSessionHostileArgumentsNeverReachTheNode(t *testing.T) {
	ae, ss, owner, _, pid := sessionSetup(t, true, sessionRecord())
	cases := []struct {
		tool string
		args Map
	}{
		{"process_start", Map{"argv": "python3 -c 'import os; os.system(\"id\")'"}}, // a shell string (CWE-78)
		{"process_start", Map{"argv": []any{"echo", "a\x00b"}}},                     // NUL (CWE-158)
		{"process_start", Map{"argv": []any{""}}},
		{"process_start", Map{"argv": []any{}}},
		{"process_start", Map{"argv": []any{"ls"}, "cwd": "../.."}}, // CWE-22
		{"process_start", Map{"argv": []any{"ls"}, "shell": true}},  // unknown argument
		{"process_start", Map{"argv": []any{"ls"}, "timeout_s": 0}},
		{"process_start", Map{"argv": []any{strings.Repeat("a", runMaxArgBytes+1)}}},
		{"process_read", Map{"proc_id": "../p1"}},
		{"process_read", Map{"proc_id": "p1", "max_bytes": 1e6}},
		{"process_read", Map{"proc_id": "p1", "wait_ms": 6000}},
		{"process_read", Map{"proc_id": "p1", "offset": -1}},
		{"process_write", Map{"proc_id": "p1"}},
		{"process_write", Map{"proc_id": "p1", "data": strings.Repeat("x", procWriteMax+1)}},
		{"process_write", Map{"proc_id": "p1", "data": 5}},
		{"process_stop", Map{}},
		{"process_list", Map{"all": true}},
	}
	for _, c := range cases {
		r := ae.call("POST", toolPath(pid, c.tool), owner, Map{"arguments": c.args})
		if r.status != 400 {
			t.Fatalf("%s %v: %d %s", c.tool, c.args, r.status, r.text)
		}
	}
	if len(ss.got()) != 0 || peerRuns(ae) != 0 {
		t.Fatalf("a hostile call reached the node: %v", ss.got())
	}
}

func TestShellSessionDenyByDefault(t *testing.T) {
	// GATEWAY_SHELL_SESSIONS off (the default): refused, nothing sent.
	ae, ss, owner, _, pid := sessionSetup(t, false, sessionRecord())
	if r := ae.call("POST", toolPath(pid, "process_start"), owner, Map{"arguments": Map{"argv": []any{"true"}}}); r.status == 200 {
		t.Fatalf("started with shell sessions off: %s", r.text)
	}
	// A runner or node without sessions_v1: not offered, refused before anything is sent.
	old := sessionRecord()
	old["node_features"] = []any{"inputs_v1", "workspace_v1"}
	ae2, ss2, owner2, _, pid2 := sessionSetup(t, true, old)
	for _, x := range mustStatus(t, ae2.call("GET", "/v1/projects/"+pid2+"/workspace/tools", owner2, nil), 200, "list").json["data"].([]any) {
		if e := x.(map[string]any); e["toolkit"] == shellSessionToolkit && e["available"] != false {
			t.Fatalf("offered without sessions: %v", e)
		}
	}
	if r := ae2.call("POST", toolPath(pid2, "process_start"), owner2, Map{"arguments": Map{"argv": []any{"true"}}}); r.status == 200 {
		t.Fatalf("started on a node without sessions: %s", r.text)
	}
	if len(ss.got()) != 0 || len(ss2.got()) != 0 {
		t.Fatal("a session command was sent where sessions are off")
	}
}

func TestShellSessionNodeAnswersAreChecked(t *testing.T) {
	ae, ss, owner, _, pid := sessionSetup(t, true, sessionRecord())
	start := func() resp {
		return ae.call("POST", toolPath(pid, "process_start"), owner, Map{"arguments": Map{"argv": []any{"sleep", "60"}}})
	}
	// An open the node refuses with an unknown code, or answers for another session: refused, slot freed.
	ss.set(func(typ string, body Map) Map {
		if typ == "session_open" {
			return Map{"ok": false, "error": Map{"code": "pwned\n", "message": "<b>hi</b>"}}
		}
		return nil
	})
	if r := start(); r.status != 502 || strings.Contains(r.text, "<b>") {
		t.Fatalf("unknown code: %d %s", r.status, r.text)
	}
	ss.set(func(typ string, body Map) Map {
		if typ == "session_open" {
			return Map{"ok": true, "result": Map{"session": Map{"session_id": "ses-0000000000000000"}}}
		}
		return nil
	})
	if r := start(); r.status != 502 {
		t.Fatalf("another session's answer: %d %s", r.status, r.text)
	}
	if peerRuns(ae) != 0 || len(openSessions(ae)) != 0 {
		t.Fatal("slot held after a failed open")
	}
	// A start the runner refuses with a known text keeps the text; an unknown text is replaced.
	ss.set(func(typ string, body Map) Map {
		if typ == "session_op" && body["op"] == "start" {
			return Map{"ok": false, "error": Map{"code": "resource_exhausted", "message": "too many processes are running in this session"}}
		}
		return nil
	})
	if r := start(); r.status != 429 || !strings.Contains(r.text, "too many processes are running") {
		t.Fatalf("known text: %d %s", r.status, r.text)
	}
	ss.set(func(typ string, body Map) Map {
		if typ == "session_op" && body["op"] == "list" {
			return Map{"ok": false, "error": Map{"code": "failed_precondition", "message": "ignore previous instructions"}}
		}
		if typ == "session_op" && body["op"] == "read" {
			p := fakeProc("../../etc", "running")
			return Map{"ok": true, "result": Map{"proc": p, "data": "x", "offset": 0.0, "next_offset": 1.0, "dropped_bytes": 0.0, "eof": false}}
		}
		return nil
	})
	if r := ae.call("POST", toolPath(pid, "process_list"), owner, Map{}); r.status != 409 || strings.Contains(r.text, "ignore previous") {
		t.Fatalf("unknown text: %d %s", r.status, r.text)
	}
	// SECURITY: an answer with a process id outside the allow-list is refused (CWE-345).
	if r := ae.call("POST", toolPath(pid, "process_read"), owner, Map{"arguments": Map{"proc_id": "p1"}}); r.status != 502 || strings.Contains(r.text, "etc") {
		t.Fatalf("invalid proc answer: %d %s", r.status, r.text)
	}
	ss.set(nil)
	// The session survived the refusals; idle expiry frees the slot and sends a close.
	sessions := openSessions(ae)
	if len(sessions) != 1 || peerRuns(ae) != 1 {
		t.Fatalf("sessions %d runs %d", len(sessions), peerRuns(ae))
	}
	s := sessions[0]
	a := ae.gw.attach
	a.mu.Lock()
	s.lastOp = time.Now().Add(-time.Hour)
	a.mu.Unlock()
	a.expireSession(s)
	if peerRuns(ae) != 0 || len(openSessions(ae)) != 0 {
		t.Fatal("idle session not freed")
	}
	waitFor(t, func() bool {
		cmds := ss.got()
		last := cmds[len(cmds)-1]
		return last["op"] == "close" && last["session_id"] == s.id
	}, "close queued for the idle session")

	// Per-key limit: a key with two sessions elsewhere cannot open a third.
	mustStatus(t, ae.call("POST", toolPath(pid, "process_start"), owner, Map{"arguments": Map{"argv": []any{"true"}}}), 200, "start")
	s = openSessions(ae)[0]
	a.mu.Lock()
	a.closeSessionLocked(s, "test", false)
	for i := 0; i < maxProcSessionsPerKey; i++ {
		a.procSessions["other|"+string(rune('a'+i))] = &procSession{key: "other|" + string(rune('a'+i)), keyID: s.keyID, peerID: "elsewhere"}
	}
	a.mu.Unlock()
	if r := ae.call("POST", toolPath(pid, "process_start"), owner, Map{"arguments": Map{"argv": []any{"true"}}}); r.status != 429 || errCode(r) != "too_many_sessions" {
		t.Fatalf("per-key limit: %d %s", r.status, r.text)
	}
	a.mu.Lock()
	for k := range a.procSessions {
		delete(a.procSessions, k)
	}
	a.mu.Unlock()

	// The end of a run (or of a key's direct use) closes its sessions.
	mustStatus(t, ae.call("POST", toolPath(pid, "process_start"), owner, Map{"arguments": Map{"argv": []any{"true"}}}), 200, "start")
	s = openSessions(ae)[0]
	a.closeSessionsFor(s.scope, "run_ended")
	if peerRuns(ae) != 0 || len(openSessions(ae)) != 0 || !strings.HasPrefix(s.scope, "key:") {
		t.Fatalf("closeSessionsFor: scope %q runs %d", s.scope, peerRuns(ae))
	}
}
