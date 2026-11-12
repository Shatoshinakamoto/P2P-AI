package node

// workspace_snapshot_test.go - the snapshot tools of fs-workspace 1.3.0 and workspace_diff (1.4.0)
// through the signed workspace_tool command and the real toolkit (guide
// docs/features/workspace-snapshots.md).
//
// SECURITY: checks that snapshots are kept only for project copies, that a read-only node
// keeps none, and that the store goes away with the copy: on drop, on prune and when a new
// version replaces the tree (NIST SI-12, CWE-459).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// snapTool runs one workspace_tool command and returns the result.
func snapTool(t *testing.T, gw *MockGateway, n *Node, id, ws, tool string, args map[string]any) map[string]any {
	t.Helper()
	return run(t, gw, n, id, "workspace_tool", toolBody(ws, tool, args))
}

func TestWorkspaceSnapshotTools(t *testing.T) {
	gw, n, root := setupTools(t, "", nil)
	ws := "prj-" + strings.Repeat("ab", 16)
	store := filepath.Join(root, snapshotStorePrefix+ws)
	a := serve(gw, "a.txt", "alpha\n")
	res := run(t, gw, n, "m1", "workspace_materialize", materializeBody(ws, 1, a))
	if res["ok"] != true {
		t.Fatalf("copy: %v", res)
	}
	copyDigest, _ := res["manifest_sha256"].(string)

	// A snapshot right after the copy has the copy's manifest digest.
	res = snapTool(t, gw, n, "s1", ws, "workspace_snapshot", map[string]any{"label": "start"})
	snap, _ := res["structured"].(map[string]any)
	id, _ := snap["snapshot_id"].(string)
	if res["ok"] != true || res["is_error"] != false || len(id) != 16 || snap["manifest_sha256"] != copyDigest || copyDigest == "" {
		t.Fatalf("snapshot: %v (copy digest %s)", res, copyDigest)
	}
	if st, err := os.Stat(filepath.Join(store, id, "files", "a.txt")); err != nil || st.Size() != 6 {
		t.Fatalf("stored file: %v", err)
	}

	// Change, add and restore.
	for i, args := range []map[string]any{{"path": "a.txt", "text": "changed"}, {"path": "new.txt", "text": "x"}} {
		if res := snapTool(t, gw, n, "w"+string(rune('0'+i)), ws, "write_file", args); res["is_error"] != false {
			t.Fatalf("write: %v", res)
		}
	}
	// workspace_diff (1.4.0): what changed since the snapshot, with a unified diff; it changes nothing.
	res = snapTool(t, gw, n, "df1", ws, "workspace_diff", map[string]any{})
	diff, _ := res["structured"].(map[string]any)
	if res["is_error"] != false || diff["snapshot_id"] != id || diff["modified"] != float64(1) || diff["added"] != float64(1) || diff["deleted"] != float64(0) {
		t.Fatalf("diff: %v", res)
	}
	if f, _ := diff["files"].([]any)[0].(map[string]any); f["path"] != "a.txt" ||
		f["diff"] != "--- a/a.txt\n+++ b/a.txt\n@@ -1,1 +1,1 @@\n-alpha\n+changed\n\\ No newline at end of file\n" {
		t.Fatalf("diff entry: %v", f)
	}
	// SECURITY: path arguments are checked by the node before the toolkit sees them (CWE-22).
	if res := snapTool(t, gw, n, "df2", ws, "workspace_diff", map[string]any{"path": "../x"}); res["ok"] != false {
		t.Fatalf("diff with a traversal path: %v", res)
	}
	res = snapTool(t, gw, n, "r1", ws, "workspace_restore", map[string]any{"snapshot_id": id})
	back, _ := res["structured"].(map[string]any)
	if res["is_error"] != false || back["restored"] != float64(1) || back["removed"] != float64(1) || back["manifest_sha256"] != copyDigest {
		t.Fatalf("restore: %v", res)
	}
	if b, err := os.ReadFile(filepath.Join(root, ws, "a.txt")); err != nil || string(b) != "alpha\n" {
		t.Fatalf("a.txt after restore: %q %v", b, err)
	}
	if _, err := os.Lstat(filepath.Join(root, ws, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("new.txt should be gone: %v", err)
	}
	// The copy is as it was synced, so there is nothing to collect.
	if res := run(t, gw, n, "d1", "workspace_delta", deltaBody(ws, 1, a)); res["ok"] != true || len(res["changes"].([]any)) != 0 {
		t.Fatalf("delta after restore: %v", res)
	}

	// SECURITY: a job workspace (not a project copy) keeps no snapshots.
	if err := os.MkdirAll(filepath.Join(root, "ws1"), 0o700); err != nil {
		t.Fatal(err)
	}
	for i, tool := range []string{"workspace_snapshot", "workspace_snapshots", "workspace_diff"} {
		if res := snapTool(t, gw, n, "j"+string(rune('0'+i)), "ws1", tool, map[string]any{}); res["ok"] != false || syncErrCode(res) != "failed_precondition" {
			t.Fatalf("%s on a job workspace: %v", tool, res)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, snapshotStorePrefix+"ws1")); !os.IsNotExist(err) {
		t.Fatalf("a store was made for a job workspace: %v", err)
	}

	// A new version replaces the tree: its snapshots go.
	b := serve(gw, "a.txt", "beta\n")
	if res := run(t, gw, n, "m2", "workspace_materialize", materializeBody(ws, 2, b)); res["ok"] != true {
		t.Fatalf("copy v2: %v", res)
	}
	if _, err := os.Lstat(store); !os.IsNotExist(err) {
		t.Fatalf("store after a new version: %v", err)
	}
	res = snapTool(t, gw, n, "l1", ws, "workspace_snapshots", map[string]any{})
	if list, _ := res["structured"].(map[string]any); res["is_error"] != false || len(list["snapshots"].([]any)) != 0 {
		t.Fatalf("list after a new version: %v", res)
	}

	// Drop removes the store with the copy.
	if res := snapTool(t, gw, n, "s2", ws, "workspace_snapshot", map[string]any{}); res["is_error"] != false {
		t.Fatalf("snapshot 2: %v", res)
	}
	if res := run(t, gw, n, "x1", "workspace_drop", map[string]any{"workspace_id": ws, "origin": "public"}); res["ok"] != true {
		t.Fatalf("drop: %v", res)
	}
	if left := hidden(t, root); len(left) != 0 {
		t.Fatalf("left after drop: %v", left)
	}

	// Prune removes a store whose copy is not kept, even when only the store is left.
	gone := "prj-" + strings.Repeat("ef", 16)
	if err := os.MkdirAll(filepath.Join(root, snapshotStorePrefix+gone, "0123456789abcdef", "files"), 0o700); err != nil {
		t.Fatal(err)
	}
	if res := run(t, gw, n, "p1", "workspace_prune", map[string]any{"keep": []any{}, "origin": "public"}); res["ok"] != true || res["removed"] != float64(1) {
		t.Fatalf("prune: %v", res)
	}
	if left := hidden(t, root); len(left) != 0 {
		t.Fatalf("left after prune: %v", left)
	}
}

func TestWorkspaceSnapshotReadOnlyNode(t *testing.T) {
	gw, n, root := setupTools(t, "", map[string]any{"read_only": true})
	ws := "prj-" + strings.Repeat("12", 16)
	a := serve(gw, "a.txt", "alpha\n")
	if res := run(t, gw, n, "m1", "workspace_materialize", materializeBody(ws, 1, a)); res["ok"] != true {
		t.Fatalf("copy: %v", res)
	}
	for i, tool := range []string{"workspace_snapshot", "workspace_restore", "workspace_snapshot_drop"} {
		args := map[string]any{}
		if tool == "workspace_restore" {
			args["snapshot_id"] = "0123456789abcdef"
		}
		if res := snapTool(t, gw, n, "ro"+string(rune('0'+i)), ws, tool, args); res["ok"] != false || syncErrCode(res) != "permission_denied" {
			t.Fatalf("%s on a read-only node: %v", tool, res)
		}
	}
	if res := snapTool(t, gw, n, "ro9", ws, "workspace_snapshots", map[string]any{}); res["is_error"] != false {
		t.Fatalf("list on a read-only node: %v", res)
	}
	// workspace_diff reads only: allowed on a read-only node, where there is no snapshot to compare with.
	if res := snapTool(t, gw, n, "ro8", ws, "workspace_diff", map[string]any{}); res["ok"] != true || res["is_error"] != true {
		t.Fatalf("diff on a read-only node: %v", res)
	}
	if left := hidden(t, root); len(left) != 1 || !strings.HasPrefix(left[0], ".meta-") {
		t.Fatalf("hidden entries: %v", left)
	}
}
