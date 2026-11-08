# `fuzz_<target>` and `fuzz_<target>_libfuzzer` (C++ runtime fuzz targets)

## Purpose
Feed hostile input to the C++ runtime's decoders and check that each one keeps its promises. Six targets:

- `fuzz_plan`: execution plans.
- `fuzz_frame`: wire frames.
- `fuzz_messages`: message bodies and checkpoints.
- `fuzz_gguf`: GGUF model files.
- `fuzz_decompress`: compressed payloads.
- `fuzz_text`: `plan_b64` files, trust files, the stage binaries' command lines, the output filters and the SPIFFE ID in a peer certificate's URI SAN.

How they work, what each one checks and how they are secured: [`distributed-ai-model-network/docs/features/fuzzing.md`](../../distributed-ai-model-network/docs/features/fuzzing.md).

These are test tools. No production image or package contains them.

Source: `distributed-ai-model-network/runtime/fuzz/`. `fuzz_replay_main.cpp` is the regression driver, and `fuzz_<target>.cpp` holds each target and its seeds.

## Synopsis
```
fuzz_<target> [--mutations N] [--max-alloc-mb N] [--write-seeds DIR] [FILE|DIR]...
fuzz_<target>_libfuzzer [libFuzzer options] [CORPUS_DIR]...
```

## Build
Every build of the runtime builds the regression binaries, and ctest runs them as `fuzz_plan`, `fuzz_frame` and so on. `fuzz_text` needs the mTLS build (OpenSSL found) on a non-Windows host.

```
cmake -S distributed-ai-model-network -B build -G Ninja
cmake --build build
ctest --test-dir build -R '^fuzz_' --output-on-failure
```

The libFuzzer binaries need Clang, its sanitizer runtimes (`libclang-rt-<N>-dev` on Debian and Ubuntu) and `-DP2PGPU_FUZZ=ON` in a build directory of their own:

```
CC=clang CXX=clang++ cmake -S distributed-ai-model-network -B build-fuzz -G Ninja -DCMAKE_BUILD_TYPE=RelWithDebInfo \
  -DP2PGPU_FUZZ=ON \
  -DCMAKE_CXX_FLAGS="-fsanitize=fuzzer-no-link,address,undefined -fno-sanitize-recover=undefined -fno-omit-frame-pointer" \
  -DCMAKE_EXE_LINKER_FLAGS="-fsanitize=address,undefined"
cmake --build build-fuzz
```

With any other compiler, `P2PGPU_FUZZ=ON` stops the configure step with `P2PGPU_FUZZ=ON needs Clang (libFuzzer)`.

## Privileges
None. Run as an ordinary user. `fuzz_gguf` and `fuzz_text` write one private temporary file each, created by `mkstemp` in the system temporary directory and removed at exit. Never run them as root.

## Options (regression binary `fuzz_<target>`)

| Option | Argument | Default | What it does |
|---|---|---|---|
| `--mutations` | count | `2000` | Random mutations per seed, run after the seeds, every truncation and every single-bit flip of the first 1024 bytes. The generator uses a fixed seed, so the same build gives the same inputs and a failure reproduces. |
| `--max-alloc-mb` | MiB, 1 to 4096 | `16` | Limit for a single `operator new` request. A larger request aborts with its size. Other values fall back to 16. |
| `--write-seeds` | directory | none | Writes the target's seeds as `seed-0`, `seed-1`, ... into the directory (created if missing) and exits 0. Use it to start a libFuzzer corpus. |
| `FILE` / `DIR` | path | none | After the built-in inputs, replays each regular file of at most 1 MiB. Directories are read recursively, and other entries are skipped. Use it for libFuzzer corpora and `crash-*` files. |

**Security implications.** Raising `--max-alloc-mb` hides the class of bug the guard exists for: memory sized by an unchecked length field (CWE-789). Raise it only for an allocation you have confirmed is legitimate, and fix the decoder otherwise. The files you replay are your own test inputs. Replaying an untrusted crash file is safe, because the decoders are built for hostile input, but that run is then itself a test of the decoder.

## Options (libFuzzer binary `fuzz_<target>_libfuzzer`)
The project's runs use these libFuzzer options. The full list is in the [libFuzzer documentation](https://llvm.org/docs/LibFuzzer.html#options).

| Option | Value used | Why |
|---|---|---|
| `-max_total_time` | `180` to `600` seconds | bounds the run |
| `-timeout` | `10` | any single input that takes over 10 s is reported as a hang (CWE-400) |
| `-malloc_limit_mb` | `16` | the same single-allocation limit as the replay guard |
| `-rss_limit_mb` | `2048` | AddressSanitizer needs far more memory than a normal build |
| `-max_len` | 4096 `plan`; 8192 `frame`, `messages`, `text`; 16384 `gguf`, `decompress` | large enough for the seeds and the decoders' limits |
| `-artifact_prefix` | a directory ending in `/` | where `crash-*`, `leak-*`, `timeout-*` and `oom-*` files go |
| `-print_final_stats` | `1` | prints the execution count for the test record |

## Environment variables
None of the targets reads environment variables. `ASAN_OPTIONS` and `UBSAN_OPTIONS` work as usual for the sanitizers. `TMPDIR` sets where `fuzz_gguf` and `fuzz_text` create their temporary files.

## Exit codes and output

| Code | Meaning |
|---|---|
| 0 | Every input passed. The replay prints `fuzz-replay: S seeds, N inputs, all passed`, and libFuzzer prints `Done N runs in T second(s)`. With `--write-seeds`, the seeds were written. |
| 134 (SIGABRT) | A `FUZZ_CHECK` failed (`FUZZ_CHECK failed: <condition> (<file>:<line>)`), or the allocation guard fired (`fuzz-replay: one allocation of N bytes is over the L-byte limit (CWE-789)`). |
| 1 or other | A sanitizer report or libFuzzer finding. The input is saved under `-artifact_prefix`. |

ctest marks `fuzz_<target>` as passed only when the output contains `all passed`.

## Examples
Basic, the regression replays only:
```
ctest --test-dir build -R '^fuzz_'
```

Common, a longer replay of one target after changing its decoder:
```
build/fuzz_gguf --mutations 50000
```

Advanced, ten minutes of coverage-guided fuzzing, then replaying the corpus and any crash on the normal build:
```
mkdir -p corpus/frame crashes
build-fuzz/fuzz_frame --write-seeds corpus/frame
build-fuzz/fuzz_frame_libfuzzer -max_total_time=600 -timeout=10 -malloc_limit_mb=16 -rss_limit_mb=2048 \
  -max_len=8192 -artifact_prefix=crashes/ corpus/frame
build/fuzz_frame --mutations 0 corpus/frame crashes
```
