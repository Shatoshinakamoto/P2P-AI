# 2026-11-30_185653Z_p1-stun-master_76545c5 — ADR-037 P1: public STUN default and master opt in, cloud suites

- **Date (UTC) / duration:** 2026-11-30T18:56:53Z / 196.6 s
- **Requested by / task or thread:** thread: Plan desktop app config and gateway sandbox sharing
- **Commit / branch / PR:** 76545c5db47e43aa9ba88e681314c454215fed3a / claude/project-thread-1nk409
- **Area / components under test:** p1-stun-master (unit test)
- **Machine:** cloud container

## What was tested and why

Every suite the P1 change touches: volunteer setup options/reach/roles, node entrypoint, Go node and gateway (vet + all tests), desktop core cargo test, desktop app tsc + node tests, setup bundle check.

## How it was run

bash p1tests.sh <repo> in the cloud container (no Docker daemon needed except docker compose config).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 75, failed 0, skipped 1 (tests); exit code 0; duration 196.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash scripts copy in artifacts/p1tests.sh <repo root>

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/p1tests.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_185653Z_p1-stun-master_76545c5`
