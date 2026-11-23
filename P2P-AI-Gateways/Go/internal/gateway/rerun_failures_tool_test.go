package gateway

// rerun_failures_tool_test.go -- the rerun_failures tool (rerun_failures_tool.go).
// SECURITY tests: names are allow-listed per framework, never become options or widen a go -run pattern, paths
// cannot leave the project, the list is bounded, and the tool needs an approval like run_tests.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestBuildRerunFailures(t *testing.T) {
	st, e := buildRerunFailures(Map{"framework": "pytest", "cwd": "app",
		"tests": []any{"tests/test_calc.py::test_add", "tests/test_calc.py::TestX::test_y[a b-1]", "tests/test_calc.py::test_add"}})
	want := []string{"python3", "-m", "pytest", "-q", "-p", "no:cacheprovider", "--tb=long", "-rA", "--",
		"tests/test_calc.py::test_add", "tests/test_calc.py::TestX::test_y[a b-1]"}
	if e != nil || st.cwd != "app" || strings.Join(st.argv, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("pytest: %v %q", e, st.argv)
	}
	st, _ = buildRerunFailures(Map{"framework": "unittest", "tests": []any{"test_a (pkg.m.C.test_a)", "test_b (pkg.m.C)", "pkg.m.D.test_c"}})
	if got := strings.Join(st.argv[4:], " "); got != "pkg.m.C.test_a pkg.m.C.test_b pkg.m.D.test_c" {
		t.Fatalf("unittest: %q", st.argv)
	}
	st, _ = buildRerunFailures(Map{"framework": "go", "tests": []any{"TestAdd", "TestParse/empty_input", "TestParse/other"}})
	if len(st.argv) != 6 || st.argv[4] != "-run=^(?:TestAdd|TestParse)$" || st.argv[5] != "./..." || st.env["GOPROXY"] != "off" {
		t.Fatalf("go: %q", st.argv)
	}
	if !regexp.MustCompile(st.argv[4][5:]).MatchString("TestParse") || regexp.MustCompile(st.argv[4][5:]).MatchString("TestParseMore") {
		t.Fatal("go: the pattern is not exact")
	}
	st, _ = buildRerunFailures(Map{"framework": "cargo", "tests": []any{"tests::adds", "parse::tests::empty"}})
	if got := strings.Join(st.argv, " "); got != "cargo test --offline --quiet -- --exact --nocapture tests::adds parse::tests::empty" {
		t.Fatalf("cargo: %q", got)
	}

	many := make([]any, rerunMaxTests+1)
	for i := range many {
		many[i] = "TestA"
	}
	for name, args := range map[string]Map{
		"npm":                {"framework": "npm", "tests": []any{"x"}},
		"make":               {"framework": "make", "tests": []any{"x"}},
		"unknown framework":  {"framework": "jest", "tests": []any{"x"}},
		"no tests":           {"framework": "go"},
		"empty list":         {"framework": "go", "tests": []any{}},
		"string not list":    {"framework": "go", "tests": "TestA"},
		"too many":           {"framework": "go", "tests": many},
		"not a string":       {"framework": "go", "tests": []any{5.0}},
		"go option":          {"framework": "go", "tests": []any{"-exec=sh"}},
		"go regexp":          {"framework": "go", "tests": []any{"Test.*"}},
		"go alternation":     {"framework": "go", "tests": []any{"TestA|.*"}},
		"go not a test":      {"framework": "go", "tests": []any{"helper"}},
		"pytest option":      {"framework": "pytest", "tests": []any{"--rootdir=/"}},
		"pytest plugin":      {"framework": "pytest", "tests": []any{"-p", "evil"}},
		"pytest absolute":    {"framework": "pytest", "tests": []any{"/etc/x.py::test_a"}},
		"pytest traversal":   {"framework": "pytest", "tests": []any{"../outside/test_x.py::test_a"}},
		"pytest deep dots":   {"framework": "pytest", "tests": []any{"a/../../test_x.py::test_a"}},
		"pytest not a file":  {"framework": "pytest", "tests": []any{"test_a"}},
		"pytest newline":     {"framework": "pytest", "tests": []any{"t.py::test_a[x\ny]"}},
		"unittest option":    {"framework": "unittest", "tests": []any{"-k"}},
		"unittest path":      {"framework": "unittest", "tests": []any{"pkg/m.py"}},
		"cargo option":       {"framework": "cargo", "tests": []any{"--include-ignored"}},
		"cargo space":        {"framework": "cargo", "tests": []any{"a b"}},
		"long name":          {"framework": "cargo", "tests": []any{strings.Repeat("a", rerunMaxNameBytes+1)}},
		"cwd traversal":      {"framework": "go", "tests": []any{"TestA"}, "cwd": "../x"},
		"one bad among good": {"framework": "go", "tests": []any{"TestA", "-v"}},
	} {
		if _, e := buildRerunFailures(args); e == nil {
			t.Errorf("%s was accepted", name)
		} else if strings.Contains(e.msg, "evil") || strings.Contains(e.msg, "rootdir") {
			t.Errorf("%s: the refused name was echoed back: %s", name, e.msg)
		}
	}
	tool := workspaceTools["rerun_failures"]
	if tool.Toolkit != "exec-sandbox" || tool.ExecFixed || !toolNeedsApproval(tool) {
		t.Errorf("rerun_failures must need an approval like run_tests: %+v", tool)
	}
	if !sandboxStepFits(st) {
		t.Error("cargo step does not fit a runner")
	}
}

// The names run_tests reports (test_results.go) are names rerun_failures accepts, for each framework.
func TestRerunFailuresTakesRunTestsNames(t *testing.T) {
	for fw, out := range map[string]string{
		"pytest":   "FAILED tests/test_a.py::test_x[1-a] - AssertionError\nFAILED tests/test_a.py::C::test_y\n1 failed, 1 passed in 0.1s\n",
		"unittest": "FAIL: test_a (pkg.m.C.test_a)\nERROR: test_b (pkg.m.C)\nRan 3 tests in 0.001s\nFAILED (failures=1, errors=1)\n",
		"go":       "--- FAIL: TestAdd (0.00s)\n    --- FAIL: TestAdd/neg (0.00s)\nFAIL\nFAIL\texample/m\t0.01s\n",
		"cargo":    "test tests::adds ... FAILED\ntest result: FAILED. 1 passed; 1 failed; 0 ignored\n",
	} {
		res := parseTestOutput(fw, out, "")
		var names []any
		for _, f := range res["failures"].([]Map) {
			names = append(names, f["name"])
		}
		if len(names) == 0 {
			t.Fatalf("%s: no failures parsed", fw)
		}
		if _, e := buildRerunFailures(Map{"framework": fw, "tests": names}); e != nil {
			t.Errorf("%s: run_tests names %v refused: %s", fw, names, e.msg)
		}
	}
}

// With the real python3 (and pytest when installed): only the named tests run.
func TestRerunFailuresWithRealPython(t *testing.T) {
	py := realPython3(t)
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "pkg"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "pkg", "__init__.py"), nil, 0o600)
	_ = os.WriteFile(filepath.Join(root, "pkg", "test_m.py"), []byte("import unittest\nclass C(unittest.TestCase):\n"+
		"    def test_a(self): self.assertEqual(1, 2)\n    def test_b(self): pass\n    def test_c(self): pass\n"), 0o600)
	run := func(fw string, names ...any) string {
		t.Helper()
		st, e := buildRerunFailures(Map{"framework": fw, "tests": names})
		if e != nil {
			t.Fatal(e.msg)
		}
		cmd := exec.Command(py, st.argv[1:]...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		out, _ := cmd.CombinedOutput()
		return string(out)
	}
	out := run("unittest", "test_a (pkg.test_m.C.test_a)")
	if res := parseTestOutput("unittest", out, ""); res["total"] != 1 || res["failed"] != 1 || !strings.Contains(out, "Traceback") {
		t.Fatalf("unittest rerun: %v\n%s", res, out)
	}
	if exec.Command(py, "-c", "import pytest").Run() == nil {
		out := run("pytest", "pkg/test_m.py::C::test_a", "pkg/test_m.py::C::test_b")
		if res := parseTestOutput("pytest", out, ""); res["failed"] != 1 || res["passed"] != 1 || res["total"] != 2 {
			t.Fatalf("pytest rerun: %v\n%s", res, out)
		}
	} else {
		t.Log("pytest not installed: pytest rerun not run")
	}
}
