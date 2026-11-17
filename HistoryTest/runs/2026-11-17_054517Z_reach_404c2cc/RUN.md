# 2026-11-17_054517Z_reach_404c2cc — Hole punching through two NATs in containers: direct QUIC path with cone NATs, clean relay fallback with a symmetric NAT

- **Date (UTC) / duration:** 2026-11-17T05:45:17Z / not recorded
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 404c2cc / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

p2preach 0.3.0 serve behind NAT A and dial behind NAT B (both the real p2p-ai/reach image) find a direct QUIC path after the first relayed connection, and fall back cleanly when one NAT is symmetric.

## How it was run

Windows PC, Docker Desktop 29.9.2. scripts/punch_nat_e2e.py runs deploy/compose.punch-test.yml twice from a clean stack: cone (both routers MASQUERADE with a home-router firewall) and symmetric (router B with --random-fully). A throw-away relay certificate and gateway key are made inside volumes. A 4 MiB file is fetched twice through the dial forwarder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

22 passed, 0 failed. Cone: first download through the relay, punch succeeded in 17 ms, second download over QUIC (path=quic in the dial log), the gateway agent served a QUIC stream to its forwarded port, the relay logged the punch. Symmetric: the punch failed cleanly (QUIC handshake timeout), both downloads went through the relay. No address in the agents' or relay's logs. Downloads took about 0.2 s each on this local bridge either way (no bandwidth difference expected here: the relay is on the same host).

passed 22, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

every check passed in both scenarios

## How to reproduce

On a machine with Docker: python scripts/punch_nat_e2e.py --out ./out

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/punch.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/punch-console.txt`: log of the run
- `logs/punch-out/cone/agent-a.log`: log of the run
- `logs/punch-out/cone/agent-b.log`: log of the run
- `logs/punch-out/cone/relay.log`: log of the run
- `logs/punch-out/cone/router-a-nat.txt`: log of the run
- `logs/punch-out/cone/router-a.log`: log of the run
- `logs/punch-out/cone/router-b-nat.txt`: log of the run
- `logs/punch-out/cone/router-b.log`: log of the run
- `logs/punch-out/cone/web-a.log`: log of the run
- `logs/punch-out/summary.json`: log of the run
- `logs/punch-out/symmetric/agent-a.log`: log of the run
- `logs/punch-out/symmetric/agent-b.log`: log of the run
- `logs/punch-out/symmetric/relay.log`: log of the run
- `logs/punch-out/symmetric/router-a-nat.txt`: log of the run
- `logs/punch-out/symmetric/router-a.log`: log of the run
- `logs/punch-out/symmetric/router-b-nat.txt`: log of the run
- `logs/punch-out/symmetric/router-b.log`: log of the run
- `logs/punch-out/symmetric/web-a.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 4 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_054517Z_reach_404c2cc`
