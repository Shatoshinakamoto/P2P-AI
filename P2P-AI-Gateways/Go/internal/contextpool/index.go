package contextpool

// index.go -- the in-memory BM25 index built from the stored chunk metadata of one project.
//
// How it works: for every indexed file the build stored, per chunk, its line range, byte range
// and term counts (store.go). Loading adds those chunks as documents and builds an inverted
// index (term -> postings). A search scores chunks with Okapi BM25 (k1 = 1.2, b = 0.75), adds
// a small bonus when a query term is part of the file's path, and returns the best chunks,
// at most three per file so one file cannot fill the answer.
//
// SECURITY: the index holds terms and positions only (no file text); a query is tokenized
// with the same bounded tokenizer and capped at maxQueryTerms terms (CWE-400). Memory is
// bounded by the build's limits (Limits.MaxChunks, MaxTermsPerChunk).

import (
	"math"
	"sort"
	"strings"
)

const (
	maxQueryTerms = 32
	maxPerFile    = 3
	bm25K1        = 1.2
	bm25B         = 0.75
)

// DocRef identifies one chunk of one file of the current project version.
type DocRef struct {
	Path, SHA               string
	N, Start, End, Off, Len int
	Terms                   int
}

type posting struct {
	doc int32
	tf  uint16
}

// Index is a searchable set of chunks. It is read-only after Finish and safe for concurrent
// searches.
type Index struct {
	docs  []DocRef
	post  map[string][]posting
	total int
	avg   float64
}

// Hit is one search result.
type Hit struct {
	DocRef
	Score float64
}

// NewIndex returns an empty index.
func NewIndex() *Index { return &Index{post: map[string][]posting{}} }

// Add puts one chunk of the file at path (content digest sha) into the index.
func (ix *Index) Add(path, sha string, c Chunk) {
	id := int32(len(ix.docs))
	ix.docs = append(ix.docs, DocRef{Path: path, SHA: sha, N: c.N, Start: c.Start, End: c.End, Off: c.Off, Len: c.Len, Terms: c.Terms})
	ix.total += c.Terms
	for t, n := range c.TF {
		ix.post[t] = append(ix.post[t], posting{doc: id, tf: uint16(min(n, math.MaxUint16))})
	}
}

// Finish fixes the average chunk length; call it once after the last Add.
func (ix *Index) Finish() {
	if len(ix.docs) > 0 {
		ix.avg = float64(ix.total) / float64(len(ix.docs))
	}
	if ix.avg < 1 {
		ix.avg = 1
	}
}

// Chunks is the number of chunks in the index.
func (ix *Index) Chunks() int { return len(ix.docs) }

// MatchPrefix reports whether path is the file prefix itself or lies below it as a folder.
// An empty prefix matches everything.
func MatchPrefix(path, prefix string) bool {
	prefix = strings.TrimSuffix(prefix, "/")
	return prefix == "" || path == prefix || strings.HasPrefix(path, prefix+"/")
}

// Search returns at most max chunks for the query, best first, optionally only below a path
// prefix. It returns nothing for a query without usable terms. The terms used are returned
// too, so a caller can pick a snippet.
func (ix *Index) Search(query string, max int, prefix string) ([]Hit, []string) {
	seen := map[string]bool{}
	var terms []string
	for _, t := range Tokens(query) {
		if !seen[t] && len(terms) < maxQueryTerms {
			seen[t] = true
			terms = append(terms, t)
		}
	}
	n := float64(len(ix.docs))
	scores := map[int32]float64{}
	for _, t := range terms {
		pl := ix.post[t]
		if len(pl) == 0 {
			continue
		}
		df := float64(len(pl))
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		for _, p := range pl {
			d := &ix.docs[p.doc]
			if prefix != "" && !MatchPrefix(d.Path, prefix) {
				continue
			}
			tf := float64(p.tf)
			scores[p.doc] += idf * tf * (bm25K1 + 1) / (tf + bm25K1*(1-bm25B+bm25B*float64(d.Terms)/ix.avg))
		}
	}
	hits := make([]Hit, 0, len(scores))
	for id, s := range scores {
		d := ix.docs[id]
		// A query term in the file's path is a strong hint (a file named like the question).
		pathTerms := map[string]bool{}
		for _, pt := range Tokens(d.Path) {
			pathTerms[pt] = true
		}
		for _, t := range terms {
			if pathTerms[t] {
				s += 1.0
			}
		}
		hits = append(hits, Hit{DocRef: d, Score: s})
	}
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
	return out, terms
}
