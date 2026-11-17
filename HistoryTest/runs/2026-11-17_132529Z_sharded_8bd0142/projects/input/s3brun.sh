#!/usr/bin/env bash
# S3b recorded run. $1 = build dir, $2 = cpu|vulkan.
# Regenerates the tiny random qwen3moe fixtures (fixed seed; the sha256 values below must match), then runs
# test_sharded on Qwen3-0.6B (dense regression) and on each fixture. On cpu it first runs the whole ctest suite.
set -euo pipefail
B="$1"; BE="$2"
M=/tmp/claude-0/models
GP=/tmp/claude-0/src/llama.cpp/gguf-py
HERE="$(cd "$(dirname "$0")" && pwd)"
gen() { python3 -I "$HERE/make_tiny_qwen3moe.py" --tokenizer-from "$M/Qwen3-0.6B-Q8_0.gguf" --gguf-py "$GP" "$@"; }
gen --type f32 --out "$M/tiny-qwen3moe-f32.gguf"
gen --type q8_0 --quantize all --out "$M/tiny-qwen3moe-q8_0.gguf"
gen --type q8_0 --quantize experts --out "$M/tiny-qwen3moe-q8exp.gguf"
sha256sum "$M"/tiny-qwen3moe-*.gguf "$M/Qwen3-0.6B-Q8_0.gguf"
if [ "$BE" = cpu ]; then
  echo "== full ctest (Qwen2.5-0.5B model)"
  export P2PGPU_TEST_MODEL="$M/qwen2.5-0.5b-instruct-q4_0.gguf"
  export P2PGPU_TEST_MODEL_SHA256=7671c0c304e6ce5a7fc577bcb12aba01e2c155cc2efd29b2213c95b18edaf6ed
  ctest --test-dir "$B" --output-on-failure -j2
else
  export GGML_VK_VISIBLE_DEVICES=0   # test only: let ggml use the llvmpipe (CPU-type) Vulkan device
  export P2PGPU_TEST_STAGE_BACKEND=vulkan
fi
rc=0
one() {  # $1 label, $2 file, $3 sha
  echo "== test_sharded: $1"
  P2PGPU_TEST_MODEL="$2" P2PGPU_TEST_MODEL_SHA256="$3" "$B/test_sharded" || { echo "== $1: test_sharded exit $?"; rc=1; }
}
one "Qwen3-0.6B-Q8_0 (dense)" "$M/Qwen3-0.6B-Q8_0.gguf" 9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031
one "tiny qwen3moe f32" "$M/tiny-qwen3moe-f32.gguf" b4fb2de6ade79ad01e07268b3d19416a71493dc985df72f3f93406660a5ce790
one "tiny qwen3moe q8_0 experts only" "$M/tiny-qwen3moe-q8exp.gguf" f877f8e08b9f43787a70ea727da1377bdfee6b18b098558b0e799a51a34642bb
one "tiny qwen3moe q8_0 all matrices" "$M/tiny-qwen3moe-q8_0.gguf" 417f67b4b3f5998f38b4ae8f6d192ac8006c5113589d0534884f9a198dd4c925
exit "$rc"
