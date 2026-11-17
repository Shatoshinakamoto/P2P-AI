#!/usr/bin/env bash
# S3a recorded run: full ctest with the Qwen2 model, then test_sharded with the Qwen3 model. $1 = build dir.
set -euo pipefail
B="$1"
export P2PGPU_TEST_MODEL=/tmp/claude-0/models/qwen2.5-0.5b-instruct-q4_0.gguf
export P2PGPU_TEST_MODEL_SHA256=7671c0c304e6ce5a7fc577bcb12aba01e2c155cc2efd29b2213c95b18edaf6ed
ctest --test-dir "$B" --output-on-failure -j2
cp "$B/Testing/Temporary/LastTest.log" /tmp/claude-0/s3-lasttest.log
echo "== qwen3: test_sharded with Qwen3-0.6B-Q8_0"
export P2PGPU_TEST_MODEL=/tmp/claude-0/models/Qwen3-0.6B-Q8_0.gguf
export P2PGPU_TEST_MODEL_SHA256=9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031
"$B/test_sharded"
