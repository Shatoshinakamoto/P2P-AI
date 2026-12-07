# 2026-12-07_091427Z_turn_97fd410 — Operator-run TURN (ADR-026 phase 7): node, gateway and desktop tests

- **Date (UTC) / duration:** 2026-12-07T09:14:27Z / 233.4 s
- **Requested by / task or thread:** Claude (TURN thread)
- **Commit / branch / PR:** 97fd410daba1177ed1b3d75a0a364ff772c6bdab / claude/project-thread-td7ao6
- **Area / components under test:** turn (unit test)
- **Machine:** cloud container

## What was tested and why

TURN allocations as signed punch candidates, gateway lending, node own TURN, config checks, schema rows, desktop turn path

## How it was run

bash run.sh <repo>: go vet, go test (reach with -race, node, p2preach, reachagent, lanfind), gateway go test ./..., cargo fmt --check and cargo test --lib connectivity

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 0 (tests); exit code 0; duration 233.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash run.sh $PWD from the repository root (script in command.txt)

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_091427Z_turn_97fd410`
