// HTTP(S) client for the gateway link, over cpp-httplib.
// Inputs: gateway base URL and TLS settings from the operator config (trusted); responses from the gateway (untrusted).
// SECURITY:
//   - Response size cap (CWE-770), connect/read/write timeouts (CWE-400), redirects never followed (CWE-601).
//   - https (OpenSSL builds only): TLS >= 1.2 (httplib minimum; NIST SP 800-52r2), certificate chain AND
//     hostname/IP always verified (CWE-295, CWE-297), optional CA file instead of the system store,
//     optional client certificate for mTLS (NIST IA-3), optional leaf pin compared in constant time
//     (CWE-208). The pin is checked in addition to, never instead of, chain verification.
// Dependency: cpp-httplib 0.18.3 (pinned in CMakeLists.txt) + system OpenSSL >= 3.0.
#include <httplib.h>
#include <fstream>
#include "p2p.hpp"
#ifdef CPPHTTPLIB_OPENSSL_SUPPORT
#include <openssl/crypto.h>
#include <openssl/evp.h>
#include <openssl/x509v3.h>
#endif

namespace p2p {
namespace {
constexpr size_t MAX_RESPONSE = 64u << 20;

#ifdef CPPHTTPLIB_OPENSSL_SUPPORT
// Host part of an https URL ("https://host:port/..." or "https://[v6]:port"), used for the identity check.
std::string url_host(const std::string& base) {
  std::string rest = base.substr(base.find("://") + 3);
  rest = rest.substr(0, rest.find('/'));
  if (!rest.empty() && rest[0] == '[') return rest.substr(1, rest.find(']') - 1);
  return rest.substr(0, rest.find(':'));
}

// Full server verification for one TLS session. httplib replaces its own chain and hostname checks
// with this callback when one is installed, so every check is repeated here explicitly.
bool verify_server(SSL* ssl, const std::string& host, const std::vector<uint8_t>& pin) {
  // SECURITY: chain, validity period and trust anchor (CWE-295).
  if (SSL_get_verify_result(ssl) != X509_V_OK) return false;
  X509* cert = SSL_get1_peer_certificate(ssl);
  if (!cert) return false;
  bool ok = true;
  // SECURITY: the certificate must name the host we dialed; IP literals match IP SANs only (CWE-297).
  unsigned char ipbuf[16];
  const bool is_ip = inet_pton(AF_INET, host.c_str(), ipbuf) == 1 || inet_pton(AF_INET6, host.c_str(), ipbuf) == 1;
  if (is_ip) ok = X509_check_ip_asc(cert, host.c_str(), 0) == 1;
  else ok = X509_check_host(cert, host.c_str(), host.size(), X509_CHECK_FLAG_NO_PARTIAL_WILDCARDS, nullptr) == 1;
  if (ok && !pin.empty()) {
    // SECURITY: pin = SHA-256 over the leaf DER, same definition as the Go/Python nodes;
    // constant-time comparison (CWE-208).
    unsigned char md[EVP_MAX_MD_SIZE];
    unsigned int mdlen = 0;
    ok = X509_digest(cert, EVP_sha256(), md, &mdlen) == 1 && mdlen == pin.size() &&
         CRYPTO_memcmp(md, pin.data(), pin.size()) == 0;
  }
  X509_free(cert);
  return ok;
}

bool readable(const std::string& f) {
  std::ifstream in(f, std::ios::binary);
  return static_cast<bool>(in);
}
#endif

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
  // SECURITY: verification on; never configurable off (no "insecure" flag exists, CWE-295).
  c->enable_server_certificate_verification(true);
  std::vector<uint8_t> pin;
  if (!tls.pin_sha256.empty() && !hex_decode(tls.pin_sha256, pin)) throw std::runtime_error("bad tls.pin_sha256");
  const std::string host = url_host(base);
  c->set_server_certificate_verifier([host, pin](SSL* ssl) { return verify_server(ssl, host, pin); });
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
  std::unique_ptr<httplib::Client> c;
  Impl(const std::string& base, int t, const TlsConfig& tls) : c(make_client(base, tls)) {
    c->set_connection_timeout(t, 0);
    c->set_read_timeout(t, 0);
    c->set_write_timeout(t, 0);
    c->set_keep_alive(false);
    // SECURITY: never follow redirects; a redirect could move signed traffic to another host (CWE-601).
    c->set_follow_location(false);
  }
};

HttpClient::HttpClient(const std::string& base, int t, const TlsConfig& tls) : impl_(new Impl(base, t, tls)) {}
HttpClient::~HttpClient() = default;

static std::string err_text(httplib::Error e) { return httplib::to_string(e); }

json HttpClient::call(const std::string& method, const std::string& path, const json* body, const std::string& bearer) {
  httplib::Headers h;
  if (!bearer.empty()) h.emplace("Authorization", "Bearer " + bearer);
  httplib::Result r(nullptr, httplib::Error::Unknown);
  if (method == "GET") r = impl_->c->Get(path, h);
  else r = impl_->c->Post(path, h, body ? dumps(*body) : "{}", "application/json");
  if (!r) throw HttpErr(0, err_text(r.error()));
  if (r->status < 200 || r->status >= 300) throw HttpErr(r->status, "http status");
  if (r->body.size() > MAX_RESPONSE) throw HttpErr(0, "response too large");
  if (r->body.find_first_not_of(" \t\r\n") == std::string::npos) return json::object();
  json j = json::parse(r->body, nullptr, false);
  if (j.is_discarded()) throw HttpErr(0, "bad json");
  return j;
}

void HttpClient::stream(const std::string& path, const json& body, const std::function<bool(const json&)>& f) {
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
      json j = json::parse(line, nullptr, false);
      if (j.is_discarded()) { bad = true; return false; }
      if (!f(j)) { stopped = true; return false; }
    }
    return true;
  };
  auto r = impl_->c->send(req);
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
