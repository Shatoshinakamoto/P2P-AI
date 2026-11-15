package contextpool

// sizes_test.go -- checks for the size presets (sizes.go): the standard preset keeps the limits
// the pool had before presets, "large" only raises limits and keeps every one finite, unknown
// names fail closed (CWE-20, CWE-400), and a store applies its own preset's read caps.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSizesStandardUnchanged(t *testing.T) {
	z, err := SizesByName("")
	if err != nil || z.Name != "standard" {
		t.Fatalf("empty name: %+v %v", z, err)
	}
	// The default must be exactly the pre-preset limits, so earlier rounds stay comparable.
	if z.Build != DefaultLimits || z.MaxIndexBytes != 32<<20 || z.MaxVecChunks != 20000 || z.MaxVectorBytes != 96<<20 ||
		z.EmbedPerBuild != 5000 || z.BuildTimeout.Minutes() != 30 || z.MaxCached != 4 || z.MaxProjectFiles != 10000 {
		t.Fatalf("standard changed: %+v", z)
	}
}

func TestSizesLargeRaisesButStaysFinite(t *testing.T) {
	s, l := Standard, Large
	if l.Build.MaxFiles < s.Build.MaxFiles || l.Build.MaxTotalBytes < s.Build.MaxTotalBytes || l.Build.MaxChunks < s.Build.MaxChunks ||
		l.MaxIndexBytes < s.MaxIndexBytes || l.MaxVecChunks < s.MaxVecChunks || l.MaxVectorBytes < s.MaxVectorBytes ||
		l.EmbedPerBuild < s.EmbedPerBuild || l.BuildTimeout < s.BuildTimeout || l.MaxProjectFiles < s.MaxProjectFiles {
		t.Fatalf("large lowers a limit: %+v", l)
	}
	// SECURITY: every limit stays positive and bounded (CWE-400, CWE-770).
	if l.Build.MaxFileBytes != s.Build.MaxFileBytes || l.MaxCached < 1 || l.MaxVectorBytes > 1<<30 || l.MaxIndexBytes > 1<<30 ||
		l.BuildTimeout.Hours() > 6 || l.Build.MaxTotalBytes > 1<<30 {
		t.Fatalf("large out of bounds: %+v", l)
	}
	// 500 MB of text in 4.8 KB chunks must fit the chunk and vector caps.
	if need := (500 << 20) / TargetChunkBytes; l.Build.MaxChunks < need || l.MaxVecChunks < need || l.EmbedPerBuild < need {
		t.Fatalf("large cannot hold 500 MB: need %d chunks, %+v", need, l)
	}
	// The vector file for MaxVecChunks vectors at the largest dimension must fit its read cap.
	perVec := int64((MaxVecDims+4+2)/3*4 + 100) // base64 of scale + dims bytes, plus key and JSON
	if int64(l.MaxVecChunks)*perVec > l.MaxVectorBytes {
		t.Fatalf("vector cap too small: %d x %d > %d", l.MaxVecChunks, perVec, l.MaxVectorBytes)
	}
}

func TestSizesUnknownFailsClosed(t *testing.T) {
	for _, n := range []string{"LARGE ", "huge", "unlimited", "0"} {
		if _, err := SizesByName(n); err == nil {
			t.Errorf("%q accepted", n)
		}
	}
}

func TestStoreUsesItsPresetReadCaps(t *testing.T) {
	root := t.TempDir()
	pid := "0123456789abcdef0123456789abcdef"
	tiny := Standard
	tiny.MaxIndexBytes = 64
	st, err := OpenSized(root, tiny)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SaveIndex(pid, &IndexFile{ProjectVersion: 1, Files: map[string]FileState{"a.txt": {SHA256: strings.Repeat("a", 64), State: StateIndexed}}}); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(root, pid, "index.json")); err != nil || fi.Size() <= 64 {
		t.Fatalf("index not written as expected: %v", err)
	}
	// SECURITY: over the preset's cap the file is treated as damaged, never read whole (CWE-400).
	if _, err := st.LoadIndex(pid); err != ErrCorrupt {
		t.Fatalf("over-cap index: %v", err)
	}
	big, _ := OpenSized(root, Standard)
	if _, err := big.LoadIndex(pid); err != nil {
		t.Fatalf("standard read: %v", err)
	}
}
