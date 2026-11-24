package gateway

// drafts_sync_test.go -- sync through drafts (ADR-035 U4a, docs/features/project-drafts.md section 5):
// POST .../workspace/sync with {"draft_id"} copies a draft's files to a node, and a collection from that
// copy (POST .../workspace/sync/delta) commits into the draft, never main. Covered: the body allow-list and
// a bad id (400), viewers (403), an unknown draft (404), naming another draft than the copy's (409
// copy_not_from_draft), the copies list comparing a draft copy with its draft, and a draft promoted
// under the copy (409 draft_gone before the node does any work).

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// draftFile downloads one file of a draft.
func draftFile(t *testing.T, ae *attachEnv, key, pid, did, p string) string {
	t.Helper()
	return mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/drafts/"+did+"/files/"+url.PathEscape(p)+"?download=1", key, nil),
		200, "draft file "+p).text
}

func TestWorkspaceSyncThroughDrafts(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, _, pid, _, m := deltaProject(t, ae)
	viewer, viewerID := projectKey(t, ae.env)
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{viewerID: "viewer"}}), 200, "members")
	did := mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/drafts", owner, Map{"label": "run"}), 201, "draft").json["id"].(string)
	other := mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/drafts", owner, Map{}), 201, "other draft").json["id"].(string)

	// SECURITY: draft_id is an allow-listed field with a fixed grammar; anything else is 400 and
	// nothing is copied (CWE-20).
	for _, bad := range []any{Map{"draft_id": "XYZ"}, Map{"draft_id": strings.ToUpper(did)}, Map{"draft_id": 7},
		Map{"draft_id": did + "0"}, Map{"draft_id": "../" + did}} {
		r := ae.call("POST", syncPath(pid), owner, bad)
		if r.status != 400 || errCode(r) != "invalid_request" {
			t.Fatalf("body %v: %d %s", bad, r.status, r.text)
		}
	}
	// SECURITY: placing a copy is an editor action (NIST AC-3); an unknown draft is 404.
	mustStatus(t, ae.call("POST", syncPath(pid), viewer, Map{"draft_id": did}), 403, "viewer draft copy")
	mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"draft_id": strings.Repeat("0", 32)}), 404, "unknown draft")

	// The draft's copy replaces the main copy in the default slot and says where it came from.
	r := mustStatus(t, ae.call("POST", syncPath(pid), owner, Map{"draft_id": did}), 202, "draft copy")
	eq(t, r.json["draft_id"], did, "view names the draft")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["draft_id"] != did || st["version"] != float64(1) {
		t.Fatalf("draft copy: %v", st)
	}
	eq(t, ae.call("POST", syncPath(pid), owner, Map{"draft_id": did}).status, 200, "draft copy already there")

	// Naming a draft the copy was not made from is refused before the node is asked.
	r = ae.call("POST", syncPath(pid)+"/delta", owner, Map{"draft_id": other})
	if r.status != 409 || errCode(r) != "copy_not_from_draft" {
		t.Fatalf("other draft: %d %s", r.status, r.text)
	}
	mustStatus(t, ae.call("POST", syncPath(pid)+"/delta", viewer, Map{"draft_id": did}), 403, "viewer delta")

	// The node changes files; the collection commits into the draft (its version 2), main stays at v1.
	m.setTree(func(tree map[string]string) {
		tree["a.txt"] = "ALPHA\n"
		delete(tree, "b.txt")
		tree["n.txt"] = "new\n"
	})
	before := m.count()
	r = mustStatus(t, ae.call("POST", syncPath(pid)+"/delta", owner, Map{"draft_id": did}), 202, "draft delta")
	eq(t, r.json["draft_id"], did, "delta view names the draft")
	d := waitDelta(t, ae, owner, pid)
	if d["state"] != "committed" || d["version"] != float64(2) || d["draft_id"] != did || d["added"] != float64(1) ||
		d["modified"] != float64(1) || d["deleted"] != float64(1) {
		t.Fatalf("draft delta: %v", d)
	}
	files, ver := workspaceOf(t, ae, owner, pid)
	if ver != 1 || files["a.txt"] != "alpha\n" || files["b.txt"] != "beta\n" || hasKey(files, "n.txt") {
		t.Fatalf("SECURITY: main changed by a draft copy: v%v %v", ver, files)
	}
	eq(t, draftFile(t, ae, owner, pid, did, "a.txt"), "ALPHA\n", "draft a.txt")
	eq(t, draftFile(t, ae, owner, pid, did, "n.txt"), "new\n", "draft n.txt")
	mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/drafts/"+did+"/files/b.txt", owner, nil), 404, "b.txt gone from the draft")
	dv := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/drafts/"+did, owner, nil), 200, "draft").json
	eq(t, dv["version"], float64(2), "draft version")
	eq(t, dv["base_version"], float64(1), "draft base unchanged")

	// The copy is refreshed from the draft, and the copies list compares it with the draft, not main.
	for end := time.Now().Add(5 * time.Second); m.count() <= before && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["version"] != float64(2) || st["draft_id"] != did {
		t.Fatalf("refreshed draft copy: %v", st)
	}
	c := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/copies", owner, nil), 200, "copies").json["data"].([]any)[0].(map[string]any)
	if c["behind_draft"] != false || c["draft_id"] != did || hasKeyAny(c, "behind_main") {
		t.Fatalf("copies: %v", c)
	}
	// A delta without draft_id goes where the copy came from: unchanged here.
	mustStatus(t, ae.call("POST", syncPath(pid)+"/delta", owner, nil), 202, "delta without draft_id")
	if d := waitDelta(t, ae, owner, pid); d["state"] != "unchanged" || d["draft_id"] != did {
		t.Fatalf("plain delta on a draft copy: %v", d)
	}

	// Promote: main becomes the draft; the copy's draft is gone, so the list says so and a collection
	// is refused before the node uploads anything.
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/drafts/"+did+"/promote", owner, Map{"base_version": 1}), 200, "promote")
	files, ver = workspaceOf(t, ae, owner, pid)
	if ver != 2 || files["a.txt"] != "ALPHA\n" || files["n.txt"] != "new\n" {
		t.Fatalf("main after promote: v%v %v", ver, files)
	}
	c = mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/copies", owner, nil), 200, "copies").json["data"].([]any)[0].(map[string]any)
	eq(t, c["draft_gone"], true, "copies list shows the draft gone")
	deltas := deltaCount(m)
	r = ae.call("POST", syncPath(pid)+"/delta", owner, nil)
	if r.status != 409 || errCode(r) != "draft_gone" {
		t.Fatalf("delta after promote: %d %s", r.status, r.text)
	}
	eq(t, deltaCount(m), deltas, "node not asked")
	// A plain copy request moves the slot back to main.
	mustStatus(t, ae.call("POST", syncPath(pid), owner, nil), 202, "main copy again")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || hasKeyAny(st, "draft_id") || st["version"] != float64(2) {
		t.Fatalf("main copy: %v", st)
	}
}

func hasKeyAny(m map[string]any, k string) bool { _, ok := m[k]; return ok }

// deltaCount is how many workspace_delta commands the fake node got.
func deltaCount(m *materializer) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.deltas)
}
