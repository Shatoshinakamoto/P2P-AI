# Notes for 2026-11-17_132529Z_sharded_8bd0142

## 2026-11-17 13:29 UTC

Analysis (2026-11-17): Qwen3-0.6B dense and the tiny qwen3moe f32 split on Vulkan equal llama.cpp for all 12 tokens, with every MoE expert stack on the device (0 bytes in host memory). The Q8_0 fixtures differ from the CPU llama.cpp baseline: experts-only at token 12, all-matrices a few tokens in. The CPU diagnostic run 2026-11-17_132313Z shows the f32-KV baseline matches both Q8_0 fixtures, so this is numeric noise (f16 KV cache, Vulkan's quantized kernels) on a random model with nearly tied logits. Read the result as partial.
