# 2026-11-11_193250Z_egress_c9b6587 — Egress proxy check in real Docker, mode docs, image built with the Go 1.27.4 pin

- **Date (UTC) / duration:** 2026-11-11T19:32:50Z / 5.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** c9b658786c05c20f0592bab1f0a68f801ba1ee0d / claude/project-thread-zbymsc
- **Area / components under test:** egress (e2e test)
- **Machine:** cloud container

## What was tested and why

The egress proxy image rebuilt from the checkout with the new pinned golang image, then the proxy's own probe on the internal network: listed documentation hosts pass, everything else and every private address is refused.

## How it was run

docker compose -f deploy/compose.egress.yml up --build, mode docs (default); the probe's exit code is the run's. Docker 29, Compose v5, cloud container.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 5.5 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_193250Z_egress_c9b6587`
