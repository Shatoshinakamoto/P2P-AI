// interop_tool.cpp -- wire-format interop helper used by tools/interop_test.py.
//   interop_tool emit            print canonical frames as hex lines (type session seq payload_hex frame_hex)
//   interop_tool check <file>    decode hex frames produced by another implementation and verify
//                                they re-encode byte-identically; exit 0 on success.
// Trust boundary: input file is untrusted test data; decode_frame is fully bounds-checked.
#include <cstdio>
#include <fstream>
#include <sstream>
#include <string>

#include "p2pgpu/framing.hpp"

using namespace p2pgpu;

namespace {
std::string to_hex(const std::vector<uint8_t>& b) {
  static const char* k = "0123456789abcdef";
  std::string s;
  for (uint8_t c : b) { s.push_back(k[c >> 4]); s.push_back(k[c & 15]); }
  return s;
}
bool from_hex(const std::string& s, std::vector<uint8_t>& out) {
  if (s.size() % 2) return false;
  auto v = [](char c) { return c >= '0' && c <= '9' ? c - '0' : c >= 'a' && c <= 'f' ? c - 'a' + 10 : -1; };
  out.clear();
  for (size_t i = 0; i < s.size(); i += 2) {
    int a = v(s[i]), b = v(s[i + 1]);
    if (a < 0 || b < 0) return false;
    out.push_back(static_cast<uint8_t>(a * 16 + b));
  }
  return true;
}
}  // namespace

int main(int argc, char** argv) {
  if (argc >= 2 && std::string(argv[1]) == "emit") {
    for (uint16_t t = 1; t <= 12; ++t) {
      std::vector<uint8_t> payload;
      for (uint16_t i = 0; i < t * 9; ++i) payload.push_back(static_cast<uint8_t>(i * 7 + t));
      auto f = encode_frame(static_cast<MsgType>(t), 0x1122334455667788ull, t, payload);
      if (!f.ok()) return 1;
      std::printf("%u %llu %u %s %s\n", t, 0x1122334455667788ull, t, to_hex(payload).c_str(), to_hex(f.value()).c_str());
    }
    return 0;
  }
  if (argc >= 3 && std::string(argv[1]) == "check") {
    std::ifstream in(argv[2]);
    std::string line;
    int n = 0;
    while (std::getline(in, line)) {
      std::istringstream ss(line);
      unsigned t; unsigned long long sid; unsigned seq; std::string ph, fh;
      if (!(ss >> t >> sid >> seq >> ph >> fh)) return 2;
      std::vector<uint8_t> frame, payload;
      if (!from_hex(fh, frame) || !from_hex(ph, payload)) return 2;
      auto d = decode_frame(frame);
      if (!d.ok() || d.value().payload != payload || d.value().header.sequence != seq ||
          d.value().header.session_id != sid || static_cast<unsigned>(d.value().header.type) != t) return 3;
      auto re = encode_frame(d.value().header.type, sid, seq, payload);
      if (!re.ok() || re.value() != frame) return 4;
      ++n;
    }
    std::printf("interop check: %d frames OK\n", n);
    return n > 0 ? 0 : 5;
  }
  return 64;
}
