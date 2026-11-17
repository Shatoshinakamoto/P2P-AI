# 2026-11-17_183016Z_admin-gui_d07970b — Admin GUI B/C/D after merging main into PR 586

- **Date (UTC) / duration:** 2026-11-17T18:30:16Z / 58.9 s
- **Requested by / task or thread:** Claude (housekeeping thread)
- **Commit / branch / PR:** d07970b6e7d109615773bf46db9ba819d94db976 / PR #586 merged with main
- **Area / components under test:** admin-gui (e2e test)
- **Machine:** cloud container

## What was tested and why

Sections B, C and D of the admin GUI pass on the PR 586 branch after merging main (Go-only gateway, ADR-031) and removing the retired --rust/--python checks

## How it was run

redis-server on loopback, Go gateways built from this checkout, Playwright Chromium at 390 px

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 58.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

NODE_PATH=$(npm root -g) python3 scripts/admin_replicas_e2e.py --browser

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_183016Z_admin-gui_d07970b`
