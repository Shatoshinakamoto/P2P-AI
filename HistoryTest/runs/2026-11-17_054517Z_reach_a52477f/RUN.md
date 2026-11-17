# 2026-11-17_054517Z_reach_a52477f — Two-NAT hole punching test, cone scenario with packet capture: punch missed (test routers without a firewall)

- **Date (UTC) / duration:** 2026-11-17T05:45:17Z / not recorded
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** a52477f / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Diagnostic run of scripts/punch_nat_e2e.py --scenario cone --capture: why the QUIC punch through two MASQUERADE routers timed out in the first runs.

## How it was run

Windows PC, Docker Desktop. deploy/compose.punch-test.yml with tcpdump on both routers during the punch.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

9 passed, 3 failed: relay path, signaling and the signed answer worked; the QUIC handshake timed out. The capture shows the cause: the gateway's first probe reached router B before the dialer's own packet left it; router B accepted that probe to itself (no firewall), kept a connection-tracking entry for it, and so mapped the dialer's packet to the same peer to a different port (65312 instead of 33364). Router A then dropped the dialer's packets as unsolicited.

passed 9, failed 3, skipped not counted.

## Failures and analysis

Test setup, not product: the test routers accepted unsolicited packets to themselves, which home routers drop (their firewall drops the packet before the entry is kept). Fixed in 404c2cc by giving both routers a home-router firewall. Earlier attempts at 971639f and dfb1138 failed for other test-setup reasons (tls-init chmod order; busybox httpd missing) and found one product bug, fixed in 215e62e: the relay's handshake deadline cut its 'ERR timeout' answer mid-record (dialer saw 'bad record MAC'). Their logs were overwritten and are not archived. Follow-up: TTL-limited first probes would also cover NATs without such a firewall.

## Verdict: fail

the punch failed; the cause is the test routers, fixed in the next run

## How to reproduce

python scripts/punch_nat_e2e.py --scenario cone --capture --out ./out at commit a52477f

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/punchcap.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/punchcap-out/cone/agent-a.log`: log of the run
- `logs/punchcap-out/cone/agent-b.log`: log of the run
- `logs/punchcap-out/cone/relay.log`: log of the run
- `logs/punchcap-out/cone/router-a-nat.txt`: log of the run
- `logs/punchcap-out/cone/router-b-nat.txt`: log of the run
- `logs/punchcap-out/summary.json`: log of the run
- `logs/punchcap.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_054517Z_reach_a52477f`
