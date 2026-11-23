# 2026-11-21_154304Z_load_29eced7 — 24 h soak rerun on the Windows PC (mock backends): aborted after 13 h 37 min by a Windows bugcheck

- **Date (UTC) / duration:** 2026-11-21T15:43:04Z / 49016.0 s
- **Requested by / task or thread:** admin checks, soak and real-model tests thread
- **Commit / branch / PR:** 29eced7 / main
- **Area / components under test:** load (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Rerun of the 24 h soak (the 2026-11-17 attempt stopped at 14 h 43 min) with Windows Update paused, to look for slow leaks and drift.

## How it was run

Same stack and load as 2026-11-17_131853Z_load_119d06e: Docker Desktop on the PC, compose.yml + compose.multi.yml + compose.load.yml, two Python nodes on mock backends, 4 clients at 1.5 req/s, mixed streaming, docker stats every 300 s. Source: main 29eced7 extracted from the local-ci mirror. Windows Update paused until 2026-12-21.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

docker stats ran from 15:43Z to 05:20:28Z (163 samples per container). Memory: gateway 16 -> 34 MiB (of 512), node-a 25 -> 26 MiB, node-b 24 -> 24 MiB, mock-ollama 51 -> 104 MiB (of 128), mock-ollama-b 23 -> 82 MiB (of 128). Same shape as the first attempt: nodes flat, gateway slow growth, mock backends steady growth. No report.json.

passed not counted, failed not counted, skipped not counted; duration 49016.0 s.

## Failures and analysis

The PC crashed at 05:19:57Z on 2026-11-22: Windows bugcheck 0x1A (MEMORY_MANAGEMENT), Kernel-Power 41, unexpected shutdown, reboot at 05:23Z. All five containers show Exited (255). The event log also shows the 2026-11-17 attempt ended in an unexpected shutdown at 04:00Z on 2026-11-18 (Kernel-Power 41, no planned restart), followed by a bugcheck 0x50 at 05:27Z, so that run was a crash too, not a Windows Update restart as first recorded. Seven unexpected shutdowns since 2026-11-06. Environment abort, not a product failure; the host's stability needs checking before another long run.

## Verdict: invalid

host crashed (bugcheck 0x1A) at 13 h 37 min; no load report was written

## How to reproduce

On a stable host, run the command above from a checkout of 29eced7 or later.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/docker-after-boot.txt`: other evidence
- `artifacts/windows-shutdown-events.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/load.log`: log of the run
- `logs/run.txt`: log of the run
- `logs/up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_154304Z_load_29eced7`
