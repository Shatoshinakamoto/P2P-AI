# `deploy/compose.federation-reach.yml` (federation through a relay, test overlay)

## What it is
A test-only Compose overlay on `deploy/compose.yml` and `deploy/compose.federation.yml`, for `scripts/p2p.py docker-federation --via-reach` ([commands/p2p-docker-federation.md](../commands/p2p-docker-federation.md#through-a-relay---via-reach)). It puts the federation hub behind one NAT and both member gateways behind another, with a `p2preach` relay on a pretend internet between them. The members reach the hub only through the relay (ADR-026 phase 3, [features/nat-traversal-design.md](../features/nat-traversal-design.md#48-the-gateway-of-gateways-hub-and-hubs-behind-nat)). It is not a deployment file. A real hub behind NAT runs `p2preach serve` as in [commands/p2preach.md](../commands/p2preach.md), and real members set `GATEWAY_FEDERATION_PROXY` as in [features/federation-member.md](../features/federation-member.md).

* **Location:** `deploy/compose.federation-reach.yml`.
* **Format:** Compose Specification YAML with the `!reset` and `!override` merge tags (Docker Compose v5.6.1 tested).
* **Load order:** last: `-f deploy/compose.yml -f deploy/compose.federation.yml -f deploy/compose.federation-reach.yml`.
* **Profiles:** `reach-keygen` and `reach-tls-init` are one-shots in profile `test-fed`, like `fed-init`.
* **Reload:** the runner builds a fresh project for every run.
* **Secrets:** none in this file. The hub's reach key is made by `p2preach keygen` in a container with no network, owner-only, in the `hub_reach_key` volume. The relay's throw-away certificate is made in the `reach_tls` volume. Neither ever touches the host.

```
  "internet" fedwan 198.18.1.0/24 (RFC 2544 benchmark range, never routed on the real internet)
    relay 198.18.1.10    fed-router-a 198.18.1.21    fed-router-b 198.18.1.22
  hub-lan 10.82.1.0/24      hub-ns 10.82.1.10 (alias hub) -> fed-router-a; hub and hub-reach share it
  member-lan 10.82.2.0/24   member-ns 10.82.2.10 -> fed-router-b, also on p2p as reach-egress
```

## Keys

| Service and key | Value | Required | What it does and its security effect |
|---|---|---|---|
| `x-reach-hardening` | `cap_drop: [ALL]`, `no-new-privileges`, `read_only`, 128 MiB, 64 processes, `restart: "no"` | yes | The controls every reach service uses (CIS Docker 5.3, 5.10, 5.12, 5.25, 5.28). |
| `x-reach-helper` | `p2p-ai/punch-test:dev` from `deploy/Dockerfile.punch-test` | yes | The routers' and namespace holders' image (iptables, ip, openssl), TEST ONLY ([compose-punch-test.md](compose-punch-test.md)). |
| `reach-keygen` | `p2p-ai/reach:dev keygen --out /key/gw.key`, `network_mode: none` | yes | The hub's reach key (Ed25519 seed, 0600, `O_EXCL`). It prints the id, which the runner checks (40 lowercase hex) and writes to the env file as `FED_HUB_REACH_ID` (CWE-20, CWE-93). |
| `reach-tls-init` | root with `CAP_CHOWN` only, `network_mode: none` | yes | A P-256 certificate for `relay.test`, valid one day. The key is `chmod 600` before `chown` to the relay's UID 10008. |
| `fed-init.environment.FED_INIT_HUB_REACH_ID` | `${FED_HUB_REACH_ID:-}` | yes | `deploy/fed_init.py` adds `DNS:<id>.reach.p2p-ai.invalid` to the hub's certificate, so members verify the hub by its relay name. Only an exact 40-hex value is accepted. |
| `relay` | `p2preach relay --listen :8443 --name relay.test`, on `fedwan` | yes | The relay. It also answers STUN on the same port for the punch. It holds no TLS key of the hub and forwards ciphertext only (NIST SC-8). |
| `fed-router-a`, `fed-router-b` | `NET_ADMIN`, `NET_RAW`, `ip_forward=1`, MASQUERADE plus `INPUT`/`FORWARD` drops of new packets from `fedwan` | yes | Two home routers with a home router's firewall. TEST ONLY: `NET_ADMIN` works inside the container's own network namespace. |
| `hub-ns` | `NET_ADMIN`, `hub-lan` with alias `hub`, default route via `fed-router-a` | yes | The hub's network namespace. The alias lets `fed-setup` and `smoke-fed` reach the hub's API on its own LAN. |
| `hub.networks`, `hub.network_mode` | `!reset {}`, `service:hub-ns` | yes | The hub leaves the `p2p` network, so the members cannot reach it directly. |
| `hub-reach` | `p2preach serve --relay https://relay.test:8443/ --forward 8443=127.0.0.1:8443` | yes | The hub's agent: an outbound TLS tunnel to the relay, registered with the hub's reach key. Only the member port is forwarded; the admin API (8080) stays on the hub's LAN (NIST AC-4, SC-7). |
| `member-ns` | `NET_ADMIN`, `member-lan` plus `p2p` with alias `reach-egress`, default route via `fed-router-b` | yes | The members' sidecar namespace. Only it bridges the members' network and their NAT. |
| `reach-egress` | `p2p-ai/egress:dev`, `P2P_EGRESS_MODE=gateway`, target `<id>.reach.p2p-ai.invalid:8443`, `P2P_EGRESS_REACH_RELAYS`, `P2P_EGRESS_REACH_CA` | yes | The members' CONNECT proxy ([p2pegress.md](../commands/p2pegress.md)). Its only target is the hub's member port by relay name (CWE-918). It tries a hole punch after the first link (`P2P_EGRESS_REACH_PUNCH` defaults to on). |
| `gateway`, `gateway-b`: `GATEWAY_FEDERATION_URL`, `GATEWAY_FEDERATION_PROXY` | `https://<id>.reach.p2p-ai.invalid:8443`, `http://reach-egress:3128` | yes | The member link goes through the sidecar. TLS to the hub is verified inside the tunnel with the run's CA, for the relay name (CWE-295). |
| `fed-setup.networks`, `smoke-fed.networks` | `!override [hub-lan]`, `!override [hub-lan, p2p]` | yes | The hub operator's tools reach its API on the hub's LAN; the smoke also reaches the members' admin routes on `p2p`. |
| `networks.fedwan`, `hub-lan`, `member-lan` | fixed subnets, not `internal` | yes | Docker's isolation rules for internal networks would also drop the bridged packets to the router; the namespace holders replace Docker's default route instead. |
| `volumes.hub_reach_key`, `reach_tls` | per-run | yes | Removed by `down --volumes` at the end of the run. |

## Example

```bash
python scripts/p2p.py docker-federation --via-reach --report fed-reach.json --logs fed-reach-logs
```

## Security impact of misconfiguration
* Putting the hub back on `p2p` would let members bypass the relay, and the test would no longer prove the relay path. The runner's log checks would still require a relay registration and a relayed member link.
* Forwarding the hub's admin port through `hub-reach` would expose the admin API to anyone who can reach the relay. Forward only the member port.
* An empty `FED_HUB_REACH_ID` (only possible when this file is used outside the runner) fails closed: no relay name in the certificate, no valid sidecar target, and members that cannot verify the hub.
