package node

// foreman_test.go — NR-10 part 2 (foreman.go): the node's agent loop under a gateway run grant. A mock gateway
// answers model calls with scripted tool calls; the real fs-workspace toolkit runs them in a temp workspace.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setupForeman is setupTools with "foreman" set as asked.
func setupForeman(t *testing.T, foreman bool, extra ...map[string]any) (*MockGateway, *Node, string) {
	t.Helper()
	bin := nodeForTests(t)
	gw := NewMockGateway()
	ol := NewMockOllama(map[string]string{})
	t.Cleanup(func() { gw.Close(); ol.Close() })
	root := t.TempDir()
	cfg := map[string]any{"node_name": "t", "gateway_url": gw.URL, "gateway_id": "gw-1",
		"gateway_public_key_hex": hexStr(gw.Pub), "identity_key_file": filepath.Join(t.TempDir(), "k"), "ollama_url": ol.URL,
		"status_listen": "", "hardware": map[string]any{"cpu_cores": 4, "ram_gb": 16}, "workspace_root": root, "max_cpu_util_pct": 100,
		"mcp_host": map[string]any{"enabled": true, "node_path": bin}, "role": "tools", "foreman": foreman}
	for _, e := range extra { // extra config keys (foreman_guard_test.go)
		for k, v := range e {
			cfg[k] = v
		}
	}
	raw, _ := json.Marshal(cfg)
	c, err := ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NewNode(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Shutdown)
	if err := n.Register(); err != nil {
		t.Fatal(err)
	}
	return gw, n, root
}

func grantBody(id, ws string, maxCalls int) map[string]any {
	b := map[string]any{"grant_id": id, "model": "m", "max_calls": maxCalls, "max_tokens": 100000, "width": 1,
		"expires_at": time.Now().Add(time.Minute).Unix(), "goal": "create hello.txt"}
	if ws != "" {
		b["workspace_id"] = ws
	}
	return b
}

func toolCallMsg(name string, args map[string]any) map[string]any {
	return map[string]any{"message": map[string]any{"role": "assistant", "content": "",
		"tool_calls": []any{map[string]any{"function": map[string]any{"name": name, "arguments": args}}}}}
}

func TestForemanLoopRunsToolsAndReports(t *testing.T) {
	gw, n, root := setupForeman(t, true)
	if feats, _ := gw.Caps["features"].([]any); len(feats) == 0 || feats[len(feats)-1] != foremanFeature {
		t.Fatalf("capabilities features: %v", gw.Caps["features"])
	}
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
			switch step {
			case 1:
				return 200, toolCallMsg("write_file", map[string]any{"path": "hello.txt", "text": "hi\n"})
			case 2:
				return 200, toolCallMsg("delete_path", map[string]any{"path": "hello.txt"}) // not allow-listed
			case 3:
				return 200, toolCallMsg("read_file", map[string]any{"path": "../../etc/passwd"}) // path escape
			}
			return 200, map[string]any{"message": map[string]any{"role": "assistant", "content": "done: wrote hello.txt"}}
		case "/v1/node/foreman_report":
			report = b
			return 200, map[string]any{"ok": true}
		}
		return 0, nil
	}
	res := run(t, gw, n, "c1", "run_grant", grantBody("fg_0123456789abcdef01234567", "ws1", 10))
	if res["ok"] != true {
		t.Fatalf("run_grant: %v", res)
	}
	waitFor(t, func() bool { gw.mu.Lock(); defer gw.mu.Unlock(); return report != nil })
	gw.mu.Lock()
	defer gw.mu.Unlock()
	if report["status"] != "done" || report["steps"] != 4.0 || report["summary"] != "done: wrote hello.txt" {
		t.Fatalf("report: %v", report)
	}
	if b, err := os.ReadFile(filepath.Join(root, "ws1", "hello.txt")); err != nil || string(b) != "hi\n" {
		t.Fatalf("file not written: %q %v", b, err)
	}
	// The grant id rides on every call, the tool list is the allow-list, and refused tools come back as fixed errors.
	if calls[0]["grant_id"] != "fg_0123456789abcdef01234567" || len(calls[0]["tools"].([]any)) != 5 {
		t.Fatalf("first call: %v", calls[0])
	}
	hist, _ := json.Marshal(calls[3]["messages"])
	if !strings.Contains(string(hist), `unknown tool`) || !strings.Contains(string(hist), `invalid_argument`) ||
		!strings.Contains(string(hist), `untrusted`) {
		t.Fatalf("history lacks the refusals: %s", hist)
	}
	if strings.Contains(string(hist), "root:") {
		t.Fatal("path escape read a file outside the workspace")
	}
}

func TestForemanOptInAndValidation(t *testing.T) {
	gw, n, _ := setupForeman(t, false)
	if res := run(t, gw, n, "c1", "run_grant", grantBody("fg_0123456789abcdef01234567", "", 3)); res["ok"] != false ||
		res["error"].(map[string]any)["message"] != "foreman_disabled" {
		t.Fatalf("off by default: %v", res)
	}
	n.Cfg.Foreman = true
	for i, b := range []map[string]any{
		{"grant_id": "bad", "model": "m", "max_calls": 3, "expires_at": time.Now().Add(time.Minute).Unix(), "goal": "g"},
		{"grant_id": "fg_0123456789abcdef01234567", "model": "m", "max_calls": 3, "expires_at": time.Now().Add(time.Minute).Unix()},
		{"grant_id": "fg_0123456789abcdef01234567", "model": "m", "max_calls": 3, "expires_at": 1, "goal": "g"},
		{"grant_id": "fg_0123456789abcdef01234567", "model": "m", "max_calls": 3, "expires_at": time.Now().Add(time.Minute).Unix(), "goal": "g", "workspace_id": ".staging"},
		{"grant_id": "fg_0123456789abcdef01234567", "model": "m", "max_calls": 0, "expires_at": time.Now().Add(time.Minute).Unix(), "goal": "g"},
	} {
		id := "v" + string(rune('a'+i))
		if res := run(t, gw, n, id, "run_grant", b); res["ok"] != false {
			t.Errorf("case %d accepted: %v", i, res)
		}
	}
}

func TestForemanRevokeAndBudget(t *testing.T) {
	gw, n, _ := setupForeman(t, true)
	var report map[string]any
	release := make(chan struct{})
	gw.Handle = func(path string, b map[string]any) (int, any) {
		switch path {
		case "/v1/node/model_call":
			gw.mu.Unlock()
			<-release // hold the first call until the revoke arrived
			gw.mu.Lock()
			return 429, map[string]any{"error": map[string]any{"code": "budget_exhausted"}}
		case "/v1/node/foreman_report":
			report = b
			return 200, map[string]any{"ok": true}
		}
		return 0, nil
	}
	if res := run(t, gw, n, "c1", "run_grant", grantBody("fg_aaaaaaaaaaaaaaaaaaaaaaaa", "", 5)); res["ok"] != true {
		t.Fatalf("run_grant: %v", res)
	}
	if res := run(t, gw, n, "c2", "run_grant_revoke", map[string]any{"grant_id": "fg_aaaaaaaaaaaaaaaaaaaaaaaa"}); res["ok"] != true {
		t.Fatalf("revoke: %v", res)
	}
	close(release)
	waitFor(t, func() bool { gw.mu.Lock(); defer gw.mu.Unlock(); return report != nil })
	gw.mu.Lock()
	defer gw.mu.Unlock()
	if report["status"] != "stopped" || report["steps"] != 0.0 {
		t.Fatalf("report after revoke: %v", report)
	}
}

// TestForemanGrantScopedTestRuns: with max_test_runs the loop offers run_tests, forwards only framework and cwd to
// the gateway's /v1/node/foreman_test, and stops at its own count; without a workspace the grant is refused.
func TestForemanGrantScopedTestRuns(t *testing.T) {
	gw, n, root := setupForeman(t, true)
	if err := os.MkdirAll(filepath.Join(root, "ws1"), 0o700); err != nil {
		t.Fatal(err)
	}
	var tests []map[string]any
	var calls []map[string]any
	var report map[string]any
	step := 0
	gw.Handle = func(path string, b map[string]any) (int, any) {
		switch path {
		case "/v1/node/model_call":
			calls = append(calls, b)
			step++
			switch step {
			case 1: // extra arguments must not reach the gateway
				return 200, toolCallMsg("run_tests", map[string]any{"framework": "go", "cwd": "pkg", "argv": []any{"sh", "-c", "id"}})
			case 2: // over the grant's one run: refused on the node
				return 200, toolCallMsg("run_tests", map[string]any{"framework": "pytest"})
			}
			return 200, map[string]any{"message": map[string]any{"role": "assistant", "content": "tests pass"}}
		case "/v1/node/foreman_test":
			tests = append(tests, b)
			return 200, map[string]any{"object": "foreman.test_run", "result": map[string]any{"untrusted": true, "exit_code": 0, "stdout": "ok"}}
		case "/v1/node/foreman_report":
			report = b
			return 200, map[string]any{"ok": true}
		}
		return 0, nil
	}
	body := grantBody("fg_0123456789abcdef01234568", "ws1", 10)
	body["max_test_runs"] = 1
	if res := run(t, gw, n, "c1", "run_grant", body); res["ok"] != true {
		t.Fatalf("run_grant: %v", res)
	}
	waitFor(t, func() bool { gw.mu.Lock(); defer gw.mu.Unlock(); return report != nil })
	gw.mu.Lock()
	if len(tests) != 1 || len(tests[0]) != 3 || tests[0]["framework"] != "go" || tests[0]["cwd"] != "pkg" ||
		tests[0]["grant_id"] != "fg_0123456789abcdef01234568" {
		t.Fatalf("forwarded test calls: %v", tests)
	}
	if len(calls[0]["tools"].([]any)) != 6 {
		t.Fatalf("tools offered: %v", calls[0]["tools"])
	}
	hist, _ := json.Marshal(calls[2]["messages"])
	if !strings.Contains(string(hist), `budget_exhausted`) || !strings.Contains(string(hist), `exit_code`) {
		t.Fatalf("history: %s", hist)
	}
	gw.mu.Unlock() // run below needs the mock gateway's lock
	// No workspace, a negative, too large or fractional count: the grant is refused.
	for i, v := range []any{1, -1, 51, 1.5, "2"} {
		b := grantBody("fg_0123456789abcdef0123456a", "", 5)
		if i > 0 {
			b["workspace_id"] = "ws1"
		}
		b["max_test_runs"] = v
		if res := run(t, gw, n, "c-bad", "run_grant", b); res["ok"] == true {
			t.Errorf("max_test_runs %v accepted (workspace %v)", v, b["workspace_id"])
		}
	}
}
