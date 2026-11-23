package sandbox

// TEST HARNESS ONLY (not part of the repository): gives the real runner code (ParseJob with DefaultLimits, then
// Runner.Run) the steps the gateway builds for format_check and rerun_failures, read from FMT_STEPS_IN (written by
// zz_export_steps_test.go in the gateway module). Copied into internal/sandbox for one run and removed afterwards.

import (
	"context"
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

func TestZZFormatAndRerunStepsInTheRealRunner(t *testing.T) {
	path := os.Getenv("FMT_STEPS_IN")
	if path == "" {
		t.Skip("FMT_STEPS_IN is not set")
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
		t.Fatalf("%d steps in the file", len(names))
	}
	project := []any{
		file(t, "g/bad.go", []byte("package main\nfunc main(){\nx:=1\n_=x}\n")),
		file(t, "r/bad.rs", []byte("fn main(){let x=1;\nprintln!(\"{}\",x);}\n")),
		file(t, ".clang-format", []byte("BasedOnStyle: LLVM\n")),
		file(t, "c/bad.c", []byte("int  main( ){return 0;}\n")),
		file(t, "c/bad.cpp", []byte("int  main( ){return 0;}\n")),
		file(t, "w/trailing.txt", []byte("a   \n")),
		file(t, "pkg/__init__.py", []byte("")),
		file(t, "pkg/test_m.py", []byte("import unittest\nclass C(unittest.TestCase):\n    def test_a(self): self.assertEqual(1, 2)\n    def test_b(self): pass\n")),
	}
	want := map[string]string{"format_check:go": "g/bad.go:2:", "format_check:rust": "r/bad.rs:1:", "format_check:c": "c/bad.c:1:",
		"format_check:cpp": "c/bad.cpp:1:", "format_check:whitespace": "w/trailing.txt:1:",
		"rerun_failures:unittest": "Ran 1 test", "rerun_failures:pytest": "1 failed"}
	tools := map[string]string{"format_check:go": "gofmt", "format_check:rust": "rustfmt", "format_check:c": "clang-format",
		"format_check:cpp": "clang-format", "rerun_failures:pytest": "pytest"}
	r := newRunner(t)
	for _, name := range names {
		st := all[name]
		argv := []any{}
		longest := 0
		for _, a := range st.Argv {
			argv = append(argv, a)
			longest = max(longest, len(a))
		}
		body := map[string]any{"job_id": "run-" + strings.ReplaceAll(name, ":", "-"), "files": project, "env": st.Env,
			"steps": []any{map[string]any{"argv": argv, "cwd": st.Cwd}}}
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
		out := ev.Steps[0].Stdout + ev.Steps[0].Stderr
		installed := true
		if tl := tools[name]; tl != "" {
			installed = false
			for _, dir := range strings.Split(r.Path, ":") {
				if fi, serr := os.Stat(dir + "/" + tl); serr == nil && !fi.IsDir() {
					installed = true
				}
			}
		}
		// Status: format_check exits 0; a rerun with a failing test exits 1 (the step "failed", which is the answer).
		ran := ev.Steps[0].StartError == ""
		ok := ran
		if installed {
			ok = ok && strings.Contains(out, want[name])
		} else if strings.HasPrefix(name, "format_check:") {
			ok = ok && strings.Contains(out, "missing="+tools[name])
		}
		if !ok {
			t.Errorf("%s: status %s, exit %d, out %q", name, ev.Status, ev.Steps[0].ExitCode, out)
			continue
		}
		t.Logf("ok   %-24s longest argument %4d bytes, accepted and run (status %s, exit %d, tool installed on the runner PATH: %v)",
			name, longest, ev.Status, ev.Steps[0].ExitCode, installed)
	}
}
