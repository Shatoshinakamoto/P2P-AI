# Node Manager: local status dashboard (all node languages)

## 1. Overview
People who supply compute run a node daemon (Python, TypeScript, Go, Rust or C++) that has no window of its own. The
**Node Manager** (`P2P-AI-Nodes/Python/p2pmanager`) is a small local program that shows what the node is doing in a
web page on the same computer: whether it runs, whether the gateway accepted it, its peer id, loaded models,
hardware, job counters and the settings in `node.json`.

It is phase 2 of [`P2P-AI-Nodes/docs/GUI-PLAN.md`](../../P2P-AI-Nodes/docs/GUI-PLAN.md) and the "status dashboard"
part of [gui-roadmap.md](../gui-roadmap.md) and REQUIREMENTS R-066. It works with every node language because it only
uses the loopback status server that the node spec requires all of them to offer (NODE-SPEC section 9).

This first version is **read-only**: it cannot start, stop or reconfigure the node. The tray icon, start/stop, the
config editor and the Windows installer come next (see section 6).

Added 2026-11-08. Technology choice (Python standard library plus a browser page, instead of Tauri) recorded in the
project thread "Build the node tray app and installers": it needs no third-party packages, works with all five nodes,
can be tested in CI with a real browser, and builds on Windows with only Python installed. Syncthing uses the same
tray-plus-local-web-page model.

## 2. How it works
```mermaid
flowchart LR
  U[Browser on this computer] -- "1. /login?token=one-time" --> M[p2pmanager 127.0.0.1:8095]
  M -- "session cookie (HttpOnly, SameSite=Strict)" --> U
  U -- "2. GET /api/status, /api/config every 3 s / 15 s" --> M
  M -- "GET /healthz, /status (2 s timeout, 256 KiB cap)" --> N[Node status server 127.0.0.1:8081]
  M -- "read, redact" --> C[(node.json)]
```
* `python -m p2pmanager --config node.json` binds `127.0.0.1:8095`, creates a one-time sign-in link, prints it and
  opens it in the default browser.
* Opening the link swaps the one-time token for a session cookie and redirects to the dashboard.
* The page's script (`static/app.js`) polls `GET /api/status` every 3 seconds and `GET /api/config` every 15 seconds.
* `/api/status` asks the node's status server (`status_listen` from `node.json`, or `--status`) for `/healthz` and
  `/status`, keeps only the documented fields, and returns `{reachable, healthy, error, status, address}`.
* `/api/config` reads `node.json`, validates it with the node's own rules (`p2pnode.config.parse`) and returns only
  the display keys. Paths of the key, token and TLS files are shown; their contents are never opened.

Dashboard states: **Online** (healthy and registered), **Running, not registered** (healthy, but the gateway has not
accepted it yet; check the gateway URL, key, enrollment token and approval), **Unhealthy**, **Node not running**
(nothing answers on the status address; every node field is cleared so stale data is never shown).

Code: `p2pmanager/server.py` (HTTP server, sign-in, headers), `status_client.py` (loopback client and sanitizer),
`config_view.py` (redacted config), `static/` (page, script, styles), `__main__.py` (CLI). Tests:
`P2P-AI-Nodes/Python/tests/test_manager.py`.

## 3. How it is secure
Threat model (STRIDE). Assets: the node's identity key and enrollment token (never read), the session, the user's
browser. Attackers: other local users or programs, web pages open in the same browser, a hostile process listening
on the node's status port.

| Threat | Control | Standard |
|---|---|---|
| Exposure on the network | Refuses to bind anything but a loopback IP or `localhost`; on Windows the socket uses `SO_EXCLUSIVEADDRUSE` so another user cannot bind the same port | CWE-668, NIST SC-7, GUI-PLAN "bind nothing beyond loopback" |
| Another local user or program reads the dashboard | Every route except `/login` needs a session. Sessions come only from a one-time token (256-bit, CSPRNG) printed to the launching user's console, valid 2 minutes, single use, compared in constant time. HEAD requests cannot use up a token. Sessions expire after 12 h idle; at most 16 | CWE-306, CWE-330, CWE-208, NIST IA-2, AC-3, AC-12 |
| DNS rebinding from a web page | `Host` must be exactly the bound address (`127.0.0.1:PORT` or `localhost:PORT`), else 421 | CWE-350 |
| CSRF / cross-origin reads | Cookie `HttpOnly; SameSite=Strict`; API is GET-only with no side effects (POST, PUT, DELETE, PATCH, OPTIONS get 405); `Cross-Origin-Resource-Policy: same-origin`, `nosniff` | CWE-352, ASVS V3.4, V13.2 |
| XSS from node data or node.json | Strict CSP (`script-src 'self'`, no inline code, `frame-ancestors 'none'`); the page writes values with `textContent` only | CWE-79, CWE-1021, ASVS V14.4 |
| Manager used as a proxy to other hosts | The status address must be loopback; `http.client` never follows redirects | CWE-918, CWE-601 |
| Hostile or broken status server | 2 s timeout, 256 KiB body cap, JSON object required, allow-list of fields and types, strings capped at 200 printable characters, lists at 32 | CWE-400, CWE-20, CWE-117 |
| Secret disclosure | Unknown status fields dropped; key, token and TLS file contents never read; only display keys of `node.json` returned | CWE-200, NIST SC-12, SC-28 |
| Path traversal | Static files come from a fixed allow-list (`app.js`, `app.css`); nothing is joined from the URL | CWE-22 |
| Information leaks in errors | Fixed, short error strings; no stack traces | CWE-209 |
| Missing audit trail | Sign-in success and failure and refused Host headers are logged with a timestamp and client address; tokens and cookies are never logged; logged text is sanitized | NIST AU-2, AU-3, CWE-532, CWE-117 |

Response headers on every reply: `Content-Security-Policy`, `X-Content-Type-Options: nosniff`,
`X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`,
`Cross-Origin-Resource-Policy: same-origin`, `Cross-Origin-Opener-Policy: same-origin`.

The session cookie has no `Secure` flag because the page is plain HTTP on loopback (browsers treat
`http://127.0.0.1` as a secure context). Traffic never leaves the computer.

Following these controls does not by itself make the system compliant with any standard; that needs an assessment.

## 4. How to use it
1. Make sure the node's status server is on: `"status_listen": "127.0.0.1:8081"` in `node.json` (the default).
   Start the node as usual, for example `python -m p2pnode --config node.json`.
2. In a second terminal, from `P2P-AI-Nodes/Python`:
   ```
   python -m p2pmanager --config /path/to/node.json
   ```
   Your browser opens the dashboard. If it does not, copy the printed sign-in link into the browser within
   2 minutes.
3. For a node in Docker (the status server listens inside the container), publish it on loopback only, for
   example `-p 127.0.0.1:8081:8081`, and pass `--status 127.0.0.1:8081`.

More options: [commands/p2pmanager.md](../commands/p2pmanager.md).

## 5. Dependencies
| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Python | 3.10 or newer (tested on 3.13.18) | Runtime; uses only the standard library (`http.server`, `http.client`, `secrets`, `hmac`, `json`, `ipaddress`) | No third-party packages, so nothing to scan with `pip-audit`. Keep Python itself patched. |
| `p2pnode.config` | in repo | Same config validation as the node | n/a |
| pytest | 8.4.2 (tests only) | Test runner | Not shipped |

## 6. Limitations and known risks
* **Read-only.** Start/stop of the node, the config editor, the tray icon and the Windows installer are the next
  steps of this feature (GUI-PLAN phase 3); until then, run the node and the manager yourself.
* **Same-user processes are trusted.** A program running as the same OS user can read the printed link or the
  browser's cookies. That user can already read the node's key file, so the dashboard adds no new exposure.
* **Sign-in link in browser history.** The link stays in history but is useless after its first use or after 2
  minutes.
* **Plain HTTP on loopback.** Nothing leaves the machine, but a local administrator can see the traffic.
* **Node coverage, checked 2026-11-08** by running each node against the mock gateway and mock Ollama with the
  manager and a browser: Python, Go and TypeScript show every field. The Rust node's status server answers
  `/status` with only `peer_id`, `mode` and `version`, so the page shows "Running (registration not reported)" and no
  hardware, models or counters (reported to the node-hardening work). Rust and C++ send `hardware.gpus` as a count,
  shown as "N GPU(s); this node does not report GPU details". The C++ node was not run here (its build downloads are
  blocked in this environment); its `/status` code returns the full set.
* **Status values are the node's own claims** (for example hardware). The gateway decides what it believes; see
  [node-approval.md](node-approval.md).
* The old Tkinter prototype (`P2P-AI-Nodes/Python/gui/worker_gui.py`) is still unlaunched; the Node Manager replaces
  it as the supported GUI.

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| "Node not running" | Nothing answers on the status address. Start the node; check `status_listen` is not empty; for Docker publish the port on `127.0.0.1`. |
| "Running, not registered" | The node runs but the gateway has not accepted it. Check `gateway_url`, `gateway_id`, `gateway_public_key_hex`, the enrollment token, and whether the gateway requires approval. The node's own log says which step fails. |
| "This link has expired or was already used" | Sign-in links work once, for 2 minutes. Restart the manager (or, once the tray exists, use "Open dashboard"). |
| `error: cannot listen on 127.0.0.1:8095` | Another manager or program uses the port. Use `--listen 127.0.0.1:0` for any free port. |
| `error: host must be a loopback address` | `--listen` or `--status` names a non-loopback host. That is refused on purpose. |
| "Config problem: …" | `node.json` fails the node's own validation; the message is what the node would print at start. |
| 421 "misdirected request" | The page was opened through a hostname other than `127.0.0.1` or `localhost`. Use the printed link. |
