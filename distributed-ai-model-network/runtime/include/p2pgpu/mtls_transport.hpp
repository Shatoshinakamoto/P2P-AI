// mtls_transport.hpp -- mTLS/AEAD transport using OpenSSL TLS 1.3.
//
// Purpose: production-grade authenticated encrypted transport for worker-to-
// worker activation transfer. Replaces PlainTcpTransport (DEV ONLY) with
// TLS 1.3 mutual authentication. Both peers verify each other's certificates
// and bind to enrolled peer identities.
//
// Trust boundary: certificates are loaded from pinned trust configuration.
// Peer identity is verified against the enrollment context, not just TLS
// success. Transport layer authenticity is separate from plan authorization
// (defense in depth).
//
// Security:
//   - NIST SC-13: TLS 1.3 via OpenSSL (vetted library).
//   - CWE-319: encrypted and authenticated transport, not plaintext.
//   - CWE-293: peer authentication via mutual TLS.
//   - CWE-321: keys/certs loaded from config, never hard-coded.
//   - CWE-310: certificate validation including expiry, chain, revocation.
//
// ADR-008: control/data plane separation -- this transport carries data plane
// activation frames; control plane uses separate channel.
// ADR-013: enabled by configuration; PlainTcpTransport remains as fallback
// for development only.
//
// Dependencies: OpenSSL >= 3.0 (TLS 1.3 support). Link with -lssl -lcrypto.
//   See BUILD.md for build instructions.
//
// Build example:
//   g++ -std=c++20 -O2 -Wall -Wextra -Werror -I runtime/include \
//       runtime/src/mtls_transport.cpp -lssl -lcrypto -o mtls_tool
#pragma once

#include <memory>
#include <string>
#include <vector>

#include "tcp_channel.hpp"

namespace p2pgpu {

// MtlsTransport is a TLS 1.3 transport with mutual authentication.
//
// Both client and server present certificates. The peer's certificate is
// verified against a pinned trust store, and the peer identity (derived from
// the certificate subject or a custom extension) is checked against the
// expected peer ID.
//
// SECURITY: This is the production transport. PlainTcpTransport remains for
// development only and must not be used on untrusted networks.
class MtlsTransport final : public Transport {
 public:
  // Configuration for mTLS transport.
  struct Config {
    std::string ca_cert_path;       // trusted CA certificate file
    std::string client_cert_path;   // this peer's certificate
    std::string client_key_path;    // this peer's private key
    std::string expected_peer_id;   // expected peer identity (for auth)
    std::string crl_path;           // certificate revocation list (optional)
    bool verify_peer = true;        // require peer certificate verification
    bool check_crl = false;         // check certificate revocation list
  };

  MtlsTransport() = default;
  ~MtlsTransport() override;

  MtlsTransport(const MtlsTransport&) = delete;
  MtlsTransport& operator=(const MtlsTransport&) = delete;
  MtlsTransport(MtlsTransport&&) = default;
  MtlsTransport& operator=(MtlsTransport&&) = default;

  // Initialize OpenSSL and load configuration. Must be called before connect/accept.
  Status initialize(const Config& config);

  // Transport interface.
  Result<Unit> connect(const std::string& host, uint16_t port,
                       int connect_timeout_ms = 5000) override;

  Result<std::unique_ptr<Transport>> accept() override;

  Status send(const uint8_t* data, size_t n) override;

  Result<size_t> recv(uint8_t* buf, size_t capacity,
                      int recv_timeout_ms = 5000) override;

  void close() override;

  std::string remote_address() const override;

  bool is_encrypted() const override { return true; }

  // Returns true if the transport is initialized and ready.
  bool is_initialized() const { return initialized_; }

  // Returns the verified peer identity (empty until handshake completes).
  std::string peer_identity() const { return peer_identity_; }

 private:
  // OpenSSL types managed with RAII.
  struct SslDeleter { void operator()(SSL* s) const { if (s) SSL_free(s); } };
  struct BioDeleter { void operator()(BIO* b) const { if (b) BIO_free_all(b); } };
  struct SslCtxDeleter { void operator()(SSL_CTX* c) const { if (c) SSL_CTX_free(c); } };

  using SslPtr = std::unique_ptr<SSL, SslDeleter>;
  using BioPtr = std::unique_ptr<BIO, BioDeleter>;
  using SslCtxPtr = std::unique_ptr<SSL_CTX, SslCtxDeleter>;

  Status setup_client_ctx();
  Status setup_server_ctx();
  Status verify_peer_certificate(SSL* ssl);
  std::string extract_peer_identity(SSL* ssl);

  Config config_;
  bool initialized_ = false;
  bool is_server_ = false;
  SslCtxPtr ctx_;
  SslPtr ssl_;
  BioPtr bio_;
  int sockfd_ = -1;
  std::string remote_addr_;
  std::string peer_identity_;
};

}  // namespace p2pgpu
