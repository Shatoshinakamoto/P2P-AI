# 2026-11-11_184913Z_web-fetch_2660b37 — Web runner and node forwarding: every test by name (page to text, URL rules, fetch through a real egress proxy, signatur

- **Date (UTC) / duration:** 2026-11-11T18:49:13Z / 7.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (unit test)
- **Machine:** cloud container

## What was tested and why

The tests of the web runner (internal/webrunner) and of the node's web_fetch forwarding (internal/node, tests named Web). They cover: HTML to text and the dropping of hidden text and invisible characters; linear time on 18 hostile inputs of 2 MiB; the URL rules (IP literals in every spelling, local names, ports, credentials, schemes); fetching over TLS; redirects (same site only, never https to http, cross-host reported and not followed); refusals by a real egress proxy with a fake resolver; the dialer refusing every address but the proxy; time limit; the routing-table check; the signed-envelope rules of the socket API (replay, wrong key, wrong gateway, other command type, busy); and the node side (off by default, mode and origin policy, a runner that is not confined is refused before every fetch, bounded answer, only known error codes passed on, config validation).

## How it was run

go test ./internal/webrunner ./internal/node -race -count=1 -v -run with the web tests, in P2P-AI-Nodes/Go. The test servers and the proxy listen on loopback inside the test process; no internet is used.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 37, failed 0, skipped 0 (tests); exit code 0; duration 7.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

cd P2P-AI-Nodes/Go && go test ./internal/webrunner -race -count=1 -v && go test ./internal/node -race -count=1 -v -run 'Web'

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_184913Z_web-fetch_2660b37`
