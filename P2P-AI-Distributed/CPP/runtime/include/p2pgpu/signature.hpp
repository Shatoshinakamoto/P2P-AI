// signature.hpp -- abstract signature verification used for signed execution plans.
// Purpose: keeps crypto out of protocol logic; a vetted library (libsodium/OpenSSL Ed25519,
//   FIPS 140-3 module where required) will implement this interface.
// Security: NIST SC-13, never roll own crypto. The only implementation shipped here is
//   DenyAllVerifier (fail closed). TODO(security): add Ed25519 verifier backed by a vetted lib.
#pragma once
#include <cstdint>
#include <string>
#include <vector>

namespace p2pgpu {

class SignatureVerifier {
 public:
  virtual ~SignatureVerifier() = default;
  // Returns true only if `sig` is a valid signature over `msg` by the key bound to `signer_id`.
  virtual bool verify(const std::vector<uint8_t>& msg, const std::vector<uint8_t>& sig,
                      const std::string& signer_id) const = 0;
};

// SECURITY: default is fail-closed -- until a real verifier is wired in, no plan is accepted.
class DenyAllVerifier final : public SignatureVerifier {
 public:
  bool verify(const std::vector<uint8_t>&, const std::vector<uint8_t>&, const std::string&) const override {
    return false;
  }
};

}  // namespace p2pgpu
