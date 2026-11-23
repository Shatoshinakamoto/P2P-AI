# 2026-11-23_083000Z_split-sessions_0b11c66 — Maintainer PC, both GPUs: resident head, 32B second answer 1.2 s (was about 55 s); all suites and both paths pass

- **Date (UTC) / duration:** 2026-11-23T08:30:00Z / not recorded
- **Requested by / task or thread:** resident split head follow-up
- **Commit / branch / PR:** 0b11c664 / #630
- **Area / components under test:** split-sessions (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The resident split head on real Windows Vulkan GPUs: gateway path and the desktop helper path in Docker Desktop, 0.5B and 32B.

## How it was run

Remote session on the maintainer PC at 0b11c664 (detached); head RX 7900 XT (Vulkan0), tail RX 580 (Vulkan1); separate compose project and :s7 image tags, removed afterwards.

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

test_mtls 353/0; ctest 17/17; Go shard + splitlocal 29 pass, 2 skipped (unix-only fakes), all 7 resident tests pass on Windows. Gateway path: 0.5B 11/11 (tail 2.0 s, answers 4.4 s and 2.6 s); 32B split 46 11/11 (tail 58.1 s, first answer 62.0 s with the lazy head load, second answer 1.2 s for 7 tokens, about 6 tok/s incl. prefill). Helper compose path: 32B 7/7 incl. the resident check (head loaded 0:45 in about 62 s before registering; ready 131.7 s; answers 2.5 s and 2.5 s, about 2.8 tok/s end to end); 0.5B 7/7 (ready 4.5 s, answers 0.4 s and 0.3 s). Answers unchanged. Cleanup: stack down, :s7 images removed, no processes left.

passed 438, failed 0, skipped 2.

## Failures and analysis

None in the product. Three early e2e attempts used a wrong --model path (shell escaping in the test session) and exited 2 'not a file'; not results. Observation: in lazy mode p2pshard logged 'resident head ready' with layers 0:0 before any load; the message now says the layers load with the first request (fixed after this run).

## Verdict: pass

All checks passed on real hardware for both models and both paths.

## How to reproduce

docs/commands/split-session-e2e.md and docs/commands/split-helper-e2e.md on a Windows Vulkan host

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_083000Z_split-sessions_0b11c66`
