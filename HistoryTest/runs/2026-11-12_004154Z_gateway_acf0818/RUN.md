# 2026-11-12_004154Z_gateway_acf0818 — Go gateway: whole suite with race (workspace_diff)

- **Date (UTC) / duration:** 2026-11-12T00:41:54Z / 108.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** acf08184652c542a5a17aaa968c1becf88be4711 / claude/project-thread-zbymsc
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and every Go gateway package with the race detector after adding workspace_diff (fs-workspace 1.4.0) to the tool table, the registry and the Autopilot work-run tools; includes TestWorkspaceDiffRoute (viewer may call it, arguments forwarded unchanged, traversal refused before the node, 409 on a 1.3.0 node).

## How it was run

go vet ./... && go test ./... -race -count=1, Go 1.27.4

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 1 (packages); exit code 0; duration 108.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `acf08184652c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_004154Z_gateway_acf0818`
