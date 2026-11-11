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
// raw output, in failures (CWE-209). Inputs by reference and workspace snapshots are not implemented here and not
// advertised in node_features, so a correct gateway never sends them; a job that carries them is refused.
//
// Dependencies: cpp-httplib (already pinned in CMakeLists.txt for the gateway and Ollama links) with AF_UNIX, and
// nlohmann/json. Unix hosts only: config refuses sandbox_socket on Windows.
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
// Python-style truthiness of a JSON value: null, false, 0, "", [] and {} are false.
bool truthy(const json& v) {
  if (v.is_null()) return false;
  if (v.is_boolean()) return v.get<bool>();
  if (v.is_number()) return v.get<double>() != 0;
  if (v.is_string()) return !v.get<std::string>().empty();
  return !v.empty();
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
json SandboxClient::run(const json& envelope, double timeout_s) {
  json req = {{"envelope", envelope}}, out;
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
// counts as "public"; NIST AC-3); inputs by reference and workspace snapshots are refused because this node does not
// implement them.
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
  if (body.contains("inputs") && truthy(body["inputs"])) return {"failed_precondition", "inputs by reference are not supported on this node"};
  if (body.contains("workspace") && !body["workspace"].is_null()) return {"failed_precondition", "workspace sync is off on this node"};
  return {"", ""};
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
