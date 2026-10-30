// gguf.hpp -- GGUF model file parser (llama.cpp format).
//
// Purpose: parse GGUF model files to extract metadata (architecture, layer count,
// quantization) and enumerate tensors with their type, shape, and file offset.
// This enables stage-specific tensor loading for distributed pipeline execution.
//
// Trust boundary: GGUF files are untrusted model artifacts. All sizes, offsets,
// and counts are bounds-checked before any read or allocation. Parsing never
// executes code from the file.
//
// Security: CWE-190 (integer overflow), CWE-770 (resource exhaustion via huge
// tensor declarations), CWE-125 (out-of-bounds reads), CWE-20 (input validation).
// All arithmetic uses checked builtins; all file offsets are validated against
// file size before seeking/reading.
//
// Dependencies: C++20 standard library only (<cstdio>, <cstdint>, <cstring>,
// <string>, <vector>, <map>, <filesystem>). No llama.cpp dependency at this
// layer; the adapter (llama_adapter.hpp) bridges this parser to GGML.
//
// Format reference: https://github.com/ggerganov/llama.cpp/blob/master/ggml-py/gguf.py
// GGUF magic: 0x46554747 ("GGUF") little-endian. Version: 3.
//
// ADR-003: backend-neutral. This parser is backend-agnostic; it only reads the
// container format. GGML-specific interpretation lives in the llama adapter.
// ADR-005: model identity is the SHA-256 digest of the artifact; GGUF metadata
// may contain a name but it is never used as an integrity identifier.
#pragma once

#include <cstdint>
#include <cstdio>
#include <cstring>
#include <filesystem>
#include <map>
#include <string>
#include <vector>
#include "result.hpp"

namespace p2pgpu {

// GGUF value types (from llama.cpp ggml.py).
enum class GGUFValueType : uint32_t {
  UINT8 = 0, INT8 = 1, UINT16 = 2, INT16 = 3, UINT32 = 4, INT32 = 5,
  FLOAT32 = 6, BOOL = 7, STRING = 8, ARRAY = 9, UINT64 = 10, INT64 = 11,
  FLOAT64 = 12,
};

// GGUF tensor data types (from llama.cpp ggml.h).
enum class GGUFType : uint32_t {
  F32 = 0, F16 = 1, Q4_0 = 2, Q4_1 = 3, Q5_0 = 4, Q5_1 = 5, Q8_0 = 6,
  Q8_1 = 7, Q2_K = 8, Q3_K_S = 9, Q3_K_M = 10, Q3_K_L = 11, Q4_K_S = 12,
  Q4_K_M = 13, Q6_K = 14, Q8_K = 15, I8 = 16, I16 = 17, I32 = 18,
};

struct GGUFTensorInfo {
  std::string name;
  GGUFType type = GGUFType::F32;
  uint32_t dim_count = 0;
  std::vector<uint32_t> dims;        // up to 4 dims (GGUF tensors max rank 4)
  uint64_t offset = 0;               // byte offset into file for tensor data
  uint64_t byte_size = 0;            // total byte size of tensor data
};

// Parsed GGUF metadata key-value pairs.
struct GGUFMetadata {
  std::string architecture;          // e.g. "llama"
  uint32_t layer_count = 0;          // from "llama.block_count" or general
  std::string name;                  // human-readable (metadata only, not identity)
  std::string quantization;          // e.g. "Q4_K_M"
  uint32_t context_length = 0;
  uint64_t embedding_length = 0;
  uint64_t feed_forward_length = 0;
  // Raw key-value store for extensibility.
  std::map<std::string, std::string> kv;
};

// Opened GGUF file handle. Not copyable; owns a FILE*.
class GGUFFile {
 public:
  GGUFFile() = default;
  ~GGUFFile();

  GGUFFile(const GGUFFile&) = delete;
  GGUFFile& operator=(const GGUFFile&) = delete;
  GGUFFile(GGUFFile&&) = default;
  GGUFFile& operator=(GGUFFile&&) = default;

  // Open and validate the GGUF header. Returns error if not a valid GGUF v3 file.
  static Result<GGUFFile> open(const std::filesystem::path& path);

  // Parse all metadata and tensor descriptors. Call after open().
  Result<void> parse();

  const GGUFMetadata& metadata() const { return meta_; }
  const std::vector<GGUFTensorInfo>& tensors() const { return tensors_; }
  uint64_t data_offset() const { return data_offset_; }  // byte offset where tensor data begins
  FILE* file() const { return file_; }

  // Find a tensor by name.
  const GGUFTensorInfo* find_tensor(const std::string& name) const;

  // Read raw bytes for a tensor into a pre-allocated buffer. Bounds-checked.
  Result<std::vector<uint8_t>> read_tensor(const GGUFTensorInfo& t) const;

 private:
  GGUFFile(FILE* f, std::filesystem::path p) : file_(f), path_(std::move(p)) {}

  Result<uint32_t> read_u32();
  Result<uint64_t> read_u64();
  Result<float> read_f32();
  Result<double> read_f64();
  Result<bool> read_bool();
  Result<std::string> read_string();
  Result<GGUFValueType> read_value_type();
  Result<void> read_array_header(uint32_t& count, GGUFValueType& etype);
  Result<void> read_kv();
  Result<void> read_tensor_infos();

  FILE* file_ = nullptr;
  std::filesystem::path path_;
  uint64_t file_size_ = 0;
  uint64_t data_offset_ = 0;  // offset of first tensor data after header + metadata + tensor infos
  GGUFMetadata meta_;
  std::vector<GGUFTensorInfo> tensors_;
};

// Compute total byte size of a tensor from its type and dims (overflow-checked).
Result<uint64_t> gguf_tensor_byte_size(GGUFType type, const std::vector<uint32_t>& dims);

// Element size in bytes for a GGUF type.
Result<uint32_t> gguf_type_element_size(GGUFType type);

}  // namespace p2pgpu
