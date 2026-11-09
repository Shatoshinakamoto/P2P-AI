// gguf.cpp -- GGUF v3 model file parser (header, KV metadata, tensor infos).
// See gguf.hpp for design and trust-boundary notes. Built via CMake.
//
// Inputs: an untrusted .gguf file. Outputs: validated metadata + tensor table.
// SECURITY: CWE-190 (overflow-checked arithmetic), CWE-770 (count/length caps),
// CWE-125 (every read bounded by file size), CWE-20 (strict validation).
#include "p2pgpu/gguf.hpp"

#include <algorithm>
#include <cstdio>
#include <cstring>
#include <limits>
#include <string>
#include <system_error>

#if defined(_WIN32)
#define P2P_FSEEK _fseeki64
#define P2P_FTELL _ftelli64
#else
#define P2P_FSEEK fseeko
#define P2P_FTELL ftello
#endif

namespace p2pgpu {

namespace {

constexpr uint32_t kGGUFMagic = 0x46554747;  // "GGUF" read as little-endian u32
constexpr uint32_t kGGUFVersion = 3;
constexpr uint64_t kMaxTensorNameLen = 256;
constexpr uint64_t kMaxStringLen = 1u << 20;
constexpr uint64_t kMaxTensorCount = 1u << 20;
constexpr uint64_t kMaxKVCount = 1u << 20;
constexpr uint64_t kMaxArrayLen = 1u << 26;
constexpr uint32_t kMaxDims = 4;
// Smallest possible tensor info on disk: name length (u64) + 1 name byte + rank (u32) + one dim (u64) +
// type (u32) + offset (u64) = 33 bytes. Used to bound the tensor table by the bytes actually left in the file.
constexpr uint64_t kMinTensorInfoBytes = 8 + 1 + 4 + 8 + 4 + 8;
constexpr int kMaxArrayDepth = 2;

bool mul_overflow(uint64_t a, uint64_t b, uint64_t& out) {
  if (a != 0 && b > std::numeric_limits<uint64_t>::max() / a) return true;
  out = a * b;
  return false;
}
bool add_overflow(uint64_t a, uint64_t b, uint64_t& out) {
  if (b > std::numeric_limits<uint64_t>::max() - a) return true;
  out = a + b;
  return false;
}

// Bounded sequential reader over a FILE*. Every read checks remaining bytes.
class Reader {
 public:
  Reader(FILE* f, uint64_t size) : f_(f), size_(size) {}
  uint64_t pos() const { return pos_; }
  uint64_t remaining() const { return size_ - pos_; }

  Status read(void* dst, uint64_t n) {
    if (n > remaining()) return Err(ErrorCode::Truncated, "GGUF read past end of file");
    if (n && std::fread(dst, 1, static_cast<size_t>(n), f_) != n)
      return Err(ErrorCode::Truncated, "GGUF short read");
    pos_ += n;
    return Ok();
  }
  Status skip(uint64_t n) {
    if (n > remaining()) return Err(ErrorCode::Truncated, "GGUF skip past end of file");
    if (P2P_FSEEK(f_, static_cast<int64_t>(n), SEEK_CUR) != 0)
      return Err(ErrorCode::Truncated, "GGUF seek failed");
    pos_ += n;
    return Ok();
  }
  template <typename T>
  Status num(T& v) {
    uint8_t b[sizeof(T)];
    if (auto s = read(b, sizeof(T)); !s.ok()) return s;
    std::memcpy(&v, b, sizeof(T));  // GGUF is little-endian; hosts supported are LE
    return Ok();
  }
  Status str(std::string& out, uint64_t cap) {
    uint64_t len = 0;
    if (auto s = num(len); !s.ok()) return s;
    if (len > cap || len > remaining()) return Err(ErrorCode::PayloadTooLarge, "GGUF string too long");
    out.assign(static_cast<size_t>(len), '\0');
    return read(out.data(), len);
  }

 private:
  FILE* f_;
  uint64_t size_;
  uint64_t pos_ = 0;
};

Result<uint64_t> scalar_size(GGUFValueType t) {
  switch (t) {
    case GGUFValueType::UINT8: case GGUFValueType::INT8: case GGUFValueType::BOOL: return uint64_t{1};
    case GGUFValueType::UINT16: case GGUFValueType::INT16: return uint64_t{2};
    case GGUFValueType::UINT32: case GGUFValueType::INT32: case GGUFValueType::FLOAT32: return uint64_t{4};
    case GGUFValueType::UINT64: case GGUFValueType::INT64: case GGUFValueType::FLOAT64: return uint64_t{8};
    default: return Err(ErrorCode::InvalidArgument, "not a scalar GGUF type");
  }
}

// Read a scalar and render it as text for the generic kv map.
Status read_scalar_text(Reader& r, GGUFValueType t, std::string& out) {
  switch (t) {
#define P2P_INT(ENUM, CT)            \
  case GGUFValueType::ENUM: {        \
    CT v{};                          \
    if (auto s = r.num(v); !s.ok()) return s; \
    out = std::to_string(v);         \
    return Ok();                     \
  }
    P2P_INT(UINT8, uint8_t) P2P_INT(INT8, int8_t) P2P_INT(UINT16, uint16_t)
    P2P_INT(INT16, int16_t) P2P_INT(UINT32, uint32_t) P2P_INT(INT32, int32_t)
    P2P_INT(UINT64, uint64_t) P2P_INT(INT64, int64_t) P2P_INT(FLOAT32, float)
    P2P_INT(FLOAT64, double)
#undef P2P_INT
    case GGUFValueType::BOOL: {
      uint8_t v = 0;
      if (auto s = r.num(v); !s.ok()) return s;
      if (v > 1) return Err(ErrorCode::InvalidArgument, "GGUF bool out of range");
      out = v ? "true" : "false";
      return Ok();
    }
    default: return Err(ErrorCode::InvalidArgument, "bad scalar type");
  }
}

Status skip_value(Reader& r, GGUFValueType t, int depth) {
  if (t == GGUFValueType::STRING) {
    std::string tmp;
    return r.str(tmp, kMaxStringLen);
  }
  if (t == GGUFValueType::ARRAY) {
    if (depth >= kMaxArrayDepth) return Err(ErrorCode::InvalidArgument, "GGUF array nesting too deep");
    uint32_t et = 0; uint64_t n = 0;
    if (auto s = r.num(et); !s.ok()) return s;
    if (auto s = r.num(n); !s.ok()) return s;
    if (n > kMaxArrayLen) return Err(ErrorCode::PayloadTooLarge, "GGUF array too long");
    auto etype = static_cast<GGUFValueType>(et);
    if (etype != GGUFValueType::STRING && etype != GGUFValueType::ARRAY) {
      auto sz = scalar_size(etype);
      if (!sz.ok()) return sz.error();
      uint64_t total = 0;
      if (mul_overflow(sz.value(), n, total)) return Err(ErrorCode::InvalidArgument, "GGUF array size overflow");
      return r.skip(total);
    }
    for (uint64_t i = 0; i < n; ++i)
      if (auto s = skip_value(r, etype, depth + 1); !s.ok()) return s;
    return Ok();
  }
  auto sz = scalar_size(t);
  if (!sz.ok()) return sz.error();
  return r.skip(sz.value());
}

}  // namespace

Result<std::pair<uint32_t, uint32_t>> gguf_type_block(GGUFType type) {
  using P = std::pair<uint32_t, uint32_t>;
  switch (type) {
    case GGUFType::F32: return P{1, 4};
    case GGUFType::F16: return P{1, 2};
    case GGUFType::BF16: return P{1, 2};
    case GGUFType::F64: return P{1, 8};
    case GGUFType::I8: return P{1, 1};
    case GGUFType::I16: return P{1, 2};
    case GGUFType::I32: return P{1, 4};
    case GGUFType::I64: return P{1, 8};
    case GGUFType::Q4_0: return P{32, 18};
    case GGUFType::Q4_1: return P{32, 20};
    case GGUFType::Q5_0: return P{32, 22};
    case GGUFType::Q5_1: return P{32, 24};
    case GGUFType::Q8_0: return P{32, 34};
    case GGUFType::Q8_1: return P{32, 36};
    case GGUFType::Q2_K: return P{256, 84};
    case GGUFType::Q3_K: return P{256, 110};
    case GGUFType::Q4_K: return P{256, 144};
    case GGUFType::Q5_K: return P{256, 176};
    case GGUFType::Q6_K: return P{256, 210};
    case GGUFType::Q8_K: return P{256, 292};
  }
  return Err(ErrorCode::InvalidArgument, "unsupported GGUF tensor type");
}

Result<uint32_t> gguf_type_element_size(GGUFType type) {
  auto b = gguf_type_block(type);
  if (!b.ok()) return b.error();
  if (b.value().first != 1) return Err(ErrorCode::InvalidArgument, "quantized type has no element size");
  return b.value().second;
}

Result<uint64_t> gguf_tensor_byte_size(GGUFType type, const std::vector<uint64_t>& dims) {
  auto b = gguf_type_block(type);
  if (!b.ok()) return b.error();
  if (dims.empty() || dims.size() > kMaxDims) return Err(ErrorCode::InvalidArgument, "bad tensor rank");
  uint64_t elems = 1;
  for (uint64_t d : dims) {
    if (d == 0) return Err(ErrorCode::InvalidArgument, "zero tensor dimension");
    if (mul_overflow(elems, d, elems)) return Err(ErrorCode::InvalidArgument, "tensor element count overflow");
  }
  // Rows are quantized in blocks along dim 0.
  if (dims[0] % b.value().first != 0) return Err(ErrorCode::InvalidArgument, "dim0 not block aligned");
  uint64_t blocks = elems / b.value().first, bytes = 0;
  if (mul_overflow(blocks, b.value().second, bytes)) return Err(ErrorCode::InvalidArgument, "tensor byte size overflow");
  return bytes;
}

GGUFFile::~GGUFFile() {
  if (file_) std::fclose(file_);
}

GGUFFile::GGUFFile(GGUFFile&& o) noexcept
    : file_(o.file_), path_(std::move(o.path_)), file_size_(o.file_size_),
      data_offset_(o.data_offset_), meta_(std::move(o.meta_)), tensors_(std::move(o.tensors_)) {
  o.file_ = nullptr;
}

GGUFFile& GGUFFile::operator=(GGUFFile&& o) noexcept {
  if (this != &o) {
    if (file_) std::fclose(file_);
    file_ = o.file_; o.file_ = nullptr;
    path_ = std::move(o.path_); file_size_ = o.file_size_; data_offset_ = o.data_offset_;
    meta_ = std::move(o.meta_); tensors_ = std::move(o.tensors_);
  }
  return *this;
}

Result<GGUFFile> GGUFFile::open(const std::filesystem::path& path) {
  std::error_code ec;
  auto size = std::filesystem::file_size(path, ec);
  if (ec) return Err(ErrorCode::InvalidArgument, "cannot stat file: " + ec.message());
#if defined(_WIN32)
  FILE* f = _wfopen(path.c_str(), L"rb");
#else
  FILE* f = std::fopen(path.c_str(), "rb");
#endif
  if (!f) return Err(ErrorCode::InvalidArgument, "cannot open file");
  GGUFFile g(f, path);
  g.file_size_ = static_cast<uint64_t>(size);
  uint32_t head[2] = {0, 0};
  if (g.file_size_ < 24 || std::fread(head, sizeof(uint32_t), 2, f) != 2)
    return Err(ErrorCode::Truncated, "GGUF header");
  if (head[0] != kGGUFMagic) return Err(ErrorCode::BadMagic, "not a GGUF file");
  if (head[1] != kGGUFVersion) return Err(ErrorCode::UnsupportedVersion, "only GGUF v3 supported");
  return g;
}

Status GGUFFile::parse() {
  if (!file_) return Err(ErrorCode::InvalidTransition, "GGUF not open");
  if (P2P_FSEEK(file_, 0, SEEK_SET) != 0) return Err(ErrorCode::Truncated, "seek");
  Reader r(file_, file_size_);
  if (auto s = r.skip(8); !s.ok()) return s;
  uint64_t tensor_count = 0, kv_count = 0;
  if (auto s = r.num(tensor_count); !s.ok()) return s;
  if (auto s = r.num(kv_count); !s.ok()) return s;
  if (tensor_count > kMaxTensorCount) return Err(ErrorCode::PayloadTooLarge, "too many tensors");
  if (kv_count > kMaxKVCount) return Err(ErrorCode::PayloadTooLarge, "too many metadata entries");

  meta_ = GGUFMetadata{};
  tensors_.clear();
  uint64_t alignment = 32;

  for (uint64_t i = 0; i < kv_count; ++i) {
    std::string key;
    if (auto s = r.str(key, kMaxTensorNameLen); !s.ok()) return s;
    uint32_t vt = 0;
    if (auto s = r.num(vt); !s.ok()) return s;
    auto type = static_cast<GGUFValueType>(vt);
    if (type == GGUFValueType::STRING) {
      std::string v;
      if (auto s = r.str(v, kMaxStringLen); !s.ok()) return s;
      meta_.kv[key] = v;
    } else if (type == GGUFValueType::ARRAY) {
      if (auto s = skip_value(r, type, 0); !s.ok()) return s;
    } else if (vt <= static_cast<uint32_t>(GGUFValueType::FLOAT64)) {
      std::string v;
      if (auto s = read_scalar_text(r, type, v); !s.ok()) return s;
      meta_.kv[key] = v;
    } else {
      return Err(ErrorCode::InvalidArgument, "unknown GGUF value type");
    }
  }

  auto get_u64 = [&](const std::string& k, uint64_t& out) {
    auto it = meta_.kv.find(k);
    if (it == meta_.kv.end() || it->second.empty()) return false;
    uint64_t v = 0;
    for (char c : it->second) {
      if (c < '0' || c > '9') return false;
      if (mul_overflow(v, 10, v) || add_overflow(v, uint64_t(c - '0'), v)) return false;
    }
    out = v;
    return true;
  };
  if (auto it = meta_.kv.find("general.architecture"); it != meta_.kv.end()) meta_.architecture = it->second;
  if (auto it = meta_.kv.find("general.name"); it != meta_.kv.end()) meta_.name = it->second;
  uint64_t v = 0;
  if (get_u64("general.alignment", v)) {
    if (v == 0 || (v & (v - 1)) != 0 || v > (1u << 20))
      return Err(ErrorCode::InvalidArgument, "invalid general.alignment");
    alignment = v;
  }
  const std::string& arch = meta_.architecture;
  if (!arch.empty()) {
    if (get_u64(arch + ".block_count", v)) {
      if (v > std::numeric_limits<uint32_t>::max()) return Err(ErrorCode::InvalidArgument, "block_count too large");
      meta_.layer_count = static_cast<uint32_t>(v);
    }
    if (get_u64(arch + ".context_length", v)) meta_.context_length = static_cast<uint32_t>(std::min<uint64_t>(v, UINT32_MAX));
    if (get_u64(arch + ".embedding_length", v)) meta_.embedding_length = v;
    if (get_u64(arch + ".feed_forward_length", v)) meta_.feed_forward_length = v;
  }

  // SECURITY: the header's tensor count is untrusted. Refuse a count the rest of the file cannot hold before
  // reserving for it, so a tiny file cannot make the parser allocate for up to kMaxTensorCount entries (about
  // 80 MiB) that it will never fill (CWE-770, CWE-789). Found by the fuzz_gguf allocation guard.
  if (tensor_count > r.remaining() / kMinTensorInfoBytes)
    return Err(ErrorCode::Truncated, "GGUF tensor count is larger than the file can hold");
  tensors_.reserve(static_cast<size_t>(tensor_count));
  for (uint64_t i = 0; i < tensor_count; ++i) {
    GGUFTensorInfo t;
    if (auto s = r.str(t.name, kMaxTensorNameLen); !s.ok()) return s;
    if (t.name.empty()) return Err(ErrorCode::InvalidArgument, "empty tensor name");
    if (auto s = r.num(t.dim_count); !s.ok()) return s;
    if (t.dim_count == 0 || t.dim_count > kMaxDims) return Err(ErrorCode::InvalidArgument, "bad tensor rank");
    t.dims.resize(t.dim_count);
    for (auto& d : t.dims) if (auto s = r.num(d); !s.ok()) return s;
    uint32_t ty = 0;
    if (auto s = r.num(ty); !s.ok()) return s;
    t.type = static_cast<GGUFType>(ty);
    if (auto s = r.num(t.offset); !s.ok()) return s;
    auto bs = gguf_tensor_byte_size(t.type, t.dims);
    if (!bs.ok()) return bs.error();
    t.byte_size = bs.value();
    if (t.offset % alignment != 0) return Err(ErrorCode::InvalidArgument, "tensor offset misaligned");
    tensors_.push_back(std::move(t));
  }

  // Tensor data starts at the next alignment boundary after the info table.
  uint64_t aligned = 0;
  if (add_overflow(r.pos(), alignment - 1, aligned)) return Err(ErrorCode::InvalidArgument, "offset overflow");
  data_offset_ = aligned / alignment * alignment;
  if (data_offset_ > file_size_) return Err(ErrorCode::Truncated, "no tensor data section");

  // SECURITY: every tensor must lie entirely inside the file (CWE-125).
  for (const auto& t : tensors_) {
    uint64_t start = 0, end = 0;
    if (add_overflow(data_offset_, t.offset, start) || add_overflow(start, t.byte_size, end) || end > file_size_)
      return Err(ErrorCode::Truncated, "tensor '" + t.name + "' extends past end of file");
  }
  return Ok();
}

const GGUFTensorInfo* GGUFFile::find_tensor(const std::string& name) const {
  for (const auto& t : tensors_) if (t.name == name) return &t;
  return nullptr;
}

Result<std::vector<uint8_t>> GGUFFile::read_tensor(const GGUFTensorInfo& t) const {
  if (!file_) return Err(ErrorCode::InvalidTransition, "GGUF not open");
  uint64_t start = 0, end = 0;
  if (add_overflow(data_offset_, t.offset, start) || add_overflow(start, t.byte_size, end) || end > file_size_)
    return Err(ErrorCode::Truncated, "tensor out of bounds");
  if (t.byte_size > (1ull << 36)) return Err(ErrorCode::PayloadTooLarge, "tensor too large");
  if (P2P_FSEEK(file_, static_cast<int64_t>(start), SEEK_SET) != 0) return Err(ErrorCode::Truncated, "seek");
  std::vector<uint8_t> out(static_cast<size_t>(t.byte_size));
  if (!out.empty() && std::fread(out.data(), 1, out.size(), file_) != out.size())
    return Err(ErrorCode::Truncated, "short tensor read");
  return out;
}

}  // namespace p2pgpu
