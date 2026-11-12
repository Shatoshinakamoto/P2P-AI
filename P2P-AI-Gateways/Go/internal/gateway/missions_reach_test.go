// Tests for missions_reach.go: import chains from a test file, bounds, and hostile module names (CWE-22).
package gateway

import (
	"strings"
	"testing"
)

func TestImportReach(t *testing.T) {
	e := missionEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	files := []struct{ name, src string }{
		{"app.py", "from util import clamp\n\n\ndef volume(x):\n    return clamp(x, 0, 10)\n"},
		{"util.py", "def clamp(x, low, high):\n    return max(low, min(x, low))\n"},
		{"test_app.py", "import unittest\nfrom app import volume\nimport ../../etc/passwd\nimport os\n"},
	}
	for i, f := range files {
		id := simpleUpload(t, e, owner, f.name, []byte(f.src))
		mustStatus(t, commitTo(e, owner, pid, i, Map{"path": f.name, "file_id": id}), 200, "commit "+f.name)
	}
	pr, _, err := e.gw.projects.Get(ownerID, pid)
	if err != nil {
		t.Fatal(err)
	}
	got := e.gw.importReach(pr, []string{"app.py", "test_app.py", "missing.py"}, 600)
	if got != "- test_app.py -> app.py -> util.py\n" {
		t.Fatalf("chain: %q", got)
	}
	// A budget that does not fit leaves the line out; a project without test files says nothing.
	if small := e.gw.importReach(pr, []string{"test_app.py"}, 10); small != "" {
		t.Fatalf("budget: %q", small)
	}
	if none := e.gw.importReach(pr, []string{"app.py"}, 600); none != "" {
		t.Fatalf("no test file: %q", none)
	}
	// SECURITY: module names are checked against an allow-list before they become project paths.
	for _, bad := range []string{"../../etc/passwd", "a b", "x;rm", strings.Repeat("a", 200)} {
		if c := reachCandidates("test_app.py", bad); len(c) != 0 {
			t.Fatalf("%q gave %v", bad, c)
		}
	}
	if c := reachCandidates("src/test_a.py", "pkg.mod"); len(c) != 4 || c[0] != "src/pkg/mod.py" || c[2] != "pkg/mod.py" {
		t.Fatalf("python candidates: %v", c)
	}
	if c := reachCandidates("src/a.test.ts", "./util"); len(c) == 0 || c[0] != "src/util" || c[1] != "src/util.ts" {
		t.Fatalf("js candidates: %v", c)
	}
	if c := reachCandidates("a.test.ts", "react"); len(c) != 0 {
		t.Fatalf("package name: %v", c)
	}
}

// TestToolTip checks the find_definition hint is added only when the run is offered the tool.
func TestToolTip(t *testing.T) {
	if toolTip([]string{"read_file", "write_file"}) != "" {
		t.Fatal("tip without the tool")
	}
	if tip := toolTip([]string{"read_file", "find_definition"}); !strings.Contains(tip, "find_definition") || !strings.Contains(tip, "parse_args") {
		t.Fatalf("tip: %q", tip)
	}
}
