# 2026-11-11_192547Z_node-go_c9b6587 — govulncheck of the Go node module on Go 1.27.4

- **Date (UTC) / duration:** 2026-11-11T19:25:47Z / 2.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c9b658786c05c20f0592bab1f0a68f801ba1ee0d / claude/project-thread-zbymsc
- **Area / components under test:** node-go (scan test)
- **Machine:** cloud container

## What was tested and why

Vulnerability scan of the node module (node, sandbox runner, egress proxy, web runner; source mode) with the Go version of the new pinned build image. On Go 1.27.3 the scan reported GO-2026-6859 (run 2026-11-11_185529Z_node-go_2660b37).

## How it was run

govulncheck v1.9.0 with GOTOOLCHAIN=go1.27.4 against the live Go vulnerability database, ./... of P2P-AI-Nodes/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && GOTOOLCHAIN=go1.27.4 govulncheck ./...

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_192547Z_node-go_c9b6587`
