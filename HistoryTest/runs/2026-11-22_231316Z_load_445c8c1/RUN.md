# 2026-11-22_231316Z_load_445c8c1 — Chaos run on the Windows PC: --chaos gateway, Go nodes, 180 s

- **Date (UTC) / duration:** 2026-11-22T23:13:16Z / 220.0 s
- **Requested by / task or thread:** admin checks, soak and real-model tests thread
- **Commit / branch / PR:** 445c8c1 / #620
- **Area / components under test:** load (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Chaos round after the soak-host crash diagnosis (Pheonix asked for another chaos run): check the stack still recovers from the gateway fault, and exercise the new per-window lines and partial report of load_test.py on Windows.

## How it was run

Docker Desktop on the PC, throwaway compose project p2p-load, two Go nodes on mock backends, 4 clients at 1.5 req/s, 30 s windows; same settings and error budget as the 2026-11-14/15 rounds. Source: branch claude/project-thread-pz0e6b at 445c8c1 (PR #620).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

pass: 272 answered, 18 expected 503 while the nodes re-attached, 4 dropped connections (status 0) during the restart, served again in the next window; worst 33 ms. Same as 2026-11-14 (20 x 503, 4 dropped). load.log has one line per window (new); the partial report was replaced by report.json at the end.

passed 1, failed 0, skipped not counted; duration 220.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

From a checkout of 445c8c1: the command above (Git Bash on Windows works).

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/chaos.log`: log of the run
- `logs/gateway.out`: log of the run
- `logs/load.log`: log of the run
- `logs/stack.log`: log of the run
- `logs/up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/metrics-end.txt`: result file
- `results/report.json`: result file
- `results/stats.csv`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_231316Z_load_445c8c1`
