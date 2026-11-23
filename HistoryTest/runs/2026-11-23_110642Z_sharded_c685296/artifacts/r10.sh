#!/usr/bin/env bash
# r10.sh -- rank 10 PC check: build the C++ stage runtime (llama.cpp + Vulkan, mTLS) from the archived branch
# tree and run test_mtls and the real-model test_sharded (session slots on a GPU). Runs hidden at BelowNormal
# priority via s2/lowrun.ps1. Logs go to D:\p2p-ai-ci\logs\r10-*.log. No secrets are used or logged.
set -euo pipefail
cd /d/p2p-ai-ci/r10
export PATH="/c/msys64/mingw64/bin:/c/msys64/usr/bin:$PATH" TMP='D:\p2p-ai-ci\s2\tmp' TEMP='D:\p2p-ai-ci\s2\tmp'
L=/d/p2p-ai-ci/logs/r10-build.log
{
  echo "UTC start: $(date -u +%FT%TZ)"
  echo "archive sha256: $(sha256sum cpp-r10.tar.gz | cut -d' ' -f1)"
  rm -rf src build && mkdir -p src && tar -xzf cpp-r10.tar.gz -C src
  # SECURITY: llama.cpp from the already-verified pinned tree of the s2 build (same pinned release, no new download).
  cfg() { cmake -S src/P2P-AI-Distributed/CPP -B build -G Ninja -DCMAKE_BUILD_TYPE=Release -DP2PGPU_WITH_LLAMA=ON \
          -DP2PGPU_LLAMA_VULKAN=ON -DP2PGPU_LLAMA_SOURCE_DIR=D:/p2p-ai-ci/s2/build/_deps/llama_cpp-src "$@"; }
  if cfg -DP2PGPU_ENABLE_MTLS=ON; then echo "configure: mtls ON"; else echo "configure: mtls ON failed, retrying OFF"; rm -rf build; cfg -DP2PGPU_ENABLE_MTLS=OFF; fi
  targets="test_sharded"
  [ -f build/build.ninja ] && grep -q "test_mtls" build/build.ninja && targets="$targets test_mtls p2p_stage_worker"
  cmake --build build --target $targets -j 8
  echo "built: $targets"
  echo "build exit: 0"
  echo "UTC end: $(date -u +%FT%TZ)"
} > "$L" 2>&1 || { echo "build exit: $?" >> "$L"; exit 1; }
for m in $(ollama.exe ps 2>/dev/null | tail -n +2 | awk '{print $1}'); do ollama.exe stop "$m" || true; done
run() {  # run <log> <exe> [KEY=VAL ...]
  local log=/d/p2p-ai-ci/logs/$1 exe=$2; shift 2
  ( for kv in "$@"; do export "$kv"; done
    { echo "UTC start: $(date -u +%FT%TZ)"; echo "program: $exe"; printf '%s\n' "$@"; echo "---"; } > "$log"
    set +e
    powershell.exe -NoProfile -ExecutionPolicy Bypass -File 'D:\p2p-ai-ci\s2\lowrun.ps1' -Exe "D:\\p2p-ai-ci\\r10\\build\\$exe.exe" -Log "D:\\p2p-ai-ci\\logs\\$(basename "$log")"
    rc=$?
    { echo "---"; echo "exit code: $rc"; echo "UTC end: $(date -u +%FT%TZ)"; } >> "$log" )
}
[ -f build/test_mtls.exe ] && run r10-mtls.log test_mtls
run r10-sharded.log test_sharded "P2PGPU_TEST_MODEL=$USERPROFILE\.ollama\models\blobs\sha256-5ee4f07cdb9beadbbb293e85803c569b01bd37ed059d2715faa7bb405f31caa6" \
  P2PGPU_TEST_MODEL_SHA256=5ee4f07cdb9beadbbb293e85803c569b01bd37ed059d2715faa7bb405f31caa6 \
  P2PGPU_TEST_STAGE_BACKEND=vulkan P2PGPU_TEST_HEAD_GPU=0 P2PGPU_TEST_TAIL_GPU=0
echo done > /d/p2p-ai-ci/logs/r10-done.txt
