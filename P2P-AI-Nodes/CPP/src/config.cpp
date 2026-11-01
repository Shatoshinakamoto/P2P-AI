// Config parsing/validation (NODE-SPEC section 2). SECURITY: fail closed on unsupported TLS settings and https URLs (CWE-295).
#include <fstream>
#include <sstream>
#include "p2p.hpp"

namespace p2p {

std::string st(const json& v, const char* k) {
  if (!v.is_object()) return "";
  auto it = v.find(k);
  return it != v.end() && it->is_string() ? it->get<std::string>() : "";
}
double num(const json& v, const char* k, double d) {
  if (!v.is_object()) return d;
  auto it = v.find(k);
  return it != v.end() && it->is_number() ? it->get<double>() : d;
}
std::string dumps(const json& j) { return j.dump(-1, ' ', false, json::error_handler_t::replace); }

namespace {
using std::runtime_error;
const json* get(const json& v, const char* k) {
  auto it = v.find(k);
  return it == v.end() || it->is_null() ? nullptr : &*it;
}
std::string S(const json& v, const char* k, const std::string& d) {
  auto p = get(v, k);
  if (!p) return d;
  if (!p->is_string()) throw runtime_error(std::string(k) + " must be a string");
  return p->get<std::string>();
}
double F(const json& v, const char* k, double d) {
  auto p = get(v, k);
  if (!p) return d;
  if (!p->is_number()) throw runtime_error(std::string(k) + " must be a number");
  return p->get<double>();
}
bool B(const json& v, const char* k, bool d) {
  auto p = get(v, k);
  if (!p) return d;
  if (!p->is_boolean()) throw runtime_error(std::string(k) + " must be a boolean");
  return p->get<bool>();
}
}  // namespace

Config parse_config(const std::string& text) {
  json v = json::parse(text, nullptr, false);
  if (v.is_discarded()) throw runtime_error("invalid json");
  if (!v.is_object()) throw runtime_error("config must be an object");
  if (auto t = get(v, "tls")) {
    for (const char* k : {"ca_file", "client_cert_file", "client_key_file", "pin_sha256"})
      if (!st(*t, k).empty())
        throw runtime_error(std::string("tls.") + k + " is not supported by the C++ build (see README); use a TLS sidecar or another language");
  }
  json hw = get(v, "hardware") ? *get(v, "hardware") : json::object();
  Config c;
  c.node_name = S(v, "node_name", "");
  c.gateway_url = S(v, "gateway_url", "");
  c.gateway_id = S(v, "gateway_id", "");
  c.gateway_public_key_hex = S(v, "gateway_public_key_hex", "");
  for (auto& ch : c.gateway_public_key_hex) ch = (char)tolower((unsigned char)ch);
  c.identity_key_file = S(v, "identity_key_file", "node.key");
  c.ollama_url = S(v, "ollama_url", "http://127.0.0.1:11434");
  c.mode = S(v, "mode", "PUBLIC");
  double mlm = F(v, "max_loaded_models", 2);
  if (mlm < 0) throw runtime_error("max_loaded_models must be >= 0");
  c.max_loaded_models = (size_t)mlm;
  if (auto a = get(v, "allowed_models")) {
    if (!a->is_array()) throw runtime_error("allowed_models must be a list");
    for (auto& x : *a)
      if (x.is_string()) c.allowed_models.push_back(x.get<std::string>());
  }
  c.allow_pull = B(v, "allow_pull", false);
  c.max_context_tokens = F(v, "max_context_tokens", 8192);
  c.max_gpu_util_pct = F(v, "max_gpu_util_pct", 95);
  c.max_cpu_util_pct = F(v, "max_cpu_util_pct", 95);
  c.max_temp_c = F(v, "max_temp_c", 85);
  c.heartbeat_interval_s = F(v, "heartbeat_interval_s", 5);
  c.rate_limit_per_min = (uint32_t)F(v, "rate_limit_per_min", 60);
  c.max_concurrent_jobs = (size_t)F(v, "max_concurrent_jobs", 2);
  c.compress_min_bytes = (size_t)F(v, "compress_min_bytes", 1024);
  c.compress_results = B(v, "compress_results", true);
  c.max_decompressed_bytes = (size_t)F(v, "max_decompressed_bytes", 16.0 * 1024 * 1024);
  c.max_prompt_bytes = (size_t)F(v, "max_prompt_bytes", 1024.0 * 1024);
  c.status_listen = S(v, "status_listen", "127.0.0.1:8081");
  c.hw_cpu_cores = (size_t)F(hw, "cpu_cores", 0);
  c.hw_ram_gb = F(hw, "ram_gb", 0);
  if (auto g = get(hw, "gpus"))
    if (g->is_array())
      for (auto& x : *g) {
        c.hw_gpu_vram_gb.push_back(num(x, "vram_gb"));
        c.hw_gpu_vendors.push_back(x.is_object() && x.contains("vendor") && x["vendor"].is_string() ? x["vendor"].get<std::string>() : "");
      }

  if (c.node_name.empty() || c.gateway_url.empty() || c.gateway_id.empty()) throw runtime_error("node_name, gateway_url and gateway_id are required");
  auto plain = [](const std::string& u) { return u.rfind("http://", 0) == 0; };
  if (!plain(c.gateway_url)) throw runtime_error("gateway_url must be http:// (this build has no TLS; use a TLS sidecar)");
  if (!plain(c.ollama_url)) throw runtime_error("ollama_url must be http://");
  std::vector<uint8_t> k;
  if (c.gateway_public_key_hex.size() != 64 || !hex_decode(c.gateway_public_key_hex, k)) throw runtime_error("gateway_public_key_hex must be 64 hex chars");
  if (c.mode != "PUBLIC" && c.mode != "PRIVATE" && c.mode != "TRUSTED" && c.mode != "ADMIN_ONLY" && c.mode != "DISABLED") throw runtime_error("mode invalid");
  struct { const char* n; double v; } pos[] = {{"max_context_tokens", c.max_context_tokens}, {"rate_limit_per_min", (double)c.rate_limit_per_min},
      {"max_concurrent_jobs", (double)c.max_concurrent_jobs}, {"compress_min_bytes", (double)c.compress_min_bytes},
      {"max_decompressed_bytes", (double)c.max_decompressed_bytes}, {"max_prompt_bytes", (double)c.max_prompt_bytes},
      {"heartbeat_interval_s", c.heartbeat_interval_s}};
  for (auto& p : pos)
    if (p.v <= 0) throw runtime_error(std::string(p.n) + " must be > 0");
  return c;
}

Config load_config(const std::string& file) {
  std::string p = file;
  if (p.empty()) {
    const char* e = std::getenv("P2P_NODE_CONFIG");
    if (!e) throw std::runtime_error("--config or P2P_NODE_CONFIG required");
    p = e;
  }
  std::ifstream f(p, std::ios::binary);
  if (!f) throw std::runtime_error("cannot read config");
  std::stringstream ss;
  ss << f.rdbuf();
  Config c = parse_config(ss.str());
  // Relative key path is resolved next to the config file.
  auto isabs = [](const std::string& s) { return !s.empty() && (s[0] == '/' || s[0] == '\\' || (s.size() > 1 && s[1] == ':')); };
  if (!isabs(c.identity_key_file)) {
    size_t i = p.find_last_of("/\\");
    if (i != std::string::npos) c.identity_key_file = p.substr(0, i + 1) + c.identity_key_file;
  }
  return c;
}
}  // namespace p2p
