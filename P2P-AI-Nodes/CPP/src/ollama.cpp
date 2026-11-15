// Minimal Ollama HTTP client (tags/ps/load/unload/pull/stream).
#include "p2p.hpp"

namespace p2p {
static std::string name_of(const json& m) {
  auto n = st(m, "name");
  return n.empty() ? st(m, "model") : n;
}
static std::string digest_of(const json& m) {
  auto d = st(m, "digest");
  for (auto& c : d) c = (char)tolower((unsigned char)c);
  return d;
}

std::vector<Tag> Ollama::tags() {
  json r = c_.call("GET", "/api/tags", nullptr);
  std::vector<Tag> o;
  if (r.contains("models") && r["models"].is_array())
    for (auto& m : r["models"]) {
      // SECURITY: only a positive whole number that fits in int64 is a size; anything else is "unknown" (CWE-190).
      int64_t size = 0;
      auto it = m.find("size");
      if (it != m.end() && it->is_number_unsigned()) {
        auto u = it->get<uint64_t>();
        if (u <= (uint64_t)INT64_MAX) size = (int64_t)u;
      } else if (it != m.end() && it->is_number_integer() && it->get<int64_t>() > 0) {
        size = it->get<int64_t>();
      }
      o.push_back({name_of(m), digest_of(m), size});
    }
  return o;
}
std::vector<Running> Ollama::ps() {
  json r = c_.call("GET", "/api/ps", nullptr);
  std::vector<Running> o;
  if (r.contains("models") && r["models"].is_array())
    for (auto& m : r["models"]) o.push_back({name_of(m), digest_of(m), (int64_t)num(m, "size_vram"), (int64_t)num(m, "size")});
  return o;
}
void Ollama::keep(const std::string& name, int ka) {
  json b = {{"model", name}, {"prompt", ""}, {"keep_alive", ka}, {"stream", false}};
  c_.call("POST", "/api/generate", &b);
}
void Ollama::pull_stream(const std::string& name, const std::function<bool(const json&)>& f) {
  json b = {{"model", name}, {"stream", true}};
  pc_.stream("/api/pull", b, f);
}
json Ollama::embed(const std::string& name, const json& req) {
  json b = req;
  b["model"] = name;
  return mc_.call("POST", "/api/embed", &b);
}
json Ollama::show(const std::string& name) {
  json b = {{"model", name}};  // SECURITY: only the node's own model name is sent
  return sc_.call("POST", "/api/show", &b, "", MODEL_INFO_MAX_BYTES);
}
void Ollama::remove(const std::string& name) {
  json b = {{"model", name}};
  c_.call("DELETE", "/api/delete", &b);
}
// One breaker for every provider-Ollama client of this node (src/breaker.cpp). The probe is GET /api/version through
// its own client with the same address policy (CWE-918) and a 10 s limit, so one probe of a silent backend cannot
// hang (CWE-400); it never goes through the breaker it closes.
void Ollama::wire_breaker(const std::string& base, bool allow_remote) {
  auto probe = std::make_shared<HttpClient>(base, 10, TlsConfig{}, AddrPolicy{true, allow_remote});
  br_ = std::make_shared<BackendBreaker>([probe] {
    try { probe->call("GET", "/api/version", nullptr); return true; } catch (...) { return false; }
  });
  for (HttpClient* c : {&c_, &pc_, &ec_, &mc_, &sc_}) c->set_breaker(br_);
}

bool Ollama::alive() {
  try { c_.call("GET", "/api/version", nullptr); return true; } catch (...) { return false; }
}

// Maps a run_inference body to /api/chat (messages/tools) or /api/generate. num_predict is always sent (CWE-770).
void Ollama::stream(const std::string& name, const json& cmd, uint64_t num_predict, const std::function<bool(const json&)>& f) {
  json options = json::object();
  const json empty = json::object();
  const json& o = cmd.contains("options") && cmd["options"].is_object() ? cmd["options"] : empty;
  options["num_predict"] = num_predict;
  if (o.contains("temperature") && o["temperature"].is_number()) options["temperature"] = o["temperature"];
  if (num(o, "context_tokens") != 0) options["num_ctx"] = (int64_t)num(o, "context_tokens");
  bool msgs = cmd.contains("messages") && cmd["messages"].is_array() && !cmd["messages"].empty();
  bool tools = cmd.contains("tools") && cmd["tools"].is_array() && !cmd["tools"].empty();
  std::string prompt = st(cmd, "prompt");
  if (msgs || tools) {
    json m = msgs ? cmd["messages"] : json::array({json{{"role", "user"}, {"content", prompt}}});
    json body = {{"model", name}, {"messages", m}, {"stream", true}, {"keep_alive", -1}, {"options", options}};
    if (tools) body["tools"] = cmd["tools"];
    c_.stream("/api/chat", body, f);
    return;
  }
  json body = {{"model", name}, {"prompt", prompt}, {"stream", true}, {"keep_alive", -1}, {"options", options}};
  c_.stream("/api/generate", body, f);
}

// SECURITY: the prompt is the gateway's (signed, validated by parse_eval_job); temperature 0 and a fixed seed make the
// answer repeatable for grading, num_predict bounds the output (CWE-770), and keep_alive -1 leaves the already-loaded
// model as it was: an eval never loads, unloads or pulls a model.
void Ollama::generate(const std::string& name, const std::string& prompt, uint64_t num_predict, const std::function<bool(const json&)>& f,
                      StreamAbort* ab) {
  json body = {{"model", name}, {"prompt", prompt}, {"stream", true}, {"keep_alive", -1},
               {"options", {{"num_predict", num_predict}, {"temperature", 0}, {"seed", 42}}}};
  ec_.stream("/api/generate", body, f, ab);
}
}  // namespace p2p
