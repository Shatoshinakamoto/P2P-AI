# GPU speed-ups for Autopilot eval rounds and hardware profiles

Status: measured on the owner's Windows PC on 2026-11-15. The hardware profile option is a draft, not built yet (it goes into `deploy/volunteer/options.json` with the restructure work, PR 493). Plan and Halo research: the "GPU speed-up plan and Halo-ready profile" doc in the project.

## 1. Overview

The CPU pass ([cpu-speedups.md](cpu-speedups.md)) found that writing tokens was memory-bound at about 5 tok/s. This pass measures the same eval model (`qwen2.5-coder:7b`, ID `dae161e27b0e`) on the PC's AMD RX 7900 XT (20 GB, ROCm through Ollama 0.40.16), finds the best Ollama settings, runs one quick eval round on the GPU, and tests a mixture-of-experts (MoE) coding model as a separate, labeled experiment. The aim is also to have settings ready for larger unified-memory machines (AMD Ryzen AI Max "Strix Halo" class).

## 2. Results

### Settings bench (step 1, same model)

Second Ollama on 127.0.0.1:11600, one call at a time, 256 tokens asked per call, two cold samples per size (`cpu_bench.py`).

| Settings | Prompt about 3.7K tokens: read / write (tok/s) | 14.5K tokens | 28.4K tokens |
| --- | --- | --- | --- |
| Defaults (flash attention `auto`, f16 KV) | 3,300 / 106.5 | 2,860 / 91.7 | 2,333 / 76.6 |
| Flash attention forced on | 3,270 / 106.1 | 2,840 / 91.4 | 2,323 / 76.4 |
| Flash attention on + q8_0 KV | 3,260 / 102.3 | 2,830 / 88.2 | 2,318 / 74.2 |

- Ollama's `auto` already turns flash attention on with this GPU: forcing it changes nothing.
- A q8_0 KV cache costs about 3 to 4% writing speed and halves the memory for context. Worth it where memory is tight (large contexts, several tasks at once, a second model loaded), not otherwise.
- **4 tasks at once** (q8_0, 4 slots): 4 calls of 3.7K tokens took 7.9 s together, against about 12.4 s one after another (about 1.6x). At 14.5K tokens it was 25.9 s against about 30 s, and at 28.4K tokens 56.9 s against about 60 s: no real gain. On a GPU, running tasks side by side helps only short prompts; long prompts are limited by prompt reading.
- The repeated-prefix call (an agent loop's next turn) reuses the cache: 28K tokens are "read" in under 0.1 s.
- The model stayed fully in VRAM in every set (`size_vram` = `size`).

### Quick eval round on the GPU (step 2)

Same quick tier as the CPU final batch phase 1: calc, two_files and inventory, each twice, two at once, 3 cycles, `TERSE`, `AUTO_TEST` and `PROTECT_TESTS` on, code main `d2491a3`, images rebuilt from it. Bench Ollama with flash attention on, q8_0, 2 slots.

| | CPU final batch (2026-11-15) | GPU round (this run) |
| --- | --- | --- |
| Passed | 3 of 6 | 4 of 6 (calc 2/2, two_files 1/2, inventory 1/2) |
| 6 task runs, two at once | 25.2 min | 4.7 min (5.4x faster) |
| Stack setup | 0.8 min | 0.6 min |
| Seconds per task | about 250 | 20 to 80 |

The two failures stopped at the 3-cycle cap, as on CPU. With the model about 20 times faster, a whole quick round now takes about 5 minutes, so rounds can use the standard tier (all ten tasks) at roughly the cost of an old quick round.

### MoE experiment (step 3, labeled separately, not comparable with eval rounds)

`qwen3-coder:30b` (30B total, about 3B active, 17.3 GB file) on the same 20 GB card.

- With flash attention on and q8_0 KV at a 20K context, the whole model stays in VRAM (19.6 GB of 20). With the default f16 KV it no longer fits (20.3 GB, of which 20.1 GB on the GPU), so part of it runs from system RAM.
- Prompt reading at 14.5K tokens: about 2,020 tok/s with q8_0 against 228 tok/s with f16 (about 9x). The q8_0 cache is what makes this model usable on a 20 GB card.
- The writing-speed numbers of this step are not reliable: the model answered the bench prompt in 13 to 18 tokens, too few to time writing. The f16 set is also marked invalid because the owner's own Ollama loaded a model on the same GPU during it.

## 3. How it is secure

- The bench and the eval round use a second Ollama bound to 127.0.0.1 only (NIST SC-7, CWE-668), stopped with its llama-server children when the run ends.
- The owner's own Ollama and its machine-wide settings are never changed (NIST CM-3). Each step refuses to start, and marks results invalid, when the owner's Ollama holds a model, because the GPU memory is shared.
- `cpu_bench.py` accepts loopback targets only (CWE-918) and stores answers only as SHA-256 (CWE-532).
- The eval stack is a throw-away stack (Auto-approve on) with its own Compose project and no host ports.

## 4. How to use it

Bench (Windows PowerShell, test area only):

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File gpu-bench.ps1 -Step settings   # or -Step moe
```

The scripts are in the project's shared files (`gpu/`), recorded in the test runs below. Settings for a GPU eval round: `OLLAMA_FLASH_ATTENTION=1`, `OLLAMA_KV_CACHE_TYPE=q8_0`, `OLLAMA_NUM_PARALLEL=2` on the bench Ollama, and no `P2P_HOST_OLLAMA_NUM_GPU` (so the model stays on the GPU).

## 5. Hardware profiles (draft)

| Profile | Picked when | Coding model | Context per task | Tasks at once | Flash attn / KV | Embedding model alongside | Pool size |
| --- | --- | --- | --- | --- | --- | --- | --- |
| cpu | no usable GPU | `qwen2.5-coder:7b` | 8K | 2 | auto / f16 | off | standard |
| gpu-small | 8 to 15 GB GPU | `qwen2.5-coder:7b` | 16K | 2 | on / q8_0 | off | standard |
| gpu-large | 16 GB+ GPU | `qwen2.5-coder:7b`; `qwen3-coder:30b` as an option (needs q8_0) | 16K | 2 (4 only for short prompts) | on / q8_0 | `embeddinggemma:latest` | standard |
| unified-64 | 64 to 127 GB unified memory | `qwen3-coder:30b` | 32K | 2 | on / q8_0 | `embeddinggemma:latest` | large |
| unified-128 | 128 GB+ unified memory | `qwen3-coder-next:q4_K_M` (52 GB), fallback `qwen3-coder:30b` | 32K | 2 | on / q8_0 | `qwen3-embedding:8b` | large |

Owner decisions 2026-11-15: an "Apply these settings to my Ollama" checkbox is offered for host Ollama (off by default, confirmed twice, previous values saved so unticking restores them); the unified-128 model is Qwen3-Coder-Next with the 30B-A3B fallback (tags checked on ollama.com the same day); eval rounds stay on `qwen2.5-coder:7b`; the pool's `large` size preset is used only in the unified profiles. The option itself is added by the restructure work (PR 493).

The unified profiles come from published measurements only (nobody on the project owns such a machine) and stay experimental until someone runs them.

## 6. Dependencies

No new dependencies. Ollama 0.40.16 (already installed on the PC), Python standard library, Windows PowerShell 5.1. No live CVE scan was run for this test-only tooling.

## 7. Limitations and known risks

- One PC, one GPU, one sample per setting: small differences (under 5%) are within noise.
- The MoE writing speed is still to be measured with a prompt that makes the model write a long answer.
- The two-task eval comparison uses 6 task runs, so one pass more or less is within chance.

## 8. Troubleshooting

- "ABORT: user's Ollama ... has a model loaded": wait for the owner's Ollama to unload (its keep-alive), then rerun.
- `windows-exec` returns no output: redirect to a file (`start "x" /min cmd /c "... > file 2>&1"`) and read the file.

## 9. Test evidence

- [2026-11-15_080219Z_perf_d2491a3](../../HistoryTest/runs/2026-11-15_080219Z_perf_d2491a3/RUN.md): settings bench, pass
- [2026-11-15_081050Z_autopilot_d2491a3](../../HistoryTest/runs/2026-11-15_081050Z_autopilot_d2491a3/RUN.md): GPU quick eval round, partial (4 of 6)
- [2026-11-15_082232Z_perf_d2491a3](../../HistoryTest/runs/2026-11-15_082232Z_perf_d2491a3/RUN.md): MoE experiment, partial (f16 set invalid)
- [2026-11-15_153709Z_gateway_63a20e5](../../HistoryTest/runs/2026-11-15_153709Z_gateway_63a20e5/RUN.md): context pool size presets for the unified profiles, pass
- [2026-11-15_140747Z_perf_d2491a3](../../HistoryTest/runs/2026-11-15_140747Z_perf_d2491a3/RUN.md): embedding retrieval with the coder loaded alongside, pass ([embedding-retrieval.md](embedding-retrieval.md))
