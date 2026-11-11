# 2026-11-11_134613Z_egress_622c3a8 — Egress proxy in Docker, mode docs: probe from the internal network

- **Date (UTC) / duration:** 2026-11-11T13:46:13Z / 26.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 622c3a8ccd6e1303471f0cf4cd74b5df43872954 / claude/project-thread-zbymsc
- **Area / components under test:** egress (e2e test)
- **Machine:** cloud container

## What was tested and why

The real proxy image between an internal Docker network and an ordinary one, and the probe container on the internal network only. Checks: no direct connection to public addresses, no outside DNS on the internal network, the proxy refuses private, loopback and metadata addresses, host.docker.internal, localhost, its own service name and ports 22, 3389, 8080, refuses a host that is not on the docs allow-list, and gives an allowed host (docs.python.org) a tunnel. Private test addresses in the log are blanked by the recorder.

## How it was run

docker compose -f deploy/compose.egress.yml up --build --abort-on-container-exit --exit-code-from egress-check, default settings (P2P_EGRESS_MODE=docs), then down. Images built from this commit. Linux Docker engine in the cloud container; Docker Desktop on Windows is not covered by this run.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 26.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

docker compose -f deploy/compose.egress.yml up --build --abort-on-container-exit --exit-code-from egress-check; docker compose -f deploy/compose.egress.yml down

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_134613Z_egress_622c3a8`
