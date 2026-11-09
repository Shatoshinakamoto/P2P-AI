// control_plane.hpp -- HELLO / CHALLENGE / REGISTER / REGISTER_ACK handshake,
// protocol version negotiation, resource-policy schema, and signed checkpoints.
//
// Fits in: runs on the control channel before any Activation frames flow. All
// messages are carried as payloads of v1 frames (MsgType::Hello..RegisterAck).
// Trust boundary: every field is attacker-controlled until verified.
// SECURITY: CWE-20 strict bounded decoding; CWE-345/CWE-294 challenge-response
// binds the node key to a fresh server nonce (no replay); domain-separated
// signatures (CWE-347). NIST SC-8/IA-3/IA-5, ASVS V9. Crypto: libsodium Ed25519.
// Built via CMake (see BUILD.md).
#pragma once
#include <array>
#include <cstdint>
#include <string>
#include <vector>
#include "ed25519_verifier.hpp"
#include "result.hpp"

namespace p2pgpu {

constexpr size_t kNonceBytes = 32;
constexpr size_t kPubKeyBytes = 32;
constexpr size_t kSigBytes = 64;
constexpr size_t kMaxNodeIdLen = 64;

// Compression capability bits advertised in Hello (matches wire algorithm tags).
constexpr uint8_t kCompNone = 1u << 0, kCompZstd = 1u << 1, kCompLz4 = 1u << 2;

// Highest protocol version supported by both sides, or UnsupportedVersion.
// SECURITY: refuses downgrade below local_min (CWE-757).
Result<uint16_t> negotiate_version(uint16_t local_min, uint16_t local_max,
                                   uint16_t peer_min, uint16_t peer_max);

// Operator-defined limits a peer enforces on work scheduled onto it.
struct ResourcePolicy {
  uint64_t max_vram_bytes = 0;
  uint64_t max_ram_bytes = 0;
  uint32_t max_context_tokens = 0;
  uint32_t max_concurrent_sessions = 1;
  uint32_t max_bandwidth_kbps = 0;  // 0 = unlimited
  uint8_t max_cpu_percent = 100;    // 1..100
  uint8_t max_gpu_percent = 100;    // 1..100
  uint8_t allowed_compression = kCompNone | kCompZstd | kCompLz4;
  bool allow_files = false;         // may receive file attachments
};
Status validate_policy(const ResourcePolicy& p);
std::vector<uint8_t> encode_policy(const ResourcePolicy& p);
Result<ResourcePolicy> decode_policy(const uint8_t* d, size_t n);

struct Hello {
  uint16_t min_version = 1, max_version = 1;
  std::string node_id;  // [A-Za-z0-9._-]{1,64}
  std::array<uint8_t, kPubKeyBytes> public_key{};
  uint8_t compression_mask = kCompNone;
  uint8_t tier = 1;  // 1..4 (4 = apex)
  uint64_t vram_bytes = 0;
  uint32_t cpu_threads = 0;
  std::array<uint8_t, kNonceBytes> nonce{};  // client nonce
};
struct Challenge {
  uint16_t selected_version = 1;
  uint8_t compression = kCompNone;  // negotiated: highest-preference common
  std::array<uint8_t, kNonceBytes> server_nonce{};
};
struct Register {
  ResourcePolicy policy;
  std::array<uint8_t, kSigBytes> signature{};
};
struct RegisterAck {
  bool accepted = false;
  uint32_t heartbeat_interval_ms = 0;
  uint64_t peer_session = 0;
};

std::vector<uint8_t> encode(const Hello&);
std::vector<uint8_t> encode(const Challenge&);
std::vector<uint8_t> encode(const Register&);
std::vector<uint8_t> encode(const RegisterAck&);
Result<Hello> decode_hello(const std::vector<uint8_t>&);
Result<Challenge> decode_challenge(const std::vector<uint8_t>&);
Result<Register> decode_register(const std::vector<uint8_t>&);
Result<RegisterAck> decode_register_ack(const std::vector<uint8_t>&);

// Ed25519 signing identity for a node (tests + peers). Seed is secret.
class NodeIdentity {
 public:
  static Result<NodeIdentity> from_seed(const std::array<uint8_t, 32>& seed);
  static Result<NodeIdentity> generate();
  const std::array<uint8_t, kPubKeyBytes>& public_key() const { return pk_; }
  std::string public_key_hex() const;
  std::array<uint8_t, kSigBytes> sign(const std::vector<uint8_t>& msg) const;
  ~NodeIdentity();
  NodeIdentity(const NodeIdentity&) = default;
  NodeIdentity& operator=(const NodeIdentity&) = default;
 private:
  NodeIdentity() = default;
  std::array<uint8_t, kPubKeyBytes> pk_{};
  std::array<uint8_t, 64> sk_{};
};

// Registrar (coordinator) side: pick version/compression and a fresh nonce.
Result<Challenge> make_challenge(const Hello& hello, uint16_t local_min, uint16_t local_max,
                                 uint8_t local_compression_mask);
// Transcript the node signs: domain tag | hello.nonce | server_nonce | version | node_id | pubkey | policy.
std::vector<uint8_t> register_transcript(const Hello&, const Challenge&, const ResourcePolicy&);
Result<Register> make_register(const NodeIdentity&, const Hello&, const Challenge&, const ResourcePolicy&);
// Verify against a pinned trust store. The Hello key must match the trusted
// key for node_id (checked via the verifier), and the policy must be valid.
Status verify_register(const Hello&, const Challenge&, const Register&, const Ed25519Verifier& trust);

// --- Signed checkpoints for failed-session recovery ---
struct Checkpoint {
  uint64_t session_id = 0;
  uint32_t layer_begin = 0, layer_end = 0;
  uint64_t next_in_seq = 0;   // next expected inbound sequence
  uint64_t next_out_seq = 0;  // next outbound sequence
  uint64_t completed_frames = 0;
};
// Body followed by SHA-256 trailer (integrity against corruption; not
// authentication -- store in a trusted location or sign with NodeIdentity).
std::vector<uint8_t> encode_checkpoint(const Checkpoint&);
Result<Checkpoint> decode_checkpoint(const std::vector<uint8_t>&);

}  // namespace p2pgpu
