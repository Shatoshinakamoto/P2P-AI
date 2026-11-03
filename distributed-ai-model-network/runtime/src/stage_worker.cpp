// stage_worker.cpp -- implementation of stage_worker.hpp (tail-stage worker building blocks).
//
// Purpose: argument parsing, identity-seed and trust-file loading, and the accept loop that serves two-stage
//   sessions over MtlsListener with one long-lived StageServer. See stage_worker.hpp for the trust boundaries
//   and the full list of controls; the SECURITY comments below mark where each one is applied.
// Dependencies: OpenSSL (OPENSSL_cleanse for wiping the seed), POSIX open()/fstat()/read() for the seed file.
#include "p2pgpu/stage_worker.hpp"

#include <fcntl.h>
#include <openssl/crypto.h>
#include <sys/stat.h>
#include <unistd.h>

#include <array>
#include <cctype>
#include <cerrno>
#include <chrono>
#include <cstdio>
#include <cstring>
#include <ctime>
#include <fstream>
#include <limits>
#include <memory>
#include <regex>
#include <sstream>

namespace p2pgpu {
namespace {

// Strict decimal parser: digits only, no sign, no whitespace, value within [lo, hi] (CWE-20, CWE-190).
bool parse_uint(const std::string& s, uint64_t lo, uint64_t hi, uint64_t& out) {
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

bool is_hex(const std::string& s, size_t len) {
  if (s.size() != len) return false;
  for (char c : s)
    if (!std::isxdigit(static_cast<unsigned char>(c))) return false;
  return true;
}

std::string lower(std::string s) {
  for (auto& c : s) c = static_cast<char>(std::tolower(static_cast<unsigned char>(c)));
  return s;
}

// Peer and gateway ids share the trust-file signer-id alphabet; no spaces, quotes or control characters.
bool valid_id(const std::string& s) {
  static const std::regex re("^[A-Za-z0-9._:-]{1,128}$");  // anchored, linear (no nested quantifiers, CWE-1333)
  return std::regex_match(s, re);
}

bool valid_ipv4(const std::string& s) {
  unsigned a, b, c, d;
  char tail;
  if (std::sscanf(s.c_str(), "%3u.%3u.%3u.%3u%c", &a, &b, &c, &d, &tail) != 4) return false;
  return a <= 255 && b <= 255 && c <= 255 && d <= 255 && s.size() <= 15;
}

std::string utc_now() {
  const std::time_t t = std::time(nullptr);
  std::tm tm{};
  gmtime_r(&t, &tm);
  char buf[32];
  std::strftime(buf, sizeof buf, "%Y-%m-%dT%H:%M:%SZ", &tm);
  return buf;
}

}  // namespace

std::string sanitize_for_log(const std::string& s, size_t max_len) {
  std::string out;
  out.reserve(std::min(s.size(), max_len));
  for (char ch : s) {
    if (out.size() >= max_len) break;
    const auto c = static_cast<unsigned char>(ch);
    // SECURITY: only printable ASCII passes; CR/LF and other controls cannot start a forged line (CWE-117).
    out.push_back(c >= 0x20 && c < 0x7f ? static_cast<char>(c) : '?');
  }
  return out;
}

Result<StageWorkerOptions> parse_stage_worker_args(const std::vector<std::string>& args) {
  StageWorkerOptions o;
  auto bad = [](const std::string& flag, const char* why) {
    return Err(ErrorCode::InvalidArgument, flag + ": " + why);
  };
  for (size_t i = 0; i < args.size(); ++i) {
    const std::string& flag = args[i];
    if (flag.rfind("--", 0) != 0) return bad(sanitize_for_log(flag), "unexpected argument");
    if (i + 1 >= args.size()) return bad(flag, "missing value");
    const std::string& v = args[++i];
    uint64_t n = 0;
    if (flag == "--listen") {
      // host:port, IPv4 literal only (the listener binds IPv4).
      const auto colon = v.rfind(':');
      if (colon == std::string::npos || !valid_ipv4(v.substr(0, colon)) ||
          !parse_uint(v.substr(colon + 1), 1, 65535, n))
        return bad(flag, "expected IPV4:PORT, port 1-65535");
      o.bind_host = v.substr(0, colon);
      o.port = static_cast<uint16_t>(n);
    } else if (flag == "--ca") { o.ca_path = v;
    } else if (flag == "--cert") { o.cert_path = v;
    } else if (flag == "--key") { o.key_path = v;
    } else if (flag == "--crl") { o.crl_path = v;
    } else if (flag == "--peer-id") {
      if (!valid_id(v)) return bad(flag, "must match [A-Za-z0-9._:-]{1,128}");
      o.peer_id = v;
    } else if (flag == "--identity-seed") { o.identity_seed_path = v;
    } else if (flag == "--trust") { o.trust_path = v;
    } else if (flag == "--trusted-gateway") {
      if (!valid_id(v)) return bad(flag, "must match [A-Za-z0-9._:-]{1,128}");
      o.trusted_gateways.insert(v);
    } else if (flag == "--allow-digest") {
      // Digests are compared as lowercase hex, exactly as plans carry them.
      if (!is_hex(v, 64)) return bad(flag, "must be 64 hex characters (SHA-256)");
      o.allowed_digests.insert(lower(v));
    } else if (flag == "--ledger") { o.ledger_path = v;
    } else if (flag == "--model") { o.model_path = v;
    } else if (flag == "--model-sha256") {
      if (!is_hex(v, 64)) return bad(flag, "must be 64 hex characters");
      o.model_sha256 = lower(v);
    } else if (flag == "--layers") {
      // BEGIN:END, half-open [BEGIN, END); the executor checks END against the model's layer count.
      const auto colon = v.find(':');
      uint64_t b = 0, e = 0;
      if (colon == std::string::npos || !parse_uint(v.substr(0, colon), 1, 4096, b) ||
          !parse_uint(v.substr(colon + 1), 2, 4096, e) || b >= e)
        return bad(flag, "expected BEGIN:END with 1 <= BEGIN < END <= 4096 (a tail stage never starts at 0)");
      o.layer_begin = static_cast<uint32_t>(b);
      o.layer_end = static_cast<uint32_t>(e);
    } else if (flag == "--n-ctx") {
      if (!parse_uint(v, 16, 32768, n)) return bad(flag, "must be 16-32768");
      o.n_ctx = static_cast<uint32_t>(n);
    } else if (flag == "--threads") {
      if (!parse_uint(v, 0, 1024, n)) return bad(flag, "must be 0-1024 (0 = all cores)");
      o.threads = static_cast<int32_t>(n);
    } else if (flag == "--max-sessions") {
      if (!parse_uint(v, 0, 1000000000, n)) return bad(flag, "must be 0-1000000000 (0 = no limit)");
      o.max_sessions = static_cast<uint32_t>(n);
    } else if (flag == "--recv-timeout-ms") {
      if (!parse_uint(v, 100, 600000, n)) return bad(flag, "must be 100-600000");
      o.recv_timeout_ms = static_cast<int>(n);
    } else if (flag == "--send-timeout-ms") {
      if (!parse_uint(v, 100, 600000, n)) return bad(flag, "must be 100-600000");
      o.send_timeout_ms = static_cast<int>(n);
    } else if (flag == "--accept-timeout-ms") {
      if (!parse_uint(v, 100, 60000, n)) return bad(flag, "must be 100-60000");
      o.accept_timeout_ms = static_cast<int>(n);
    } else {
      return bad(sanitize_for_log(flag), "unknown flag");
    }
  }
  // SECURITY: every control the worker relies on is mandatory; there are no insecure defaults (deny by default).
  struct Req { const char* flag; bool present; };
  const Req required[] = {
      {"--listen", o.port != 0},          {"--ca", !o.ca_path.empty()},
      {"--cert", !o.cert_path.empty()},   {"--key", !o.key_path.empty()},
      {"--peer-id", !o.peer_id.empty()},  {"--identity-seed", !o.identity_seed_path.empty()},
      {"--trust", !o.trust_path.empty()}, {"--trusted-gateway", !o.trusted_gateways.empty()},
      {"--model-sha256", !o.model_sha256.empty()}, {"--ledger", !o.ledger_path.empty()},
      {"--model", !o.model_path.empty()}, {"--layers", o.layer_end != 0},
  };
  for (const auto& r : required)
    if (!r.present) return bad(r.flag, "is required");
  // SECURITY: a worker serves exactly one model, the file it loaded and verified against --model-sha256. Plans
  // name the model by that same SHA-256, so the allow-list is that digest and nothing else: a plan for any other
  // model would run on the wrong weights (CWE-494, ADR-005 digest not name). --allow-digest stays accepted for
  // explicit configs but must repeat the pinned digest.
  for (const auto& d : o.allowed_digests)
    if (d != o.model_sha256) return bad("--allow-digest", "must equal --model-sha256 (a worker serves only the model it loaded)");
  o.allowed_digests = {o.model_sha256};
  return o;
}

Result<NodeIdentity> load_identity_seed(const std::string& path) {
  // SECURITY: open first, then check the opened file with fstat(), so the file that is checked is the file that
  // is read (no stat-then-open race, CWE-367). A symlink is followed, as Kubernetes and most secret stores mount
  // secrets through symlinks, and the type, size and permission checks apply to the file it resolves to.
  // O_NONBLOCK keeps a FIFO at the path from blocking the open before the regular-file check.
  const int fd = ::open(path.c_str(), O_RDONLY | O_CLOEXEC | O_NONBLOCK);
  if (fd < 0) return Err(ErrorCode::InvalidArgument, "identity seed file not found or unreadable");
  struct FdCloser { int fd; ~FdCloser() { ::close(fd); } } closer{fd};
  struct stat st{};
  if (::fstat(fd, &st) != 0) return Err(ErrorCode::InvalidArgument, "identity seed file unreadable");
  if (!S_ISREG(st.st_mode)) return Err(ErrorCode::InvalidArgument, "identity seed is not a regular file");
  // SECURITY: like ssh, refuse a secret key that group or others can read or write (CWE-732, NIST AC-6).
  if ((st.st_mode & (S_IRWXG | S_IRWXO)) != 0)
    return Err(ErrorCode::InvalidArgument, "identity seed file must not be accessible by group or others (chmod 600)");
  if (st.st_size > 256) return Err(ErrorCode::InvalidArgument, "identity seed file too large");

  // SECURITY: read() straight into a buffer we wipe; a std::ifstream would keep its own unwiped copy (CWE-226).
  std::array<char, 257> buf{};
  size_t len = 0;
  while (len < 256) {
    const ssize_t r = ::read(fd, buf.data() + len, 256 - len);
    if (r < 0 && errno == EINTR) continue;
    if (r < 0) { OPENSSL_cleanse(buf.data(), buf.size()); return Err(ErrorCode::InvalidArgument, "identity seed file unreadable"); }
    if (r == 0) break;
    len += static_cast<size_t>(r);
  }
  std::array<uint8_t, 32> seed{};
  // Accept exactly 64 hex characters, optionally followed by one "\n" or "\r\n".
  size_t hex_len = len;
  if (hex_len > 0 && buf[hex_len - 1] == '\n') --hex_len;
  if (hex_len > 0 && buf[hex_len - 1] == '\r') --hex_len;
  bool ok = hex_len == 64;
  for (size_t i = 0; ok && i < 32; ++i) {
    auto nib = [](char c) -> int {
      if (c >= '0' && c <= '9') return c - '0';
      if (c >= 'a' && c <= 'f') return c - 'a' + 10;
      if (c >= 'A' && c <= 'F') return c - 'A' + 10;
      return -1;
    };
    const int hi = nib(buf[2 * i]), lo = nib(buf[2 * i + 1]);
    if (hi < 0 || lo < 0) ok = false;
    else seed[i] = static_cast<uint8_t>(hi << 4 | lo);
  }
  Result<NodeIdentity> id = ok ? NodeIdentity::from_seed(seed)
                               : Result<NodeIdentity>(Err(ErrorCode::InvalidArgument,
                                                          "identity seed must be 64 hex characters"));
  // SECURITY: wipe both copies of the secret seed (CWE-226). OPENSSL_cleanse is not optimized away.
  OPENSSL_cleanse(seed.data(), seed.size());
  OPENSSL_cleanse(buf.data(), buf.size());
  return id;
}

Result<size_t> load_trust_file(const std::string& path, Ed25519Verifier& v) {
  // SECURITY: the trust file decides who may sign plans, so its integrity matters as much as the seed's secrecy.
  // Same open-then-fstat pattern as load_identity_seed (CWE-367): a regular file, at most 1 MiB (bounded
  // memory, CWE-770), and not writable by group or others, or anyone with that write access could add their own
  // gateway key (CWE-732). Reading it is fine: it holds public keys only.
  const int fd = ::open(path.c_str(), O_RDONLY | O_CLOEXEC | O_NONBLOCK);
  if (fd < 0) return Err(ErrorCode::InvalidArgument, "trust file not found or unreadable");
  struct FdCloser { int fd; ~FdCloser() { ::close(fd); } } closer{fd};
  struct stat st{};
  if (::fstat(fd, &st) != 0 || !S_ISREG(st.st_mode)) return Err(ErrorCode::InvalidArgument, "trust file is not a regular file");
  if ((st.st_mode & (S_IWGRP | S_IWOTH)) != 0)
    return Err(ErrorCode::InvalidArgument, "trust file must not be writable by group or others (chmod 644 or stricter)");
  constexpr off_t kMaxTrustBytes = 1 << 20;
  if (st.st_size > kMaxTrustBytes) return Err(ErrorCode::ResourceExhausted, "trust file larger than 1 MiB");
  std::string content;
  content.resize(static_cast<size_t>(st.st_size));
  size_t got = 0;
  while (got < content.size()) {
    const ssize_t r = ::read(fd, content.data() + got, content.size() - got);
    if (r < 0 && errno == EINTR) continue;
    if (r < 0) return Err(ErrorCode::InvalidArgument, "trust file unreadable");
    if (r == 0) break;
    got += static_cast<size_t>(r);
  }
  content.resize(got);
  std::istringstream in(content);
  std::set<std::string> seen;
  std::string line;
  size_t lineno = 0;
  while (std::getline(in, line)) {
    ++lineno;
    if (line.size() > 512) return Err(ErrorCode::InvalidArgument, "trust file line " + std::to_string(lineno) + " too long");
    if (!line.empty() && line.back() == '\r') line.pop_back();
    const auto first = line.find_first_not_of(" \t");
    if (first == std::string::npos || line[first] == '#') continue;
    std::istringstream ss(line);
    std::string id, key, extra;
    ss >> id >> key;
    if (id.empty() || key.empty() || (ss >> extra) || !valid_id(id) || !is_hex(key, 64))
      return Err(ErrorCode::InvalidArgument, "trust file line " + std::to_string(lineno) +
                                                 ": expected '<signer_id> <64 hex public key>'");
    // SECURITY: a signer listed twice makes the trust store ambiguous; fail closed instead of picking one.
    if (!seen.insert(id).second)
      return Err(ErrorCode::InvalidArgument, "trust file line " + std::to_string(lineno) + ": duplicate signer id");
    if (seen.size() > 4096) return Err(ErrorCode::ResourceExhausted, "trust file has more than 4096 entries");
    if (auto s = v.set_trusted_key(id, lower(key)); !s.ok())
      return Err(ErrorCode::InvalidArgument, "trust file line " + std::to_string(lineno) + ": invalid public key");
  }
  if (seen.empty()) return Err(ErrorCode::InvalidArgument, "trust file has no entries");
  return seen.size();
}

Result<StageWorkerStats> run_stage_worker(MtlsListener& listener, const StageServerConfig& server_cfg,
                                          uint32_t max_sessions, int accept_timeout_ms,
                                          const std::atomic<bool>& stop,
                                          const std::function<void(const std::string&)>& log) {
  if (server_cfg.expected_session_id != 0)
    return Err(ErrorCode::InvalidArgument, "worker takes sessions from signed plans (expected_session_id must be 0)");
  if (server_cfg.allow_plaintext_dev_only)
    return Err(ErrorCode::InvalidArgument, "worker never allows plaintext sessions");  // CWE-319
  auto emit = [&](const std::string& msg) {
    if (log) log(utc_now() + " " + msg);
  };
  StageWorkerStats st;
  // SECURITY: ONE server for the worker's lifetime, so its replay cache (and loaded ledger) spans every
  // session; a fresh server per connection would let a spent plan be replayed until the ledger is re-read.
  StageServer server(server_cfg);
  uint64_t handled = 0;
  emit("event=listening port=" + std::to_string(listener.port()));
  while (!stop.load() && (max_sessions == 0 || handled < max_sessions)) {
    auto conn = listener.accept(accept_timeout_ms);
    if (!conn.ok()) {
      // Truncated = no client within the poll window: not an event. Anything else is a failed handshake
      // (wrong CA, revoked, no certificate, slow client), which is logged and never ends the loop.
      if (conn.error().code != ErrorCode::Truncated) {
        ++st.handshakes_failed;
        emit(std::string("event=handshake_failed code=") + to_string(conn.error().code));
      }
      continue;
    }
    ++handled;
    const std::string peer = sanitize_for_log(conn.value()->peer_identity());
    emit("event=connection_accepted peer=" + peer);
    // Unbound channel (session 0): StageServer binds it to the signed plan's session after verification.
    Channel ch(std::move(conn.value()), 0, stage_max_payload(server_cfg.limits));
    const uint64_t before = server.steps_served();
    const Status s = server.serve_session(ch);
    const uint64_t steps = server.steps_served() - before;
    st.steps += steps;
    if (s.ok()) {
      ++st.sessions_ok;
      emit("event=session_ok peer=" + peer + " session=" + std::to_string(ch.session_id()) +
           " steps=" + std::to_string(steps));
    } else {
      ++st.sessions_failed;
      // SECURITY: the error code is logged, not the detail text, which may echo peer-controlled values.
      emit("event=session_rejected peer=" + peer + " code=" + to_string(s.error().code) +
           " steps=" + std::to_string(steps));
    }
    ch.close();
  }
  return st;
}

}  // namespace p2pgpu
