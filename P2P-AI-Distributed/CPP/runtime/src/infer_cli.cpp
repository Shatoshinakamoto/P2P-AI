// infer_cli.cpp -- minimal CLI for real GGUF completion: infer_cli <model.gguf> <backend> "<prompt>" [max_tokens] [sha256]
// backend: cpu|cuda|rocm|vulkan|metal (exact; never substituted). Exit 0 ok, 2 usage, 1 error (explicit message).
// Security: all arguments are untrusted and validated by GgufInferenceEngine; --list prints build/device facts only.
#include <cstdio>
#include <cstdlib>
#include <string>
#include "p2pgpu/gguf_inference.hpp"
#include "p2pgpu/backend_registry.hpp"

using namespace p2pgpu;

int main(int argc, char** argv) {
  if (argc == 2 && std::string(argv[1]) == "--list") {
    const auto bi = llama_build_info();
    std::printf("llama.cpp enabled=%d version=%s built: cpu=%d cuda=%d rocm=%d vulkan=%d metal=%d\n", bi.llama_enabled,
                bi.version.c_str(), bi.cpu, bi.cuda, bi.rocm, bi.vulkan, bi.metal);
    for (const auto& d : enumerate_inference_devices())
      std::printf("device backend=%s name=%s\n", backend_kind_name(d.kind), d.name.c_str());
    return 0;
  }
  if (argc < 4) { std::fprintf(stderr, "usage: infer_cli <model.gguf> <cpu|cuda|rocm|vulkan|metal> \"<prompt>\" [max_tokens] [sha256]\n       infer_cli --list\n"); return 2; }
  auto pref = parse_backend_preference(argv[2]);
  if (!pref.ok() || pref.value().size() != 1) { std::fprintf(stderr, "error: backend must be exactly one of cpu|cuda|rocm|vulkan|metal\n"); return 2; }
  InferenceConfig cfg;
  cfg.backend = pref.value()[0];
  if (argc > 5) cfg.expected_sha256 = argv[5];
  CompletionRequest req;
  req.prompt = argv[3];
  if (argc > 4) req.max_new_tokens = static_cast<uint32_t>(std::strtoul(argv[4], nullptr, 10));
  auto e = GgufInferenceEngine::load(argv[1], cfg);
  if (!e.ok()) { std::fprintf(stderr, "error[%s]: %s\n", to_string(e.error().code), e.error().detail.c_str()); return 1; }
  auto r = e.value()->complete(req);
  if (!r.ok()) { std::fprintf(stderr, "error[%s]: %s\n", to_string(r.error().code), r.error().detail.c_str()); return 1; }
  std::printf("backend=%s device=%s arch=%s prompt_tokens=%u generated=%u eos=%d\n---\n%s\n", r.value().backend.c_str(),
              r.value().device.c_str(), e.value()->architecture().c_str(), r.value().prompt_tokens,
              r.value().generated_tokens, r.value().hit_eos, r.value().text.c_str());
  return 0;
}
