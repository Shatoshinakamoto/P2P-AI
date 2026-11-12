// code_nav_tools_test.go covers find_definition (code_nav_tools.go) through the tool route against a fake node that
// answers search_text over a set of files like the node's toolkit does. It checks definitions in Python, Go,
// JavaScript, Ruby and shell files, test files listed last, qualified names, the second search without letter case,
// names that are only used, bad arguments, a failing search, a node answer with hostile entries, and that the tool
// is a read tool of the gateway kind that never writes.
package gateway

import (
	"sort"
	"strconv"
	"strings"
	"testing"
)

// searchNode is a fake node that holds files and answers search_text like the toolkit: literal text, optional folder,
// letter case on or off, at most max_results hits, previews of at most 200 characters. extra hits are appended to
// every answer (hostile node data); fail makes every search a tool error.
type searchNode struct {
	files map[string]string
	calls []Map
	extra []any
	fail  bool
}

func (n *searchNode) reply(body Map) Map {
	args := body["arguments"].(Map)
	res := Map{"ok": true, "workspace_id": body["workspace_id"], "tool": body["tool"], "is_error": false, "untrusted": true}
	if body["tool"] != "search_text" {
		res["is_error"], res["structured"] = true, Map{"error": Map{"code": "unexpected", "message": "only search_text"}}
		return res
	}
	n.calls = append(n.calls, args)
	if n.fail {
		res["is_error"], res["structured"] = true, Map{"error": Map{"code": "not_found", "message": "no such folder"}}
		return res
	}
	query, _ := args["query"].(string)
	folder, _ := args["path"].(string)
	caseSensitive := args["case_sensitive"] != false
	max := 50
	if f, ok := args["max_results"].(float64); ok {
		max = int(f)
	}
	paths := make([]string, 0, len(n.files))
	for p := range n.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	hits, truncated := []any{}, false
	for _, p := range paths {
		if folder != "" && p != folder && !strings.HasPrefix(p, folder+"/") {
			continue
		}
		for i, line := range strings.Split(n.files[p], "\n") {
			col := strings.Index(line, query)
			if !caseSensitive {
				col = strings.Index(strings.ToLower(line), strings.ToLower(query))
			}
			if col < 0 {
				continue
			}
			if len(hits) == max {
				truncated = true
				break
			}
			if len(line) > 200 {
				line = line[:200]
			}
			hits = append(hits, Map{"path": p, "line": float64(i + 1), "column": float64(col + 1), "preview": line})
		}
	}
	hits = append(hits, n.extra...)
	res["structured"] = Map{"query": query, "hits": hits, "files_scanned": float64(len(paths)), "truncated": truncated}
	return res
}

// TestFindDefinition drives find_definition through the tool route: what a small model needs to find the file to edit.
func TestFindDefinition(t *testing.T) {
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	n := &searchNode{files: map[string]string{
		"app/main.py":         "from app.util import slugify, parse_args\n\n\ndef main():\n    args = parse_args()\n    print(slugify(args.title))\n",
		"app/util.py":         "import re\n\nMAX_LEN = 40\n\n\ndef slugify(text):\n    return re.sub('[^a-z]+', '-', text.lower())[:MAX_LEN]\n\n\ndef parse_args():\n    return None\n",
		"tests/test_util.py":  "from app.util import slugify\n\n\ndef parse_args():\n    return 'fake'\n\n\ndef test_slugify():\n    assert slugify('A B') == 'a-b'\n",
		"calc/calc.go":        "package calc\n\ntype Calculator struct{ total int }\n\nfunc (c *Calculator) Add(n int) int {\n\tc.total += n\n\treturn c.total\n}\n\nvar DefaultScale = 2\n",
		"web/format.js":       "export const formatPrice = (n) => `$${n}`;\n\nclass Cart {\n  addItem(item) {\n    if (item) {\n      return formatPrice(item.price);\n    }\n  }\n}\n",
		"lib/greeter.rb":      "module Greeter\n  def self.hello?(name)\n    name\n  end\nend\n",
		"scripts/build.sh":    "#!/bin/sh\nbuild_all() {\n  echo build\n}\nbuild_all\n",
		"package.json":        "{\"name\": \"slugify\", \"scripts\": {\"parse_args\": \"x\"}}\n",
		"docs/notes.md":       "# slugify\nUse slugify for titles.\n",
		"app/uses_json.py":    "import json\n\n\ndef load(s):\n    return json.loads(s)\n",
		"app/two_defs.py":     "def twice():\n    pass\n\n\ndef twice():\n    pass\n",
		"src/component.tsx":   "  render() {\n    if (x) {}\n  }\n",
		"spec/cart.spec.js":   "function formatPrice() {}\n",
		"deep/__tests__/x.js": "function formatPrice() {}\n",
	}}
	tn.reply = n.reply
	call := func(key string, args Map) resp {
		return ae.call("POST", toolPath(pid, "find_definition"), key, Map{"arguments": args})
	}
	find := func(args Map) map[string]any {
		t.Helper()
		r := mustStatus(t, call(viewer, args), 200, "find")
		if r.json["is_error"] != false || r.json["untrusted"] != true {
			t.Fatalf("find %v: %s", args, r.text)
		}
		return r.json["structured"].(map[string]any)
	}
	defsOf := func(st map[string]any) []string {
		var out []string
		for _, d := range st["definitions"].([]any) {
			m := d.(map[string]any)
			out = append(out, m["path"].(string)+":"+strconv.Itoa(int(m["line"].(float64)))+":"+m["kind"].(string))
		}
		return out
	}

	// Python: the function in the code comes first, the test file's copy last; imports, calls, the manifest and the
	// Markdown heading are mentions, not definitions. The node was asked once, with the exact letter case.
	st := find(Map{"name": "parse_args"})
	if got := strings.Join(defsOf(st), " "); got != "app/util.py:10:function tests/test_util.py:4:function" {
		t.Fatalf("parse_args: %v (%v)", got, st)
	}
	if st["count"] != float64(2) || st["mentions"].(float64) < 2 || st["truncated"] != false || st["searched_for"] != "parse_args" || st["hint"] != nil {
		t.Fatalf("parse_args fields: %v", st)
	}
	if d := st["definitions"].([]any)[0].(map[string]any); d["text"] != "def parse_args():" {
		t.Fatalf("definition text: %v", d)
	}
	if len(n.calls) != 1 || n.calls[0]["query"] != "parse_args" || n.calls[0]["case_sensitive"] != true ||
		n.calls[0]["max_results"] != float64(codeNavMaxHits) || n.calls[0]["path"] != nil {
		t.Fatalf("search call: %v", n.calls)
	}
	// A module-level variable, and a qualified name: only the last part is searched.
	if got := strings.Join(defsOf(find(Map{"name": "MAX_LEN"})), " "); got != "app/util.py:3:variable" {
		t.Fatalf("MAX_LEN: %v", got)
	}
	st = find(Map{"name": "util.slugify"})
	if got := strings.Join(defsOf(st), " "); got != "app/util.py:6:function" || st["name"] != "util.slugify" || st["searched_for"] != "slugify" {
		t.Fatalf("util.slugify: %v (%v)", got, st)
	}
	// Go: a type, a method (qualified with ::), a package variable.
	for name, want := range map[string]string{"Calculator": "calc/calc.go:3:", "Calculator::Add": "calc/calc.go:5:", "DefaultScale": "calc/calc.go:10:variable"} {
		got := defsOf(find(Map{"name": name}))
		if len(got) != 1 || !strings.HasPrefix(got[0], want) {
			t.Fatalf("%s: %v, want %s", name, got, want)
		}
	}
	// JavaScript: an exported const and a class method; the spec file and the __tests__ folder are listed last; an
	// `if (` line is never a method.
	if got := strings.Join(defsOf(find(Map{"name": "formatPrice"})), " "); !strings.HasPrefix(got, "web/format.js:1:") ||
		!strings.Contains(got, "deep/__tests__/x.js:1:") || !strings.Contains(got, "spec/cart.spec.js:1:") {
		t.Fatalf("formatPrice: %v", got)
	}
	if got := defsOf(find(Map{"name": "addItem"})); len(got) != 1 || got[0] != "web/format.js:4:method" {
		t.Fatalf("addItem: %v", got)
	}
	if got := defsOf(find(Map{"name": "if"})); len(got) != 0 {
		t.Fatalf("if is not a definition: %v", got)
	}
	// Ruby with a question mark, a shell function, and the same name twice in one file (both lines are definitions).
	if got := defsOf(find(Map{"name": "Greeter.hello?"})); len(got) != 1 || !strings.HasPrefix(got[0], "lib/greeter.rb:2:") {
		t.Fatalf("hello?: %v", got)
	}
	if got := defsOf(find(Map{"name": "build_all"})); len(got) != 1 || got[0] != "scripts/build.sh:2:function" {
		t.Fatalf("build_all: %v", got)
	}
	if got := defsOf(find(Map{"name": "twice"})); len(got) != 2 {
		t.Fatalf("twice: %v", got)
	}
	// max_results cuts the list and says so; path keeps the search to one folder.
	st = find(Map{"name": "parse_args", "max_results": 1})
	if st["count"] != float64(2) || len(st["definitions"].([]any)) != 1 || st["truncated"] != true {
		t.Fatalf("max_results: %v", st)
	}
	n.calls = nil
	if got := defsOf(find(Map{"name": "parse_args", "path": "tests"})); len(got) != 1 || !strings.HasPrefix(got[0], "tests/") || n.calls[0]["path"] != "tests" {
		t.Fatalf("path: %v (%v)", got, n.calls)
	}

	// A name written in another letter case: the second search finds it and says the case differs.
	n.calls = nil
	st = find(Map{"name": "Parse_Args"})
	if got := strings.Join(defsOf(st), " "); got != "app/util.py:10:function tests/test_util.py:4:function" ||
		st["case_differs"] != true || st["hint"] == nil || len(n.calls) != 2 || n.calls[1]["case_sensitive"] != false {
		t.Fatalf("case fallback: %v (%v)", st, n.calls)
	}
	// Only used, never defined (a library): the hint says so and names where it is used.
	st = find(Map{"name": "loads"})
	if st["count"] != float64(0) || !strings.Contains(st["hint"].(string), "library") || len(st["used_in"].([]any)) != 1 {
		t.Fatalf("library name: %v", st)
	}
	if u := st["used_in"].([]any)[0].(map[string]any); u["path"] != "app/uses_json.py" || u["line"] != float64(5) {
		t.Fatalf("used_in: %v", u)
	}
	st = find(Map{"name": "nowhere_at_all"})
	if st["count"] != float64(0) || st["mentions"] != float64(0) || !strings.Contains(st["hint"].(string), "spelling") || st["used_in"] != nil {
		t.Fatalf("missing name: %v", st)
	}

	// SECURITY: a name that is not one identifier (spaces, brackets, pattern syntax, too long) is refused before any
	// node call, and so is an unknown argument or a max_results out of range (CWE-20).
	n.calls = nil
	for _, bad := range []Map{{}, {"name": ""}, {"name": 7}, {"name": "a b"}, {"name": "x("}, {"name": ".*"}, {"name": "a/b"},
		{"name": strings.Repeat("a", 65)}, {"name": "a.b.c.d.e"}, {"name": "ok", "query": "x"}, {"name": "ok", "path": 5},
		{"name": "ok", "max_results": 0}, {"name": "ok", "max_results": 51}, {"name": "ok", "max_results": 2.5}, {"name": "ok", "max_results": "3"}} {
		r := call(owner, bad)
		if r.status == 200 && (r.json["is_error"] != true || patchErrCode(r) != "invalid_argument") || r.status != 200 && r.status != 400 {
			t.Fatalf("bad %v: %d %s", bad, r.status, r.text)
		}
	}
	if len(n.calls) != 0 {
		t.Fatalf("refused names reached the node: %v", n.calls)
	}
	// SECURITY: a folder outside the workspace is refused before any node call (CWE-22).
	if r := call(owner, Map{"name": "ok", "path": "../etc"}); r.status != 400 || len(n.calls) != 0 {
		t.Fatalf("traversal: %d %s", r.status, r.text)
	}

	// SECURITY: hostile node data. Hits with a path outside the workspace, a bad line, a huge preview or the wrong
	// types are dropped; control characters in a preview are removed from the text returned (CWE-20, CWE-117).
	n.extra = []any{
		Map{"path": "../../etc/passwd", "line": float64(1), "preview": "def parse_args():"},
		Map{"path": "/abs.py", "line": float64(1), "preview": "def parse_args():"},
		Map{"path": "x.py", "line": float64(-3), "preview": "def parse_args():"},
		Map{"path": "y.py", "line": "7", "preview": "def parse_args():"},
		Map{"path": "z.py", "line": float64(1), "preview": strings.Repeat("x", 5000) + "def parse_args():"},
		"not a map",
		Map{"path": "evil.py", "line": float64(9), "preview": "def parse_args():\x1b[2J\r\n"},
	}
	st = find(Map{"name": "parse_args"})
	got := strings.Join(defsOf(st), " ")
	if got != "app/util.py:10:function evil.py:9:function tests/test_util.py:4:function" {
		t.Fatalf("hostile hits: %v", got)
	}
	for _, d := range st["definitions"].([]any) {
		if txt := d.(map[string]any)["text"].(string); strings.ContainsAny(txt, "\x1b\r\n") {
			t.Fatalf("control characters kept: %q", txt)
		}
	}
	n.extra = nil

	// A search the node refuses is a tool error with the gateway's own message.
	n.fail = true
	r := mustStatus(t, call(owner, Map{"name": "parse_args", "path": "app"}), 200, "failed search")
	if r.json["is_error"] != true || patchErrCode(r) != "search_failed" || strings.Contains(r.text, "no such folder") {
		t.Fatalf("failed search: %s", r.text)
	}
	n.fail = false

	// SECURITY: a read tool of the gateway kind, offered to viewers, that only ever ran search_text (NIST AC-6).
	for _, c := range n.calls {
		if _, ok := c["query"]; !ok {
			t.Fatalf("a call that is not a search: %v", c)
		}
	}
	if tool := workspaceTools["find_definition"]; toolNeedsApproval(tool) || toolAccessClass(tool) != "read" || tool.Kind != toolKindGateway ||
		tool.Toolkit != "code-nav" || tool.Write || tool.Exec || tool.Net {
		t.Fatalf("find_definition must be a read tool of the gateway kind: %+v", tool)
	}
	if needs := gatewayToolNeeds["find_definition"]; len(needs) != 1 || needs[0] != "search_text" {
		t.Fatalf("needs: %v", needs)
	}
}

// TestFindDefinitionOfferedWithSearch checks the gate: find_definition is available exactly when the node offers
// search_text, and listed with the code-nav toolkit.
func TestFindDefinitionOfferedWithSearch(t *testing.T) {
	ae := toolsEnv(t, nil)
	newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/tools", owner, nil), 200, "list")
	found := false
	for _, x := range r.json["data"].([]any) {
		e := x.(map[string]any)
		if e["name"] == "find_definition" {
			found = true
			if e["available"] != true || e["toolkit"] != "code-nav" || e["kind"] != toolKindGateway || e["access"] != "read" || e["allowed"] != true {
				t.Fatalf("entry: %v", e)
			}
		}
	}
	if !found {
		t.Fatalf("find_definition not listed: %s", r.text)
	}
}

// TestCodeNavTestFile checks which paths count as test files (listed after the code they test).
func TestCodeNavTestFile(t *testing.T) {
	for p, want := range map[string]bool{
		"test_util.py": true, "pkg/util_test.go": true, "src/a.test.ts": true, "src/a.spec.js": true, "tests/x.py": true,
		"a/__tests__/b.js": true, "src/test/Main.java": true, "util.py": false, "contest/a.py": false, "latest.py": false,
		"src/testing.go": false, "attest_x.py": false,
	} {
		if got := codeNavTestFile(p); got != want {
			t.Fatalf("%s: %v, want %v", p, got, want)
		}
	}
}
