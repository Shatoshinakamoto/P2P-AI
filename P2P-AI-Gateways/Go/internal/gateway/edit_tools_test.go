package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// TestReplaceInFile drives replace_in_file against a fake node that holds one file.
func TestReplaceInFile(t *testing.T) {
	ae := toolsEnv(t, nil)
	_, tn := newToolNode(t, ae, toolCaps(false))
	owner, viewer, pid := copiedProject(t, ae)
	file := "def add(a, b):\n    return a - b\n"
	var wrote Map
	tn.reply = func(body Map) Map {
		args := body["arguments"].(Map)
		res := Map{"ok": true, "workspace_id": body["workspace_id"], "tool": body["tool"], "is_error": false, "untrusted": true}
		switch body["tool"] {
		case "read_file":
			res["structured"] = Map{"path": args["path"], "text": file, "eof": true}
		case "write_file":
			sum := sha256.Sum256([]byte(file))
			if args["expected_sha256"] != hex.EncodeToString(sum[:]) {
				res["is_error"] = true
				res["structured"] = Map{"error": "the file changed"}
				return res
			}
			wrote = args
			file = args["text"].(string)
			res["structured"] = Map{"path": args["path"], "bytes": float64(len(file)), "sha256": "x"}
		}
		return res
	}
	call := func(key string, args Map) resp {
		return ae.call("POST", toolPath(pid, "replace_in_file"), key, Map{"arguments": args})
	}
	// SECURITY: a write tool: a viewer may not edit.
	if r := call(viewer, Map{"path": "calc.py", "old_text": "a - b", "new_text": "a + b"}); r.status != 403 {
		t.Fatalf("viewer edit: %d %s", r.status, r.text)
	}
	r := mustStatus(t, call(owner, Map{"path": "calc.py", "old_text": "a - b", "new_text": "a + b"}), 200, "edit")
	if r.json["is_error"] != false || file != "def add(a, b):\n    return a + b\n" || wrote["path"] != "calc.py" {
		t.Fatalf("edit: %s (file %q)", r.text, file)
	}
	// Not found and ambiguous edits are tool errors with a hint, and write nothing.
	before := file
	r = mustStatus(t, call(owner, Map{"path": "calc.py", "old_text": "a * b", "new_text": "x"}), 200, "missing")
	if r.json["is_error"] != true || r.json["structured"].(map[string]any)["error"].(map[string]any)["code"] != "old_text_not_found" || file != before {
		t.Fatalf("missing: %s", r.text)
	}
	r = mustStatus(t, call(owner, Map{"path": "calc.py", "old_text": "a", "new_text": "x"}), 200, "ambiguous")
	if r.json["structured"].(map[string]any)["error"].(map[string]any)["code"] != "old_text_ambiguous" || file != before {
		t.Fatalf("ambiguous: %s", r.text)
	}
	if r := call(owner, Map{"path": "calc.py", "old_text": "", "new_text": "x"}); r.status == 200 && r.json["is_error"] != true {
		t.Fatalf("empty old_text must be refused: %s", r.text)
	}
}

// TestEditSyntaxGuard: a Go or JSON edit that breaks a file that parsed before is refused; other files and already
// broken files are not judged.
func TestEditSyntaxGuard(t *testing.T) {
	good := "package calc\n\nfunc Add(a, b int) int { return a + b }\n"
	if syntaxBroken("calc.go", good, strings.Replace(good, "a + b", "a + b", 1)) != "" {
		t.Fatal("a valid Go edit must pass")
	}
	if syntaxBroken("calc.go", good, strings.Replace(good, "return a + b }", "return a + ", 1)) == "" {
		t.Fatal("a Go edit that breaks the syntax must be refused")
	}
	if syntaxBroken("calc.go", "package (", "package ((") != "" {
		t.Fatal("an already broken file must not block edits")
	}
	if syntaxBroken("a.json", `{"a":1}`, `{"a":`) == "" || syntaxBroken("a.json", `{"a":1}`, `{"a":2}`) != "" {
		t.Fatal("JSON guard")
	}
	if syntaxBroken("calc.py", "def f(:", "def f((:") != "" {
		t.Fatal("unchecked types pass")
	}
}

// TestEditContext: the answer shows numbered lines around the change.
func TestEditContext(t *testing.T) {
	updated := "l1\nl2\nl3\nl4 NEW\nl5\nl6\nl7\nl8\nl9\n"
	got := editContext(updated, strings.Index(updated, "NEW"), "NEW")
	if !strings.Contains(got, "4| l4 NEW") || !strings.Contains(got, "1| l1") || strings.Contains(got, "9| l9") {
		t.Fatalf("context = %q", got)
	}
	if editContext("x", -1, "") != "" {
		t.Fatal("no position, no context")
	}
}
