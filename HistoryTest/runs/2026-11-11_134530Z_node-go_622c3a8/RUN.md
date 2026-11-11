# 2026-11-11_134530Z_node-go_622c3a8 — Go node module after adding the egress package: go vet and all tests

- **Date (UTC) / duration:** 2026-11-11T13:45:30Z / 25.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 622c3a8ccd6e1303471f0cf4cd74b5df43872954 / claude/project-thread-zbymsc
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

The whole Go node module (internal/node, internal/sandbox, internal/egress, commands) after the egress proxy was added and main was merged, to show nothing else in the module broke.

## How it was run

go vet ./... then go test ./... -count=1 in P2P-AI-Nodes/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 4 (packages); exit code 0; duration 25.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go vet ./... && go test ./... -count=1

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_134530Z_node-go_622c3a8`
