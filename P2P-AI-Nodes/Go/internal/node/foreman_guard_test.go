package node

// foreman_guard_test.go — the opt-in foreman guardrail (foreman_guard.go): a read-only profile stops a write before
// it reaches the workspace, the approval threshold refuses (nobody approves an unattended loop), and bad settings
// are refused at load (CWE-20).

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shatoshinakamoto/p2p-ai-nodes/go/internal/guardrail"
)

func TestForemanGuardReadOnlyLoop(t *testing.T) {
	gw, n, root := setupForeman(t, true, map[string]any{"foreman_guardrail": map[string]any{"enabled": true, "max_side_effects": -1}})
	if err := os.MkdirAll(filepath.Join(root, "ws1"), 0o700); err != nil {
		t.Fatal(err)
	}
	var calls []map[string]any
	var report map[string]any
	step := 0
	gw.Handle = func(path string, b map[string]any) (int, any) {
		switch path {
		case "/v1/node/model_call":
			calls = append(calls, b)
			step++
			if step == 1 {
				return 200, toolCallMsg("write_file", map[string]any{"path": "hello.txt", "text": "hi\n"})
			}
			return 200, map[string]any{"message": map[string]any{"role": "assistant", "content": "gave up"}}
		case "/v1/node/foreman_report":
			report = b
			return 200, map[string]any{"ok": true}
		}
		return 0, nil
	}
	if res := run(t, gw, n, "c1", "run_grant", grantBody("fg_0123456789abcdef01234568", "ws1", 5)); res["ok"] != true {
		t.Fatalf("run_grant: %v", res)
	}
	waitFor(t, func() bool { gw.mu.Lock(); defer gw.mu.Unlock(); return report != nil })
	gw.mu.Lock()
	defer gw.mu.Unlock()
	if _, err := os.Stat(filepath.Join(root, "ws1", "hello.txt")); !os.IsNotExist(err) {
		t.Fatalf("write went through the read-only guardrail: %v", err)
	}
	hist, _ := json.Marshal(calls[1]["messages"])
	if !strings.Contains(string(hist), "guard_side_effect_budget") {
		t.Fatalf("history lacks the refusal: %s", hist)
	}
}

func TestForemanGuardCheck(t *testing.T) {
	if foremanGuardCheck(nil, "g", "write_file", nil) != nil {
		t.Fatal("nil guard must allow (off)")
	}
	p := guardrail.LockedDown()
	p.ApprovalAt = guardrail.Write
	r := guardrail.NewRun(p)
	if got := foremanGuardCheck(r, "g", "read_file", map[string]any{"path": "a"}); got != nil {
		t.Fatalf("read: %v", got)
	}
	if got := foremanGuardCheck(r, "g", "write_file", map[string]any{"path": "a"}); got["error"] != "guard_approval_required" {
		t.Fatalf("write: %v", got)
	}
	if got := foremanGuardCheck(r, "g", "rm -rf /\n", nil); got["error"] != "guard_bad_tool_id" {
		t.Fatalf("bad name: %v", got)
	}
	if !guardrail.VerifyAudit(r.Audit()) || len(r.Audit()) != 3 {
		t.Fatalf("audit: %v", r.Audit())
	}
}

func TestForemanGuardSettings(t *testing.T) {
	for _, c := range []*ForemanGuardrailConfig{nil, {}, {Enabled: true, MaxTurns: 5, MaxSideEffects: -1, ApprovalAt: "write"}} {
		if _, err := c.profile(); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
	for _, c := range []*ForemanGuardrailConfig{{MaxTurns: -1}, {MaxTokens: 2_000_000_000}, {MaxSideEffects: -2}, {ApprovalAt: "root"}} {
		if _, err := c.profile(); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
}
