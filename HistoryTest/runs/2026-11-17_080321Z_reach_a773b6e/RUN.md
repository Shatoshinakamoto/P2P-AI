# 2026-11-17_080321Z_reach_a773b6e — punch_nat_e2e --scenario all: relay punch (cone, symmetric) and no-relay rendezvous punch (Go rendezvous, TypeScript dir

- **Date (UTC) / duration:** 2026-11-17T08:03:21Z / not recorded
- **Requested by / task or thread:** ADR-026 phase 3b: rendezvous fallback
- **Commit / branch / PR:** a773b6e / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Hole punching through two NATs in containers. cone and symmetric re-check phase 2 with the relay. rendezvous and rendezvous-dir are new (phase 3b): no relay at all, the agents signal through p2preach rendezvous (Go) or the TypeScript discovery directory with DIRECTORY_REACH_RENDEZVOUS=on, and get their public address from p2preach stun-serve. This proves the HTTPS rendezvous alone can carry the punch, and that the Go agents and the TypeScript server speak the same protocol.

## How it was run

On the PC in a hidden window: python scripts/punch_nat_e2e.py --scenario all --out rv-out. Images built from the checkout (Docker 29.9.2). Overlay deploy/compose.punch-rendezvous.yml for the rendezvous scenarios.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC D:\p2p-ai-ci\rv-out` on 2026-11-17T08:03:21Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

cone 12/12, symmetric 10/10, rendezvous 14/14, rendezvous-dir 14/14. In both rendezvous scenarios the gateway agent registered with a signed registration, the first connection already went over the punched QUIC path, the rendezvous logged a carried connect, the gateway agent served QUIC streams, and no test-network address appeared in the agents' or rendezvous's logs. Downloads of 4 MiB took about 0.2 s each.

passed 50, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Every check passed.

## How to reproduce

python scripts/punch_nat_e2e.py --scenario all --out rv-out

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/cone/agent-a.log`: other evidence
- `artifacts/cone/agent-b.log`: other evidence
- `artifacts/cone/relay.log`: other evidence
- `artifacts/cone/router-a-nat.txt`: other evidence
- `artifacts/cone/router-a.log`: other evidence
- `artifacts/cone/router-b-nat.txt`: other evidence
- `artifacts/cone/router-b.log`: other evidence
- `artifacts/cone/web-a.log`: other evidence
- `artifacts/rendezvous-dir/agent-a.log`: other evidence
- `artifacts/rendezvous-dir/agent-b.log`: other evidence
- `artifacts/rendezvous-dir/directory.log`: other evidence
- `artifacts/rendezvous-dir/router-a-nat.txt`: other evidence
- `artifacts/rendezvous-dir/router-a.log`: other evidence
- `artifacts/rendezvous-dir/router-b-nat.txt`: other evidence
- `artifacts/rendezvous-dir/router-b.log`: other evidence
- `artifacts/rendezvous-dir/stun.log`: other evidence
- `artifacts/rendezvous-dir/web-a.log`: other evidence
- `artifacts/rendezvous/agent-a.log`: other evidence
- `artifacts/rendezvous/agent-b.log`: other evidence
- `artifacts/rendezvous/rendezvous.log`: other evidence
- `artifacts/rendezvous/router-a-nat.txt`: other evidence
- `artifacts/rendezvous/router-a.log`: other evidence
- `artifacts/rendezvous/router-b-nat.txt`: other evidence
- `artifacts/rendezvous/router-b.log`: other evidence
- `artifacts/rendezvous/stun.log`: other evidence
- `artifacts/rendezvous/web-a.log`: other evidence
- `artifacts/symmetric/agent-a.log`: other evidence
- `artifacts/symmetric/agent-b.log`: other evidence
- `artifacts/symmetric/relay.log`: other evidence
- `artifacts/symmetric/router-a-nat.txt`: other evidence
- `artifacts/symmetric/router-a.log`: other evidence
- `artifacts/symmetric/router-b-nat.txt`: other evidence
- `artifacts/symmetric/router-b.log`: other evidence
- `artifacts/symmetric/web-a.log`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/console.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 8 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_080321Z_reach_a773b6e`
