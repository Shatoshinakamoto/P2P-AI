// node_workspace_test.go covers copying a project's workspace onto an attached node
// (node_workspace.go) with the fake NODE-SPEC node of node_attach_test.go. The hostile and
// failure cases: viewers, outsiders and the feature turned off; nodes without the feature
// or with too-small limits; fetches with no session, another peer's session, a wrong or
// malformed grant, a file outside the grant or a grant that has ended; node results that
// report failure, unknown codes or a different manifest; a second copy while one runs; a
// node that goes offline; and the cleanup of the node's copy when the project is deleted.
package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// syncEnv is an attachment gateway with workspace sync on and permissive key rate limits.
func syncEnv(t *testing.T, mod func(*Config)) *attachEnv {
	t.Helper()
	old := syncPollInterval
	syncPollInterval = 100 * time.Millisecond
	t.Cleanup(func() { syncPollInterval = old })
	return setupAttach(t, func(c *Config) {
		c.WorkspaceSync = true
		c.KeyRateRPS, c.KeyRateBurst = 1000, 1000
		if mod != nil {
			mod(c)
		}
	})
}

// wsCaps is what a node that can hold workspaces advertises.
func wsCaps(maxFiles int) Map {
	return Map{"workspace": Map{"features": []any{"sync_v1"}, "max_files": maxFiles, "max_bytes": 1 << 30, "max_file_bytes": 1 << 20}}
}

// get fetches a node-listener path with the session token and a grant.
func (f *fakeNode) get(path, token, grant string) (int, []byte) {
	req, _ := http.NewRequest("GET", f.url+path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if grant != "" {
		req.Header.Set("X-P2P-Grant", grant)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return -1, nil
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, b
}

// testManifest recomputes the manifest digest independently of manifestDigest.
func testManifest(files []any) string {
	type ent struct {
		p, s string
		b    int64
	}
	var l []ent
	for _, x := range files {
		m := x.(Map)
		l = append(l, ent{m["path"].(string), m["sha256"].(string), int64(m["bytes"].(float64))})
	}
	sort.Slice(l, func(i, j int) bool { return l[i].p < l[j].p })
	h := sha256.New()
	for _, e := range l {
		io.WriteString(h, e.p+"\n"+e.s+"\n"+strconv.FormatInt(e.b, 10)+"\n")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// materializer is a fake node's handler for workspace commands. It downloads and checks
// every file, then answers like the Go node (or as reply says).
type materializer struct {
	mu     sync.Mutex
	f      *fakeNode
	cmds   []Map
	drops  []Map
	prunes []Map
	got    map[string]string // path -> content of the last copy
	reply  func(body Map, res Map) Map
	hold   chan struct{} // when set, the answer waits until it is closed
	// workspace_delta (node_workspace_delta_test.go): got is the node's folder; deltaReply
	// may change the answer and deltaHold delays it.
	deltas     []Map
	deltaReply func(body Map, res Map) Map
	deltaHold  chan struct{}
}

func (m *materializer) handle(cmd Map) {
	cid := cmd["command_id"].(string)
	switch cmd["type"] {
	case "workspace_drop":
		m.mu.Lock()
		m.drops = append(m.drops, cmd["workspace_drop"].(Map))
		m.mu.Unlock()
		m.f.post("/v1/node/command_result", m.f.token, Map{"command_id": cid, "ok": true})
	case "workspace_prune":
		m.mu.Lock()
		m.prunes = append(m.prunes, cmd["workspace_prune"].(Map))
		m.mu.Unlock()
		m.f.post("/v1/node/command_result", m.f.token, Map{"command_id": cid, "ok": true})
	case "workspace_delta":
		m.delta(cid, cmd["workspace_delta"].(Map))
	case "workspace_materialize":
		body := cmd["workspace_materialize"].(Map)
		m.mu.Lock()
		m.cmds = append(m.cmds, body)
		hold, reply := m.hold, m.reply
		m.mu.Unlock()
		go func() {
			if hold != nil {
				<-hold
			}
			got := map[string]string{}
			files := body["files"].([]any)
			var total int64
			res := Map{"command_id": cid, "ok": true}
			for _, x := range files {
				fm := x.(Map)
				st, data := m.f.get("/v1/node/files/"+fm["file_id"].(string), m.f.token, body["grant"].(string))
				if st != 200 || sha256Hex(data) != fm["sha256"] {
					res = Map{"command_id": cid, "ok": false, "error": Map{"code": "data_loss", "message": "x"}}
					break
				}
				got[fm["path"].(string)] = string(data)
				total += int64(len(data))
			}
			if res["ok"] == true {
				res["workspace_id"], res["version"], res["files"], res["bytes"] = body["workspace_id"], body["version"], len(files), total
				res["manifest_sha256"], res["fetched"], res["reused"] = testManifest(files), len(files), 0
			}
			if reply != nil {
				res = reply(body, res)
			}
			m.mu.Lock()
			m.got = got
			m.mu.Unlock()
			m.f.post("/v1/node/command_result", m.f.token, res)
		}()
	}
}

func (m *materializer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.cmds)
}

// newSyncNode attaches a fake node with the workspace feature and starts it.
func newSyncNode(t *testing.T, ae *attachEnv, caps Map) (*fakeNode, *materializer) {
	f := newFakeNode(t, ae)
	m := &materializer{f: f}
	f.extraCaps, f.onCmd = caps, m.handle
	f.attach(enroll)
	f.run()
	t.Cleanup(f.shutdown)
	return f, m
}

// waitSync polls GET .../workspace/sync until the state is not pending.
func waitSync(t *testing.T, ae *attachEnv, key, pid string) Map {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/sync", key, nil), 200, "sync state")
		if r.json["state"] != "pending" {
			return r.json
		}
	}
	t.Fatal("copy still pending")
	return nil
}

func TestWorkspaceSyncEndToEnd(t *testing.T) {
	ae := syncEnv(t, nil)
	f, m := newSyncNode(t, ae, wsCaps(100))
	owner, _ := projectKey(t, ae.env)
	viewer, viewerID := projectKey(t, ae.env)
	outsider, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Synced")
	mustStatus(t, ae.call("PATCH", "/v1/projects/"+pid, owner, Map{"members": Map{viewerID: "viewer"}}), 200, "member")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	b := simpleUpload(t, ae.env, owner, "b.txt", []byte("bravo\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}, Map{"path": "src/b.txt", "file_id": b}), 200, "commit")

	if r := mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/sync", viewer, nil), 200, "no copy yet"); r.json["state"] != "none" {
		t.Fatalf("initial state: %s", r.text)
	}
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", viewer, nil), 403, "viewer starts a copy")
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", outsider, nil), 404, "outsider")
	mustStatus(t, ae.call("GET", "/v1/projects/"+pid+"/workspace/sync", outsider, nil), 404, "outsider state")
	r := mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "start")
	if r.json["state"] != "pending" || r.json["peer_id"] != f.peer || r.json["workspace_id"] != "prj-"+pid || r.json["version"] != float64(1) {
		t.Fatalf("start: %s", r.text)
	}
	st := waitSync(t, ae, viewer, pid)
	if st["state"] != "ready" || st["file_count"] != float64(2) || st["bytes"] != float64(12) || st["files_fetched"] != float64(2) {
		t.Fatalf("ready: %v", st)
	}
	m.mu.Lock()
	cmd, got := m.cmds[0], m.got
	m.mu.Unlock()
	if got["a.txt"] != "alpha\n" || got["src/b.txt"] != "bravo\n" || cmd["origin"] != "public" || cmd["project_id"] != pid {
		t.Fatalf("node received %v from %v", got, cmd)
	}
	grant := cmd["grant"].(string)
	file0 := cmd["files"].([]any)[0].(Map)["file_id"].(string)
	// SECURITY: the grant ended with the copy (CWE-613).
	if st, _ := f.get("/v1/node/files/"+file0, f.token, grant); st != 403 {
		t.Fatalf("ended grant: %d", st)
	}

	// Same version again: answered at once, nothing sent.
	if r := mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 200, "unchanged"); r.json["state"] != "ready" || m.count() != 1 {
		t.Fatalf("unchanged: %s (%d commands)", r.text, m.count())
	}
	// A new version is copied again.
	c := simpleUpload(t, ae.env, owner, "c.txt", []byte("charlie\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 1, Map{"path": "c.txt", "file_id": c}), 200, "commit 2")
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "start 2")
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["version"] != float64(2) || st["file_count"] != float64(3) || m.count() != 2 {
		t.Fatalf("second copy: %v", st)
	}

	// Deleting the project tells the node to drop its copy.
	mustStatus(t, ae.call("DELETE", "/v1/projects/"+pid, owner, nil), 200, "delete project")
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		m.mu.Lock()
		n := len(m.drops)
		m.mu.Unlock()
		if n == 1 {
			break
		}
	}
	m.mu.Lock()
	drops := append([]Map{}, m.drops...)
	m.mu.Unlock()
	if len(drops) != 1 || drops[0]["workspace_id"] != "prj-"+pid {
		t.Fatalf("drops: %v", drops)
	}
}

func TestWorkspaceSyncGrantChecks(t *testing.T) {
	ae := syncEnv(t, nil)
	f, m := newSyncNode(t, ae, wsCaps(100))
	other, _ := newSyncNode(t, ae, nil) // attached, but without the feature
	owner, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Granted")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	notGranted := simpleUpload(t, ae.env, owner, "secret.txt", []byte("secret\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}), 200, "commit")
	m.mu.Lock()
	m.hold = make(chan struct{})
	m.mu.Unlock()
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 202, "start")
	for end := time.Now().Add(5 * time.Second); m.count() == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	m.mu.Lock()
	cmd := m.cmds[0]
	m.mu.Unlock()
	grant := cmd["grant"].(string)
	fid := cmd["files"].([]any)[0].(Map)["file_id"].(string)
	wsRecord := liveProject(t, ae.env, ae.gw.Keys.Authenticate(owner).ID, pid).Files["a.txt"].FileID
	if fid != wsRecord {
		t.Fatalf("command names %s, the workspace record is %s", fid, wsRecord)
	}
	// SECURITY: only the right peer, with its session and this grant, gets this file.
	for name, c := range map[string]struct {
		node        *fakeNode
		path, token string
		grant       string
		want        int
	}{
		"no session":         {f, "/v1/node/files/" + fid, "", grant, 401},
		"other peer":         {other, "/v1/node/files/" + fid, other.token, grant, 403},
		"wrong grant":        {f, "/v1/node/files/" + fid, f.token, strings.Repeat("0", 64), 403},
		"malformed grant":    {f, "/v1/node/files/" + fid, f.token, "x", 404},
		"no grant":           {f, "/v1/node/files/" + fid, f.token, "", 404},
		"file not granted":   {f, "/v1/node/files/" + notGranted, f.token, grant, 403},
		"user file id":       {f, "/v1/node/files/" + a, f.token, grant, 403},
		"malformed id":       {f, "/v1/node/files/../../etc/passwd", f.token, grant, 404},
		"uppercase id":       {f, "/v1/node/files/" + strings.ToUpper(fid), f.token, grant, 404},
		"granted, own token": {f, "/v1/node/files/" + fid, f.token, grant, 200},
	} {
		st, body := c.node.get(c.path, c.token, c.grant)
		if st != c.want {
			t.Errorf("%s: %d want %d", name, st, c.want)
		}
		if st == 200 && string(body) != "alpha\n" {
			t.Errorf("%s: body %q", name, body)
		}
		if st != 200 && strings.Contains(string(body), "alpha") {
			t.Errorf("%s: content leaked in a refusal", name)
		}
	}
	// A record that no longer matches the signed list (index damage) is refused, not sent.
	store := ae.gw.AttachmentStore
	store.mu.Lock()
	orig := store.items[fid].SHA256
	store.items[fid].SHA256 = strings.Repeat("0", 64)
	store.mu.Unlock()
	if st, _ := f.get("/v1/node/files/"+fid, f.token, grant); st != 409 {
		t.Errorf("changed record: %d", st)
	}
	store.mu.Lock()
	store.items[fid].SHA256 = orig
	store.mu.Unlock()
	// A second copy while one runs is refused; the first then completes.
	mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 409, "second copy")
	close(m.hold)
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" {
		t.Fatalf("after hold: %v", st)
	}
}

func TestWorkspaceSyncFailures(t *testing.T) {
	ae := syncEnv(t, nil)
	owner, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Failing")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	b := simpleUpload(t, ae.env, owner, "b.txt", []byte("bravo\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}, Map{"path": "b.txt", "file_id": b}), 200, "commit")
	start := func(want int) resp {
		t.Helper()
		return mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), want, "start")
	}
	// No node can hold it: one without capabilities, one with limits but another feature,
	// one whose limits are too small.
	newSyncNode(t, ae, nil)
	other := wsCaps(100)
	other["workspace"].(Map)["features"] = []any{"sync_v2"}
	newSyncNode(t, ae, other)
	small, _ := newSyncNode(t, ae, wsCaps(1))
	if r := start(503); r.json["error"].(map[string]any)["code"] != "no_capacity" {
		t.Fatalf("no capacity: %s", r.text)
	}
	small.shutdown()

	_, m := newSyncNode(t, ae, wsCaps(100))
	for name, c := range map[string]struct {
		reply func(body, res Map) Map
		want  string
	}{
		"node failure": {func(_, res Map) Map {
			return Map{"command_id": res["command_id"], "ok": false, "error": Map{"code": "data_loss", "message": "/home/x/secret"}}
		}, "data_loss"},
		"unknown code": {func(_, res Map) Map {
			return Map{"command_id": res["command_id"], "ok": false, "error": Map{"code": "<script>", "message": "x"}}
		}, "node_error"},
		"wrong manifest": {func(_, res Map) Map { res["manifest_sha256"] = strings.Repeat("0", 64); return res }, "manifest_mismatch"},
		"wrong version":  {func(_, res Map) Map { res["version"] = 99; return res }, "manifest_mismatch"},
		"wrong count":    {func(_, res Map) Map { res["files"] = 1; return res }, "manifest_mismatch"},
		"wrong id":       {func(_, res Map) Map { res["workspace_id"] = "prj-other"; return res }, "manifest_mismatch"},
	} {
		m.mu.Lock()
		m.reply = c.reply
		m.mu.Unlock()
		start(202)
		st := waitSync(t, ae, owner, pid)
		if st["state"] != "failed" || st["error"] != c.want {
			t.Errorf("%s: %v", name, st)
		}
		if strings.Contains(ae.call("GET", "/v1/projects/"+pid+"/workspace/sync", owner, nil).text, "secret") {
			t.Errorf("%s: node text shown to the user", name)
		}
	}
	// The node goes silent during a copy.
	m.mu.Lock()
	m.reply, m.hold = nil, make(chan struct{})
	m.mu.Unlock()
	start(202)
	m.f.shutdown()
	ae.gw.attach.mu.Lock()
	ae.gw.attach.peers[m.f.peer].lastSeen = time.Now().Add(-time.Hour)
	ae.gw.attach.mu.Unlock()
	if st := waitSync(t, ae, owner, pid); st["state"] != "failed" || st["error"] != "node_offline" {
		t.Fatalf("offline: %v", st)
	}
	close(m.hold)
	ae.gw.attach.wsync.mu.Lock()
	grants, pending := len(ae.gw.attach.wsync.grants), ae.gw.attach.wsync.pending
	ae.gw.attach.wsync.mu.Unlock()
	if grants != 0 || pending != 0 {
		t.Fatalf("left over: %d grant(s), %d pending", grants, pending)
	}
}

// restartNode attaches a new fake node with f's identity, as a restarted node process
// does. The old one keeps heartbeating with its dead session and gets 401.
func restartNode(t *testing.T, f *fakeNode) (*fakeNode, *materializer) {
	t.Helper()
	// A real restart ends the old process. Stop the old fake node's heartbeat loop now (without
	// waiting: it may be parked in a held command) so it stops sending its superseded session
	// token. Each of those 401s counts as a failed authentication for 127.0.0.1, and on a slow
	// machine they reached the lockout and refused the owner's next request (429 locked_out).
	select {
	case <-f.stop:
	default:
		close(f.stop)
	}
	n := &fakeNode{t: t, url: f.url, gwPub: f.gwPub, gwID: f.gwID, priv: f.priv, pub: f.pub, peer: f.peer,
		reply: f.reply, stop: make(chan struct{}), done: make(chan struct{})}
	m := &materializer{f: n}
	n.extraCaps, n.onCmd = f.extraCaps, m.handle
	n.attach(enroll)
	n.run()
	t.Cleanup(n.shutdown)
	return n, m
}

func TestWorkspaceSyncNodeRestart(t *testing.T) {
	ae := syncEnv(t, nil)
	f, m := newSyncNode(t, ae, wsCaps(100))
	owner, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Restart")
	a := simpleUpload(t, ae.env, owner, "a.txt", []byte("alpha\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 0, Map{"path": "a.txt", "file_id": a}), 200, "commit")
	copyNow := func(want int) resp {
		t.Helper()
		return mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), want, "sync")
	}
	copyNow(202)
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" {
		t.Fatalf("first copy: %v", st)
	}

	// The node restarts (its workspace folder may be a tmpfs): the copy is no longer counted
	// as present, and the next request sends it again instead of answering "ready".
	f2, m2 := restartNode(t, f)
	if st := waitSync(t, ae, owner, pid); st["state"] != "stale" || st["error"] != "node_restarted" {
		t.Fatalf("after restart: %v", st)
	}
	copyNow(202)
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || m2.count() != 1 || m.count() != 1 {
		t.Fatalf("copy after restart: %v (old node %d, new node %d commands)", st, m.count(), m2.count())
	}
	if r := copyNow(200); r.json["state"] != "ready" || m2.count() != 1 {
		t.Fatalf("unchanged after re-copy: %s", r.text)
	}

	// A restart during a copy fails it at the next poll, not at the 15-minute deadline.
	m2.mu.Lock()
	m2.hold = make(chan struct{})
	m2.mu.Unlock()
	b := simpleUpload(t, ae.env, owner, "b.txt", []byte("bravo\n"))
	mustStatus(t, commitTo(ae.env, owner, pid, 1, Map{"path": "b.txt", "file_id": b}), 200, "commit 2")
	copyNow(202)
	for end := time.Now().Add(5 * time.Second); m2.count() < 2 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
	}
	_, m3 := restartNode(t, f2)
	began := time.Now()
	if st := waitSync(t, ae, owner, pid); st["state"] != "failed" || st["error"] != "node_restarted" {
		t.Fatalf("restart during copy: %v", st)
	} else if time.Since(began) > 3*time.Second {
		t.Fatalf("restart noticed after %v", time.Since(began))
	}
	close(m2.hold)
	ae.gw.attach.wsync.mu.Lock()
	grants, pending := len(ae.gw.attach.wsync.grants), ae.gw.attach.wsync.pending
	ae.gw.attach.wsync.mu.Unlock()
	if grants != 0 || pending != 0 {
		t.Fatalf("left over: %d grant(s), %d pending", grants, pending)
	}
	copyNow(202)
	if st := waitSync(t, ae, owner, pid); st["state"] != "ready" || st["version"] != float64(2) || m3.count() != 1 {
		t.Fatalf("copy on the restarted node: %v", st)
	}
}

func TestWorkspaceSyncConfig(t *testing.T) {
	// Off by default; on needs the node listener.
	ae := setupAttach(t, nil)
	owner, _ := projectKey(t, ae.env)
	pid := newProject(t, ae.env, owner, "Off")
	if r := mustStatus(t, ae.call("POST", "/v1/projects/"+pid+"/workspace/sync", owner, nil), 503, "sync off"); r.json["error"].(map[string]any)["code"] != "service_unavailable" {
		t.Fatalf("sync off: %s", r.text)
	}
	env := map[string]string{"GATEWAY_ADMIN_KEY": adminKey, "GATEWAY_WORKSPACE_SYNC": "true"}
	if _, err := ConfigFromEnv(func(s string) string { return env[s] }); err == nil || !strings.Contains(err.Error(), "GATEWAY_NODE_LISTEN") {
		t.Fatalf("sync without node listener: %v", err)
	}
}
