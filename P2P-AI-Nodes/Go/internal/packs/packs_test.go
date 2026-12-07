// Tests for the toolchain pack installer (ADR-057 NB5): manifest validity, digest checks, and the
// archive-extraction defences against traversal, symlink escape, bombs and a tampered lock file.
// No network: archives are built in memory and served by a fake Fetcher.
package packs

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type entry struct {
	name, body, link string
	typ              byte // tar type; 0 = regular
	mode             int64
}

func tarGz(t *testing.T, es []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range es {
		h := &tar.Header{Name: e.name, Mode: e.mode, Linkname: e.link, Typeflag: e.typ}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
			h.Size = int64(len(e.body))
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			tw.Write([]byte(e.body))
		}
	}
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

func zipOf(t *testing.T, es []entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range es {
		w, err := zw.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.body))
	}
	zw.Close()
	return buf.Bytes()
}

// privDir is an owner-only temp folder (t.TempDir follows the umask, which may be 002).
func privDir(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	if err := os.Chmod(d, 0o700); err != nil {
		t.Fatal(err)
	}
	return d
}

func fetchBytes(b []byte) Fetcher {
	return func(context.Context, string) (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(b)), nil }
}

func digest(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// withManifest swaps the embedded manifest for one pack built around data.
func withManifest(t *testing.T, format string, strip int, bin string, data []byte) {
	t.Helper()
	old := manifestJSON
	t.Cleanup(func() { manifestJSON = old })
	manifestJSON = []byte(`{"version":1,"packs":[{"name":"demo","version":"1.2.3","os":"` + runtime.GOOS +
		`","arch":"` + runtime.GOARCH + `","language":"demo","tools":["demo"],"url":"https://nodejs.org/x",` +
		`"sha256":"` + digest(data) + `","format":"` + format + `","strip":` + string(rune('0'+strip)) +
		`,"bin":["` + bin + `"]}]}`)
}

func TestEmbeddedManifestIsValid(t *testing.T) {
	ps, err := Manifest()
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) == 0 {
		t.Fatal("no packs pinned")
	}
	for _, p := range ps {
		if !strings.Contains(p.URL, p.Version) {
			t.Errorf("%s: url does not name the pinned version", p.Dir())
		}
	}
}

func TestInstallLoadTarGz(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	data := tarGz(t, []entry{
		{name: "demo-1.2.3/", typ: tar.TypeDir, mode: 0o755},
		{name: "demo-1.2.3/bin/demo", body: "#!/bin/sh\necho hi\n", mode: 0o755},
		{name: "demo-1.2.3/lib/x.js", body: "x"},
		{name: "demo-1.2.3/bin/alias", typ: tar.TypeSymlink, link: "../lib/x.js"},
	})
	withManifest(t, "tar.gz", 1, "bin", data)
	dir := privDir(t)
	in, err := Install(context.Background(), dir, runtime.GOOS, runtime.GOARCH, nil, fetchBytes(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(in) != 1 || len(in[0].Bins) != 1 {
		t.Fatalf("got %+v", in)
	}
	fi, err := os.Stat(filepath.Join(in[0].Bins[0], "demo"))
	if err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("demo: %v %v", fi, err)
	}
	if got, _ := os.Readlink(filepath.Join(in[0].Bins[0], "alias")); got != filepath.FromSlash("../lib/x.js") {
		t.Fatalf("alias -> %q", got)
	}
	// A second install keeps the pack (no download).
	if _, err := Install(context.Background(), dir, runtime.GOOS, runtime.GOARCH, nil,
		func(context.Context, string) (io.ReadCloser, error) { t.Fatal("downloaded again"); return nil, nil }); err != nil {
		t.Fatal(err)
	}
	tc := Toolchains(in)
	if len(tc) != 1 || tc[0]["language"] != "demo" {
		t.Fatalf("toolchains %v", tc)
	}
}

func TestInstallZip(t *testing.T) {
	data := zipOf(t, []entry{{name: "python.exe", body: "MZ"}, {name: "Lib/a.py", body: "x"}})
	withManifest(t, "zip", 0, ".", data)
	in, err := Install(context.Background(), privDir(t), runtime.GOOS, runtime.GOARCH, []string{"demo"}, fetchBytes(data))
	if err != nil || len(in) != 1 {
		t.Fatalf("%v %v", in, err)
	}
	if _, err := os.Stat(filepath.Join(in[0].Root, "Lib", "a.py")); err != nil {
		t.Fatal(err)
	}
}

func TestDigestMismatchWritesNothing(t *testing.T) {
	data := zipOf(t, []entry{{name: "a", body: "x"}})
	withManifest(t, "zip", 0, ".", data)
	dir := privDir(t)
	_, err := Install(context.Background(), dir, runtime.GOOS, runtime.GOARCH, nil, fetchBytes(append(data, 0)))
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("err = %v", err)
	}
	if ents, _ := os.ReadDir(dir); len(ents) != 0 {
		t.Fatalf("left behind %v", ents)
	}
}

func TestUnsafeArchivesRefused(t *testing.T) {
	cases := map[string][]entry{
		"dotdot":        {{name: "top/../../evil", body: "x"}},
		"absolute":      {{name: "/etc/evil", body: "x"}},
		"backslash":     {{name: `top\..\evil`, body: "x"}},
		"link-out":      {{name: "top/l", typ: tar.TypeSymlink, link: "../../etc/passwd"}},
		"link-abs":      {{name: "top/l", typ: tar.TypeSymlink, link: "/etc/passwd"}},
		"hardlink":      {{name: "top/h", typ: tar.TypeLink, link: "top/x"}},
		"device":        {{name: "top/d", typ: tar.TypeChar}},
		"dup-overwrite": {{name: "top/bin/x", body: "a"}, {name: "top/bin/x", body: "b"}},
	}
	for name, es := range cases {
		t.Run(name, func(t *testing.T) {
			data := tarGz(t, append([]entry{{name: "top/bin/", typ: tar.TypeDir, mode: 0o755}}, es...))
			withManifest(t, "tar.gz", 1, "bin", data)
			dir := privDir(t)
			if _, err := Install(context.Background(), dir, runtime.GOOS, runtime.GOARCH, nil, fetchBytes(data)); err == nil {
				t.Fatal("unsafe archive accepted")
			}
			if _, err := os.Stat(filepath.Join(dir, LockFile)); err == nil {
				t.Fatal("lock written for a refused pack")
			}
		})
	}
}

func TestLoadRejectsTamperedLock(t *testing.T) {
	data := zipOf(t, []entry{{name: "a", body: "x"}})
	withManifest(t, "zip", 0, ".", data)
	dir := privDir(t)
	if _, err := Install(context.Background(), dir, runtime.GOOS, runtime.GOARCH, nil, fetchBytes(data)); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(dir, LockFile)
	b, _ := os.ReadFile(lockPath)
	// A different digest no longer matches the pin: the pack is not loaded.
	os.WriteFile(lockPath, []byte(strings.Replace(string(b), digest(data), strings.Repeat("0", 64), 1)), 0o600)
	if in, err := Load(dir, runtime.GOOS, runtime.GOARCH); err != nil || len(in) != 0 {
		t.Fatalf("tampered digest loaded: %v %v", in, err)
	}
	// An unpinned pack name is an error.
	os.WriteFile(lockPath, []byte(strings.Replace(string(b), `"demo"`, `"evil"`, 1)), 0o600)
	if _, err := Load(dir, runtime.GOOS, runtime.GOARCH); err == nil {
		t.Fatal("unpinned pack accepted")
	}
}

func TestLoadMissingLockIsEmpty(t *testing.T) {
	in, err := Load(privDir(t), runtime.GOOS, runtime.GOARCH)
	if err != nil || in != nil {
		t.Fatalf("%v %v", in, err)
	}
}

func TestLoadRefusesSharedFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX modes")
	}
	dir := t.TempDir()
	os.Chmod(dir, 0o777)
	if _, err := Load(dir, runtime.GOOS, runtime.GOARCH); err == nil {
		t.Fatal("world-writable packs folder accepted")
	}
}

func TestBadURLRefused(t *testing.T) {
	for _, u := range []string{"http://nodejs.org/x", "https://evil.example/x", "https://user@nodejs.org/x"} {
		p := Pack{Name: "a", Version: "1", OS: "linux", Arch: "amd64", Language: "a", Tools: []string{"a"},
			URL: u, SHA256: strings.Repeat("a", 64), Format: "zip", Bin: []string{"."}}
		if validPack(p) == nil {
			t.Errorf("%s accepted", u)
		}
	}
}
