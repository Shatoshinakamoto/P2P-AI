# 2026-11-15_064806Z_autopilot_86b6177 — Autopilot quick tier, final CPU speed-up batch: all ranks on, RAM 3200, each task twice, then hybrid replay

- **Date (UTC) / duration:** 2026-11-15T06:48:06Z / 1974.0 s
- **Requested by / task or thread:** Speed up CPU model and test runs
- **Commit / branch / PR:** 86b61773 / 487
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Final test of the CPU speed-up plan with the same model as rounds 4-8 and quick 1-2 (qwen2.5-coder:7b, ID dae161e27b0e) and the same quick tasks (calc, two_files, inventory; 3 cycles, 1200 s). On: RAM profile 3200 MT/s (rank 1, owner's BIOS change), GATEWAY_AUTOPILOT_TERSE (work prompt only, #492) and GATEWAY_AUTOPILOT_AUTO_TEST (ranks 2/3), 2-second auto-approve pace (#491), two tasks at once on 2 Ollama slots (rank 4), record/replay proxy (rank 6), native Windows Ollama on 127.0.0.1:11600 through ollama-guard with num_gpu 0 and num_thread 24 (rank 7). Speculative decoding (rank 5) not included.

## How it was run

Phase 1 (record): three pairs run at once: (two_files, inventory), (calc, two_files), (inventory, calc), so each task has two samples. Phase 2 (hybrid replay): a fresh stack re-runs calc, two_files, inventory one at a time; recorded answers are replayed, misses go to the model. Images reused, model pull skipped. A cpu_bench call ran first on the native Ollama.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Phase 1: 3 of 6 passed (calc 2/2 in 187 and 136 s; two_files 1/2, 445 s pass and 415 s fail; inventory 0/2, 550 and 390 s). 6 task runs in 25.2 min wall (two at once) against quick 1's 3 runs in about 24 min of task time; stack setup 0.8 min against 17 min in quick 1. Phase 2 replay: 21 of 36 chat calls answered from the recording, 15 went to the model (prompts diverged); calc passed again in 30 s (was 136-187 s), two_files 220 s fail, inventory 170 s fail. Whole batch 32.9 min for 9 task runs. Native bench before the run: decode 5.09 tok/s, prefill 114 tok/s, so the RAM profile did not visibly raise decode in this one sample (before: 5.4-5.7 tok/s).

passed 3, failed 3, skipped not counted; duration 1974.0 s.

## Failures and analysis

inventory failed both samples (test_sold_out_is_gone) and two_files one of two (test_high), at max_cycles 3; same failure modes as quick 1 and 2 (model logic). Harness: Start-Process exit codes and wall times were not captured (rc and wall fields blank or wrong in f1-summary.txt); per-task seconds come from the eval logs.

## Verdict: partial

No reason recorded.

## How to reproduce

Build a git bundle of branch final1 at 86b61773 from a full (not shallow) clone, copy it with run-autopilot-final1.ps1 to D:\p2p-ai-ci on the PC, then powershell -File run-autopilot-final1.ps1 -Mode host.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run-autopilot-final1.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/f1-rec015018-a-two_files.err`: log of the run
- `logs/f1-rec015018-a-two_files.log`: log of the run
- `logs/f1-rec015018-b-inventory.log`: log of the run
- `logs/f1-rec020023-a-calc.log`: log of the run
- `logs/f1-rec020023-b-two_files.log`: log of the run
- `logs/f1-rec020807-a-inventory.log`: log of the run
- `logs/f1-rec020807-b-calc.log`: log of the run
- `logs/f1-rep-calc.log`: log of the run
- `logs/f1-rep-inventory.log`: log of the run
- `logs/f1-rep-two_files.log`: log of the run
- `logs/f1-replay-hybrid.log`: log of the run
- `logs/f1-replay-record.log`: log of the run
- `logs/f1-stack-record.log`: log of the run
- `logs/f1-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/f1-bench.jsonl`: result file
- `results/f1-summary.txt`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_064806Z_autopilot_86b6177`
