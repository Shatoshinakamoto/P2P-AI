# 2026-12-02_033436Z_node-go_3452118 — Go node full suite after merging main (ADR-039 M1b) into the E3 branch

- **Date (UTC) / duration:** 2026-12-02T03:34:36Z / 50.3 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 345211882196dc2a06011612e8672e52247eb5a1 / claude/project-thread-o4myjw
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Go node vet and every package test after resolving the merge: the parity pass list now loads once in NewNode and every extra upstream session shares it

## How it was run

go vet ./... && go test ./... -count=1 in P2P-AI-Nodes/Go

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped 7 (packages); exit code 0; duration 50.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `345211882196` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-02_033436Z_node-go_3452118`
