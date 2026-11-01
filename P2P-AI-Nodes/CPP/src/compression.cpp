// gzip+base64 with a hard decompression cap. SECURITY: decompression-bomb defence (CWE-409).
#include <zlib.h>
#include "p2p.hpp"

namespace p2p {

std::string compress_b64(const std::vector<uint8_t>& b) {
  z_stream z{};
  if (deflateInit2(&z, Z_DEFAULT_COMPRESSION, Z_DEFLATED, 15 + 16, 8, Z_DEFAULT_STRATEGY) != Z_OK) throw std::runtime_error("deflate init");
  std::vector<uint8_t> out(deflateBound(&z, (uLong)b.size()) + 64);
  z.next_in = const_cast<Bytef*>(b.data());
  z.avail_in = (uInt)b.size();
  z.next_out = out.data();
  z.avail_out = (uInt)out.size();
  int r = deflate(&z, Z_FINISH);
  size_t n = z.total_out;
  deflateEnd(&z);
  if (r != Z_STREAM_END) throw std::runtime_error("deflate failed");
  out.resize(n);
  return base64_encode(out);
}

std::vector<uint8_t> decompress_b64(const std::string& s, size_t limit) {
  std::vector<uint8_t> raw;
  if (!base64_decode(s, raw)) throw std::runtime_error("bad base64");
  z_stream z{};
  if (inflateInit2(&z, 15 + 16) != Z_OK) throw std::runtime_error("bad gzip");  // gzip only
  std::vector<uint8_t> out;
  z.next_in = raw.data();
  z.avail_in = (uInt)raw.size();
  uint8_t buf[16384];
  int r;
  do {
    z.next_out = buf;
    z.avail_out = sizeof buf;
    r = inflate(&z, Z_NO_FLUSH);
    if (r != Z_OK && r != Z_STREAM_END) { inflateEnd(&z); throw std::runtime_error("bad gzip"); }
    out.insert(out.end(), buf, buf + (sizeof buf - z.avail_out));
    if (out.size() > limit) { inflateEnd(&z); throw std::runtime_error("decompressed size exceeds limit"); }
    if (r == Z_OK && z.avail_in == 0 && z.avail_out != 0) { inflateEnd(&z); throw std::runtime_error("bad gzip"); }  // truncated
  } while (r != Z_STREAM_END);
  inflateEnd(&z);
  return out;
}
}  // namespace p2p
