package gateway

// commit_tools_test.go -- git_commit, mode checkpoint (commit_tools.go).
// SECURITY coverage: only editors can commit (viewer 403); the call is write class with an approval in runs; the
// message is cleaned of control characters and bounded (CWE-93, CWE-20); nothing to commit and the snapshot limit
// are answered as results, not as silent no-ops; checkpoints chain to the previous one.

import (
	"bytes"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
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

	// Nothing changed yet: a result that says so. The first call keeps the project as a "Starting point" checkpoint.
	r := mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": "nothing"}), 200, "unchanged")
	st := r.json["structured"].(Map)
	if r.json["is_error"] != true || st["committed"] != false || st["reason"] != "nothing_to_commit" {
		t.Fatalf("nothing to commit: %v", r.json)
	}
	pr, _, _ := ae.gw.projects.Get(ownerID, pid)
	if len(pr.Snapshots) != 1 || pr.Snapshots[0].Kind != snapshotKindCheckpoint || pr.Snapshots[0].Label != "Starting point" ||
		pr.Snapshots[0].Version != 1 || pr.Snapshots[0].Prev != "" {
		t.Fatalf("starting point: %+v", pr.Snapshots)
	}
	start := pr.Snapshots[0].ID
	// Only one starting point, however often git_commit is called.
	mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": "nothing"}), 200, "unchanged again")
	if pr, _, _ = ae.gw.projects.Get(ownerID, pid); len(pr.Snapshots) != 1 {
		t.Fatalf("second starting point: %+v", pr.Snapshots)
	}

	m.setTree(func(tree map[string]string) { tree["a.txt"] = "ALPHA\n"; tree["n.txt"] = "new\n" })
	msg := "Fix the parser\x1b[31m\r\n\r\nLonger detail\x07 here."
	r = mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": msg}), 200, "commit")
	st = r.json["structured"].(Map)
	if r.json["is_error"] != false || st["committed"] != true || st["version"] != float64(2) || st["added"] != float64(1) ||
		st["modified"] != float64(1) || st["subject"] != "Fix the parser[31m" || st["prev"] != start || st["patch"] != nil {
		t.Fatalf("checkpoint: %v", r.json)
	}
	first := st["checkpoint_id"].(string)
	pr, _, _ = ae.gw.projects.Get(ownerID, pid)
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

// gitOrSkip returns the git program, or skips the test where git is not installed.
func gitOrSkip(t *testing.T) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git not installed")
	}
	return git
}

// runGit runs git with fixed arguments in dir (test helper; the arguments are the test's own, never input).
func runGit(t *testing.T, git, dir string, stdin []byte, args ...string) string {
	t.Helper()
	cmd := exec.Command(git, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// gitRepo makes a repository holding tree, committed.
func gitRepo(t *testing.T, git string, tree map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	runGit(t, git, dir, nil, "init", "-q")
	for p, c := range tree {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runGit(t, git, dir, nil, "add", "-A")
	runGit(t, git, dir, nil, "commit", "-q", "--allow-empty", "-m", "base")
	return dir
}

// The patch mode: the patch is in the answer and at its URL, `git am` takes it, and the result is the checkpoint.
func TestGitCommitPatch(t *testing.T) {
	git := gitOrSkip(t)
	ae := syncEnv(t, func(c *Config) { c.WorkspaceTools = true })
	owner, _, pid, _, m := deltaProject(t, ae)
	viewer, viewerID := projectKey(t, ae.env)
	outsider, _ := projectKey(t, ae.env)
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{viewerID: "viewer"}}), 200, "members")

	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "ALPHA\n"
		tree["n.txt"] = "no line break at the end"
		tree["empty.txt"] = ""                                                          // an empty new file: mode line only
		tree["big.txt"] = strings.Repeat("0123456789abcde\n", (patchMaxFileBytes/16)+1) // over the inline size
		delete(tree, "b.txt")
	})
	// SECURITY: body lines that git would read as the end of the message or a diff start stay message text (CWE-93).
	msg := "Update files\n\nWhy:\n---\ndiff --git a/x b/x\nFrom nobody\nend."
	r := mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": msg, "mode": "patch"}), 200, "patch")
	st := r.json["structured"].(Map)
	cid, _ := st["checkpoint_id"].(string)
	patch, _ := st["patch"].(string)
	if st["committed"] != true || cid == "" || st["patch_url"] != "/v1/projects/"+pid+"/checkpoints/"+cid+"/patch" || patch == "" {
		t.Fatalf("patch answer: %v", r.json)
	}
	if sk, _ := st["patch_skipped"].([]any); len(sk) != 1 || sk[0] != "big.txt" {
		t.Fatalf("skipped: %v", st["patch_skipped"])
	}
	// The download: viewers may read it, outsiders not; text/plain with nosniff.
	dl := ae.call("GET", "/v1/projects/"+pid+"/checkpoints/"+cid+"/patch", viewer, nil)
	if dl.status != 200 || dl.text != patch || !strings.HasPrefix(dl.h.Get("Content-Type"), "text/plain") ||
		dl.h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("download: %d %v %q", dl.status, dl.h, dl.text)
	}
	mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/checkpoints/"+cid+"/patch", outsider, nil), 404, "outsider")
	mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/checkpoints/"+strings.Repeat("0", 32)+"/patch", owner, nil), 404, "unknown")

	// git am applies it to a repository holding the starting point, with the message as the commit message.
	dir := gitRepo(t, git, map[string]string{"a.txt": "alpha\n", "b.txt": "beta\n", "c/d.txt": "delta\n"})
	runGit(t, git, dir, []byte(patch), "am", "-q")
	if got := runGit(t, git, dir, nil, "log", "-1", "--format=%B"); strings.TrimSpace(got) != strings.TrimSpace(
		"Update files\n\nWhy:\n ---\n diff --git a/x b/x\n From nobody\nend.\n\nP2P-AI checkpoint "+cid+", project version 2.\n"+
			"Not included (binary, too large or too many changes; take them from the checkpoint):\n  big.txt") {
		t.Fatalf("commit message:\n%s", got)
	}
	for p, want := range map[string]string{"a.txt": "ALPHA\n", "n.txt": "no line break at the end", "c/d.txt": "delta\n", "empty.txt": ""} {
		if b, err := os.ReadFile(filepath.Join(dir, p)); err != nil || string(b) != want {
			t.Fatalf("%s after am: %q %v", p, b, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "b.txt")); !os.IsNotExist(err) {
		t.Fatalf("b.txt not deleted: %v", err)
	}

	// The previous checkpoint deleted: the patch would be wrong, so it is refused.
	pr, _, _ := ae.gw.projects.Get(viewerID, pid)
	mustStatus(t, ae.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+pr.Snapshots[0].ID, owner, nil), 200, "delete start")
	mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/checkpoints/"+cid+"/patch", owner, nil), 409, "no prev")
}

// The line diff against git itself: random edits, the hunks applied by `git apply`, give the new file exactly.
func TestPatchHunksApplyWithGit(t *testing.T) {
	git := gitOrSkip(t)
	rng := rand.New(rand.NewSource(7))
	words := []string{"a", "b", "c", "d", "", "e"}
	gen := func(n int) string {
		var sb strings.Builder
		for i := 0; i < n; i++ {
			sb.WriteString(words[rng.Intn(len(words))] + "\n")
		}
		s := sb.String()
		if rng.Intn(4) == 0 && s != "" {
			s = strings.TrimSuffix(s, "\n") // no line break at the end
		}
		return s
	}
	split := func(s string) []string {
		if s == "" {
			return []string{}
		}
		l := strings.Split(strings.TrimSuffix(s, "\n"), "\n")
		if !strings.HasSuffix(s, "\n") {
			l[len(l)-1] += noNewline
		}
		return l
	}
	for i := 0; i < 150; i++ {
		before, after := gen(rng.Intn(25)), gen(rng.Intn(25))
		if before == after || before == "" || after == "" {
			continue
		}
		a, b := split(before), split(after)
		ops := diffOps(a, b, patchMaxEdits)
		if ops == nil {
			t.Fatalf("case %d: no diff", i)
		}
		var sb strings.Builder
		sb.WriteString("diff --git a/f b/f\n--- a/f\n+++ b/f\n")
		unifiedHunks(&sb, a, b, ops)
		dir := gitRepo(t, git, map[string]string{"f": before})
		runGit(t, git, dir, []byte(sb.String()), "apply", "-")
		if got, _ := os.ReadFile(filepath.Join(dir, "f")); string(got) != after {
			t.Fatalf("case %d:\nbefore %q\nafter %q\ngot %q\npatch:\n%s", i, before, after, got, sb.String())
		}
	}
	// More edits than allowed: no diff (the file is listed instead).
	if diffOps([]string{"a", "b", "c"}, []string{"x", "y", "z"}, 2) != nil {
		t.Fatal("edit bound not enforced")
	}
}

// The local mode: the checkpoint waits for the person's app; only an editor reports, once, with checked fields.
func TestGitCommitLocal(t *testing.T) {
	ae := syncEnv(t, func(c *Config) { c.WorkspaceTools = true })
	owner, _, pid, _, m := deltaProject(t, ae)
	viewer, viewerID := projectKey(t, ae.env)
	outsider, _ := projectKey(t, ae.env)
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{viewerID: "viewer"}}), 200, "members")

	m.setTree(func(tree map[string]string) { tree["a.txt"] = "ALPHA\n" })
	r := mustStatus(t, commitCall(t, ae, owner, pid, Map{"message": "Local one", "mode": "local"}), 200, "local")
	st := r.json["structured"].(Map)
	cid, _ := st["checkpoint_id"].(string)
	if st["committed"] != true || st["local"] != "pending" || st["patch"] == nil {
		t.Fatalf("local answer: %v", r.json)
	}
	base := "/v1/projects/" + pid + "/checkpoints"
	// The app's list: pending only, with the patch link; the starting point is not pending.
	l := mustStatus(t, ae.call("GET", base+"?local=pending", viewer, nil), 200, "pending")
	data := l.json["data"].([]any)
	if len(data) != 1 || data[0].(Map)["id"] != cid || data[0].(Map)["patch_url"] != base+"/"+cid+"/patch" ||
		data[0].(Map)["local"].(Map)["state"] != "pending" {
		t.Fatalf("pending list: %v", l.json)
	}
	if all := mustStatus(t, ae.call("GET", base, viewer, nil), 200, "all"); len(all.json["data"].([]any)) != 2 {
		t.Fatalf("all checkpoints: %v", all.json)
	}
	mustStatus(t, ae.call("GET", base+"?local=bogus", viewer, nil), 400, "bad filter")
	mustStatus(t, ae.call("GET", base, outsider, nil), 404, "outsider list")

	sha := strings.Repeat("ab", 20)
	report := base + "/" + cid + "/local"
	// SECURITY: viewers and outsiders cannot report; bad fields are refused (CWE-20).
	mustStatus(t, ae.call("POST", report, viewer, Map{"state": "committed", "commit": sha}), 403, "viewer report")
	mustStatus(t, ae.call("POST", report, outsider, Map{"state": "committed", "commit": sha}), 404, "outsider report")
	for name, body := range map[string]Map{
		"no state":       {},
		"bad state":      {"state": "pending"},
		"no commit":      {"state": "committed"},
		"short commit":   {"state": "committed", "commit": "abc123"},
		"upper commit":   {"state": "committed", "commit": strings.ToUpper(sha)},
		"commit on fail": {"state": "failed", "commit": sha},
		"long note":      {"state": "failed", "note": strings.Repeat("x", localMaxNote+1)},
		"unknown field":  {"state": "rejected", "run": "rm -rf /"},
	} {
		if r := ae.call("POST", report, owner, body); r.status != 400 {
			t.Errorf("%s: %d %s", name, r.status, r.text)
		}
	}
	mustStatus(t, ae.call("POST", base+"/"+strings.Repeat("0", 32)+"/local", owner, Map{"state": "rejected"}), 404, "unknown")
	// The starting point never waited for a local commit.
	all := mustStatus(t, ae.call("GET", base, viewer, nil), 200, "all").json["data"].([]any)
	start := all[1].(Map)["id"].(string)
	mustStatus(t, ae.call("POST", base+"/"+start+"/local", owner, Map{"state": "rejected"}), 409, "not pending")

	ok := mustStatus(t, ae.call("POST", report, owner, Map{"state": "committed", "commit": sha, "note": "main\x1b[2J ok"}), 200, "report")
	if loc := ok.json["local"].(Map); loc["state"] != "committed" || loc["commit"] != sha || loc["note"] != "main [2J ok" {
		t.Fatalf("report answer: %v", ok.json)
	}
	// Once only: a recorded outcome is not rewritten.
	mustStatus(t, ae.call("POST", report, owner, Map{"state": "rejected"}), 409, "second report")
	if l := mustStatus(t, ae.call("GET", base+"?local=pending", viewer, nil), 200, "pending after"); len(l.json["data"].([]any)) != 0 {
		t.Fatalf("still pending: %v", l.json)
	}
}
