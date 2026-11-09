// Policy engine (NODE-SPEC section 4). SECURITY: default deny, closed op set (CWE-862), hard cap of 2 loaded models.
#include <algorithm>
#include "p2p.hpp"

namespace p2p {
namespace {
std::vector<std::string> strs(const json& v, const char* k) {
  std::vector<std::string> o;
  auto it = v.find(k);
  if (it != v.end() && it->is_array())
    for (auto& x : *it)
      if (x.is_string()) o.push_back(x.get<std::string>());
  return o;
}
bool has(const std::vector<std::string>& v, const std::string& s) { return std::find(v.begin(), v.end(), s) != v.end(); }
}  // namespace

Policy Policy::from_json(const json& v) {
  Policy p;
  auto e = v.find("enabled");
  p.enabled = e != v.end() && e->is_boolean() && e->get<bool>();
  p.mode = st(v, "mode");
  p.trusted_gateways = strs(v, "trusted_gateways");
  p.allowed_digests = strs(v, "allowed_digests");
  p.max_loaded_models = (size_t)std::max(0.0, num(v, "max_loaded_models"));
  p.max_context_tokens = num(v, "max_context_tokens");
  p.max_gpu_util_pct = num(v, "max_gpu_util_pct");
  p.max_cpu_util_pct = num(v, "max_cpu_util_pct");
  p.max_temp_c = num(v, "max_temp_c");
  p.max_ram_util_pct = num(v, "max_ram_util_pct");
  return p;
}
PState PState::from_json(const json& v) {
  PState s;
  s.loaded = strs(v, "loaded");
  s.gpu_util_pct = num(v, "gpu_util_pct");
  s.cpu_util_pct = num(v, "cpu_util_pct");
  s.temp_c = num(v, "temp_c");
  s.ram_util_pct = num(v, "ram_util_pct");
  auto m = v.find("mem_free_bytes");
  s.mem_free_bytes = m != v.end() && m->is_number_integer() ? m->get<int64_t>() : -1;
  return s;
}
PRequest PRequest::from_json(const json& v) {
  PRequest r;
  r.gateway_id = st(v, "gateway_id");
  r.op = st(v, "op");
  r.model_digest = st(v, "model_digest");
  r.origin = st(v, "origin");
  r.context_tokens = num(v, "context_tokens");
  auto m = v.find("model_size_bytes");
  r.model_size_bytes = m != v.end() && m->is_number_integer() ? m->get<int64_t>() : 0;
  return r;
}

bool is_hex_digest(const std::string& s) {
  return s.size() == 64 && std::all_of(s.begin(), s.end(), [](char c) { return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'); });
}

// GPU, CPU or RAM use, or temperature, above its limit (equal passes).
static bool overloaded(const Policy& p, const PState& s) {
  return s.gpu_util_pct > p.max_gpu_util_pct || s.cpu_util_pct > p.max_cpu_util_pct || s.temp_c > p.max_temp_c ||
         s.ram_util_pct > p.max_ram_util_pct;
}

// SECURITY: resource admission refuses gateway overcommit: no new model is loaded on an overloaded host or when it
// can't fit in free RAM + VRAM (NODE-SPEC section 4; CWE-770, CWE-400).
std::string authorize(const Policy& p, const PRequest& r, const PState& s) {
  if (!p.enabled || p.mode == "DISABLED") return "disabled";
  if (!has(p.trusted_gateways, r.gateway_id)) return "untrusted_gateway";
  bool loaded = has(s.loaded, r.model_digest);
  if (r.op == "HEALTH_CHECK" || r.op == "CANCEL_JOB") return "ok";
  if (r.op == "LOAD_MODEL") {
    if (!is_hex_digest(r.model_digest)) return "bad_digest";
    if (!has(p.allowed_digests, r.model_digest)) return "model_not_allowed";
    if (!loaded && s.loaded.size() >= std::min(p.max_loaded_models, HARD_MAX_MODELS)) return "too_many_models";
    if (!loaded) {  // loading an already loaded model is a no-op, so it needs no capacity
      if (overloaded(p, s)) return "overloaded";
      if (s.mem_free_bytes >= 0 && r.model_size_bytes > s.mem_free_bytes) return "insufficient_memory";
    }
    return "ok";
  }
  if (r.op == "UNLOAD_MODEL") return loaded ? "ok" : "not_loaded";
  if (r.op == "RUN_INFERENCE") {
    std::string o = r.origin.empty() ? "public" : r.origin;
    std::vector<std::string> allowed;
    bool restrict_ = true;
    if (p.mode == "PRIVATE") allowed = {"owner"};
    else if (p.mode == "TRUSTED") allowed = {"owner", "trusted"};
    else if (p.mode == "ADMIN_ONLY") allowed = {"admin"};
    else restrict_ = false;
    if (restrict_ && !has(allowed, o)) return "origin_denied";
    if (!loaded) return "not_loaded";
    if (r.context_tokens < 0 || r.context_tokens > p.max_context_tokens) return "context_too_large";
    if (overloaded(p, s)) return "overloaded";
    return "ok";
  }
  return "unknown_op";  // SECURITY: anything outside the closed set is denied
}
}  // namespace p2p
