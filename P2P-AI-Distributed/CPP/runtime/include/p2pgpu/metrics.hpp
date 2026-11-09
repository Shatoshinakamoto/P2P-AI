// metrics.hpp -- lock-protected counters and latency histograms with Prometheus
// text exposition. Used by stage runners and transports for observability.
// SECURITY: metric names/labels are fixed identifiers chosen by code, never by
// peers, so exposition cannot be used for label injection (CWE-117). Metrics
// never contain prompts, activations, keys or peer secrets (CWE-532).
// NIST SP 800-53 AU-2/SI-4 (monitoring). Built via CMake (see BUILD.md).
#pragma once
#include <array>
#include <chrono>
#include <cstdint>
#include <map>
#include <mutex>
#include <sstream>
#include <string>

namespace p2pgpu {

class Metrics {
 public:
  // Latency bucket upper bounds in microseconds.
  static constexpr std::array<uint64_t, 8> kBuckets = {100, 500, 1000, 5000, 10000, 50000, 100000, 1000000};

  void inc(const std::string& name, uint64_t by = 1) {
    std::lock_guard<std::mutex> g(m_);
    counters_[name] += by;
  }
  uint64_t counter(const std::string& name) const {
    std::lock_guard<std::mutex> g(m_);
    auto it = counters_.find(name);
    return it == counters_.end() ? 0 : it->second;
  }
  void observe_us(const std::string& name, uint64_t us) {
    std::lock_guard<std::mutex> g(m_);
    auto& h = hist_[name];
    for (size_t i = 0; i < kBuckets.size(); ++i)
      if (us <= kBuckets[i]) ++h.buckets[i];
    ++h.count;
    h.sum_us += us;
  }
  uint64_t hist_count(const std::string& name) const {
    std::lock_guard<std::mutex> g(m_);
    auto it = hist_.find(name);
    return it == hist_.end() ? 0 : it->second.count;
  }
  // Prometheus text format (cumulative buckets).
  std::string render() const {
    std::lock_guard<std::mutex> g(m_);
    std::ostringstream o;
    for (const auto& [k, v] : counters_) o << "p2pgpu_" << k << "_total " << v << "\n";
    for (const auto& [k, h] : hist_) {
      for (size_t i = 0; i < kBuckets.size(); ++i)
        o << "p2pgpu_" << k << "_us_bucket{le=\"" << kBuckets[i] << "\"} " << h.buckets[i] << "\n";
      o << "p2pgpu_" << k << "_us_bucket{le=\"+Inf\"} " << h.count << "\n";
      o << "p2pgpu_" << k << "_us_sum " << h.sum_us << "\n";
      o << "p2pgpu_" << k << "_us_count " << h.count << "\n";
    }
    return o.str();
  }

 private:
  struct Hist { std::array<uint64_t, 8> buckets{}; uint64_t count = 0; uint64_t sum_us = 0; };
  mutable std::mutex m_;
  std::map<std::string, uint64_t> counters_;
  std::map<std::string, Hist> hist_;
};

// RAII timer recording elapsed microseconds into a histogram.
class ScopedTimer {
 public:
  ScopedTimer(Metrics* m, std::string name) : m_(m), name_(std::move(name)), t0_(std::chrono::steady_clock::now()) {}
  ~ScopedTimer() {
    if (m_) m_->observe_us(name_, static_cast<uint64_t>(std::chrono::duration_cast<std::chrono::microseconds>(
                                      std::chrono::steady_clock::now() - t0_).count()));
  }
 private:
  Metrics* m_;
  std::string name_;
  std::chrono::steady_clock::time_point t0_;
};

}  // namespace p2pgpu
