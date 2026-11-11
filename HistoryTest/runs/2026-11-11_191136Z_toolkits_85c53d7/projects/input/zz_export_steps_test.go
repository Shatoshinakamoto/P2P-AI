package gateway

// TEST HARNESS ONLY (not part of the repository): writes the sandbox step the gateway builds for every diagnostics
// checker to the JSON file named by DIAG_STEPS_OUT, so the node module's real runner code can be given exactly
// these steps (zz_run_steps_test.go). Copied into internal/gateway for one run and removed afterwards.

import (
	"encoding/json"
	"os"
	"testing"
)

func TestZZExportDiagnosticsSteps(t *testing.T) {
	path := os.Getenv("DIAG_STEPS_OUT")
	if path == "" {
		t.Skip("DIAG_STEPS_OUT is not set")
	}
	out := map[string]any{}
	for _, name := range diagCheckers {
		st, e := buildDiagnostics(Map{"checker": name})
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
