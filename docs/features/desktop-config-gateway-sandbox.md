# Desktop app setup: shared sandboxes, public STUN by default, master gateway opt-in (ADR-037)

Status: plan accepted 2026-11-30 ([ADR-037](../DECISIONS.md)). Phase P1 (public STUN by default, master gateway opt
in) is built; P2 to P6 are planned below.

## 1. Overview

The volunteer setup and the desktop app now cover more of what the network can do:

* **STUN works without the master gateway.** New setups ask the public STUN servers Google, Cloudflare and Nextcloud
  (the four TandemForge uses) unless the person picks their own list or turns STUN off.
* **The master gateway is opt in.** Nothing is sent to it, and nodes refuse its work, until the person turns sharing on.
* Planned: gateways and tool nodes host the sandbox for nodes that only lend models; nodes can auto-join a gateway that
  offers a sandbox; Docker, Podman and Codex pickers; desktop pages for features that only had env settings; a native
  Windows mode with no containers.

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

### 2.3 Planned phases

| Phase | What | Depends on |
| --- | --- | --- |
| P2 | Container engine picker at the top of Setup; "Windows jobs run in" picker (VM, AppContainer, Codex elevated, Codex restricted for own commands only) | ADR-036 (merged) |
| P3 | `GATEWAY_SANDBOX=local` (the gateway runs the sandbox itself); node role `models`, `tools` or `both`; `GATEWAY_TOOL_HOST=gateway|tools-node|any`; signed advert field `offers.sandbox` | P2 |
| P4 | Setup `--join auto`, `--want-sandbox`, `--directories`, `--serve-public-network`; gateway switch "Let nodes from the public network join" | P3 |
| P5 | Desktop pages for env-only features: public network, reputation and canaries, credits, MCP clients, flow limits, per-key internet tools, self-training | none |
| P6 | Native Windows mode: Go gateway and node as programs, Codex or AppContainer for Windows jobs, native Ollama guard | P2 |

## 3. How it is secure

| Threat | Control | Reference |
| --- | --- | --- |
| A new setup shares data with the master without the person knowing | Off by default in setup, compose, gateway and node; turning it on needs a second confirmation; the app fetches nothing unless `P2P_MASTER=on` (a damaged value counts as off) | NIST CM-7, CWE-359, CWE-1188 |
| Master work runs on a node whose operator did not agree | Node `serve_master` defaults to false and is enforced on the node before any handler | NIST AC-3, CWE-636 |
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
```

Desktop app: Setup page, Connectivity group. "STUN servers" (Public, Your own, Off); "Your STUN servers" is enabled
only for "Your own" and keeps the **Use TandemForge template** and **Use P2P-AI-Stuns** buttons. "Share with the
P2P-AI master gateway" is Off by default; choosing On asks for confirmation.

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
| NAT check says no STUN server answered | UDP may be blocked on your network; use a relay (`--relay`) or try `--stun-servers` with another server |

## 8. Test evidence

* Cloud run for P1: see [HistoryTest](../../HistoryTest/README.md) (`*_p1-stun-master_*` run folders).
* PC local-ci for P1: recorded in the same way once it has run.
