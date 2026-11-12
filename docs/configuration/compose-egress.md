# `deploy/compose.egress.yml`

The egress proxy, the web runner and their checks ([features/egress-proxy.md](../features/egress-proxy.md),
[features/web-fetch.md](../features/web-fetch.md), [commands/p2pegress.md](../commands/p2pegress.md),
[commands/p2pweb.md](../commands/p2pweb.md)). Experimental and separate: `deploy/compose.yml` does not include it.

- **Location:** `deploy/compose.egress.yml`. **Format:** Docker Compose (YAML). **Project name:** `p2p-egress`.
- **Load order:** a stand-alone file, not an override. Values come from the shell environment or an `.env` file next
  to where the command runs; the defaults below apply otherwise.
- **Reload:** `docker compose -f deploy/compose.egress.yml up -d --build` recreates the proxy with changed values.

## Services and networks

| Name | What | Networks |
|---|---|---|
| `egress` | The proxy (`p2p-ai/egress:dev`, `deploy/Dockerfile.egress`). Port 3128 is **not** published. | `net-internal`, `net-out` |
| `egress-check` | The probe (`p2p-ai/egress-probe:dev`, target `probe`). TEST ONLY. | `net-internal` |
| `web` (profile `web`) | The web runner (`p2p-ai/web-runner:dev`, `deploy/Dockerfile.web`): fetches pages through the proxy and serves the node on a Unix socket. No port, no project folder. | `net-internal` only |
| `web-keygen` (profile `web`) | Writes a throw-away key pair that plays the gateway's key in this stack (`p2p-ai/web-probe:dev`, target `probe`). TEST ONLY. | none (`network_mode: none`) |
| `web-check` (profile `web`) | Plays the gateway and the node: signs `web_fetch` commands and sends them to the runner's socket. TEST ONLY. | none (`network_mode: none`) |
| `net-internal` | `internal: true`: no route out, no route to the LAN. The web runner lives here. | |
| `net-out` | An ordinary bridge. Only the proxy may be attached. | |

Volumes (profile `web`):

| Volume | What | Mounted in |
|---|---|---|
| `web_sock` | The runner's socket directory: tmpfs (never on disk), owner 10005 (the runner), group 10001 (the node), mode 0750. | `web` (read-write), `web-check` and, in a real node, the node container (read-only) |
| `web_keys` | The public key the runner trusts. In this stack the throw-away key of `web-keygen`; in a real node the gateway's public key file. | `web-keygen` (write), `web` (read-only) |
| `web_probe` | The private half of the throw-away key. TEST ONLY; `down -v` removes it. | `web-keygen` (write), `web-check` (read-only) |

## Keys

| Key | Type | Default | Allowed | Required | Description | Security impact |
|---|---|---|---|---|---|---|
| `P2P_EGRESS_MODE` | word | `docs` | `docs`, `open` | no | The proxy's mode. | `docs` is the secure value (NIST CM-7). `open` reaches every public site from the volunteer's address. |
| `P2P_EGRESS_ALLOW_HOSTS` | host list | empty | host names; `.name` covers subdomains | no | Mode `docs`: hosts added to the built-in list. | Each entry is something a model may read. Keep it short. |
| `P2P_EGRESS_BLOCK_HOSTS` | host list | empty | as above | no | Hosts refused in both modes. | A typo stops the start. |
| `P2P_EGRESS_RATE_PER_MIN` | integer | `60` | 1-6000 | no | Requests and tunnels per minute. | NIST SC-5, CWE-400. |
| `P2P_EGRESS_MAX_MB_PER_DAY` | integer | `500` | 1-102400 | no | Megabytes per UTC day. | CWE-770. |
| `P2P_EGRESS_PROBE_ALLOWED` | host or `-` | `docs.python.org` | a host name, `-` | no | Check: this host must get a tunnel. | Test only. |
| `P2P_EGRESS_PROBE_UNLISTED` | host or `-` | `example.com` | a host name, `-` | no | Check: mode `docs` must refuse this host. | Test only. |
| `P2P_EGRESS_PROBE_PRIVATE` | host | empty | a public name that resolves to a private address | no | Check: must be refused. | Test only. |
| `P2P_WEB_PROBE_ALLOWED_URL` | URL or `-` | `https://docs.python.org/3/` | an `https` URL, `-` | no | Web check: this page must arrive as text. `-` skips the checks that need the internet. | Test only. |
| `P2P_WEB_PROBE_UNLISTED_URL` | URL | `https://example.com/` | a URL | no | Web check: mode `docs` must refuse this host. | Test only. |
| `P2P_WEB_PROBE_PRIVATE_URL` | URL | empty | a URL whose public name resolves to a private address | no | Web check: must be refused. | Test only. |

No key is a secret; nothing here comes from a secrets manager.

Fixed in the file, not configurable, because changing them removes the control: `internal: true` on `net-internal`,
no `ports:`, `cap_drop: [ALL]`, `no-new-privileges`, `read_only: true`, non-root users (10003, 10004, 10005, 10006),
memory, CPU and process limits (CIS Docker 5.3, 5.10, 5.11, 5.12, 5.25, 5.28).

Fixed for the web runner as well: it is attached to `net-internal` only (it also refuses to start with a default
route, so attaching it to `net-out` by mistake stops it); `P2P_WEB_PROXY` is `egress:3128`, the only address it
dials; `P2P_WEB_GATEWAY_ID` is `p2p-gateway` and the key file is `/keys/gateway_public_key_hex`; the socket is
`/run/p2p-web/web.sock`; no host folder, no project folder and no Docker socket is mounted. The runner's limits
(`P2P_WEB_MAX_BODY_BYTES`, `P2P_WEB_MAX_TEXT_BYTES`, `P2P_WEB_TIMEOUT_S`, `P2P_WEB_MAX_CONCURRENT`) keep their
defaults here; their ranges are in [commands/p2pweb.md](../commands/p2pweb.md). `P2P_WEB_ALLOW_DIRECT` is not
passed through on purpose: this file cannot start a runner that goes around the proxy.

The mode key is shared: `P2P_EGRESS_MODE` also tells `web-check` which refusals to expect.

## Annotated example

```sh
# Documentation sites plus Read the Docs, at most 30 requests a minute and 200 MB a day.
P2P_EGRESS_MODE=docs \
P2P_EGRESS_ALLOW_HOSTS=".readthedocs.io" \
P2P_EGRESS_RATE_PER_MIN=30 \
P2P_EGRESS_MAX_MB_PER_DAY=200 \
docker compose -f deploy/compose.egress.yml up --build --abort-on-container-exit --exit-code-from egress-check
```

```sh
# The web runner behind the proxy, checked in mode open with a name that resolves to a private address.
P2P_EGRESS_MODE=open \
P2P_WEB_PROBE_PRIVATE_URL=https://192.168.1.1.nip.io/ \
docker compose -f deploy/compose.egress.yml --profile web up --build \
  --abort-on-container-exit --exit-code-from web-check egress web web-check
docker compose -f deploy/compose.egress.yml --profile web down -v
```
