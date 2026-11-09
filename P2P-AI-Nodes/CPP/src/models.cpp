// Hardware-aware model selection (NODE-SPEC section 5) and hardware detection (section 8).
#include <algorithm>
#include <chrono>
#include <mutex>
#include <cmath>
#include <cstdio>
#include <fstream>
#include <sstream>
#include <limits>
#include "p2p.hpp"
#ifdef _WIN32
#include <windows.h>
#endif

namespace p2p {

const std::vector<CatalogModel> DEFAULT_CATALOG = {{"llama3.2:1b", 1.2, 1.3}, {"llama3.2:3b", 3.2, 2.0}, {"qwen2.5:7b", 7.6, 4.7}, {"llama3.1:8b", 8.0, 4.9},
                                                   {"qwen2.5:14b", 14.8, 9.0}, {"qwen2.5:32b", 32.8, 20.0}, {"llama3.1:70b", 70.6, 40.0}};

std::vector<std::string> select_models(const Hardware& hw, const std::vector<CatalogModel>& cat, size_t max_models) {
  size_t cap = std::min(max_models, HARD_MAX_MODELS);
  if (cap == 0) return {};
  double gpu = 0;
  for (auto& g : hw.gpus) gpu = std::max(gpu, g.vram_gb);
  double budget = gpu > 0 ? gpu * 0.9 : hw.ram_gb * 0.5;
  double limit = gpu > 0 ? std::numeric_limits<double>::infinity() : 14.0;
  std::vector<CatalogModel> c;
  for (auto& m : cat)
    if (m.size_gb <= budget && m.params_b <= limit) c.push_back(m);
  std::sort(c.begin(), c.end(), [](const CatalogModel& a, const CatalogModel& b) { return a.params_b != b.params_b ? a.params_b > b.params_b : a.name < b.name; });
  if (c.empty()) return {};
  std::vector<std::string> out = {c[0].name};
  if (cap >= 2) {
    double rem = budget - c[0].size_gb;
    for (size_t i = 1; i < c.size(); i++)
      if (c[i].size_gb <= rem && c[i].params_b <= 4.0) { out.push_back(c[i].name); break; }
  }
  return out;
}

std::vector<Gpu> parse_nvidia_smi(const std::string& text) {
  std::vector<Gpu> gpus;
  std::istringstream in(text);
  std::string line;
  while (std::getline(in, line)) {
    std::vector<std::string> p;
    std::istringstream ls(line);
    std::string f;
    while (std::getline(ls, f, ',')) {
      size_t a = f.find_first_not_of(" \t\r\n"), b = f.find_last_not_of(" \t\r\n");
      p.push_back(a == std::string::npos ? "" : f.substr(a, b - a + 1));
    }
    if (p.size() < 5) continue;
    double n[4];
    bool ok = true;
    for (int i = 0; i < 4; i++) {
      char* end = nullptr;
      n[i] = strtod(p[i + 1].c_str(), &end);
      if (p[i + 1].empty() || *end) ok = false;
    }
    if (!ok) continue;
    Gpu g;
    g.vendor = "nvidia"; g.backend = "cuda"; g.model = p[0]; g.vram_gb = n[0] / 1024.0; g.free_gb = n[1] / 1024.0; g.util_pct = n[2]; g.temp_c = n[3];
    gpus.push_back(g);
  }
  return gpus;
}

namespace {
std::vector<std::string> split_trim(const std::string& line, char delim) {
  std::vector<std::string> p;
  std::istringstream ls(line);
  std::string f;
  while (std::getline(ls, f, delim)) {
    size_t a = f.find_first_not_of(" \t\r\n"), b = f.find_last_not_of(" \t\r\n");
    p.push_back(a == std::string::npos ? "" : f.substr(a, b - a + 1));
  }
  if (!line.empty() && line.back() == delim) p.push_back("");
  return p;
}
std::string lower(std::string s) {
  for (auto& c : s) c = (char)tolower((unsigned char)c);
  return s;
}
bool contains(const std::string& s, const char* sub) { return s.find(sub) != std::string::npos; }
bool parse_num(const std::string& s, double& out) {
  char* end = nullptr;
  out = strtod(s.c_str(), &end);
  return !s.empty() && !*end && std::isfinite(out);
}
// SECURITY: fixed command string, no user input (CWE-78). Output is untrusted and size-bounded (CWE-400).
std::string run_cmd(const char* cmd) {
#ifdef _WIN32
  FILE* f = _popen(cmd, "r");
#else
  FILE* f = popen(cmd, "r");
#endif
  if (!f) return "";
  std::string out;
  char buf[512];
  while (fgets(buf, sizeof buf, f) && out.size() < (1u << 20)) out += buf;
#ifdef _WIN32
  _pclose(f);
#else
  pclose(f);
#endif
  return out;
}
}  // namespace

std::string vendor_from_text(const std::string& s) {
  std::string t = lower(s);
  if (contains(t, "nvidia")) return "nvidia";
  if (contains(t, "amd") || contains(t, "advanced micro") || contains(t, "radeon") || contains(t, "ati ")) return "amd";
  if (contains(t, "intel")) return "intel";
  if (contains(t, "apple")) return "apple";
  return "other";
}

std::string default_backend(const std::string& v) {
  if (v == "nvidia") return "cuda";
  if (v == "amd") return "rocm";
  if (v == "apple") return "metal";
  return "vulkan";
}

// Parses `rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv` (header-driven).
std::vector<Gpu> parse_rocm_smi(const std::string& text) {
  std::vector<Gpu> gpus;
  std::vector<std::string> lines;
  std::istringstream in(text);
  std::string l;
  while (std::getline(in, l)) {
    auto t = split_trim(l, '\n');
    if (!t.empty() && !t[0].empty()) lines.push_back(t[0]);
  }
  if (lines.size() < 2) return gpus;
  auto head = split_trim(lines[0], ',');
  auto col = [&](const char* sub) {
    for (size_t i = 0; i < head.size(); i++)
      if (contains(lower(head[i]), sub)) return (int)i;
    return -1;
  };
  int cn = col("card series"), ct = col("vram total memory"), cu = col("vram total used"), cuse = col("gpu use"), ctemp = col("temperature");
  if (ct < 0) return gpus;
  auto get = [](const std::vector<std::string>& p, int i, double& v) {
    if (i < 0) { v = 0; return true; }
    return (size_t)i < p.size() && parse_num(p[i], v);
  };
  const double GIB = 1073741824.0;
  for (size_t k = 1; k < lines.size(); k++) {
    auto p = split_trim(lines[k], ',');
    double total, used, use, temp;
    if (!get(p, ct, total) || !get(p, cu, used) || !get(p, cuse, use) || !get(p, ctemp, temp)) continue;
    Gpu g;
    g.vendor = "amd"; g.backend = "rocm";
    g.model = cn >= 0 && (size_t)cn < p.size() ? p[cn] : "AMD GPU";
    g.vram_gb = total / GIB; g.free_gb = std::max(0.0, total - used) / GIB; g.util_pct = use; g.temp_c = temp;
    gpus.push_back(g);
  }
  return gpus;
}

// Parses 'name|adapter_ram_bytes|vendor|driver'. WMI AdapterRAM is 32-bit (<=4 GiB): it under-reports big cards
// (conservative for tiering); use the config hardware override for exact VRAM.
std::vector<Gpu> parse_wmi(const std::string& text) {
  std::vector<Gpu> gpus;
  std::istringstream in(text);
  std::string line;
  while (std::getline(in, line)) {
    auto p = split_trim(line, '|');
    if (p.size() < 4 || p[0].empty()) continue;
    std::string n = lower(p[0]);
    if (contains(n, "basic display") || contains(n, "remote display") || contains(n, "virtual")) continue;
    double ram = 0;
    parse_num(p[1], ram);
    Gpu g;
    g.vendor = vendor_from_text(p[2] + " " + p[0]); g.model = p[0]; g.backend = "directml"; g.driver = p[3];
    g.vram_gb = ram / 1073741824.0; g.free_gb = g.vram_gb;
    gpus.push_back(g);
  }
  return gpus;
}

// Apple Silicon: unified memory; ~75% of RAM is GPU-addressable (estimate).
std::vector<Gpu> apple_gpu(const std::string& os, const std::string& arch, double ram_gb) {
  if (os != "darwin" || arch != "arm64") return {};
  Gpu g;
  g.vendor = "apple"; g.backend = "metal"; g.model = "Apple Silicon GPU";
  g.vram_gb = std::round(ram_gb * 0.75 * 100.0) / 100.0; g.free_gb = g.vram_gb;
  return {g};
}

std::vector<Gpu> query_gpus() {
#ifdef _WIN32
  const char* nv = "nvidia-smi --query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu --format=csv,noheader,nounits 2>nul";
  const char* rc = "rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv 2>nul";
#else
  const char* nv = "nvidia-smi --query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu --format=csv,noheader,nounits 2>/dev/null";
  const char* rc = "rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv 2>/dev/null";
#endif
  auto g = parse_nvidia_smi(run_cmd(nv));
  auto a = parse_rocm_smi(run_cmd(rc));
  g.insert(g.end(), a.begin(), a.end());
  return g;
}

Hardware detect_hardware(const Config& c) {
  Hardware h;
  h.cpu_cores = c.hw_cpu_cores > 0 ? c.hw_cpu_cores : std::max(1u, std::thread::hardware_concurrency());
  h.ram_gb = c.hw_ram_gb > 0 ? c.hw_ram_gb : total_ram_gb();
  if (!c.hw_gpu_vram_gb.empty()) {
    for (size_t i = 0; i < c.hw_gpu_vram_gb.size(); i++) {
      Gpu g;
      g.vendor = i < c.hw_gpu_vendors.size() ? c.hw_gpu_vendors[i] : "";
      g.model = i < c.hw_gpu_models.size() ? c.hw_gpu_models[i] : "";
      g.backend = default_backend(g.vendor);
      g.vram_gb = c.hw_gpu_vram_gb[i]; g.free_gb = g.vram_gb;
      h.gpus.push_back(g);
    }
  } else if (!(getenv("P2P_NODE_GPU_PROBE") && std::string(getenv("P2P_NODE_GPU_PROBE")) == "0")) {  // =0 disables probing (CI / CPU-only)
    h.gpus = query_gpus();
#ifdef _WIN32
    if (h.gpus.empty())
      h.gpus = parse_wmi(run_cmd("powershell -NoProfile -NonInteractive -Command \"Get-CimInstance Win32_VideoController | ForEach-Object { '{0}|{1}|{2}|{3}' -f $_.Name,$_.AdapterRAM,$_.AdapterCompatibility,$_.DriverVersion }\" 2>nul"));
#endif
#ifdef __APPLE__
    if (h.gpus.empty()) h.gpus = apple_gpu("darwin", "arm64", h.ram_gb);
#endif
  }
  return h;
}

double total_ram_gb() {
#ifdef _WIN32
  MEMORYSTATUSEX m{};
  m.dwLength = sizeof m;
  return GlobalMemoryStatusEx(&m) ? (double)m.ullTotalPhys / (double)(1ull << 30) : 0.0;
#else
  std::ifstream f("/proc/meminfo");
  std::string k;
  double kb;
  while (f >> k) {
    if (k == "MemTotal:" && (f >> kb)) return kb / (double)(1u << 20);
    f.ignore(1 << 20, '\n');
  }
  return 0.0;
#endif
}

// ---- RAM readings (NODE-SPEC 8.2, vectors meminfo) ----
// SECURITY: strict line grammar, a 2^53 bound and overflow checks before multiplying (CWE-20, CWE-190), so odd input
// can't produce a huge or negative reading that would switch the memory check off or on by mistake. Unknown (-1)
// skips the memory check; the CPU, GPU and temperature limits still apply.
namespace {
const int64_t kMemLimit = int64_t(1) << 53;
// 1..max_len ASCII digits (no sign, spaces or exponent); false otherwise. At most 15 digits: no overflow.
bool mem_digits(const std::string& s, size_t max_len, int64_t& out) {
  if (s.empty() || s.size() > max_len) return false;
  int64_t n = 0;
  for (char c : s) {
    if (c < '0' || c > '9') return false;
    n = n * 10 + (c - '0');
  }
  out = n;
  return true;
}
std::vector<std::string> split_lines(const std::string& text) {
  std::vector<std::string> out;
  size_t start = 0;
  for (;;) {
    size_t nl = text.find('\n', start);
    out.push_back(text.substr(start, nl == std::string::npos ? std::string::npos : nl - start));
    if (nl == std::string::npos) return out;
    start = nl + 1;
  }
}
std::string trim(const std::string& s) {
  size_t a = s.find_first_not_of(" \t\r\n\v\f"), b = s.find_last_not_of(" \t\r\n\v\f");
  return a == std::string::npos ? "" : s.substr(a, b - a + 1);
}
}  // namespace

std::pair<int64_t, int64_t> parse_meminfo(const std::string& text) {
  int64_t total = -1, avail = -1;
  bool seen_total = false, seen_avail = false;
  for (auto& line : split_lines(text)) {
    std::istringstream is(line);
    std::vector<std::string> f;
    for (std::string w; is >> w;) f.push_back(w);
    if (f.empty()) continue;
    bool is_total = f[0] == "MemTotal:", is_avail = f[0] == "MemAvailable:";
    if ((!is_total && !is_avail) || (is_total && seen_total) || (is_avail && seen_avail)) continue;
    int64_t n = 0, v = -1;
    // n has at most 15 digits, so n * 1024 < 2^63 and the 2^53 check is exact.
    if (f.size() == 3 && f[2] == "kB" && mem_digits(f[1], 15, n) && n * 1024 < kMemLimit) v = n * 1024;
    if (is_total) { total = v; seen_total = true; }
    else { avail = v; seen_avail = true; }
  }
  return {total, avail};
}

int64_t parse_vm_stat(const std::string& text) {
  auto lines = split_lines(text);
  const std::string& head = lines[0];
  const std::string P = "(page size of ";
  size_t i = head.find(P);
  if (i == std::string::npos) return -1;
  std::string rest = head.substr(i + P.size());
  size_t j = rest.find(" bytes)");
  int64_t page = 0;
  if (j == std::string::npos || j == 0 || !mem_digits(rest.substr(0, j), 7, page) || page < 1 || page > 1048576) return -1;
  const char* names[3] = {"Pages free", "Pages inactive", "Pages speculative"};
  int64_t vals[3] = {-1, -1, -1};
  for (size_t li = 1; li < lines.size(); ++li) {
    size_t k = lines[li].find(':');
    if (k == std::string::npos) continue;
    std::string name = trim(lines[li].substr(0, k)), v = trim(lines[li].substr(k + 1));
    int idx = -1;
    for (int n = 0; n < 3; ++n)
      if (name == names[n]) idx = n;
    if (idx < 0 || vals[idx] >= 0) continue;  // not needed, or a later duplicate
    if (!v.empty() && v.back() == '.') v.pop_back();
    int64_t n = 0;
    if (!mem_digits(v, 15, n)) return -1;
    vals[idx] = n;
  }
  int64_t sum = 0;
  for (int64_t v : vals) {
    if (v < 0) return -1;
    sum += v;  // three values below 10^15: no overflow
  }
  // SECURITY: compare before multiplying; sum * page can overflow int64 (CWE-190).
  if (sum > (kMemLimit - 1) / page) return -1;
  return sum * page;
}

std::pair<double, int64_t> ram_reading(int64_t total, int64_t available) {
  if (total <= 0 || available < 0) return {0.0, -1};
  int64_t a = std::min(available, total);
  return {100.0 * (double)(total - a) / (double)total, a};
}

std::pair<double, int64_t> ram_status(int64_t total_hint) {
#ifdef _WIN32
  (void)total_hint;
  MEMORYSTATUSEX m{};
  m.dwLength = sizeof m;
  if (!GlobalMemoryStatusEx(&m) || m.ullTotalPhys >= (uint64_t)kMemLimit || m.ullAvailPhys >= (uint64_t)kMemLimit) return {0.0, -1};
  return ram_reading((int64_t)m.ullTotalPhys, (int64_t)m.ullAvailPhys);
#elif defined(__APPLE__)
  return ram_reading(total_hint, parse_vm_stat(run_cmd("vm_stat")));
#else
  (void)total_hint;
  std::ifstream f("/proc/meminfo", std::ios::binary);
  if (!f) return {0.0, -1};
  std::string text(1 << 16, '\0');  // SECURITY: bounded read (CWE-400)
  f.read(&text[0], (std::streamsize)text.size());
  text.resize((size_t)f.gcount());
  auto r = parse_meminfo(text);
  return ram_reading(r.first, r.second);
#endif
}

int64_t mem_free_bytes(int64_t available, int64_t ram_cap, const std::vector<Gpu>& live) {
  if (available < 0) return -1;
  if (ram_cap > 0) available = std::min(available, ram_cap);
  int64_t vram = 0;
  for (auto& g : live)
    if ((g.backend == "cuda" || g.backend == "rocm") && g.free_gb > 0) vram += (int64_t)(g.free_gb * (double)(1ull << 30));
  return available + vram;
}

// SECURITY: invalid samples (no time passed, counters going backwards, idle > total) never produce a reading,
// so a counter reset cannot report a fake 0 % to the overload policy (CWE-20).
double cpu_util_from_times(const CpuTimes& p, const CpuTimes& c) {
  if (c.idle < p.idle || c.kernel < p.kernel || c.user < p.user) return -1;
  const uint64_t idle = c.idle - p.idle, total = (c.kernel - p.kernel) + (c.user - p.user);
  if (total == 0 || idle > total) return -1;
  return 100.0 * (1.0 - (double)idle / (double)total);
}

#ifdef _WIN32
namespace {
bool read_system_times(CpuTimes& t) {
  FILETIME i{}, k{}, u{};
  if (!GetSystemTimes(&i, &k, &u)) return false;
  auto ft = [](const FILETIME& f) { return ((uint64_t)f.dwHighDateTime << 32) | f.dwLowDateTime; };
  t = CpuTimes{ft(i), ft(k), ft(u)};
  return true;
}
// SECURITY: sampler state is shared by the heartbeat and executor threads; guarded by a mutex (CWE-362).
std::mutex g_cpu_mu;
bool g_cpu_have = false;
CpuTimes g_cpu_prev;
std::chrono::steady_clock::time_point g_cpu_at;
double g_cpu_last = 0.0;
}  // namespace
#endif

void prime_cpu_util() { (void)cpu_util_pct(); }

// CPU utilisation (NODE-SPEC 8.1). Windows: GetSystemTimes deltas at least 1 s apart, previous value kept on
// an invalid pair, 0 until the second sample. Elsewhere: load average / cores. 0 means unknown (never blocks).
double cpu_util_pct() {
#ifdef _WIN32
  std::lock_guard<std::mutex> lk(g_cpu_mu);
  const auto now = std::chrono::steady_clock::now();
  if (g_cpu_have && now - g_cpu_at < std::chrono::seconds(1)) return g_cpu_last;
  CpuTimes t;
  if (!read_system_times(t)) return g_cpu_last;
  if (g_cpu_have) {
    const double v = cpu_util_from_times(g_cpu_prev, t);
    if (v >= 0) g_cpu_last = v;
  }
  g_cpu_prev = t;
  g_cpu_at = now;
  g_cpu_have = true;
  return g_cpu_last;
#else
  std::ifstream f("/proc/loadavg");
  double l;
  if (!(f >> l)) return 0.0;
  return std::min(100.0, l / std::max(1u, std::thread::hardware_concurrency()) * 100.0);
#endif
}
}  // namespace p2p
