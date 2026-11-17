# 2026-11-17_082900Z_reach_8691cfd — Phase 4 router mapping, first PC run of the portmap scenario: mapping works, punch fails

- **Date (UTC) / duration:** 2026-11-17T08:29:00Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** 8691cfd / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/punch_nat_e2e.py --scenario portmap: miniupnpd 2.3.10 on router A, NAT B symmetric, agent-a with --portmap auto.

## How it was run

Windows PC, Docker Desktop, images built from commit 8691cfd; python scripts/punch_nat_e2e.py --scenario portmap --out <out>.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

12 passed, 4 failed. The agent mapped its punch port with PCP (600 s) and deleted it on stop; router A held no mapping afterwards. Failed: the rule check (nft prints the protocol as a raw match, the runner looked for the word udp), the punch, the QUIC second download and the QUIC stream.

passed 12, failed 4, skipped not counted.

## Failures and analysis

Diagnosis with a kept stack and packet captures (not archived separately, the commands are in this note): B's QUIC Initials reached router A, were translated by the mapping and arrived in netns-a, but with the Docker LAN bridge's own address as source; quic-go answered that address, so the answers never reached B. Cause: Docker's host rule -s 198.18.0.0/24 ! -o <wan bridge> -j MASQUERADE rewrote every new flow forwarded into lan-a. Replies to flows the LAN started were not hit, so cone and rendezvous scenarios passed before. Fixed in b73cc5f (enable_ip_masquerade false on wan; nft raw protocol match). Not a product bug.

## Verdict: fail

No reason recorded.

## How to reproduce

git checkout 8691cfd && python scripts/punch_nat_e2e.py --scenario portmap

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/portmap-agent-a.log`: log of the run
- `logs/portmap-agent-b.log`: log of the run
- `logs/portmap-relay.log`: log of the run
- `logs/portmap-router-a.log`: log of the run
- `logs/runner-output.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_082900Z_reach_8691cfd`
