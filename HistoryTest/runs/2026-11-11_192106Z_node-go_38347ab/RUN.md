# 2026-11-11_192106Z_node-go_38347ab — Go node type-check for Windows (go vet with GOOS=windows) after the self-training vector tests

- **Date (UTC) / duration:** 2026-11-11T19:21:06Z / 0.5 s
- **Requested by / task or thread:** Design idle-time network self-training
- **Commit / branch / PR:** 38347abde8b6c540815f8749524644b21991927d / claude/project-thread-wray30
- **Area / components under test:** node-go (build test)
- **Machine:** cloud container

## What was tested and why

The Windows build of the Go node and its tests still compiles and passes go vet after the new vector tests and the battery and window fixes. This is a type-check only: nothing was executed on Windows.

## How it was run

go vet for the windows target on a Linux container, Go 1.24.7. The Windows readings themselves are queued for the PC batch.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `38347abde8b6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192106Z_node-go_38347ab`
