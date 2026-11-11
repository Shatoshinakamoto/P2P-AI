# 2026-11-11_185533Z_node-go_2660b37 — govulncheck of the Go node module (with the web runner) on Go 1.27.4: no vulnerabilities found

- **Date (UTC) / duration:** 2026-11-11T18:55:33Z / 2.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** node-go (scan test)
- **Machine:** cloud container

## What was tested and why

The same live scan with Go 1.27.4, the version that fixes GO-2026-6859. It shows that updating the pinned toolchain image removes the only finding and that the web runner adds no other.

## How it was run

GOTOOLCHAIN=go1.27.4 govulncheck ./... in P2P-AI-Nodes/Go.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && GOTOOLCHAIN=go1.27.4 govulncheck ./...

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_185533Z_node-go_2660b37`
