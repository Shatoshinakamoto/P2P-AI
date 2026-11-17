# 2026-11-17_085531Z_local-ci_14d9cd5 — local-ci config after merging main into the Go-only branch

- **Date (UTC) / duration:** 2026-11-17T08:55:31Z / 8.1 s
- **Requested by / task or thread:** decide-gateway-language-parity
- **Commit / branch / PR:** 14d9cd5c5806fefea03d826bda21fe5b701b02f1 (plus uncommitted changes) / 559
- **Area / components under test:** local-ci (unit test)
- **Machine:** cloud container

## What was tested and why

main added scripts/local-ci.json, whose test-all checks installed the removed Python gateway and NodeBridge requirements. Check the edited config still loads and its tests pass.

## How it was run

python3 -I scripts/test_local_ci.py

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 23, failed 0, skipped 0 (tests); exit code 0; duration 8.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_local_ci.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085531Z_local-ci_14d9cd5`
