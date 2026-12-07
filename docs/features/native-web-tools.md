# Web tools on native nodes (ADR-057 NB7)

Status: built 2026-12-07 (Linux). Windows and macOS: not yet; the desktop app offers only "Off" there.

## 1. Overview

A node that runs the [built-in native sandbox](native-sandbox.md) (no Docker, no VM) could run code jobs, but it
could not offer the internet tools `web_fetch` and `web_search` ([web-fetch.md](web-fetch.md)). In the container
stack the web runner `p2pweb` sits on an internal Docker network whose only way out is the egress proxy
`p2pegress`. A desktop without containers has no such network.

NB7 rebuilds the same rule on a plain Linux desktop. The person chooses one setting, "Web tools", when they join a
gateway in the desktop app (Setup, Built-in sandbox):

| Choice | What runs | Network of the runner | Default |
|---|---|---|---|
| **Sandboxed** (`brokered`) | `p2pweb --native-host` outside any sandbox runs the egress proxy in-process; the runner runs inside `p2p-nativebox` with no socket rights at all and gets its connections handed over by the host. | `internal` | yes on Linux |
| **Off** (`off`) | No web runner. The node offers no internet tools. | none | yes on Windows/macOS (only choice) |
| **Without sandbox** (`unsandboxed`) | The same host, but the runner runs as a plain process. It still sends every page through the proxy, but nothing stops a compromised runner from opening its own connections. | `unconfined` | never; **INSECURE** opt-in |

Maintainer decision 2026-12-07: brokered is the default; off and unsandboxed are offered too, unsandboxed only as an
explicit opt-in on both the node and the gateway.

## 2. How it works

```mermaid
flowchart LR
  N[p2pnode] -- Unix socket web.sock 0600 --> H[p2pweb --native-host]
  H -- "'A' + node conn (SCM_RIGHTS, stdin)" --> C[p2pweb --brokered<br/>inside p2p-nativebox]
  C -- "'D' (stdout)" --> H
  H -- "'C' + socketpair end" --> C
  H -- in-process --> P[egress proxy<br/>public hosts only]
  P --> I[(Internet)]
```

1. The desktop app starts `p2pweb --native-host` (before the node) with an environment built from scratch
   (`builtin::web_env`): socket, mode, helper path, work folder, gateway id and public key.
2. The host checks every setting, refuses root, creates the node socket with mode 0600, and builds the egress
   proxy (`internal/egress`, mode `docs` by default) in its own process.
3. It starts the child: `p2p-nativebox exec --workspace <web-work> --read <p2pweb> --read <gateway.pub>
   --read <CA and library folders> --mem-mb 4096 -- <p2pweb> <p2pweb> --brokered`. Stdin and stdout of the child
   are two `SOCK_SEQPACKET` socketpairs; the child gets no other descriptor.
4. The child first proves that it cannot create sockets (`webbroker.SocketsBlocked` tries `AF_INET`, `AF_INET6`,
   `AF_UNIX` and `AF_NETLINK`, stream and datagram, and expects `EPERM`, `EACCES`, `ENOSYS` or `EAFNOSUPPORT`).
   Only then does it report network `internal`; otherwise it reports `unconfined`.
5. Every node connection the host accepts is passed to the child with a one-byte tag `A` and the descriptor
   (`SCM_RIGHTS`). The child serves its normal API on it (`GET /v1/web/info`, signed `POST /v1/web/fetch`).
6. To fetch a page the child writes `D` on its stdout channel. The host answers `C` with one end of a new
   socketpair whose other end the egress proxy serves as a local client, or `E` when the child already holds
   32 proxy connections or the host is stopping. The child then speaks HTTP CONNECT to the proxy over it, as in
   the container stack.
7. If the child exits, the host restarts it with a back-off of 1 s doubling to 1 min; the node socket stays open.

The node reads the runner's info record. `internal` is used as before. `unconfined` is used only when the node's
configuration has `web_allow_unconfined: true`, and the gateway accepts a node whose `net` record says
`unconfined` only with `GATEWAY_NET_ACCEPT_UNCONFINED=true`. Anything else (`direct`) is never used.

Key files: `P2P-AI-Nodes/Go/internal/webbroker/` (broker, child side, tests), `cmd/p2pweb/native.go`
(`--native-host`), `cmd/p2pweb/main.go` (`--brokered`), `internal/node/web_client.go` (opt-in check),
gateway `net_tools.go` (`parseNetCapsOpt`), desktop `core/src/builtin.rs` (`web_env`, `node_config`) and
`app/src-tauri/src/main.rs` (start and stop).

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| A compromised runner (a hostile page exploits the HTML parser) reaches the LAN, the host, Ollama or the gateway | Brokered: seccomp in `p2p-nativebox` forbids `socket`, `connect`, `bind`, `accept`; the only connections the child holds are the node connections and proxy connections the host handed it. The runner verifies this at start (`SocketsBlocked`) and reports `unconfined` if it is not true | NIST SC-7, AC-6; CWE-918 |
| A page on a private address (SSRF) | The egress proxy resolves names itself and refuses private, loopback, link-local and reserved addresses, as in the container stack; the gateway refuses URLs that name an IP or a local name | NIST SC-7; CWE-918 |
| The runner reads the person's files | Landlock read roots: the runner binary, the gateway public key, CA folders and loader libraries only; writes only in `builtin/web-work` | NIST AC-6; CWE-200 |
| A hostile child abuses the channel | One byte tags; a message with more than one descriptor is refused and closed; a child that sends a descriptor or an unknown tag on the dial channel gets the channel closed; at most 32 open proxy connections | CWE-20, CWE-400 |
| The child inherits secrets or proxy settings | The child environment is built from scratch (PATH, HOME, TMPDIR and the runner's own `P2P_WEB_*` limits); no `HTTPS_PROXY`, no tokens | CWE-526 |
| Another local user talks to the runner | Node socket mode 0600; the host refuses to run as root | NIST AC-3; CWE-732 |
| A replaced helper runs with the person's rights | `P2P_WEB_NATIVEBOX` must be absolute, named `p2p-nativebox`, a regular file not writable by group or others; the desktop app installs programs only after a SHA-256 check | CWE-426, CWE-732; NIST SI-7 |
| The runner forges commands | Unchanged: every fetch is signed by the gateway (Ed25519) and verified by the runner | CWE-345 |
| Unsandboxed mode used by accident | Three separate opt-ins: the person picks "Without sandbox (not safe)" (red warning in the app), the node config gets `web_allow_unconfined`, and the gateway operator sets `GATEWAY_NET_ACCEPT_UNCONFINED`. Without all of them the runner is not used | CISA Secure by Design; NIST CM-7 |
| Resource exhaustion | `--mem-mb 4096` for the child, the runner's own limits (body, text, time, concurrency), proxy byte and rate limits per day/minute | CWE-400, CWE-770 |

Accepted risk (docs/SECURITY-LOG.md, 2026-12-07): unsandboxed mode trusts the runner's own code to use the proxy.
Use it only on a machine with nothing private on it and no reachable private services.

## 4. How to use it

Desktop app (Linux): Setup, Built-in sandbox, fill in the join file and node name, pick **Web tools**:
"Sandboxed (recommended)", "Off" or "Without sandbox (not safe)", then Join gateway and Start. The app needs
`p2pweb` in the setup's `native-bin` folder (installers built with `scripts/native_bin.py` include it on Linux).

The gateway must offer internet tools: `GATEWAY_NET_TOOLS=admin` or `all` ([web-fetch.md](web-fetch.md)). For
unsandboxed runners also `GATEWAY_NET_ACCEPT_UNCONFINED=true`.

By hand (what the app does):

```bash
# Host: node socket, brokered runner inside the helper, docs-only proxy (placeholders, not real values).
P2P_WEB_SOCKET=$HOME/.p2p-ai/builtin/run/web.sock \
P2P_WEB_NATIVE=brokered \
P2P_WEB_NATIVEBOX=$HOME/.p2p-ai/native-bin/p2p-nativebox \
P2P_WEB_WORK_DIR=$HOME/.p2p-ai/builtin/web-work \
P2P_WEB_GATEWAY_ID=my-gateway \
P2P_WEB_GATEWAY_PUBKEY_FILE=$HOME/.p2p-ai/builtin/gateway.pub \
  p2pweb --native-host --check     # checks settings and exits
# then without --check to serve; set the node's "web_socket" to the same socket path.
```

All flags and variables: [commands/p2pweb.md](../commands/p2pweb.md).

## 5. Dependencies

No new third-party dependency. Go standard library (`syscall` for `socketpair` and `SCM_RIGHTS`),
`internal/egress` (already used by `p2pegress`), and the existing `p2p-nativebox` helper (Landlock 0.4.8,
seccompiler 0.5.0; checked 2026-12-06, see [native-sandbox.md](native-sandbox.md)).

## 6. Limitations and known risks

- Linux only. Windows (MXC) and macOS are later work; the app shows "Off" there.
- No browser (`web_browse`) in brokered mode: Chromium needs its own sockets and processes. `--brokered` refuses
  `P2P_WEB_BROWSER=1`.
- Landlock and seccomp need a kernel with Landlock (5.13+); without them `p2p-nativebox` refuses to start and the
  runner keeps restarting (see the host log). Brokered mode never falls back to unsandboxed by itself.
- Unsandboxed: see section 3.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| The app says "web tools are on: put p2pweb in native-bin" | The setup has no `p2pweb`. Rebuild with `scripts/native_bin.py build` or join again with Web tools Off. |
| The node offers no web tools; its log says the runner is `unconfined` | The runner could create a socket (unsandboxed, or the helper did not confine it). Use brokered mode, or opt in with `web_allow_unconfined` on purpose. |
| The gateway answers 409 `net_unavailable` for the node | The node's runner is `unconfined` and the gateway lacks `GATEWAY_NET_ACCEPT_UNCONFINED=true`. |
| Host log: "the web runner stopped ... restarting" again and again | Run `p2pweb --native-host --check`; check that `P2P_WEB_NATIVEBOX` is the right helper and that `p2p-nativebox --check` passes. |
| "pthread_create failed" in the child | A memory limit below 4096 MB; do not lower `--mem-mb`. |

## 8. Test evidence

- [HistoryTest/runs/2026-12-07_080857Z_native-web_f4ea4a3](../../HistoryTest/runs/2026-12-07_080857Z_native-web_f4ea4a3/RUN.md): e2e `--web brokered`, 13/13 pass (runner `internal`, real docs.python.org fetch through the proxy, private address refused).
- [HistoryTest/runs/2026-12-07_080912Z_native-web_f4ea4a3](../../HistoryTest/runs/2026-12-07_080912Z_native-web_f4ea4a3/RUN.md): e2e `--web unsandboxed` with both opt-ins, 13/13 pass (runner `unconfined`).
- [HistoryTest/runs/2026-12-07_080932Z_native-web_f4ea4a3](../../HistoryTest/runs/2026-12-07_080932Z_native-web_f4ea4a3/RUN.md): unit and component checks, fail only on a stale setup-bundle list (fixed).
- [HistoryTest/runs/2026-12-07_081321Z_native-web_f21b8fc](../../HistoryTest/runs/2026-12-07_081321Z_native-web_f21b8fc/RUN.md): unit and component checks re-run, pass.
- After merging main (PRs 674-676): [unit re-run](../../HistoryTest/runs/2026-12-07_082543Z_native-web_96a668c/RUN.md) pass, [brokered e2e](../../HistoryTest/runs/2026-12-07_082918Z_native-web_96a668c/RUN.md) 13/13 pass.
- Not yet: a Windows or PC run (Linux only), and the full PC run planned for later.
