package contextpool

import (
	"math"
	"strings"
	"testing"
)

func TestVecRoundTripAndValidation(t *testing.T) {
	v := []float64{3, -4, 0.5, 0}
	s, ok := EncodeVec(v)
	if !ok {
		t.Fatal("encode")
	}
	d, ok := DecodeVec(s, 4)
	if !ok {
		t.Fatal("decode")
	}
	// Cosine of the original and the quantized vector stays close to 1.
	var dot, n float64
	for i, x := range v {
		dot += x * float64(d[i])
		n += x * x
	}
	if c := dot / math.Sqrt(n); c < 0.999 {
		t.Fatalf("cosine %v", c)
	}
	for name, bad := range map[string]func() bool{
		"empty":        func() bool { _, ok := EncodeVec(nil); return ok },
		"zero":         func() bool { _, ok := EncodeVec([]float64{0, 0}); return ok },
		"nan":          func() bool { _, ok := EncodeVec([]float64{1, math.NaN()}); return ok },
		"inf":          func() bool { _, ok := EncodeVec([]float64{math.Inf(1)}); return ok },
		"too long":     func() bool { _, ok := EncodeVec(make([]float64, MaxVecDims+1)); return ok },
		"wrong dims":   func() bool { _, ok := DecodeVec(s, 5); return ok },
		"not base64":   func() bool { _, ok := DecodeVec("!!", 1); return ok },
		"zero scale":   func() bool { _, ok := DecodeVec("AAAAAAE=", 1); return ok },
		"short buffer": func() bool { _, ok := DecodeVec("AAA=", 1); return ok },
	} {
		if bad() {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestVectorStoreAndHybridSearch(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pid := strings.Repeat("a", 32)
	shaA, shaB := strings.Repeat("1", 64), strings.Repeat("2", 64)
	ix := NewIndex()
	ix.Add("a.go", shaA, Chunk{N: 0, Start: 1, End: 2, Off: 0, Len: 5, Terms: 1, TF: map[string]int{"alpha": 1}})
	ix.Add("b.go", shaB, Chunk{N: 0, Start: 1, End: 2, Off: 0, Len: 5, Terms: 1, TF: map[string]int{"beta": 1}})
	ix.Finish()
	ea, _ := EncodeVec([]float64{1, 0})
	eb, _ := EncodeVec([]float64{0, 1})
	vf := &VecFile{Model: "m", Dims: 2, Trust: "private", Entries: map[string]string{VecKey(shaA, 0): ea, VecKey(shaB, 0): eb, VecKey(strings.Repeat("3", 64), 0): ea}}
	if err := st.SaveVectors(pid, vf); err != nil {
		t.Fatal(err)
	}
	got, err := st.LoadVectors(pid)
	if err != nil || got.Dims != 2 {
		t.Fatalf("load: %v", err)
	}
	d := ix.BuildDense(got) // the vector of the third digest is not in the index and is left out
	if d.Chunks() != 2 {
		t.Fatalf("dense chunks: %d", d.Chunks())
	}
	hits := ix.SearchDense(d, []float64{0, 2}, 5, "")
	if len(hits) != 1 || hits[0].Path != "b.go" {
		t.Fatalf("dense hits: %v", hits)
	}
	if h := ix.SearchDense(d, []float64{1, 0, 0}, 5, ""); h != nil {
		t.Fatal("wrong query length accepted")
	}
	if h := ix.SearchDense(d, []float64{0, 1}, 5, "a.go"); len(h) != 0 {
		t.Fatalf("prefix ignored: %v", h)
	}
	lex, _ := ix.Search("alpha", 5, "")
	fused := Fuse(lex, hits, 5)
	if len(fused) != 2 {
		t.Fatalf("fused: %v", fused)
	}
	// A path both lists rank first beats paths that only one list has.
	both := Fuse([]Hit{{DocRef: DocRef{Path: "x", N: 0}}, {DocRef: DocRef{Path: "y", N: 0}}}, []Hit{{DocRef: DocRef{Path: "y", N: 0}}}, 5)
	if both[0].Path != "y" {
		t.Fatalf("fusion order: %v", both)
	}
	vf.Prune(map[string]bool{shaA: true})
	if len(vf.Entries) != 1 {
		t.Fatalf("prune: %d", len(vf.Entries))
	}
	// A damaged file is refused.
	vf.Dims = 0
	_ = st.SaveVectors(pid, vf)
	if _, err := st.LoadVectors(pid); err != ErrCorrupt {
		t.Fatalf("damaged vectors: %v", err)
	}
}

func TestSymbolsRankingAndFilters(t *testing.T) {
	ix := NewIndex()
	ix.AddDefs("b.go", "s1", []Def{{Line: 3, Kind: "func", Name: "SaveRecord"}, {Line: 9, Kind: "type", Name: "Save"}})
	ix.AddDefs("a.go", "s2", []Def{{Line: 1, Kind: "func", Name: "autosave"}, {Line: 5, Kind: "func", Name: "save"}})
	got := ix.Symbols("save", "", "", false, 10)
	// Exact (case-insensitive) first by path, then prefix matches, then substring matches.
	want := []string{"a.go:save", "b.go:Save", "b.go:SaveRecord", "a.go:autosave"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i, s := range got {
		if s.Path+":"+s.Name != want[i] {
			t.Fatalf("order %d: %v", i, got)
		}
	}
	if n := len(ix.Symbols("save", "", "", true, 10)); n != 2 {
		t.Fatalf("exact: %d", n)
	}
	if n := len(ix.Symbols("save", "type", "", false, 10)); n != 1 {
		t.Fatalf("kind: %d", n)
	}
	if n := len(ix.Symbols("save", "", "a.go", false, 10)); n != 2 {
		t.Fatalf("prefix: %d", n)
	}
	if n := len(ix.Symbols("save", "", "", false, 1)); n != 1 || ix.Symbols("", "", "", false, 5) != nil {
		t.Fatal("limit or empty query")
	}
}
