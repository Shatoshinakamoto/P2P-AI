// compression.cpp -- compression/decompression implementation.
//
// Default: NoCompression passthrough. Real zstd/lz4 implementations are
// available when the corresponding libraries are linked.
//
// Security:
//   - CWE-409: decompression bomb protection via max_decompressed_bytes cap.
//   - CWE-770: resource exhaustion via bounded output allocation.
//   - CWE-20: all input validated before processing.
//   - No arbitrary code execution from compressed data.
//
// Build (with zstd):
//   g++ -std=c++20 -O2 -Wall -Wextra -Werror -I runtime/include \
//       runtime/src/compression.cpp -lzstd -o compression_tool
// Build (with zstd + lz4):
//   g++ -std=c++20 -O2 -Wall -Wextra -Werror -I runtime/include \
//       runtime/src/compression.cpp -lzstd -llz4 -o compression_tool
#include "p2pgpu/compression.hpp"

#include <cstring>
#include <numeric>

#ifdef HAVE_ZSTD
#include <zstd.h>
#endif

#ifdef HAVE_LZ4
#include <lz4.h>
#endif

namespace p2pgpu {

// ---------- Static availability flags ----------

bool ZstdCompression::zstd_available_ = false;
bool Lz4Compression::lz4_available_ = false;

namespace {

// Initialize library availability at startup.
struct LibraryInit {
  LibraryInit() {
#ifdef HAVE_ZSTD
    ZstdCompression::zstd_available_ = true;
#endif
#ifdef HAVE_LZ4
    Lz4Compression::lz4_available_ = true;
#endif
  }
};
LibraryInit g_library_init;

}  // namespace

// ---------- NoCompression ----------

Result<CompressedPayload> NoCompression::compress(
    const uint8_t* input, size_t input_size,
    const CompressionConfig& /*config*/) {
  if (input == nullptr && input_size > 0) {
    return Err(ErrorCode::InvalidArgument, "null input");
  }
  CompressedPayload p;
  p.data.assign(input, input + input_size);
  p.algorithm = CompressionAlgorithm::NONE;
  p.original_size = input_size;
  p.compressed_size = input_size;
  return p;
}

Result<DecompressedPayload> NoCompression::decompress(
    const uint8_t* input, size_t input_size,
    const CompressionConfig& config) {
  if (input == nullptr && input_size > 0) {
    return Err(ErrorCode::InvalidArgument, "null input");
  }
  if (input_size > config.max_decompressed_bytes) {
    return Err(ErrorCode::PayloadTooLarge, "input exceeds decompression cap");
  }
  DecompressedPayload p;
  p.data.assign(input, input + input_size);
  p.original_size = input_size;
  return p;
}

// ---------- ZstdCompression ----------

Result<CompressedPayload> ZstdCompression::compress(
    const uint8_t* input, size_t input_size,
    const CompressionConfig& config) {
#ifndef HAVE_ZSTD
  return Err(ErrorCode::InvalidArgument, "zstd not compiled in");
#endif
  if (input == nullptr && input_size > 0) {
    return Err(ErrorCode::InvalidArgument, "null input");
  }
  if (input_size == 0) {
    CompressedPayload p;
    p.algorithm = CompressionAlgorithm::ZSTD;
    p.original_size = 0;
    p.compressed_size = 0;
    return p;
  }

  // Determine compression level (1-22 for zstd).
  int level = static_cast<int>(config.compression_level);
  if (level < 1) level = 1;
  if (level > 22) level = 22;

  // ZSTD_compressBound gives the maximum possible output size.
  size_t bound = ZSTD_compressBound(input_size);
  std::vector<uint8_t> output(bound);

  size_t compressed = ZSTD_compress(output.data(), output.size(),
                                    input, input_size, level);
  if (ZSTD_isError(compressed)) {
    return Err(ErrorCode::InvalidArgument, "zstd compress failed: " +
                                               std::string(ZSTD_getErrorName(compressed)));
  }

  CompressedPayload p;
  p.data.assign(output.data(), output.data() + compressed);
  p.algorithm = CompressionAlgorithm::ZSTD;
  p.original_size = input_size;
  p.compressed_size = compressed;
  return p;
}

Result<DecompressedPayload> ZstdCompression::decompress(
    const uint8_t* input, size_t input_size,
    const CompressionConfig& config) {
#ifndef HAVE_ZSTD
  return Err(ErrorCode::InvalidArgument, "zstd not compiled in");
#endif
  if (input == nullptr && input_size > 0) {
    return Err(ErrorCode::InvalidArgument, "null input");
  }
  if (input_size > config.max_decompressed_bytes) {
    return Err(ErrorCode::PayloadTooLarge, "compressed input exceeds cap");
  }

  // Get the decompressed size from the zstd frame header.
  unsigned long long decompressed_size = ZSTD_getFrameContentSize(input, input_size);
  if (decompressed_size == ZSTD_CONTENTSIZE_ERROR ||
      decompressed_size == ZSTD_CONTENTSIZE_UNKNOWN) {
    // Fall back: try decompressing with a bounded buffer.
    decompressed_size = config.max_decompressed_bytes;
  }

  // Enforce decompression bomb cap.
  if (decompressed_size > config.max_decompressed_bytes) {
    return Err(ErrorCode::PayloadTooLarge,
               "decompressed size " + std::to_string(decompressed_size) +
                   " exceeds cap " +
                   std::to_string(config.max_decompressed_bytes));
  }

  std::vector<uint8_t> output(decompressed_size);
  size_t result = ZSTD_decompress(output.data(), output.size(), input, input_size);
  if (ZSTD_isError(result)) {
    return Err(ErrorCode::InvalidArgument, "zstd decompress failed: " +
                                               std::string(ZSTD_getErrorName(result)));
  }

  DecompressedPayload p;
  p.data.assign(output.data(), output.data() + result);
  p.original_size = result;
  return p;
}

// ---------- Lz4Compression ----------

Result<CompressedPayload> Lz4Compression::compress(
    const uint8_t* input, size_t input_size,
    const CompressionConfig& config) {
#ifndef HAVE_LZ4
  return Err(ErrorCode::InvalidArgument, "lz4 not compiled in");
#endif
  if (input == nullptr && input_size > 0) {
    return Err(ErrorCode::InvalidArgument, "null input");
  }
  if (input_size == 0) {
    CompressedPayload p;
    p.algorithm = CompressionAlgorithm::LZ4;
    p.original_size = 0;
    p.compressed_size = 0;
    return p;
  }

  int level = static_cast<int>(config.compression_level);
  if (level < 1) level = 1;
  if (level > 12) level = 12;

  int bound = LZ4_compressBound(static_cast<int>(input_size));
  std::vector<uint8_t> output(bound);

  int compressed = LZ4_compress_default(
      reinterpret_cast<const char*>(input),
      reinterpret_cast<char*>(output.data()),
      static_cast<int>(input_size), bound, level);
  if (compressed <= 0) {
    return Err(ErrorCode::InvalidArgument, "lz4 compress failed");
  }

  CompressedPayload p;
  p.data.assign(output.data(), output.data() + compressed);
  p.algorithm = CompressionAlgorithm::LZ4;
  p.original_size = input_size;
  p.compressed_size = static_cast<size_t>(compressed);
  return p;
}

Result<DecompressedPayload> Lz4Compression::decompress(
    const uint8_t* input, size_t input_size,
    const CompressionConfig& config) {
#ifndef HAVE_LZ4
  return Err(ErrorCode::InvalidArgument, "lz4 not compiled in");
#endif
  if (input == nullptr && input_size > 0) {
    return Err(ErrorCode::InvalidArgument, "null input");
  }

  // LZ4 decompress requires knowing the output size. We try progressively
  // larger buffers up to the bomb cap.
  for (size_t try_size = 1024; try_size <= config.max_decompressed_bytes;
       try_size *= 2) {
    std::vector<uint8_t> output(try_size);
    int result = LZ4_decompress_safe(
        reinterpret_cast<const char*>(input),
        reinterpret_cast<char*>(output.data()),
        static_cast<int>(input_size), static_cast<int>(try_size));
    if (result > 0) {
      DecompressedPayload p;
      p.data.assign(output.data(), output.data() + result);
      p.original_size = static_cast<uint64_t>(result);
      return p;
    }
    if (result != 0) {
      // Negative = error, not "buffer too small".
      return Err(ErrorCode::InvalidArgument, "lz4 decompress failed");
    }
    // result == 0 means buffer too small, try larger.
  }

  return Err(ErrorCode::PayloadTooLarge,
             "decompressed size exceeds cap " +
                 std::to_string(config.max_decompressed_bytes));
}

// ---------- CompressionEngine ----------

CompressionEngine::CompressionEngine() {
  algorithms_.push_back(std::make_unique<NoCompression>());
  algorithms_.push_back(std::make_unique<ZstdCompression>());
  algorithms_.push_back(std::make_unique<Lz4Compression>());
}

CompressionAlgorithm* CompressionEngine::find(CompressionAlgorithm a) {
  for (auto& alg : algorithms_) {
    if (static_cast<uint8_t>(a) ==
        static_cast<uint8_t>(CompressionAlgorithm::NONE) &&
        alg->name() == "none") {
      return alg.get();
    }
    if (static_cast<uint8_t>(a) ==
            static_cast<uint8_t>(CompressionAlgorithm::ZSTD) &&
        alg->name() == "zstd") {
      return alg.get();
    }
    if (static_cast<uint8_t>(a) ==
            static_cast<uint8_t>(CompressionAlgorithm::LZ4) &&
        alg->name() == "lz4") {
      return alg.get();
    }
  }
  return nullptr;
}

Result<CompressedPayload> CompressionEngine::compress(
    const uint8_t* input, size_t input_size,
    CompressionAlgorithm preferred,
    const CompressionConfig& config) {
  if (input == nullptr && input_size > 0) {
    return Err(ErrorCode::InvalidArgument, "null input");
  }

  // Skip compression below threshold.
  if (input_size < config.min_compress_bytes) {
    CompressedPayload p;
    p.data.assign(input, input + input_size);
    p.algorithm = CompressionAlgorithm::NONE;
    p.original_size = input_size;
    p.compressed_size = input_size;
    return p;
  }

  // Try preferred algorithm.
  CompressionAlgorithm* alg = find(preferred);
  if (alg == nullptr || !alg->is_available()) {
    // Fall back to NoCompression.
    alg = find(CompressionAlgorithm::NONE);
  }
  if (alg == nullptr) {
    return Err(ErrorCode::InvalidArgument, "no compression algorithm available");
  }

  auto result = alg->compress(input, input_size, config);
  if (!result.ok()) {
    // Fall back to passthrough on algorithm failure.
    CompressedPayload p;
    p.data.assign(input, input + input_size);
    p.algorithm = CompressionAlgorithm::NONE;
    p.original_size = input_size;
    p.compressed_size = input_size;
    return p;
  }

  auto& compressed = result.value();
  // If compression didn't save space, use passthrough.
  if (compressed.compressed_size >= compressed.original_size) {
    CompressedPayload p;
    p.data.assign(input, input + input_size);
    p.algorithm = CompressionAlgorithm::NONE;
    p.original_size = input_size;
    p.compressed_size = input_size;
    return p;
  }
  return compressed;
}

Result<DecompressedPayload> CompressionEngine::decompress(
    const std::vector<uint8_t>& compressed,
    const CompressionConfig& config) {
  if (compressed.empty()) {
    return Err(ErrorCode::InvalidArgument, "empty compressed payload");
  }

  // First byte is algorithm tag.
  uint8_t tag = compressed[0];
  const uint8_t* payload = compressed.data() + 1;
  size_t payload_size = compressed.size() - 1;

  CompressionAlgorithm* alg = nullptr;
  for (auto& a : algorithms_) {
    if (static_cast<uint8_t>(tag) ==
            static_cast<uint8_t>(CompressionAlgorithm::NONE) &&
        a->name() == "none") {
      alg = a.get();
      break;
    }
    if (static_cast<uint8_t>(tag) ==
            static_cast<uint8_t>(CompressionAlgorithm::ZSTD) &&
        a->name() == "zstd") {
      alg = a.get();
      break;
    }
    if (static_cast<uint8_t>(tag) ==
            static_cast<uint8_t>(CompressionAlgorithm::LZ4) &&
        a->name() == "lz4") {
      alg = a.get();
      break;
    }
  }
  if (alg == nullptr) {
    return Err(ErrorCode::InvalidArgument, "unknown compression algorithm");
  }

  if (!alg->is_available()) {
    return Err(ErrorCode::InvalidArgument,
               "compression algorithm not available on this platform");
  }

  return alg->decompress(payload, payload_size, config);
}

// ---------- CompressedFrame wire format ----------

Result<std::vector<uint8_t>> encode_compressed_frame(const CompressedFrame& f) {
  std::vector<uint8_t> out;
  out.reserve(1 + f.payload.size());
  out.push_back(f.algorithm_tag);
  out.insert(out.end(), f.payload.begin(), f.payload.end());
  return out;
}

Result<CompressedFrame> decode_compressed_frame(
    const std::vector<uint8_t>& wire) {
  if (wire.empty()) {
    return Err(ErrorCode::InvalidArgument, "empty wire frame");
  }
  CompressedFrame f;
  f.algorithm_tag = wire[0];
  f.payload.assign(wire.begin() + 1, wire.end());
  return f;
}

// ---------- Savings ----------

double compression_savings_percent(uint64_t original, uint64_t compressed) {
  if (original == 0) return 0.0;
  double ratio = static_cast<double>(compressed) / static_cast<double>(original);
  return std::max(0.0, (1.0 - ratio) * 100.0);
}

}  // namespace p2pgpu
