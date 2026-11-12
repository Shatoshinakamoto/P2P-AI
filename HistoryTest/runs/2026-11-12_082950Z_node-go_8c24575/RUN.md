# 2026-11-12_082950Z_node-go_8c24575 — Go node unit tests for the setup-ps1-pc-check branch (allowed-models filter) on current main

- **Date (UTC) / duration:** 2026-11-12T08:29:50Z / 29.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 8c2457588ccd32510c3e96bd614819593f82769f / claude/project-thread-zbymsc
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

Cloud check before opening the PR for local/setup-ps1-pc-check (made on the PC by the enterprise-gaps thread) merged onto main f44605b: the Go node module, incl. shared_backend_test.go for the filter that advertises only allowed models of a shared backend (CWE-200); plus bash -n of setup.sh and scripts/setup-ps1-pc-check.sh.

## How it was run

bash -n deploy/peer-node/setup.sh scripts/setup-ps1-pc-check.sh; cd P2P-AI-Nodes/Go; go vet ./...; GOOS=windows go vet ./...; go test ./... -count=1 (Go 1.27.4, cloud Linux)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 6 (packages); exit code 0; duration 29.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `8c2457588ccd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_082950Z_node-go_8c24575`
