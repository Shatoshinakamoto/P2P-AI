# 2026-12-02_000001Z_node-go_4a9ddce — ADR-039 M1a scheduler tests (race, x3)

- **Date (UTC) / duration:** 2026-12-02T00:00:01Z / 2.0 s
- **Requested by / task or thread:** Plan multi-gateway nodes and orchestrators / M1a
- **Commit / branch / PR:** 4a9ddce9630a6919ac17e8b7815789335b481a4c / claude/project-thread-b9erpn
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

New upstream scheduler unit tests and config validation, with the race detector, three times

## How it was run

go test ./internal/node -run 'Sched|ValidateUpstream' -race -count=3 -v

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 33, failed 0, skipped 0 (tests); exit code 0; duration 2.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4a9ddce9630a` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_000001Z_node-go_4a9ddce`
