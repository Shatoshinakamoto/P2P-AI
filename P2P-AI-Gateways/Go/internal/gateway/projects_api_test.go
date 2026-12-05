// projects_api_test.go covers projects, workspace manifests, snapshots, project exports and
// sessions over HTTP, plus the store and the portable-name checks they rely on. The hostile
// cases: keys that are not members, members acting above their role, unsafe and colliding
// paths (traversal, Windows device names, case and Unicode look-alikes), stale versions,
// another key's or a quarantined file, quota exhaustion, tampered snapshot files and corrupt
// project files.
package gateway

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// projectKey creates a user key and returns its secret and its id.
func projectKey(t *testing.T, e *env) (secret, id string) {
	t.Helper()
	r := e.call("POST", "/v1/admin/keys", adminKey, Map{"name": "member"})
	if r.status != 201 {
		t.Fatalf("create key: %d %s", r.status, r.text)
	}
	return r.json["key"].(string), r.json["id"].(string)
}

// newProject creates a project and returns its id.
func newProject(t *testing.T, e *env, key, name string) string {
	t.Helper()
	r := e.call("POST", "/v1/projects", key, Map{"name": name})
	if r.status != 201 || r.json["role"] != "owner" || r.json["version"] != float64(0) {
		t.Fatalf("create project: %d %s", r.status, r.text)
	}
	return r.json["id"].(string)
}

// commitTo posts one commit with the given changes.
func commitTo(e *env, key, pid string, base int, changes ...Map) resp {
	list := make([]any, len(changes))
	for i, c := range changes {
		list[i] = c
	}
	return e.call("POST", "/v1/projects/"+pid+"/workspace/commit", key, Map{"base_version": base, "changes": list})
}

// mustStatus fails the test unless r has the wanted status.
func mustStatus(t *testing.T, r resp, want int, what string) resp {
	t.Helper()
	if r.status != want {
		t.Fatalf("%s: got %d want %d: %s", what, r.status, want, r.text)
	}
	return r
}

// liveProject reads the project straight from the store (as its owner).
func liveProject(t *testing.T, e *env, ownerID, pid string) *Project {
	t.Helper()
	p, _, err := e.gw.projects.Get(ownerID, pid)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// recordExists reports whether the project still stores record id.
func recordExists(e *env, pid, id string) bool {
	_, err := e.gw.AttachmentStore.Get(projectOwnerPrefix+pid, id)
	return err == nil
}

func TestProjectRolesAndAccess(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	ed, edID := projectKey(t, e)
	vw, vwID := projectKey(t, e)
	out, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "Demo")

	// A key that is not a member cannot tell the project exists (OWASP API1).
	for _, sub := range []string{"", "/workspace", "/workspace/files", "/snapshots", "/sessions", "/workspace/files/a.txt"} {
		mustStatus(t, e.call("GET", "/v1/projects/"+pid+sub, out, nil), 404, "outsider GET "+sub)
	}
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, out, Map{"name": "x"}), 404, "outsider PATCH")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid, out, nil), 404, "outsider DELETE")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", out, Map{}), 404, "outsider snapshot")
	if r := e.call("GET", "/v1/projects", out, nil); len(r.json["data"].([]any)) != 0 {
		t.Fatalf("outsider list: %s", r.text)
	}
	mustStatus(t, e.call("GET", "/v1/projects/"+pid, "", nil), 401, "no key")

	// Only real user keys can be members, with a member role.
	for name, m := range map[string]Map{
		"admin key":     {"admin-root": "viewer"},
		"self":          {ownerID: "viewer"},
		"unknown key":   {"k0000000000": "viewer"},
		"owner role":    {edID: "owner"},
		"unknown role":  {edID: "admin"},
		"pseudo-owner":  {projectOwnerPrefix + pid: "viewer"},
		"role not text": {edID: 1},
	} {
		mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": m}), 400, "members "+name)
	}
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": []any{edID}}), 400, "members not an object")
	r := mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{edID: "editor", vwID: "viewer"}}), 200, "add members")
	if mm := r.json["members"].(map[string]any); mm[edID] != "editor" || mm[vwID] != "viewer" {
		t.Fatalf("members: %v", r.json["members"])
	}

	// Members see their role; only the owner sees the member list.
	r = mustStatus(t, e.call("GET", "/v1/projects/"+pid, vw, nil), 200, "viewer GET")
	if r.json["role"] != "viewer" || r.json["members"] != nil {
		t.Fatalf("viewer view: %s", r.text)
	}
	if r = e.call("GET", "/v1/projects/"+pid, ed, nil); r.json["role"] != "editor" || r.json["members"] != nil {
		t.Fatalf("editor view: %s", r.text)
	}
	if r = e.call("GET", "/v1/projects", vw, nil); len(r.json["data"].([]any)) != 1 {
		t.Fatalf("viewer list: %s", r.text)
	}

	// A viewer cannot change anything; an editor cannot change settings or delete.
	vf := simpleUpload(t, e, vw, "v.txt", []byte("viewer file\n"))
	mustStatus(t, commitTo(e, vw, pid, 0, Map{"path": "v.txt", "file_id": vf}), 403, "viewer commit")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", vw, Map{}), 403, "viewer snapshot")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/sessions", vw, Map{}), 403, "viewer session")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, ed, Map{"name": "taken over"}), 403, "editor PATCH")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, ed, Map{"members": Map{vwID: "editor"}}), 403, "editor members")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid, ed, nil), 403, "editor DELETE")

	// An editor commits its own files, never another key's.
	ef := simpleUpload(t, e, ed, "e.txt", []byte("editor file\n"))
	if r = mustStatus(t, commitTo(e, ed, pid, 0, Map{"path": "e.txt", "file_id": ef}), 200, "editor commit"); r.json["version"] != float64(1) {
		t.Fatalf("version: %s", r.text)
	}
	mustStatus(t, commitTo(e, ed, pid, 1, Map{"path": "x.txt", "file_id": vf}), 404, "commit another key's file")

	// Workspace records belong to the project, not to any key: /v1/files cannot reach them.
	rec := liveProject(t, e, ownerID, pid).Files["e.txt"].FileID
	for _, k := range []string{owner, ed} {
		mustStatus(t, e.call("GET", "/v1/files/"+rec, k, nil), 404, "workspace record via /v1/files")
		mustStatus(t, e.call("DELETE", "/v1/files/"+rec, k, nil), 404, "workspace record delete via /v1/files")
	}
	if strings.Contains(e.call("GET", "/v1/projects/"+pid+"/workspace/files", ed, nil).text, rec) {
		t.Fatal("manifest listing exposes record ids")
	}

	// Removing a member takes access away at once.
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{vwID: nil}}), 200, "remove viewer")
	mustStatus(t, e.call("GET", "/v1/projects/"+pid, vw, nil), 404, "removed member GET")

	// Name changes are validated like creation.
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"name": "  "}), 400, "empty name")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"name": "bad\x1bname"}), 400, "control character")
	if r = e.call("PATCH", "/v1/projects/"+pid, owner, Map{"name": "Renamed", "description": "d"}); r.json["name"] != "Renamed" {
		t.Fatalf("rename: %s", r.text)
	}
}

func TestProjectCreateValidation(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	k, _ := projectKey(t, e)
	for name, body := range map[string]Map{
		"no name":         {},
		"blank name":      {"name": " "},
		"name not text":   {"name": 5},
		"long name":       {"name": strings.Repeat("n", maxProjectNameBytes+1)},
		"control char":    {"name": "a\x00b"},
		"long desc":       {"name": "ok", "description": strings.Repeat("d", maxProjectDescBytes+1)},
		"desc not string": {"name": "ok", "description": []any{}},
	} {
		mustStatus(t, e.call("POST", "/v1/projects", k, body), 400, name)
	}
	for i := 0; i < maxProjectsPerKey; i++ {
		mustStatus(t, e.call("POST", "/v1/projects", k, Map{"name": fmt.Sprintf("p%d", i)}), 201, "create")
	}
	mustStatus(t, e.call("POST", "/v1/projects", k, Map{"name": "one too many"}), 409, "project cap")
	mustStatus(t, e.call("PUT", "/v1/projects", k, Map{}), 405, "method")
}

func TestWorkspacePathsAndCommits(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "Paths")
	a := simpleUpload(t, e, owner, "a.txt", []byte("alpha\n"))
	b := simpleUpload(t, e, owner, "b.txt", []byte("bravo\n"))

	bad := []string{"", "/abs.txt", "../x.txt", "a/../b.txt", "a/./b.txt", "./a.txt", "a//b.txt", "a/", `a\b.txt`,
		"c:x.txt", "CON.txt", "nul.tar.gz", "CON .txt", "docs/aux", "com¹.txt", "lpt0.log", "trailing.", "trailing ",
		" lead.txt", "dir /x.txt", "tab\t.txt", "nl\n.txt", "nul\x00.txt", "rtl\u202etxt.exe", "zw\u200b.txt",
		"é.txt", "Kelvin.txt", "Å.txt", "가.txt", "豈.txt", "semi;colon.txt", "star*.txt",
		"q?.txt", "pipe|.txt", "lt<.txt", `quote".txt`, "\xff.txt", strings.Repeat("a/", maxWorkspacePathDepth) + "x.txt",
		strings.Repeat("x", 256) + ".txt", strings.Repeat("abcdefg/", 64) + "x.txt"}
	for _, p := range bad {
		mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": p, "file_id": a}), 400, fmt.Sprintf("path %q", p))
	}
	if liveProject(t, e, ownerID, pid).Version != 0 || len(e.gw.AttachmentStore.List(projectOwnerPrefix+pid)) != 0 {
		t.Fatal("a refused commit changed the project")
	}

	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "docs/Readme.md", "file_id": a}), 200, "first commit")
	// Two changes to one path, compared as file systems compare names.
	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "x.txt", "file_id": a}, Map{"path": "X.TXT", "file_id": b}), 400, "same path twice")
	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "ſ.txt", "file_id": a}, Map{"path": "s.txt", "file_id": b}), 400, "long s twice")
	// Collisions with files already in the workspace.
	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "docs/README.md", "file_id": b}), 400, "case collision")
	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "s.txt", "file_id": b}), 200, "s.txt")
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "ſ.txt", "file_id": a}), 400, "fold collision")
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "docs/Readme.md/inner.txt", "file_id": a}), 400, "file used as directory")
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "S.TXT/inner.txt", "file_id": a}), 400, "folded file used as directory")
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "DOCS", "file_id": a}), 400, "directory used as file")
	// Stale versions never overwrite.
	r := mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "late.txt", "file_id": a}), 409, "stale base")
	if r.json["error"].(map[string]any)["type"] != "version_conflict" {
		t.Fatalf("conflict type: %s", r.text)
	}

	// Malformed commit requests.
	for name, body := range map[string]Map{
		"base as text":     {"base_version": "2", "changes": []any{Map{"path": "y.txt", "file_id": a}}},
		"fractional base":  {"base_version": 1.5, "changes": []any{Map{"path": "y.txt", "file_id": a}}},
		"negative base":    {"base_version": -1, "changes": []any{Map{"path": "y.txt", "file_id": a}}},
		"no changes":       {"base_version": 2, "changes": []any{}},
		"changes not list": {"base_version": 2, "changes": Map{"path": "y.txt"}},
		"change not obj":   {"base_version": 2, "changes": []any{"y.txt"}},
		"nothing to do":    {"base_version": 2, "changes": []any{Map{"path": "y.txt"}}},
		"file and delete":  {"base_version": 2, "changes": []any{Map{"path": "y.txt", "file_id": a, "delete": true}}},
		"file and copy":    {"base_version": 2, "changes": []any{Map{"path": "y.txt", "file_id": a, "copy_from": "s.txt"}}},
		"bad file id":      {"base_version": 2, "changes": []any{Map{"path": "y.txt", "file_id": "../" + a}}},
		"bad copy_from":    {"base_version": 2, "changes": []any{Map{"path": "y.txt", "copy_from": "../s.txt"}}},
		"delete false":     {"base_version": 2, "changes": []any{Map{"path": "s.txt", "delete": false}}},
	} {
		mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/workspace/commit", owner, body), 400, name)
	}
	many := make([]Map, maxChangesPerCommit+1)
	for i := range many {
		many[i] = Map{"path": fmt.Sprintf("f%d.txt", i), "file_id": a}
	}
	mustStatus(t, commitTo(e, owner, pid, 2, many...), 400, "too many changes")
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "nope.txt", "delete": true}), 400, "delete a missing path")
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "y.txt", "copy_from": "nope.txt"}), 400, "copy from a missing path")
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "y.txt", "file_id": "0123456789abcdef0123456789abcdef"}), 404, "unknown file")

	// A move is a copy_from plus a delete; the shared record survives garbage collection.
	sRec := liveProject(t, e, ownerID, pid).Files["s.txt"].FileID
	mustStatus(t, commitTo(e, owner, pid, 2, Map{"path": "s.txt", "delete": true}, Map{"path": "notes/alpha.txt", "copy_from": "s.txt"}), 200, "move")
	r = e.call("GET", "/v1/projects/"+pid+"/workspace/files", owner, nil)
	var paths []string
	for _, d := range r.json["data"].([]any) {
		paths = append(paths, d.(map[string]any)["path"].(string))
	}
	if strings.Join(paths, ",") != "docs/Readme.md,notes/alpha.txt" || r.json["version"] != float64(3) {
		t.Fatalf("after move: %s", r.text)
	}
	if !recordExists(e, pid, sRec) || len(e.gw.AttachmentStore.List(projectOwnerPrefix+pid)) != 2 {
		t.Fatal("move lost or duplicated a record")
	}
	if r = e.call("GET", "/v1/projects/"+pid+"/workspace/files?prefix=notes/", owner, nil); len(r.json["data"].([]any)) != 1 {
		t.Fatalf("prefix filter: %s", r.text)
	}

	// Content and metadata.
	dl := mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/workspace/files/notes/alpha.txt?download=1", owner, nil), 200, "download")
	if dl.text != "bravo\n" || dl.h.Get("Content-Security-Policy") == "" || !strings.HasPrefix(dl.h.Get("Content-Disposition"), "attachment") {
		t.Fatalf("download: %q %v", dl.text, dl.h)
	}
	if h := e.call("HEAD", "/v1/projects/"+pid+"/workspace/files/notes/alpha.txt", owner, nil); h.status != 200 || h.h.Get("ETag") != `"`+sha256Hex([]byte("bravo\n"))+`"` {
		t.Fatalf("HEAD: %d %v", h.status, h.h)
	}
	meta := mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/workspace/files/docs/Readme.md", owner, nil), 200, "metadata")
	if meta.json["sha256"] != sha256Hex([]byte("alpha\n")) || meta.json["version"] != float64(3) || meta.json["updated_by"] != ownerID {
		t.Fatalf("metadata: %s", meta.text)
	}
	mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/workspace/files/missing.txt", owner, nil), 404, "missing file")
	mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/workspace/files/CON.txt", owner, nil), 400, "invalid path")

	// Replacing a file collects the old record (no snapshot holds it).
	old := liveProject(t, e, ownerID, pid).Files["docs/Readme.md"].FileID
	mustStatus(t, commitTo(e, owner, pid, 3, Map{"path": "docs/Readme.md", "file_id": b}), 200, "replace")
	if recordExists(e, pid, old) {
		t.Fatal("replaced record not collected")
	}
	if ws := e.call("GET", "/v1/projects/"+pid+"/workspace", owner, nil); ws.json["file_count"] != float64(2) || ws.json["version"] != float64(4) {
		t.Fatalf("workspace summary: %s", ws.text)
	}
}

func TestWorkspaceCommitRefusesQuarantinedFile(t *testing.T) {
	// Nothing listens on port 1, so every scan fails and files stay quarantined (fail closed).
	e, _ := uploadTestEnv(t, func(c *Config) { c.ScanClamdAddr = "tcp:127.0.0.1:1" })
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "Scan")
	fid := simpleUpload(t, e, owner, "q.txt", []byte("not scanned yet\n"))
	r := mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "q.txt", "file_id": fid}), 409, "quarantined source")
	if !strings.Contains(r.text, "attachment_not_ready") || liveProject(t, e, ownerID, pid).Version != 0 ||
		len(e.gw.AttachmentStore.List(projectOwnerPrefix+pid)) != 0 {
		t.Fatalf("quarantined commit: %s", r.text)
	}
}

func TestWorkspaceQuotaChargesOwnerAndRollsBack(t *testing.T) {
	e, _ := uploadTestEnv(t, func(c *Config) {
		c.UploadOwnerQuotaBytes, c.UploadMaxFileBytes, c.MaxAttachmentBytes = 300<<10, 200<<10, 200<<10
	})
	owner, ownerID := projectKey(t, e)
	ed, edID := projectKey(t, e)
	pid := newProject(t, e, owner, "Quota")
	big := simpleUpload(t, e, owner, "big.txt", bytes.Repeat([]byte("q"), 160<<10))
	// 160 KiB of the owner's own plus a 160 KiB workspace copy is over 300 KiB.
	r := mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "big.txt", "file_id": big}), 429, "over quota")
	if r.h.Get("Retry-After") == "" || liveProject(t, e, ownerID, pid).Version != 0 || len(e.gw.AttachmentStore.List(projectOwnerPrefix+pid)) != 0 {
		t.Fatalf("rollback: %s", r.text)
	}
	// An editor's commit is charged to the project owner, not to the editor.
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{edID: "editor"}}), 200, "add editor")
	small := simpleUpload(t, e, ed, "s.txt", bytes.Repeat([]byte("s"), 100<<10))
	mustStatus(t, commitTo(e, ed, pid, 0, Map{"path": "s.txt", "file_id": small}), 200, "editor commit")
	if got := e.gw.ownerUsedBytes(ownerID); got != 260<<10 {
		t.Fatalf("owner usage %d", got)
	}
	if got := e.gw.ownerUsedBytes(edID); got != 100<<10 {
		t.Fatalf("editor usage %d", got)
	}
	mustStatus(t, commitTo(e, ed, pid, 1, Map{"path": "s2.txt", "file_id": small}), 429, "editor over owner's quota")
	if n := len(e.gw.AttachmentStore.List(projectOwnerPrefix + pid)); n != 1 {
		t.Fatalf("records after refused commit: %d", n)
	}
}

func TestSnapshotsRestoreAndGarbageCollection(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	vw, vwID := projectKey(t, e)
	pid := newProject(t, e, owner, "Snaps")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{vwID: "viewer"}}), 200, "add viewer")
	fa := simpleUpload(t, e, owner, "a.txt", []byte("version A\n"))
	fb := simpleUpload(t, e, owner, "a.txt", []byte("version B\n"))
	fc := simpleUpload(t, e, owner, "b.txt", []byte("bee\n"))

	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "a.txt", "file_id": fa}), 200, "v1")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{"label": "bad\x07label"}), 400, "label")
	s := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{"label": "first"}), 201, "snapshot")
	if s.json["version"] != float64(1) || s.json["file_count"] != float64(1) || s.json["label"] != "first" {
		t.Fatalf("snapshot: %s", s.text)
	}
	s1 := s.json["id"].(string)
	recA := liveProject(t, e, ownerID, pid).Files["a.txt"].FileID

	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "a.txt", "file_id": fb}, Map{"path": "b.txt", "file_id": fc}), 200, "v2")
	p := liveProject(t, e, ownerID, pid)
	recB, recC := p.Files["a.txt"].FileID, p.Files["b.txt"].FileID
	if !recordExists(e, pid, recA) {
		t.Fatal("snapshot record collected while the snapshot exists")
	}
	if l := e.call("GET", "/v1/projects/"+pid+"/snapshots", vw, nil); len(l.json["data"].([]any)) != 1 {
		t.Fatalf("viewer snapshot list: %s", l.text)
	}

	// Restore needs the editor role and the current version.
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/restore", vw, Map{"snapshot_id": s1, "base_version": 2}), 403, "viewer restore")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/restore", owner, Map{"snapshot_id": s1, "base_version": 1}), 409, "stale restore")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/restore", owner, Map{"snapshot_id": "nothex", "base_version": 2}), 400, "bad snapshot id")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/restore", owner, Map{"snapshot_id": strings.Repeat("0", 32), "base_version": 2}), 404, "unknown snapshot")
	r := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/restore", owner, Map{"snapshot_id": s1, "base_version": 2}), 200, "restore")
	if r.json["version"] != float64(3) || r.json["restored_from"] != s1 || r.json["file_count"] != float64(1) {
		t.Fatalf("restore: %s", r.text)
	}
	if dl := e.call("GET", "/v1/projects/"+pid+"/workspace/files/a.txt?download=1", owner, nil); dl.text != "version A\n" {
		t.Fatalf("restored content %q", dl.text)
	}
	mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/workspace/files/b.txt", owner, nil), 404, "file added after the snapshot")
	if recordExists(e, pid, recB) || recordExists(e, pid, recC) {
		t.Fatal("records dropped by the restore were not collected")
	}

	// Deleting the snapshot keeps records the current manifest still uses.
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+s1, vw, nil), 403, "viewer deletes snapshot")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+strings.Repeat("0", 32), owner, nil), 404, "unknown snapshot delete")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+s1, owner, nil), 200, "delete snapshot")
	if _, err := os.Stat(e.gw.projects.snapshotPath(pid, s1)); !os.IsNotExist(err) {
		t.Fatal("snapshot file left behind")
	}
	if !recordExists(e, pid, recA) || len(liveProject(t, e, ownerID, pid).SnapRefs) != 0 {
		t.Fatal("snapshot delete removed a record in use or left a reference")
	}
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/restore", owner, Map{"snapshot_id": s1, "base_version": 3}), 404, "restore deleted snapshot")
	mustStatus(t, commitTo(e, owner, pid, 3, Map{"path": "a.txt", "delete": true}), 200, "delete last file")
	if recordExists(e, pid, recA) || len(e.gw.AttachmentStore.List(projectOwnerPrefix+pid)) != 0 {
		t.Fatal("unreferenced record not collected")
	}

	// Two snapshots sharing a record: deleting one keeps it for the other.
	mustStatus(t, commitTo(e, owner, pid, 4, Map{"path": "a.txt", "file_id": fa}, Map{"path": "copy.txt", "file_id": fa}), 200, "v5")
	sa := e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}).json["id"].(string)
	sb := e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}).json["id"].(string)
	recA = liveProject(t, e, ownerID, pid).Files["a.txt"].FileID
	mustStatus(t, commitTo(e, owner, pid, 5, Map{"path": "a.txt", "delete": true}), 200, "v6")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+sa, owner, nil), 200, "delete sa")
	if !recordExists(e, pid, recA) {
		t.Fatal("record collected while another snapshot lists it")
	}
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+sb, owner, nil), 200, "delete sb")
	if recordExists(e, pid, recA) {
		t.Fatal("record kept after its last snapshot was deleted")
	}

	// The snapshot cap; deleting one makes room again.
	var last string
	for i := 0; i < maxProjectSnapshots; i++ {
		last = mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}), 201, "snapshot in cap").json["id"].(string)
	}
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}), 409, "snapshot cap")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+last, owner, nil), 200, "free a slot")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}), 201, "snapshot after delete")
}

func TestDamagedSnapshotIsRefused(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "Tamper")
	fa := simpleUpload(t, e, owner, "a.txt", []byte("alpha\n"))
	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "a.txt", "file_id": fa}), 200, "v1")
	sid := e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}).json["id"].(string)
	rec := liveProject(t, e, ownerID, pid).Files["a.txt"].FileID
	file := e.gw.projects.snapshotPath(pid, sid)
	// Windows has no POSIX modes; the data folder's ACL protects the file there.
	if fi, err := os.Stat(file); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("snapshot file mode: %v %v", fi, err)
	}

	for name, content := range map[string]string{
		"traversal path": fmt.Sprintf(`{"../evil.txt":{"file_id":%q}}`, rec),
		"device name":    fmt.Sprintf(`{"NUL.txt":{"file_id":%q}}`, rec),
		"case collision": fmt.Sprintf(`{"a.txt":{"file_id":%q},"A.TXT":{"file_id":%q}}`, rec, rec),
		"bad file id":    `{"a.txt":{"file_id":"../../etc/passwd"}}`,
		"null entry":     `{"a.txt":null}`,
		"not JSON":       `{`,
	} {
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/restore", owner, Map{"snapshot_id": sid, "base_version": 1}), 500, "restore "+name)
		mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", owner, Map{"snapshot_id": sid}), 500, "export "+name)
	}
	if p := liveProject(t, e, ownerID, pid); p.Version != 1 || p.Files["a.txt"].FileID != rec {
		t.Fatal("a damaged snapshot changed the workspace")
	}
	// It can still be deleted; its records are kept (fail safe) while in use anyway.
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/snapshots/"+sid, owner, nil), 200, "delete damaged snapshot")
	if !recordExists(e, pid, rec) {
		t.Fatal("record removed")
	}
}

func TestProjectExportZip(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, _ := projectKey(t, e)
	vw, vwID := projectKey(t, e)
	out, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "Demo Project")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{vwID: "viewer"}}), 200, "add viewer")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", owner, Map{}), 400, "empty workspace")

	content := map[string]string{"docs/readme.md": "# Readme\n", "notes/a.txt": "first note\n"}
	var changes []Map
	for p, c := range content {
		changes = append(changes, Map{"path": p, "file_id": simpleUpload(t, e, owner, filepath.Base(p), []byte(c))})
	}
	mustStatus(t, commitTo(e, owner, pid, 0, changes...), 200, "v1")
	sid := e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}).json["id"].(string)
	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "notes/a.txt", "file_id": simpleUpload(t, e, owner, "a.txt", []byte("second note\n"))}), 200, "v2")

	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", out, Map{}), 404, "outsider export")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", vw, Map{"snapshot_id": "x"}), 400, "bad snapshot id")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", vw, Map{"snapshot_id": strings.Repeat("0", 32)}), 404, "unknown snapshot")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", vw, Map{"filename": 7}), 400, "filename not text")

	// readExport downloads an export and returns its entries by name.
	readExport := func(r resp) map[string]string {
		t.Helper()
		dl := mustStatus(t, e.call("GET", r.json["download_url"].(string), vw, nil), 200, "download export")
		zr, err := zip.NewReader(bytes.NewReader([]byte(dl.text)), int64(len(dl.text)))
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			b, _ := io.ReadAll(rc)
			rc.Close()
			got[f.Name] = string(b)
		}
		return got
	}

	// A viewer exports the current version; the export belongs to the viewer.
	r := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", vw, Map{}), 201, "viewer export")
	if r.json["filename"] != "Demo Project.zip" || r.json["source"] != "export" {
		t.Fatalf("export: %s", r.text)
	}
	mustStatus(t, e.call("GET", "/v1/artifacts/"+r.json["id"].(string), owner, nil), 404, "export visible to another key")
	got := readExport(r)
	var names []string
	for n := range got {
		names = append(names, n)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "SHA256SUMS,docs/readme.md,notes/a.txt" || got["notes/a.txt"] != "second note\n" {
		t.Fatalf("entries: %v", names)
	}
	for p := range content {
		c := got[p]
		if !strings.Contains(got["SHA256SUMS"], sha256Hex([]byte(c))+"  "+p+"\n") {
			t.Fatalf("manifest misses %s: %q", p, got["SHA256SUMS"])
		}
	}

	// A snapshot export has the old content; a hostile filename is reduced to a base name.
	r = mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/exports", vw, Map{"snapshot_id": sid, "filename": "../../etc/old"}), 201, "snapshot export")
	if r.json["filename"] != "old.zip" {
		t.Fatalf("filename: %v", r.json["filename"])
	}
	if got = readExport(r); got["notes/a.txt"] != "first note\n" {
		t.Fatalf("snapshot content %q", got["notes/a.txt"])
	}
}

func TestProjectSessionsAndDelete(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	ed, edID := projectKey(t, e)
	vw, vwID := projectKey(t, e)
	out, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "Sessions")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{edID: "editor", vwID: "viewer"}}), 200, "members")

	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/sessions", ed, Map{"title": "bad\rtitle"}), 400, "title")
	s := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/sessions", ed, Map{"title": "Chat"}), 201, "session")
	sid := s.json["id"].(string)
	if s.json["project_id"] != pid || s.json["created_by"] != edID {
		t.Fatalf("session: %s", s.text)
	}
	if g := mustStatus(t, e.call("GET", "/v1/sessions/"+sid, vw, nil), 200, "viewer session"); g.json["title"] != "Chat" {
		t.Fatalf("session view: %s", g.text)
	}
	mustStatus(t, e.call("GET", "/v1/sessions/"+sid, out, nil), 404, "outsider session")
	mustStatus(t, e.call("GET", "/v1/sessions/not-a-session", vw, nil), 404, "malformed session id")
	mustStatus(t, e.call("POST", "/v1/sessions/"+sid, vw, Map{}), 405, "session method")
	if l := e.call("GET", "/v1/projects/"+pid+"/sessions", vw, nil); len(l.json["data"].([]any)) != 1 {
		t.Fatalf("session list: %s", l.text)
	}

	// Deleting a project removes its records, snapshots and sessions.
	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "a.txt", "file_id": simpleUpload(t, e, owner, "a.txt", []byte("a\n"))}), 200, "v1")
	sid2 := e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}).json["id"].(string)
	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "a.txt", "delete": true}), 200, "v2 keeps snapshot-only record")
	if n := len(e.gw.AttachmentStore.List(projectOwnerPrefix + pid)); n != 1 {
		t.Fatalf("records before delete: %d", n)
	}
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid, out, nil), 404, "outsider delete")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid, ed, nil), 403, "editor delete")
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid, owner, nil), 200, "owner delete")
	if n := len(e.gw.AttachmentStore.List(projectOwnerPrefix + pid)); n != 0 {
		t.Fatalf("records after delete: %d", n)
	}
	if _, err := os.Stat(filepath.Dir(e.gw.projects.snapshotPath(pid, sid2))); !os.IsNotExist(err) {
		t.Fatal("snapshot directory left behind")
	}
	mustStatus(t, e.call("GET", "/v1/projects/"+pid, owner, nil), 404, "deleted project")
	mustStatus(t, e.call("GET", "/v1/sessions/"+sid, ed, nil), 404, "session of a deleted project")
	if got := e.gw.ownerUsedBytes(ownerID); got != 2 {
		t.Fatalf("owner usage after delete: %d (only the 2-byte source upload should remain)", got)
	}
}

func TestProjectStorePersistence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "projects")
	s, err := NewProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	owner, member := "k0123456789", "k9876543210"
	p, err := s.Create(owner, "Persist", "desc")
	if err != nil {
		t.Fatal(err)
	}
	sid := strings.Repeat("a", 32)
	if _, err := s.Update(owner, p.ID, roleEditor, func(p *Project) error {
		p.Members[member] = roleViewer
		p.Sessions = append(p.Sessions, ProjectSession{ID: sid})
		p.Files["x.txt"] = &WorkspaceEntry{FileID: strings.Repeat("b", 32), Size: 3}
		p.Version++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// A failing update leaves the project as it was.
	if _, err := s.Update(owner, p.ID, roleEditor, func(p *Project) error {
		p.Name, p.Version = "changed", 99
		delete(p.Files, "x.txt")
		return errProjectConflict
	}); err != errProjectConflict {
		t.Fatalf("update error: %v", err)
	}
	if cur, _, _ := s.Get(owner, p.ID); cur.Name != "Persist" || cur.Version != 1 || cur.Files["x.txt"] == nil {
		t.Fatalf("failed update changed the live project: %+v", cur)
	}
	if _, err := s.Update(member, p.ID, roleEditor, func(*Project) error { return nil }); err != errForbiddenRole {
		t.Fatalf("viewer update: %v", err)
	}
	if fi, err := os.Stat(filepath.Join(dir, p.ID+".json")); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("project file mode: %v %v", fi, err)
	}
	if fi, err := os.Stat(dir); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700) {
		t.Fatalf("project dir mode: %v %v", fi, err)
	}

	s2, err := NewProjectStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, role, err := s2.Get(member, p.ID)
	if err != nil || role != roleViewer || got.Name != "Persist" || got.Version != 1 || got.Files["x.txt"] == nil {
		t.Fatalf("reloaded: %+v %q %v", got, role, err)
	}
	if s2.SessionProject(sid) != p.ID {
		t.Fatal("session index not rebuilt")
	}
	if _, _, err := s2.Get("k5555555555", p.ID); err != errProjectNotFound {
		t.Fatalf("outsider get: %v", err)
	}
	if _, _, err := s2.Get(owner, "../"+p.ID); err != errProjectNotFound {
		t.Fatalf("malformed id: %v", err)
	}

	// SECURITY: a corrupt or mismatched project file stops start-up (fail closed).
	for name, data := range map[string]string{"corrupt": "{", "wrong id": fmt.Sprintf(`{"id":%q}`, strings.Repeat("c", 32))} {
		if err := os.WriteFile(filepath.Join(dir, p.ID+".json"), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := NewProjectStore(dir); err == nil {
			t.Fatalf("%s project file accepted", name)
		}
	}
}

func TestPortableNames(t *testing.T) {
	for name, want := range map[string]bool{"CON": true, "con.txt": true, "NUL.tar.gz": true, "CON .txt": true, "com¹.log": true,
		"LPT0": true, "Aux": true, "console.txt": false, "CONx": false, "a.con": false, ".con": false, "com10": false} {
		if got := isWindowsDeviceName(name); got != want {
			t.Errorf("isWindowsDeviceName(%q) = %v", name, got)
		}
	}
	same := [][2]string{{"ſ", "s"}, {"S", "ſ"}, {"K", "k"}, {"İ", "i"}, {"Straße.TXT", "STRAßE.txt"}}
	for _, p := range same {
		if portableFoldKey(p[0]) != portableFoldKey(p[1]) {
			t.Errorf("%q and %q should collide", p[0], p[1])
		}
	}
	if portableFoldKey("ß") == portableFoldKey("ss") || portableFoldKey("a.txt") == portableFoldKey("b.txt") {
		t.Error("distinct names collide")
	}
	for _, r := range []rune{0x212B, 0x2126, 0x212A, 0x1100, 0x1F71, 0xF900, 0x2F800, 0x0374} {
		if !normalizationAmbiguous(r) {
			t.Errorf("U+%04X should be refused", r)
		}
	}
	for _, r := range []rune{'a', 'Z', 'é', 'Å', 'Ω', 'ά', '가', '中', 'ж'} {
		if normalizationAmbiguous(r) {
			t.Errorf("%q should be allowed", r)
		}
	}
	for _, p := range []string{"src/main.go", "Ünïcödé/中文/файл.txt", "a b/c-d_e.(1)+@,=~.md", "가나다.txt", "Ωmega.txt"} {
		if !validWorkspacePath(p) {
			t.Errorf("valid path %q refused", p)
		}
	}

	// ZIP entry names: device names prefixed, look-alikes made unique, ambiguous letters replaced.
	var recs []*Attachment
	for _, n := range []string{"NUL.tar.gz", "nul.tar.gz", "ſ.txt", "s.txt", "Ångstrom.txt", "Ångstrom.txt"} {
		recs = append(recs, &Attachment{Filename: n})
	}
	names := exportEntryNames(recs)
	seen := map[string]bool{portableFoldKey(exportManifestName): true}
	for _, n := range names {
		if isWindowsDeviceName(n) || seen[portableFoldKey(n)] || strings.ContainsRune(n, 0x212B) {
			t.Fatalf("unsafe or colliding entry name %q in %q", n, names)
		}
		seen[portableFoldKey(n)] = true
	}
	if got, _ := safeAttachmentFilename("Ångstrom.txt"); got != "_ngstrom.txt" {
		t.Fatalf("stored filename %q", got)
	}
}
