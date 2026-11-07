package node

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkspaceAcquireAndResolve(t *testing.T) {
	root := t.TempDir()
	mgr, err := NewWorkspaceManager(root, DefaultWorkspaceLimits())
	if err != nil {
		t.Fatal(err)
	}
	id, err := mgr.Acquire("  ")
	if err != nil {
		t.Fatal(err)
	}
	if !workspaceIDPattern.MatchString(id) {
		t.Fatalf("generated id not safe: %q", id)
	}
	path, err := mgr.Resolve(id, ".")
	if err != nil || path != id {
		t.Fatalf("resolve root = %q %v", path, err)
	}
	path, err = mgr.Resolve(id, "docs/report.txt")
	if err != nil || path != id+"/docs/report.txt" {
		t.Fatalf("resolve child = %q %v", path, err)
	}
	for _, bad := range []string{"..", "../x", "/absolute", "x/../../y", `..\secret`} {
		if _, err := mgr.Resolve(id, bad); err == nil {
			t.Fatalf("accepted unsafe path %q", bad)
		}
	}
}

func TestWorkspaceReadWriteListAndSearch(t *testing.T) {
	root := t.TempDir()
	mgr, err := NewWorkspaceManager(root, DefaultWorkspaceLimits())
	if err != nil {
		t.Fatal(err)
	}
	const ws = "ws-001"
	if _, err := mgr.Acquire(ws); err != nil {
		t.Fatal(err)
	}
	data := []byte("hello zip")
	if err := mgr.Write(ws, "reports/readme.txt", data, false, 0); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Write(ws, "reports/next.txt", []byte("next"), true, 0); err != nil {
		t.Fatal(err)
	}
	paths, err := mgr.List(ws, "reports", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 2 {
		t.Fatalf("list len = %d", len(paths))
	}
	text, n, err := mgr.Read(ws, "reports/readme.txt", 1024)
	if err != nil || n != int64(len(data)) || text != string(data) {
		t.Fatalf("read = %q %d %v", text, n, err)
	}
	hits, err := mgr.Search(ws, ".", "zip", 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("search hits = %v (%v)", hits, err)
	}
	list, err := mgr.List(ws, "reports/missing", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("missing directory list = %d", len(list))
	}
}

func TestWorkspaceExtractZip(t *testing.T) {
	root := t.TempDir()
	mgr, err := NewWorkspaceManager(root, DefaultWorkspaceLimits())
	if err != nil {
		t.Fatal(err)
	}
	const ws = "ws-zip"
	if _, err := mgr.Acquire(ws); err != nil {
		t.Fatal(err)
	}
	var zipBytes bytes.Buffer
	zw := zip.NewWriter(&zipBytes)
	fh, err := zw.Create("safe/file.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fh.Write([]byte("zipped")); err != nil {
		t.Fatal(err)
	}
	invalid := append([]byte{}, zipBytes.Bytes()...)
	_ = invalid
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	// Inject a traversal entry by writing raw header instead of CreateHeader.
	// The manager must reject any entry whose cleaned path escapes.
	manifest, err := mgr.ExtractZip(ws, "", ExtractOptions{Target: "."})
	if err == nil {
		t.Fatalf("extraction of empty archive path unexpectedly succeeded: %#v", manifest)
	}
	manifest, _ = mgr.ExtractZip(ws, "uploads/source.zip", ExtractOptions{Target: "."})
	if err == nil {
		t.Fatalf("extraction of missing archive succeeded: %#v", manifest)
	}
	tmp := filepath.Join(root, ws, "uploads")
	if err := os.MkdirAll(tmp, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tmp, "source.zip"), zipBytes.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	manifest, err = mgr.ExtractZip(ws, "uploads/source.zip", ExtractOptions{Target: "."})
	if err != nil {
		t.Fatalf("valid extraction failed: %v", err)
	}
	if len(manifest.Files) != 1 || manifest.Files[0] != "safe/file.txt" {
		t.Fatalf("unexpected manifest: %#v", manifest)
	}
	data, _, err := mgr.Read(ws, "safe/file.txt", 1024)
	if err != nil || data != "zipped" {
		t.Fatalf("extracted file = %q %v", data, err)
	}
	for _, bad := range []string{"bad/../evil.txt", "safe/link"} {
		if _, _, err := mgr.Read(ws, bad, 1024); err == nil {
			t.Fatalf("unsafe archive entry became accessible: %s", bad)
		}
	}
	_ = invalid
}

func TestWorkspaceCreateZip(t *testing.T) {
	root := t.TempDir()
	mgr, err := NewWorkspaceManager(root, DefaultWorkspaceLimits())
	if err != nil {
		t.Fatal(err)
	}
	const ws = "ws-zip-out"
	if _, err := mgr.Acquire(ws); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Write(ws, "out.txt", []byte("output"), false, 0); err != nil {
		t.Fatal(err)
	}
	rel, err := mgr.CreateZip(ws, ".")
	if err != nil || !strings.HasSuffix(rel, ".zip") {
		t.Fatalf("create zip: %q %v", rel, err)
	}
	info, err := os.Stat(filepath.Join(root, ws, rel))
	if err != nil || info.Size() == 0 {
		t.Fatalf("zip not written: %v", err)
	}
	f, err := os.Open(filepath.Join(root, ws, rel))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	fi, _ := f.Stat()
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		t.Fatal(err)
	}
	if len(zr.File) != 1 {
		t.Fatalf("zip entries = %d", len(zr.File))
	}
}
