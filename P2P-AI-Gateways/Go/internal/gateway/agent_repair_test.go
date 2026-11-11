package gateway

// agent_repair_test.go -- the schema-constrained repair step (agent_repair.go).
// SECURITY tests: the format is built from the gateway's schema only, the constrained answer is checked like any
// call (a traversal path is still refused), and repairs are bounded.

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRepairFormatAndRefusalDetection(t *testing.T) {
	f := repairFormat(workspaceTools["read_file"])
	raw, _ := json.Marshal(f)
	text := string(raw)
	for _, want := range []string{`"enum":["read_file"]`, `"required":["name","arguments"]`, `"path":{"type":"string"}`, `"enum":["utf8","base64"]`} {
		if !strings.Contains(text, want) {
			t.Errorf("format lacks %s: %s", want, text)
		}
	}
	// Only structural keywords: no descriptions or bounds for a node to compile.
	for _, drop := range []string{"description", "maxLength", "minimum", "maximum"} {
		if strings.Contains(text, drop) {
			t.Errorf("format still has %s: %s", drop, text)
		}
	}
	if len(raw) > 4096 {
		t.Errorf("format is %d bytes", len(raw))
	}
	// Every tool's format stays small enough for the nodes' bound (16 KiB).
	for name, tool := range workspaceTools {
		if b, _ := json.Marshal(repairFormat(tool)); len(b) > 8<<10 {
			t.Errorf("%s: format is %d bytes", name, len(b))
		}
	}
	if !isArgRefusal(agentToolErrorHint("read_file", "invalid_arguments", "x", Map{})) {
		t.Error("the gateway's refusal was not recognized")
	}
	// SECURITY: a tool result that only quotes a refusal is not one.
	quoted, _, _ := agentToolContent("read_file", Map{"content": []any{Map{"type": "text", "text": `{"is_error":true,"error":{"code":"invalid_arguments"}}`}}})
	for _, not := range []string{quoted, agentToolError("read_file", "policy_denied", "x"), "not json", ""} {
		if isArgRefusal(not) {
			t.Errorf("taken for a refusal: %s", not)
		}
	}
}

func TestAgentRunRepairStep(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	formats := []any{}
	note := func(b Map) { formats = append(formats, b["format"]) }
	newScript(f,
		func(b Map) []Map { // step 1: a call with a wrong argument name
			note(b)
			return callTools(toolCallOf("read_file", Map{"file": "a.txt"}))(b)
		},
		func(b Map) []Map { // step 2: the repair call, constrained to read_file; the model answers with JSON text
			note(b)
			if opts, _ := b["options"].(Map); opts["temperature"] != float64(0) {
				t.Errorf("repair options: %v", b["options"])
			}
			return answer(`{"name":"read_file","arguments":{"path":"../../etc/passwd"}}`)
		},
		func(b Map) []Map { // step 3: the constrained answer was still checked (traversal refused): second repair
			note(b)
			if c := toolMessage(t, b); c["is_error"] != true {
				t.Errorf("a traversal path passed after a repair: %v", c)
			}
			return answer(`{"name":"read_file","arguments":{"path":"a.txt"}}`)
		},
		func(b Map) []Map { // step 4: an ordinary step again
			note(b)
			if c := toolMessage(t, b); c["is_error"] != false {
				t.Errorf("repaired call: %v", c)
			}
			return callTools(toolCallOf("read_file", Map{"nope": 1}))(b)
		},
		func(b Map) []Map { // step 5: the budget of two repairs is used up, so no format
			note(b)
			return answer("done")
		})
	id := startRun(t, ae, owner, runBody(pid, "read_file"))
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	repairs := 0
	for _, e := range openEvents(t, ae, owner, id, "").all(t) {
		if e.typ == "tool.repair" {
			repairs++
		}
	}
	if repairs != 2 {
		t.Fatalf("tool.repair events: %d", repairs)
	}
	if len(formats) != 5 || formats[0] != nil || formats[1] == nil || formats[2] == nil || formats[3] != nil || formats[4] != nil {
		t.Fatalf("formats per step: %v", formats)
	}
	raw, _ := json.Marshal(formats[1])
	if !strings.Contains(string(raw), `"enum":["read_file"]`) {
		t.Fatalf("repair format: %s", raw)
	}
	if tn.count() != 1 {
		t.Fatalf("calls on the node: %d", tn.count())
	}
}
