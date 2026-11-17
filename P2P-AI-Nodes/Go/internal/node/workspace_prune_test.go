package node

// workspace_prune_test.go covers workspace_prune (workspace_prune.go): copies not on the
// keep-list are removed in every form (folder, manifest, build and swap leftovers), kept
// copies and job workspaces are untouched, a copy being built is skipped, and malformed
// lists delete nothing.

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestWorkspacePrune(t *testing.T) {
	gw, n, root := setupSync(t, "")
	if feats := gw.Caps["workspace"].(map[string]any)["features"].([]any); len(feats) != 3 || feats[1] != workspacePruneFeature {
		t.Fatalf("features: %v", feats)
	}
	keepID, goneID, busyID := "prj-"+strings.Repeat("aa", 16), "prj-"+strings.Repeat("bb", 16), "prj-"+strings.Repeat("cc", 16)
	leftID := "prj-" + strings.Repeat("dd", 16) // only leftovers of an interrupted first copy
	a := serve(gw, "a.txt", "alpha\n")
	for i, id := range []string{keepID, goneID, busyID} {
		if res := run(t, gw, n, "m"+string(rune('0'+i)), "workspace_materialize", materializeBody(id, 1, a)); res["ok"] != true {
			t.Fatalf("copy %s: %v", id, res)
		}
	}
	// A job workspace, a folder with a prj- name of the wrong form, and leftovers.
	job, err := n.Workspaces.Acquire("")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"prj-short", ".sync-" + goneID + "-0123456789abcdef", ".old-" + leftID + "-0123456789abcdef"} {
		if err := os.MkdirAll(filepath.Join(root, d, "x"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".meta-"+leftID+".json.tmp-0123456789abcdef"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	// busyID is being built or dropped: its sync lock is held.
	release, ok := lockWorkspace(n.Workspaces, busyID)
	if !ok {
		t.Fatal("lock")
	}
	res := run(t, gw, n, "p1", "workspace_prune", map[string]any{"keep": []any{keepID}, "origin": "public"})
	release()
	if res["ok"] != true || res["removed"] != float64(2) || res["kept"] != float64(1) || res["busy"] != float64(1) {
		t.Fatalf("prune: %v", res)
	}
	names := func() []string {
		entries, _ := os.ReadDir(root)
		var out []string
		for _, e := range entries {
			out = append(out, e.Name())
		}
		sort.Strings(out)
		return out
	}
	// Each copy keeps its file history (file_history.go) until the copy goes; the pruned one lost its history too.
	want := []string{".hist-" + busyID + ".jsonl", ".hist-" + keepID + ".jsonl", ".meta-" + busyID + ".json", ".meta-" + keepID + ".json", busyID, job, keepID, "prj-short"}
	sort.Strings(want)
	if got := names(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("after prune:\n got  %v\n want %v", got, want)
	}
	if got, _, err := n.Workspaces.Read(keepID, "a.txt", 100); err != nil || got != "alpha\n" {
		t.Fatalf("kept copy: %q %v", got, err)
	}
	// The busy copy goes on the next prune; an empty list removes every copy.
	if res := run(t, gw, n, "p2", "workspace_prune", map[string]any{"keep": []any{}}); res["ok"] != true || res["removed"] != float64(2) {
		t.Fatalf("second prune: %v", res)
	}
	want = []string{job, "prj-short"}
	sort.Strings(want)
	if got := names(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("after empty keep-list: %v", got)
	}

	// SECURITY: a malformed list deletes nothing (fail safe).
	if res := run(t, gw, n, "m9", "workspace_materialize", materializeBody(keepID, 2, a)); res["ok"] != true {
		t.Fatalf("copy again: %v", res)
	}
	long := make([]any, maxKeepList+1)
	for i := range long {
		long[i] = keepID
	}
	for name, keep := range map[string]any{
		"not a list":   "prj-x",
		"missing":      nil,
		"bad id":       []any{keepID, "../" + goneID},
		"job id":       []any{job},
		"number":       []any{7},
		"upper case":   []any{strings.ToUpper(keepID)},
		"too long":     long,
		"trailing dot": []any{keepID + "."},
	} {
		body := map[string]any{"keep": keep}
		if keep == nil {
			body = map[string]any{}
		}
		if res := run(t, gw, n, "bad-"+name, "workspace_prune", body); syncErrCode(res) != "invalid_argument" {
			t.Errorf("%s: %v", name, res)
		}
	}
	if _, err := os.Stat(filepath.Join(root, keepID, "a.txt")); err != nil {
		t.Fatalf("copy removed by a refused prune: %v", err)
	}
	// The policy gate applies: a PRIVATE node refuses a public prune.
	pgw, pn, proot := setupSync(t, "PRIVATE")
	if err := os.MkdirAll(filepath.Join(proot, goneID), 0o700); err != nil {
		t.Fatal(err)
	}
	if res := run(t, pgw, pn, "pp1", "workspace_prune", map[string]any{"keep": []any{}, "origin": "public"}); syncErrCode(res) != "permission_denied" {
		t.Fatalf("private node, public prune: %v", res)
	}
	if _, err := os.Stat(filepath.Join(proot, goneID)); err != nil {
		t.Fatalf("refused prune removed a copy: %v", err)
	}
	if res := run(t, pgw, pn, "pp2", "workspace_prune", map[string]any{"keep": []any{}, "origin": "owner"}); res["ok"] != true || res["removed"] != float64(1) {
		t.Fatalf("private node, owner prune: %v", res)
	}
}
