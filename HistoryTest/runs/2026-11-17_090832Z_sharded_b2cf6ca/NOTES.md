# Notes for 2026-11-17_090832Z_sharded_b2cf6ca

## 2026-11-17 09:09 UTC

llvmpipe is a software Vulkan driver running on the CPU: this proves the Vulkan code path and numerics, not GPU speed or real GPU drivers. Single host, single process.

## 2026-11-17 09:10 UTC

2026-11-17: the one failure (gguf_inference_boundaries, test_inference.cpp:134) was a test expectation, not a runtime bug: with a Vulkan device present the backend check passes and llama.cpp then refuses the non-runnable test file with ModelNotAllowed. Fixed in commit 8639108; re-run recorded as the next sharded run. The stage results in this run (sharded_inference passed, Vulkan output equal to the CPU baseline) are unaffected.
