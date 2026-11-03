# Feature: real GGUF inference (llama.cpp)

## Overview
`GgufInferenceEngine` (`runtime/include/p2pgpu/gguf_inference.hpp`) loads a GGUF model through llama.cpp and
produces greedy completions. It is distinct from the deterministic `CpuBackend` reference (unchanged) and from
`LlamaBackend` (stage API, still an error stub). It runs whole models only; pipeline-stage splitting is not provided.

## How it works
`load()`: validate config -> bounds-checked GGUF parse (`gguf.cpp`) -> optional SHA-256 pin -> `check_backend_request`
(built? device present?) -> llama model/context creation restricted to the chosen ggml device (GPU: all layers
offloaded, `devices[]` limited to that device; CPU: 0 offload) -> `complete()` tokenizes (special tokens not parsed),
decodes the prompt in batches, samples greedily until EOS or `max_new_tokens`.

## How it is secure
Model, prompt and config are untrusted. CWE-20/SI-10 pre-validation before third-party parsing; CWE-770 limits
(`max_model_bytes` 8 GiB, n_ctx 64..32768, prompt <= 1 MiB, tokens 1..4096, prompt+tokens <= n_ctx); CWE-755 no
fallback to another backend; ADR-005 digest pin; llama logs are not forwarded except the last error line.
This is not a compliance claim.

## How to use
Build with `-DP2PGPU_WITH_LLAMA=ON` (see BUILD.md). `infer_cli --list` shows built backends and enumerated devices.
`P2PGPU_TEST_MODEL=<gguf>` enables the real smoke in `test_inference` (otherwise it prints SKIPPED).

## Dependencies
llama.cpp v0.8.0 (MIT, pinned commit + tarball SHA-256, fetched only on opt-in), libsodium (existing; SHA-256).
Verified test model: Qwen2.5-0.5B-Instruct Q4_0 GGUF (Apache-2.0 per its Hugging Face card, revision
9217f5db79a29953eb74d5343926648285ec7e67, SHA-256 7671c0c304e6ce5a7fc577bcb12aba01e2c155cc2efd29b2213c95b18edaf6ed),
downloaded manually, **not committed or fetched by the build**. CVE lookup: not performed live.

## Limitations & known risks
- Only CPU was executed. CUDA/HIP/Vulkan/Metal code paths and configure checks exist but no GPU build was run (no vendor
  SDKs; Vulkan SDK/glslc absent although the host has AMD GPUs). Do not claim GPU support until a GPU build+smoke passes.
- `GGML_CPU_REPACK=OFF` workaround for a MinGW GCC 16 segfault (slower CPU Q4_0).
- Pre-validator rejects tensor types unknown to `gguf.hpp` even if llama.cpp supports them.
- Backend kind is derived from the ggml registry name ("CUDA", "ROCm" for HIP builds per the pinned `ggml-cuda.h`
  source); not confirmed on hardware.
- Support levels are compiled / enumerated / executed (see BUILD.md). For both NVIDIA CUDA and AMD ROCm only the
  configure-time checks are verified; neither has been compiled, enumerated or executed here. Tests: `gpu_option_configure`
  and `gpu_smoke_cuda` / `gpu_smoke_rocm` (`test_inference --gpu-smoke <cuda|rocm>`; exit 77 = Skipped).

## Troubleshooting
`InvalidTransition: built without llama.cpp` -> reconfigure with WITH_LLAMA. `DeviceInvalid ... not built` -> enable the
matching `P2PGPU_LLAMA_*`. `DeviceInvalid ... no device` -> driver/hardware missing. `ModelNotAllowed` -> llama.cpp
rejected the architecture/params. `ChecksumMismatch` -> wrong model or digest.
