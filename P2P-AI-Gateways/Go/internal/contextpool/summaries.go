package contextpool

// summaries.go -- stored model-built summaries (ADR-020 tier 1: one file, tier 3: the project).
//
// A summary is model output about untrusted file text: it can be wrong and can carry injected
// instructions. Each entry therefore records its sources, model, trust level and time, and the
// gateway marks it untrusted when it serves it. A file summary is keyed by the file's digest, so
// it is stale the moment the file changes; the project summary records a digest over every
// (path, digest) pair it was built from.
//
// SECURITY: same file modes, atomic writes and size caps as the rest of the store (CWE-732,
// CWE-362, CWE-400); the gateway, not this package, decides who may read an entry (NIST AC-3).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"sort"
)

const maxSummaryBytes = 8 << 20

// Summary is one stored summary.
type Summary struct {
	Text   string `json:"text"`
	Model  string `json:"model"`
	Trust  string `json:"trust"` // level of the key that built it (private, trusted, public)
	At     int64  `json:"at"`
	Source string `json:"source"` // file digest, or SourceDigest of the project for the project summary
}

// Summaries holds every summary of one project, keyed "file:<sha256>" and "project".
type Summaries struct {
	Version int                `json:"version"`
	Entries map[string]Summary `json:"entries"`
}

// FileKey is the key of a file summary.
func FileKey(sha string) string { return "file:" + sha }

// ProjectKey is the key of the project summary.
const ProjectKey = "project"

// SourceDigest is a digest over the indexed files (path and digest) a project summary describes.
func SourceDigest(ixf *IndexFile) string {
	var lines []string
	for p, f := range ixf.Files {
		if f.State == StateIndexed {
			lines = append(lines, p+"\x00"+f.SHA256)
		}
	}
	sort.Strings(lines)
	h := sha256.New()
	for _, l := range lines {
		h.Write([]byte(l))
		h.Write([]byte{'\n'})
	}
	return hex.EncodeToString(h.Sum(nil))
}

// LoadSummaries reads the project's summaries; a missing file is an empty set.
func (s *Store) LoadSummaries(pid string) (*Summaries, error) {
	d, err := s.dir(pid)
	if err != nil {
		return nil, err
	}
	out := &Summaries{Version: formatVersion, Entries: map[string]Summary{}}
	b, err := readCapped(filepath.Join(d, "summaries.json"), maxSummaryBytes)
	if err == ErrNotFound {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var in Summaries
	if json.Unmarshal(b, &in) != nil || in.Version != formatVersion {
		return nil, ErrCorrupt
	}
	if in.Entries != nil {
		out.Entries = in.Entries
	}
	return out, nil
}

// SaveSummaries writes the project's summaries.
func (s *Store) SaveSummaries(pid string, sm *Summaries) error {
	d, err := s.dir(pid)
	if err != nil {
		return err
	}
	sm.Version = formatVersion
	b, err := json.Marshal(sm)
	if err != nil {
		return err
	}
	return writeAtomic(d, "summaries.json", b)
}

// PruneSummaries drops file summaries whose digest is not in keep.
func (sm *Summaries) PruneSummaries(keep map[string]bool) {
	for k := range sm.Entries {
		if len(k) > 5 && k[:5] == "file:" && !keep[k[5:]] {
			delete(sm.Entries, k)
		}
	}
}
