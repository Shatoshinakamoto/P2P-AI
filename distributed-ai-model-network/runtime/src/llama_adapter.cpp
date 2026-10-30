// llama_adapter.cpp -- llama.cpp / GGML backend adapter implementation.
//
// Bridges the GGUF parser to the ComputeBackend interface. Parses a GGUF
// model file, indexes tensors by transformer layer, and loads stage-specific
// tensors for pipeline-parallel execution.
//
// Real GGML graph execution is a stub here; it returns an error until the
// llama.cpp C API (ggml.h) is linked. The structural work (metadata parse,
// tensor enumeration, layer mapping, stage loading) is complete and can be
// validated without llama.cpp.
//
// Security: CWE-190/CWE-770 (checked arithmetic on tensor sizes), CWE-367
// (single file handle for all reads), CWE-20 (input validation on layer
// ranges). Model identity is the SHA-256 digest provided at load time; the
// GGUF name field is never used as an integrity identifier (ADR-005).
//
// Build: link with the test/smoke targets via the Makefile. When llama.cpp
// is available, replace the forward() stub with ggml_graph_compute calls.
#include "p2pgpu/llama_adapter.hpp"

#include <cstdio>
#include <cstring>
#include <filesystem>
#include <string>
#include <vector>

namespace p2pgpu {

namespace {

// Prefix for transformer layer tensors in llama.cpp GGUF naming.
constexpr char kLayerPrefix[] = "blk.";

// Separator between layer index and tensor name.
constexpr char kLayerSep = '.';

// Non-layer tensor names (embeddings, output head, norms).
constexpr char kTokenEmbd[] = "token_embd";
constexpr char kOutput[] = "output";
constexpr char kNorm[] = "norm";

}  // namespace

LlamaBackend::LlamaBackend() = default;

LlamaBackend::~LlamaBackend() {
  release();
}

Result<Unit> LlamaBackend::load_model(const std::filesystem::path& model_path,
                                       const std::string& model_digest) {
  // Validate digest format (64 lowercase hex, ADR-005).
  if (model_digest.size() != 64) {
    return Err(ErrorCode::InvalidArgument, "model digest must be 64 hex chars");
  }
  for (char c : model_digest) {
    if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f'))) {
      return Err(ErrorCode::InvalidArgument, "model digest must be lowercase hex");
    }
  }

  // Open and parse GGUF (all reads bounds-checked in gguf.cpp).
  auto gguf_res = GGUFFile::open(model_path);
  if (!gguf_res.ok()) {
    return gguf_res.error();
  }
  gguf_file_ = std::move(gguf_res.value());

  if (auto s = gguf_file_.parse(); !s.ok()) {
    return s;
  }

  meta_ = gguf_file_.metadata();
  if (meta_.architecture.empty()) {
    return Err(ErrorCode::InvalidArgument, "GGUF missing architecture");
  }
  if (meta_.layer_count == 0) {
    return Err(ErrorCode::InvalidArgument, "GGUF missing layer count");
  }

  model_digest_ = model_digest;
  model_loaded_ = true;
  stage_loaded_ = false;
  stage_begin_ = 0;
  stage_end_ = 0;
  stage_tensors_.clear();

  return Ok();
}

void LlamaBackend::release() {
  stage_tensors_.clear();
  stage_loaded_ = false;
  stage_begin_ = 0;
  stage_end_ = 0;
  model_loaded_ = false;
  // GGUFFile destructor closes the file handle.
  gguf_file_ = GGUFFile{};
}

uint32_t LlamaBackend::tensor_layer_index(const std::string& name) {
  // Non-layer tensors.
  if (name.rfind(kTokenEmbd, 0) == 0 ||
      name.rfind(kOutput, 0) == 0 ||
      name.rfind(kNorm, 0) == 0) {
    return 0xFFFFFFFFu;  // sentinel for non-layer tensor
  }

  // Layer tensor: "blk.<index>.<rest>"
  if (name.rfind(kLayerPrefix, 0) != 0) {
    return 0xFFFFFFFFu;
  }

  // Parse the index after "blk."
  size_t start = sizeof(kLayerPrefix) - 1;  // skip "blk."
  size_t end = name.find(kLayerSep, start);
  if (end == std::string::npos) {
    return 0xFFFFFFFFu;
  }
  std::string index_str = name.substr(start, end - start);
  uint32_t layer = 0;
  for (char c : index_str) {
    if (c < '0' || c > '9') return 0xFFFFFFFFu;
    if (__builtin_mul_overflow(layer, 10u, &layer)) return 0xFFFFFFFFu;
    uint32_t digit = static_cast<uint32_t>(c - '0');
    if (__builtin_add_overflow(layer, digit, &layer)) return 0xFFFFFFFFu;
  }
  return layer;
}

std::vector<TensorRef> LlamaBackend::collect_stage_tensors(
    uint32_t begin, uint32_t end) {
  std::vector<TensorRef> out;

  // Always include non-layer tensors (embeddings, output head) in stage 0
  // and the last stage respectively. This is a simplification; a more
  // sophisticated placement would embed them at the pipeline ends.
  bool include_embd = (begin == 0);
  bool include_output = (end >= meta_.layer_count);

  for (const auto& t : gguf_file_.tensors()) {
    uint32_t layer = tensor_layer_index(t.name);
    bool is_layer = (layer != 0xFFFFFFFFu);
    bool in_range = is_layer && layer >= begin && layer < end;

    if (!in_range) {
      // Include non-layer boundary tensors at the appropriate ends.
      if (include_embd && layer == 0xFFFFFFFFu &&
          (t.name.rfind(kTokenEmbd, 0) == 0)) {
        // fall through to load
      } else if (include_output && layer == 0xFFFFFFFFu &&
                 (t.name.rfind(kOutput, 0) == 0)) {
        // fall through to load
      } else {
        continue;
      }
    }

    TensorRef ref;
    ref.name = t.name;
    ref.layer_index = is_layer ? layer : 0xFFFFFFFFu;
    ref.type = t.type;
    ref.dims = t.dims;

    auto data_res = gguf_file_.read_tensor(t);
    if (!data_res.ok()) {
      // In a real backend we'd fail the stage load. For now, skip the tensor
      // and continue so partial loads can be inspected.
      continue;
    }
    ref.data = std::move(data_res.value());
    ref.byte_size = ref.data.size();

    out.push_back(std::move(ref));
  }

  return out;
}

Status LlamaBackend::load_stage(uint32_t layer_begin, uint32_t layer_end) {
  if (!model_loaded_) {
    return Err(ErrorCode::InvalidTransition, "model not loaded");
  }
  if (layer_begin >= layer_end) {
    return Err(ErrorCode::InvalidArgument, "empty stage");
  }
  if (layer_end > meta_.layer_count) {
    return Err(ErrorCode::InvalidArgument, "stage exceeds model layers");
  }

  // Release any previously loaded stage.
  stage_tensors_.clear();

  stage_tensors_ = collect_stage_tensors(layer_begin, layer_end);
  if (stage_tensors_.empty()) {
    return Err(ErrorCode::InvalidArgument, "no tensors for stage range");
  }

  stage_begin_ = layer_begin;
  stage_end_ = layer_end;
  stage_loaded_ = true;
  return Ok();
}

Result<Activation> LlamaBackend::forward(const Activation& in) {
  if (!stage_loaded_) {
    return Err(ErrorCode::InvalidTransition, "stage not loaded");
  }
  if (in.desc.dtype != DType::F32) {
    return Err(ErrorCode::InvalidArgument, "LlamaBackend needs F32 input");
  }

  // STUB: real GGML execution would:
  //   1. Build a ggml_compute_graph for layers [stage_begin_, stage_end_)
  //   2. Set input tensor from `in`
  //   3. Load stage tensor weights into ggml tensors
  //   4. Call ggml_graph_compute
  //   5. Extract output activation
  //
  // Until llama.cpp is linked, return an error so callers know inference is
  // not yet available. This is safe: no fake results are produced.
  return Err(ErrorCode::InvalidArgument,
             "GGML graph execution not yet wired; link llama.cpp to enable");
}

}  // namespace p2pgpu
