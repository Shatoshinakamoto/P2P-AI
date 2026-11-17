# 2026-11-17_082735Z_tandemforge_2a94c32 — Bandit and Semgrep on the gateway-mission Stop change and the UI check

- **Date (UTC) / duration:** 2026-11-17T08:27:35Z / 12.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2a94c32 / claude/project-thread-c44h2m (test harness at 44499a8b)
- **Area / components under test:** tandemforge (scan test)
- **Machine:** cloud container

## What was tested and why

SAST on the changed TandemForge modules and the P2P-AI e2e script.

## How it was run

bandit -q on the 2 TandemForge files and the e2e script; semgrep --config p/python --config p/javascript on the same files plus the .mjs and the panel

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 12.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2a94c32` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_082735Z_tandemforge_2a94c32`
