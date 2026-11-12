// TLS tests for the node -> gateway link (src/http.cpp, src/config.cpp).
//
// Purpose: prove https works against a real local TLS server AND fails closed on every
// misconfiguration an attacker could exploit: untrusted CA, wrong pin, wrong hostname,
// missing or untrusted client certificate (mTLS). Also covers the config rules.
//
// Inputs: none. A throw-away PKI is generated in memory with OpenSSL and written to a fresh
// directory under the system temp dir (random name from the node's CSPRNG), removed at the end.
// Servers bind 127.0.0.1 only on an ephemeral port. No key material is checked in.
//
// Security controls under test: CWE-295 (chain), CWE-297 (hostname/IP), CWE-287 + NIST IA-3
// (client certificates), CWE-319 + NIST SC-8 (https), pin semantics shared with the Go/Python nodes.
//
// Built without OpenSSL (-DP2PNODE_TLS=OFF) only the "https/tls.* rejected" test runs.
#include <httplib.h>
#include <filesystem>
#include <fstream>
#include <thread>
#include "../src/p2p.hpp"
#include "test.hpp"

#ifdef CPPHTTPLIB_OPENSSL_SUPPORT
#include <openssl/evp.h>
#include <openssl/pem.h>
#include <openssl/x509.h>
#include <openssl/x509v3.h>
#endif

using namespace p2p;
namespace fs = std::filesystem;

namespace {
const std::string KEY64(64, 'a');
std::string cfg_json(const std::string& url, const std::string& tls_obj) {
  std::string s = R"({"node_name":"n","gateway_url":")" + url + R"(","gateway_id":"g","gateway_public_key_hex":")" + KEY64 + "\"";
  if (!tls_obj.empty()) s += R"(,"tls":)" + tls_obj;
  return s + "}";
}
bool rejects(const std::string& text) {
  try { parse_config(text); } catch (const std::exception&) { return true; }
  return false;
}
}  // namespace

#ifndef CPPHTTPLIB_OPENSSL_SUPPORT
TEST(tls_disabled_build_rejects_https) {
  CHECK(!tls_supported());
  CHECK(rejects(cfg_json("https://127.0.0.1:1", "")));
  CHECK(rejects(cfg_json("http://127.0.0.1:1", R"({"ca_file":"ca.pem"})")));
}
#else

namespace {
// ---- throw-away PKI (P-256 keys, SHA-256 signatures; NIST SP 800-57 / FIPS 186-5 approved) ----
struct Leaf { std::string cert, key; };

bool add_ext(X509* c, X509* iss, int nid, const char* v) {
  X509V3_CTX ctx;
  X509V3_set_ctx_nodb(&ctx);
  X509V3_set_ctx(&ctx, iss, c, nullptr, nullptr, 0);
  X509_EXTENSION* e = X509V3_EXT_conf_nid(nullptr, &ctx, nid, v);
  if (!e) return false;
  bool ok = X509_add_ext(c, e, -1) == 1;
  X509_EXTENSION_free(e);
  return ok;
}

X509* make_cert(const char* cn, EVP_PKEY* key, X509* iss, EVP_PKEY* iss_key, bool ca, const char* san, long serial) {
  X509* c = X509_new();
  X509_set_version(c, 2);
  ASN1_INTEGER_set(X509_get_serialNumber(c), serial);
  X509_gmtime_adj(X509_getm_notBefore(c), -60);
  X509_gmtime_adj(X509_getm_notAfter(c), 24L * 3600L);
  X509_set_pubkey(c, key);
  X509_NAME* n = X509_get_subject_name(c);
  X509_NAME_add_entry_by_txt(n, "CN", MBSTRING_ASC, reinterpret_cast<const unsigned char*>(cn), -1, -1, 0);
  X509_set_issuer_name(c, iss ? X509_get_subject_name(iss) : n);
  X509* i = iss ? iss : c;
  bool ok = add_ext(c, i, NID_basic_constraints, ca ? "critical,CA:TRUE" : "critical,CA:FALSE") &&
            add_ext(c, i, NID_key_usage, ca ? "critical,keyCertSign,cRLSign" : "critical,digitalSignature") &&
            add_ext(c, i, NID_subject_key_identifier, "hash");
  if (ok && !ca) ok = add_ext(c, i, NID_ext_key_usage, "serverAuth,clientAuth");
  if (ok && san && *san) ok = add_ext(c, i, NID_subject_alt_name, san);
  if (ok) ok = X509_sign(c, iss_key ? iss_key : key, EVP_sha256()) > 0;
  if (!ok) { X509_free(c); return nullptr; }
  return c;
}

void write_pem(const std::string& path, X509* c, EVP_PKEY* k) {
  FILE* f = std::fopen(path.c_str(), "w");
  if (!f) throw std::runtime_error("cannot write " + path);
  bool ok = c ? PEM_write_X509(f, c) == 1 : PEM_write_PrivateKey(f, k, nullptr, nullptr, 0, nullptr, nullptr) == 1;
  std::fclose(f);
  if (!ok) throw std::runtime_error("PEM write failed");
}

std::string der_sha256_hex(X509* c) {
  unsigned char md[EVP_MAX_MD_SIZE];
  unsigned int n = 0;
  X509_digest(c, EVP_sha256(), md, &n);
  return hex_encode(md, n);
}

struct Pki {
  fs::path dir;
  std::string ca, rogue_ca, server_pin;
  Leaf server, wrong_host, client, rogue_client;
  Pki() {
    dir = fs::temp_directory_path() / ("p2pnode-tls-" + hex_encode(random_bytes(8)));
    fs::create_directories(dir);
    // SECURITY: owner-only test directory (CWE-377/CWE-732).
    fs::permissions(dir, fs::perms::owner_all, fs::perm_options::replace);
    EVP_PKEY* cak = EVP_EC_gen("P-256");
    EVP_PKEY* rk = EVP_EC_gen("P-256");
    X509* cac = make_cert("p2pnode-test-ca", cak, nullptr, nullptr, true, "", 1);
    X509* rc = make_cert("rogue-ca", rk, nullptr, nullptr, true, "", 1);
    if (!cak || !rk || !cac || !rc) throw std::runtime_error("PKI generation failed");
    ca = (dir / "ca.pem").string();
    rogue_ca = (dir / "rogue-ca.pem").string();
    write_pem(ca, cac, nullptr);
    write_pem(rogue_ca, rc, nullptr);
    auto leaf = [&](const char* name, const char* cn, X509* iss, EVP_PKEY* ik, const char* san, long serial, Leaf& out, std::string* pin) {
      EVP_PKEY* k = EVP_EC_gen("P-256");
      X509* c = k ? make_cert(cn, k, iss, ik, false, san, serial) : nullptr;
      if (!c) throw std::runtime_error("leaf generation failed");
      out.cert = (dir / (std::string(name) + ".pem")).string();
      out.key = (dir / (std::string(name) + ".key")).string();
      write_pem(out.cert, c, nullptr);
      write_pem(out.key, nullptr, k);
      if (pin) *pin = der_sha256_hex(c);
      X509_free(c);
      EVP_PKEY_free(k);
    };
    leaf("server", "gateway", cac, cak, "IP:127.0.0.1,DNS:localhost", 10, server, &server_pin);
    leaf("wrong-host", "gateway", cac, cak, "DNS:other.example", 11, wrong_host, nullptr);
    leaf("client", "node-1", cac, cak, "DNS:node-1", 12, client, nullptr);
    leaf("rogue-client", "node-1", rc, rk, "DNS:node-1", 13, rogue_client, nullptr);
    X509_free(cac);
    X509_free(rc);
    EVP_PKEY_free(cak);
    EVP_PKEY_free(rk);
  }
  ~Pki() {
    std::error_code ec;
    fs::remove_all(dir, ec);
  }
};

Pki& pki() {
  static Pki p;
  return p;
}

// Mock gateway: an httplib SSLServer on 127.0.0.1:<ephemeral>. client_ca non-empty = require mTLS.
struct TlsGateway {
  httplib::SSLServer s;
  std::thread th;
  int port = 0;
  TlsGateway(const Leaf& id, const std::string& client_ca = "")
      : s(id.cert.c_str(), id.key.c_str(), client_ca.empty() ? nullptr : client_ca.c_str()) {
    if (!s.is_valid()) throw std::runtime_error("SSLServer setup failed");
    s.Get("/v1/ping", [](const httplib::Request&, httplib::Response& r) { r.set_content(R"({"ok":true})", "application/json"); });
    port = s.bind_to_any_port("127.0.0.1");
    th = std::thread([this] { s.listen_after_bind(); });
    s.wait_until_ready();
  }
  ~TlsGateway() { s.stop(); if (th.joinable()) th.join(); }
  std::string url(const std::string& host = "127.0.0.1") const { return "https://" + host + ":" + std::to_string(port); }
};

bool ping(const std::string& url, const TlsConfig& t) {
  try {
    HttpClient c(url, 5, t);
    return c.call("GET", "/v1/ping", nullptr).value("ok", false);
  } catch (const std::exception&) {
    return false;
  }
}
TlsConfig with_ca(const std::string& ca) { TlsConfig t; t.ca_file = ca; return t; }
}  // namespace

TEST(tls_https_trusted_ca) {
  TlsGateway gw(pki().server);
  CHECK(tls_supported());
  CHECK(ping(gw.url(), with_ca(pki().ca)));
  CHECK(ping(gw.url("localhost"), with_ca(pki().ca)));  // DNS SAN path
}

TEST(tls_untrusted_ca_rejected) {
  TlsGateway gw(pki().server);
  CHECK(!ping(gw.url(), TlsConfig{}));              // system store does not trust the test CA
  CHECK(!ping(gw.url(), with_ca(pki().rogue_ca)));  // wrong pinned CA
}

TEST(tls_hostname_mismatch_rejected) {
  TlsGateway gw(pki().wrong_host);
  CHECK(!ping(gw.url(), with_ca(pki().ca)));
}

TEST(tls_pin) {
  TlsGateway gw(pki().server);
  TlsConfig t = with_ca(pki().ca);
  t.pin_sha256 = pki().server_pin;
  CHECK(ping(gw.url(), t));
  t.pin_sha256 = std::string(64, '0');
  CHECK(!ping(gw.url(), t));
  // The pin never replaces chain verification: right pin + untrusted CA still fails.
  TlsConfig pin_only;
  pin_only.ca_file = pki().rogue_ca;
  pin_only.pin_sha256 = pki().server_pin;
  CHECK(!ping(gw.url(), pin_only));
}

// NODE-SPEC 10: pin_sha256 may list the current certificate and backups; any listed pin passes, a list without the
// leaf fails. Same cases as the Go node's TestBackupPins.
TEST(tls_backup_pins) {
  TlsGateway gw(pki().server);
  TlsConfig t = with_ca(pki().ca);
  const std::string other(64, '0'), other2(64, '1');
  std::string upper = pki().server_pin;
  for (auto& ch : upper) ch = (char)toupper((unsigned char)ch);
  t.pin_sha256 = other + ", " + upper.substr(0, 2) + ":" + upper.substr(2);  // leaf is the backup, colon form
  CHECK(ping(gw.url(), t));
  t.pin_sha256 = pki().server_pin + "," + other;  // leaf is the current one
  CHECK(ping(gw.url(), t));
  t.pin_sha256 = other + "," + other2;  // leaf not listed
  CHECK(!ping(gw.url(), t));
  t.pin_sha256 = other + ",bad";  // a malformed backup refuses the client, never "no pin"
  CHECK(!ping(gw.url(), t));
}

TEST(tls_client_certificate) {
  TlsGateway gw(pki().server, pki().ca);  // gateway requires a client cert from the test CA
  TlsConfig t = with_ca(pki().ca);
  CHECK(!ping(gw.url(), t));  // no client cert
  t.client_cert_file = pki().client.cert;
  t.client_key_file = pki().client.key;
  CHECK(ping(gw.url(), t));
  t.client_cert_file = pki().rogue_client.cert;
  t.client_key_file = pki().rogue_client.key;
  CHECK(!ping(gw.url(), t));  // client cert from an untrusted CA
}

TEST(tls_missing_file_fails_at_startup) {
  TlsConfig t = with_ca((pki().dir / "missing.pem").string());
  bool threw = false;
  try { HttpClient c("https://127.0.0.1:1", 1, t); } catch (const std::exception&) { threw = true; }
  CHECK(threw);
}

TEST(tls_config_rules) {
  // https accepted; pin normalised from colon/upper-case form.
  std::string colon;
  for (size_t i = 0; i < pki().server_pin.size(); i += 2) {
    if (i) colon += ':';
    colon += (char)toupper((unsigned char)pki().server_pin[i]);
    colon += (char)toupper((unsigned char)pki().server_pin[i + 1]);
  }
  Config c = parse_config(cfg_json("https://gw.example:8443", R"({"pin_sha256":")" + colon + "\"}"));
  CHECK_EQ(c.tls.pin_sha256, pki().server_pin);
  CHECK(rejects(cfg_json("http://gw.example", R"({"ca_file":"ca.pem"})")));          // tls.* on plain http
  CHECK(rejects(cfg_json("https://gw.example", R"({"pin_sha256":"abc"})")));         // short pin
  CHECK(rejects(cfg_json("https://gw.example", R"({"pin_sha256":")" + std::string(64, 'z') + "\"}")));  // not hex
  CHECK(rejects(cfg_json("https://gw.example", R"({"client_key_file":"k.pem"})")));  // key without cert
  CHECK(rejects(cfg_json("https://gw.example", R"("not-an-object")")));
  CHECK(rejects(cfg_json("ftp://gw.example", "")));

  // Relative TLS paths resolve next to the config file, like identity_key_file.
  const fs::path f = pki().dir / "node.json";
  { std::ofstream o(f); o << cfg_json("https://127.0.0.1:1", R"({"ca_file":"ca.pem"})"); }
  Config l = load_config(f.string());
  CHECK_EQ(fs::path(l.tls.ca_file), pki().dir / "ca.pem");
}
#endif
