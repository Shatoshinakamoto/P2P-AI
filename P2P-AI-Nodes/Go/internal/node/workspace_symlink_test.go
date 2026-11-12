// workspace_symlink_test.go -- workspace search must not follow a symlink out of the workspace (CWE-59).
package node

import (
	"os"
	"path/filepath"
	"testing"
)

// TestWorkspaceSearchSkipsSymlinks: a link inside the workspace to a file outside it is never read by Search.
func TestWorkspaceSearchSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("needle-outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr, err := NewWorkspaceManager(root, DefaultWorkspaceLimits())
	if err != nil {
		t.Fatal(err)
	}
	const ws = "ws-link"
	if _, err := mgr.Acquire(ws); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Write(ws, "inside.txt", []byte("needle-inside"), false, 0); err != nil {
		t.Fatal(err)
	}
	dir, err := mgr.Resolve(ws, ".")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, dir, "link.txt")); err != nil {
		t.Skipf("cannot create a symlink here (Windows without developer mode): %v", err)
	}
	hits, err := mgr.Search(ws, ".", "needle", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0] != "inside.txt" {
		t.Fatalf("search hits = %v, want only inside.txt (the symlink must not be followed)", hits)
	}
}
