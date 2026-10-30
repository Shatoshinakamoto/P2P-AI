// prompt_verifier.hpp -- original prompt vs cluster response verification.
//
// Purpose: as responses climb from lower clusters to higher clusters
// (1→2→3→4/apex), each tier rechecks its synthesized response against the
// original prompt to ensure consistency, completeness, and no hallucinated
// drift. This is the "working the message up the ladder" verification.
//
// Trust boundary: original prompt and cluster responses are untrusted until
// verified. Verification is advisory (does not block execution) but emits
// warnings when drift is detected.
//
// Security: CWE-20 (input validation), bounded text processing, no code
// execution from prompt/response text. Prompts are never logged.
//
// Dependencies: C++20 standard library only.
#pragma once

#include <cstdint>
#include <string>
#include <vector>
#include "result.hpp"
#include "cluster_planner.hpp"  // ClusterTier enum

namespace p2pgpu {

// Result of verifying a cluster response against the original prompt.
struct PromptVerificationResult {
  bool consistent = true;           // response aligns with original prompt
  double confidence = 1.0;          // 0.0-1.0 confidence score
  std::vector<std::string> warnings; // drift warnings (not secrets)
  uint64_t prompt_tokens = 0;       // estimated tokens in original prompt
  uint64_t response_tokens = 0;     // estimated tokens in response
  bool hallucination_risk = false;  // potential hallucination detected
};

// Verifier compares cluster responses against the original prompt.
class PromptVerifier {
 public:
  PromptVerifier() = default;

  // Verify a cluster's response against the original prompt.
  // original_prompt: the user's original request (untrusted, bounded).
  // cluster_response: the synthesized response from a cluster (untrusted).
  // cluster_tier: which tier produced the response (higher tiers = stricter).
  PromptVerificationResult verify(
      const std::string& original_prompt,
      const std::string& cluster_response,
      ClusterTier tier) const;

  // Verify a chain of responses climbing the ladder (tier1→tier2→...→apex).
  // Returns the final verification result plus per-tier warnings.
  struct ChainResult {
    PromptVerificationResult final;
    std::vector<PromptVerificationResult> per_tier;
    bool any_drift = false;
  };
  ChainResult verify_chain(
      const std::string& original_prompt,
      const std::vector<std::pair<ClusterTier, std::string>>& responses) const;

 private:
  // Simple keyword overlap heuristic (deterministic, no ML).
  double keyword_overlap(
      const std::string& a, const std::string& b) const;

  // Estimate token count (rough: whitespace-split words).
  uint64_t estimate_tokens(const std::string& text) const;
};

}  // namespace p2pgpu
