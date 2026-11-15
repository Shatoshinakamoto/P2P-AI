package gateway

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestAgentRunFinishGuard: an Autopilot-style run that tries to finish without changing a file is reminded (at most
// agentMaxNudges times) instead of ending at once; ordinary runs are not.
func TestAgentRunFinishGuard(t *testing.T) {
	ae := agentEnv(t, nil)
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	m := newScript(f, func(Map) []Map { return answer("I would change calc.py") }, func(Map) []Map { return answer("still only talking") })
	key := ae.gw.Keys.Authenticate(owner)
	tools, names, e := ae.gw.parseRunTools([]any{"read_file", "write_file"})
	if e != nil {
		t.Fatal(e.msg)
	}
	run := &agentRun{ID: "run_" + randHex(16), KeyID: key.ID, ProjectID: pid, Model: "m", Tools: names, State: agentQueued,
		MaxSteps: 8, TimeoutS: 60, Trust: "public", CreatedAt: time.Now().Unix(), ApprovalTimeoutS: 30}
	in := &agentInput{messages: []Map{{"role": "user", "content": "fix it"}}, options: Map{}, tools: tools, finishGuard: true}
	if err := ae.gw.startAgentRun(run, in); err != nil {
		t.Fatal(err)
	}
	got := waitRun(t, ae, owner, run.ID)
	// Two reminders, then the third answer ("done" from the script) ends the run.
	if got["state"] != agentCompleted || m.count() != 1+agentMaxNudges {
		t.Fatalf("model calls = %d, run %v", m.count(), got)
	}
	last := m.body(m.count() - 1)["messages"].([]any)
	if c := last[len(last)-1].(map[string]any)["content"]; c != nudgeNoChange {
		t.Fatalf("the reminder must be the fixed text: %v", c)
	}
}

// TestCondenseMsgs: the oldest tool results fold first, the newest agentKeepResults stay whole, folding is idempotent.
func TestCondenseMsgs(t *testing.T) {
	big := strings.Repeat("x", 5000)
	msgs := []Map{{"role": "system", "content": "s"}, {"role": "user", "content": "u"}}
	for i := 0; i < 6; i++ {
		msgs = append(msgs, Map{"role": "assistant", "content": "a"}, Map{"role": "tool", "content": big})
	}
	if n := condenseMsgs(msgs, 12000); n != 3 {
		t.Fatalf("folded %d, want 3 (6 results, 3 kept whole)", n)
	}
	whole := 0
	for _, m := range msgs {
		if m["role"] == "tool" && m["content"] == big {
			whole++
		}
	}
	if whole != 3 {
		t.Fatalf("whole results left: %d", whole)
	}
	if n := condenseMsgs(msgs, 12000); n != 0 {
		t.Fatalf("second pass folded %d", n)
	}
	if n := condenseMsgs(msgs, 1<<20); n != 0 {
		t.Fatal("under the limit nothing folds")
	}
}

// TestAgentRunAutoTest checks GATEWAY_AUTOPILOT_AUTO_TEST in the executor. After a step that wrote a file, the
// executor runs run_tests with the given arguments, through the same approval, and adds the result to the write's
// tool result. The model then finishes without the finish guard's no_test reminder, so it makes two model calls
// instead of four. autoTestArgs takes the mission's first tests check and ignores command checks.
func TestAgentRunAutoTest(t *testing.T) {
	ae, f, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	var seen string
	m := newScript(f, callTools(toolCallOf("write_file", Map{"path": "b.txt", "text": "b"})), func(b Map) []Map {
		msgs := b["messages"].([]any)
		seen, _ = msgs[len(msgs)-1].(map[string]any)["content"].(string)
		return answer("done")
	})
	key := ae.gw.Keys.Authenticate(owner)
	tools, names, e := ae.gw.parseRunTools([]any{"read_file", "write_file", "run_tests"})
	if e != nil {
		t.Fatal(e.msg)
	}
	run := &agentRun{ID: "run_" + randHex(16), KeyID: key.ID, ProjectID: pid, Model: "m", Tools: names, State: agentQueued,
		MaxSteps: 8, MaxToolCalls: 8, TimeoutS: 60, Trust: "trusted", CreatedAt: time.Now().Unix(), ApprovalTimeoutS: 30}
	in := &agentInput{messages: []Map{{"role": "user", "content": "fix it"}}, options: Map{}, tools: tools, finishGuard: true,
		autoTest: Map{"framework": "pytest"}}
	jobs := sn.count()
	if err := ae.gw.startAgentRun(run, in); err != nil {
		t.Fatal(err)
	}
	// The write and then the automatic test run each wait for the owner's approval, as model calls do.
	a := pendingOf(t, ae, owner, run.ID)
	if a["tool"] != "write_file" {
		t.Fatalf("first approval: %v", a)
	}
	mustStatus(t, decide(ae, owner, run.ID, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve write")
	b := pendingOf2(t, ae, owner, run.ID, a["id"].(string))
	if b["tool"] != "run_tests" {
		t.Fatalf("second approval: %v", b)
	}
	mustStatus(t, decide(ae, owner, run.ID, Map{"approval_id": b["id"], "decision": "approve", "arguments_sha256": b["arguments_sha256"]}), 200, "approve tests")
	got := waitRun(t, ae, owner, run.ID)
	if got["state"] != agentCompleted || m.count() != 2 || got["tool_calls"] != float64(2) {
		t.Fatalf("model calls = %d, run %v", m.count(), got)
	}
	if !strings.Contains(seen, "Tests after this change (run automatically):") || sn.count() != jobs+1 {
		t.Fatalf("auto test result not shown (jobs %d -> %d): %q", jobs, sn.count(), seen)
	}
	if strings.Join(toolArgv(sn.last()), " ") == "" {
		t.Fatal("no test job reached the sandbox")
	}

	checks := []acceptCheck{{ID: "c", Kind: "command", Argv: []string{"make"}}, {ID: "u", Kind: "tests", Framework: "unittest", Cwd: "src"}}
	if a := autoTestArgs(checks); a["framework"] != "unittest" || a["cwd"] != "src" {
		t.Fatalf("autoTestArgs: %v", a)
	}
	if autoTestArgs(checks[:1]) != nil {
		t.Fatal("command checks only: no auto test")
	}
}

// TestAgentRunProtectTests checks GATEWAY_AUTOPILOT_PROTECT_TESTS in the executor. A write to a test file is refused
// with test_file_protected before any approval and does not count as a change, so the finish guard still asks for one.
// A write to the code is approved and runs as usual. testFileName covers the usual names and leaves other files alone.
func TestAgentRunProtectTests(t *testing.T) {
	ae, f, _, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	var refusal map[string]any
	newScript(f, callTools(toolCallOf("write_file", Map{"path": "test_b.py", "text": "x"})), func(b Map) []Map {
		refusal = toolMessage(t, b)
		return callTools(toolCallOf("write_file", Map{"path": "b.py", "text": "b"}))(b)
	}, func(Map) []Map { return answer("done") })
	key := ae.gw.Keys.Authenticate(owner)
	tools, names, e := ae.gw.parseRunTools([]any{"read_file", "write_file"})
	if e != nil {
		t.Fatal(e.msg)
	}
	run := &agentRun{ID: "run_" + randHex(16), KeyID: key.ID, ProjectID: pid, Model: "m", Tools: names, State: agentQueued,
		MaxSteps: 8, MaxToolCalls: 8, TimeoutS: 60, Trust: "trusted", CreatedAt: time.Now().Unix(), ApprovalTimeoutS: 30}
	in := &agentInput{messages: []Map{{"role": "user", "content": "fix it"}}, options: Map{}, tools: tools, protectTests: true}
	if err := ae.gw.startAgentRun(run, in); err != nil {
		t.Fatal(err)
	}
	// SECURITY: the only approval asked for is the write to the code; the test-file write never reached it.
	a := pendingOf(t, ae, owner, run.ID)
	if a["tool"] != "write_file" || !strings.Contains(fmt.Sprint(a["arguments"]), "b.py") || strings.Contains(fmt.Sprint(a["arguments"]), "test_b.py") {
		t.Fatalf("approval: %v", a)
	}
	mustStatus(t, decide(ae, owner, run.ID, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	if got := waitRun(t, ae, owner, run.ID); got["state"] != agentCompleted {
		t.Fatalf("run: %v", got)
	}
	if toolErrCode(refusal) != "test_file_protected" {
		t.Fatalf("refusal: %v", refusal)
	}
	for p, want := range map[string]bool{"test_shop.py": true, "pkg/x_test.go": true, "a/conftest.py": true, "web/App.test.tsx": true,
		"src/b.spec.js": true, "lib_test.py": true, "shop.py": false, "testing.go": false, "tests/data.json": false, "contest.py": false, "x.test.json": false} {
		if testFileName(p) != want {
			t.Errorf("testFileName(%q) = %v", p, !want)
		}
	}
}
