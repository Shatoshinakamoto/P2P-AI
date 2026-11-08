// fuzz_harness.hpp -- shared declarations for the runtime's fuzz targets (runtime/fuzz/fuzz_*.cpp).
//
// Purpose: every decoder that reads bytes from a peer, a model file or an operator file gets one fuzz target.
//   Each target defines:
//     * LLVMFuzzerTestOneInput: the libFuzzer entry point. It must never crash, hang, leak or trip a
//       sanitizer, whatever the input, and it checks the decoder's own invariants (for example "a decoded
//       plan re-encodes to the same bytes");
//     * p2pgpu_fuzz_seeds(): valid inputs, built with the real encoders, used as the starting corpus and by
//       the regression replay that runs in every ctest build.
//   Two ways to run the same target:
//     * regression (any compiler, always built, ctest `fuzz_*`): fuzz_replay_main.cpp feeds the seeds, every
//       truncation and single-bit flip of them, and a fixed number of deterministic random mutations;
//     * coverage-guided (Clang, -DP2PGPU_FUZZ=ON): libFuzzer with AddressSanitizer and UBSan.
//   See distributed-ai-model-network/docs/features/fuzzing.md.
// Inputs / trust boundary: the fuzz input stands for attacker-controlled bytes (network frames, plan files,
//   GGUF files, compressed payloads, trust files, command lines).
// Security: CWE-20, CWE-125/787 (out-of-bounds read/write), CWE-190 (integer overflow), CWE-400/770/789
//   (allocation driven by untrusted lengths), CWE-409 (decompression bomb), CWE-347 (non-canonical plans).
//   NIST SSDF PW.8 (test executable code), SP 800-53 SI-10, SA-11(8) (dynamic code analysis).
// Dependencies: the p2pgpu_runtime library only.
#pragma once
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <vector>

// The libFuzzer entry point each target defines (C linkage, the name libFuzzer looks for).
extern "C" int LLVMFuzzerTestOneInput(const uint8_t* data, size_t size);

// Valid inputs for this target, built with the runtime's own encoders.
std::vector<std::vector<uint8_t>> p2pgpu_fuzz_seeds();

// Invariant check for fuzz targets: print the failed condition and abort, so both libFuzzer and the regression
// replay report it as a crash with the input that caused it. Never compiled out (unlike assert under NDEBUG).
#define FUZZ_CHECK(cond)                                                                    \
  do {                                                                                      \
    if (!(cond)) {                                                                          \
      std::fprintf(stderr, "FUZZ_CHECK failed: %s (%s:%d)\n", #cond, __FILE__, __LINE__);   \
      std::abort();                                                                         \
    }                                                                                       \
  } while (0)
