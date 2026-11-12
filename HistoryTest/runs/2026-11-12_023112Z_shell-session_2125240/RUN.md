# 2026-11-12_023112Z_shell-session_2125240 — Go gateway unit tests with the shell-session toolkit after merging main (#349)

- **Date (UTC) / duration:** 2026-11-12T02:31:12Z / 116.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 21252401d44d3f1c5b96a6391460c30573c6adc9 / claude/project-thread-zbymsc
- **Area / components under test:** shell-session (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Go gateway module after merging main with #349 (per-project experience switch) into the shell-session branch: go vet, GOOS=windows go vet, go test with the race detector.

## How it was run

cd P2P-AI-Gateways/Go; go vet ./...; GOOS=windows go vet ./...; go test ./... -race -count=1 (Go 1.27.4, cloud Linux)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 116.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `21252401d44d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_023112Z_shell-session_2125240`
