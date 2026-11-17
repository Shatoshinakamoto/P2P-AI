package gateway

// mcp_exec_approvals_test.go tests MCP exec sessions (mcp_exec_approvals.go): sandbox tools offered
// only in ?access=exec sessions under GATEWAY_MCP_EXEC, the exec policy and the editor role; fixed
// read-only sandbox tools run at once; every call that runs caller-chosen code waits for an approval
// of the session's key, bound to the arguments' SHA-256 and used once.
//
// SECURITY: these tests guard the controls listed in mcp_exec_approvals.go: deny by default (NIST
// CM-7), re-authorization (NIST AC-3, CWE-613), human approval per call (OWASP LLM06), digest binding
// (CWE-345), one use (CWE-294), ownership (CWE-639) and bounded state (CWE-770).

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// mcpExecSetup is sandboxToolsSetup with the MCP endpoint and MCP exec sessions on.
func mcpExecSetup(t *testing.T, exec string, mcpExec bool) (*attachEnv, *sandboxToolNode, string, string, string) {
	t.Helper()
	ae, _, sn, owner, viewer, pid := sandboxToolsSetup(t, exec, workspaceRecord(), func(c *Config) {
		c.MCPEndpoint, c.MCPExec = true, mcpExec
	})
	return ae, sn, owner, viewer, pid
}

// approvalsCall sends a request to /v1/projects/{pid}/mcp/approvals for session sid.
func approvalsCall(t *testing.T, ae *attachEnv, method, key, pid, sid string, body any) resp {
	t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, ae.srv.URL+"/v1/projects/"+pid+"/mcp/approvals", rd)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	if sid != "" {
		req.Header.Set("Mcp-Session-Id", sid)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	var j Map
	json.Unmarshal(b, &j)
	return resp{r.StatusCode, j, string(b), r.Header}
}

// callErr runs tools/call and returns the tool error object ("" code when the call succeeded).
func callErr(t *testing.T, c *mcpClient, tool string, args Map) (string, map[string]any) {
	t.Helper()
	isErr, body, _ := toolResult(t, c.request("tools/call", Map{"name": tool, "arguments": args}), tool)
	e, _ := body["error"].(map[string]any)
	if !isErr {
		return "", body
	}
	code, _ := e["code"].(string)
	return code, e
}

func TestMCPExecConfigAndAccess(t *testing.T) {
	// SECURITY: fail closed at start without the endpoint or the exec policy (NIST CM-7).
	for name, env := range map[string]map[string]string{
		"no endpoint": {"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_MCP_EXEC": "on", "GATEWAY_EXEC": "all"},
		"exec off":    {"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_MCP_EXEC": "on", "GATEWAY_MCP_ENDPOINT": "on", "GATEWAY_EXEC": "off"},
	} {
		if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil || !strings.Contains(err.Error(), "GATEWAY_") {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if c, _ := ConfigFromEnv(func(s string) string { return map[string]string{"GATEWAY_ADMIN_KEY": adminKey}[s] }); c.MCPExec {
		t.Fatal("MCP exec on by default")
	}

	// Switch off: an exec session is refused; a write session never lists sandbox tools.
	ae, _, owner, viewer, pid := mcpExecSetup(t, "all", false)
	if r := newMCP(t, ae, owner, pid, "?access=exec").request("initialize", Map{"protocolVersion": "2025-06-18"}); r.status != 403 || errCode(r) != "exec_not_allowed" {
		t.Fatalf("exec session with the switch off: %d %s", r.status, r.text)
	}
	w := newMCP(t, ae, owner, pid, "?access=write")
	w.initialize("2025-06-18")
	if names := strings.Join(toolNames(t, w.request("tools/list", nil)), ","); strings.Contains(names, "run_command") || strings.Contains(names, "git_status") {
		t.Fatalf("write session lists sandbox tools: %s", names)
	}
	wantRPCError(t, w.request("tools/call", Map{"name": "run_command", "arguments": Map{"argv": []any{"true"}}}), 200, rpcInvalidParams, "run_command in a write session")
	if r := approvalsCall(t, ae, "GET", owner, pid, w.sid, nil); r.status != 503 {
		t.Fatalf("approvals with the switch off: %d %s", r.status, r.text)
	}

	// Switch on: a viewer gets no exec session (AC-6).
	ae, _, owner, viewer, pid = mcpExecSetup(t, "all", true)
	if r := newMCP(t, ae, viewer, pid, "?access=exec").request("initialize", Map{"protocolVersion": "2025-06-18"}); r.status != 403 {
		t.Fatalf("viewer exec session: %d %s", r.status, r.text)
	}
	// Exec policy "admin": a project key is not covered.
	ae2, _, owner2, _, pid2 := mcpExecSetup(t, "admin", true)
	if r := newMCP(t, ae2, owner2, pid2, "?access=exec").request("initialize", Map{"protocolVersion": "2025-06-18"}); r.status != 403 || errCode(r) != "exec_not_allowed" {
		t.Fatalf("exec policy admin: %d %s", r.status, r.text)
	}

	// The exec session lists sandbox tools with their approval rule, and /v1/toolkits says so.
	c := newMCP(t, ae, owner, pid, "?access=exec")
	c.initialize("2025-06-18")
	rules := map[string]string{}
	for _, x := range rpcResult(t, c.request("tools/list", nil), "tools/list")["tools"].([]any) {
		m := x.(map[string]any)
		rules[m["name"].(string)] = m["_meta"].(map[string]any)["p2p-ai/approval"].(string)
		if m["name"] == "run_command" && m["annotations"].(map[string]any)["destructiveHint"] != true {
			t.Fatalf("run_command annotations: %v", m)
		}
	}
	eq(t, rules["run_command"], "required", "run_command rule")
	eq(t, rules["git_status"], "auto", "git_status rule")
	eq(t, rules["write_file"], "session", "write_file rule")
	eq(t, rules["read_file"], "auto", "read_file rule")
	for _, x := range toolkitEntry(t, mustStatus(t, ae.call("GET", "/v1/toolkits", owner, nil), 200, "toolkits"), "exec-sandbox")["tools"].([]any) {
		if x.(map[string]any)["mcp_sessions"] != true {
			t.Fatalf("mcp_sessions with MCP exec on: %v", x)
		}
	}
}

func TestMCPExecApprovalFlow(t *testing.T) {
	ae, sn, owner, viewer, pid := mcpExecSetup(t, "all", true)
	c := newMCP(t, ae, owner, pid, "?access=exec")
	c.initialize("2025-06-18")

	// A fixed read-only git tool runs at once.
	if code, e := callErr(t, c, "git_status", Map{}); code != "" {
		t.Fatalf("git_status: %s %v", code, e)
	}
	eq(t, sn.count(), 1, "jobs after git_status")

	// run_command waits: approval_pending with the id and digest, nothing reaches the sandbox.
	args := Map{"argv": []any{"python3", "check.py"}}
	code, e := callErr(t, c, "run_command", args)
	if code != "approval_pending" || !agentApprovalIDRe.MatchString(e["approval_id"].(string)) || !agentDigestRe.MatchString(e["arguments_sha256"].(string)) {
		t.Fatalf("first call: %s %v", code, e)
	}
	id, digest := e["approval_id"].(string), e["arguments_sha256"].(string)
	eq(t, sn.count(), 1, "jobs before the decision")
	// Asking again before a decision gives the same approval, not a second one.
	if code, e2 := callErr(t, c, "run_command", args); code != "approval_pending" || e2["approval_id"] != id {
		t.Fatalf("repeated call: %s %v", code, e2)
	}

	// The GET shows the pending call with its arguments, to the session's key only.
	list := mustStatus(t, approvalsCall(t, ae, "GET", owner, pid, c.sid, nil), 200, "list").json["data"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["id"] != id || list[0].(map[string]any)["arguments_sha256"] != digest ||
		list[0].(map[string]any)["tool"] != "run_command" || list[0].(map[string]any)["arguments"] == nil {
		t.Fatalf("pending list: %v", list)
	}
	// SECURITY: another key with this session id, or no session id, finds nothing (CWE-639).
	if r := approvalsCall(t, ae, "GET", viewer, pid, c.sid, nil); r.status != 404 {
		t.Fatalf("other key: %d %s", r.status, r.text)
	}
	if r := approvalsCall(t, ae, "GET", owner, pid, "", nil); r.status != 404 {
		t.Fatalf("no session: %d %s", r.status, r.text)
	}

	// Body checks: unknown field, bad digest, wrong digest.
	if r := approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": id, "decision": "approve", "arguments_sha256": digest, "x": 1}); r.status != 400 {
		t.Fatalf("unknown field: %d %s", r.status, r.text)
	}
	if r := approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": id, "decision": "approve"}); r.status != 400 {
		t.Fatalf("no digest: %d %s", r.status, r.text)
	}
	if r := approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": id, "decision": "approve", "arguments_sha256": strings.Repeat("0", 64)}); r.status != 409 || errCode(r) != "arguments_mismatch" {
		t.Fatalf("wrong digest: %d %s", r.status, r.text)
	}
	mustStatus(t, approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": id, "decision": "approve", "arguments_sha256": digest}), 200, "approve")
	if r := approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": id, "decision": "reject"}); r.status != 409 || errCode(r) != "approval_not_pending" {
		t.Fatalf("second decision: %d %s", r.status, r.text)
	}

	// SECURITY: other arguments do not use the approval (CWE-345).
	if code, _ := callErr(t, c, "run_command", Map{"argv": []any{"python3", "other.py"}}); code != "approval_pending" {
		t.Fatalf("other arguments: %s", code)
	}
	eq(t, sn.count(), 1, "jobs after other arguments")
	// The same call runs now, once.
	if code, e := callErr(t, c, "run_command", args); code != "" {
		t.Fatalf("approved call: %s %v", code, e)
	}
	eq(t, sn.count(), 2, "jobs after the approved call")
	eq(t, strings.Join(toolArgv(sn.last()), " "), "python3 check.py", "job argv")
	// SECURITY: an approval is used once (CWE-294).
	if code, _ := callErr(t, c, "run_command", args); code != "approval_pending" {
		t.Fatalf("approval reused: %s", code)
	}
	eq(t, sn.count(), 2, "jobs after reuse attempt")

	// A rejected call never runs; the model is told once, then a new call asks again.
	list = mustStatus(t, approvalsCall(t, ae, "GET", owner, pid, c.sid, nil), 200, "list").json["data"].([]any)
	for _, x := range list {
		a := x.(map[string]any)
		mustStatus(t, approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": a["id"], "decision": "reject"}), 200, "reject")
	}
	if code, _ := callErr(t, c, "run_command", args); code != "approval_rejected" {
		t.Fatalf("rejected call: %s", code)
	}
	if code, _ := callErr(t, c, "run_command", args); code != "approval_pending" {
		t.Fatalf("after the rejection: %s", code)
	}
	eq(t, sn.count(), 2, "jobs after rejection")
}

func TestMCPExecApprovalLimitsAndReauth(t *testing.T) {
	setVar(t, &mcpMaxApprovals, 2)
	ae, sn, owner, _, pid := mcpExecSetup(t, "all", true)
	c := newMCP(t, ae, owner, pid, "?access=exec")
	c.initialize("2025-06-18")
	for i, want := range []string{"approval_pending", "approval_pending", "approval_limit"} {
		if code, _ := callErr(t, c, "run_command", Map{"argv": []any{"echo", string(rune('a' + i))}}); code != want {
			t.Fatalf("call %d: %s, want %s", i, code, want)
		}
	}

	// Expiry: past the window the records are gone, a decision is 409 and new calls fit again.
	list := mustStatus(t, approvalsCall(t, ae, "GET", owner, pid, c.sid, nil), 200, "list").json["data"].([]any)
	old := list[0].(map[string]any)
	ae.gw.mcp.mu.Lock()
	ae.gw.mcp.now = func() time.Time { return time.Now().Add(agentDefaultApprovalTimeout + time.Minute) }
	ae.gw.mcp.mu.Unlock()
	if r := approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": old["id"], "decision": "approve", "arguments_sha256": old["arguments_sha256"]}); r.status != 409 {
		t.Fatalf("expired decision: %d %s", r.status, r.text)
	}
	if code, _ := callErr(t, c, "run_command", Map{"argv": []any{"echo", "z"}}); code != "approval_pending" {
		t.Fatalf("after expiry: %s", code)
	}

	// SECURITY: the exec policy is re-checked at every call and decision (NIST AC-3, CWE-613).
	list = mustStatus(t, approvalsCall(t, ae, "GET", owner, pid, c.sid, nil), 200, "list").json["data"].([]any)
	a := list[0].(map[string]any)
	ae.gw.Cfg.Exec = "off"
	if r := approvalsCall(t, ae, "POST", owner, pid, c.sid, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}); r.status != 403 {
		t.Fatalf("decision with exec off: %d %s", r.status, r.text)
	}
	if code, _ := callErr(t, c, "git_status", Map{}); code != "exec_not_allowed" {
		t.Fatalf("call with exec off: %s", code)
	}
	eq(t, sn.count(), 0, "jobs")
}
