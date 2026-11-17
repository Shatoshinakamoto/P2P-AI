package node

// workspace_sync_test.go covers workspace_materialize, workspace_drop and the policy gate
// for workspace commands, including the hostile and failure cases: unsafe, duplicate and
// colliding paths, malformed digests, sizes and totals, oversized lists, a file whose bytes
// do not match its signed digest, gateway refusals and rate limiting, a busy workspace, and
// node modes that must refuse public work.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const testGrant = "aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11aa11"

// setupSync starts a node with its own workspace root and the given mode.
func setupSync(t *testing.T, mode string) (*MockGateway, *Node, string) {
	t.Helper()
	gw := NewMockGateway()
	ol := NewMockOllama(map[string]string{})
	t.Cleanup(func() { gw.Close(); ol.Close() })
	root := t.TempDir()
	cfg := map[string]any{"node_name": "t", "gateway_url": gw.URL, "gateway_id": "gw-1",
		"gateway_public_key_hex": hexStr(gw.Pub), "identity_key_file": filepath.Join(t.TempDir(), "k"), "ollama_url": ol.URL,
		"status_listen": "", "hardware": map[string]any{"cpu_cores": 4, "ram_gb": 16}, "workspace_root": root, "max_cpu_util_pct": 100}
	if mode != "" {
		cfg["mode"] = mode
	}
	raw, _ := json.Marshal(cfg)
	c, err := ParseConfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	n, err := NewNode(c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Shutdown)
	if err := n.Register(); err != nil {
		t.Fatal(err)
	}
	gw.mu.Lock()
	gw.Grant, gw.Files = testGrant, map[string][]byte{}
	gw.mu.Unlock()
	return gw, n, root
}

// fileID derives a stable 32-hex id from a name.
func fileID(name string) string { h := sha256.Sum256([]byte(name)); return hex.EncodeToString(h[:16]) }

func digestOf(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// serve registers content on the mock gateway and returns its file entry.
func serve(gw *MockGateway, path, content string) map[string]any {
	id := fileID(path + "\x00" + content)
	gw.mu.Lock()
	gw.Files[id] = []byte(content)
	gw.mu.Unlock()
	return map[string]any{"path": path, "sha256": digestOf([]byte(content)), "bytes": len(content), "file_id": id}
}

// materializeBody builds a consistent command body (totals and manifest digest).
func materializeBody(ws string, version int, files ...map[string]any) map[string]any {
	list := make([]syncFile, 0, len(files))
	raw := make([]any, 0, len(files))
	var total int64
	for _, f := range files {
		list = append(list, syncFile{Path: f["path"].(string), SHA256: f["sha256"].(string), Bytes: int64(f["bytes"].(int)), FileID: f["file_id"].(string)})
		total += int64(f["bytes"].(int))
		raw = append(raw, f)
	}
	sortFiles(list)
	return map[string]any{"workspace_id": ws, "project_id": strings.Repeat("ab", 16), "version": version, "files": raw,
		"total_bytes": total, "manifest_sha256": manifestDigest(list), "grant": testGrant, "origin": "public"}
}

func sortFiles(l []syncFile) {
	for i := 1; i < len(l); i++ {
		for j := i; j > 0 && l[j].Path < l[j-1].Path; j-- {
			l[j], l[j-1] = l[j-1], l[j]
		}
	}
}

// run sends one signed command and waits for its result.
func run(t *testing.T, gw *MockGateway, n *Node, id, typ string, body map[string]any) map[string]any {
	t.Helper()
	env := gw.Envelope(cmd(id, typ, body), EnvOpts{})
	n.HandleEnvelope(&env)
	waitFor(t, func() bool { return gw.Result(id) != nil })
	return gw.Result(id)
}

func syncErrCode(res map[string]any) string {
	e, _ := res["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

func fetchCount(gw *MockGateway) int {
	gw.mu.Lock()
	defer gw.mu.Unlock()
	return len(gw.Fetches)
}

// hidden lists entries of root whose names start with '.' (staging leftovers, manifests).
func hidden(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		// A copy's file history (.hist-<id>.jsonl) lives as long as the copy, like its manifest; it is not a
		// leftover, and file_history_test.go and the prune test check it.
		if strings.HasPrefix(e.Name(), ".") && !strings.HasPrefix(e.Name(), histPrefix) {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestWorkspaceMaterializeReuseAndSwap(t *testing.T) {
	gw, n, root := setupSync(t, "")
	ws := "prj-" + strings.Repeat("ab", 16)
	if caps, _ := gw.Caps["workspace"].(map[string]any); caps == nil || caps["features"].([]any)[0] != workspaceSyncFeature || caps["max_files"] != float64(5000) {
		t.Fatalf("capabilities: %v", gw.Caps["workspace"])
	}
	a, b := serve(gw, "a.txt", "alpha\n"), serve(gw, "src/b.txt", "bravo\n")
	res := run(t, gw, n, "m1", "workspace_materialize", materializeBody(ws, 1, a, b))
	if res["ok"] != true || res["fetched"] != float64(2) || res["reused"] != float64(0) || res["files"] != float64(2) || res["bytes"] != float64(12) {
		t.Fatalf("first copy: %v", res)
	}
	if got, _, err := n.Workspaces.Read(ws, "src/b.txt", 100); err != nil || got != "bravo\n" {
		t.Fatalf("content: %q %v", got, err)
	}
	// The copy's file history records the refresh (file_history.go): version and file count, nothing else.
	if h, err := histList(root, ws, 10); err != nil || len(h) != 1 || h[0].Kind != "synced" || h[0].Version != 1 || h[0].Files != 2 || h[0].Source != "sync" {
		t.Fatalf("history after the copy: %v %+v", err, h)
	}
	if res["manifest_sha256"] != materializeBody(ws, 1, a, b)["manifest_sha256"] {
		t.Fatalf("manifest digest: %v", res["manifest_sha256"])
	}
	for _, p := range []string{filepath.Join(root, ws, "a.txt"), filepath.Join(root, ".meta-"+ws+".json")} {
		// Windows has no Unix modes (Go reports 0666 for any writable file); there the
		// workspace root's ACL keeps the files private, so only their existence is checked.
		if fi, err := os.Stat(p); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
			t.Fatalf("%s: %v %v", p, err, fi)
		}
	}
	// Something written on the node between copies does not survive the next copy.
	if err := n.Workspaces.Write(ws, "junk.txt", []byte("x"), false, 0); err != nil {
		t.Fatal(err)
	}
	// A local file changed to other bytes of the same size is not reused: it is fetched again.
	if err := os.WriteFile(filepath.Join(root, ws, "a.txt"), []byte("alphX\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	before0 := fetchCount(gw)
	if res = run(t, gw, n, "m1b", "workspace_materialize", materializeBody(ws, 1, a, b)); res["ok"] != true || res["fetched"] != float64(1) || res["reused"] != float64(1) || fetchCount(gw)-before0 != 1 {
		t.Fatalf("changed local file: %v", res)
	}
	if got, _, _ := n.Workspaces.Read(ws, "a.txt", 100); got != "alpha\n" {
		t.Fatalf("changed local file reused: %q", got)
	}

	// Version 2: a.txt unchanged (reused), src/b.txt gone, c/d.txt new.
	d := serve(gw, "c/d.txt", "delta\n")
	before := fetchCount(gw)
	res = run(t, gw, n, "m2", "workspace_materialize", materializeBody(ws, 2, a, d))
	if res["ok"] != true || res["fetched"] != float64(1) || res["reused"] != float64(1) || fetchCount(gw)-before != 1 {
		t.Fatalf("second copy: %v (fetches %d)", res, fetchCount(gw)-before)
	}
	for _, gone := range []string{"src/b.txt", "junk.txt"} {
		if _, err := os.Stat(filepath.Join(root, ws, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s survived the swap", gone)
		}
	}
	var meta syncMeta
	raw, _ := os.ReadFile(filepath.Join(root, ".meta-"+ws+".json"))
	if json.Unmarshal(raw, &meta) != nil || meta.Version != 2 || len(meta.Files) != 2 || meta.Files[0].Path != "a.txt" {
		t.Fatalf("meta: %s", raw)
	}

	// A file whose bytes do not match the signed digest fails the copy; version 2 stays.
	bad := serve(gw, "e.txt", "echo\n")
	bad["sha256"] = digestOf([]byte("something else\n"))
	res = run(t, gw, n, "m3", "workspace_materialize", materializeBody(ws, 3, a, d, bad))
	if res["ok"] != false || syncErrCode(res) != "data_loss" {
		t.Fatalf("tampered file: %v", res)
	}
	if got, _, err := n.Workspaces.Read(ws, "c/d.txt", 100); err != nil || got != "delta\n" {
		t.Fatalf("version 2 lost after a failed copy: %q %v", got, err)
	}
	if h := hidden(t, root); len(h) != 1 || h[0] != ".meta-"+ws+".json" {
		t.Fatalf("leftovers after a failed copy: %v", h)
	}
	if meta2, _ := os.ReadFile(filepath.Join(root, ".meta-"+ws+".json")); string(meta2) != string(raw) {
		t.Fatal("manifest changed by a failed copy")
	}

	// Rate limited once, then served: the node waits and retries.
	gw.mu.Lock()
	gw.FileStatus = []int{429}
	gw.mu.Unlock()
	e := serve(gw, "e.txt", "echo\n")
	if res = run(t, gw, n, "m4", "workspace_materialize", materializeBody(ws, 4, a, d, e)); res["ok"] != true || res["fetched"] != float64(1) {
		t.Fatalf("after 429: %v", res)
	}
	// A body longer than declared: the node stops reading after one extra byte.
	gw.mu.Lock()
	gw.Oversize = 128 << 20
	gw.mu.Unlock()
	long := serve(gw, "long.txt", "short\n")
	if res = run(t, gw, n, "m4b", "workspace_materialize", materializeBody(ws, 4, a, d, e, long)); syncErrCode(res) != "data_loss" {
		t.Fatalf("oversized body: %v", res)
	}
	gw.mu.Lock()
	written := gw.Written
	gw.Oversize = 0
	gw.mu.Unlock()
	if written >= 128<<20 {
		t.Fatalf("node read the whole oversized body (%d bytes)", written)
	}
	// The gateway refusing a file, or the file having changed there.
	for status, want := range map[int]string{403: "permission_denied", 409: "aborted", 404: "aborted", 500: "unavailable", 401: "unavailable"} {
		gw.mu.Lock()
		gw.FileStatus = []int{status}
		gw.mu.Unlock()
		f := serve(gw, "f.txt", "fox "+want+"\n")
		if res = run(t, gw, n, "s"+want+string(rune('0'+status%10)), "workspace_materialize", materializeBody(ws, 5, a, f)); syncErrCode(res) != want {
			t.Fatalf("gateway %d: %v", status, res)
		}
		if status == 401 {
			if n.Registered() {
				t.Fatal("401 did not force re-registration")
			}
			if err := n.Register(); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A wrong grant is refused by the gateway (the mock checks it).
	body := materializeBody(ws, 6, a, serve(gw, "g.txt", "golf\n"))
	body["grant"] = strings.Repeat("b", 64)
	if res = run(t, gw, n, "m6", "workspace_materialize", body); syncErrCode(res) != "permission_denied" {
		t.Fatalf("wrong grant: %v", res)
	}

	// Drop removes the tree and its manifest.
	if res = run(t, gw, n, "d1", "workspace_drop", map[string]any{"workspace_id": ws}); res["ok"] != true {
		t.Fatalf("drop: %v", res)
	}
	if _, err := os.Stat(filepath.Join(root, ws)); !os.IsNotExist(err) {
		t.Fatal("workspace left after drop")
	}
	if h := hidden(t, root); len(h) != 0 {
		t.Fatalf("hidden files after drop: %v", h)
	}
}

func TestWorkspaceMaterializeRefusals(t *testing.T) {
	gw, n, root := setupSync(t, "")
	n.Workspaces.limits.MaxEntries, n.Workspaces.limits.MaxFileBytes, n.Workspaces.limits.MaxWorkspaceBytes = 3, 10, 15
	ws := "prj-" + strings.Repeat("cd", 16)
	ok := serve(gw, "ok.txt", "fine\n")
	entry := func(path string) map[string]any {
		return map[string]any{"path": path, "sha256": ok["sha256"], "bytes": ok["bytes"], "file_id": ok["file_id"]}
	}
	empty := func(path string) map[string]any {
		return map[string]any{"path": path, "sha256": digestOf(nil), "bytes": 0, "file_id": ok["file_id"]}
	}
	with := func(k string, v any) map[string]any {
		e := entry("x.txt")
		e[k] = v
		return e
	}
	cases := map[string]struct {
		body map[string]any
		code string
	}{
		"traversal":        {materializeBody(ws, 1, entry("../x.txt")), "invalid_argument"},
		"absolute":         {materializeBody(ws, 1, entry("/etc/x")), "invalid_argument"},
		"backslash":        {materializeBody(ws, 1, entry(`a\b.txt`)), "invalid_argument"},
		"not canonical":    {materializeBody(ws, 1, entry("a/./b.txt")), "invalid_argument"},
		"empty segment":    {materializeBody(ws, 1, entry("a//b.txt")), "invalid_argument"},
		"device name":      {materializeBody(ws, 1, entry("docs/CON.tar.gz")), "invalid_argument"},
		"device superscr":  {materializeBody(ws, 1, entry("com¹")), "invalid_argument"},
		"trailing dot":     {materializeBody(ws, 1, entry("name.")), "invalid_argument"},
		"trailing space":   {materializeBody(ws, 1, entry("name ")), "invalid_argument"},
		"stream":           {materializeBody(ws, 1, entry("a.txt:evil")), "invalid_argument"},
		"control":          {materializeBody(ws, 1, entry("a\nb.txt")), "invalid_argument"},
		"windows reserved": {materializeBody(ws, 1, entry("a?.txt")), "invalid_argument"},
		"duplicate":        {materializeBody(ws, 1, entry("a.txt"), entry("a.txt")), "invalid_argument"},
		"case duplicate":   {materializeBody(ws, 1, entry("A.txt"), entry("a.txt")), "invalid_argument"},
		"file as dir":      {materializeBody(ws, 1, entry("a"), entry("A/b.txt")), "invalid_argument"},
		"too many":         {materializeBody(ws, 1, empty("1"), empty("2"), empty("3"), empty("4")), "resource_exhausted"},
		"bad digest":       {materializeBody(ws, 1, with("sha256", strings.Repeat("Z", 64))), "invalid_argument"},
		"bad file id":      {materializeBody(ws, 1, with("file_id", "../../etc")), "invalid_argument"},
		"bad grant":        {func() map[string]any { b := materializeBody(ws, 1, ok); b["grant"] = "x"; return b }(), "invalid_argument"},
		"bad version":      {func() map[string]any { b := materializeBody(ws, 1, ok); b["version"] = -1; return b }(), "invalid_argument"},
		"bad workspace id": {materializeBody("../up", 1, ok), "invalid_argument"},
		"hidden workspace": {materializeBody(".sync-x", 1, ok), "invalid_argument"},
		"wrong total":      {func() map[string]any { b := materializeBody(ws, 1, ok); b["total_bytes"] = 1; return b }(), "invalid_argument"},
		"wrong manifest": {func() map[string]any {
			b := materializeBody(ws, 1, ok)
			b["manifest_sha256"] = strings.Repeat("0", 64)
			return b
		}(), "invalid_argument"},
		"files not a list": {func() map[string]any { b := materializeBody(ws, 1, ok); b["files"] = "x"; return b }(), "invalid_argument"},
	}
	i := 0
	for name, c := range cases {
		i++
		if res := run(t, gw, n, "r"+string(rune('a'+i)), "workspace_materialize", c.body); res["ok"] != false || syncErrCode(res) != c.code {
			t.Errorf("%s: %v", name, res)
		}
	}
	// Size limits: one file too large, the total too large, sizes that are not whole numbers.
	big := map[string]any{"path": "big.bin", "sha256": ok["sha256"], "bytes": 11, "file_id": ok["file_id"]}
	if res := run(t, gw, n, "z1", "workspace_materialize", materializeBody(ws, 1, big)); syncErrCode(res) != "resource_exhausted" {
		t.Errorf("file too large: %v", res)
	}
	nine := func(p string) map[string]any {
		return map[string]any{"path": p, "sha256": ok["sha256"], "bytes": 9, "file_id": ok["file_id"]}
	}
	if res := run(t, gw, n, "z2", "workspace_materialize", materializeBody(ws, 1, nine("a"), nine("b"))); syncErrCode(res) != "resource_exhausted" {
		t.Errorf("total too large: %v", res)
	}
	frac := materializeBody(ws, 1, entry("f.txt"))
	frac["files"].([]any)[0].(map[string]any)["bytes"] = 1.5
	if res := run(t, gw, n, "z3", "workspace_materialize", frac); syncErrCode(res) != "invalid_argument" {
		t.Errorf("fractional size: %v", res)
	}
	if got := fetchCount(gw); got != 0 {
		t.Fatalf("a refused command fetched %d file(s)", got)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Fatalf("a refused command left %d entr(y/ies) in the root", len(entries))
	}

	// One copy per workspace at a time.
	release, okLock := lockWorkspace(n.Workspaces, ws)
	if !okLock {
		t.Fatal("lock")
	}
	if res := run(t, gw, n, "busy", "workspace_materialize", materializeBody(ws, 1, ok)); syncErrCode(res) != "aborted" {
		t.Errorf("busy: %v", res)
	}
	if res := run(t, gw, n, "busy2", "workspace_drop", map[string]any{"workspace_id": ws}); syncErrCode(res) != "aborted" {
		t.Errorf("busy drop: %v", res)
	}
	release()
	if res := run(t, gw, n, "free", "workspace_materialize", materializeBody(ws, 1, ok)); res["ok"] != true {
		t.Errorf("after release: %v", res)
	}
}

func TestWorkspacePolicyGate(t *testing.T) {
	for _, c := range []struct {
		p      Policy
		gw     string
		origin string
		want   string
	}{
		{Policy{Enabled: true, Mode: "PUBLIC", TrustedGateways: []string{"gw-1"}}, "gw-1", "", "ok"},
		{Policy{Enabled: false, Mode: "PUBLIC", TrustedGateways: []string{"gw-1"}}, "gw-1", "", "disabled"},
		{Policy{Enabled: true, Mode: "DISABLED", TrustedGateways: []string{"gw-1"}}, "gw-1", "owner", "disabled"},
		{Policy{Enabled: true, Mode: "PUBLIC", TrustedGateways: []string{"gw-1"}}, "gw-2", "", "untrusted_gateway"},
		{Policy{Enabled: true, Mode: "PRIVATE", TrustedGateways: []string{"gw-1"}}, "gw-1", "public", "origin_denied"},
		{Policy{Enabled: true, Mode: "PRIVATE", TrustedGateways: []string{"gw-1"}}, "gw-1", "", "origin_denied"},
		{Policy{Enabled: true, Mode: "PRIVATE", TrustedGateways: []string{"gw-1"}}, "gw-1", "owner", "ok"},
		{Policy{Enabled: true, Mode: "TRUSTED", TrustedGateways: []string{"gw-1"}}, "gw-1", "trusted", "ok"},
		{Policy{Enabled: true, Mode: "ADMIN_ONLY", TrustedGateways: []string{"gw-1"}}, "gw-1", "owner", "origin_denied"},
	} {
		if got := authorizeWorkspace(c.p, c.gw, c.origin); got != c.want {
			t.Errorf("%+v %s %q: got %s want %s", c.p, c.gw, c.origin, got, c.want)
		}
	}
	// End to end: a PRIVATE node refuses public workspace commands, old and new.
	gw, n, root := setupSync(t, "PRIVATE")
	ws := "prj-" + strings.Repeat("ef", 16)
	for i, typ := range []string{"workspace_acquire", "workspace_write", "archive_create", "workspace_drop"} {
		res := run(t, gw, n, "p"+string(rune('a'+i)), typ, map[string]any{"workspace_id": ws, "path": "x.txt", "content": "x"})
		if res["ok"] != false || syncErrCode(res) != "permission_denied" {
			t.Errorf("%s on a PRIVATE node: %v", typ, res)
		}
	}
	if res := run(t, gw, n, "pm", "workspace_materialize", materializeBody(ws, 1, serve(gw, "a.txt", "a\n"))); syncErrCode(res) != "permission_denied" {
		t.Errorf("materialize on a PRIVATE node: %v", res)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 || fetchCount(gw) != 0 {
		t.Fatal("a refused command touched the workspace root or fetched a file")
	}
	// The owner origin is allowed there.
	if res := run(t, gw, n, "po", "workspace_acquire", map[string]any{"workspace_id": ws, "origin": "owner"}); res["ok"] != true {
		t.Errorf("owner origin on a PRIVATE node: %v", res)
	}
}
