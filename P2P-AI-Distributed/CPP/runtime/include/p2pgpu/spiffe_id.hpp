// spiffe_id.hpp -- parse the peer identity that a node certificate carries as a SPIFFE ID.
//
// Purpose: the mTLS transport (mtls_transport.cpp) authenticates a peer by its certificate. Until
//   2026-11-08 the peer id was the subject common name. A CN is free text that also names hosts, and
//   RFC 6125 / RFC 9525 retire it as an identity. A node's id now comes from its one URI SAN, a SPIFFE ID
//   of the form
//
//       spiffe://<trust-domain>/peer/<peer-id>
//
//   which X.509 SVIDs from SPIRE, cert-manager's SPIFFE CSI driver or a plain private CA can carry.
// Inputs: the URI string from the certificate (attacker-controlled bytes, already chained to the pinned CA)
//   and the configured trust domain (operator input, may be empty = any trust domain under that CA).
// Output: the peer id, or an error that does not echo the input.
// Trust boundary: certificate contents from the network peer.
// Security controls:
//   - CWE-295 / CWE-290 / NIST IA-3: one identity namespace (URI SAN), parsed strictly by the SPIFFE ID
//     rules: lowercase "spiffe" scheme, a trust domain of [a-z0-9._-] only (so no userinfo, port, IP
//     literal brackets or percent-encoding), a path of exactly "/peer/<id>", no query, no fragment, no
//     dot segments, no trailing slash.
//   - CWE-20: the peer id alphabet is [A-Za-z0-9._-]{1,128}: the runtime's id alphabet without ':' (SPIFFE
//     path segments cannot hold ':').
//   - CWE-170: the caller passes the ASN.1 length, and an embedded NUL byte is refused, so "a\0b" can never
//     be read as "a".
//   - CWE-400: bounded input (SPIFFE's 2048-byte URI limit), linear scan, no regex.
// Dependencies: C++ standard library only, so the fuzz targets can link it without OpenSSL.
#pragma once

#include <cstddef>
#include <string>
#include <string_view>

#include "result.hpp"

namespace p2pgpu {

// SPIFFE ID limits (SPIFFE ID specification sections 2.1 and 2.3).
inline constexpr size_t kMaxSpiffeUriBytes = 2048;
inline constexpr size_t kMaxTrustDomainBytes = 255;
// The runtime's peer ids are at most 128 bytes (cli_args.hpp valid_id).
inline constexpr size_t kMaxSpiffePeerIdBytes = 128;

// True when `td` is a valid SPIFFE trust domain: 1 to 255 bytes of [a-z0-9._-].
//
// Security: the alphabet excludes '@', ':', '[', '%' and uppercase, so a trust domain can carry no
// userinfo, port, IP literal or encoded byte (CWE-20).
inline bool valid_trust_domain(std::string_view td) {
  if (td.empty() || td.size() > kMaxTrustDomainBytes) return false;
  for (const char c : td) {
    const bool ok = (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '-' || c == '_';
    if (!ok) return false;
  }
  return true;
}

// True when `id` is a peer id that a SPIFFE path segment can carry: 1 to 128 bytes of [A-Za-z0-9._-],
// and not "." or "..".
inline bool valid_spiffe_peer_id(std::string_view id) {
  if (id.empty() || id.size() > kMaxSpiffePeerIdBytes || id == "." || id == "..") return false;
  for (const char c : id) {
    const bool ok = (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' ||
                    c == '-' || c == '_';
    if (!ok) return false;
  }
  return true;
}

// Parses `uri` as spiffe://<trust-domain>/peer/<peer-id> and returns the peer id.
//
// Parameters:
//   uri          -- the URI SAN bytes, with their exact length (may contain anything, including NUL).
//   trust_domain -- the trust domain the caller requires; empty accepts any valid trust domain.
// Returns the peer id, or InvalidArgument with a fixed message (the input is never echoed: CWE-117).
//
// Security: deny by default. Everything that is not exactly the form above is refused, including
// "SPIFFE://", "spiffe://td/peer/a/b", "spiffe://td/peer/", "spiffe://td/peer/a?x", "spiffe://td:443/...",
// "spiffe://user@td/...", "spiffe://td/peer/%61" and "spiffe://td/./peer/a" (CWE-295, CWE-20).
inline Result<std::string> parse_spiffe_peer_id(std::string_view uri, std::string_view trust_domain) {
  constexpr std::string_view kScheme = "spiffe://";
  constexpr std::string_view kPath = "/peer/";
  if (uri.size() > kMaxSpiffeUriBytes) return Err(ErrorCode::InvalidArgument, "SPIFFE ID too long");
  // SECURITY: an embedded NUL would let C-string code read a different id than this parser (CWE-170).
  if (uri.find('\0') != std::string_view::npos) return Err(ErrorCode::InvalidArgument, "SPIFFE ID contains a NUL byte");
  if (uri.substr(0, kScheme.size()) != kScheme) return Err(ErrorCode::InvalidArgument, "not a spiffe:// URI");
  const std::string_view rest = uri.substr(kScheme.size());
  const size_t slash = rest.find('/');
  if (slash == std::string_view::npos) return Err(ErrorCode::InvalidArgument, "SPIFFE ID has no path");
  const std::string_view td = rest.substr(0, slash);
  if (!valid_trust_domain(td)) return Err(ErrorCode::InvalidArgument, "SPIFFE trust domain is not valid");
  // SECURITY: the trust domain is compared exactly; both sides are lowercase by the alphabet above.
  if (!trust_domain.empty() && td != trust_domain)
    return Err(ErrorCode::InvalidArgument, "SPIFFE trust domain is not the configured one");
  const std::string_view path = rest.substr(slash);
  if (path.substr(0, kPath.size()) != kPath)
    return Err(ErrorCode::InvalidArgument, "SPIFFE ID path is not /peer/<id>");
  const std::string_view id = path.substr(kPath.size());
  // One segment only: '/', '?', '#' and '%' are outside the id alphabet, so a longer path, a query, a
  // fragment or an encoded byte all fail here.
  if (!valid_spiffe_peer_id(id))
    return Err(ErrorCode::InvalidArgument, "SPIFFE peer id must match [A-Za-z0-9._-]{1,128}");
  return std::string(id);
}

}  // namespace p2pgpu
