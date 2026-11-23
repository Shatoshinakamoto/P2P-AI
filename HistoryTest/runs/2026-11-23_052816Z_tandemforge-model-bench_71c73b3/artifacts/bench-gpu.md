**gpu**: qwen2.5-coder:7b on Ollama 0.40.17, Windows 11, AMD64 Family 25 Model 33 Stepping 2, AuthenticAMD; num_ctx 8192, 128 tokens per answer. Cold load 7.8 s. Memory: 7445 MB video, 0 MB system RAM.

| Set | Prompt | Time to first token (median) | Prompt tokens/s | Generated tokens/s (median) |
|---|---|---|---|---|
| gpu | short (52 prompt tokens) | 0.07 s (p95 0.08) | 1671 | 113.6 (p95 114.2) |
| gpu | long (2264 prompt tokens) | 0.74 s (p95 0.82) | 3408 | 108.9 (p95 111.6) |

4 requests at once: 4 answered, 114.2 generated tokens/s in total, slowest first token 1.45 s.
