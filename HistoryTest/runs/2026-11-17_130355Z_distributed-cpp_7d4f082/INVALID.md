# This run is marked INVALID: 2026-11-17_130355Z_distributed-cpp_7d4f082

## 2026-11-17 13:04 UTC

Reason: Environment, not code: this cloud container's proxy answers 403 for github.com archive downloads, so CMake FetchContent (zstd, lz4, libsodium) could not fetch and nothing was compiled. The C++ code on this merge is identical to the PR's tested commit 9ff9c55 (only a docs page differs), whose run 2026-11-17_125859Z_sharded_9ff9c55 passed.

The files of the run are kept as they were recorded.
