# 2026-12-07_070146Z_gateway_52c1d7d — After merging main: vet (linux+windows) and the fixed tests

- **Date (UTC) / duration:** 2026-12-07T07:01:46Z / 25.2 s
- **Requested by / task or thread:** Fix main's failing gateway tests
- **Commit / branch / PR:** 52c1d7dab0f5ccd22daae56de6dbf81fb6bd99c7 / claude/project-thread-hlp7xw
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet both OSes, and TestOperatorVector, TestEngineShadow*, TestBoardsLocalEditsAndShapes, TestRoutingPresets*, TestFit* after merging main 416405cf

## How it was run

bash -c go vet + go test -run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 2, failed 0, skipped 0 (packages); exit code 0; duration 25.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `52c1d7dab0f5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_070146Z_gateway_52c1d7d`
