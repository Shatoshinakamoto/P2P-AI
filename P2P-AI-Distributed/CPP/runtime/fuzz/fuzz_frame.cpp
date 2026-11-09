// fuzz_frame.cpp -- fuzz target for the wire frame decoders (framing.hpp decode_frame, compression.hpp
// decode_compressed_frame).
//
// Purpose: every byte a peer sends on a data or control channel goes through decode_frame first, so it must
//   be safe for any input. The first input byte picks the decoder; the rest is the wire data.
// Invariants checked:
//   * no crash, sanitizer report or allocation beyond the payload cap for any input;
//   * a decoded frame never claims more payload than the cap or than the input holds, and re-encoding its
//     header and payload gives back exactly the bytes it consumed (one encoding per frame);
//   * a compressed-frame wrapper re-encodes to the same bytes.
// Security: CWE-20, CWE-125, CWE-130 (length field handling), CWE-190, CWE-770. See fuzz_harness.hpp.
// Dependencies: p2pgpu_runtime (framing.hpp, compression.hpp).
#include "fuzz_harness.hpp"
#include "p2pgpu/compression.hpp"
#include "p2pgpu/framing.hpp"

using namespace p2pgpu;

namespace {
constexpr size_t kCap = 4096;  // small payload cap, so the "too large" path is easy to reach
}

extern "C" int LLVMFuzzerTestOneInput(const uint8_t* data, size_t size) {
  if (size == 0) return 0;
  const uint8_t which = data[0];
  const uint8_t* d = data + 1;
  const size_t n = size - 1;
  if (which & 1) {
    auto f = decode_frame(d, n, kCap);
    if (!f.ok()) return 0;
    const Frame& fr = f.value();
    FUZZ_CHECK(fr.payload.size() == fr.header.payload_len && fr.payload.size() <= kCap);
    FUZZ_CHECK(fr.consumed == kHeaderSize + fr.payload.size() && fr.consumed <= n);
    auto re = encode_frame(fr.header.type, fr.header.session_id, fr.header.sequence, fr.payload, kCap);
    FUZZ_CHECK(re.ok());
    FUZZ_CHECK(re.value() == std::vector<uint8_t>(d, d + fr.consumed));
  } else {
    const std::vector<uint8_t> wire(d, d + n);
    auto f = decode_compressed_frame(wire);
    if (!f.ok()) return 0;
    auto re = encode_compressed_frame(f.value());
    FUZZ_CHECK(re.ok() && re.value() == wire);
  }
  return 0;
}

std::vector<std::vector<uint8_t>> p2pgpu_fuzz_seeds() {
  std::vector<std::vector<uint8_t>> seeds;
  const std::vector<uint8_t> payloads[] = {{}, {1, 2, 3, 4, 5}, std::vector<uint8_t>(300, 0xab)};
  const MsgType types[] = {static_cast<MsgType>(1), static_cast<MsgType>(5), static_cast<MsgType>(12)};
  uint64_t seq = 0;
  for (const auto& pl : payloads)
    for (MsgType t : types) {
      auto e = encode_frame(t, 77, seq++, pl, kCap);
      if (!e.ok()) continue;
      std::vector<uint8_t> s{1};  // odd selector: decode_frame
      s.insert(s.end(), e.value().begin(), e.value().end());
      seeds.push_back(std::move(s));
    }
  CompressedFrame cf;
  cf.algorithm_tag = 1;
  cf.payload = {9, 8, 7, 6};
  auto w = encode_compressed_frame(cf);
  if (w.ok()) {
    std::vector<uint8_t> s{0};  // even selector: decode_compressed_frame
    s.insert(s.end(), w.value().begin(), w.value().end());
    seeds.push_back(std::move(s));
  }
  return seeds;
}
