// cli_args.hpp -- strict command-line value parsers shared by the stage binaries.
//
// Purpose: one definition of the allow-list checks used by `p2p_stage_worker` (stage_worker.cpp) and
//   `p2p_stage_head` (stage_head.cpp), so both binaries accept exactly the same formats for numbers, ids,
//   digests and IPv4 addresses.
// Inputs / trust boundary: operator-supplied command-line strings (untrusted text until checked).
// Security: CWE-20 (allow-list validation of type, length, range and format), CWE-190 (overflow-checked
//   decimal parsing), CWE-1333 (anchored regex without nested quantifiers, linear time).
// Dependencies: C++ standard library only.
#pragma once
#include <cctype>
#include <cstdint>
#include <cstdio>
#include <limits>
#include <regex>
#include <string>
#include "backend_registry.hpp"

namespace p2pgpu::cli {

// Strict decimal parser: digits only, no sign, no whitespace, value within [lo, hi] (CWE-20, CWE-190).
inline bool parse_uint(const std::string& s, uint64_t lo, uint64_t hi, uint64_t& out) {
  if (s.empty() || s.size() > 20) return false;
  uint64_t v = 0;
  for (char c : s) {
    if (c < '0' || c > '9') return false;
    const uint64_t d = static_cast<uint64_t>(c - '0');
    if (v > (std::numeric_limits<uint64_t>::max() - d) / 10) return false;  // overflow
    v = v * 10 + d;
  }
  if (v < lo || v > hi) return false;
  out = v;
  return true;
}

// True when s is exactly len hex digits (either case).
inline bool is_hex(const std::string& s, size_t len) {
  if (s.size() != len) return false;
  for (char c : s)
    if (!std::isxdigit(static_cast<unsigned char>(c))) return false;
  return true;
}

inline std::string lower(std::string s) {
  for (auto& c : s) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
  return s;
}

// Peer and gateway ids share the trust-file signer-id alphabet; no spaces, quotes or control characters.
inline bool valid_id(const std::string& s) {
  static const std::regex re("^[A-Za-z0-9._:-]{1,128}$");  // anchored, linear (no nested quantifiers, CWE-1333)
  return std::regex_match(s, re);
}

// Dotted-quad IPv4 literal (no hostnames: the TLS SAN check is against the dialed or bound IP).
inline bool valid_ipv4(const std::string& s) {
  unsigned a, b, c, d;
  char tail;
  if (s.size() > 15 || std::sscanf(s.c_str(), "%3u.%3u.%3u.%3u%c", &a, &b, &c, &d, &tail) != 4) return false;
  return a <= 255 && b <= 255 && c <= 255 && d <= 255;
}

// Parses "IPV4:PORT" with port 1-65535.
inline bool parse_ipv4_port(const std::string& v, std::string& host, uint16_t& port) {
  const auto colon = v.rfind(':');
  uint64_t n = 0;
  if (colon == std::string::npos || !valid_ipv4(v.substr(0, colon)) || !parse_uint(v.substr(colon + 1), 1, 65535, n))
    return false;
  host = v.substr(0, colon);
  port = static_cast<uint16_t>(n);
  return true;
}

// `--backend` value: exactly one of cpu, vulkan, rocm (alias hip), cuda, metal.
// SECURITY: "auto" and lists are refused: a stage runs on the backend the operator named or not at all, so a
// node never silently reports GPU capacity it is not using (CWE-20, CWE-636).
inline bool parse_stage_backend(const std::string& v, BackendKind& out) {
  if (v == "cpu") out = BackendKind::kCpu;
  else if (v == "vulkan") out = BackendKind::kVulkan;
  else if (v == "rocm" || v == "hip") out = BackendKind::kRocm;
  else if (v == "cuda") out = BackendKind::kCuda;
  else if (v == "metal") out = BackendKind::kMetal;
  else return false;
  return true;
}

}  // namespace p2pgpu::cli
