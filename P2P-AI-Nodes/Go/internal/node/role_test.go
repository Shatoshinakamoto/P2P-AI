package node

// role_test.go -- ADR-037 P3: the node's role (role.go). "tools" reports no models and refuses model commands;
// "models" reports no tool records and refuses tool commands; "both" (default) is unchanged; the config value is
// one of three words (CWE-20). The node enforces the role itself, before any handler (CWE-636, NIST AC-6).

import (
	"strings"
	"testing"
)

func TestRoleConfig(t *testing.T) {
	base := `{"node_name":"n","gateway_url":"https://gw.example.org","gateway_id":"g","gateway_public_key_hex":"` + strings.Repeat("ab", 32) + `"`
	c, err := ParseConfig([]byte(base + `}`))
	if err != nil || c.Role != RoleBoth {
		t.Fatalf("default role must be both: %v %q", err, c.Role)
	}
	for _, r := range []string{"models", "tools", "both"} {
		if c, err = ParseConfig([]byte(base + `,"role":"` + r + `"}`)); err != nil || c.Role != r {
			t.Fatalf("role %s not read: %v", r, err)
		}
	}
	for _, bad := range []string{`"admin"`, `"Tools"`, `1`, `"models,tools"`} {
		if _, err = ParseConfig([]byte(base + `,"role":` + bad + `}`)); err == nil {
			t.Fatalf("role %s accepted", bad)
		}
	}
}

func TestRoleClassifiesCommands(t *testing.T) {
	for _, typ := range []string{"run_inference", "embed", "model_info", "load_model", "unload_model", "eval_job", "train_job"} {
		if !modelCommand(typ) || toolCommand(typ) {
			t.Fatalf("%s must be a model command", typ)
		}
	}
	for _, typ := range []string{"run_job", "cancel_run", "session_open", "session_op", "web_fetch", "web_browse",
		"compose_up_test", "workspace_materialize", "workspace_tool", "archive_export"} {
		if !toolCommand(typ) || modelCommand(typ) {
			t.Fatalf("%s must be a tool command", typ)
		}
	}
	for _, typ := range []string{"health_check", "cancel_job"} {
		if toolCommand(typ) || modelCommand(typ) {
			t.Fatalf("%s must stay allowed for every role", typ)
		}
	}
}

func TestToolsRoleServesNoModels(t *testing.T) {
	gw, ol, n := setup(t)
	ol.mu.Lock()
	ol.Loaded["llama3.2:1b"] = true
	ol.mu.Unlock()
	n.Cfg.Role = RoleTools
	caps := n.Capabilities()
	if caps["role"] != RoleTools || len(caps["models"].([]string)) != 0 || len(caps["loaded"].([]map[string]any)) != 0 ||
		len(caps["recommended_models"].([]string)) != 0 {
		t.Fatalf("a tools node reported models: role=%v models=%v loaded=%v", caps["role"], caps["models"], caps["loaded"])
	}
	cycle(t, n)
	gw.Send(infoCmd("t-info", map[string]any{}), EnvOpts{})
	gw.Send(cmd("t-hc", "health_check", map[string]any{}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool { return gw.Result("t-info") != nil && gw.Result("t-hc") != nil })
	if r := gw.Result("t-info"); r["ok"] != false || errCode(r) != "permission_denied" || errMsg(r) != "role_denied" {
		t.Fatalf("a tools node ran a model command: %v", r)
	}
	if r := gw.Result("t-hc"); r["ok"] != true {
		t.Fatalf("health checks must stay allowed: %v", r)
	}
}

func TestModelsRoleRunsNoTools(t *testing.T) {
	gw, ol, n := setup(t)
	ol.mu.Lock()
	ol.Loaded["llama3.2:1b"] = true
	ol.mu.Unlock()
	n.Cfg.Role = RoleModels
	caps := n.Capabilities()
	ws, _ := caps["workspace"].(map[string]any)
	if caps["role"] != RoleModels || caps["sandbox"] != nil || caps["net"] != nil || caps["compose"] != nil ||
		len(ws["features"].([]string)) != 0 {
		t.Fatalf("a models node reported tool records: %v", caps)
	}
	if len(caps["models"].([]string)) == 0 {
		t.Fatal("a models node must still report its models")
	}
	cycle(t, n)
	gw.Send(cmd("m-job", "run_job", map[string]any{"job_id": "j1"}), EnvOpts{})
	gw.Send(cmd("m-ws", "workspace_materialize", map[string]any{"workspace_id": "w1"}), EnvOpts{})
	gw.Send(infoCmd("m-info", map[string]any{}), EnvOpts{})
	cycle(t, n)
	waitFor(t, func() bool {
		return gw.Result("m-job") != nil && gw.Result("m-ws") != nil && gw.Result("m-info") != nil
	})
	for _, id := range []string{"m-job", "m-ws"} {
		if r := gw.Result(id); r["ok"] != false || errMsg(r) != "role_denied" {
			t.Fatalf("a models node ran tool command %s: %v", id, r)
		}
	}
	if r := gw.Result("m-info"); r["ok"] != true {
		t.Fatalf("a models node must still answer model commands: %v", r)
	}
}
