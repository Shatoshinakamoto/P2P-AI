// Model disk quota for load_model pulls (NODE-SPEC section 4.1; shared vectors "pull_quota").
//
// Purpose: with allow_pull a signed load_model for an uninstalled model makes the provider's Ollama download it.
// Config max_model_disk_gb bounds the disk the installed models may use; PullQuota decides, step by step, whether a
// pull may start, go on and be kept.
// Inputs / trust boundaries: operator config (trusted); the node's own Ollama /api/tags sizes and /api/pull progress
// objects (every field is type-checked before use).
// Security controls: CWE-400 / CWE-770 (no quota refuses every pull; stop before the announced layers cross the
// quota; re-check after), CWE-1284 / CWE-20 / CWE-190 (only a string digest with a numeric non-boolean total >= 0
// counts; totals floored and capped at 2^51; at most 64 layers; the installed-size sum saturates at 2^62).
#include <cmath>
#include "p2p.hpp"

namespace p2p {
const char* const PQ_UNSET = "disk_quota_unset";
const char* const PQ_EXCEEDED = "disk_quota_exceeded";
const char* const PQ_FAILED = "pull_failed";

std::pair<std::string, std::string> pull_result(const std::string& v) {
  if (v == PQ_UNSET) return {"permission_denied", PQ_UNSET};
  if (v == PQ_EXCEEDED) return {"resource_exhausted", PQ_EXCEEDED};
  return {"internal", "pull failed"};
}

int64_t quota_bytes(double gb) { return gb > 0 ? (int64_t)std::floor(gb * (double)(1ull << 30)) : 0; }

// Sizes are already capped by Ollama::tags(); capped again here so no caller can overflow the sum (CWE-190).
int64_t used_bytes(const std::vector<Tag>& tags) {
  int64_t total = 0;
  for (auto& t : tags) {
    if (t.size <= 0) continue;
    total += std::min(t.size, PQ_TOTAL_CAP);  // at most 2^62 + 2^51, far below INT64_MAX
    if (total > PQ_USED_CAP) total = PQ_USED_CAP;
  }
  return total;
}

std::string PullQuota::start() {
  // SECURITY: deny by default; a pull needs an explicit quota (CWE-770).
  if (quota_ <= 0) return PQ_UNSET;
  if (used_ >= quota_) return PQ_EXCEEDED;
  return "";
}

std::string PullQuota::feed(const json& ev) {
  if (!ev.is_object()) return "";
  auto e = ev.find("error");
  if (e != ev.end() && !e->is_null()) return PQ_FAILED;  // "error": null is not an error
  auto s = ev.find("status");
  if (s != ev.end() && s->is_string() && s->get<std::string>() == "success") success_ = true;
  auto d = ev.find("digest"), t = ev.find("total");
  // SECURITY: is_number excludes booleans and numeric strings (CWE-1287); !(t >= 0) excludes negatives.
  if (d == ev.end() || !d->is_string() || t == ev.end() || !t->is_number()) return "";
  double tv = t->get<double>();
  if (!(tv >= 0)) return "";
  int64_t ti = tv > (double)PQ_TOTAL_CAP ? PQ_TOTAL_CAP : (int64_t)std::floor(tv);
  std::string key = d->get<std::string>();
  auto it = layers_.find(key);
  if (it == layers_.end()) {
    // SECURITY: a bounded layer table (CWE-770).
    if (layers_.size() >= PQ_MAX_LAYERS) return PQ_FAILED;
    it = layers_.emplace(key, 0).first;
  }
  it->second = std::max(it->second, ti);  // a layer keeps the largest total reported for it
  int64_t sum = used_;
  for (auto& kv : layers_) sum += kv.second;  // at most 2^62 + 64 * 2^51 < 2^63
  // SECURITY: stop the download before it can cross the quota (CWE-400).
  return sum > quota_ ? PQ_EXCEEDED : "";
}

std::string PullQuota::finish(int64_t used_after) {
  if (!success_) return PQ_FAILED;
  return used_after > quota_ ? PQ_EXCEEDED : "";
}
}  // namespace p2p
