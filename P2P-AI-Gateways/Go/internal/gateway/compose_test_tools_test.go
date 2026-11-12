// compose_test_tools_test.go covers the compose-test toolkit (compose_test_tools.go) with the fake node of
// node_attach_test.go, which verifies the gateway's signature on every command it is sent.
//
// What it checks: the "compose" capability record (a broker that has a network or no usable engine is not used); the
// setting (off by default, needs the node listener, workspace tools and an EXEC policy); deny by default on the
// route, in runs, in the registry view and in MCP; the signed command holds only the sanitized document, the check
// and a time limit lowered to the node's own; the answer is built from fixed fields of a node's result, and hostile
// or failing answers are bounded and never repeat the node's message; one test per node; trust levels; and agent
// runs: every call waits for the owner and Auto-approve never approves it.
package gateway

import (
	"regexp"
	"strings"
	"sync"
	"testing"
)

// composeNode answers compose_up_test like a node with a compose broker (or as reply says) and passes every other
// command to a toolNode, whose reply serves the project's files.
type composeNode struct {
	tn    *toolNode
	f     *fakeNode
	mu    sync.Mutex
	reqs  []Map
	reply func(body Map) Map // nil: an honest pass; a nil answer: never answer
}

func (n *composeNode) handle(cmd Map) {
	if cmd["type"] != "compose_up_test" {
		n.tn.handle(cmd)
		return
	}
	cid := cmd["command_id"].(string)
	body := cmd["compose_up_test"].(Map)
	n.mu.Lock()
	n.reqs = append(n.reqs, body)
	reply := n.reply
	n.mu.Unlock()
	go func() {
		res := honestCompose(body)
		if reply != nil {
			res = reply(body)
		}
		if res == nil {
			return
		}
		res["command_id"] = cid
		n.f.post("/v1/node/command_result", n.f.token, res)
	}()
}

func (n *composeNode) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.reqs)
}

func (n *composeNode) last() Map {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.reqs[len(n.reqs)-1]
}

func (n *composeNode) set(reply func(body Map) Map) {
	n.mu.Lock()
	n.reply = reply
	n.mu.Unlock()
}

const composeLog = "LOG-LINE-41c2 app started"

var composeID = "sha256:" + strings.Repeat("ab", 32)

// honestCompose is a broker's answer for a test that passed.
func honestCompose(body Map) Map {
	return Map{"ok": true, "result": Map{"request_id": body["request_id"], "outcome": "passed",
		"services": []any{Map{"name": "app", "image": "busybox:1.37", "image_id": composeID, "state": "exited",
			"exit_code": 0.0, "oom_killed": false, "logs": composeLog, "logs_truncated": false}},
		"check":   Map{"service": "app", "mode": "exec", "exit_code": 0.0, "output": "ok\n", "output_truncated": false},
		"skipped": []any{}, "findings": []any{}, "duration_ms": 4321.0, "cleanup": "complete", "engine": "29.9.2"}}
}

// composeRecord is the "compose" capability of a node whose broker has no network and a usable engine.
func composeRecord() Map {
	return Map{"version": "0.1.0", "network": "none", "tools": []any{"compose_up_test"},
		"engine": Map{"ok": true, "version": "29.9.2", "api_version": "1.47", "min_version": "1.24"},
		"limits": Map{"max_services": 8.0, "max_timeout_s": 300.0, "memory_budget_bytes": 2147483648.0, "cpu_budget": 2.0,
			"max_concurrent": 1.0, "log_bytes": 16384.0, "output_bytes": 32768.0},
		"registries": []any{"docker.io", "ghcr.io", "quay.io"}}
}

// composeFiles are the project files the fake node serves to read_file.
var composeFiles = map[string]string{
	"docker-compose.yml": "services:\n  app:\n    image: busybox:1.37\n    command: [\"sh\", \"-c\", \"echo hi\"]\n    volumes:\n      - /:/host\n    ports: ['8080:80']\n  db:\n    image: quay.io/fedora/postgresql-16:latest\n",
	"empty.yml":          "services: {}\n",
	"notes.txt":          "this is not a compose file: [\n",
}

// composeSetup attaches a node with record as its compose capability and copies a project to it.
func composeSetup(t *testing.T, on bool, record Map, mod func(*Config)) (*attachEnv, *composeNode, string, string, string) {
	t.Helper()
	ae := agentEnv(t, func(c *Config) {
		c.ComposeTests, c.Exec, c.RunProbe = on, "all", "off"
		if mod != nil {
			mod(c)
		}
	})
	f := newFakeNode(t, ae)
	cn := &composeNode{tn: &toolNode{m: &materializer{f: f}}, f: f}
	caps := toolCaps(false)
	if record != nil {
		caps["compose"] = record
	}
	f.extraCaps, f.onCmd = caps, cn.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	owner, viewer, pid := copiedProject(t, ae)
	files := map[string]string{}
	for k, v := range composeFiles {
		files[k] = v
	}
	cn.tn.set((&patchNode{files: files}).reply, nil)
	newScript(f) // a run without a script gets no model step by accident
	return ae, cn, owner, viewer, pid
}

// composeEntry returns the compose_up_test entry of the project's tool list, or nil when it is not listed.
func composeEntry(t *testing.T, ae *attachEnv, key, pid string) map[string]any {
	t.Helper()
	for _, x := range mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", key, nil), 200, "list").json["data"].([]any) {
		if e := x.(map[string]any); e["name"] == "compose_up_test" {
			return e
		}
	}
	return nil
}

func composeCall(ae *attachEnv, key, pid string, args Map, hdr ...string) resp {
	return ae.call("POST", toolPath(pid, "compose_up_test"), key, Map{"arguments": args}, hdr...)
}

func TestParseComposeCaps(t *testing.T) {
	if c, err := parseComposeCaps(nil); c != nil || err != nil {
		t.Fatalf("absent record: %v %v", c, err)
	}
	c, err := parseComposeCaps(composeRecord())
	if err != nil || c.Version != "0.1.0" || c.Engine != "29.9.2" || c.MaxTimeoutS != 300 || c.MaxServices != 8 {
		t.Fatalf("valid record: %+v %v", c, err)
	}
	// SECURITY: a broker with a network (P2P_COMPOSE_ALLOW_NETWORK, DEV ONLY), an engine that cannot run tests, or
	// odd fields means no tests (fail closed, NIST SC-7, CWE-20).
	for name, mod := range map[string]func(Map){
		"network internal":   func(m Map) { m["network"] = "internal" },
		"network missing":    func(m Map) { delete(m, "network") },
		"no compose tool":    func(m Map) { m["tools"] = []any{"web_fetch"} },
		"engine not ok":      func(m Map) { m["engine"].(Map)["ok"] = false },
		"engine ok a string": func(m Map) { m["engine"].(Map)["ok"] = "true" },
		"engine version":     func(m Map) { m["engine"].(Map)["version"] = "29.9.2\nX" },
		"bad version":        func(m Map) { m["version"] = "latest" },
		"timeout too long":   func(m Map) { m["limits"].(Map)["max_timeout_s"] = 3600.0 },
		"timeout too short":  func(m Map) { m["limits"].(Map)["max_timeout_s"] = 5.0 },
		"timeout fraction":   func(m Map) { m["limits"].(Map)["max_timeout_s"] = 99.5 },
		"no services":        func(m Map) { m["limits"].(Map)["max_services"] = 0.0 },
		"too many services":  func(m Map) { m["limits"].(Map)["max_services"] = 17.0 },
		"no limits":          func(m Map) { delete(m, "limits") },
	} {
		m := composeRecord()
		mod(m)
		if c, err := parseComposeCaps(m); err == nil || c != nil {
			t.Errorf("%s: accepted %+v", name, c)
		}
	}
	if c, err := parseComposeCaps("none"); err == nil || c != nil {
		t.Fatal("a string record was accepted")
	}
}

func TestComposeTestsConfig(t *testing.T) {
	base := func() *Config {
		return &Config{ComposeTests: true, NodeListen: "127.0.0.1:0", WorkspaceTools: true, Exec: "admin"}
	}
	if err := validComposeConfig(base()); err != nil {
		t.Fatalf("valid settings: %v", err)
	}
	for name, mod := range map[string]func(*Config){
		"no node listener":   func(c *Config) { c.NodeListen = "" },
		"no workspace tools": func(c *Config) { c.WorkspaceTools = false },
		"exec off":           func(c *Config) { c.Exec = "off" },
		"exec empty":         func(c *Config) { c.Exec = "" },
	} {
		c := base()
		mod(c)
		if err := validComposeConfig(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := validComposeConfig(&Config{}); err != nil {
		t.Fatalf("off needs nothing else: %v", err)
	}
	// Only an explicit yes turns the toolkit on.
	for v, want := range map[string]bool{"": false, "false": false, "no": false, "maybe": false, "1": true, "TRUE": true, " yes ": true, "on": true} {
		env := map[string]string{"GATEWAY_COMPOSE_TESTS": v}
		c, _ := ConfigFromEnv(func(s string) string { return env[s] })
		if c.ComposeTests != want {
			t.Errorf("GATEWAY_COMPOSE_TESTS=%q: %v, want %v", v, c.ComposeTests, want)
		}
	}
}

// TestComposeUpTestDenyByDefault: with GATEWAY_COMPOSE_TESTS off (the default) the toolkit is not listed, cannot be
// named in a run and is refused when called; an EXEC policy that does not cover the key and the viewer role are
// refused too. MCP sessions never get the tool. Nothing reaches a node in any case.
func TestComposeUpTestDenyByDefault(t *testing.T) {
	ae, cn, owner, viewer, pid := composeSetup(t, false, composeRecord(), nil)
	if e := composeEntry(t, ae, owner, pid); e != nil {
		t.Fatalf("compose_up_test is listed with compose tests off: %v", e)
	}
	args := Map{"path": "docker-compose.yml"}
	if r := mustStatus(t, composeCall(ae, owner, pid, args), 503, "off"); errCode(r) != "service_unavailable" {
		t.Fatalf("off: %s", r.text)
	}
	if r := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "compose_up_test")), 400, "run, off"); errCode(r) != "unknown_tool" {
		t.Fatalf("run with the toolkit off: %s", r.text)
	}
	for _, kit := range mustStatus(t, ae.call("GET", "/v1/toolkits", owner, nil), 200, "toolkits").json["data"].([]any) {
		if kit.(map[string]any)["name"] == composeTestToolkit {
			t.Fatal("the compose-test toolkit is in the registry view with compose tests off")
		}
	}
	// SECURITY: MCP sessions have no approval path, so they never get the tool, whatever the switch says.
	allOn := &Gateway{Cfg: Config{ComposeTests: true, WorkspaceTools: true, Exec: "all"}}
	if _, offered := mcpSessionTool(allOn, &mcpSession{Access: "write"}, "compose_up_test"); offered || modelToolKindOK(toolKindCompose) {
		t.Fatal("compose_up_test is offered to MCP sessions")
	}

	ae2, cn2, owner2, viewer2, pid2 := composeSetup(t, true, composeRecord(), func(c *Config) { c.Exec = "admin" })
	if e := composeEntry(t, ae2, owner2, pid2); e == nil || e["allowed"] != false || e["access"] != "exec" || e["kind"] != toolKindCompose {
		t.Fatalf("entry for a user key with EXEC admin: %v", e)
	}
	if r := mustStatus(t, composeCall(ae2, owner2, pid2, args), 403, "EXEC admin, user key"); errCode(r) != "exec_not_allowed" {
		t.Fatalf("EXEC admin: %s", r.text)
	}
	if r := ae2.call("POST", "/v1/agents/runs", owner2, runBody(pid2, "compose_up_test")); r.status < 400 {
		t.Fatalf("a run with EXEC admin and a user key started: %s", r.text)
	}
	// Running a stack needs the editor role, like every exec tool.
	if r := composeCall(ae2, viewer2, pid2, args); r.status != 403 {
		t.Fatalf("viewer: %d %s", r.status, r.text)
	}
	if r := composeCall(ae, viewer, pid, args); r.status != 403 && r.status != 503 {
		t.Fatalf("viewer, off: %d %s", r.status, r.text)
	}
	if cn.count() != 0 || cn2.count() != 0 {
		t.Fatal("a compose test reached a node although the call was not allowed")
	}
}

func TestComposeUpTestRoute(t *testing.T) {
	ae, cn, owner, viewer, pid := composeSetup(t, true, composeRecord(), nil)
	e := composeEntry(t, ae, owner, pid)
	if e == nil || e["kind"] != toolKindCompose || e["access"] != "exec" || e["available"] != true || e["allowed"] != true || e["toolkit"] != composeTestToolkit {
		t.Fatalf("list entry: %v", e)
	}
	if v := composeEntry(t, ae, viewer, pid); v == nil || v["allowed"] != false {
		t.Fatalf("list entry for a viewer: %v", v)
	}
	// The registry view names the class and the approval rule.
	found := false
	for _, kit := range mustStatus(t, ae.call("GET", "/v1/toolkits", owner, nil), 200, "toolkits").json["data"].([]any) {
		k := kit.(map[string]any)
		if k["name"] != composeTestToolkit {
			continue
		}
		tool := k["tools"].([]any)[0].(map[string]any)
		found = k["kind"] == toolKindCompose && k["version"] == composeTestToolkitVersion && k["runner"] == true &&
			tool["name"] == "compose_up_test" && tool["access"] == "exec" && tool["approval"] == "required" && tool["agent_runs"] == true
	}
	if !found {
		t.Fatal("the compose-test toolkit is missing from /v1/toolkits or has the wrong class")
	}

	check := Map{"service": "app", "command": []any{"sh", "-c", "wget -qO- http://db:5432/ || true"}}
	r := mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml", "check": check, "timeout_s": 120.0}), 200, "test")
	// The signed command: the SANITIZED document (no host path, no published port), the check, the caller's origin,
	// the time limit and a labelled request id.
	cmd := cn.last()
	if id, _ := cmd["request_id"].(string); !regexp.MustCompile(`^ct_[0-9a-f]{16}$`).MatchString(id) || len(cmd) != 5 ||
		cmd["origin"] != "public" || cmd["timeout_s"] != 120.0 {
		t.Fatalf("compose_up_test command: %v", cmd)
	}
	app := cmd["compose"].(Map)["services"].(Map)["app"].(Map)
	if app["ports"] != nil || app["volumes"] != nil || app["network_mode"] != nil || app["image"] != "busybox:1.37" {
		t.Fatalf("the command holds an unsafe service: %v", app)
	}
	if c := cmd["check"].(Map); c["service"] != "app" || len(c["command"].([]any)) != 3 {
		t.Fatalf("check: %v", c)
	}
	s := structuredOf(t, r)
	if r.json["object"] != "workspace.tool_result" || r.json["tool"] != "compose_up_test" || r.json["toolkit"] != composeTestToolkit ||
		r.json["untrusted"] != true || r.json["is_error"] != false || r.json["project_id"] != pid || r.json["peer"] == nil {
		t.Fatalf("answer: %s", r.text)
	}
	svc := s["services"].([]any)[0].(map[string]any)
	if s["outcome"] != "passed" || s["passed"] != true || s["notice"] != composeNotice || s["verdict"] != "changed" ||
		len(s["findings"].([]any)) < 2 || s["timeout_s"] != 120.0 || s["cleanup"] != "complete" || s["engine"] != "29.9.2" ||
		s["duration_ms"] != 4321.0 || svc["name"] != "app" || svc["logs"] != composeLog || svc["image_id"] != composeID ||
		svc["exit_code"] != 0.0 || s["check"].(map[string]any)["output"] != "ok\n" {
		t.Fatalf("result: %v", s)
	}
	if strings.Contains(r.text, "/host") {
		t.Fatalf("the answer repeats a removed host path: %s", r.text)
	}

	// The time limit: the default, and a wish above the node's own limit is lowered to it.
	s = structuredOf(t, mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml"}), 200, "default"))
	if cn.last()["timeout_s"] != 300.0 || s["timeout_s"] != 300.0 || cn.last()["check"] != nil {
		t.Fatalf("default limit: %v / %v", cn.last(), s["timeout_s"])
	}
	mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml", "timeout_s": 600.0}), 200, "long")
	if cn.last()["timeout_s"] != 300.0 {
		t.Fatalf("a wish above the node's limit was not lowered: %v", cn.last()["timeout_s"])
	}
	// A check without a command waits for the service to exit.
	mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml", "check": Map{"service": "db"}}), 200, "exit check")
	if c := cn.last()["check"].(Map); c["service"] != "db" || c["command"] != nil {
		t.Fatalf("exit check: %v", c)
	}
	sent := cn.count()

	// Bad arguments are refused before anything is sent; the messages never repeat a value (CWE-209).
	for name, args := range map[string]Map{
		"no path":           {},
		"unknown argument":  {"path": "docker-compose.yml", "privileged": true},
		"timeout too short": {"path": "docker-compose.yml", "timeout_s": 10.0},
		"timeout too long":  {"path": "docker-compose.yml", "timeout_s": 601.0},
		"timeout fraction":  {"path": "docker-compose.yml", "timeout_s": 60.5},
		"check not object":  {"path": "docker-compose.yml", "check": "app"},
		"check bad name":    {"path": "docker-compose.yml", "check": Map{"service": "../app"}},
		"check unknown key": {"path": "docker-compose.yml", "check": Map{"service": "app", "user": "root"}},
		"check no service":  {"path": "docker-compose.yml", "check": Map{"service": "nosuchsvc"}},
		"command not list":  {"path": "docker-compose.yml", "check": Map{"service": "app", "command": "sh -c id"}},
		"command empty":     {"path": "docker-compose.yml", "check": Map{"service": "app", "command": []any{}}},
		"command not text":  {"path": "docker-compose.yml", "check": Map{"service": "app", "command": []any{"sh", 7.0}}},
		"command NUL":       {"path": "docker-compose.yml", "check": Map{"service": "app", "command": []any{"a\x00b"}}},
		"path traversal":    {"path": "../etc/compose.yml"},
	} {
		r := composeCall(ae, owner, pid, args)
		// A field name is named back only through safeField (short and plain); a value never is.
		if r.status != 400 || strings.Contains(r.text, "nosuchsvc") || strings.Contains(r.text, "sh -c id") {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}
	// A file that cannot be tested, or read, is a tool error the caller can fix; nothing is sent.
	for path, code := range map[string]string{"empty.yml": "invalid_compose", "notes.txt": "invalid_compose", "missing.yml": "read_failed"} {
		if r := mustStatus(t, composeCall(ae, owner, pid, Map{"path": path}), 200, path); r.json["is_error"] != true || patchErrCode(r) != code {
			t.Errorf("%s: want %s, got %s", path, code, r.text)
		}
	}
	if cn.count() != sent {
		t.Fatalf("a refused call reached the node: %d commands, want %d", cn.count(), sent)
	}

	// A test that ran and failed is a failing result, like run_tests with a non-zero exit.
	cn.set(func(body Map) Map {
		res := honestCompose(body)
		res["result"].(Map)["outcome"] = "failed"
		res["result"].(Map)["check"].(Map)["exit_code"] = 1.0
		return res
	})
	s = structuredOf(t, mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml"}), 200, "failed"))
	if s["outcome"] != "failed" || s["passed"] != false || s["check"].(map[string]any)["exit_code"] != 1.0 {
		t.Fatalf("failed test: %v", s)
	}
}

// TestComposeUpTestNodeAnswers: every field of a node's answer is checked and bounded; a broker's refusal is told in
// the gateway's own words; the node's message never reaches the caller.
func TestComposeUpTestNodeAnswers(t *testing.T) {
	ae, cn, owner, _, pid := composeSetup(t, true, composeRecord(), nil)
	args := Map{"path": "docker-compose.yml"}

	// SECURITY: hostile fields are dropped or cut (CWE-20, CWE-400, OWASP LLM05).
	cn.set(func(body Map) Map {
		res := honestCompose(body)
		r := res["result"].(Map)
		r["reason"] = "line one\nline two \x1b[31m" + strings.Repeat("r", 400)
		r["engine"] = "29.9.2; rm -rf /"
		r["cleanup"] = "maybe"
		r["duration_ms"] = -5.0
		r["extra"] = "EXTRA-FIELD-9f1"
		r["skipped"] = []any{"web", "Bad Name!", 7.0}
		r["services"] = []any{
			Map{"name": "app", "image": "busybox:1.37\nX", "image_id": "sha256:short", "state": "Running!", "health": "healthy",
				"exit_code": 1e9, "oom_killed": true, "logs": strings.Repeat("é", 10000) + "\xff", "secret": "EXTRA-FIELD-9f1"},
			Map{"name": "../evil", "logs": "x"},
			"not an object",
		}
		r["check"] = Map{"service": "app", "mode": "shell", "exit_code": "0", "output": strings.Repeat("o", 40000)}
		return res
	})
	r := mustStatus(t, composeCall(ae, owner, pid, args), 200, "hostile")
	s := structuredOf(t, r)
	svcs := s["services"].([]any)
	svc := svcs[0].(map[string]any)
	ck := s["check"].(map[string]any)
	if strings.Contains(r.text, "EXTRA-FIELD-9f1") || strings.Contains(r.text, "rm -rf") || s["cleanup"] != nil || s["engine"] != nil ||
		s["duration_ms"] != nil || len(svcs) != 1 || svc["image"] != nil || svc["image_id"] != nil || svc["state"] != nil ||
		svc["health"] != "healthy" || svc["exit_code"] != nil || svc["oom_killed"] != true || svc["logs_truncated"] != true ||
		len(svc["logs"].(string)) > composeMaxLogBytes || ck["mode"] != nil || ck["exit_code"] != nil ||
		len(ck["output"].(string)) != composeMaxOutputBytes || ck["output_truncated"] != true ||
		len(s["skipped"].([]any)) != 1 || s["skipped"].([]any)[0] != "web" {
		t.Fatalf("hostile answer: %v", s)
	}
	if reason := s["reason"].(string); strings.ContainsAny(reason, "\n\x1b") || len(reason) > 200 {
		t.Fatalf("reason: %q", reason)
	}

	// A broker's refusal: the gateway's own sentence for the reason; the node's message is not passed on (CWE-209).
	refuse := func(code, reason string) {
		cn.set(func(Map) Map {
			res := Map{"ok": false, "error": Map{"code": code, "message": "NODE-MESSAGE-77 /home/someone/secret"}}
			if reason != "" {
				res["error_reason"] = reason
			}
			return res
		})
	}
	for _, c := range []struct{ code, reason, want string }{
		{"refused", "registry", composeRefusals["registry"]},
		{"refused", "network_unsafe", composeRefusals["network_unsafe"]},
		{"pull_failed", "rate_limited", composeRefusals["rate_limited"]},
		{"refused", "Bad Reason!", composeCodeText["refused"]},
		{"timeout", "", composeCodeText["timeout"]},
		{"invalid_argument", "", composeCodeText["invalid_argument"]},
	} {
		refuse(c.code, c.reason)
		r := mustStatus(t, composeCall(ae, owner, pid, args), 200, c.code)
		em := structuredOf(t, r)["error"].(map[string]any)
		if r.json["is_error"] != true || em["code"] != c.code || em["message"] != c.want || strings.Contains(r.text, "NODE-MESSAGE-77") {
			t.Errorf("%s/%s: %s", c.code, c.reason, r.text)
		}
		if c.reason == "Bad Reason!" && em["reason"] != nil {
			t.Errorf("an invalid reason was passed on: %v", em)
		}
	}
	// The node's own policy and failures are gateway errors with fixed codes.
	for _, c := range []struct {
		code, msg string
		status    int
		want      string
	}{
		{"permission_denied", "origin_denied", 403, "origin_denied"},
		{"permission_denied", "compose_tests_disabled", 409, "compose_unavailable"},
		{"resource_exhausted", "", 503, "busy"},
		{"unavailable", "", 503, "unavailable"},
		{"internal", "", 502, "node_error"},
		{"replay", "", 502, "node_error"},
		{"something_new", "", 502, "node_error"},
	} {
		msg := c.msg
		if msg == "" {
			msg = "NODE-MESSAGE-77 /home/someone/secret"
		}
		cn.set(func(Map) Map { return Map{"ok": false, "error": Map{"code": c.code, "message": msg}} })
		r := composeCall(ae, owner, pid, args)
		if r.status != c.status || errCode(r) != c.want || strings.Contains(r.text, "NODE-MESSAGE-77") {
			t.Errorf("%s %s: %d %s", c.code, c.msg, r.status, r.text)
		}
	}
	// An answer without a valid outcome is not a result.
	for name, res := range map[string]Map{
		"no result":       {"ok": true},
		"unknown outcome": {"ok": true, "result": Map{"outcome": "great"}},
		"result a string": {"ok": true, "result": "passed"},
	} {
		cn.set(func(Map) Map { return res })
		if r := composeCall(ae, owner, pid, args); r.status != 502 || errCode(r) != "node_error" {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}
}

// TestComposeUpTestNeedsAnIsolatedBroker: no record, a broker with a network or without a usable engine, or a node
// that allows fewer services than the file has, gets no test.
func TestComposeUpTestNeedsAnIsolatedBroker(t *testing.T) {
	withNet := composeRecord()
	withNet["network"] = "internal"
	noEngine := composeRecord()
	noEngine["engine"].(Map)["ok"] = false
	for name, record := range map[string]Map{"no record": nil, "broker with a network": withNet, "engine not usable": noEngine} {
		ae, cn, owner, _, pid := composeSetup(t, true, record, nil)
		if e := composeEntry(t, ae, owner, pid); e == nil || e["available"] != false || e["allowed"] != true {
			t.Fatalf("%s: list entry %v", name, e)
		}
		r := mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml"}), 409, name)
		if errCode(r) != "compose_unavailable" || cn.count() != 0 {
			t.Fatalf("%s: %s, %d commands", name, r.text, cn.count())
		}
	}
	small := composeRecord()
	small["limits"].(Map)["max_services"] = 1.0
	ae, cn, owner, _, pid := composeSetup(t, true, small, nil)
	if r := composeCall(ae, owner, pid, Map{"path": "docker-compose.yml"}); r.status != 409 || errCode(r) != "compose_unavailable" || cn.count() != 0 {
		t.Fatalf("two services on a node that allows one: %d %s", r.status, r.text)
	}
}

// TestComposeUpTestOneAtATime: a node runs one test at a time; a second call is told to retry.
func TestComposeUpTestOneAtATime(t *testing.T) {
	ae, cn, owner, _, pid := composeSetup(t, true, composeRecord(), nil)
	release := make(chan struct{})
	cn.set(func(body Map) Map {
		<-release
		return honestCompose(body)
	})
	first := make(chan resp, 1)
	go func() { first <- composeCall(ae, owner, pid, Map{"path": "docker-compose.yml"}) }()
	waitUntil(t, "the first test on the node", func() bool { return cn.count() == 1 })
	r := mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml"}), 503, "second test")
	if errCode(r) != "busy" || r.h.Get("Retry-After") == "" || cn.count() != 1 {
		t.Fatalf("second test: %s (retry %q), %d commands", r.text, r.h.Get("Retry-After"), cn.count())
	}
	close(release)
	if r := <-first; r.status != 200 || r.json["is_error"] != false {
		t.Fatalf("first test: %d %s", r.status, r.text)
	}
	// The slot is free again.
	cn.set(nil)
	mustStatus(t, composeCall(ae, owner, pid, Map{"path": "docker-compose.yml"}), 200, "after the first")
}

// TestComposeUpTestTrustLevels: the document is the caller's data, so it never goes to a node below the caller's
// level.
func TestComposeUpTestTrustLevels(t *testing.T) {
	ae, cn, owner, _, pid := composeSetup(t, true, composeRecord(), nil)
	args := Map{"path": "docker-compose.yml"}
	mustStatus(t, composeCall(ae, owner, pid, args), 200, "trusted key, trusted node")
	eq(t, cn.count(), 1, "tests")
	wantNoEligible(t, composeCall(ae, owner, pid, args, "X-P2P-Trust", "private"), "header raised to private")
	nodes := attachedNodes(ae.gw)
	if len(nodes) != 1 {
		t.Fatalf("attached nodes: %d", len(nodes))
	}
	eq(t, setTrust(ae.env, adminKey, nodes[0].ID, "public").status, 200, "lower")
	wantNoEligible(t, composeCall(ae, owner, pid, args), "lowered node")
	if e := composeEntry(t, ae, owner, pid); e == nil || e["available"] != false {
		t.Fatalf("listed as available on a lowered node: %v", e)
	}
	eq(t, cn.count(), 1, "no test went to a node below the caller's level")

	// The compose node's own rule, apart from the copy's: the copy stays on a trusted node without a broker, the
	// broker is on a second node that is then lowered. The file is read, but the test goes nowhere.
	ae, copyNode, owner, _, pid := composeSetup(t, true, nil, nil)
	f2 := newFakeNode(t, ae)
	cn2 := &composeNode{tn: &toolNode{m: &materializer{f: f2}}, f: f2}
	caps := toolCaps(false)
	caps["compose"] = composeRecord()
	f2.extraCaps, f2.onCmd = caps, cn2.handle
	f2.attach(enroll)
	f2.run()
	t.Cleanup(f2.shutdown)
	mustStatus(t, composeCall(ae, owner, pid, args), 200, "broker on the second node")
	eq(t, cn2.count(), 1, "tests on the second node")
	for _, n := range attachedNodes(ae.gw) {
		if n.attachPeer == f2.peer {
			eq(t, setTrust(ae.env, adminKey, n.ID, "public").status, 200, "lower the broker's node")
		}
	}
	reads := copyNode.tn.count()
	wantNoEligible(t, composeCall(ae, owner, pid, args), "broker's node lowered")
	if copyNode.tn.count() != reads+1 || cn2.count() != 1 || copyNode.count() != 0 {
		t.Fatalf("reads %d -> %d, tests %d / %d", reads, copyNode.tn.count(), cn2.count(), copyNode.count())
	}
}

// TestAgentRunComposeApproval: in a run every compose test waits for the owner, who sees the arguments; Auto-approve
// never approves it; after the approval the test runs and the model gets the result.
func TestAgentRunComposeApproval(t *testing.T) {
	ae, cn, owner, _, pid := composeSetup(t, true, composeRecord(), func(c *Config) {
		c.Autopilot, c.AutopilotAutoApprove, c.AutopilotAutoApproveGuard = true, true, false
	})
	if ae.gw.missions == nil || ae.gw.missions.autoApprove == nil {
		t.Fatal("the mission store is not on in this test setup")
	}
	args := Map{"path": "docker-compose.yml", "check": Map{"service": "app"}}
	var after map[string]any
	newScript(cn.f,
		callTools(toolCallOf("compose_up_test", args)),
		func(b Map) []Map { after = toolMessage(t, b); return answer("done") },
	)
	id := startRun(t, ae, owner, runBody(pid, "compose_up_test"))
	a := pendingOf(t, ae, owner, id)
	if a["tool"] != "compose_up_test" || a["access"] != "exec" || a["arguments"].(map[string]any)["path"] != "docker-compose.yml" {
		t.Fatalf("approval: %v", a)
	}
	// SECURITY: Auto-approve leaves it to a person, even with its guard off (OWASP LLM06).
	if tool, _, held, approved := ae.gw.missions.autoApprove(id); approved || tool != "compose_up_test" || !strings.Contains(held, "volunteer") {
		t.Fatalf("auto-approve of a compose test: approved %v, held %q", approved, held)
	}
	if cn.count() != 0 {
		t.Fatal("a compose test was sent before the owner decided")
	}
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	res, _ := after["result"].(map[string]any)
	if cn.count() != 1 || after["is_error"] != false || after["untrusted"] != true || res["outcome"] != "passed" || res["notice"] != composeNotice {
		t.Fatalf("tool message: %v (%d commands)", after, cn.count())
	}
}

// TestComposeRunnerRechecksTheSwitches: the runner itself checks the operator's switch and the exec policy at every
// call, not only the route, so a run that started before the operator changed them cannot send a test (NIST AC-3).
func TestComposeRunnerRechecksTheSwitches(t *testing.T) {
	user, admin := &APIKey{ID: "k1", Role: "user"}, &APIKey{ID: "k2", Role: "admin"}
	for name, c := range map[string]struct {
		cfg  Config
		key  *APIKey
		want string
	}{
		"switch off":            {Config{ComposeTests: false, Exec: "all"}, admin, "service_unavailable"},
		"EXEC admin, user key":  {Config{ComposeTests: true, Exec: "admin"}, user, "exec_not_allowed"},
		"EXEC off":              {Config{ComposeTests: true, Exec: "off"}, admin, "exec_not_allowed"},
		"no key":                {Config{ComposeTests: true, Exec: "all"}, nil, "exec_not_allowed"},
		"gateway without nodes": {Config{ComposeTests: true, Exec: "all"}, admin, ""},
	} {
		a := &nodeAttach{g: &Gateway{Cfg: c.cfg}}
		if name == "gateway without nodes" {
			a = nil
		}
		_, e := runComposeTool(a, &toolCall{key: c.key, tool: composeUpTestTool, args: Map{"path": "docker-compose.yml"}})
		if e == nil || (c.want != "" && e.code != c.want) || (c.want == "" && e.status != 503) {
			t.Errorf("%s: %+v", name, e)
		}
	}
}

func TestComposeFailReason(t *testing.T) {
	for _, c := range []struct {
		st    Map
		want  string
		infra bool
	}{
		{Map{"outcome": "failed"}, "compose test failed", false},
		{Map{"outcome": "disk_budget"}, "compose test disk_budget", true},
		{Map{"outcome": "LOG\nINJECTION"}, "compose test: no outcome", true},
		{Map{"error": Map{"code": "pull_failed"}}, "compose test not run: pull_failed", true},
		{Map{"error": Map{"code": "invalid_compose"}}, "compose test not run: invalid_compose", false},
		{Map{"error": Map{"code": "x\ny"}}, "compose test not run: error", false},
	} {
		if got, infra := composeFailReason(c.st); got != c.want || infra != c.infra {
			t.Errorf("%v: %q %v, want %q %v", c.st, got, infra, c.want, c.infra)
		}
	}
}
