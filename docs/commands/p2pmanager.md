# `p2pmanager`: local node dashboard and tray app

> **Deprecated (ADR-025 follow-up, 2026-11-17).** The Node Manager is replaced by the P2P-AI desktop app ([restructure/desktop-app.md](../restructure/desktop-app.md)) and is removed in a later release. The dashboard, its log and the Windows installer say so; everything below still works until then.

## Purpose
Serves the Node Manager dashboard for a node on this computer, optionally shows a tray icon, and starts/stops the
node program. Feature page: [features/node-manager.md](../features/node-manager.md).

## Synopsis
```
python -m p2pmanager --config FILE [--listen HOST:PORT] [--status HOST:PORT] [--no-browser]
                     [--tray] [--start-node] [--node-exe PATH | --no-node-control] [--log-file FILE]
python -m p2pmanager run-node --config FILE [--once] [--print-capabilities] [--version]
python -m p2pmanager --version
```
Run from `P2P-AI-Nodes/Python` (or with that folder on `PYTHONPATH`). The Windows installer runs the same program as
`p2p-node-manager.exe` with the same options ([features/node-windows-installer.md](../features/node-windows-installer.md)).

## Privileges
Run as the normal user who runs the node. It needs no administrator or root rights: it binds an unprivileged
loopback port, reads and writes files in the config's folder, and starts the node as the same user. Do not run it
as root/Administrator: the node would then run elevated too.

## Options
| Option | Argument | Default | Allowed values | What it does | Security notes |
|---|---|---|---|---|---|
| `--config` | path | (required) | `node.json` path in an existing folder; 1 MiB at most | Config to show and edit; created on the first "Save settings"; its `status_listen` is the address polled | Only display keys are returned; key, token and TLS file contents are never read |
| `--listen` | `HOST:PORT` | `127.0.0.1:8095` | `127.0.0.1`-`127.255.255.255`, `localhost` or `[::1]`; port 0-65535 (0 = any free port) | Address the dashboard is served on | Non-loopback hosts are refused (exit 2) |
| `--status` | `HOST:PORT` | `status_listen` from the config | loopback host, port 1-65535 | Node status server to poll (useful for a node in Docker) | Non-loopback hosts are refused (exit 2) |
| `--no-browser` | none | off | | Do not open a browser (the link is printed, or use the tray) | |
| `--tray` | none | off | | Show the tray icon (Open dashboard, Start node, Stop node, Quit); runs until Quit | Needs `requirements-gui.txt`; without it the manager prints a note and runs without the icon |
| `--start-node` | none | off | not with `--no-node-control` | Start the node when the manager starts | |
| `--node-exe` | absolute path | bundled Python node | existing file | Node program of another language, run as `PATH --config FILE` | Must be absolute (no PATH or working-directory lookup, CWE-426). Fixed at launch; the browser cannot change it |
| `--no-node-control` | none | off | not with `--node-exe` | View only: no start/stop, no log viewer | Use when the node runs as a service or in Docker |
| `--log-file` | path | stderr; with no console (installed build) `<config folder>/logs/manager.log` | writable file path | Writes the manager's log to a rotating file (5 x 1 MiB) | Folder created owner-only (0700 on POSIX; under the user profile on Windows). The log never contains tokens, cookies or setting values |
| `--version` | none | | | Print `p2pmanager 0.1.0` and exit 0 | |
| `-h`, `--help` | none | | | Usage text | |

`run-node` passes every following argument to the bundled Python node (`p2pnode`), so a packaged single executable
can also be the node program. Its options are the node's own: see `P2P-AI-Nodes/README.md` ("Common CLI").

There are no options that weaken security (no "listen on all interfaces", no "disable sign-in", no "run a command
from the browser").

## Environment variables
The manager reads none. The node it starts inherits the manager's environment; when running from source the manager
adds the bundled package folder to `PYTHONPATH` so `python -m p2pnode` works from the config's folder.

## Output
* stdout: `Dashboard: http://127.0.0.1:PORT` and, without `--tray`, `Sign-in link (single use, valid 2 minutes):
  http://...`. The link is a credential for 2 minutes: do not paste it into chats or tickets.
* stderr (or the `--log-file` file; without a console, `<config folder>/logs/manager.log`): timestamped log lines:
  sign-in success/failure, refused requests (Host, Origin, CSRF), node start/stop, config changes (key names only)
  and token changes. Tokens, cookies and setting values are never logged.
* The node's own output is not printed; it is shown in the dashboard's "Node log".

## Exit codes
| Code | Meaning |
|---|---|
| 0 | Stopped normally (Ctrl+C, SIGTERM/SIGBREAK, tray Quit) or `--version` |
| 1 | Cannot listen on the address (port in use). Without a console a message box says the manager is probably already running |
| 2 | Bad usage: missing `--config`, non-loopback `--listen`/`--status`, malformed address, relative or missing `--node-exe`, `--start-node` with `--no-node-control` |
With `run-node`, the node's exit codes apply (0 ok, 1 runtime failure, 2 invalid config/usage).

## HTTP routes (for reference)
| Route | Needs | Returns |
|---|---|---|
| `GET /login?token=T` | one-time token | 303 to `/` with a session cookie, or 403 |
| `GET /` | session | Dashboard page (401 page without a session) |
| `GET /static/app.js`, `/static/app.css` | session | Page assets |
| `GET /api/session` | session | `{csrf, can_control_node}` |
| `GET /api/status` | session | `{reachable, healthy, error, status, address, process}` |
| `GET /api/config` | session | `{path, valid, error, settings, status_listen, editable[]}` |
| `GET /api/logs?after=N` | session | `{next, lines[]}` (node output after line N) |
| `GET /api/about` | session | `{manager_version}` |
| `POST /api/node/start`, `/api/node/stop` | session + Origin + JSON + CSRF | `{ok, message, process}` (409 if already in that state) |
| `POST /api/config` `{"changes": {...}}` | session + Origin + JSON + CSRF | `{ok, changed[], restart_needed}`; 400 with a message if refused |
| `POST /api/enroll-token` `{"token": "..."}` | session + Origin + JSON + CSRF | `{ok, enroll_token_file, restart_needed}`; the token is never returned |
Other methods get 405; other paths 404; a wrong `Host` header 421; POST without the right `Origin` or CSRF token
403, with another content type 415, over 64 KiB 413.

## Examples
First run with a tray icon (creates `node.json` from the dashboard form):
```
python -m p2pmanager --config ~/p2p-node/node.json --tray
```
Every day, start the node too:
```
python -m p2pmanager --config ~/p2p-node/node.json --tray --start-node --no-browser
```
Go node instead of the bundled Python node:
```
python -m p2pmanager --config ~/p2p-node/node.json --node-exe /opt/p2p/p2pnode-go
```
Node in Docker with the status port published on loopback (`-p 127.0.0.1:8081:8081`), view only:
```
python -m p2pmanager --config ./node.json --status 127.0.0.1:8081 --no-node-control
```
Headless machine reached over SSH (forward the port, open the link locally):
```
ssh -L 8095:127.0.0.1:8095 node-host
python -m p2pmanager --config node.json --no-browser   # on node-host; open the printed link on your PC
```
