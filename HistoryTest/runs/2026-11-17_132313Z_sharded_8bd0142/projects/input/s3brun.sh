#!/usr/bin/env bash
# S3b diagnostic run: test_sharded on the two Q8_0 MoE fixtures with the single-node llama.cpp baseline switched to
# an f32 KV cache and no flash attention (baseline-f32kv.patch, applied to the build for this run only, never
# committed). $1 = build dir built with that patch.
set -euo pipefail
B="$1"
M=/tmp/claude-0/models
sha256sum "$M"/tiny-qwen3moe-q8exp.gguf "$M"/tiny-qwen3moe-q8_0.gguf
rc=0
one() {
  echo "== test_sharded (f32-KV baseline): $1"
  P2PGPU_TEST_MODEL="$2" P2PGPU_TEST_MODEL_SHA256="$3" "$B/test_sharded" || { echo "== $1: test_sharded exit $?"; rc=1; }
}
one "tiny qwen3moe q8_0 experts only" "$M/tiny-qwen3moe-q8exp.gguf" f877f8e08b9f43787a70ea727da1377bdfee6b18b098558b0e799a51a34642bb
one "tiny qwen3moe q8_0 all matrices" "$M/tiny-qwen3moe-q8_0.gguf" 417f67b4b3f5998f38b4ae8f6d192ac8006c5113589d0534884f9a198dd4c925
one "tiny qwen3moe f32" "$M/tiny-qwen3moe-f32.gguf" b4fb2de6ade79ad01e07268b3d19416a71493dc985df72f3f93406660a5ce790
exit "$rc"
