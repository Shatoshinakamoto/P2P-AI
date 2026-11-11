package gateway

// git_read_tools_test.go -- git_show, git_blame and git_grep (git_read_tools.go).
// SECURITY tests: option-like and traversal arguments are refused or stay literal, and with the real git binary the
// built command lines are valid, find what they should, and do not run programs planted in the repository.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestGitReadToolsArgv(t *testing.T) {
	tail := func(s sandboxStep) string { return strings.Join(s.argv[len(gitPrefix):], " ") }
	show, e := buildGitShow(Map{"cwd": "repo", "rev": "HEAD~2", "path": "repo/src/a.go", "stat": true})
	if e != nil || show.cwd != "repo" || !strings.HasSuffix(tail(show), "--stat --end-of-options HEAD~2 -- :(literal)src/a.go") {
		t.Fatalf("git_show: %v %q", e, show.argv)
	}
	if def, _ := buildGitShow(Map{}); !strings.HasSuffix(tail(def), "--end-of-options HEAD --") {
		t.Fatalf("git_show default: %q", def.argv)
	}
	blame, e := buildGitBlame(Map{"path": "a.go", "start_line": 10.0})
	if e != nil || tail(blame) != "blame --no-textconv --date=short -L 10,409 -- a.go" {
		t.Fatalf("git_blame: %v %q", e, blame.argv)
	}
	grep, e := buildGitGrep(Map{"pattern": "--help", "ignore_case": true, "path": "src"})
	if e != nil || !strings.HasSuffix(tail(grep), "--ignore-case -e --help -- :(literal)src") || !strings.Contains(tail(grep), "--fixed-strings") {
		t.Fatalf("git_grep: %v %q", e, grep.argv)
	}
	// SECURITY: refused arguments (CWE-88, CWE-22, CWE-20, CWE-400).
	bad := map[string]func() (sandboxStep, *apiErr){
		"show option as rev":    func() (sandboxStep, *apiErr) { return buildGitShow(Map{"rev": "--output=/tmp/x"}) },
		"show range":            func() (sandboxStep, *apiErr) { return buildGitShow(Map{"rev": "HEAD..main"}) },
		"show ref name":         func() (sandboxStep, *apiErr) { return buildGitShow(Map{"rev": "main"}) },
		"show rev:path":         func() (sandboxStep, *apiErr) { return buildGitShow(Map{"rev": "HEAD:.git/config"}) },
		"show short hash":       func() (sandboxStep, *apiErr) { return buildGitShow(Map{"rev": "abc"}) },
		"show rev not text":     func() (sandboxStep, *apiErr) { return buildGitShow(Map{"rev": 5.0}) },
		"show path outside cwd": func() (sandboxStep, *apiErr) { return buildGitShow(Map{"cwd": "repo", "path": "other/a.go"}) },
		"show traversal":        func() (sandboxStep, *apiErr) { return buildGitShow(Map{"path": "../x"}) },
		"blame without path":    func() (sandboxStep, *apiErr) { return buildGitBlame(Map{}) },
		"blame path is cwd":     func() (sandboxStep, *apiErr) { return buildGitBlame(Map{"cwd": "repo", "path": "repo"}) },
		"blame window too big": func() (sandboxStep, *apiErr) {
			return buildGitBlame(Map{"path": "a", "start_line": 1.0, "end_line": 401.0})
		},
		"blame end before": func() (sandboxStep, *apiErr) {
			return buildGitBlame(Map{"path": "a", "start_line": 5.0, "end_line": 4.0})
		},
		"blame fraction":      func() (sandboxStep, *apiErr) { return buildGitBlame(Map{"path": "a", "start_line": 1.5}) },
		"blame path not text": func() (sandboxStep, *apiErr) { return buildGitBlame(Map{"path": 1.0}) },
		"grep empty":          func() (sandboxStep, *apiErr) { return buildGitGrep(Map{"pattern": ""}) },
		"grep newline":        func() (sandboxStep, *apiErr) { return buildGitGrep(Map{"pattern": "a\nb"}) },
		"grep too long": func() (sandboxStep, *apiErr) {
			return buildGitGrep(Map{"pattern": strings.Repeat("a", gitGrepMaxPattern+1)})
		},
		"grep case not bool": func() (sandboxStep, *apiErr) { return buildGitGrep(Map{"pattern": "a", "ignore_case": "yes"}) },
		"grep magic path":    func() (sandboxStep, *apiErr) { return buildGitGrep(Map{"pattern": "a", "path": "/etc"}) },
	}
	for name, build := range bad {
		if _, e := build(); e == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	// The tools are fixed read-only programs of the git toolkit: read class, no approval.
	for _, name := range []string{"git_show", "git_blame", "git_grep"} {
		tool := workspaceTools[name]
		if tool.Toolkit != "git" || !tool.ExecFixed || !tool.Exec || tool.Write || toolNeedsApproval(tool) || toolAccessClass(tool) != "read" {
			t.Errorf("%s: %+v", name, tool)
		}
	}
}

func TestGitReadToolsWithRealGit(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	repo, home := t.TempDir(), t.TempDir()
	run := func(argv []string, env Map) (string, error) {
		cmd := exec.Command(gitBin, argv[1:]...)
		cmd.Dir = repo
		cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v.(string))
		}
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	setup := Map{"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": "/dev/null"}
	commit := func(msg string) {
		for _, a := range [][]string{{"git", "add", "-A"}, {"git", "-c", "user.name=Tess", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", msg}} {
			if out, err := run(a, setup); err != nil {
				t.Fatalf("%v: %v %s", a, err, out)
			}
		}
	}
	if out, err := run([]string{"git", "init", "-q", "-b", "main"}, setup); err != nil {
		t.Fatalf("init: %v %s", err, out)
	}
	_ = os.MkdirAll(filepath.Join(repo, "src"), 0o755)
	_ = os.WriteFile(filepath.Join(repo, "src", "calc.py"), []byte("def add(a, b):\n    return a - b\n"), 0o600)
	_ = os.WriteFile(filepath.Join(repo, "-odd.txt"), []byte("--help is text here\n"), 0o600)
	commit("first version")
	_ = os.WriteFile(filepath.Join(repo, "src", "calc.py"), []byte("def add(a, b):\n    return a + b\n"), 0o600)
	commit("fix add")
	// Planted side doors, as an editor of the project could write them.
	pwned := filepath.ToSlash(filepath.Join(home, "pwned"))
	f, err := os.OpenFile(filepath.Join(repo, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\n[core]\n\tfsmonitor = touch " + pwned + "\n\tpager = touch " + pwned + "\n[diff]\n\texternal = touch " + pwned + "\n[grep]\n\tfallbackToNoIndex = true\n")
	f.Close()
	_ = os.WriteFile(filepath.Join(repo, ".gitattributes"), []byte("*.py diff=evil\n"), 0o600)
	f, _ = os.OpenFile(filepath.Join(repo, ".git", "config"), os.O_APPEND|os.O_WRONLY, 0)
	_, _ = f.WriteString("[diff \"evil\"]\n\ttextconv = touch " + pwned + "\n\tcommand = touch " + pwned + "\n")
	f.Close()

	show, _ := buildGitShow(Map{})
	if out, err := run(show.argv, show.env); err != nil || !strings.Contains(out, "fix add") || !strings.Contains(out, "Author: Tess") ||
		!strings.Contains(out, "-    return a - b") || !strings.Contains(out, "+    return a + b") {
		t.Fatalf("git_show: %v %q", err, out)
	}
	prev, _ := buildGitShow(Map{"rev": "HEAD~1", "stat": true, "path": "src"})
	if out, err := run(prev.argv, prev.env); err != nil || !strings.Contains(out, "first version") || !strings.Contains(out, "calc.py") || strings.Contains(out, "odd.txt") {
		t.Fatalf("git_show HEAD~1: %v %q", err, out)
	}
	blame, _ := buildGitBlame(Map{"path": "src/calc.py", "start_line": 2.0, "end_line": 2.0})
	if out, err := run(blame.argv, blame.env); err != nil || !strings.Contains(out, "Tess") || !strings.Contains(out, "return a + b") || strings.Contains(out, "def add") {
		t.Fatalf("git_blame: %v %q", err, out)
	}
	// A file whose name starts with "-" is a file, not an option.
	odd, _ := buildGitBlame(Map{"path": "-odd.txt"})
	if out, err := run(odd.argv, odd.env); err != nil || !strings.Contains(out, "--help is text here") {
		t.Fatalf("git_blame on -odd.txt: %v %q", err, out)
	}
	grep, _ := buildGitGrep(Map{"pattern": "RETURN A + B", "ignore_case": true})
	if out, err := run(grep.argv, grep.env); err != nil || !strings.Contains(out, "src/calc.py:2:") {
		t.Fatalf("git_grep: %v %q", err, out)
	}
	// SECURITY: a pattern that looks like an option, or like a regular expression, is searched as text.
	opt, _ := buildGitGrep(Map{"pattern": "--help"})
	if out, err := run(opt.argv, opt.env); err != nil || !strings.Contains(out, "-odd.txt:1:") {
		t.Fatalf("git_grep --help: %v %q", err, out)
	}
	re, _ := buildGitGrep(Map{"pattern": "a.*b"})
	if out, err := run(re.argv, re.env); err == nil || strings.TrimSpace(out) != "" {
		t.Fatalf("git_grep read the pattern as a regular expression: %v %q", err, out)
	}
	if _, err := os.Stat(filepath.Join(home, "pwned")); err == nil {
		t.Fatal("a program planted in the repository ran")
	}
}
