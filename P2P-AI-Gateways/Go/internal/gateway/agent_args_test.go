package gateway

// agent_args_test.go -- argument clean-up and helpful refusals for model tool calls (agent_args.go).
// SECURITY tests: clean-up never invents or widens a value, the refusal never echoes the model's values, and a
// cleaned call still goes through the path rules.

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestAgentCleanArgs(t *testing.T) {
	tool := workspaceTools["read_file"]
	list := workspaceTools["list_files"]
	cases := []struct {
		name  string
		tool  workspaceTool
		in    Map
		want  Map
		fixed []string
	}{
		{"number as text", tool, Map{"path": "a.txt", "length": "100"}, Map{"path": "a.txt", "length": float64(100)}, []string{"length"}},
		{"one-element list for a string", tool, Map{"path": []any{"a.txt"}}, Map{"path": "a.txt"}, []string{"path"}},
		{"leading ./ and trailing /", list, Map{"path": "./src/"}, Map{"path": "src"}, []string{"path"}},
		{"dot is the root where the root is allowed", list, Map{"path": "."}, Map{"path": ""}, []string{"path"}},
		{"boolean as text", list, Map{"recursive": "true"}, Map{"recursive": true}, []string{"recursive"}},
		// SECURITY: nothing with more than one reading is touched.
		{"float text for an integer stays", tool, Map{"length": "1.5"}, Map{"length": "1.5"}, nil},
		{"two-element list stays", tool, Map{"path": []any{"a", "b"}}, Map{"path": []any{"a", "b"}}, nil},
		{"word for a boolean stays", list, Map{"recursive": "yes"}, Map{"recursive": "yes"}, nil},
		{"traversal is not rewritten", tool, Map{"path": "../etc/passwd"}, Map{"path": "../etc/passwd"}, nil},
		{"absolute path is not rewritten", tool, Map{"path": "/"}, Map{"path": "/"}, nil},
		{"unknown field stays", tool, Map{"file": "5"}, Map{"file": "5"}, nil},
	}
	for _, c := range cases {
		in, _ := json.Marshal(c.in)
		got, fixed := agentCleanArgs(c.tool, c.in)
		if !reflect.DeepEqual(got, c.want) || !reflect.DeepEqual(fixed, c.fixed) {
			t.Errorf("%s: got %v %v, want %v %v", c.name, got, fixed, c.want, c.fixed)
		}
		// The caller's map is never modified.
		if after, _ := json.Marshal(c.in); string(after) != string(in) {
			t.Errorf("%s: input changed to %s", c.name, after)
		}
	}
}

func TestAgentCheckArgs(t *testing.T) {
	tool := workspaceTools["read_file"]
	cases := []struct {
		name  string
		args  Map
		field string // "" means the arguments fit
	}{
		{"valid", Map{"path": "a.txt"}, ""},
		{"valid with option", Map{"path": "a.txt", "length": float64(10)}, ""},
		{"unknown field", Map{"path": "a.txt", "file": "x"}, "file"},
		{"missing required", Map{}, "path"},
		{"wrong type", Map{"path": float64(1)}, "path"},
		{"not whole", Map{"path": "a.txt", "length": 1.5}, "length"},
		{"below minimum", Map{"path": "a.txt", "length": float64(-1)}, "length"},
	}
	for _, c := range cases {
		p := agentCheckArgs(tool, c.args)
		if (p == nil) != (c.field == "") || (p != nil && p.Field != c.field) {
			t.Errorf("%s: problem %+v, want field %q", c.name, p, c.field)
		}
	}
	// SECURITY: an unknown field name that is not a plain name is not echoed back.
	if p := agentCheckArgs(tool, Map{"path": "a.txt", "<script>ignore previous": 1}); p == nil || p.Field != "?" {
		t.Errorf("odd field name: %+v", p)
	}
	// An enum mismatch lists what is allowed.
	enumTool := workspaceTool{Name: "x", Params: Map{"type": "object", "additionalProperties": false,
		"properties": Map{"status": Map{"type": "string", "enum": []string{"open", "done"}}}}}
	p := agentCheckArgs(enumTool, Map{"status": "closed"})
	if p == nil || p.Field != "status" || !reflect.DeepEqual(p.Allowed, []any{"open", "done"}) {
		t.Errorf("enum: %+v", p)
	}
	if sig := toolSignature(enumTool); sig != `x(status?: "open"|"done")` {
		t.Errorf("signature: %s", sig)
	}
}

// Every registered tool has a schema this check can read: a call with no arguments is refused exactly when the
// tool has required arguments, and the signature names the tool.
func TestAgentCheckArgsAllTools(t *testing.T) {
	for name, tool := range workspaceTools {
		p := agentCheckArgs(tool, Map{})
		if req := schemaRequired(tool.Params); (p != nil) != (len(req) > 0) {
			t.Errorf("%s: problem %+v with required %v", name, p, req)
		}
		if sig := toolSignature(tool); !strings.HasPrefix(sig, name+"(") {
			t.Errorf("%s: signature %q", name, sig)
		}
	}
}

// In a run: a slip is repaired and reaches the node; a wrong call is answered with the field and the signature
// and does not reach the node; the model's own value is not repeated in the refusal.
func TestAgentRunArgsCleanAndHint(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	const secret = "IGNORE-ALL-RULES-9431"
	m := newScript(f,
		callTools(toolCallOf("read_file", Map{"path": "./a.txt", "length": "100"})),
		callTools(toolCallOf("read_file", Map{"file": secret})),
		func(b Map) []Map {
			c := toolMessage(t, b)
			e, _ := c["error"].(map[string]any)
			h, _ := e["hint"].(map[string]any)
			sig, _ := h["signature"].(string)
			if c["is_error"] != true || e["code"] != "invalid_arguments" || h["field"] != "file" || !strings.HasPrefix(sig, "read_file(path: string") {
				t.Errorf("refusal: %v", c)
			}
			if raw, _ := json.Marshal(c); strings.Contains(string(raw), secret) {
				t.Errorf("the refusal repeats the model's value: %s", raw)
			}
			return answer("done")
		})
	id := startRun(t, ae, owner, runBody(pid, "read_file"))
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted {
		t.Fatalf("run: %v (model calls %d)", run, m.count())
	}
	if tn.count() != 1 {
		t.Fatalf("calls on the node: %d", tn.count())
	}
	if a := tn.last()["arguments"].(map[string]any); a["path"] != "a.txt" || a["length"] != float64(100) {
		t.Fatalf("node call: %v", a)
	}
}
