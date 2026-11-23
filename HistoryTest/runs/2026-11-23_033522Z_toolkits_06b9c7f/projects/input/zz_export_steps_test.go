package gateway

// TEST HARNESS ONLY (not part of the repository): writes the sandbox steps the gateway builds for every format_check
// checker and for rerun_failures (pytest and unittest) to the JSON file named by FMT_STEPS_OUT, so the node module's
// real runner code can be given exactly these steps (zz_run_steps_test.go). Copied in for one run, removed afterwards.

import (
	"encoding/json"
	"os"
	"testing"
)

func TestZZExportFormatAndRerunSteps(t *testing.T) {
	path := os.Getenv("FMT_STEPS_OUT")
	if path == "" {
		t.Skip("FMT_STEPS_OUT is not set")
	}
	out := map[string]any{}
	for _, name := range formatCheckers {
		st, e := buildFormatCheck(Map{"checker": name})
		if e != nil {
			t.Fatalf("%s: %s", name, e.msg)
		}
		out["format_check:"+name] = map[string]any{"argv": st.argv, "cwd": st.cwd, "env": st.env}
	}
	for name, args := range map[string]Map{
		"rerun_failures:unittest": {"framework": "unittest", "tests": []any{"test_a (pkg.test_m.C.test_a)"}},
		"rerun_failures:pytest":   {"framework": "pytest", "tests": []any{"pkg/test_m.py::C::test_a"}},
	} {
		st, e := buildRerunFailures(args)
		if e != nil {
			t.Fatalf("%s: %s", name, e.msg)
		}
		out[name] = map[string]any{"argv": st.argv, "cwd": st.cwd, "env": st.env}
	}
	raw, _ := json.Marshal(out)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %d steps, %d bytes", len(out), len(raw))
}
