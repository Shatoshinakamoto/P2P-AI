# `p2pweb` and `p2pweb-probe`

The web runner of a volunteer node's internet tools and its test client
([features/web-fetch.md](../features/web-fetch.md), [features/web-browse.md](../features/web-browse.md)). Source:
`P2P-AI-Nodes/Go/cmd/p2pweb/`, `P2P-AI-Nodes/Go/cmd/p2pweb-probe/`, `P2P-AI-Nodes/Go/internal/webrunner/`. Images:
`deploy/Dockerfile.web` (default target: fetch only, `--target browser`: with Playwright MCP and Chromium,
`--target probe`). Linux only (it runs in a container).

## `p2pweb`

**Purpose:** fetches one public web page for a model and returns it as plain text. It serves gateway-signed
`web_fetch` commands, forwarded by the node, on a Unix socket, and sends every request through the egress proxy
([p2pegress.md](p2pegress.md)). In the browser image (`P2P_WEB_BROWSER=1`) it also serves `web_browse`: one page in a
new headless Chromium through Playwright MCP, up to 8 allow-listed steps, an accessibility snapshot back.

**Synopsis:** `p2pweb [--check] [--healthcheck] [--version]`, `p2pweb --native-host [--check]` (Linux desktop, ADR-057 NB7), `p2pweb --brokered` (started by `--native-host` only)

**Privileges:** none. It opens no network port, needs no capability and **refuses to run as root** (exit 2). In the
image it runs as UID 10005 with the node's group (10001), so the node can connect to the socket.

### Flags

| Flag | Argument | Default | What it does | Security |
|---|---|---|---|---|
| `--check` | none | off | Reads the configuration, checks the environment (not root, no default route), prints the info record as JSON and exits 0, or 2 when something is wrong. Opens no socket. | Use it before starting a changed configuration. |
| `--healthcheck` | none | off | Asks the running runner on its socket for `GET /v1/web/info`; exit 0 or 1. For the compose healthcheck (the image has no shell). | Connects to the Unix socket only. |
| `--version` | none | off | Prints `p2pweb <version>` and exits. | none |
| `--native-host` | none | off | Linux only. Runs the web runner on a desktop without containers ([features/native-web-tools.md](../features/native-web-tools.md)): listens on `P2P_WEB_SOCKET` for the node, runs the egress proxy in-process and starts `p2pweb --brokered` as a child, inside `p2p-nativebox` (`P2P_WEB_NATIVE=brokered`) or as a plain process (`unsandboxed`). Restarts the child with a back-off (1 s to 1 min). With `--check` it validates the settings below and exits. | Refuses root. Node socket mode 0600. The child gets a fresh environment (no proxy variables, no secrets) and only the read roots it needs. |
| `--brokered` | none | off | The child side: reads node connections from stdin and asks for proxy connections on stdout (both must be `SOCK_SEQPACKET` sockets passed by the host). Reports network `internal` only after it proved it cannot create sockets, else `unconfined`. Not allowed with `--check` or `--healthcheck`; refuses `P2P_WEB_BROWSER=1`. | Not for direct use: the host builds its channels. |

There are no flags that weaken a control. The one setting that does is the environment variable
`P2P_WEB_ALLOW_DIRECT` below, and a node refuses a runner started with it.
`P2P_WEB_NATIVE=unsandboxed` (with `--native-host`) also weakens one: the runner reports `unconfined`, and nodes and
gateways use it only after their own explicit opt-ins (`web_allow_unconfined`, `GATEWAY_NET_ACCEPT_UNCONFINED`).

### Environment variables of `--native-host` (Linux desktop)

The host also passes the runner's own `P2P_WEB_GATEWAY_ID`, `P2P_WEB_GATEWAY_PUBKEY_FILE`, `P2P_WEB_MAX_*` and
`P2P_WEB_TIMEOUT_S` (table below) to the child. `P2P_WEB_PROXY` is not used: the proxy runs inside the host.

| Variable | Type | Default | Allowed | What it does | Security |
|---|---|---|---|---|---|
| `P2P_WEB_SOCKET` | absolute path | none, **required** here | at most 100 bytes | The node-facing socket (mode 0600). | Same user as the node only. |
| `P2P_WEB_NATIVE` | word | `brokered` | `brokered`, `unsandboxed` | How the child runs. | `unsandboxed` is **INSECURE** (accepted risk 2026-12-07): the child can open its own connections. |
| `P2P_WEB_NATIVEBOX` | absolute path | none, required for `brokered` | a regular file named `p2p-nativebox`, not group/other writable | The sandbox helper. | CWE-426, CWE-732. |
| `P2P_WEB_WORK_DIR` | absolute, clean path | none, **required** | | The child's working, home and temp folder (its only write root). | Keep it owner-only. |
| `P2P_WEB_EGRESS_MODE` | word | `docs` | `docs`, `open` | Proxy mode: `docs` lets through the documentation host list only; `open` any public host. | Private addresses are refused in both (CWE-918). |
| `P2P_WEB_EGRESS_ALLOW_HOSTS` | host list | empty | as `p2pegress` | Hosts added to the docs list. | Keep it short. |
| `P2P_WEB_EGRESS_BLOCK_HOSTS` | host list | empty | as `p2pegress` | Hosts always refused. | |
| `P2P_WEB_EGRESS_MAX_MB_PER_DAY` | integer | `500` | 1-102400 | Bytes per day through the proxy. | CWE-770. |
| `P2P_WEB_EGRESS_RATE_PER_MIN` | integer | `60` | 1-6000 | Requests per minute through the proxy. | CWE-400. |

### Environment variables

| Variable | Type | Default | Allowed | What it does | Security |
|---|---|---|---|---|---|
| `P2P_WEB_GATEWAY_ID` | word | none, **required** | `[A-Za-z0-9._-]{1,64}` | The gateway's `GATEWAY_ID`. Commands signed for another gateway are refused. | CWE-345. |
| `P2P_WEB_GATEWAY_PUBKEY_FILE` | path | none, **required** | a file holding 64 hex characters | The gateway's node-command public key (Ed25519), the same value as the node's `gateway_public_key_hex`. | A public key, not a secret. The runner verifies every command with it, so a compromised node cannot make it fetch anything the gateway did not sign. |
| `P2P_WEB_PROXY` | `host:port` | none, **required** | a host or service name and a port | The egress proxy, for example `egress:3128`. The runner dials this address and no other. | No default on purpose: there is no "direct" mode to fall back to (NIST SC-7, CWE-918). |
| `P2P_WEB_SOCKET` | absolute path | `/run/p2p-web/web.sock` | at most 100 bytes | Where the socket is created, mode 0660 (owner and group only). | Put it on a volume shared with the node container only. |
| `P2P_WEB_MAX_BODY_BYTES` | integer | `2097152` | 65536-8388608 | Bytes read of one answer; the rest is cut and the result says `truncated`. | CWE-770, CWE-409 (a compressed answer is bounded after decompression). |
| `P2P_WEB_MAX_TEXT_BYTES` | integer | `204800` | 4096-1048576 | Bytes of text returned for one page. | Bounds what reaches a model's context. |
| `P2P_WEB_TIMEOUT_S` | integer | `20` | 5-60 | Seconds for one fetch including its redirects. | CWE-400. |
| `P2P_WEB_MAX_CONCURRENT` | integer | `4` | 1-16 | Fetches at the same time; more get `resource_exhausted`. | CWE-400. |
| `P2P_WEB_ALLOW_DIRECT` | `0`/`1` | `0` | `0`, `1` | `1` lets the runner start although its container has a default route. **INSECURE, DEV ONLY.** | The runner then reports network `direct`, and the node neither offers nor uses it. Never set it on a volunteer's machine. |
| `P2P_WEB_BROWSER` | `0`/`1` | `0` (`1` in the browser image) | `0`, `1` | `1` serves `web_browse` with Playwright MCP. Needs the browser image's fixed files (`/usr/local/bin/node`, `/opt/playwright-mcp/node_modules/@playwright/mcp/cli.js`, `/usr/lib/chromium/chromium`); without them the runner exits 2. | Off by default (NIST CM-7). Chromium runs with `--no-sandbox` (accepted risk); the container is the sandbox. |
| `P2P_WEB_BROWSER_TIMEOUT_S` | integer | `60` | 20-120 | Seconds for one browser job: start of the browser, the page, the steps and the snapshot. | CWE-400; the child process group is killed at the deadline. |
| `P2P_WEB_BROWSER_MAX_CONCURRENT` | integer | `1` | 1-4 | Browser jobs at the same time; more get `resource_exhausted`. Each is a whole Chromium (about 300 MB). | CWE-400. |

No variable holds a secret. A value out of range is an error (exit 2), never clamped.

### Exit codes

| Code | Meaning |
|---|---|
| 0 | Clean stop (SIGINT, SIGTERM), `--check` ok, `--healthcheck` ok, `--version`. |
| 1 | Runtime failure (cannot create the socket), or `--healthcheck` found the runner unhealthy. |
| 2 | Invalid configuration, started as root, or a default route in the container without `P2P_WEB_ALLOW_DIRECT=1`; with `--brokered`, stdin or stdout is not a socket. |

### Output

Standard error, one line at start and one per fetch:

```
2026/11/11 14:31:07 p2pweb 0.1.0: serving on /run/p2p-web/web.sock, proxy egress:3128, network internal
2026/11/11 14:31:09 web: fetch wf_3f2a9c1e5b7d4a60 host=docs.python.org outcome=ok status=200 bytes=17802 ms=412
2026/11/11 14:31:09 web: fetch wf_9b1c0d2e3f4a5b6c host=- outcome=invalid_url reason=ip_literal ms=0
```

`host` is `-` when the URL was refused before any request. The line never holds a path, query, header or page text
(CWE-532). A browser job logs one line too, with the number of steps and the snapshot's size, never a step's text:

```
2026/11/12 13:23:41 p2pweb 0.2.0: serving on /run/p2p-web/web.sock, proxy egress:3128, network internal, tools web_fetch,web_browse
2026/11/12 13:23:47 web: browse wb_4c1d9e0a7b3f2a61 host=example.com steps=1 outcome=ok bytes=412 ms=2210
2026/11/12 13:23:52 web: browse wb_8e2f6a1c9d0b3e47 host=example.com steps=1 outcome=left_site bytes=0 ms=1984
```

`--check` prints the info record on standard output:

```json
{
  "limits": {"max_body_bytes": 2097152, "max_concurrent": 4, "max_links": 40, "max_redirects": 5,
             "max_text_bytes": 204800, "max_url_bytes": 2048, "timeout_s": 20},
  "network": "internal",
  "tools": ["web_fetch"],
  "version": "0.2.0"
}
```

In the browser image `tools` is `["web_fetch", "web_browse"]` and the record has a `browser` part:
`{"engine": "playwright-mcp", "engine_version": "0.0.83", "max_steps": 8, "max_text_bytes": 204800, "timeout_s": 60,
"max_concurrent": 1}`. The gateway sends a browser job only to a node whose record has it.

### Socket API

For the node only; nothing else can reach the socket.

| Route | Body | Answer |
|---|---|---|
| `GET /v1/web/info` | none | The info record above. |
| `POST /v1/web/fetch` | `{"envelope": SignedEnvelope}` holding a `web_fetch` command | `200 {"ok": true, "result": {...}}`, or `{"ok": false, "error": {"code", "reason", "message"}}` with status 400 (bad request, bad URL), 403 (signature refused, or refused by the proxy), 429 (busy) or 502 (the page could not be fetched). |
| `POST /v1/web/browse` | `{"envelope": SignedEnvelope}` holding a `web_browse` command (`request_id`, `url`, `steps`, `origin`); browser image only | `200 {"ok": true, "result": {"url", "status", "title", "text", "steps", "truncated", "left_site", "redirect_to"}}`, or an error as above (also `browser_unavailable`, status 502). A `web_fetch` envelope here, or a `web_browse` one on the fetch route, is `400 invalid_argument`. |

Error codes and reasons: [features/web-fetch.md](../features/web-fetch.md), section 2 ("The web runner").

### Examples

```sh
# Basic: validate a configuration inside the container's network.
P2P_WEB_GATEWAY_ID=p2p-gateway P2P_WEB_GATEWAY_PUBKEY_FILE=/keys/gateway_public_key_hex \
  P2P_WEB_PROXY=egress:3128 p2pweb --check

# Common: the same, serving with smaller pages for small models.
P2P_WEB_GATEWAY_ID=p2p-gateway P2P_WEB_GATEWAY_PUBKEY_FILE=/keys/gateway_public_key_hex \
  P2P_WEB_PROXY=egress:3128 P2P_WEB_MAX_TEXT_BYTES=65536 p2pweb

# Advanced: tighter limits on a slow line.
P2P_WEB_GATEWAY_ID=p2p-gateway P2P_WEB_GATEWAY_PUBKEY_FILE=/keys/gateway_public_key_hex \
  P2P_WEB_PROXY=egress:3128 P2P_WEB_MAX_BODY_BYTES=524288 P2P_WEB_TIMEOUT_S=10 P2P_WEB_MAX_CONCURRENT=1 p2pweb
```

## `p2pweb-probe`

**Purpose:** a test client that plays the gateway. It signs `web_fetch` commands with a throw-away key, sends them
to the runner's socket and compares the answers with the rules. TEST ONLY: it is not part of a node.

**Synopsis:** `p2pweb-probe keygen | check`. **Privileges:** none (UID 10006 in the image; no network).

| Command | What it does |
|---|---|
| `keygen` | Writes a new Ed25519 key pair for one test stack: the public key for the runner, the seed for `check`. |
| `check` | Runs the checks and prints one line per check. |

| Variable | Default | What it does |
|---|---|---|
| `P2P_WEB_PROBE_PUBKEY_FILE` | `/keys/gateway_public_key_hex` | `keygen`: where the public key (64 hex) is written. |
| `P2P_WEB_PROBE_SEED_FILE` | `/probe/seed` | `keygen` and `check`: the private seed, 64 hex, mode 0600. A test key, never a real gateway key. |
| `P2P_WEB_PROBE_SOCKET` | `/run/p2p-web/web.sock` | `check`: the runner's socket. |
| `P2P_WEB_PROBE_GATEWAY_ID` | `p2p-gateway` | `check`: the gateway id the runner trusts. |
| `P2P_WEB_PROBE_MODE` | `docs` | `check`: `docs` or `open`, the mode of the egress proxy. In `open` the unlisted-host check is skipped. |
| `P2P_WEB_PROBE_ALLOWED_URL` | `https://docs.python.org/3/` | `check`: a page the proxy lets through. `-` skips the checks that need the internet. |
| `P2P_WEB_PROBE_UNLISTED_URL` | `https://example.com/` | `check`: a public page mode `docs` must refuse. |
| `P2P_WEB_PROBE_PRIVATE_URL` | empty | `check`: optional URL whose public name resolves to a private address; must be refused. |
| `P2P_WEB_PROBE_BROWSE_URL` | empty | `check`, when the runner lists `web_browse`: a page the browser opens (the cloud run uses `http://example.com/`). `-` skips the browser checks that need the internet. |
| `P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL` | empty | `check`: optional https page whose certificate the runner must not trust (it must answer `unreachable`). |

Checks (26 in each mode as `deploy/compose.egress.yml` runs them): the runner reports network `internal`; an
allowed page arrives as text with a title; its links are absolute `http(s)` addresses; an `http` address on the
allowed site follows its redirect to `https`; an unlisted host is refused by the proxy (mode `docs` only); a name
that resolves to a private address is refused (only with `P2P_WEB_PROBE_PRIVATE_URL`); 14 addresses are refused
before the proxy is asked (the cloud metadata address, a router address, loopback in three spellings, `localhost`,
a single-label name, a `.local` name, two other ports, `ftp:`, `file:`, credentials in the URL, a URL of 3000
bytes); a repeated command is refused (`replay`); a command signed with another key, for another gateway id, or
changed after signing is refused; a signed command of another type is refused; an unsigned request is refused; and
the probe itself has no network.

With a browser runner (`deploy/compose.egress.browser.yml`) the probe adds: the info record offers `web_browse` with
Playwright MCP; a page opens as a snapshot with references; a click on its first link runs (and stops at another
host); an https page with an untrusted certificate is refused (with `P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL`); mode `docs`
refuses an unlisted host in the browser; seven refusals before the browser starts (a page script from the model, a file
upload, a selector instead of a reference, nine steps, the metadata address, a `.local` name, a `file:` address); a
signed `web_fetch` on the browser route and a `web_browse` on the fetch route are refused; and a browser command is
accepted once only. The cloud run of 2026-11-12 passed 39 checks in mode open and 38 in mode docs.

**Output:** `ok` or `FAIL`, the check, and what was seen (codes and lengths, never page text). **Exit codes:** 0 no
check failed, 1 otherwise, 2 for a wrong call.

## `docker compose` flags used with the web runner

| Flag | What it does here | Security |
|---|---|---|
| `-f deploy/compose.egress.yml` | Selects the stack (project name `p2p-egress`). | none |
| `--profile web` | Adds `web-keygen`, `web` and `web-check`. Without it only the proxy and its own check exist. | The web runner is opt-in (NIST CM-7). |
| `up --build` | Builds the images from the checkout before starting. | Without it an older image may run. |
| `--abort-on-container-exit` | Stops the proxy and the runner when the check container ends. | none |
| `--exit-code-from web-check` | The command's exit code is the check's. | none |
| `egress web web-check` | Starts only these services (and `web-keygen`, which they depend on), so the proxy's own check does not end the run first. | none |
| `down -v` | Removes the containers, both networks and the test volumes (the throw-away key). | Leaves nothing behind. |

```sh
# The web check in mode docs (the default).
docker compose -f deploy/compose.egress.yml --profile web up --build \
  --abort-on-container-exit --exit-code-from web-check egress web web-check
docker compose -f deploy/compose.egress.yml --profile web down -v

# The same in mode open, with a public name that resolves to a private address.
P2P_EGRESS_MODE=open P2P_WEB_PROBE_PRIVATE_URL=https://192.168.1.1.nip.io/ \
  docker compose -f deploy/compose.egress.yml --profile web up --build \
  --abort-on-container-exit --exit-code-from web-check egress web web-check
```

With the browser overlay (`-f deploy/compose.egress.browser.yml` after the base file) the same commands build and test
the browser image:

```sh
P2P_EGRESS_MODE=open P2P_WEB_PROBE_BROWSE_URL=http://example.com/ \
  docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web \
  up --build --abort-on-container-exit --exit-code-from web-check egress web web-check
docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web down -v
```

Never add `ports:` to the `web` service, never attach it to `net-out`, and never mount the Docker socket or a host
folder into it. Full reference: <https://docs.docker.com/reference/cli/docker/compose/>.
