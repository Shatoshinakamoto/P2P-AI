// admin_agent_runs_test.go -- GET /v1/admin/agents/runs (desktop app G-5): every key's runs for an
// admin, summaries only; refused for other keys; bounded; 404 when agent runs are off.
package gateway

import (
	"strings"
	"testing"
)

func TestAdminAgentRunsList(t *testing.T) {
	ae := agentEnv(t, nil)
	f, _ := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	newScript(f, callTools(toolCallOf("read_file", Map{"path": "a.txt"})))
	r := mustStatus(t, ae.call("POST", "/v1/agents/runs", owner, runBody(pid, "read_file")), 202, "start")
	id, _ := r.json["id"].(string)
	waitRun(t, ae, owner, id)

	// The run's owner sees it on the per-key route; the admin key's own list is empty.
	if n := len(mustStatus(t, ae.call("GET", "/v1/agents/runs", adminKey, nil), 200, "admin own").json["data"].([]any)); n != 0 {
		t.Fatalf("admin's own list has %d runs", n)
	}
	// The admin route lists every key's runs with the owner, without the result.
	a := mustStatus(t, ae.call("GET", "/v1/admin/agents/runs", adminKey, nil), 200, "admin list")
	data := a.json["data"].([]any)
	if len(data) != 1 {
		t.Fatalf("admin list: %s", a.text)
	}
	run := data[0].(map[string]any)
	if run["id"] != id || run["key_id"] == "" || run["key_id"] == nil || run["state"] != agentCompleted {
		t.Fatalf("row: %v", run)
	}
	if _, has := run["result"]; has {
		t.Fatal("the admin list must not carry the run's result")
	}
	if strings.Contains(a.text, "a.txt") {
		t.Fatal("tool arguments leaked into the admin list")
	}
	if a.json["states"].(map[string]any)[agentCompleted] != float64(1) {
		t.Fatalf("states: %v", a.json["states"])
	}

	// Other keys are refused; the limit is checked.
	mustStatus(t, ae.call("GET", "/v1/admin/agents/runs", owner, nil), 403, "user key")
	mustStatus(t, ae.call("GET", "/v1/admin/agents/runs", "", nil), 401, "no key")
	for _, q := range []string{"0", "1001", "x", "-1"} {
		mustStatus(t, ae.call("GET", "/v1/admin/agents/runs?limit="+q, adminKey, nil), 400, "limit "+q)
	}
	if n := len(mustStatus(t, ae.call("GET", "/v1/admin/agents/runs?limit=1", adminKey, nil), 200, "limit 1").json["data"].([]any)); n != 1 {
		t.Fatalf("limit 1 gave %d", n)
	}

	// Off: 404, so the app can say the feature is off.
	e := setup(t, nil)
	mustStatus(t, e.call("GET", "/v1/admin/agents/runs", adminKey, nil), 404, "off")
}
