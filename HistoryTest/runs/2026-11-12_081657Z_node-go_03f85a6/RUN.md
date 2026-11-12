# 2026-11-12_081657Z_node-go_03f85a6 — Go node unit tests with the shared-backend model filter

- **Date (UTC) / duration:** 2026-11-12T08:16:57Z / 28.1 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 03f85a600134dbb6e7238df92a75610b8c185e65 / local/setup-ps1-pc-check
- **Area / components under test:** node-go (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

All Go node packages after loaded() keeps only allowed models (new TestSharedBackendOtherModelsAreInvisible, which fails without the fix).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 5 (packages); exit code 0; duration 28.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `03f85a600134` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_081657Z_node-go_03f85a6`
