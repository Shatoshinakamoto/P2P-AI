// sandbox.cpp -- forwards gateway-signed run_job and cancel_run commands to a p2psandbox runner (NODE-SPEC section 3.2).
//
// Purpose: the C++ counterpart of the Go node's sandbox_client.go and the Python, TypeScript and Rust nodes' sandbox
// modules (docs/features/sandbox-runner.md). The node never runs job code itself. With `sandbox_socket` set it passes
// the gateway's signed envelope, unchanged, over a Unix socket to the runner container, which verifies the signature
// again and runs the steps; the node relays the evidence to the gateway as the command result. Without
// `sandbox_socket` every run_job is refused.
//
// Inputs/outputs and trust boundaries: the envelope (verified by EnvelopeVerifier before it gets here) goes out over a
// local Unix socket shared with a separate, locked-down container; the runner's JSON answer comes back and is treated
// as untrusted data: size-bounded here and re-validated by the gateway. No network connection is opened.
//
// Security controls: opt-in only (NIST CM-7, deny by default); the node's mode and origin rule as for run_inference
// (NIST AC-3); one forwarded job at a time (CWE-770, enforced by the caller); bounded answers and a deadline on every
// call (CWE-770, CWE-400); no decompression of the answer (CWE-409); fixed error codes and texts, never the runner's
// raw output, in failures (CWE-209).
//
// Inputs by reference (feature "inputs_v1", advertised in node_features): a job may list input files as
// {path, sha256, bytes, file_id} plus one input_grant. The node checks the list (count, sizes, hex formats) before any
// download (parse_run_inputs), fetches each file from its own gateway with the session token and the grant
// (fetch_run_inputs: GET /v1/node/files/{id}, header X-P2P-Grant), reads at most the signed size plus one byte, checks
// size and SHA-256, and passes the content as input_data (base64, in the signed order) next to the unchanged envelope.
// The runner checks every hash again against the signed envelope (CWE-345, NIST SI-7). Nothing is written to disk on
// the node. Workspace snapshots are not implemented here and not advertised, so a job that carries one is refused.
//
// Dependencies: cpp-httplib (already pinned in CMakeLists.txt for the gateway and Ollama links) with AF_UNIX, and
// nlohmann/json. Unix hosts only: config refuses sandbox_socket on Windows.
#include <algorithm>
#include <cmath>
#include <limits>
#include <httplib.h>
#include "p2p.hpp"

namespace p2p {
namespace {
// Error codes the runner may report that pass on to the gateway; anything else becomes "internal".
bool valid_code(const std::string& c) {
  static const char* const kCodes[] = {"invalid_argument", "permission_denied", "unauthenticated", "expired",
                                       "replay", "resource_exhausted", "internal", "unavailable"};
  for (const char* k : kCodes)
    if (c == k) return true;
  return false;
}
constexpr double kInfoTimeoutS = 3, kCancelTimeoutS = 10;
// True for exactly n lowercase hex characters.
bool is_hex(const json& v, size_t n) {
  if (!v.is_string()) return false;
  const auto& s = v.get_ref<const std::string&>();
  return s.size() == n && std::all_of(s.begin(), s.end(), [](char c) { return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'); });
}
// Sleeps `s` seconds in 100 ms steps; true when stopped() became true meanwhile (a shutdown ends the wait early).
bool wait_unless_stopped(double s, const std::function<bool()>& stopped) {
  auto end = std::chrono::steady_clock::now() + std::chrono::milliseconds((int64_t)(s * 1000));
  while (std::chrono::steady_clock::now() < end) {
    if (stopped()) return true;
    auto left = std::chrono::duration_cast<std::chrono::milliseconds>(end - std::chrono::steady_clock::now());
    std::this_thread::sleep_for(std::min(left, std::chrono::milliseconds(100)));
  }
  return stopped();
}
}  // namespace

// Sends one request and returns the status, with the decoded JSON object in `out`.
// Security: the body is read through a receiver that stops after `limit` bytes (CWE-770); the whole exchange has a
// deadline (CWE-400); the answer is not decompressed (CWE-409); a larger, non-JSON or non-object answer is a
// SandboxError with a fixed message; a socket error or a missed deadline is "unavailable".
int SandboxClient::call(const std::string& method, const std::string& route, const json* body, double timeout_s, size_t limit, json& out) {
  // (path, port) constructor: the path is used as is, never parsed as a URL; the port is unused with AF_UNIX.
  httplib::Client cli(path, 80);
  cli.set_address_family(AF_UNIX);
  cli.set_keep_alive(false);
  cli.set_follow_location(false);
  cli.set_decompress(false);  // SECURITY: no gzip bomb from the runner (CWE-409)
  cli.set_payload_max_length(std::numeric_limits<size_t>::max());  // the receiver below enforces `limit`
  auto secs = (time_t)std::ceil(timeout_s);
  cli.set_connection_timeout(secs, 0);
  cli.set_read_timeout(secs, 0);
  cli.set_write_timeout(secs, 0);
  cli.set_max_timeout((time_t)(timeout_s * 1000));
  std::string data;
  bool too_big = false;
  auto recv = [&](const char* p, size_t n) {
    if (data.size() + n > limit) { too_big = true; return false; }
    data.append(p, n);
    return true;
  };
  httplib::Result res = method == "GET" ? cli.Get(route, recv)
                                        : cli.Post(route, httplib::Headers{}, body ? body->dump() : std::string("{}"), "application/json", recv);
  if (too_big) throw SandboxError("internal", "sandbox answer too large");
  if (!res) throw SandboxError("unavailable", "sandbox unreachable");
  out = json::parse(data, nullptr, false);
  if (out.is_discarded() || !out.is_object()) throw SandboxError("internal", "sandbox answer invalid");
  return res->status;
}

json SandboxClient::info() {
  try {
    json out;
    return call("GET", "/v1/sandbox/info", nullptr, kInfoTimeoutS, MAX_SMALL_RESPONSE, out) == 200 ? out : json();
  } catch (...) {
    return json();
  }
}

// Security: the envelope is passed unchanged, so the runner verifies the gateway's signature itself (CWE-345). On a
// refusal only a known code passes through, and the runner's message only when it is at most 200 bytes (CWE-209).
json SandboxClient::run(const json& envelope, double timeout_s, const std::vector<std::string>& input_data) {
  json req = {{"envelope", envelope}}, out;
  if (!input_data.empty()) req["input_data"] = input_data;
  int status = call("POST", "/v1/sandbox/run", &req, timeout_s, max_run, out);
  if (status != 200 || !(out.contains("ok") && out["ok"] == true)) {
    std::string code = "internal", msg = "sandbox refused the job";
    if (out.contains("error") && out["error"].is_object()) {
      const json& em = out["error"];
      if (em.contains("code") && em["code"].is_string() && valid_code(em["code"].get<std::string>())) code = em["code"].get<std::string>();
      if (em.contains("message") && em["message"].is_string() && em["message"].get<std::string>().size() <= 200) msg = em["message"].get<std::string>();
    }
    throw SandboxError(code, msg);
  }
  return {{"evidence", out.value("evidence", json())}, {"artifact_zip_b64", out.value("artifact_zip_b64", json())}};
}

// Security: the runner decides which job stops from the signed envelope (CWE-345, CWE-284); a refusal carries a fixed
// message, never the runner's text (CWE-209).
bool SandboxClient::cancel(const json& envelope) {
  json req = {{"envelope", envelope}}, out;
  int status = call("POST", "/v1/sandbox/cancel", &req, kCancelTimeoutS, MAX_SMALL_RESPONSE, out);
  if (status != 200 || !(out.contains("ok") && out["ok"] == true)) {
    std::string code = "internal";
    if (out.contains("error") && out["error"].is_object() && out["error"].contains("code") && out["error"]["code"].is_string() &&
        valid_code(out["error"]["code"].get<std::string>()))
      code = out["error"]["code"].get<std::string>();
    throw SandboxError(code, "sandbox refused the cancel");
  }
  return out.contains("cancelled") && out["cancelled"] == true;
}

// Security: deny by default without a socket (NIST CM-7); DISABLED refuses; the mode's origin rule (an absent origin
// counts as "public"; NIST AC-3); workspace snapshots are refused because this node does not implement them. Inputs
// are checked by parse_run_inputs.
std::pair<std::string, std::string> run_job_refusal(const std::string& socket, const std::string& mode, const json& body) {
  if (socket.empty()) return {"permission_denied", "sandbox_disabled"};
  if (mode == "DISABLED") return {"permission_denied", "disabled"};
  std::string origin = body.contains("origin") && body["origin"].is_string() ? body["origin"].get<std::string>() : "";
  if (origin.empty()) origin = "public";
  bool allowed = mode == "PRIVATE"      ? origin == "owner"
                 : mode == "TRUSTED"    ? (origin == "owner" || origin == "trusted")
                 : mode == "ADMIN_ONLY" ? origin == "admin"
                                        : true;  // PUBLIC serves anyone
  if (!allowed) return {"permission_denied", "origin_denied"};
  if (body.contains("workspace") && !body["workspace"].is_null()) return {"failed_precondition", "workspace sync is off on this node"};
  return {"", ""};
}

// Security: everything is checked before any download (CWE-20, CWE-770); sizes must be JSON integers >= 0 (a float,
// string, bool or negative number is refused). The paths are not used on the node: the runner validates them.
std::pair<std::vector<RunInput>, std::string> parse_run_inputs(const json& body) {
  std::vector<RunInput> out;
  if (!body.contains("inputs") || body["inputs"].is_null()) return {out, ""};
  const json& raw = body["inputs"];
  if (!raw.is_array() || raw.size() > MAX_RUN_INPUTS) throw SandboxError("invalid_argument", "inputs must be a list of at most 256");
  if (raw.empty()) return {out, ""};
  if (!body.contains("input_grant") || !is_hex(body["input_grant"], 64)) throw SandboxError("invalid_argument", "input_grant is invalid");
  uint64_t total = 0;
  for (const auto& item : raw) {
    if (!item.is_object()) throw SandboxError("invalid_argument", "inputs[] must be objects");
    if (!item.contains("bytes") || !item["bytes"].is_number_unsigned()) throw SandboxError("invalid_argument", "inputs[].bytes is invalid");
    uint64_t size = item["bytes"].get<uint64_t>();
    if (!item.contains("sha256") || !is_hex(item["sha256"], 64) || !item.contains("file_id") || !is_hex(item["file_id"], 32))
      throw SandboxError("invalid_argument", "inputs[] has an invalid sha256 or file_id");
    // SECURITY: each size is checked before it is added, so the sum cannot wrap (CWE-190).
    if (size > MAX_RUN_INPUT_BYTES || total + size > MAX_RUN_INPUT_BYTES) throw SandboxError("invalid_argument", "inputs are larger than this node accepts");
    total += size;
    out.push_back({item["sha256"].get<std::string>(), size, item["file_id"].get<std::string>()});
  }
  return {out, body["input_grant"].get<std::string>()};
}

double retry_after_s(const std::string& v, double cap_s) {
  long s = 1;
  size_t a = v.find_first_not_of(" \t"), b = v.find_last_not_of(" \t");
  if (a != std::string::npos) {
    std::string t = v.substr(a, b - a + 1);
    if (!t.empty() && t.size() <= 6 && std::all_of(t.begin(), t.end(), [](char c) { return c >= '0' && c <= '9'; })) s = std::stol(t);
  }
  return std::min((double)std::clamp(s, 1L, 30L), cap_s);
}

// Security: the read stops at the signed size plus one byte (CWE-400) and the content must match the signed size and
// SHA-256 (CWE-345); the grant goes only to the configured gateway, in a header (never in a URL or a log); fixed
// error texts (CWE-209).
std::vector<std::string> fetch_run_inputs(const std::vector<RunInput>& inputs, const std::function<bool()>& stopped,
                                          double max_wait_s, const InputFetch& fetch) {
  std::vector<std::string> data;
  for (const auto& f : inputs) {
    double timeout = 60.0 + (double)((f.bytes + MIN_FETCH_RATE - 1) / MIN_FETCH_RATE);
    for (int attempt = 1;; attempt++) {
      if (stopped()) throw SandboxError("unavailable", "shutting down");
      HttpClient::Download d;
      try {
        d = fetch("/v1/node/files/" + f.file_id, (size_t)f.bytes, timeout);
      } catch (...) {
        throw SandboxError("unavailable", "run inputs could not be downloaded");
      }
      if (d.status == 200) {
        std::vector<uint8_t> b(d.body.begin(), d.body.end());
        // SECURITY: exactly the signed size and digest, or the runner never sees it (CWE-345).
        if (b.size() != f.bytes || sha256_hex(b) != f.sha256) throw SandboxError("aborted", "a run input changed or is no longer granted");
        data.push_back(base64_encode(b));
        break;
      }
      if ((d.status == 429 || d.status == 503) && attempt < MAX_FETCH_ATTEMPTS) {
        if (wait_unless_stopped(retry_after_s(d.retry_after, max_wait_s), stopped)) throw SandboxError("unavailable", "shutting down");
        continue;
      }
      if (d.status == 401) throw SandboxError("unavailable", "gateway session expired");
      if (d.status == 403 || d.status == 404 || d.status == 409) throw SandboxError("aborted", "a run input changed or is no longer granted");
      throw SandboxError("unavailable", "run inputs could not be downloaded");
    }
  }
  return data;
}

// Seconds to wait for the runner: the job's wall_s (1-3600, default 3600) plus 30 s for packing the result. A boolean,
// string, non-positive or out-of-range wall_s counts as absent.
double wall_timeout_s(const json& body) {
  double w = 3600;
  if (body.contains("wall_s") && body["wall_s"].is_number()) {
    double x = body["wall_s"].get<double>();
    if (std::isfinite(x) && x > 0 && x <= 3600) w = std::trunc(x);
  }
  return w + 30;
}
}  // namespace p2p
