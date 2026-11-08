// Job executor: validation, decompression, rate limiting, streaming from Ollama (NODE-SPEC 3.2, 3.3, 6, 7).
//
// Security controls: job admission limits (token bucket, concurrency), prompt size caps, and the output-token cap
// (output_token_limit; NODE-SPEC 7, vectors "max_tokens"), which bounds how long one job can hold the GPU no matter
// what the gateway asks for (CWE-770, NIST SP 800-53 SC-6).
#include <algorithm>
#include <chrono>
#include <cmath>
#include <stdexcept>
#include "p2p.hpp"

namespace p2p {
using clk = std::chrono::steady_clock;

RateLimiter::RateLimiter(uint32_t per_min, std::function<double()> clock) : per_min_(per_min), tokens_(per_min), clock_(clock) {
  if (!clock_) {
    auto start = clk::now();
    clock_ = [start] { return std::chrono::duration<double>(clk::now() - start).count(); };
  }
  last_ = clock_();
}
bool RateLimiter::allow() {
  std::lock_guard<std::mutex> g(mu_);
  double now = clock_();
  tokens_ = std::min(per_min_, tokens_ + (now - last_) * (per_min_ / 60.0));
  last_ = now;
  if (tokens_ >= 1.0) { tokens_ -= 1.0; return true; }
  return false;
}

// Decompresses prompt + files (hash-verified, size-capped) into one prompt string.
std::string prepare_prompt(const json& body, size_t max_dec, size_t max_prompt) {
  std::string out = st(body, "prompt");
  std::string z = st(body, "prompt_gzip_b64");
  if (!z.empty()) {
    auto d = decompress_b64(z, max_dec);
    out.assign(d.begin(), d.end());
  }
  if (body.contains("files") && body["files"].is_array()) {
    for (auto& f : body["files"]) {
      auto data = decompress_b64(st(f, "gzip_b64"), max_dec);
      std::string h = st(f, "sha256");
      if (!h.empty() && sha256_hex(data) != h) throw std::runtime_error("file hash mismatch");
      out += "\n\n[file: " + st(f, "name").substr(0, 128) + "]\n" + std::string(data.begin(), data.end());
    }
  }
  if (out.size() > max_prompt) throw std::runtime_error("prompt too large");
  bool has_msgs = body.contains("messages") && body["messages"].is_array() && !body["messages"].empty();
  bool blank = out.find_first_not_of(" \t\r\n") == std::string::npos;
  if (!has_msgs && blank) throw std::runtime_error("empty prompt");
  return out;
}

Executor::Executor(const Config& cfg, std::shared_ptr<Ollama> ol, Emit emit)
    : cfg_(cfg), ol_(std::move(ol)), emit_(std::move(emit)), limiter_(cfg.rate_limit_per_min) {
  counters_ = {{"jobs_ok", 0}, {"jobs_failed", 0}, {"jobs_rejected", 0}};
}
void Executor::count(const std::string& k) {
  std::lock_guard<std::mutex> g(mu_);
  counters_[k]++;
}
json Executor::counters() {
  std::lock_guard<std::mutex> g(mu_);
  return json(counters_);
}
std::string Executor::admit(const std::string& id) {
  bool ok;
  {
    std::lock_guard<std::mutex> g(mu_);
    ok = active_.size() < cfg_.max_concurrent_jobs && !active_.count(id) && limiter_.allow();
    if (ok) active_[id] = false;
  }
  if (!ok) { count("jobs_rejected"); return "resource_exhausted"; }
  return "";
}
void Executor::cancel(const std::string& id) {
  std::lock_guard<std::mutex> g(mu_);
  auto it = active_.find(id);
  if (it != active_.end()) it->second = true;
}
bool Executor::is_cancelled(const std::string& id) {
  std::lock_guard<std::mutex> g(mu_);
  auto it = active_.find(id);
  return it != active_.end() && it->second;
}
size_t Executor::active_jobs() {
  std::lock_guard<std::mutex> g(mu_);
  return active_.size();
}
void Executor::fail(const std::string& id, const std::string& code, const std::string& msg) {
  count("jobs_failed");
  emit_(id, {{"type", "error"}, {"error", {{"code", code}, {"message", msg}}}});
}

uint64_t output_token_limit(const json& options, uint64_t limit) {
  if (options.is_null()) return limit;
  if (!options.is_object()) throw std::invalid_argument("options must be an object");
  auto it = options.find("max_tokens");
  if (it == options.end() || it->is_null()) return limit;
  // SECURITY: nlohmann::json keeps booleans and strings out of is_number(), so true and "100" are refused here.
  if (!it->is_number()) throw std::invalid_argument("options.max_tokens must be a whole number");
  double v = it->get<double>();
  if (!std::isfinite(v) || std::floor(v) != v) throw std::invalid_argument("options.max_tokens must be a whole number");
  if (v < 1) throw std::invalid_argument("options.max_tokens must be at least 1");
  // Compared as double before the cast so 1e30 cannot overflow uint64_t.
  return v >= (double)limit ? limit : (uint64_t)v;
}

// Runs an admitted job to completion and always releases its slot.
void Executor::run(const std::string& id, const std::string& model, json body) {
  try { run_inner(id, model, body); } catch (...) { fail(id, "internal", "job failed"); }
  std::lock_guard<std::mutex> g(mu_);
  active_.erase(id);
}

void Executor::run_inner(const std::string& id, const std::string& model, json& body) {
  emit_(id, {{"type", "scheduled"}});
  uint64_t limit = 0;
  try {
    body["prompt"] = prepare_prompt(body, cfg_.max_decompressed_bytes, cfg_.max_prompt_bytes);
    // SECURITY: checked before Ollama is called; the result is always sent as num_predict (CWE-770).
    limit = output_token_limit(body.contains("options") ? body["options"] : json(), cfg_.max_output_tokens);
  } catch (const std::exception& e) {
    return fail(id, "invalid_argument", e.what());
  }
  std::string text;
  std::vector<std::string> pending;
  uint64_t tokens = 0;
  auto last = clk::now();
  bool cancelled = false;
  auto flush = [&] {
    std::string j;
    for (auto& p : pending) j += p;
    emit_(id, {{"type", "token"}, {"token", j}});
    pending.clear();
    last = clk::now();
  };
  try {
    ol_->stream(model, body, limit, [&](const json& ch) {
      if (is_cancelled(id)) { cancelled = true; return false; }
      json msg = ch.contains("message") && ch["message"].is_object() ? ch["message"] : json::object();
      std::string tok = st(ch, "response");
      if (tok.empty()) tok = st(msg, "content");
      if (msg.contains("tool_calls") && msg["tool_calls"].is_array() && !msg["tool_calls"].empty())
        emit_(id, {{"type", "token"}, {"token", ""}, {"tool_calls", msg["tool_calls"]}});
      if (!tok.empty()) { text += tok; pending.push_back(tok); tokens++; }
      bool done = ch.contains("done") && ch["done"].is_boolean() && ch["done"].get<bool>();
      if (pending.size() >= 8 || (!pending.empty() && (clk::now() - last > std::chrono::milliseconds(200) || done))) flush();
      if (done) {
        if (ch.contains("eval_count") && ch["eval_count"].is_number_unsigned()) tokens = ch["eval_count"].get<uint64_t>();
        return false;
      }
      // SECURITY: the backend ignored num_predict; stop reading (the request is aborted) so the cap holds.
      return tokens < limit;
    });
  } catch (...) {
    return fail(id, "internal", "inference backend error");  // SECURITY: no internals leaked
  }
  if (cancelled) return fail(id, "cancelled", "job cancelled");
  if (!pending.empty()) flush();
  auto raw = bytes(text);
  json ev = {{"type", "completed"}, {"tokens", tokens}, {"result_sha256", sha256_hex(raw)}};
  if (cfg_.compress_results && raw.size() >= cfg_.compress_min_bytes) ev["result_gzip_b64"] = compress_b64(raw);
  emit_(id, ev);
  count("jobs_ok");
}
}  // namespace p2p
