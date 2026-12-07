# 2026-12-07_082127Z_native-web_0d55b5c — NB7 unit and component checks after merging main (cloud)

- **Date (UTC) / duration:** 2026-12-07T08:21:27Z / 243.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 0d55b5cac0882d1134ec7d289dfd1e9ca8e6b280 / not recorded
- **Area / components under test:** native-web (unit test)
- **Machine:** cloud container

## What was tested and why

Same checks as 2026-12-07_081321Z on the branch after merging main (PRs 674-676: codex-linux backend, routing setup, CWF-16/17)

## How it was run

/tmp/nb7-units.sh (copied to artifacts) from the repository root

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 52, failed 0, skipped 0 (packages); exit code 1; duration 243.3 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `0d55b5cac088` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/nb7-units.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_082127Z_native-web_0d55b5c`
