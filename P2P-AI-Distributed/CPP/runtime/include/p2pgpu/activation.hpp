// activation.hpp -- activation tensor wire encoding (frame payload for MsgType::Activation).
// Layout: dtype u8 | rank u8 | dims u32[rank] (big-endian) | raw tensor bytes (little-endian host
//   order; v0.1 supports little-endian hosts only, enforced below).
// Security: decode validates declared size == actual size before copying (CWE-130, CWE-787).
#pragma once
#include <bit>
#include <cstdint>
#include <vector>
#include "bytes.hpp"
#include "result.hpp"
#include "tensor_descriptor.hpp"

namespace p2pgpu {

static_assert(std::endian::native == std::endian::little, "v0.1 tensor bytes are little-endian");

struct Activation {
  TensorDescriptor desc;
  std::vector<uint8_t> data;
};

inline Result<std::vector<uint8_t>> encode_activation(const Activation& a) {
  auto sz = byte_size(a.desc);
  if (!sz.ok()) return sz.error();
  if (sz.value() != a.data.size()) return Err(ErrorCode::InvalidArgument, "data/descriptor mismatch");
  std::vector<uint8_t> out;
  out.reserve(2 + 4 * a.desc.shape.size() + a.data.size());
  put_u8(out, static_cast<uint8_t>(a.desc.dtype));
  put_u8(out, static_cast<uint8_t>(a.desc.shape.size()));
  for (uint32_t d : a.desc.shape) put_u32(out, d);
  out.insert(out.end(), a.data.begin(), a.data.end());
  return out;
}

inline Result<Activation> decode_activation(const std::vector<uint8_t>& p) {
  if (p.size() < 2) return Err(ErrorCode::Truncated, "activation header");
  Activation a;
  a.desc.dtype = static_cast<DType>(p[0]);
  const size_t rank = p[1];
  if (rank == 0 || rank > kMaxRank) return Err(ErrorCode::InvalidArgument, "bad rank");
  if (p.size() < 2 + 4 * rank) return Err(ErrorCode::Truncated, "dims");
  for (size_t i = 0; i < rank; ++i) a.desc.shape.push_back(get_u32(p.data() + 2 + 4 * i));
  auto sz = byte_size(a.desc);  // SECURITY: validates dtype, dims, overflow, cap before any copy
  if (!sz.ok()) return sz.error();
  const size_t off = 2 + 4 * rank;
  if (p.size() - off != sz.value()) return Err(ErrorCode::Truncated, "tensor bytes != descriptor");
  a.data.assign(p.begin() + static_cast<std::ptrdiff_t>(off), p.end());
  return a;
}

}  // namespace p2pgpu
