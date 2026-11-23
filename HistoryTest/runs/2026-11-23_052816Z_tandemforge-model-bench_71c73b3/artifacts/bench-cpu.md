**cpu**: qwen2.5-coder:7b on Ollama 0.40.17, Windows 11, AMD64 Family 25 Model 33 Stepping 2, AuthenticAMD; num_ctx 8192, 128 tokens per answer. Cold load 4.7 s. Memory: 0 MB video, 7769 MB system RAM.

| Set | Prompt | Time to first token (median) | Prompt tokens/s | Generated tokens/s (median) |
|---|---|---|---|---|
| cpu | short (52 prompt tokens) | 0.34 s (p95 0.35) | 169 | 9.3 (p95 9.3) |
| cpu | long (2264 prompt tokens) | 24.27 s (p95 24.57) | 93 | 8.2 (p95 8.3) |
