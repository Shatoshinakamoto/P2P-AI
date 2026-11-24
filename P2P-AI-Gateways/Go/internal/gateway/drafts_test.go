// drafts_test.go covers draft lines (drafts.go, ADR-035 U1a) over HTTP: roles and outsiders, create / commit /
// read / promote / delete, version checks on both sides, garbage collection of records drafts no longer need,
// the owner-only rule for flow-file changes, tampered manifests, limits and persistence across a restart.
// SECURITY: these pin the controls in drafts.go (CWE-639, CWE-362, CWE-22, CWE-15, CWE-269, CWE-770).
package gateway

import (
	"os"
	"strings"
	"testing"
)

func draftCommit(e *env, key, pid, did string, base int, changes ...Map) resp {
	list := make([]any, len(changes))
	for i, c := range changes {
		list[i] = c
	}
	return e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/commit", key, Map{"base_version": base, "changes": list})
}

func TestDraftLifecycleAndRoles(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	ed, edID := projectKey(t, e)
	vw, vwID := projectKey(t, e)
	out, _ := projectKey(t, e)
	pid := newProject(t, e, owner, "Drafts")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{edID: "editor", vwID: "viewer"}}), 200, "members")
	fa := simpleUpload(t, e, owner, "a.txt", []byte("main A\n"))
	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "src/a.txt", "file_id": fa}), 200, "main v1")

	// Viewers and outsiders cannot create; outsiders cannot even see drafts.
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", vw, Map{}), 403, "viewer create")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", out, Map{}), 404, "outsider create")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", ed, Map{"label": "bad\x07"}), 400, "control char label")
	d := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", ed, Map{"label": "run-1"}), 201, "editor create")
	did := d.json["id"].(string)
	if d.json["base_version"] != float64(1) || d.json["version"] != float64(1) || d.json["file_count"] != float64(1) {
		t.Fatalf("draft: %s", d.text)
	}
	for _, sub := range []string{"/drafts", "/drafts/" + did, "/drafts/" + did + "/files", "/drafts/" + did + "/files/src/a.txt"} {
		mustStatus(t, e.call("GET", "/v1/projects/"+pid+sub, out, nil), 404, "outsider GET "+sub)
		mustStatus(t, e.call("GET", "/v1/projects/"+pid+sub, vw, nil), 200, "viewer GET "+sub)
	}
	mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/drafts/"+strings.Repeat("0", 32), vw, nil), 404, "unknown draft")
	mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/drafts/nothex", vw, nil), 404, "bad draft id")

	// Commits move the draft, never main.
	fb := simpleUpload(t, e, ed, "a.txt", []byte("draft B\n"))
	fc := simpleUpload(t, e, ed, "c.txt", []byte("draft C\n"))
	mustStatus(t, draftCommit(e, vw, pid, did, 1, Map{"path": "src/a.txt", "file_id": fb}), 403, "viewer commit")
	mustStatus(t, draftCommit(e, ed, pid, did, 2, Map{"path": "src/a.txt", "file_id": fb}), 409, "stale draft base")
	mustStatus(t, draftCommit(e, ed, pid, did, 1, Map{"path": "../x", "file_id": fb}), 400, "traversal")
	mustStatus(t, draftCommit(e, ed, pid, did, 1, Map{"path": "SRC/A.TXT", "file_id": fb}, Map{"path": "src/a.txt", "delete": true}), 400, "same path twice")
	r := mustStatus(t, draftCommit(e, ed, pid, did, 1, Map{"path": "src/a.txt", "file_id": fb}, Map{"path": "src/c.txt", "file_id": fc}), 200, "draft commit")
	if r.json["version"] != float64(2) || r.json["file_count"] != float64(2) || r.json["main_version"] != float64(1) {
		t.Fatalf("draft commit: %s", r.text)
	}
	if dl := e.call("GET", "/v1/projects/"+pid+"/workspace/files/src/a.txt?download=1", owner, nil); dl.text != "main A\n" {
		t.Fatalf("main changed by a draft commit: %q", dl.text)
	}
	if dl := e.call("GET", "/v1/projects/"+pid+"/drafts/"+did+"/files/src/a.txt?download=1", vw, nil); dl.text != "draft B\n" {
		t.Fatalf("draft content %q", dl.text)
	}
	// copy_from reads from the draft's own base, and a delete of a missing path is refused.
	mustStatus(t, draftCommit(e, ed, pid, did, 2, Map{"path": "nope.txt", "delete": true}), 400, "delete missing")
	mustStatus(t, draftCommit(e, ed, pid, did, 2, Map{"path": "src/c2.txt", "copy_from": "src/c.txt"}, Map{"path": "src/c.txt", "delete": true}), 200, "move in draft")

	// Promote: editor may promote ordinary changes; main version goes up, the draft disappears.
	recMainA := liveProject(t, e, ownerID, pid).Files["src/a.txt"].FileID
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", vw, Map{}), 403, "viewer promote")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", ed, Map{"base_version": 7}), 409, "wrong main base")
	p := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", ed, Map{"base_version": 1}), 200, "promote")
	if p.json["version"] != float64(2) || p.json["flow_changed"] != false || p.json["file_count"] != float64(2) {
		t.Fatalf("promote: %s", p.text)
	}
	if dl := e.call("GET", "/v1/projects/"+pid+"/workspace/files/src/c2.txt?download=1", owner, nil); dl.text != "draft C\n" {
		t.Fatalf("promoted content %q", dl.text)
	}
	if recordExists(e, pid, recMainA) {
		t.Fatal("old main record not collected after promote")
	}
	mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/drafts/"+did, owner, nil), 404, "promoted draft gone")
	if l := e.call("GET", "/v1/projects/"+pid+"/drafts", owner, nil); len(l.json["data"].([]any)) != 0 {
		t.Fatalf("drafts left: %s", l.text)
	}
	if pr := liveProject(t, e, ownerID, pid); len(pr.SnapRefs) != 0 {
		t.Fatalf("references left after promote: %v", pr.SnapRefs)
	}
}

func TestDraftPromoteConflictsAndDelete(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "Conflicts")
	fa := simpleUpload(t, e, owner, "a.txt", []byte("A\n"))
	fb := simpleUpload(t, e, owner, "b.txt", []byte("B\n"))
	fc := simpleUpload(t, e, owner, "c.txt", []byte("C\n"))
	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "a.txt", "file_id": fa}), 200, "v1")
	did := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", owner, Map{}), 201, "draft").json["id"].(string)
	mustStatus(t, draftCommit(e, owner, pid, did, 1, Map{"path": "b.txt", "file_id": fb}), 200, "draft commit")
	// Main moves on: the draft no longer promotes (it would overwrite v2).
	mustStatus(t, commitTo(e, owner, pid, 1, Map{"path": "c.txt", "file_id": fc}), 200, "main v2")
	got := mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/drafts/"+did, owner, nil), 200, "draft get")
	if got.json["main_moved"] != true {
		t.Fatalf("main_moved not shown: %s", got.text)
	}
	r := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", owner, Map{}), 409, "promote after main moved")
	if !strings.Contains(r.text, "version_conflict") {
		t.Fatalf("conflict code: %s", r.text)
	}
	// Deleting the draft releases its own records but keeps what main uses.
	recB := ""
	for _, f := range e.gw.AttachmentStore.List(projectOwnerPrefix + pid) {
		if f.Size == 2 && f.Filename == "b.txt" {
			recB = f.ID
		}
	}
	if recB == "" {
		t.Fatal("draft record not found")
	}
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/drafts/"+did, owner, nil), 200, "delete draft")
	if recordExists(e, pid, recB) {
		t.Fatal("draft-only record not collected")
	}
	pr := liveProject(t, e, ownerID, pid)
	for _, fe := range pr.Files {
		if !recordExists(e, pid, fe.FileID) {
			t.Fatal("main record collected by a draft delete")
		}
	}
	if len(pr.SnapRefs) != 0 || len(pr.Drafts) != 0 {
		t.Fatalf("leftovers: %v %v", pr.SnapRefs, pr.Drafts)
	}
	entries, _ := os.ReadDir(e.gw.projects.dir + "/" + pid + ".snapshots")
	if len(entries) != 0 {
		t.Fatalf("draft manifest files left: %d", len(entries))
	}
}

func TestDraftFlowFilesNeedOwnerConfirmation(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, _ := projectKey(t, e)
	ed, edID := projectKey(t, e)
	pid := newProject(t, e, owner, "Flow")
	mustStatus(t, e.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{edID: "editor"}}), 200, "members")
	flowFile := simpleUpload(t, e, ed, "P2P-AI.md", []byte("---\np2p_flow: 1\napprovals:\n  writes: auto-in-copy\n---\n"))
	for _, path := range []string{"P2P-AI.md", ".p2p-ai/flow.json", "AGENTS.md", "p2p-ai.MD"} {
		did := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", ed, Map{}), 201, "draft").json["id"].(string)
		mustStatus(t, draftCommit(e, ed, pid, did, 1, Map{"path": path, "file_id": flowFile}), 200, "draft writes "+path)
		// SECURITY: an editor (for example a model's key) cannot promote a change to what steers runs.
		r := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", ed, Map{"confirm_flow_change": true}), 403, "editor promotes flow change "+path)
		if !strings.Contains(r.text, "flow_change_needs_owner") {
			t.Fatalf("code: %s", r.text)
		}
		// The owner must confirm on purpose.
		r = mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", owner, Map{}), 409, "owner without confirmation "+path)
		if !strings.Contains(r.text, "flow_change_needs_confirmation") {
			t.Fatalf("code: %s", r.text)
		}
		mustStatus(t, e.call("DELETE", "/v1/projects/"+pid+"/drafts/"+did, ed, nil), 200, "discard")
	}
	did := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", ed, Map{}), 201, "draft").json["id"].(string)
	mustStatus(t, draftCommit(e, ed, pid, did, 1, Map{"path": "P2P-AI.md", "file_id": flowFile}), 200, "draft writes flow")
	p := mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", owner, Map{"confirm_flow_change": true}), 200, "owner confirms")
	if p.json["flow_changed"] != true {
		t.Fatalf("flow_changed: %s", p.text)
	}
	// Removing a flow file is a flow change too.
	did = mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", ed, Map{}), 201, "draft").json["id"].(string)
	mustStatus(t, draftCommit(e, ed, pid, did, 1, Map{"path": "P2P-AI.md", "delete": true}), 200, "draft deletes flow")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", ed, Map{}), 403, "editor promotes flow removal")
}

func TestDraftLimitsTamperAndPersistence(t *testing.T) {
	e, _ := uploadTestEnv(t, nil)
	owner, ownerID := projectKey(t, e)
	pid := newProject(t, e, owner, "Limits")
	fa := simpleUpload(t, e, owner, "a.txt", []byte("A\n"))
	mustStatus(t, commitTo(e, owner, pid, 0, Map{"path": "a.txt", "file_id": fa}), 200, "v1")
	var ids []string
	for i := 0; i < maxProjectDrafts; i++ {
		ids = append(ids, mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", owner, Map{}), 201, "draft").json["id"].(string))
	}
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts", owner, Map{}), 409, "over the draft limit")

	// A tampered manifest (unsafe path) is refused on read and on promote.
	pr := liveProject(t, e, ownerID, pid)
	mf := e.gw.projects.snapshotPath(pid, pr.Drafts[0].ManifestID)
	if err := os.WriteFile(mf, []byte(`{"../evil.txt":{"file_id":"`+pr.Files["a.txt"].FileID+`","bytes":2,"sha256":"x"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	mustStatus(t, e.call("GET", "/v1/projects/"+pid+"/drafts/"+ids[0]+"/files", owner, nil), 500, "tampered list")
	mustStatus(t, e.call("POST", "/v1/projects/"+pid+"/drafts/"+ids[0]+"/promote", owner, Map{}), 500, "tampered promote")
	if liveProject(t, e, ownerID, pid).Version != 1 {
		t.Fatal("tampered draft changed main")
	}
	// Drafts survive a restart of the store.
	st, err := NewProjectStore(e.gw.projects.dir)
	if err != nil {
		t.Fatal(err)
	}
	re, _, err := st.Get(ownerID, pid)
	if err != nil || len(re.Drafts) != maxProjectDrafts || re.Drafts[1].ManifestID == "" {
		t.Fatalf("drafts after reload: %v %d", err, len(re.Drafts))
	}
	// Deleting the project removes every draft manifest.
	mustStatus(t, e.call("DELETE", "/v1/projects/"+pid, owner, nil), 200, "delete project")
	if _, err := os.Stat(e.gw.projects.dir + "/" + pid + ".snapshots"); !os.IsNotExist(err) {
		t.Fatal("draft manifests left after project delete")
	}
}
