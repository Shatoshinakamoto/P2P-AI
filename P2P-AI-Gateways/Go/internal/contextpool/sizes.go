package contextpool

// sizes.go -- the pool's size presets: "standard" (the default, today's limits) and "large"
// (for 100 to 500 MB codebases on machines with 64 GB or more of unified memory).
//
// Why presets and not free numbers: every limit below bounds memory, disk or wall time (CWE-400,
// CWE-770). A free number per limit invites a value that exhausts a small machine; two fixed,
// reviewed presets keep each combination tested and documented
// (docs/features/context-pool.md#size-presets). The operator picks one with
// GATEWAY_CONTEXT_POOL_SIZE; the volunteer setup's "Hardware profile" option sets "large" only
// for its unified-memory profiles (decided by the owner 2026-11-15).
//
// Inputs: the preset name from the gateway's configuration (validated there and again here).
// Outputs: a Sizes value; nothing is read or written.
//
// SECURITY: an unknown name is an error, never a silent fallback to the larger preset (fail
// closed, CWE-20). "large" raises caps but keeps every one finite.
//
// Dependencies: standard library only.

import (
	"fmt"
	"time"
)

// Sizes holds every size limit of the pool that a preset changes.
type Sizes struct {
	// Name is "standard" or "large".
	Name string
	// Build bounds one lexical build: files, bytes per file, total text bytes and chunks.
	Build Limits
	// MaxIndexBytes caps the stored index.json read back (CWE-400).
	MaxIndexBytes int64
	// MaxVecChunks caps the vectors kept per project; MaxVectorBytes caps vectors.json.
	MaxVecChunks   int
	MaxVectorBytes int64
	// EmbedPerBuild caps the chunks one build embeds; later builds embed the rest.
	EmbedPerBuild int
	// BuildTimeout is one build's wall-time limit.
	BuildTimeout time.Duration
	// MaxCached is the number of projects whose search index stays in memory.
	MaxCached int
	// MaxProjectFiles caps the files of one project (enforced by the gateway's project store).
	MaxProjectFiles int
}

// Standard is the default preset: exactly the limits the pool had before presets existed.
var Standard = Sizes{
	Name:            "standard",
	Build:           DefaultLimits,
	MaxIndexBytes:   maxIndexBytes,
	MaxVecChunks:    MaxVecChunks,
	MaxVectorBytes:  maxVectorBytes,
	EmbedPerBuild:   5000,
	BuildTimeout:    30 * time.Minute,
	MaxCached:       4,
	MaxProjectFiles: 10000,
}

// Large fits a 500 MB codebase: about 110,000 chunks of 4.8 KB. Sized for a 64 GB+
// unified-memory machine:
//   - lexical index in memory: up to a few GB for 120,000 chunks, so only 1 project is cached;
//   - vectors: 120,000 x 4,096 dims (the largest embedding model in the profiles) is about
//     670 MB of base64 JSON on disk and 2 GB of float32 in memory; 768 dims is about 1/5 of that;
//   - embedding at the measured 4.8 MB/min (embeddinggemma beside the coder, HistoryTest
//     2026-11-15_140747Z_perf_d2491a3) takes about 1.7 h for 500 MB, under the 3 h limit.
var Large = Sizes{
	Name:            "large",
	Build:           Limits{MaxFiles: 50000, MaxFileBytes: 1 << 20, MaxTotalBytes: 512 << 20, MaxChunks: 120000},
	MaxIndexBytes:   256 << 20,
	MaxVecChunks:    120000,
	MaxVectorBytes:  768 << 20,
	EmbedPerBuild:   120000,
	BuildTimeout:    3 * time.Hour,
	MaxCached:       1,
	MaxProjectFiles: 50000,
}

// SizesByName returns the preset called name ("" means standard).
func SizesByName(name string) (Sizes, error) {
	switch name {
	case "", "standard":
		return Standard, nil
	case "large":
		return Large, nil
	}
	// SECURITY: no fallback to a larger preset on a typo (fail closed, CWE-20).
	return Sizes{}, fmt.Errorf("contextpool: unknown size preset %q (want standard or large)", name)
}
