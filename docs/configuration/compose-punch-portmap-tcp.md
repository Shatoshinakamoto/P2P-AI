# `deploy/compose.punch-portmap-tcp.yml` (TCP direct path, test overlay)

## What it is
A TEST ONLY Compose overlay on [deploy/compose.punch-test.yml](compose-punch-test.md) and
[deploy/compose.punch-portmap.yml](compose-punch-portmap.md), for `scripts/punch_nat_e2e.py --scenario portmap-tcp|all`
([commands/punch-nat-e2e.md](../commands/punch-nat-e2e.md)). Router B drops every UDP datagram from its LAN, standing in
for a network that blocks UDP, and the gateway agent runs `--portmap auto --punch-tcp`, so the dialer's direct path
must be TLS over TCP through router A's TCP mapping (ADR-026 phase 4b,
[features/reach-portmap.md](../features/reach-portmap.md#21-the-tcp-direct-path-phase-4b---punch-tcp)). **Never deploy
it**: it uses documentation-range networks and router containers with `NET_ADMIN`.

* **Location:** `deploy/compose.punch-portmap-tcp.yml` (added 2026-11-23).
* **Format:** Compose Specification YAML.
* **Load order:** last: `-f deploy/compose.punch-test.yml -f deploy/compose.punch-portmap.yml -f deploy/compose.punch-portmap-tcp.yml`.
* **Reload:** the runner brings the project down with its volumes before and after the scenario.
* **Inputs:** those of the base file; the runner leaves `PUNCH_TEST_NAT_B_FLAGS` empty (router B's entrypoint here does
  not use it).
* **Secrets:** none.

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `router-b.entrypoint` | the base file's `MASQUERADE` (no `--random-fully`), `INPUT` drop and `FORWARD ... NEW,INVALID` drop, plus `FORWARD -s 10.81.2.0/24 -p udp -j DROP` | yes | No UDP leaves LAN B: the dialer's STUN, probes and QUIC are dropped, so only TCP can make a direct path. Only a drop rule is added; the router's firewall stays as strict as before. |
| `agent-a.command` | the base command plus `--portmap auto --punch-tcp` | yes | The agent opens its TLS-over-TCP listener on its punch port number and maps both that TCP port and its UDP punch port on router A (two leases, deleted on stop). |

Router A's miniupnpd settings come from the portmap overlay unchanged; its `allow 1024-65535 ...` rule covers both
protocols, and its firewall rule `FORWARD ... --ctstate DNAT -j ACCEPT` lets the mapped TCP connections in.

## Example

```bash
python3 scripts/punch_nat_e2e.py --scenario portmap-tcp --out ./punch-out
# By hand: both mappings on router A while the stack runs (--keep); the protocol shows as @nh,72,8 0x6 (TCP) and 0x11 (UDP).
docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml -f deploy/compose.punch-portmap.yml \
  -f deploy/compose.punch-portmap-tcp.yml exec router-a nft list chain inet filter prerouting_miniupnpd
```

## Security impact of misconfiguration
* Removing the UDP drop on router B makes QUIC win the race, and the scenario's `path=tcp` checks fail: the test then
  no longer proves the TCP path.
* Dropping `--punch-tcp` from `agent-a.command` leaves the dialer on the relay, which the scenario reports as a fail.
* The overlay must stay last in the load order: an earlier position lets the base file's `router-b` entrypoint win.
