// Package compression provides compression configuration for the gateway.
//
// Supports zstd-json-binary, toon-compact, and lz4-msgpack wire formats
// for prompts, attached files, and inter-cluster activation transfers.
//
// Trust boundary: compression config comes from the gateway admin (authenticated).
// Compression is optional and never mandatory for correctness.
//
// Security: CWE-400 (size limits), CWE-409 (decompression bomb protection via
// max decompressed size cap). Compressed data is never trusted until verified.
//
// ADR-015: compression is optional and configurable; uncompressed path always works.
package compression

import (
	"fmt"
)

// Algorithm is a compression algorithm supported by the gateway.
type Algorithm string

const (
	AlgorithmNone        Algorithm = "none"
	AlgorithmZstdJSON    Algorithm = "zstd-json-binary" // 3.85x, fast dictionary LLM
	AlgorithmToonCompact Algorithm = "toon-compact"     // 3.45x, token-oriented
	AlgorithmLZ4Msgpack  Algorithm = "lz4-msgpack"      // 2.95x, ultra-low latency
)

// Config is the gateway compression configuration.
type Config struct {
	// WireFormat is the default compression algorithm for inter-cluster traffic.
	WireFormat Algorithm `json:"wire_format"`

	// MinCompressBytes: don't compress payloads smaller than this.
	MinCompressBytes uint32 `json:"min_compress_bytes"`

	// MaxDecompressedBytes: decompression bomb cap.
	MaxDecompressedBytes uint32 `json:"max_decompressed_bytes"`

	// EnablePromptCompression compresses user prompts before cluster dispatch.
	EnablePromptCompression bool `json:"enable_prompt_compression"`

	// EnableAttachmentCompression compresses attached files.
	EnableAttachmentCompression bool `json:"enable_attachment_compression"`

	// EnableActivationCompression compresses inter-cluster activations (deferred).
	EnableActivationCompression bool `json:"enable_activation_compression"`

	// CompressionLevel: 1-22 for zstd, 1-12 for lz4.
	CompressionLevel uint32 `json:"compression_level"`
}

// DefaultConfig returns production-safe defaults.
func DefaultConfig() Config {
	return Config{
		WireFormat:                 AlgorithmZstdJSON,
		MinCompressBytes:           1024,
		MaxDecompressedBytes:       64 * 1024 * 1024, // 64 MiB
		EnablePromptCompression:    true,
		EnableAttachmentCompression: true,
		EnableActivationCompression: false,
		CompressionLevel:           3,
	}
}

// Validate checks the configuration for sane values.
func (c Config) Validate() error {
	switch c.WireFormat {
	case AlgorithmNone, AlgorithmZstdJSON, AlgorithmToonCompact, AlgorithmLZ4Msgpack:
	default:
		return fmt.Errorf("unknown compression algorithm: %s", c.WireFormat)
	}
	if c.CompressionLevel < 1 || c.CompressionLevel > 22 {
		return fmt.Errorf("compression level must be 1-22, got %d", c.CompressionLevel)
	}
	if c.MaxDecompressedBytes == 0 {
		return fmt.Errorf("max decompressed bytes must be > 0")
	}
	return nil
}

// SavingsPercent returns the compression savings percentage.
func SavingsPercent(original, compressed uint64) float64 {
	if original == 0 {
		return 0
	}
	ratio := float64(compressed) / float64(original)
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	return (1 - ratio) * 100
}
