# Notes for 2026-11-17_131828Z_sharded_8bd0142

## 2026-11-17 13:22 UTC

Analysis (2026-11-17): the full ctest (19 of 19), the Qwen3-0.6B dense split, the MoE metadata refusal cases and the tiny qwen3moe f32 split all pass; the f32 split equals llama.cpp for all 12 tokens. The two failures are the Q8_0 fixtures, whose split output differs from llama.cpp after a few tokens. The next run (same commit, baseline on an f32 KV cache with flash attention off, a temporary test patch) matches all 12 tokens for both Q8_0 fixtures, so the difference comes from llama.cpp's f16 KV cache on a random model with nearly tied logits, not from the MoE graph. Read the result as partial: MoE correctness shown for f32, Q8_0 shown only against an f32-KV baseline.
