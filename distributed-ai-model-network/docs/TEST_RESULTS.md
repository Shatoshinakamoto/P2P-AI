# GPU backend milestone (2026-11-01, Windows, MinGW g++, Ninja, no CUDA/ROCm/Vulkan SDK, no NVIDIA/ROCm GPU)
- Default build and `-DP2PGPU_WITH_LLAMA=ON` (CPU, local pinned source) build: ctest 7/7 passed, including `gpu_option_configure`.
- `test_inference --gpu-smoke cuda|rocm` on the non-GPU binary: SKIPPED, exit 77 (backend not compiled).
- NOT run: any CUDA or ROCm build, device enumeration, or GPU inference.

# Test Results — v0.2.0-dev (2026-05, Windows, g++ 16.2.0 WinLibs UCRT, CMake 4.4.4, Ninja 1.13.2, Release)

Real output of `ctest --test-dir build`:

```
1/4 Test #1: runtime_unit .....................   Passed    0.13 sec
2/4 Test #2: integration ......................   Passed    0.65 sec
3/4 Test #3: smoke_two_stage ..................   Passed    0.11 sec
4/4 Test #4: interop_python ...................   Passed    0.42 sec
100% tests passed, 0 tests failed out of 4
```

| Suite | Result | Covers |
|---|---|---|
| `test_runtime` | PASS, 137 checks | framing, tensors, plan authorization (tamper/replay/expiry), planner, cluster planner (incl. capacity-overflow regression), sessions, credit window, compression, ed25519 verifier, prompt verifier |
| `test_integration` | PASS, 248 checks | GGUF v3 parse + malicious/truncated/prefix fuzz; GGUF-weights 2-stage CPU pipeline **bit-exact** vs single stage; checkpoint → fresh runner → resume, replay rejection, tampered/mismatched checkpoint; HELLO/CHALLENGE/REGISTER incl. tamper, replay, wrong node, truncation; version negotiation; adaptive zstd/lz4/none selection, decompression-bomb cap; TCP loopback 100 kB framed round-trip; garbage-bytes rejection (fail-closed); metrics |
| `smoke` | PASS | 80-layer plan split 0..39 / 40..79, 2-stage output == single backend |
| `interop_python` | PASS | 12 message types encoded by C++ decode/re-encode identically in Python and vice versa; 5 malformed frames rejected |

## Bugs found and fixed through testing
- Cluster planner placed stages exceeding tier VRAM (capacity check missing) → regression test.
- GGUF parser was incorrect for v3 (32-bit counts/dims, wrong scalar sizes, no alignment, layer_count never set) → rewritten; found a header-offset bug during first integration run.
- `Result<void>` compile error, codec name clash, missing include, mtls syntax error, Windows portability of TCP (Winsock) → fixed.

## Not verified / honest limitations
- **mTLS (`mtls_transport.cpp`) has never been compiled or run** (no OpenSSL on the build machine). It was reviewed and patched (FAIL_IF_NO_PEER_CERT, hostname check, OpenSSL 3 API) but is UNVERIFIED.
- **llama.cpp is not integrated.** The CPU backend (`GgufCpuBackend`) runs real GGUF weights as pre-norm residual MLP blocks, not the full llama attention/KV graph; no GPU backend (NVIDIA CUDA, AMD ROCm/HIP, Vulkan, Metal are planned; `BackendKind` parsing is unit-tested); no performance claims.
- Sanitizer (ASan/UBSan) runs not performed on this platform (MinGW lacks them).
- No live CVE database lookup performed; dependencies are version- and hash-pinned.

## 2026-11-01 -- real GGUF inference (Windows, MinGW g++ 16.2, CMake 4.4.4, Ninja 1.13.2, Release)
- Clean default build: ctest 6/6 pass (runtime_unit, integration, backend_selection, gguf_inference_boundaries, smoke_two_stage, interop_python).
- Clean -DP2PGPU_WITH_LLAMA=ON build (llama.cpp v0.8.0): ctest 6/6 pass; test_inference 61 checks incl. real smoke on Qwen2.5-0.5B-Instruct Q4_0 (CPU, SHA-256 pinned): prompt 'The capital of France is' -> ' Paris, and it is the capital of Europe...' deterministic across two runs.
- Requested cuda/vulkan/rocm/metal on the CPU-only build: explicit DeviceInvalid, no fallback. CMake configure with each GPU option ON fails with explicit SDK messages (no SDKs here).
- NOT verified: any GPU execution (CUDA/HIP/Vulkan/Metal), MSVC/Linux, mTLS (no OpenSSL).


## 2026-11-01 sharded inference
Windows MinGW+Ninja: 7/7 ctest pass with llama + pinned Qwen2.5-0.5B q4_0; sharded output equals single-node baseline (12 tokens).
