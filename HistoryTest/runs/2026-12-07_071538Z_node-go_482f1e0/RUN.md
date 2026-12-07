# 2026-12-07_071538Z_node-go_482f1e0 — Go node sandbox package + Windows vet, Go client tests

- **Date (UTC) / duration:** 2026-12-07T07:15:38Z / 25.6 s
- **Requested by / task or thread:** W6 security leftovers thread
- **Commit / branch / PR:** 482f1e079ab5d5211205a989054c8a8e142ca33c / claude/project-thread-2g6zsr
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

p2psandbox codex response gains output_limited (codex.go, codex_windows.go); the CLI licence mirror comment changed. Runs the node sandbox package tests, go vet for GOOS=windows on the sandbox package (the Windows file is not run in the cloud) and the client tests.

## How it was run

go test ./internal/sandbox -count=1 and GOOS=windows go vet ./internal/sandbox in P2P-AI-Nodes/Go; go test ./... -count=1 in P2P-AI-Clients/Go; cloud Linux.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0 (packages); exit code 0; duration 25.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `482f1e079ab5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071538Z_node-go_482f1e0`
