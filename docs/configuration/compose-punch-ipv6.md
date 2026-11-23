# `deploy/compose.punch-ipv6.yml` (IPv6 direct path, test overlay)

## What it is
A TEST ONLY Compose overlay on [deploy/compose.punch-test.yml](compose-punch-test.md), for
`scripts/punch_nat_e2e.py --scenario ipv6|all` ([commands/punch-nat-e2e.md](../commands/punch-nat-e2e.md)). It makes
every test network dual-stack and proves the IPv6 direct path of ADR-026 rank 8
([features/nat-traversal-design.md](../features/nat-traversal-design.md), "IPv6 direct path"): no NAT, two home
routers' stateful IPv6 firewalls, and a punch over IPv6. **Never deploy it**: it uses documentation-range networks and
router containers with `NET_ADMIN`.

* **Location:** `deploy/compose.punch-ipv6.yml` (added 2026-11-23).
* **Format:** Compose Specification YAML; uses `!reset` and `!override` (Compose 2.24+).
* **Load order:** last: `-f deploy/compose.punch-test.yml -f deploy/compose.punch-ipv6.yml`.
* **Reload:** the runner brings the project down with its volumes before and after the scenario.
* **Inputs:** those of the base file. **Secrets:** none.

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `networks.*.enable_ipv6`, `ipam.config` | wan `2001:db8:f::/64`, lan-a `2001:db8:a::/64`, lan-b `2001:db8:b::/64`, next to the base IPv4 subnets | yes | RFC 3849 documentation prefixes: global unicast to the code, never routed on the real internet. |
| `relay-ns` | helper with `NET_ADMIN`, wan `198.18.0.10` and `2001:db8:f::10`, routes to both LAN prefixes via the routers | yes | Holds the relay's network namespace. Without NAT the relay must route its answers back to each LAN; the relay itself keeps the base hardening. |
| `relay.networks: !reset {}`, `network_mode: service:relay-ns` | | yes | The relay runs inside `relay-ns`'s namespace. |
| `router-a`, `router-b` `sysctls` | `net.ipv6.conf.all.forwarding: "1"` | yes | The routers forward IPv6. |
| `router-a`, `router-b` `entrypoint` | the base IPv4 rules; `ip6tables` INPUT drop of new UDP from the wan; FORWARD drop of new or invalid packets from the wan into the LAN; a counting UDP accept rule for the LAN's own traffic; a route to the other LAN's prefix | yes | A home router's IPv6 firewall: only replies (and what the punch opened) get in. Router B also drops all IPv4 UDP from its LAN, so no IPv4 punch can succeed. The driver reads router B's accept counter to prove that the direct path used IPv6. |
| `netns-a`, `netns-b` `extra_hosts: !override` | `relay.test=2001:db8:f::10` only | yes | Both agents reach the relay (TLS and STUN) over IPv6, so the relay sees the dialer's own IPv6 address and passes it on (risk R4). |
| `netns-a`, `netns-b` `entrypoint` | IPv4 and IPv6 default routes via their router | yes | All traffic of the agents goes through the routers. |

## Example

```bash
python3 scripts/punch_nat_e2e.py --scenario ipv6 --out ./punch-out
# By hand, with --keep: router B's IPv6 counters.
docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml -f deploy/compose.punch-ipv6.yml \
  exec router-b ip6tables -L FORWARD -v -n -x
```

## Security impact of misconfiguration
* Removing the FORWARD drop rules turns the routers into open IPv6 routers, and the test no longer proves a punch.
* Adding the IPv4 `relay.test` entry back lets the agents signal over IPv4; the dialer's IPv6 address is then dropped by
  the relay (R4) and the scenario fails.
* Docker without IPv6 support for user networks fails at "stack up"; record such a run as **invalid**, not as a fail
  of the product.
