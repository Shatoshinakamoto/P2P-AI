// fuzz_gguf.cpp -- fuzz target for the GGUF model file parser (gguf.hpp GGUFFile::open, parse, read_tensor).
//
// Purpose: model files come from outside (downloads, peers, operators) and the runtime parses their header
//   before it hands anything to llama.cpp, so the parser must be safe for any file. The parser reads from a
//   FILE*, so each input is written to one private temporary file and parsed from there.
// Invariants checked:
//   * no crash, sanitizer report, or allocation that is large compared with the file, for any input;
//   * every tensor the parser accepts lies inside the file (offset + size <= file size) and can be read back
//     with exactly byte_size bytes; at most 4 tensors are read per input to keep runs fast.
// Inputs / trust boundary: the fuzz input stands for an untrusted GGUF file. The temporary file is created
//   with mkstemp (POSIX, owner-only, unpredictable name, CWE-377) and removed at exit.
// Security: CWE-20, CWE-125, CWE-190, CWE-400, CWE-770, CWE-789. See fuzz_harness.hpp.
// Dependencies: p2pgpu_runtime (gguf.hpp), C++17 filesystem.
#include <cstring>
#include <filesystem>
#include <fstream>
#include <random>
#include <string>

#include "fuzz_harness.hpp"
#include "p2pgpu/gguf.hpp"

#if !defined(_WIN32)
#include <unistd.h>
#endif

using namespace p2pgpu;

namespace {

// One private scratch file per process, removed at exit.
struct Scratch {
  std::filesystem::path path;
  Scratch() {
#if !defined(_WIN32)
    std::string tmpl = (std::filesystem::temp_directory_path() / "p2pgpu-fuzz-gguf-XXXXXX").string();
    std::vector<char> buf(tmpl.begin(), tmpl.end());
    buf.push_back('\0');
    const int fd = ::mkstemp(buf.data());  // SECURITY: 0600, unpredictable name (CWE-377)
    if (fd < 0) std::abort();
    ::close(fd);
    path = buf.data();
#else
    std::random_device rd;
    path = std::filesystem::temp_directory_path() / ("p2pgpu-fuzz-gguf-" + std::to_string(rd()) + std::to_string(rd()));
#endif
  }
  ~Scratch() {
    std::error_code ec;
    std::filesystem::remove(path, ec);
  }
};

Scratch& scratch() {
  static Scratch s;
  return s;
}

// Little-endian writers for the GGUF seed builder.
void le32(std::vector<uint8_t>& o, uint32_t v) {
  for (int i = 0; i < 4; ++i) o.push_back(static_cast<uint8_t>(v >> (8 * i)));
}
void le64(std::vector<uint8_t>& o, uint64_t v) {
  for (int i = 0; i < 8; ++i) o.push_back(static_cast<uint8_t>(v >> (8 * i)));
}
void gstr(std::vector<uint8_t>& o, const std::string& s) {
  le64(o, s.size());
  o.insert(o.end(), s.begin(), s.end());
}

}  // namespace

extern "C" int LLVMFuzzerTestOneInput(const uint8_t* data, size_t size) {
  if (size > (1u << 20)) return 0;
  const auto& path = scratch().path;
  {
    std::ofstream f(path, std::ios::binary | std::ios::trunc);
    f.write(reinterpret_cast<const char*>(data), static_cast<std::streamsize>(size));
    if (!f) std::abort();
  }
  auto g = GGUFFile::open(path);
  if (!g.ok()) return 0;
  if (!g.value().parse().ok()) return 0;
  const auto& ts = g.value().tensors();
  size_t read = 0;
  for (const auto& t : ts) {
    FUZZ_CHECK(t.offset <= UINT64_MAX - g.value().data_offset());
    const uint64_t start = g.value().data_offset() + t.offset;
    FUZZ_CHECK(start <= size && t.byte_size <= size - start);  // inside the file
    if (read++ < 4) {
      auto bytes = g.value().read_tensor(t);
      FUZZ_CHECK(bytes.ok() && bytes.value().size() == t.byte_size);
    }
  }
  return 0;
}

std::vector<std::vector<uint8_t>> p2pgpu_fuzz_seeds() {
  // Minimal GGUF v3 files built field by field: header, metadata, tensor infos, aligned data.
  auto build = [](bool with_tensors, uint64_t alignment) {
    std::vector<uint8_t> o;
    le32(o, 0x46554747);  // "GGUF"
    le32(o, 3);
    le64(o, with_tensors ? 2 : 0);  // tensor count
    le64(o, alignment ? 4 : 3);     // metadata count
    gstr(o, "general.architecture");
    le32(o, 8);  // STRING
    gstr(o, "qwen2");
    gstr(o, "qwen2.block_count");
    le32(o, 4);  // UINT32
    le32(o, 2);
    gstr(o, "tokenizer.ggml.tokens");
    le32(o, 9);  // ARRAY
    le32(o, 8);  // of STRING
    le64(o, 3);
    gstr(o, "a");
    gstr(o, "bc");
    gstr(o, "<eos>");
    if (alignment) {
      gstr(o, "general.alignment");
      le32(o, 4);  // UINT32
      le32(o, static_cast<uint32_t>(alignment));
    }
    const uint64_t align = alignment ? alignment : 32;
    if (with_tensors) {
      gstr(o, "token_embd.weight");
      le32(o, 2);  // dims
      le64(o, 4);
      le64(o, 2);
      le32(o, 0);  // F32: 4 * 2 * 4 = 32 bytes
      le64(o, 0);
      gstr(o, "blk.0.attn_q.weight");
      le32(o, 1);
      le64(o, 32);
      le32(o, 8);  // Q8_0: one 34-byte block of 32
      le64(o, (32 + align - 1) / align * align);
    }
    while (o.size() % align) o.push_back(0);
    if (with_tensors) {
      for (int i = 0; i < 32; ++i) o.push_back(static_cast<uint8_t>(i));
      while (o.size() % align) o.push_back(0);
      for (int i = 0; i < 34; ++i) o.push_back(static_cast<uint8_t>(0x40 + i));
    }
    return o;
  };
  return {build(true, 0), build(false, 0), build(true, 64)};
}
