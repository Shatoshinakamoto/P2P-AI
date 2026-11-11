# 2026-11-11_134640Z_egress_622c3a8 — Egress proxy in Docker, mode open: a public name that resolves to a private address

- **Date (UTC) / duration:** 2026-11-11T13:46:40Z / 6.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 622c3a8ccd6e1303471f0cf4cd74b5df43872954 / claude/project-thread-zbymsc
- **Area / components under test:** egress (e2e test)
- **Machine:** cloud container

## What was tested and why

Same stack in mode open. Extra check against real DNS: a public DNS name whose answer is a private address (a wildcard DNS service name for a 192.168 address) must be refused by the address rule, not by the name rule. The allowed host must still get a tunnel.

## How it was run

P2P_EGRESS_MODE=open, P2P_EGRESS_PROBE_UNLISTED=- (no allow-list in this mode), P2P_EGRESS_PROBE_PRIVATE set to the wildcard DNS name; docker compose up with --exit-code-from egress-check, then down. Depends on a third-party DNS service answering; resolve_failed would also count as refused.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 6.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

P2P_EGRESS_MODE=open P2P_EGRESS_PROBE_UNLISTED=- P2P_EGRESS_PROBE_PRIVATE=192.168.1.1.nip.io docker compose -f deploy/compose.egress.yml up --build --abort-on-container-exit --exit-code-from egress-check

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_134640Z_egress_622c3a8`
