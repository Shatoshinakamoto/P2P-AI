# 2026-11-15_081050Z_autopilot_d2491a3 — Autopilot quick eval round on the GPU (step 2)

- **Date (UTC) / duration:** 2026-11-15T08:10:50Z / 332.0 s
- **Requested by / task or thread:** Optimize GPU model and test runs
- **Commit / branch / PR:** d2491a3 / claude/project-thread-ljozz5
- **Area / components under test:** autopilot (eval test)
- **Machine:** user PC (Windows)

## What was tested and why

Quick tier (calc, two_files, inventory, each twice, two at once, 3 cycles) with the eval model on the RX 7900 XT, to compare with the CPU final batch (HistoryTest 2026-11-15_064806Z_autopilot_86b6177 phase 1: 3/6 passed, 25.2 min).

## How it was run

run-autopilot-gpu1.ps1 -Fa 1 -Kv q8_0 -Np 2: git archive of main d2491a3 (SHA-256 checked), images rebuilt with --build, compose project ap-g1, host mode via ollama-guard to a second Ollama on 127.0.0.1:11600, TERSE/AUTO_TEST/PROTECT_TESTS true, record proxy in path, no num_gpu override.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs\g1-*` on 2026-11-15T08:30:28Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

4 of 6 passed: two_files 80 s pass / 60 s fail (max_cycles), inventory 75 s pass / 80 s fail (max_cycles), calc 20 s and 25 s pass. 6 task runs in 4.7 min (CPU 25.2 min, 5.4x). Setup 0.6 min. Total 5.3 min.

passed 4, failed 2, skipped not counted; duration 332.0 s.

## Failures and analysis

two_files and inventory each failed once at the 3-cycle cap, as in CPU rounds. The script's rc/wall columns are empty or wrong (Start-Process -NoNewWindow ExitTime); per-task seconds come from the harness output.

## Verdict: partial

No reason recorded.

## How to reproduce

Check out commit `d2491a3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/step2/g1-ps.json`: log of the run
- `logs/step2/g1-run031134-a-two_files.log`: log of the run
- `logs/step2/g1-run031134-b-inventory.log`: log of the run
- `logs/step2/g1-run031321-a-calc.log`: log of the run
- `logs/step2/g1-run031321-b-two_files.log`: log of the run
- `logs/step2/g1-run031450-a-inventory.log`: log of the run
- `logs/step2/g1-run031450-b-calc.log`: log of the run
- `logs/step2/g1-summary.txt`: log of the run
- `logs/step2/run-autopilot-gpu1.ps1`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_081050Z_autopilot_d2491a3`
