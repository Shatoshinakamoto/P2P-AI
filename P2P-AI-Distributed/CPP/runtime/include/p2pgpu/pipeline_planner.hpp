// pipeline_planner.hpp -- capacity- and latency-aware contiguous layer partitioning.
// Purpose: AI_INSTRUCTIONS rules 12/13: never treat aggregate VRAM as one pool; every stage
//   must fit on ITS device; link latency constrains placement.
// Algorithm: per-device max layers = usable_vram / per-layer cost; if sum(max) < layers -> error;
//   otherwise share layers proportionally to max (largest remainder), so no stage exceeds capacity.
// Security: CWE-190 -- all arithmetic is 64-bit with bounded inputs; planner output is advisory
//   and is re-validated by workers (ADR-006).
#pragma once
#include <algorithm>
#include <cstdint>
#include <numeric>
#include <string>
#include <vector>
#include "execution_plan.hpp"
#include "result.hpp"

namespace p2pgpu {

struct DeviceInfo {
  std::string peer_id;
  uint32_t device_index = 0;
  uint64_t free_vram_bytes = 0;
};

struct PlannerInput {
  uint32_t layer_count = 0;
  uint64_t weight_bytes_per_layer = 0;
  uint64_t kv_bytes_per_layer = 0;       // for the planned context length
  uint64_t runtime_overhead_bytes = 0;   // per device (GPU runtime context e.g. CUDA/HIP, scratch buffers)
  uint32_t reserve_permille = 50;        // safety reserve of free VRAM (5%)
  std::vector<DeviceInfo> devices;       // pipeline order
  std::vector<uint32_t> link_latency_us; // size devices-1: latency between consecutive devices
  uint32_t max_link_latency_us = 2000;   // LAN-class default; WAN is NOT assumed practical
};

inline Result<std::vector<StageAssignment>> plan_pipeline(const PlannerInput& in) {
  if (in.layer_count == 0 || in.layer_count > kMaxLayers) return Err(ErrorCode::InvalidArgument, "layer_count");
  if (in.devices.empty() || in.devices.size() > kMaxStages) return Err(ErrorCode::InvalidArgument, "devices");
  if (in.reserve_permille >= 1000) return Err(ErrorCode::InvalidArgument, "reserve");
  uint64_t per_layer = 0;
  if (__builtin_add_overflow(in.weight_bytes_per_layer, in.kv_bytes_per_layer, &per_layer) || per_layer == 0)
    return Err(ErrorCode::InvalidArgument, "per-layer cost");
  if (!in.link_latency_us.empty() && in.link_latency_us.size() != in.devices.size() - 1)
    return Err(ErrorCode::InvalidArgument, "latency vector size");
  for (uint32_t l : in.link_latency_us)  // topology must influence placement (rule 13)
    if (l > in.max_link_latency_us) return Err(ErrorCode::LatencyTooHigh);

  const size_t n = in.devices.size();
  std::vector<uint64_t> maxl(n, 0);
  uint64_t sum = 0;
  for (size_t i = 0; i < n; ++i) {
    if (in.devices[i].free_vram_bytes > (1ull << 50)) return Err(ErrorCode::InvalidArgument, "vram value");
    uint64_t usable = in.devices[i].free_vram_bytes / 1000 * (1000 - in.reserve_permille);
    usable = (usable > in.runtime_overhead_bytes) ? usable - in.runtime_overhead_bytes : 0;
    maxl[i] = std::min<uint64_t>(usable / per_layer, in.layer_count);
    sum += maxl[i];
  }
  if (sum < in.layer_count) return Err(ErrorCode::InsufficientCapacity, "model does not fit");

  // Proportional share with largest-remainder rounding; each target <= maxl[i] (see header).
  const uint64_t L = in.layer_count;
  std::vector<uint64_t> target(n, 0), rem(n, 0);
  uint64_t assigned = 0;
  for (size_t i = 0; i < n; ++i) {
    target[i] = L * maxl[i] / sum;
    rem[i] = L * maxl[i] % sum;
    assigned += target[i];
  }
  std::vector<size_t> order(n);
  std::iota(order.begin(), order.end(), size_t{0});
  std::stable_sort(order.begin(), order.end(), [&](size_t a, size_t b) { return rem[a] > rem[b]; });
  for (size_t k = 0; assigned < L && k < n; ++k, ++assigned) ++target[order[k]];

  std::vector<StageAssignment> out;
  uint32_t next = 0;
  for (size_t i = 0; i < n; ++i) {
    if (target[i] == 0) continue;  // device not needed
    StageAssignment s;
    s.index = static_cast<uint16_t>(out.size());
    s.peer_id = in.devices[i].peer_id;
    s.device_index = in.devices[i].device_index;
    s.layer_begin = next;
    next += static_cast<uint32_t>(target[i]);
    s.layer_end = next;
    out.push_back(std::move(s));
  }
  if (next != in.layer_count) return Err(ErrorCode::InvalidPlan, "planner internal error");
  return out;
}

}  // namespace p2pgpu
