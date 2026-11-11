package sandbox

// TEST HARNESS ONLY (not part of the repository): gives the real runner code (ParseJob with DefaultLimits, then
// Runner.Run) the steps the gateway builds for the diagnostics tool, read from the JSON file named by DIAG_STEPS_IN
// (written by zz_export_steps_test.go in the gateway module). Copied into internal/sandbox for one run and removed
// afterwards. With DIAG_OLD_PROGRAM_BYTES set it also shows that a program of that size is refused.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestZZDiagnosticsStepsInTheRealRunner(t *testing.T) {
	path := os.Getenv("DIAG_STEPS_IN")
	if path == "" {
		t.Skip("DIAG_STEPS_IN is not set")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]struct {
		Argv []string       `json:"argv"`
		Cwd  string         `json:"cwd"`
		Env  map[string]any `json:"env"`
	}
	if err := json.Unmarshal(raw, &all); err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(all))
	for n := range all {
		names = append(names, n)
	}
	sort.Strings(names)
	if len(names) != 7 {
		t.Fatalf("%d checkers in the file", len(names))
	}
	// A small project with one broken file per language.
	project := []any{
		file(t, "src/good.py", []byte("def add(a, b):\n    return a + b\n")),
		file(t, "src/bad.py", []byte("def add(a, b)\n    return a + b\n")),
		file(t, "cfg/bad.json", []byte("{\"a\": 1,\n}\n")),
		file(t, "web/bad.js", []byte("function (\n")),
		file(t, "run.sh", []byte("#!/bin/sh\nif true; then\n  echo x\n")),
		file(t, "c/bad.c", []byte("int main(void) { int x = ; return 0; }\n")),
		file(t, "c/bad.cpp", []byte("int main() { int x = ; return 0; }\n")),
		file(t, "gomod/go.mod", []byte("module example.invalid/m\n\ngo 1.21\n")),
		file(t, "gomod/main.go", []byte("package main\n\nimport \"fmt\"\n\nfunc main() { fmt.Printf(\"%d\\n\", \"text\") }\n")),
	}
	want := map[string]string{"python": "src/bad.py:1:", "json": "cfg/bad.json:", "javascript": "web/bad.js:1:", "shell": "run.sh:",
		"c": "c/bad.c:1:", "cpp": "c/bad.cpp:1:", "go": "gomod/main.go:5:"}
	tools := map[string]string{"javascript": "node", "c": "gcc", "cpp": "g++", "go": "go"}
	r := newRunner(t)
	for _, name := range names {
		st := all[name]
		argv := []any{}
		longest := 0
		for _, a := range st.Argv {
			argv = append(argv, a)
			if len(a) > longest {
				longest = len(a)
			}
		}
		body := map[string]any{"job_id": "run-" + name, "files": project, "env": st.Env,
			"steps": []any{map[string]any{"argv": argv, "cwd": st.Cwd}}}
		// The runner's own check of the request, with its default limits: this is where the old program was refused.
		job, err := ParseJob(body, DefaultLimits())
		if err != nil {
			t.Errorf("%s: the runner refused the gateway's step: %v", name, err)
			continue
		}
		ev, err := r.Run(context.Background(), job)
		if err != nil {
			t.Errorf("%s: run: %v", name, err)
			continue
		}
		out := ev.Steps[0].Stdout
		summary := ""
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "SUMMARY ") {
				summary = line
			}
		}
		// A checker's program counts as installed when it is on the runner's own PATH (the runner does not
		// pass the test process's PATH to a job).
		installed := true
		if tl := tools[name]; tl != "" {
			installed = false
			for _, dir := range strings.Split(r.Path, ":") {
				if fi, serr := os.Stat(dir + "/" + tl); serr == nil && !fi.IsDir() {
					installed = true
				}
			}
		}
		ok := ev.Status == "succeeded" && strings.HasPrefix(summary, "SUMMARY checker="+name+" ")
		if installed {
			ok = ok && strings.Contains(out, want[name])
		} else {
			ok = ok && strings.HasSuffix(summary, "missing="+tools[name])
		}
		if !ok {
			t.Errorf("%s: status %s, exit %d, stdout %q, stderr %q", name, ev.Status, ev.Steps[0].ExitCode, out, ev.Steps[0].Stderr)
			continue
		}
		t.Logf("ok   %-10s program %4d bytes, accepted and run by the runner: %s (checker installed: %v)", name, longest, summary, installed)
	}
	// The size that was refused before the fix.
	if n, _ := strconv.Atoi(os.Getenv("DIAG_OLD_PROGRAM_BYTES")); n > 0 {
		body := map[string]any{"job_id": "run-old", "steps": steps([]string{"python3", "-I", "-c", strings.Repeat("#", n), "python", "."})}
		if _, err := ParseJob(body, DefaultLimits()); !errors.Is(err, ErrInvalid) {
			t.Errorf("a program of %d bytes was accepted: %v", n, err)
		} else {
			t.Logf("ok   a program of %d bytes (the size before the fix) is refused by the runner: %v", n, err)
		}
	}
}
