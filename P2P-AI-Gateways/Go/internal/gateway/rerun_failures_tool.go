package gateway

// rerun_failures_tool.go -- rerun_failures: run only the tests that failed, with full failure output (ADR-019 T4,
// exec-sandbox 0.4.0; docs/features/sandbox-workspace-tools.md).
//
// Purpose: run_tests answers `tests.failures` with the names of the failed tests (test_results.go). A model that is
// fixing one failure wants to run just that test again, quickly and with its whole traceback, instead of the whole
// suite. rerun_failures takes those names back and runs the same framework on them only, verbosely.
//
// Inputs: {framework, tests, cwd?} from a caller or a model (untrusted). framework is one of pytest, unittest, go and
// cargo (npm and make have no portable way to select tests: use run_tests). tests is a list of 1 to 50 names, as
// run_tests reported them. Output: the same tool result as run_tests, with `tests` read from the output.
//
// The design is stateless on purpose: the gateway keeps no "last failures" per project or run. The names come back
// from the caller and are checked here like any other argument, so a stale or forged list can only select tests of
// the project's own suite, which run_tests could run anyway.
//
// SECURITY:
//   - Exec class with per-call approval, exactly like run_tests: the tests are the project's own code (NIST AC-3,
//     OWASP LLM06). Not ExecFixed.
//   - Argument injection (CWE-88): every name must match its framework's allow-list pattern, none may start with
//     "-", and for pytest and cargo the names come after the option list ("--" for pytest; "--exact" then the names
//     for the cargo test binary). For go the names go into ONE -run=<regexp> argument built with regexp.QuoteMeta,
//     so a name cannot widen the pattern or add a flag.
//   - Path traversal (CWE-22): pytest node ids must start with a relative path without "..", a leading "/" or "\".
//   - Bounded (CWE-400, CWE-770): at most 50 names of at most 300 bytes; the job's own limits (time, output) are the
//     sandbox runner's, as for run_tests.
//   - The output is untrusted (self_reported) and parsed by test_results.go (bounded, RE2 regular expressions).
//
// Dependencies: standard library only.

import (
	"regexp"
	"sort"
	"strings"
)

const (
	rerunMaxTests     = 50
	rerunMaxNameBytes = 300
)

var (
	// pytest node id: path/to/test_file.py, then ::Class::test_name parts, then an optional [parameter id].
	// SECURITY: the path part is a plain relative path (CWE-22); the parameter part takes printable characters only.
	rerunPytestRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,200}\.py(?:::[A-Za-z_][A-Za-z0-9_]{0,100}){0,4}(?:\[[\x20-\x5c\x5e-\x7e]{0,150}\])?$`)
	// unittest id: dotted names (pkg.module.Class.test_name).
	rerunUnittestRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,100}(?:\.[A-Za-z_][A-Za-z0-9_]{0,100}){0,10}$`)
	// unittest's own failure line: "test_name (pkg.module.Class)" (before Python 3.11) or
	// "test_name (pkg.module.Class.test_name)" (3.11 and later).
	rerunUnittestLineRe = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]{0,100}) \(([A-Za-z0-9_.]{1,250})\)$`)
	// go test name: a top-level Test, Example or Fuzz function; a subtest's "/case" part is dropped (its parent runs).
	rerunGoRe = regexp.MustCompile(`^(?:Test|Example|Fuzz)[A-Za-z0-9_]{0,150}$`)
	// cargo (libtest) test path: module::path::test_name.
	rerunCargoRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,100}(?:::[A-Za-z_][A-Za-z0-9_]{0,100}){0,10}$`)
)

// rerunFrameworks are the frameworks that can select single tests, with the argv that runs them verbosely.
// The test names are appended by buildRerunFailures.
var rerunFrameworks = map[string]sandboxStep{
	// -rA prints the short summary of every outcome; --tb=long gives the whole traceback; "--" ends the options.
	"pytest":   {argv: []string{"python3", "-m", "pytest", "-q", "-p", "no:cacheprovider", "--tb=long", "-rA", "--"}, env: Map{"PYTHONDONTWRITEBYTECODE": "1"}},
	"unittest": {argv: []string{"python3", "-m", "unittest", "-v"}, env: Map{"PYTHONDONTWRITEBYTECODE": "1"}},
	"go":       {argv: []string{"go", "test", "-count=1", "-v"}, env: testFrameworks["go"].env},
	"cargo":    {argv: []string{"cargo", "test", "--offline", "--quiet", "--", "--exact", "--nocapture"}, env: testFrameworks["cargo"].env},
}

func init() {
	names := make([]string, 0, len(rerunFrameworks))
	for n := range rerunFrameworks {
		names = append(names, n)
	}
	sort.Strings(names)
	spec := sandboxToolSpec{
		tool: workspaceTool{Name: "rerun_failures", Toolkit: "exec-sandbox", PathArgs: []string{"cwd"}, RootOK: map[string]bool{"cwd": true},
			Desc: "Run only the tests that failed in run_tests again, with their full output (tracebacks). Pass the " +
				"names from run_tests' tests.failures. Works for pytest, unittest, go and cargo; use run_tests for npm and make.",
			Params: Map{"type": "object", "additionalProperties": false, "required": []string{"framework", "tests"}, "properties": Map{
				"framework": Map{"type": "string", "enum": names, "description": "Test runner to use (the one run_tests used)."},
				"tests": Map{"type": "array", "minItems": 1, "maxItems": rerunMaxTests,
					"items":       Map{"type": "string", "maxLength": rerunMaxNameBytes},
					"description": "Failed test names, as run_tests reported them in tests.failures[].name."},
				"cwd": Map{"type": "string", "maxLength": 4096, "description": "Folder to run in, relative to the workspace root; empty for the root (the one run_tests used)."},
			}}},
		args:  map[string]bool{"framework": true, "tests": true, "cwd": true},
		build: buildRerunFailures,
	}
	// SECURITY: runs the project's own tests, so it is exec class with per-call approval, like run_tests.
	spec.tool.Kind, spec.tool.Exec = toolKindSandbox, true
	sandboxTools[spec.tool.Name] = spec
	workspaceTools[spec.tool.Name] = spec.tool
}

// buildRerunFailures: rerun_failures {framework, tests, cwd?}.
//
// Returns the step, or a 400 naming the first refused name (its position only, never its text, so a hostile name is
// not echoed back; CWE-117).
//
// SECURITY: see the file header. Names are checked per framework (allow-list), deduplicated and never start with "-".
func buildRerunFailures(args Map) (sandboxStep, *apiErr) {
	fwName, _ := args["framework"].(string)
	fw, known := rerunFrameworks[fwName]
	if !known {
		if _, other := testFrameworks[fwName]; other {
			return sandboxStep{}, badToolArg("rerun_failures cannot select single tests for " + fwName + ": use run_tests")
		}
		return sandboxStep{}, badToolArg("framework must be one of cargo, go, pytest, unittest")
	}
	list, isList := args["tests"].([]any)
	if !isList || len(list) == 0 || len(list) > rerunMaxTests {
		return sandboxStep{}, badToolArg("tests must be a list of 1-50 test names from run_tests")
	}
	seen := map[string]bool{}
	var names []string
	for i, v := range list {
		raw, isStr := v.(string)
		name, okName := "", false
		if isStr && len(raw) <= rerunMaxNameBytes {
			name, okName = rerunName(fwName, strings.TrimSpace(raw))
		}
		// SECURITY: deny by default; a name that does not match is refused, never passed on (CWE-20, CWE-88).
		if !okName || strings.HasPrefix(name, "-") {
			return sandboxStep{}, badToolArg("tests[" + itoa(i) + "] is not a " + fwName + " test name")
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	cwd, e := toolCwd(args)
	if e != nil {
		return sandboxStep{}, e
	}
	argv := append([]string(nil), fw.argv...)
	if fwName == "go" {
		// SECURITY: one anchored alternation of quoted names in one argument: no name can widen the match or add a flag.
		quoted := make([]string, len(names))
		for i, n := range names {
			quoted[i] = regexp.QuoteMeta(n)
		}
		argv = append(argv, "-run=^(?:"+strings.Join(quoted, "|")+")$", "./...")
	} else {
		argv = append(argv, names...)
	}
	return sandboxStep{argv: argv, cwd: cwd, env: fw.env}, nil
}

// rerunName turns one reported failure name into the name the framework selects by, or false.
func rerunName(fw, s string) (string, bool) {
	switch fw {
	case "pytest":
		if strings.Contains(s, "..") || !rerunPytestRe.MatchString(s) {
			return "", false
		}
		return s, true
	case "unittest":
		// unittest prints "test_x (pkg.mod.Class)" or, since 3.11, "test_x (pkg.mod.Class.test_x)"; a dotted id is
		// taken as it is.
		if m := rerunUnittestLineRe.FindStringSubmatch(s); m != nil {
			s = m[2]
			if !strings.HasSuffix(s, "."+m[1]) {
				s += "." + m[1]
			}
		}
		return s, rerunUnittestRe.MatchString(s)
	case "go":
		// go test reports a subtest as "TestParent/case": rerun the parent, which runs the case.
		s, _, _ = strings.Cut(s, "/")
		return s, rerunGoRe.MatchString(s)
	case "cargo":
		return s, rerunCargoRe.MatchString(s)
	}
	return "", false
}
