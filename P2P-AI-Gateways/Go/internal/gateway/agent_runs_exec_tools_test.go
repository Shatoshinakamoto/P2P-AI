package gateway

// agent_runs_exec_tools_test.go -- sandbox tools in agent runs (ADR-019 T4 policy): GATEWAY_EXEC
// and the editor role at start, a per-call approval for tools that run caller-chosen code, no
// approval for the fixed read-only git tools, and no sandbox tools in MCP sessions.

import (
	"strings"
	"testing"
)

func TestAgentRunSandboxToolsPolicy(t *testing.T) {
	ae, f, sn, owner, viewer, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	argv := []any{"python3", "check.py"}

	// A viewer cannot start a run with a tool that runs code (AC-3); a fixed read-only git tool
	// needs the same: it also runs on the sandbox.
	for _, tool := range []string{"run_command", "git_status"} {
		if r := ae.call("POST", "/v1/agents/runs", viewer, runBody(pid, tool)); r.status != 403 {
			t.Fatalf("viewer with %s: %d %s", tool, r.status, r.text)
		}
	}

	// git_status runs at once, without an approval; run_command waits for one.
	m := newScript(f, callTools(toolCallOf("git_status", Map{})), callTools(toolCallOf("run_command", Map{"argv": argv, "cwd": ""})),
		func(b Map) []Map {
			if c := toolMessage(t, b); c["is_error"] != false || c["untrusted"] != true {
				t.Errorf("run_command result: %v", c)
			}
			return answer("checked")
		})
	id := startRun(t, ae, owner, runBody(pid, "git_status", "run_command"))
	a := pendingOf(t, ae, owner, id)
	if a["tool"] != "run_command" || a["access"] != "exec" || a["call"] != float64(1) || a["step"] != float64(2) {
		t.Fatalf("approval: %v", a)
	}
	// SECURITY: before the decision only the fixed git job reached the sandbox, not the command.
	if jobs := sn.count(); jobs != 1 {
		t.Fatalf("jobs before the decision: %d; step 2 saw %v", jobs, m.body(1)["messages"])
	}
	if note := m.body(0)["messages"].([]any)[0].(map[string]any)["content"].(string); !strings.Contains(note, "run code wait for the user's approval") {
		t.Fatalf("system note: %q", note)
	}
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted || run["tool_calls"] != float64(2) {
		t.Fatalf("run: %v", run)
	}
	if got := strings.Join(toolArgv(sn.last()), " "); got != "python3 check.py" {
		t.Fatalf("job argv: %q", got)
	}

	// A rejected call never runs.
	n := sn.count()
	newScript(f, callTools(toolCallOf("run_command", Map{"argv": argv, "cwd": ""})), func(b Map) []Map {
		if c := toolMessage(t, b); toolErrCode(c) != "approval_rejected" {
			t.Errorf("rejected call result: %v", c)
		}
		return answer("ok")
	})
	id = startRun(t, ae, owner, runBody(pid, "run_command"))
	a = pendingOf(t, ae, owner, id)
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "reject", "arguments_sha256": a["arguments_sha256"]}), 200, "reject")
	waitRun(t, ae, owner, id)
	if sn.count() != n {
		t.Fatal("a rejected command reached the sandbox")
	}

	// run_tests adds the structured result (test_results.go) next to the raw output.
	r := mustStatus(t, ae.call("POST", toolPath(pid, "run_tests"), owner, Map{"arguments": Map{"framework": "pytest"}}), 200, "run_tests")
	tests, _ := r.json["structured"].(map[string]any)["tests"].(map[string]any)
	if tests == nil || tests["parsed"] != true || tests["passed"] != float64(1) || tests["failed"] != float64(0) || tests["framework"] != "pytest" {
		t.Fatalf("structured tests: %s", r.text)
	}
}

func TestAgentRunSandboxToolsNeedExecAndStayOutOfMCP(t *testing.T) {
	// GATEWAY_EXEC off: refused at the start with a fixed code.
	ae, _, _, owner, _, pid := sandboxToolsSetup(t, "off", workspaceRecord())
	if r := ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "run_command")); r.status != 403 || errCode(r) != "exec_not_allowed" {
		t.Fatalf("exec off: %d %s", r.status, r.text)
	}
	// /v1/toolkits does not claim agent runs can use them while exec is off.
	for _, x := range toolkitEntry(t, mustStatus(t, ae.call("GET", "/v1/toolkits", owner, nil), 200, "toolkits"), "exec-sandbox")["tools"].([]any) {
		if x.(map[string]any)["agent_runs"] != false {
			t.Fatalf("agent_runs with exec off: %v", x)
		}
	}
	// Read and write MCP sessions have no approval path: sandbox tools are offered only in exec
	// sessions (mcp_exec_approvals_test.go).
	if _, ok := mcpSessionTool(ae.gw, &mcpSession{Access: "write"}, "run_command"); ok {
		t.Fatal("a sandbox tool is available in MCP sessions")
	}
}
