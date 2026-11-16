# 2026-11-16_164130Z_reach_a211f5d — Relay path in containers (ADR-026 phase 1): egress, relay, gateway agent, verified TLS end to end

- **Date (UTC) / duration:** 2026-11-16T16:41:30Z / not recorded
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** a211f5d / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The reach image (p2preach 0.2.0 on scratch, UID 10008) and the egress image in gateway mode with P2P_EGRESS_REACH_RELAYS. A gateway agent with no inbound route holds an outbound tunnel to the relay; a client CONNECTs through egress to <id>.reach.p2p-ai.invalid:8090 and completes TLS verified for that name through both hops. Negatives: another relay name refused by egress (host_not_listed), wrong CA fails TLS (curl exit 60).

## How it was run

Windows PC, Docker Desktop. deploy/compose.reach-test.yml with throwaway keys and a self-signed certificate (not archived). run.ps1 builds, starts, runs curl.exe and collects logs, then removes everything.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Images built; reach image runs as 10008:10008, 9.6 MB. Registration ok; 2 dials ok through relay (724/1004 and 508/980 bytes); TLS validated against the relay name; egress refused the unlisted relay name; wrong CA failed. Logs carry gateway ids, ports and byte counts only.

passed 4, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Generate a throwaway cert for relay.test and <id>.reach.p2p-ai.invalid and a 64-hex gw.key, set REACH_TEST_DIR and REACH_TEST_ID, run run.ps1 (artifacts) or the commands in the compose file header.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/reach-ct-run.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/reach-ct-out.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_164130Z_reach_a211f5d`
