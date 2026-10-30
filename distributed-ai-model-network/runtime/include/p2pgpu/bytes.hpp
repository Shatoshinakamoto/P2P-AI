// bytes.hpp -- deterministic big-endian (network order) read/write helpers.
// Purpose: serialization must be deterministic (AI_INSTRUCTIONS coding preferences) so signed
//   canonical bytes are identical on every peer.
// Security: get_* helpers do NOT bounds-check; every caller must verify length first (CWE-125).
#pragma once
#include <cstddef>
#include <cstdint>
#include <string>
#include <vector>

namespace p2pgpu {

inline void put_u8(std::vector<uint8_t>& o, uint8_t v) { o.push_back(v); }
inline void put_u16(std::vector<uint8_t>& o, uint16_t v) {
  o.push_back(static_cast<uint8_t>(v >> 8)); o.push_back(static_cast<uint8_t>(v));
}
inline void put_u32(std::vector<uint8_t>& o, uint32_t v) {
  for (int s = 24; s >= 0; s -= 8) o.push_back(static_cast<uint8_t>(v >> s));
}
inline void put_u64(std::vector<uint8_t>& o, uint64_t v) {
  for (int s = 56; s >= 0; s -= 8) o.push_back(static_cast<uint8_t>(v >> s));
}
// Length-prefixed string: u32 length then raw bytes (unambiguous, no delimiter injection).
inline void put_str(std::vector<uint8_t>& o, const std::string& s) {
  put_u32(o, static_cast<uint32_t>(s.size()));
  o.insert(o.end(), s.begin(), s.end());
}
inline uint16_t get_u16(const uint8_t* p) { return static_cast<uint16_t>((p[0] << 8) | p[1]); }
inline uint32_t get_u32(const uint8_t* p) {
  return (static_cast<uint32_t>(p[0]) << 24) | (static_cast<uint32_t>(p[1]) << 16) |
         (static_cast<uint32_t>(p[2]) << 8) | static_cast<uint32_t>(p[3]);
}
inline uint64_t get_u64(const uint8_t* p) {
  return (static_cast<uint64_t>(get_u32(p)) << 32) | get_u32(p + 4);
}

}  // namespace p2pgpu
