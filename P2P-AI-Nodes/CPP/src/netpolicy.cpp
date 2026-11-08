// netpolicy.cpp — `ollama_url` network policy (NODE-SPEC section 10.1; conformance vectors `ollama_url`).
//
// Purpose: a node must only talk to its own provider Ollama. Without this policy a config value (or the
// environment variable a container fills it from) could point the node at cloud metadata (169.254.169.254),
// other host services or any internet host, and the node would send prompts there (SSRF, CWE-918).
//
// Inputs / trust boundaries: `ollama_url` + `ollama_allow_remote` from the operator config; resolver answers.
// Outputs: check_ollama_url throws std::runtime_error; ollama_address_allowed returns a bool;
// resolve_allowed returns one resolved address that passed (used by HttpClient right before connecting).
//
// Security controls:
//   - Own strict URL grammar so all five node languages accept exactly the same strings; `127.1`,
//     `0x7f.0.0.1`, userinfo and %-escapes are refused (CWE-20).
//   - Address classes blocked / local / remote; remote only with ollama_allow_remote *and* https (this build's
//     Ollama client is http-only, so in practice local only). IPv4-mapped and NAT64 addresses are checked as
//     their embedded IPv4 address (NIST SP 800-53 SC-7, OWASP SSRF prevention).
//   - resolve_allowed resolves once; the caller connects to that exact numeric address (DNS rebinding, CWE-367).
//
// Dependencies: platform socket API only (getaddrinfo / inet_pton; ws2_32 on Windows).
#ifdef _WIN32
#include <winsock2.h>
#include <ws2tcpip.h>
#else
#include <arpa/inet.h>
#include <netdb.h>
#include <sys/socket.h>
#endif
#include <array>
#include <cstring>
#include <stdexcept>
#include <string>
#include "p2p.hpp"

namespace p2p {
namespace {

struct Net {
  std::array<uint8_t, 16> b{};
  int len = 0;  // 4 or 16
  int prefix = 0;
};

// Parse a numeric IPv4/IPv6 address into bytes; false when the text is not an address (no zones accepted).
bool ip_bytes(const std::string& ip, std::array<uint8_t, 16>& out, int& len) {
  if (ip.find('%') != std::string::npos) return false;
  in_addr a4{};
  in6_addr a6{};
  if (inet_pton(AF_INET, ip.c_str(), &a4) == 1) {
    std::memcpy(out.data(), &a4, 4);
    len = 4;
    return true;
  }
  if (inet_pton(AF_INET6, ip.c_str(), &a6) == 1) {
    std::memcpy(out.data(), &a6, 16);
    len = 16;
    return true;
  }
  return false;
}

Net mk(const char* ip, int prefix) {
  Net n;
  if (!ip_bytes(ip, n.b, n.len)) throw std::logic_error("bad static prefix");
  n.prefix = prefix;
  return n;
}

bool in_net(const std::array<uint8_t, 16>& b, int len, const Net& n) {
  if (len != n.len) return false;
  int bits = n.prefix;
  for (int i = 0; i < len && bits > 0; ++i, bits -= 8) {
    const uint8_t mask = bits >= 8 ? 0xff : (uint8_t)(0xff << (8 - bits));
    if ((b[i] & mask) != (n.b[i] & mask)) return false;
  }
  return true;
}

const char* const kBlockedNames[] = {"metadata", "metadata.google.internal", "metadata.goog", "instance-data",
                                     "instance-data.ec2.internal"};

bool strict_ipv4(const std::string& h) {
  int parts = 0;
  size_t i = 0;
  while (i <= h.size()) {
    size_t j = h.find('.', i);
    if (j == std::string::npos) j = h.size();
    std::string p = h.substr(i, j - i);
    if (p.empty() || p.size() > 3 || (p.size() > 1 && p[0] == '0')) return false;
    for (char c : p)
      if (c < '0' || c > '9') return false;
    if (std::stoi(p) > 255) return false;
    ++parts;
    i = j + 1;
    if (j == h.size()) break;
  }
  return parts == 4;
}

bool valid_name(const std::string& h) {
  if (h.empty() || h.size() > 253) return false;
  size_t i = 0;
  while (true) {
    size_t j = h.find('.', i);
    if (j == std::string::npos) j = h.size();
    std::string l = h.substr(i, j - i);
    if (l.empty() || l.size() > 63 || l.front() == '-' || l.back() == '-') return false;
    for (char c : l)
      if (!((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-')) return false;
    if (j == h.size()) return true;
    i = j + 1;
  }
}
}  // namespace

std::string classify_address(const std::string& ip) {
  // SECURITY: always blocked, even with ollama_allow_remote (metadata / wire servers / non-unicast).
  static const Net blocked[] = {mk("0.0.0.0", 8),       mk("169.254.0.0", 16),   mk("224.0.0.0", 4),
                                mk("240.0.0.0", 4),     mk("100.100.100.200", 32), mk("168.63.129.16", 32),
                                mk("::", 128),          mk("fe80::", 10),        mk("ff00::", 8),
                                mk("fd00:ec2::254", 128)};
  static const Net local[] = {mk("127.0.0.0", 8), mk("10.0.0.0", 8), mk("172.16.0.0", 12),
                              mk("192.168.0.0", 16), mk("::1", 128), mk("fc00::", 7)};
  std::array<uint8_t, 16> b{};
  int len = 0;
  if (!ip_bytes(ip, b, len)) throw std::runtime_error("not an IP address");
  if (len == 16) {
    bool mapped = b[10] == 0xff && b[11] == 0xff, nat64 = b[0] == 0 && b[1] == 0x64 && b[2] == 0xff && b[3] == 0x9b;
    for (int i = 0; i < 10; ++i) mapped = mapped && b[i] == 0;
    for (int i = 4; i < 12; ++i) nat64 = nat64 && b[i] == 0;
    // SECURITY: unwrap embedded IPv4 so ::ffff:169.254.169.254 cannot bypass the IPv4 rules.
    if (mapped || nat64) {
      std::array<uint8_t, 16> v4{};
      std::memcpy(v4.data(), b.data() + 12, 4);
      b = v4;
      len = 4;
    }
  }
  for (const auto& n : blocked)
    if (in_net(b, len, n)) return "blocked";
  for (const auto& n : local)
    if (in_net(b, len, n)) return "local";
  return "remote";
}

bool ollama_address_allowed(const std::string& ip, const std::string& scheme, bool allow_remote) {
  std::string c;
  try {
    c = classify_address(ip);
  } catch (...) {
    return false;  // SECURITY: fail closed
  }
  if (c == "local") return true;
  // SECURITY: remote only when explicitly allowed and encrypted (no clear-text prompts across the internet).
  return c == "remote" && allow_remote && scheme == "https";
}

OllamaUrl parse_ollama_url(const std::string& u) {
  OllamaUrl p;
  std::string rest;
  if (u.rfind("http://", 0) == 0) { p.scheme = "http"; rest = u.substr(7); }
  else if (u.rfind("https://", 0) == 0) { p.scheme = "https"; rest = u.substr(8); }
  else throw std::runtime_error("ollama_url must start with http:// or https://");
  // SECURITY: no userinfo, query, fragment, escapes, whitespace or control/non-ASCII bytes (CWE-20).
  for (unsigned char c : rest)
    if (std::strchr("@?#%\\", c) != nullptr || c <= 0x20 || c >= 0x7f) throw std::runtime_error("ollama_url contains a forbidden character");
  size_t slash = rest.find('/');
  std::string authority = slash == std::string::npos ? rest : rest.substr(0, slash);
  std::string path = slash == std::string::npos ? "" : rest.substr(slash);
  if (!path.empty() && path != "/") throw std::runtime_error("ollama_url must not have a path");
  std::string port_text;
  bool has_port = false;
  if (!authority.empty() && authority[0] == '[') {
    size_t end = authority.find(']');
    if (end == std::string::npos) throw std::runtime_error("ollama_url has an unterminated IPv6 literal");
    p.host = authority.substr(1, end - 1);
    for (auto& c : p.host) c = (char)tolower((unsigned char)c);
    std::string after = authority.substr(end + 1);
    if (!after.empty()) {
      if (after[0] != ':') throw std::runtime_error("ollama_url has junk after the IPv6 literal");
      port_text = after.substr(1);
      has_port = true;
    }
    in6_addr a6{};
    if (inet_pton(AF_INET6, p.host.c_str(), &a6) != 1) throw std::runtime_error("ollama_url has an invalid IPv6 literal");
    p.literal = true;
  } else {
    size_t colons = 0;
    for (char c : authority) colons += c == ':';
    if (colons > 1) throw std::runtime_error("ollama_url IPv6 hosts must use [brackets]");
    size_t i = authority.find(':');
    p.host = i == std::string::npos ? authority : authority.substr(0, i);
    if (i != std::string::npos) { port_text = authority.substr(i + 1); has_port = true; }
    for (auto& c : p.host) c = (char)tolower((unsigned char)c);
    if (!p.host.empty() && p.host.back() == '.') p.host.pop_back();
    bool digits_dots = !p.host.empty();
    for (char c : p.host) digits_dots = digits_dots && ((c >= '0' && c <= '9') || c == '.');
    if (p.host.rfind("0x", 0) == 0 || digits_dots) {
      // SECURITY: only strict dotted quads; 127.1 / 2130706433 / 0x7f.. / 010.. are ambiguous (CWE-20).
      if (!strict_ipv4(p.host)) throw std::runtime_error("ollama_url has an ambiguous numeric host");
      p.literal = true;
    } else if (!valid_name(p.host)) {
      throw std::runtime_error("ollama_url has an invalid host name");
    }
  }
  p.port = p.scheme == "https" ? 443 : 80;
  if (has_port) {
    bool ok = !port_text.empty() && port_text.size() <= 5;
    for (char c : port_text) ok = ok && c >= '0' && c <= '9';
    int n = ok ? std::stoi(port_text) : 0;
    if (!ok || n < 1 || n > 65535) throw std::runtime_error("ollama_url has an invalid port");
    p.port = n;
  }
  return p;
}

OllamaUrl check_ollama_url(const std::string& u, bool allow_remote) {
  OllamaUrl p = parse_ollama_url(u);
  // SECURITY: well-known metadata names are refused before any DNS lookup.
  for (const char* n : kBlockedNames)
    if (p.host == n) throw std::runtime_error("ollama_url points at a cloud metadata service");
  if (p.literal && !ollama_address_allowed(p.host, p.scheme, allow_remote))
    throw std::runtime_error("ollama_url address is not allowed (set ollama_allow_remote with https for a remote Ollama)");
  return p;
}

std::string resolve_allowed(const std::string& host, int port, const std::string& scheme, bool allow_remote) {
  addrinfo hints{};
  hints.ai_family = AF_UNSPEC;
  hints.ai_socktype = SOCK_STREAM;
  addrinfo* res = nullptr;
  const std::string service = std::to_string(port);
  if (getaddrinfo(host.c_str(), service.c_str(), &hints, &res) != 0 || res == nullptr)
    throw std::runtime_error("ollama_url host does not resolve");
  std::string chosen;
  for (addrinfo* ai = res; ai != nullptr && chosen.empty(); ai = ai->ai_next) {
    char buf[INET6_ADDRSTRLEN] = {0};
    const void* src = ai->ai_family == AF_INET ? (const void*)&((sockaddr_in*)ai->ai_addr)->sin_addr
                    : ai->ai_family == AF_INET6 ? (const void*)&((sockaddr_in6*)ai->ai_addr)->sin6_addr : nullptr;
    if (src == nullptr || inet_ntop(ai->ai_family, src, buf, sizeof buf) == nullptr) continue;
    if (ollama_address_allowed(buf, scheme, allow_remote)) chosen = buf;
  }
  freeaddrinfo(res);
  // SECURITY: fail closed when no resolved address passes the policy (CWE-918).
  if (chosen.empty()) throw std::runtime_error("ollama_url resolved only to addresses the node policy does not allow");
  return chosen;
}
}  // namespace p2p
