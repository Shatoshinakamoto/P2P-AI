# `p2pegress` and `p2pegress-probe`

The egress proxy of a volunteer node's internet tools and its test client
([features/egress-proxy.md](../features/egress-proxy.md)). Source: `P2P-AI-Nodes/Go/cmd/p2pegress/`,
`P2P-AI-Nodes/Go/cmd/p2pegress-probe/`. Images: `deploy/Dockerfile.egress` (default target and `--target probe`).

## `p2pegress`

**Purpose:** an HTTP proxy that lets the web runner reach the public internet on ports 80 and 443 and refuses the
volunteer's LAN, the host, other containers and cloud metadata addresses.

**Synopsis:** `p2pegress [--check] [--healthcheck] [--version]`

**Privileges:** none. It listens above port 1024, needs no capability and **refuses to run as root** (exit 2). In
the image it runs as UID 10003.

### Flags

| Flag | Argument | Default | What it does | Security |
|---|---|---|---|---|
| `--check` | none | off | Reads the configuration, reports it and exits 0, or 2 when a setting is wrong. Opens no socket. | Use it before starting a changed configuration. |
| `--healthcheck` | none | off | Asks the running proxy on `127.0.0.1:<port>` for `/healthz`; exit 0 or 1. For the compose healthcheck (the image has no shell). | Connects to loopback only. |
| `--version` | none | off | Prints `p2pegress <version>` and exits. | none |

There are no flags that weaken a control: no "allow private", no "any port", no "skip checks".

### Environment variables

| Variable | Type | Default | Allowed | What it does | Security |
|---|---|---|---|---|---|
| `P2P_EGRESS_MODE` | word | none, **required** | `docs`, `open` | `docs`: only allow-listed hosts. `open`: every public host except blocked ones. | No default on purpose: the volunteer chooses. `docs` is the recommended value (NIST CM-7). |
| `P2P_EGRESS_LISTEN` | `host:port` | `:3128` | any listen address | Where the proxy listens. | Never publish this port on the host: it would lend the volunteer's connection to others. |
| `P2P_EGRESS_ALLOW_HOSTS` | host list | empty | host names, comma or space separated; `.example.org` also covers names below it | Mode `docs`: added to the built-in list. | Every entry widens what a model can read. Avoid sites with arbitrary user content. |
| `P2P_EGRESS_ALLOW_DEFAULTS` | `0`/`1` | `1` | `0`, `1` | Mode `docs`: `0` drops the built-in list ([files/egress-docs-allowlist.md](../files/egress-docs-allowlist.md)). | `0` with an empty `ALLOW_HOSTS` stops the start (nothing would be allowed). |
| `P2P_EGRESS_BLOCK_HOSTS` | host list | empty | as above | Both modes: always refused; wins over the allow-list. | A typo is an error at start, never a silently missing block. |
| `P2P_EGRESS_RATE_PER_MIN` | integer | `60` | 1-6000 | New requests and tunnels per minute. | CWE-400; protects the volunteer's line and the sites. |
| `P2P_EGRESS_MAX_MB_PER_DAY` | integer | `500` | 1-102400 | Megabytes in both directions per UTC day. | CWE-770. |
| `P2P_EGRESS_MAX_CONNS` | integer | `32` | 1-256 | Requests and tunnels at the same time. | CWE-770. |
| `P2P_EGRESS_MAX_CONN_S` | integer | `120` | 5-900 | Seconds one request or tunnel may live. | CWE-400. |

No variable holds a secret. A value out of range is an error (exit 2), never clamped.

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

### Examples

```sh
# Basic: validate a configuration.
P2P_EGRESS_MODE=docs p2pegress --check

# Common: documentation sites plus one more host and its subdomains.
P2P_EGRESS_MODE=docs P2P_EGRESS_ALLOW_HOSTS=".readthedocs.io" p2pegress

# Advanced: open mode with a block list and tighter limits.
P2P_EGRESS_MODE=open P2P_EGRESS_BLOCK_HOSTS=".example-tracker.com" \
  P2P_EGRESS_RATE_PER_MIN=30 P2P_EGRESS_MAX_MB_PER_DAY=200 p2pegress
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
