// compute_backend.hpp -- backend abstraction (AI_INSTRUCTIONS rule 14) + CPU reference backend.
// Purpose: backend-specific GPU code (CUDA/llama.cpp) lives behind ComputeBackend (ADR-003/010).
//   CpuBackend is a deterministic REFERENCE implementation used to prove pipeline semantics:
//   running stages [0,k) then [k,L) must equal running [0,L) on one backend. It is NOT a model.
// Security: forward() validates dtype/state; no untrusted data is interpreted as code.
#pragma once
#include <cstdint>
#include <cstring>
#include <string>
#include "activation.hpp"
#include "result.hpp"

namespace p2pgpu {

class ComputeBackend {
 public:
  virtual ~ComputeBackend() = default;
  virtual std::string name() const = 0;
  virtual Status load_stage(uint32_t layer_begin, uint32_t layer_end) = 0;
  virtual Result<Activation> forward(const Activation& in) = 0;
  virtual void release() = 0;
};

class CpuBackend final : public ComputeBackend {
 public:
  std::string name() const override { return "cpu-reference"; }
  Status load_stage(uint32_t b, uint32_t e) override {
    if (e <= b) return Err(ErrorCode::InvalidArgument, "empty stage");
    begin_ = b; end_ = e; loaded_ = true;
    return Ok();
  }
  Result<Activation> forward(const Activation& in) override {
    if (!loaded_) return Err(ErrorCode::InvalidTransition, "stage not loaded");
    if (in.desc.dtype != DType::F32) return Err(ErrorCode::InvalidArgument, "reference backend needs F32");
    if (in.data.size() % sizeof(float) != 0) return Err(ErrorCode::InvalidArgument, "misaligned");
    Activation out = in;
    for (size_t off = 0; off < out.data.size(); off += sizeof(float)) {
      float x;
      std::memcpy(&x, out.data.data() + off, sizeof x);
      for (uint32_t l = begin_; l < end_; ++l) x = x * 1.0001f + static_cast<float>(l + 1) * 0.001f;
      std::memcpy(out.data.data() + off, &x, sizeof x);
    }
    return out;
  }
  void release() override { loaded_ = false; }
 private:
  uint32_t begin_ = 0, end_ = 0;
  bool loaded_ = false;
};

}  // namespace p2pgpu
