package gateway

import "testing"

// TestToolFailReason: a failing test is an ordinary result, a missing command or a timeout is a
// tool error, and no output text reaches the reason (CWE-117).
func TestToolFailReason(t *testing.T) {
	cases := []struct {
		name  string
		st    Map
		want  string
		infra bool
	}{
		{"exit 1", Map{"exit_code": 1}, "exit 1", false},
		{"tests", Map{"exit_code": 1, "tests": Map{"passed": 1, "failed": 1}}, "tests failed: 1 passed, 1 failed, exit 1", false},
		{"not found", Map{"exit_code": 127}, "exit 127: command not found in the sandbox image", true},
		{"timeout", Map{"exit_code": -1, "timed_out": true}, "timed out", true},
		{"start", Map{"exit_code": -1, "start_error": "evil\nforged log line"}, "command could not start", true},
	}
	for _, c := range cases {
		got, infra := toolFailReason(Map{"structured": c.st})
		if got != c.want || infra != c.infra {
			t.Errorf("%s: got %q infra=%v, want %q infra=%v", c.name, got, infra, c.want, c.infra)
		}
	}
	if r, infra := toolFailReason(Map{}); r != "no detail" || !infra {
		t.Errorf("no structured result: %q %v", r, infra)
	}
}
