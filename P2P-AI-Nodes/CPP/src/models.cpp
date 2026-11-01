// Hardware-aware model selection (NODE-SPEC section 5) and hardware detection (section 8).
#include <algorithm>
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
    g.vendor = "nvidia"; g.model = p[0]; g.vram_gb = n[0] / 1024.0; g.free_gb = n[1] / 1024.0; g.util_pct = n[2]; g.temp_c = n[3];
    gpus.push_back(g);
  }
  return gpus;
}

std::vector<Gpu> query_gpus() {
  // SECURITY: fixed command string, no user input (CWE-78).
#ifdef _WIN32
  FILE* f = _popen("nvidia-smi --query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu --format=csv,noheader,nounits 2>nul", "r");
#else
  FILE* f = popen("nvidia-smi --query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu --format=csv,noheader,nounits 2>/dev/null", "r");
#endif
  if (!f) return {};
  std::string out;
  char buf[512];
  while (fgets(buf, sizeof buf, f)) out += buf;
#ifdef _WIN32
  _pclose(f);
#else
  pclose(f);
#endif
  return parse_nvidia_smi(out);
}

Hardware detect_hardware(const Config& c) {
  Hardware h;
  if (!c.hw_gpu_vram_gb.empty()) {
    for (double v : c.hw_gpu_vram_gb) { Gpu g; g.vram_gb = v; g.free_gb = v; h.gpus.push_back(g); }
  } else {
    h.gpus = query_gpus();
  }
  h.cpu_cores = c.hw_cpu_cores > 0 ? c.hw_cpu_cores : std::max(1u, std::thread::hardware_concurrency());
  h.ram_gb = c.hw_ram_gb > 0 ? c.hw_ram_gb : total_ram_gb();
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

// CPU utilisation proxy; 0 means unknown (never blocks).
double cpu_util_pct() {
#ifdef _WIN32
  return 0.0;
#else
  std::ifstream f("/proc/loadavg");
  double l;
  if (!(f >> l)) return 0.0;
  return std::min(100.0, l / std::max(1u, std::thread::hardware_concurrency()) * 100.0);
#endif
}
}  // namespace p2p
