# 2026-11-11_235018Z_gateway_ea8a0c2 — govulncheck of the Go gateway module on Go 1.27.4, with web_fetch

- **Date (UTC) / duration:** 2026-11-11T23:50:18Z / 15.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ea8a0c2b5492a2fe4e2f52b30299aad38cd183a2 / claude/project-thread-zbymsc
- **Area / components under test:** gateway (scan test)
- **Machine:** cloud container

## What was tested and why

Known vulnerabilities in the code paths of the gateway module (standard library and modules) after the web toolkit was added; Go 1.27.4 is the version of the pinned build image.

## How it was run

GOTOOLCHAIN=go1.27.4 govulncheck ./... in P2P-AI-Gateways/Go against the live Go vulnerability database (vuln.go.dev).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 15.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ea8a0c2b5492` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_235018Z_gateway_ea8a0c2`
