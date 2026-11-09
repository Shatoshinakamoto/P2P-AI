// prompt_verifier.cpp -- original prompt vs cluster response verification.
//
// Implements heuristic verification of cluster responses against the original
// prompt as responses climb the cluster ladder (1→2→3→4/apex).
//
// Security: bounded text processing, no code execution, prompts never logged.
// CWE-20 (input validation).
#include "p2pgpu/prompt_verifier.hpp"

#include <algorithm>
#include <cctype>
#include <sstream>
#include <unordered_set>

namespace p2pgpu {

uint64_t PromptVerifier::estimate_tokens(const std::string& text) const {
  // Rough estimate: count whitespace-separated tokens.
  uint64_t count = 0;
  bool in_word = false;
  for (char c : text) {
    if (std::isspace(static_cast<unsigned char>(c))) {
      if (in_word) { ++count; in_word = false; }
    } else {
      in_word = true;
    }
  }
  if (in_word) ++count;
  return count;
}

double PromptVerifier::keyword_overlap(
    const std::string& a, const std::string& b) const {
  // Extract keywords (words >= 4 chars) from text a.
  auto extract_keywords = [](const std::string& t) {
    std::unordered_set<std::string> keywords;
    std::string word;
    for (char c : t) {
      if (std::isalpha(static_cast<unsigned char>(c))) {
        word.push_back(std::tolower(static_cast<unsigned char>(c)));
      } else {
        if (word.size() >= 4) keywords.insert(word);
        word.clear();
      }
    }
    if (word.size() >= 4) keywords.insert(word);
    return keywords;
  };

  auto ka = extract_keywords(a);
  auto kb = extract_keywords(b);
  if (ka.empty()) return 1.0;  // no keywords in prompt, trivially consistent

  uint64_t overlap = 0;
  for (const auto& k : ka) {
    if (kb.count(k)) ++overlap;
  }
  return static_cast<double>(overlap) / static_cast<double>(ka.size());
}

PromptVerificationResult PromptVerifier::verify(
    const std::string& original_prompt,
    const std::string& cluster_response,
    ClusterTier tier) const {
  PromptVerificationResult r;
  r.prompt_tokens = estimate_tokens(original_prompt);
  r.response_tokens = estimate_tokens(cluster_response);

  // Empty response is always inconsistent.
  if (cluster_response.empty()) {
    r.consistent = false;
    r.confidence = 0.0;
    r.warnings.push_back("empty response from cluster");
    r.hallucination_risk = true;
    return r;
  }

  // Keyword overlap: response should contain key concepts from prompt.
  double overlap = keyword_overlap(original_prompt, cluster_response);

  // Stricter threshold for higher tiers (apex should be most consistent).
  double threshold = 0.15;
  switch (tier) {
    case ClusterTier::TIER_4_APEX: threshold = 0.30; break;
    case ClusterTier::TIER_3_APEX_PREP: threshold = 0.25; break;
    case ClusterTier::TIER_2_AGGREGATOR: threshold = 0.20; break;
    case ClusterTier::TIER_1_STANDARD: threshold = 0.15; break;
  }

  r.confidence = overlap;
  r.consistent = (overlap >= threshold);

  if (overlap < threshold) {
    r.warnings.push_back(
        "low keyword overlap with original prompt (possible drift)");
    r.hallucination_risk = (overlap < threshold * 0.5);
  }

  // Response much longer than prompt may indicate hallucination.
  if (r.response_tokens > r.prompt_tokens * 10) {
    r.warnings.push_back("response much longer than prompt");
    r.hallucination_risk = true;
  }

  return r;
}

PromptVerifier::ChainResult PromptVerifier::verify_chain(
    const std::string& original_prompt,
    const std::vector<std::pair<ClusterTier, std::string>>& responses) const {
  ChainResult result;
  result.per_tier.reserve(responses.size());

  for (const auto& [tier, response] : responses) {
    auto r = verify(original_prompt, response, tier);
    result.per_tier.push_back(r);
    if (!r.consistent || r.hallucination_risk) {
      result.any_drift = true;
    }
  }

  // Final result is from the highest tier (last in list).
  if (!result.per_tier.empty()) {
    result.final = result.per_tier.back();
  } else {
    result.final.consistent = false;
    result.final.confidence = 0.0;
    result.final.warnings.push_back("no cluster responses to verify");
  }

  return result;
}

}  // namespace p2pgpu
