package gateway

// scratch_tools_test.go -- run_python (scratch_tools.go): the fixed argv, the argument checks, the access class, and
// the job a call sends to the sandbox.
//
// SECURITY: the program is one argv entry after -c (never a shell, CWE-78); size and encoding are bounded (CWE-20);
// the tool is exec class with an approval, like run_command (AC-3, OWASP LLM06).

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestRunPythonWithRealInterpreter runs the built argv with a real python3: the program can import a module of the
// project (the working folder), and shell characters in it are text, not commands.
func TestRunPythonWithRealInterpreter(t *testing.T) {
	py := realPython3(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "calc.py"), []byte("def add(a, b):\n    return a + b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(dir, "pwned")
	// Forward slashes in the program text: a Windows path such as C:\Users would be read as an escape sequence
	// inside the Python string. The marker only shows whether a shell ran the text between the quotes.
	inText := filepath.ToSlash(marker)
	code := "import calc\nprint(calc.add(2, 3), '$(touch " + inText + ")', '`touch " + inText + "`')"
	step, e := buildRunPython(Map{"code": code})
	if e != nil {
		t.Fatal(e.msg)
	}
	cmd := exec.Command(py, step.argv[1:]...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "PYTHONDONTWRITEBYTECODE=1", "PYTHONIOENCODING=utf-8"}
	if runtime.GOOS == "windows" {
		// Python on Windows needs SystemRoot and, for the python.org launcher, the user's profile variables to
		// find its runtime; with PATH alone the launcher prints a notice instead of running the program.
		cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1", "PYTHONIOENCODING=utf-8")
	}
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(out), "5 $(touch ") {
		t.Fatalf("output %q, error %v", out, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("a shell ran part of the program")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("the run left files behind (bytecode?): %v", entries)
	}
}

func TestBuildRunPython(t *testing.T) {
	code := "import os\nprint(len(os.listdir('.')))  # $(rm -rf /) ; `id` && echo \"x\""
	step, e := buildRunPython(Map{"code": code, "cwd": "src"})
	if e != nil {
		t.Fatal(e.msg)
	}
	// The whole program, shell characters included, is the single entry after -c.
	want := []string{"python3", "-B", "-X", "utf8", "-c", code}
	if strings.Join(step.argv, "\x00") != strings.Join(want, "\x00") || step.cwd != "src" || step.env["PYTHONDONTWRITEBYTECODE"] != "1" {
		t.Fatalf("step: %+v", step)
	}
	for name, args := range map[string]Map{
		"missing":   {},
		"empty":     {"code": "  \n"},
		"not text":  {"code": []any{"print(1)"}},
		"too long":  {"code": strings.Repeat("x", runPythonMaxBytes+1)},
		"nul byte":  {"code": "print(1)\x00"},
		"bad utf-8": {"code": "print('\xff')"},
		"bad cwd":   {"code": "print(1)", "cwd": "../x"},
	} {
		if _, e := buildRunPython(args); e == nil || e.status != 400 {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, e := buildRunPython(Map{"code": strings.Repeat("x", runPythonMaxBytes)}); e != nil {
		t.Errorf("a program of exactly the limit was refused: %s", e.msg)
	}
	// It fits one argv entry of the gateway and of the sandbox runner.
	if runPythonMaxBytes > runMaxArgBytes {
		t.Fatalf("runPythonMaxBytes %d is larger than an argv entry (%d)", runPythonMaxBytes, runMaxArgBytes)
	}
	tool := workspaceTools["run_python"]
	if tool.Kind != toolKindSandbox || !tool.Exec || tool.ExecFixed || tool.Toolkit != "exec-sandbox" ||
		toolAccessClass(tool) != "exec" || !toolNeedsApproval(tool) || modelToolKindOK(tool.Kind) {
		t.Fatalf("run_python access: %+v", tool)
	}
}

func TestRunPythonRoute(t *testing.T) {
	ae, _, sn, owner, viewer, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	code := "print(sum(range(10)))"
	// SECURITY: a viewer cannot run code (AC-3).
	if r := ae.call("POST", toolPath(pid, "run_python"), viewer, Map{"arguments": Map{"code": code}}); r.status != 403 {
		t.Fatalf("viewer: %d %s", r.status, r.text)
	}
	if sn.count() != 0 {
		t.Fatal("a refused call reached the sandbox")
	}
	r := mustStatus(t, ae.call("POST", toolPath(pid, "run_python"), owner, Map{"arguments": Map{"code": code, "cwd": ""}}), 200, "run_python")
	if got := strings.Join(toolArgv(sn.last()), "|"); got != "python3|-B|-X|utf8|-c|"+code {
		t.Fatalf("job argv: %q", got)
	}
	if r.json["untrusted"] != true || r.json["tool"] != "run_python" {
		t.Fatalf("answer: %s", r.text)
	}
	// Unknown arguments and an oversized program never reach the sandbox.
	n := sn.count()
	for name, args := range map[string]Map{"unknown argument": {"code": code, "argv": []any{"sh"}}, "too long": {"code": strings.Repeat("x", runPythonMaxBytes+1)}} {
		if r := mustStatus(t, ae.call("POST", toolPath(pid, "run_python"), owner, Map{"arguments": args}), 400, name); errCode(r) != "invalid_request" {
			t.Fatalf("%s: %s", name, r.text)
		}
	}
	if sn.count() != n {
		t.Fatal("a refused call reached the sandbox")
	}
}

// TestAgentRunPythonNeedsApproval: in an agent run the program waits for the owner's approval, and the approval
// shows it.
func TestAgentRunPythonNeedsApproval(t *testing.T) {
	ae, f, sn, owner, _, pid := sandboxToolsSetup(t, "all", workspaceRecord())
	code := "print(6*7)"
	newScript(f, callTools(toolCallOf("run_python", Map{"code": code})), func(b Map) []Map {
		if c := toolMessage(t, b); c["is_error"] != false || c["untrusted"] != true {
			t.Errorf("run_python result: %v", c)
		}
		return answer("42")
	})
	id := startRun(t, ae, owner, runBody(pid, "run_python"))
	a := pendingOf(t, ae, owner, id)
	if a["tool"] != "run_python" || a["access"] != "exec" {
		t.Fatalf("approval: %v", a)
	}
	if args, _ := a["arguments"].(map[string]any); args["code"] != code {
		t.Fatalf("the approval does not show the program: %v", a)
	}
	if sn.count() != 0 {
		t.Fatal("the program ran before the decision")
	}
	mustStatus(t, decide(ae, owner, id, Map{"approval_id": a["id"], "decision": "approve", "arguments_sha256": a["arguments_sha256"]}), 200, "approve")
	if run := waitRun(t, ae, owner, id); run["state"] != agentCompleted {
		t.Fatalf("run: %v", run)
	}
	if got := toolArgv(sn.last()); len(got) != 6 || got[5] != code {
		t.Fatalf("job argv: %v", got)
	}
}
