// agent_examples.go -- one valid example call per tool, and the settings for small models in agent runs.
//
// Purpose (docs/features/tool-capability-plan.md, section 3, items 5 and 6): a small model copies a pattern more
// reliably than it reads a JSON schema. Each tool with required arguments has one example here. It is shown
//   - in the description of the tools offered to a small model (agentToolDefsFor), and
//   - in an invalid_arguments refusal (hint.example), so the next try has a pattern to follow.
//
// Item 6: a small model that the caller gave no temperature runs tool steps at temperature 0 (Ollama's own advice
// for tool calling), see agentSmallModelOptions.
//
// Trust: everything here is written by the gateway's maintainers (trusted, fixed text). Nothing from a model, a
// file or a user enters an example. SECURITY: the examples use made-up relative paths and harmless values only: no
// secrets, hosts or absolute paths (CWE-200), and TestAgentToolExamples proves each one passes the same argument
// checks as a real call (schema and path rules), so an example can never teach a refused call (CWE-20).
//
// Dependencies: standard library only.
package gateway

import "encoding/json"

// agentToolExamples maps a tool name to one valid arguments object. Every tool with a required argument has one,
// except context_chunk, whose id only comes from a context_search answer (TestAgentToolExamples).
var agentToolExamples = map[string]Map{
	"read_file":               {"path": "src/main.py"},
	"stat_file":               {"path": "README.md"},
	"file_info":               {"path": "docs/guide.pdf"},
	"extract_text":            {"path": "docs/guide.pdf"},
	"search_text":             {"query": "def parse", "path": "src"},
	"find_files":              {"pattern": "*_test.go"},
	"find_definition":         {"name": "parse_args"},
	"write_file":              {"path": "notes/todo.md", "text": "# To do\n"},
	"make_directory":          {"path": "build/out"},
	"move_path":               {"from": "old_name.py", "to": "new_name.py"},
	"delete_path":             {"path": "build/out.tmp"},
	"replace_in_file":         {"path": "src/calc.py", "old_text": "return a - b", "new_text": "return a + b"},
	"apply_patch":             {"patch": "--- a/src/calc.py\n+++ b/src/calc.py\n@@ -1,2 +1,2 @@\n def add(a, b):\n-    return a - b\n+    return a + b\n"},
	"git_blame":               {"path": "src/calc.py", "start_line": float64(1), "end_line": float64(40)},
	"git_grep":                {"pattern": "def add"},
	"diagnostics":             {"checker": "python", "path": "src"},
	"lookup_docs":             {"language": "python", "name": "json.loads"},
	"compose_check":           {"path": "docker-compose.yml"},
	"compose_up_test":         {"path": "docker-compose.yml", "check": Map{"service": "app", "command": []any{"sh", "-c", "wget -qO- http://api:8080/health"}}},
	"workspace_snapshot":      {"label": "before-refactor"},
	"workspace_restore":       {"snapshot_id": "0123456789abcdef"},
	"workspace_snapshot_drop": {"snapshot_id": "0123456789abcdef"},
	"run_command":             {"argv": []any{"python3", "-m", "pytest", "-q"}},
	"run_python":              {"code": "import glob\nprint(len(glob.glob('**/*.py', recursive=True)))"},
	"run_tests":               {"framework": "pytest"},
	"test_matrix":             {"framework": "pytest"},
	"rerun_failures":          {"framework": "pytest", "tests": []any{"tests/test_calc.py::test_add"}},
	"format_check":            {"checker": "go", "path": "cmd"},
	"git_commit":              {"message": "Fix add() to return the sum"},
	"dc_read_file":            {"path": "docs/report.pdf"},
	"dc_get_file_info":        {"path": "data/sales.xlsx"},
	"dc_search":               {"pattern": "TODO", "file_pattern": "*.py"},
	"context_search":          {"query": "where is the config loaded"},
	"context_imports":         {"path": "src/main.py"},
	"context_symbols":         {"name": "parse_args"},
	"suggest_tools":           {"task": "find where a function is defined"},
	"plan_step":               {"step": float64(1), "total": float64(3), "thought": "Read src/calc.py to see how add is written (read_file)."},
	"task_add":                {"title": "Add a test for the parser"},
	"task_update":             {"id": "t3", "status": "done"},
	"web_fetch":               {"url": "https://docs.python.org/3/library/json.html"},
	"web_browse":              {"url": "https://docs.python.org/3/search.html", "steps": []any{Map{"action": "click", "target": "e12"}}},
	"web_search":              {"query": "python json dump indent"},
	"docs_lookup":             {"library": "/psf/requests", "topic": "timeouts"},
	"process_start":           {"argv": []any{"python3", "-u", "-m", "http.server", "8000"}},
	"process_read":            {"proc_id": "p1", "wait_ms": float64(3000)},
	"process_write":           {"proc_id": "p1", "data": "print(1 + 1)\n"},
	"process_stop":            {"proc_id": "p1"},
}

// agentExampleNote introduces an example in a tool description.
const agentExampleNote = " Example arguments (use your own values): "

// agentToolExample returns the example call of a tool in the shape a model writes ({"name", "arguments"}), or nil.
func agentToolExample(name string) Map {
	args, has := agentToolExamples[name]
	if !has {
		return nil
	}
	return Map{"name": name, "arguments": args}
}

// agentToolDefsFor is agentToolDefs with each tool's example added to its description when examples is true
// (small models). The schema itself is not changed.
func agentToolDefsFor(tools []workspaceTool, examples bool) []Map {
	if !examples {
		return agentToolDefs(tools)
	}
	out := make([]Map, 0, len(tools))
	for _, t := range tools {
		desc := t.Desc
		if args, has := agentToolExamples[t.Name]; has {
			if b, err := json.Marshal(args); err == nil {
				desc += agentExampleNote + string(b)
			}
		}
		out = append(out, Map{"type": "function", "function": Map{"name": t.Name, "description": desc, "parameters": t.Params}})
	}
	return out
}

// isSmallModel reports whether the gateway knows the model to be below agentSmallModelB billion parameters.
// An unknown size is not small, so nothing changes for a model the gateway cannot size.
func (g *Gateway) isSmallModel(model string) bool {
	sz := g.modelSizeB(model)
	return sz > 0 && sz < agentSmallModelB
}

// agentSmallModelOptions returns the run's sampling options for a small model: the caller's own, plus
// temperature 0 when the caller set none. A tool call is a formatting task, and at a higher temperature a small
// model drifts from the schema more often. The caller's explicit choice always wins.
func agentSmallModelOptions(opts Map) Map {
	if _, set := opts["temperature"]; set {
		return opts
	}
	out := make(Map, len(opts)+1)
	for k, v := range opts {
		out[k] = v
	}
	out["temperature"] = float64(0)
	return out
}
