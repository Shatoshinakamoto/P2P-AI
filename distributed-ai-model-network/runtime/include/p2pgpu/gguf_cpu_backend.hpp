// gguf_cpu_backend.hpp -- real CPU ComputeBackend executing a GGUF-defined stack of
// pre-norm residual MLP blocks (F32 tensors "blk.N.attn_norm.weight" [d] and
// "blk.N.ffn_up.weight" [d,d]): x <- x + silu(W * rmsnorm(x) * g).
// This is a genuine weights-driven computation from a GGUF file, but it is a
// reference block, NOT the full llama attention/KV graph (see docs/LIMITATIONS).
// Trust boundary: the GGUF file is untrusted; parsing is bounds-checked and the
// tensor shapes/sizes are validated here before any math (CWE-20, CWE-190, CWE-125).
// Built via CMake (see BUILD.md).
#pragma once
#include <filesystem>
#include <vector>
#include "compute_backend.hpp"
#include "gguf.hpp"

namespace p2pgpu {

class GgufCpuBackend final : public ComputeBackend {
 public:
  std::string name() const override { return "gguf-cpu"; }
  // Opens and parses the GGUF; does not load weights until load_stage().
  Status load_model(const std::filesystem::path& path);
  uint32_t layer_count() const { return gguf_.metadata().layer_count; }
  uint64_t hidden_size() const { return gguf_.metadata().embedding_length; }
  Status load_stage(uint32_t layer_begin, uint32_t layer_end) override;
  Result<Activation> forward(const Activation& in) override;
  void release() override { layers_.clear(); loaded_ = false; }

 private:
  struct Layer { std::vector<float> norm, w; };
  GGUFFile gguf_;
  std::vector<Layer> layers_;
  uint32_t d_ = 0;
  bool opened_ = false, loaded_ = false;
};

}  // namespace p2pgpu
