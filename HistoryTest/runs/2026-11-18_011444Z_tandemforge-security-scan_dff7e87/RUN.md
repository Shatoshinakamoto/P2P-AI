# 2026-11-18_011444Z_tandemforge-security-scan_dff7e87 — TandemForge npm audit gate and its unit tests before merging PR 166

- **Date (UTC) / duration:** 2026-11-18T01:14:44Z / 1.8 s
- **Requested by / task or thread:** Claude (housekeeping thread)
- **Commit / branch / PR:** dff7e87 / TandemForge PR #166 before merge (dff7e87)
- **Area / components under test:** tandemforge-security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

TandemForge's scripts/npm_audit_gate.py unit tests and the live gate on apps/desktop, run from the PR 166 head before merge. TandemForge keeps its evidence here.

## How it was run

python3 -m unittest discover -s scripts -p 'test_npm_audit_gate*.py' && python3 scripts/npm_audit_gate.py apps/desktop, in a TandemForge checkout at dff7e87 (checkout path redacted)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 14, failed 0, skipped 0 (tests); exit code 0; duration 1.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

in TandemForge: python3 scripts/npm_audit_gate.py apps/desktop

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-18_011444Z_tandemforge-security-scan_dff7e87`
