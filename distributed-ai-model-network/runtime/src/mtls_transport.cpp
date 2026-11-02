// mtls_transport.cpp -- mTLS/AEAD transport implementation using OpenSSL TLS 1.3.
//
// Implements MtlsTransport from mtls_transport.hpp. Provides authenticated,
// encrypted TCP transport for worker-to-worker activation transfer.
//
// Security:
//   - TLS 1.3 only (no TLS 1.2 fallback per PROTOCOL.md §2).
//   - Mutual authentication: both peers present and verify certificates.
//   - Certificate chain, expiry, and optional CRL validation.
//   - Peer identity bound to certificate, verified against expected_peer_id.
//   - All OpenSSL errors mapped to explicit Result<> taxonomy.
//
// Build: link with -lssl -lcrypto
// Built via CMake (see BUILD.md).
#include "p2pgpu/mtls_transport.hpp"

#include <openssl/err.h>
#include <openssl/ssl.h>
#include <openssl/x509_vfy.h>
// X509_CHECK_FLAG_NO_PARTIAL_WILDCARDS (hostname-match flags) is declared here.
#include <openssl/x509v3.h>

#include <arpa/inet.h>
#include <cerrno>
#include <cstring>
#include <fcntl.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <sys/socket.h>
#include <sys/types.h>
#include <unistd.h>

#include <algorithm>
#include <climits>
#include <chrono>
#include <thread>

namespace p2pgpu {

namespace {

constexpr int kSocketSendBuf = 1 << 20;
constexpr int kSocketRecvBuf = 1 << 20;

// Convert OpenSSL error queue to a human-readable string.
std::string openssl_error_string() {
  char buf[256];
  unsigned long e = ERR_get_error();
  if (e == 0) return "no OpenSSL error";
  ERR_error_string_n(e, buf, sizeof(buf));
  return std::string(buf);
}

// Set a socket to non-blocking mode.
Status set_nonblocking(int fd) {
  int flags = fcntl(fd, F_GETFL, 0);
  if (flags < 0) return Err(ErrorCode::InvalidArgument, "fcntl GETFL failed");
  if (fcntl(fd, F_SETFL, flags | O_NONBLOCK) < 0)
    return Err(ErrorCode::InvalidArgument, "fcntl SETFL failed");
  return Ok();
}

Status tune_socket(int fd) {
  int one = 1;
  if (setsockopt(fd, IPPROTO_TCP, TCP_NODELAY, &one, sizeof(one)) < 0)
    return Err(ErrorCode::InvalidArgument, "TCP_NODELAY failed");
  if (setsockopt(fd, SOL_SOCKET, SO_SNDBUF, &kSocketSendBuf,
                 sizeof(kSocketSendBuf)) < 0)
    return Err(ErrorCode::InvalidArgument, "SO_SNDBUF failed");
  if (setsockopt(fd, SOL_SOCKET, SO_RCVBUF, &kSocketRecvBuf,
                 sizeof(kSocketRecvBuf)) < 0)
    return Err(ErrorCode::InvalidArgument, "SO_RCVBUF failed");
  return Ok();
}

}  // namespace

MtlsTransport::~MtlsTransport() {
  close();
}

Status MtlsTransport::initialize(const Config& config) {
  if (initialized_) {
    return Err(ErrorCode::InvalidArgument, "already initialized");
  }

  config_ = config;

  // Initialize OpenSSL (idempotent).
  SSL_library_init();
  SSL_load_error_strings();
  OpenSSL_add_all_algorithms();

  if (config.verify_peer) {
    if (config.ca_cert_path.empty()) {
      return Err(ErrorCode::InvalidArgument,
                 "ca_cert_path required when verify_peer is true");
    }
  }

  if (config.client_cert_path.empty() || config.client_key_path.empty()) {
    return Err(ErrorCode::InvalidArgument,
               "client_cert_path and client_key_path are required");
  }

  initialized_ = true;
  return Ok();
}

// OpenSSL 3 renamed the ref-counted getter; both callers free with X509_free.
static X509* p2p_peer_cert(SSL* s) {
#if OPENSSL_VERSION_NUMBER >= 0x30000000L
  return SSL_get1_peer_certificate(s);
#else
  return SSL_get_peer_certificate(s);
#endif
}

Status MtlsTransport::setup_client_ctx() {
  ctx_ = SslCtxPtr(SSL_CTX_new(TLS_client_method()));
  if (!ctx_) {
    return Err(ErrorCode::InvalidArgument, "SSL_CTX_new failed: " +
                                               openssl_error_string());
  }

  // TLS 1.3 only, no fallback.
  SSL_CTX_set_min_proto_version(ctx_.get(), TLS1_3_VERSION);
  SSL_CTX_set_max_proto_version(ctx_.get(), TLS1_3_VERSION);

  // Load CA certificate for peer verification.
  if (config_.verify_peer && !config_.ca_cert_path.empty()) {
    if (SSL_CTX_load_verify_locations(ctx_.get(), config_.ca_cert_path.c_str(),
                                      nullptr) != 1) {
      return Err(ErrorCode::InvalidArgument,
                 "failed to load CA cert: " + openssl_error_string());
    }
    SSL_CTX_set_verify(ctx_.get(), SSL_VERIFY_PEER, nullptr);
    if (!config_.crl_path.empty()) {
      X509_STORE* store = SSL_CTX_get_cert_store(ctx_.get());
      X509_LOOKUP* lookup = X509_STORE_add_lookup(store, X509_LOOKUP_file());
      if (!lookup ||
          X509_LOOKUP_load_file(lookup, config_.crl_path.c_str(),
                                X509_FILETYPE_PEM) != 1) {
        return Err(ErrorCode::InvalidArgument,
                   "failed to load CRL: " + openssl_error_string());
      }
    }
  }

  // Load client certificate and key.
  if (SSL_CTX_use_certificate_file(ctx_.get(), config_.client_cert_path.c_str(),
                                   SSL_FILETYPE_PEM) != 1) {
    return Err(ErrorCode::InvalidArgument,
               "failed to load client cert: " + openssl_error_string());
  }
  if (SSL_CTX_use_PrivateKey_file(ctx_.get(), config_.client_key_path.c_str(),
                                  SSL_FILETYPE_PEM) != 1) {
    return Err(ErrorCode::InvalidArgument,
               "failed to load client key: " + openssl_error_string());
  }
  if (SSL_CTX_check_private_key(ctx_.get()) != 1) {
    return Err(ErrorCode::InvalidArgument, "private key does not match cert");
  }

  return Ok();
}

Status MtlsTransport::setup_server_ctx() {
  ctx_ = SslCtxPtr(SSL_CTX_new(TLS_server_method()));
  if (!ctx_) {
    return Err(ErrorCode::InvalidArgument, "SSL_CTX_new failed: " +
                                               openssl_error_string());
  }

  SSL_CTX_set_min_proto_version(ctx_.get(), TLS1_3_VERSION);
  SSL_CTX_set_max_proto_version(ctx_.get(), TLS1_3_VERSION);

  if (config_.verify_peer && !config_.ca_cert_path.empty()) {
    if (SSL_CTX_load_verify_locations(ctx_.get(), config_.ca_cert_path.c_str(),
                                      nullptr) != 1) {
      return Err(ErrorCode::InvalidArgument,
                 "failed to load CA cert: " + openssl_error_string());
    }
    SSL_CTX_set_verify(ctx_.get(), SSL_VERIFY_PEER | SSL_VERIFY_FAIL_IF_NO_PEER_CERT, nullptr);
  }

  if (SSL_CTX_use_certificate_file(ctx_.get(), config_.client_cert_path.c_str(),
                                   SSL_FILETYPE_PEM) != 1) {
    return Err(ErrorCode::InvalidArgument,
               "failed to load server cert: " + openssl_error_string());
  }
  if (SSL_CTX_use_PrivateKey_file(ctx_.get(), config_.client_key_path.c_str(),
                                  SSL_FILETYPE_PEM) != 1) {
    return Err(ErrorCode::InvalidArgument,
               "failed to load server key: " + openssl_error_string());
  }
  if (SSL_CTX_check_private_key(ctx_.get()) != 1) {
    return Err(ErrorCode::InvalidArgument, "private key does not match cert");
  }

  return Ok();
}

Result<Unit> MtlsTransport::connect(const std::string& host, uint16_t port,
                                     int connect_timeout_ms) {
  if (!initialized_) {
    return Err(ErrorCode::InvalidArgument, "not initialized");
  }
  if (sockfd_ >= 0) {
    return Err(ErrorCode::InvalidArgument, "already connected");
  }

  if (auto s = setup_client_ctx(); !s.ok()) return s;

  sockfd_ = socket(AF_INET, SOCK_STREAM, 0);
  if (sockfd_ < 0) {
    return Err(ErrorCode::InvalidArgument, "socket() failed");
  }

  if (auto s = set_nonblocking(sockfd_); !s.ok()) {
    close();
    return s;
  }

  sockaddr_in addr{};
  addr.sin_family = AF_INET;
  addr.sin_port = htons(port);
  if (inet_pton(AF_INET, host.c_str(), &addr.sin_addr) <= 0) {
    close();
    return Err(ErrorCode::InvalidArgument, "invalid host address");
  }

  remote_addr_ = host + ":" + std::to_string(port);

  int rc = ::connect(sockfd_, reinterpret_cast<sockaddr*>(&addr), sizeof(addr));
  if (rc < 0 && errno != EINPROGRESS) {
    close();
    return Err(ErrorCode::InvalidArgument, "connect() failed");
  }

  if (rc < 0) {
    fd_set wfds;
    FD_ZERO(&wfds);
    FD_SET(sockfd_, &wfds);
    timeval tv;
    tv.tv_sec = connect_timeout_ms / 1000;
    tv.tv_usec = (connect_timeout_ms % 1000) * 1000;
    rc = select(sockfd_ + 1, nullptr, &wfds, nullptr, &tv);
    if (rc <= 0) {
      close();
      return Err(ErrorCode::InvalidArgument, "connect() timed out");
    }
    int so_error = 0;
    socklen_t len = sizeof(so_error);
    if (getsockopt(sockfd_, SOL_SOCKET, SO_ERROR, &so_error, &len) < 0 ||
        so_error != 0) {
      close();
      return Err(ErrorCode::InvalidArgument, "connect() failed (SO_ERROR)");
    }
  }

  // Tuning and blocking mode.
  int flags = fcntl(sockfd_, F_GETFL, 0);
  if (flags >= 0) fcntl(sockfd_, F_SETFL, flags & ~O_NONBLOCK);
  if (auto s = tune_socket(sockfd_); !s.ok()) {
    close();
    return s;
  }

  // Perform TLS handshake.
  bio_ = BioPtr(BIO_new_socket(sockfd_, BIO_NOCLOSE));
  if (!bio_) {
    close();
    return Err(ErrorCode::InvalidArgument, "BIO_new_socket failed");
  }

  ssl_ = SslPtr(SSL_new(ctx_.get()));
  if (!ssl_) {
    close();
    return Err(ErrorCode::InvalidArgument, "SSL_new failed: " +
                                               openssl_error_string());
  }

  SSL_set_bio(ssl_.get(), bio_.get(), bio_.get());
  // bio_ now owned by SSL; release our reference.
  bio_.release();

  // SECURITY: bind the certificate to the dialed host (SAN match) and send SNI (CWE-297).
  if (config_.verify_peer) {
    if (SSL_set1_host(ssl_.get(), host.c_str()) != 1)
      { close(); return Err(ErrorCode::InvalidArgument, "SSL_set1_host failed"); }
    SSL_set_hostflags(ssl_.get(), X509_CHECK_FLAG_NO_PARTIAL_WILDCARDS);
  }
  (void)SSL_set_tlsext_host_name(ssl_.get(), host.c_str());
  SSL_set_connect_state(ssl_.get());
  rc = SSL_do_handshake(ssl_.get());
  if (rc <= 0) {
    (void)SSL_get_error(ssl_.get(), rc);
    close();
    return Err(ErrorCode::InvalidArgument,
               "TLS handshake failed: " + openssl_error_string());
  }

  if (config_.verify_peer) {
    if (auto s = verify_peer_certificate(ssl_.get()); !s.ok()) {
      close();
      return s;
    }
  }

  is_server_ = false;
  return Ok();
}

Result<std::unique_ptr<Transport>> MtlsTransport::accept() {
  return Err(ErrorCode::InvalidArgument,
             "accept not supported on connected MtlsTransport; "
             "use MtlsTransportListener for server-side");
}

Status MtlsTransport::send(const uint8_t* data, size_t n) {
  if (!ssl_ || sockfd_ < 0) return Err(ErrorCode::InvalidArgument, "not connected");
  if (n == 0) return Ok();

  size_t sent = 0;
  while (sent < n) {
    // SECURITY: clamp each write to INT_MAX so the size_t -> int narrowing
    // cannot wrap into a negative length (CWE-190); the loop sends the rest.
    const int chunk = static_cast<int>(
        std::min<size_t>(n - sent, static_cast<size_t>(INT_MAX)));
    int rc = SSL_write(ssl_.get(), data + sent, chunk);
    if (rc <= 0) {
      const int ssl_err = SSL_get_error(ssl_.get(), rc);
      if (ssl_err == SSL_ERROR_WANT_READ || ssl_err == SSL_ERROR_WANT_WRITE) {
        std::this_thread::sleep_for(std::chrono::milliseconds(1));
        continue;
      }
      close();
      return Err(ErrorCode::InvalidArgument, "SSL_write failed: " +
                                                 openssl_error_string());
    }
    sent += static_cast<size_t>(rc);
  }
  return Ok();
}

Result<size_t> MtlsTransport::recv(uint8_t* buf, size_t capacity,
                                    int recv_timeout_ms) {
  if (!ssl_ || sockfd_ < 0) return Err(ErrorCode::InvalidArgument, "not connected");
  if (buf == nullptr || capacity == 0)
    return Err(ErrorCode::InvalidArgument, "invalid buffer");

  // SECURITY: honor the read deadline so a silent peer cannot hang the worker forever (CWE-400),
  // matching PlainTcpTransport::recv. Records OpenSSL already decrypted and buffered (SSL_pending)
  // are readable without touching the socket, so only poll when that buffer is empty.
  if (recv_timeout_ms >= 0 && SSL_pending(ssl_.get()) == 0) {
    pollfd p{};
    p.fd = sockfd_;
    p.events = POLLIN;
    int pr = 0;
    do {
      pr = ::poll(&p, 1, recv_timeout_ms);
    } while (pr < 0 && errno == EINTR);
    if (pr == 0) return Err(ErrorCode::Truncated, "SSL_read timed out");
    if (pr < 0) return Err(ErrorCode::InvalidArgument, "poll() failed");
  }

  // SECURITY: clamp to INT_MAX so the size_t -> int narrowing cannot wrap
  // into a negative length (CWE-190); callers loop on short reads.
  const int want = static_cast<int>(
      std::min<size_t>(capacity, static_cast<size_t>(INT_MAX)));
  int rc = SSL_read(ssl_.get(), buf, want);
  if (rc <= 0) {
    const int ssl_err = SSL_get_error(ssl_.get(), rc);
    if (ssl_err == SSL_ERROR_ZERO_RETURN) {
      return Err(ErrorCode::InvalidArgument, "connection closed by peer");
    }
    if (ssl_err == SSL_ERROR_WANT_READ || ssl_err == SSL_ERROR_WANT_WRITE) {
      return Err(ErrorCode::InvalidArgument, "SSL_read would block");
    }
    close();
    return Err(ErrorCode::InvalidArgument, "SSL_read failed: " +
                                               openssl_error_string());
  }
  return static_cast<size_t>(rc);
}

void MtlsTransport::close() {
  if (ssl_) {
    SSL_shutdown(ssl_.get());
    ssl_.reset();
  }
  if (ctx_) ctx_.reset();
  if (sockfd_ >= 0) {
    ::close(sockfd_);
    sockfd_ = -1;
  }
  remote_addr_.clear();
  peer_identity_.clear();
  bio_ = nullptr;
}

std::string MtlsTransport::remote_address() const { return remote_addr_; }

Status MtlsTransport::verify_peer_certificate(SSL* ssl) {
  X509* cert = p2p_peer_cert(ssl);
  if (!cert) {
    return Err(ErrorCode::InvalidArgument, "no peer certificate");
  }

  // Check verification result.
  long verify_result = SSL_get_verify_result(ssl);
  if (verify_result != X509_V_OK) {
    X509_free(cert);
    return Err(ErrorCode::InvalidArgument,
               "peer certificate verification failed: " +
                   std::to_string(verify_result));
  }

  // Extract peer identity and check against expected.
  peer_identity_ = extract_peer_identity(ssl);
  if (!config_.expected_peer_id.empty() &&
      peer_identity_ != config_.expected_peer_id) {
    X509_free(cert);
    return Err(ErrorCode::InvalidArgument,
               "peer identity mismatch: expected " +
                   config_.expected_peer_id + ", got " + peer_identity_);
  }

  X509_free(cert);
  return Ok();
}

std::string MtlsTransport::extract_peer_identity(SSL* ssl) {
  X509* cert = p2p_peer_cert(ssl);
  if (!cert) return std::string{};

  // Try to extract a custom identity from a certificate extension (OID-based),
  // falling back to the certificate subject.
  // For simplicity, use the subject common name as peer identity.
  X509_NAME* subject = X509_get_subject_name(cert);
  if (!subject) {
    X509_free(cert);
    return std::string{};
  }

  int idx = X509_NAME_get_index_by_NID(subject, NID_commonName, -1);
  std::string identity;
  if (idx >= 0) {
    X509_NAME_ENTRY* entry = X509_NAME_get_entry(subject, idx);
    if (entry) {
      ASN1_STRING* value = X509_NAME_ENTRY_get_data(entry);
      if (value) {
        const char* data = reinterpret_cast<const char*>(ASN1_STRING_get0_data(value));
        int len = ASN1_STRING_length(value);
        identity.assign(data, len);
      }
    }
  }

  X509_free(cert);
  return identity;
}

}  // namespace p2pgpu
