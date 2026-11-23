// ggml_stage.hpp -- REAL layer-range transformer execution on ggml for one pipeline stage (optional build).
// Purpose: llama.cpp's public API runs whole models only, so this implements the Qwen2 forward pass directly on
//   the pinned ggml (the tensor library inside llama.cpp v0.8.0) for layers [layer_begin, layer_end). The head
//   stage does token embedding + its layers; the tail stage does its layers + output norm + LM head + greedy
//   argmax. Only the tensors of the assigned layers are loaded from the GGUF file (a node never allocates the
//   other stage's weights).
// Supported: general.architecture "qwen2" (rope NEOX, GQA, QKV bias, SwiGLU, RMSNorm) and "qwen3" (the same
//   without biases, plus an RMS norm on each Q and K head, head size from attention.key_length); any other
//   architecture is rejected fail-closed. KV cache is f32. Q4_0/Q8_0/F16/F32 weights as ggml supports them.
// Backends: CPU (default) or ONE GPU device of an exact kind (Vulkan, ROCm/HIP, CUDA, Metal) chosen with
//   GgmlStageConfig::backend + gpu_device_index. On a GPU the stage's weights and KV cache live in that device's
//   memory and the graph runs through a ggml scheduler with the CPU as fallback for any op the GPU backend lacks.
//   The requested backend is never substituted: a missing build flag, driver or device is an error (fail closed).
//   The GPU kind must be compiled in (-DP2PGPU_LLAMA_VULKAN=ON etc.).
// Trust boundary: the GGUF file is untrusted: it is structurally validated by validate_gguf_for_inference (digest
//   pin, bounded parser) BEFORE ggml parses it; tensor shapes are checked against the metadata before use and
//   tensor data ranges against the file size (CWE-20/CWE-125/CWE-770). Activations/tokens passed to run() come
//   from stage_protocol.cpp which already validated length and finiteness; token ids are range-checked here too.
// Build: requires -DP2PGPU_WITH_LLAMA=ON; otherwise load() fails with InvalidTransition.
#pragma once
#include <filesystem>
#include <memory>
#include <string>
#include "backend_registry.hpp"
#include "result.hpp"
#include "stage_protocol.hpp"

namespace p2pgpu {

struct GgmlStageConfig {
  std::filesystem::path model;
  uint32_t layer_begin = 0, layer_end = 0;  // [begin, end)
  uint32_t n_ctx = 512;                     // 16..32768
  int32_t n_threads = 0;                    // 0 => hardware concurrency
  std::string expected_sha256;              // optional model pin (ADR-005)
  uint64_t max_model_bytes = 8ull << 30;
  // Compute device. kCpu = host CPU. A GPU kind = the gpu_device_index-th device of exactly that kind, in ggml's
  // enumeration order (e.g. kVulkan + 1 = "Vulkan1"). SECURITY: the stage refuses to start rather than fall back.
  BackendKind backend = BackendKind::kCpu;
  uint32_t gpu_device_index = 0;
  // Session slots (rank 10): how many sessions this stage can hold at once. Each slot has its own KV cache and
  // position; all slots share the one copy of the weights. 1..16 (kMaxStageSessions). SECURITY: bounded, and the
  // device memory check counts every slot's KV cache before anything is allocated (CWE-400/CWE-770).
  uint32_t sessions = 1;
};

inline constexpr uint32_t kMaxStageSessions = 16;

// Total transformer blocks of a qwen2/qwen3 GGUF (for building plans). Validates like load().
Result<uint32_t> ggml_stage_layer_count(const std::filesystem::path& model, const std::string& expected_sha256 = {},
                                        uint64_t max_model_bytes = 8ull << 30);

class GgmlStageSession;

// The executor itself is session slot 0 (reset()/run() use slot 0). session(i) returns a StageCompute for slot i
// that shares this executor's weights and has its own KV cache and position. Graph runs of all slots are
// serialized on one mutex (the ggml scheduler is not thread-safe), so slots may be used from different threads;
// one slot must still be used by one session at a time. The returned pointers live as long as the executor.
class GgmlStageExecutor final : public StageCompute {
 public:
  ~GgmlStageExecutor() override;
  static Result<std::unique_ptr<GgmlStageExecutor>> load(const GgmlStageConfig& cfg);
  uint32_t layer_begin() const override;
  uint32_t layer_end() const override;
  uint32_t n_layer() const override;
  uint32_t n_embd() const override;
  uint32_t n_ctx() const override;
  uint32_t n_vocab() const override;
  Status reset() override;
  Result<StageOutput> run(const StageInput& in) override;
  uint64_t weight_bytes() const;  // bytes of tensors this stage actually loaded
  uint64_t host_weight_bytes() const;  // of weight_bytes(), the part kept in host memory (0 on CPU stages)
  uint64_t kv_bytes() const;      // bytes of this stage's KV caches, all slots (allocated on the compute device)
  uint32_t sessions() const;      // number of session slots (GgmlStageConfig::sessions)
  StageCompute* session(uint32_t i);  // slot i < sessions(), else nullptr
  std::string backend_name() const;  // "cpu", "vulkan", ... (backend_kind_name of the config)
  std::string device_name() const;   // ggml device name actually used, e.g. "CPU" or "Vulkan0"

 private:
  friend class GgmlStageSession;
  Status reset_slot(uint32_t slot);
  Result<StageOutput> run_slot(uint32_t slot, const StageInput& in);
  struct Impl;
  GgmlStageExecutor();
  std::unique_ptr<Impl> impl_;
};

// One chat turn for LlamaTokenizer::tokenize_chatml. role is one of system, user, assistant (checked there).
struct ChatTurn {
  std::string role;
  std::string content;
};

// Tokenizer/vocabulary only (llama.cpp vocab_only load; no weights). Used by the head node.
class LlamaTokenizer {
 public:
  ~LlamaTokenizer();
  static Result<std::unique_ptr<LlamaTokenizer>> load(const std::filesystem::path& model);
  Result<std::vector<int32_t>> tokenize(const std::string& text) const;  // add_special=true, parse_special=false
  // ChatML prompt (the Qwen chat format): for each turn <|im_start|>role\ncontent<|im_end|>\n, then
  // <|im_start|>assistant\n. The two markers are inserted by token id; role and content are tokenized with
  // parse_special=false, so text in a message can never produce a control token (CWE-74 prompt/template injection).
  // Refuses (ModelNotAllowed) a vocabulary without both markers as single control tokens, and (InvalidArgument)
  // an unknown role, no turns, more than 512 turns or more than 1 MiB of text in all.
  Result<std::vector<int32_t>> tokenize_chatml(const std::vector<ChatTurn>& turns) const;
  bool is_eog(int32_t token) const;
  std::string piece(int32_t token) const;
 private:
  struct Impl;
  LlamaTokenizer();
  std::unique_ptr<Impl> impl_;
};

}  // namespace p2pgpu
