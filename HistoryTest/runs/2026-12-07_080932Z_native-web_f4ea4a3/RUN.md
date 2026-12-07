# 2026-12-07_080932Z_native-web_f4ea4a3 — NB7 unit and component checks (cloud)

- **Date (UTC) / duration:** 2026-12-07T08:09:32Z / 212.4 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** f4ea4a35be0bb3d59e446ee9ee0c8d2844d00e40 / not recorded
- **Area / components under test:** native-web (unit test)
- **Machine:** cloud container

## What was tested and why

Go webbroker/webrunner/p2pweb/node/egress (-race) and gateway tests, desktop core and shell fmt/clippy/tests, frontend check and tests, native_bin/release_app script tests, setup-bundle list

## How it was run

/tmp/nb7-units.sh (copied to artifacts) from the repository root

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 52, failed 0, skipped 0 (packages); exit code 1; duration 212.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `f4ea4a35be0b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/nb7-units.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_080932Z_native-web_f4ea4a3`
