// joblog.cpp - job log lines (NODE-SPEC section 12, request attribution), the C++ counterpart of the Go node's
// joblog.go: one line when a run_inference job is accepted, with the job id and the gateway's request id
// (gateway_request_id, the X-Request-Id the client got back), and one line when any job's terminal event is posted,
// with the outcome. With them an operator can follow one request from the client through the gateway's access log to
// this node.
//
// Inputs / trust boundaries: values come from a verified (signed) gateway command but are treated as untrusted text.
//
// SECURITY controls:
//   - CWE-117 / CWE-113: the request id is kept only when it matches ^[A-Za-z0-9._:-]{1,64}$ (checked byte by byte,
//     no regex engine, so no ReDoS); the job id and error code are cleaned of control and format characters and cut
//     (activity_text).
//   - CWE-532: only ids and outcome codes, never a prompt, answer, file, tool argument, key or token (NIST AU-3).
//   - The lines are built with std::string and printed with "%s", never as a format string (CWE-134).
//   - Shared vectors spec/vectors.json "job_log" keep all five nodes on the same rule.
//
// Dependencies: nlohmann/json (already used by the node).
#include "p2p.hpp"

namespace p2p {

std::string gateway_request_id(const json& v) {
  if (!v.is_string()) return "";
  const std::string& s = v.get_ref<const std::string&>();
  if (s.empty() || s.size() > 64) return "";
  for (unsigned char c : s) {
    bool ok = (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' ||
              c == ':' || c == '-';
    if (!ok) return "";
  }
  return s;
}

std::string job_accepted_line(const std::string& job, const json& body) {
  std::string rid = body.is_object() && body.contains("gateway_request_id") ? gateway_request_id(body["gateway_request_id"]) : "";
  return "job " + activity_text(job, 64) + " accepted (gateway request " + (rid.empty() ? "-" : rid) + ")";
}

std::string job_ended_line(const std::string& job, const json& ev) {
  std::string outcome = "completed";
  if (ev.is_object() && ev.contains("type") && ev["type"] == "error") {
    std::string code;
    if (ev.contains("error") && ev["error"].is_object() && ev["error"].contains("code") && ev["error"]["code"].is_string())
      code = activity_text(ev["error"]["code"].get<std::string>(), 40);
    outcome = "error " + (code.empty() ? std::string("unknown") : code);
  }
  return "job " + activity_text(job, 64) + " ended: " + outcome;
}

}  // namespace p2p
