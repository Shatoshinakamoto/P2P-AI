# Desktop app setup: shared sandboxes, public STUN by default, master gateway opt-in (ADR-037)

Status: plan accepted 2026-11-30 ([ADR-037](../DECISIONS.md)). Phase P1 (public STUN by default, master gateway opt
in) and P2 (container engine and "Windows jobs run in" pickers) are built; P3 to P6 are planned below.

## 1. Overview

The volunteer setup and the desktop app now cover more of what the network can do:

* **STUN works without the master gateway.** New setups ask the public STUN servers Google, Cloudflare and Nextcloud
  (the four TandemForge uses) unless the person picks their own list or turns STUN off.
* **The master gateway is opt in.** Nothing is sent to it, and nodes refuse its work, until the person turns sharing on.
* **The container engine is the first choice** after the role (Automatic, Docker, Podman), not hidden in Advanced.
* **"Windows jobs run in"** picks the Windows VM or this Windows computer through OpenAI Codex's sandbox; with Codex
  the app sets the sandbox up (administrator prompt) and starts and stops the runner.
* Planned: gateways and tool nodes host the sandbox for nodes that only lend models; nodes can auto-join a gateway that
  offers a sandbox; desktop pages for features that only had env settings; a native Windows mode with no containers.

## 2. How it works

### 2.1 STUN choice (P1, built)

`setup.sh --stun public|custom|off` decides which STUN servers the connectivity agent (gateway `reach-agent --stun`,
node `gateway-relay` `P2P_EGRESS_REACH_STUN`) and the desktop NAT check ask:

| `--stun` | Servers written to `P2P_REACH_STUN_SERVERS` | When |
| --- | --- | --- |
| `public` (default) | `stun.l.google.com:19302,stun.cloudflare.com:3478,stun1.l.google.com:19302,stun.nextcloud.com:3478` | nothing typed |
| `custom` | the `--stun-servers` list (1 to 4 `host:port`) | implied by `--stun-servers` |
| `off` | empty: relays only | chosen by the person |

Setup also writes `P2P_REACH_STUN_MODE` (read only by the desktop app) and prints which servers are asked. The app's
Connectivity page shows the source ("Public servers", "Your own list", "Off"). With the master gateway on, the signed
P2P-AI-Stuns list (ADR-032 phase 5, live after phase 6) can still be picked as a custom list.

### 2.2 Master gateway opt in (P1, built)

| Place | Before | Now |
| --- | --- | --- |
| `setup.sh --master` | `on` | `off` |
| Compose `GATEWAY_MASTER` / `P2P_NODE_SERVE_MASTER` fallbacks | `on` / `1` | `off` / `0` |
| Go gateway `GATEWAY_MASTER` default | `on` | `off` |
| Go node `serve_master` default (`P2P_NODE_SERVE_MASTER`) | `true` (`1`) | `false` (`0`) |
| Desktop app fetches the P2P-AI-Stuns list | unless `P2P_MASTER=off` | only when `P2P_MASTER=on` |
| Desktop Setup, choosing "On" | no prompt | second confirmation (it sends the gateway's advert to the master) |

```mermaid
flowchart LR
  S[Setup page] -->|--stun public| E[.env P2P_REACH_STUN_SERVERS]
  S -->|--master off default| M[.env P2P_MASTER=off]
  E --> A[reach-agent / gateway-relay]
  E --> N[desktop NAT check]
  A -->|STUN UDP| P[Google, Cloudflare, Nextcloud]
  M -->|nothing sent| X[master gateway]
```

### 2.3 Container engine and Windows jobs pickers (P2, built)

The Setup page's groups now start with **What this computer does**, then **Container engine** (`--engine`: Automatic,
Docker, Podman). A new group **Windows jobs** sits before the Windows VM group:

| "Windows jobs run in" | `--windows-jobs` | What setup does | Where |
| --- | --- | --- | --- |
| Windows VM (recommended) | `vm` (default) | nothing new: the Windows VM options below decide (`--windows-auto`) | any OS whose Docker has KVM |
| This computer, Codex sandbox (experimental) | `codex-elevated` | adds `compose.windows-host.yml` (+ `-remote` for a remote gateway, + `-local` for the own gateway, which accepts the runner's isolation `host-os`), writes `P2P_WINDOWS_JOBS`, `P2P_WINDOWS_HOST_RUNNER_PORT=7400`, prints `setup: windows-jobs: ready\|missing` | Windows with Docker Desktop |

With `codex-elevated` the Windows VM options are switched off (`requires: windows-jobs = vm`) and not sent, and the
Setup page shows **Windows jobs on this computer**:

```mermaid
flowchart LR
  P[Setup page panel] -- "check / setup / uninstall (allow-list)" --> C[core winjobs.rs]
  C -- "fixed args" --> H["winbox-bin/p2p-winbox-codex.exe\n--check | --setup | --uninstall --yes"]
  H -. "UAC prompt (setup, remove)" .-> W[(Codex accounts,\nfirewall + WFP rules)]
  P -- "Start runner" --> R["winbox-bin/p2psandbox.exe\ncodex-elevated, 127.0.0.1:7400"]
  N["p2p-node-windows-host\n(container)"] -- "bridge, host.docker.internal" --> R
```

* **Programs:** `p2psandbox.exe`, `p2p-winbox-codex.exe` and Codex's `codex-command-runner.exe` and
  `codex-windows-sandbox-setup.exe` go in the setup folder's `winbox-bin/` (built as in
  [codex-windows-sandbox.md](codex-windows-sandbox.md) section 4; git-ignored). The release archive will carry them
  once releases resume.
* **Set up (needs admin)** runs `p2p-winbox-codex.exe --setup`: Codex's accounts, firewall rules and P2P-AI's WFP
  loopback block, through Windows' UAC prompt. **Check again** runs `--check` (setup state and backends).
  **Remove** stops the runner and runs `--uninstall --yes`.
* **Start runner** starts `p2psandbox.exe` with `P2P_SANDBOX_BACKEND=codex-elevated`, the setup's gateway id and
  `gateway/gateway_public_key_hex`, the helper's path, the work folder `%LOCALAPPDATA%\P2P-AI\codex-work`,
  `P2P_SANDBOX_LISTEN=127.0.0.1:<port>` and the log `winbox-bin/runner.log` (last lines shown). The app stops it when
  it closes.

AppContainer and Codex restricted are not offered here: the runner serves only `vm` and `codex-elevated`, and Codex
restricted never runs gateway work (ADR-036); both come with the native Windows mode (P6).

### 2.4 Planned phases

| Phase | What | Depends on |
| --- | --- | --- |
| P3 | `GATEWAY_SANDBOX=local` (the gateway runs the sandbox itself); node role `models`, `tools` or `both`; `GATEWAY_TOOL_HOST=gateway|tools-node|any`; signed advert field `offers.sandbox` | P2 |
| P4 | Setup `--join auto`, `--want-sandbox`, `--directories`, `--serve-public-network`; gateway switch "Let nodes from the public network join" | P3 |
| P5 | Desktop pages for env-only features: public network, reputation and canaries, credits, MCP clients, flow limits, per-key internet tools, self-training | none |
| P6 | Native Windows mode: Go gateway and node as programs, Codex or AppContainer for Windows jobs, native Ollama guard | P2 |

## 3. How it is secure

| Threat | Control | Reference |
| --- | --- | --- |
| A new setup shares data with the master without the person knowing | Off by default in setup, compose, gateway and node; turning it on needs a second confirmation; the app fetches nothing unless `P2P_MASTER=on` (a damaged value counts as off) | NIST CM-7, CWE-359, CWE-1188 |
| Master work runs on a node whose operator did not agree | Node `serve_master` defaults to false and is enforced on the node before any handler | NIST AC-3, CWE-636 |
| Windows jobs reach the person's files or network | `codex-elevated` only (separate offline account, WFP block, ADR-036); `codex-restricted`/`appcontainer` refused by setup and the app; the VM and the host runner cannot both be chosen | NIST AC-6, SC-7; ADR-036 |
| A setting or the webview changes what the app runs | Programs only from `<setup>/winbox-bin/` with fixed names; fixed argument lists; a fixed runner settings list after removing inherited `P2P_SANDBOX_*`; port 1024-65535 or refused; gateway id and key from the setup | CWE-426, CWE-78, CWE-88, CWE-526, CWE-20 |
| Elevation without the person knowing | Set up and Remove are confirmed in the app and elevate only in Windows' UAC prompt; no credentials stored | NIST AC-6, CWE-250 |
| The runner outlives the app | One runner at a time, owned by the app, stopped on exit and before Remove | CWE-404 |
| STUN operators learn the computer's public address | Disclosed in the option hint, the setup output and the Connectivity page; `--stun off` asks nobody | CWE-359 (disclosed trade-off, ADR-037 D3) |
| Option smuggling or a malformed server list | `--stun` allow-list; `stun_list_re` for servers; a list with `--stun public` or `off` is refused (exit 1), never silently dropped | CWE-20, CWE-88, NIST CM-6 |
| Set up again quietly changes the STUN choice | The app reads `P2P_REACH_STUN_MODE` back; the public list never comes back as a typed list | NIST CM-3 |

## 4. How to use it

Command line:

```sh
./setup.sh --role both                          # public STUN, master off (defaults)
./setup.sh --role gateway --public-host gw.example.org --stun off
./setup.sh --role node --stun-servers 203.0.113.7:3478 ...   # your own STUN server (custom)
./setup.sh --role gateway --public-host gw.example.org --master on   # opt in to the master
./setup.sh --role both --engine docker --windows-jobs codex-elevated # Windows jobs on this Windows computer (Codex)
```

Desktop app: Setup page, Connectivity group. "STUN servers" (Public, Your own, Off); "Your STUN servers" is enabled
only for "Your own" and keeps the **Use TandemForge template** and **Use P2P-AI-Stuns** buttons. "Share with the
P2P-AI master gateway" is Off by default; choosing On asks for confirmation.

Windows jobs on this computer (Windows with Docker Desktop):

1. Build or copy `p2psandbox.exe`, `p2p-winbox-codex.exe` and Codex's two programs into the setup folder's
   `winbox-bin/` ([codex-windows-sandbox.md](codex-windows-sandbox.md) section 4).
2. Setup page: Container engine **Docker**; Windows jobs run in **This computer, Codex sandbox**; confirm; Set up.
3. In **Windows jobs on this computer**: **Set up (needs admin)** and accept the Windows prompt, then **Start
   runner**. Start the stack (Start). The node `<name>-winhost` joins and takes Windows jobs.

## 5. Dependencies

No new dependencies. Public STUN servers used by default: `stun.l.google.com`, `stun1.l.google.com` (Google),
`stun.cloudflare.com` (Cloudflare), `stun.nextcloud.com` (Nextcloud); they only answer STUN Binding requests.

## 6. Limitations and known risks

* Public STUN by default discloses the computer's public address to those operators (accepted, ADR-037 D3).
* Setups made before ADR-037 keep `P2P_MASTER=on` when run again from the app, because the old default cannot be told
  apart from a choice. Turn it off on the Setup page if you never meant to share.
* The deprecated Python, TypeScript, Rust and C++ nodes still default `serve_master` to true; setup does not offer them.
* `setup.ps1` passes `--stun` and `--master` straight to `setup.sh` (it is a launcher), so the same defaults apply.

## 7. Troubleshooting

| Message | Fix |
| --- | --- |
| `--stun-servers sets --stun custom; it cannot be used with --stun public` | Drop `--stun public` (or `off`), or drop the list |
| `--stun custom needs --stun-servers` | Give 1 to 4 `host:port` entries |
| `--stun: public, custom or off` | Use one of the three words |
| Connectivity page: "Not asked: master gateway sharing is off" | Expected by default; STUN still works through the servers listed above it |
| `--windows-jobs codex-elevated needs Windows with Docker Desktop` | Run it on Windows, or keep the Windows VM |
| `--windows-jobs codex-elevated needs Docker Desktop; Podman cannot reach the runner` | Choose Docker as the container engine |
| Panel: Programs in winbox-bin "Missing" | Put the four programs in `winbox-bin/`, then Check again |
| Runner stops at once | Read the log lines in the panel: the runner refuses an elevated start, a work folder Everyone may write, or a failed network check ([commands/p2psandbox.md](../commands/p2psandbox.md)) |
| "the gateway's public key is not in gateway/ yet" | Start the stack first: setup (and Start runner, with your own gateway) copies the key from the running gateway; then Start runner again |
| NAT check says no STUN server answered | UDP may be blocked on your network; use a relay (`--relay`) or try `--stun-servers` with another server |

## 8. Test evidence

* Cloud run for P1: see [HistoryTest](../../HistoryTest/README.md) (`*_p1-stun-master_*` run folders).
* PC local-ci for P1: [2026-11-30_194722Z_local-ci-pr640_0fcddd2](../../HistoryTest/runs/2026-11-30_194722Z_local-ci-pr640_0fcddd2/RUN.md).
* Cloud run for P2: [2026-11-30_200528Z_p2-pickers_5825737](../../HistoryTest/runs/2026-11-30_200528Z_p2-pickers_5825737/RUN.md)
  (273 passed); PC local-ci: [2026-11-30_210519Z_local-ci-pr641_fab44c4](../../HistoryTest/runs/2026-11-30_210519Z_local-ci-pr641_fab44c4/RUN.md) (4/4). 
* PC click-through of P2 (Windows 11 Pro, Docker Desktop): [2026-11-30_231532Z_p2-click-through_b023622](../../HistoryTest/runs/2026-11-30_231532Z_p2-click-through_b023622/RUN.md)
  (7/7: pickers, Set up, panel, Start runner, a Windows job run as the Codex sandbox account); fixes found there:
  [2026-11-30_231433Z_p2-runner-key_b023622](../../HistoryTest/runs/2026-11-30_231433Z_p2-runner-key_b023622/RUN.md).
