// ggml_stage.hpp -- REAL layer-range transformer execution on ggml for one pipeline stage (optional build).
// Purpose: llama.cpp's public API runs whole models only, so this implements the Qwen2 forward pass directly on
//   the pinned ggml (the tensor library inside llama.cpp v0.8.0) for layers [layer_begin, layer_end). The head
//   stage does token embedding + its layers; the tail stage does its layers + output norm + LM head + greedy
//   argmax. Only the tensors of the assigned layers are loaded from the GGUF file (a node never allocates the
//   other stage's weights).
// Supported: general.architecture == "qwen2" only (rope NEOX, GQA, QKV bias, SwiGLU, RMSNorm); any other
//   architecture is rejected fail-closed. CPU backend only. KV cache is f32. Q4_0/Q8_0/F16/F32 weights as ggml
//   supports on CPU.
// Trust boundary: the GGUF file is untrusted: it is structurally validated by validate_gguf_for_inference (digest
//   pin, bounded parser) BEFORE ggml parses it; tensor shapes are checked against the metadata before use and
//   tensor data ranges against the file size (CWE-20/CWE-125/CWE-770). Activations/tokens passed to run() come
//   from stage_protocol.cpp which already validated length and finiteness; token ids are range-checked here too.
// Build: requires -DP2PGPU_WITH_LLAMA=ON; otherwise load() fails with InvalidTransition.
#pragma once
#include <filesystem>
#include <memory>
#include <string>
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
};

// Total transformer blocks of a qwen2 GGUF (for building plans). Validates like load().
Result<uint32_t> ggml_stage_layer_count(const std::filesystem::path& model, const std::string& expected_sha256 = {});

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

 private:
  struct Impl;
  GgmlStageExecutor();
  std::unique_ptr<Impl> impl_;
};

// Tokenizer/vocabulary only (llama.cpp vocab_only load; no weights). Used by the head node.
class LlamaTokenizer {
 public:
  ~LlamaTokenizer();
  static Result<std::unique_ptr<LlamaTokenizer>> load(const std::filesystem::path& model);
  Result<std::vector<int32_t>> tokenize(const std::string& text) const;  // add_special=true, parse_special=false
  bool is_eog(int32_t token) const;
  std::string piece(int32_t token) const;
 private:
  struct Impl;
  LlamaTokenizer();
  std::unique_ptr<Impl> impl_;
};

}  // namespace p2pgpu
