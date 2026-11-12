# `p2pegress` and `p2pegress-probe`

The egress proxy of a volunteer node's internet tools and its test client
([features/egress-proxy.md](../features/egress-proxy.md)). Source: `P2P-AI-Nodes/Go/cmd/p2pegress/`,
`P2P-AI-Nodes/Go/cmd/p2pegress-probe/`. Images: `deploy/Dockerfile.egress` (default target and `--target probe`).

## `p2pegress`

**Purpose:** an HTTP proxy that lets the web runner reach the public internet on ports 80 and 443 and refuses the
volunteer's LAN, the host, other containers and cloud metadata addresses. In mode `gateway` (added 2026-11-12) it
is instead the **gateway relay** of the all-in-one stack's remote mode: a CONNECT-only relay that lets the node
reach its remote gateway's `host:port` and nothing else ([features/egress-proxy.md](../features/egress-proxy.md)
section 2.1).

**Synopsis:** `p2pegress [--check] [--healthcheck] [--version]`

**Privileges:** none. It listens above port 1024, needs no capability and **refuses to run as root** (exit 2). In
the image it runs as UID 10003.

### Flags

| Flag | Argument | Default | What it does | Security |
|---|---|---|---|---|
| `--check` | none | off | Reads the configuration, reports it and exits 0, or 2 when a setting is wrong. Opens no socket. | Use it before starting a changed configuration. |
| `--healthcheck` | none | off | Asks the running proxy on `127.0.0.1:<port>` for `/healthz`; exit 0 or 1. For the compose healthcheck (the image has no shell). | Connects to loopback only. |
| `--version` | none | off | Prints `p2pegress <version>` and exits. | none |

There are no flags that weaken a control: no "any port", no "skip checks". The one switch that opens private
addresses, `P2P_EGRESS_GATEWAY_ALLOW_PRIVATE`, exists only in mode `gateway` and only for the configured targets.

### Environment variables

| Variable | Type | Default | Allowed | What it does | Security |
|---|---|---|---|---|---|
| `P2P_EGRESS_MODE` | word | none, **required** | `docs`, `open`, `gateway` | `docs`: only allow-listed hosts. `open`: every public host except blocked ones. `gateway`: the gateway relay (table below). | No default on purpose: the volunteer chooses. `docs` is the recommended value for web tools (NIST CM-7). |
| `P2P_EGRESS_LISTEN` | `host:port` | `:3128` | any listen address | Where the proxy listens. | Never publish this port on the host: it would lend the volunteer's connection to others. |
| `P2P_EGRESS_ALLOW_HOSTS` | host list | empty | host names, comma or space separated; `.example.org` also covers names below it | Mode `docs`: added to the built-in list. | Every entry widens what a model can read. Avoid sites with arbitrary user content. |
| `P2P_EGRESS_ALLOW_DEFAULTS` | `0`/`1` | `1` | `0`, `1` | Mode `docs`: `0` drops the built-in list ([files/egress-docs-allowlist.md](../files/egress-docs-allowlist.md)). | `0` with an empty `ALLOW_HOSTS` stops the start (nothing would be allowed). |
| `P2P_EGRESS_BLOCK_HOSTS` | host list | empty | as above | Both modes: always refused; wins over the allow-list. | A typo is an error at start, never a silently missing block. |
| `P2P_EGRESS_RATE_PER_MIN` | integer | `60` | 1-6000 | New requests and tunnels per minute. | CWE-400; protects the volunteer's line and the sites. |
| `P2P_EGRESS_MAX_MB_PER_DAY` | integer | `500` | 1-102400 | Megabytes in both directions per UTC day. | CWE-770. |
| `P2P_EGRESS_MAX_CONNS` | integer | `32` | 1-256 | Requests and tunnels at the same time. | CWE-770. |
| `P2P_EGRESS_MAX_CONN_S` | integer | `120` | 5-14400 | Seconds one request or tunnel may live. The ceiling was 900 until 2026-11-12; it is 14400 (4 hours) so the Windows VM's one-time download of a 5 to 8 GB ISO through `windows-egress` can finish on a slow line ([features/volunteer-windows-vm.md](../features/volunteer-windows-vm.md)). Keep the default for web tools. | CWE-400: a long tunnel holds one of `MAX_CONNS` slots and stays under the daily budget. |

No variable holds a secret. A value out of range is an error (exit 2), never clamped.

**Mode `gateway` (the gateway relay).** Only these variables and `P2P_EGRESS_LISTEN` apply; the allow and block
lists, the daily budget and `MAX_CONN_S` do not (a node's gateway connection is long-lived and its size is the
work it does).

| Variable | Type | Default | Allowed | What it does | Security |
|---|---|---|---|---|---|
| `P2P_EGRESS_GATEWAY_TARGETS` | `host:port` list | none, **required** | 1-8 entries, comma or space separated; a DNS name, an IPv4 address or `[IPv6]`, and a port 1-65535 | The only addresses a CONNECT may name, matched exactly (name and port). | Every entry is a way out of the stack. List the gateway's node address only. |
| `P2P_EGRESS_GATEWAY_ALLOW_PRIVATE` | `0`/`1` | `0` | `0`, `1` | `1` lets a target resolve to a private address: 10/8, 172.16/12, 192.168/16, 100.64/10, fc00::/7 (a gateway on the LAN, a VPN or this host's Docker bridge). | Off by default (CWE-918). Loopback, link-local, 169.254.169.254, 100.100.100.200 and 168.63.129.16 stay refused even with `1`. Any other value stops the start. |
| `P2P_EGRESS_RATE_PER_MIN` | integer | `120` | 1-6000 | New tunnels per minute. | CWE-400. The node keeps its connection open, so it needs few. |
| `P2P_EGRESS_MAX_CONNS` | integer | `16` | 1-256 | Tunnels open at the same time. | CWE-770. |
| `P2P_EGRESS_IDLE_S` | integer | `300` | 30-3600 | A tunnel with no bytes in either direction for this long is closed. | CWE-400. Held heartbeats last at most 10 s, so an attached node is never idle that long. |

The relay accepts clients on private and loopback addresses only, answers `GET /healthz`, and refuses every other
method (`405`). An IP-literal target that the address rule refuses stops the start, so a wrong `.env` fails at
once rather than at the first connection.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Clean stop (SIGINT, SIGTERM), `--check` ok, `--healthcheck` ok, `--version`. |
| 1 | Runtime failure (cannot listen), or `--healthcheck` found the proxy unhealthy. |
| 2 | Invalid configuration, or started as root. |

### Output

Standard error, one line per request:

```
2026/11/11 09:20:19 egress kind=connect host=docs.python.org outcome=ok bytes_up=797 bytes_down=4121 ms=104
2026/11/11 09:20:19 egress kind=connect host=- outcome=refused:ip_literal bytes_up=0 bytes_down=0 ms=0
```

`host` is `-` when the name did not pass the grammar. The line never holds a path, query, header or body.

Mode `gateway` logs one line per tunnel; `target` is `-` when the request named no configured target:

```
2026/11/12 12:40:02 egress kind=relay target=gw.example.org:8090 outcome=ok bytes_up=18211 bytes_down=40960 ms=301442
2026/11/12 12:40:05 egress kind=relay target=- outcome=refused:host_not_listed bytes_up=0 bytes_down=0 ms=0
```

### Examples

```sh
# Basic: validate a configuration.
P2P_EGRESS_MODE=docs p2pegress --check

# Common: documentation sites plus one more host and its subdomains.
P2P_EGRESS_MODE=docs P2P_EGRESS_ALLOW_HOSTS=".readthedocs.io" p2pegress

# Advanced: open mode with a block list and tighter limits.
P2P_EGRESS_MODE=open P2P_EGRESS_BLOCK_HOSTS=".example-tracker.com" \
  P2P_EGRESS_RATE_PER_MIN=30 P2P_EGRESS_MAX_MB_PER_DAY=200 p2pegress

# Gateway relay: a public gateway (deploy/volunteer/compose.remote-gateway.yml sets this from .env).
P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=gw.example.org:8090 p2pegress --check

# Gateway relay for a gateway on the volunteer's LAN (setup.sh --gateway-on-lan).
P2P_EGRESS_MODE=gateway P2P_EGRESS_GATEWAY_TARGETS=192.168.1.20:8090 P2P_EGRESS_GATEWAY_ALLOW_PRIVATE=1 p2pegress
```

## `p2pegress-probe`

**Purpose:** a test client. From a container attached only to the internal network it tries what a hostile job would
try and reports whether the proxy and the network held. TEST ONLY.

**Synopsis:** `p2pegress-probe` (no flags). **Privileges:** none (UID 10004 in the image).

| Variable | Default | What it does |
|---|---|---|
| `P2P_EGRESS_PROBE_PROXY` | `egress:3128` | Address of the proxy. |
| `P2P_EGRESS_PROBE_ALLOWED` | `docs.python.org` | A host that must get a tunnel on port 443. `-` skips the check (no internet). |
| `P2P_EGRESS_PROBE_UNLISTED` | `example.com` | A public host mode `docs` must refuse. `-` skips the check (mode `open`). |
| `P2P_EGRESS_PROBE_PRIVATE` | empty | Optional public DNS name that resolves to a private address; must be refused. |

Checks: direct connections to public addresses are impossible; the internal network does not resolve outside names
(`warn` on older Docker engines that forward DNS); the proxy refuses private, loopback and metadata addresses, `host.docker.internal`,
`localhost`, the proxy's own service name and ports 22, 3389 and 8080; an unlisted host is refused; an allowed host
gets a tunnel.

**Output:** `ok`, `FAIL` or `warn`, the check, and what was seen. **Exit codes:** 0 no check failed, 1 otherwise.

## `docker compose` flags used with `deploy/compose.egress.yml`

| Flag | What it does here | Security |
|---|---|---|
| `-f deploy/compose.egress.yml` | Selects this stack (project name `p2p-egress`). | none |
| `up --build` | Builds both images from the checkout before starting. | Without it an older image may run. |
| `--abort-on-container-exit` | Stops the proxy when the check container ends. | none |
| `--exit-code-from egress-check` | The command's exit code is the check's. | none |
| `down` | Removes the containers and both networks. | Leaves nothing running. |

Never add `-p`/`ports:` to publish 3128, and never attach other containers to `net-out`. Full reference:
<https://docs.docker.com/reference/cli/docker/compose/>.
