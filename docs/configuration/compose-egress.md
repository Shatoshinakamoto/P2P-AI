# `deploy/compose.egress.yml`

The egress proxy and its check ([features/egress-proxy.md](../features/egress-proxy.md),
[commands/p2pegress.md](../commands/p2pegress.md)). Experimental and separate: `deploy/compose.yml` does not
include it.

- **Location:** `deploy/compose.egress.yml`. **Format:** Docker Compose (YAML). **Project name:** `p2p-egress`.
- **Load order:** a stand-alone file, not an override. Values come from the shell environment or an `.env` file next
  to where the command runs; the defaults below apply otherwise.
- **Reload:** `docker compose -f deploy/compose.egress.yml up -d --build` recreates the proxy with changed values.

## Services and networks

| Name | What | Networks |
|---|---|---|
| `egress` | The proxy (`p2p-ai/egress:dev`, `deploy/Dockerfile.egress`). Port 3128 is **not** published. | `net-internal`, `net-out` |
| `egress-check` | The probe (`p2p-ai/egress-probe:dev`, target `probe`). TEST ONLY. | `net-internal` |
| `net-internal` | `internal: true`: no route out, no route to the LAN. The web runner will live here. | |
| `net-out` | An ordinary bridge. Only the proxy may be attached. | |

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

No key is a secret; nothing here comes from a secrets manager.

Fixed in the file, not configurable, because changing them removes the control: `internal: true` on `net-internal`,
no `ports:`, `cap_drop: [ALL]`, `no-new-privileges`, `read_only: true`, non-root users (10003, 10004), memory, CPU and
process limits (CIS Docker 5.3, 5.10, 5.11, 5.12, 5.25, 5.28).

## Annotated example

```sh
# Documentation sites plus Read the Docs, at most 30 requests a minute and 200 MB a day.
P2P_EGRESS_MODE=docs \
P2P_EGRESS_ALLOW_HOSTS=".readthedocs.io" \
P2P_EGRESS_RATE_PER_MIN=30 \
P2P_EGRESS_MAX_MB_PER_DAY=200 \
docker compose -f deploy/compose.egress.yml up --build --abort-on-container-exit --exit-code-from egress-check
```
