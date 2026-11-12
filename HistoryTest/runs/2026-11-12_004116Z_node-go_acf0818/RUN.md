# 2026-11-12_004116Z_node-go_acf0818 — Go node: whole suite (fs-workspace 1.4.0, workspace_diff)

- **Date (UTC) / duration:** 2026-11-12T00:41:16Z / 27.0 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** acf08184652c542a5a17aaa968c1becf88be4711 / claude/project-thread-zbymsc
- **Area / components under test:** node-go (unit test)
- **Machine:** cloud container

## What was tested and why

go vet and every Go node package after fs-workspace 1.4.0: the pinned manifest digest, the tools capability (16 tools, 9 read-only), and workspace_diff through the signed workspace_tool command with the real toolkit (a diff after a write, a traversal path refused by the node, refused on a job workspace, allowed on a read-only node).

## How it was run

go vet ./... && go test ./... -count=1 in P2P-AI-Nodes/Go, Go 1.27.4, Node.js v22.23.4 for the toolkit

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 6 (packages); exit code 0; duration 27.0 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_004116Z_node-go_acf0818`
