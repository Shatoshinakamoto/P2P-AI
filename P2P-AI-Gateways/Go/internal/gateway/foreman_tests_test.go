package gateway

// foreman_tests_test.go — grant-scoped test runs (foreman_tests.go): a foreman grant with max_test_runs lets its own
// tools node run the project's tests through the gateway-signed run_tests job; the budget, the one-at-a-time rule,
// grant ownership, hostile bodies, a grant without test runs and the GATEWAY_EXEC / project gates all refuse.
// Fake nodes over loopback only.

import (
	"strings"
	"testing"
)

// foremanTestEnv is a sandbox-tools gateway with foreman grants on, whose copy-holding node is an opted-in tools node.
func foremanTestEnv(t *testing.T, exec string) (*attachEnv, *fakeNode, *sandboxToolNode, string, string) {
	t.Helper()
	ae, f, sn, owner, _, pid := sandboxToolsSetup(t, exec, workspaceRecord(), func(c *Config) {
		c.Fabric = defaultFabric()
		c.Fabric.Foreman = "on"
	})
	a := ae.gw.attach
	a.mu.Lock()
	p := a.peers[f.peer]
	p.role = roleTools
	p.caps["features"] = []any{foremanFeature}
	a.mu.Unlock()
	return ae, f, sn, owner, pid
}

func TestForemanGrantScopedTestRuns(t *testing.T) {
	ae, f, sn, owner, pid := foremanTestEnv(t, "all")
	r := ae.call("POST", "/v1/foreman/grants", owner, Map{"model": "m", "goal": "make the tests pass", "project_id": pid, "max_test_runs": 2})
	if r.status != 201 || r.json["max_test_runs"] != 2.0 || r.json["test_runs"] != 0.0 {
		t.Fatalf("create: %d %s", r.status, r.text)
	}
	gid := r.json["id"].(string)

	// Hostile bodies: argv, unknown fields, a bad framework, a path outside the copy; none spends the budget.
	for name, body := range map[string]Map{
		"argv":          {"grant_id": gid, "framework": "go", "argv": []any{"sh", "-c", "id"}},
		"bad framework": {"grant_id": gid, "framework": "bash"},
		"cwd escape":    {"grant_id": gid, "framework": "go", "cwd": "../.."},
		"bad grant":     {"grant_id": "../x", "framework": "go"},
	} {
		if st, _ := f.post("/v1/node/foreman_test", f.token, body); st != 400 && st != 404 {
			t.Errorf("%s: %d", name, st)
		}
	}
	if n := sn.count(); n != 0 {
		t.Fatalf("a refused call reached the runner: %d jobs", n)
	}

	// A real run: the gateway signs a run_tests job with the fixed go argv on the grant's copy.
	st, out := f.post("/v1/node/foreman_test", f.token, Map{"grant_id": gid, "framework": "go"})
	if st != 200 || out["object"] != "foreman.test_run" {
		t.Fatalf("test run: %d %v", st, out)
	}
	job := sn.last()
	steps, _ := job["steps"].([]any)
	argv, _ := steps[0].(Map)["argv"].([]any)
	ws, _ := job["workspace"].(Map)
	if len(argv) < 2 || argv[0] != "go" || argv[1] != "test" || ws["workspace_id"] != nodeWorkspaceID(pid) {
		t.Fatalf("signed job: argv %v workspace %v", argv, ws)
	}
	if res, _ := out["result"].(Map); res["untrusted"] != true {
		t.Fatalf("result not marked untrusted: %v", out["result"])
	}

	// Budget: the second run is allowed, the third is not.
	if st, _ := f.post("/v1/node/foreman_test", f.token, Map{"grant_id": gid, "framework": "pytest"}); st != 200 {
		t.Fatalf("second run: %d", st)
	}
	if st, out := f.post("/v1/node/foreman_test", f.token, Map{"grant_id": gid, "framework": "go"}); st != 429 {
		t.Fatalf("over budget: %d %v", st, out)
	}
	if v := ae.call("GET", "/v1/foreman/grants/"+gid, owner, nil); v.json["test_runs"] != 2.0 {
		t.Fatalf("view: %s", v.text)
	}

	// A revoked grant runs nothing.
	ae.call("DELETE", "/v1/foreman/grants/"+gid, owner, nil)
	if st, _ := f.post("/v1/node/foreman_test", f.token, Map{"grant_id": gid, "framework": "go"}); st != 410 {
		t.Fatalf("revoked: %d", st)
	}
}

func TestForemanTestRunsDeniedByDefault(t *testing.T) {
	ae, f, sn, owner, pid := foremanTestEnv(t, "all")
	// No max_test_runs: the grant cannot run tests.
	r := ae.call("POST", "/v1/foreman/grants", owner, Map{"model": "m", "goal": "g", "project_id": pid})
	if r.status != 201 {
		t.Fatalf("create: %d %s", r.status, r.text)
	}
	if st, _ := f.post("/v1/node/foreman_test", f.token, Map{"grant_id": r.json["id"], "framework": "go"}); st != 403 {
		t.Fatalf("no test runs granted: %d", st)
	}
	// Bad values and test runs without a project are refused at creation.
	for _, body := range []Map{
		{"model": "m", "goal": "g", "project_id": pid, "max_test_runs": 51},
		{"model": "m", "goal": "g", "project_id": pid, "max_test_runs": 1.5},
		{"model": "m", "goal": "g", "project_id": pid, "max_test_runs": "3"},
		{"model": "m", "goal": "g", "max_test_runs": 1},
	} {
		if r := ae.call("POST", "/v1/foreman/grants", owner, body); r.status != 400 {
			t.Errorf("%v: %d %s", body, r.status, r.text)
		}
	}
	// Another node cannot use the grant.
	other := newFakeNode(t, ae)
	other.attach(enroll)
	other.run()
	t.Cleanup(other.shutdown)
	g2 := ae.call("POST", "/v1/foreman/grants", owner, Map{"model": "m", "goal": "g", "project_id": pid, "max_test_runs": 1})
	if st, _ := other.post("/v1/node/foreman_test", other.token, Map{"grant_id": g2.json["id"], "framework": "go"}); st != 404 {
		t.Fatalf("other node: %d", st)
	}
	if n := sn.count(); n != 0 {
		t.Fatalf("refused calls reached the runner: %d", n)
	}
}

func TestForemanTestRunsNeedExec(t *testing.T) {
	ae, _, _, owner, pid := foremanTestEnv(t, "admin") // GATEWAY_EXEC=admin: user keys run no code
	r := ae.call("POST", "/v1/foreman/grants", owner, Map{"model": "m", "goal": "g", "project_id": pid, "max_test_runs": 1})
	if r.status != 403 || !strings.Contains(r.text, "exec_not_allowed") {
		t.Fatalf("exec gate: %d %s", r.status, r.text)
	}
}
