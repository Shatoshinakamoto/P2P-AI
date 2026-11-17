# `deploy/compose.punch-test.yml` (TEST ONLY)

Location: `deploy/compose.punch-test.yml`, with its helper image `deploy/Dockerfile.punch-test`. Format: Docker
Compose, project name `p2p-punch-test`. Load order: used alone. Reload: `down -v`, then `up -d`. Driven by
[commands/punch-nat-e2e.md](../commands/punch-nat-e2e.md). It proves hole punching through two NATs (ADR-026 phase 2).
**Never deploy it**: it uses throw-away keys, documentation-range networks and routers with `NET_ADMIN`.

## Topology

```mermaid
flowchart LR
  subgraph wan["wan 198.18.0.0/24 (stand-in internet)"]
    R["relay 198.18.0.10\np2preach relay + STUN"]
    RA["router-a 198.18.0.21\nMASQUERADE + firewall"]
    RB["router-b 198.18.0.22\nMASQUERADE (or --random-fully) + firewall"]
  end
  subgraph lana["lan-a 10.81.1.0/24"]
    NA["netns-a 10.81.1.10\n agent-a: p2preach serve\n web-a: httpd 127.0.0.1:9000"]
  end
  subgraph lanb["lan-b 10.81.2.0/24"]
    NB["netns-b 10.81.2.10\n agent-b: p2preach dial 127.0.0.1:18090"]
  end
  NA --> RA --> R
  NB --> RB --> R
  NB -. "QUIC after the punch" .-> NA
```

## What runs

| Service | Image | What it does | Security |
|---|---|---|---|
| `tls-init` | `p2p-ai/punch-test:dev` | one-shot: a one-day P-256 certificate for `relay.test` in volume `punch_tls`, key owned by 10008, mode 0600 | root with `CHOWN` only, no network; TEST ONLY |
| `keygen` | `p2p-ai/reach:dev` | one-shot: `p2preach keygen` makes the gateway key in volume `gw_key` and prints its id | non-root 10008, no capabilities, read-only root, no network |
| `relay` | `p2p-ai/reach:dev` | `p2preach relay --name relay.test`, STUN on the same port | non-root 10008, no capabilities, read-only root, no new privileges, 128 MB, 64 processes |
| `router-a`, `router-b` | `p2p-ai/punch-test:dev` | NAT for each LAN (`MASQUERADE`) and a home router's firewall: unsolicited packets from the wan side are dropped (`INPUT` and `FORWARD`, connection states NEW and INVALID) | `NET_ADMIN` and `NET_RAW` in their own network namespace only, read-only root; TEST ONLY |
| `netns-a`, `netns-b` | `p2p-ai/punch-test:dev` | hold each LAN's network namespace and replace Docker's default route with the router | `NET_ADMIN` only, read-only root; TEST ONLY |
| `web-a` | `p2p-ai/punch-test:dev` | the stand-in gateway port: busybox httpd on `127.0.0.1:9000` serving a random 4 MiB file | user 65534, no capabilities, read-only root (file on tmpfs) |
| `agent-a` | `p2p-ai/reach:dev` | `p2preach serve`, forwards 8090 to `127.0.0.1:9000` | as `relay`; shares `netns-a` |
| `agent-b` | `p2p-ai/reach:dev` | `p2preach dial` on `127.0.0.1:18090` | as `relay`; shares `netns-b` |

The LAN networks are not `internal`: Docker's isolation rules for internal networks would also drop the bridged
packets to the router. Their containers cannot change the route back (no capability). Nothing is published on the
host.

The `wan` network has `com.docker.network.bridge.enable_ip_masquerade: "false"` (since 2026-11-17, phase 4). With
Docker's default host rule `-s 198.18.0.0/24 ! -o <wan bridge> -j MASQUERADE`, every **new** flow that a router
forwarded into its LAN (a port mapping, see [compose-punch-portmap.md](compose-punch-portmap.md)) reached the agent
from the LAN bridge's own address, so the agent answered the Docker host instead of the peer. Replies to flows the
LAN had started were not affected, which is why the earlier scenarios passed. Nothing on `wan` needs the real
internet. The helper image also carries `miniupnpd-nftables` and `nftables` for the portmap overlay; they run only
there.

## Keys

| Key | Type | Default | Allowed | Required | Description | Security |
|---|---|---|---|---|---|---|
| `PUNCH_TEST_ID` | 40 hex | none | the id `keygen` printed | yes, except for `keygen` | `agent-b`'s target `<id>.reach.p2p-ai.invalid:8090` | public value |
| `PUNCH_TEST_NAT_B_FLAGS` | text | empty | empty or `--random-fully` | no | extra `MASQUERADE` flags for router B; `--random-fully` makes it a symmetric NAT | test only |

## Example

```
docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml build
ID=$(docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml run --rm keygen | head -n 1)
PUNCH_TEST_ID=$ID docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml up -d relay router-a router-b \
  netns-a web-a agent-a netns-b agent-b
docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml exec netns-b wget -q -O /dev/null http://127.0.0.1:18090/blob
docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml logs agent-b
PUNCH_TEST_ID=$ID docker compose -p p2p-punch-test -f deploy/compose.punch-test.yml down -v
```

## Dependencies

`alpine:3.24` pinned by digest (the repository's existing pin) with `iptables`, `openssl`, `busybox-extras`,
`conntrack-tools` and `tcpdump` from Alpine's signed repository (versions as Alpine 3.24 ships them at build time;
test image only, never shipped). CVE check: not applicable to shipped code; rebuild to pick up Alpine fixes.

## Test evidence

See [commands/punch-nat-e2e.md](../commands/punch-nat-e2e.md#test-evidence).
