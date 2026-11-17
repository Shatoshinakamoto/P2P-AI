package contextpool

// build.go -- indexing the files of one project version into the pool, and loading the
// result as a searchable Index.
//
// Inputs: the manifest of the project (path, digest, size) and a function that returns a
// file's bytes. Output: an IndexFile on disk plus one FileMeta per new digest.
//
// SECURITY: see the package comment. In particular, a file is indexed only if (1) its manifest
// size is within the limit, (2) the bytes read hash to the manifest's digest, and (3) they are
// UTF-8 text without NUL bytes; anything else is recorded as skipped with a fixed reason and
// never with content (CWE-345, CWE-400, CWE-532). The build checks its context between files,
// so a cancelled or timed-out build stops (CWE-400).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// Limits bound one build.
type Limits struct {
	MaxFiles      int
	MaxFileBytes  int64
	MaxTotalBytes int64
	MaxChunks     int
}

// DefaultLimits: 5,000 files, 1 MiB per file, 64 MiB of text and 20,000 chunks per project
// (the index holds about 100 bytes of postings per distinct term per chunk in memory).
var DefaultLimits = Limits{MaxFiles: 5000, MaxFileBytes: 1 << 20, MaxTotalBytes: 64 << 20, MaxChunks: 20000}

// Reasons a file is skipped (fixed strings, shown to clients).
const (
	ReasonTooLarge       = "too_large"
	ReasonNotText        = "not_text"
	ReasonUnreadable     = "unreadable"
	ReasonNotAvailable   = "not_available"
	ReasonDigestMismatch = "digest_mismatch"
	ReasonPoolFull       = "pool_full"
	ReasonTooComplex     = "too_complex"
	ReasonReserved       = "reserved_name"
)

// SourceFile is one manifest entry.
type SourceFile struct {
	Path, SHA256 string
	Size         int64
}

// ReadFunc returns at most max+1 bytes of the file (more than max means "too large"). It
// returns ErrSourceUnavailable for a file that may not be read now (quarantined).
type ReadFunc func(f SourceFile, max int64) ([]byte, error)

// ErrSourceUnavailable marks a file the caller may not read (not scanned clean, missing).
var ErrSourceUnavailable = errUnavailable{}

type errUnavailable struct{}

func (errUnavailable) Error() string { return "contextpool: source unavailable" }

// binaryExt are extensions never read (their content is not text).
var binaryExt = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".ico": true,
	".bmp": true, ".tiff": true, ".pdf": true, ".zip": true, ".gz": true, ".tgz": true, ".bz2": true, ".xz": true,
	".7z": true, ".rar": true, ".jar": true, ".exe": true, ".dll": true, ".so": true, ".dylib": true, ".bin": true,
	".o": true, ".a": true, ".class": true, ".wasm": true, ".mp3": true, ".mp4": true, ".mov": true, ".avi": true,
	".wav": true, ".ogg": true, ".woff": true, ".woff2": true, ".ttf": true, ".otf": true, ".eot": true,
	".docx": true, ".xlsx": true, ".pptx": true, ".odt": true, ".ods": true, ".odp": true, ".sqlite": true, ".db": true}

// isText reports whether data is UTF-8 text: valid, no NUL, and almost no other control bytes.
func isText(data []byte) bool {
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	ctl := 0
	for _, b := range data {
		if b < 0x20 && b != '\t' && b != '\n' && b != '\r' && b != '\f' {
			ctl++
		}
	}
	return ctl <= len(data)/100
}

// Build indexes files into the store and saves the index file. prev is the last index of the
// project (nil if none): a path whose digest is unchanged keeps its entry without reading the
// file, and a digest that already has an entry (the same content at another path) is reused.
// progress, if not nil, is called after each file. On a cancelled context it returns the
// context's error and leaves the previous index file as it was.
func Build(ctx context.Context, st *Store, pid string, projectVersion int64, files []SourceFile, read ReadFunc, prev *IndexFile, lim Limits, progress func(done, total int)) (*IndexFile, error) {
	sorted := append([]SourceFile(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	out := &IndexFile{ProjectVersion: projectVersion, BuiltAt: time.Now().Unix(), Files: map[string]FileState{}}
	keep := map[string]bool{}
	var chunks int
	for i, f := range sorted {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fs := indexOne(st, pid, f, read, prev, lim, i, out.Totals.Bytes, chunks)
		out.Files[f.Path] = fs
		out.Totals.Files++
		if fs.State == StateIndexed {
			out.Totals.Indexed++
			out.Totals.Bytes += fs.Bytes
			out.Totals.Chunks += fs.Chunks
			chunks += fs.Chunks
			keep[fs.SHA256] = true
		} else {
			out.Totals.Skipped++
		}
		if progress != nil {
			progress(i+1, len(sorted))
		}
	}
	if err := st.SaveIndex(pid, out); err != nil {
		return nil, err
	}
	st.Prune(pid, keep)
	return out, nil
}

// indexOne decides and, when needed, does the work for one file.
func indexOne(st *Store, pid string, f SourceFile, read ReadFunc, prev *IndexFile, lim Limits, n int, usedBytes int64, usedChunks int) FileState {
	skip := func(reason string) FileState {
		return FileState{SHA256: f.SHA256, Bytes: f.Size, State: StateSkipped, Reason: reason}
	}
	switch {
	case !ValidSHA(f.SHA256):
		return skip(ReasonUnreadable)
	case n >= lim.MaxFiles:
		return skip(ReasonPoolFull)
	case f.Size > lim.MaxFileBytes:
		return skip(ReasonTooLarge)
	case binaryExt[Ext(f.Path)]:
		return skip(ReasonNotText)
	case strings.Contains("/"+f.Path, "/.p2p-tmp-"):
		return skip(ReasonReserved)
	}
	fits := func(bytes int64, chunks int) bool {
		return usedBytes+bytes <= lim.MaxTotalBytes && usedChunks+chunks <= lim.MaxChunks
	}
	reuse := func(m *FileMeta) FileState {
		if !fits(int64(m.Bytes), len(m.Chunks)) {
			return skip(ReasonPoolFull)
		}
		return FileState{SHA256: f.SHA256, Bytes: int64(m.Bytes), Lines: m.Lines, Chunks: len(m.Chunks), Defs: len(m.Defs), State: StateIndexed}
	}
	// An entry for this digest (unchanged file, or the same content at another path) is reused;
	// it was written only after its digest matched, so it needs no new read.
	if st.HasMeta(pid, f.SHA256) {
		if m, err := st.GetMeta(pid, f.SHA256); err == nil {
			return reuse(m)
		}
	}
	// A file that was read before and refused for its content (not text, or too complex to split)
	// keeps that verdict while its digest is the same: the same bytes give the same answer, so a
	// rebuild does not read it again. Refusals that depend on the budget (pool_full), on access
	// (not_available, unreadable) or on a digest mismatch are always tried again.
	// SECURITY: matched on path and digest, so changed content is always read and checked (CWE-345).
	if prev != nil {
		if p, ok := prev.Files[f.Path]; ok && p.SHA256 == f.SHA256 && p.State == StateSkipped &&
			(p.Reason == ReasonNotText || p.Reason == ReasonTooComplex) {
			return skip(p.Reason)
		}
	}
	data, err := read(f, lim.MaxFileBytes)
	switch {
	case err == ErrSourceUnavailable:
		return skip(ReasonNotAvailable)
	case err != nil:
		return skip(ReasonUnreadable)
	case int64(len(data)) > lim.MaxFileBytes:
		return skip(ReasonTooLarge)
	}
	// SECURITY: the entry is keyed by the digest, so the bytes must hash to it (CWE-345).
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != f.SHA256 {
		return skip(ReasonDigestMismatch)
	}
	if !isText(data) {
		return skip(ReasonNotText)
	}
	cs, lines, err := SplitChunks(data)
	if err != nil {
		return skip(ReasonTooComplex)
	}
	if !fits(int64(len(data)), len(cs)) {
		return skip(ReasonPoolFull)
	}
	meta := &FileMeta{SHA256: f.SHA256, Bytes: len(data), Lines: lines, Defs: FindDefs(f.Path, data)}
	for _, c := range cs {
		meta.Chunks = append(meta.Chunks, ChunkMeta{N: c.N, Start: c.Start, End: c.End, Off: c.Off, Len: c.Len, Terms: c.Terms, TF: c.TF})
	}
	if err := st.PutMeta(pid, meta); err != nil {
		return skip(ReasonUnreadable)
	}
	return FileState{SHA256: f.SHA256, Bytes: int64(len(data)), Lines: lines, Chunks: len(cs), Defs: len(meta.Defs), State: StateIndexed}
}

// LoadSearchIndex builds the searchable index for an index file. A file whose entry is missing
// or damaged is left out (the next build restores it) and counted in the second result.
func LoadSearchIndex(st *Store, pid string, ixf *IndexFile) (*Index, int) {
	paths := make([]string, 0, len(ixf.Files))
	for p, f := range ixf.Files {
		if f.State == StateIndexed {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	ix, missing := NewIndex(), 0
	for _, p := range paths {
		sha := ixf.Files[p].SHA256
		m, err := st.GetMeta(pid, sha) // one entry in memory at a time
		if err != nil {
			missing++
			continue
		}
		ix.AddDefs(p, sha, m.Defs)
		for _, c := range m.Chunks {
			ix.Add(p, sha, Chunk{N: c.N, Start: c.Start, End: c.End, Off: c.Off, Len: c.Len, Terms: c.Terms, TF: c.TF})
		}
	}
	ix.Finish()
	return ix, missing
}
