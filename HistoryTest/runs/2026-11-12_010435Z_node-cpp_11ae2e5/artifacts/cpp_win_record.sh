#!/usr/bin/env bash
# Cross-compiles the C++ node and its tests for Windows (x86_64, MinGW-w64 posix threads) from Linux.
# Dependencies come from local copies checked against the SHA-256 pins in CMakeLists.txt; nothing is downloaded.
set -euo pipefail
src="$1"; build="$2"; deps="$3"
cmake -S "$src" -B "$build" -G Ninja -DCMAKE_BUILD_TYPE=Release -DCMAKE_SYSTEM_NAME=Windows \
  -DCMAKE_C_COMPILER=x86_64-w64-mingw32-gcc-posix -DCMAKE_CXX_COMPILER=x86_64-w64-mingw32-g++-posix \
  -DCMAKE_RC_COMPILER=x86_64-w64-mingw32-windres -DFETCHCONTENT_FULLY_DISCONNECTED=ON \
  -DFETCHCONTENT_SOURCE_DIR_JSON="$deps/json" -DFETCHCONTENT_SOURCE_DIR_ZLIB="$deps/zlib" \
  -DFETCHCONTENT_SOURCE_DIR_HTTPLIB="$deps/httplib" -DFETCHCONTENT_SOURCE_DIR_MONOCYPHER="$deps/monocypher-4.0.2" >/dev/null
cmake --build "$build" -j4 2>&1 | grep -E "warning|error|FAILED" | sort | uniq -c | sort -rn | head -40 || true
ls -la "$build"/p2pnode.exe "$build"/p2pnode_tests.exe
