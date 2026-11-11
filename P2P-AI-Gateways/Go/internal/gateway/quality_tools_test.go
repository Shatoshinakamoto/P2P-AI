package gateway

// quality_tools_test.go -- the diagnostics tool (quality_tools.go).
// SECURITY tests: the checker is an allow-list, paths stay inside cwd, the fixed script neither runs nor imports
// project code and does not follow links, and its output is parsed with bounds.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildDiagnostics(t *testing.T) {
	st, e := buildDiagnostics(Map{"checker": "python", "cwd": "app", "path": "app/src"})
	if e != nil || st.cwd != "app" || len(st.argv) != 6 || st.argv[0] != "python3" || st.argv[1] != "-I" || st.argv[2] != "-c" ||
		st.argv[3] != diagScript || st.argv[4] != "python" || st.argv[5] != "src" {
		t.Fatalf("diagnostics step: %v %q", e, st.argv[:3])
	}
	if def, _ := buildDiagnostics(Map{"checker": "json"}); def.argv[5] != "." {
		t.Fatalf("default path: %q", def.argv[5])
	}
	for name, args := range map[string]Map{
		"unknown checker":  {"checker": "rust"},
		"checker injected": {"checker": "python; rm -rf /"},
		"no checker":       {},
		"path outside cwd": {"checker": "python", "cwd": "app", "path": "other"},
		"traversal":        {"checker": "python", "path": "../x"},
		"absolute":         {"checker": "python", "path": "/etc"},
		"path not text":    {"checker": "python", "path": 5.0},
	} {
		if _, e := buildDiagnostics(args); e == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	tool := workspaceTools["diagnostics"]
	if tool.Toolkit != "quality" || !tool.ExecFixed || tool.Write || toolNeedsApproval(tool) || toolAccessClass(tool) != "read" {
		t.Errorf("diagnostics tool: %+v", tool)
	}
}

func TestParseDiagnostics(t *testing.T) {
	out := "src/a.py:3:7: error: expected ':'\n" +
		"some noise\n" +
		"src/b.py:1:0: warning: invalid escape sequence '\\d'\n" +
		"evil.py:1:1: error: " + strings.Repeat("x", 1000) + "\n" +
		"SUMMARY checker=python files=3 findings=3 truncated=false missing=-\n"
	d := parseDiagnostics(out)
	if d == nil || d["files_checked"] != 3 || d["errors"] != 2 || d["warnings"] != 1 || d["truncated"] != false || d["checker_missing"] != nil {
		t.Fatalf("parsed: %v", d)
	}
	fs := d["findings"].([]Map)
	if len(fs) != 3 || fs[0]["file"] != "src/a.py" || fs[0]["line"] != 3 || fs[0]["column"] != 7 || fs[0]["message"] != "expected ':'" {
		t.Fatalf("findings: %v", fs)
	}
	if len(fs[2]["message"].(string)) != diagMaxMessage {
		t.Fatalf("message not cut: %d", len(fs[2]["message"].(string)))
	}
	// No summary line: the script did not finish, so there is no result (never "clean").
	if parseDiagnostics("src/a.py:3:7: error: x\n") != nil {
		t.Fatal("a half output was parsed as a result")
	}
	if d := parseDiagnostics("SUMMARY checker=go files=0 findings=0 truncated=false missing=go\n"); d == nil || d["checker_missing"] != "go" {
		t.Fatalf("missing checker: %v", d)
	}
	// Bounded: more lines than the cap are dropped.
	many := strings.Repeat("a.py:1:1: error: x\n", diagMaxFindings+50) + "SUMMARY checker=python files=1 findings=200 truncated=true missing=-\n"
	if d := parseDiagnostics(many); len(d["findings"].([]Map)) != diagMaxFindings || d["truncated"] != true {
		t.Fatalf("cap: %d", len(d["findings"].([]Map)))
	}
}

// The fixed script, run with the real python3 (and node, sh, gcc, go when installed) on a small project.
func TestDiagnosticsScriptWithRealTools(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not installed")
	}
	root := t.TempDir()
	write := func(rel, text string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(root, "RAN")
	write("src/good.py", "def add(a, b):\n    return a + b\n")
	write("src/bad.py", "def add(a, b)\n    return a + b\n")
	// SECURITY: a file that would leave a marker if it were imported or run.
	write("src/side.py", "open("+pyQuote(marker)+", 'w').write('x')\n")
	write("node_modules/dep/broken.py", "def x(:\n")
	write("cfg/ok.json", `{"a": 1}`)
	write("cfg/bad.json", "{\"a\": 1,\n}\n")
	write("web/ok.js", "const a = 1;\n")
	write("web/bad.js", "function (\n")
	write("run.sh", "#!/bin/sh\nif true; then\n  echo x\n")
	write("c/bad.c", "int main(void) { int x = ; return 0; }\n")
	write("gomod/go.mod", "module example.invalid/m\n\ngo 1.21\n")
	write("gomod/main.go", "package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Printf(\"%d\\n\", \"text\") }\n")
	// A link out of the project must not be followed.
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.py"), []byte("def x(:\n"), 0o600)
	_ = os.Symlink(outside, filepath.Join(root, "link"))

	run := func(args Map) Map {
		t.Helper()
		st, e := buildDiagnostics(args)
		if e != nil {
			t.Fatalf("build %v: %v", args, e.msg)
		}
		cmd := exec.Command(py, st.argv[1:]...)
		cmd.Dir = filepath.Join(root, filepath.FromSlash(st.cwd))
		cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("script %v: %v", args, err)
		}
		d := parseDiagnostics(string(out))
		if d == nil {
			t.Fatalf("no summary for %v: %s", args, out)
		}
		return d
	}
	has := func(d Map, file string, line int) bool {
		for _, f := range d["findings"].([]Map) {
			if f["file"] == file && (line == 0 || f["line"] == line) {
				return true
			}
		}
		return false
	}

	d := run(Map{"checker": "python"})
	if d["files_checked"] != 3 || d["errors"] != 1 || !has(d, "src/bad.py", 1) {
		t.Fatalf("python: %v", d)
	}
	if has(d, "node_modules/dep/broken.py", 0) || has(d, "link/secret.py", 0) {
		t.Fatalf("a skipped folder or a link was checked: %v", d)
	}
	if one := run(Map{"checker": "python", "path": "src/good.py"}); one["files_checked"] != 1 || one["errors"] != 0 {
		t.Fatalf("one file: %v", one)
	}
	if sub := run(Map{"checker": "python", "cwd": "src"}); sub["files_checked"] != 3 || !has(sub, "bad.py", 1) {
		t.Fatalf("cwd: %v", sub)
	}
	if d := run(Map{"checker": "json"}); d["files_checked"] != 2 || d["errors"] != 1 || !has(d, "cfg/bad.json", 0) {
		t.Fatalf("json: %v", d)
	}
	if d := run(Map{"checker": "shell"}); d["errors"] != 1 || !has(d, "run.sh", 0) {
		t.Fatalf("shell: %v", d)
	}
	if _, err := exec.LookPath("node"); err == nil {
		if d := run(Map{"checker": "javascript"}); d["files_checked"] != 2 || d["errors"] != 1 || !has(d, "web/bad.js", 1) {
			t.Fatalf("javascript: %v", d)
		}
	}
	if _, err := exec.LookPath("gcc"); err == nil {
		if d := run(Map{"checker": "c"}); d["errors"].(int) < 1 || !has(d, "c/bad.c", 1) {
			t.Fatalf("c: %v", d)
		}
	}
	if _, err := exec.LookPath("go"); err == nil {
		if d := run(Map{"checker": "go", "cwd": "gomod"}); !has(d, "main.go", 5) {
			t.Fatalf("go: %v", d)
		}
	}
	// SECURITY: no project file was imported or run.
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the checker ran project code")
	}
}

// pyQuote writes a path as a Python string literal.
func pyQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(s) + "'"
}
