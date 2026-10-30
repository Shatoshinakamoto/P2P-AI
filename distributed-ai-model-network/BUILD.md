# Build — distributed-ai-model-network (C++20 runtime)

**Build system:** CMake ≥ 3.24 + Ninja (or any generator). **Platforms:** Windows (MinGW-w64/MSVC, Winsock) and Linux/macOS (POSIX).
Verified on: Windows, g++ 16.2.0 (WinLibs UCRT), CMake 4.4.4, Ninja 1.13.2.

## Quick start

```powershell
cd distributed-ai-model-network
cmake -S . -B build -G Ninja -DCMAKE_BUILD_TYPE=Release
cmake --build build
ctest --test-dir build --output-on-failure
```

All dependencies are fetched by CMake from **pinned release tarballs verified by SHA-256**
(no git clone, no network at runtime):

| Dependency | Version | Purpose | Notes |
|---|---|---|---|
| zstd | 1.5.7 | prompt/file compression (high ratio) | static |
| lz4 | 1.10.0 | low-latency compression | static |
| libsodium (via libsodium-cmake) | 1.0.20 | Ed25519 plan/registration signatures, SHA-256, CSPRNG | static, hash-pinned |
| OpenSSL | optional (≥ 3.0) | mTLS transport (`mtls_transport.cpp`) | built only if `find_package(OpenSSL)` succeeds |
| Python 3 | optional | `interop_python` ctest | stdlib only |

## Targets

| Target | Description |
|---|---|
| `p2pgpu_runtime` | static library with all runtime sources |
| `test_runtime` | v0.1 unit suite (framing, plans, planner, session, compression, ed25519, prompt verifier) |
| `test_integration` | GGUF v3 parse/fuzz, GGUF-driven 2-stage CPU pipeline, checkpoint recovery, handshake, adaptive compression, TCP loopback, metrics |
| `smoke` | in-process 80-layer 2-stage planner + pipeline demo |
| `interop_tool` | emits/checks canonical frames for the Python reference (`tools/interop_test.py`) |

## Build flags and security hardening

`-Wall -Wextra -Wpedantic -Werror -fstack-protector-strong`; on non-Windows additionally `-D_FORTIFY_SOURCE=2` and `-Wl,-z,relro,-z,now`.
Options: `-DCMAKE_BUILD_TYPE=Debug|Release`. Sanitizers: add `-DCMAKE_CXX_FLAGS="-fsanitize=address,undefined"` on Linux.

## Test commands

```powershell
ctest --test-dir build --output-on-failure      # all 4 suites
.\build\test_runtime.exe ; .\build\test_integration.exe ; .\build\smoke.exe
```

Exit code 0 = pass. See `docs/TEST_RESULTS.md` for recorded results.

## Troubleshooting

- *Process exits with 0xC0000135 on Windows:* the MinGW runtime DLLs are not on `PATH`; refresh the shell `PATH`.
- *FetchContent fails with `fork`/`child_copy` errors:* do not use `GIT_REPOSITORY` in MSYS builds; this project uses tarball URLs for that reason.
- *mTLS not built:* install OpenSSL development files and re-run CMake; the unit suite does not cover `mtls_transport.cpp` (see docs/THREAT-MODEL.md, "unverified").
- The legacy `Makefile` targets Linux g++ ≥ 12 with system libsodium/zstd/lz4 and is kept for reference only; CMake is authoritative.

## Verify dependencies (CVE check)

No live CVE-database lookup was performed by the authors of this change. Run before release:

```bash
osv-scanner --lockfile=CMakeLists.txt   # or: trivy fs . ; grype dir:.
```
