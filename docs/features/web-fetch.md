# Web fetch on a volunteer node: the web runner

Status: **experimental, node side only** (web runner `p2pweb` 0.1.0, Go node; 2026-11-11). The gateway does not
offer a `web_fetch` tool yet, so no model can use this today: that is the next step. Requested by Pheonix on
2026-11-11 (volunteer nodes should be able to fetch and browse, public internet only, kept apart from the
volunteer's LAN). Step 3, node half, of [node-net-compose-desktop-design.md](node-net-compose-desktop-design.md).
Code: `P2P-AI-Nodes/Go/internal/webrunner/`, `cmd/p2pweb/`, `cmd/p2pweb-probe/`, `internal/node/web_client.go`.

## 1. Overview

A model that writes code often needs one page of documentation. `web_fetch {url}` will give it the text of a
public page. The fetch happens on the volunteer's machine, so it must never reach what only that machine can
reach: the router, a NAS, other PCs, the host itself, cloud metadata addresses.

Three parts make that hold:

| Part | What it is | Why it exists |
|---|---|---|
| Web runner (`p2pweb`) | A small program in its own container. It fetches one page and returns its text. | The node itself sits on the volunteer's network (it must reach the gateway and Ollama), so the node must not be the one that fetches. |
| Egress proxy (`p2pegress`, [egress-proxy.md](egress-proxy.md)) | The web runner's only neighbour with a way out. | It resolves each name itself and refuses private addresses. |
| Node (`web_client.go`) | Forwards the gateway's signed `web_fetch` command to the web runner's socket and relays the answer. | The node applies its own policy first, and offers the runner to the gateway only while the runner is confined. |

## 2. How it works

```mermaid
flowchart LR
  G[gateway] -- "signed web_fetch {url}" --> N[node]
  N -- "same signed envelope, Unix socket" --> W["web runner p2pweb\nnetwork: net-internal only\nno project files"]
  W -- "CONNECT host:443 or GET http://host/" --> P["egress proxy p2pegress\nresolves, refuses private addresses"]
  P --> I((public internet))
  P -. refused .-> L[(LAN, host, metadata addresses)]
  W -- "status, title, text, links" --> N --> G
```

### The command

The gateway signs it with its node-command key (the same key as for `run_job`); the node forwards the envelope
unchanged:

```json
{"type": "web_fetch", "command_id": "...",
 "web_fetch": {"request_id": "wf_0123456789abcdef", "url": "https://docs.python.org/3/", "links": false, "origin": "owner"}}
```

`request_id` (`wf_` and 16 to 64 hex digits) only labels the runner's log line. `links: true` asks for the page's
links as well. `origin` is the node's usual origin rule (`owner`, `trusted`, `admin`, `public`).

### The node

1. Without `web_socket` in its configuration (`P2P_NODE_WEB_SOCKET` in the container) the node answers every
   `web_fetch` with `permission_denied` / `net_tools_disabled`.
2. Mode `DISABLED` and the origin rule of the node's mode apply as for `run_job`.
3. At most 4 fetches are forwarded at a time; the fifth is answered `resource_exhausted`.
4. Before every fetch the node asks the runner for its info record. Only a runner that reports
   `"network": "internal"` gets the fetch.
5. While such a runner answers, the node's capabilities carry its record as `net` (version, tools, limits), so a
   gateway can route `web_fetch` to this node. The record disappears within 30 seconds when the runner stops.

### The web runner

It serves two routes on a Unix socket shared with the node container:

| Route | Body | Answer |
|---|---|---|
| `GET /v1/web/info` | none | `{"version", "network": "internal"\|"direct", "tools": ["web_fetch"], "limits": {...}}` |
| `POST /v1/web/fetch` | `{"envelope": SignedEnvelope}` | `{"ok": true, "result": {...}}` or `{"ok": false, "error": {"code", "reason"?, "message"}}` |

For a fetch it:

1. verifies the gateway's signature, the time window and the nonce itself (each envelope once);
2. checks the URL: `https` or `http`, at most 2048 bytes, no user name or password, only the default port, a host
   that is a public-looking name (no IP address in any spelling, no single-label or `.local`/`.lan`/`.internal`
   name);
3. sends one `GET` through the proxy with fixed headers (`User-Agent: p2p-ai-web-fetch/0.1.0`, `Accept`,
   `Accept-Language: en`), no body, no cookie, no credentials, no `Referer`;
4. follows a redirect only on the same site (the same host, or the same with `www.`), never from `https` to
   `http`, at most 5 times. A redirect to another host is returned as `redirect_to` and **not** fetched;
5. accepts text only (`text/*`, HTML, JSON, XML, YAML, TOML), reads at most 2 MiB and returns at most 200 KiB of
   text.

The result:

```json
{"url": "https://docs.python.org/3/", "status": 200, "content_type": "text/html", "title": "3.14 Documentation",
 "text": "# Python 3.14 documentation\n\n...", "links": [{"text": "Tutorial", "url": "https://docs.python.org/3/tutorial/index.html"}],
 "bytes": 19632, "truncated": false}
```

A `4xx` or `5xx` answer of the site is a result too (the status tells the model what happened). Errors:

| `code` | `reason` | Meaning |
|---|---|---|
| `invalid_url` | `length`, `characters`, `format`, `scheme`, `credentials`, `port`, `ip_literal`, `local_name`, `host` | The runner will not fetch this address. The proxy was not asked. |
| `refused` | the proxy's code: `host_not_listed`, `host_blocked`, `private_address`, `resolve_failed`, `connect_failed`, `rate_limited`, `budget_exhausted`, `busy`, ... | The egress proxy refused ([egress-proxy.md](egress-proxy.md), section 2). |
| `timeout` | | No answer within the limit (20 s for the whole fetch). |
| `unreachable` | | The connection failed, or the site's certificate could not be verified. |
| `unsupported_content_type` | empty or `encoding` | Not text (an archive, an image, a program), or compressed in a way the runner does not read. |
| `too_many_redirects` | | More than 5 redirects on the same site. |
| `invalid_argument`, `unauthenticated`, `permission_denied`, `expired`, `replay`, `resource_exhausted` | | The request was not a valid signed `web_fetch`, or the runner is busy. |

### From page to text

`htmltext.go` is one pass over the page, with the standard library only:

- tags are dropped; headings become `# ...`, list items `- ...`, table cells `a | b`, `<pre>` a fenced code block;
- `<script>`, `<style>`, `<noscript>`, `<template>`, `<svg>`, `<iframe>`, `<textarea>` and comments are skipped;
- when the page marks its content with `<main>` or `<article>` and that part has at least 400 bytes of text, only
  that part is returned (menus and footers are left out);
- links are collected separately (at most 40, distinct, `http` and `https` only, resolved against the page's
  address) and only when the command asks for them.

What a person would not see is dropped, because that is where injected instructions hide: elements with `hidden`,
`aria-hidden="true"` or an inline `display:none` / `visibility:hidden`, and invisible characters (zero width,
direction overrides, Unicode tag characters, control characters).

## 3. How it is secure

Threat model: the URL is written by a model that may have been steered by text it read (prompt injection). The
page is written by anyone. The assets are the volunteer's network and machine, the project's data, and the
volunteer's internet address.

| Threat | Control | Where | Standard |
|---|---|---|---|
| A fetch reaches the LAN, the host or a metadata address | The runner is attached only to an `internal: true` network; its only neighbour with a route out is the proxy, which judges every resolved address | `deploy/compose.egress.yml`, `internal/egress` | CWE-918; NIST SC-7, AC-4 |
| The runner is attached to an ordinary network by mistake | It reads its own routing table at start and refuses to run with a default route (exit 2). With `P2P_WEB_ALLOW_DIRECT=1` (DEV ONLY) it reports `"network": "direct"`, and the node then neither advertises nor uses it | `route.go`, `cmd/p2pweb`, `web_client.go` | NIST SC-7, CM-6; CWE-1188 |
| A bug in the fetcher opens a direct connection | The proxy address is fixed at start, never read from `HTTP_PROXY` or `NO_PROXY`; the dialer refuses every address but the proxy's | `fetch.go` `NewFetcher` | CWE-918 |
| An address that is local by its form | Refused before the proxy is asked: IP addresses in every spelling, single-label and local names, other ports, other schemes | `CheckURL`, `egress.NormalizeHost` | CWE-20, CWE-918 |
| A compromised node, or anything that reaches the socket, asks for a fetch | The runner verifies the gateway's Ed25519 signature itself, with its own replay cache; the socket is mode 0660 in a tmpfs folder only the runner and the node's group can enter | `server.go`, compose volume `web_sock` | CWE-345, CWE-294, CWE-732 |
| Project data leaves in a request | `GET` only, no body, no cookie, no credentials, no `Referer`, a fixed `User-Agent`; URL of at most 2048 bytes; the runner has no project folder and no workspace mounted | `fetch.go`, compose | OWASP LLM02; CWE-200 |
| A redirect leads to a host nobody agreed to | Redirects to another host are reported, not followed; no step down from `https` to `http` | `Fetch` | CWE-601 |
| A page instructs the model | The result is text only, capped, never executed; hidden elements and invisible characters are dropped. The gateway must still treat it as untrusted data | `htmltext.go` | OWASP LLM01, LLM05 |
| A page is built to exhaust the runner | 2 MiB read (after decompression), 200 KiB of text, 40 links, 20 s, 4 fetches at a time, 64 KiB of headers; the page-to-text code is one pass without recursion or regular expressions (test: 18 worst-case inputs of 2 MiB) | `fetch.go`, `htmltext.go`, `server.go` | CWE-400, CWE-407, CWE-409, CWE-770 |
| A forged or intercepted site | TLS 1.2 or newer, certificates verified against the image's CA bundle; verification cannot be switched off | `NewFetcher` | NIST SC-8, SC-13; CWE-295 |
| Errors or logs leak page or project text | Errors are fixed codes and sentences; the node passes on only known codes and fixed words; the runner's log names the host only, never path or query, and nothing for a refused URL | `server.go`, `web_client.go` | CWE-209, CWE-532, CWE-117 |
| The volunteer's address is used for abuse | Off by default at every level; the proxy's `docs` mode, rate and volume limits; the proxy logs every host for the volunteer | node config, [egress-proxy.md](egress-proxy.md) | NIST CM-7, SC-5, AU-2 |
| The runner itself is attacked through a page | `scratch` image (no shell, no other program), not root, no capabilities, read-only root file system, memory, CPU and process limits | `deploy/Dockerfile.web`, compose | CIS Docker 4.1, 5.3, 5.12, 5.25, 5.28; NIST AC-6 |

This follows the project's standards; it is not a compliance claim. Formal compliance needs an assessment.

## 4. How to use it

Today the web runner can only be checked, because the gateway half is not built.

Check it behind the proxy, from the repository root (needs Docker and, for the page checks, the internet):

```sh
docker compose -f deploy/compose.egress.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check
docker compose -f deploy/compose.egress.yml --profile web down -v
```

`web-check` prints one line per check and exits 0 when all held. Mode `open` with a public name that resolves to
a private address:

```sh
P2P_EGRESS_MODE=open P2P_WEB_PROBE_PRIVATE_URL=https://192.168.1.1.nip.io/ \
  docker compose -f deploy/compose.egress.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check
```

For a real node (once the gateway half exists): start `egress` and `web` next to the node, mount the `web_sock`
volume into the node container read-only, give the web runner the gateway's public key file, and set
`P2P_NODE_WEB_SOCKET=/run/p2p-web/web.sock` for the Go node. Settings: [commands/p2pweb.md](../commands/p2pweb.md),
[configuration/compose-egress.md](../configuration/compose-egress.md).

## 5. Dependencies

No new dependency. Go standard library only; the Go node module still has no third-party package. HTML is read
by the project's own one-pass scanner, not by a parser package (a deliberate choice: nothing to keep patched, and
the output is plain text that no security decision depends on).

Live check on 2026-11-11 with `govulncheck` against the Go vulnerability database: on Go 1.27.3, the version of
the pinned build image, the module is affected by **one** standard-library advisory, GO-2026-6859 (an HTTP/1
server can crash through a race in `net/http` `MaxBytesReader`; fixed in Go 1.27.4). It is not new with this
change: it applies to the egress proxy, the sandbox runner and the node's status server as well, and was first
reported by the PC run on main `c61c989`. For the web runner the server is a Unix socket that only the node
container can reach, so the effect would be a crashed runner (the node then answers `unavailable`), not access to
anything. On Go 1.27.4 the scan finds nothing.

**Fixed on 2026-11-11:** the pinned build image of every Go Dockerfile, this one included, is now
`golang:1.27.4-alpine` (Go 1.27.4). The advisory is CVE-2026-97054 in the CVE list; NVD had not scored it on that
day, EPSS had no score and it is not in the CISA KEV catalog. See the entry "Go 1.27.4 in every Go build image" in
[SECURITY-LOG.md](../SECURITY-LOG.md) and the last rows of section 8.

| Item | Version | Purpose | Check |
|---|---|---|---|
| `golang:1.27.4-alpine` build image | `@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf`, the same as `deploy/Dockerfile.egress` and `Dockerfile.node.go` | builds the static binaries | Go 1.27.4: `govulncheck` finds nothing, in the source and in the built `p2pweb` binary (2026-11-11) |
| CA bundle | the one inside that build image | certificate authorities the runner trusts | changes only when the digest is updated |
| `scratch` | (empty image) | base of both final images | nothing to scan |

## 6. Limitations and known risks

- **No model can use it yet.** The gateway's `web_fetch` tool, its switch (`GATEWAY_NET_TOOLS`), the approval of
  new hosts and the rule that Autopilot's Auto-approve stops for a run that holds web content are the next step.
  Until then the node's `net` record is ignored by gateways.
- **Go node only.** The other node languages refuse `P2P_NODE_WEB_SOCKET` at start.
- **The proxy cannot see inside TLS.** For `https` the "GET only, no body" rule is the web runner's, not the
  proxy's. That is why the runner verifies the gateway's signature itself and has no other code path.
- **Data can still leave in a URL.** A model that was told to can put up to 2048 bytes into the path or query of
  an allowed host. The gateway half adds the approval of new hosts; in `docs` mode the hosts are documentation
  sites that do not collect such requests on purpose. This risk is reduced, not removed.
- **Hidden text is dropped by simple rules.** Text hidden by a style sheet, by colour or by size still comes
  through. Results stay untrusted data.
- **Not a browser.** Pages that build their content with JavaScript return little or no text. `browser_*` tools
  are step 6 of the design.
- **Only UTF-8, Latin-1 and Windows-1252 are decoded;** other encodings lose their non-ASCII characters.
- **The routing check sees a default route,** not a route to one outside network, and reads Linux's `/proc`.
- **The CA bundle ages with the build image.** A site whose authority is newer than the bundle is `unreachable`
  until the image digest is updated.
- **Raising `P2P_WEB_MAX_BODY_BYTES` and `P2P_WEB_MAX_CONCURRENT` together** needs a higher memory limit than the
  256 MB of the compose file (about three times body size per fetch).
- **Tested in the cloud container only** (Linux, Docker 29). Docker Desktop on Windows is queued for the test PC.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `p2pweb: this container has a default route` (exit 2) | The runner is attached to a network that is not `internal: true`. Attach it only to `net-internal`. |
| `p2pweb: P2P_WEB_GATEWAY_PUBKEY_FILE is missing or unreadable` | The key volume is empty. In the test stack `web-keygen` writes it; in a node it is the gateway's public key file. |
| Every `https` page is `unreachable`, plain `http` works | The certificate cannot be verified: a TLS-inspecting proxy sits between the machine and the internet, or the CA bundle is too old. Mount that proxy's CA file and name it in `SSL_CERT_FILE` for the `web` service; do not look for a way to switch verification off, there is none. |
| `refused` / `host_not_listed` | The proxy runs in mode `docs` and the host is not on the list. Add it to `P2P_EGRESS_ALLOW_HOSTS` or choose mode `open`. |
| `refused` / `private_address` | The name resolves to an address that is not public. That is the rule working. |
| `invalid_url` / `ip_literal` or `local_name` | Addresses must be public host names. |
| Result with `redirect_to` and no text | The site redirected to another host. Fetch that address in a new call if it is wanted. |
| `unsupported_content_type` | The address returns a file that is not text. |
| The node answers `net_tools_disabled` | `web_socket` is not set in the node's configuration (`P2P_NODE_WEB_SOCKET`). |
| The node answers `unavailable` | The runner does not answer on the socket, or it reports `"network": "direct"`. |
| No `net` record in the node's capabilities | As above; the record appears within 30 seconds after the runner is up and confined. |

## 8. Test evidence

All runs are on commit `2660b37`, in the cloud container, on 2026-11-11. No run on Windows or on a volunteer's machine exists yet; the PC run is requested.

| Run | What | Result |
|---|---|---|
| [2026-11-11_184829Z_node-go_2660b37](../../HistoryTest/runs/2026-11-11_184829Z_node-go_2660b37/RUN.md) | Go node module: `go vet` for Linux, Windows and macOS, `gofmt`, every test with the race detector | pass |
| [2026-11-11_184913Z_web-fetch_2660b37](../../HistoryTest/runs/2026-11-11_184913Z_web-fetch_2660b37/RUN.md) | Web runner and node forwarding tests by name: page to text, URL rules, fetch through a real egress proxy with a fake resolver, redirects, signatures, node policy | pass, 26 tests (37 with sub-tests) |
| [2026-11-11_184943Z_web-fetch_2660b37](../../HistoryTest/runs/2026-11-11_184943Z_web-fetch_2660b37/RUN.md) | Fuzzing of the page-to-text code, 60 s | pass, 121,195 inputs, no failure |
| [2026-11-11_185156Z_web-fetch_2660b37](../../HistoryTest/runs/2026-11-11_185156Z_web-fetch_2660b37/RUN.md) | Real Docker, proxy mode `docs`: the 26 checks of `web-check` over the socket; a documentation page arrived as 3,485 bytes of text with 40 links | pass, 26 of 26 |
| [2026-11-11_185218Z_web-fetch_2660b37](../../HistoryTest/runs/2026-11-11_185218Z_web-fetch_2660b37/RUN.md) | Real Docker, proxy mode `open`, with a public name that resolves to a private address (refused as `private_address`) | pass, 26 of 26 |
| [2026-11-11_185250Z_web-fetch_2660b37](../../HistoryTest/runs/2026-11-11_185250Z_web-fetch_2660b37/RUN.md) | Negative check: without trusting the cloud's TLS-intercepting authority the runner refuses every `https` page (`unreachable`) and nothing arrives | pass (3 page checks fail as they must, 23 hold) |
| [2026-11-11_185356Z_web-fetch_2660b37](../../HistoryTest/runs/2026-11-11_185356Z_web-fetch_2660b37/RUN.md) | The image fails closed at start: default route, root, missing or wrong settings; no shell in the image; `P2P_WEB_ALLOW_DIRECT=1` is reported as `direct` | pass, 16 of 16 |
| [2026-11-11_185359Z_node-entrypoint_2660b37](../../HistoryTest/runs/2026-11-11_185359Z_node-entrypoint_2660b37/RUN.md) | Node entrypoint: `P2P_NODE_WEB_SOCKET` validated, written for the Go node, refused for other languages, injection attempts refused | pass, 12 of 12 |
| [2026-11-11_185529Z_node-go_2660b37](../../HistoryTest/runs/2026-11-11_185529Z_node-go_2660b37/RUN.md) | `govulncheck` of the node module on Go 1.27.3 (the pinned image's version) | **fail: 1 advisory**, GO-2026-6859 in `net/http`, fixed in Go 1.27.4 (see section 5) |
| [2026-11-11_185533Z_node-go_2660b37](../../HistoryTest/runs/2026-11-11_185533Z_node-go_2660b37/RUN.md) | `govulncheck` of the node module on Go 1.27.4 | pass, no vulnerabilities found |
| [2026-11-11_193348Z_security-scan_c9b6587](../../HistoryTest/runs/2026-11-11_193348Z_security-scan_c9b6587/RUN.md) | After the build image moved to Go 1.27.4 (commit `c9b6587`): the Go stage of `deploy/Dockerfile.web` built from an empty cache; `p2pweb` and `p2pweb-probe` report `go1.27.4`; `govulncheck -mode binary` on both | pass, no vulnerabilities found |
| [2026-11-11_193256Z_web-fetch_c9b6587](../../HistoryTest/runs/2026-11-11_193256Z_web-fetch_c9b6587/RUN.md) | Real Docker, proxy mode `docs`, images rebuilt with the Go 1.27.4 pin: the 26 checks of `web-check` | pass, 26 of 26 |
| [2026-11-11_192916Z_node-go_c9b6587](../../HistoryTest/runs/2026-11-11_192916Z_node-go_c9b6587/RUN.md) | Go node module on Go 1.27.4: `go vet` for Linux, Windows and macOS, every test with the race detector | pass |

In the two Docker runs that fetch pages, a test-only override made the runner trust the certificate authority with
which the cloud environment re-terminates outbound TLS (the file is kept in each run's `projects/input`).
Certificate verification stayed on. The command in section 4 has no override.
