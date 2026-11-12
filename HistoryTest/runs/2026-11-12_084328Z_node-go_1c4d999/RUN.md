# 2026-11-12_084328Z_node-go_1c4d999 — Go node lists only served installed models

- **Date (UTC) / duration:** 2026-11-12T08:43:28Z / 0.5 s
- **Requested by / task or thread:** Build platform roadmap phases 2 to 7
- **Commit / branch / PR:** 1c4d999e39e6c1d7244525a8e6756e4ade808a2c / claude/project-thread-gz8gbn
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go node module tests incl. extended TestSharedBackendOtherModelsAreInvisible

## How it was run

go vet + go test ./... in the cloud container

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 6 (packages); exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `1c4d999e39e6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_084328Z_node-go_1c4d999`
