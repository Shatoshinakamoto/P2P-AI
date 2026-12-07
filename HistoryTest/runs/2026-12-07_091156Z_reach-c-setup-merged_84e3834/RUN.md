# 2026-12-07_091156Z_reach-c-setup-merged_84e3834 — Type C setup follow-up after merging main: Go node package and setup reach/join tests

- **Date (UTC) / duration:** 2026-12-07T09:11:56Z / 65.1 s
- **Requested by / task or thread:** W5 network reach thread, after merging main (PR 684 touched the Go node)
- **Commit / branch / PR:** 84e383409d8749c80ca47e1b1bd3d485ca498528 / claude/project-thread-1k8n99
- **Area / components under test:** reach-c-setup-merged (unit test)
- **Machine:** cloud container

## What was tested and why

Regression after merging main at PR 684 (NR-8 native lane changed the Go node package).

## How it was run

go vet + go test on the node package and p2pnode build; setup reach and join tests.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 33, failed 0, skipped 0 (tests); exit code 0; duration 65.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Same commands from the repository root.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_091156Z_reach-c-setup-merged_84e3834`
