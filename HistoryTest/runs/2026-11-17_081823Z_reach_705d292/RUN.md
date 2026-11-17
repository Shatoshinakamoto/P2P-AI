# 2026-11-17_081823Z_reach_705d292 — remote_gateway_e2e --via-reach with a rendezvous: full node join through a relay, setup.sh --gateway-rendezvous

- **Date (UTC) / duration:** 2026-11-17T08:18:23Z / not recorded
- **Requested by / task or thread:** ADR-026 phase 3b: rendezvous in volunteer setup
- **Commit / branch / PR:** 705d292 / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The volunteer setup path for the new rendezvous options. A real volunteer stack joins a gateway behind NAT by its relay name through a reach relay, as before, and now with a p2preach rendezvous next to the relay: the gateway agent registers there too (serve --rendezvous), setup.sh refuses --gateway-rendezvous without --gateway-relays, writes P2P_RELAY_REACH_RENDEZVOUS, and the node's gateway relay starts with P2P_EGRESS_REACH_RENDEZVOUS set.

## How it was run

Windows PC, Docker Desktop, Git Bash, hidden window: python scripts/remote_gateway_e2e.py --replace --via-reach --out rgw-out. Go gateway, gencert and p2preach built from the checkout; throw-away relay, rendezvous and agent on the LAN address; setup.sh --gateway-url https://<relay name>:8090 --gateway-relays https://relay.test:<port> --gateway-rendezvous https://relay.test:<port> --no-start, then the stack with the test-only overlay.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `PC D:\p2p-ai-ci\rgw-out` on 2026-11-17T08:18:23Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

24 of 24: both registrations (relay and rendezvous, signed), three setup.sh refusals including the new one, the .env values, node attach, approval, model listing and a chat through the relay, relay and agent logs with bytes both ways, node restart still approved, and the relay probe refusing every other target. The node's sidecar logged a punch attempt that ended with 'no usable gateway candidate': expected on one LAN, where the gateway agent's only candidates are private addresses the container cannot use as peers; the relay carried every connection, as designed.

passed 24, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Every check passed.

## How to reproduce

python scripts/remote_gateway_e2e.py --replace --via-reach --out rgw-out

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rgwout/compose-up.log`: other evidence
- `artifacts/rgwout/console.log`: other evidence
- `artifacts/rgwout/gateway-relay.log`: other evidence
- `artifacts/rgwout/gateway.log`: other evidence
- `artifacts/rgwout/p2p-node.log`: other evidence
- `artifacts/rgwout/reach-agent.log`: other evidence
- `artifacts/rgwout/reach-relay.log`: other evidence
- `artifacts/rgwout/reach-rendezvous.log`: other evidence
- `artifacts/rgwout/relay-probe.jsonl`: other evidence
- `artifacts/rgwout/relay.log`: other evidence
- `artifacts/rgwout/setup.log`: other evidence
- `artifacts/rgwout/summary.json`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/console.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_081823Z_reach_705d292`
