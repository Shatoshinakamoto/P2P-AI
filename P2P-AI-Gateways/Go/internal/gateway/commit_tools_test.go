package gateway

// commit_tools_test.go -- git_commit, mode checkpoint (commit_tools.go).
// SECURITY coverage: only editors can commit (viewer 403); the call is write class with an approval in runs; the
// message is cleaned of control characters and bounded (CWE-93, CWE-20); nothing to commit and the snapshot limit
// are answered as results, not as silent no-ops; checkpoints chain to the previous one.

import (
	"strings"
	"testing"
)

func commitCall(t *testing.T, ae *attachEnv, key, pid string, args Map) resp {
	t.Helper()
	return ae.call("POST", toolPath(pid, "git_commit"), key, Map{"arguments": args})
}

func TestGitCommitCheckpoint(t *testing.T) {
	ae := syncEnv(t, func(c *Config) { c.WorkspaceTools = true })
	owner, ownerID, pid, _, m := deltaProject(t, ae)
	viewer, viewerID := projectKey(t, ae.env)
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{viewerID: "viewer"}}), 200, "members")

	tool := workspaceTools["git_commit"]
	if tool.Kind != toolKindGateway || !tool.Write || toolApproval(tool) != "required" || toolAccessClass(tool) != "write" {
		t.Fatalf("git_commit must be a write tool with an approval: %+v", tool)
	}
	// SECURITY: a viewer cannot save versions.
	if r := commitCall(t, ae, viewer, pid, Map{"message": "x"}); r.status != 403 {
		t.Fatalf("viewer commit = %d %s", r.status, r.text)
	}
	for name, args := range map[string]Map{
		"no message":    {},
		"empty":         {"message": " \n\t "},
		"not text":      {"message": 5.0},
		"too long":      {"message": strings.Repeat("x", commitMaxMessageBytes+1)},
		"unknown mode":  {"message": "x", "mode": "push"},
		"unknown field": {"message": "x", "remote": "origin"},
	} {
		if r := commitCall(t, ae, owner, pid, args); r.status != 400 {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}

	// Nothing changed yet: a result that says so.
	r := mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": "nothing"}), 200, "unchanged")
	st := r.json["structured"].(Map)
	if r.json["is_error"] != true || st["committed"] != false || st["reason"] != "nothing_to_commit" {
		t.Fatalf("nothing to commit: %v", r.json)
	}

	m.setTree(func(tree map[string]string) { tree["a.txt"] = "ALPHA\n"; tree["n.txt"] = "new\n" })
	msg := "Fix the parser\x1b[31m\r\n\r\nLonger detail\x07 here."
	r = mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": msg}), 200, "commit")
	st = r.json["structured"].(Map)
	if r.json["is_error"] != false || st["committed"] != true || st["version"] != float64(2) || st["added"] != float64(1) ||
		st["modified"] != float64(1) || st["subject"] != "Fix the parser[31m" || st["prev"] != nil {
		t.Fatalf("checkpoint: %v", r.json)
	}
	first := st["checkpoint_id"].(string)
	pr, _, _ := ae.gw.projects.Get(ownerID, pid)
	snap := pr.Snapshots[len(pr.Snapshots)-1]
	// SECURITY: escape and bell characters and carriage returns are gone (CWE-93, CWE-150).
	if snap.ID != first || snap.Kind != snapshotKindCheckpoint || snap.Version != 2 || snap.Message != "Fix the parser[31m\n\nLonger detail here." {
		t.Fatalf("stored checkpoint: %+v", snap)
	}
	// The project lists it with its message.
	pj := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/snapshots", viewer, nil), 200, "snapshots")
	if !strings.Contains(pj.text, `"kind":"checkpoint"`) || !strings.Contains(pj.text, "Longer detail here.") {
		t.Fatalf("project view: %s", pj.text)
	}

	// A second checkpoint names the first; the copy was refreshed to version 2 meanwhile.
	if s := waitSync(t, ae, owner, pid); s["state"] != "ready" || s["version"] != float64(2) {
		t.Fatalf("copy after the commit: %v", s)
	}
	m.setTree(func(tree map[string]string) { delete(tree, "b.txt") })
	r = mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": "Remove b", "mode": "checkpoint"}), 200, "second")
	st = r.json["structured"].(Map)
	if st["committed"] != true || st["version"] != float64(3) || st["deleted"] != float64(1) || st["prev"] != first {
		t.Fatalf("second checkpoint: %v", r.json)
	}

	// The snapshot limit: the version is still saved, and the answer says no checkpoint was made.
	if s := waitSync(t, ae, owner, pid); s["state"] != "ready" {
		t.Fatalf("copy: %v", s)
	}
	pr, _, _ = ae.gw.projects.Get(ownerID, pid)
	for i := len(pr.Snapshots); i < maxProjectSnapshots; i++ {
		mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{"label": "s"}), 201, "snapshot")
	}
	m.setTree(func(tree map[string]string) { tree["c/d.txt"] = "DELTA\n" })
	r = mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": "Full"}), 200, "full")
	st = r.json["structured"].(Map)
	if r.json["is_error"] != true || st["reason"] != "snapshot_limit" || st["version"] != float64(4) {
		t.Fatalf("snapshot limit: %v", r.json)
	}
}

// Without node attachment and workspace sync the toolkit is not offered at all (its gate).
func TestGitCommitOffWithoutWorkspaceSync(t *testing.T) {
	e := setup(t, nil)
	if toolkitGates["commit"](e.gw) {
		t.Fatal("the commit toolkit is offered without workspace sync")
	}
}
