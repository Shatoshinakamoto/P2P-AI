package gateway

import (
	"strings"
	"testing"
)

// TestAutoApproveGuardPaths: protected paths are held, ordinary source files are not.
func TestAutoApproveGuardPaths(t *testing.T) {
	held := []string{".github/workflows/ci.yml", "./.github/dependabot.yml", ".gitlab-ci.yml", "Jenkinsfile", ".git/hooks/pre-commit",
		".env", "app/.env.production", "deploy/secrets/db.txt", "keys/server.pem", "id_ed25519", ".ssh/authorized_keys",
		"cosign.key", `.GitHub\workflows\x.yml`, ".npmrc", "ci/.aws/credentials"}
	for _, p := range held {
		if autoApproveGuard("write_file", Map{"path": p, "text": "x"}) == "" {
			t.Errorf("%q must be left to a person", p)
		}
	}
	free := []string{"calc.py", "src/app/main.go", "docs/README.md", "tests/test_env.py", "environment.py", "github/notes.md",
		"keynote.md", "src/secrets_test.go", "Dockerfile", "package.json"}
	for _, p := range free {
		if why := autoApproveGuard("replace_in_file", Map{"path": p, "old_text": "a", "new_text": "b"}); why != "" {
			t.Errorf("%q must be auto-approvable, got %q", p, why)
		}
	}
	// move_path style arguments are checked on both ends.
	if autoApproveGuard("move_path", Map{"from": "a.txt", "to": ".github/workflows/a.yml"}) == "" {
		t.Error("a move into a protected path must be held")
	}
}

// TestAutoApproveGuardSecrets: credential-looking content is held and the reason never echoes it.
func TestAutoApproveGuardSecrets(t *testing.T) {
	// Built at run time so that no credential-shaped literal sits in the repository (secret scanners).
	secrets := []string{
		"-----BEGIN RSA " + "PRIVATE KEY-----\nMIIB",
		"aws_key = " + "AKIA" + strings.Repeat("A", 16),
		"token: " + "ghp_" + strings.Repeat("a1B2", 9),
		"SLACK=" + "xoxb-" + strings.Repeat("1", 12),
		"key=" + "sk-ant-" + strings.Repeat("x", 40),
	}
	for _, s := range secrets {
		for _, field := range []string{"text", "new_text"} {
			why := autoApproveGuard("write_file", Map{"path": "config.py", field: s})
			if why == "" {
				t.Errorf("content %d in %s must be held", len(s), field)
			}
			if strings.Contains(why, s) || strings.Contains(why, "AKIA") || strings.Contains(why, "ghp_") {
				t.Errorf("the reason must not echo the content: %q", why)
			}
		}
	}
	for _, s := range []string{"def add(a, b):\n    return a + b\n", "password = os.environ['DB_PASSWORD']", "# see the task-list in docs", "risk-assessment and ask-first"} {
		if why := autoApproveGuard("write_file", Map{"path": "calc.py", "text": s}); why != "" {
			t.Errorf("ordinary content held: %q (%s)", s, why)
		}
	}
}

// TestAutopilotAutoApproveHeld: a call the guard holds is not approved, is recorded once, and the mission waits for a person.
func TestAutopilotAutoApproveHeld(t *testing.T) {
	x := apSetup(t)
	x.answerChecks(func() bool { return true })
	x.script.answers = []string{`{"tasks":[{"title":"Change the workflow"}]}`}
	s := x.gw.missions
	s.startRun = func(m *mission, key *APIKey, need Trust, title, detail, failText string, level int) (*agentRun, string) {
		x.mu.Lock()
		defer x.mu.Unlock()
		r := &agentRun{ID: "run_" + randHex(16), KeyID: key.ID, ProjectID: m.ProjectID, State: agentRunning, Pending: &agentPending{ID: "apr_1"}}
		x.runs[r.ID] = r
		return r, ""
	}
	asked := 0
	s.autoApprove = func(runID string) (string, string, string, bool) {
		asked++
		return "write_file", ".github/workflows/ci.yml", autoApproveGuard("write_file", Map{"path": ".github/workflows/ci.yml", "text": "x"}), false
	}
	x.gw.Cfg.AutopilotAutoApprove = true
	id := mustStatus(t, x.call("POST", "/v1/missions", x.owner, Map{"project_id": x.pid, "kind": "autopilot", "goal": "make the parser tests pass",
		"model": "m", "auto_approve": true, "acceptance": []any{Map{"id": "unit", "kind": "tests", "framework": "pytest"}}}), 202, "start").json["id"].(string)
	runCycleNow(t, x.env, id) // plan and start the run
	runCycleNow(t, x.env, id) // the run waits: the guard holds it
	runCycleNow(t, x.env, id) // still waiting: no second event
	m := missionState(t, x.env, x.owner, id)
	if asked < 2 || m["auto_approved"] != nil && m["auto_approved"] != float64(0) || m["auto_held"] != float64(1) || m["waiting_approval"] != true {
		t.Fatalf("a held call must wait for a person and count once: asked=%d %v", asked, m)
	}
	n := 0
	for _, e := range mustStatus(t, x.call("GET", "/v1/missions/"+id+"/events", x.owner, nil), 200, "events").json["data"].([]any) {
		if e.(map[string]any)["type"] == "auto_approve_held" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("auto_approve_held events: %d, want 1", n)
	}
}
