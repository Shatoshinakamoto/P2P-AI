package contextpool

// large_repo_test.go -- the "large" pool size on a real, large source tree (docs/features/context-pool.md,
// "Sizes"). Skipped unless CONTEXTPOOL_LARGE_REPO names one or more folders (":"-separated), for example the Go
// toolchain's src/ plus the Cargo registry's sources, so normal test runs stay fast and need no corpus.
//
// What it checks: a lexical build with the Large limits finishes, stays inside every Large cap (files, bytes,
// chunks, the stored index.json read cap), the saved index loads back and searches, a second build with the
// previous index reuses every unchanged file without reading it, and a search answers fast enough for a tool
// call. It logs wall times, heap and counts so the result can be compared across machines.
//
// SECURITY: read-only on the corpus; files are read through the same ReadFunc contract as production (at most
// max+1 bytes, CWE-400); symbolic links are not followed (CWE-59). The store lives in t.TempDir().

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLargeRepoBuild(t *testing.T) {
	roots := os.Getenv("CONTEXTPOOL_LARGE_REPO")
	if roots == "" {
		t.Skip("set CONTEXTPOOL_LARGE_REPO to one or more source folders (\":\"-separated) to run this test")
	}
	z := Large
	// Collect up to MaxProjectFiles regular files, as a project of that size would hold them. The path inside
	// the project is "<root index>/<relative path>", so two roots cannot collide.
	var src []SourceFile
	abs := map[string]string{}
	walkStart := time.Now()
	for ri, root := range strings.Split(roots, ":") {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || len(src) >= z.MaxProjectFiles {
				return nil // unreadable entries are skipped; the cap ends the walk early
			}
			if d.Type()&fs.ModeSymlink != 0 || !d.Type().IsRegular() {
				return nil // SECURITY: no symlinks (CWE-59)
			}
			info, ierr := d.Info()
			if ierr != nil {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			key := string(rune('a'+ri)) + "/" + filepath.ToSlash(rel)
			// The digest is what the project store would hold; computed here once per file.
			f, oerr := os.Open(p)
			if oerr != nil {
				return nil
			}
			h := sha256.New()
			_, cerr := io.Copy(h, f)
			f.Close()
			if cerr != nil {
				return nil
			}
			src = append(src, SourceFile{Path: key, SHA256: hex.EncodeToString(h.Sum(nil)), Size: info.Size()})
			abs[key] = p
			return nil
		})
		if err != nil {
			t.Fatalf("walk %d: %v", ri, err)
		}
	}
	t.Logf("corpus: %d files listed in %s", len(src), time.Since(walkStart).Round(time.Millisecond))
	reads := 0
	read := func(f SourceFile, max int64) ([]byte, error) {
		reads++
		fh, err := os.Open(abs[f.Path])
		if err != nil {
			return nil, ErrSourceUnavailable
		}
		defer fh.Close()
		return io.ReadAll(io.LimitReader(fh, max+1)) // the ReadFunc contract: at most max+1 bytes
	}

	st, err := OpenSized(filepath.Join(t.TempDir(), "context-pool"), z)
	if err != nil {
		t.Fatal(err)
	}
	const pid = "1a26e0000000000000000000000000ff"
	runtime.GC()
	t0 := time.Now()
	ixf, err := Build(context.Background(), st, pid, 1, src, read, nil, z.Build, nil)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	buildTime := time.Since(t0)
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	tot := ixf.Totals
	t.Logf("first build: %s; files %d, indexed %d, skipped %d, bytes %d, chunks %d; heap in use %d MiB, total alloc %d MiB",
		buildTime.Round(time.Millisecond), tot.Files, tot.Indexed, tot.Skipped, tot.Bytes, tot.Chunks, ms.HeapInuse>>20, ms.TotalAlloc>>20)
	reasons := map[string]int{}
	for _, f := range ixf.Files {
		if f.State != StateIndexed {
			reasons[f.Reason]++
		}
	}
	t.Logf("skipped by reason: %v", reasons)
	if tot.Indexed == 0 || tot.Chunks > z.Build.MaxChunks || tot.Bytes > z.Build.MaxTotalBytes || tot.Files > z.Build.MaxFiles {
		t.Fatalf("totals outside the Large caps: %+v", tot)
	}
	if fi, err := os.Stat(filepath.Join(st.root, pid, "index.json")); err == nil {
		t.Logf("index.json: %d MiB (read cap %d MiB)", fi.Size()>>20, z.MaxIndexBytes>>20)
		if fi.Size() > z.MaxIndexBytes {
			t.Fatalf("index.json %d bytes is above the read cap %d: it could not be loaded again", fi.Size(), z.MaxIndexBytes)
		}
	}

	// Load and search, as the gateway does after a restart.
	t1 := time.Now()
	loaded, err := st.LoadIndex(pid)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	ix, missing := LoadSearchIndex(st, pid, loaded)
	loadTime := time.Since(t1)
	runtime.ReadMemStats(&ms)
	t.Logf("load + search index: %s; chunks %d, missing %d; heap in use %d MiB", loadTime.Round(time.Millisecond), ix.Chunks(), missing, ms.HeapInuse>>20)
	if missing != 0 || ix.Chunks() != tot.Chunks {
		t.Fatalf("search index has %d of %d chunks, %d missing", ix.Chunks(), tot.Chunks, missing)
	}
	var worst time.Duration
	for _, q := range []string{"parse duration", "http server shutdown", "serde deserialize", "tokio runtime spawn", "utf8 valid string", "mutex lock unlock"} {
		ts := time.Now()
		hits, _ := ix.Search(q, 8, "")
		d := time.Since(ts)
		worst = max(worst, d)
		top := ""
		if len(hits) > 0 {
			top = hits[0].Path
		}
		t.Logf("search %q: %d hits in %s; top %s", q, len(hits), d.Round(time.Microsecond), top)
	}
	// A tool call must not wait seconds for a lexical search (agent runs give a tool 60 s, but a model loop
	// calls search often).
	if worst > 2*time.Second {
		t.Fatalf("slowest search took %s", worst)
	}

	// A rebuild with nothing changed reads no file it already indexed or refused for its content.
	reads = 0
	t2 := time.Now()
	if _, err := Build(context.Background(), st, pid, 2, src, read, loaded, z.Build, nil); err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	t.Logf("rebuild without changes: %s, %d files read", time.Since(t2).Round(time.Millisecond), reads)
	// Only files refused for the pool's budget are read again (the budget can change between
	// builds); every other unchanged file keeps its entry or its verdict without a read.
	if reads > reasons[ReasonPoolFull] {
		t.Fatalf("rebuild read %d unchanged files (at most %d pool_full files may be re-tried)", reads, reasons[ReasonPoolFull])
	}
}
