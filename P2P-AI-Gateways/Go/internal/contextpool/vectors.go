package contextpool

// vectors.go -- dense retrieval data of the context pool (ADR-020 point 5): one embedding per
// chunk, kept next to the lexical index, and the code that ranks chunks by cosine similarity
// and fuses that ranking with BM25.
//
// What is stored: vectors.json = {version, model, dims, trust, at, entries:{"<sha256>:<n>": q}}.
// q is base64 of a 4-byte little-endian float32 scale followed by dims signed bytes: the unit
// vector, quantized to 8 bits (about 1 byte per dimension; a 768-dimension chunk costs under
// 1.1 KB). The vectors are derived from file text, so they have the same sensitivity as the
// files and live in the same 0700/0600 folder; no file text is stored.
//
// SECURITY controls:
//   - Every value read back is validated: version, dimension range, entry count, exact vector
//     length, finite scale; a damaged file is ErrCorrupt and dense search is simply off until a
//     new build (CWE-20, SI-10).
//   - The file is size-capped on read (CWE-400) and written atomically with 0600 (writeAtomic).
//   - The model name and trust level the vectors were made with are stored; the gateway uses the
//     vectors only for a caller whose own level is met by it and who may use that model (AC-4).
//
// Dependencies: standard library only.

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	maxVectorBytes = 96 << 20
	// MaxVecDims bounds the length of a vector; MaxVecChunks the number of stored vectors in the
	// standard preset (a Store uses its own preset, sizes.go).
	MaxVecDims   = 4096
	MaxVecChunks = 20000
	rrfK         = 60.0
)

// VecFile is the stored vector set of one project.
type VecFile struct {
	Version int               `json:"version"`
	Model   string            `json:"model"`
	Dims    int               `json:"dims"`
	Trust   string            `json:"trust"`
	At      int64             `json:"at"`
	Entries map[string]string `json:"entries"`
}

// VecKey is the key of a chunk's vector.
func VecKey(sha string, n int) string { return sha + ":" + strconv.Itoa(n) }

// EncodeVec normalizes v to unit length and quantizes it. ok is false for an empty, non-finite
// or all-zero vector.
func EncodeVec(v []float64) (string, bool) {
	if len(v) == 0 || len(v) > MaxVecDims {
		return "", false
	}
	var sum, peak float64
	for _, x := range v {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "", false
		}
		sum += x * x
	}
	if sum == 0 {
		return "", false
	}
	norm := math.Sqrt(sum)
	for _, x := range v {
		peak = math.Max(peak, math.Abs(x/norm))
	}
	buf := make([]byte, 4+len(v))
	binary.LittleEndian.PutUint32(buf, math.Float32bits(float32(peak)))
	for i, x := range v {
		buf[4+i] = byte(int8(math.Round(x / norm / peak * 127)))
	}
	return base64.StdEncoding.EncodeToString(buf), true
}

// DecodeVec returns the unit vector stored in s, or false when s is not exactly a vector of
// dims values with a finite, positive scale.
func DecodeVec(s string, dims int) ([]float32, bool) {
	buf, err := base64.StdEncoding.DecodeString(s)
	if err != nil || dims < 1 || len(buf) != 4+dims {
		return nil, false
	}
	scale := math.Float32frombits(binary.LittleEndian.Uint32(buf))
	if !(scale > 0) || math.IsInf(float64(scale), 0) {
		return nil, false
	}
	out := make([]float32, dims)
	var norm float64
	for i := range out {
		out[i] = float32(int8(buf[4+i])) / 127 * scale
		norm += float64(out[i]) * float64(out[i])
	}
	if norm == 0 {
		return nil, false
	}
	inv := float32(1 / math.Sqrt(norm))
	for i := range out {
		out[i] *= inv // back to unit length: the dot product is then the cosine
	}
	return out, true
}

// LoadVectors reads the project's vectors; ErrNotFound when there are none.
func (s *Store) LoadVectors(pid string) (*VecFile, error) {
	d, err := s.dir(pid)
	if err != nil {
		return nil, err
	}
	b, err := readCapped(filepath.Join(d, "vectors.json"), s.sizes.MaxVectorBytes) // SECURITY: size-capped read (CWE-400)
	if err != nil {
		return nil, err
	}
	var vf VecFile
	if json.Unmarshal(b, &vf) != nil || vf.Version != formatVersion || vf.Dims < 1 || vf.Dims > MaxVecDims ||
		len(vf.Entries) > s.sizes.MaxVecChunks || vf.Model == "" || len(vf.Model) > 128 {
		return nil, ErrCorrupt
	}
	return &vf, nil
}

// SaveVectors writes the project's vectors.
func (s *Store) SaveVectors(pid string, vf *VecFile) error {
	d, err := s.dir(pid)
	if err != nil {
		return err
	}
	vf.Version = formatVersion
	b, err := json.Marshal(vf)
	if err != nil {
		return err
	}
	return writeAtomic(d, "vectors.json", b)
}

// Prune drops the vectors of digests that are not in keep.
func (vf *VecFile) Prune(keep map[string]bool) {
	for k := range vf.Entries {
		i := strings.IndexByte(k, ':')
		if i < 0 || !keep[k[:i]] {
			delete(vf.Entries, k)
		}
	}
}

// Dense is the in-memory vector set of one index, ready for cosine ranking.
type Dense struct {
	Model string
	Trust string
	dims  int
	ids   []int32
	vecs  [][]float32
}

// Chunks is the number of vectors in the set.
func (d *Dense) Chunks() int {
	if d == nil {
		return 0
	}
	return len(d.ids)
}

// BuildDense decodes the stored vectors of the chunks that ix holds; a vector of a chunk that is
// not in the index (the file changed since) or that does not decode is left out.
func (ix *Index) BuildDense(vf *VecFile) *Dense {
	d := &Dense{Model: vf.Model, Trust: vf.Trust, dims: vf.Dims}
	for i := range ix.docs {
		doc := &ix.docs[i]
		s, ok := vf.Entries[VecKey(doc.SHA, doc.N)]
		if !ok {
			continue
		}
		if v, ok := DecodeVec(s, vf.Dims); ok {
			d.ids = append(d.ids, int32(i))
			d.vecs = append(d.vecs, v)
		}
	}
	return d
}

// SearchDense ranks the chunks by cosine similarity to q (any length: it must equal the stored
// dimension, else nothing is returned) and returns the best max, at most maxPerFile per file,
// optionally only below a path prefix. Similarities of 0.2 or less are dropped.
func (ix *Index) SearchDense(d *Dense, q []float64, max int, prefix string) []Hit {
	if d == nil || len(q) != d.dims || max < 1 {
		return nil
	}
	var norm float64
	for _, x := range q {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		norm += x * x
	}
	if norm == 0 {
		return nil
	}
	inv := 1 / math.Sqrt(norm)
	var hits []Hit
	for i, id := range d.ids {
		doc := ix.docs[id]
		if prefix != "" && !MatchPrefix(doc.Path, prefix) {
			continue
		}
		var dot float64
		for j, x := range d.vecs[i] {
			dot += float64(x) * q[j] * inv
		}
		if dot > 0.2 {
			hits = append(hits, Hit{DocRef: doc, Score: dot})
		}
	}
	return topHits(hits, max)
}

// topHits sorts hits best first (ties by path and chunk number) and keeps at most max, at most
// maxPerFile per file.
func topHits(hits []Hit, max int) []Hit {
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if a.Score != b.Score {
			return a.Score > b.Score
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.N < b.N
	})
	out := make([]Hit, 0, min(max, len(hits)))
	perFile := map[string]int{}
	for _, h := range hits {
		if len(out) >= max {
			break
		}
		if perFile[h.Path] >= maxPerFile {
			continue
		}
		perFile[h.Path]++
		out = append(out, h)
	}
	return out
}

// Fuse merges a lexical and a dense ranking with reciprocal rank fusion (score = sum of
// 1/(60+rank)), which needs no tuning between the two score scales. The result has at most max
// hits, at most maxPerFile per file; Score holds the fused value.
func Fuse(lexical, dense []Hit, max int) []Hit {
	type key struct {
		path string
		n    int
	}
	acc := map[key]*Hit{}
	for _, list := range [][]Hit{lexical, dense} {
		for rank, h := range list {
			k := key{h.Path, h.N}
			if acc[k] == nil {
				c := h
				c.Score = 0
				acc[k] = &c
			}
			acc[k].Score += 1 / (rrfK + float64(rank+1))
		}
	}
	all := make([]Hit, 0, len(acc))
	for _, h := range acc {
		all = append(all, *h)
	}
	return topHits(all, max)
}
