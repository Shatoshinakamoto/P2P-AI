// llama_adapter.hpp -- llama.cpp / GGML backend adapter for p2pgpu runtime.
//
// Purpose: loads a GGUF model file, enumerates its tensors, maps transformer
// layers to pipeline stages, and exposes the ComputeBackend interface so the
// distributed runtime can execute stage-specific forward passes.
//
// Trust boundary: model files are untrusted artifacts. All GGUF parsing is
// bounds-checked. Tensor data is copied into backend-owned buffers; no code
// from the model file is ever executed.
//
// Security: CWE-190/CWE-770 (tensor size overflow, resource exhaustion),
// CWE-367 (TOCTOU on file reads mitigated by reading under one file handle),
// ADR-005 (model identity = SHA-256 digest of artifact, not name),
// ADR-010 (reuse of llama.cpp/GGML rather than reimplementing kernels).
//
// This header declares the adapter. The .cpp implementation bridges to the
// llama.cpp GGML C API (ggml.h). When llama.cpp is not linked, the adapter
// compiles as a structural stub that validates model metadata and tensor
// layout without performing real inference.
//
// ADR-003: backend-neutral. This adapter is one of potentially many (CUDA, ROCm/HIP, Vulkan, Metal,
// ROCm, CPU, Vulkan, Metal). The runtime depends only on ComputeBackend.
#pragma once

#include <cstdint>
#include <filesystem>
#include <string>
#include <vector>
#include "activation.hpp"
#include "compute_backend.hpp"
#include "execution_plan.hpp"
#include "gguf.hpp"
#include "result.hpp"

namespace p2pgpu {

// TensorRef describes one tensor allocated on a device.
struct TensorRef {
  std::string name;            // GGUF tensor name (e.g. "blk.0.attn_q.weight")
  uint32_t layer_index = 0;    // which transformer layer this tensor belongs to
  GGUFType type = GGUFType::F32;
  std::vector<uint64_t> dims;
  std::vector<uint8_t> data;   // owned copy of tensor bytes
  uint64_t byte_size = 0;
};

// LayerGroup maps a contiguous range of transformer layers to the tensors
// required to compute them. Used to partition a model across pipeline stages.
struct LayerGroup {
  uint32_t layer_begin = 0;   // inclusive
  uint32_t layer_end = 0;     // exclusive
  std::vector<TensorRef> tensors;  // all tensors needed for these layers
};

// LlamaBackend implements ComputeBackend for GGUF-format llama models.
//
// It parses the GGUF file, indexes tensors by layer, and on load_stage()
// copies the tensors for the assigned layer range into device-visible memory.
// forward() runs the GGML graph for the assigned layers (stub here; real
// GGML graph execution is wired when llama.cpp is linked).
class LlamaBackend final : public ComputeBackend {
 public:
  LlamaBackend();
  ~LlamaBackend() override;

  LlamaBackend(const LlamaBackend&) = delete;
  LlamaBackend& operator=(const LlamaBackend&) = delete;

  // ComputeBackend interface.
  std::string name() const override { return "llama-ggml"; }

  // Load a GGUF model file. Must be called before load_stage().
  // model_path: path to the .gguf file.
  // model_digest: SHA-256 hex of the artifact (verified by caller; stored here).
  Result<Unit> load_model(const std::filesystem::path& model_path,
                          const std::string& model_digest);

  // Unload the model and release all tensor memory.
  void release() override;

  // load_stage copies tensors for layers [layer_begin, layer_end) into memory.
  // Only tensors whose layer_index falls in the range are loaded.
  Status load_stage(uint32_t layer_begin, uint32_t layer_end) override;

  // forward runs the GGML computation graph for the loaded stage on the
  // input activation and returns the output activation.
  // Stub: returns an error until the GGML bridge is implemented.
  Result<Activation> forward(const Activation& in) override;

  // Accessors.
  const GGUFMetadata& metadata() const { return meta_; }
  const std::string& model_digest() const { return model_digest_; }
  bool model_loaded() const { return model_loaded_; }
  uint32_t current_stage_begin() const { return stage_begin_; }
  uint32_t current_stage_end() const { return stage_end_; }

 private:
  // Map tensor name to layer index using llama.cpp naming convention:
  //   "blk.{layer}.{tensor}" -> layer
  //   "token_embd.weight", "output.weight", etc. -> -1 (non-layer)
  static uint32_t tensor_layer_index(const std::string& name);

  // Collect all tensors needed for layers [begin, end).
  std::vector<TensorRef> collect_stage_tensors(uint32_t begin, uint32_t end);

  GGUFFile gguf_file_;
  GGUFMetadata meta_;
  std::string model_digest_;
  bool model_loaded_ = false;
  bool stage_loaded_ = false;
  uint32_t stage_begin_ = 0;
  uint32_t stage_end_ = 0;
  std::vector<TensorRef> stage_tensors_;
};

}  // namespace p2pgpu
