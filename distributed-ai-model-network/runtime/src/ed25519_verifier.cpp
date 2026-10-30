// ed25519_verifier.cpp -- Ed25519 signature verification implementation using libsodium.
//
// Implements Ed25519Verifier from ed25519_verifier.hpp. All cryptographic
// operations delegate to libsodium; no custom crypto.
//
// Security:
//   - CWE-321: keys loaded from configuration, never hard-coded.
//   - CWE-345: Ed25519 provides strong data authenticity.
//   - All libsodium return codes checked; failures fail closed.
//   - Public keys are 32 bytes; signatures are 64 bytes; lengths validated
//     before calling sodium (CWE-20).
//
// Build: link with -lsodium
// Built via CMake (see BUILD.md).
#include "p2pgpu/ed25519_verifier.hpp"

#include <sodium.h>

#include <algorithm>
#include <cstring>
#include <map>
#include <string>
#include <vector>

namespace p2pgpu {

Status Ed25519Verifier::set_trusted_key(const std::string& signer_id,
                                         const std::string& public_key_hex) {
  if (signer_id.empty()) {
    return Err(ErrorCode::InvalidArgument, "signer_id is empty");
  }
  if (public_key_hex.size() != 2 * kPublicKeyBytes) {
    return Err(ErrorCode::InvalidArgument,
               "public key must be " +
                   std::to_string(2 * kPublicKeyBytes) + " hex chars");
  }

  // SECURITY: strict lowercase-hex parse; sscanf accepted whitespace/signs/partial input (CWE-20).
  std::vector<uint8_t> key(kPublicKeyBytes);
  auto nib = [](char c) -> int {
    return (c >= '0' && c <= '9') ? c - '0' : (c >= 'a' && c <= 'f') ? c - 'a' + 10 : -1;
  };
  for (size_t i = 0; i < kPublicKeyBytes; ++i) {
    int hi = nib(public_key_hex[2 * i]), lo = nib(public_key_hex[2 * i + 1]);
    if (hi < 0 || lo < 0) return Err(ErrorCode::InvalidArgument, "invalid hex in public key");
    key[i] = static_cast<uint8_t>(hi * 16 + lo);
  }
  // libsodium is initialized lazily; sodium_init() is idempotent and thread-safe.
  if (sodium_init() < 0) {
    return Err(ErrorCode::InvalidArgument, "libsodium initialization failed");
  }

  TrustedKey tk;
  tk.key = std::move(key);
  trusted_keys_[signer_id] = std::move(tk);
  return Ok();
}

void Ed25519Verifier::revoke_key(const std::string& signer_id) {
  trusted_keys_.erase(signer_id);
}

bool Ed25519Verifier::verify(const std::vector<uint8_t>& msg,
                              const std::vector<uint8_t>& sig,
                              const std::string& signer_id) const {
  // Signature must be exactly 64 bytes (ED25519_BYTES).
  if (sig.size() != kSignatureBytes) {
    return false;
  }

  auto it = trusted_keys_.find(signer_id);
  if (it == trusted_keys_.end()) {
    // Unknown signer -- fail closed.
    return false;
  }

  const auto& key = it->second.key;
  if (key.size() != kPublicKeyBytes) {
    return false;
  }

  // sodium_init() is idempotent; safe to call on every verify.
  if (sodium_init() < 0) {
    return false;
  }

  // crypto_sign_verify_detached returns 0 on success, -1 on failure.
  // It is constant-time and does not leak key or message information.
  int rc = crypto_sign_verify_detached(
      sig.data(),            // signature
      msg.data(),            // message
      msg.size(),            // message length
      key.data());           // public key
  return rc == 0;
}

bool Ed25519Verifier::has_key(const std::string& signer_id) const {
  return trusted_keys_.count(signer_id) > 0;
}

}  // namespace p2pgpu
