// cluster_planner.hpp -- 3-way cluster + apex cluster pipeline planning.
//
// Purpose: plans a model's layers across 3 tiers of worker clusters plus an
// optional 4th apex cluster (high-VRAM ≥64-96GB) for final synthesis. Lower
// clusters process input shards in parallel; responses climb up through the
// tiers; the apex cluster produces the final thorough response.
//
// Trust boundary: cluster assignments come from the gateway (signed plan).
// Workers validate their own cluster assignment and device capacity before
// loading any stage.
//
// Security: CWE-190 (checked arithmetic), CWE-770 (capacity bounds),
// CWE-20 (input validation), ADR-005 (digest-based model identity),
// ADR-012 (two-project split: cluster planning lives in Project A).
//
// ADR-001: gateway is control plane only; cluster data flows worker-to-worker.
// ADR-008: control/data plane separation -- cluster metadata travels in control
// plane, activations travel in data plane.
//
// Dependencies: C++20 standard library only.
#pragma once

#include <cstdint>
#include <string>
#include <vector>
#include <map>
#include "execution_plan.hpp"
#include "result.hpp"

namespace p2pgpu {

// Cluster tier classification.
enum class ClusterTier : uint8_t {
  TIER_1_STANDARD = 1,   // GPU/CPU workers, 8-32 GB VRAM, input shard processing
  TIER_2_AGGREGATOR = 2, // Mid-tier aggregators, 32-64 GB VRAM, partial synthesis
  TIER_3_APEX_PREP = 3,  // Pre-apex, 64-96 GB VRAM, final prep before apex
  TIER_4_APEX = 4,       // Apex cluster, ≥64-96 GB VRAM, final thorough response
};

// Cluster capacity descriptor.
struct ClusterCapacity {
  ClusterTier tier;
  uint32_t min_vram_gb = 0;
  uint32_t max_vram_gb = 0;
  uint32_t min_ram_gb = 0;
  uint32_t max_peers = 0;
  bool requires_apex = false;  // true only for TIER_4_APEX
};

// Placement for one pipeline stage across clusters.
struct ClusterStagePlacement {
  uint16_t stage_index = 0;
  ClusterTier tier = ClusterTier::TIER_1_STANDARD;
  std::string peer_id;
  uint32_t device_index = 0;
  uint32_t layer_begin = 0;   // inclusive
  uint32_t layer_end = 0;     // exclusive
  uint64_t estimated_vram_bytes = 0;
  bool is_apex_synthesis = false;  // true if this stage runs on apex
};

// Input to cluster-aware planning.
struct ClusterPlannerInput {
  uint32_t layer_count = 0;
  uint64_t weight_bytes_per_layer = 0;
  uint64_t kv_bytes_per_layer = 0;
  uint64_t runtime_overhead_bytes = 0;
  std::vector<ClusterCapacity> clusters;  // ordered by tier
  // Minimum VRAM required for apex cluster (configurable 64-96 GB).
  uint32_t apex_min_vram_gb = 64;
  // Maximum clusters per request (1-8).
  uint32_t max_clusters_per_request = 3;
  // Whether apex synthesis is enabled.
  bool enable_apex_synthesis = true;
};

// Output: cluster-aware stage placements.
struct ClusterPlan {
  std::vector<ClusterStagePlacement> stages;
  uint32_t total_clusters_used = 0;
  uint32_t apex_clusters_used = 0;
  bool uses_apex = false;
  uint64_t total_vram_bytes = 0;
};

// Plan layers across 3 tiers + optional apex.
//
// Algorithm:
// 1. Determine which tiers are eligible based on VRAM requirements.
// 2. Distribute layers across tiers: early layers on tier 1, middle on tier 2,
//    late layers on tier 3, and (if apex enabled) final synthesis on tier 4.
// 3. Each cluster's stage must fit within its VRAM capacity.
// 4. If no single tier can hold the final layers, escalate to apex.
//
// Security: all arithmetic overflow-checked. Plan is advisory; workers
// re-validate against local policy (ADR-006).
Result<ClusterPlan> plan_clusters(const ClusterPlannerInput& in);

// Validate that a cluster plan's stages tile [0, layer_count) contiguously.
Status validate_cluster_plan(const ClusterPlan& plan, uint32_t layer_count);

// Estimate VRAM needed for a layer range on a given tier.
Result<uint64_t> estimate_stage_vram_bytes(
    uint32_t layer_begin, uint32_t layer_end,
    uint64_t weight_bytes_per_layer, uint64_t kv_bytes_per_layer,
    uint64_t runtime_overhead_bytes);

}  // namespace p2pgpu
