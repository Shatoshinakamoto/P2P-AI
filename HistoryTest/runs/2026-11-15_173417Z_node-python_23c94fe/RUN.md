# 2026-11-15_173417Z_node-python_23c94fe — PR 495 retest: Python node suite

- **Date (UTC) / duration:** 2026-11-15T17:34:17Z / 163.3 s
- **Requested by / task or thread:** Merge PR 495 (instant pickup) after a retest on latest main (enterprise-release thread)
- **Commit / branch / PR:** 23c94fe67b0a4353b512ba41564cbf0c3266883c / PR 495
- **Area / components under test:** node-python (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Full Python node suite on PR 495's head.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 163.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `23c94fe67b0a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_173417Z_node-python_23c94fe`
