# 2026-12-07_120818Z_gateway_ccde12a — M6 option B: head-only swarm runs

- **Date (UTC) / duration:** 2026-12-07T12:08:18Z / 201.1 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** ccde12a5e460c0c7577670025ff2be742a943b94 / claude/project-thread-b9erpn
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

Go gateway gofmt, vet, all packages (TestOrchSwarmCountSetting, TestOrchSwarmHeadOnlyRun)

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 0, failed 1, skipped 0 (tests); exit code 1; duration 201.1 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `ccde12a5e460` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_120818Z_gateway_ccde12a`
