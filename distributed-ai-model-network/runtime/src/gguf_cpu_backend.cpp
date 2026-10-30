// gguf_cpu_backend.cpp -- see gguf_cpu_backend.hpp. Built via CMake.
// SECURITY: shapes validated against GGUF metadata before allocation; hidden
// size capped (CWE-770); no raw pointer arithmetic on untrusted sizes.
#include "p2pgpu/gguf_cpu_backend.hpp"

#include <cmath>
#include <cstring>

namespace p2pgpu {

namespace {
constexpr uint64_t kMaxHidden = 8192;

Result<std::vector<float>> load_f32(const GGUFFile& g, const std::string& name, size_t expect) {
  const GGUFTensorInfo* t = g.find_tensor(name);
  if (!t) return Err(ErrorCode::InvalidArgument, "missing tensor " + name);
  if (t->type != GGUFType::F32) return Err(ErrorCode::InvalidArgument, "tensor not F32: " + name);
  if (t->byte_size != expect * sizeof(float)) return Err(ErrorCode::InvalidArgument, "bad tensor size: " + name);
  auto raw = g.read_tensor(*t);
  if (!raw.ok()) return raw.error();
  std::vector<float> out(expect);
  std::memcpy(out.data(), raw.value().data(), raw.value().size());
  return out;
}
}  // namespace

Status GgufCpuBackend::load_model(const std::filesystem::path& path) {
  auto g = GGUFFile::open(path);
  if (!g.ok()) return g.error();
  gguf_ = std::move(g.value());
  if (auto s = gguf_.parse(); !s.ok()) return s;
  const auto& m = gguf_.metadata();
  if (m.layer_count == 0) return Err(ErrorCode::InvalidArgument, "GGUF has no block_count");
  if (m.embedding_length == 0 || m.embedding_length > kMaxHidden)
    return Err(ErrorCode::InvalidArgument, "embedding_length out of range");
  d_ = static_cast<uint32_t>(m.embedding_length);
  opened_ = true;
  loaded_ = false;
  layers_.clear();
  return Ok();
}

Status GgufCpuBackend::load_stage(uint32_t b, uint32_t e) {
  if (!opened_) return Err(ErrorCode::InvalidTransition, "model not opened");
  if (e <= b || e > layer_count()) return Err(ErrorCode::InvalidArgument, "bad layer range");
  layers_.clear();
  for (uint32_t l = b; l < e; ++l) {
    const std::string p = "blk." + std::to_string(l) + ".";
    Layer ly;
    auto n = load_f32(gguf_, p + "attn_norm.weight", d_);
    if (!n.ok()) return n.error();  // fail closed: never run with partial weights
    auto w = load_f32(gguf_, p + "ffn_up.weight", static_cast<size_t>(d_) * d_);
    if (!w.ok()) return w.error();
    ly.norm = std::move(n.value());
    ly.w = std::move(w.value());
    layers_.push_back(std::move(ly));
  }
  loaded_ = true;
  return Ok();
}

Result<Activation> GgufCpuBackend::forward(const Activation& in) {
  if (!loaded_) return Err(ErrorCode::InvalidTransition, "stage not loaded");
  if (in.desc.dtype != DType::F32) return Err(ErrorCode::InvalidArgument, "needs F32");
  if (in.desc.shape.size() != 2 || in.desc.shape[1] != d_)
    return Err(ErrorCode::InvalidArgument, "activation must be [tokens, hidden]");
  const size_t tokens = in.desc.shape[0];
  if (in.data.size() != tokens * d_ * sizeof(float)) return Err(ErrorCode::InvalidArgument, "size mismatch");
  Activation out = in;
  std::vector<float> x(d_), h(d_), y(d_);
  for (size_t t = 0; t < tokens; ++t) {
    std::memcpy(x.data(), in.data.data() + t * d_ * sizeof(float), d_ * sizeof(float));
    for (const auto& ly : layers_) {
      double ss = 0;
      for (uint32_t i = 0; i < d_; ++i) ss += static_cast<double>(x[i]) * x[i];
      const float inv = 1.0f / std::sqrt(static_cast<float>(ss / d_) + 1e-5f);
      for (uint32_t i = 0; i < d_; ++i) h[i] = x[i] * inv * ly.norm[i];
      for (uint32_t o = 0; o < d_; ++o) {
        float acc = 0;
        const float* row = &ly.w[static_cast<size_t>(o) * d_];  // GGUF dims[0]=in is contiguous
        for (uint32_t i = 0; i < d_; ++i) acc += row[i] * h[i];
        y[o] = acc / (1.0f + std::exp(-acc));  // silu
      }
      for (uint32_t i = 0; i < d_; ++i) x[i] += y[i];
    }
    std::memcpy(out.data.data() + t * d_ * sizeof(float), x.data(), d_ * sizeof(float));
  }
  return out;
}

}  // namespace p2pgpu
