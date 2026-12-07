# 2026-12-07_075618Z_gateway-coord-file_aa6f947 — CWF-16 coordinator queue file: restart, deleted keys, fail closed + full gateway suite

- **Date (UTC) / duration:** 2026-12-07T07:56:18Z / 139.1 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** aa6f947219c4584bad1a3445ed13dec976c31494 / not recorded
- **Area / components under test:** gateway-coord-file (unit test)
- **Machine:** cloud container

## What was tested and why

GATEWAY_COORD_QUEUES_FILE persistence; regression of all Go gateway packages

## How it was run

go vet + go test -count=1 -run TestCoord (10 tests incl. 3 new) then go test ./... in P2P-AI-Gateways/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 0 (tests); exit code 0; duration 139.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `aa6f947219c4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_075618Z_gateway-coord-file_aa6f947`
