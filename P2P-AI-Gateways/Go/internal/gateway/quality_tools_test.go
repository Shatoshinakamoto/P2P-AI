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
		st.argv[3] != diagProgram("python") || st.argv[4] != "python" || st.argv[5] != "src" {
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

// realPython3 returns the path of a python3 that runs programs, or skips the test. On Windows the name can be
// the Microsoft Store stub, which prints a notice instead of running anything; a stub is not an interpreter.
func realPython3(t *testing.T) string {
	t.Helper()
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	out, err := exec.Command(py, "-c", "print(6*7)").Output()
	if err != nil || strings.TrimSpace(string(out)) != "42" {
		t.Skip("python3 on this machine does not run programs (a store stub)")
	}
	return py
}

// A sandbox runner refuses an argument longer than 4096 bytes (sandbox.Limits.MaxArgBytes in the node module,
// runMaxArgBytes here). Until 2026-11-11 the one program for all checkers was 6019 bytes, so every real runner
// answered invalid_argument and only tests with a local python3 passed. Every checker's program must fit.
func TestDiagnosticsProgramsFitTheRunner(t *testing.T) {
	if len(diagParts) != len(diagCheckers) {
		t.Fatalf("%d programs for %d checkers", len(diagParts), len(diagCheckers))
	}
	for _, name := range diagCheckers {
		prog := diagProgram(name)
		if prog == "" {
			t.Fatalf("%s: no program", name)
		}
		if len(prog) > runMaxArgBytes {
			t.Errorf("%s: the program is %d bytes, a runner accepts %d", name, len(prog), runMaxArgBytes)
		}
		if !strings.Contains(prog, "SUMMARY checker=") || strings.ContainsRune(prog, 0) {
			t.Errorf("%s: the program has no summary line or holds a NUL byte", name)
		}
		// The step as it is sent: within the runner's limits for the count and the size of arguments, with a
		// long path (a path is its own argument and at most runMaxPathBytes, far below the limit).
		st, e := buildDiagnostics(Map{"checker": name, "cwd": "a", "path": "a/" + strings.Repeat("p", 100) + "/" + strings.Repeat("q", 100)})
		if e != nil {
			t.Fatalf("%s: %v", name, e.msg)
		}
		if !sandboxStepFits(st) {
			t.Errorf("%s: the built step does not fit a runner", name)
		}
		t.Logf("%s: %d bytes", name, len(prog))
	}
	// SECURITY: a name that is not on the allow-list selects nothing.
	for _, bad := range []string{"", "rust", "python ", "go\n", "../python"} {
		if diagProgram(bad) != "" {
			t.Errorf("%q selected a program", bad)
		}
	}
	// Every program is valid Python, also for checkers whose compiler is not on this machine.
	py := realPython3(t)
	for _, name := range diagCheckers {
		if out, err := exec.Command(py, "-I", "-c", "import sys; compile(sys.argv[1], 'checker', 'exec')", diagProgram(name)).CombinedOutput(); err != nil {
			t.Errorf("%s: the program does not compile: %v %s", name, err, out)
		}
	}
}

// sandboxStepFits is the last check before a tool's step is sent to a node.
func TestSandboxStepFits(t *testing.T) {
	ok := sandboxStep{argv: []string{"python3", "-c", strings.Repeat("x", runMaxArgBytes)}}
	if !sandboxStepFits(ok) {
		t.Fatal("a step at the limit was refused")
	}
	for name, st := range map[string]sandboxStep{
		"no argv":        {},
		"empty program":  {argv: []string{""}},
		"long argument":  {argv: []string{"python3", "-c", strings.Repeat("x", runMaxArgBytes+1)}},
		"many arguments": {argv: make([]string, runMaxArgs+1)},
		"NUL byte":       {argv: []string{"python3", "a\x00b"}},
	} {
		if name == "many arguments" {
			st.argv[0] = "x"
		}
		if sandboxStepFits(st) {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The checker programs, run with the real python3 (and node, sh, gcc, go when installed) on a small project.
func TestDiagnosticsScriptWithRealTools(t *testing.T) {
	py := realPython3(t)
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
