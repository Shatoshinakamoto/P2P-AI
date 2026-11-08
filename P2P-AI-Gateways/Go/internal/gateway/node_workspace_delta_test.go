// node_workspace_delta_test.go covers bringing a node copy's changes back
// (node_workspace_delta.go) with the fake node of node_workspace_test.go: a commit as the
// next version and the copy refreshed after it; a merge onto a newer version, a conflict
// that commits nothing, and changes the gateway already has; every check of the node's
// answer; the upload route's refusals (session, peer, grant, headers, length, digest, path,
// type, size, quota); the states that refuse a collection; a node that leaves, a project
// deleted and a role lost while it runs; and files the malware scan rejects. Every failure
// must leave the version unchanged and no received file behind.
package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/p2p-network-gpu/p2p-ai-gateway/internal/uploads"
)

// wsDeltaCaps is what a Go node with all three workspace features advertises.
func wsDeltaCaps(maxFiles int) Map {
	c := wsCaps(maxFiles)
	c["workspace"].(Map)["features"] = []any{"sync_v1", "prune_v1", "delta_v1"}
	return c
}

// upload posts one file to the node listener's upload route. sha "" means the content's
// digest; "-" leaves the header out. A nil body is sent with no length (chunked).
func (f *fakeNode) upload(token, grant, p string, data []byte, sha string) (int, Map) {
	var body io.Reader = bytes.NewReader(data)
	if data == nil {
		body = io.MultiReader(strings.NewReader("x")) // unknown length
	}
	req, _ := http.NewRequest("POST", f.url+"/v1/node/files", body)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if grant != "" {
		req.Header.Set("X-P2P-Grant", grant)
	}
	switch sha {
	case "":
		req.Header.Set("X-Content-SHA256", sha256Hex(data))
	case "-":
	default:
		req.Header.Set("X-Content-SHA256", sha)
	}
	req.Header.Set("X-P2P-Path", url.PathEscape(p))
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return -1, nil
	}
	defer r.Body.Close()
	var m Map
	b, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(b, &m)
	return r.StatusCode, m
}

// delta answers workspace_delta like the Go node: it compares got (the node's folder) with
// the last copy, uploads what changed and reports what is gone.
func (m *materializer) delta(cid string, body Map) {
	m.mu.Lock()
	m.deltas = append(m.deltas, body)
	tree := map[string]string{}
	for p, c := range m.got {
		tree[p] = c
	}
	var base []any
	if len(m.cmds) > 0 {
		base = m.cmds[len(m.cmds)-1]["files"].([]any)
	}
	reply, hold := m.deltaReply, m.deltaHold
	m.mu.Unlock()
	go func() {
		if hold != nil {
			<-hold
		}
		was := map[string]string{}
		for _, x := range base {
			e := x.(Map)
			was[e["path"].(string)] = e["sha256"].(string)
		}
		paths := make([]string, 0, len(tree))
		for p := range tree {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		res := Map{"command_id": cid, "ok": true, "workspace_id": body["workspace_id"], "version": body["version"],
			"base_manifest_sha256": body["manifest_sha256"]}
		changes, deleted, list := []any{}, []any{}, []any{}
		for _, p := range paths {
			data := []byte(tree[p])
			list = append(list, Map{"path": p, "sha256": sha256Hex(data), "bytes": float64(len(data))})
			if was[p] == sha256Hex(data) {
				continue
			}
			st, ans := m.f.upload(m.f.token, body["grant"].(string), p, data, "")
			if st != 200 {
				code := map[int]string{403: "permission_denied", 409: "aborted", 413: "resource_exhausted",
					507: "resource_exhausted", 415: "failed_precondition", 400: "invalid_argument"}[st]
				if code == "" {
					code = "unavailable"
				}
				res = Map{"command_id": cid, "ok": false, "error": Map{"code": code, "message": "x"}}
				break
			}
			changes = append(changes, Map{"path": p, "file_id": ans["file_id"]})
		}
		if res["ok"] == true {
			for _, x := range base {
				if p := x.(Map)["path"].(string); !hasKey(tree, p) {
					deleted = append(deleted, p)
				}
			}
			res["changes"], res["deleted"], res["manifest_sha256"] = changes, deleted, testManifest(list)
			res["files"] = len(list)
		}
		if reply != nil {
			res = reply(body, res)
		}
		m.f.post("/v1/node/command_result", m.f.token, res)
	}()
}

func hasKey(m map[string]string, k string) bool { _, ok := m[k]; return ok }

// setTree changes the fake node's folder.
func (m *materializer) setTree(fn func(tree map[string]string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fn(m.got)
}

// waitDelta polls GET .../workspace/sync until the delta is no longer pending.
func waitDelta(t *testing.T, ae *attachEnv, key, pid string) Map {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/sync", key, nil), 200, "sync state")
		if d, _ := r.json["delta"].(Map); d != nil && d["state"] != "pending" {
			return d
		}
	}
	t.Fatal("delta still pending")
	return nil
}

// projectRecords counts the stored records of a project.
func projectRecords(ae *attachEnv, pid string) int {
	n, _ := ae.gw.AttachmentStore.OwnerStats(projectOwnerPrefix + pid)
	return n
}

// workspaceOf returns path -> content of a project's current version and the version.
func workspaceOf(t *testing.T, ae *attachEnv, key, pid string) (map[string]string, float64) {
	t.Helper()
	r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/files", key, nil), 200, "files")
	out := map[string]string{}
	for _, x := range r.json["data"].([]any) {
		p := x.(Map)["path"].(string)
		d := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/files/"+url.PathEscape(p)+"?download=1", key, nil), 200, "download "+p)
		out[p] = d.text
	}
	return out, r.json["version"].(float64)
}

// deltaProject makes a project with a.txt, b.txt and c/d.txt and a ready copy on a fake
// node with the delta feature.
func deltaProject(t *testing.T, ae *attachEnv) (owner, ownerID, pid string, f *fakeNode, m *materializer) {
	t.Helper()
	owner, ownerID = projectKey(t, ae.env)
	pid = newProject(t, ae.env, owner, "Delta")
	var changes []Map
	for _, fc := range [][2]string{{"a.txt", "alpha\n"}, {"b.txt", "beta\n"}, {"c/d.txt", "delta\n"}} {
		changes = append(changes, Map{"path": fc[0], "file_id": simpleUpload(t, ae.env, owner, pathBase(fc[0]), []byte(fc[1]))})
	}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		r := commitTo(ae.env, owner, pid, 0, changes...)
		if r.status == 200 {
			break
		}
		if r.status != 409 || time.Now().After(end) {
			t.Fatalf("commit: %d %s", r.status, r.text) // 409 only while a scanner holds the files
		}
	}
	f, m = newSyncNode(t, ae, wsDeltaCaps(100))
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "copy")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" {
		t.Fatalf("copy: %v", st)
	}
	return
}

func pathBase(p string) string { return p[strings.LastIndex(p, "/")+1:] }

func TestWorkspaceDeltaCommit(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, ownerID, pid, _, m := deltaProject(t, ae)
	viewer, viewerID := projectKey(t, ae.env)
	outsider, _ := projectKey(t, ae.env)
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{viewerID: "viewer"}}), 200, "members")
	// SECURITY: a collection writes a version, so viewers and outsiders cannot start one.
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", viewer, nil), 403, "viewer")
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", outsider, nil), 404, "outsider")

	// Nothing changed on the node: no new version.
	r := mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if r.json["state"] != "pending" || r.json["base_version"] != float64(1) {
		t.Fatalf("start: %v", r.json)
	}
	if d := waitDelta(t, ae, owner, pid); d["state"] != "unchanged" {
		t.Fatalf("unchanged: %v", d)
	}
	// The viewer can read the state.
	if r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/sync", viewer, nil), 200, "viewer state"); r.json["delta"] == nil {
		t.Fatalf("viewer state: %v", r.json)
	}

	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "ALPHA\n"
		delete(tree, "b.txt")
		tree["e/new.txt"] = "new\n"
		tree["empty.txt"] = ""
		tree["Über notes.txt"] = "ü\n"
	})
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	d := waitDelta(t, ae, owner, pid)
	if d["state"] != "committed" || d["version"] != float64(2) || d["merged"] != false || d["added"] != float64(3) ||
		d["modified"] != float64(1) || d["deleted"] != float64(1) || d["bytes"] != float64(13) {
		t.Fatalf("commit: %v", d)
	}
	files, ver := workspaceOf(t, ae, owner, pid)
	want := map[string]string{"a.txt": "ALPHA\n", "c/d.txt": "delta\n", "e/new.txt": "new\n", "empty.txt": "", "Über notes.txt": "ü\n"}
	if ver != 2 || len(files) != len(want) {
		t.Fatalf("version %v files %v", ver, files)
	}
	for p, c := range want {
		if files[p] != c {
			t.Fatalf("%s: %q", p, files[p])
		}
	}
	// Committed records are kept for good; the replaced and deleted ones are gone.
	pr, _, _ := ae.gw.projects.Get(ownerID, pid)
	rec, err := ae.gw.AttachmentStore.Get(pr.recordOwner(), pr.Files["a.txt"].FileID)
	if err != nil || rec.ExpiresAtUnix != 0 || rec.Source != sourceNodeDelta || rec.PeerID != m.f.peer || pr.Files["a.txt"].UpdatedBy != ownerID {
		t.Fatalf("committed record: %+v %v", rec, err)
	}
	if n := projectRecords(ae, pid); n != 5 {
		t.Fatalf("project records: %d", n)
	}
	// The copy moves to the new version, built from what the node has.
	for end := time.Now().Add(5 * time.Second); m.count() < 2 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["version"] != float64(2) {
		t.Fatalf("refreshed copy: %v", st)
	}
	m.mu.Lock()
	refreshed := len(m.got) == len(want) && m.got["a.txt"] == "ALPHA\n"
	m.mu.Unlock()
	if !refreshed {
		t.Fatal("copy not refreshed to the new version")
	}
}

func TestWorkspaceDeltaMerge(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, _, pid, _, m := deltaProject(t, ae)
	// The gateway moves on (version 2) while the node changes another file.
	d2 := simpleUpload(t, ae.env, owner, "d.txt", []byte("DELTA\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 1, Map{"path": "c/d.txt", "file_id": d2}), 200, "commit v2")
	// The node also wrote what the gateway already has in c/d.txt: that path is skipped.
	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "ALPHA\n"
		tree["c/d.txt"] = "DELTA\n"
	})
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "committed" || d["version"] != float64(3) || d["merged"] != true || d["base_version"] != float64(1) {
		t.Fatalf("merge: %v", d)
	}
	// The skipped upload is not kept: a.txt (node), b.txt, c/d.txt (gateway).
	if n := projectRecords(ae, pid); n != 3 {
		t.Fatalf("records after merge: %d", n)
	}
	files, _ := workspaceOf(t, ae, owner, pid)
	if files["a.txt"] != "ALPHA\n" || files["c/d.txt"] != "DELTA\n" || files["b.txt"] != "beta\n" {
		t.Fatalf("merged files: %v", files)
	}
	if st := waitSync(t, ae, owner, pid); st["version"] != float64(3) {
		t.Fatalf("copy after merge: %v", st)
	}

	// SECURITY: both sides changed a.txt: nothing is committed (no silent overwrite).
	a4 := simpleUpload(t, ae.env, owner, "a.txt", []byte("gateway\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 3, Map{"path": "a.txt", "file_id": a4}), 200, "commit v4")
	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "node\n"
		tree["new.txt"] = "n\n"
	})
	before := projectRecords(ae, pid)
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	d := waitDelta(t, ae, owner, pid)
	if c, _ := d["conflicts"].([]any); d["state"] != "conflict" || d["error"] != "version_conflict" || len(c) != 1 || c[0] != "a.txt" {
		t.Fatalf("conflict: %v", d)
	}
	if files, ver := workspaceOf(t, ae, owner, pid); ver != 4 || files["a.txt"] != "gateway\n" {
		t.Fatalf("after conflict: v%v %v", ver, files)
	}
	if n := projectRecords(ae, pid); n != before {
		t.Fatalf("records after conflict: %d, before %d", n, before)
	}

	// The gateway already has what the node would write (same content, same deletion): no
	// new version.
	mustStatus(t, commitTo(ae.env, owner, pid, 4, Map{"path": "b.txt", "delete": true}), 200, "commit v5")
	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "gateway\n"
		delete(tree, "b.txt")
		delete(tree, "new.txt")
	})
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "unchanged" {
		t.Fatalf("same result: %v", d)
	}
	if _, ver := workspaceOf(t, ae, owner, pid); ver != 5 {
		t.Fatalf("version after no-op: %v", ver)
	}
}

func TestWorkspaceDeltaChecks(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, ownerID, pid, _, m := deltaProject(t, ae)
	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "ALPHA\n"
		tree["x.txt"] = "x\n"
	})
	pr, _, _ := ae.gw.projects.Get(ownerID, pid)
	foreign := pr.Files["b.txt"].FileID
	zeros := strings.Repeat("0", 64)
	before := projectRecords(ae, pid)
	first := func(res Map) Map { return res["changes"].([]any)[0].(Map) }
	cases := map[string]struct {
		mod  func(res Map) Map
		want string
	}{
		"node failure": {func(res Map) Map {
			return Map{"command_id": res["command_id"], "ok": false, "error": Map{"code": "failed_precondition", "message": "/home/x"}}
		}, "failed_precondition"},
		"unknown code": {func(res Map) Map {
			return Map{"command_id": res["command_id"], "ok": false, "error": Map{"code": "weird", "message": "x"}}
		}, "node_error"},
		"other workspace":      {func(res Map) Map { res["workspace_id"] = "prj-" + zeros[:32]; return res }, "manifest_mismatch"},
		"other base":           {func(res Map) Map { res["base_manifest_sha256"] = zeros; return res }, "manifest_mismatch"},
		"other version":        {func(res Map) Map { res["version"] = 0; return res }, "manifest_mismatch"},
		"wrong tree digest":    {func(res Map) Map { res["manifest_sha256"] = zeros; return res }, "manifest_mismatch"},
		"foreign file id":      {func(res Map) Map { first(res)["file_id"] = foreign; return res }, "invalid_delta"},
		"renamed path":         {func(res Map) Map { first(res)["path"] = "z.txt"; return res }, "invalid_delta"},
		"traversal path":       {func(res Map) Map { first(res)["path"] = "../a.txt"; return res }, "invalid_delta"},
		"delete outside copy":  {func(res Map) Map { res["deleted"] = []any{"nope.txt"}; return res }, "invalid_delta"},
		"delete and change":    {func(res Map) Map { res["deleted"] = []any{"a.txt"}; return res }, "invalid_delta"},
		"changes not a list":   {func(res Map) Map { res["changes"] = "a.txt"; return res }, "invalid_delta"},
		"deleted missing":      {func(res Map) Map { delete(res, "deleted"); return res }, "invalid_delta"},
		"change of wrong type": {func(res Map) Map { res["changes"] = []any{"a.txt"}; return res }, "invalid_delta"},
		"file twice": {func(res Map) Map {
			res["changes"] = append(res["changes"].([]any), first(res))
			return res
		}, "invalid_delta"},
		"hidden change": {func(res Map) Map {
			res["changes"] = res["changes"].([]any)[1:] // the digest still covers it
			return res
		}, "manifest_mismatch"},
		"too many entries": {func(res Map) Map {
			res["deleted"] = make([]any, maxDeltaChanges)
			return res
		}, "invalid_delta"},
	}
	for name, c := range cases {
		m.mu.Lock()
		m.deltaReply = func(body, res Map) Map { return c.mod(res) }
		m.mu.Unlock()
		mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, name)
		d := waitDelta(t, ae, owner, pid)
		if d["state"] != "failed" || d["error"] != c.want {
			t.Errorf("%s: %v", name, d)
		}
		if _, ver := workspaceOf(t, ae, owner, pid); ver != 1 {
			t.Fatalf("%s: version %v", name, ver)
		}
		if n := projectRecords(ae, pid); n != before {
			t.Fatalf("%s: %d record(s), want %d (received files must be deleted)", name, n, before)
		}
	}
}

func TestWorkspaceDeltaUploadRoute(t *testing.T) {
	ae := syncEnv(t, func(c *Config) { c.UploadMaxFileBytes = 1024 })
	owner, ownerID, pid, f, m := deltaProject(t, ae)
	other, _ := newSyncNode(t, ae, wsDeltaCaps(100))
	hold := make(chan struct{})
	m.mu.Lock()
	m.deltaHold = hold
	m.mu.Unlock()
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	var grant string
	for end := time.Now().Add(5 * time.Second); grant == "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m.mu.Lock()
		if len(m.deltas) > 0 {
			grant = m.deltas[0]["grant"].(string)
			if m.deltas[0]["max_file_bytes"] != float64(1024) || m.deltas[0]["max_changes"] != float64(maxDeltaChanges) {
				t.Errorf("limits: %v", m.deltas[0])
			}
		}
		m.mu.Unlock()
	}
	data := []byte("hello\n")
	for name, c := range map[string]struct {
		st                      int
		token, grant, path, sha string
		data                    []byte
	}{
		"no session":         {401, "", grant, "a.txt", "", data},
		"other peer":         {403, other.token, grant, "a.txt", "", data},
		"unknown grant":      {403, f.token, strings.Repeat("ab", 32), "a.txt", "", data},
		"malformed grant":    {400, f.token, "x", "a.txt", "", data},
		"no digest":          {400, f.token, grant, "a.txt", "-", data},
		"malformed digest":   {400, f.token, grant, "a.txt", "XYZ", data},
		"no length":          {411, f.token, grant, "a.txt", "", nil},
		"wrong digest":       {409, f.token, grant, "a.txt", strings.Repeat("0", 64), data},
		"traversal":          {400, f.token, grant, "../a.txt", "", data},
		"absolute":           {400, f.token, grant, "/etc/x.txt", "", data},
		"device name":        {400, f.token, grant, "con.txt", "", data},
		"type not allowed":   {415, f.token, grant, "run.exe", "", data},
		"content not a png":  {415, f.token, grant, "img.png", "", data},
		"larger than a file": {413, f.token, grant, "big.txt", "", bytes.Repeat([]byte("x"), 1025)},
	} {
		if st, _ := f.upload(c.token, c.grant, c.path, c.data, c.sha); st != c.st {
			t.Errorf("%s: %d, want %d", name, st, c.st)
		}
	}
	if n := projectRecords(ae, pid); n != 3 {
		t.Fatalf("refused uploads stored %d record(s)", n-3)
	}
	// An expired grant is refused even while its collection still runs.
	ae.gw.attach.wsync.mu.Lock()
	gr := ae.gw.attach.wsync.uploads[sha256Hex([]byte(grant))]
	until := gr.expires
	gr.expires = time.Now().Add(-time.Second)
	ae.gw.attach.wsync.mu.Unlock()
	if st, _ := f.upload(f.token, grant, "a.txt", data, ""); st != 403 {
		t.Errorf("expired grant: %d", st)
	}
	ae.gw.attach.wsync.mu.Lock()
	gr.expires = until
	ae.gw.attach.wsync.mu.Unlock()
	// A good upload is stored for the project, from this peer, with an expiry.
	st, ans := f.upload(f.token, grant, "extra.txt", data, "")
	if st != 200 {
		t.Fatalf("upload: %d %v", st, ans)
	}
	pr, _, _ := ae.gw.projects.Get(ownerID, pid)
	rec, err := ae.gw.AttachmentStore.Get(pr.recordOwner(), ans["file_id"].(string))
	if err != nil || rec.Source != sourceNodeDelta || rec.PeerID != f.peer || rec.ExpiresAtUnix == 0 || rec.ContentType == "" {
		t.Fatalf("received record: %+v %v", rec, err)
	}
	// The node's answer does not name it, so it is deleted when the collection ends; the
	// last refusal (too large) does not matter because the node succeeded.
	close(hold)
	if d := waitDelta(t, ae, owner, pid); d["state"] != "unchanged" {
		t.Fatalf("after uploads: %v", d)
	}
	if n := projectRecords(ae, pid); n != 3 {
		t.Fatalf("unused upload kept: %d record(s)", n)
	}
	// The grant ended with the collection.
	if st, _ := f.upload(f.token, grant, "late.txt", data, ""); st != 403 {
		t.Fatalf("upload after the end: %d", st)
	}

	// A refusal the node runs into is reported with the gateway's own reason.
	m.mu.Lock()
	m.deltaHold = nil
	m.mu.Unlock()
	for name, c := range map[string]struct {
		path, content, want string
	}{
		"type": {"tool.exe", "MZ", "file_type_not_allowed"},
		"size": {"big.txt", strings.Repeat("x", 1025), "too_large"},
	} {
		m.setTree(func(tree map[string]string) { tree[c.path] = c.content })
		mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, name)
		if d := waitDelta(t, ae, owner, pid); d["state"] != "failed" || d["error"] != c.want {
			t.Errorf("%s: %v", name, d)
		}
		m.setTree(func(tree map[string]string) { delete(tree, c.path) })
	}
}

func TestWorkspaceDeltaQuota(t *testing.T) {
	ae := syncEnv(t, func(c *Config) { c.UploadOwnerQuotaBytes, c.UploadMaxFileBytes = 200, 200 })
	owner, _, pid, f, m := deltaProject(t, ae) // 17 bytes used
	// The budget is what the quota still allows.
	m.setTree(func(tree map[string]string) { tree["big.txt"] = strings.Repeat("x", 190) })
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "failed" || d["error"] != "too_large" {
		t.Fatalf("over budget: %v", d)
	}
	// Quota used up by something else while the collection runs: refused at upload.
	hold := make(chan struct{})
	m.mu.Lock()
	m.deltaHold = hold
	m.mu.Unlock()
	m.setTree(func(tree map[string]string) { tree["big.txt"] = strings.Repeat("x", 100) })
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	simpleUpload(t, ae.env, owner, "filler.txt", bytes.Repeat([]byte("y"), 120))
	close(hold)
	if d := waitDelta(t, ae, owner, pid); d["state"] != "failed" || d["error"] != "quota_exceeded" {
		t.Fatalf("quota at upload: %v", d)
	}
	if n := projectRecords(ae, pid); n != 3 {
		t.Fatalf("records: %d", n)
	}
	// Nothing left at all: refused before the node is asked.
	simpleUpload(t, ae.env, owner, "filler2.txt", bytes.Repeat([]byte("y"), 46)) // 200 of 200 bytes (own files count too)
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 429, "no budget")
	_ = f
}

func TestWorkspaceDeltaOff(t *testing.T) {
	off := syncEnv(t, func(c *Config) { c.WorkspaceSync = false })
	k, _ := projectKey(t, off.env)
	p := newProject(t, off.env, k, "Off")
	mustStatus(t, off.call("POST", "/v1/projects/"+p+"/workspace/sync/delta", k, nil), 503, "feature off")
}

func TestWorkspaceDeltaStates(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, ownerID, pid, f, m := deltaProject(t, ae)
	// No copy yet.
	other := newProject(t, ae.env, owner, "No copy")
	mustStatus(t, ae.call("POST", "/v1/projects/"+other+"/workspace/sync/delta", owner, nil), 409, "no copy")

	// While a collection runs, neither a second one nor a new copy starts.
	hold := make(chan struct{})
	m.mu.Lock()
	m.deltaHold = hold
	m.mu.Unlock()
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if r := ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil); r.status != 409 || !strings.Contains(r.text, "delta_in_progress") {
		t.Fatalf("second delta: %d %s", r.status, r.text)
	}
	if r := ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil); r.status != 409 || !strings.Contains(r.text, "delta_in_progress") {
		t.Fatalf("copy during delta: %d %s", r.status, r.text)
	}
	// The node goes silent: the collection fails at the next poll.
	f.shutdown()
	ae.gw.attach.mu.Lock()
	ae.gw.attach.peers[f.peer].lastSeen = time.Now().Add(-10 * time.Second)
	ae.gw.attach.mu.Unlock()
	if d := waitDelta(t, ae, owner, pid); d["state"] != "failed" || d["error"] != "node_offline" {
		t.Fatalf("node offline: %v", d)
	}
	close(hold)
	// The copy is gone with the session.
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 409, "stale copy")
	restartNode(t, f)
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 409, "restarted node")

	_ = ownerID
}

// TestWorkspaceDeltaUnsupported: a node without the feature cannot be asked.
func TestWorkspaceDeltaUnsupported(t *testing.T) {
	plain := syncEnv(t, nil)
	po, _ := projectKey(t, plain.env)
	pp := newProject(t, plain.env, po, "Plain")
	pa := simpleUpload(t, plain.env, po, "a.txt", []byte("a\n"))
	mustStatus(t, commitTo(plain.env, po, pp, 0, Map{"path": "a.txt", "file_id": pa}), 200, "commit")
	newSyncNode(t, plain, wsPruneCaps(100))
	mustStatus(t, plain.call("POST", "/v1/projects/"+pp+"/workspace/sync", po, nil), 202, "copy")
	waitSync(t, plain, po, pp)
	if r := plain.call("POST", "/v1/projects/"+pp+"/workspace/sync/delta", po, nil); r.status != 409 || !strings.Contains(r.text, "delta_unsupported") {
		t.Fatalf("no feature: %d %s", r.status, r.text)
	}
}

// TestWorkspaceDeltaProjectDeleted: the project is deleted while the node uploads, and
// nothing it sent stays.
func TestWorkspaceDeltaProjectDeleted(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, _, pid, f, m := deltaProject(t, ae)
	hold := make(chan struct{})
	m.mu.Lock()
	m.deltaHold = hold
	m.mu.Unlock()
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	var grant string
	for end := time.Now().Add(5 * time.Second); grant == "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m.mu.Lock()
		if len(m.deltas) > 0 {
			grant = m.deltas[0]["grant"].(string)
		}
		m.mu.Unlock()
	}
	if st, _ := f.upload(f.token, grant, "one.txt", []byte("1\n"), ""); st != 200 {
		t.Fatalf("upload: %d", st)
	}
	mustStatus(t, ae.call("DELETE", "/v1/projects/"+pid, owner, nil), 200, "delete project")
	if st, _ := f.upload(f.token, grant, "two.txt", []byte("2\n"), ""); st != 403 {
		t.Fatalf("upload after delete: %d", st)
	}
	if n := projectRecords(ae, pid); n != 0 {
		t.Fatalf("records of the deleted project: %d", n)
	}
	close(hold)
	time.Sleep(200 * time.Millisecond)
	if n := projectRecords(ae, pid); n != 0 {
		t.Fatalf("records after the answer: %d", n)
	}

}

// TestWorkspaceDeltaRoleLost: an editor loses the role while the collection runs, so
// nothing is committed (the role is checked again at commit time).
func TestWorkspaceDeltaRoleLost(t *testing.T) {
	ae := syncEnv(t, nil)
	owner2, _, pid2, _, m2 := deltaProject(t, ae)
	editor, editorID := projectKey(t, ae.env)
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid2, owner2, Map{"members": Map{editorID: "editor"}}), 200, "members")
	hold2 := make(chan struct{})
	m2.mu.Lock()
	m2.deltaHold = hold2
	m2.mu.Unlock()
	m2.setTree(func(tree map[string]string) { tree["a.txt"] = "edited\n" })
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid2+"/workspace/sync/delta", editor, nil), 202, "editor delta")
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid2, owner2, Map{"members": Map{editorID: "viewer"}}), 200, "demote editor")
	close(hold2)
	if d := waitDelta(t, ae, owner2, pid2); d["state"] != "failed" || d["error"] != "forbidden" {
		t.Fatalf("role lost: %v", d)
	}
	if _, ver := workspaceOf(t, ae, owner2, pid2); ver != 1 {
		t.Fatalf("version after role lost: %v", ver)
	}
}

// verdictScanner marks content containing "EICAR" infected and everything else clean.
type verdictScanner struct{}

func (verdictScanner) Scan(ctx context.Context, r io.Reader) (uploads.Verdict, string, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return "", "", err
	}
	if bytes.Contains(b, []byte("EICAR")) {
		return uploads.VerdictInfected, "Test-Signature", nil
	}
	return uploads.VerdictClean, "", nil
}

func TestWorkspaceDeltaScan(t *testing.T) {
	old := deltaScanPoll
	deltaScanPoll = 20 * time.Millisecond
	t.Cleanup(func() { deltaScanPoll = old })
	ae := syncEnv(t, func(c *Config) { c.ScanClamdAddr = "tcp:127.0.0.1:1" })
	ae.gw.uploads.scanner = verdictScanner{} // before any upload (see TestCloseWaitsForScanWorkers)
	owner, _, pid, _, m := deltaProject(t, ae)
	// SECURITY: a file the scanner rejects is never committed.
	m.setTree(func(tree map[string]string) { tree["a.txt"] = "EICAR test\n" })
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "failed" || d["error"] != "file_rejected" {
		t.Fatalf("infected: %v", d)
	}
	if files, ver := workspaceOf(t, ae, owner, pid); ver != 1 || files["a.txt"] != "alpha\n" {
		t.Fatalf("after rejection: v%v %v", ver, files)
	}
	// A clean file is committed once the scan released it.
	m.setTree(func(tree map[string]string) { tree["a.txt"] = "clean\n" })
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "committed" {
		t.Fatalf("clean: %v", d)
	}
	if files, _ := workspaceOf(t, ae, owner, pid); files["a.txt"] != "clean\n" {
		t.Fatalf("clean file: %v", files)
	}
}

// TestWorkspaceDeltaLateUpload: a file that arrives after its collection ended (or its
// project was deleted) while it was being stored is deleted, not kept.
func TestWorkspaceDeltaLateUpload(t *testing.T) {
	var target atomic.Pointer[nodeAttach]
	var armed atomic.Bool
	old := deltaAfterStore
	deltaAfterStore = func() {
		if a := target.Load(); a != nil && armed.Load() {
			a.wsync.mu.Lock()
			for h := range a.wsync.uploads {
				delete(a.wsync.uploads, h) // the collection ends right now
			}
			a.wsync.mu.Unlock()
		}
	}
	t.Cleanup(func() { deltaAfterStore = old })
	ae := syncEnv(t, nil)
	target.Store(ae.gw.attach)
	owner, _, pid, f, m := deltaProject(t, ae)
	hold := make(chan struct{})
	m.mu.Lock()
	m.deltaHold = hold
	m.mu.Unlock()
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	var grant string
	for end := time.Now().Add(5 * time.Second); grant == "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m.mu.Lock()
		if len(m.deltas) > 0 {
			grant = m.deltas[0]["grant"].(string)
		}
		m.mu.Unlock()
	}
	armed.Store(true)
	if st, _ := f.upload(f.token, grant, "late.txt", []byte("late\n"), ""); st != 403 {
		t.Fatalf("late upload: %d", st)
	}
	armed.Store(false)
	if n := projectRecords(ae, pid); n != 3 {
		t.Fatalf("late upload kept: %d record(s)", n)
	}
	close(hold)
	waitDelta(t, ae, owner, pid)
}

// TestWorkspaceDeltaChangeCap: an answer with more changed plus deleted paths than one
// collection allows is refused, even when every entry is valid.
func TestWorkspaceDeltaChangeCap(t *testing.T) {
	old := maxDeltaChanges
	maxDeltaChanges = 3
	t.Cleanup(func() { maxDeltaChanges = old })
	ae := syncEnv(t, nil)
	owner, _, pid, _, m := deltaProject(t, ae)
	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "ALPHA\n"
		tree["x.txt"] = "x\n"
		delete(tree, "b.txt")
		delete(tree, "c/d.txt")
	})
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "failed" || d["error"] != "invalid_delta" {
		t.Fatalf("over the cap: %v", d)
	}
	if n := projectRecords(ae, pid); n != 3 {
		t.Fatalf("records: %d", n)
	}
}

// gateScanner holds the scan of content containing "HOLD" until release is closed, and
// passes everything else at once.
type gateScanner struct{ release chan struct{} }

func (g gateScanner) Scan(ctx context.Context, r io.Reader) (uploads.Verdict, string, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return "", "", err
	}
	if bytes.Contains(b, []byte("HOLD")) {
		select {
		case <-g.release:
		case <-ctx.Done():
			return "", "", ctx.Err()
		}
	}
	return uploads.VerdictClean, "", nil
}

// TestWorkspaceDeltaWaitsForScan: nothing is committed while a received file is still
// quarantined.
func TestWorkspaceDeltaWaitsForScan(t *testing.T) {
	old := deltaScanPoll
	deltaScanPoll = 20 * time.Millisecond
	t.Cleanup(func() { deltaScanPoll = old })
	ae := syncEnv(t, func(c *Config) { c.ScanClamdAddr = "tcp:127.0.0.1:1" })
	gate := gateScanner{release: make(chan struct{})}
	ae.gw.uploads.scanner = gate // before any upload
	owner, _, pid, _, m := deltaProject(t, ae)
	m.setTree(func(tree map[string]string) { tree["a.txt"] = "HOLD me\n" })
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	// The node answers at once; the commit still waits for the scan.
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m.mu.Lock()
		n := len(m.deltas)
		m.mu.Unlock()
		if n > 0 {
			break
		}
	}
	time.Sleep(300 * time.Millisecond)
	r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 200, "state")
	if d := r.json["delta"].(Map); d["state"] != "pending" {
		t.Fatalf("committed before the scan: %v", d)
	}
	if _, ver := workspaceOf(t, ae, owner, pid); ver != 1 {
		t.Fatalf("version before the scan: %v", ver)
	}
	close(gate.release)
	if d := waitDelta(t, ae, owner, pid); d["state"] != "committed" {
		t.Fatalf("after the scan: %v", d)
	}
}

// TestWorkspaceDeltaForgetDeletesUploads: forgetting a project's sync state (as project
// deletion does, after deleting its records) also deletes files its running collection
// stored in between.
func TestWorkspaceDeltaForgetDeletesUploads(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, _, pid, f, m := deltaProject(t, ae)
	hold := make(chan struct{})
	m.mu.Lock()
	m.deltaHold = hold
	m.mu.Unlock()
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync/delta", owner, nil), 202, "delta")
	var grant string
	for end := time.Now().Add(5 * time.Second); grant == "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m.mu.Lock()
		if len(m.deltas) > 0 {
			grant = m.deltas[0]["grant"].(string)
		}
		m.mu.Unlock()
	}
	if st, _ := f.upload(f.token, grant, "one.txt", []byte("1\n"), ""); st != 200 {
		t.Fatalf("upload: %d", st)
	}
	if n := projectRecords(ae, pid); n != 4 {
		t.Fatalf("records before: %d", n)
	}
	ae.gw.forgetProjectSync(pid)
	if n := projectRecords(ae, pid); n != 3 {
		t.Fatalf("records after forget: %d (the upload must be gone)", n)
	}
	close(hold)
}
