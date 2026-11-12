// Idle-time self-training, the pure parts and the host readings (ADR-023 slice S2b; NODE-SPEC sections 3.2 and 10).
//
// Purpose: the C++ port of the Go node's selftrain.go (and of the Python, TypeScript and Rust ports). It holds the
// operator's `self_training` config block, the idle detector that decides from the node's own readings when the node
// is idle, the capabilities summary and the refusal gate for idle-work commands. The eval worker that runs while the
// node is idle is in selftrain_eval.cpp. All five nodes run the same shared cases (spec/vectors.json, "self_training").
//
// Inputs and trust boundaries: the config block from the operator's node.json (trusted source, still validated
// strictly); host readings (sysfs on Linux, kernel32/user32 on Windows); nothing from the network is judged here.
// Outputs: a validated SelfTraining, fixed blocker tokens, the capabilities summary.
//
// Security controls:
// - deny by default: `enabled` is false unless the operator sets it; idle work of a kind the operator did not list is
//   refused before any handler (idle_work_allowed; CWE-636, NIST SP 800-53 AC-6, CM-7);
// - strict types and closed ranges for every key, refused rather than clamped; a time window is exactly HH:MM-HH:MM in
//   ASCII digits (CWE-20, CWE-1287); error texts name the key and never echo a value;
// - fail closed: an unknown power source counts as on battery (with the default never_on_battery);
// - fixed blocker tokens in a fixed order, never text from outside (CWE-117);
// - bounded reads of small sysfs files (64 bytes; CWE-400); the Windows readings are fixed system calls, no program
//   is run (CWE-78).
//
// Dependencies: the C++17 standard library, nlohmann/json (already used by the node), POSIX localtime_r or
// <windows.h> (GetLocalTime, GetSystemPowerStatus, GetLastInputInfo, GetTickCount64).
#include <algorithm>
#include <chrono>
#include <cmath>
#include <ctime>
#include <filesystem>
#include <fstream>
#include "p2p.hpp"
#ifdef _WIN32
#include <windows.h>
#endif

namespace p2p {
namespace {
using std::runtime_error;
const char* const KINDS[] = {"eval", "train"};

bool is_kind(const std::string& k) { return k == KINDS[0] || k == KINDS[1]; }

// A whole number in [lo, hi] (an integral float such as 600.0 counts).
// SECURITY: strings, booleans, fractions and out-of-range values are refused, never coerced (CWE-1287).
uint64_t whole(const json& v, const char* key, double lo, double hi) {
  double n = v.is_number() ? v.get<double>() : NAN;
  if (!std::isfinite(n) || std::floor(n) != n || n < lo || n > hi)
    throw runtime_error(std::string("self_training.") + key + " must be a whole number from " + std::to_string((long long)lo) + " to " +
                        std::to_string((long long)hi));
  return (uint64_t)n;
}
// A JSON number in [0, hi].
double number(const json& v, const char* key, double hi) {
  double n = v.is_number() ? v.get<double>() : NAN;
  if (!std::isfinite(n) || n < 0 || n > hi) throw runtime_error(std::string("self_training.") + key + " must be a number from 0 to " + std::to_string((long long)hi));
  return n;
}
// A strict JSON boolean. SECURITY: the string "false" or the number 0 cannot switch a rule (CWE-20).
bool boolean(const json& v, const char* key) {
  if (!v.is_boolean()) throw runtime_error(std::string("self_training.") + key + " must be true or false");
  return v.get<bool>();
}
// A JSON list of strings; null is an empty list (as the Go decoder does). Throws `msg` on anything else.
std::vector<std::string> strings(const json& v, const char* msg) {
  std::vector<std::string> out;
  if (v.is_null()) return out;
  if (!v.is_array()) throw runtime_error(msg);
  for (auto& x : v) {
    if (!x.is_string()) throw runtime_error(msg);
    out.push_back(x.get<std::string>());
  }
  return out;
}
bool has(const std::vector<std::string>& v, const std::string& s) { return std::find(v.begin(), v.end(), s) != v.end(); }

// The first 64 bytes of a small text file, trimmed; "" when it cannot be read (bounded read, CWE-400).
std::string read_small(const std::filesystem::path& p) {
  std::ifstream f(p, std::ios::binary);
  if (!f) return "";
  std::string b(64, '\0');
  f.read(&b[0], (std::streamsize)b.size());
  b.resize((size_t)std::max<std::streamsize>(f.gcount(), 0));
  auto ws = [](char c) { return c == ' ' || c == '\t' || c == '\r' || c == '\n'; };
  while (!b.empty() && ws(b.back())) b.pop_back();
  size_t i = 0;
  while (i < b.size() && ws(b[i])) i++;
  return b.substr(i);
}
}  // namespace

const char* const BATTERY_YES = "yes";
const char* const BATTERY_NO = "no";
const char* const BATTERY_UNKNOWN = "unknown";

bool parse_window(const std::string& w, int& start, int& end, std::string* err) {
  auto fail = [&](const char* m) { if (err) *err = m; return false; };
  // Exactly "DD:DD-DD:DD": 11 bytes, fixed separators, ASCII digits everywhere else.
  if (w.size() != 11 || w[2] != ':' || w[5] != '-' || w[8] != ':') return fail("a window is not HH:MM-HH:MM");
  for (int i : {0, 1, 3, 4, 6, 7, 9, 10})
    if (w[i] < '0' || w[i] > '9') return fail("a window is not HH:MM-HH:MM");
  auto two = [&](int i) { return (w[i] - '0') * 10 + (w[i + 1] - '0'); };
  int h1 = two(0), m1 = two(3), h2 = two(6), m2 = two(9);
  if (h1 > 23 || h2 > 23 || m1 > 59 || m2 > 59) return fail("a window is not HH:MM-HH:MM");
  start = h1 * 60 + m1;
  end = h2 * 60 + m2;
  // An empty and a whole-day range would look the same; an empty list already means "always".
  if (start == end) return fail("a window has the same start and end");
  return true;
}

bool in_windows(const std::vector<std::string>& windows, int minute) {
  if (windows.empty()) return true;
  for (auto& w : windows) {
    int s, e;
    if (!parse_window(w, s, e)) continue;  // validated at start-up; never reached
    if ((s < e && minute >= s && minute < e) || (s > e && (minute >= s || minute < e))) return true;
  }
  return false;
}

// Unknown keys are ignored (as everywhere in node.json). A key set to null keeps its default, except that a null list
// is an empty list; this matches the Go node's decoder. SECURITY: every range is closed at both ends and a value
// outside it is refused, never clamped (CWE-1287, CWE-770); enabled with no kind is refused.
SelfTraining parse_self_training(const json* raw) {
  SelfTraining s;
  if (!raw || raw->is_null()) return s;
  if (!raw->is_object()) throw runtime_error("self_training must be an object");
  const json& m = *raw;
  auto present = [&](const char* k) -> const json* { auto it = m.find(k); return it == m.end() ? nullptr : &*it; };
  auto set = [&](const char* k) -> const json* { auto p = present(k); return p && !p->is_null() ? p : nullptr; };
  if (auto v = set("enabled")) s.enabled = boolean(*v, "enabled");
  if (auto v = set("allow_gpu_with_loaded_models")) s.allow_gpu_with_loaded_models = boolean(*v, "allow_gpu_with_loaded_models");
  if (auto v = set("require_no_user_input")) s.require_no_user_input = boolean(*v, "require_no_user_input");
  if (auto v = set("never_on_battery")) s.never_on_battery = boolean(*v, "never_on_battery");
  if (auto v = present("kinds")) s.kinds = strings(*v, "self_training.kinds must be a list of eval or train");
  std::vector<std::string> seen;
  for (auto& k : s.kinds) {
    if (!is_kind(k) || has(seen, k)) throw runtime_error("self_training.kinds: unknown or repeated kind (eval, train)");
    seen.push_back(k);
  }
  if (s.enabled && s.kinds.empty()) throw runtime_error("self_training.kinds must list eval or train when enabled");
  if (auto v = set("idle_after_s")) s.idle_after_s = whole(*v, "idle_after_s", 60, 86400);
  if (auto v = set("max_minutes_per_day")) s.max_minutes_per_day = whole(*v, "max_minutes_per_day", 1, 1440);
  if (auto v = set("preempt_s")) s.preempt_s = whole(*v, "preempt_s", 1, 120);
  if (auto v = present("windows")) s.windows = strings(*v, "self_training.windows must be a list of HH:MM-HH:MM");
  if (s.windows.size() > ST_MAX_WINDOWS) throw runtime_error("self_training.windows: at most 8 ranges");
  for (auto& w : s.windows) {
    int a, b;
    std::string e;
    if (!parse_window(w, a, b, &e)) throw runtime_error("self_training.windows: " + e);
  }
  if (auto v = set("max_disk_gb")) s.max_disk_gb = number(*v, "max_disk_gb", MAX_MODEL_DISK_GB);
  if (auto v = set("max_gpu_util_pct")) s.max_gpu_util_pct = number(*v, "max_gpu_util_pct", 100);
  return s;
}

std::vector<std::string> idle_blockers(const SelfTraining& s, const IdleLimits& lim, const IdleProbe& p) {
  std::vector<std::string> out;
  if (!s.enabled) out.push_back("disabled");
  if (p.active_jobs > 0) out.push_back("active_jobs");
  if (p.sandbox_busy) out.push_back("sandbox_busy");
  if (p.auto_load_busy) out.push_back("auto_load");
  // One idle job at a time; it also restarts the settling period, which spaces idle jobs by idle_after_s.
  if (p.idle_work_busy) out.push_back("idle_work");
  if (p.cpu_util_pct >= lim.max_cpu_util_pct) out.push_back("cpu_util");
  // 100 turns the RAM check off, as for the admission policy (NODE-SPEC section 4).
  if (lim.max_ram_util_pct < 100 && p.ram_util_pct >= lim.max_ram_util_pct) out.push_back("ram_util");
  if (p.gpu_known) {
    if (p.gpu_util_pct > s.max_gpu_util_pct) out.push_back("gpu_util");
  } else if (p.loaded_models > 0 && !s.allow_gpu_with_loaded_models) {
    out.push_back("gpu_unknown_model_loaded");
  }
  if (p.temp_c > 0 && lim.max_temp_c > 0 && p.temp_c >= lim.max_temp_c) out.push_back("temperature");
  if (!in_windows(s.windows, p.minute)) out.push_back("outside_windows");
  if (s.never_on_battery) {
    if (p.on_battery == BATTERY_YES) out.push_back("on_battery");
    // SECURITY: fail closed; a machine whose power source cannot be read is treated as unplugged (CWE-636).
    else if (p.on_battery != BATTERY_NO) out.push_back("battery_unknown");
  }
  if (s.require_no_user_input && p.user_input_known && p.user_input_age_s < (double)s.idle_after_s) out.push_back("user_input");
  if (p.minutes_used >= (double)s.max_minutes_per_day) out.push_back("minutes_budget");
  if ((s.max_disk_gb > 0 && p.disk_used_gb >= s.max_disk_gb) || (s.max_disk_gb == 0 && p.disk_used_gb > 0)) out.push_back("disk_budget");
  return out;
}

void IdleTracker::roll_day(const std::string& day) {
  if (day != day_) {
    day_ = day;
    minutes_ = 0;
  }
}
std::pair<bool, std::vector<std::string>> IdleTracker::observe(const SelfTraining& s, const IdleLimits& lim, IdleProbe& p) {
  std::lock_guard<std::mutex> g(mu_);
  roll_day(p.day);
  p.minutes_used = minutes_;
  auto blockers = idle_blockers(s, lim, p);
  bool ready = false;
  if (!blockers.empty()) {
    have_quiet_ = false;
  } else {
    if (!have_quiet_) {
      have_quiet_ = true;
      quiet_since_ = p.mono;
    }
    ready = p.mono - quiet_since_ >= (double)s.idle_after_s;
    if (!ready) blockers = {"settling"};
  }
  ready_ = ready;
  blockers_ = blockers;
  return {ready, blockers};
}
void IdleTracker::spend(const std::string& day, double minutes) {
  std::lock_guard<std::mutex> g(mu_);
  roll_day(day);
  minutes_ += minutes;
}
double IdleTracker::minutes() {
  std::lock_guard<std::mutex> g(mu_);
  return minutes_;
}
void IdleTracker::snapshot(bool& ready, std::vector<std::string>& blockers, double& minutes) {
  std::lock_guard<std::mutex> g(mu_);
  ready = ready_;
  blockers = blockers_;
  minutes = minutes_;
}

double mono_seconds() {
  // Monotonic: a wall clock that is set or shifts for daylight saving never makes the node ready early.
  static const auto start = std::chrono::steady_clock::now();
  return std::chrono::duration<double>(std::chrono::steady_clock::now() - start).count();
}

std::array<int64_t, 5> utc_parts(int64_t secs) {
  // Floor division, so times before 1970 also map to the right day.
  int64_t days = secs / 86400, rem = secs % 86400;
  if (rem < 0) { rem += 86400; days -= 1; }
  // Howard Hinnant's days-to-civil algorithm.
  int64_t z = days + 719468;
  int64_t era = (z >= 0 ? z : z - 146096) / 146097;
  int64_t doe = z - era * 146097;
  int64_t yoe = (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365;
  int64_t doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
  int64_t mp = (5 * doy + 2) / 153;
  int64_t d = doy - (153 * mp + 2) / 5 + 1;
  int64_t m = mp < 10 ? mp + 3 : mp - 9;
  int64_t y = yoe + era * 400 + (m <= 2 ? 1 : 0);
  return {y, m, d, rem / 3600, (rem % 3600) / 60};
}

std::pair<int, std::string> clock_of(const std::array<int64_t, 5>& p) {
  char b[32];
  std::snprintf(b, sizeof b, "%04lld-%02lld-%02lld", (long long)p[0], (long long)p[1], (long long)p[2]);
  return {(int)(p[3] * 60 + p[4]), b};
}

std::pair<int, std::string> local_clock() {
  std::array<int64_t, 5> parts{};
  bool ok = false;
#ifdef _WIN32
  SYSTEMTIME t;
  GetLocalTime(&t);
  parts = {t.wYear, t.wMonth, t.wDay, t.wHour, t.wMinute};
  ok = true;
#else
  std::time_t now = std::time(nullptr);
  std::tm tm{};
  // localtime_r is the thread-safe variant; it writes only into tm.
  if (localtime_r(&now, &tm)) {
    parts = {(int64_t)tm.tm_year + 1900, (int64_t)tm.tm_mon + 1, tm.tm_mday, tm.tm_hour, tm.tm_min};
    ok = true;
  }
#endif
  // Falls back to UTC when the operating system gives no plausible local time.
  if (!ok || parts[1] < 1 || parts[1] > 12 || parts[2] < 1 || parts[2] > 31 || parts[3] < 0 || parts[3] > 23 || parts[4] < 0 ||
      parts[4] > 59)
    parts = utc_parts((int64_t)std::time(nullptr));
  return clock_of(parts);
}

json self_training_caps(const SelfTraining& s) {
  // A node that did not opt in reveals nothing but enabled: false.
  if (!s.enabled) return {{"enabled", false}};
  json g = s.max_gpu_util_pct == std::floor(s.max_gpu_util_pct) ? json((int64_t)s.max_gpu_util_pct) : json(s.max_gpu_util_pct);
  return {{"enabled", true}, {"kinds", s.kinds}, {"windows", s.windows}, {"max_minutes_per_day", s.max_minutes_per_day},
          {"max_gpu_util_pct", g}, {"preempt_s", s.preempt_s}};
}

std::string idle_work_kind(const std::string& typ) {
  if (typ == "eval_job") return "eval";
  if (typ == "train_job") return "train";
  return "";
}

bool idle_work_allowed(const SelfTraining& s, const std::string& typ) {
  std::string k = idle_work_kind(typ);
  // SECURITY: false unless the operator enabled self_training and listed the kind; the node calls this before any
  // handler, so a gateway that ignores the capabilities report cannot bypass the opt-in (CWE-636, NIST AC-6).
  return k.empty() || (s.enabled && has(s.kinds, k));
}

// A Discharging battery means on battery. A Mains or USB supply that is online, or no battery at all (desktop,
// server, container), means not on battery. A battery of a peripheral (scope Device: a wireless mouse) is ignored.
// A directory that cannot be read is unknown, which the detector treats as on battery (fail closed, CWE-636).
std::string linux_on_battery(const std::string& root) {
  namespace fs = std::filesystem;
  std::error_code ec;
  fs::directory_iterator it(root, ec), end;
  if (ec) return BATTERY_UNKNOWN;
  bool has_battery = false, discharging = false, mains_online = false;
  for (; it != end; it.increment(ec)) {
    if (ec) break;
    fs::path d = it->path();
    std::string type = read_small(d / "type");
    if (type == "Battery") {
      if (read_small(d / "scope") == "Device") continue;
      has_battery = true;
      if (read_small(d / "status") == "Discharging") discharging = true;
    } else if ((type == "Mains" || type == "USB") && read_small(d / "online") == "1") {
      mains_online = true;
    }
  }
  if (!has_battery || (mains_online && !discharging)) return BATTERY_NO;
  if (discharging) return BATTERY_YES;
  // A battery that is Charging, Full or Not charging while no supply reports online: treat as plugged in.
  return BATTERY_NO;
}

// Linux: sysfs power supplies; the time since the last input is not available there, so the user-input rule does not
// apply. Windows: GetSystemPowerStatus and GetLastInputInfo. Other systems (macOS): unknown, so with the default
// never_on_battery the node is never idle there (fail closed); no tool is run.
HostIdle host_idle_readings() {
  HostIdle h;
#if defined(_WIN32)
  SYSTEM_POWER_STATUS ps;
  // SECURITY: fixed kernel32/user32 calls, no program is run (CWE-78); a failed call is unknown (fail closed).
  if (GetSystemPowerStatus(&ps)) h.on_battery = ps.ACLineStatus == 0 ? BATTERY_YES : ps.ACLineStatus == 1 ? BATTERY_NO : BATTERY_UNKNOWN;
  LASTINPUTINFO li;
  li.cbSize = sizeof li;
  li.dwTime = 0;
  if (GetLastInputInfo(&li)) {
    // GetLastInputInfo is a 32-bit tick count: compare with the low 32 bits of GetTickCount64, so the unsigned
    // difference survives the 49-day wrap.
    DWORD now = (DWORD)GetTickCount64();
    h.input_age_s = (double)(DWORD)(now - li.dwTime) / 1000.0;
    h.input_known = true;
  }
#elif defined(__linux__)
  h.on_battery = linux_on_battery(POWER_SUPPLY_ROOT);
#endif
  return h;
}
}  // namespace p2p
