# 2026-11-12_082729Z_node-go_ce3bb1b — Go node unit tests and the SAST gate self-test for the sast branch on current main

- **Date (UTC) / duration:** 2026-11-12T08:27:29Z / 32.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ce3bb1b98a1222a4b4afbaa502e116dabc88a4a5 / claude/project-thread-zbymsc
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Cloud check before opening the PR for local/sast (made on the PC by the enterprise-gaps thread) merged onto main 6e6cfc1: the Go node module (incl. workspace_symlink_test.go for the CWE-59 search fix) and scripts/test_sast_gate.py.

## How it was run

cd P2P-AI-Nodes/Go; go vet ./...; GOOS=windows go vet ./...; go test ./... -count=1; then python3 -I scripts/test_sast_gate.py (Go 1.27.4, Python 3, cloud Linux)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped 0 (tests); exit code 0; duration 32.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ce3bb1b98a12` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_082729Z_node-go_ce3bb1b`
