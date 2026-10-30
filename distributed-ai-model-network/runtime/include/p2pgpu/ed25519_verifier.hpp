// ed25519_verifier.hpp -- Ed25519 signature verification using libsodium.
//
// Purpose: concrete SignatureVerifier implementation backed by libsodium, a
// vetted, FIPS-capable cryptographic library. Replaces DenyAllVerifier so that
// signed execution plans are cryptographically verified instead of rejected.
//
// Trust boundary: public keys are loaded from pinned trust configuration.
// signer_id is resolved through pinned trust config and is NOT self-authenticating.
//
// Security:
//   - NIST SC-13: cryptographic operations use vetted library (libsodium).
//   - CWE-345: data authenticity via Ed25519 signatures.
//   - CWE-321: key management via pinned trust configuration, never hard-coded.
//   - Never roll own crypto; libsodium handles all primitive operations.
//
// ADR-013: fail-closed until real crypto is wired. This implementation is the
// real crypto wiring; it is enabled by configuration, not compiled in by
// default (libsodium must be linked).
//
// Dependencies: libsodium >= 1.0.18. Link with -lsodium.
//   See BUILD.md for build instructions.
//
// Build example:
//   g++ -std=c++20 -O2 -Wall -Wextra -Werror -I runtime/include \
//       runtime/src/ed25519_verifier.cpp -lsodium -o ed25519_tool
#pragma once

#include <cstdint>
#include <map>
#include <string>
#include <vector>

#include "signature.hpp"

namespace p2pgpu {

// Ed25519Verifier verifies Ed25519 signatures using libsodium.
//
// Public keys are provided via set_trusted_key() and are keyed by signer_id.
// The verifier is fail-closed: unknown signer_id returns false.
class Ed25519Verifier final : public SignatureVerifier {
 public:
  Ed25519Verifier() = default;
  ~Ed25519Verifier() override = default;

  Ed25519Verifier(const Ed25519Verifier&) = delete;
  Ed25519Verifier& operator=(const Ed25519Verifier&) = delete;

  // Register a trusted Ed25519 public key for a signer.
  // signer_id: identifier resolved through pinned trust configuration.
  // public_key_hex: 64-character lowercase hex Ed25519 public key.
  // Returns error if the key is invalid.
  Status set_trusted_key(const std::string& signer_id,
                         const std::string& public_key_hex);

  // Remove a trusted key.
  void revoke_key(const std::string& signer_id);

  // SignatureVerifier interface.
  bool verify(const std::vector<uint8_t>& msg,
              const std::vector<uint8_t>& sig,
              const std::string& signer_id) const override;

  // Returns true if signer_id has a registered trusted key.
  bool has_key(const std::string& signer_id) const;

  // Returns the number of trusted keys.
  size_t key_count() const { return trusted_keys_.size(); }

 private:
  // sodium_crypto_sign_PUBLICKEYBYTES == 32
  static constexpr size_t kPublicKeyBytes = 32;
  static constexpr size_t kSignatureBytes = 64;

  struct TrustedKey {
    std::vector<uint8_t> key;  // 32-byte Ed25519 public key
  };
  std::map<std::string, TrustedKey> trusted_keys_;
};

}  // namespace p2pgpu
