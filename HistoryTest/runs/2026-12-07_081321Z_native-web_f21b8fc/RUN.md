# 2026-12-07_081321Z_native-web_f21b8fc — NB7 unit and component checks (cloud, re-run)

- **Date (UTC) / duration:** 2026-12-07T08:13:21Z / 215.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** f21b8fcd477b1911601f972381b6c0ab94e7f9a6 / not recorded
- **Area / components under test:** native-web (unit test)
- **Machine:** cloud container

## What was tested and why

Same as 2026-12-07_080932Z after the setup-bundle.list fix

## How it was run

/tmp/nb7-units.sh (copied to artifacts) from the repository root

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 52, failed 0, skipped 0 (packages); exit code 0; duration 215.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f21b8fcd477b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/nb7-units.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081321Z_native-web_f21b8fc`
