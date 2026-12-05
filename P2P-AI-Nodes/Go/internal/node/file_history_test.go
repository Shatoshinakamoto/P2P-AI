package node

// file_history_test.go - tests of the file history (file_history.go, NODE-SPEC 9.2): line counts, what each write
// tool records, the history file's bounds and link refusal (CWE-59, CWE-400), metadata only (CWE-200), removal with
// the copy (NIST SI-12), and the loopback /changes route end to end through the real fs-workspace toolkit.

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const histTestWS = "prj-0123456789abcdef0123456789abcdef"

func TestHistoryLineCounts(t *testing.T) {
	for _, c := range []struct {
		a, b         string
		added, remov int
	}{
		{"", "x\ny\n", 2, 0},
		{"x\ny\n", "", 0, 2},
		{"a\nb\nc\n", "a\nB\nc\nd\n", 2, 1},
		{"a\r\nb\r\n", "a\nb\n", 0, 0}, // line endings alone are not a change of lines
		{"a\na\n", "a\n", 0, 1},        // counted as multisets
		{"no newline", "no newline\nmore", 1, 0},
	} {
		if a, r := lineCounts([]byte(c.a), []byte(c.b)); a != c.added || r != c.remov {
			t.Errorf("%q -> %q: +%d -%d, want +%d -%d", c.a, c.b, a, r, c.added, c.remov)
		}
	}
}

func TestHistoryToolChanges(t *testing.T) {
	txt := func(s string) fileState {
		return fileState{exists: true, regular: true, size: int64(len(s)), text: []byte(s), textOK: true}
	}
	none := fileState{}
	dir := fileState{exists: true, dir: true}
	big := fileState{exists: true, regular: true, size: histTextMax + 1}
	args := func(kv ...string) map[string]any {
		m := map[string]any{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	st := func(kv ...any) map[string]fileState {
		m := map[string]fileState{}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1].(fileState)
		}
		return m
	}
	one := func(cs []FileChange) FileChange {
		t.Helper()
		if len(cs) != 1 {
			t.Fatalf("want one change, got %v", cs)
		}
		return cs[0]
	}
	c := one(toolChanges("write_file", args("path", "a.go"), st("a.go", none), st("a.go", txt("x\ny\n")), nil))
	if c.Kind != "created" || c.Added != 2 || c.Removed != 0 || !c.Lines || c.After != 4 || c.Tool != "write_file" || c.Source != "tool" {
		t.Fatalf("created: %+v", c)
	}
	c = one(toolChanges("write_file", args("path", "a.go"), st("a.go", txt("x\n")), st("a.go", txt("y\n")), nil))
	if c.Kind != "changed" || c.Added != 1 || c.Removed != 1 {
		t.Fatalf("changed: %+v", c)
	}
	if cs := toolChanges("write_file", args("path", "a.go"), st("a.go", txt("x\n")), st("a.go", txt("x\n")), nil); cs != nil {
		t.Fatalf("an identical write records nothing: %v", cs)
	}
	c = one(toolChanges("write_file", args("path", "b.bin"), st("b.bin", big), st("b.bin", big), nil))
	if c.Kind != "changed" || c.Lines {
		t.Fatalf("a large file is recorded without line counts: %+v", c)
	}
	c = one(toolChanges("make_directory", args("path", "src"), st("src", none), st("src", dir), nil))
	if c.Kind != "mkdir" || !c.Dir {
		t.Fatalf("mkdir: %+v", c)
	}
	if cs := toolChanges("make_directory", args("path", "src"), st("src", dir), st("src", dir), nil); cs != nil {
		t.Fatalf("an existing folder records nothing: %v", cs)
	}
	c = one(toolChanges("delete_path", args("path", "a.go"), st("a.go", txt("1\n2\n3\n")), st("a.go", none), nil))
	if c.Kind != "deleted" || c.Removed != 3 || !c.Lines || c.Before != 6 {
		t.Fatalf("deleted: %+v", c)
	}
	c = one(toolChanges("move_path", args("from", "a.go", "to", "b.go"), st("a.go", txt("x\n"), "b.go", none), st("a.go", none, "b.go", txt("x\n")), nil))
	if c.Kind != "moved" || c.From != "a.go" || c.Path != "b.go" {
		t.Fatalf("moved: %+v", c)
	}
	c = one(toolChanges("workspace_restore", map[string]any{}, nil, nil, map[string]any{"restored": 3.0, "removed": 2.0, "unchanged": 9.0}))
	if c.Kind != "restored" || c.Files != 5 {
		t.Fatalf("restored: %+v", c)
	}
	if cs := toolChanges("read_file", args("path", "a.go"), nil, nil, nil); cs != nil {
		t.Fatalf("a read tool records nothing: %v", cs)
	}
}

func TestHistoryFileBoundsLinksAndDrop(t *testing.T) {
	root := t.TempDir()
	now := time.Unix(1794800000, 0)
	// Only project copies keep a history.
	recordChanges(root, "ws-job", now, []FileChange{{Kind: "created", Path: "a"}})
	if _, err := os.Lstat(histFile(root, "ws-job")); !os.IsNotExist(err) {
		t.Fatal("a job workspace got a history")
	}
	// Hostile path text is cleaned (CWE-117); the file is owner-only.
	recordChanges(root, histTestWS, now, []FileChange{{Kind: "created", Path: "a\x1b[31m\u202e.go", Source: "tool"}})
	got, err := histList(root, histTestWS, 10)
	if err != nil || len(got) != 1 || got[0].Path != "a[31m.go" || got[0].Time != now.Unix() {
		t.Fatalf("list: %v %+v", err, got)
	}
	// Windows has no POSIX modes (Go reports 0666), so the owner-only mode is checked on POSIX only.
	if st, _ := os.Stat(histFile(root, histTestWS)); runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Fatalf("history mode %v", st.Mode().Perm())
	}
	// Bounded: a history over 1 MiB is cut to its newest half; the newest entries survive.
	long := strings.Repeat("p", histPathChars)
	for i := 0; i < 3000; i++ {
		recordChanges(root, histTestWS, now.Add(time.Duration(i)*time.Second), []FileChange{{Kind: "changed", Path: long, Source: "tool"}})
	}
	if st, _ := os.Stat(histFile(root, histTestWS)); st.Size() > histFileMax {
		t.Fatalf("history grew to %d bytes", st.Size())
	}
	got, _ = histList(root, histTestWS, histListMax)
	if len(got) < 500 || len(got) > histListMax || got[0].Time != now.Add(2999*time.Second).Unix() {
		t.Fatalf("newest first and capped: %d entries, first %d", len(got), got[0].Time)
	}
	// An out-of-range limit falls back to the default (CWE-20).
	if got, _ = histList(root, histTestWS, 5000); len(got) != histListDef {
		t.Fatalf("limit 5000 gave %d entries", len(got))
	}
	// A bad id is refused before any file is opened (CWE-22); a missing history is empty.
	for _, bad := range []string{"../etc", "prj-x", "ws-job", ""} {
		if _, err := histList(root, bad, 10); err == nil {
			t.Fatalf("id %q accepted", bad)
		}
	}
	if got, err := histList(root, "prj-ffffffffffffffffffffffffffffffff", 10); err != nil || len(got) != 0 {
		t.Fatalf("missing history: %v %v", err, got)
	}
	// SECURITY: a link standing in for the history file is neither followed for writing nor for reading (CWE-59).
	other := "prj-11111111111111111111111111111111"
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, histFile(root, other)); err != nil {
		// Windows allows symbolic links only with Developer Mode or the create-symlink privilege; without it the
		// link checks cannot be set up there (they always run on POSIX).
		if runtime.GOOS != "windows" {
			t.Fatal(err)
		}
		t.Logf("link checks skipped: %v", err)
	} else {
		recordChanges(root, other, now, []FileChange{{Kind: "created", Path: "a"}})
		if b, _ := os.ReadFile(target); string(b) != "keep" {
			t.Fatal("the link was followed")
		}
		if _, err := histList(root, other, 10); err == nil {
			t.Fatal("a linked history was read")
		}
	}
	// The summary lists regular histories only, newest first.
	sum := histWorkspaces(root)
	if len(sum) != 1 || sum[0].Workspace != histTestWS {
		t.Fatalf("summary: %+v", sum)
	}
	dropHistory(root, histTestWS)
	if len(histWorkspaces(root)) != 0 {
		t.Fatal("the history outlived its copy")
	}
}

func TestFileHistoryThroughToolsAndStatusRoute(t *testing.T) {
	gw, n, root := setupTools(t, "", nil)
	for _, ws := range []string{histTestWS, "ws1"} {
		if err := os.MkdirAll(filepath.Join(root, ws), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	seq := 0
	tool := func(ws, name string, args map[string]any) {
		t.Helper()
		seq++
		res := run(t, gw, n, "h"+strings.Repeat("x", seq), "workspace_tool", toolBody(ws, name, args))
		if res["ok"] != true || res["is_error"] != false {
			t.Fatalf("%s: %v", name, res)
		}
	}
	tool(histTestWS, "make_directory", map[string]any{"path": "src"})
	tool(histTestWS, "write_file", map[string]any{"path": "src/main.go", "text": "package main\n\nfunc main() {}\n"})
	tool(histTestWS, "write_file", map[string]any{"path": "src/main.go", "text": "package main\n\nfunc main() { println(\"SECRET-CONTENT\") }\n"})
	tool(histTestWS, "move_path", map[string]any{"from": "src/main.go", "to": "src/app.go"})
	tool(histTestWS, "delete_path", map[string]any{"path": "src/app.go"})
	tool("ws1", "write_file", map[string]any{"path": "a.txt", "text": "x\n"}) // not a project copy: no history

	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := ln.Addr().String()
	_ = ln.Close()
	n.Cfg.StatusListen = addr
	if err := n.startStatus(); err != nil {
		t.Fatal(err)
	}
	get := func(path string) (int, map[string]any) {
		t.Helper()
		resp, err := http.Get("http://" + addr + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if strings.Contains(string(b), "SECRET-CONTENT") || strings.Contains(string(b), "println") {
			t.Fatal("file contents reached the status server (CWE-200)")
		}
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return resp.StatusCode, m
	}
	code, m := get("/changes")
	if list := m["data"].([]any); code != 200 || len(list) != 1 || list[0].(map[string]any)["workspace"] != histTestWS {
		t.Fatalf("summary: %d %v", code, m)
	}
	code, m = get("/changes?workspace=" + histTestWS + "&limit=10")
	list := m["data"].([]any)
	kinds := []string{}
	for _, e := range list {
		kinds = append(kinds, e.(map[string]any)["kind"].(string))
	}
	if code != 200 || strings.Join(kinds, ",") != "deleted,moved,changed,created,mkdir" {
		t.Fatalf("changes, newest first: %d %v", code, kinds)
	}
	changed := list[2].(map[string]any)
	if changed["added"] != 1.0 || changed["removed"] != 1.0 || changed["lines"] != true || changed["path"] != "src/main.go" {
		t.Fatalf("changed entry: %v", changed)
	}
	if mv := list[1].(map[string]any); mv["from"] != "src/main.go" || mv["path"] != "src/app.go" {
		t.Fatalf("moved entry: %v", mv)
	}
	if code, _ := get("/changes?workspace=../x"); code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", code)
	}
	if r, err := http.Post("http://"+addr+"/changes", "application/json", strings.NewReader("{}")); err != nil || r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %v %v", r, err)
	}
	// The history file holds no contents either, and goes with the copy.
	if b, _ := os.ReadFile(histFile(root, histTestWS)); strings.Contains(string(b), "SECRET") {
		t.Fatal("contents in the history file")
	}
	if err := n.dropWorkspace(histTestWS); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(histFile(root, histTestWS)); !os.IsNotExist(err) {
		t.Fatal("the history outlived the dropped copy")
	}
}
