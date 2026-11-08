// admin_data_api_test.go covers retention and the operator data controls of
// admin_data_api.go over HTTP. The hostile and failure cases: user keys and anonymous
// callers on admin routes, malformed key and project ids, invalid list parameters,
// transfers to the admin key, a pseudo-owner or an unknown key, a full transfer target,
// content that cannot be removed, a project file that cannot be removed, and data of other
// keys that must survive a purge.
package gateway

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// adminData calls GET or DELETE /v1/admin/keys/{id}/data as the admin.
func adminData(t *testing.T, e *env, method, id string, want int) resp {
	t.Helper()
	return mustStatus(t, e.call(method, "/v1/admin/keys/"+id+"/data", adminKey, nil), want, method+" data of "+id)
}

// jnum reads a JSON number from a decoded response map.
func jnum(m any, key string) int {
	return int(m.(map[string]any)[key].(float64))
}

// near reports whether unix is within a few seconds of now+d.
func near(unix int64, d time.Duration) bool {
	want := time.Now().Add(d).Unix()
	return unix >= want-5 && unix <= want+5
}

func TestAdminDataRoutesNeedAdmin(t *testing.T) {
	e, user := uploadTestEnv(t, nil)
	id := e.gw.Keys.Authenticate(user).ID
	pid := newProject(t, e, user, "Mine")
	for _, c := range []struct{ method, path string }{
		{"GET", "/v1/admin/keys/" + id + "/data"},
		{"DELETE", "/v1/admin/keys/" + id + "/data"},
		{"GET", "/v1/admin/projects"},
		{"POST", "/v1/admin/projects/" + pid + "/owner"},
	} {
		// SECURITY: a user key, even the data's own owner, is refused (NIST AC-6).
		mustStatus(t, e.call(c.method, c.path, user, Map{"owner_key_id": id}), 403, "user key "+c.method+" "+c.path)
		mustStatus(t, e.call(c.method, c.path, "", Map{"owner_key_id": id}), 401, "no key "+c.method+" "+c.path)
	}
	// Malformed ids under the admin prefixes are not found, before any lookup.
	for _, p := range []string{"/v1/admin/keys/kXYZ/data", "/v1/admin/keys/k0123456789a/data", "/v1/admin/keys/project:" + pid + "/data",
		"/v1/admin/projects/" + strings.ToUpper(pid) + "/owner", "/v1/admin/projects/" + pid, "/v1/admin/projects/" + pid + "/owner/x"} {
		mustStatus(t, e.call("GET", p, adminKey, nil), 404, "malformed "+p)
	}
	mustStatus(t, e.call("PUT", "/v1/admin/keys/"+id+"/data", adminKey, nil), 405, "data method")
	mustStatus(t, e.call("POST", "/v1/admin/projects", adminKey, nil), 405, "list method")
	mustStatus(t, e.call("GET", "/v1/admin/projects/"+pid+"/owner", adminKey, nil), 405, "transfer method")
	// The project is untouched by all of the above.
	if p := liveProject(t, e, id, pid); p.OwnerKeyID != id {
		t.Fatalf("owner changed: %s", p.OwnerKeyID)
	}
}

func TestAdminKeyDataSummaryAndPurge(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	peer, peerID := projectKey(t, e)
	bystander, _ := projectKey(t, e)

	// The key's own data: two uploads, an artifact, an open upload session.
	f1 := simpleUpload(t, e, owner, "a.txt", []byte("alpha\n"))
	f2 := simpleUpload(t, e, owner, "b.txt", []byte("bravo\n"))
	art, err := e.gw.registerArtifact(ArtifactInfo{Owner: ownerID, Filename: "out.md"}, strings.NewReader("# out\n"))
	if err != nil {
		t.Fatal(err)
	}
	mustStatus(t, e.call("POST", "/v1/uploads", owner, Map{"filename": "c.txt", "bytes": 3, "sha256": sha256Hex([]byte("c!\n"))}), 201, "session")
	// A project it owns, with a member, a snapshot and a chat session.
	pid := newProject(t, e, owner, "Owned")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{peerID: "viewer"}}), 200, "member")
	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "a.txt", "file_id": f1}), 200, "commit")
	snap := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/snapshots", owner, Map{}), 201, "snapshot").json["id"].(string)
	sid := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/sessions", owner, Map{"title": "Chat"}), 201, "chat").json["id"].(string)
	// Another key's project where the key is an editor and placed a file.
	other := newProject(t, e, peer, "Theirs")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+other, peer, Map{"members": Map{ownerID: "editor"}}), 200, "membership")
	mustStatus(t, commitTo(e, owner, other, 0, Map{"path": "b.txt", "file_id": f2}), 200, "editor commit")
	keep := simpleUpload(t, e, bystander, "z.txt", []byte("zulu\n"))

	s := adminData(t, e, "GET", ownerID, 200).json
	if s["key_exists"] != true || jnum(s["files"], "count") != 3 || jnum(s["upload_sessions"], "count") != 1 ||
		jnum(s["upload_sessions"], "reserved_bytes") != 3 || jnum(s, "project_memberships") != 1 || s["scope"] != "this replica" {
		t.Fatalf("summary: %v", s)
	}
	owned := s["projects_owned"].([]any)
	if len(owned) != 1 || owned[0].(map[string]any)["id"] != pid || jnum(owned[0], "file_count") != 1 ||
		jnum(owned[0], "member_count") != 1 || jnum(owned[0], "snapshot_count") != 1 {
		t.Fatalf("owned: %v", owned)
	}
	// SECURITY: the summary carries counts and project names only, never file names.
	if raw := adminData(t, e, "GET", ownerID, 200).text; strings.Contains(raw, "a.txt") || strings.Contains(raw, "out.md") {
		t.Fatalf("summary leaks file names: %s", raw)
	}
	if s := adminData(t, e, "GET", "k0000000000", 200).json; s["key_exists"] != false || jnum(s["files"], "count") != 0 {
		t.Fatalf("unknown key summary: %v", s)
	}

	// Deleting the key revokes it and reports what it leaves behind.
	d := mustStatus(t, e.call("DELETE", "/v1/admin/keys/"+ownerID, adminKey, nil), 200, "delete key")
	kept, okKept := d.json["data_kept"].(map[string]any)
	if d.json["deleted"] != true || !okKept || kept["key_exists"] != false || jnum(kept["files"], "count") != 3 {
		t.Fatalf("delete key: %s", d.text)
	}
	mustStatus(t, e.call("GET", "/v1/files", owner, nil), 401, "deleted key")

	// One record cannot be removed: the purge says so and keeps it for a retry.
	stuck := filepath.Join(e.gw.Cfg.AttachmentDir, f2)
	if err := os.Remove(stuck); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(stuck, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	p := adminData(t, e, "DELETE", ownerID, 200).json
	if p["complete"] != false || jnum(p, "records_not_removed") != 1 || jnum(p, "files_deleted") != 3 ||
		jnum(p, "upload_sessions_aborted") != 1 || jnum(p, "projects_deleted") != 1 || jnum(p, "memberships_removed") != 1 {
		t.Fatalf("partial purge: %v", p)
	}
	if _, err := e.gw.AttachmentStore.Get(ownerID, f2); err != nil {
		t.Fatalf("unremovable record dropped from the index: %v", err)
	}
	_ = os.RemoveAll(stuck)
	p = adminData(t, e, "DELETE", ownerID, 200).json
	if p["complete"] != true || jnum(p, "files_deleted") != 1 || jnum(p, "projects_deleted") != 0 {
		t.Fatalf("retry purge: %v", p)
	}

	// Everything of the key is gone, from the index and from the disk.
	for _, id := range []string{f1, f2, art.ID} {
		if _, err := os.Stat(filepath.Join(e.gw.Cfg.AttachmentDir, id)); !os.IsNotExist(err) {
			t.Fatalf("content %s still on disk", id)
		}
	}
	if n, b := e.gw.AttachmentStore.OwnerStats(ownerID); n != 0 || b != 0 {
		t.Fatalf("records left: %d %d", n, b)
	}
	// The index on disk agrees: a restart does not bring the records back.
	reloaded, err := NewAttachmentStore(e.gw.Cfg.AttachmentDir, 100000)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := reloaded.OwnerStats(ownerID); n != 0 {
		t.Fatalf("purged records back after reload: %d", n)
	}
	if n, _ := reloaded.OwnerStats(projectOwnerPrefix + other); n != 1 {
		t.Fatalf("other project's record lost after reload: %d", n)
	}
	if n := len(e.gw.AttachmentStore.List(projectOwnerPrefix + pid)); n != 0 {
		t.Fatalf("workspace records left: %d", n)
	}
	if n, _ := e.gw.uploads.mgr.OwnerUsage(ownerID); n != 0 {
		t.Fatalf("upload sessions left: %d", n)
	}
	for _, path := range []string{filepath.Join(e.gw.projects.dir, pid+".json"), filepath.Dir(e.gw.projects.snapshotPath(pid, snap))} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", path)
		}
	}
	if e.gw.projects.SessionProject(sid) != "" {
		t.Fatal("chat session of a purged project left behind")
	}
	// Other keys' data survives, including the file the key placed into their project.
	mustStatus(t, e.call("GET", "/v1/projects/"+pid, peer, nil), 404, "purged project for its old member")
	theirs := liveProject(t, e, peerID, other)
	if _, member := theirs.Members[ownerID]; member || theirs.Files["b.txt"] == nil {
		t.Fatalf("other project: members %v files %v", theirs.Members, theirs.Files)
	}
	if dl := e.call("GET", "/v1/projects/"+other+"/workspace/files/b.txt?download=1", peer, nil); dl.status != 200 || dl.text != "bravo\n" {
		t.Fatalf("other project's file: %d %q", dl.status, dl.text)
	}
	mustStatus(t, e.call("GET", "/v1/files/"+keep, bystander, nil), 200, "bystander file")

	// A repeated purge is a no-op that still reports complete.
	if p := adminData(t, e, "DELETE", ownerID, 200).json; p["complete"] != true || jnum(p, "files_deleted") != 0 {
		t.Fatalf("repeat purge: %v", p)
	}
}

func TestAdminPurgeReportsProjectStoreError(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "Stuck")
	// A project file that cannot be removed (a non-empty directory in its place).
	pf := filepath.Join(e.gw.projects.dir, pid+".json")
	if err := os.Remove(pf); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(pf, "x"), 0o700); err != nil {
		t.Fatal(err)
	}
	p := adminData(t, e, "DELETE", ownerID, 200).json
	if p["complete"] != false || p["project_store_error"] != true || jnum(p, "projects_deleted") != 0 {
		t.Fatalf("purge with stuck project: %v", p)
	}
	// SECURITY: the project is still listed, so nothing is reported deleted that exists.
	mustStatus(t, e.call("GET", "/v1/projects/"+pid, owner, nil), 200, "stuck project still there")
	_ = os.RemoveAll(pf)
	if p := adminData(t, e, "DELETE", ownerID, 200).json; p["complete"] != true || jnum(p, "projects_deleted") != 1 {
		t.Fatalf("retry: %v", p)
	}
}

func TestAdminProjectListAndTransfer(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	a, aID := projectKey(t, e)
	b, bID := projectKey(t, e)
	c, cID := projectKey(t, e)
	p1 := newProject(t, e, a, "One")
	newProject(t, e, a, "Two")
	newProject(t, e, b, "Three")
	orphan := newProject(t, e, c, "Orphan")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+p1, a, Map{"members": Map{bID: "viewer"}}), 200, "member")
	mustStatus(t, commitTo(e, a, p1, 0, Map{"path": "w.txt", "file_id": simpleUpload(t, e, a, "w.txt", []byte("workspace\n"))}), 200, "commit")
	mustStatus(t, e.call("DELETE", "/v1/admin/keys/"+cID, adminKey, nil), 200, "delete key c")

	// Parameter validation (CWE-400: limit is bounded).
	for _, q := range []string{"limit=0", "limit=1001", "limit=x", "offset=-1", "offset=x", "owner=bad", "owner=project:" + p1} {
		mustStatus(t, e.call("GET", "/v1/admin/projects?"+q, adminKey, nil), 400, "list "+q)
	}
	l := mustStatus(t, e.call("GET", "/v1/admin/projects", adminKey, nil), 200, "list").json
	if jnum(l, "total") != 4 || len(l["data"].([]any)) != 4 || jnum(l, "limit") != 200 {
		t.Fatalf("list: %v", l)
	}
	if l := e.call("GET", "/v1/admin/projects?owner="+aID, adminKey, nil).json; jnum(l, "total") != 2 {
		t.Fatalf("owner filter: %v", l)
	}
	if l := e.call("GET", "/v1/admin/projects?limit=1&offset=1", adminKey, nil).json; jnum(l, "total") != 4 || len(l["data"].([]any)) != 1 {
		t.Fatalf("page: %v", l)
	}
	if l := e.call("GET", "/v1/admin/projects?offset=99", adminKey, nil).json; jnum(l, "total") != 4 || len(l["data"].([]any)) != 0 || jnum(l, "offset") != 4 {
		t.Fatalf("past the end: %v", l)
	}
	l = e.call("GET", "/v1/admin/projects?orphaned=1", adminKey, nil).json
	data := l["data"].([]any)
	if len(data) != 1 || data[0].(map[string]any)["id"] != orphan || data[0].(map[string]any)["owner_exists"] != false {
		t.Fatalf("orphaned: %v", l)
	}
	// Newest first; projects created in the same second are ordered by id.
	all := e.call("GET", "/v1/admin/projects", adminKey, nil).json["data"].([]any)
	for i := 1; i < len(all); i++ {
		prev, cur := all[i-1].(map[string]any), all[i].(map[string]any)
		pc, cc := prev["created_at"].(float64), cur["created_at"].(float64)
		if pc < cc || (pc == cc && prev["id"].(string) < cur["id"].(string)) {
			t.Fatalf("list order at %d: %v then %v", i, prev, cur)
		}
	}
	// Metadata only: no manifests or file names in the listing.
	if raw := e.call("GET", "/v1/admin/projects", adminKey, nil).text; strings.Contains(raw, "w.txt") {
		t.Fatalf("listing leaks file names: %s", raw)
	}

	// Transfer targets: only an existing user key (NIST AC-6).
	for name, to := range map[string]any{"admin key": "admin-root", "pseudo-owner": projectOwnerPrefix + p1,
		"unknown key": "k0000000000", "deleted key": cID, "missing": nil, "not text": 7} {
		mustStatus(t, e.call("POST", "/v1/admin/projects/"+p1+"/owner", adminKey, Map{"owner_key_id": to}), 400, "transfer to "+name)
	}
	mustStatus(t, e.call("POST", "/v1/admin/projects/"+strings.Repeat("0", 32)+"/owner", adminKey, Map{"owner_key_id": bID}), 404, "unknown project")

	aBefore, bBefore := e.gw.ownerUsedBytes(aID), e.gw.ownerUsedBytes(bID)
	r := mustStatus(t, e.call("POST", "/v1/admin/projects/"+p1+"/owner", adminKey, Map{"owner_key_id": bID}), 200, "transfer").json
	if r["owner_key_id"] != bID || r["previous_owner_key_id"] != aID || r["role"] != "owner" {
		t.Fatalf("transfer: %v", r)
	}
	if m := r["members"].(map[string]any); len(m) != 0 {
		t.Fatalf("new owner still listed as member: %v", m)
	}
	// The new owner manages it; the old owner lost access; quota moves with it.
	mustStatus(t, e.call("PATCH", "/v1/projects/"+p1, b, Map{"name": "Mine now"}), 200, "new owner manages")
	mustStatus(t, e.call("GET", "/v1/projects/"+p1, a, nil), 404, "old owner")
	const wsBytes = int64(len("workspace\n"))
	if got := e.gw.ownerUsedBytes(aID); got != aBefore-wsBytes {
		t.Fatalf("old owner usage %d want %d", got, aBefore-wsBytes)
	}
	if got := e.gw.ownerUsedBytes(bID); got != bBefore+wsBytes {
		t.Fatalf("new owner usage %d want %d", got, bBefore+wsBytes)
	}
	// An orphan gets a new owner and leaves the orphan list.
	mustStatus(t, e.call("POST", "/v1/admin/projects/"+orphan+"/owner", adminKey, Map{"owner_key_id": aID}), 200, "adopt orphan")
	if l := e.call("GET", "/v1/admin/projects?orphaned=true", adminKey, nil).json; jnum(l, "total") != 0 {
		t.Fatalf("orphan still listed: %v", l)
	}
	// Survives a restart.
	ps, err := NewProjectStore(e.gw.projects.dir)
	if err != nil {
		t.Fatal(err)
	}
	if pr, _, err := ps.Get(bID, p1); err != nil || pr.OwnerKeyID != bID {
		t.Fatalf("after reload: %v %+v", err, pr)
	}
	if pr, _, err := ps.Get(aID, orphan); err != nil || pr.OwnerKeyID != aID {
		t.Fatalf("adopted orphan after reload: %v %+v", err, pr)
	}
}

func TestAdminTransferRespectsProjectCap(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	a, _ := projectKey(t, e)
	_, fullID := projectKey(t, e)
	pid := newProject(t, e, a, "Extra")
	for i := 0; i < maxProjectsPerKey; i++ {
		if _, err := e.gw.projects.Create(fullID, "p", ""); err != nil {
			t.Fatal(err)
		}
	}
	// SECURITY: a transfer cannot push a key past its project cap (CWE-770).
	if r := e.call("POST", "/v1/admin/projects/"+pid+"/owner", adminKey, Map{"owner_key_id": fullID}); r.status == 200 {
		t.Fatalf("transfer past the cap: %s", r.text)
	}
}

func TestRetentionConfigAndExpiry(t *testing.T) {
	for _, v := range []string{"60", "-1", "3600.5", "315360001", "abc"} {
		for _, k := range []string{"GATEWAY_FILE_RETENTION_SEC", "GATEWAY_ARTIFACT_RETENTION_SEC"} {
			env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, k: v}
			if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil {
				t.Errorf("%s=%s accepted", k, v)
			}
		}
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_FILE_RETENTION_SEC": "86400", "GATEWAY_ARTIFACT_RETENTION_SEC": "0"}
	if c, err := ConfigFromEnv(func(s string) string { return env[s] }); err != nil || c.FileRetentionSec != 86400 || c.ArtifactRetentionSec != 0 {
		t.Fatalf("valid retention: %v %v %v", err, c.FileRetentionSec, c.ArtifactRetentionSec)
	}

	// Off by default: nothing expires.
	e0, k0 := uploadTestEnv(t, nil)
	if rec, _ := e0.gw.AttachmentStore.Get(e0.gw.Keys.Authenticate(k0).ID, simpleUpload(t, e0, k0, "a.txt", []byte("a\n"))); rec.ExpiresAtUnix != 0 {
		t.Fatalf("expiry without retention: %d", rec.ExpiresAtUnix)
	}

	e, key := uploadTestEnv(t, func(c *Config) { c.FileRetentionSec, c.ArtifactRetentionSec = 7200, 3600 })
	owner := e.gw.Keys.Authenticate(key).ID
	get := func(id string) *Attachment {
		t.Helper()
		rec, err := e.gw.AttachmentStore.Get(owner, id)
		if err != nil {
			t.Fatal(err)
		}
		return rec
	}
	simple := simpleUpload(t, e, key, "a.txt", []byte("retained\n"))
	if rec := get(simple); !near(rec.ExpiresAtUnix, 2*time.Hour) {
		t.Fatalf("simple upload expiry %d", rec.ExpiresAtUnix)
	}
	done := uploadAll(t, e, key, "s.txt", []byte("session upload\n"))
	if done.status != 200 {
		t.Fatalf("session upload: %d %s", done.status, done.text)
	}
	if rec := get(done.json["file_id"].(string)); !near(rec.ExpiresAtUnix, 2*time.Hour) {
		t.Fatalf("session upload expiry %d", rec.ExpiresAtUnix)
	}
	if g := e.call("GET", "/v1/files/"+simple, key, nil); g.json["expires_at"] == nil {
		t.Fatalf("expires_at not shown: %s", g.text)
	}
	art, err := e.gw.registerArtifact(ArtifactInfo{Owner: owner, Filename: "o.txt"}, strings.NewReader("o\n"))
	if err != nil || !near(art.ExpiresAtUnix, time.Hour) {
		t.Fatalf("artifact expiry: %v %d", err, art.ExpiresAtUnix)
	}
	// A caller-given lifetime wins over the default.
	if long, err := e.gw.registerArtifact(ArtifactInfo{Owner: owner, Filename: "l.txt", TTL: 5 * time.Hour}, strings.NewReader("l\n")); err != nil || !near(long.ExpiresAtUnix, 5*time.Hour) {
		t.Fatalf("artifact own ttl: %v", err)
	}

	// Workspace records follow their project, not the retention of their source upload.
	pid := newProject(t, e, key, "Kept")
	mustStatus(t, commitTo(e, key, pid, 0, Map{"path": "a.txt", "file_id": simple}), 200, "commit")
	wsID := liveProject(t, e, owner, pid).Files["a.txt"].FileID
	if rec, err := e.gw.AttachmentStore.Get(projectOwnerPrefix+pid, wsID); err != nil || rec.ExpiresAtUnix != 0 {
		t.Fatalf("workspace record expiry: %v %+v", err, rec)
	}
	// The source expires and is swept; the workspace copy stays readable.
	e.gw.AttachmentStore.mu.Lock()
	e.gw.AttachmentStore.items[simple].ExpiresAtUnix = time.Now().Add(-time.Second).Unix()
	e.gw.AttachmentStore.mu.Unlock()
	if n := e.gw.AttachmentStore.Sweep(time.Now()); n != 1 {
		t.Fatalf("swept %d", n)
	}
	mustStatus(t, e.call("GET", "/v1/files/"+simple, key, nil), 404, "expired upload")
	if dl := e.call("GET", "/v1/projects/"+pid+"/workspace/files/a.txt?download=1", key, nil); dl.status != 200 || dl.text != "retained\n" {
		t.Fatalf("workspace copy after source expiry: %d %q", dl.status, dl.text)
	}
}
