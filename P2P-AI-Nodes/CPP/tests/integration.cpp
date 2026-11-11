// Integration tests: node under test talks over loopback HTTP to a mock gateway and a mock Ollama.
#include <httplib.h>
#include <algorithm>
#include <atomic>
#include <chrono>
#include <condition_variable>
#include <map>
#include <cstdlib>
#include <filesystem>
#include <sstream>
#include <thread>
#include "../src/p2p.hpp"
#include "test.hpp"

using namespace p2p;

namespace {
const std::string D1(64, 'a'), D2(64, 'b'), D3(64, 'c');

int64_t unix_now() { return std::chrono::duration_cast<std::chrono::seconds>(std::chrono::system_clock::now().time_since_epoch()).count(); }

// Runs an httplib server on an ephemeral loopback port.
struct Srv {
  httplib::Server s;
  std::thread th;
  int port = 0;
  void start() {
    port = s.bind_to_any_port("127.0.0.1");
    th = std::thread([this] { s.listen_after_bind(); });
    s.wait_until_ready();
  }
  ~Srv() { s.stop(); if (th.joinable()) th.join(); }
  std::string url() const { return "http://127.0.0.1:" + std::to_string(port); }
};

struct MockOllama : Srv {
  std::mutex mu;
  std::vector<Running> loaded;
  std::vector<Tag> tags{{"llama3.2:1b", D1}, {"llama3.2:3b", D2}, {"qwen2.5:7b", D3}};
  std::vector<json> chats, gens;  // gens: /api/generate bodies with a prompt (inference requests)
  // Lifecycle knobs (NODE-SPEC 11): chunk_delay_ms streams one line at a time with a pause between lines; hang_ms
  // waits before the first line (a job stuck inside Ollama).
  std::atomic<int> chunk_delay_ms{0}, hang_ms{0};
  // Streamed /api/pull (NODE-SPEC 4.1): pull_events are sent one line at a time; the model pull_name is installed
  // (size pull_size) when the "success" line goes out. pull_silence_ms pauses before "success" (a checksum phase).
  std::vector<json> pull_events;
  std::string pull_name = "llama3.1:8b", pull_digest = std::string(64, 'e');
  int64_t pull_size = 1000;
  std::atomic<int> pull_silence_ms{0}, pulls{0}, deletes{0};
  // Added to the final /api/generate chunk (Ollama's backend timings; NODE-SPEC 3.3 tests). Guarded by mu.
  json timings = json::object();
  MockOllama() {
    s.Post("/api/pull", [this](const httplib::Request&, httplib::Response& r) {
      pulls++;
      std::vector<json> ev;
      { std::lock_guard<std::mutex> g(mu); ev = pull_events; }
      auto idx = std::make_shared<size_t>(0);  // the provider's offset argument counts bytes, not lines
      r.set_chunked_content_provider("application/x-ndjson", [this, ev, idx](size_t, httplib::DataSink& sink) {
        if (*idx >= ev.size()) { sink.done(); return true; }
        const json& e = ev[(*idx)++];
        if (e.value("status", "") == "success") {
          std::this_thread::sleep_for(std::chrono::milliseconds(pull_silence_ms.load()));
          std::lock_guard<std::mutex> g(mu);
          tags.push_back({pull_name, pull_digest, pull_size});
        }
        std::string line = e.dump() + "\n";
        std::this_thread::sleep_for(std::chrono::milliseconds(20));
        if (!sink.is_writable() || !sink.write(line.data(), line.size())) return false;
        return true;
      });
    });
    s.Delete("/api/delete", [this](const httplib::Request& q, httplib::Response& r) {
      deletes++;
      json b = json::parse(q.body);
      std::lock_guard<std::mutex> g(mu);
      tags.erase(std::remove_if(tags.begin(), tags.end(), [&](const Tag& t) { return t.name == b["model"]; }), tags.end());
      r.set_content("{}", "application/json");
    });
    s.Get("/api/tags", [this](const httplib::Request&, httplib::Response& r) {
      json a = json::array();
      std::lock_guard<std::mutex> g(mu);
      for (auto& t : tags) a.push_back({{"name", t.name}, {"digest", t.digest}, {"size", t.size ? t.size : 1000}});
      r.set_content(json{{"models", a}}.dump(), "application/json");
    });
    s.Get("/api/ps", [this](const httplib::Request&, httplib::Response& r) {
      std::lock_guard<std::mutex> g(mu);
      json a = json::array();
      for (auto& m : loaded) a.push_back({{"name", m.name}, {"digest", m.digest}, {"size_vram", m.vram_bytes}, {"size", m.size}});
      r.set_content(json{{"models", a}}.dump(), "application/json");
    });
    s.Post("/api/generate", [this](const httplib::Request& q, httplib::Response& r) {
      json b = json::parse(q.body);
      std::string name = b["model"], prompt = b.value("prompt", "");
      if (prompt.empty()) {
        std::lock_guard<std::mutex> g(mu);
        loaded.erase(std::remove_if(loaded.begin(), loaded.end(), [&](const Running& m) { return m.name == name; }), loaded.end());
        if (b["keep_alive"] != 0) {
          std::string d;
          for (auto& t : tags) if (t.name == name) d = t.digest;
          loaded.push_back({name, d, 1000, 2000});
        }
        r.set_content("{\"done\":true}", "application/json");
        return;
      }
      { std::lock_guard<std::mutex> g(mu); gens.push_back(b); }
      std::string out, w;
      std::vector<std::string> words;
      std::stringstream ss("echo:" + prompt);
      while (ss >> w) words.push_back(w + " ");
      for (auto& x : words) out += json{{"response", x}, {"done", false}}.dump() + "\n";
      json fin = {{"response", ""}, {"done", true}, {"eval_count", words.size()}};
      { std::lock_guard<std::mutex> g(mu); fin.update(timings); }
      out += fin.dump() + "\n";
      int delay = chunk_delay_ms, hang = hang_ms;
      if (!delay && !hang) return r.set_content(out, "application/x-ndjson");
      // Slow stream: one chunk per line, so the node sees each token as it is sent and can stop mid-stream.
      auto lines = std::make_shared<std::vector<std::string>>();
      std::stringstream ls(out);
      for (std::string l; std::getline(ls, l);) lines->push_back(l + "\n");
      r.set_chunked_content_provider("application/x-ndjson", [lines, delay, hang](size_t, httplib::DataSink& sink) {
        std::this_thread::sleep_for(std::chrono::milliseconds(hang));
        for (auto& l : *lines) {
          if (!sink.is_writable() || !sink.write(l.data(), l.size())) return false;  // the node hung up
          std::this_thread::sleep_for(std::chrono::milliseconds(delay));
        }
        sink.done();
        return true;
      });
    });
    s.Post("/api/chat", [this](const httplib::Request& q, httplib::Response& r) {
      json b = json::parse(q.body);
      { std::lock_guard<std::mutex> g(mu); chats.push_back(b); }
      std::string out;
      if (b.contains("tools")) {
        json tc = json::array({json{{"function", {{"name", "get_weather"}, {"arguments", {{"city", "Paris"}}}}}}});
        out += json{{"message", {{"role", "assistant"}, {"content", ""}, {"tool_calls", tc}}}, {"done", false}}.dump() + "\n";
      } else {
        out += json{{"message", {{"role", "assistant"}, {"content", "hi "}}}, {"done", false}}.dump() + "\n";
        out += json{{"message", {{"role", "assistant"}, {"content", "there"}}}, {"done", false}}.dump() + "\n";
      }
      out += json{{"message", {{"role", "assistant"}, {"content", ""}}}, {"done", true}}.dump() + "\n";
      r.set_content(out, "application/x-ndjson");
    });
    start();
  }
  void set_loaded(const std::vector<Running>& l) { std::lock_guard<std::mutex> g(mu); loaded = l; }
  size_t loaded_count() { std::lock_guard<std::mutex> g(mu); return loaded.size(); }
  size_t chat_count() { std::lock_guard<std::mutex> g(mu); return chats.size(); }
  std::vector<json> generate_bodies() { std::lock_guard<std::mutex> g(mu); return gens; }
};

struct MockGateway : Srv {
  Identity gw{std::vector<uint8_t>(32, 7)};
  std::string gid = "gw-1";
  std::mutex mu;
  std::vector<json> queue, events, results, caps;
  std::string token = "tok-1";
  std::vector<uint8_t> node_pub;
  std::atomic<int> hellos{0}, heartbeats{0};
  std::atomic<bool> bad_gid{false}, reject_next{false};
  int counter = 0;
  // Lifecycle knobs (NODE-SPEC 11), guarded by mu: the next fail_terminal terminal events and the next fail_results
  // command results get fail_status; every attempt is counted per job id / command id.
  int fail_terminal = 0, fail_results = 0, fail_status = 503;
  std::map<std::string, int> terminal_attempts, result_attempts;

  MockGateway() {
    s.Post("/v1/node/hello", [this](const httplib::Request& q, httplib::Response& r) {
      json b = json::parse(q.body);
      hex_decode(b["identity"]["public_key_hex"], node_pub);
      hex_decode(b["client_nonce_hex"], cn_);
      hellos++;
      sn_ = std::vector<uint8_t>(32, 9);
      r.set_content(json{{"gateway_id", bad_gid ? "evil" : gid}, {"server_nonce_hex", hex_encode(sn_)}}.dump(), "application/json");
    });
    s.Post("/v1/node/auth", [this](const httplib::Request& q, httplib::Response& r) {
      json b = json::parse(q.body);
      std::vector<uint8_t> sig;
      hex_decode(b["signature_hex"], sig);
      if (!verify_signature(node_pub, auth_bytes(cn_, sn_, gid), sig)) { r.status = 401; return; }
      r.set_content(json{{"session_token", token}}.dump(), "application/json");
    });
    auto guarded = [this](const char* path, std::function<json(const json&)> fn) {
      s.Post(path, [this, fn](const httplib::Request& q, httplib::Response& r) {
        if (reject_next.exchange(false) || q.get_header_value("Authorization") != "Bearer " + token) { r.status = 401; return; }
        std::lock_guard<std::mutex> g(mu);
        r.set_content(fn(json::parse(q.body)).dump(), "application/json");
      });
    };
    guarded("/v1/node/capabilities", [this](const json& b) { caps.push_back(b); return json::object(); });
    guarded("/v1/node/heartbeat", [this](const json&) {
      heartbeats++;
      json c = json::array();
      for (auto& e : queue) c.push_back(e);
      queue.clear();
      return json{{"commands", c}};
    });
    // events and command_result can fail on purpose, so they are written out instead of using guarded().
    auto failable = [this](const char* path, bool results_path) {
      s.Post(path, [this, results_path](const httplib::Request& q, httplib::Response& r) {
        if (reject_next.exchange(false) || q.get_header_value("Authorization") != "Bearer " + token) { r.status = 401; return; }
        std::lock_guard<std::mutex> g(mu);
        json b = json::parse(q.body);
        if (results_path) {
          result_attempts[st(b, "command_id")]++;
          if (fail_results > 0) { fail_results--; r.status = fail_status; return; }
          results.push_back(b);
        } else {
          if (is_terminal(b["event"])) {
            terminal_attempts[st(b, "job_id")]++;
            if (fail_terminal > 0) { fail_terminal--; r.status = fail_status; return; }
          }
          events.push_back(b);
        }
        r.set_content("{}", "application/json");
      });
    };
    failable("/v1/node/events", false);
    failable("/v1/node/command_result", true);
    start();
  }
  std::string pubhex() { return hex_encode(gw.pub); }
  json envelope(const json& cmd, int64_t issued = 0, int64_t ttl = 60, const std::string& nonce = "0102030405060708") {
    if (!issued) issued = unix_now();
    std::string p = cmd.dump();
    std::vector<uint8_t> payload(p.begin(), p.end()), n;
    hex_decode(nonce, n);
    auto sig = gw.sign(envelope_bytes(gid, issued, issued + ttl, n, payload));
    return {{"payload_b64", base64_encode(payload)}, {"signature_hex", hex_encode(sig)}, {"gateway_id", gid},
            {"issued_at_unix", issued}, {"expires_at_unix", issued + ttl}, {"nonce_hex", nonce}, {"command_id", cmd.value("command_id", "")}};
  }
  void push_env(const json& env) { std::lock_guard<std::mutex> g(mu); queue.push_back(env); }
  void push(const json& cmd) {
    char nonce[17];
    snprintf(nonce, sizeof nonce, "%016x", ++counter);
    push_env(envelope(cmd, 0, 60, nonce));
  }
  json result(const std::string& id) {
    std::lock_guard<std::mutex> g(mu);
    for (auto& r : results) if (r["command_id"] == id) return r;
    return json::object();
  }
  void set_fail(int terminal, int res, int status) {
    std::lock_guard<std::mutex> g(mu);
    fail_terminal = terminal; fail_results = res; fail_status = status;
  }
  int terminal_count(const std::string& job) { std::lock_guard<std::mutex> g(mu); return terminal_attempts[job]; }
  int result_count(const std::string& id) { std::lock_guard<std::mutex> g(mu); return result_attempts[id]; }
  std::vector<json> job_events(const std::string& job) {
    std::lock_guard<std::mutex> g(mu);
    std::vector<json> o;
    for (auto& e : events) if (e["job_id"] == job) o.push_back(e["event"]);
    return o;
  }

 private:
  std::vector<uint8_t> cn_, sn_;
};

int key_counter = 0;
// Deterministic hardware: never probe the host's real GPUs (a GPU on the test machine changed the recommended
// models and failed register_and_capabilities on a Windows PC with a graphics card).
const bool kNoGpuProbe = [] {
#ifdef _WIN32
  return _putenv_s("P2P_NODE_GPU_PROBE", "0") == 0;
#else
  return ::setenv("P2P_NODE_GPU_PROBE", "0", 1) == 0;
#endif
}();
Config make_cfg(MockGateway& g, MockOllama& o) {
  Config c = parse_config(R"({"node_name":"t","gateway_url":"http://127.0.0.1:1","gateway_id":"gw-1","gateway_public_key_hex":")" + g.pubhex() + "\"}");
  c.gateway_url = g.url();
  c.ollama_url = o.url();
  auto f = "p2pnode-test-" + std::to_string(std::chrono::steady_clock::now().time_since_epoch().count()) + "-" + std::to_string(key_counter++) + ".key";
  c.identity_key_file = (std::filesystem::temp_directory_path() / f).string();
  c.hw_cpu_cores = 4;
  c.hw_ram_gb = 16;
  c.status_listen = "";
  c.compress_min_bytes = 8;
  c.max_cpu_util_pct = 100;  // real loadavg-based CPU sampling on a busy CI runner must not trip the overload policy (limit is exclusive; sample caps at 100)
  c.max_ram_util_pct = 100;  // the same for real RAM readings
  return c;
}
json load_cmd(const std::string& id, const std::string& name, const std::string& d) {
  return {{"command_id", id}, {"type", "load_model"}, {"load_model", {{"model", {{"name", name}, {"digest", d}}}}}};
}
json run_cmd(const std::string& id, const std::string& job, const std::string& d, json extra) {
  extra["job_id"] = job;
  extra["model_digest"] = d;
  return {{"command_id", id}, {"type", "run_inference"}, {"run_inference", extra}};
}
std::string error_code(const json& r) { return r.contains("error") ? st(r["error"], "code") : ""; }
bool is_ok(const json& r) { return r.contains("ok") && r["ok"] == true; }
bool has_type(const std::vector<json>& ev, const std::string& t) { for (auto& e : ev) if (st(e, "type") == t) return true; return false; }

// Polls f every 10 ms for at most `seconds`; true once f() is true.
bool wait_until(const std::function<bool()>& f, double seconds = 5) {
  auto end = std::chrono::steady_clock::now() + std::chrono::duration<double>(seconds);
  while (!f()) {
    if (std::chrono::steady_clock::now() >= end) return false;
    std::this_thread::sleep_for(std::chrono::milliseconds(10));
  }
  return true;
}
json last_event(MockGateway& g, const std::string& job) {
  auto ev = g.job_events(job);
  return ev.empty() ? json::object() : ev.back();
}
std::string event_code(const json& e) { return e.contains("error") ? st(e["error"], "code") : ""; }
std::string event_msg(const json& e) { return e.contains("error") ? st(e["error"], "message") : ""; }
// 200 words: with a 50 ms pause per chunk the job runs for about 10 s unless it is stopped.
std::string many_words() {
  std::string w;
  for (int i = 0; i < 200; i++) w += i ? " w" : "w";
  return w;
}
int free_port() {
  httplib::Server probe;
  int port = probe.bind_to_any_port("127.0.0.1");
  probe.stop();
  return port;
}
// Runs n.run(false) on its own thread. The destructor stops the node and joins, so a failed CHECK never leaves the
// node running after the mocks are gone.
struct Runner {
  Node& n;
  std::atomic<bool> done{false};
  std::atomic<int> code{-1};
  std::thread th;
  explicit Runner(Node& node) : n(node), th([this] { code = n.run(false); done = true; }) {}
  ~Runner() { n.stop(); if (th.joinable()) th.join(); }
  bool wait(double seconds) { return wait_until([this] { return done.load(); }, seconds); }
};
}  // namespace

TEST(register_and_capabilities) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  n.cycle();
  CHECK(n.registered());
  CHECK_EQ(g.caps.size(), 1u);
  CHECK_EQ(st(g.caps[0], "peer_id"), n.ident->peer_id);
  CHECK(g.caps[0]["max_loaded_models"] == 2);
  CHECK(g.caps[0]["serve_public_network"] == false);
  CHECK(g.caps[0]["recommended_models"] == json::array({"llama3.1:8b", "llama3.2:3b"}));
  CHECK_EQ(g.heartbeats.load(), 1);
}

TEST(gateway_identity_mismatch) {
  MockGateway g; MockOllama o;
  g.bad_gid = true;
  Node n(make_cfg(g, o));
  bool threw = false;
  try { n.cycle(); } catch (const std::exception&) { threw = true; }
  CHECK(threw);
  CHECK(!n.registered());
  CHECK(g.caps.empty());
}

TEST(load_cap_and_unload) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push(load_cmd("c1", "llama3.2:1b", D1));
  g.push(load_cmd("c2", "llama3.2:3b", D2));
  g.push(load_cmd("c3", "qwen2.5:7b", D3));
  n.cycle();
  CHECK(is_ok(g.result("c1")));
  CHECK(is_ok(g.result("c2")));
  CHECK_EQ(error_code(g.result("c3")), "resource_exhausted");
  CHECK_EQ(o.loaded_count(), 2u);
  g.push({{"command_id", "u1"}, {"type", "unload_model"}, {"unload_model", {{"digest", D1}}}});
  n.cycle();
  CHECK(is_ok(g.result("u1")));
  CHECK_EQ(o.loaded_count(), 1u);
}

TEST(allowlist_denied) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  c.allowed_models = {"llama3.2:1b"};
  Node n(c);
  g.push(load_cmd("c1", "llama3.2:3b", D2));
  n.cycle();
  CHECK_EQ(error_code(g.result("c1")), "permission_denied");
  CHECK_EQ(o.loaded_count(), 0u);
}

TEST(bad_envelopes_and_replay) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push_env(g.envelope({{"command_id", "e1"}, {"type", "health_check"}}, unix_now() - 1000, 60, "1111111111111111"));
  json ok = g.envelope({{"command_id", "e2"}, {"type", "health_check"}}, 0, 60, "2222222222222222");
  g.push_env(ok);
  g.push_env(ok);
  json bad = g.envelope({{"command_id", "e3"}, {"type", "health_check"}}, 0, 60, "3333333333333333");
  bad["signature_hex"] = std::string(128, '0');
  g.push_env(bad);
  g.push_env(g.envelope({{"command_id", "e4"}, {"type", "health_check"}}, 0, 600, "4444444444444444"));
  n.cycle();
  CHECK_EQ(error_code(g.result("e1")), "expired");
  bool replayed = false, okseen = false;
  for (auto& r : g.results)
    if (r["command_id"] == "e2") { if (is_ok(r)) okseen = true; else if (error_code(r) == "replay") replayed = true; }
  CHECK(okseen && replayed);
  CHECK_EQ(error_code(g.result("e3")), "unauthenticated");
  CHECK_EQ(error_code(g.result("e4")), "unauthenticated");
}

TEST(unknown_command_rejected) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push({{"command_id", "x1"}, {"type", "format_disk"}, {"format_disk", json::object()}});
  n.cycle();
  CHECK(!is_ok(g.result("x1")) && g.result("x1").contains("error"));
}

TEST(inference_compressed_with_files) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  json file = {{"name", "notes.txt"}, {"gzip_b64", compress_b64(bytes("FILEDATA"))}, {"sha256", sha256_hex(bytes("FILEDATA"))}};
  g.push(run_cmd("r", "job1", D1, {{"prompt_gzip_b64", compress_b64(bytes("hello world"))}, {"files", json::array({file})}}));
  n.cycle();
  n.wait_jobs();
  auto ev = g.job_events("job1");
  CHECK(has_type(ev, "queued") && has_type(ev, "scheduled") && has_type(ev, "token") && has_type(ev, "completed"));
  json done;
  std::string text;
  for (auto& e : ev) { if (st(e, "type") == "completed") done = e; if (st(e, "type") == "token") text += st(e, "token"); }
  CHECK(text.find("echo:hello") != std::string::npos && text.find("FILEDATA") != std::string::npos);
  CHECK(done.contains("result_gzip_b64"));
  auto raw = decompress_b64(st(done, "result_gzip_b64"), 1 << 20);
  CHECK_EQ(sha256_hex(raw), st(done, "result_sha256"));
  CHECK_EQ(std::string(raw.begin(), raw.end()), text);
}

// NODE-SPEC 3.3: Ollama's backend timings reach the gateway in the completed event, checked (CWE-20).
TEST(completed_event_carries_backend_timings) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  const json good = {{"load_duration", 1500000}, {"prompt_eval_duration", 2500000}, {"eval_duration", 3500000}};
  auto run = [&](const std::string& job, const json& extra) {
    json body = {{"prompt", "a b"}};
    body.update(extra);
    g.push(run_cmd("c-" + job, job, D1, body));
    n.cycle();
    n.wait_jobs();
    json done;
    for (auto& e : g.job_events(job)) if (st(e, "type") == "completed") done = e;
    CHECK(done.is_object());
    json picked = json::object();
    for (auto& [k, v] : good.items()) if (done.is_object() && done.contains(k)) picked[k] = done[k];
    return picked;
  };
  { std::lock_guard<std::mutex> l(o.mu); o.timings = good; }
  CHECK(run("jtime", json::object()) == good);
  // Hostile or broken backend numbers are left out; the job itself still completes.
  { std::lock_guard<std::mutex> l(o.mu); o.timings = {{"load_duration", -5}, {"prompt_eval_duration", "soon"}, {"eval_duration", 0.5}}; }
  CHECK(run("jbad", json::object()) == json::object());
  // The output-token cap stops the stream before Ollama's final chunk: no timings are sent.
  { std::lock_guard<std::mutex> l(o.mu); o.timings = good; }
  std::string long_prompt;
  for (int i = 0; i < 40; i++) long_prompt += (i ? " w" : "w") + std::to_string(i);
  CHECK(run("jcap", {{"prompt", long_prompt}, {"options", {{"max_tokens", 3}}}}) == json::object());
}

// NODE-SPEC 7: num_predict is always sent (the node's limit when none is given), a bad max_tokens never reaches
// Ollama, and the node stops reading at the cap when the backend ignores num_predict.
TEST(output_token_cap) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  std::string long_prompt;
  for (int i = 0; i < 40; i++) long_prompt += (i ? " w" : "w") + std::to_string(i);
  g.push(run_cmd("c1", "jcap", D1, {{"prompt", long_prompt}, {"options", {{"max_tokens", 3}}}}));
  g.push(run_cmd("c2", "jdef", D1, {{"prompt", "a b"}}));
  n.cycle();
  n.wait_jobs();
  // Second round: max_concurrent_jobs is 2, so a third job sent at once could be refused as resource_exhausted.
  g.push(run_cmd("c3", "jbad", D1, {{"prompt", "a b"}, {"options", {{"max_tokens", -1}}}}));
  n.cycle();
  n.wait_jobs();
  json done;
  std::string text;
  for (auto& e : g.job_events("jcap")) { if (st(e, "type") == "completed") done = e; if (st(e, "type") == "token") text += st(e, "token"); }
  CHECK(done.is_object() && done["tokens"] == 3);
  CHECK_EQ(text, std::string("echo:w0 w1 w2 "));  // the mock prefixes "echo:"
  bool bad_refused = false;
  for (auto& e : g.job_events("jbad")) if (st(e, "type") == "error" && error_code(e) == "invalid_argument") bad_refused = true;
  CHECK(bad_refused);
  int short_reqs = 0;
  for (auto& b : o.generate_bodies()) {
    if (b["prompt"] == long_prompt) CHECK(b["options"]["num_predict"] == 3);
    if (b["prompt"] == "a b") { short_reqs++; CHECK(b["options"]["num_predict"] == 4096); }
  }
  CHECK_EQ(short_reqs, 1);  // the -1 job never reached Ollama
}

// NODE-SPEC 4 resource admission: a model that can't fit in free RAM + VRAM, or any new load or job while RAM use is
// above the limit, is refused with resource_exhausted before Ollama is asked to do anything.
TEST(resource_admission_refuses_overcommit) {
  if (ram_status(int64_t(16) << 30).second < 0) return;  // no RAM reading on this host
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  { std::lock_guard<std::mutex> lk(o.mu); o.tags[2].size = int64_t(1) << 52; }  // qwen2.5:7b: 4 PiB, larger than any test machine
  g.push(load_cmd("big", "qwen2.5:7b", D3));
  g.push(load_cmd("fits", "llama3.2:1b", D1));
  n.cycle();
  CHECK_EQ(error_code(g.result("big")), "resource_exhausted");
  CHECK_EQ(st(g.result("big")["error"], "message"), "insufficient_memory");
  CHECK(g.result("fits")["ok"] == true);
  auto loaded_names = [&] { std::lock_guard<std::mutex> lk(o.mu); std::vector<std::string> v; for (auto& m : o.loaded) v.push_back(m.name); return v; };
  CHECK(loaded_names() == std::vector<std::string>{"llama3.2:1b"});  // the big model never reached Ollama
  // A second node with a 1 % RAM limit (below any real reading): no new load and no job.
  Config c2 = make_cfg(g, o);
  c2.max_ram_util_pct = 1;
  Node n2(c2);
  g.push(load_cmd("hot", "llama3.2:3b", D2));
  g.push(run_cmd("job", "jram", D1, {{"prompt", "a b"}}));
  g.push(load_cmd("again", "llama3.2:1b", D1));  // already loaded: a no-op, allowed
  n2.cycle();
  n2.wait_jobs();
  CHECK_EQ(st(g.result("hot")["error"], "message"), "overloaded");
  CHECK_EQ(st(g.result("job")["error"], "message"), "overloaded");
  CHECK_EQ(error_code(g.result("job")), "resource_exhausted");
  bool ev = false;
  for (auto& e : g.job_events("jram")) if (st(e, "type") == "error" && error_code(e) == "resource_exhausted") ev = true;
  CHECK(ev);
  CHECK(g.result("again")["ok"] == true);
  CHECK(loaded_names() == std::vector<std::string>{"llama3.2:1b"});
}

TEST(tool_calls_and_chat) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  json msgs = json::array({json{{"role", "user"}, {"content", "weather?"}}});
  json tools = json::array({json{{"type", "function"}, {"function", {{"name", "get_weather"}}}}});
  g.push(run_cmd("r1", "jt", D1, {{"messages", msgs}, {"tools", tools}}));
  g.push(run_cmd("r2", "jc", D1, {{"messages", msgs}}));
  n.cycle();
  n.wait_jobs();
  bool tool = false;
  for (auto& e : g.job_events("jt"))
    if (e.contains("tool_calls") && e["tool_calls"][0]["function"]["name"] == "get_weather") tool = true;
  CHECK(tool);
  std::string text;
  for (auto& e : g.job_events("jc")) if (st(e, "type") == "token") text += st(e, "token");
  CHECK_EQ(text, "hi there");
  CHECK_EQ(o.chat_count(), 2u);
}

// serve_public_network (default false): origin public_network is refused with origin_denied (and an error event for
// inference); other origins and health checks are unaffected; opted in, the command is served.
TEST(public_network_origin_refused_unless_opted_in) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  g.push(run_cmd("pn1", "jpn1", D1, {{"prompt", "a b"}, {"origin", "public_network"}}));
  n.cycle();
  n.wait_jobs();
  json r = g.result("pn1");
  CHECK(!is_ok(r));
  CHECK_EQ(error_code(r), "permission_denied");
  CHECK_EQ(st(r["error"], "message"), "origin_denied");
  CHECK(wait_until([&] { return event_msg(last_event(g, "jpn1")) == "origin_denied"; }));
  g.push(run_cmd("pn3", "jpn3", D1, {{"prompt", "a b"}, {"origin", "owner"}}));
  g.push({{"command_id", "pn4"}, {"type", "health_check"}, {"health_check", {{"origin", "public_network"}}}});
  n.cycle();
  n.wait_jobs();
  CHECK(wait_until([&] { return has_type(g.job_events("jpn3"), "completed"); }));
  CHECK(is_ok(g.result("pn4")));
}

TEST(public_network_origin_served_when_opted_in) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  c.serve_public_network = true;
  Node n(c);
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  g.push(run_cmd("pn2", "jpn2", D1, {{"prompt", "a b"}, {"origin", "public_network"}}));
  n.cycle();
  n.wait_jobs();
  CHECK(wait_until([&] { return has_type(g.job_events("jpn2"), "completed"); }));
}

TEST(inference_policy_and_bomb) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  g.push(run_cmd("r0", "j0", D1, {{"prompt", "x"}}));
  n.cycle();
  CHECK_EQ(error_code(g.result("r0")), "permission_denied");  // not loaded
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  g.push(run_cmd("r1", "j1", D1, {{"prompt", "x"}, {"options", {{"context_tokens", 999999}}}}));
  std::string bomb(32 << 20, '\0');
  g.push(run_cmd("r2", "j2", D1, {{"prompt_gzip_b64", compress_b64(std::vector<uint8_t>(bomb.begin(), bomb.end()))}}));
  n.cycle();
  n.wait_jobs();
  CHECK_EQ(error_code(g.result("r1")), "invalid_argument");
  bool failed = false;
  for (auto& e : g.job_events("j2")) if (st(e, "type") == "error" && st(e["error"], "code") == "invalid_argument") failed = true;
  CHECK(failed);
}

TEST(concurrency_and_rate_limit) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  c.rate_limit_per_min = 1;
  Node n(c);
  g.push(load_cmd("l", "llama3.2:1b", D1));
  n.cycle();
  g.push(run_cmd("r1", "a", D1, {{"prompt", "x"}}));
  g.push(run_cmd("r2", "b", D1, {{"prompt", "y"}}));
  n.cycle();
  n.wait_jobs();
  CHECK(is_ok(g.result("r1")));
  CHECK_EQ(error_code(g.result("r2")), "resource_exhausted");
}

TEST(reconcile_hard_cap) {
  MockGateway g; MockOllama o;
  o.set_loaded({{"llama3.2:1b", D1, 1, 10}, {"llama3.2:3b", D2, 1, 20}, {"qwen2.5:7b", D3, 1, 30}});
  Config c = make_cfg(g, o);
  c.max_loaded_models = 5;
  Node n(c);
  n.cycle();
  CHECK_EQ(o.loaded_count(), 2u);
}

// Docker recovery stage: the provider Ollama restarted, nothing is loaded; with auto_load the
// node loads its allowed, installed model again by itself.
TEST(auto_load_recovers_after_ollama_restart) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  c.auto_load = true;
  c.allowed_models = {"not-installed:1", "llama3.2:3b"};
  Node n(c);
  n.cycle();
  n.wait_jobs();
  CHECK_EQ(o.loaded_count(), 1u);
  o.set_loaded({});
  n.cycle();
  n.wait_jobs();
  CHECK_EQ(o.loaded_count(), 1u);
  std::lock_guard<std::mutex> lk(o.mu);
  CHECK_EQ(o.loaded[0].name, std::string("llama3.2:3b"));
}

TEST(auto_load_off_by_default_never_pulls_needs_slot) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  CHECK(!c.auto_load);
  { Node n(c); n.cycle(); n.wait_jobs(); }
  CHECK_EQ(o.loaded_count(), 0u);
  c.auto_load = true; c.allow_pull = true; c.allowed_models = {"evil-model:1"};
  { Node n(c); n.cycle(); n.wait_jobs(); }
  CHECK_EQ(o.loaded_count(), 0u);
  c.allowed_models = {"llama3.2:1b"}; c.max_loaded_models = 0;
  { Node n(c); n.cycle(); n.wait_jobs(); }
  CHECK_EQ(o.loaded_count(), 0u);
  bool threw = false;
  try { parse_config(R"({"node_name":"t","gateway_url":"http://g","gateway_id":"g","gateway_public_key_hex":")" + g.pubhex() + R"(","auto_load":"yes"})"); }
  catch (...) { threw = true; }
  CHECK(threw);
}

TEST(reregister_after_401) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  n.cycle();
  CHECK_EQ(g.hellos.load(), 1);
  g.reject_next = true;
  bool threw = false;
  try { n.cycle(); } catch (const std::exception&) { threw = true; }
  CHECK(threw);
  CHECK(!n.registered());
  n.cycle();
  CHECK_EQ(g.hellos.load(), 2);
  CHECK(n.registered());
}

TEST(run_once_exit_codes) {
  MockGateway g; MockOllama o;
  Node n(make_cfg(g, o));
  CHECK_EQ(n.run(true), 0);
  Config c = make_cfg(g, o);
  c.gateway_url = "http://127.0.0.1:1";
  Node bad(c);
  CHECK_EQ(bad.run(true), 1);
}

TEST(status_server_loopback_only) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  c.status_listen = "0.0.0.0:18099";
  Node n(c);
  CHECK_EQ(n.run(true), 1);
}

// GET /status returns the full status (same keys as the other nodes) with hardware.gpus as a list.
TEST(status_server_full_status_and_gpu_list) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  int port = 0;
  { httplib::Server probe; port = probe.bind_to_any_port("127.0.0.1"); probe.stop(); }  // find a free loopback port, release it
  CHECK(port > 0);
  c.status_listen = "127.0.0.1:" + std::to_string(port);
  c.hw_gpu_vram_gb = {8};
  c.hw_gpu_vendors = {"nvidia"};
  c.hw_gpu_models = {"Test GPU"};
  Node n(c);
  CHECK_EQ(n.run(true), 0);
  httplib::Client cli("127.0.0.1", port);
  auto r = cli.Get("/status");
  CHECK(r && r->status == 200);
  json b = json::parse(r->body);
  for (const char* k : {"peer_id", "mode", "registered", "version", "hardware", "loaded", "counters", "active_jobs"}) CHECK(b.contains(k));
  CHECK(b["registered"] == true);
  CHECK(b["hardware"]["gpus"] == json::array({json{{"vendor", "nvidia"}, {"model", "Test GPU"}, {"vram_gb", 8.0}, {"backend", "cuda"}}}));
  auto miss = cli.Get("/statusx");
  CHECK(miss && miss->status == 404);
}

TEST(real_ollama_opt_in) {
  if (!std::getenv("P2P_REAL_OLLAMA")) return;
  Ollama ol("http://127.0.0.1:11434");
  CHECK(ol.alive());
  ol.tags();
}

// ---- lifecycle (NODE-SPEC section 11) ----

// cancel_job stops a running job at its next chunk with error{cancelled, "job cancelled"}.
TEST(cancel_job_ends_running_job) {
  MockGateway g; MockOllama o;
  o.set_loaded({{"llama3.2:1b", D1, 1000, 2000}});
  o.chunk_delay_ms = 50;
  Node n(make_cfg(g, o));
  n.cycle();
  g.push(run_cmd("r", "jc", D1, {{"prompt", many_words()}}));
  n.cycle();
  CHECK(wait_until([&] { return has_type(g.job_events("jc"), "token"); }));
  g.push({{"command_id", "c"}, {"type", "cancel_job"}, {"cancel_job", {{"job_id", "jc"}}}});
  n.cycle();
  CHECK(is_ok(g.result("c")));
  CHECK(wait_until([&] { return st(last_event(g, "jc"), "type") == "error"; }));
  json e = last_event(g, "jc");
  CHECK_EQ(event_code(e), "cancelled");
  CHECK_EQ(event_msg(e), "job cancelled");
  n.wait_jobs();
  CHECK_EQ(n.exec->active_jobs(), 0u);
}

// Shutdown: running jobs end with error{unavailable, "node shutting down"} at their next chunk, run() returns 0
// quickly, no heartbeat follows, the status server is closed and a late run_inference starts no job.
TEST(shutdown_ends_running_jobs_with_unavailable) {
  MockGateway g; MockOllama o;
  o.set_loaded({{"llama3.2:1b", D1, 1000, 2000}});
  o.chunk_delay_ms = 50;
  Config c = make_cfg(g, o);
  int port = free_port();
  CHECK(port > 0);
  c.status_listen = "127.0.0.1:" + std::to_string(port);
  c.heartbeat_interval_s = 0.05;
  Node n(c);
  g.push(run_cmd("r", "js", D1, {{"prompt", many_words()}}));
  auto t0 = std::chrono::steady_clock::now();
  {
    Runner run(n);
    CHECK(wait_until([&] { return has_type(g.job_events("js"), "token"); }));
    t0 = std::chrono::steady_clock::now();
    n.stop();
    CHECK(run.wait(4));
    CHECK_EQ(run.code.load(), 0);
  }
  CHECK(std::chrono::steady_clock::now() - t0 < std::chrono::seconds(3));
  CHECK(n.drained());
  json e = last_event(g, "js");
  CHECK_EQ(event_code(e), "unavailable");
  CHECK_EQ(event_msg(e), "node shutting down");
  int beats = g.heartbeats.load();
  std::this_thread::sleep_for(std::chrono::milliseconds(200));
  CHECK_EQ(g.heartbeats.load(), beats);
  {
    httplib::Client cli("127.0.0.1", port);
    cli.set_connection_timeout(1);
    CHECK(!cli.Get("/healthz"));  // status server closed
  }
  // A command handled after shutdown began starts no job (the node is stopped; cycle() runs one more round).
  g.push(run_cmd("late", "jl", D1, {{"prompt", "x"}}));
  n.cycle();
  CHECK_EQ(error_code(g.result("late")), "unavailable");
  CHECK_EQ(event_code(last_event(g, "jl")), "unavailable");
}

// A job stuck waiting for Ollama's first chunk is abandoned after the grace period: run() still returns at once and
// drained() is false, so the CLI exits without joining it.
TEST(shutdown_abandons_jobs_stuck_in_ollama) {
  MockGateway g; MockOllama o;
  o.set_loaded({{"llama3.2:1b", D1, 1000, 2000}});
  o.hang_ms = 2000;
  Config c = make_cfg(g, o);
  c.heartbeat_interval_s = 0.05;
  Node n(c);
  n.set_shutdown_grace(0.3);
  g.push(run_cmd("r", "jh", D1, {{"prompt", "x"}}));
  Runner run(n);
  CHECK(wait_until([&] { return has_type(g.job_events("jh"), "scheduled"); }));
  auto t0 = std::chrono::steady_clock::now();
  n.stop();
  CHECK(run.wait(2));
  CHECK_EQ(run.code.load(), 0);
  CHECK(std::chrono::steady_clock::now() - t0 < std::chrono::seconds(2));
  CHECK(!n.drained());
  CHECK_EQ(n.exec->active_jobs(), 1u);
}

// Terminal events and command results get at most 3 attempts on 5xx; a 404 is final.
TEST(terminal_events_and_results_are_retried) {
  MockGateway g; MockOllama o;
  o.set_loaded({{"llama3.2:1b", D1, 1000, 2000}});
  Node n(make_cfg(g, o));
  n.cycle();
  g.set_fail(1, 1, 503);
  g.push(run_cmd("r1", "j1", D1, {{"prompt", "a b"}}));
  n.cycle();
  n.wait_jobs();
  CHECK(has_type(g.job_events("j1"), "completed"));
  CHECK_EQ(g.terminal_count("j1"), 2);
  CHECK_EQ(g.result_count("r1"), 2);
  g.set_fail(5, 0, 503);
  g.push(run_cmd("r2", "j2", D1, {{"prompt", "a b"}}));
  n.cycle();
  n.wait_jobs();
  CHECK_EQ(g.terminal_count("j2"), 3);
  CHECK(!has_type(g.job_events("j2"), "completed"));
  g.set_fail(1, 0, 404);
  g.push(run_cmd("r3", "j3", D1, {{"prompt", "a b"}}));
  n.cycle();
  n.wait_jobs();
  CHECK_EQ(g.terminal_count("j3"), 1);
  g.set_fail(0, 0, 503);
}

// platform_file is sent as "platform" in capabilities; a bad file stops the node (fail closed).
TEST(platform_file_in_capabilities) {
  MockGateway g; MockOllama o;
  Config c = make_cfg(g, o);
  {
    Node n(c);
    n.cycle();
    CHECK(!g.caps.back().contains("platform"));
  }
  std::string pf = (std::filesystem::temp_directory_path() / "p2pnode-it-platform.json").string();
  std::ofstream(pf, std::ios::binary) << R"({"capabilities_version": 1, "os": {"family": "linux", "arch": "amd64"}})";
  c.platform_file = pf;
  {
    Node n(c);
    n.cycle();
    CHECK(g.caps.back()["platform"]["os"]["family"] == "linux");
  }
  std::ofstream(pf, std::ios::binary | std::ios::trunc) << R"({"capabilities_version": 2})";
  bool threw = false;
  try { Node n(c); } catch (...) { threw = true; }
  CHECK(threw);
}

namespace {
json pq_layer(const std::string& d, int64_t total) { return {{"status", "pulling x"}, {"digest", "sha256:" + d}, {"total", total}, {"completed", 0}}; }
}  // namespace

TEST(pull_disk_quota) {
  const int64_t GiB = 1LL << 30;
  const std::string pd(64, 'e'), la(64, 'a');
  json success = {{"status", "success"}};
  struct Case { const char* name; double quota_gb; std::vector<json> ev; int64_t size; const char* code; const char* msg; bool installed, gone, pulled; };
  std::vector<json> crossing = {{{"status", "pulling manifest"}}, pq_layer(la, GiB + 1)};
  for (int i = 0; i < 40; i++) crossing.push_back(pq_layer(la, GiB + 1));
  crossing.push_back(success);
  std::vector<Case> cases = {
    {"no quota", 0, {success}, 1000, "permission_denied", "disk_quota_unset", false, false, false},
    {"layer crosses the quota", 1, crossing, 1000, "resource_exhausted", "disk_quota_exceeded", false, false, true},
    {"ollama error", 5, {{{"status", "pulling manifest"}}, {{"error", "boom"}}}, 1000, "internal", "pull failed", false, false, true},
    {"result above the quota is deleted", 1, {pq_layer(la, 10), success}, 2 * GiB, "resource_exhausted", "disk_quota_exceeded", false, true, true},
    {"no success line", 5, {pq_layer(la, 10)}, 1000, "internal", "pull failed", false, false, true},
    {"fits", 5, {pq_layer(la, GiB / 2), success}, GiB / 2, "", "", true, false, true},
  };
  for (auto& c : cases) {
    MockGateway g; MockOllama o;
    o.pull_events = c.ev; o.pull_size = c.size;
    Config cfg = make_cfg(g, o);
    cfg.allow_pull = true; cfg.max_model_disk_gb = c.quota_gb;
    Node n(cfg);
    auto t0 = std::chrono::steady_clock::now();
    g.push(load_cmd("p", "llama3.1:8b", pd));
    n.cycle();
    double secs = std::chrono::duration<double>(std::chrono::steady_clock::now() - t0).count();
    json r = g.result("p");
    if (std::string(c.code).empty()) CHECK(is_ok(r) && o.loaded_count() == 1);
    else if (is_ok(r) || error_code(r) != c.code || st(r["error"], "message") != c.msg || o.loaded_count() != 0)
      throw std::runtime_error(std::string("case ") + c.name + ": " + r.dump());
    bool inst = false;
    { std::lock_guard<std::mutex> lk(o.mu); for (auto& t : o.tags) if (t.name == "llama3.1:8b") inst = true; }
    if (inst != c.installed) throw std::runtime_error(std::string("case ") + c.name + ": installed mismatch");
    if ((o.pulls.load() == 1) != c.pulled || (o.deletes.load() == 1) != c.gone) throw std::runtime_error(std::string("case ") + c.name + ": pull/delete count");
    // SECURITY: stopped at the first layer report, not after the 40 progress lines that follow (CWE-400).
    if (std::string(c.name) == "layer crosses the quota" && secs > 0.6) throw std::runtime_error("node read the whole stream");
  }
}

// A pull that is silent for a while (Ollama checksumming a big download) is not cut off, as long as it stays under
// the idle limit; the apex run on a real 40 GB model went quiet for over 5 minutes.
TEST(pull_silent_checksum_phase_survives) {
  MockGateway g; MockOllama o;
  o.pull_events = {pq_layer(std::string(64, 'a'), 100), json{{"status", "success"}}};
  o.pull_silence_ms = 1500;
  Config cfg = make_cfg(g, o);
  cfg.allow_pull = true; cfg.max_model_disk_gb = 5;
  Node n(cfg);
  g.push(load_cmd("s", "llama3.1:8b", std::string(64, 'e')));
  n.cycle();
  CHECK(is_ok(g.result("s")));
  CHECK_EQ(o.pulls.load(), 1);
}

// ---- run_job / cancel_run forwarding to a p2psandbox runner (src/sandbox.cpp) ----
// Security coverage: deny by default without sandbox_socket; DISABLED and the mode's origin rule refuse; a
// public-network job needs serve_public_network while cancel_run does not; the signed envelope reaches the runner
// unchanged; one job at a time; inputs by reference and workspace snapshots are refused (not advertised); oversized,
// non-JSON and unknown-code runner answers become fixed errors; an unreachable runner is "unavailable"; a bad
// sandbox_socket is a config error. Unix sockets only.
#ifndef _WIN32
namespace {
const char* kRunnerInfo = R"({"runner_version": "test", "network": "none", "features": ["inputs_v1"], "platform": {"capabilities_version": 1}})";
// A p2psandbox stand-in on a Unix socket: records each POST body and answers from `reply` (status, raw body); `hold`
// blocks POST answers until released.
struct FakeRunner {
  httplib::Server s;
  std::thread th;
  std::string dir, sock;
  std::mutex mu;
  std::condition_variable cv;
  bool hold = false;
  std::vector<std::pair<std::string, json>> seen;
  std::map<std::string, std::pair<int, std::string>> reply;
  FakeRunner() {
    // Short folder: a Unix socket path is at most about 100 bytes.
    char tmpl[] = "/tmp/sbxXXXXXX";
    dir = ::mkdtemp(tmpl);
    sock = dir + "/s.sock";
    reply["/v1/sandbox/run"] = {200, R"({"ok": true, "evidence": {"status": "succeeded"}, "artifact_zip_b64": "UEs="})"};
    reply["/v1/sandbox/cancel"] = {200, R"({"ok": true, "cancelled": true})"};
    s.Get("/v1/sandbox/info", [](const httplib::Request&, httplib::Response& r) { r.set_content(kRunnerInfo, "application/json"); });
    auto post = [this](const httplib::Request& q, httplib::Response& r) {
      std::unique_lock<std::mutex> g(mu);
      seen.push_back({q.path, json::parse(q.body, nullptr, false)});
      cv.wait(g, [this] { return !hold; });
      auto rep = reply[q.path];
      r.status = rep.first;
      r.set_content(rep.second, "application/json");
    };
    s.Post("/v1/sandbox/run", post);
    s.Post("/v1/sandbox/cancel", post);
    s.set_address_family(AF_UNIX);
    th = std::thread([this] { s.listen(sock, 80); });
    s.wait_until_ready();
  }
  ~FakeRunner() {
    set_hold(false);
    s.stop();
    if (th.joinable()) th.join();
    std::error_code ec;
    std::filesystem::remove_all(dir, ec);
  }
  void set_hold(bool on) { { std::lock_guard<std::mutex> g(mu); hold = on; } cv.notify_all(); }
  void set_reply(const std::string& route, int status, const std::string& body) { std::lock_guard<std::mutex> g(mu); reply[route] = {status, body}; }
  size_t seen_count() { std::lock_guard<std::mutex> g(mu); return seen.size(); }
};
json job_cmd(const std::string& id, const std::string& job, json extra = json::object()) {
  json b = {{"job_id", job}, {"wall_s", 30}, {"steps", json::array({{{"argv", json::array({"true"})}}})}};
  for (auto& [k, v] : extra.items()) b[k] = v;
  return {{"command_id", id}, {"type", "run_job"}, {"run_job", b}};
}
json cancel_cmd(const std::string& id, json extra = json::object()) {
  extra["job_id"] = "j1";
  return {{"command_id", id}, {"type", "cancel_run"}, {"cancel_run", extra}};
}
std::string error_msg(const json& r) { return r.contains("error") ? st(r["error"], "message") : ""; }
}  // namespace

TEST(sandbox_capabilities_and_forwarding_unchanged) {
  MockGateway g; MockOllama o; FakeRunner r;
  Config c = make_cfg(g, o);
  c.sandbox_socket = r.sock;
  Node n(c);
  n.cycle();
  CHECK(g.caps.back()["sandbox"]["network"] == "none");
  CHECK(g.caps.back()["sandbox"]["node_features"] == json::array());
  g.push(job_cmd("r1", "j1"));
  json sent = g.queue.back();
  n.cycle();
  n.wait_sandbox();
  json res = g.result("r1");
  CHECK(is_ok(res));
  CHECK(res["result"] == json({{"evidence", {{"status", "succeeded"}}}, {"artifact_zip_b64", "UEs="}}));
  CHECK_EQ(r.seen[0].first, std::string("/v1/sandbox/run"));
  CHECK(r.seen[0].second == json({{"envelope", sent}}));
  g.push(cancel_cmd("c1"));
  n.cycle();
  n.wait_sandbox();
  CHECK(g.result("c1") == json({{"command_id", "c1"}, {"ok", true}, {"result", {{"cancelled", true}}}}));
  CHECK_EQ(r.seen[1].first, std::string("/v1/sandbox/cancel"));
}

TEST(sandbox_refusals) {
  MockGateway g; MockOllama o; FakeRunner r;
  {
    Node off(make_cfg(g, o));
    off.cycle();
    CHECK(!g.caps.back().contains("sandbox"));
    g.push(job_cmd("a", "j1"));
    g.push(cancel_cmd("b"));
    off.cycle();
    CHECK(g.result("a")["error"] == json({{"code", "permission_denied"}, {"message", "sandbox_disabled"}}));
    CHECK_EQ(error_msg(g.result("b")), std::string("sandbox_disabled"));
  }
  Config c = make_cfg(g, o);
  c.sandbox_socket = r.sock;
  {
    Config d = c;
    d.mode = "DISABLED";
    Node n(d);
    n.cycle();
    g.push(job_cmd("x", "j1"));
    n.cycle();
    CHECK_EQ(error_msg(g.result("x")), std::string("disabled"));
  }
  c.mode = "ADMIN_ONLY";
  Node n(c);
  n.cycle();
  g.push(job_cmd("o", "j1", {{"origin", "owner"}}));
  g.push(job_cmd("none", "j1"));
  g.push(job_cmd("p", "j1", {{"origin", "public_network"}}));  // serve_public_network is off
  g.push(job_cmd("i", "j1", {{"origin", "admin"}, {"inputs", json::array({{{"path", "a"}, {"sha256", D1}, {"bytes", 1}, {"file_id", "f"}}})}, {"input_grant", D1}}));
  g.push(job_cmd("w", "j1", {{"origin", "admin"}, {"workspace", {{"project_id", "p"}}}}));
  n.cycle();
  for (const char* id : {"o", "none", "p"}) CHECK_EQ(error_msg(g.result(id)), std::string("origin_denied"));
  CHECK_EQ(error_code(g.result("i")), std::string("failed_precondition"));
  CHECK_EQ(error_code(g.result("w")), std::string("failed_precondition"));
  CHECK_EQ(r.seen_count(), 0u);  // nothing reached the runner
  // cancel_run is not subject to the public-network opt-in (it starts no work)
  g.push(cancel_cmd("pc", {{"origin", "public_network"}}));
  n.cycle();
  n.wait_sandbox();
  CHECK(is_ok(g.result("pc")));
}

TEST(sandbox_one_job_at_a_time) {
  MockGateway g; MockOllama o; FakeRunner r;
  Config c = make_cfg(g, o);
  c.sandbox_socket = r.sock;
  Node n(c);
  n.cycle();
  r.set_hold(true);
  g.push(job_cmd("r1", "j1"));
  n.cycle();
  CHECK(wait_until([&] { return r.seen_count() == 1; }));
  g.push(job_cmd("r2", "j2"));
  n.cycle();
  CHECK(g.result("r2")["error"] == json({{"code", "resource_exhausted"}, {"message", "sandbox busy"}}));
  r.set_hold(false);
  n.wait_sandbox();
  CHECK(is_ok(g.result("r1")));
  g.push(job_cmd("r3", "j3"));  // the flag is clear again
  n.cycle();
  n.wait_sandbox();
  CHECK(is_ok(g.result("r3")));
}

TEST(sandbox_answers_bounded_and_codes_allow_listed) {
  MockGateway g; MockOllama o; FakeRunner r;
  Config c = make_cfg(g, o);
  c.sandbox_socket = r.sock;
  Node n(c);
  n.cycle();
  std::string long_msg = json({{"ok", false}, {"error", {{"code", "evil_code"}, {"message", std::string(300, 'x')}}}}).dump();
  struct Case { int status; std::string body, code, msg; };
  std::vector<Case> cases = {{200, "not json", "internal", "sandbox answer invalid"},
                             {200, "[1]", "internal", "sandbox answer invalid"},
                             {400, long_msg, "internal", "sandbox refused the job"},
                             {403, R"({"ok": false, "error": {"code": "replay", "message": "replay"}})", "replay", "replay"}};
  for (size_t i = 0; i < cases.size(); i++) {
    r.set_reply("/v1/sandbox/run", cases[i].status, cases[i].body);
    std::string id = "r" + std::to_string(i);
    g.push(job_cmd(id, "j" + std::to_string(i)));
    n.cycle();
    n.wait_sandbox();
    CHECK(g.result(id)["error"] == json({{"code", cases[i].code}, {"message", cases[i].msg}}));
  }
  r.set_reply("/v1/sandbox/run", 200, json({{"ok", true}, {"evidence", std::string(200, 'y')}}).dump());
  SandboxClient small(r.sock);
  small.max_run = 64;
  bool too_big = false;
  try { small.run(json::object(), 5); } catch (const SandboxError& e) { too_big = e.code == "internal" && std::string(e.what()) == "sandbox answer too large"; }
  CHECK(too_big);
}

TEST(sandbox_unreachable_runner) {
  MockGateway g; MockOllama o; FakeRunner r;
  Config c = make_cfg(g, o);
  c.sandbox_socket = r.dir + "/missing.sock";
  Node n(c);
  n.cycle();
  CHECK(!g.caps.back().contains("sandbox"));
  g.push(job_cmd("r", "j1"));
  n.cycle();
  n.wait_sandbox();
  CHECK(g.result("r")["error"] == json({{"code", "unavailable"}, {"message", "sandbox unreachable"}}));
}

TEST(sandbox_node_destroyed_while_job_runs) {
  // ~Node must not wait an hour for a forwarded job, nor leave the job thread a dangling Node pointer.
  MockGateway g; MockOllama o; FakeRunner r;
  Config c = make_cfg(g, o);
  c.sandbox_socket = r.sock;
  {
    Node n(c);
    n.cycle();
    r.set_hold(true);
    g.push(job_cmd("r1", "j1"));
    n.cycle();
    CHECK(wait_until([&] { return r.seen_count() == 1; }));
  }
  r.set_hold(false);  // the detached thread gets its answer and must not post through the destroyed Node
  std::this_thread::sleep_for(std::chrono::milliseconds(200));
  CHECK(!g.result("r1").contains("ok"));
}

TEST(sandbox_config_and_wall_timeout) {
  for (const std::string& bad : std::vector<std::string>{R"("relative.sock")", "\"/" + std::string(100, 'a') + "\"", "5", R"("/a\u0000b")"}) {
    bool threw = false;
    try { parse_config(R"({"node_name":"t","gateway_url":"http://127.0.0.1:1","gateway_id":"gw-1","gateway_public_key_hex":")" + D1 + R"(","sandbox_socket":)" + bad + "}"); } catch (...) { threw = true; }
    CHECK(threw);
  }
  Config c = parse_config(R"({"node_name":"t","gateway_url":"http://127.0.0.1:1","gateway_id":"gw-1","gateway_public_key_hex":")" + D1 + R"(","sandbox_socket":"/run//p2p/./x/../s.sock"})");
  CHECK_EQ(c.sandbox_socket, std::string("/run/p2p/s.sock"));
  CHECK_EQ(wall_timeout_s({{"wall_s", 60}}), 90.0);
  for (const json& bad : {json(), json(0), json(-1), json(3601), json(true), json("60")}) CHECK_EQ(wall_timeout_s({{"wall_s", bad}}), 3630.0);
}
#endif
