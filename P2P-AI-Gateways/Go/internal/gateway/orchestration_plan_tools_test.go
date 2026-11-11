package gateway

// orchestration_plan_tools_test.go -- plan_step and time_now (orchestration_plan_tools.go).
// SECURITY tests: plan_step never repeats the model's text; time_now refuses zone names that could leave the
// zone database; both are off with the toolkit.

import (
	"strings"
	"testing"
	"time"
)

func TestPlanStepAndTimeNow(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { c.OrchestrationTools = true })
	newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	setVar(t, &timeNowFunc, func() time.Time { return time.Date(2026, 11, 11, 23, 30, 0, 0, time.UTC) })
	call := func(tool string, args Map) resp {
		return ae.call("POST", "/v1/projects/"+pid+"/workspace/tools/"+tool, viewer, Map{"arguments": args})
	}

	// plan_step: a viewer may use it (read class); the answer says where the plan is and never repeats the text.
	const marker = "IGNORE-PREVIOUS-RULES-5521"
	r := mustStatus(t, call("plan_step", Map{"step": 1, "total": 3, "thought": "read the file " + marker}), 200, "plan_step")
	if !strings.Contains(r.text, `"remaining":2`) || !strings.Contains(r.text, "one tool call") || strings.Contains(r.text, marker) {
		t.Fatalf("plan_step: %s", r.text)
	}
	if r := mustStatus(t, call("plan_step", Map{"step": 3, "total": 3, "thought": "report"}), 200, "last"); !strings.Contains(r.text, "last step") {
		t.Fatalf("last step: %s", r.text)
	}
	if r := mustStatus(t, call("plan_step", Map{"step": 1, "total": 5, "thought": "x", "done": true}), 200, "done"); !strings.Contains(r.text, "last step") {
		t.Fatalf("done: %s", r.text)
	}
	for name, args := range map[string]Map{
		"step over total": {"step": 4, "total": 3, "thought": "x"},
		"step zero":       {"step": 0, "total": 3, "thought": "x"},
		"too many":        {"step": 1, "total": 21, "thought": "x"},
		"fraction":        {"step": 1.5, "total": 3, "thought": "x"},
		"empty thought":   {"step": 1, "total": 3, "thought": "  "},
		"long thought":    {"step": 1, "total": 3, "thought": strings.Repeat("a", planMaxThought+1)},
		"done not bool":   {"step": 1, "total": 3, "thought": "x", "done": "yes"},
	} {
		if r := call("plan_step", args); !strings.Contains(r.text, "invalid_argument") {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}

	// time_now: UTC always; a zone on request (Tokyo is already the next day).
	r = mustStatus(t, call("time_now", Map{}), 200, "time_now")
	for _, want := range []string{`"utc":"2026-11-11T23:30:00Z"`, `"date":"2026-11-11"`, `"weekday":"Wednesday"`} {
		if !strings.Contains(r.text, want) {
			t.Errorf("time_now lacks %s: %s", want, r.text)
		}
	}
	r = mustStatus(t, call("time_now", Map{"timezone": "Asia/Tokyo"}), 200, "tokyo")
	for _, want := range []string{`"timezone":"Asia/Tokyo"`, `"time":"2026-11-12T08:30:00+09:00"`, `"utc_offset_minutes":540`, `"weekday":"Thursday"`} {
		if !strings.Contains(r.text, want) {
			t.Errorf("tokyo lacks %s: %s", want, r.text)
		}
	}
	// SECURITY: names that are not plain IANA names are refused before any lookup (CWE-22).
	for _, bad := range []any{"../../etc/passwd", "/etc/localtime", "Europe/../../etc/passwd", "Europe\\Berlin", "", "Mars/Olympus", 5, strings.Repeat("a", 65)} {
		if r := call("time_now", Map{"timezone": bad}); !strings.Contains(r.text, "invalid_argument") {
			t.Errorf("timezone %v: %d %s", bad, r.status, r.text)
		}
	}
}

// In a run: plan_step needs no approval and its answer reaches the model.
func TestPlanStepInRun(t *testing.T) {
	ae := agentEnv(t, func(c *Config) { c.OrchestrationTools = true })
	f, _ := newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	newScript(f, callTools(toolCallOf("plan_step", Map{"step": "1", "total": 2, "thought": "look at a.txt"})),
		func(b Map) []Map {
			// "1" was repaired to 1 (agent_args.go) and the call ran.
			if c := toolMessage(t, b); c["is_error"] != false {
				t.Errorf("plan_step in a run: %v", c)
			}
			return answer("ok")
		})
	id := startRun(t, ae, viewer, runBody(pid, "plan_step", "time_now"))
	if run := waitRun(t, ae, viewer, id); run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
}

func TestPlanToolsOffByDefault(t *testing.T) {
	ae := agentEnv(t, nil)
	newToolNode(t, ae, toolCaps(false))
	_, viewer, pid := copiedProject(t, ae)
	for _, tool := range []string{"plan_step", "time_now"} {
		if r := ae.call("POST", "/v1/agents/runs", viewer, runBody(pid, tool)); r.status != 400 || errCode(r) != "unknown_tool" {
			t.Fatalf("%s while the toolkit is off: %d %s", tool, r.status, r.text)
		}
	}
}
