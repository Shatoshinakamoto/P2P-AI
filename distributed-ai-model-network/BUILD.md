# Build Instructions — Project A (distributed-ai-model-network)

**Language:** C++20 (header-only runtime)
**Build system:** GNU Make + g++ >= 12
**Target:** Linux + NVIDIA CUDA (ADR-009)

---

## Prerequisites

| Tool | Version | Purpose |
|------|---------|---------|
| g++ | >= 12 | C++20 compiler |
| make | >= 4.0 | Build automation |
| libsodium | >= 1.0.18 | Ed25519 signatures (production) |
| OpenSSL | >= 3.0 | mTLS transport (production) |
| libzstd | >= 1.4.0 | zstd compression (optional production) |
| liblz4 | >= 1.9 | lz4 compression (optional production) |
| (optional) clang-tidy | — | Static analysis |
| (optional) valgrind / ASan | — | Memory error detection |

> **Note:** `g++`/`make` are not installed on this authoring machine. All C++ code is
> written and reviewable but has not been compiled here.

---

## Build

```bash
cd distributed-ai-model-network

# Build everything (test + smoke)
make all

# Build only the test binary
make test_runtime

# Build only the smoke demo
make smoke
```

### Makefile Targets

| Target | Description |
|--------|-------------|
| `all` | Build `test_runtime` and `smoke` |
| `test_runtime` | Build unit + security test binary |
| `smoke` | Build in-process 2-stage pipeline smoke demo |
| `test` | Build and run `test_runtime` |
| `smoke` | Build and run `smoke` |
| `clean` | Remove `build/` directory |

---

## Test

```bash
# Run the full 66-check test suite
make test

# Run the smoke demo
make smoke
```

### Expected Results (v0.1.0)

```
PASS: 66 checks passed, 0 failed
```

```
stage0=0..39 peer=peer-a
stage1=40..79 peer=peer-b
PASS: two-stage pipeline output == single-backend output
```

### Test Coverage

| Test | What it verifies |
|------|-----------------|
| `test_framing` | Frame encode/decode, magic, version, CRC, truncation, payload cap, sequence replay/gap |
| `test_tensor` | Tensor descriptor validation, overflow checks, dtype validation, size caps |
| `test_plan_authorization` | Plan structure, trusted gateways, TTL, expiry, signature, digest allowlist, device assignment, replay cache |
| `test_planner` | Capacity-aware partitioning, latency limits, heterogeneous devices |
| `test_session_and_pipeline` | Session state machine, 2-stage pipeline == single backend, cancel, fail-safe |
| `test_credit_window` | Credit consume/grant/cap/exhaust (TCP channel) |
| `test_channel_send_round_trip` | Frame encode → mock transport → field verification |
| `test_channel_recv_round_trip` | Frame decode from mock transport → activation round-trip |
| `test_compression_none` | NoCompression passthrough round-trip |
| `test_compression_zstd_when_available` | zstd compression/decompression (if libzstd linked) |
| `test_compression_bomb_protection` | Decompression bomb rejected (CWE-409) |
| `test_compression_savings` | Bandwidth savings calculation |
| `test_cluster_planner_basic` | 3-way tier + apex cluster planning |
| `test_cluster_planner_insufficient_capacity` | Model too big for clusters → error |
| `test_ed25519_verifier_unknown_signer` | Unknown signer rejected (fail-closed) |
| `test_ed25519_verifier_bad_signature_length` | Wrong sig length rejected |
| `test_ed25519_verifier_invalid_key_hex` | Invalid key hex rejected |
| `test_prompt_verifier_consistent` | Valid response passes verification |
| `test_prompt_verifier_empty_response` | Empty response rejected |
| `test_prompt_verifier_chain` | Multi-tier chain verification |

---

## Hardened Compiler Flags

Per CLAUDE.md Section 3 (memory & language safety):

```
CXXFLAGS := -std=c++20 -O2 -Wall -Wextra -Wpedantic -Werror
            -fstack-protector-strong -D_FORTIFY_SOURCE=3 -fPIE
            -Iruntime/include
LDFLAGS  := -pie -Wl,-z,relro,-z,now
```

- `-Werror`: Warnings are treated as errors
- `-fstack-protector-strong`: Stack buffer overflow protection
- `-D_FORTIFY_SOURCE=3`: Buffer overflow detection
- `-fPIE` / `-pie`: Position-independent executable
- `-Wl,-z,relro,-z,now`: Full RELRO, immediate binding

### Production Crypto/Compression Flags

To enable production cryptography and compression, uncomment these lines in the
Makefile:

```
CXXFLAGS += -DHAVE_SODIUM -DHAVE_OPENSSL -DHAVE_ZSTD -DHAVE_LZ4
LDFLAGS  += -lsodium -lssl -lcrypto -lzstd -llz4
```

| Library | Purpose | Required For |
|---------|---------|-------------|
| libsodium | Ed25519 signature verification | `ed25519_verifier.cpp` |
| OpenSSL | TLS 1.3 mTLS transport | `mtls_transport.cpp` |
| libzstd | zstd compression | `compression.cpp` (with `HAVE_ZSTD`) |
| liblz4 | lz4 compression | `compression.cpp` (with `HAVE_LZ4`) |

### Production Build Example

```bash
# Install libraries (Ubuntu/Debian)
sudo apt-get install libsodium-dev libssl-dev libzstd-dev liblz4-dev

# Edit Makefile to uncomment the library flags, then build
make all
make test
make smoke
```

---

## Source Files

| File | Purpose |
|------|---------|
| `runtime/include/p2pgpu/result.hpp` | Result<> / Status explicit error handling |
| `runtime/include/p2pgpu/bytes.hpp` | Deterministic big-endian serialization |
| `runtime/include/p2pgpu/tensor_descriptor.hpp` | Overflow-checked tensor sizes |
| `runtime/include/p2pgpu/activation.hpp` | Activation tensor wire encoding |
| `runtime/include/p2pgpu/framing.hpp` | 32-byte frame header, CRC32, sequence replay guard |
| `runtime/include/p2pgpu/execution_plan.hpp` | Signed plan + worker authorization |
| `runtime/include/p2pgpu/signature.hpp` | Signature verifier interface (fail-closed) |
| `runtime/include/p2pgpu/execution_session.hpp` | Session state machine |
| `runtime/include/p2pgpu/compute_backend.hpp` | Backend abstraction + CPU reference |
| `runtime/include/p2pgpu/pipeline_planner.hpp` | Capacity- and latency-aware layer partitioning |
| `runtime/include/p2pgpu/stage_runner.hpp` | Pipeline stage: frame → validate → forward → frame |
| `runtime/include/p2pgpu/gguf.hpp` | GGUF v3 parser declarations |
| `runtime/include/p2pgpu/llama_adapter.hpp` | llama.cpp/GGML backend adapter declarations |
| `runtime/include/p2pgpu/tcp_channel.hpp` | TCP data channel declarations |
| `runtime/include/p2pgpu/cluster_planner.hpp` | 3-way tiers + apex cluster planning |
| `runtime/include/p2pgpu/compression.hpp` | Compression engine declarations |
| `runtime/include/p2pgpu/prompt_verifier.hpp` | Prompt vs response verification |
| `runtime/include/p2pgpu/ed25519_verifier.hpp` | Ed25519 signature verifier declarations |
| `runtime/include/p2pgpu/mtls_transport.hpp` | mTLS transport declarations |
| `runtime/src/gguf.cpp` | GGUF parser implementation |
| `runtime/src/llama_adapter.cpp` | Llama adapter implementation |
| `runtime/src/tcp_channel.cpp` | TCP channel implementation |
| `runtime/src/cluster_planner.cpp` | Cluster planner implementation |
| `runtime/src/prompt_verifier.cpp` | Prompt verifier implementation |
| `runtime/src/compression.cpp` | Compression engine implementation |
| `runtime/src/ed25519_verifier.cpp` | Ed25519 signature verifier implementation |
| `runtime/src/mtls_transport.cpp` | mTLS transport implementation |
| `runtime/src/smoke_main.cpp` | In-process 2-stage pipeline smoke demo |
| `runtime/tests/test_runtime.cpp` | 66+ check unit + security test suite |

---

## Adding a New Source File

If you add a new `.cpp` file under `runtime/src/`, update the Makefile:

```makefile
$(BUILD)/test_runtime: runtime/tests/test_runtime.cpp runtime/src/your_new.cpp $(wildcard runtime/include/p2pgpu/*.hpp)
	@mkdir -p $(BUILD) && $(CXX) $(CXXFLAGS) $^ -o $@ $(LDFLAGS)
```

---

## Verifying with Sanitizers

```bash
# Build with AddressSanitizer + UndefinedBehaviorSanitizer
g++ -std=c++20 -O1 -g -fsanitize=address,undefined \
    -fno-omit-frame-pointer \
    -I runtime/include \
    runtime/tests/test_runtime.cpp runtime/src/*.cpp \
    -o build/test_runtime_asan

./build/test_runtime_asan
```

---

## Troubleshooting

| Issue | Cause | Fix |
|-------|-------|-----|
| `g++: command not found` | g++ not installed | `sudo apt install g++` (Ubuntu/Debian) |
| `make: command not found` | make not installed | `sudo apt install make` |
| Compilation error in `gguf.cpp` | Missing `<cstdio>` or `<cstring>` | Check includes at top of file |
| Test fails on `SequenceReplay` | Test isolation issue | Each test uses fresh `SequenceGuard` |
