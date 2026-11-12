# 2026-11-12_174831Z_docs-sandbox-windows_5d1d0c1 — Windows sandbox runner docs after the outbound-rule check

- **Date (UTC) / duration:** 2026-11-12T17:48:31Z / 0.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 5d1d0c113ec0b683a4ba013e324343738d60a50c (plus uncommitted changes) / PR #441
- **Area / components under test:** docs-sandbox-windows (unit test)
- **Machine:** cloud container

## What was tested and why

The docs changed for the firewall check's outbound-rule refusal (command page, feature page threat table and troubleshooting, changelog, security log). Bundle up to date, API docs, links and anchors.

## How it was run

bash docs_checks.sh, as before.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5d1d0c113ec0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/docs_checks.sh`: test project as it was given to the test
- `projects/input/links.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_174831Z_docs-sandbox-windows_5d1d0c1`
