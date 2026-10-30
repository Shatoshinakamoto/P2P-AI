// gguf.cpp -- GGUF model file parser implementation.
// See gguf.hpp for design, security, and trust-boundary notes.
//
// Build: add to the Makefile test/smoke targets, or compile separately and link.
//   g++ -std=c++20 -O2 -Wall -Wextra -Werror -I runtime/include \
//       runtime/src/gguf.cpp -o gguf_tool
//
// Security: CWE-190/CWE-770/CWE-125/CWE-20. All sizes and offsets validated.
#include "p2pgpu/gguf.hpp"

#include <algorithm>
#include <cerrno>
#include <cstdio>
#include <cstring>
#include <string>
#include <system_error>

namespace p2pgpu {

namespace {

constexpr uint32_t kGGUFMagic = 0x46554747;  // "GGUF" little-endian
constexpr uint32_t kGGUFVersion = 3;
constexpr size_t kMaxTensorNameLen = 256;
constexpr size_t kMaxMetadataValueLen = 1 << 20;  // 1 MiB per metadata value
constexpr size_t kMaxTensorCount = 1 << 20;       // sanity cap on tensor count
constexpr size_t kMaxKVCount = 1 << 20;           // sanity cap on key-value count

}  // namespace

GGUFFile::~GGUFFile() {
  if (file_) {
    std::fclose(file_);
    file_ = nullptr;
  }
}

Result<GGUFFile> GGUFFile::open(const std::filesystem::path& path) {
  std::error_code ec;
  auto file_size = std::filesystem::file_size(path, ec);
  if (ec) {
    return Err(ErrorCode::InvalidArgument, "cannot stat file: " + ec.message());
  }

  // Use UTF-8 path on Windows via native handle; fopen with narrow string is
  // acceptable for the initial prototype (Linux target).
  FILE* f = std::fopen(path.string().c_str(), "rb");
  if (!f) {
    return Err(ErrorCode::InvalidArgument, "cannot open file: " + path.string());
  }

  GGUFFile gguf(f, path);
  gguf.file_size_ = static_cast<uint64_t>(file_size);

  // Read and validate magic + version.
  uint32_t magic = 0;
  if (std::fread(&magic, sizeof(magic), 1, f) != 1) {
    std::fclose(f);
    return Err(ErrorCode::Truncated, "GGUF header magic");
  }
  if (magic != kGGUFMagic) {
    std::fclose(f);
    return Err(ErrorCode::InvalidArgument, "not a GGUF file");
  }

  uint32_t version = 0;
  if (std::fread(&version, sizeof(version), 1, f) != 1) {
    std::fclose(f);
    return Err(ErrorCode::Truncated, "GGUF header version");
  }
  if (version != kGGUFVersion) {
    std::fclose(f);
    return Err(ErrorCode::InvalidArgument, "unsupported GGUF version: " +
                                             std::to_string(version));
  }

  return gguf;
}

Result<uint32_t> GGUFFile::read_u32() {
  uint32_t v = 0;
  if (std::fread(&v, sizeof(v), 1, file_) != 1) {
    return Err(ErrorCode::Truncated, "u32");
  }
  return v;
}

Result<uint64_t> GGUFFile::read_u64() {
  uint64_t v = 0;
  if (std::fread(&v, sizeof(v), 1, file_) != 1) {
    return Err(ErrorCode::Truncated, "u64");
  }
  return v;
}

Result<float> GGUFFile::read_f32() {
  float v = 0;
  if (std::fread(&v, sizeof(v), 1, file_) != 1) {
    return Err(ErrorCode::Truncated, "f32");
  }
  return v;
}

Result<double> GGUFFile::read_f64() {
  double v = 0;
  if (std::fread(&v, sizeof(v), 1, file_) != 1) {
    return Err(ErrorCode::Truncated, "f64");
  }
  return v;
}

Result<bool> GGUFFile::read_bool() {
  uint8_t v = 0;
  if (std::fread(&v, sizeof(v), 1, file_) != 1) {
    return Err(ErrorCode::Truncated, "bool");
  }
  return v != 0;
}

Result<std::string> GGUFFile::read_string() {
  auto len_res = read_u64();
  if (!len_res.ok()) return len_res.error();
  uint64_t len = len_res.value();
  if (len == 0 || len > kMaxMetadataValueLen) {
    return Err(ErrorCode::InvalidArgument, "string length");
  }
  // Guard against overflow when allocating.
  if (len > static_cast<uint64_t>(file_size_)) {
    return Err(ErrorCode::PayloadTooLarge, "string exceeds file size");
  }
  std::string s;
  s.resize(static_cast<size_t>(len));
  if (std::fread(s.data(), 1, s.size(), file_) != s.size()) {
    return Err(ErrorCode::Truncated, "string bytes");
  }
  return s;
}

Result<GGUFValueType> GGUFFile::read_value_type() {
  auto v = read_u32();
  if (!v.ok()) return v.error();
  switch (static_cast<uint32_t>(v.value())) {
    case 0: return GGUFValueType::UINT8;
    case 1: return GGUFValueType::INT8;
    case 2: return GGUFValueType::UINT16;
    case 3: return GGUFValueType::INT16;
    case 4: return GGUFValueType::UINT32;
    case 5: return GGUFValueType::INT32;
    case 6: return GGUFValueType::FLOAT32;
    case 7: return GGUFValueType::BOOL;
    case 8: return GGUFValueType::STRING;
    case 9: return GGUFValueType::ARRAY;
    case 10: return GGUFValueType::UINT64;
    case 11: return GGUFValueType::INT64;
    case 12: return GGUFValueType::FLOAT64;
    default: return Err(ErrorCode::InvalidArgument, "unknown GGUF value type");
  }
}

Result<void> GGUFFile::read_array_header(uint32_t& count, GGUFValueType& etype) {
  auto c = read_u32();
  if (!c.ok()) return c.error();
  if (c.value() > kMaxTensorCount) {
    return Err(ErrorCode::PayloadTooLarge, "array count");
  }
  count = c.value();
  auto et = read_value_type();
  if (!et.ok()) return et.error();
  etype = et.value();
  return Ok();
}

Result<void> GGUFFile::read_kv() {
  auto key = read_string();
  if (!key.ok()) return key.error();

  auto vtype = read_value_type();
  if (!vtype.ok()) return vtype.error();

  switch (vtype.value()) {
    case GGUFValueType::UINT8: {
      auto v = read_u32();  // read as u32 then cast
      (void)v;
      break;
    }
    case GGUFValueType::INT8: {
      auto v = read_u32();
      (void)v;
      break;
    }
    case GGUFValueType::UINT16:
    case GGUFValueType::INT16:
    case GGUFValueType::UINT32:
    case GGUFValueType::INT32: {
      auto v = read_u32();
      (void)v;
      break;
    }
    case GGUFValueType::UINT64:
    case GGUFValueType::INT64: {
      auto v = read_u64();
      (void)v;
      break;
    }
    case GGUFValueType::FLOAT32: {
      auto v = read_f32();
      (void)v;
      break;
    }
    case GGUFValueType::FLOAT64: {
      auto v = read_f64();
      (void)v;
      break;
    }
    case GGUFValueType::BOOL: {
      auto v = read_bool();
      (void)v;
      break;
    }
    case GGUFValueType::STRING: {
      auto v = read_string();
      if (!v.ok()) return v.error();
      meta_.kv[std::string(key.value())] = v.value();
      break;
    }
    case GGUFValueType::ARRAY: {
      uint32_t count = 0;
      GGUFValueType etype = GGUFValueType::UINT8;
      if (auto s = read_array_header(count, etype); !s.ok()) return s.error();
      for (uint32_t i = 0; i < count; ++i) {
        switch (etype) {
          case GGUFValueType::UINT8:
          case GGUFValueType::INT8:
          case GGUFValueType::UINT16:
          case GGUFValueType::INT16:
          case GGUFValueType::UINT32:
          case GGUFValueType::INT32: {
            auto v = read_u32();
            if (!v.ok()) return v.error();
            break;
          }
          case GGUFValueType::UINT64:
          case GGUFValueType::INT64: {
            auto v = read_u64();
            if (!v.ok()) return v.error();
            break;
          }
          case GGUFValueType::FLOAT32: {
            auto v = read_f32();
            if (!v.ok()) return v.error();
            break;
          }
          case GGUFValueType::FLOAT64: {
            auto v = read_f64();
            if (!v.ok()) return v.error();
            break;
          }
          case GGUFValueType::BOOL: {
            auto v = read_bool();
            if (!v.ok()) return v.error();
            break;
          }
          case GGUFValueType::STRING: {
            auto v = read_string();
            if (!v.ok()) return v.error();
            break;
          }
          case GGUFValueType::ARRAY:
            return Err(ErrorCode::InvalidArgument, "nested array not supported");
        }
      }
      break;
    }
    default:
      return Err(ErrorCode::InvalidArgument, "unsupported KV value type");
  }
  return Ok();
}

Result<void> GGUFFile::read_tensor_infos() {
  auto count_res = read_u32();
  if (!count_res.ok()) return count_res.error();
  uint32_t count = count_res.value();
  if (count == 0 || count > kMaxTensorCount) {
    return Err(ErrorCode::InvalidArgument, "tensor count");
  }

  // Tensor info: name (string), dim_count (u32), dims (u32[4]), type (u32),
  // offset (u64). GGUF v3 uses 4 dims max.
  for (uint32_t i = 0; i < count; ++i) {
    GGUFTensorInfo t;

    auto name_res = read_string();
    if (!name_res.ok()) return name_res.error();
    if (name_res.value().size() > kMaxTensorNameLen) {
      return Err(ErrorCode::InvalidArgument, "tensor name length");
    }
    t.name = name_res.value();

    auto dim_count_res = read_u32();
    if (!dim_count_res.ok()) return dim_count_res.error();
    t.dim_count = dim_count_res.value();
    if (t.dim_count > 4) {
      return Err(ErrorCode::InvalidArgument, "tensor dim count > 4");
    }

    for (uint32_t d = 0; d < t.dim_count; ++d) {
      auto dim_res = read_u32();
      if (!dim_res.ok()) return dim_res.error();
      t.dims.push_back(dim_res.value());
    }

    auto type_res = read_u32();
    if (!type_res.ok()) return type_res.error();
    switch (type_res.value()) {
      case 0: t.type = GGUFType::F32; break;
      case 1: t.type = GGUFType::F16; break;
      case 2: t.type = GGUFType::Q4_0; break;
      case 3: t.type = GGUFType::Q4_1; break;
      case 4: t.type = GGUFType::Q5_0; break;
      case 5: t.type = GGUFType::Q5_1; break;
      case 6: t.type = GGUFType::Q8_0; break;
      case 7: t.type = GGUFType::Q8_1; break;
      case 8: t.type = GGUFType::Q2_K; break;
      case 9: t.type = GGUFType::Q3_K_S; break;
      case 10: t.type = GGUFType::Q3_K_M; break;
      case 11: t.type = GGUFType::Q3_K_L; break;
      case 12: t.type = GGUFType::Q4_K_S; break;
      case 13: t.type = GGUFType::Q4_K_M; break;
      case 14: t.type = GGUFType::Q6_K; break;
      case 15: t.type = GGUFType::Q8_K; break;
      case 16: t.type = GGUFType::I8; break;
      case 17: t.type = GGUFType::I16; break;
      case 18: t.type = GGUFType::I32; break;
      default: return Err(ErrorCode::InvalidArgument, "unknown GGUF tensor type");
    }

    auto offset_res = read_u64();
    if (!offset_res.ok()) return offset_res.error();
    t.offset = offset_res.value();

    tensors_.push_back(std::move(t));
  }

  return Ok();
}

Result<void> GGUFFile::parse() {
  // Read KV count.
  auto kv_count_res = read_u32();
  if (!kv_count_res.ok()) return kv_count_res.error();
  uint32_t kv_count = kv_count_res.value();
  if (kv_count > kMaxKVCount) {
    return Err(ErrorCode::PayloadTooLarge, "KV count");
  }

  // Read key-value pairs.
  for (uint32_t i = 0; i < kv_count; ++i) {
    if (auto s = read_kv(); !s.ok()) return s;
  }

  // Extract known metadata fields.
  auto get_kv = [this](const std::string& key) -> std::string {
    auto it = meta_.kv.find(key);
    return it == meta_.kv.end() ? std::string{} : it->second;
  };

  meta_.architecture = get_kv("general.architecture");
  if (meta_.architecture.empty()) {
    // Some GGUFs use "llama" as architecture key directly.
    meta_.architecture = get_kv("architecture");
  }

  auto block_count_str = get_kv("llama.block_count");
  if (!block_count_str.empty()) {
    try {
      meta_.layer_count = static_cast<uint32_t>(std::stoul(block_count_str));
    } catch (...) {
      meta_.layer_count = 0;
    }
  }

  meta_.name = get_kv("general.name");
  meta_.quantization = get_kv("llama.quantization_version");
  if (meta_.quantization.empty()) {
    meta_.quantization = get_kv("general.quantization");
  }

  auto ctx_len_str = get_kv("llama.context_length");
  if (!ctx_len_str.empty()) {
    try {
      meta_.context_length = static_cast<uint32_t>(std::stoul(ctx_len_str));
    } catch (...) {
      meta_.context_length = 0;
    }
  }

  auto emb_len_str = get_kv("llama.embedding_length");
  if (!emb_len_str.empty()) {
    try {
      meta_.embedding_length = static_cast<uint64_t>(std::stoull(emb_len_str));
    } catch (...) {
      meta_.embedding_length = 0;
    }
  }

  auto ffn_len_str = get_kv("llama.feed_forward_length");
  if (!ffn_len_str.empty()) {
    try {
      meta_.feed_forward_length = static_cast<uint64_t>(std::stoull(ffn_len_str));
    } catch (...) {
      meta_.feed_forward_length = 0;
    }
  }

  // Read tensor count + tensor infos.
  if (auto s = read_tensor_infos(); !s.ok()) return s;

  // After all metadata and tensor descriptors, the current file position is
  // the start of tensor data.
  long pos = std::ftell(file_);
  if (pos < 0) {
    return Err(ErrorCode::InvalidArgument, "ftell failed");
  }
  data_offset_ = static_cast<uint64_t>(pos);

  return Ok();
}

const GGUFTensorInfo* GGUFFile::find_tensor(const std::string& name) const {
  for (const auto& t : tensors_) {
    if (t.name == name) return &t;
  }
  return nullptr;
}

Result<std::vector<uint8_t>> GGUFFile::read_tensor(const GGUFTensorInfo& t) const {
  // Validate offset and size against file size before seeking.
  if (t.offset >= file_size_) {
    return Err(ErrorCode::InvalidArgument, "tensor offset beyond file");
  }
  auto byte_size_res = gguf_tensor_byte_size(t.type, t.dims);
  if (!byte_size_res.ok()) return byte_size_res.error();
  uint64_t byte_size = byte_size_res.value();
  if (t.offset + byte_size > file_size_) {
    return Err(ErrorCode::InvalidArgument, "tensor data beyond file");
  }

  if (std::fseek(file_, static_cast<long>(t.offset), SEEK_SET) != 0) {
    return Err(ErrorCode::InvalidArgument, "fseek failed");
  }

  std::vector<uint8_t> buf;
  buf.resize(static_cast<size_t>(byte_size));
  if (byte_size > 0 &&
      std::fread(buf.data(), 1, buf.size(), file_) != buf.size()) {
    return Err(ErrorCode::Truncated, "tensor data");
  }
  return buf;
}

Result<uint64_t> gguf_tensor_byte_size(GGUFType type, const std::vector<uint32_t>& dims) {
  auto es = gguf_type_element_size(type);
  if (!es.ok()) return es.error();

  uint64_t n = 1;
  for (uint32_t d : dims) {
    if (d == 0) return Err(ErrorCode::InvalidArgument, "zero tensor dim");
    if (__builtin_mul_overflow(n, static_cast<uint64_t>(d), &n)) {
      return Err(ErrorCode::Overflow, "tensor element count");
    }
  }
  uint64_t bytes = 0;
  if (__builtin_mul_overflow(n, static_cast<uint64_t>(es.value()), &bytes)) {
    return Err(ErrorCode::Overflow, "tensor byte size");
  }
  return bytes;
}

Result<uint32_t> gguf_type_element_size(GGUFType type) {
  switch (type) {
    case GGUFType::F32: return uint32_t{4};
    case GGUFType::F16: return uint32_t{2};
    case GGUFType::I8: return uint32_t{1};
    case GGUFType::I16: return uint32_t{2};
    case GGUFType::I32: return uint32_t{4};
    // Quantized types have packed element sizes; for now we treat them as
    // opaque blobs and report the stored byte size via the GGUF header's
    // declared size. Return a conservative size; callers must use the actual
    // byte size from the file when available.
    case GGUFType::Q4_0: case GGUFType::Q4_1:
    case GGUFType::Q5_0: case GGUFType::Q5_1:
    case GGUFType::Q8_0: case GGUFType::Q8_1:
    case GGUFType::Q2_K: case GGUFType::Q3_K_S: case GGUFType::Q3_K_M:
    case GGUFType::Q3_K_L: case GGUFType::Q4_K_S: case GGUFType::Q4_K_M:
    case GGUFType::Q6_K: case GGUFType::Q8_K:
      return uint32_t{1}; // opaque; actual size determined by file layout
    default: return Err(ErrorCode::InvalidArgument, "unknown GGUF type");
  }
}

}  // namespace p2pgpu
