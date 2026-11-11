# 2026-11-11_185529Z_node-go_2660b37 — govulncheck of the Go node module (with the web runner) on Go 1.27.3, the toolchain of the pinned image: 1 standard-libr

- **Date (UTC) / duration:** 2026-11-11T18:55:29Z / 3.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** node-go (scan test)
- **Machine:** cloud container

## What was tested and why

A live vulnerability scan of P2P-AI-Nodes/Go (node, sandbox runner, egress proxy, web runner) against the Go vulnerability database, with the Go version of the pinned build image (golang:1.27-alpine, Go 1.27.3). The module has no third-party dependency, so only the standard library can be affected.

## How it was run

GOTOOLCHAIN=go1.27.3 govulncheck ./... in P2P-AI-Nodes/Go (govulncheck built from golang.org/x/vuln at its latest version on 2026-11-11). Exit code 3 means findings.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 3; duration 3.8 s.

## Failures and analysis

GO-2026-6859 (HTTP/1 server crash due to a MaxBytesReader header race in net/http), found in net/http@go1.27.3, fixed in net/http@go1.27.4. It is reachable in the egress proxy, the sandbox runner, the node's status server and the new web runner (all HTTP/1 servers; the web runner and the sandbox runner listen on a Unix socket that only the node can reach, the proxy on the internal network only). No CVSS or EPSS value was looked up; not checked against the CISA KEV list.

## Verdict: fail

The command ended with exit code 3.

## How to reproduce

cd P2P-AI-Nodes/Go && go install golang.org/x/vuln/cmd/govulncheck@latest && GOTOOLCHAIN=go1.27.3 govulncheck ./...

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_185529Z_node-go_2660b37`
