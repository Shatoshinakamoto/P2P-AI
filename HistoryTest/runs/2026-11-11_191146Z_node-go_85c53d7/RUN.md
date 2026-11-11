# 2026-11-11_191146Z_node-go_85c53d7 — Go node module with the pinned argument limit of the sandbox runner: vet for three operating systems, all tests with the

- **Date (UTC) / duration:** 2026-11-11T19:11:46Z / 32.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 85c53d7cd06125ed76a81f34355802ebb442fd94 / claude/project-thread-zbymsc
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The Go node module after adding TestParseJobArgumentSizeLimit, which pins the runner's limit of 4096 bytes per argument (the contract the gateway's tool programs are built to) and both sides of the boundary.

## How it was run

go vet ./... for GOOS linux, windows and darwin, gofmt -l, go test ./... -race -count=1, then the new test by name, in P2P-AI-Nodes/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 32.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -race -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_191146Z_node-go_85c53d7`
