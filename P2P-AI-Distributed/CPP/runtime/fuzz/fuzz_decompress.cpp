// fuzz_decompress.cpp -- fuzz target for CompressionEngine::decompress (tagged zstd / lz4 / none payloads) and
// the compress-then-decompress round trip.
//
// Purpose: compressed prompts, attachments and frames come from peers, so decompression must hold its output
//   cap for any input (decompression bombs) and never read or write out of bounds. The first input byte is a
//   selector; the rest is the data:
//     bit 0     1 = decompress the data, 0 = round trip (compress, then decompress);
//     bits 1-2  round-trip algorithm: 0 NONE, 1 ZSTD, 2 LZ4 (3 is read as NONE);
//     bit 3     1 = a 1 KiB output cap instead of 256 KiB, so "exactly at the cap" and "one byte over" are
//               reachable with short inputs.
// Invariants checked:
//   * decompress of arbitrary bytes: no crash or sanitizer report, and the output never exceeds the cap;
//   * round trip: compress(x) with zstd, lz4 or none, then decompress, gives back exactly x;
//   * compress refuses only input larger than the cap (the receiver would refuse it anyway).
// Security: CWE-409 (decompression bomb), CWE-125, CWE-787, CWE-190, CWE-770. See fuzz_harness.hpp.
// Dependencies: p2pgpu_runtime (compression.hpp, zstd and lz4 underneath).
#include "fuzz_harness.hpp"
#include "p2pgpu/compression.hpp"

using namespace p2pgpu;

namespace {
constexpr size_t kSmallCap = 1024;
constexpr size_t kLargeCap = 256 * 1024;

// Selector bits, as described in the header.
constexpr uint8_t kDecompress = 0x01;
constexpr uint8_t kSmall = 0x08;
uint8_t round_trip_selector(CompressionAlgorithm a, bool small) {
  return static_cast<uint8_t>((static_cast<uint8_t>(a) << 1) | (small ? kSmall : 0));
}

CompressionConfig cfg(bool small) {
  CompressionConfig c;
  c.max_decompressed_bytes = small ? kSmallCap : kLargeCap;
  c.min_compress_bytes = 0;  // compress even tiny inputs in the round trip
  return c;
}
CompressionEngine& engine() {
  static CompressionEngine e;
  return e;
}
}  // namespace

extern "C" int LLVMFuzzerTestOneInput(const uint8_t* data, size_t size) {
  if (size == 0 || size > 512 * 1024) return 0;
  const CompressionConfig c = cfg((data[0] & kSmall) != 0);
  const std::vector<uint8_t> rest(data + 1, data + size);
  if (data[0] & kDecompress) {
    auto d = engine().decompress(rest, c);
    if (d.ok()) FUZZ_CHECK(d.value().data.size() <= c.max_decompressed_bytes);  // SECURITY: bomb cap holds
  } else {
    const auto algo = static_cast<CompressionAlgorithm>(((data[0] >> 1) & 3) % 3);  // NONE, ZSTD, LZ4
    auto z = engine().compress(rest.data(), rest.size(), algo, c);
    if (!z.ok()) {
      FUZZ_CHECK(rest.size() > c.max_decompressed_bytes);  // the only reason compress may refuse
      return 0;
    }
    auto d = engine().decompress(z.value().data, c);
    FUZZ_CHECK(d.ok());
    FUZZ_CHECK(d.value().data == rest);
  }
  return 0;
}

std::vector<std::vector<uint8_t>> p2pgpu_fuzz_seeds() {
  std::vector<std::vector<uint8_t>> seeds;
  auto add = [&](uint8_t sel, const std::vector<uint8_t>& body) {
    std::vector<uint8_t> s{sel};
    s.insert(s.end(), body.begin(), body.end());
    seeds.push_back(std::move(s));
  };
  std::vector<uint8_t> text;
  for (int i = 0; i < 200; ++i) {
    const char* w = "the quick brown fox jumps over the lazy dog ";
    text.insert(text.end(), w, w + 44);
  }
  const std::vector<uint8_t> at_cap(text.begin(), text.begin() + kSmallCap);
  const std::vector<uint8_t> over_cap(text.begin(), text.begin() + kSmallCap + 1);
  for (auto algo : {CompressionAlgorithm::NONE, CompressionAlgorithm::ZSTD, CompressionAlgorithm::LZ4}) {
    // Decompress a valid payload under the large cap (accepted) and under the small cap (8800 bytes: refused).
    if (auto z = engine().compress(text.data(), text.size(), algo, cfg(false)); z.ok()) {
      add(kDecompress, z.value().data);
      add(kDecompress | kSmall, z.value().data);
    }
    // Round trips: an ordinary input, then the small cap's boundary (exactly at it, one byte over it).
    add(round_trip_selector(algo, false), std::vector<uint8_t>(text.begin(), text.begin() + 300));
    add(round_trip_selector(algo, true), at_cap);
    add(round_trip_selector(algo, true), over_cap);
  }
  return seeds;
}
