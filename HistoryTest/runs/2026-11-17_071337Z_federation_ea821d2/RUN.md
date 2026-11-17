# 2026-11-17_071337Z_federation_ea821d2 — docker-federation --via-reach: hub behind one NAT, members behind another, member links through a relay (pass)

- **Date (UTC) / duration:** 2026-11-17T07:13:37Z / not recorded
- **Requested by / task or thread:** ADR-026 phase 3a: hubs behind NAT
- **Commit / branch / PR:** ea821d2 / claude/project-thread-vldxj2
- **Area / components under test:** federation (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

A federation hub behind NAT, reached by two member gateways behind another NAT only through a p2preach relay (GATEWAY_FEDERATION_PROXY to the reach sidecar). This covers approval, effective trust, routing, revocation and a hub restart, plus checks that the relay path carried the links. It reruns the test after the log check was narrowed in ea821d2.

## How it was run

On the PC, in a hidden window: python -I scripts/p2p.py docker-federation --via-reach --report report.json --logs logs. The images were built from the checkout (Docker Desktop, Compose v5). The overlay is deploy/compose.federation-reach.yml.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC D:\p2p-ai-ci\fedreach` on 2026-11-17T07:13:37Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

All five federation phases passed: setup 13/13, pending 12/12, routed 13/13, revoke 8/8, restart 6/6 (52 checks). Relay path checks, 4/4: the hub agent registered at the relay; the sidecar carried links to the hub's relay name; the relay carried a finished member link; no test-network address in the logs of the relay, the agents or the member gateways. The hole punch to the hub succeeded, so later links went over QUIC. Cleanup removed the stack and its volumes.

passed 56, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Every check passed.

## How to reproduce

python scripts/p2p.py docker-federation --via-reach --report report.json --logs logs

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/err.txt`: log of the run
- `logs/logs/p2p-ai-fed-1e566452837c.log`: log of the run
- `logs/out.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/report.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_071337Z_federation_ea821d2`
