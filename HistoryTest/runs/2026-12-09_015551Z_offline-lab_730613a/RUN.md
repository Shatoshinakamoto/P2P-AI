# 2026-12-09_015551Z_offline-lab_730613a — Offline security lab (ADR-063): native engine + fail-closed guard

- **Date (UTC) / duration:** 2026-12-09T01:55:51Z / 1.2 s
- **Requested by / task or thread:** Claude (session_01NgztdtcVdn1HNDhw3HkRhu)
- **Commit / branch / PR:** 730613ab / claude/project-thread-j7pi3z
- **Area / components under test:** offline-lab (e2e test)
- **Machine:** cloud container

## What was tested and why

Native lab engine (p2plab) finds planted eval/md5/InsecureSkipVerify in a throw-away target, writes SARIF 2.1.0 + Markdown, redacts a planted secret; p2psandbox lab mode fails closed in a networked environment.

## How it was run

python3 -I scripts/offline_lab_e2e.py (builds p2plab + p2psandbox, runs the native scan on a fixture, asserts findings/SARIF/redaction, asserts lab mode refuses to start here).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped not counted; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/offline_lab_e2e.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-09_015551Z_offline-lab_730613a`
