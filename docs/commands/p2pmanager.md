# `p2pmanager`: local node dashboard

## Purpose
Serves the read-only Node Manager dashboard for a running node on this computer. Feature page:
[features/node-manager.md](../features/node-manager.md).

## Synopsis
```
python -m p2pmanager --config FILE [--listen HOST:PORT] [--status HOST:PORT] [--no-browser]
python -m p2pmanager --version
```
Run from `P2P-AI-Nodes/Python` (or with that folder on `PYTHONPATH`).

## Privileges
Run as the normal user who runs the node. It needs no administrator or root rights: it binds an unprivileged
loopback port and only reads `node.json`. Do not run it as root/Administrator.

## Options
| Option | Argument | Default | Allowed values | What it does | Security notes |
|---|---|---|---|---|---|
| `--config` | path | (required) | readable `node.json`, 1 MiB at most | Config to display; its `status_listen` is the address polled | Only display keys are returned; key, token and TLS file contents are never read |
| `--listen` | `HOST:PORT` | `127.0.0.1:8095` | `127.0.0.1`-`127.255.255.255`, `localhost` or `[::1]`; port 0-65535 (0 = any free port) | Address the dashboard is served on | Non-loopback hosts are refused (exit 2) |
| `--status` | `HOST:PORT` | `status_listen` from the config | loopback host, port 1-65535 | Node status server to poll (useful for a node in Docker) | Non-loopback hosts are refused (exit 2) |
| `--no-browser` | none | off | | Print the sign-in link but do not open a browser | |
| `--version` | none | | | Print `p2pmanager 0.1.0` and exit 0 | |
| `-h`, `--help` | none | | | Usage text | |

There are no options that weaken security (no "listen on all interfaces", no "disable sign-in").

## Environment variables
None. The node's own `P2P_NODE_CONFIG` is not read; pass `--config`.

## Output
* stdout: `Dashboard: http://127.0.0.1:PORT` and `Sign-in link (single use, valid 2 minutes): http://...`.
  The link is a credential for 2 minutes: do not paste it into chats or tickets.
* stderr: timestamped log lines (`INFO`/`WARNING`): sign-in success/failure and refused requests, with the client
  address. Tokens and cookies are never logged.

## Exit codes
| Code | Meaning |
|---|---|
| 0 | Stopped normally (Ctrl+C) or `--version` |
| 1 | Cannot listen on the address (port in use) |
| 2 | Bad usage: missing `--config`, non-loopback `--listen`/`--status`, malformed address |

## HTTP routes (for reference)
| Route | Session | Returns |
|---|---|---|
| `GET /login?token=T` | no | 303 to `/` with a session cookie, or 403 |
| `GET /` | yes | Dashboard page (401 page without a session) |
| `GET /static/app.js`, `/static/app.css` | yes | Page assets |
| `GET /api/status` | yes | `{reachable, healthy, error, status, address}` |
| `GET /api/config` | yes | `{path, valid, error, settings, status_listen}` |
| `GET /api/about` | yes | `{manager_version}` |
Any other method gets 405; any other path 404; a wrong `Host` header 421.

## Examples
Basic, node on the default status address:
```
python -m p2pmanager --config ~/p2p-node/node.json
```
Node in Docker with the status port published on loopback (`-p 127.0.0.1:8081:8081`):
```
python -m p2pmanager --config ./node.json --status 127.0.0.1:8081
```
Headless machine reached over SSH (forward the port, open the link locally):
```
ssh -L 8095:127.0.0.1:8095 node-host
python -m p2pmanager --config node.json --no-browser   # on node-host; open the printed link on your PC
```
Any free port:
```
python -m p2pmanager --config node.json --listen 127.0.0.1:0
```
