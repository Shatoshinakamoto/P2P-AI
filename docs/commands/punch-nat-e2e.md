# `scripts/punch_nat_e2e.py`

Purpose: prove hole punching through two NATs (ADR-026 phase 2) with the real `p2p-ai/reach` image, in containers on
one machine. It runs [deploy/compose.punch-test.yml](../configuration/compose-punch-test.md) from a clean stack once
per scenario:

| Scenario | NAT B | Must happen |
|---|---|---|
| `cone` | `MASQUERADE` (one public port per socket) | first 4 MiB download through the relay; the punch succeeds; the second download goes over QUIC (`path=quic`); the gateway agent serves a QUIC stream; the relay logs the punch |
| `symmetric` | `MASQUERADE --random-fully` (a new port per destination) | the punch fails cleanly; both downloads go through the relay |
| `rendezvous` (phase 3b) | `MASQUERADE` | no relay at all ([overlay](../configuration/compose-punch-rendezvous.md)): the gateway agent registers at `p2preach rendezvous` with a signed registration; the first download already goes over the punched QUIC path; the rendezvous logs a carried connect; the second download goes over QUIC too |
| `rendezvous-dir` (phase 3b) | `MASQUERADE` | the same with the TypeScript discovery directory (`DIRECTORY_REACH_RENDEZVOUS=on`) as the rendezvous, which proves the Go agents and the TypeScript server interoperate |
| `python-cone`, `python-symmetric` (phase 2b) | as `cone`, `symmetric` | agent-b is the Python node's own dialer (`p2pnode/reach.py` + `reach_quic.py`, aioquic) instead of `p2preach dial` ([overlay](../configuration/compose-punch-python.md)); the relay and the gateway agent stay Go; the same checks as `cone` and `symmetric`, so this proves interop through two real NATs |
| `portmap` (phase 4) | `MASQUERADE --random-fully` (symmetric) | router A runs miniupnpd ([overlay](../configuration/compose-punch-portmap.md)) and the gateway agent runs `--portmap auto`: it maps its punch port (PCP or NAT-PMP); router A holds exactly one UDP mapping to the agent; the punch succeeds although NAT B is symmetric and the second download goes over QUIC; after `docker compose stop agent-a` the agent logs the delete and router A holds no mapping |
| `ipv6` (rank 8) | IPv4 UDP dropped; IPv6 not translated, stateful firewall | every network is dual-stack with an RFC 3849 subnet ([overlay](../configuration/compose-punch-ipv6.md)); both routers forward IPv6 with a home router's firewall; the agents reach the relay over IPv6 only; the punch succeeds over IPv6 (router B's IPv6 UDP counter is above 0) and the second download goes over QUIC; no address in the logs. Needs IPv6 networks in Docker (Docker Desktop: on by default for user networks in recent versions) |
| `portmap-tcp` (phase 4b) | `MASQUERADE`, and **all UDP from LAN B dropped** | router A runs miniupnpd and the gateway agent runs `--portmap auto --punch-tcp` ([overlay](../configuration/compose-punch-portmap-tcp.md)): it opens its TCP listener and maps both its UDP and TCP port; router A holds exactly those two mappings; the punch succeeds with `path=tcp` although the dialer cannot send UDP; the second download goes over TLS over TCP; the gateway agent serves a TCP stream; no QUIC path is used; after the stop both mappings are deleted and router A holds none |

Every scenario also checks that no address appears in the agents' or the relay's logs (CWE-532).

## Synopsis

```
python3 scripts/punch_nat_e2e.py [--scenario cone|symmetric|both|rendezvous|rendezvous-dir|portmap|portmap-tcp|ipv6|python-cone|python-symmetric|python|all] [--no-build] [--out DIR] [--keep] [--capture]
```

| Flag | Default | Allowed | What it does | Security |
|---|---|---|---|---|
| `--scenario` | `both` | `cone`, `symmetric`, `both` (the two relay scenarios), `rendezvous`, `rendezvous-dir`, `portmap`, `portmap-tcp`, `ipv6`, `python-cone`, `python-symmetric`, `python` (the two Python scenarios), `all` (all nine) | Which scenarios run, each from a clean stack | none |
| `--no-build` | off | | Uses `p2p-ai/reach:dev` and `p2p-ai/punch-test:dev` as they are | Make sure they are from this checkout |
| `--out` | none | a folder | Writes each scenario's container logs, the routers' NAT rules, packet counters and UDP connection-tracking entries, and `summary.json` | Only the test networks' documentation-range addresses appear; no key is ever logged |
| `--keep` | off | | Leaves the last stack running (`docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml down -v` to remove it) | throw-away keys stay in its volumes until then |
| `--capture` | off | | Records the routers' UDP packets with tcpdump into `--out` (diagnostics) | the routers already hold `NET_RAW`; nothing else gets it |
| `-h`, `--help` | | | Usage | none |

Exit codes: 0 every check passed, 1 a check failed, 2 setup error (no Docker Compose). Needs: Python 3.9+, Docker
with Compose 2.24+ (Linux Docker Engine or Docker Desktop). No root on the host. Environment read: `PATH`, Docker's
own settings. Each scenario sets `PUNCH_TEST_ID`, `PUNCH_TEST_NAT_B_FLAGS` and `PUNCH_TEST_RV` for Compose itself.

## Examples

```
# Basic: both scenarios, images built from this checkout.
python3 scripts/punch_nat_e2e.py
# Common: keep the evidence for HistoryTest.
python3 scripts/punch_nat_e2e.py --out ./punch-out
# Advanced: diagnose a failing punch with a packet capture on both routers.
python3 scripts/punch_nat_e2e.py --scenario cone --capture --out ./punch-out
# Phase 3b and 4: all five scenarios, including the two with no relay and the router mapping.
python3 scripts/punch_nat_e2e.py --scenario all --out ./punch-out
# Phase 4 only: a PCP router on side A, a symmetric NAT on side B.
python3 scripts/punch_nat_e2e.py --scenario portmap --out ./punch-out
```

## Security

Argument lists only (CWE-78). Everything runs on throw-away Docker networks; the relay certificate and the gateway key
are made inside volumes by one-shot services and removed with the stack (`down -v`, also after a failure, CWE-459).
Nothing is published on the host. See the Compose page for each container's privileges.

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `cone`: the punch fails with `no recent network activity` | The routers accept unsolicited packets to themselves, so an early probe blocks the port the NAT wanted (connection-tracking collision) | Keep the routers' `INPUT` drop rule (in the Compose file); see the diagnostic run below |
| `images build` fails | Docker Hub rate limit or no network for `apk` | Retry later, or build once and use `--no-build` |
| `portmap`: the agent maps, B's packets reach the agent, but the punch times out | the Docker host masquerades new flows into the LAN (the `wan` network lost `enable_ip_masquerade: "false"`) | keep that option in the base Compose file |
| the first download fails at once, then everything is one step late | the dialer was not listening yet (the Python dialer starts about 1 s after its container) | the runner waits for the dialer's listening line (`reaches ...` or `in-process`); keep that check before the first download |
| the stack does not start | another `p2p-punch-test` project still runs | `docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml down -v` |

## Test evidence

- [HistoryTest/runs/2026-11-17_054517Z_reach_404c2cc](../../HistoryTest/runs/2026-11-17_054517Z_reach_404c2cc/RUN.md):
  Windows PC, Docker Desktop, both scenarios, 22 of 22.
- [HistoryTest/runs/2026-11-17_054517Z_reach_a52477f](../../HistoryTest/runs/2026-11-17_054517Z_reach_a52477f/RUN.md):
  the diagnostic `--capture` run (fail) that found the test routers' missing firewall.
- [HistoryTest/runs/2026-11-23_075205Z_reach-gateway_d22563d](../../HistoryTest/runs/2026-11-23_075205Z_reach-gateway_d22563d/RUN.md):
  PC, Docker Desktop 29.9.2, 2026-11-23, `--scenario all`: 131 passed, 0 failed, including `ipv6` and the phase 5b
  log check (the run is partial because of one Windows Go unit test, fixed after it).
- [HistoryTest/runs/2026-11-17_080321Z_reach_a773b6e](../../HistoryTest/runs/2026-11-17_080321Z_reach_a773b6e/RUN.md):
  Windows PC, phase 3b, all four scenarios (two with no relay), 50 of 50.
- [HistoryTest/runs/2026-11-17_084400Z_reach_b73cc5f](../../HistoryTest/runs/2026-11-17_084400Z_reach_b73cc5f/RUN.md):
  Windows PC, phase 4, all five scenarios (with the PCP router and a symmetric NAT B), 66 of 66.
- [HistoryTest/runs/2026-11-17_131246Z_reach_dc65c3c](../../HistoryTest/runs/2026-11-17_131246Z_reach_dc65c3c/RUN.md):
  Windows PC, phase 2b, all seven scenarios (with the Python node's dialer behind NAT B), 93 of 93.
- [HistoryTest/runs/2026-11-17_130756Z_reach_31c6d19](../../HistoryTest/runs/2026-11-17_130756Z_reach_31c6d19/RUN.md):
  the first Python try (fail, 13 of 22): the first download ran before the Python dialer listened.
- [HistoryTest/runs/2026-11-17_082900Z_reach_8691cfd](../../HistoryTest/runs/2026-11-17_082900Z_reach_8691cfd/RUN.md):
  the first `portmap` try (fail) that found the test network's host masquerade.
