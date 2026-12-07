# 2026-12-07_074706Z_reach-native_782aedf — reach-native

- **Date (UTC) / duration:** 2026-12-07T07:47:06Z / 48.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 782aedff97095443b5cfb3174f497689de6fc8a2 / PR 672
- **Area / components under test:** reach-native (unit test)
- **Machine:** cloud container

## What was tested and why

PR 672 Go tests after merging main at PR 671 (97d39a1d)

## How it was run

bash run672.sh (node, reach, reachagent, gateway reach serve/schema/discovery)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 11, failed 0, skipped 0 (tests); exit code 0; duration 48.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `782aedff9709` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run672.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_074706Z_reach-native_782aedf`
