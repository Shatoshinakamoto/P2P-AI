# This run is marked INVALID: 2026-12-05_195923Z_node-cpp_50c0b20

## 2026-12-05 19:59 UTC

Reason: The C++ build never compiled: the cloud container's network policy answers 403 for the pinned nlohmann/json source archive on github.com (CMake FetchContent). It says nothing about the code; the C++ node is deprecated (ADR-034) and must be built on a machine that can fetch its pinned dependencies.

The files of the run are kept as they were recorded.
