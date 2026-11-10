// Tests for the per-run tool budget and read cache (slice T5).
package gateway

import "testing"

// A repeated identical read is answered from the run's cache (no second node call), and past
// max_tool_calls a call is refused without reaching the node.
func TestAgentRunCacheAndBudget(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	same := toolCallOf("read_file", Map{"path": "a.txt"})
	newScript(f, callTools(same, same, toolCallOf("list_files", nil), toolCallOf("read_file", Map{"path": "b.txt"})))
	body := runBody(pid, "read_file", "list_files")
	body["max_tool_calls"] = 2
	run := waitRun(t, ae, owner, startRun(t, ae, owner, body))
	if run["state"] != agentCompleted || run["tool_calls"] != float64(4) || run["max_tool_calls"] != float64(2) {
		t.Fatalf("run: %v", run)
	}
	// read a.txt (executed 1), cached repeat, list_files (executed 2), read b.txt over budget.
	if tn.count() != 2 {
		t.Fatalf("node calls: %d", tn.count())
	}
	// Bad budgets are refused.
	for _, v := range []any{0, 65, 1.5, "3"} {
		b := runBody(pid, "read_file")
		b["max_tool_calls"] = v
		mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, b), 400, "bad budget")
	}
}
