// control_plane.cpp -- implementation of the handshake, policy and checkpoint codecs.
// See control_plane.hpp for trust-boundary and security notes.
// SECURITY: all decoders are bounds-checked and reject trailing bytes (CWE-20/CWE-125);
// secret key material is wiped on destruction (CWE-226); nonces from CSPRNG (CWE-338).
#include "p2pgpu/control_plane.hpp"

#include <sodium.h>

#include <algorithm>
#include <cstring>

#include "p2pgpu/bytes.hpp"

namespace p2pgpu {

namespace {

// Bounds-checked big-endian cursor.
class Cur {
 public:
  Cur(const uint8_t* d, size_t n) : d_(d), n_(n) {}
  bool take(size_t k) { if (k > n_ - p_) { bad_ = true; return false; } return true; }
  uint8_t u8() { if (!take(1)) return 0; return d_[p_++]; }
  uint16_t u16() { if (!take(2)) return 0; auto v = get_u16(d_ + p_); p_ += 2; return v; }
  uint32_t u32() { if (!take(4)) return 0; auto v = get_u32(d_ + p_); p_ += 4; return v; }
  uint64_t u64() { if (!take(8)) return 0; auto v = get_u64(d_ + p_); p_ += 8; return v; }
  std::string str(size_t cap) {
    uint32_t len = u32();
    if (bad_ || len > cap || !take(len)) { bad_ = true; return {}; }
    std::string s(reinterpret_cast<const char*>(d_ + p_), len); p_ += len; return s;
  }
  template <size_t N> void bytes(std::array<uint8_t, N>& a) {
    if (!take(N)) return;
    std::memcpy(a.data(), d_ + p_, N); p_ += N;
  }
  bool ok_end() const { return !bad_ && p_ == n_; }
 private:
  const uint8_t* d_; size_t n_; size_t p_ = 0; bool bad_ = false;
};

bool valid_node_id(const std::string& s) {
  if (s.empty() || s.size() > kMaxNodeIdLen) return false;
  for (char c : s)
    if (!((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'))
      return false;
  return true;
}

Error trunc(const char* w) { return Error{ErrorCode::Truncated, w}; }

}  // namespace

Result<uint16_t> negotiate_version(uint16_t lmin, uint16_t lmax, uint16_t pmin, uint16_t pmax) {
  if (lmin > lmax || pmin > pmax) return Err(ErrorCode::InvalidArgument, "inverted version range");
  const uint16_t hi = std::min(lmax, pmax), lo = std::max(lmin, pmin);
  if (hi < lo) return Err(ErrorCode::UnsupportedVersion, "no common protocol version");
  return hi;
}

Status validate_policy(const ResourcePolicy& p) {
  if (p.max_cpu_percent < 1 || p.max_cpu_percent > 100) return Err(ErrorCode::InvalidArgument, "cpu percent");
  if (p.max_gpu_percent < 1 || p.max_gpu_percent > 100) return Err(ErrorCode::InvalidArgument, "gpu percent");
  if (p.max_concurrent_sessions < 1 || p.max_concurrent_sessions > 4096) return Err(ErrorCode::InvalidArgument, "sessions");
  if ((p.allowed_compression & kCompNone) == 0) return Err(ErrorCode::InvalidArgument, "none must be allowed");
  if (p.allowed_compression & ~(kCompNone | kCompZstd | kCompLz4)) return Err(ErrorCode::InvalidArgument, "unknown compression bit");
  return Ok();
}

std::vector<uint8_t> encode_policy(const ResourcePolicy& p) {
  std::vector<uint8_t> o;
  put_u64(o, p.max_vram_bytes); put_u64(o, p.max_ram_bytes);
  put_u32(o, p.max_context_tokens); put_u32(o, p.max_concurrent_sessions); put_u32(o, p.max_bandwidth_kbps);
  put_u8(o, p.max_cpu_percent); put_u8(o, p.max_gpu_percent);
  put_u8(o, p.allowed_compression); put_u8(o, p.allow_files ? 1 : 0);
  return o;
}

Result<ResourcePolicy> decode_policy(const uint8_t* d, size_t n) {
  Cur c(d, n);
  ResourcePolicy p;
  p.max_vram_bytes = c.u64(); p.max_ram_bytes = c.u64();
  p.max_context_tokens = c.u32(); p.max_concurrent_sessions = c.u32(); p.max_bandwidth_kbps = c.u32();
  p.max_cpu_percent = c.u8(); p.max_gpu_percent = c.u8(); p.allowed_compression = c.u8();
  uint8_t af = c.u8();
  if (!c.ok_end()) return trunc("policy");
  if (af > 1) return Err(ErrorCode::InvalidArgument, "allow_files");
  p.allow_files = af == 1;
  if (auto s = validate_policy(p); !s.ok()) return s.error();
  return p;
}

std::vector<uint8_t> encode(const Hello& h) {
  std::vector<uint8_t> o;
  put_u16(o, h.min_version); put_u16(o, h.max_version); put_str(o, h.node_id);
  o.insert(o.end(), h.public_key.begin(), h.public_key.end());
  put_u8(o, h.compression_mask); put_u8(o, h.tier); put_u64(o, h.vram_bytes); put_u32(o, h.cpu_threads);
  o.insert(o.end(), h.nonce.begin(), h.nonce.end());
  return o;
}

Result<Hello> decode_hello(const std::vector<uint8_t>& b) {
  Cur c(b.data(), b.size());
  Hello h;
  h.min_version = c.u16(); h.max_version = c.u16(); h.node_id = c.str(kMaxNodeIdLen);
  c.bytes(h.public_key); h.compression_mask = c.u8(); h.tier = c.u8();
  h.vram_bytes = c.u64(); h.cpu_threads = c.u32(); c.bytes(h.nonce);
  if (!c.ok_end()) return trunc("hello");
  if (!valid_node_id(h.node_id)) return Err(ErrorCode::InvalidArgument, "node_id");
  if (h.min_version == 0 || h.min_version > h.max_version) return Err(ErrorCode::InvalidArgument, "version range");
  if (h.tier < 1 || h.tier > 4) return Err(ErrorCode::InvalidArgument, "tier");
  if (h.compression_mask & ~(kCompNone | kCompZstd | kCompLz4)) return Err(ErrorCode::InvalidArgument, "compression mask");
  return h;
}

std::vector<uint8_t> encode(const Challenge& c) {
  std::vector<uint8_t> o;
  put_u16(o, c.selected_version); put_u8(o, c.compression);
  o.insert(o.end(), c.server_nonce.begin(), c.server_nonce.end());
  return o;
}

Result<Challenge> decode_challenge(const std::vector<uint8_t>& b) {
  Cur c(b.data(), b.size());
  Challenge ch;
  ch.selected_version = c.u16(); ch.compression = c.u8(); c.bytes(ch.server_nonce);
  if (!c.ok_end()) return trunc("challenge");
  if (ch.compression != kCompNone && ch.compression != kCompZstd && ch.compression != kCompLz4)
    return Err(ErrorCode::InvalidArgument, "compression selection");
  return ch;
}

std::vector<uint8_t> encode(const Register& r) {
  auto o = encode_policy(r.policy);
  o.insert(o.end(), r.signature.begin(), r.signature.end());
  return o;
}

Result<Register> decode_register(const std::vector<uint8_t>& b) {
  constexpr size_t kPol = 8 + 8 + 4 + 4 + 4 + 4;
  if (b.size() != kPol + kSigBytes) return trunc("register");
  auto p = decode_policy(b.data(), kPol);
  if (!p.ok()) return p.error();
  Register r;
  r.policy = p.value();
  std::memcpy(r.signature.data(), b.data() + kPol, kSigBytes);
  return r;
}

std::vector<uint8_t> encode(const RegisterAck& a) {
  std::vector<uint8_t> o;
  put_u8(o, a.accepted ? 1 : 0); put_u32(o, a.heartbeat_interval_ms); put_u64(o, a.peer_session);
  return o;
}

Result<RegisterAck> decode_register_ack(const std::vector<uint8_t>& b) {
  Cur c(b.data(), b.size());
  RegisterAck a;
  uint8_t acc = c.u8(); a.heartbeat_interval_ms = c.u32(); a.peer_session = c.u64();
  if (!c.ok_end()) return trunc("register_ack");
  if (acc > 1) return Err(ErrorCode::InvalidArgument, "accepted flag");
  a.accepted = acc == 1;
  return a;
}

Result<NodeIdentity> NodeIdentity::from_seed(const std::array<uint8_t, 32>& seed) {
  if (sodium_init() < 0) return Err(ErrorCode::InvalidArgument, "libsodium init");
  NodeIdentity id;
  crypto_sign_seed_keypair(id.pk_.data(), id.sk_.data(), seed.data());
  return id;
}

Result<NodeIdentity> NodeIdentity::generate() {
  if (sodium_init() < 0) return Err(ErrorCode::InvalidArgument, "libsodium init");
  NodeIdentity id;
  crypto_sign_keypair(id.pk_.data(), id.sk_.data());
  return id;
}

NodeIdentity::~NodeIdentity() { sodium_memzero(sk_.data(), sk_.size()); }

std::string NodeIdentity::public_key_hex() const {
  static const char* kHex = "0123456789abcdef";
  std::string s;
  for (uint8_t b : pk_) { s.push_back(kHex[b >> 4]); s.push_back(kHex[b & 15]); }
  return s;
}

std::array<uint8_t, kSigBytes> NodeIdentity::sign(const std::vector<uint8_t>& msg) const {
  std::array<uint8_t, kSigBytes> sig{};
  crypto_sign_detached(sig.data(), nullptr, msg.data(), msg.size(), sk_.data());
  return sig;
}

Result<Challenge> make_challenge(const Hello& h, uint16_t lmin, uint16_t lmax, uint8_t lmask) {
  auto v = negotiate_version(lmin, lmax, h.min_version, h.max_version);
  if (!v.ok()) return v.error();
  if (sodium_init() < 0) return Err(ErrorCode::InvalidArgument, "libsodium init");
  Challenge c;
  c.selected_version = v.value();
  const uint8_t common = h.compression_mask & lmask;
  // Preference: zstd (best ratio) > lz4 (lowest latency) > none.
  c.compression = (common & kCompZstd) ? kCompZstd : (common & kCompLz4) ? kCompLz4 : kCompNone;
  randombytes_buf(c.server_nonce.data(), c.server_nonce.size());
  return c;
}

std::vector<uint8_t> register_transcript(const Hello& h, const Challenge& c, const ResourcePolicy& p) {
  static const char kTag[] = "p2pgpu/register/v1";  // SECURITY: domain separation (CWE-347)
  std::vector<uint8_t> o(kTag, kTag + sizeof(kTag) - 1);
  o.insert(o.end(), h.nonce.begin(), h.nonce.end());
  o.insert(o.end(), c.server_nonce.begin(), c.server_nonce.end());
  put_u16(o, c.selected_version); put_u8(o, c.compression);
  put_str(o, h.node_id);
  o.insert(o.end(), h.public_key.begin(), h.public_key.end());
  auto pol = encode_policy(p);
  o.insert(o.end(), pol.begin(), pol.end());
  return o;
}

Result<Register> make_register(const NodeIdentity& id, const Hello& h, const Challenge& c, const ResourcePolicy& p) {
  if (auto s = validate_policy(p); !s.ok()) return s.error();
  Register r;
  r.policy = p;
  r.signature = id.sign(register_transcript(h, c, p));
  return r;
}

Status verify_register(const Hello& h, const Challenge& c, const Register& r, const Ed25519Verifier& trust) {
  if (auto s = validate_policy(r.policy); !s.ok()) return s;
  if (!trust.has_key(h.node_id)) return Err(ErrorCode::UntrustedSigner, "unknown node");
  // SECURITY: the key in Hello must equal the pinned key; verify() uses the pinned key only.
  std::vector<uint8_t> sig(r.signature.begin(), r.signature.end());
  if (!trust.verify(register_transcript(h, c, r.policy), sig, h.node_id))
    return Err(ErrorCode::BadSignature, "register signature invalid");
  return Ok();
}

std::vector<uint8_t> encode_checkpoint(const Checkpoint& k) {
  std::vector<uint8_t> o;
  put_u32(o, 0x50324B50);  // "P2KP"
  put_u64(o, k.session_id); put_u32(o, k.layer_begin); put_u32(o, k.layer_end);
  put_u64(o, k.next_in_seq); put_u64(o, k.next_out_seq); put_u64(o, k.completed_frames);
  uint8_t h[crypto_hash_sha256_BYTES];
  crypto_hash_sha256(h, o.data(), o.size());
  o.insert(o.end(), h, h + sizeof(h));
  return o;
}

Result<Checkpoint> decode_checkpoint(const std::vector<uint8_t>& b) {
  constexpr size_t kBody = 4 + 8 + 4 + 4 + 8 + 8 + 8;
  if (b.size() != kBody + crypto_hash_sha256_BYTES) return trunc("checkpoint");
  uint8_t h[crypto_hash_sha256_BYTES];
  crypto_hash_sha256(h, b.data(), kBody);
  if (sodium_memcmp(h, b.data() + kBody, sizeof(h)) != 0) return Err(ErrorCode::ChecksumMismatch, "checkpoint");
  Cur c(b.data(), kBody);
  if (c.u32() != 0x50324B50) return Err(ErrorCode::BadMagic, "checkpoint");
  Checkpoint k;
  k.session_id = c.u64(); k.layer_begin = c.u32(); k.layer_end = c.u32();
  k.next_in_seq = c.u64(); k.next_out_seq = c.u64(); k.completed_frames = c.u64();
  if (k.layer_end <= k.layer_begin) return Err(ErrorCode::InvalidArgument, "checkpoint layers");
  return k;
}

}  // namespace p2pgpu
