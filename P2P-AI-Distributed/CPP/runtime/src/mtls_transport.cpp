// mtls_transport.cpp -- mTLS/AEAD transport implementation using OpenSSL TLS 1.3.
//
// Implements MtlsTransport from mtls_transport.hpp. Provides authenticated,
// encrypted TCP transport for worker-to-worker activation transfer.
//
// Security:
//   - TLS 1.3 only (no TLS 1.2 fallback per PROTOCOL.md §2).
//   - Mutual authentication: both peers present and verify certificates.
//   - Certificate chain, expiry, and optional CRL validation.
//   - Peer identity bound to certificate: the <id> of its one URI SAN, a SPIFFE ID
//     spiffe://<trust-domain>/peer/<id> (spiffe_id.hpp), verified against
//     expected_peer_id and, when set, the trust domain. The CN is ignored
//     (RFC 9525; CWE-295, CWE-290).
//   - All OpenSSL errors mapped to explicit Result<> taxonomy.
//
// Portability: POSIX sockets, or Winsock 2 on Windows (2026-11-23, for native Windows stage programs). The
//   socket calls go through the small wrappers below (non-blocking mode, poll, close, timeouts, inheritance);
//   the TLS code is the same on both. Windows has no SIGPIPE, so the guard is a no-op there.
//
// Build: link with -lssl -lcrypto (and ws2_32 on Windows)
// Built via CMake (see BUILD.md).
#include "p2pgpu/mtls_transport.hpp"
#include "p2pgpu/spiffe_id.hpp"

#include <openssl/err.h>
#include <openssl/ssl.h>
#include <openssl/x509_vfy.h>
// X509_CHECK_FLAG_NO_PARTIAL_WILDCARDS (hostname-match flags) is declared here.
#include <openssl/x509v3.h>

#include <cerrno>
#include <ctime>
#include <cstring>
#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
#include <windows.h>
#else
#include <arpa/inet.h>
#include <fcntl.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <pthread.h>
#include <signal.h>
#include <sys/socket.h>
#include <sys/time.h>
#include <sys/types.h>
#include <unistd.h>
#endif

#include <algorithm>
#include <climits>
#include <memory>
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

// ---- Socket portability --------------------------------------------------------------
// Sockets are kept as int, as OpenSSL's own BIO_new_socket/SSL_set_fd take them. A Winsock SOCKET is a kernel
// handle value, which fits in an int in practice (OpenSSL relies on the same); INVALID_SOCKET converts to -1.
#ifdef _WIN32
using sock_len_t = int;
SOCKET to_sock(int fd) { return static_cast<SOCKET>(static_cast<unsigned int>(fd)); }
int from_sock(SOCKET s) { return s == INVALID_SOCKET ? -1 : static_cast<int>(s); }
// WSAStartup once per process; OpenSSL needs it before any socket call too.
bool ensure_net() {
  static const bool ok = [] { WSADATA d; return WSAStartup(MAKEWORD(2, 2), &d) == 0; }();
  return ok;
}
int last_net_error() { return WSAGetLastError(); }
bool connect_pending() { const int e = WSAGetLastError(); return e == WSAEWOULDBLOCK || e == WSAEINPROGRESS; }
void close_socket(int fd) { ::closesocket(to_sock(fd)); }
int poll_one(int fd, short events, int timeout_ms) {
  WSAPOLLFD p{};
  p.fd = to_sock(fd);
  p.events = events;
  return ::WSAPoll(&p, 1, timeout_ms);
}
int new_tcp_socket() {
  // SECURITY: WSA_FLAG_NO_HANDLE_INHERIT keeps the socket out of child processes (CWE-403), the Windows
  // counterpart of FD_CLOEXEC.
  return from_sock(::WSASocketW(AF_INET, SOCK_STREAM, IPPROTO_TCP, nullptr, 0,
                                WSA_FLAG_OVERLAPPED | WSA_FLAG_NO_HANDLE_INHERIT));
}
void no_inherit(int fd) { (void)SetHandleInformation(reinterpret_cast<HANDLE>(to_sock(fd)), HANDLE_FLAG_INHERIT, 0); }
Status set_blocking_mode(int fd, bool nonblocking) {
  u_long mode = nonblocking ? 1 : 0;
  if (::ioctlsocket(to_sock(fd), FIONBIO, &mode) != 0)
    return Err(ErrorCode::InvalidArgument, "ioctlsocket FIONBIO failed");
  return Ok();
}
#else
using sock_len_t = socklen_t;
int to_sock(int fd) { return fd; }
bool ensure_net() { return true; }
int last_net_error() { return errno; }
bool connect_pending() { return errno == EINPROGRESS; }
void close_socket(int fd) { ::close(fd); }
int poll_one(int fd, short events, int timeout_ms) {
  pollfd p{};
  p.fd = fd;
  p.events = events;
  int pr = 0;
  do {
    pr = ::poll(&p, 1, timeout_ms);
  } while (pr < 0 && errno == EINTR);
  return pr;
}
int new_tcp_socket() { return ::socket(AF_INET, SOCK_STREAM, 0); }
// SECURITY: FD_CLOEXEC so the socket never leaks into child processes (CWE-403).
void no_inherit(int fd) { (void)fcntl(fd, F_SETFD, FD_CLOEXEC); }
Status set_blocking_mode(int fd, bool nonblocking) {
  int flags = fcntl(fd, F_GETFL, 0);
  if (flags < 0) return Err(ErrorCode::InvalidArgument, "fcntl GETFL failed");
  flags = nonblocking ? (flags | O_NONBLOCK) : (flags & ~O_NONBLOCK);
  if (fcntl(fd, F_SETFL, flags) < 0)
    return Err(ErrorCode::InvalidArgument, "fcntl SETFL failed");
  return Ok();
}
#endif

// Set a socket to non-blocking mode.
Status set_nonblocking(int fd) { return set_blocking_mode(fd, true); }

// setsockopt with the int option every caller here uses (Winsock takes const char*, POSIX const void*).
int set_int_opt(int fd, int level, int name, int value) {
  return setsockopt(to_sock(fd), level, name, reinterpret_cast<const char*>(&value), sizeof(value));
}

Status tune_socket(int fd) {
  if (set_int_opt(fd, IPPROTO_TCP, TCP_NODELAY, 1) < 0)
    return Err(ErrorCode::InvalidArgument, "TCP_NODELAY failed");
  if (set_int_opt(fd, SOL_SOCKET, SO_SNDBUF, kSocketSendBuf) < 0)
    return Err(ErrorCode::InvalidArgument, "SO_SNDBUF failed");
  if (set_int_opt(fd, SOL_SOCKET, SO_RCVBUF, kSocketRecvBuf) < 0)
    return Err(ErrorCode::InvalidArgument, "SO_RCVBUF failed");
  return Ok();
}

// SigpipeGuard blocks SIGPIPE on the calling thread for the lifetime of the
// guard and swallows any SIGPIPE raised meanwhile.
//
// SECURITY: OpenSSL's socket BIO writes with write(2), which raises SIGPIPE
// when the peer has gone away. SIGPIPE's default action terminates the whole
// process, so any unauthenticated client that connects and drops mid-handshake
// could kill the node (CWE-400 / CWE-248, NIST SC-5). This is the thread-safe
// pattern (no process-wide signal() change that would surprise the embedding
// application): block, perform the I/O, consume a SIGPIPE that this thread
// raised, restore the previous mask. The I/O call then simply returns EPIPE.
// Windows has no SIGPIPE (a write to a closed socket fails with WSAECONNRESET), so the guard does nothing there.
#ifdef _WIN32
class SigpipeGuard {
 public:
  SigpipeGuard() {}
  ~SigpipeGuard() {}  // user-provided, so a scoped guard is not an "unused variable"
  SigpipeGuard(const SigpipeGuard&) = delete;
  SigpipeGuard& operator=(const SigpipeGuard&) = delete;
};
#else
class SigpipeGuard {
 public:
  SigpipeGuard() {
    sigemptyset(&pipe_);
    sigaddset(&pipe_, SIGPIPE);
    sigset_t pending;
    sigemptyset(&pending);
    // Do not consume a SIGPIPE that was already pending before we started.
    was_pending_ = sigpending(&pending) == 0 && sigismember(&pending, SIGPIPE) == 1;
    blocked_ = pthread_sigmask(SIG_BLOCK, &pipe_, &old_) == 0;
  }
  ~SigpipeGuard() {
    if (!blocked_) return;
    if (!was_pending_) {
      sigset_t pending;
      sigemptyset(&pending);
      if (sigpending(&pending) == 0 && sigismember(&pending, SIGPIPE) == 1) {
        const timespec zero{0, 0};
        int r = 0;
        do {
          r = sigtimedwait(&pipe_, nullptr, &zero);
        } while (r < 0 && errno == EINTR);
      }
    }
    (void)pthread_sigmask(SIG_SETMASK, &old_, nullptr);
  }
  SigpipeGuard(const SigpipeGuard&) = delete;
  SigpipeGuard& operator=(const SigpipeGuard&) = delete;

 private:
  sigset_t pipe_{};
  sigset_t old_{};
  bool was_pending_ = false;
  bool blocked_ = false;
};
#endif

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
  // SECURITY: asking for revocation checks without a CRL must fail closed (CWE-299).
  if (config.check_crl && config.crl_path.empty()) {
    return Err(ErrorCode::InvalidArgument, "check_crl requires crl_path");
  }
  // SECURITY: a malformed trust domain could never match and would hide a typo (CWE-20).
  if (!config.trust_domain.empty() && !valid_trust_domain(config.trust_domain)) {
    return Err(ErrorCode::InvalidArgument, "trust_domain must match [a-z0-9._-]{1,255}");
  }

  initialized_ = true;
  return Ok();
}

// OpenSSL 4.1 renamed the ASN.1 string length getter (the old one is deprecated there).
static size_t p2p_asn1_len(const ASN1_STRING* s) {
#if OPENSSL_VERSION_MAJOR > 4 || (OPENSSL_VERSION_MAJOR == 4 && OPENSSL_VERSION_MINOR >= 1)
  return ASN1_STRING_get_length(s);
#else
  const int n = ASN1_STRING_length(s);
  return n > 0 ? static_cast<size_t>(n) : 0;
#endif
}

// OpenSSL 3 renamed the ref-counted getter; both callers free with X509_free.
static X509* p2p_peer_cert(SSL* s) {
#if OPENSSL_VERSION_NUMBER >= 0x30000000L
  return SSL_get1_peer_certificate(s);
#else
  return SSL_get_peer_certificate(s);
#endif
}

namespace {

// Build a TLS 1.3-only SSL_CTX for one side of the connection from `config`.
// Shared by the client (MtlsTransport::connect) and server (MtlsListener) so
// both enforce the same policy.
//
// SECURITY:
//   - TLS 1.3 only, no downgrade (NIST SP 800-52r2, PROTOCOL.md section 2).
//   - verify_peer loads the pinned CA; the server additionally requires a
//     client certificate (SSL_VERIFY_FAIL_IF_NO_PEER_CERT) (CWE-287, IA-3).
//   - A configured CRL is loaded AND enforced via X509_V_FLAG_CRL_CHECK. The
//     previous code loaded it without setting the flag, so revoked
//     certificates were still accepted (CWE-299).
//   - The private key must match the certificate (fail closed).
Result<SSL_CTX*> build_ctx(const MtlsTransport::Config& config, bool server) {
  SSL_CTX* raw = SSL_CTX_new(server ? TLS_server_method() : TLS_client_method());
  if (!raw) {
    return Err(ErrorCode::InvalidArgument, "SSL_CTX_new failed: " + openssl_error_string());
  }
  // RAII guard so every early return frees the context.
  std::unique_ptr<SSL_CTX, void (*)(SSL_CTX*)> ctx(raw, SSL_CTX_free);

  // SECURITY: TLS 1.3 only, no fallback.
  SSL_CTX_set_min_proto_version(ctx.get(), TLS1_3_VERSION);
  SSL_CTX_set_max_proto_version(ctx.get(), TLS1_3_VERSION);

  if (config.verify_peer) {
    if (SSL_CTX_load_verify_locations(ctx.get(), config.ca_cert_path.c_str(), nullptr) != 1) {
      return Err(ErrorCode::InvalidArgument, "failed to load CA cert: " + openssl_error_string());
    }
    // SECURITY: a server must reject clients that present no certificate.
    const int mode = server ? (SSL_VERIFY_PEER | SSL_VERIFY_FAIL_IF_NO_PEER_CERT) : SSL_VERIFY_PEER;
    SSL_CTX_set_verify(ctx.get(), mode, nullptr);

    if (config.check_crl || !config.crl_path.empty()) {
      X509_STORE* store = SSL_CTX_get_cert_store(ctx.get());
      X509_LOOKUP* lookup = store ? X509_STORE_add_lookup(store, X509_LOOKUP_file()) : nullptr;
      if (!lookup || X509_load_crl_file(lookup, config.crl_path.c_str(), X509_FILETYPE_PEM) < 1) {
        return Err(ErrorCode::InvalidArgument, "failed to load CRL: " + openssl_error_string());
      }
      // SECURITY: actually enforce the CRL for the leaf certificate (CWE-299).
      X509_STORE_set_flags(store, X509_V_FLAG_CRL_CHECK);
    }
  }

  // SECURITY: credentials come from configured files, never compiled in (CWE-321).
  if (SSL_CTX_use_certificate_chain_file(ctx.get(), config.client_cert_path.c_str()) != 1) {
    return Err(ErrorCode::InvalidArgument, "failed to load certificate: " + openssl_error_string());
  }
  if (SSL_CTX_use_PrivateKey_file(ctx.get(), config.client_key_path.c_str(), SSL_FILETYPE_PEM) != 1) {
    return Err(ErrorCode::InvalidArgument, "failed to load private key: " + openssl_error_string());
  }
  if (SSL_CTX_check_private_key(ctx.get()) != 1) {
    return Err(ErrorCode::InvalidArgument, "private key does not match cert");
  }
  return ctx.release();
}

// Apply SO_RCVTIMEO/SO_SNDTIMEO so blocking handshake I/O cannot hang forever.
// timeout_ms <= 0 clears the timeout (blocking, used after the handshake;
// recv() applies its own poll deadline).
void set_io_timeout(int fd, int timeout_ms) {
#ifdef _WIN32
  // Winsock takes the timeout as a DWORD of milliseconds; 0 means no timeout.
  const DWORD ms = timeout_ms > 0 ? static_cast<DWORD>(timeout_ms) : 0;
  (void)setsockopt(to_sock(fd), SOL_SOCKET, SO_RCVTIMEO, reinterpret_cast<const char*>(&ms), sizeof(ms));
  (void)setsockopt(to_sock(fd), SOL_SOCKET, SO_SNDTIMEO, reinterpret_cast<const char*>(&ms), sizeof(ms));
#else
  timeval tv{};
  if (timeout_ms > 0) {
    tv.tv_sec = timeout_ms / 1000;
    tv.tv_usec = (timeout_ms % 1000) * 1000;
  }
  (void)setsockopt(fd, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
  (void)setsockopt(fd, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));
#endif
}

}  // namespace

Status MtlsTransport::setup_client_ctx() {
  auto built = build_ctx(config_, /*server=*/false);
  if (!built.ok()) return built.error();
  ctx_ = SslCtxPtr(built.value());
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

  if (!ensure_net()) return Err(ErrorCode::InvalidArgument, "WSAStartup failed");
  sockfd_ = new_tcp_socket();
  if (sockfd_ < 0) {
    return Err(ErrorCode::InvalidArgument, "socket() failed");
  }
  no_inherit(sockfd_);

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

  int rc = ::connect(to_sock(sockfd_), reinterpret_cast<sockaddr*>(&addr), sizeof(addr));
  if (rc < 0 && !connect_pending()) {
    close();
    return Err(ErrorCode::InvalidArgument, "connect() failed");
  }

  if (rc < 0) {
    // SECURITY: bounded connect (CWE-400). poll replaces select, which cannot watch a descriptor at or above
    // FD_SETSIZE (an out-of-bounds FD_SET, CWE-787) and needs no fd arithmetic on Windows.
    rc = poll_one(sockfd_, POLLOUT, connect_timeout_ms > 0 ? connect_timeout_ms : 1);
    if (rc <= 0) {
      close();
      return Err(ErrorCode::InvalidArgument, "connect() timed out");
    }
    int so_error = 0;
    sock_len_t len = sizeof(so_error);
    if (getsockopt(to_sock(sockfd_), SOL_SOCKET, SO_ERROR, reinterpret_cast<char*>(&so_error), &len) < 0 ||
        so_error != 0) {
      close();
      return Err(ErrorCode::InvalidArgument, "connect() failed (SO_ERROR)");
    }
  }

  // Tuning and blocking mode.
  (void)set_blocking_mode(sockfd_, false);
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
    // The host is always an IPv4 literal here (inet_pton above), so the match is against an IP SAN. OpenSSL 4
    // deprecates SSL_set1_host for SSL_set1_ipaddr / SSL_set1_dnsname, which state the kind explicitly.
#if OPENSSL_VERSION_MAJOR >= 4
    if (SSL_set1_ipaddr(ssl_.get(), host.c_str()) != 1)
#else
    if (SSL_set1_host(ssl_.get(), host.c_str()) != 1)
#endif
      { close(); return Err(ErrorCode::InvalidArgument, "SSL_set1_host failed"); }
    SSL_set_hostflags(ssl_.get(), X509_CHECK_FLAG_NO_PARTIAL_WILDCARDS);
  }
  (void)SSL_set_tlsext_host_name(ssl_.get(), host.c_str());
  SSL_set_connect_state(ssl_.get());
  // SECURITY: bound the blocking handshake by the caller's connect timeout so a
  // server that accepts TCP and then stalls cannot hang the client (CWE-400).
  set_io_timeout(sockfd_, connect_timeout_ms);
  {
    SigpipeGuard no_sigpipe;  // SECURITY: peer drop must not kill the process
    rc = SSL_do_handshake(ssl_.get());
  }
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
  // Data phase is non-blocking; recv()/send() wait with poll() deadlines.
  set_io_timeout(sockfd_, 0);
  if (auto s = set_nonblocking(sockfd_); !s.ok()) {
    close();
    return s;
  }

  is_server_ = false;
  return Ok();
}

Result<std::unique_ptr<Transport>> MtlsTransport::accept() {
  return Err(ErrorCode::InvalidArgument,
             "accept not supported on connected MtlsTransport; "
             "use MtlsListener for server-side");
}

Status MtlsTransport::send(const uint8_t* data, size_t n, int send_timeout_ms) {
  if (!ssl_ || sockfd_ < 0) return Err(ErrorCode::InvalidArgument, "not connected");
  if (n == 0) return Ok();
  if (data == nullptr) return Err(ErrorCode::InvalidArgument, "null buffer");

  // SECURITY: one overall deadline across every WANT_READ/WANT_WRITE wait (CWE-400), so
  // a peer that stops reading (full TCP window) cannot stall this worker indefinitely.
  const bool bounded = send_timeout_ms >= 0;
  const auto deadline = std::chrono::steady_clock::now() +
                        std::chrono::milliseconds(bounded ? send_timeout_ms : 0);
  size_t sent = 0;
  while (sent < n) {
    // SECURITY: clamp each write to INT_MAX so the size_t -> int narrowing
    // cannot wrap into a negative length (CWE-190); the loop sends the rest.
    const int chunk = static_cast<int>(
        std::min<size_t>(n - sent, static_cast<size_t>(INT_MAX)));
    int rc = 0;
    {
      SigpipeGuard no_sigpipe;  // SECURITY: EPIPE instead of process termination
      rc = SSL_write(ssl_.get(), data + sent, chunk);
    }
    if (rc <= 0) {
      const int ssl_err = SSL_get_error(ssl_.get(), rc);
      if (ssl_err == SSL_ERROR_WANT_READ || ssl_err == SSL_ERROR_WANT_WRITE) {
        // Non-blocking socket is full (or a record must be read first): wait for it,
        // but never past the deadline.
        int wait_ms = 1000;  // unbounded mode still re-polls once a second
        if (bounded) {
          const auto left = std::chrono::duration_cast<std::chrono::milliseconds>(
              deadline - std::chrono::steady_clock::now()).count();
          if (left <= 0) {
            close();  // OpenSSL requires the same write to be retried; abandon the session
            return Err(ErrorCode::Truncated, "SSL_write timed out");
          }
          wait_ms = static_cast<int>(std::min<long long>(left, 1000));
        }
        const int pr = poll_one(sockfd_, ssl_err == SSL_ERROR_WANT_READ ? POLLIN : POLLOUT, wait_ms);
        if (pr < 0) {
          close();
          return Err(ErrorCode::InvalidArgument, "poll() failed");
        }
        continue;  // pr == 0: loop re-checks the deadline; pr > 0: retry SSL_write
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
  // matching PlainTcpTransport::recv. The socket is non-blocking after the handshake, and a
  // readable socket does not mean a whole TLS record is available: TLS 1.3 servers send
  // post-handshake NewSessionTicket records, which SSL_read consumes and then reports
  // WANT_READ. A single poll followed by a blocking SSL_read therefore hung forever on a
  // silent peer; this loop keeps one overall deadline across those internal records.
  const bool bounded = recv_timeout_ms >= 0;
  const auto deadline = std::chrono::steady_clock::now() +
                        std::chrono::milliseconds(bounded ? recv_timeout_ms : 0);
  // SECURITY: clamp to INT_MAX so the size_t -> int narrowing cannot wrap
  // into a negative length (CWE-190); callers loop on short reads.
  const int want = static_cast<int>(
      std::min<size_t>(capacity, static_cast<size_t>(INT_MAX)));
  short wait_events = POLLIN;
  for (;;) {
    // Records OpenSSL already decrypted and buffered (SSL_pending) are readable
    // without touching the socket, so only poll when that buffer is empty.
    if (SSL_pending(ssl_.get()) == 0) {
      int wait_ms = -1;
      if (bounded) {
        const auto left = std::chrono::duration_cast<std::chrono::milliseconds>(
            deadline - std::chrono::steady_clock::now()).count();
        if (left <= 0) return Err(ErrorCode::Truncated, "SSL_read timed out");
        wait_ms = static_cast<int>(std::min<long long>(left, INT_MAX));
      }
      const int pr = poll_one(sockfd_, wait_events, wait_ms);
      if (pr == 0) return Err(ErrorCode::Truncated, "SSL_read timed out");
      if (pr < 0) return Err(ErrorCode::InvalidArgument, "poll() failed");
    }

    int rc = 0;
    {
      // SSL_read may write (alerts, KeyUpdate), so it needs the same guard.
      SigpipeGuard no_sigpipe;
      rc = SSL_read(ssl_.get(), buf, want);
    }
    if (rc > 0) return static_cast<size_t>(rc);

    const int ssl_err = SSL_get_error(ssl_.get(), rc);
    if (ssl_err == SSL_ERROR_WANT_READ) { wait_events = POLLIN; continue; }
    if (ssl_err == SSL_ERROR_WANT_WRITE) { wait_events = POLLOUT; continue; }
    if (ssl_err == SSL_ERROR_ZERO_RETURN) {
      return Err(ErrorCode::InvalidArgument, "connection closed by peer");
    }
    const std::string detail = openssl_error_string();
    close();
    return Err(ErrorCode::InvalidArgument, "SSL_read failed: " + detail);
  }
}

void MtlsTransport::close() {
  if (ssl_) {
    SigpipeGuard no_sigpipe;  // close_notify to a vanished peer must not raise SIGPIPE
    SSL_shutdown(ssl_.get());
    ssl_.reset();
  }
  if (ctx_) ctx_.reset();
  if (sockfd_ >= 0) {
    close_socket(sockfd_);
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

  // SECURITY: the peer id comes from the certificate's SPIFFE ID only; a certificate that has none,
  // more than one URI SAN, or one outside the configured trust domain is refused (CWE-295, CWE-290).
  auto id = extract_peer_identity(ssl);
  if (!id.ok()) {
    X509_free(cert);
    return Err(ErrorCode::InvalidArgument, "peer certificate identity: " + id.error().detail);
  }
  peer_identity_ = id.value();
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

Result<std::string> MtlsTransport::extract_peer_identity(SSL* ssl) const {
  X509* cert = p2p_peer_cert(ssl);
  if (!cert) return Err(ErrorCode::InvalidArgument, "no peer certificate");
  // SECURITY: crit receives -2 when the certificate carries the SAN extension more than once; such a
  // certificate is ambiguous and refused (RFC 5280 4.2: an extension appears at most once).
  int crit = 0;
  auto* names = static_cast<GENERAL_NAMES*>(X509_get_ext_d2i(cert, NID_subject_alt_name, &crit, nullptr));
  X509_free(cert);
  if (!names) {
    return Err(ErrorCode::InvalidArgument, crit == -2 ? "more than one subjectAltName extension"
                                                      : "no URI SAN (expected spiffe://<trust-domain>/peer/<id>)");
  }
  // Collect every URI SAN. SPIFFE X.509-SVIDs carry exactly one; more would make the identity ambiguous.
  int uris = 0;
  std::string uri;
  const int n = sk_GENERAL_NAME_num(names);
  for (int i = 0; i < n; ++i) {
    const GENERAL_NAME* gn = sk_GENERAL_NAME_value(names, i);
    if (!gn || gn->type != GEN_URI || !gn->d.uniformResourceIdentifier) continue;
    ++uris;
    const ASN1_IA5STRING* s = gn->d.uniformResourceIdentifier;
    // SECURITY: copy by ASN.1 length, so an embedded NUL reaches the parser and is refused (CWE-170).
    uri.assign(reinterpret_cast<const char*>(ASN1_STRING_get0_data(s)), p2p_asn1_len(s));
  }
  GENERAL_NAMES_free(names);
  if (uris == 0) return Err(ErrorCode::InvalidArgument, "no URI SAN (expected spiffe://<trust-domain>/peer/<id>)");
  if (uris > 1) return Err(ErrorCode::InvalidArgument, "more than one URI SAN");
  return parse_spiffe_peer_id(uri, config_.trust_domain);
}

// ---- Server side ------------------------------------------------------------------

Status MtlsTransport::adopt_accepted(int fd, SSL_CTX* ctx, const std::string& remote,
                                     int handshake_timeout_ms) {
  sockfd_ = fd;  // owned from here on; close() releases it on every error path
  remote_addr_ = remote;
  is_server_ = true;
  // Share the listener's context; SSL_CTX is reference counted.
  if (SSL_CTX_up_ref(ctx) != 1) {
    close();
    return Err(ErrorCode::InvalidArgument, "SSL_CTX_up_ref failed");
  }
  ctx_ = SslCtxPtr(ctx);

  if (auto s = tune_socket(sockfd_); !s.ok()) {
    close();
    return s;
  }
  // SECURITY: bound the handshake so a client that connects and then stalls
  // cannot hold this thread (CWE-400, slowloris-style exhaustion).
  set_io_timeout(sockfd_, handshake_timeout_ms);

  ssl_ = SslPtr(SSL_new(ctx_.get()));
  if (!ssl_ || SSL_set_fd(ssl_.get(), sockfd_) != 1) {
    close();
    return Err(ErrorCode::InvalidArgument, "SSL_new/SSL_set_fd failed: " + openssl_error_string());
  }
  SSL_set_accept_state(ssl_.get());
  int rc = 0;
  {
    SigpipeGuard no_sigpipe;  // SECURITY: a client that drops mid-handshake must not kill the node
    rc = SSL_do_handshake(ssl_.get());
  }
  if (rc <= 0) {
    (void)SSL_get_error(ssl_.get(), rc);
    const std::string detail = openssl_error_string();
    close();
    // SECURITY: the detail is the OpenSSL reason string only; no key material (CWE-209).
    return Err(ErrorCode::InvalidArgument, "TLS handshake failed: " + detail);
  }
  set_io_timeout(sockfd_, 0);

  // SECURITY: chain result plus expected_peer_id binding (CWE-295, CWE-287).
  if (auto s = verify_peer_certificate(ssl_.get()); !s.ok()) {
    close();
    return s;
  }
  // Data phase is non-blocking; recv()/send() wait with poll() deadlines.
  if (auto s = set_nonblocking(sockfd_); !s.ok()) {
    close();
    return s;
  }
  initialized_ = true;
  return Ok();
}

MtlsListener::~MtlsListener() { close(); }

void MtlsListener::close() {
  if (listen_fd_ >= 0) {
    close_socket(listen_fd_);
    listen_fd_ = -1;
  }
  ctx_.reset();
  port_ = 0;
}

Status MtlsListener::listen(const MtlsTransport::Config& config, const std::string& bind_host,
                            uint16_t port, int backlog) {
  if (listen_fd_ >= 0) return Err(ErrorCode::InvalidArgument, "already listening");
  // SECURITY: a listener without client verification would accept anyone;
  // refuse to start rather than run open (fail closed, CWE-287).
  if (!config.verify_peer || config.ca_cert_path.empty()) {
    return Err(ErrorCode::InvalidArgument, "listener requires verify_peer and ca_cert_path");
  }
  if (config.client_cert_path.empty() || config.client_key_path.empty()) {
    return Err(ErrorCode::InvalidArgument, "certificate and key paths are required");
  }
  if (config.check_crl && config.crl_path.empty()) {
    return Err(ErrorCode::InvalidArgument, "check_crl requires crl_path");
  }
  if (!config.trust_domain.empty() && !valid_trust_domain(config.trust_domain)) {
    return Err(ErrorCode::InvalidArgument, "trust_domain must match [a-z0-9._-]{1,255}");
  }
  if (backlog < 1 || backlog > 1024) {
    return Err(ErrorCode::InvalidArgument, "backlog out of range [1,1024]");
  }

  // Idempotent on OpenSSL 1.1+; kept for parity with MtlsTransport::initialize.
  OPENSSL_init_ssl(0, nullptr);
  auto built = build_ctx(config, /*server=*/true);
  if (!built.ok()) return built.error();
  ctx_ = MtlsTransport::SslCtxPtr(built.value());
  config_ = config;

  sockaddr_in addr{};
  addr.sin_family = AF_INET;
  addr.sin_port = htons(port);
  // SECURITY: IPv4 literal only, no name resolution (allow-list input, CWE-20).
  if (inet_pton(AF_INET, bind_host.c_str(), &addr.sin_addr) != 1) {
    close();
    return Err(ErrorCode::InvalidArgument, "bind_host must be an IPv4 literal");
  }

  if (!ensure_net()) return Err(ErrorCode::InvalidArgument, "WSAStartup failed");
  listen_fd_ = new_tcp_socket();
  if (listen_fd_ < 0) {
    close();
    return Err(ErrorCode::InvalidArgument, "socket() failed");
  }
  // SECURITY: the listening socket never leaks into child processes (CWE-403).
  no_inherit(listen_fd_);
#ifdef _WIN32
  // SECURITY: on Windows SO_REUSEADDR would let another process bind the same port and steal connections
  // (CWE-605); SO_EXCLUSIVEADDRUSE is the safe equivalent of the POSIX behaviour.
  (void)set_int_opt(listen_fd_, SOL_SOCKET, SO_EXCLUSIVEADDRUSE, 1);
#else
  (void)set_int_opt(listen_fd_, SOL_SOCKET, SO_REUSEADDR, 1);
#endif
  if (::bind(to_sock(listen_fd_), reinterpret_cast<sockaddr*>(&addr), sizeof(addr)) != 0 ||
      ::listen(to_sock(listen_fd_), backlog) != 0) {
#ifdef _WIN32
    const std::string why = "socket error " + std::to_string(last_net_error());
#else
    const std::string why = std::strerror(last_net_error());
#endif
    close();
    return Err(ErrorCode::InvalidArgument, "bind/listen failed: " + why);
  }
  sockaddr_in bound{};
  sock_len_t len = sizeof(bound);
  if (getsockname(to_sock(listen_fd_), reinterpret_cast<sockaddr*>(&bound), &len) != 0) {
    close();
    return Err(ErrorCode::InvalidArgument, "getsockname failed");
  }
  port_ = ntohs(bound.sin_port);
  return Ok();
}

Result<std::unique_ptr<MtlsTransport>> MtlsListener::accept(int timeout_ms) {
  if (listen_fd_ < 0 || !ctx_) return Err(ErrorCode::InvalidArgument, "not listening");
  if (timeout_ms <= 0) return Err(ErrorCode::InvalidArgument, "timeout_ms must be > 0");

  const int pr = poll_one(listen_fd_, POLLIN, timeout_ms);
  if (pr == 0) return Err(ErrorCode::Truncated, "accept timed out");
  if (pr < 0) return Err(ErrorCode::InvalidArgument, "poll() failed");

  sockaddr_in peer{};
  sock_len_t len = sizeof(peer);
#ifdef _WIN32
  const int fd = from_sock(::accept(to_sock(listen_fd_), reinterpret_cast<sockaddr*>(&peer), &len));
#else
  const int fd = ::accept(listen_fd_, reinterpret_cast<sockaddr*>(&peer), &len);
#endif
  if (fd < 0) return Err(ErrorCode::InvalidArgument, "accept() failed");
  no_inherit(fd);
#ifdef _WIN32
  // A socket accepted from a listener inherits nothing from WSASocket's flags but its blocking mode; make sure
  // the handshake runs in blocking mode with its SO_RCVTIMEO deadline, as on POSIX.
  (void)set_blocking_mode(fd, false);
#endif

  char ip[INET_ADDRSTRLEN] = {0};
  (void)inet_ntop(AF_INET, &peer.sin_addr, ip, sizeof(ip));
  // Address is for logging/audit only; authorization uses peer_identity().
  const std::string remote = std::string(ip) + ":" + std::to_string(ntohs(peer.sin_port));

  auto conn = std::make_unique<MtlsTransport>();
  conn->config_ = config_;
  if (auto s = conn->adopt_accepted(fd, ctx_.get(), remote, timeout_ms); !s.ok()) {
    return s.error();
  }
  return conn;
}

}  // namespace p2pgpu
