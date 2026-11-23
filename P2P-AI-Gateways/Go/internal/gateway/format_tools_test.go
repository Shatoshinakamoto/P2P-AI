package gateway

// format_tools_test.go -- the format_check tool (format_tools.go).
// SECURITY tests: the checker is an allow-list, paths stay inside cwd, every program fits the runner and is valid
// Python, the programs never rewrite a file, do not follow links and skip binary files, and C/C++ is checked only
// against the project's own style file.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildFormatCheck(t *testing.T) {
	st, e := buildFormatCheck(Map{"checker": "go", "cwd": "app", "path": "app/cmd"})
	if e != nil || st.cwd != "app" || len(st.argv) != 6 || st.argv[0] != "python3" || st.argv[1] != "-I" ||
		st.argv[3] != formatProgram("go") || st.argv[4] != "go" || st.argv[5] != "cmd" {
		t.Fatalf("format_check step: %v %q", e, st.argv[:3])
	}
	if def, _ := buildFormatCheck(Map{"checker": "whitespace"}); def.argv[5] != "." {
		t.Fatalf("default path: %q", def.argv[5])
	}
	for name, args := range map[string]Map{
		"unknown checker":  {"checker": "python"},
		"checker injected": {"checker": "go; rm -rf /"},
		"no checker":       {},
		"path outside cwd": {"checker": "go", "cwd": "app", "path": "other"},
		"traversal":        {"checker": "go", "path": "../x"},
		"absolute":         {"checker": "go", "path": "/etc"},
	} {
		if _, e := buildFormatCheck(args); e == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	tool := workspaceTools["format_check"]
	if tool.Toolkit != "quality" || !tool.ExecFixed || tool.Write || toolNeedsApproval(tool) || toolAccessClass(tool) != "read" {
		t.Errorf("format_check tool: %+v", tool)
	}
}

// Every program fits the runner's 4096-byte argument limit and compiles; unknown names select nothing.
func TestFormatProgramsFitTheRunner(t *testing.T) {
	if len(formatParts) != len(formatCheckers) {
		t.Fatalf("%d programs for %d checkers", len(formatParts), len(formatCheckers))
	}
	py := realPython3(t)
	for _, name := range formatCheckers {
		prog := formatProgram(name)
		if prog == "" || len(prog) > runMaxArgBytes || !strings.Contains(prog, "SUMMARY checker=") {
			t.Fatalf("%s: program of %d bytes (limit %d)", name, len(prog), runMaxArgBytes)
		}
		// SECURITY: the programs only check: no formatter is asked to write (gofmt -w, rustfmt without --check,
		// clang-format -i), and nothing opens a file for writing.
		for _, bad := range []string{`"-w"`, `"-i"`, `"w"`, `"wb"`, "open(p, \"w", "os.remove", "os.replace"} {
			if strings.Contains(prog, bad) {
				t.Errorf("%s: the program holds %s", name, bad)
			}
		}
		st, e := buildFormatCheck(Map{"checker": name, "cwd": "a", "path": "a/" + strings.Repeat("p", 200)})
		if e != nil || !sandboxStepFits(st) {
			t.Errorf("%s: the built step does not fit a runner", name)
		}
		if out, err := exec.Command(py, "-I", "-c", "import sys; compile(sys.argv[1], 'checker', 'exec')", prog).CombinedOutput(); err != nil {
			t.Errorf("%s: the program does not compile: %v %s", name, err, out)
		}
		t.Logf("%s: %d bytes", name, len(prog))
	}
	for _, bad := range []string{"", "python", "go ", "../go", "Go"} {
		if formatProgram(bad) != "" {
			t.Errorf("%q selected a program", bad)
		}
	}
}

// The programs, run with the real python3 (and gofmt, rustfmt, clang-format when installed) on a small project.
func TestFormatCheckWithRealTools(t *testing.T) {
	py := realPython3(t)
	root := t.TempDir()
	write := func(rel, text string) string {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	goBad := "package main\nfunc main(){\nx:=1\n_=x}\n"
	write("g/ok.go", "package main\n\nfunc main() {}\n")
	goPath := write("g/bad.go", goBad)
	write("g/broken.go", "package main\nfunc main( {\n")
	// SECURITY: a file named like an option ("-w" would make gofmt rewrite files) is passed as "./-w.go" (CWE-88).
	dashPath := write("dash/-w.go", goBad)
	write("r/ok.rs", "fn main() {}\n")
	rsPath := write("r/bad.rs", "fn main(){let x=1;\nprintln!(\"{}\",x);}\n")
	write("r/broken.rs", "fn main( {\n")
	write("cc/.clang-format", "BasedOnStyle: LLVM\n")
	write("cc/ok.c", "int main(void) { return 0; }\n")
	write("cc/bad.c", "int  main( ){return 0;}\n")
	write("nostyle/bad.c", "int  main( ){return 0;}\n")
	write("w/clean.txt", "one\ntwo\n")
	write("w/trailing.py", "a = 1   \nb = 2\n")
	write("w/mixed.py", "if x:\n \tpass\n")
	write("w/crlf.txt", "a\r\nb\nc\r\n")
	write("w/nonl.txt", "no newline")
	write("w/notes.md", "line with a break  \n")
	write("w/blob.bin", "\x00\x01  \n")
	write("w/many.txt", strings.Repeat("x \n", 30))
	write("node_modules/dep/x.txt", "skip me   \n")
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("trailing   \n"), 0o600)
	_ = os.Symlink(outside, filepath.Join(root, "w", "link"))

	run := func(args Map) Map {
		t.Helper()
		st, e := buildFormatCheck(args)
		if e != nil {
			t.Fatalf("build %v: %v", args, e.msg)
		}
		cmd := exec.Command(py, st.argv[1:]...)
		cmd.Dir = filepath.Join(root, filepath.FromSlash(st.cwd))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("program %v: %v", args, err)
		}
		d := parseDiagnostics(string(out))
		if d == nil {
			t.Fatalf("no summary for %v: %s", args, out)
		}
		return d
	}
	has := func(d Map, file string, line int, msg string) bool {
		for _, f := range d["findings"].([]Map) {
			if f["file"] == file && (line < 0 || f["line"] == line) && strings.Contains(f["message"].(string), msg) {
				return true
			}
		}
		return false
	}
	count := func(d Map, file string) (n int) {
		for _, f := range d["findings"].([]Map) {
			if f["file"] == file {
				n++
			}
		}
		return n
	}

	d := run(Map{"checker": "whitespace", "path": "w"})
	if d["files_checked"] != 7 || d["checker_missing"] != nil {
		t.Fatalf("whitespace: %v", d)
	}
	for _, want := range []struct {
		file string
		line int
		msg  string
	}{
		{"w/trailing.py", 1, "trailing whitespace"},
		{"w/mixed.py", 2, "tabs and spaces mixed"},
		{"w/crlf.txt", 0, "mixed line endings: 2 of 3"},
		{"w/nonl.txt", 1, "no newline at the end"},
		{"w/many.txt", 0, "10 more lines"},
	} {
		if !has(d, want.file, want.line, want.msg) {
			t.Errorf("whitespace: missing %v in %v", want, d["findings"])
		}
	}
	// Markdown's two-space line break is not a finding; binary files, links and skipped folders are not checked.
	if count(d, "w/clean.txt")+count(d, "w/notes.md")+count(d, "w/blob.bin")+count(d, "w/link/secret.txt") != 0 || count(d, "w/many.txt") != 21 {
		t.Errorf("whitespace: unexpected findings %v", d["findings"])
	}
	if all := run(Map{"checker": "whitespace"}); has(all, "node_modules/dep/x.txt", -1, "") {
		t.Errorf("a skipped folder was checked")
	}

	if _, err := exec.LookPath("gofmt"); err == nil {
		d := run(Map{"checker": "go", "path": "g"})
		if d["files_checked"] != 3 || !has(d, "g/bad.go", 2, "gofmt would change") || count(d, "g/ok.go") != 0 || !has(d, "g/broken.go", 2, "") {
			t.Errorf("go: %v", d)
		}
		dash := run(Map{"checker": "go", "cwd": "dash"})
		if !has(dash, "./-w.go", 2, "gofmt would change") {
			t.Errorf("go, file named like an option: %v", dash)
		}
		// SECURITY: checking does not change the file.
		if b, _ := os.ReadFile(goPath); string(b) != goBad {
			t.Errorf("gofmt rewrote the file")
		}
		if b, _ := os.ReadFile(dashPath); string(b) != goBad {
			t.Errorf("gofmt rewrote the file")
		}
	} else {
		t.Log("gofmt not installed: go checker not run")
	}
	if _, err := exec.LookPath("rustfmt"); err == nil {
		d := run(Map{"checker": "rust", "cwd": "r"})
		if d["files_checked"] != 3 || !has(d, "bad.rs", 1, "rustfmt would change") || count(d, "ok.rs") != 0 || !has(d, "broken.rs", 1, "could not parse") {
			t.Errorf("rust: %v", d)
		}
		if b, _ := os.ReadFile(rsPath); !strings.HasPrefix(string(b), "fn main(){let") {
			t.Errorf("rustfmt rewrote the file")
		}
	} else {
		t.Log("rustfmt not installed: rust checker not run")
	}
	if _, err := exec.LookPath("clang-format"); err == nil {
		d := run(Map{"checker": "c", "path": "cc"})
		if d["files_checked"] != 2 || count(d, "cc/bad.c") != 1 || count(d, "cc/ok.c") != 0 {
			t.Errorf("c: %v", d)
		}
	} else {
		t.Log("clang-format not installed: c checker not run")
	}
	// Without a style file nothing is checked, and the result says why.
	if d := run(Map{"checker": "c", "path": "nostyle"}); d["files_checked"] != 0 || !has(d, "nostyle", 0, "no .clang-format") {
		t.Errorf("c without a style: %v", d)
	}
}
