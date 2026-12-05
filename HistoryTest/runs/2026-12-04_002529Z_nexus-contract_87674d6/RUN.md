# 2026-12-04_002529Z_nexus-contract_87674d6 — NEXUS profile contract checker: unit tests and two-sided check against nexus-engine a8fd0d7

- **Date (UTC) / duration:** 2026-12-04T00:25:29Z / 0.2 s
- **Requested by / task or thread:** Pass 8 ADR-052
- **Commit / branch / PR:** 87674d65529e38a8a1db6ff2c54bced16329935f (plus uncommitted changes) / 658
- **Area / components under test:** nexus-contract (unit test)
- **Machine:** cloud container

## What was tested and why

scripts/test_nexus_profile_contract.py (12 tests, real checkout via NEXUS_SRC) and check --nexus-src.

## How it was run

python3 -I -m unittest; then nexus_profile_contract.py check --nexus-src (nexus-engine main a8fd0d7).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `87674d65529e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-04_002529Z_nexus-contract_87674d6`
