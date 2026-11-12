# Web browse on a volunteer node: the `web_browse` tool and the browser image

Added 2026-11-12. Requested by Pheonix on 2026-11-12 ("keep the secured Docker control toolkit and the Playwright
container" for the all-in-one volunteer stack, [volunteer-all-in-one.md](volunteer-all-in-one.md)). It builds on
`web_fetch` ([web-fetch.md](web-fetch.md)): the same web runner, the same egress proxy, the same gateway gates.

## 1. Overview

`web_fetch` returns a page's HTML as text. Some pages show their content only after their scripts ran, and some
answers need a click, a search box or a choice in a list. `web_browse` covers those: the gateway signs one browser
job, a volunteer node's web runner opens the page in a new headless Chromium through
[Playwright MCP](https://github.com/microsoft/playwright-mcp) (Microsoft, Apache-2.0), runs up to 8 simple steps on it,
and returns the page as an **accessibility snapshot**: lines of text with element references such as `e12`.

```
- heading "Search" [ref=e1]
- textbox "Search the docs" [ref=e3]
- link "json - JSON encoder and decoder" [ref=e12]
```

Each call is a new browser with an empty profile. To click or type, a model calls `web_browse` again with the same
address and steps that name references from the earlier snapshot:

```json
{"url": "https://docs.python.org/3/search.html",
 "steps": [{"action": "type", "target": "e3", "text": "json", "submit": true}]}
```

Nothing carries over from one call to the next: no cookie, login, storage or download.

## 2. How it works

```mermaid
flowchart LR
  M[model or client] -->|web_browse url, steps| G[gateway]
  G -->|signed web_browse command| N[volunteer node]
  N -->|same envelope, Unix socket| W[web runner, browser image]
  W -->|stdio JSON-RPC| P[Playwright MCP + Chromium]
  P -->|HTTP CONNECT only| E[egress proxy]
  E -->|public internet| I((site))
```

### The gateway (`P2P-AI-Gateways/Go/internal/gateway/net_browse.go`)

1. `POST /v1/projects/{id}/workspace/tools/web_browse` with `{"arguments": {"url", "steps"?, "max_chars"?}}`, or the
   same tool in an agent run. The key needs `GATEWAY_NET_TOOLS` (`admin` or `all`), like `web_fetch`.
2. The address gets `web_fetch`'s checks (`netCheckURL`: http or https, a public-looking host name, no IP address, no
   credentials, the default port). The steps get the runner's own grammar (table below). Unknown arguments, actions
   or fields are a 400 with a fixed sentence that never repeats the input.
3. The gateway picks an approved, routed node at or above the caller's trust level that serves the caller's origin and
   whose capabilities carry a `net` record that lists `web_browse` and a valid `browser` record (engine
   `playwright-mcp`, `timeout_s` 20-120, `max_concurrent` 1-4, `max_steps` 1-8). A node without a browser keeps
   `web_fetch` but gets no browser job; the tool list then shows `web_browse` as not available.
4. It signs a `web_browse` command `{"request_id": "wb_<16 hex>", "url", "steps", "origin"}` and waits up to the
   runner's `timeout_s` plus 25 s (the node's margin), plus the usual heartbeat allowance. At most the runner's
   `max_concurrent` browser jobs, and 4 web jobs in all, go to one node at a time; more are `503 busy`.
5. The answer (`workspace.tool_result`, `untrusted: true`) carries `structured`: `text` (the snapshot, cut to
   `max_chars`, default 12,000, cap `GATEWAY_NET_MAX_TEXT_BYTES`), `truncated`, `title`, `url`, `status` (when not 2xx),
   `steps` (`{action, ok, error?}` per step that ran), `left_site`, `redirect_to` and `notice`.

| Action | Fields | What it does |
|---|---|---|
| `click` | `target` | Clicks the element. |
| `hover` | `target` | Moves the pointer over it (menus). |
| `type` | `target`, `text` (1-512 bytes, no control characters), `submit` (optional) | Types into a field; `submit: true` presses Enter. |
| `press` | `key` (`Enter`, `Tab`, `ArrowDown`, `Control+a`; up to three modifiers) | Presses a key. |
| `select` | `target`, `values` (1-8 values of 1-200 bytes) | Chooses options in a list. |
| `wait` | `seconds` (1-10) or `text` (1-200 bytes) | Waits for a time or until a text shows. |
| `back` | none | Goes back one page. |

`target` is always an element reference from a snapshot (`^[a-z]{1,2}[0-9]{1,6}([a-z][0-9]{1,6})?$`), never a CSS
selector. There is no step to open another address, run a script, upload a file, read cookies or watch the network.

### In agent runs

The approval rule of the registry is `new_host_or_input`:

- The first request of a run to a host the operator did not list (`GATEWAY_NET_ALLOWED_HOSTS`) waits for the run
  owner's approval, exactly as for `web_fetch`.
- **Every call with a `type` or `select` step waits for the owner too, even on a listed host.** The owner sees the
  exact steps, the text included. Anything that is not a well-formed list of known actions counts as input (fail
  closed).
- Once a snapshot reached the conversation the run holds web content: Autopilot's Auto-approve approves nothing for
  it any more, and it never approves a `web_browse` call at all.
- In runs, `max_chars` defaults to and is capped at 16,000 (`agentReadCaps`). The system note asks the model never to
  put secrets or file contents into an address or type them into a page.

`web_browse` is not offered in MCP sessions (no approval path) and not in the tool loop of `/v1/chat/completions`.

### The node (`P2P-AI-Nodes/Go/internal/node/web_client.go`)

The node applies its own mode and origin policy, then asks its runner for `GET /v1/web/info` before every job. Only a
runner that reports network `internal` and lists `web_browse` gets the envelope, unchanged, on `POST /v1/web/browse`
(timeout 140 s). Otherwise the answer is `unavailable` ("web runner has no browser"). Error codes pass through only
from the fixed list, `browser_unavailable` included.

### The web runner (`P2P-AI-Nodes/Go/internal/webrunner/browse.go`)

The runner verifies the gateway's signature again (the node cannot change a job), checks the address with `CheckURL`
and the steps with `ParseSteps`, then for each job:

1. makes a new temporary HOME on the tmpfs `/tmp` (mode 0700);
2. starts `node /opt/playwright-mcp/node_modules/@playwright/mcp/cli.js` in its own process group with a minimal
   environment (`PATH`, `HOME`, `TMPDIR`, `PLAYWRIGHT_BROWSERS_PATH`) and a fixed command line: `--headless --isolated
   --browser chromium --executable-path /usr/lib/chromium/chromium --proxy-server http://<egress> --image-responses omit
   --block-service-workers --no-webmcp --snapshot-mode none --codegen none --output-dir <home>/out --output-max-size
   16MiB --timeout-navigation <half the job> --timeout-action 5000 --viewport-size 1280x720 --no-sandbox`;
3. speaks MCP over stdio (newline-delimited JSON-RPC, messages up to 8 MiB) and calls only the allow-listed tools:
   `browser_navigate` to the signed address, one tool per step (`browser_click`, `browser_hover`, `browser_type`,
   `browser_press_key`, `browser_select_option`, `browser_wait_for`, `browser_navigate_back`), then `browser_snapshot`
   and `browser_close`;
4. stops when the page left the signed address's site (same host or its `www.` twin): the answer is `left_site: true`
   with `redirect_to` and no text;
5. kills the process group and removes the temporary HOME when the job ends, fails or passes its deadline.

A navigation error maps to the fetch codes: `ERR_TUNNEL_CONNECTION_FAILED` and the proxy's own refusal page
("egress proxy refused this request: <reason>") are `refused` with the proxy's reason, a certificate error is
`unreachable`, a timeout is `timeout`. Playwright MCP or Chromium not starting is `browser_unavailable`.

### The browser image (`deploy/Dockerfile.web`, target `browser`)

- Stage `pwmcp` (`node:22-bookworm-slim`, pinned by digest) runs `npm pack` for `@playwright/mcp`, `playwright` and
  `playwright-core`, checks each tarball's SHA-256 against the value in the Dockerfile, and unpacks them. No install
  scripts run and no other package is fetched (the three have no other runtime dependencies).
- Stage `browser` (the same base) installs Debian's `chromium` and `fonts-liberation` from the Debian snapshot of
  2026-11-09 (`APT_SNAPSHOT`), removes npm, yarn and corepack, copies `/opt/playwright-mcp` and the runner, and runs as
  UID 10005 with `P2P_WEB_BROWSER=1`.
- The default (fetch-only) target stays the last stage, so a plain build is still the 11 MB `scratch` image.

### Compose

- Volunteer stack: `deploy/volunteer/compose.browser.yml`, added by `setup.sh --browser` (with `--web docs` or
  `--web open`). The `web` service runs the browser image with 1 GB of memory, 2 CPUs, 512 processes, 256 MB shared
  memory and a 512 MB `noexec` tmpfs `/tmp`; every other control of the web runner stays.
- Test stack: `deploy/compose.egress.browser.yml` over `deploy/compose.egress.yml` runs the probe's browser checks.
- Both overlays set a default `P2P_EGRESS_BLOCK_HOSTS` (see section 3).

## 3. How it is secure

Threat model (STRIDE): a model or a page tries to make the browser reach the volunteer's LAN or host (elevation,
information disclosure); a page tells a model to type project data into a form (information disclosure, OWASP LLM01);
a hostile node or page sends answers that break the gateway or a model's context (tampering, denial of service); a
compromised node tries to run its own browser jobs (spoofing).

| Control | How | Standard |
|---|---|---|
| Deny by default | Off unless `GATEWAY_NET_TOOLS` is `admin` or `all`, the volunteer runs the web runner with `--browser`, and the node's runner reports a browser. | NIST CM-7, AC-3 |
| No way to the LAN or host | The runner is only on the internal `web_internal` network; Chromium gets the egress proxy on its command line, and everything that ignores it (WebRTC, QUIC, DNS) reaches nothing. The proxy resolves names itself and refuses private, loopback, link-local and metadata addresses. | NIST SC-7, CWE-918 |
| Signed jobs | The gateway signs each command (Ed25519); the node and the runner both verify it, with replay and expiry checks. | CWE-345, CWE-294 |
| Allow-listed browser tools | Only 10 Playwright MCP tools are ever called; no `browser_evaluate`, `browser_run_code`, file upload, cookie or network tool. Steps name elements by reference only. | OWASP LLM06, CWE-94, CWE-20 |
| Typed text needs a person | In agent runs every call with `type` or `select` waits for the owner, who sees the text; Auto-approve never approves it. | OWASP LLM01, LLM06; exfiltration rule A.6 |
| New hosts need a person | The first request of a run to an unlisted host waits; a step that leaves the site stops the job and returns `redirect_to`. | CWE-601 |
| A fresh browser per job | `--isolated` (in-memory profile), a new HOME on a `noexec` tmpfs, removed after the job; the child runs in its own process group and is killed with it. | CWE-459, CWE-404 |
| TLS verification on | Chromium checks certificates against Debian's CA store; there is no flag to ignore errors. | CWE-295 |
| Chromium's own calls refused | The overlays set `P2P_EGRESS_BLOCK_HOSTS` to Google's sign-in, update, connectivity, safe-browsing, optimization-guide and autofill hosts, so they are refused in mode `open` too. | NIST CM-7 (privacy) |
| Bounded work | 8 steps, 512 bytes per typed text, job timeout 20-120 s, 1-4 jobs at a time per runner, 4 web jobs per node, messages from the child up to 8 MiB, snapshot up to `max_chars`. | CWE-400, CWE-770 |
| Untrusted answers | Every field of the node's answer is checked for type and size, titles and step errors become one bounded line, addresses pass only as plain http(s), the answer says `untrusted: true` with a notice; node error text is never shown. | CWE-20, CWE-117, CWE-209, OWASP LLM05 |
| Logs without content | The runner logs request id, host, step count, outcome, bytes and time; the gateway logs key, project, tool and outcome. Never the path, query, typed text or page text. | CWE-532 |
| Container hardening | Non-root (10005), no capabilities, `no-new-privileges`, read-only root, no workspace, no secret (only the gateway's public key), memory, CPU and process limits. | CIS Docker 5.3, 5.10, 5.12, 5.25, 5.28; NIST AC-6 |
| Supply chain | Base images by digest; the three npm tarballs by SHA-256; Debian packages from a dated snapshot; no install scripts. | SLSA, NIST SP 800-161 |

**SECURITY-WARNING (accepted risk):** Chromium's own sandbox is off (`--no-sandbox`). It needs user namespaces, which
`no-new-privileges` and Docker's default seccomp profile refuse. The container is the sandbox instead: no capability,
read-only root, no route but the proxy, no secret, a new profile per job ([../SECURITY-LOG.md](../SECURITY-LOG.md),
2026-11-12). A Chromium exploit would land in a container that can reach nothing but the proxy and holds nothing.

## 4. How to use it

### Turn it on in the gateway

The same settings as `web_fetch` ([web-fetch.md](web-fetch.md), section 4): `GATEWAY_NET_TOOLS=admin` (or `all`),
`GATEWAY_NODE_LISTEN`, `GATEWAY_WORKSPACE_TOOLS=true`, optionally `GATEWAY_NET_ALLOWED_HOSTS`. Nothing else: the tool
appears as soon as an approved node reports a browser.

```sh
curl --cacert ca.pem -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"url": "https://example.org/"}}' \
  https://gateway:8080/v1/projects/$PID/workspace/tools/web_browse
```

An agent run names it like any tool: `"tools": ["web_browse"]` (or the `web` toolkit).

### On a volunteer's machine

```sh
cd deploy/volunteer
./setup.sh --web docs --browser          # documentation sites only, with a browser
./setup.sh --web open --browser --force  # any public site
```

`--browser` without `--web` stops setup with exit 1. The browser image is about 1.3 GB; a job uses about 300 MB.
More at a time: `P2P_WEB_BROWSER_MAX_CONCURRENT=2` in `.env` (and `P2P_WEB_BROWSER_MEM=2g`).

### Check the browser runner on its own

```sh
P2P_EGRESS_MODE=open P2P_WEB_PROBE_BROWSE_URL=http://example.com/ \
  docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web \
  up --build --abort-on-container-exit --exit-code-from web-check egress web web-check
docker compose -f deploy/compose.egress.yml -f deploy/compose.egress.browser.yml --profile web down -v
```

The probe ([../commands/p2pweb.md](../commands/p2pweb.md)) adds the browser checks to the fetch checks: the info
record, a page as a snapshot with references, a click on its first link, an https page with an untrusted certificate
(`P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL`), mode `docs` refusing an unlisted host, seven refusals before the browser starts,
the cross-route refusals and the replay check.

## 5. Dependencies

| Name | Version | Purpose | Pin | CVE check (2026-11-12, live) |
|---|---|---|---|---|
| `@playwright/mcp` | 0.0.83 | MCP server that drives the browser | npm tarball SHA-256 `f0014a13...d0c8cb` | OSV query for 0.0.83: none. The one advisory of the package, GHSA-6fg3-hvw7-2fwq (CVE-2025-9611, DNS rebinding of the HTTP server), is fixed in 0.0.40; the runner uses stdio, no HTTP server. |
| `playwright` | 1.64.0-alpha-1790635538000 | Playwright's package (dependency of the MCP server) | SHA-256 `436022a2...377ee8` | OSV: none for this version. GHSA-7mvr-c777-76hp (CVE-2025-59288, browser download without certificate check) is fixed in 1.55.1; the image downloads no browser anyway (Debian's Chromium, `PLAYWRIGHT_BROWSERS_PATH` empty). |
| `playwright-core` | 1.64.0-alpha-1790635538000 | Browser automation core | SHA-256 `54ad1d38...a1ca47` | OSV: no advisory for the package. |
| Debian `chromium` | from snapshot 20261109T000000Z (bookworm and its security suite) | The browser | apt snapshot date | Debian tracks Chromium through DSAs; rebuild the image with a newer `APT_SNAPSHOT` after each Chromium DSA. |
| `node:22-bookworm-slim` | digest `sha256:5ec23b7c...` | Node.js for Playwright MCP | image digest | Node.js 22 LTS; rebuild for each Node.js security release. |

Neither CVE above is in the CISA KEV catalog (version 2026.11.10, checked 2026-11-12). The full hashes are in `deploy/Dockerfile.web`. `scripts/check-dockerfile-pins.py` checks the image pins. Re-check:
`npm view @playwright/mcp@0.0.83 dist.integrity`, `osv-scanner` on the unpacked tree, `trivy image
p2p-ai/web-runner:browser-dev`.

## 6. Limitations and known risks

- **Chromium runs without its own sandbox** (see the warning in section 3). Keep the container's controls; never run
  the browser image with `--privileged`, a host network or a mounted Docker socket.
- **References are per snapshot.** A later call reloads the page; on a page that changes between loads a reference may
  point at another element. The step's `ok` and `error` say what happened.
- **No state across calls**: a site that needs a login cannot be used (by design: no cookie or password ever reaches a
  browser).
- **Typed text leaves the volunteer's machine** for the site. The owner's approval is the control in runs; a direct
  call through the tool route is the caller's own request and is not asked.
- **The cloud test cannot open https pages**: its intercepting proxy's CA is not in Debian's store, so Chromium answers
  `unreachable` (which shows verification is on). The end-to-end run therefore used `http://example.com/`; an https
  page and a click that really leaves the site are checked in a PC run without interception.
- Chromium sent three requests the proxy answered `refused:method_not_allowed` during the cloud test; their purpose is
  not known. They were refused.
- One job is a whole Chromium (about 300 MB, 1-3 s to start); keep `max_concurrent` low on small machines.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `web_browse` listed with `available: false` | No approved node reports a browser: run setup with `--browser`, check `docker compose logs web` shows `tools web_fetch,web_browse`. |
| `409 net_unavailable` "no approved node offers a web browser" | As above, or the node is below the caller's trust level or does not serve its origin. |
| `503 unavailable` "the node's browser could not start" | Playwright MCP or Chromium failed (memory, shared memory). Check `P2P_WEB_BROWSER_MEM`, `shm_size`, `docker compose logs web`. |
| `p2pweb` exits 2 with "P2P_WEB_BROWSER=1 needs the browser image" | The fetch-only image was started with the browser switch: build `--target browser` (the overlay does). |
| Tool result `refused` with reason `host_blocked` | The host is on `P2P_EGRESS_BLOCK_HOSTS`. |
| Tool result `unreachable` for every https page | A TLS-intercepting proxy or firewall in front of the volunteer; Chromium does not trust it (correct). |
| `left_site: true` | A step led to another host; call again with `redirect_to` (in a run that host needs its own approval). |
| In the browser image, `web_fetch` gives `unreachable` for every https page while `web_browse` works | Images built before 2026-11-12 14:40Z had no CA bundle for `p2pweb` (Chromium has its own store). Rebuild the browser image (`setup.sh --browser`, or `docker compose build web`). Found by PC run rd21. |

## 8. Test evidence

- [HistoryTest/runs/2026-11-12_132009Z_web-browse_dc0f9d2](../../HistoryTest/runs/2026-11-12_132009Z_web-browse_dc0f9d2/RUN.md):
  runner, node and option unit tests (fake Playwright MCP).
- [HistoryTest/runs/2026-11-12_132154Z_web-browse_dc0f9d2](../../HistoryTest/runs/2026-11-12_132154Z_web-browse_dc0f9d2/RUN.md):
  browser image end to end in cloud Docker, modes open and docs (77 checks).
- [HistoryTest/runs/2026-11-12_132328Z_web-browse_bbbf8ef](../../HistoryTest/runs/2026-11-12_132328Z_web-browse_bbbf8ef/RUN.md):
  the same with the default block list: 39 checks in mode open and 38 in mode docs pass; Chromium's calls to Google
  show as `refused:host_blocked`.
- [HistoryTest/runs/2026-11-12_134949Z_web-browse-gateway_9a5a314](../../HistoryTest/runs/2026-11-12_134949Z_web-browse-gateway_9a5a314/RUN.md):
  the gateway tool (browser record, step grammar, typed-text approval, answers), the whole gateway module, the node's
  web packages.
- Still to run on the PC: an https page without interception and a click that leaves the site.
