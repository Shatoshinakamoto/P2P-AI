// The `embed` command (NODE-SPEC 3.2 "Embeddings"): embedding vectors from a model this node has loaded.
//
// Purpose: the gateway's OpenAI- and Ollama-style embeddings routes (and the context pool's dense retrieval) can use
// this node, not only nodes reached over HTTP. Same behaviour as the Go (embed.go), Python (p2pnode/embed.py),
// TypeScript (src/embed.ts) and Rust (src/embed.rs) nodes.
//
// Inputs: a verified embed{request_id, model_digest, input[], truncate?, dimensions?, options?{context_tokens},
// origin?}; node.cpp has already applied the run_inference policy to it. The text is the client's prompt data.
// Outputs: {dims, vectors_b64[], prompt_eval_count}: one standard base64 string of `dims` little-endian float32 values
// per input, in input order.
// Trust boundary: the backend's answer is untrusted (a shared or remote Ollama), so it is checked before it goes back.
//
// Security controls:
//   - input bounds: 1-256 non-empty strings, at most 8 MiB together; dimensions a whole number 1-65536; only a whole
//     positive context_tokens up to 2^20 is passed on (CWE-20, CWE-400);
//   - the backend's answer: exactly one vector per input, equal lengths 1-65536, finite numbers that fit a float32,
//     and at most 32 MiB of vectors in total (CWE-20, CWE-400);
//   - fixed error messages; nothing of the text or the backend's error is echoed (CWE-209, CWE-532).
// Dependencies: nlohmann/json and the node's own base64 (already used everywhere in the node).
#include <cfloat>
#include <cmath>
#include <cstring>
#include "p2p.hpp"

namespace p2p {
namespace {
// A JSON number (never a bool) that is a whole number in [lo, hi].
bool whole(const json& v, double lo, double hi, uint64_t& out) {
  if (!v.is_number()) return false;  // SECURITY: nlohmann keeps booleans apart from numbers (CWE-20)
  double f = v.get<double>();
  if (!std::isfinite(f) || std::floor(f) != f || f < lo || f > hi) return false;
  out = (uint64_t)f;
  return true;
}
bool valid_id(const std::string& s) {
  if (s.empty() || s.size() > 64) return false;
  for (unsigned char c : s)
    if (!std::isalnum(c) && c != '_' && c != '-') return false;
  return true;
}
EmbedError bad(const char* msg) { return EmbedError("invalid_argument", msg); }
}  // namespace

std::pair<std::string, json> parse_embed(const json& body) {
  std::string rid = st(body, "request_id");
  if (!valid_id(rid)) throw bad("bad request_id");
  if (!body.contains("input") || !body["input"].is_array() || body["input"].empty() || body["input"].size() > EMBED_MAX_INPUTS)
    throw bad("input must hold 1 to 256 strings");
  size_t total = 0;
  json input = json::array();
  for (const auto& s : body["input"]) {
    if (!s.is_string() || s.get_ref<const std::string&>().empty()) throw bad("input must hold 1 to 256 strings");
    total += s.get_ref<const std::string&>().size();
    if (total > EMBED_MAX_INPUT_BYTES) throw bad("input too large");
    input.push_back(s);
  }
  json req = {{"input", input}};
  if (body.contains("truncate") && !body["truncate"].is_null()) {
    if (!body["truncate"].is_boolean()) throw bad("truncate must be a boolean");
    req["truncate"] = body["truncate"];
  }
  if (body.contains("dimensions") && !body["dimensions"].is_null()) {
    uint64_t d = 0;
    if (!whole(body["dimensions"], 1, (double)EMBED_MAX_DIMS, d)) throw bad("dimensions out of range");
    req["dimensions"] = d;
  }
  // The policy has already bounded context_tokens (context_too_large); only a whole positive number is passed on.
  uint64_t ctx = 0;
  if (body.contains("options") && body["options"].is_object() && body["options"].contains("context_tokens") &&
      whole(body["options"]["context_tokens"], 1, (double)(1u << 20), ctx))
    req["options"] = {{"num_ctx", ctx}};
  return {rid, req};
}

size_t check_embed_vectors(const json& vecs, size_t want) {
  if (!vecs.is_array() || vecs.size() != want || want == 0 || !vecs[0].is_array()) return 0;
  size_t dims = vecs[0].size();
  if (dims < 1 || dims > EMBED_MAX_DIMS) return 0;
  for (const auto& v : vecs) {
    if (!v.is_array() || v.size() != dims) return 0;
    for (const auto& f : v) {
      if (!f.is_number()) return 0;
      double x = f.get<double>();
      if (!std::isfinite(x) || std::fabs(x) > (double)FLT_MAX) return 0;
    }
  }
  return dims;
}

json pack_embed(const json& answer, size_t want) {
  static const json none;
  const json& vecs = answer.is_object() && answer.contains("embeddings") ? answer["embeddings"] : none;
  size_t dims = check_embed_vectors(vecs, want);
  if (!dims) throw EmbedError("internal", "backend returned invalid embeddings");
  // SECURITY: output bound before the packed vectors are built (CWE-400).
  if (want * dims * 4 > EMBED_MAX_OUT_BYTES) throw EmbedError("resource_exhausted", "embeddings too large");
  json out = json::array();
  std::vector<uint8_t> buf(4 * dims);
  for (const auto& v : vecs) {
    for (size_t j = 0; j < dims; j++) {
      float f = (float)v[j].get<double>();
      uint32_t u;
      std::memcpy(&u, &f, 4);
      // Little-endian on every host, as NODE-SPEC requires.
      for (int k = 0; k < 4; k++) buf[4 * j + k] = (uint8_t)(u >> (8 * k));
    }
    out.push_back(base64_encode(buf));
  }
  uint64_t pt = 0;
  if (answer.contains("prompt_eval_count") && answer["prompt_eval_count"].is_number()) {
    double p = answer["prompt_eval_count"].get<double>();
    if (p > 0 && p < 1e9) pt = (uint64_t)p;
  }
  return {{"dims", dims}, {"vectors_b64", out}, {"prompt_eval_count", pt}};
}
}  // namespace p2p
