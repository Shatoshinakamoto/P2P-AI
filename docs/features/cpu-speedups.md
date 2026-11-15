# CPU speed-ups for Autopilot eval rounds (measurements and plan)

Requested by Pheonix on 2026-11-15: make CPU eval rounds much faster without losing quality and without changing the benchmark model (`qwen2.5-coder:7b`); GPU only as a fallback, and the same pass for GPU afterwards. This page records what was measured, the ranked plan and the tool used. It is development tooling and analysis: nothing here changes the gateway, nodes or images.

## 1. Overview

Autopilot eval rounds 7 and 8 took about 7 hours each on the PC's CPU. Before tuning, this work measured where the time goes and which settings move it.

## 2. How it works (findings)

**Where the time goes (round 8, [run](../../HistoryTest/runs/2026-11-14_193900Z_autopilot_e0bb96f/RUN.md)).** From the `inference.started` / `inference.completed` events of all 388 model calls: 18,995 s of about 24,100 s (79%) is inside the model. A least-squares fit of call time against tokens gives about 0.25 s per generated token and 0.008 s per prompt token, so writing tokens is about 85% of model time. Prompts are 640 to 3,200 tokens (the default 4,096 context is enough).

**PC benchmark** (`scripts/cpu_bench.py`, same model ID `dae161e27b0e`, rounds [1](../../HistoryTest/runs/2026-11-15_032019Z_perf_d543eb2/RUN.md) and [2](../../HistoryTest/runs/2026-11-15_033737Z_perf_d543eb2/RUN.md)):

| Configuration | Prefill tok/s | Decode tok/s |
| --- | --- | --- |
| Docker, eval defaults (Ollama 0.40.15) | 60 to 63 | 4.7 to 5.5 |
| Docker, num_thread 6 to 20 | 50 to 83 | 4.7 to 5.7 |
| Docker, num_batch 1024 | 61 | 5.6 |
| Docker, flash attention + q8_0 KV cache | 50 | 4.6 |
| Native Windows Ollama 0.40.16, CPU only, 8 to 24 threads | 88 to 117 | 5.4 to 5.8 |
| Docker, 2 parallel slots, 2 calls at once | 41 to 55 each | 2.7 + 4.3 combined |
| Follow-up turn (prefix cache reused) | 1,800 to 4,500 | as above |

Decode does not move with any setting: it is bound by memory bandwidth (4.7 GB of weights read per token at about 5 tok/s is about 24 GB/s). Windows reports the four DIMMs (rated DDR4-3200 CL16) running at 2133 MT/s, which matches that bandwidth.

## 3. How it is secure

The benchmark tool only talks to a loopback Ollama (CWE-918, CWE-319), accepts an allow-list of four integer tuning options (CWE-20), caps answer size (CWE-400) and never stores model output. The PC batches ran one container with `--cap-drop ALL`, `no-new-privileges`, a read-only root and a 127.0.0.1-only port, and a second native Ollama bound to 127.0.0.1 that was stopped at the end; the user's own Ollama and stack were not touched. See [commands/cpu-bench.md](../commands/cpu-bench.md).

## 4. Ranked plan (estimates for a 7-hour standard round)

| Rank | Change | Est. saving | Owner |
| --- | --- | --- | --- |
| 1 | Enable the RAM profile in the BIOS (3200, or 2933 if four mixed DIMMs are unstable), then a memory test | 20 to 25% | PC owner |
| 2 | Fewer generated tokens per call (patch edits, no explanations, lower answer cap on tool steps) | 20 to 30% | Autopilot engine |
| 3 | Eval setting for the stall rule: end after 2 verifications with no fewer failures (today 4, `stallBase` 3) | 30 to 40% | Autopilot engine |
| 4 | Two eval tasks at once on 2 Ollama slots | about 25% | Eval batch |
| 5 | Speculative decoding with a 0.5B draft (llama.cpp server) | measured: decode about 2x (5.5 to 11 tok/s), 3.2x on repeated text; answers not byte-identical | Needs a node adapter (the node speaks only the Ollama API); not in the final run |
| 6 | Record and replay model answers for engine-only rounds | hours to minutes | Autopilot engine |
| 7 | Native Windows Ollama with all threads | about 6% | Eval batch |

Not worth it on this PC (measured): thread count, prompt batch size, flash attention, KV cache quantization. A smaller quantization is a different model and would break comparison with earlier rounds.

### Bench round 3 (speculative decoding, host reachability)

llama.cpp server b11977 on the same 7B GGUF, 12 threads, RAM still at 2133 MT/s. With qwen2.5-coder:0.5b as draft, decode went from 5.5 to 10.4-11.4 tok/s (draft acceptance 54 to 59%), and to 17.5 tok/s on a repeated-turn call (94% acceptance). Prefill is 10 to 15% slower, so a 256-token answer on a 1,840-token prompt went from 72 s to 51-55 s. The answer digests differ from the no-draft run, so on this build it is not lossless in practice (batched verification changes some greedy choices); answer quality was not measured. Build b11977 removed `--draft-max` / `--draft-min`: use `--spec-type draft-simple --spec-draft-n-max N --spec-draft-n-min 1`. Using it in evals needs an Ollama-API adapter in front of llama-server, because the node only speaks the Ollama API.

### Final batch (all ranks except 5, RAM at 3200)

Quick tier, each task twice, two at a time on the native Ollama: 3 of 6 passed (calc 2/2, two_files 1/2, inventory 0/2) in 25.2 min of task wall time, against 2 of 3 in about 24 min for quick round 1. Throughput is about 1.9 times higher per task run, and stack setup fell from 17 min to 0.8 min. The replay pass answered 21 of 36 model calls from the recording; calc replayed fully in 30 s instead of 136 to 187 s, while two_files and inventory diverged and fell back to the model. Decode stayed at about 5 tok/s in the one benchmark after the RAM change, so the expected RAM gain is not confirmed yet.

## 5. How to use it

Measure a setting with `scripts/cpu_bench.py` (examples in [commands/cpu-bench.md](../commands/cpu-bench.md)); compare `decode_tps` and `prefill_tps` medians against the baseline rows above, on the same model ID.

## 6. Dependencies

None added: Python standard library only. Ollama images and model as already pinned by the eval stack (`deploy/Dockerfile.ollama-dev`, `ollama/ollama:0.40.15` by digest).

## 7. Limitations and known risks

- One sample per configuration (two for the baseline): differences under about 10% are noise.
- Savings in section 4 are estimates multiplied from the round 8 split, not measured end to end; each change should be measured on the quick tier when it lands.
- Changing RAM settings can make a PC unstable; test with a memory tester before long runs.

## 8. Troubleshooting

See [commands/cpu-bench.md](../commands/cpu-bench.md#troubleshooting).

## 9. Test evidence

- [2026-11-15_032019Z_perf_d543eb2](../../HistoryTest/runs/2026-11-15_032019Z_perf_d543eb2/RUN.md) (partial: baseline, flash attention, parallel)
- [2026-11-15_033737Z_perf_d543eb2](../../HistoryTest/runs/2026-11-15_033737Z_perf_d543eb2/RUN.md) (pass: threads, batch, native)
- [2026-11-15_035805Z_scripts_d543eb2](../../HistoryTest/runs/2026-11-15_035805Z_scripts_d543eb2/RUN.md) (pass: unit tests of the tool, 6 of 6)
- [2026-11-15_064806Z_autopilot_86b6177](../../HistoryTest/runs/2026-11-15_064806Z_autopilot_86b6177/RUN.md) (partial: final batch with all ranks but 5 and RAM at 3200; 3 of 6 passed, 6 task runs in 25 min, setup 0.8 min, replay 21 of 36 hits)
- [2026-11-15_054049Z_perf_c405caa](../../HistoryTest/runs/2026-11-15_054049Z_perf_c405caa/RUN.md) (partial: speculative decoding about 2x decode, answers differ; a container reaches a second native Ollama on 127.0.0.1:11600)
