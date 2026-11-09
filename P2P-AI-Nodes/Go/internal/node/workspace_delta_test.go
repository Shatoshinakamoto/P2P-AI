package node

// workspace_delta_test.go covers workspace_delta (workspace_delta.go): new, changed, empty
// and deleted files are reported against the copy's manifest and uploaded with their
// digests and paths, an unchanged copy reports nothing, and the hostile and failure cases
// send nothing or stop: links, names that cannot be sent, names that differ only in case, a
// file that is also a folder, the wrong version or digest, no copy, a job workspace, bad
// grants and limits, too many or too large changes, a busy copy, every gateway refusal,
// retries after 503, and the policy gate.

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// deltaBody is a workspace_delta command for the copy that materializeBody(ws, version,
// files...) described.
func deltaBody(ws string, version int, files ...map[string]any) map[string]any {
	mb := materializeBody(ws, version, files...)
	return map[string]any{"workspace_id": ws, "project_id": mb["project_id"], "version": version,
		"manifest_sha256": mb["manifest_sha256"], "grant": testGrant, "max_changes": 100,
		"max_bytes": 1 << 20, "max_file_bytes": 1 << 20, "origin": "public"}
}

// treeDigest is the manifest digest of what is under dir, computed independently.
func treeDigest(t *testing.T, dir string) string {
	t.Helper()
	var list []syncFile
	err := filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		list = append(list, syncFile{Path: filepath.ToSlash(rel), SHA256: digestOf(data), Bytes: int64(len(data))})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Path < list[j].Path })
	return manifestDigest(list)
}

func TestWorkspaceDelta(t *testing.T) {
	gw, n, root := setupSync(t, "")
	feats := gw.Caps["workspace"].(map[string]any)["features"].([]any)
	if len(feats) != 3 || feats[2] != workspaceDeltaFeature {
		t.Fatalf("features: %v", feats)
	}
	ws := "prj-" + strings.Repeat("ab", 16)
	a, b, d := serve(gw, "a.txt", "alpha\n"), serve(gw, "b.txt", "beta\n"), serve(gw, "c/d.txt", "delta\n")
	if res := run(t, gw, n, "m1", "workspace_materialize", materializeBody(ws, 3, a, b, d)); res["ok"] != true {
		t.Fatalf("copy: %v", res)
	}
	body := deltaBody(ws, 3, a, b, d)

	// Nothing changed yet: nothing is uploaded.
	res := run(t, gw, n, "d0", "workspace_delta", body)
	if res["ok"] != true || len(res["changes"].([]any)) != 0 || len(res["deleted"].([]any)) != 0 || gw.UploadTries != 0 {
		t.Fatalf("unchanged copy: %v (uploads %d)", res, gw.UploadTries)
	}
	if res["manifest_sha256"] != body["manifest_sha256"] || res["base_manifest_sha256"] != body["manifest_sha256"] {
		t.Fatalf("unchanged digests: %v", res)
	}

	// Change one file, delete one, add a nested one, an empty one and one with a space and
	// a non-ASCII letter in its name.
	live := filepath.Join(root, ws)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(live, "a.txt"), []byte("ALPHA\n"), 0o600))
	must(os.Remove(filepath.Join(live, "b.txt")))
	must(os.MkdirAll(filepath.Join(live, "e", "f"), 0o750))
	must(os.WriteFile(filepath.Join(live, "e", "f", "new.txt"), []byte("new\n"), 0o600))
	must(os.WriteFile(filepath.Join(live, "empty.txt"), nil, 0o600))
	must(os.WriteFile(filepath.Join(live, "Über notes.txt"), []byte("ü\n"), 0o600))
	must(os.MkdirAll(filepath.Join(live, "empty-folder"), 0o750))
	res = run(t, gw, n, "d1", "workspace_delta", body)
	if res["ok"] != true {
		t.Fatalf("delta: %v", res)
	}
	got := map[string]string{}
	for _, x := range res["changes"].([]any) {
		c := x.(map[string]any)
		id := c["file_id"].(string)
		if gw.UploadPaths[id] != c["path"] {
			t.Fatalf("upload path %q for %v", gw.UploadPaths[id], c)
		}
		got[c["path"].(string)] = string(gw.Uploads[id])
	}
	want := map[string]string{"a.txt": "ALPHA\n", "e/f/new.txt": "new\n", "empty.txt": "", "Über notes.txt": "ü\n"}
	if len(got) != len(want) {
		t.Fatalf("changes: %v", got)
	}
	for p, c := range want {
		if v, ok := got[p]; !ok || v != c {
			t.Fatalf("change %s: %q (all %v)", p, v, got)
		}
	}
	if del := res["deleted"].([]any); len(del) != 1 || del[0] != "b.txt" {
		t.Fatalf("deleted: %v", del)
	}
	if res["manifest_sha256"] != treeDigest(t, live) || res["files"] != float64(5) || res["version"] != float64(3) {
		t.Fatalf("tree: %v (want %s)", res, treeDigest(t, live))
	}
	// The copy itself is not changed by a delta.
	if data, _ := os.ReadFile(filepath.Join(live, "a.txt")); string(data) != "ALPHA\n" {
		t.Fatalf("copy changed: %q", data)
	}

	// Retries after 503 and 429, then success.
	gw.mu.Lock()
	gw.UploadStatus, gw.UploadTries = []int{503, 429}, 0
	gw.mu.Unlock()
	if res := run(t, gw, n, "d2", "workspace_delta", body); res["ok"] != true || gw.UploadTries != 6 {
		t.Fatalf("after retries: %v (%d tries)", res, gw.UploadTries)
	}

	// Gateway refusals.
	for st, code := range map[int]string{403: "permission_denied", 409: "aborted", 413: "resource_exhausted",
		507: "resource_exhausted", 415: "failed_precondition", 400: "invalid_argument", 500: "unavailable"} {
		gw.mu.Lock()
		gw.UploadStatus = []int{st}
		gw.mu.Unlock()
		if res := run(t, gw, n, "dr"+itoa(st), "workspace_delta", body); syncErrCode(res) != code {
			t.Errorf("gateway %d: %v", st, res)
		}
	}
	gw.mu.Lock()
	gw.UploadStatus = nil
	gw.mu.Unlock()

	// Bad commands send nothing.
	job, err := n.Workspaces.Acquire("")
	must(err)
	bad := map[string]func(m map[string]any){
		"job workspace":   func(m map[string]any) { m["workspace_id"] = job },
		"traversal id":    func(m map[string]any) { m["workspace_id"] = "../" + ws },
		"bad grant":       func(m map[string]any) { m["grant"] = "x" },
		"bad digest":      func(m map[string]any) { m["manifest_sha256"] = "zz" },
		"bad version":     func(m map[string]any) { m["version"] = -1 },
		"no limits":       func(m map[string]any) { delete(m, "max_changes") },
		"zero bytes":      func(m map[string]any) { m["max_bytes"] = 0 },
		"fractional size": func(m map[string]any) { m["max_file_bytes"] = 1.5 },
	}
	for name, mod := range bad {
		m := deltaBody(ws, 3, a, b, d)
		mod(m)
		if res := run(t, gw, n, "bad-"+strings.ReplaceAll(name, " ", "-"), "workspace_delta", m); syncErrCode(res) != "invalid_argument" {
			t.Errorf("%s: %v", name, res)
		}
	}
	// SECURITY: the copy must be exactly the version and digest the gateway names.
	gw.mu.Lock()
	gw.UploadTries = 0
	gw.mu.Unlock()
	for name, m := range map[string]map[string]any{
		"older version": deltaBody(ws, 2, a, b, d),
		"other digest":  deltaBody(ws, 3, a, b),
	} {
		if res := run(t, gw, n, "v-"+strings.ReplaceAll(name, " ", "-"), "workspace_delta", m); syncErrCode(res) != "aborted" {
			t.Errorf("%s: %v", name, res)
		}
	}
	if res := run(t, gw, n, "nocopy", "workspace_delta", deltaBody("prj-"+strings.Repeat("cd", 16), 1, a)); syncErrCode(res) != "not_found" {
		t.Errorf("no copy: %v", res)
	}
	// Limits from the command.
	for name, kv := range map[string][2]any{"changes": {"max_changes", 3}, "bytes": {"max_bytes", 5}, "file": {"max_file_bytes", 4}} {
		m := deltaBody(ws, 3, a, b, d)
		m[kv[0].(string)] = kv[1]
		if res := run(t, gw, n, "lim-"+name, "workspace_delta", m); syncErrCode(res) != "resource_exhausted" {
			t.Errorf("limit %s: %v", name, res)
		}
	}
	// A busy copy (being materialized or dropped) is not read.
	release, ok := lockWorkspace(n.Workspaces, ws)
	if !ok {
		t.Fatal("lock")
	}
	res = run(t, gw, n, "busy", "workspace_delta", body)
	release()
	if syncErrCode(res) != "aborted" {
		t.Errorf("busy: %v", res)
	}
	if gw.UploadTries != 0 {
		t.Fatalf("refused commands uploaded %d file(s)", gw.UploadTries)
	}

	// Entries that cannot be sent stop the collection before any upload.
	outside := filepath.Join(t.TempDir(), "secret.txt")
	must(os.WriteFile(outside, []byte("secret\n"), 0o600))
	// place creates a hostile entry and reports whether this file system holds it under
	// exactly that name. Windows cannot: it refuses "?", maps "con" to the console, drops
	// trailing dots and folds case (so "A.TXT" would be a.txt and "E" the folder e), and it
	// may refuse links without the privilege. Those cases cannot reach a Windows node's disk,
	// so they are skipped there; on Linux every case must be placed.
	place := func(p string, create func(string) error) (func(), bool) {
		if _, err := os.Lstat(p); err == nil {
			return nil, false // the name already resolves to another entry (case folding)
		}
		if err := create(p); err != nil {
			return nil, false
		}
		undo := func() { os.Remove(p) }
		ents, _ := os.ReadDir(filepath.Dir(p))
		for _, e := range ents {
			if e.Name() == filepath.Base(p) {
				return undo, true
			}
		}
		undo()
		return nil, false
	}
	file := func(p string) error { return os.WriteFile(p, []byte("x"), 0o600) }
	linkTo := func(target string) func(string) error {
		return func(p string) error { return os.Symlink(target, p) }
	}
	hostile := map[string]func() (func(), bool){
		"link to a file outside":         func() (func(), bool) { return place(filepath.Join(live, "link.txt"), linkTo(outside)) },
		"link to a folder":               func() (func(), bool) { return place(filepath.Join(live, "dir-link"), linkTo(filepath.Dir(outside))) },
		"name with a question mark":      func() (func(), bool) { return place(filepath.Join(live, "what?.txt"), file) },
		"name with a trailing dot":       func() (func(), bool) { return place(filepath.Join(live, "e", "trail."), file) },
		"device name":                    func() (func(), bool) { return place(filepath.Join(live, "con.txt"), file) },
		"names that differ only in case": func() (func(), bool) { return place(filepath.Join(live, "A.TXT"), file) },
		"file that is also a folder":     func() (func(), bool) { return place(filepath.Join(live, "E"), file) },
	}
	for name, setup := range hostile {
		undo, ok := setup()
		if !ok {
			if runtime.GOOS == "linux" {
				t.Fatalf("%s: could not place the entry", name)
			}
			t.Logf("%s: this file system cannot hold the entry; skipped", name)
			continue
		}
		res := run(t, gw, n, "h-"+strings.ReplaceAll(name, " ", "-"), "workspace_delta", body)
		undo()
		if syncErrCode(res) != "failed_precondition" {
			t.Errorf("%s: %v", name, res)
		}
	}
	if gw.UploadTries != 0 {
		t.Fatalf("hostile entries uploaded %d file(s)", gw.UploadTries)
	}
	// The workspace limits of the node apply to the walk.
	n.Workspaces.limits.MaxEntries = 4
	if res := run(t, gw, n, "walk-limit", "workspace_delta", body); syncErrCode(res) != "resource_exhausted" {
		t.Errorf("walk limit: %v", res)
	}
	n.Workspaces.limits.MaxEntries = 10000

	// The policy gate applies: a PRIVATE node refuses a public delta.
	pgw, pn, _ := setupSync(t, "PRIVATE")
	pa := serve(pgw, "a.txt", "alpha\n")
	if res := run(t, pgw, pn, "pm", "workspace_materialize", func() map[string]any {
		m := materializeBody(ws, 1, pa)
		m["origin"] = "owner"
		return m
	}()); res["ok"] != true {
		t.Fatalf("private copy: %v", res)
	}
	if res := run(t, pgw, pn, "pd", "workspace_delta", deltaBody(ws, 1, pa)); syncErrCode(res) != "permission_denied" {
		t.Fatalf("private node, public delta: %v", res)
	}
	owner := deltaBody(ws, 1, pa)
	owner["origin"] = "owner"
	if res := run(t, pgw, pn, "pd2", "workspace_delta", owner); res["ok"] != true {
		t.Fatalf("private node, owner delta: %v", res)
	}
}

// itoa formats a small number for command ids.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for ; n > 0; n /= 10 {
		s = string(rune('0'+n%10)) + s
	}
	return s
}
