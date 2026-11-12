# 2026-11-12_004342Z_security-scan_acf0818 — govulncheck: Go gateway and Go node (workspace_diff)

- **Date (UTC) / duration:** 2026-11-12T00:43:42Z / 4.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** acf08184652c542a5a17aaa968c1becf88be4711 / claude/project-thread-zbymsc
- **Area / components under test:** security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

Known vulnerabilities in the code paths and modules of the Go gateway and the Go node after fs-workspace 1.4.0; no dependency was added or updated.

## How it was run

govulncheck ./... in P2P-AI-Gateways/Go and in P2P-AI-Nodes/Go, Go 1.27.4

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 4.4 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_004342Z_security-scan_acf0818`
