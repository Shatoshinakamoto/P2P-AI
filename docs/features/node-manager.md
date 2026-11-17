# Node Manager: local dashboard and tray app (all node languages)

> **Deprecated (ADR-025 follow-up, 2026-11-17).** The Node Manager is replaced by the P2P-AI desktop app ([restructure/desktop-app.md](../restructure/desktop-app.md)) and is removed in a later release. The dashboard, its log and the Windows installer say so; everything below still works until then.

## 1. Overview
People who supply compute run a node daemon (Python, TypeScript, Go, Rust or C++) that has no window of its own. The
**Node Manager** (`P2P-AI-Nodes/Python/p2pmanager`) is a small local program that gives it one:

* a **dashboard** in the browser on the same computer: whether the node runs and the gateway accepted it, its peer
  id, loaded models, hardware, job counters, the `node.json` settings, and the node's log;
* **start and stop** of the node program;
* a **settings form** for the safe-to-change settings (gateway, mode, limits, models), which also creates
  `node.json` on first run;
* a place to paste the **gateway enrollment token**, which is stored in its own owner-only file and never shown again;
* an optional **tray icon** (Windows, macOS, Linux desktops) with Open dashboard, Start node, Stop node and Quit. It
  shows the P2P-AI logo with the Node badge in the upper-left and a status light in the lower-right (green online,
  amber running but not registered, red stopped, grey checking); see [branding.md](branding.md).

It is phases 2 and 3 of [`P2P-AI-Nodes/docs/GUI-PLAN.md`](../../P2P-AI-Nodes/docs/GUI-PLAN.md), the node part of
[gui-roadmap.md](../gui-roadmap.md) and REQUIREMENTS R-066. The Windows installer that packages it is described in
[node-windows-installer.md](node-windows-installer.md).

It works with every node language because it reads only the loopback status server that the node spec requires all
of them to offer (NODE-SPEC section 9), and starts the node as a separate program.

History: the read-only dashboard was added 2026-11-08 (PR #46); control, settings, token and tray followed the same
day. Technology choice (Python standard library plus a browser page, instead of Tauri) was recorded in the project
thread "Build the node tray app and installers": no third-party packages for the dashboard, works with all five
nodes, testable with a real browser, and builds on Windows with only Python installed. Syncthing uses the same
tray-plus-local-web-page model.

## 2. How it works
```mermaid
flowchart LR
  T[Tray icon] -- "Open dashboard: fresh one-time link" --> U
  U[Browser on this computer] -- "/login?token=one-time" --> M[p2pmanager 127.0.0.1:8095]
  M -- "session cookie (HttpOnly, SameSite=Strict)" --> U
  U -- "GET /api/status, /api/config, /api/logs" --> M
  U -- "POST start/stop, settings, token (Origin + CSRF token)" --> M
  M -- "GET /healthz, /status (2 s, 256 KiB cap)" --> N[Node status server 127.0.0.1:8081]
  M -- "starts / stops (fixed argv, no shell)" --> P[Node program]
  P -- "stdout/stderr -> ring buffer" --> M
  M -- "read, redact / atomic owner-only write" --> C[(node.json, enroll.token)]
```
* `python -m p2pmanager --config node.json [--tray]` binds `127.0.0.1:8095`, makes a one-time sign-in link and opens
  it in the default browser (the tray's "Open dashboard" makes a new link each time).
* Opening the link swaps the token for a session cookie. The page then loads its CSRF token from `/api/session`.
* The page polls `/api/status` every 3 s, `/api/config` every 15 s and `/api/logs` every 2 s.
* `/api/status` asks the node's status server for `/healthz` and `/status`, keeps only documented fields, and adds the
  state of the process this manager started.
* **Start** runs the node command fixed at launch: by default the bundled Python node (`python -m p2pnode --config
  <file>`; in the installed build the `p2pnode.exe` next to `p2p-node-manager.exe`, found by the manager's own path);
  with `--node-exe` a node program of another language. Its working directory is the config's folder. On Windows the
  node gets its own hidden console, so the console tools it runs for hardware detection do not flash windows. Output goes to a 2000-line ring buffer shown as
  the node log. **Stop** asks the node to shut down (SIGTERM; CTRL_BREAK_EVENT on Windows), waits 10 s, then
  kills it. Quitting from the tray, Ctrl+C or
  SIGTERM (SIGBREAK on Windows) also stops a node this manager started.
* **Save settings** sends only the changed fields (all of them when the file is new or invalid). The server checks
  each against an allow-list with types and ranges, merges them into the file (other keys are kept, including ones it
  does not know), runs the node's own validator on the result, and writes it atomically.
* **Save token** checks the token with the node's rule and writes it to `enroll.token` next to the config (or to the
  file `enroll_token_file` already names), then sets `enroll_token_file` if it was empty.
* Settings and token take effect when the node restarts; the page says so when the node is running.

Dashboard states: **Online** (healthy and registered), **Running, not registered** (check the gateway URL, key,
token and approval; the node log says which step fails), **Running (registration not reported)** (a node whose
`/status` lacks the field), **Unhealthy**, **Node not running** (every node field is cleared so stale data is never
shown). The "Node program" card says whether this app started the node; if another node already answers on the status
address, Start is disabled.

Code: `p2pmanager/server.py` (HTTP server, sign-in, CSRF, routes), `status_client.py` (loopback client and
sanitizer), `config_view.py` (redacted config), `config_edit.py` (allow-listed edits, atomic writes, token),
`supervisor.py` (node process and log), `tray.py` (tray icon), `static/` (page, script, styles), `__main__.py`
(CLI). Tests: `P2P-AI-Nodes/Python/tests/test_manager.py`, `tests/test_manager_control.py`.

## 3. How it is secure
Threat model (STRIDE). Assets: the node's identity key and enrollment token, the ability to start a program, the
config file, the session, the user's browser. Attackers: other local users or programs, web pages open in the same
browser, a hostile process on the node's status port, hostile node output.

| Threat | Control | Standard |
|---|---|---|
| Exposure on the network | Binds only a loopback IP or `localhost`; on Windows the socket uses `SO_EXCLUSIVEADDRUSE` so another user cannot bind the same port | CWE-668, NIST SC-7 |
| Another local user or program uses the dashboard | Every route except `/login` needs a session. Sessions come only from a one-time token (256-bit, CSPRNG) printed to the launching user's console or passed by the tray straight to the browser, valid 2 minutes, single use, compared in constant time; HEAD cannot use one up. Sessions expire after 12 h idle; at most 16 | CWE-306, CWE-330, CWE-208, NIST IA-2, AC-3, AC-12 |
| DNS rebinding | `Host` must be exactly `127.0.0.1:PORT` or `localhost:PORT`, else 421 | CWE-350 |
| CSRF from a web page | Cookie `SameSite=Strict`; every POST also needs an exact `Origin`, `Content-Type: application/json` (forces a CORS preflight that is never approved) and the per-session `X-P2PM-CSRF` token; PUT/DELETE/PATCH/OPTIONS get 405 | CWE-352, ASVS V3.4, V4.2.2, V13.2 |
| Running an attacker's program | The node command is fixed at launch (CLI or installer shortcut); the browser can only press start/stop. argv list, no shell; `--node-exe` must be an absolute path to an existing file | CWE-78, CWE-77, CWE-426, NIST CM-7 |
| Changing file paths or other sensitive keys | Allow-list of 17 editable keys (`max_ram_util_pct` added 2026-11-08) with types, ranges and patterns; `identity_key_file`, `enroll_token_file`, `tls`, `status_listen`, `hardware` and unknown keys are refused; `true` is not a number, NaN/Infinity are refused; the node's own validator checks the merged file | CWE-915, CWE-20, CWE-1287, ASVS V5.1 |
| Corrupt or readable config/token | Atomic write (`mkstemp` 0600 in the same folder, fsync, `os.replace`); symlink targets refused; token checked like the node does (16-512 visible ASCII) and written only to its own file | CWE-367, CWE-732, CWE-59, CWE-113, NIST SC-28 |
| Token disclosure | Never returned, logged or put in `node.json`; the field is cleared after sending; page uses no browser storage | CWE-798, CWE-522, CWE-532, CWE-922 |
| XSS from node data, logs or node.json | Strict CSP (`script-src 'self'`, no inline code, `form-action 'none'`, `frame-ancestors 'none'`); the page writes with `textContent`/`value` only; log lines have control characters removed | CWE-79, CWE-1021, CWE-117 |
| Manager used as a proxy | Status address must be loopback; redirects never followed | CWE-918, CWE-601 |
| Resource exhaustion | Status: 2 s timeout, 256 KiB cap. POST bodies over 64 KiB refused before reading. Log: 2000 lines of at most 2000 characters. Early refusals close the connection, after reading and dropping a declared body of at most 64 KiB (2 s timeout), so the client gets the refusal instead of a reset (Windows WinError 10053, fixed 2026-11-14) | CWE-400, CWE-770, CWE-444 |
| A node that will not stop | Ask it to shut down (SIGTERM; CTRL_BREAK_EVENT to its own process group on Windows), wait 10 s, kill; stopped hard at once if the request cannot be delivered | fail closed |
| Missing audit trail | Logged with timestamps: sign-in success/failure, refused Host/Origin/CSRF, start/stop requests, config changes (key names only), token changes (never the token). Without a console (installed build) the log goes to a rotating file (`<config folder>/logs/manager.log`, 5 x 1 MiB, folder created owner-only) instead of being lost | NIST AU-2, AU-3, AU-9, AU-12, CWE-532 |

Response headers on every reply: `Content-Security-Policy`, `X-Content-Type-Options: nosniff`,
`X-Frame-Options: DENY`, `Referrer-Policy: no-referrer`, `Cache-Control: no-store`,
`Cross-Origin-Resource-Policy: same-origin`, `Cross-Origin-Opener-Policy: same-origin`.

The session cookie has no `Secure` flag because the page is plain HTTP on loopback (browsers treat
`http://127.0.0.1` as a secure context). Traffic never leaves the computer.

Following these controls does not by itself make the system compliant with any standard; that needs an assessment.

## 4. How to use it
First run, nothing set up yet:
1. From `P2P-AI-Nodes/Python`, install the node's requirements (`python -m pip install -r requirements.txt`) and,
   for the tray icon, `python -m pip install --require-hashes -r requirements-gui.txt`.
2. Start the manager with the path where the config should live:
   ```
   python -m p2pmanager --config ~/p2p-node/node.json --tray
   ```
   The folder must exist. Your browser opens the dashboard (if not, use the tray's "Open dashboard", or without
   `--tray` copy the printed link within 2 minutes).
3. Under **Change settings**, fill in the node name and the gateway URL, id and public key from the gateway operator,
   then **Save settings**. This creates `node.json`.
4. Under **Gateway enrollment token**, paste the token from the operator and **Save token**.
5. Press **Start node**. The badge turns **Online** once the gateway accepts the node; the node log shows each step.

Day to day: start the manager (`--tray --start-node` starts the node too), use the tray icon to open the dashboard,
and Quit from the tray to stop both.

Other setups:
* Node of another language: `--node-exe /opt/p2p/p2pnode-go` (absolute path).
* Node run as a service or in Docker: `--no-node-control` (view only); publish the status port on loopback only
  (`-p 127.0.0.1:8081:8081`) and pass `--status 127.0.0.1:8081` if needed.

All options: [commands/p2pmanager.md](../commands/p2pmanager.md).

## 5. Dependencies
| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Python | 3.10 or newer (tested on 3.13.18) | Runtime; dashboard and control use only the standard library | Keep Python itself patched |
| `p2pnode` | in repo | Bundled node and its config validator | n/a |
| pystray | 0.19.5 (optional) | Tray icon | PyPI advisory data via pip-audit 2.10.1, 2026-11-08: none. OSV API not reachable from the build environment. Last release 2023-09 (low activity) |
| Pillow | 13.0.0 (optional) | Draws the tray status light and loads the packaged logo (`static/logo-tray.png`, `static/logo-node.png`; never a user file) | pip-audit 2026-11-08: none |
| six | 1.17.0 (optional) | Needed by pystray | pip-audit 2026-11-08: none |
| python-xlib | 0.33 (optional, Linux) | pystray's Xorg backend | pip-audit 2026-11-08: none |
| pytest | `>=8` from `requirements.txt` (tests run with 8.4.2 and 9.2.0) | Test runner | Not shipped. 8.4.2 has CVE-2025-71176 (fixed in 9.0.3), so the installer build pins 9.2.0; use 9.0.3 or newer for development too |

The optional packages are pinned with SHA-256 hashes in `P2P-AI-Nodes/Python/requirements-gui.txt`; see
[files/requirements-gui.md](../files/requirements-gui.md) (including the LGPL licence notes for pystray and
python-xlib).

## 6. Limitations and known risks
* **Installer for Windows only.** [node-windows-installer.md](node-windows-installer.md) covers Windows 10/11 x64;
  on macOS and Linux run it from a checkout for now.
* **Tray icon not yet tried on a real desktop.** It was exercised headless (start, stop, open link, quit stops the
  node) with pystray's Xorg backend under Xvfb, which has no tray host, so the icon itself was not drawn. Windows
  is checked with the installer.
* **Graceful stop needs a node that handles it.** Stop sends SIGTERM (POSIX) or CTRL_BREAK_EVENT to the node's own
  process group (Windows; the windowed manager briefly attaches to the node's hidden console to send it). A node with
  the NODE-SPEC section 11 shutdown ends its jobs with "unavailable" so the gateway fails over at once, and exits
  within 5 s; an older node simply exits. If the request cannot be delivered the node is stopped hard at once, and
  any node still running after 10 s is killed. The uninstaller stops the manager and node hard (`taskkill /F /T`).
* **Same-user processes are trusted.** A program running as the same OS user can read the printed link or the
  browser's cookies. That user can already read the node's key file, so the dashboard adds no new exposure.
* **Windows file permissions.** New files are 0600 on POSIX; on Windows they inherit the folder's ACL. Keep the
  config in a folder only you can read, such as one under your user profile (the installer uses
  `%LOCALAPPDATA%\P2P-AI-Node`).
* **Sign-in link in browser history.** Useless after its first use or after 2 minutes.
* **Node coverage, checked 2026-11-08** by running each node against the mock gateway and mock Ollama with the
  manager and a browser: Python, Go and TypeScript show every field. Rust and C++ did not at first: the Rust
  node's `/status` sent only `peer_id`, `mode` and `version`, and C++ left out `hardware` (both sent GPUs as a count
  at most). Since the 2026-11-08 node-hardening change, both send every NODE-SPEC section 9 key with
  `hardware.gpus` as a list of `{vendor, model, vram_gb, backend}`; their integration tests check this
  (`status_server_full_status_and_gpu_list`). The manager still accepts a count, for older nodes. Rust serves the
  snapshot taken at its last heartbeat cycle; the others answer live.
* **Status values are the node's own claims** (for example hardware). The gateway decides what it believes; see
  [node-approval.md](node-approval.md).
* Settings that need care (TLS files, key and token file locations, status address, hardware overrides) are edited in
  `node.json` directly, on purpose.
* The old Tkinter prototype (`P2P-AI-Nodes/Python/gui/worker_gui.py`) is still unlaunched; the Node Manager replaces
  it as the supported GUI.

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| "Node not running" and the log says `config error` | Fill in **Change settings** and save; the node exits with code 2 until `node.json` is valid. |
| "Running, not registered" | The gateway has not accepted the node. Check gateway URL, id and key, the enrollment token, and whether the gateway requires approval. The node log shows which step fails. |
| "A node is running that this app did not start" | Another node already uses the status address. Stop it where it was started, or use `--no-node-control`. |
| "Not saved: these settings cannot be changed here" | Only the form's settings can be changed from the page; edit `node.json` for the rest. |
| "Not saved: the node would refuse this config: …" | The merged file fails the node's own validation; the message is what the node would print. |
| "Token not saved: save the node settings first" | Save settings first so `node.json` exists. |
| "This link has expired or was already used" | Use the tray's "Open dashboard", or restart the manager and open the new link within 2 minutes. |
| `note: tray icon unavailable` | Install `requirements-gui.txt`. On Linux the desktop needs a system tray (AppIndicator or an Xorg tray). |
| "P2P-AI Node is probably already running" message box | A manager already uses port 8095. Use its tray icon (maybe under the ^ arrow), or quit it first. |
| Where is the manager's log in the installed build? | `%LOCALAPPDATA%\P2P-AI-Node\logs\manager.log` (or the file given with `--log-file`). |
| `error: cannot listen on 127.0.0.1:8095` | Another manager or program uses the port. Use `--listen 127.0.0.1:0` for any free port. |
| `error: --node-exe must be an absolute path to an existing file` | Give the full path of the node program. |
| 403 "bad origin" / "bad csrf token" | The request did not come from the dashboard page. Reload the page; if it persists, sign in again. |
| 421 "misdirected request" | The page was opened through a hostname other than `127.0.0.1` or `localhost`. Use the link the manager gives. |
