// Crypto: hex/base64, SHA-256, Ed25519 (Monocypher, SHA-512 variant = RFC 8032), signed envelope verification.
// SECURITY: CWE-345 verify-before-use, CWE-294 replay cache, CWE-330 OS CSPRNG for keys/nonces.
#include <cstring>
#include <fstream>
#include <sstream>
#include <monocypher.h>
#include <monocypher-ed25519.h>
#include "p2p.hpp"
#ifdef _WIN32
#include <windows.h>
#include <bcrypt.h>
#endif

namespace p2p {

std::string hex_encode(const uint8_t* d, size_t n) {
  static const char* H = "0123456789abcdef";
  std::string s;
  for (size_t i = 0; i < n; i++) { s += H[d[i] >> 4]; s += H[d[i] & 15]; }
  return s;
}
std::string hex_encode(const std::vector<uint8_t>& v) { return hex_encode(v.data(), v.size()); }
bool hex_decode(const std::string& s, std::vector<uint8_t>& out) {
  out.clear();
  if (s.size() % 2) return false;
  auto nib = [](char c) -> int { return c >= '0' && c <= '9' ? c - '0' : c >= 'a' && c <= 'f' ? c - 'a' + 10 : c >= 'A' && c <= 'F' ? c - 'A' + 10 : -1; };
  for (size_t i = 0; i < s.size(); i += 2) {
    int a = nib(s[i]), b = nib(s[i + 1]);
    if (a < 0 || b < 0) return false;
    out.push_back((uint8_t)(a * 16 + b));
  }
  return true;
}

static const char* B64 = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
std::string base64_encode(const std::vector<uint8_t>& b) {
  std::string o;
  size_t i = 0;
  for (; i + 2 < b.size(); i += 3) {
    uint32_t v = (b[i] << 16) | (b[i + 1] << 8) | b[i + 2];
    o += B64[v >> 18]; o += B64[(v >> 12) & 63]; o += B64[(v >> 6) & 63]; o += B64[v & 63];
  }
  if (i + 1 == b.size()) {
    uint32_t v = b[i] << 16;
    o += B64[v >> 18]; o += B64[(v >> 12) & 63]; o += "==";
  } else if (i + 2 == b.size()) {
    uint32_t v = (b[i] << 16) | (b[i + 1] << 8);
    o += B64[v >> 18]; o += B64[(v >> 12) & 63]; o += B64[(v >> 6) & 63]; o += '=';
  }
  return o;
}
// Strict standard base64 with padding (rejects whitespace/garbage).
bool base64_decode(const std::string& s, std::vector<uint8_t>& out) {
  out.clear();
  if (s.size() % 4) return false;
  auto val = [](char c) -> int { const char* p = strchr(B64, c); return (c && p) ? (int)(p - B64) : -1; };
  for (size_t i = 0; i < s.size(); i += 4) {
    int pad = 0;
    uint32_t v = 0;
    for (int j = 0; j < 4; j++) {
      char c = s[i + j];
      if (c == '=') {
        if (i + 4 != s.size() || j < 2) return false;
        pad++;
        v <<= 6;
      } else {
        if (pad) return false;
        int x = val(c);
        if (x < 0) return false;
        v = (v << 6) | (uint32_t)x;
      }
    }
    out.push_back((v >> 16) & 255);
    if (pad < 2) out.push_back((v >> 8) & 255);
    if (pad < 1) out.push_back(v & 255);
  }
  return true;
}

// ---- SHA-256 (FIPS 180-4) ----
static std::vector<uint8_t> sha256(const std::vector<uint8_t>& m) {
  static const uint32_t K[64] = {
      0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5, 0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
      0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da, 0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
      0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85, 0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
      0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3, 0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2};
  uint32_t h[8] = {0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19};
  std::vector<uint8_t> d = m;
  uint64_t bits = (uint64_t)m.size() * 8;
  d.push_back(0x80);
  while (d.size() % 64 != 56) d.push_back(0);
  for (int i = 7; i >= 0; i--) d.push_back((uint8_t)(bits >> (i * 8)));
  auto rotr = [](uint32_t x, int n) { return (x >> n) | (x << (32 - n)); };
  for (size_t off = 0; off < d.size(); off += 64) {
    uint32_t w[64];
    for (int i = 0; i < 16; i++) w[i] = (d[off + 4 * i] << 24) | (d[off + 4 * i + 1] << 16) | (d[off + 4 * i + 2] << 8) | d[off + 4 * i + 3];
    for (int i = 16; i < 64; i++) {
      uint32_t s0 = rotr(w[i - 15], 7) ^ rotr(w[i - 15], 18) ^ (w[i - 15] >> 3), s1 = rotr(w[i - 2], 17) ^ rotr(w[i - 2], 19) ^ (w[i - 2] >> 10);
      w[i] = w[i - 16] + s0 + w[i - 7] + s1;
    }
    uint32_t a = h[0], b = h[1], c = h[2], dd = h[3], e = h[4], f = h[5], g = h[6], hh = h[7];
    for (int i = 0; i < 64; i++) {
      uint32_t t1 = hh + (rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25)) + ((e & f) ^ (~e & g)) + K[i] + w[i];
      uint32_t t2 = (rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22)) + ((a & b) ^ (a & c) ^ (b & c));
      hh = g; g = f; f = e; e = dd + t1; dd = c; c = b; b = a; a = t1 + t2;
    }
    h[0] += a; h[1] += b; h[2] += c; h[3] += dd; h[4] += e; h[5] += f; h[6] += g; h[7] += hh;
  }
  std::vector<uint8_t> o;
  for (int i = 0; i < 8; i++) for (int j = 3; j >= 0; j--) o.push_back((uint8_t)(h[i] >> (j * 8)));
  return o;
}
std::string sha256_hex(const std::vector<uint8_t>& b) { return hex_encode(sha256(b)); }

std::vector<uint8_t> random_bytes(size_t n) {
  std::vector<uint8_t> v(n);
#ifdef _WIN32
  if (BCryptGenRandom(nullptr, v.data(), (ULONG)n, BCRYPT_USE_SYSTEM_PREFERRED_RNG) != 0) throw std::runtime_error("CSPRNG failure");
#else
  std::ifstream f("/dev/urandom", std::ios::binary);
  if (!f.read((char*)v.data(), (std::streamsize)n)) throw std::runtime_error("CSPRNG failure");
#endif
  return v;
}

static void put(std::vector<uint8_t>& o, const std::string& s) { o.insert(o.end(), s.begin(), s.end()); }
static void be(std::vector<uint8_t>& o, uint64_t v, int n) { for (int i = n - 1; i >= 0; i--) o.push_back((uint8_t)(v >> (i * 8))); }

std::vector<uint8_t> auth_bytes(const std::vector<uint8_t>& cn, const std::vector<uint8_t>& sn, const std::string& gid) {
  std::vector<uint8_t> o;
  put(o, "P2PNODE-AUTH-V1");
  o.insert(o.end(), cn.begin(), cn.end());
  o.insert(o.end(), sn.begin(), sn.end());
  put(o, gid);
  return o;
}
std::vector<uint8_t> envelope_bytes(const std::string& gid, int64_t issued, int64_t expires, const std::vector<uint8_t>& nonce, const std::vector<uint8_t>& payload) {
  std::vector<uint8_t> o;
  put(o, "P2PNODE-CMD-V1");
  be(o, gid.size(), 2);
  put(o, gid);
  be(o, (uint64_t)issued, 8);
  be(o, (uint64_t)expires, 8);
  be(o, nonce.size(), 2);
  o.insert(o.end(), nonce.begin(), nonce.end());
  o.insert(o.end(), payload.begin(), payload.end());
  return o;
}

bool verify_signature(const std::vector<uint8_t>& pub, const std::vector<uint8_t>& msg, const std::vector<uint8_t>& sig) {
  if (pub.size() != 32 || sig.size() != 64) return false;
  return crypto_ed25519_check(sig.data(), pub.data(), msg.data(), msg.size()) == 0;
}

Identity::Identity(const std::vector<uint8_t>& seed) {
  if (seed.size() != 32) throw std::runtime_error("identity key must be 32 bytes");
  uint8_t s[32], pk[32];
  memcpy(s, seed.data(), 32);  // key_pair wipes its seed argument
  crypto_ed25519_key_pair(sk_, pk, s);
  pub.assign(pk, pk + 32);
  peer_id = sha256_hex(pub).substr(0, 40);
}
Identity Identity::load_or_create(const std::string& path) {
  std::ifstream f(path);
  if (f) {
    std::stringstream ss;
    ss << f.rdbuf();
    std::string t = ss.str();
    while (!t.empty() && isspace((unsigned char)t.back())) t.pop_back();
    std::vector<uint8_t> seed;
    if (!hex_decode(t, seed)) throw std::runtime_error("identity key file is not hex");
    return Identity(seed);
  }
  auto seed = random_bytes(32);
  std::ofstream o(path);
  if (!o) throw std::runtime_error("cannot write identity key");
  o << hex_encode(seed);
  o.close();
  // TODO(security): restrict file permissions (0600 / owner-only ACL); operator must protect the key file.
  return Identity(seed);
}
std::vector<uint8_t> Identity::sign(const std::vector<uint8_t>& msg) const {
  std::vector<uint8_t> sig(64);
  crypto_ed25519_sign(sig.data(), sk_, msg.data(), msg.size());
  return sig;
}

std::string EnvelopeVerifier::verify(const json& env, int64_t now, json& cmd) {
  const char* BAD = "invalid_argument";
  auto s = [&](const char* k, std::string& o) { auto it = env.find(k); if (it == env.end() || !it->is_string()) return false; o = it->get<std::string>(); return true; };
  auto n = [&](const char* k, int64_t& o) { auto it = env.find(k); if (it == env.end() || !it->is_number_integer()) return false; o = it->get<int64_t>(); return true; };
  std::string gid, nonce_hex, sig_hex, payload_b64;
  int64_t issued, expires;
  if (!env.is_object() || !s("gateway_id", gid) || !n("issued_at_unix", issued) || !n("expires_at_unix", expires) || !s("nonce_hex", nonce_hex) ||
      !s("signature_hex", sig_hex) || !s("payload_b64", payload_b64))
    return BAD;
  std::vector<uint8_t> nonce, sig, payload;
  if (!hex_decode(nonce_hex, nonce) || !hex_decode(sig_hex, sig) || !base64_decode(payload_b64, payload)) return BAD;
  if (gid != gid_) return "untrusted_gateway";
  if (expires - issued > MAX_TTL || expires <= issued) return "ttl_too_long";
  if (issued > now + MAX_SKEW) return "from_future";
  if (now >= expires) return "expired";
  if (nonce.size() < 8 || !verify_signature(pub_, envelope_bytes(gid, issued, expires, nonce, payload), sig)) return "bad_signature";
  {
    std::lock_guard<std::mutex> g(mu_);
    if (seen_.count(nonce_hex)) return "replay";
    seen_.insert(nonce_hex);
    order_.push_back(nonce_hex);
    while (order_.size() > 4096) { seen_.erase(order_.front()); order_.pop_front(); }
  }
  json p = json::parse(payload.begin(), payload.end(), nullptr, false);
  if (!p.is_object()) return BAD;
  cmd = std::move(p);
  return "";
}
}  // namespace p2p
