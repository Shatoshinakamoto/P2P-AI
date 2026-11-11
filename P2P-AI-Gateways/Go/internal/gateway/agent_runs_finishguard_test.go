package gateway

import (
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
