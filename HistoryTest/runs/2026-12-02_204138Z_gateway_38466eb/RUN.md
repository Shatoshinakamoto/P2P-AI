# 2026-12-02_204138Z_gateway_38466eb — Go gateway full internal unit test suite (Windows pc, 2026-12-02)

- **Date (UTC) / duration:** 2026-12-02T20:41:38Z / 261.5 s
- **Requested by / task or thread:** Pass 3 M# reconciliation verification
- **Commit / branch / PR:** 38466ebd4d7a8e2cb6ad715b3c1c5609839f98d6 / not recorded
- **Area / components under test:** gateway (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

Verify Go gateway internal packages on Windows host during M#/NEXT_TODO reconciliation.

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (packages); exit code 0; duration 261.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `38466ebd4d7a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_204138Z_gateway_38466eb`
