// Idle-time self-training, the pure parts: the 238 shared cases of ../spec/vectors.json ("self_training") that the Go,
// Python, TypeScript and Rust nodes run too, plus this node's own details (capabilities summary, refusal gate, clock,
// host readings). The node itself against the mock gateway and mock Ollama is in tests/integration.cpp.
// SECURITY: these pin the fail-closed rules: strict config types and closed ranges (CWE-1287), an unknown power source
// blocks idle work (CWE-636), every eval_job field is allow-listed (CWE-20), answers are bounded (CWE-770).
#include <atomic>
#include <chrono>
#include <cmath>
#include <filesystem>
#include <fstream>
#include <sstream>
#include "../src/p2p.hpp"
#include "test.hpp"

using namespace p2p;

namespace {
// A reference to the one parsed copy. With a vectors() that returned a copy, `for (auto& c : vectors()["config"])`
// would iterate a destroyed object in C++17 (the range-for only extends the temporary's lifetime for the whole expression's result,
// not for a subobject reached through operator[]), and the loop would silently check nothing.
const json& vectors() {
  static const json v = [] {
    std::ifstream f(VECTORS_PATH, std::ios::binary);
    CHECK(f.good());
    std::stringstream ss;
    ss << f.rdbuf();
    return json::parse(ss.str())["self_training"];
  }();
  return v;
}
SelfTraining block(const json& v) { return parse_self_training(&v); }
std::vector<std::string> strs(const json& a) {
  std::vector<std::string> o;
  for (auto& x : a) o.push_back(x.get<std::string>());
  return o;
}
// Days since 1970-01-01 of a civil date (inverse of utc_parts' date part).
int64_t days_from_civil(int64_t y, int64_t m, int64_t d) {
  y -= m <= 2;
  int64_t era = (y >= 0 ? y : y - 399) / 400;
  int64_t yoe = y - era * 400;
  int64_t doy = (153 * (m + (m > 2 ? -3 : 9)) + 2) / 5 + d - 1;
  int64_t doe = yoe * 365 + yoe / 4 - yoe / 100 + doy;
  return era * 146097 + doe - 719468;
}
// "YYYY-MM-DDTHH:MM:SS" as seconds since 1970 (the tracker cases' local start, judged as if UTC).
int64_t naive_secs(const std::string& s) {
  int y, mo, d, h, mi, se;
  CHECK(std::sscanf(s.c_str(), "%d-%d-%dT%d:%d:%d", &y, &mo, &d, &h, &mi, &se) == 6);
  return days_from_civil(y, mo, d) * 86400 + h * 3600 + mi * 60 + se;
}
IdleProbe probe_of(const json& p) {
  IdleProbe x;
  x.active_jobs = p.value("active_jobs", 0);
  x.sandbox_busy = p.value("sandbox_busy", false);
  x.auto_load_busy = p.value("auto_load_busy", false);
  x.idle_work_busy = p.value("idle_work_busy", false);
  x.cpu_util_pct = p.value("cpu_util_pct", 0.0);
  x.ram_util_pct = p.value("ram_util_pct", 0.0);
  x.gpu_util_pct = p.value("gpu_util_pct", 0.0);
  x.gpu_known = p.value("gpu_known", false);
  x.loaded_models = p.value("loaded_models", 0);
  x.temp_c = p.value("temp_c", 0.0);
  x.on_battery = p.value("on_battery", std::string(BATTERY_UNKNOWN));
  x.user_input_age_s = p.value("user_input_age_s", 0.0);
  x.user_input_known = p.value("user_input_known", false);
  x.minutes_used = p.value("minutes_used", 0.0);
  x.disk_used_gb = p.value("disk_used_gb", 0.0);
  x.minute = p.value("minute", 0);
  return x;
}
IdleLimits limits_of(const json& n) { return {n.value("max_cpu_util_pct", 95.0), n.value("max_ram_util_pct", 95.0), n.value("max_temp_c", 85.0)}; }
json st_json(const SelfTraining& s) {
  return {{"enabled", s.enabled}, {"kinds", s.kinds}, {"idle_after_s", s.idle_after_s}, {"windows", s.windows},
          {"max_minutes_per_day", s.max_minutes_per_day}, {"max_disk_gb", s.max_disk_gb}, {"max_gpu_util_pct", s.max_gpu_util_pct},
          {"allow_gpu_with_loaded_models", s.allow_gpu_with_loaded_models}, {"require_no_user_input", s.require_no_user_input},
          {"never_on_battery", s.never_on_battery}, {"preempt_s", s.preempt_s}};
}
// A fresh empty folder under the system temp folder.
std::filesystem::path temp_dir() {
  static std::atomic<int> n{0};
  auto p = std::filesystem::temp_directory_path() /
           ("p2pnode-st-" + std::to_string(std::chrono::steady_clock::now().time_since_epoch().count()) + "-" + std::to_string(n++));
  std::filesystem::create_directories(p);
  return p;
}
}  // namespace

TEST(self_training_defaults_match_vectors) {
  json want = vectors().at("defaults");
  CHECK_EQ(st_json(SelfTraining{}), want);
  CHECK_EQ(st_json(parse_self_training(nullptr)), want);
  json null_block = nullptr;
  CHECK_EQ(st_json(parse_self_training(&null_block)), want);
}

// Every list of shared cases is there and not empty, so a loop below can never pass by checking nothing.
TEST(self_training_vector_sections_are_not_empty) {
  size_t total = 0;
  for (const char* k : {"config", "windows", "blockers", "tracker", "eval_job", "eval_answer", "eval_stop", "eval_probe", "power_supply"}) {
    const json& a = vectors().at(k);
    if (!a.is_array() || a.empty()) throw std::runtime_error(std::string("empty vector section: ") + k);
    total += a.size();
  }
  CHECK(vectors().at("defaults").is_object() && vectors().at("eval_limits").is_object());
  CHECK(total >= 200);
}

TEST(self_training_config_vectors) {
  for (auto& c : vectors().at("config")) {
    json v = json::parse(c["json"].get<std::string>());
    bool ok = true;
    std::string err;
    try {
      parse_self_training(&v);
    } catch (const std::exception& e) {
      ok = false;
      err = e.what();
    }
    if (ok != c["ok"].get<bool>()) throw std::runtime_error("config case: " + c["name"].get<std::string>() + " " + err);
    // SECURITY: an error names the key, never a value from the file (CWE-209).
    if (!ok) CHECK(err.rfind("self_training", 0) == 0);
  }
}

TEST(self_training_config_details) {
  json v = json::parse(R"({"enabled":true,"kinds":["train","eval"],"idle_after_s":600.0,"windows":null,"max_disk_gb":0.5,"preempt_s":null})");
  SelfTraining s = block(v);
  CHECK(s.enabled);
  CHECK_EQ(s.kinds, (std::vector<std::string>{"train", "eval"}));
  CHECK_EQ(s.idle_after_s, 600u);
  CHECK(s.windows.empty());
  CHECK_EQ(s.max_disk_gb, 0.5);
  CHECK_EQ(s.preempt_s, 10u);  // null keeps the default
  // The whole node config: the block is read from node.json and a bad block stops the node at start-up.
  std::string base = R"({"node_name":"t","gateway_url":"http://127.0.0.1:1","gateway_id":"g","gateway_public_key_hex":")" + std::string(64, 'a') + "\"";
  Config c = parse_config(base + R"(,"self_training":{"enabled":true,"windows":["22:00-07:00"]}})");
  CHECK(c.self_training.enabled);
  CHECK_EQ(c.self_training.windows.size(), 1u);
  CHECK(!parse_config(base + "}").self_training.enabled);
  bool threw = false;
  try {
    parse_config(base + R"(,"self_training":{"enabled":"true"}})");
  } catch (const std::exception&) {
    threw = true;
  }
  CHECK(threw);
}

TEST(self_training_window_vectors) {
  for (auto& c : vectors().at("windows")) {
    bool got = in_windows(strs(c["windows"]), c["minute"].get<int>());
    if (got != c["expect"].get<bool>()) throw std::runtime_error("window case: " + c["name"].get<std::string>());
  }
}

TEST(self_training_blocker_vectors) {
  for (auto& c : vectors().at("blockers")) {
    SelfTraining s = block(c["self_training"]);
    auto got = idle_blockers(s, limits_of(c["node"]), probe_of(c["probe"]));
    if (got != strs(c["expect"])) throw std::runtime_error("blocker case: " + c["name"].get<std::string>());
  }
}

TEST(self_training_tracker_vectors) {
  for (auto& c : vectors().at("tracker")) {
    SelfTraining s = block(c["self_training"]);
    int64_t start = naive_secs(c["start"].get<std::string>());
    IdleTracker tr;
    size_t i = 0;
    for (auto& step : c["steps"]) {
      double at = step["at_s"].get<double>();
      auto clk = clock_of(utc_parts(start + (int64_t)at));
      if (step.contains("spend_min")) tr.spend(clk.second, step["spend_min"].get<double>());
      IdleProbe p;
      p.active_jobs = step["active_jobs"].get<size_t>();
      p.gpu_known = true;
      p.on_battery = BATTERY_NO;
      p.user_input_age_s = 10000;
      p.user_input_known = true;
      p.minute = clk.first;
      p.day = clk.second;
      p.mono = at;
      auto r = tr.observe(s, IdleLimits{}, p);
      std::string where = c["name"].get<std::string>() + " step " + std::to_string(i++);
      if (r.first != step["ready"].get<bool>() || r.second != strs(step["blocked_by"])) throw std::runtime_error("tracker case: " + where);
      bool ready;
      std::vector<std::string> b;
      double minutes;
      tr.snapshot(ready, b, minutes);
      if (ready != r.first || b != r.second || std::fabs(minutes - step["minutes_used"].get<double>()) > 1e-9)
        throw std::runtime_error("tracker snapshot: " + where);
    }
  }
}

TEST(self_training_calendar_and_clock) {
  // utc_parts against an independent inverse over four centuries, both sides of 1970 and leap days.
  for (int64_t day = -146097 * 2; day <= 146097 * 2; day += 97) {
    auto p = utc_parts(day * 86400 + 3600 * 5 + 60 * 7);
    CHECK_EQ(days_from_civil(p[0], p[1], p[2]), day);
    CHECK_EQ(p[3], 5);
    CHECK_EQ(p[4], 7);
  }
  CHECK_EQ(clock_of(utc_parts(-1)).second, std::string("1969-12-31"));
  CHECK_EQ(clock_of(utc_parts(951782400)).second, std::string("2000-02-29"));
  auto c = clock_of({2026, 11, 11, 23, 59});
  CHECK_EQ(c.first, 1439);
  CHECK_EQ(c.second, std::string("2026-11-11"));
  auto now = local_clock();
  CHECK(now.first >= 0 && now.first < 1440);
  CHECK_EQ(now.second.size(), 10u);
  // Monotonic seconds never go back.
  double a = mono_seconds(), b = mono_seconds();
  CHECK(b >= a);
}

TEST(self_training_eval_job_vectors) {
  for (auto& c : vectors().at("eval_job")) {
    EvalJob j;
    bool ok = parse_eval_job(c["body"], j);
    if (ok != c["ok"].get<bool>()) throw std::runtime_error("eval_job case: " + c["name"].get<std::string>());
    if (ok) {
      CHECK_EQ(j.digest, c["body"]["model_digest"].get<std::string>());
      CHECK_EQ(j.tasks.size(), c["body"]["tasks"].size());
      CHECK_EQ((double)j.max_tokens, c["body"]["max_tokens"].get<double>());
    }
  }
  // Bodies that are not objects, and text that is not well-formed UTF-8.
  EvalJob j;
  for (const json& b : {json(nullptr), json::array(), json("x"), json(5), json(true)}) CHECK(!parse_eval_job(b, j));
  json bad = {{"model_digest", std::string(64, '1')}, {"max_tokens", 8}, {"tasks", {{{"id", "a"}, {"prompt", std::string("x\xed\xa0\x80")}}}}};
  CHECK(!parse_eval_job(bad, j));
  bad["tasks"][0]["prompt"] = std::string("x\xc0\xaf");  // overlong
  CHECK(!parse_eval_job(bad, j));
  bad["tasks"][0]["prompt"] = std::string("x\xf0\x9f\x98\x80");  // a well-formed four-byte character
  CHECK(parse_eval_job(bad, j));
  // The JSON decoder refuses an unpaired surrogate, so such a prompt never reaches the worker.
  CHECK(json::parse(R"({"prompt":"x\ud800"})", nullptr, false).is_discarded());
}

TEST(self_training_eval_limits_match_vectors) {
  json l = vectors().at("eval_limits");
  CHECK_EQ(l["max_tasks"].get<size_t>(), EVAL_MAX_TASKS);
  CHECK_EQ(l["max_prompt_bytes"].get<size_t>(), EVAL_MAX_PROMPT_BYTES);
  CHECK_EQ(l["max_tokens"].get<uint64_t>(), EVAL_MAX_TOKENS);
  CHECK_EQ(l["max_answer_bytes"].get<size_t>(), EVAL_MAX_ANSWER_BYTES);
  CHECK_EQ(l["task_timeout_s"].get<double>(), EVAL_TASK_TIMEOUT_S);
  CHECK_EQ(l["preempt_poll_ms"].get<int>(), EVAL_PREEMPT_POLL_MS);
}

TEST(self_training_answer_vectors) {
  for (auto& c : vectors().at("eval_answer"))
    if (cap_answer(c["text"].get<std::string>()) != c["expect"].get<std::string>())
      throw std::runtime_error("answer case: " + c["name"].get<std::string>());
  // Unicode white space is trimmed like ASCII white space (as Go's strings.TrimSpace); other characters are kept.
  CHECK_EQ(cap_answer("\xc2\xa0\xe3\x80\x80 4\xe2\x80\x89\xc2\x85"), std::string("4"));
  CHECK_EQ(cap_answer("\xc3\xa9"), std::string("\xc3\xa9"));
}

TEST(self_training_stop_and_probe_vectors) {
  for (auto& c : vectors().at("eval_stop"))
    if (stop_reason(strs(c["blockers"])) != c["expect"].get<std::string>()) throw std::runtime_error("stop case: " + c["name"].get<std::string>());
  for (auto& c : vectors().at("eval_probe")) CHECK_EQ(std::lround(probe_every_s(c["preempt_s"].get<double>()) * 1000), c["every_ms"].get<long>());
}

TEST(self_training_power_supply_vectors) {
  for (auto& c : vectors().at("power_supply")) {
    auto dir = temp_dir();
    std::string root = (dir / "power_supply").string();
    if (!c["supplies"].is_null()) {
      std::filesystem::create_directories(root);
      for (auto& [name, files] : c["supplies"].items()) {
        std::filesystem::create_directories(std::filesystem::path(root) / name);
        for (auto& [f, text] : files.items()) {
          std::ofstream o(std::filesystem::path(root) / name / f, std::ios::binary);
          o << text.get<std::string>();
        }
      }
    }
    std::string got = linux_on_battery(root);
    std::filesystem::remove_all(dir);
    if (got != c["expect"].get<std::string>()) throw std::runtime_error("power case: " + c["name"].get<std::string>());
  }
}

TEST(self_training_host_readings_shape) {
  HostIdle h = host_idle_readings();
  CHECK(h.on_battery == BATTERY_YES || h.on_battery == BATTERY_NO || h.on_battery == BATTERY_UNKNOWN);
  CHECK(h.input_age_s >= 0);
#if defined(__linux__)
  CHECK(!h.input_known);  // Linux has no user-input reading
#elif !defined(_WIN32)
  CHECK_EQ(h.on_battery, std::string(BATTERY_UNKNOWN));  // macOS: fail closed
#endif
}

TEST(self_training_caps_and_gate) {
  SelfTraining off;
  CHECK_EQ(self_training_caps(off), (json{{"enabled", false}}));
  SelfTraining on;
  on.enabled = true;
  on.windows = {"22:00-07:00"};
  CHECK_EQ(self_training_caps(on), (json{{"enabled", true}, {"kinds", {"eval"}}, {"windows", {"22:00-07:00"}}, {"max_minutes_per_day", 180},
                                         {"max_gpu_util_pct", 10}, {"preempt_s", 10}}));
  CHECK_EQ(self_training_caps(on).dump().find("10.0"), std::string::npos);  // whole numbers print as integers
  on.max_gpu_util_pct = 12.5;
  CHECK_EQ(self_training_caps(on)["max_gpu_util_pct"].get<double>(), 12.5);
  CHECK_EQ(idle_work_kind("eval_job"), std::string("eval"));
  CHECK_EQ(idle_work_kind("train_job"), std::string("train"));
  CHECK_EQ(idle_work_kind("run_inference"), std::string(""));
  // Other command types pass the gate; idle work passes only when enabled and listed.
  CHECK(idle_work_allowed(off, "run_inference"));
  CHECK(!idle_work_allowed(off, "eval_job"));
  CHECK(idle_work_allowed(on, "eval_job"));
  CHECK(!idle_work_allowed(on, "train_job"));
  on.kinds = {"train"};
  CHECK(!idle_work_allowed(on, "eval_job"));
  CHECK(idle_work_allowed(on, "train_job"));
}
