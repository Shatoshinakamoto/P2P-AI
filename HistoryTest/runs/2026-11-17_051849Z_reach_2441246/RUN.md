# 2026-11-17_051849Z_reach_2441246 — Full node join to a gateway behind NAT through a reach relay (remote_gateway_e2e.py --via-reach, ADR-026)

- **Date (UTC) / duration:** 2026-11-17T05:18:49Z / not recorded
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 2441246 / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

A real volunteer node stack (setup.sh in remote mode) joins a gateway it knows only by its relay name <id>.reach.p2p-ai.invalid, through a reach relay, with no port forwarded: enrollment, admin approval, model listing, a chat, a restart that keeps the approval, and the gateway relay's target policy.

## How it was run

Windows PC, Docker Desktop, Git Bash. run.ps1 checks out the commit and runs python scripts/remote_gateway_e2e.py --replace --via-reach --out <out>. The script builds the Go gateway, gencert and p2preach from the checkout, makes the reach key with p2preach keygen, gives the gateway a one-day test certificate with the relay name, runs a throw-away p2preach relay (relay.test, own one-day CA) and p2preach serve --connect (forward 8090 to the gateway's node port) on the LAN address, runs setup.sh --gateway-url https://<relay name>:8090 --gateway-relays https://relay.test:<port> --no-start, and starts the stack with a test-only overlay that trusts the test relay CA and resolves relay.test to the LAN address. The mock Ollama serves mock-model:1b.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

21 passed, 0 failed: agent registered (signed); setup refuses a relay name without --gateway-relays and with --gateway-on-lan (exit 1) and writes nothing; setup writes the relay name as target and the relay list; the node attached over the relay with CA and pin checked, waited for approval, was approved, served the model; a chat went through; the gateway relay, the reach relay and the agent each logged the connections with bytes both ways and nothing refused; the stopped node went offline and came back still approved; from relay_internal only <relay name>:8090 opens (another port, another relay name, the relay itself, the gateway's LAN port, admin port, loopback, metadata and public sites get 403).

passed 21, failed 0, skipped not counted.

## Failures and analysis

An earlier attempt at 15fa415 failed at the first check: the agent was given the relay by its LAN address while the relay's name is relay.test, so the signed challenge named another relay and the agent refused it (bad challenge, fail closed as designed). Fixed by p2preach 0.2.2 serve --connect HOST:PORT, which changes only where to connect. That attempt's logs were overwritten by this run's out folder and are not archived.

## Verdict: pass

every check passed on the real stack

## How to reproduce

On a test machine with Go, Docker and Git Bash: python scripts/remote_gateway_e2e.py --replace --via-reach --out ./out

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/run.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/console.txt`: log of the run
- `logs/out/compose-up.log`: log of the run
- `logs/out/gateway-relay.log`: log of the run
- `logs/out/gateway.log`: log of the run
- `logs/out/p2p-node.log`: log of the run
- `logs/out/reach-agent.log`: log of the run
- `logs/out/reach-relay.log`: log of the run
- `logs/out/relay-probe.jsonl`: log of the run
- `logs/out/relay.log`: log of the run
- `logs/out/setup.log`: log of the run
- `logs/out/summary.json`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_051849Z_reach_2441246`
