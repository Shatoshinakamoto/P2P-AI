// The `model_info` command (NODE-SPEC 3.2 "Model metadata"): an allow-listed record of a loaded model's metadata.
//
// Purpose: the gateway's POST /api/show can describe models that live only on contributor nodes (family, size,
// quantization, capabilities, context length). Same behaviour as the Go (model_info.go), Python
// (p2pnode/model_info.py), TypeScript (src/model_info.ts) and Rust (src/model_info.rs) nodes.
//
// Inputs: a verified model_info{request_id, model_digest, origin?}; node.cpp has already applied the run_inference
// policy to it.
// Outputs: {details{...}, model_info{...}, capabilities[]}.
// Trust boundary: the backend's /api/show answer is untrusted (a shared or remote Ollama). It is reduced to an
// allow-list; the modelfile, template, parameters, license and tokenizer data are never sent (they can name paths on
// this machine and are large; CWE-200, CWE-400).
//
// Security controls:
//   - request_id pattern (CWE-20); at most MODEL_INFO_MAX_RUNNING at once, a 10 s timeout and a 4 MiB answer bound on
//     the backend call (CWE-400, CWE-770);
//   - only allow-listed keys with fixed patterns, whole numbers and known capability words pass (CWE-20, CWE-116);
//     the gateway checks the same rules again;
//   - fixed error messages; nothing of the backend's error is echoed (CWE-209).
// Dependencies: nlohmann/json (already used by the node). The patterns are checked by hand (no std::regex).
#include <cmath>

#include "p2p.hpp"

namespace p2p {
namespace {
constexpr size_t kMaxEntries = 16, kMaxFamilies = 8;
const char* const kCapabilities[] = {"completion", "tools", "insert", "vision", "embedding", "thinking"};
const char* const kNumericFields[] = {"context_length", "embedding_length", "block_count", "attention.head_count",
                                      "attention.head_count_kv", "feed_forward_length", "vocab_size"};

// True when every byte of s passes ok and its length is lo..hi.
template <typename F>
bool chars(const std::string& s, size_t lo, size_t hi, F ok) {
  if (s.size() < lo || s.size() > hi) return false;
  for (unsigned char c : s)
    if (!ok(c)) return false;
  return true;
}
bool lower_word(unsigned char c) { return (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_'; }
bool arch_char(unsigned char c) { return lower_word(c) || c == '-'; }
bool alnum(unsigned char c) { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9'); }
bool family_char(unsigned char c) { return alnum(c) || c == '_' || c == '.' || c == '-'; }
bool quant_char(unsigned char c) { return alnum(c) || c == '_'; }
bool digit(unsigned char c) { return c >= '0' && c <= '9'; }

// ^[0-9]{1,6}(\.[0-9]{1,3})?[KMBT]?$
bool param_size(std::string s) {
  if (!s.empty() && std::string("KMBT").find(s.back()) != std::string::npos) s.pop_back();
  auto dot = s.find('.');
  if (dot == std::string::npos) return chars(s, 1, 6, digit);
  return chars(s.substr(0, dot), 1, 6, digit) && chars(s.substr(dot + 1), 1, 3, digit);
}

// <arch>.<numeric field>, the arch pattern before the first dot.
bool numeric_key(const std::string& k) {
  auto dot = k.find('.');
  if (dot == std::string::npos || !chars(k.substr(0, dot), 1, 32, arch_char)) return false;
  std::string field = k.substr(dot + 1);
  for (auto f : kNumericFields)
    if (field == f) return true;
  return false;
}

// A JSON number that is a whole number 0 to 2^53; writes it to out.
bool whole(const json& v, json& out) {
  if (v.is_number_unsigned()) {
    auto u = v.get<uint64_t>();
    if (u >= (uint64_t(1) << 53)) return false;
    out = u;
    return true;
  }
  if (v.is_number_integer()) {
    auto i = v.get<int64_t>();
    if (i < 0 || i >= (int64_t(1) << 53)) return false;
    out = i;
    return true;
  }
  if (v.is_number_float()) {
    double f = v.get<double>();
    if (!std::isfinite(f) || f < 0 || f >= 9007199254740992.0 || f != std::floor(f)) return false;
    out = (uint64_t)f;
    return true;
  }
  return false;
}
}  // namespace

bool model_info_valid_id(const json& body) {
  if (!body.is_object() || !body.contains("request_id") || !body["request_id"].is_string()) return false;
  return chars(body["request_id"].get<std::string>(), 1, 64, [](unsigned char c) { return alnum(c) || c == '_' || c == '-'; });
}

json reduce_model_info(const json& answer) {
  json details = json::object(), info = json::object(), caps = json::array();
  if (answer.is_object()) {
    auto d = answer.find("details");
    if (d != answer.end() && d->is_object()) {
      auto str = [&](const char* k) -> std::string {
        auto it = d->find(k);
        return it != d->end() && it->is_string() ? it->get<std::string>() : std::string();
      };
      if (chars(str("format"), 1, 16, lower_word)) details["format"] = str("format");
      if (chars(str("family"), 1, 32, family_char)) details["family"] = str("family");
      if (param_size(str("parameter_size"))) details["parameter_size"] = str("parameter_size");
      if (chars(str("quantization_level"), 1, 16, quant_char)) details["quantization_level"] = str("quantization_level");
      auto fams = d->find("families");
      if (fams != d->end() && fams->is_array()) {
        json ok = json::array();
        for (auto& f : *fams)
          if (ok.size() < kMaxFamilies && f.is_string() && chars(f.get<std::string>(), 1, 32, family_char)) ok.push_back(f);
        if (!ok.empty()) details["families"] = ok;
      }
    }
    auto m = answer.find("model_info");
    if (m != answer.end() && m->is_object()) {
      for (auto it = m->begin(); it != m->end() && info.size() < kMaxEntries; ++it) {
        const std::string& k = it.key();
        json n;
        if (k == "general.architecture") {
          if (it->is_string() && chars(it->get<std::string>(), 1, 32, arch_char)) info[k] = *it;
        } else if ((k == "general.parameter_count" || numeric_key(k)) && whole(*it, n)) {
          info[k] = n;
        }
      }
    }
    auto c = answer.find("capabilities");
    if (c != answer.end() && c->is_array()) {
      for (auto& x : *c) {
        if (!x.is_string()) continue;
        std::string s = x.get<std::string>();
        bool known = false;
        for (auto k : kCapabilities) known = known || s == k;
        if (known && std::find(caps.begin(), caps.end(), x) == caps.end()) caps.push_back(s);
      }
    }
  }
  return {{"details", details}, {"model_info", info}, {"capabilities", caps}};
}
}  // namespace p2p
