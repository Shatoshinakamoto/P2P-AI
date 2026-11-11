package gateway

// agent_write_guard_test.go: the write guard (agent_write_guard.go): when a text is fixed, when it is refused, what
// the owner is asked to approve, and what the model reads after the write.
// Security tests: the approval shows the text that is written; a refused text reaches neither the owner nor the
// node; valid files and prose are never changed.

import (
	"strings"
	"testing"
)

func TestWriteTextFix(t *testing.T) {
	cases := []struct {
		name, path, text, want string
		breaks                 int
	}{
		// Python: any text the quick check proves broken by a backslash outside a string.
		{"py whole file", "app.py", `import os\ndef f():\n    return 1\n`, "import os\ndef f():\n    return 1\n", 3},
		{"py eval case, mixed", "app.py", "from util import clamp\ndef volume(side_length):\\n    return side_length ** 3\n",
			"from util import clamp\ndef volume(side_length):\n    return side_length ** 3\n", 1},
		{"py escape inside a string stays", "app.py", `print("a\nb")\nx = 1\n`, "print(\"a\\nb\")\nx = 1\n", 2},
		{"py everything escaped twice", "app.py", `print(\"hi\\n\")\nx = 1`, "print(\"hi\\n\")\nx = 1", 1},
		{"py comment first", "app.py", `# note\nimport os\nx = 1\n`, "# note\nimport os\nx = 1\n", 3},
		{"py first line for the system", "tool.py", `#!/usr/bin/env python3\nimport sys\nprint(sys.argv)\n`, "#!/usr/bin/env python3\nimport sys\nprint(sys.argv)\n", 3},
		{"py one comment line only", "app.py", `# use \n and \n here`, "", 0},
		{"py literal tab becomes spaces", "app.py", `def f():\n\treturn 1\n`, "def f():\n    return 1\n", 2},
		{"py valid one-liner", "app.py", `print("a\nb")`, "", 0},
		{"py valid file with \\n in a comment", "app.py", "# split on \\n\nx = 'a\\nb'\n", "", 0},
		{"py still broken after the fix", "app.py", `def f():\nreturn 1\n`, "", 0},
		{"py real tabs: not judged", "app.py", "def f():\\n\treturn 1\n", "", 0},
		// Go and JSON: verified by their parsers.
		{"go whole file", "main.go", `package main\n\nfunc main() {\n\tprintln("hi\n")\n}\n`, "package main\n\nfunc main() {\n\tprintln(\"hi\\n\")\n}\n", 5},
		{"go valid", "main.go", "package main\n\nfunc main() { println(\"a\\nb\") }\n", "", 0},
		{"go broken another way", "main.go", `package main\nfunc main( {\n}\n`, "", 0},
		{"json whole file", "data.json", `{\n  "a": 1,\n  "b": "x\ny"\n}`, "{\n  \"a\": 1,\n  \"b\": \"x\\ny\"\n}", 3},
		{"json valid one line", "data.json", `{"a": "x\ny"}`, "", 0},
		// C family and shell: only a whole file on one line, with a clear pattern.
		{"c whole file", "main.c", `#include <stdio.h>\nint main(void) {\n    printf("hi\n");\n    return 0;\n}\n`,
			"#include <stdio.h>\nint main(void) {\n    printf(\"hi\\n\");\n    return 0;\n}\n", 5},
		{"c one sequence is not a pattern", "main.c", `int a;\nint b;`, "", 0},
		{"c with real line breaks", "main.c", "int a;\\nint b;\\n\nint c;\n", "", 0},
		{"java whole file", "A.java", `class A {\n  int x = 1;\n}\n`, "class A {\n  int x = 1;\n}\n", 3},
		{"sh with a first line", "run.sh", `#!/bin/sh\nset -e\necho "a\nb"\n`, "#!/bin/sh\nset -e\necho \"a\\nb\"\n", 3},
		{"sh without a first line", "run.sh", `set -e\necho hi\n`, "", 0},
		// Never touched.
		{"javascript: a regex may hold a backslash", "app.js", `const a = s.split(/\n/); const b = t.split(/\n/);`, "", 0},
		{"javascript escaped", "app.js", `const a = 1;\nconst b = 2;\n`, "", 0},
		{"prose", "notes.md", `Use \n for newlines; \n\n makes a paragraph.`, "", 0},
		{"text", "notes.txt", `a\nb\nc`, "", 0},
		{"yaml", "c.yml", `pattern: \d+\n\nname: x`, "", 0},
		{"test data stays as written", "pkg/testdata/bad.py", `import os\ndef f():\n    return 1\n`, "", 0},
		{"no backslash-n at all", "app.py", "def f():\n    return 1\n", "", 0},
	}
	for _, c := range cases {
		got, breaks := writeTextFix(c.path, c.text)
		if got != c.want || breaks != c.breaks {
			t.Errorf("%s: got %q (%d line breaks), want %q (%d)", c.name, got, breaks, c.want, c.breaks)
		}
	}
}

func TestWriteSyntaxProblem(t *testing.T) {
	cases := []struct{ name, path, text, want string }{
		{"py body not indented", "text.py", "def slugify(text):\nreturn text\n", "line 2: " + pyMsgBlock},
		{"py backslash", "app.py", `def f():\nreturn 1\n`, "ONE backslash"},
		{"py valid", "app.py", "def f():\n    return 1\n", ""},
		{"go broken", "main.go", "package main\n\nfunc main( {\n}\n", "expected"},
		{"go escaped and still broken", "main.go", `package main\nfunc main( {\n}\n`, "ONE backslash"},
		{"go valid", "main.go", "package main\n", ""},
		{"json is reported after the write, not refused", "tsconfig.json", "{\n  // comment\n  \"a\": 1,\n}\n", ""},
		{"other types", "app.js", "function( {", ""},
		{"test data", "testdata/bad.go", "not go", ""},
		{"fixtures", "tests/fixtures/bad.py", "def f():\nreturn 1\n", ""},
	}
	for _, c := range cases {
		got := writeSyntaxProblem(c.path, c.text)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: got %q, want it to contain %q", c.name, got, c.want)
		}
		// SECURITY: a refusal is a line number and fixed words; it never repeats the text (OWASP LLM01).
		if strings.Contains(got, "slugify") || strings.Contains(got, "return 1") {
			t.Errorf("%s: the message echoes the file: %q", c.name, got)
		}
	}
}

// TestSyntaxBrokenPython: replace_in_file and apply_patch refuse an edit that breaks a Python file which passed the
// quick check before, and leave a file alone that already failed it.
func TestSyntaxBrokenPython(t *testing.T) {
	good := "def f():\n    return 1\n"
	if msg := syntaxBroken("a.py", good, "def f():\nreturn 1\n"); !strings.Contains(msg, "line 2") || !strings.Contains(msg, pyMsgBlock) {
		t.Errorf("unindented body: %q", msg)
	}
	if msg := syntaxBroken("a.py", good, "def f():\\n    return 2\n"); !strings.Contains(msg, pyMsgBackslash) || !strings.Contains(msg, "ONE backslash") {
		t.Errorf("backslash-n: %q", msg)
	}
	if msg := syntaxBroken("a.py", good, "def f():\n    return 2\n"); msg != "" {
		t.Errorf("valid edit: %q", msg)
	}
	if msg := syntaxBroken("a.py", "def f():\nreturn 1\n", "def g():\nreturn 2\n"); msg != "" {
		t.Errorf("a file that was already broken is not judged: %q", msg)
	}
	if msg := syntaxBroken("a.txt", good, "def f():\nreturn 1\n"); msg != "" {
		t.Errorf("another file type: %q", msg)
	}
}

// TestAgentRunWriteGuard: in a run, a text that cannot parse is answered without an approval and without a write;
// a text with backslash-n line breaks is fixed before the owner is asked, and the owner approves the fixed text.
func TestAgentRunWriteGuard(t *testing.T) {
	ae := agentEnv(t, nil)
	f, tn := newToolNode(t, ae, toolCaps(false))
	owner, _, pid := copiedProject(t, ae)
	n := &patchNode{files: map[string]string{}}
	tn.reply = n.reply
	escaped := `def volume(side):\n    return side ** 3\n`
	fixed := "def volume(side):\n    return side ** 3\n"
	newScript(f, callTools(toolCallOf("write_file", Map{"path": "text.py", "text": "def slugify(text):\nreturn text\n"})), func(b Map) []Map {
		c := toolMessage(t, b)
		e, _ := c["error"].(map[string]any)
		msg, _ := e["message"].(string)
		if c["is_error"] != true || toolErrCode(c) != "text_breaks_syntax" || !strings.Contains(msg, "line 2") || !strings.Contains(msg, "NOT written") {
			t.Errorf("a file that cannot parse: %v", c)
		}
		if len(n.writes) != 0 {
			t.Errorf("a refused text was written: %v", n.writes)
		}
		return callTools(toolCallOf("write_file", Map{"path": "app.py", "text": escaped}))(b)
	}, func(b Map) []Map {
		c := toolMessage(t, b)
		st, _ := c["result"].(map[string]any)
		note, _ := st["text_fixed"].(string)
		if c["is_error"] != false || !strings.Contains(note, "2 line breaks") || !strings.Contains(note, "ONE backslash") {
			t.Errorf("result of the fixed write: %v", c)
		}
		return callTools(toolCallOf("write_file", Map{"path": "data.json", "text": "{\"a\": 1,}"}))(b)
	}, func(b Map) []Map {
		c := toolMessage(t, b)
		st, _ := c["result"].(map[string]any)
		if note, _ := st["syntax_error"].(string); c["is_error"] != false || !strings.Contains(note, "not valid JSON") {
			t.Errorf("result of the JSON write: %v", c)
		}
		return answer("done")
	})
	id := startRun(t, ae, owner, runBody(pid, "write_file"))
	// SECURITY: the first approval the owner sees is the second call, and it shows the text that will be written.
	a := pendingOf(t, ae, owner, id)
	if args, _ := a["arguments"].(map[string]any); a["tool"] != "write_file" || args["path"] != "app.py" || args["text"] != fixed {
		t.Fatalf("approval: %v", a)
	}
	if len(n.writes) != 0 {
		t.Fatalf("written before the decision: %v", n.writes)
	}
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	waitUntil(t, "the second approval", func() bool {
		r := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/approvals", owner, nil), 200, "approvals")
		d, _ := r.json["data"].([]any)
		if len(d) != 1 {
			return false
		}
		a = d[0].(map[string]any)
		args, _ := a["arguments"].(map[string]any)
		return args["path"] == "data.json"
	})
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	run := waitRun(t, ae, owner, id)
	if run["state"] != agentCompleted || n.files["app.py"] != fixed || n.files["data.json"] != "{\"a\": 1,}" {
		t.Fatalf("run: %v (files %q)", run, n.files)
	}
	if _, written := n.files["text.py"]; written {
		t.Fatal("the refused file exists")
	}
	// The events say what happened: a refusal with its code, and a clean-up of the text field.
	var cleaned, failed bool
	for _, e := range openEvents(t, ae, owner, id, "").all(t) {
		pl, _ := e.data["payload"].(map[string]any)
		switch e.typ {
		case "tool.cleaned":
			cleaned = cleaned || (pl["fix"] == "literal_newlines" && pl["line_breaks"] == float64(2))
		case "tool.failed":
			failed = failed || pl["code"] == "text_breaks_syntax"
		}
	}
	if !cleaned || !failed {
		t.Fatalf("events: cleaned %v, failed %v", cleaned, failed)
	}
}

// TestAgentRunWriteGuardLintAndSwitch: after the write the checker's findings are in the same answer; with the
// switch off the call reaches the approval and the node as the model wrote it.
func TestAgentRunWriteGuardLintAndSwitch(t *testing.T) {
	ae, f, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	n := &patchNode{files: map[string]string{}}
	sn.tn.reply = n.reply
	sn.set(func(body Map) Map {
		return honestToolAnswer(body, "calc.py:2:12: error: invalid syntax\nSUMMARY checker=python files=1 findings=1 truncated=false missing=-\n", sn.manifest)
	})
	broken := "def f():\nreturn 1\n"
	newScript(f, callTools(toolCallOf("write_file", Map{"path": "calc.py", "text": "def add(a, b):\n    return a +\n"})), func(b Map) []Map {
		c := toolMessage(t, b)
		st, _ := c["result"].(map[string]any)
		d, _ := st["diagnostics"].(map[string]any)
		if c["is_error"] != false || d == nil || d["errors"] != float64(1) || d["note"] == nil {
			t.Errorf("diagnostics with the write: %v", c)
		}
		// SECURITY: the gate ran the fixed read-only checker on the written file, nothing the model chose.
		if argv := toolArgv(sn.last()); sn.count() != 1 || argv[len(argv)-2] != "python" || argv[len(argv)-1] != "calc.py" {
			t.Errorf("checker job: %v (%d jobs)", argv, sn.count())
		}
		ae.gw.Cfg.AgentWriteGuard = false // from here on: the switch is off
		return callTools(toolCallOf("write_file", Map{"path": "off.py", "text": broken}))(b)
	}, func(b Map) []Map {
		c := toolMessage(t, b)
		if st, _ := c["result"].(map[string]any); c["is_error"] != false || st["diagnostics"] != nil || sn.count() != 1 {
			t.Errorf("with the guard off: %v (%d jobs)", c, sn.count())
		}
		return answer("done")
	})
	id := startRun(t, ae, owner, runBody(pid, "write_file"))
	a := pendingOf(t, ae, owner, id)
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	waitUntil(t, "the second approval", func() bool {
		r := mustStatus(t, ae.call("GET", "/v1/agents/runs/"+id+"/approvals", owner, nil), 200, "approvals")
		d, _ := r.json["data"].([]any)
		if len(d) != 1 {
			return false
		}
		a = d[0].(map[string]any)
		args, _ := a["arguments"].(map[string]any)
		return args["path"] == "off.py" && args["text"] == broken
	})
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted || n.files["off.py"] != broken {
		t.Fatalf("run: %v (files %q)", run, n.files)
	}
}
