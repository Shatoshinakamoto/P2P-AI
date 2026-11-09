// cluster_planner.cpp -- 3-way cluster + apex cluster pipeline planning.
//
// Implements plan_clusters(), validate_cluster_plan(), and estimate_stage_vram_bytes().
//
// Security: CWE-190 (checked arithmetic), CWE-770 (capacity bounds),
// CWE-20 (input validation).
#include "p2pgpu/cluster_planner.hpp"

#include <algorithm>
#include <numeric>

namespace p2pgpu {

Result<uint64_t> estimate_stage_vram_bytes(
    uint32_t layer_begin, uint32_t layer_end,
    uint64_t weight_bytes_per_layer, uint64_t kv_bytes_per_layer,
    uint64_t runtime_overhead_bytes) {
  if (layer_end <= layer_begin) {
    return Err(ErrorCode::InvalidArgument, "empty layer range");
  }
  uint64_t num_layers = static_cast<uint64_t>(layer_end - layer_begin);
  uint64_t per_layer = 0;
  if (__builtin_add_overflow(weight_bytes_per_layer, kv_bytes_per_layer,
                              &per_layer) || per_layer == 0) {
    return Err(ErrorCode::InvalidArgument, "per-layer cost");
  }
  uint64_t weights = 0;
  if (__builtin_mul_overflow(num_layers, per_layer, &weights)) {
    return Err(ErrorCode::Overflow, "stage weight bytes");
  }
  uint64_t total = 0;
  if (__builtin_add_overflow(weights, runtime_overhead_bytes, &total)) {
    return Err(ErrorCode::Overflow, "stage total bytes");
  }
  return total;
}

Result<ClusterPlan> plan_clusters(const ClusterPlannerInput& in) {
  ClusterPlan plan;
  if (in.layer_count == 0 || in.layer_count > kMaxLayers) {
    return Err(ErrorCode::InvalidArgument, "layer_count");
  }
  if (in.clusters.empty()) {
    return Err(ErrorCode::InvalidArgument, "no clusters");
  }
  if (in.max_clusters_per_request == 0 ||
      in.max_clusters_per_request > 8) {
    return Err(ErrorCode::InvalidArgument, "max clusters");
  }

  // Separate clusters by tier.
  std::vector<const ClusterCapacity*> tier1, tier2, tier3, tier4;
  for (const auto& c : in.clusters) {
    switch (c.tier) {
      case ClusterTier::TIER_1_STANDARD: tier1.push_back(&c); break;
      case ClusterTier::TIER_2_AGGREGATOR: tier2.push_back(&c); break;
      case ClusterTier::TIER_3_APEX_PREP: tier3.push_back(&c); break;
      case ClusterTier::TIER_4_APEX: tier4.push_back(&c); break;
    }
  }

  // Determine how many layers each tier can hold based on total VRAM.
  auto tier_capacity = [](const std::vector<const ClusterCapacity*>& ts) {
    uint64_t total_vram = 0;
    uint32_t total_peers = 0;
    for (const auto* c : ts) {
      total_vram += static_cast<uint64_t>(c->max_vram_gb) * (1ull << 30);
      total_peers += c->max_peers;
    }
    return std::make_pair(total_vram, total_peers);
  };

  auto [t1_vram, t1_peers] = tier_capacity(tier1);
  auto [t2_vram, t2_peers] = tier_capacity(tier2);
  auto [t3_vram, t3_peers] = tier_capacity(tier3);
  auto t4_cap = tier_capacity(tier4);  // apex sized by threshold, not budget

  uint64_t per_layer = 0;
  if (__builtin_add_overflow(in.weight_bytes_per_layer,
                              in.kv_bytes_per_layer, &per_layer) ||
      per_layer == 0) {
    return Err(ErrorCode::InvalidArgument, "per-layer cost");
  }

  // Total model size estimate.
  uint64_t model_bytes = 0;
  if (__builtin_mul_overflow(static_cast<uint64_t>(in.layer_count),
                              per_layer, &model_bytes)) {
    return Err(ErrorCode::Overflow, "model bytes");
  }

  // Determine layer distribution across tiers.
  // Strategy: tier 1 gets early layers (input processing), tier 2 gets middle,
  // tier 3 gets late layers, tier 4 (apex) gets final synthesis if enabled.
  uint32_t next_layer = 0;
  uint16_t stage_index = 0;

  auto add_stage = [&](ClusterTier tier, const std::string& peer_id,
                        uint32_t device_index, uint32_t begin, uint32_t end,
                        uint64_t vram_bytes, bool apex) -> Status {
    if (end <= begin) return Ok();  // empty stage, skip
    ClusterStagePlacement s;
    s.stage_index = stage_index++;
    s.tier = tier;
    s.peer_id = peer_id;
    s.device_index = device_index;
    s.layer_begin = begin;
    s.layer_end = end;
    s.estimated_vram_bytes = vram_bytes;
    s.is_apex_synthesis = apex;
    plan.stages.push_back(std::move(s));
    return Ok();
  };

  // Phase 1: Tier 1 - early layers (up to 1/3 of model if fits).
  if (!tier1.empty() && next_layer < in.layer_count) {
    uint64_t t1_budget = t1_vram / 2;  // use half of tier 1 VRAM for this stage
    uint32_t t1_layers = static_cast<uint32_t>(
        std::min<uint64_t>(t1_budget / per_layer,
                           static_cast<uint64_t>(in.layer_count) - next_layer));
    t1_layers = std::min<uint32_t>(t1_layers, in.layer_count / 3 + 1);
    if (t1_layers > 0) {
      auto vram = estimate_stage_vram_bytes(next_layer, next_layer + t1_layers,
                                            in.weight_bytes_per_layer,
                                            in.kv_bytes_per_layer,
                                            in.runtime_overhead_bytes);
      if (vram.ok()) {
        auto s = add_stage(ClusterTier::TIER_1_STANDARD,
                           std::string{},  // tier-level placement; gateway binds concrete peers
                           0, next_layer, next_layer + t1_layers,
                           vram.value(), false);
        if (!s.ok()) return s.error();
        next_layer += t1_layers;
        plan.total_vram_bytes += vram.value();
      }
    }
  }

  // Phase 2: Tier 2 - middle layers.
  if (!tier2.empty() && next_layer < in.layer_count) {
    uint64_t t2_budget = t2_vram / 2;
    uint32_t t2_layers = static_cast<uint32_t>(
        std::min<uint64_t>(t2_budget / per_layer,
                           static_cast<uint64_t>(in.layer_count) - next_layer));
    if (t2_layers > 0) {
      auto vram = estimate_stage_vram_bytes(next_layer, next_layer + t2_layers,
                                            in.weight_bytes_per_layer,
                                            in.kv_bytes_per_layer,
                                            in.runtime_overhead_bytes);
      if (vram.ok()) {
        auto s = add_stage(ClusterTier::TIER_2_AGGREGATOR, "", 0,
                           next_layer, next_layer + t2_layers,
                           vram.value(), false);
        if (!s.ok()) return s.error();
        next_layer += t2_layers;
        plan.total_vram_bytes += vram.value();
      }
    }
  }

  // Phase 3: Tier 3 - late layers (pre-apex).
  if (!tier3.empty() && next_layer < in.layer_count) {
    uint64_t t3_budget = t3_vram / 2;
    uint32_t t3_layers = static_cast<uint32_t>(
        std::min<uint64_t>(t3_budget / per_layer,
                           static_cast<uint64_t>(in.layer_count) - next_layer));
    if (t3_layers > 0) {
      auto vram = estimate_stage_vram_bytes(next_layer, next_layer + t3_layers,
                                            in.weight_bytes_per_layer,
                                            in.kv_bytes_per_layer,
                                            in.runtime_overhead_bytes);
      if (vram.ok()) {
        auto s = add_stage(ClusterTier::TIER_3_APEX_PREP, "", 0,
                           next_layer, next_layer + t3_layers,
                           vram.value(), false);
        if (!s.ok()) return s.error();
        next_layer += t3_layers;
        plan.total_vram_bytes += vram.value();
      }
    }
  }

  // Phase 4: Apex (tier 4) - final synthesis if enabled and remaining layers.
  if (in.enable_apex_synthesis && !tier4.empty() && next_layer < in.layer_count) {
    // Check if apex VRAM threshold is met.
    bool apex_ok = false;
    for (const auto* c : tier4) {
      if (c->min_vram_gb >= in.apex_min_vram_gb) {
        apex_ok = true;
        break;
      }
    }
    if (apex_ok) {
      auto vram = estimate_stage_vram_bytes(next_layer, in.layer_count,
                                            in.weight_bytes_per_layer,
                                            in.kv_bytes_per_layer,
                                            in.runtime_overhead_bytes);
      if (vram.ok() && vram.value() <= t4_cap.first) {
        auto s = add_stage(ClusterTier::TIER_4_APEX, "", 0,
                           next_layer, in.layer_count,
                           vram.value(), true);
        if (!s.ok()) return s.error();
        next_layer = in.layer_count;
        plan.uses_apex = true;
        plan.apex_clusters_used = 1;
        plan.total_vram_bytes += vram.value();
      }
    }
  }

  // If layers remain unassigned, try to fit them on any available tier.
  if (next_layer < in.layer_count) {
    // Escalate remaining to the highest tier with capacity.
    for (auto* tc : {&tier4, &tier3, &tier2, &tier1}) {
      if (!tc->empty() && next_layer < in.layer_count) {
          auto vram = estimate_stage_vram_bytes(next_layer, in.layer_count,
                                              in.weight_bytes_per_layer,
                                              in.kv_bytes_per_layer,
                                              in.runtime_overhead_bytes);
        // SECURITY: never place a stage that exceeds the tier's total VRAM (CWE-770).
        if (vram.ok() && vram.value() <= tier_capacity(*tc).first) {
          ClusterTier t = (*tc)[0]->tier;
          bool apex = (t == ClusterTier::TIER_4_APEX);
          auto s = add_stage(t, "", 0, next_layer, in.layer_count,
                             vram.value(), apex);
          if (!s.ok()) return s.error();
          next_layer = in.layer_count;
          if (apex) {
            plan.uses_apex = true;
            plan.apex_clusters_used = 1;
          }
          plan.total_vram_bytes += vram.value();
        }
      }
    }
  }

  // If still unassigned, insufficient capacity.
  if (next_layer < in.layer_count) {
    return Err(ErrorCode::InsufficientCapacity,
               "model does not fit across available clusters");
  }

  plan.total_clusters_used = static_cast<uint32_t>(plan.stages.size());
  return plan;
}

Status validate_cluster_plan(const ClusterPlan& plan, uint32_t layer_count) {
  if (plan.stages.empty()) {
    return Err(ErrorCode::InvalidPlan, "no stages");
  }
  uint32_t next = 0;
  for (const auto& s : plan.stages) {
    if (s.layer_begin != next || s.layer_end <= s.layer_begin) {
      return Err(ErrorCode::InvalidPlan, "layer tiling");
    }
    if (s.layer_end > layer_count) {
      return Err(ErrorCode::InvalidPlan, "stage exceeds model");
    }
    next = s.layer_end;
  }
  if (next != layer_count) {
    return Err(ErrorCode::InvalidPlan, "layers not fully covered");
  }
  return Ok();
}

}  // namespace p2pgpu
