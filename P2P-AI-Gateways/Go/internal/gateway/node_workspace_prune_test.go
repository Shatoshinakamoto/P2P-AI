// node_workspace_prune_test.go covers the keep-list (node_workspace_prune.go) and the drop
// sent to a node when its project moves to another node (node_workspace.go): what the list
// holds, that it is sent once per session and only to nodes that advertise prune_v1, that
// an oversized list is not sent, and that a moved project's old node is told to drop it.
package gateway

import (
	"strings"
	"testing"
	"time"
)

// wsPruneCaps is what a Go node with both workspace features advertises.
func wsPruneCaps(maxFiles int) Map {
	c := wsCaps(maxFiles)
	c["workspace"].(Map)["features"] = []any{"sync_v1", "prune_v1"}
	return c
}

// prunesOf waits until m has received n prune commands and returns them.
func prunesOf(t *testing.T, m *materializer, n int) []Map {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m.mu.Lock()
		got := append([]Map{}, m.prunes...)
		m.mu.Unlock()
		if len(got) >= n {
			return got
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	t.Fatalf("wanted %d prune command(s), got %v", n, m.prunes)
	return nil
}

func keepOf(p Map) []string {
	var out []string
	for _, v := range p["keep"].([]any) {
		out = append(out, v.(string))
	}
	return out
}

func TestWorkspaceSyncKeepList(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Kept")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}), 200, "commit")

	// A node that advertises prune_v1 gets an empty keep-list on attach: this gateway has
	// sent it nothing, so it deletes any copy it still holds. A node without the feature
	// gets no prune command.
	plain, mp := newSyncNode(t, ae, wsCaps(100))
	f, m := newSyncNode(t, ae, wsPruneCaps(100))
	if got := prunesOf(t, m, 1); len(got) != 1 || len(keepOf(got[0])) != 0 || got[0]["origin"] != "public" {
		t.Fatalf("first keep-list: %v", got)
	}
	plain.shutdown() // only f can take the copy
	ae.gw.attach.mu.Lock()
	ae.gw.attach.peers[plain.peer].lastSeen = time.Now().Add(-time.Hour)
	ae.gw.attach.mu.Unlock()

	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "copy")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["peer_id"] != f.peer {
		t.Fatalf("copy: %v", st)
	}
	// Capabilities again in the same session: nothing more is sent.
	if st, _ := f.post("/v1/node/capabilities", f.token, Map{"peer_id": f.peer, "workspace": wsPruneCaps(100)["workspace"]}); st != 200 {
		t.Fatalf("capabilities again: %d", st)
	}
	time.Sleep(100 * time.Millisecond)
	m.mu.Lock()
	n := len(m.prunes)
	m.mu.Unlock()
	if n != 1 {
		t.Fatalf("keep-list sent twice in one session (%d)", n)
	}
	// A new session (restart) lists the copy this gateway sent to the node.
	f2, m2 := restartNode(t, f)
	if got := prunesOf(t, m2, 1); strings.Join(keepOf(got[0]), ",") != "prj-"+pid {
		t.Fatalf("keep-list after restart: %v", got)
	}
	mp.mu.Lock()
	plainPrunes := len(mp.prunes)
	mp.mu.Unlock()
	if plainPrunes != 0 {
		t.Fatalf("node without prune_v1 got %d prune command(s)", plainPrunes)
	}

	// The project moves: f2 goes silent, the next copy goes to g, and f2's queue gets a drop.
	g, mg := newSyncNode(t, ae, wsPruneCaps(100))
	prunesOf(t, mg, 1)
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "copy to f2 again")
	waitSync(t, ae, owner, pid)
	m2.mu.Lock()
	n = len(m2.drops)
	m2.mu.Unlock()
	if n != 0 {
		t.Fatalf("drop sent to the node that keeps the project (%d)", n)
	}
	f2.shutdown()
	// Offline (heartbeat timeout 5 s) but not yet forgotten (after 10 timeouts).
	ae.gw.attach.mu.Lock()
	ae.gw.attach.peers[f2.peer].lastSeen = time.Now().Add(-10 * time.Second)
	ae.gw.attach.mu.Unlock()
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "copy to g")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["peer_id"] != g.peer {
		t.Fatalf("moved copy: %v", st)
	}
	// f2 comes back: it gets the queued drop, and a keep-list without the moved project.
	f3, m3 := restartNode(t, f2)
	if got := prunesOf(t, m3, 1); len(keepOf(got[0])) != 0 {
		t.Fatalf("keep-list after the move: %v", got)
	}
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		m3.mu.Lock()
		n = len(m3.drops)
		m3.mu.Unlock()
		if n > 0 {
			break
		}
	}
	m3.mu.Lock()
	drops := append([]Map{}, m3.drops...)
	m3.mu.Unlock()
	if len(drops) != 1 || drops[0]["workspace_id"] != "prj-"+pid {
		t.Fatalf("drop on move: %v", drops)
	}
	_ = f3

	// A keep-list longer than a node accepts is not sent.
	ae.gw.attach.wsync.mu.Lock()
	for i := 0; i <= maxKeepList; i++ {
		ae.gw.attach.wsync.projects[randHex(16)] = &projectSync{PeerID: g.peer, WorkspaceID: "prj-" + randHex(16), State: "ready"}
	}
	ae.gw.attach.wsync.mu.Unlock()
	_, mg2 := restartNode(t, g)
	time.Sleep(200 * time.Millisecond)
	mg2.mu.Lock()
	n = len(mg2.prunes)
	mg2.mu.Unlock()
	if n != 0 {
		t.Fatalf("oversized keep-list sent")
	}
}

// TestGrantFilesHelper covers grantFiles/revokeGrant as other signed commands will use them:
// a grant over a key's own upload, usable only by its peer, ended by revoke.
func TestGrantFilesHelper(t *testing.T) {
	ae := syncEnv(t, nil)
	f, _ := newSyncNode(t, ae, wsPruneCaps(100))
	other, _ := newSyncNode(t, ae, wsPruneCaps(100))
	key, _ := projectKey(t, ae.env)
	content := []byte("job input\n")
	id := simpleUpload(t, ae.env, key, "in.txt", content)
	owner := ae.gw.Keys.Authenticate(key).ID
	tok, hash := ae.gw.attach.grantFiles(f.peer, owner, []syncRef{{Path: "in.txt", SHA256: sha256Hex(content), Bytes: int64(len(content)), FileID: id}}, time.Minute)
	if st, body := f.get("/v1/node/files/"+id, f.token, tok); st != 200 || string(body) != string(content) {
		t.Fatalf("granted fetch: %d %q", st, body)
	}
	if st, _ := other.get("/v1/node/files/"+id, other.token, tok); st != 403 {
		t.Fatalf("another peer: %d", st)
	}
	// A grant naming another owner's records does not reach this key's file.
	tok2, hash2 := ae.gw.attach.grantFiles(f.peer, "project:"+strings.Repeat("0", 32), []syncRef{{Path: "in.txt", SHA256: sha256Hex(content), Bytes: int64(len(content)), FileID: id}}, time.Minute)
	if st, _ := f.get("/v1/node/files/"+id, f.token, tok2); st != 404 {
		t.Fatalf("wrong owner: %d", st)
	}
	ae.gw.attach.revokeGrant(hash)
	ae.gw.attach.revokeGrant(hash2)
	if st, _ := f.get("/v1/node/files/"+id, f.token, tok); st != 403 {
		t.Fatalf("revoked grant: %d", st)
	}
	// An expired grant is refused too.
	tok3, _ := ae.gw.attach.grantFiles(f.peer, owner, []syncRef{{Path: "in.txt", SHA256: sha256Hex(content), Bytes: int64(len(content)), FileID: id}}, -time.Second)
	if st, _ := f.get("/v1/node/files/"+id, f.token, tok3); st != 403 {
		t.Fatalf("expired grant: %d", st)
	}
}
