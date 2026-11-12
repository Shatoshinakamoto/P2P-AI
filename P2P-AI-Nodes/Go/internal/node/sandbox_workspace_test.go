//go:build !windows

package node

// sandbox_workspace_test.go -- run_job.workspace: snapshots of a project copy sent to the sandbox
// runner (sandbox_workspace.go).
//
// The tests check that the node advertises the feature only with workspace sync on, sends every
// regular file of the named copy in path order with its exact content next to the unchanged
// envelope, and refuses (with fixed codes, before the runner is used) bad ids and limits, a node
// without workspace sync, a missing or busy copy, links, copies over the signed bounds and names
// the runner would refuse.

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// wsCopyID is a workspace-sync copy id.
var wsCopyID = "prj-" + strings.Repeat("c", 32)

// wsJob is a run_job on a snapshot of copy id with the given signed bounds.
func wsJob(cid, id string, maxFiles, maxBytes any) map[string]any {
	c := runJob(cid, "public")
	sub(c, "run_job")["workspace"] = map[string]any{"workspace_id": id, "max_files": maxFiles, "max_bytes": maxBytes}
	return c
}

// withCopy gives n a workspace manager and a copy wsCopyID holding files (path -> content).
func withCopy(t *testing.T, n *Node, files map[string]string) string {
	t.Helper()
	wm, err := NewWorkspaceManager(t.TempDir(), DefaultWorkspaceLimits())
	if err != nil {
		t.Fatal(err)
	}
	n.Workspaces = wm
	root := filepath.Join(wm.rootPath, wsCopyID)
	for p, c := range files {
		dst := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	return root
}

// sendAndWait queues c, runs one cycle and returns the command's result.
func sendAndWait(t *testing.T, gw *MockGateway, n *Node, c map[string]any) map[string]any {
	t.Helper()
	gw.Send(c, EnvOpts{})
	cycle(t, n)
	id := str(c, "command_id")
	waitFor(t, func() bool { return gw.Result(id) != nil })
	return gw.Result(id)
}

func TestRunJobWorkspaceSnapshotIsSent(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	// Without a workspace manager the node does not offer snapshots.
	n.Workspaces = nil
	cycle(t, n)
	if nf, _ := sub(gw.Caps, "sandbox")["node_features"].([]any); len(nf) != 2 || nf[1] != sessionsFeature {
		t.Fatalf("node_features without workspace sync = %v", nf)
	}
	files := map[string]string{"README.md": "# notes\n", "src/main.py": "print('hi')\n", ".git/HEAD": "ref: refs/heads/main\n", "empty": ""}
	withCopy(t, n, files)
	if nf, _ := sub(n.Capabilities(), "sandbox")["node_features"].([]string); len(nf) != 3 || nf[1] != runWorkspaceFeature {
		t.Fatalf("node_features = %v", nf)
	}
	c := wsJob("ws1", wsCopyID, 16, 4096)
	if r := sendAndWait(t, gw, n, c); r["ok"] != true {
		t.Fatalf("result = %v", r)
	}
	f.mu.Lock()
	got, envs := f.workspace, f.envelopes
	f.mu.Unlock()
	if len(got) != 1 || len(envs) != 1 {
		t.Fatalf("runner saw %d requests", len(got))
	}
	// The signed payload reaches the runner unchanged, workspace field included.
	var payload map[string]any
	raw, err := base64.StdEncoding.DecodeString(str(envs[0], "payload_b64"))
	if err != nil || json.Unmarshal(raw, &payload) != nil {
		t.Fatalf("forwarded envelope = %v", envs[0])
	}
	if w := sub(sub(payload, "run_job"), "workspace"); str(w, "workspace_id") != wsCopyID {
		t.Fatalf("forwarded payload = %v", payload)
	}
	list, _ := got[0].([]any)
	wantOrder := []string{".git/HEAD", "README.md", "empty", "src/main.py"}
	if len(list) != len(wantOrder) {
		t.Fatalf("workspace_files = %v", got[0])
	}
	for i, x := range list {
		e, _ := x.(map[string]any)
		data, err := base64.StdEncoding.DecodeString(str(e, "data"))
		if str(e, "path") != wantOrder[i] || err != nil || string(data) != files[wantOrder[i]] {
			t.Fatalf("workspace_files[%d] = %v", i, e)
		}
	}
	// An empty copy is sent as an empty list, not left out.
	for p := range files {
		_ = os.Remove(filepath.Join(n.Workspaces.rootPath, wsCopyID, filepath.FromSlash(p)))
	}
	_ = os.RemoveAll(filepath.Join(n.Workspaces.rootPath, wsCopyID, ".git"))
	_ = os.RemoveAll(filepath.Join(n.Workspaces.rootPath, wsCopyID, "src"))
	if r := sendAndWait(t, gw, n, wsJob("ws2", wsCopyID, 16, 4096)); r["ok"] != true {
		t.Fatalf("empty copy: %v", r)
	}
	f.mu.Lock()
	last := f.workspace[len(f.workspace)-1]
	f.mu.Unlock()
	if l, isList := last.([]any); !isList || len(l) != 0 {
		t.Fatalf("empty copy sent as %v", last)
	}
}

func TestRunJobWorkspaceRefusedBeforeTheRunner(t *testing.T) {
	gw, _, n := setup(t)
	f := &fakeRunner{}
	n.Cfg.SandboxSocket = startRunner(t, f)
	// No workspace manager on this node.
	n.Workspaces = nil
	if r := sendAndWait(t, gw, n, wsJob("n1", wsCopyID, 4, 4096)); errCode(r) != "failed_precondition" {
		t.Fatalf("no workspace sync: %v", r)
	}
	root := withCopy(t, n, map[string]string{"a.txt": "alpha", "b.txt": "bravo"})
	cases := []struct {
		name, code string
		cmd        map[string]any
	}{
		{"traversal id", "invalid_argument", wsJob("x1", "../etc", 4, 4096)},
		{"node folder id", "invalid_argument", wsJob("x2", ".meta-"+wsCopyID, 4, 4096)},
		{"other folder id", "invalid_argument", wsJob("x3", "my-workspace", 4, 4096)},
		{"zero files", "invalid_argument", wsJob("x4", wsCopyID, 0, 4096)},
		{"fraction", "invalid_argument", wsJob("x5", wsCopyID, 1.5, 4096)},
		{"too many bytes", "invalid_argument", wsJob("x6", wsCopyID, 4, maxRunWorkspaceBytes+1)},
		{"limits missing", "invalid_argument", wsJob("x7", wsCopyID, nil, nil)},
		{"no such copy", "not_found", wsJob("x8", "prj-"+strings.Repeat("d", 32), 4, 4096)},
		{"over the count", "resource_exhausted", wsJob("x9", wsCopyID, 1, 4096)},
		{"over the bytes", "resource_exhausted", wsJob("x10", wsCopyID, 4, 9)},
	}
	for _, c := range cases {
		if r := sendAndWait(t, gw, n, c.cmd); r["ok"] != false || errCode(r) != c.code {
			t.Errorf("%s: result = %v", c.name, r)
		}
	}
	notObject := runJob("x11", "public")
	sub(notObject, "run_job")["workspace"] = "prj"
	if r := sendAndWait(t, gw, n, notObject); errCode(r) != "invalid_argument" {
		t.Errorf("not an object: %v", r)
	}
	// A busy copy (a sync, delta or tool call holds its lock).
	release, ok := lockWorkspace(n.Workspaces, wsCopyID)
	if !ok {
		t.Fatal("lock")
	}
	if r := sendAndWait(t, gw, n, wsJob("x12", wsCopyID, 4, 4096)); errCode(r) != "aborted" {
		t.Errorf("busy copy: %v", r)
	}
	release()
	// A name the runner refuses, and a link (never followed).
	if err := os.WriteFile(filepath.Join(root, "café.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := sendAndWait(t, gw, n, wsJob("x13", wsCopyID, 8, 4096)); errCode(r) != "failed_precondition" {
		t.Errorf("non-ASCII name: %v", r)
	}
	_ = os.Remove(filepath.Join(root, "café.txt"))
	if err := os.Symlink("/etc/passwd", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if r := sendAndWait(t, gw, n, wsJob("x14", wsCopyID, 8, 4096)); errCode(r) != "failed_precondition" {
		t.Errorf("link: %v", r)
	}
	_ = os.Remove(filepath.Join(root, "link"))
	if len(f.got()) != 0 {
		t.Fatal("a refused job reached the runner")
	}
	// The node is not left busy by the refusals.
	if r := sendAndWait(t, gw, n, wsJob("x15", wsCopyID, 8, 4096)); r["ok"] != true {
		t.Fatalf("after refusals: %v", r)
	}
}

func TestSandboxPathRuleMatchesTheRunner(t *testing.T) {
	for p, want := range map[string]bool{"a.txt": true, ".git/HEAD": true, "src/x y/(1).py": true, "a/../b": false, "./a": false,
		"café": false, "a:b": false, "a\\b": false, strings.Repeat("a/", 32) + "a": false, strings.Repeat("x", 256): false} {
		if sandboxPathOK(p) != want {
			t.Errorf("%q: want %v", p, want)
		}
	}
}
