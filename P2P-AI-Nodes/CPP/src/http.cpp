// HTTP(S) client for the gateway link, over cpp-httplib.
// Inputs: gateway base URL and TLS settings from the operator config (trusted); responses from the gateway (untrusted).
// SECURITY:
//   - Response size cap (CWE-770), connect/read/write timeouts (CWE-400), redirects never followed (CWE-601).
//   - https (OpenSSL builds only): TLS >= 1.2 (httplib minimum; NIST SP 800-52r2), certificate chain AND
//     hostname/IP always verified by httplib (CWE-295, CWE-297), optional CA file instead of the system
//     store, optional client certificate for mTLS (NIST IA-3), optional leaf pin compared in constant time
//     (CWE-208). The pin is checked in addition to, never instead of, chain verification.
//   - An abortable stream (the idle eval worker's backend request) over plain http reads in 100 ms slices and gives
//     up once its StreamAbort is set, so stopping idle work never waits for the backend's next byte (NODE-SPEC 3.2,
//     CWE-400). A shutdown() of the socket alone does not wake a blocked read on Windows (seen on the PC test
//     machine 2026-11-12, and noted in cpp-httplib itself). See InterruptibleClient.
// Dependency: cpp-httplib 0.62.0 (single header, SHA-256 pinned in CMakeLists.txt) + system OpenSSL >= 3.0.
#include <httplib.h>
#include <chrono>
#include <fstream>
#include <functional>
#include <memory>
#include <sstream>
#include "p2p.hpp"
#ifdef CPPHTTPLIB_OPENSSL_SUPPORT
#include <openssl/crypto.h>
#endif

namespace p2p {
namespace {
constexpr size_t MAX_RESPONSE = 64u << 20;

#ifdef CPPHTTPLIB_OPENSSL_SUPPORT
// Leaf-certificate pin check, run by httplib right after the handshake.
// Returning NoDecisionMade hands over to httplib's built-in chain AND hostname/IP verification
// (cpp-httplib >= 0.20 semantics), so the pin is enforced in addition to, never instead of,
// normal verification (CWE-295, CWE-297). The digest comparison is constant time (CWE-208).
// SECURITY: runs after httplib's chain and host-name checks and never accepts on its own (NoDecisionMade); the leaf
// must match one of the pins, current or backup (CWE-295), compared in constant time per pin (CWE-208).
httplib::SSLVerifierResponse check_pin(httplib::tls::session_t session, const std::vector<std::vector<uint8_t>>& pins) {
  using R = httplib::SSLVerifierResponse;
  if (pins.empty()) return R::NoDecisionMade;
  httplib::tls::cert_t cert = httplib::tls::get_peer_cert(session);
  if (!cert) return R::CertificateRejected;
  std::vector<unsigned char> der;
  const bool have_der = httplib::tls::get_cert_der(cert, der);
  httplib::tls::free_cert(cert);
  if (!have_der) return R::CertificateRejected;
  // Same pin definition as the Go/Python nodes: SHA-256 over the leaf certificate DER.
  std::vector<uint8_t> got;
  if (!hex_decode(sha256_hex(std::vector<uint8_t>(der.begin(), der.end())), got)) return R::CertificateRejected;
  for (const auto& pin : pins)
    if (got.size() == pin.size() && CRYPTO_memcmp(got.data(), pin.data(), pin.size()) == 0) return R::NoDecisionMade;
  return R::CertificateRejected;
}

bool readable(const std::string& f) {
  std::ifstream in(f, std::ios::binary);
  return static_cast<bool>(in);
}
#endif

// A plain-http client whose reads wait in 100 ms slices and give up once `interrupted` returns true.
// cpp-httplib's own streams support this (Stream::set_read_interrupt, the wait is select_read_interruptible) but its
// Client offers no way to set it, so this overrides the one virtual hook that creates the stream for a request and
// sets the interrupt on it. The body is ClientImpl::process_socket's own (one call); the override is tied to the
// pinned httplib version and fails to compile, rather than misbehave, if that hook changes.
// Security: the interrupt only ends a read early; TLS, timeouts, size caps and the address map are unchanged. With
// https (SSLClient is final) the stream keeps httplib::Client and Client::stop(), which wakes the read on Linux and
// macOS; on a Windows TLS build (off by default) a silent https backend then holds the reader until its read timeout.
class InterruptibleClient final : public httplib::ClientImpl {
 public:
  InterruptibleClient(const std::string& host, int port, std::function<bool()> interrupted)
      : httplib::ClientImpl(host, port), interrupted_(std::move(interrupted)) {}

 private:
  bool process_socket(const Socket& socket, std::chrono::time_point<std::chrono::steady_clock> start_time,
                      std::function<bool(httplib::Stream& strm)> callback) override {
    return httplib::detail::process_client_socket(
        socket.sock, read_timeout_sec_, read_timeout_usec_, write_timeout_sec_, write_timeout_usec_,
        max_timeout_msec_, start_time, [&](httplib::Stream& strm) {
          // SECURITY: every wait for the response (head and body) now looks at the abort flag every 100 ms.
          strm.set_read_interrupt(interrupted_);
          return callback(strm);
        });
  }
  std::function<bool()> interrupted_;
};

std::unique_ptr<httplib::Client> make_client(const std::string& base, const TlsConfig& tls) {
  const bool https = base.rfind("https://", 0) == 0;
  if (!https) return std::make_unique<httplib::Client>(base);
#ifdef CPPHTTPLIB_OPENSSL_SUPPORT
  // Fail at start-up with a clear message rather than on the first request (fail closed).
  for (const std::string* f : {&tls.ca_file, &tls.client_cert_file, &tls.client_key_file})
    if (!f->empty() && !readable(*f)) throw std::runtime_error("cannot read TLS file: " + *f);
  std::unique_ptr<httplib::Client> c;
  if (!tls.client_cert_file.empty()) {
    const std::string& key = tls.client_key_file.empty() ? tls.client_cert_file : tls.client_key_file;
    c = std::make_unique<httplib::Client>(base, tls.client_cert_file, key);
  } else {
    c = std::make_unique<httplib::Client>(base);
  }
  if (!c->is_valid()) throw std::runtime_error("TLS client setup failed (check client_cert_file/client_key_file)");
  if (!tls.ca_file.empty()) c->set_ca_cert_path(tls.ca_file);
  // Normalised again so a TlsConfig built in code gets the same checks as one from node.json.
  std::vector<std::vector<uint8_t>> pins;
  {
    std::stringstream list(normalize_pins(tls.pin_sha256));
    for (std::string one; std::getline(list, one, ',');) {
      std::vector<uint8_t> pin;
      if (!hex_decode(one, pin)) throw std::runtime_error("bad tls.pin_sha256");
      pins.push_back(pin);
    }
  }
  // SECURITY: chain and hostname/IP verification on; there is no option to turn them off (CWE-295/297).
  c->enable_server_certificate_verification(true);
  c->enable_server_hostname_verification(true);
  c->set_session_verifier([pins](httplib::tls::session_t s) { return check_pin(s, pins); });
  return c;
#else
  (void)tls;
  throw std::runtime_error("https gateway_url needs a build with OpenSSL (-DP2PNODE_TLS=ON)");
#endif
}
}  // namespace

bool tls_supported() {
#ifdef CPPHTTPLIB_OPENSSL_SUPPORT
  return true;
#else
  return false;
#endif
}

struct HttpClient::Impl {
  std::string base;
  int timeout, connect_timeout;
  TlsConfig tls;
  AddrPolicy policy;
  OllamaUrl url;                     // parsed base, only when policy.enabled
  std::unique_ptr<httplib::Client> c;  // shared client when no address policy applies
  std::shared_ptr<BackendBreaker> breaker;  // provider-Ollama clients only (src/breaker.cpp); set before first use
  int status_ms = 0;  // > 0: a status-read client (set_status_read), every limit in milliseconds; set before first use
  // SECURITY: while the backend is known to be unreachable, fail at once instead of waiting seconds for a name lookup
  // or a connect that cannot succeed (NIST SC-5, CWE-400).
  void fail_if_down() const {
    if (breaker && breaker->is_open()) throw HttpErr(0, BACKEND_DOWN);
  }
  void no_answer() const { if (breaker) breaker->trip(); }  // lookup, connect or header wait failed
  // A failed acquire(): the name did not resolve (opens the breaker) or the policy refused every address (does not).
  void lookup_failed(const HttpErr& e) const { if (std::string(e.what()) != POLICY_REFUSED) no_answer(); }
  void answered() const { if (breaker) breaker->ok(); }     // any status is an answer from a live backend
  Impl(const std::string& b, int t, const TlsConfig& tl, AddrPolicy p, int ct)
      : base(b), timeout(t), connect_timeout(ct > 0 ? ct : t), tls(tl), policy(p) {
    if (policy.enabled) url = parse_ollama_url(base);
    else c = configured();
  }
  std::unique_ptr<httplib::Client> configured() const {
    auto x = make_client(base, tls);
    if (status_ms > 0) {
      // SECURITY: connect, each read and write, and the whole request all end within status_ms (CWE-400).
      x->set_connection_timeout(status_ms / 1000, (status_ms % 1000) * 1000);
      x->set_read_timeout(status_ms / 1000, (status_ms % 1000) * 1000);
      x->set_write_timeout(status_ms / 1000, (status_ms % 1000) * 1000);
      x->set_max_timeout((time_t)status_ms);
    } else {
      x->set_connection_timeout(connect_timeout, 0);
      x->set_read_timeout(timeout, 0);
      x->set_write_timeout(timeout, 0);
    }
    x->set_keep_alive(false);
    // SECURITY: never follow redirects; a redirect could move signed traffic to another host (CWE-601).
    x->set_follow_location(false);
    return x;
  }
  // Returns the client for one request. With an address policy a fresh client is pinned to an address that
  // passed the policy: SECURITY: resolve + check + connect use the same address (CWE-918, CWE-367); a fresh
  // client per request keeps this thread-safe without mutating a shared client.
  httplib::Client* acquire(std::unique_ptr<httplib::Client>& local) const {
    if (!policy.enabled) return c.get();
    std::string ip;
    try {
      ip = resolve_allowed(url.host, url.port, url.scheme, policy.allow_remote);
    } catch (const std::exception& e) {
      throw HttpErr(0, e.what());
    }
    local = configured();
    local->set_hostname_addr_map({{url.host, ip}});
    return local.get();
  }
  // A fresh InterruptibleClient for one abortable stream, set up like configured() and pinned like acquire() to an
  // address that passed the policy. nullptr when the stream keeps the httplib::Client path: no address policy (the
  // gateway link) or https (see InterruptibleClient).
  std::unique_ptr<InterruptibleClient> interruptible(std::function<bool()> interrupted) const {
    if (!policy.enabled || url.scheme != "http") return nullptr;
    std::string ip;
    try {
      // SECURITY: resolve + check + connect use the same address (CWE-918, CWE-367), as in acquire().
      ip = resolve_allowed(url.host, url.port, url.scheme, policy.allow_remote);
    } catch (const std::exception& e) {
      throw HttpErr(0, e.what());
    }
    auto x = std::make_unique<InterruptibleClient>(url.host, url.port, std::move(interrupted));
    x->set_connection_timeout(connect_timeout, 0);
    x->set_read_timeout(timeout, 0);
    x->set_write_timeout(timeout, 0);
    x->set_keep_alive(false);
    // SECURITY: never follow redirects (CWE-601).
    x->set_follow_location(false);
    x->set_hostname_addr_map({{url.host, ip}});
    return x;
  }
  // One abortable request's own client, never the shared one, so an abort stops only that request. With an address
  // policy it is interruptible() above. Without one (the gateway link) a plain-http base gets an InterruptibleClient,
  // whose reads see the abort within 100 ms on every platform; https, or a base the strict URL grammar does not take,
  // gets a fresh configured() client in `local`, whose stop() wakes the read on Linux and macOS.
  std::unique_ptr<InterruptibleClient> own_client(std::function<bool()> interrupted, std::unique_ptr<httplib::Client>& local) const {
    if (policy.enabled) {
      auto x = interruptible(interrupted);
      if (!x) acquire(local);
      return x;
    }
    OllamaUrl u;
    bool parsed = true;
    try { u = parse_ollama_url(base); } catch (...) { parsed = false; }
    if (!parsed || u.scheme != "http") {
      local = configured();
      return nullptr;
    }
    auto x = std::make_unique<InterruptibleClient>(u.host, u.port, std::move(interrupted));
    x->set_connection_timeout(connect_timeout, 0);
    x->set_read_timeout(timeout, 0);
    x->set_write_timeout(timeout, 0);
    x->set_keep_alive(false);
    // SECURITY: never follow redirects (CWE-601).
    x->set_follow_location(false);
    return x;
  }
};

HttpClient::HttpClient(const std::string& base, int t, const TlsConfig& tls, AddrPolicy policy, int connect_timeout_s)
    : impl_(new Impl(base, t, tls, policy, connect_timeout_s)) {}
HttpClient::~HttpClient() = default;
void HttpClient::set_breaker(std::shared_ptr<BackendBreaker> b) { impl_->breaker = std::move(b); }
void HttpClient::set_status_read(int ms) {
  impl_->status_ms = ms > 0 ? ms : 1;
  if (!impl_->policy.enabled) impl_->c = impl_->configured();  // the shared client takes the new limits too
}

static std::string err_text(httplib::Error e) { return httplib::to_string(e); }

json HttpClient::call(const std::string& method, const std::string& path, const json* body, const std::string& bearer, size_t limit) {
  if (limit == 0 || limit > MAX_RESPONSE) limit = MAX_RESPONSE;
  httplib::Headers h;
  if (!bearer.empty()) h.emplace("Authorization", "Bearer " + bearer);
  httplib::Result r(nullptr, httplib::Error::Unknown);
  std::unique_ptr<httplib::Client> local;
  impl_->fail_if_down();
  httplib::Client* cl = nullptr;
  try {
    cl = impl_->acquire(local);  // resolves the backend name with an address policy: a dead name fails here
  } catch (const HttpErr& e) {
    impl_->lookup_failed(e);
    throw;
  }
  const auto t0 = std::chrono::steady_clock::now();
  if (method == "GET") r = cl->Get(path, h);
  else if (method == "DELETE") r = cl->Delete(path, h, body ? dumps(*body) : "{}", "application/json");
  else r = cl->Post(path, h, body ? dumps(*body) : "{}", "application/json");
  if (!r) {
    // A status read that timed out after the connect: the backend is busy, not gone, so the breaker stays as it is.
    // httplib reports a read past its limit as Timeout (or Read on some paths); Read alone also means "the peer
    // closed early", so it only counts when the full bound had passed. Connect failures are Connection or
    // ConnectionTimeout and still open the breaker (fail closed, NIST SI-17).
    if (impl_->status_ms > 0) {
      auto waited = std::chrono::duration_cast<std::chrono::milliseconds>(std::chrono::steady_clock::now() - t0).count();
      bool timed_out = r.error() == httplib::Error::Timeout ||
                       (r.error() == httplib::Error::Read && waited >= impl_->status_ms * 9 / 10);
      if (timed_out) throw HttpErr(0, READ_TIMEOUT);
    }
    impl_->no_answer();
    throw HttpErr(0, err_text(r.error()));
  }
  impl_->answered();
  if (r->status < 200 || r->status >= 300) throw HttpErr(r->status, "http status");
  if (r->body.size() > limit) throw HttpErr(0, "response too large");
  if (r->body.find_first_not_of(" \t\r\n") == std::string::npos) return json::object();
  json j = json::parse(r->body, nullptr, false);
  if (j.is_discarded()) throw HttpErr(0, "bad json");
  return j;
}

HttpClient::Download HttpClient::download(const std::string& path, const std::vector<std::pair<std::string, std::string>>& headers,
                                          size_t limit, double timeout_s) {
  httplib::Headers h;
  h.emplace("Accept", "application/octet-stream");
  for (const auto& kv : headers) h.emplace(kv.first, kv.second);
  // A fresh client per download, so its own deadline does not change the shared client (thread safety).
  std::unique_ptr<httplib::Client> local;
  httplib::Client* cl = impl_->policy.enabled ? impl_->acquire(local) : (local = impl_->configured()).get();
  cl->set_decompress(false);  // SECURITY: the bytes are hashed as sent; no decompression bomb (CWE-409)
  cl->set_max_timeout((time_t)(timeout_s * 1000));  // SECURITY: whole-request deadline (CWE-400)
  Download d;
  size_t cap = 0;
  bool capped = false;
  auto r = cl->Get(
      path, h,
      [&](const httplib::Response& res) {
        d.status = res.status;
        d.retry_after = res.get_header_value("Retry-After");
        // A refusal's body is not used: at most 64 KiB of it is read.
        cap = res.status == 200 ? limit + 1 : (64u << 10);
        return true;
      },
      [&](const char* p, size_t n) {
        // SECURITY: never more than the caller's limit plus one byte (CWE-770).
        d.body.append(p, std::min(n, cap - d.body.size()));
        if (d.body.size() >= cap) { capped = true; return false; }
        return true;
      });
  if (!r && !capped) throw HttpErr(0, err_text(r.error()));
  if (d.status != 200) d.body.clear();
  return d;
}

void StreamAbort::abort() {
  std::lock_guard<std::mutex> g(mu_);
  aborted_ = true;
  // httplib's Client::stop() is its documented way to end a request from another thread: it shuts the socket down,
  // so a blocked read returns at once. Before the request is in flight it only drops an idle connection; the flag,
  // checked before the request is sent and on every chunk, and the caller's repeated abort() cover that window.
  if (stop_) stop_();
}
bool StreamAbort::aborted() const {
  std::lock_guard<std::mutex> g(mu_);
  return aborted_;
}

// Security: the answer is size-capped (CWE-400); TLS verification and the pin are those of every gateway request
// (CWE-295); the token goes only in the Authorization header. An abort registered before the request starts ends it
// before anything is sent, one during it stops this request's own client (never a shared one).
json HttpClient::call_abortable(const std::string& path, const json& body, const std::string& bearer, StreamAbort& ab,
                                size_t limit) {
  if (limit == 0 || limit > MAX_RESPONSE) limit = MAX_RESPONSE;
  httplib::Request req;
  req.method = "POST";
  req.path = path;
  req.set_header("Content-Type", "application/json");
  if (!bearer.empty()) req.set_header("Authorization", "Bearer " + bearer);
  req.body = dumps(body);
  int status = 0;
  std::string buf;
  bool big = false;
  req.response_handler = [&](const httplib::Response& r) { status = r.status; return true; };
  req.content_receiver = [&](const char* d, size_t n, uint64_t, uint64_t) {
    if (ab.aborted()) return false;
    if (buf.size() + n > limit) { big = true; return false; }
    buf.append(d, n);
    return true;
  };
  std::unique_ptr<httplib::Client> local;
  std::unique_ptr<InterruptibleClient> own = impl_->own_client([&ab] { return ab.aborted(); }, local);
  httplib::Client* cl = own ? nullptr : local.get();
  {
    std::lock_guard<std::mutex> g(ab.mu_);
    if (ab.aborted_) throw HttpErr(0, "aborted");
    if (own) {
      InterruptibleClient* o = own.get();
      ab.stop_ = [o] { o->stop(); };
    } else {
      ab.stop_ = [cl] { cl->stop(); };
    }
  }
  auto r = own ? own->send(req) : cl->send(req);
  {
    // Unregistered before the client is destroyed, so a late abort() never calls a dead client.
    std::lock_guard<std::mutex> g(ab.mu_);
    ab.stop_ = nullptr;
    if (ab.aborted_) throw HttpErr(0, "aborted");
  }
  if (big) throw HttpErr(0, "response too large");
  if (!r) throw HttpErr(0, err_text(r.error()));
  if (status < 200 || status >= 300) throw HttpErr(status, "http status");
  if (buf.find_first_not_of(" \t\r\n") == std::string::npos) return json::object();
  json j = json::parse(buf, nullptr, false);
  if (j.is_discarded()) throw HttpErr(0, "bad json");
  return j;
}

void HttpClient::stream(const std::string& path, const json& body, const std::function<bool(const json&)>& f, StreamAbort* ab) {
  httplib::Request req;
  req.method = "POST";
  req.path = path;
  req.set_header("Content-Type", "application/json");
  req.body = dumps(body);
  int status = 0;
  std::string buf;
  size_t total = 0;
  bool stopped = false, bad = false;
  req.response_handler = [&](const httplib::Response& r) { status = r.status; return true; };
  req.content_receiver = [&](const char* d, size_t n, uint64_t, uint64_t) {
    if (status < 200 || status >= 300) return true;
    total += n;
    if (total > MAX_RESPONSE) { bad = true; return false; }
    buf.append(d, n);
    size_t p;
    while ((p = buf.find('\n')) != std::string::npos) {
      std::string line = buf.substr(0, p);
      buf.erase(0, p + 1);
      if (line.find_first_not_of(" \t\r") == std::string::npos) continue;
      // After abort() no further line reaches f, not even the rest of a chunk already read; returning false ends
      // the request, which is reported as aborted below.
      if (ab && ab->aborted()) return false;
      json j = json::parse(line, nullptr, false);
      if (j.is_discarded()) { bad = true; return false; }
      if (!f(j)) { stopped = true; return false; }
    }
    return true;
  };
  std::unique_ptr<httplib::Client> local;
  std::unique_ptr<InterruptibleClient> own;
  httplib::Client* cl = nullptr;
  impl_->fail_if_down();
  try {
    // An abortable plain-http stream gets a client whose reads see ab->aborted() within 100 ms on every platform.
    if (ab) own = impl_->interruptible([ab] { return ab->aborted(); });
    if (!own) cl = impl_->acquire(local);
  } catch (const HttpErr& e) {
    impl_->lookup_failed(e);
    throw;
  }
  if (ab) {
    // Registers this request's client with the abort handle. With an address policy (every Ollama client) the client
    // is this request's own, so stopping it touches no other request. stop() also shuts the socket down, which
    // wakes the read at once where the platform allows it and tells the backend to stop generating.
    std::lock_guard<std::mutex> g(ab->mu_);
    if (ab->aborted_) throw HttpErr(0, "aborted");
    if (own) {
      InterruptibleClient* o = own.get();
      ab->stop_ = [o] { o->stop(); };
    } else {
      ab->stop_ = [cl] { cl->stop(); };
    }
  }
  auto r = own ? own->send(req) : cl->send(req);
  if (ab) {
    // Unregistered before `local` (the client) is destroyed, so a late abort() never calls a dead client.
    std::lock_guard<std::mutex> g(ab->mu_);
    ab->stop_ = nullptr;
    if (ab->aborted_) throw HttpErr(0, "aborted");  // stopped by the node itself: says nothing about the backend
  }
  // status is set once the response headers arrived: an answer, whatever came after. None at all opens the breaker.
  if (status != 0) impl_->answered();
  else if (!r) impl_->no_answer();
  if (stopped) return;
  if (bad) throw HttpErr(0, "bad stream");
  if (!r) throw HttpErr(0, err_text(r.error()));
  if (status < 200 || status >= 300) throw HttpErr(status, "http status");
  if (buf.find_first_not_of(" \t\r\n") != std::string::npos) {
    json j = json::parse(buf, nullptr, false);
    if (!j.is_discarded()) f(j);
  }
}
}  // namespace p2p
