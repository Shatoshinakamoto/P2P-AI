// tensor_descriptor.hpp -- TensorDescriptor and overflow-checked size computation.
// Trust boundary: descriptors arrive from remote peers; sizes are validated before allocation.
// Security: CWE-190 (integer overflow), CWE-770 (resource exhaustion via huge tensors).
#pragma once
#include <cstdint>
#include <vector>
#include "result.hpp"

namespace p2pgpu {

enum class DType : uint8_t { F32 = 1, F16 = 2, BF16 = 3, I8 = 4 };
constexpr size_t kMaxRank = 8;
constexpr uint64_t kMaxTensorBytes = 1ull << 32;  // 4 GiB hard cap per activation tensor.

struct TensorDescriptor {
  DType dtype = DType::F32;
  std::vector<uint32_t> shape;
};

inline Result<uint64_t> dtype_size(DType d) {
  switch (d) {
    case DType::F32: return uint64_t{4};
    case DType::F16: case DType::BF16: return uint64_t{2};
    case DType::I8: return uint64_t{1};
  }
  return Err(ErrorCode::InvalidArgument, "unknown dtype");  // SECURITY: deny unknown enum values
}

// Returns total byte size or an error. Rank 1..kMaxRank, every dim > 0, no overflow, <= cap.
inline Result<uint64_t> byte_size(const TensorDescriptor& t) {
  if (t.shape.empty() || t.shape.size() > kMaxRank) return Err(ErrorCode::InvalidArgument, "bad rank");
  auto es = dtype_size(t.dtype);
  if (!es.ok()) return es.error();
  uint64_t n = 1;
  for (uint32_t d : t.shape) {
    if (d == 0) return Err(ErrorCode::InvalidArgument, "zero dimension");
    // SECURITY: overflow-checked multiply (CWE-190)
    if (__builtin_mul_overflow(n, static_cast<uint64_t>(d), &n)) return Err(ErrorCode::Overflow, "elements");
  }
  uint64_t bytes = 0;
  if (__builtin_mul_overflow(n, es.value(), &bytes)) return Err(ErrorCode::Overflow, "bytes");
  if (bytes > kMaxTensorBytes) return Err(ErrorCode::PayloadTooLarge, "tensor exceeds cap");
  return bytes;
}

}  // namespace p2pgpu
