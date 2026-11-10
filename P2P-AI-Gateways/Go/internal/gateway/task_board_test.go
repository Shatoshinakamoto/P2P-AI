package gateway

// task_board_test.go -- tests of the task-board toolkit (task_board_tools.go).

import (
	"strings"
	"testing"
)

func TestTaskBoardRoute(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c) })
	newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	call := func(key, tool string, args Map) resp {
		return ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/"+tool, key, Map{"arguments": args})
	}
	// SECURITY: a viewer reads but cannot change the board.
	if r := call(viewer, "task_add", Map{"title": "x"}); r.status != 403 {
		t.Fatalf("viewer add: %d %s", r.status, r.text)
	}
	r := mustStatus(t, call(owner, "task_add", Map{"title": "Rotate\x1b[31m key", "note": "after release", "status": "doing"}), 200, "add")
	if !strings.Contains(r.text, `"id":"t1"`) || strings.Contains(r.text, "\\u001b") || !strings.Contains(r.text, `"untrusted":true`) {
		t.Fatalf("add: %s", r.text)
	}
	mustStatus(t, call(owner, "task_add", Map{"title": "Write docs"}), 200, "add 2")
	mustStatus(t, call(owner, "task_update", Map{"id": "t2", "status": "done", "note": ""}), 200, "update")
	if r := mustStatus(t, call(viewer, "task_list", Map{}), 200, "list"); !strings.Contains(r.text, "Rotate") || !strings.Contains(r.text, "Write docs") {
		t.Fatalf("list: %s", r.text)
	}
	if r := mustStatus(t, call(viewer, "task_list", Map{"status": "done"}), 200, "list done"); strings.Contains(r.text, "Rotate") || !strings.Contains(r.text, "Write docs") {
		t.Fatalf("filter: %s", r.text)
	}
	bad := map[string][2]any{
		"no title":     {"task_add", Map{}},
		"empty title":  {"task_add", Map{"title": "  "}},
		"long title":   {"task_add", Map{"title": strings.Repeat("a", 121)}},
		"bad status":   {"task_add", Map{"title": "x", "status": "open"}},
		"update empty": {"task_update", Map{"id": "t1"}},
		"bad id":       {"task_update", Map{"id": "../x", "status": "done"}},
		"unknown id":   {"task_update", Map{"id": "t99", "status": "done"}},
	}
	for name, b := range bad {
		if r := call(owner, b[0].(string), b[1].(Map)); !strings.Contains(r.text, "invalid_argument") && !strings.Contains(r.text, "not_found") && r.status < 400 {
			t.Errorf("%s accepted: %s", name, r.text)
		}
	}
	// The board is bounded.
	for i := 0; i < 250; i++ {
		if r := call(owner, "task_add", Map{"title": "t"}); strings.Contains(r.text, "board_full") {
			return
		}
	}
	t.Fatal("the board never filled")
}

// In an agent run the board is read at once and every change waits for an approval.
func TestTaskBoardInRuns(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { poolOn(c) })
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	if r := ae.call("POST", "/v1/agents/runs", viewer, runBody(pid, "task_add")); r.status != 403 {
		t.Fatalf("viewer with task_add: %d %s", r.status, r.text)
	}
	newScript(f, callTools(toolCallOf("task_list", Map{})), callTools(toolCallOf("task_add", Map{"title": "from the model"})), func(b Map) []Map { return answer("ok") })
	id := startRun(t, ae, owner, runBody(pid, "task_list", "task_add"))
	a := pendingOf(t, ae, owner, id)
	if a["tool"] != "task_add" || a["access"] != "write" {
		t.Fatalf("approval: %v", a)
	}
	// SECURITY: nothing is on the board before the decision.
	if r := ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/task_list", owner, Map{"arguments": Map{}}); strings.Contains(r.text, "from the model") {
		t.Fatalf("task added before approval: %s", r.text)
	}
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	if r := ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/task_list", owner, Map{"arguments": Map{}}); !strings.Contains(r.text, "from the model") {
		t.Fatalf("task missing after approval: %s", r.text)
	}
}
