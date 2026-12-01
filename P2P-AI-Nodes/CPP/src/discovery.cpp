// Gateway discovery, suggest mode (NODE-SPEC 3.5, docs/features/node-discovery.md, ADR-021).
// Purpose: fetch signed gateway advertisements from the operator's directories, verify them, filter, probe each
//   gateway's latency (timed by this node) and return a ranked list. It never connects to a gateway for work and
//   never changes the config: discovery gives no trust.
// Format source of truth: decentralized/protocol (TypeScript), checked by the shared vectors test.
// Trust boundaries: directory and gateway answers are untrusted input.
// Security controls: signature before time (CWE-347); strict JSON: no duplicate keys, no floats, depth cap
//   (CWE-694); https-only public hosts, and the address is resolved here, checked, and the connection is pinned to
//   that address (DNS rebinding, CWE-918); no redirects; size and time caps (CWE-770); TLS chain and host
//   verification on (CWE-295). Dependencies: Monocypher (Ed25519), cpp-httplib + OpenSSL, nlohmann/json.
#include <tuple>
#include <httplib.h>
#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
#else
#include <arpa/inet.h>
#include <netdb.h>
#include <sys/socket.h>
#endif
#include <algorithm>
#include <chrono>
#include <cmath>
#include <cstdlib>
#include <map>
#include <mutex>
#include <random>
#include <set>
#include "p2p.hpp"

namespace p2p {
namespace {
constexpr size_t MAX_DIRS = 8, MAX_ADVERTS = 500, MAX_LIST_BYTES = 2u << 20, PROBE_MAX_BYTES = 2048, AD_MAX_BYTES = 4096;
constexpr int64_t AD_MAX_LIFETIME = 86400, AD_MAX_SKEW = 120;
constexpr double SWITCH_MIN_GAIN_MS = 20.0, SWITCH_MIN_GAIN_PCT = 0.25;
const char* const FIELDS[] = {"v", "gateway_id", "public_key", "endpoints", "seq", "issued_at", "expires_at", "node_gateway_id",
                              "node_public_key", "enrollment", "offers_public", "hub_url", "hub_public_key", "summary", "terms_url",
                              "contact", "reach", "client_access", "offers", "tls_pin_sha256", "role", "open_slots", "sig"};
// ADR-026 (2026-11-16): an endpoint host <gateway_id>.reach.p2p-ai.invalid means "reach this gateway through a relay".
const std::string REACH_SUFFIX = ".reach.p2p-ai.invalid";

bool hex64(const std::string& s) {
  if (s.size() != 64) return false;
  for (char c : s) if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'))) return false;
  return true;
}
bool node_id_ok(const std::string& s) {
  if (s.empty() || s.size() > 64) return false;
  for (unsigned char c : s) if (!(isalnum(c) || c == '.' || c == '_' || c == '-')) return false;
  return true;
}
bool plain_text(const json& m, const char* k, size_t max, std::string& out) {
  auto it = m.find(k);
  if (it == m.end() || !it->is_string()) return false;
  out = it->get<std::string>();
  if (out.size() > max) return false;
  for (unsigned char c : out) if (c < 0x20 || c == 0x7f) return false;
  return true;
}
bool whole_int(const json& m, const char* k, int64_t& out) {
  auto it = m.find(k);
  if (it == m.end() || !it->is_number_integer() || it->is_number_float()) return false;
  out = it->get<int64_t>();
  return out >= 0;
}
// Canonical base64 of exactly n bytes: re-encoding must give the same text.
bool b64n(const std::string& s, size_t n, std::vector<uint8_t>& out) {
  return base64_decode(s, out) && out.size() == n && base64_encode(out) == s;
}
void canon_string(const std::string& s, std::string& o) {
  o += '"';
  for (unsigned char c : s) {
    switch (c) {
      case '"': o += "\\\""; break;
      case '\\': o += "\\\\"; break;
      case '\b': o += "\\b"; break;
      case '\f': o += "\\f"; break;
      case '\n': o += "\\n"; break;
      case '\r': o += "\\r"; break;
      case '\t': o += "\\t"; break;
      default:
        if (c < 0x20) { char buf[8]; snprintf(buf, sizeof buf, "\\u%04x", c); o += buf; }
        else o += (char)c;
    }
  }
  o += '"';
}
// SECURITY: nlohmann keeps the last duplicate key, a signature-confusion vector (CWE-694), so the text is scanned.
bool has_duplicate_keys(const std::string& t) {
  std::vector<std::vector<std::string>*> stack;  // nullptr = array
  std::vector<std::vector<std::string>> store;
  store.reserve(t.size() / 2 + 1);
  bool expect_key = false;
  size_t i = 0;
  while (i < t.size()) {
    char c = t[i];
    if (c == '{') { store.emplace_back(); stack.push_back(&store.back()); expect_key = true; i++; }
    else if (c == '[') { stack.push_back(nullptr); expect_key = false; i++; }
    else if (c == '}' || c == ']') { if (!stack.empty()) stack.pop_back(); expect_key = false; i++; }
    else if (c == ',') { expect_key = !stack.empty() && stack.back() != nullptr; i++; }
    else if (c == '"') {
      size_t start = i++;
      while (i < t.size() && t[i] != '"') { if (t[i] == '\\') i++; i++; }
      i++;
      if (expect_key && !stack.empty() && stack.back()) {
        json k = json::parse(t.substr(start, std::min(i, t.size()) - start), nullptr, false);
        std::string key = k.is_string() ? k.get<std::string>() : "";
        auto& set = *stack.back();
        if (std::find(set.begin(), set.end(), key) != set.end()) return true;
        set.push_back(key);
        expect_key = false;
      }
    } else i++;
  }
  return false;
}
}  // namespace

std::string canon_json(const json& v, int depth) {
  if (depth > 6) throw std::runtime_error("too deep");
  if (v.is_null()) return "null";
  if (v.is_boolean()) return v.get<bool>() ? "true" : "false";
  if (v.is_number()) {
    if (!v.is_number_integer()) throw std::runtime_error("only safe integers are allowed");
    int64_t n = v.get<int64_t>();
    if (n > (1LL << 53) || n < -(1LL << 53)) throw std::runtime_error("only safe integers are allowed");
    return std::to_string(n);
  }
  std::string o;
  if (v.is_string()) { canon_string(v.get<std::string>(), o); return o; }
  if (v.is_array()) {
    o = "[";
    bool first = true;
    for (auto& e : v) { if (!first) o += ','; first = false; o += canon_json(e, depth + 1); }
    return o + "]";
  }
  if (v.is_object()) {
    // nlohmann::json objects iterate in key byte order (std::map), which is the canonical order.
    o = "{";
    bool first = true;
    for (auto it = v.begin(); it != v.end(); ++it) {
      if (!first) o += ',';
      first = false;
      canon_string(it.key(), o);
      o += ':';
      o += canon_json(it.value(), depth + 1);
    }
    return o + "}";
  }
  throw std::runtime_error("unsupported type");
}

json parse_strict(const std::string& text) {
  if (has_duplicate_keys(text)) throw std::runtime_error("duplicate key");
  json v = json::parse(text, nullptr, false);
  if (v.is_discarded()) throw std::runtime_error("bad json");
  canon_json(v);  // rejects floats, big integers and excess depth
  return v;
}

bool private_ipv4(const std::string& ip) {
  unsigned a, b, c, d;
  char tail;
  if (sscanf(ip.c_str(), "%u.%u.%u.%u%c", &a, &b, &c, &d, &tail) != 4 || a > 255 || b > 255 || c > 255 || d > 255) return true;
  return a == 0 || a == 10 || a == 127 || (a == 100 && (b & 0xc0) == 64) || (a == 169 && b == 254) || (a == 172 && (b & 0xf0) == 16) ||
         (a == 192 && b == 0 && c == 0) || (a == 192 && b == 168) || (a == 198 && (b & 0xfe) == 18) || a >= 224;
}

bool valid_ad_url(const std::string& raw, bool allow_private) {
  if (raw.empty() || raw.size() > 256 || raw.find_first_of(" \t\r\n") != std::string::npos) return false;
  const std::string pre = "https://";
  if (raw.compare(0, pre.size(), pre) != 0 || raw.find('[') != std::string::npos) return false;
  std::string rest = raw.substr(pre.size());
  size_t end = rest.find_first_of("/?#");
  std::string auth = rest.substr(0, end), tail = end == std::string::npos ? "" : rest.substr(end);
  if (auth.empty() || auth.find('@') != std::string::npos || tail.find('#') != std::string::npos) return false;
  std::string host = auth;
  size_t colon = auth.rfind(':');
  if (colon != std::string::npos) {
    host = auth.substr(0, colon);
    std::string port = auth.substr(colon + 1);
    if (port.empty() || port.size() > 5 || port.find_first_not_of("0123456789") != std::string::npos || std::stoi(port) > 65535) return false;
  }
  if (host.empty()) return false;
  if (allow_private) return true;
  for (auto& ch : host) ch = (char)tolower((unsigned char)ch);
  auto ends = [&](const std::string& s) { return host.size() >= s.size() && host.compare(host.size() - s.size(), s.size(), s) == 0; };
  if (host == "localhost" || ends(".localhost") || ends(".local") || ends(".internal")) return false;
  if (host.find_first_not_of("0123456789.") == std::string::npos) {
    unsigned a, b, c, d;
    char t;
    if (sscanf(host.c_str(), "%u.%u.%u.%u%c", &a, &b, &c, &d, &t) != 4) return false;  // decimal, octal or short forms
    return !private_ipv4(host);
  }
  return true;
}

// Lower-case host of a scheme://host[:port]/... URL, or "" when there is none (IPv6 literals give "").
static std::string url_host(const std::string& raw) {
  size_t p = raw.find("://");
  if (p == std::string::npos || raw.find('[') != std::string::npos) return "";
  std::string rest = raw.substr(p + 3);
  std::string auth = rest.substr(0, rest.find_first_of("/?#"));
  if (auth.find('@') != std::string::npos) return "";
  std::string host = auth.substr(0, auth.rfind(':') == std::string::npos ? auth.size() : auth.rfind(':'));
  for (auto& ch : host) ch = (char)tolower((unsigned char)ch);
  return host;
}

// True when the URL's host is a relay name of any gateway id.
static bool is_reach_host(const std::string& raw) {
  std::string h = url_host(raw);
  return h.size() >= REACH_SUFFIX.size() && h.compare(h.size() - REACH_SUFFIX.size(), REACH_SUFFIX.size(), REACH_SUFFIX) == 0;
}

// A normal public https URL, or (only with relays listed) an https URL whose host is this advert's relay name.
// SECURITY: a relay name of another gateway id, or any relay name without relays, is refused (CWE-345, CWE-601).
static bool ad_endpoint(const std::string& raw, bool allow_private, const std::string& gateway_id, bool has_reach) {
  if (!is_reach_host(raw)) return valid_ad_url(raw, allow_private);
  return has_reach && valid_ad_url(raw, true) && url_host(raw) == gateway_id + REACH_SUFFIX;
}

// The optional client_access object (ADR-028 client side, 2026-11-17; decentralized/protocol/src/advert.ts is the
// reference): exactly its seven keys, mode key|signup, public https URLs that are never relay names (signup_url ""
// exactly for key, terms_url "" or set), 1-3 distinct known features, a boolean logs_prompts and retention_days
// 0-3650 (0 when prompts are not logged). SECURITY: no private targets or relay names (CWE-918); closed sets (CWE-20).
static bool ad_client(const json& c, bool allow_private) {
  static const std::vector<std::string> keys = {"mode", "api_url", "signup_url", "features", "terms_url", "logs_prompts", "retention_days"};
  static const std::vector<std::string> feats = {"chat", "openai_api", "agent_runs"};
  if (!c.is_object() || c.size() != keys.size()) return false;
  for (const auto& k : keys)
    if (!c.contains(k)) return false;
  for (const char* k : {"mode", "api_url", "signup_url", "terms_url"})
    if (!c[k].is_string()) return false;
  auto url = [&](const std::string& u) { return !u.empty() && u.size() <= 256 && !is_reach_host(u) && valid_ad_url(u, allow_private); };
  std::string mode = c["mode"], api = c["api_url"], signup = c["signup_url"], terms = c["terms_url"];
  bool mode_ok = (mode == "key" && signup.empty()) || (mode == "signup" && url(signup));
  if (!mode_ok || !url(api) || (!terms.empty() && !url(terms))) return false;
  const json& f = c["features"];
  if (!f.is_array() || f.empty() || f.size() > feats.size()) return false;
  std::vector<std::string> seen;
  for (const auto& e : f) {
    if (!e.is_string()) return false;
    std::string x = e;
    if (std::find(feats.begin(), feats.end(), x) == feats.end() || std::find(seen.begin(), seen.end(), x) != seen.end()) return false;
    seen.push_back(x);
  }
  if (!c["logs_prompts"].is_boolean() || !c["retention_days"].is_number_integer()) return false;
  bool logs = c["logs_prompts"];
  int64_t days = c["retention_days"].get<int64_t>();
  return days >= 0 && days <= 3650 && (logs || days == 0);
}

// The optional reach object: exactly relays (1-4) and rendezvous (0-4), public https URLs, no duplicates, no relay names.
static bool ad_reach(const json& r, bool allow_private, Advert& a) {
  if (!r.is_object() || r.size() != 2 || !r.contains("relays") || !r.contains("rendezvous")) return false;
  for (auto& [k, lo, dst] : std::vector<std::tuple<const char*, size_t, std::vector<std::string>*>>{{"relays", 1, &a.relays}, {"rendezvous", 0, &a.rendezvous}}) {
    const json& arr = r[k];
    if (!arr.is_array() || arr.size() < lo || arr.size() > 4) return false;
    for (auto& e : arr) {
      if (!e.is_string()) return false;
      std::string u = e.get<std::string>();
      if (is_reach_host(u) || !valid_ad_url(u, allow_private)) return false;
      for (auto& seen : *dst) if (seen == u) return false;  // duplicates refused
      dst->push_back(u);
    }
  }
  return true;
}

std::string verify_advert(const std::string& text, int64_t now, bool allow_private, Advert& adv) {
  if (text.size() > AD_MAX_BYTES) return "too_large";
  json m;
  try { m = parse_strict(text); } catch (const std::exception&) { return "bad_json"; }
  if (!m.is_object()) return "bad_json";
  for (auto it = m.begin(); it != m.end(); ++it) {
    bool known = false;
    for (const char* f : FIELDS) if (it.key() == f) known = true;
    if (!known) return "bad_shape";
  }
  int64_t v = 0, issued = 0, expires = 0;
  if (!whole_int(m, "v", v) || v != 1) return "bad_shape";
  if (!m.contains("endpoints") || !m["endpoints"].is_object() || m["endpoints"].size() != 3 || !m.contains("summary") || !m["summary"].is_object()) return "bad_shape";
  json ep = m["endpoints"], sm = m["summary"];
  Advert a;
  bool has_reach = m.contains("reach");
  if (has_reach && !ad_reach(m["reach"], allow_private, a)) return "bad_shape";
  if (m.contains("client_access")) {
    if (!ad_client(m["client_access"], allow_private)) return "bad_shape";
    a.client_access = true;
  }
  if (m.contains("offers")) {
    // SECURITY: {"sandbox": bool} plus optional sandbox_os (decentralized/protocol/src/advert.ts checkOffers,
    // ADR-039 M0, CWE-20); a hint only.
    const json& o = m["offers"];
    if (!o.is_object() || o.empty() || o.size() > 2 || !o.contains("sandbox") || !o["sandbox"].is_boolean()) return "bad_shape";
    const bool sb = o["sandbox"].get<bool>();
    if (o.size() == 2) {
      if (!o.contains("sandbox_os") || !sb) return "bad_shape";
      const json& so = o["sandbox_os"];
      if (!so.is_array() || so.empty() || so.size() > 4) return "bad_shape";
      std::set<std::string> seen;
      for (const auto& e : so) {
        if (!e.is_string()) return "bad_shape";
        const std::string x = e.get<std::string>();
        if ((x != "linux" && x != "windows" && x != "mac" && x != "universal") || !seen.insert(x).second) return "bad_shape";
      }
    }
    a.offers_sandbox = sb;
  }
  // ADR-039 M0 (minimal compat, ADR-034 deprecated node): role "gateway" is accepted; a dev-orchestrator record and any
  // open_slots are refused, so this node never joins one.
  if (m.contains("open_slots")) return "bad_shape";
  if (m.contains("role") && (!m["role"].is_string() || m["role"].get<std::string>() != "gateway")) return "bad_shape";
  if (m.contains("tls_pin_sha256")) {
    // SECURITY: exactly 64 lowercase hex (ADR-037 P4, advert.ts, CWE-20). Accepted so pinned adverts still parse;
    // this deprecated node does not pin with it (ADR-034).
    const json& p = m["tls_pin_sha256"];
    if (!p.is_string()) return "bad_shape";
    const std::string& ps = p.get_ref<const std::string&>();
    if (ps.size() != 64) return "bad_shape";
    for (char c : ps)
      if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'))) return "bad_shape";
  }
  std::string claimed_id = m.contains("gateway_id") && m["gateway_id"].is_string() ? m["gateway_id"].get<std::string>() : "";  // checked against the key below
  for (auto& [k, dst] : std::vector<std::pair<const char*, std::string*>>{{"api", &a.api}, {"attach", &a.attach}, {"probe", &a.probe}}) {
    if (!ep.contains(k) || !ep[k].is_string() || !ad_endpoint(ep[k].get<std::string>(), allow_private, claimed_id, has_reach)) return "bad_endpoint";
    *dst = ep[k].get<std::string>();
  }
  if (!whole_int(m, "seq", a.seq) || !whole_int(m, "issued_at", issued) || !whole_int(m, "expires_at", expires)) return "bad_shape";
  if (expires <= issued || expires - issued > AD_MAX_LIFETIME) return "bad_time";
  if (!plain_text(m, "enrollment", 16, a.enrollment) || (a.enrollment != "closed" && a.enrollment != "approval" && a.enrollment != "open")) return "bad_enrollment";
  if (!plain_text(m, "node_gateway_id", 64, a.node_gateway_id) || !node_id_ok(a.node_gateway_id)) return "bad_shape";
  if (!plain_text(m, "node_public_key", 64, a.node_public_key) || !hex64(a.node_public_key)) return "bad_shape";
  if (!m.contains("offers_public") || !m["offers_public"].is_boolean()) return "bad_shape";
  if (!plain_text(m, "hub_url", 256, a.hub_url) || !plain_text(m, "hub_public_key", 64, a.hub_public_key) || a.hub_url.empty() != a.hub_public_key.empty()) return "bad_shape";
  if (!a.hub_url.empty() && (!valid_ad_url(a.hub_url, allow_private) || is_reach_host(a.hub_url) || !hex64(a.hub_public_key))) return "bad_shape";
  if (!sm.contains("models") || !sm["models"].is_array() || sm["models"].size() > 64) return "bad_shape";
  for (auto& e : sm["models"]) {
    if (!e.is_string() || e.get<std::string>().size() > 128) return "bad_shape";
    a.models.push_back(e.get<std::string>());
  }
  if (!sm.contains("nodes") || !sm["nodes"].is_object()) return "bad_shape";
  for (const char* k : {"private", "trusted", "public"}) { int64_t n; if (!whole_int(sm["nodes"], k, n)) return "bad_shape"; }
  if (!plain_text(sm, "region", 32, a.region) || !plain_text(m, "terms_url", 256, a.terms_url)) return "bad_shape";
  std::string contact;
  if (!plain_text(m, "contact", 128, contact)) return "bad_shape";
  if (!a.terms_url.empty() && (!valid_ad_url(a.terms_url, allow_private) || is_reach_host(a.terms_url))) return "bad_shape";
  a.public_key = m.value("public_key", std::string());
  if (!b64n(a.public_key, 32, a.key)) return "bad_key";
  a.gateway_id = m.value("gateway_id", std::string());
  if (a.gateway_id != sha256_hex(a.key).substr(0, 40)) return "bad_id";
  std::vector<uint8_t> sig;
  bool sig_ok = m.contains("sig") && m["sig"].is_string() && b64n(m["sig"].get<std::string>(), 64, sig);
  m.erase("sig");
  std::string body;
  try { body = canon_json(m); } catch (const std::exception&) { return "bad_signature"; }
  std::string msg = "P2PAD-V1\n" + body;
  if (!sig_ok || !verify_signature(a.key, std::vector<uint8_t>(msg.begin(), msg.end()), sig)) return "bad_signature";
  if (now + AD_MAX_SKEW < issued) return "bad_time";
  if (now >= expires) return "expired";
  adv = a;
  return "";
}

bool verify_probe_reply(const std::string& body, const std::string& nonce, const Advert& a, int64_t now) {
  json m;
  try { m = parse_strict(body); } catch (const std::exception&) { return false; }
  int64_t ts = 0;
  if (!m.is_object() || !whole_int(m, "ts", ts) || m.value("nonce", std::string()) != nonce || m.value("gateway_id", std::string()) != a.gateway_id) return false;
  if (std::llabs(ts - now) > AD_MAX_SKEW) return false;
  std::vector<uint8_t> sig;
  if (!m.contains("sig") || !m["sig"].is_string() || !b64n(m["sig"].get<std::string>(), 64, sig)) return false;
  std::string msg = "P2PPROBE-V1\n" + nonce + "\n" + std::to_string(ts) + "\n" + a.gateway_id;
  return verify_signature(a.key, std::vector<uint8_t>(msg.begin(), msg.end()), sig);
}

void validate_discovery(const Config& c) {
  if (c.discovery == "off") return;
  if (c.discovery != "suggest" && c.discovery != "auto") throw std::runtime_error("discovery must be off, suggest or auto");
  if (c.discovery_directories.empty() || c.discovery_directories.size() > MAX_DIRS) throw std::runtime_error("discovery_directories must list 1-8 https URLs");
  for (auto& d : c.discovery_directories)
    if (!valid_ad_url(d, false)) throw std::runtime_error("discovery_directories entries must be public https URLs");
  if (c.discovery_probes < 1 || c.discovery_probes > 10) throw std::runtime_error("discovery_probes must be 1-10");
  for (auto* l : {&c.discovery_denylist, &c.discovery_allow_regions})
    for (auto& x : *l)
      if (x.empty() || x.size() > 64 || x.find_first_of(std::string("\0\r\n\t", 4)) != std::string::npos)
        throw std::runtime_error("discovery_denylist and discovery_allow_regions entries must be short single-line text");
}

Fetch real_fetch(bool allow_private) {
  return [allow_private](const std::string& url, size_t max, std::string& body) {
    // Split scheme://host[:port]/path and resolve the host ourselves.
    std::string rest = url.substr(8);
    size_t slash = rest.find('/');
    std::string auth = rest.substr(0, slash), path = slash == std::string::npos ? "/" : rest.substr(slash);
    std::string host = auth, port = "443";
    size_t colon = auth.rfind(':');
    if (colon != std::string::npos) { host = auth.substr(0, colon); port = auth.substr(colon + 1); }
    struct addrinfo hints {}, *res = nullptr;
    hints.ai_family = AF_INET;  // IPv4 only: IPv6 literals and answers are refused (fail closed)
    hints.ai_socktype = SOCK_STREAM;
    if (getaddrinfo(host.c_str(), port.c_str(), &hints, &res) != 0 || !res) return false;
    std::string ip;
    for (auto* p = res; p; p = p->ai_next) {
      char buf[INET_ADDRSTRLEN];
      inet_ntop(AF_INET, &((sockaddr_in*)p->ai_addr)->sin_addr, buf, sizeof buf);
      // SECURITY: the checked address is the one the connection uses (CWE-918, CWE-367).
      if (allow_private || !private_ipv4(buf)) { ip = buf; break; }
    }
    freeaddrinfo(res);
    if (ip.empty()) return false;
    httplib::Client cli("https://" + auth);
    cli.set_hostname_addr_map({{host, ip}});
    cli.set_connection_timeout(5, 0);
    cli.set_read_timeout(10, 0);
    cli.set_follow_location(false);  // SECURITY: never follow redirects (CWE-601)
    cli.set_keep_alive(false);
    body.clear();
    bool too_big = false;
    auto r = cli.Get(path, httplib::Headers{{"User-Agent", "p2pnode-discovery/1"}},
                     [&](const char* d, size_t n) { if (body.size() + n > max) { too_big = true; return false; } body.append(d, n); return true; });
    return r && !too_big && r->status == 200;
  };
}

namespace {
bool probe_median(const Advert& a, int n, int64_t now, const Fetch& fetch, double& out) {
  std::vector<double> rtts;
  std::random_device rd;
  for (int i = 0; i < n; i++) {
    uint8_t nb[16];
    for (auto& b : nb) b = (uint8_t)rd();
    std::string nonce = hex_encode(nb, 16), body;
    auto t0 = std::chrono::steady_clock::now();
    bool ok = fetch(a.probe + "?nonce=" + nonce, PROBE_MAX_BYTES, body);
    double rtt = std::chrono::duration<double, std::milli>(std::chrono::steady_clock::now() - t0).count();
    while (!body.empty() && (body.back() == '\n' || body.back() == ' ')) body.pop_back();
    if (!ok || !verify_probe_reply(body, nonce, a, now)) return false;
    rtts.push_back(rtt);
  }
  std::sort(rtts.begin(), rtts.end());
  out = rtts[rtts.size() / 2];
  return true;
}
}  // namespace

json discover(const Config& cfg, int64_t now, const Fetch& fetch) {
  json rejected = json::object();
  if (cfg.discovery != "suggest" && cfg.discovery != "auto") { rejected["discovery"] = "off"; return {{"gateways", json::array()}, {"rejected", rejected}}; }
  std::map<std::string, Advert> best;
  for (auto d : cfg.discovery_directories) {
    std::string url = d;
    while (!url.empty() && url.back() == '/') url.pop_back();
    std::string body;
    json list = json::object();
    if (!fetch(url + "/v1/adverts", MAX_LIST_BYTES, body) || (list = json::parse(body, nullptr, false)).is_discarded() || !list.is_object() ||
        !list.contains("adverts") || !list["adverts"].is_array()) {
      rejected[d] = "directory unreachable or bad answer";
      continue;
    }
    if (list["adverts"].size() > MAX_ADVERTS) { rejected[d] = "bad directory answer"; continue; }
    for (auto& item : list["adverts"]) {
      Advert a;
      std::string code = item.is_string() ? verify_advert(item.get<std::string>(), now, false, a) : "bad_shape";
      if (!code.empty()) { rejected["advert from " + d] = code; continue; }  // no record text, no unverified id
      auto it = best.find(a.gateway_id);
      if (it == best.end() || a.seq > it->second.seq) best[a.gateway_id] = a;
    }
  }
  std::vector<json> out;
  auto has = [](const std::vector<std::string>& v, const std::string& s) { return std::find(v.begin(), v.end(), s) != v.end(); };
  for (auto& [id, a] : best) {
    std::string why;
    if (has(cfg.discovery_denylist, id)) why = "denylisted";
    else if (a.enrollment == "closed") why = "enrollment closed (no token)";
    else if (!cfg.discovery_allow_regions.empty() && !has(cfg.discovery_allow_regions, a.region)) why = "region not allowed";
    else if (cfg.discovery_require_terms && a.terms_url.empty()) why = "no terms published";
    if (!why.empty()) { rejected[id] = why; continue; }
    double ms = 0;
    if (!probe_median(a, cfg.discovery_probes, now, fetch, ms)) { rejected[id] = "probe failed"; continue; }
    out.push_back({{"gateway_id", id}, {"api", a.api}, {"attach", a.attach}, {"enrollment", a.enrollment}, {"region", a.region}, {"terms_url", a.terms_url},
                   {"models", a.models}, {"median_ms", ms}, {"public_key", a.public_key}, {"node_gateway_id", a.node_gateway_id}, {"node_public_key", a.node_public_key}});
  }
  std::sort(out.begin(), out.end(), [](const json& x, const json& y) {
    double a = x["median_ms"], b = y["median_ms"];
    return a != b ? a < b : x["gateway_id"].get<std::string>() < y["gateway_id"].get<std::string>();
  });
  return {{"gateways", out}, {"rejected", rejected}};
}

std::string select_gateway(const std::string& current, const json& ranked) {
  if (!ranked.is_array() || ranked.empty()) return "";
  const json& best = ranked[0];
  for (auto& e : ranked) {
    if (e["gateway_id"] != current) continue;
    double gain = e["median_ms"].get<double>() - best["median_ms"].get<double>();
    if (best["gateway_id"] != current && gain >= SWITCH_MIN_GAIN_MS && gain >= e["median_ms"].get<double>() * SWITCH_MIN_GAIN_PCT) return best["gateway_id"];
    return current;
  }
  return best["gateway_id"];
}

void GatewayHistory::record(const json& open, const json& rejected) {
  auto add = [this](const std::string& id, char v) {
    std::string x;
    for (auto it = entries_.begin(); it != entries_.end(); ++it)
      if (it->first == id) { x = it->second; entries_.erase(it); break; }
    x.push_back(v);
    if (x.size() > kRounds) x = x.substr(x.size() - kRounds);
    entries_.emplace_back(id, x);
  };
  if (open.is_array())
    for (auto& e : open) add(e["gateway_id"].get<std::string>(), '1');
  if (rejected.is_object())
    for (auto& [id, why] : rejected.items())
      if (why.is_string() && why.get<std::string>() == "probe failed") add(id, '0');
  while (entries_.size() > kMaxGateways) entries_.erase(entries_.begin());
}

std::string GatewayHistory::get(const std::string& id) const {
  for (auto& [g, x] : entries_)
    if (g == id) return x;
  return "";
}

bool GatewayHistory::proven(const std::string& id) const {
  std::string x = get(id);
  return x.size() >= 2 && x.find('0') == std::string::npos;
}

json switch_candidates(const std::string& current, const json& open, const GatewayHistory& h) {
  bool listed = false;
  for (auto& e : open) listed = listed || e["gateway_id"] == current;
  json out = json::array();
  for (auto& e : open)
    if ((listed && e["gateway_id"] == current) || h.proven(e["gateway_id"].get<std::string>())) out.push_back(e);
  return (!listed && out.empty()) ? open : out;
}

// For discovery="auto": keeps only verified gateways whose enrollment is "open" (the only mode that takes a node without a
// token), picks the lowest measured latency and copies attach, node_gateway_id and node_public_key into out. The node
// never gets a token for a discovered gateway, so it joins at public trust. Returns "" or an error text.
// SECURITY: only entries that passed every advert and probe check qualify (CWE-345); fail closed on none or a malformed
// identity.
std::string resolve_auto(const Config& cfg, int64_t now, const Fetch& fetch, Config& out, std::string& chosen_id, double& chosen_ms,
                         const std::string& current, bool* changed, GatewayHistory* history) {
  if (cfg.discovery != "auto") return "discovery is not auto";
  json r = discover(cfg, now, fetch);
  json open = json::array();
  for (auto& e : r["gateways"])
    if (e["enrollment"] == "open") open.push_back(e);
  // With `current` set this is re-selection: the hysteresis in select_gateway keeps the gateway in use unless it left the
  // verified list or the best one is clearly faster. A failed discovery returns an error and never switches.
  // Only a gateway that answered in at least the last 2 rounds and failed none of the last 4 can be switched to.
  static GatewayHistory default_history;
  static std::mutex history_mu;
  std::lock_guard<std::mutex> lock(history_mu);
  GatewayHistory& h = history ? *history : default_history;
  h.record(open, r["rejected"]);
  std::string id = select_gateway(current, switch_candidates(current, open, h));
  if (id.empty()) return "no open gateway found";
  if (changed) *changed = id != current;
  for (auto& e : open) {
    if (e["gateway_id"].get<std::string>() != id) continue;
    std::string gid = e["node_gateway_id"].get<std::string>(), key = e["node_public_key"].get<std::string>(), url = e["attach"].get<std::string>();
    std::vector<uint8_t> kb;
    bool id_ok = !gid.empty() && gid.size() <= 64;
    for (char ch : gid) id_ok = id_ok && (isalnum((unsigned char)ch) || ch == '.' || ch == '_' || ch == '-');
    if (!id_ok || key.size() != 64 || !hex_decode(key, kb)) return "advertised gateway identity is malformed";
    while (!url.empty() && url.back() == '/') url.pop_back();
    out = cfg;
    out.gateway_url = url;
    out.gateway_id = gid;
    out.gateway_public_key_hex = key;
    chosen_id = id;
    chosen_ms = e["median_ms"].get<double>();
    return "";
  }
  return "no open gateway found";
}
}  // namespace p2p
