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

// GETs path (/api/tags or /api/ps) within the status bound and remembers the answer (StatusBounds in p2p.hpp).
// A read time-out returns the last good answer when it is at most stale_ms old; any other error (backend down, breaker
// open, a lookup or connect that failed) is thrown at once, so a dead backend still fails fast.
// Security: bounded wait (CWE-400); the cached answer is this node's own earlier reading, never older than stale_ms,
// and the policy still checks every job against it (NIST AC-3). The node never advertises models from a backend it
// cannot reach: an open breaker is never hidden behind the cache (fail closed, NIST SI-17). The lock is not held
// during the request, so two loops reading at once never wait on each other.
json Ollama::status_read(const std::string& path) {
  using clock = std::chrono::steady_clock;
  using ms = std::chrono::milliseconds;
  json hit;
  bool fresh = false;
  {
    std::lock_guard<std::mutex> g(status_mu_);
    auto now = clock::now();
    auto it = status_good_.find(path);
    if (it != status_good_.end() && now - it->second.first <= ms(bounds_.stale_ms)) {
      hit = it->second.second;
      fresh = true;
    }
    auto t = status_timed_out_.find(path);
    bool recent_timeout = t != status_timed_out_.end() && now - t->second < ms(bounds_.retry_ms);
    // The backend was too slow a moment ago: do not wait for it again yet.
    if (fresh && recent_timeout && !down()) return hit;
  }
  try {
    json r = (fresh ? qc_ : qcold_).call("GET", path, nullptr);
    std::lock_guard<std::mutex> g(status_mu_);
    status_good_[path] = {clock::now(), r};
    status_timed_out_.erase(path);
    return r;
  } catch (const HttpErr& e) {
    if (std::string(e.what()) != READ_TIMEOUT) throw;
    {
      std::lock_guard<std::mutex> g(status_mu_);
      status_timed_out_[path] = clock::now();
    }
    if (fresh && !down()) return hit;
    throw;
  }
}

std::vector<Tag> Ollama::tags() {
  json r = status_read("/api/tags");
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
  json r = status_read("/api/ps");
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
  for (HttpClient* c : {&c_, &pc_, &ec_, &mc_, &sc_, &qc_, &qcold_}) c->set_breaker(br_);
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
