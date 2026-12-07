# 2026-12-07_063440Z_coord-queues_b2cb323 — CWF-11 coordinator queues: go vet + coord tests + full gateway package

- **Date (UTC) / duration:** 2026-12-07T06:34:40Z / 151.8 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** b2cb32300484dac6765282d9690b24248df80289 (plus uncommitted changes) / not recorded
- **Area / components under test:** coord-queues (unit test)
- **Machine:** cloud container

## What was tested and why

New opt-in GATEWAY_COORD_QUEUES (coord_queues.go): shared-resource queues with leases, wake-on-turn long poll, owner-only tickets, foreman grants tied to a held ticket

## How it was run

go vet, then go test -v -run TestCoord, then the whole internal/gateway package

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 151.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b2cb32300484` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_063440Z_coord-queues_b2cb323`
