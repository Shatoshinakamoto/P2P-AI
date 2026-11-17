// test_inference.cpp -- boundary/selection tests for the real GGUF inference adapter + gated real-model smoke.
// Runs with or without llama.cpp. Synthetic GGUF files exercise the pre-flight validator and error paths.
// GPU devices in check_backend_request tests are INJECTED MOCKS: they prove decision logic, not GPU execution.
// Real smoke: set P2PGPU_TEST_MODEL=<path.gguf> (needs -DP2PGPU_WITH_LLAMA=ON), optional P2PGPU_TEST_BACKEND
// (default cpu) and P2PGPU_TEST_MODEL_SHA256. Without it the smoke is reported SKIPPED (not passed).
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <filesystem>
#include <fstream>
#include "p2pgpu/gguf_inference.hpp"
#include "p2pgpu/backend_registry.hpp"

using namespace p2pgpu;
namespace fs = std::filesystem;

static int g_fail = 0, g_pass = 0;
#define CHECK(c) do { if (c) ++g_pass; else { ++g_fail; std::printf("FAIL %s:%d  %s\n", __FILE__, __LINE__, #c); } } while (0)

using Bytes = std::vector<uint8_t>;
static void u32(Bytes& b, uint32_t v) { for (int i = 0; i < 4; ++i) b.push_back(uint8_t(v >> (8 * i))); }
static void u64(Bytes& b, uint64_t v) { for (int i = 0; i < 8; ++i) b.push_back(uint8_t(v >> (8 * i))); }
static void str(Bytes& b, const std::string& s) { u64(b, s.size()); b.insert(b.end(), s.begin(), s.end()); }

// Builds a tiny structurally valid GGUF v3 (not a runnable model).
static Bytes make_gguf(bool with_arch, uint32_t tensor_type, bool with_tensor = true, uint32_t version = 3) {
  Bytes b = {'G', 'G', 'U', 'F'};
  u32(b, version);
  u64(b, with_tensor ? 1 : 0);
  u64(b, with_arch ? 1 : 0);
  if (with_arch) { str(b, "general.architecture"); u32(b, 8); str(b, "llama"); }
  if (with_tensor) {
    str(b, "token_embd.weight"); u32(b, 1); u64(b, 4); u32(b, tensor_type); u64(b, 0);
  }
  while (b.size() % 32) b.push_back(0);
  if (with_tensor) for (int i = 0; i < 16; ++i) b.push_back(0);
  return b;
}

static fs::path tmp(const char* name) { return fs::temp_directory_path() / (std::string("p2pgpu_inf_") + name); }
static fs::path write(const char* name, const Bytes& b) {
  auto p = tmp(name);
  std::ofstream f(p, std::ios::binary);
  f.write(reinterpret_cast<const char*>(b.data()), static_cast<std::streamsize>(b.size()));
  return p;
}

static bool err_is(const Status& s, ErrorCode c) { return !s.ok() && s.error().code == c; }

// Conditional GPU execution smoke. Exit 0 = real tokens generated on the exact requested backend; 77 = SKIPPED
// (not built / no enumerated device / no model: nothing was executed); 1 = failure. Never reports skip as pass.
static int gpu_smoke(const char* name) {
  auto p = parse_backend_preference(name);
  if (!p.ok() || p.value().size() != 1) { std::printf("FAIL bad backend %s\n", name); return 1; }
  const BackendKind k = p.value()[0];
  const LlamaBuildInfo bi = llama_build_info();
  if (!bi.built(k)) { std::printf("SKIPPED %s: backend not compiled into this binary\n", name); return 77; }
  bool have = false;
  for (const auto& d : enumerate_inference_devices()) have = have || d.kind == k;
  if (!have) { std::printf("SKIPPED %s: compiled, but no %s device enumerated (driver/hardware absent); nothing executed\n", name, name); return 77; }
  const char* model = std::getenv("P2PGPU_TEST_MODEL");
  if (!model || !*model) { std::printf("SKIPPED %s: device present but P2PGPU_TEST_MODEL not set; nothing executed\n", name); return 77; }
  InferenceConfig c; c.backend = k;
  if (const char* h = std::getenv("P2PGPU_TEST_MODEL_SHA256")) c.expected_sha256 = h;
  auto e = GgufInferenceEngine::load(model, c);
  if (!e.ok()) { std::printf("FAIL %s load: %s\n", name, e.error().detail.c_str()); return 1; }
  CompletionRequest rq; rq.prompt = "The capital of France is"; rq.max_new_tokens = 16;
  auto r1 = e.value()->complete(rq), r2 = e.value()->complete(rq);
  if (!r1.ok() || !r2.ok() || r1.value().generated_tokens == 0 || r1.value().text != r2.value().text ||
      r1.value().backend != backend_kind_name(k)) { std::printf("FAIL %s completion\n", name); return 1; }
  std::printf("EXECUTED backend=%s device=%s generated=%u text=[%s]\n", r1.value().backend.c_str(),
              r1.value().device.c_str(), r1.value().generated_tokens, r1.value().text.c_str());
  return 0;
}

int main(int argc, char** argv) {
  if (argc == 3 && std::strcmp(argv[1], "--gpu-smoke") == 0) return gpu_smoke(argv[2]);
  InferenceConfig cfg;
  const LlamaBuildInfo real = llama_build_info();
  std::printf("llama enabled=%d version=%s\n", real.llama_enabled, real.version.c_str());

  // --- pure backend request decisions (injected inventory) ---
  LlamaBuildInfo off;  // built without llama
  CHECK(err_is(check_backend_request(off, {}, BackendKind::kCpu), ErrorCode::InvalidTransition));
  LlamaBuildInfo cpu_only; cpu_only.llama_enabled = true; cpu_only.cpu = true;
  CHECK(check_backend_request(cpu_only, {}, BackendKind::kCpu).ok());
  for (auto k : {BackendKind::kCuda, BackendKind::kRocm, BackendKind::kVulkan, BackendKind::kMetal}) {
    auto s = check_backend_request(cpu_only, {{k, "mock"}}, k);  // device present but backend not built
    CHECK(err_is(s, ErrorCode::DeviceInvalid));
    CHECK(!s.ok() && s.error().detail.find("not built") != std::string::npos);
    CHECK(!s.ok() && s.error().detail.find("refusing to fall back") != std::string::npos);
  }
  LlamaBuildInfo all = cpu_only; all.cuda = all.rocm = all.vulkan = all.metal = true;
  for (auto k : {BackendKind::kCuda, BackendKind::kRocm, BackendKind::kVulkan, BackendKind::kMetal}) {
    auto s = check_backend_request(all, {}, k);  // built but no device
    CHECK(err_is(s, ErrorCode::DeviceInvalid));
    CHECK(!s.ok() && s.error().detail.find("no ") != std::string::npos);
    CHECK(check_backend_request(all, {{k, "mock"}}, k).ok());
  }
  // A Vulkan device must not satisfy a CUDA request.
  CHECK(err_is(check_backend_request(all, {{BackendKind::kVulkan, "mock"}}, BackendKind::kCuda), ErrorCode::DeviceInvalid));

  // --- pre-flight validation ---
  CHECK(err_is(validate_gguf_for_inference(tmp("missing.gguf"), cfg), ErrorCode::InvalidArgument));
  CHECK(err_is(validate_gguf_for_inference(write("text.gguf", Bytes{'h', 'e', 'l', 'l', 'o', ' ', 'w', 'o', 'r', 'l', 'd', '!', 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}), cfg), ErrorCode::BadMagic));
  CHECK(err_is(validate_gguf_for_inference(write("v2.gguf", make_gguf(true, 0, true, 2)), cfg), ErrorCode::UnsupportedVersion));
  { Bytes t = make_gguf(true, 0); t.resize(30);  // cut inside metadata
    CHECK(!validate_gguf_for_inference(write("trunc.gguf", t), cfg).ok()); }
  { Bytes t = make_gguf(true, 0); t.resize(t.size() - 8);  // tensor data cut short
    CHECK(err_is(validate_gguf_for_inference(write("trunc2.gguf", t), cfg), ErrorCode::Truncated)); }
  CHECK(err_is(validate_gguf_for_inference(write("noarch.gguf", make_gguf(false, 0)), cfg), ErrorCode::InvalidArgument));
  CHECK(err_is(validate_gguf_for_inference(write("notensor.gguf", make_gguf(true, 0, false)), cfg), ErrorCode::InvalidArgument));
  CHECK(err_is(validate_gguf_for_inference(write("badtype.gguf", make_gguf(true, 99)), cfg), ErrorCode::InvalidArgument));
  std::string arch;
  const fs::path good = write("good.gguf", make_gguf(true, 0));
  CHECK(validate_gguf_for_inference(good, cfg, &arch).ok() && arch == "llama");
  { InferenceConfig c = cfg; c.max_model_bytes = 8;
    CHECK(err_is(validate_gguf_for_inference(good, c), ErrorCode::ResourceExhausted)); }
  { InferenceConfig c = cfg; c.n_ctx = 8;
    CHECK(err_is(validate_gguf_for_inference(good, c), ErrorCode::InvalidArgument)); }
  { InferenceConfig c = cfg; c.expected_sha256 = "zz";
    CHECK(err_is(validate_gguf_for_inference(good, c), ErrorCode::InvalidArgument)); }
  { InferenceConfig c = cfg; c.expected_sha256 = std::string(64, '0');
    CHECK(err_is(validate_gguf_for_inference(good, c), ErrorCode::ChecksumMismatch)); }

  // --- load(): errors are explicit, never a silent fallback ---
  { auto r = GgufInferenceEngine::load(tmp("noarch.gguf"), cfg);
    CHECK(!r.ok() && r.error().code == ErrorCode::InvalidArgument); }
  for (auto k : {BackendKind::kCuda, BackendKind::kRocm, BackendKind::kVulkan, BackendKind::kMetal}) {
    InferenceConfig c = cfg; c.backend = k;
    auto r = GgufInferenceEngine::load(good, c);
    CHECK(!r.ok());
    if (!r.ok()) {
      // With the backend built AND a device present, the backend check passes and llama.cpp then refuses the
      // non-runnable test file (ModelNotAllowed). Seen first with Mesa's llvmpipe Vulkan device, 2026-11-17.
      bool have_dev = false;
      for (const auto& d : enumerate_inference_devices()) have_dev = have_dev || d.kind == k;
      if (real.built(k) && have_dev) CHECK(r.error().code == ErrorCode::ModelNotAllowed);
      else CHECK(r.error().code == ErrorCode::DeviceInvalid || r.error().code == ErrorCode::InvalidTransition);
      if (!real.built(k)) CHECK(r.error().detail.find("llama") != std::string::npos ||
                                 r.error().detail.find("not built") != std::string::npos);
    }
  }
  { auto r = GgufInferenceEngine::load(good, cfg);  // valid container but not a runnable model
    CHECK(!r.ok());
    if (!r.ok()) CHECK(r.error().code == (real.llama_enabled ? ErrorCode::ModelNotAllowed : ErrorCode::InvalidTransition)); }

  // --- gated real-model smoke ---
  const char* model = std::getenv("P2PGPU_TEST_MODEL");
  if (!model || !*model) {
    std::printf("SKIPPED real-model smoke (P2PGPU_TEST_MODEL not set)\n");
  } else if (!real.llama_enabled) {
    std::printf("FAIL real-model smoke requested but binary built without -DP2PGPU_WITH_LLAMA=ON\n");
    ++g_fail;
  } else {
    InferenceConfig c;
    if (const char* b = std::getenv("P2PGPU_TEST_BACKEND")) {
      auto p = parse_backend_preference(b);
      if (!p.ok() || p.value().size() != 1) { std::printf("FAIL bad P2PGPU_TEST_BACKEND\n"); return 1; }
      c.backend = p.value()[0];
    }
    if (const char* h = std::getenv("P2PGPU_TEST_MODEL_SHA256")) c.expected_sha256 = h;
    auto e = GgufInferenceEngine::load(model, c);
    if (!e.ok()) { std::printf("FAIL smoke load: %s\n", e.error().detail.c_str()); ++g_fail; }
    else {
      CompletionRequest rq; rq.prompt = "The capital of France is"; rq.max_new_tokens = 16;
      auto r1 = e.value()->complete(rq);
      auto r2 = e.value()->complete(rq);
      CHECK(r1.ok() && r2.ok());
      if (r1.ok() && r2.ok()) {
        std::printf("SMOKE backend=%s device=%s arch=%s prompt_tokens=%u generated=%u text=[%s]\n",
                    r1.value().backend.c_str(), r1.value().device.c_str(), e.value()->architecture().c_str(),
                    r1.value().prompt_tokens, r1.value().generated_tokens, r1.value().text.c_str());
        CHECK(r1.value().generated_tokens > 0 && !r1.value().text.empty());
        CHECK(r1.value().text == r2.value().text);  // greedy => deterministic
        CHECK(r1.value().backend == backend_kind_name(c.backend));
      }
      CompletionRequest bad; bad.prompt = "";
      CHECK(!e.value()->complete(bad).ok());
      CompletionRequest big; big.prompt = "x"; big.max_new_tokens = 5000;
      CHECK(!e.value()->complete(big).ok());
    }
  }

  std::error_code ec;
  for (auto n : {"missing.gguf", "text.gguf", "v2.gguf", "trunc.gguf", "trunc2.gguf", "noarch.gguf", "notensor.gguf", "badtype.gguf", "good.gguf"})
    fs::remove(tmp(n), ec);
  std::printf("%d passed, %d failed\n", g_pass, g_fail);
  return g_fail ? 1 : 0;
}
