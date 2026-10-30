// compression.hpp -- compression/decompression interface for prompts, files,
// and activation tensors.
//
// Purpose: reduces bandwidth usage for eco-friendly network operation.
// Supports multiple compression algorithms selectable via gateway config.
// Applies to: prompt text, attached files, and inter-cluster activation
// transfers when bandwidth is constrained.
//
// Trust boundary: compressed data is untrusted until decompressed and
// validated. Decompression is bounds-checked to prevent decompression bombs
// (CWE-409 / CWE-770).
//
// Security: CWE-409 (decompression bomb protection), CWE-770 (resource
// exhaustion via oversized decompressed output), CWE-20 (input validation).
// No arbitrary code execution from compressed data.
//
// ADR-005: compressed data is identified by digest, not by filename or name.
// ADR-015: compression is optional and configurable; never mandatory for
// correctness -- uncompressed path must always work.
//
// Dependencies: C++20 standard library only. Real zstd/lz4 integration is a
// swap-in of the CompressionAlgorithm implementation.
//
// Build: add runtime/src/compression.cpp to Makefile.
#pragma once

#include <cstdint>
#include <memory>
#include <string>
#include <vector>
#include "result.hpp"

namespace p2pgpu {

// Supported compression algorithms.
enum class CompressionAlgorithm : uint8_t {
  NONE = 0,           // No compression (always supported)
  ZSTD = 1,           // Zstandard -- best ratio, good speed (default wire)
  LZ4 = 2,            // LZ4 -- ultra-low latency wire
  TOON_COMPACT = 3,   // Token-oriented compact -- LLM-specific
};

// Compression configuration from gateway config.
struct CompressionConfig {
  CompressionAlgorithm wire_format = CompressionAlgorithm::ZSTD;
  uint32_t min_compress_bytes = 1024;   // don't compress below this size
  uint32_t max_decompressed_bytes = 64ull * 1024 * 1024;  // 64 MiB bomb cap
  bool enable_prompt_compression = true;
  bool enable_attachment_compression = true;
  bool enable_activation_compression = false;  // deferred for data plane
  uint32_t compression_level = 3;  // 1-22 for zstd, 1-12 for lz4
};

// Compression result: compressed bytes + original size for verification.
struct CompressedPayload {
  std::vector<uint8_t> data;
  CompressionAlgorithm algorithm = CompressionAlgorithm::NONE;
  uint64_t original_size = 0;
  uint64_t compressed_size = 0;
  std::string sha256_original;  // digest of uncompressed data (ADR-005)
};

// Decompression result.
struct DecompressedPayload {
  std::vector<uint8_t> data;
  uint64_t original_size = 0;
};

// CompressionAlgorithm is the swap-in interface for real codec implementations.
// The shipped default is NoCompression (passthrough). Real zstd/lz4/toon
// implementations replace this without changing callers.
class Codec {
 public:
  virtual ~Codec() = default;

  // Compress `input` into `output`. Returns error if compression is not
  // beneficial (output larger than input) or algorithm unavailable.
  virtual Result<CompressedPayload> compress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) = 0;

  // Decompress `input` into bounded output. Enforces max_decompressed_bytes.
  virtual Result<DecompressedPayload> decompress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) = 0;

  // Returns true if this algorithm is available on this platform.
  virtual bool is_available() const = 0;

  // Human-readable name for logging/diagnostics (no secrets).
  virtual std::string name() const = 0;

  // Maximum safe compression ratio (decompressed / compressed).
  virtual double max_expansion_ratio() const = 0;
};

// NoCompression -- passthrough implementation. Always available.
// SECURITY: this is the safe default; no compression bomb risk.
class NoCompression final : public Codec {
 public:
  Result<CompressedPayload> compress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) override;
  Result<DecompressedPayload> decompress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) override;
  bool is_available() const override { return true; }
  std::string name() const override { return "none"; }
  double max_expansion_ratio() const override { return 1.0; }
};

// ZstdCompression -- Zstandard compression (best ratio, good speed).
// Requires libzstd >= 1.4.0. Link with -lzstd.
// SECURITY: decompression output bounded by max_decompressed_bytes (CWE-409).
class ZstdCompression final : public Codec {
 public:
  Result<CompressedPayload> compress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) override;
  Result<DecompressedPayload> decompress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) override;
  bool is_available() const override {
#ifdef HAVE_ZSTD
    return true;
#else
    return false;
#endif
  }
  std::string name() const override { return "zstd"; }
  double max_expansion_ratio() const override { return 10.0; }

};

// Lz4Compression -- LZ4 compression (ultra-low latency, lower ratio).
// Requires liblz4 >= 1.9. Link with -llz4.
// SECURITY: decompression output bounded by max_decompressed_bytes (CWE-409).
class Lz4Compression final : public Codec {
 public:
  Result<CompressedPayload> compress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) override;
  Result<DecompressedPayload> decompress(
      const uint8_t* input, size_t input_size,
      const CompressionConfig& config) override;
  bool is_available() const override {
#ifdef HAVE_LZ4
    return true;
#else
    return false;
#endif
  }
  std::string name() const override { return "lz4"; }
  double max_expansion_ratio() const override { return 8.0; }

};

// CompressionEngine selects and applies a compression algorithm.
// Falls back to NoCompression if the requested algorithm is unavailable.
class CompressionEngine {
 public:
  CompressionEngine();

  // Compress with the configured algorithm, falling back to none if
  // unavailable or not beneficial.
  Result<CompressedPayload> compress(
      const uint8_t* input, size_t input_size,
      CompressionAlgorithm preferred,
      const CompressionConfig& config);

  // Decompress using the algorithm stored in the payload (algorithm byte
  // prefix). Validates digest if provided.
  Result<DecompressedPayload> decompress(
      const std::vector<uint8_t>& compressed,
      const CompressionConfig& config);

  // Link characteristics used to pick a codec adaptively.
  struct LinkHint {
    uint64_t bandwidth_kbps = 100000;
    uint32_t rtt_ms = 20;
  };

  // Shannon entropy (bits/byte) over a <=4 KiB sample; used to skip incompressible data.
  static double estimate_entropy_bits(const uint8_t* data, size_t n);

  // Pick NONE/LZ4/ZSTD from payload entropy and link speed.
  CompressionAlgorithm choose_algorithm(const uint8_t* data, size_t n, const LinkHint& link);

  // choose_algorithm + compress; output is tagged like compress().
  Result<CompressedPayload> compress_adaptive(const uint8_t* input, size_t input_size,
                                              const LinkHint& link,
                                              const CompressionConfig& config);

  CompressionConfig config() const { return config_; }
  void set_config(const CompressionConfig& c) { config_ = c; }

 private:
  CompressionConfig config_;
  std::vector<std::unique_ptr<Codec>> algorithms_;
  Codec* find(CompressionAlgorithm a);
};

// Compressed frame wrapper: prepends a 1-byte algorithm tag to compressed
// payload so the receiver knows how to decompress.
struct CompressedFrame {
  uint8_t algorithm_tag = 0;       // CompressionAlgorithm value
  std::vector<uint8_t> payload;    // compressed bytes
};

// Encode a CompressedFrame to wire bytes.
Result<std::vector<uint8_t>> encode_compressed_frame(const CompressedFrame& f);

// Decode wire bytes into a CompressedFrame.
Result<CompressedFrame> decode_compressed_frame(
    const std::vector<uint8_t>& wire);

// Compute compression savings ratio (0-100%).
double compression_savings_percent(uint64_t original, uint64_t compressed);

}  // namespace p2pgpu
