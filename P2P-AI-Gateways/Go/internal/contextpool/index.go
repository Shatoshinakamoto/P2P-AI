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
	defs  []FileDefs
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
	out := topHits(hits, max)
	return out, terms
}

// FileDefs are the definitions found in one indexed file (line patterns, text.go).
type FileDefs struct {
	Path, SHA string
	Defs      []Def
}

// AddDefs records the definitions of one file for symbol lookup.
func (ix *Index) AddDefs(path, sha string, defs []Def) {
	if len(defs) > 0 {
		ix.defs = append(ix.defs, FileDefs{Path: path, SHA: sha, Defs: defs})
	}
}

// ByKind lists the entries of one kind (for example "todo") below a path prefix, by path and
// line, at most max.
func (ix *Index) ByKind(kind, prefix string, max int) []Symbol {
	var out []Symbol
	for _, f := range ix.defs {
		if prefix != "" && !MatchPrefix(f.Path, prefix) {
			continue
		}
		for _, d := range f.Defs {
			if d.Kind == kind {
				out = append(out, Symbol{f.Path, f.SHA, d.Kind, d.Name, d.Line})
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	if len(out) > max {
		out = out[:max]
	}
	return out
}

// Symbol is one definition found by Symbols.
type Symbol struct {
	Path, SHA, Kind, Name string
	Line                  int
}

// Symbols finds definitions whose name equals (exact) or contains name, ignoring case, optionally
// of one kind and only below a path prefix. Exact matches come first, then names that start
// with the query, then the rest, each group by path and line. At most max are returned.
func (ix *Index) Symbols(name, kind, prefix string, exact bool, max int) []Symbol {
	q := strings.ToLower(name)
	if q == "" || max < 1 {
		return nil
	}
	type ranked struct {
		s    Symbol
		rank int
	}
	var all []ranked
	for _, f := range ix.defs {
		if prefix != "" && !MatchPrefix(f.Path, prefix) {
			continue
		}
		for _, d := range f.Defs {
			if kind != "" && d.Kind != kind {
				continue
			}
			n := strings.ToLower(d.Name)
			rank := 3
			switch {
			case n == q:
				rank = 0
			case exact:
				continue
			case strings.HasPrefix(n, q):
				rank = 1
			case strings.Contains(n, q):
				rank = 2
			default:
				continue
			}
			all = append(all, ranked{Symbol{f.Path, f.SHA, d.Kind, d.Name, d.Line}, rank})
		}
	}
	sort.Slice(all, func(i, j int) bool {
		a, b := all[i], all[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.s.Path != b.s.Path {
			return a.s.Path < b.s.Path
		}
		return a.s.Line < b.s.Line
	})
	out := make([]Symbol, 0, min(max, len(all)))
	for _, r := range all {
		if len(out) >= max {
			break
		}
		out = append(out, r.s)
	}
	return out
}
