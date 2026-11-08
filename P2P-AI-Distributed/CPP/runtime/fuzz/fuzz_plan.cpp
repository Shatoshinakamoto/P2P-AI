// fuzz_plan.cpp -- fuzz target for decode_plan (ExecutionPlan wire format "P2PGPU-PLAN-V1").
//
// Purpose: a plan arrives from the network (inside the head's Open message) and from plan files, so its decoder
//   sees attacker-controlled bytes before any signature check. This target feeds arbitrary bytes to decode_plan.
// Invariants checked:
//   * no crash, sanitizer report or unbounded allocation for any input;
//   * a plan that decodes re-encodes to exactly the input bytes. decode_plan accepts canonical encodings only,
//     so the bytes a gateway signed are the only bytes that mean this plan (CWE-347);
//   * a decoded plan respects the decoder's limits (at most kMaxStages stages, 64-byte signature).
// Security: CWE-20, CWE-125, CWE-190, CWE-347, CWE-770. See fuzz_harness.hpp.
// Dependencies: p2pgpu_runtime (stage_protocol.hpp).
#include "fuzz_harness.hpp"
#include "p2pgpu/stage_protocol.hpp"

using namespace p2pgpu;

extern "C" int LLVMFuzzerTestOneInput(const uint8_t* data, size_t size) {
  if (size > 64 * 1024) return 0;  // the decoder refuses anything over kMaxPlanBytes long before this
  const std::vector<uint8_t> in(data, data + size);
  auto p = decode_plan(in);
  if (!p.ok()) return 0;
  FUZZ_CHECK(encode_plan(p.value()) == in);  // canonical-only
  FUZZ_CHECK(!p.value().stages.empty() && p.value().stages.size() <= kMaxStages);
  FUZZ_CHECK(p.value().signature.size() == 64);
  return 0;
}

std::vector<std::vector<uint8_t>> p2pgpu_fuzz_seeds() {
  // Structurally valid plans; the signature bytes are not checked by decode_plan (verification is separate).
  auto make = [](size_t stages, const std::string& peer_prefix) {
    ExecutionPlan p;
    p.plan_id = 42;
    p.session_id = 4242;
    p.model.name = "qwen2.5:0.5b";
    p.model.digest = std::string(64, 'a');
    p.model.layer_count = static_cast<uint32_t>(stages * 4);
    p.gateway_id = "gw-1";
    p.issued_at_s = 1700000000;
    p.expires_at_s = 1700000600;
    for (size_t i = 0; i < 16; ++i) p.nonce[i] = static_cast<uint8_t>(i * 7);
    for (size_t i = 0; i < stages; ++i) {
      StageAssignment s;
      s.index = static_cast<uint16_t>(i);
      s.peer_id = peer_prefix + std::to_string(i);
      s.device_index = 0;
      s.layer_begin = static_cast<uint32_t>(i * 4);
      s.layer_end = static_cast<uint32_t>(i * 4 + 4);
      p.stages.push_back(s);
    }
    p.signature.assign(64, 0x5a);
    return encode_plan(p);
  };
  return {make(2, "node-"), make(3, "n"), make(1, std::string(120, 'p'))};
}
