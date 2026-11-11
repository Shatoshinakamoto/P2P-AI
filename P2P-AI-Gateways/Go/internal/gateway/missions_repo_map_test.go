// missions_repo_map_test.go -- tests of the planner's repository map (missions_repo_map.go).
//
// Covers: definitions of a saved file are listed without imports; unknown files are skipped; the byte budget holds;
// hostile names are cleaned.
package gateway

import (
	"strings"
	"testing"
)

func TestRepoMap(t *testing.T) {
	e := missionEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "P")
	src := "import os\n\n\ndef add(a, b):\n    return a - b\n\n\nclass Calc:\n    pass\n\n\ndef evil\x1b[31m_name():\n    pass\n"
	id := simpleUpload(t, e, owner, "calc.py", []byte(src))
	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "calc.py", "file_id": id}), 200, "commit")
	pr, _, err := e.gw.projects.Get(ownerID, pid)
	if err != nil {
		t.Fatal(err)
	}
	got := e.gw.repoMap(pr, []string{"missing.py", "calc.py"}, 1200)
	if !strings.HasPrefix(got, "- calc.py: ") || !strings.Contains(got, "add (line 4)") || !strings.Contains(got, "Calc (line 8)") {
		t.Fatalf("map: %q", got)
	}
	if strings.Contains(got, "import") || strings.Contains(got, "os") || strings.ContainsRune(got, 0x1b) || strings.Count(got, "\n") != 1 {
		t.Fatalf("imports or control characters in the map: %q", got)
	}
	// The budget is a hard bound: a map that does not fit is left out, never cut in the middle.
	if small := e.gw.repoMap(pr, []string{"calc.py"}, 10); small != "" {
		t.Fatalf("budget: %q", small)
	}
	if none := e.gw.repoMap(pr, []string{"missing.py"}, 1200); none != "" {
		t.Fatalf("unknown file: %q", none)
	}
}
