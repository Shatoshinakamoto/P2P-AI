# `deploy/compose.punch-portmap.yml` (router port mapping, test overlay)

## What it is
A TEST ONLY Compose overlay on [deploy/compose.punch-test.yml](compose-punch-test.md), for
`scripts/punch_nat_e2e.py --scenario portmap|all` ([commands/punch-nat-e2e.md](../commands/punch-nat-e2e.md)). Router A
becomes a home router that speaks PCP and NAT-PMP (miniupnpd), NAT B is symmetric, and the gateway agent maps its punch
port with `--portmap auto` (ADR-026 phase 4, [features/reach-portmap.md](../features/reach-portmap.md)). **Never deploy
it**: it uses documentation-range networks and a router container with `NET_ADMIN`.

* **Location:** `deploy/compose.punch-portmap.yml`.
* **Format:** Compose Specification YAML; `$$` escapes a shell `$` from Compose interpolation.
* **Load order:** last: `-f deploy/compose.punch-test.yml -f deploy/compose.punch-portmap.yml`.
* **Reload:** the runner brings the project down with its volumes before and after the scenario.
* **Inputs:** those of the base file; the runner sets `PUNCH_TEST_NAT_B_FLAGS=--random-fully`.
* **Secrets:** none. The miniupnpd `uuid` is a fixed test value with no meaning outside the test.

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `router-a.entrypoint` (iptables) | the base file's `MASQUERADE` and `INPUT` drop, plus `FORWARD ... --ctstate DNAT -j ACCEPT` before the `NEW,INVALID` drop | yes | The home router's firewall stays: from the wan only replies and what a mapping translated get in. |
| `router-a.entrypoint` (nft) | table `inet filter`, chains `forward` (policy accept), `miniupnpd`, `prerouting`, `postrouting`, `prerouting_miniupnpd`, `postrouting_miniupnpd` | yes | miniupnpd's default chains, made by hand because the packaged `nft_init.sh` creates `forward` with policy drop, which would cut the test's other traffic. |
| `ext_ifname`, `listening_ip` | the interfaces holding 198.18.0.21 and 10.81.1.2, found at start | yes | Mapping requests are served on the LAN side only. |
| `ext_ip=198.18.0.21`, `ext_allow_private_ipv4=yes` | | yes | The test "internet" is the RFC 2544 range, which miniupnpd counts as reserved; without these it would refuse every mapping. It still logs that it ignores `ext_ip` and uses the interface address. |
| `enable_pcp_pmp=yes`, `enable_upnp=no` | | yes | PCP and NAT-PMP only; no UPnP IGD (decision Q4a; UPnP HTTP is where miniupnpd's recent flaws were). |
| `secure_mode=yes` | | yes | A LAN host may map only to its own address. |
| `min_lifetime=120`, `max_lifetime=86400` | | no | miniupnpd's lease bounds; the agent asks for 600 s. |
| `allow 1024-65535 10.81.1.0/24 1024-65535`, `deny 0-65535 0.0.0.0/0 0-65535` | | yes | Only unprivileged ports, only for the test LAN. |
| `agent-a.command` | the base command plus `--portmap auto` | yes | The agent reads its default route (router A) and maps its punch socket's UDP port. |

## Example

```bash
python3 scripts/punch_nat_e2e.py --scenario portmap --out ./punch-out
# By hand: the mapping on router A while the stack runs (--keep).
docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml -f deploy/compose.punch-portmap.yml \
  exec router-a nft list chain inet filter prerouting_miniupnpd
```

## Security impact of misconfiguration
* Turning on `enable_upnp` would add miniupnpd's HTTP and SSDP service, which the test does not need and which is the
  part with the past flaws.
* Dropping `secure_mode` would let one LAN host map ports to another.
* Removing the `DNAT` accept rule makes every mapping useless (the firewall drops the forwarded packets); removing the
  `NEW,INVALID` drop turns router A into an open NAT and the test proves nothing.
