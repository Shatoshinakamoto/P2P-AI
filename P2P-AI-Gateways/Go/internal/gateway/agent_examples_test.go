package gateway

// agent_examples_test.go -- the example calls shown to small models (agent_examples.go).
// SECURITY test: every example passes the same argument checks as a real call, so it cannot teach a refused call.

import (
	"strings"
	"testing"
)

func TestAgentToolExamples(t *testing.T) {
	for name, args := range agentToolExamples {
		tool, known := workspaceTools[name]
		if !known {
			t.Errorf("example for %s: no such tool", name)
			continue
		}
		if cleaned, fixed := agentCleanArgs(tool, args); len(fixed) > 0 {
			t.Errorf("example for %s needs clean-up of %v: %v", name, fixed, cleaned)
		}
		if p := agentCheckArgs(tool, args); p != nil {
			t.Errorf("example for %s does not fit its schema: %+v", name, p)
		}
		if _, _, e := parseToolRequest(Map{"arguments": args}, tool); e != nil {
			t.Errorf("example for %s is refused: %s", name, e.msg)
		}
	}
	// Every tool with a required argument has an example (context_chunk ids only come from context_search).
	for name, tool := range workspaceTools {
		if _, has := agentToolExamples[name]; !has && len(schemaRequired(tool.Params)) > 0 && name != "context_chunk" {
			t.Errorf("tool %s has required arguments but no example", name)
		}
	}
}

func TestAgentSmallModelDefsAndOptions(t *testing.T) {
	tools := []workspaceTool{workspaceTools["read_file"], workspaceTools["list_files"]}
	plain := agentToolDefsFor(tools, false)
	withEx := agentToolDefsFor(tools, true)
	desc := func(defs []Map, i int) string { return defs[i]["function"].(Map)["description"].(string) }
	if desc(plain, 0) != tools[0].Desc || !strings.HasSuffix(desc(withEx, 0), agentExampleNote+`{"path":"src/main.py"}`) {
		t.Fatalf("read_file descriptions: %q / %q", desc(plain, 0), desc(withEx, 0))
	}
	if desc(withEx, 1) != tools[1].Desc { // no required argument, no example
		t.Fatalf("list_files description: %q", desc(withEx, 1))
	}
	// Temperature 0 only when the caller set none; the caller's map is not modified.
	in := Map{"num_predict": float64(64)}
	if out := agentSmallModelOptions(in); out["temperature"] != float64(0) || out["num_predict"] != float64(64) || len(in) != 1 {
		t.Fatalf("options: %v from %v", out, in)
	}
	if out := agentSmallModelOptions(Map{"temperature": 0.7}); out["temperature"] != 0.7 {
		t.Fatalf("the caller's temperature was replaced: %v", out)
	}
	g := &Gateway{Cfg: Config{AutopilotModelSizes: map[string]float64{"tuned": 7}}}
	for model, want := range map[string]bool{"qwen2.5:3b": true, "tuned": true, "qwen2.5:14b": false, "mystery": false} {
		if g.isSmallModel(model) != want {
			t.Errorf("isSmallModel(%s) != %v", model, want)
		}
	}
	// The refusal hint carries the example.
	h := agentArgHint(workspaceTools["read_file"], &argProblem{Field: "path", Message: "x"})
	if ex, _ := h["example"].(Map); ex["name"] != "read_file" {
		t.Fatalf("hint: %v", h)
	}
}
