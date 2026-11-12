# Network map: the whole P2P-AI network from the Federation Hub down to the nodes

* **Status:** reference and design (2026-11-12). Solid lines are built; dashed lines are designed in
  [federation-design.md](federation-design.md) section 9 (the Federation Hub and gateways of gateways) and not built yet.
* **Source:** maintainer request 2026-11-12: "a fully captured network diagram of the full network layout from this top
  level all the way down to the gateways of gateways, p2p nodes and p2p gateways".
* **Related:** [federation-hub.md](federation-hub.md), [federation-member.md](federation-member.md),
  [decentralized-network-design.md](decentralized-network-design.md), [node-lifecycle.md](node-lifecycle.md),
  [gateway-trust-levels.md](gateway-trust-levels.md), [../api/node-port.md](../api/node-port.md).

## 1. Overview

The network has five layers. Each layer talks only to the layer next to it, always over a link the lower side opens
(outbound), and each link has its own keys and its own trust level.

| Layer | What it is | Built in |
|---|---|---|
| 1. Federation Hub site | The public website and its web admin: the P2P-Web pages plus the hub views (members, clusters, project placement, this map drawn from live data) | `decentralized/web`, served by `decentralized/gateway` |
| 2. Hubs (gateways of gateways) | A root hub, optional child hubs (a hub that is itself a member of a hub), and admin-defined clusters of members | Go gateway, `federation-hub` command |
| 3. Gateways | Member gateways that serve their own users and, when they joined a hub, federated requests | Go gateway, `decentralized/gateway` (TypeScript); the Python, TypeScript and Rust gateways run alone (no federation) |
| 4. Nodes | Machines that run models: attached NODE-SPEC nodes in five languages, HTTP nodes, distributed clusters | `P2P-AI-Nodes` (Go, Python, TypeScript, Rust, C++), `P2P-AI-Distributed` |
| 5. Node services | What a node uses on its own machine: the model backend and the optional sandbox and web runners | Ollama, `p2psandbox`, `p2pweb`, `p2pegress` |

Discovery directories sit beside layers 2 to 4: gateways publish signed advertisements there, and nodes and gateways
that opted in look gateways up.

## 2. The whole network, top to bottom

Arrows point from the upper layer to the lower one (the direction work flows). Every link is **opened by the lower
side** (outbound from the member or node), so no member gateway or node needs an open port.

### 2.1 From the site to the gateways

```mermaid
flowchart TD
  U["Users and apps<br/>(browser, OpenAI / Ollama clients)"]
  WA["Web admin<br/>(account + TOTP)"]
  subgraph L1["1. Federation Hub site"]
    WEB["decentralized/web<br/>P2P-Web pages + Federation Hub tab"]
    DGW["decentralized/gateway<br/>(main gateway, TypeScript)"]
  end
  U -->|"HTTPS: API key or account"| WEB
  WA -->|"HTTPS: admin account"| WEB
  WEB -->|"same origin, strict CSP"| DGW

  subgraph L2["2. Hubs: gateways of gateways"]
    ROOT["Root hub<br/>(federation-hub, Go)"]
    subgraph CL1["Cluster eu-gpu (admin-defined)"]
      MA["Gateway A (Go)"]
      MB["Gateway B (Go)"]
    end
    subgraph CL2["Cluster volunteers (open joining)"]
      MC["Gateway C (Go)"]
      CH["Child hub<br/>(a hub that is a member)"]
    end
    MD["Gateway D (Go)"]
    ME["Gateway E (decentralized)"]
  end
  DGW -->|"pool requests: hub user key,<br/>project pseudonym (planned)"| ROOT
  DGW -.->|"monitor key, GET only (planned)"| ROOT
  ROOT -->|"site's own nodes as a member<br/>(DGW_FEDERATION)"| DGW
  ROOT -->|"fed_infer / fed_cancel<br/>effective trust: trusted"| MA
  ROOT -->|"trusted"| MB
  ROOT -->|"open joining: public"| MC
  ROOT -.->|"hub_path, depth at most 3 (planned)"| CH
  CH -.-> MD
  CH -.-> ME

  subgraph L4["4. Nodes (each gateway has its own)"]
    NA["Go, Python, TypeScript,<br/>Rust and C++ nodes"]
    HN["HTTP nodes<br/>(Ollama behind HMAC)"]
    DC["Distributed cluster<br/>(P2P-AI-Distributed)"]
    VN["Volunteer nodes<br/>(discovery: auto)"]
  end
  MA -->|"signed commands (node attach)<br/>node trust: private / trusted"| NA
  MA -->|"HMAC-signed HTTP"| HN
  MA -->|"HTTP, cluster distributed"| DC
  MC -->|"node attach, open enrollment<br/>node trust: public"| VN

  DIR["Discovery directories<br/>(decentralized/directory)"]
  MA -->|"signed advertisement"| DIR
  DGW -->|"signed advertisement"| DIR
  VN -->|"look up; latency measured by the node"| DIR
```

### 2.2 Inside one member gateway and one node machine

```mermaid
flowchart TD
  PW["P2P-Web (original web app)<br/>and API clients"]
  subgraph G["3. Member gateway (Go)"]
    GA["Go gateway<br/>keys, quotas, trust levels, catalog,<br/>scheduler, projects, context pool"]
    FM["federation member client<br/>(outbound to the hub)"]
    NL["node listener<br/>(node attach, NODE-SPEC)"]
  end
  PW -->|"HTTPS, API key"| GA
  GA --- FM
  GA --> NL
  subgraph N["4. Attached nodes"]
    NGo["Go node"]
    NPy["Python node"]
    NTs["TypeScript node"]
    NRs["Rust node"]
    NCpp["C++ node"]
  end
  NL -->|"signed commands in held heartbeats<br/>(link opened by the node)"| NGo
  NL --> NPy
  NL --> NTs
  NL --> NRs
  NL --> NCpp
  subgraph M["5. On the Go node's machine"]
    OL["Ollama<br/>(loopback or allowed URL)"]
    SB["p2psandbox runner<br/>(network none, unix socket)"]
    WR["p2pweb runner<br/>(internal network)"]
    EG["p2pegress proxy<br/>(allow-listed hosts)"]
  end
  NGo -->|"/api/chat, /api/embed, /api/pull"| OL
  NGo -->|"run_job, sessions"| SB
  NGo -->|"web_fetch"| WR
  WR -->|"CONNECT only"| EG
```

## 3. Trust on each link

The level a request needs (`private` > `trusted` > `public`) must be met at every hop; nothing a lower side sends
can raise its own level ([gateway-trust-levels.md](gateway-trust-levels.md)).

| Link | Who sets the level | Rule |
|---|---|---|
| Node to gateway | The gateway operator: approval record or `GATEWAY_NODE_TRUST`; open enrollment is always `public` | A node below the request's level is never used, not even as a fallback |
| Member gateway to hub | The hub admin, at approval; open joining is always `public` | **Effective trust** = the lower of the member's level and the level of the member's nodes that serve it ([federation-hub.md](federation-hub.md) section 2.2) |
| Member gateway's own floor | The member operator: `GATEWAY_FEDERATION_MIN_NODE_TRUST`, default `trusted` (decision O3) | Federated work never reaches the member's nodes below this level |
| Child hub to parent hub (planned) | The parent hub admin | The child's effective trust is the lowest level along the whole chain down to the node; a parent never gets a higher level than its child grants |
| Site to hub (built, slice 7h part 1) | The hub admin issues a **monitor key** (`DGW_HUB_MONITOR_KEY_FILE`); cluster changes optionally with `DGW_HUB_ADMIN_KEY_FILE` | Read only: `GET` on the hub's member, cluster and placement routes; no approve, revoke, token or settings access |
| Public offer / consume | Each gateway's own switches (ADR-021) | Public-origin requests only; the remote gateway and node can read them |

## 4. What travels on each link

| Link | Carries | Never carries |
|---|---|---|
| Node to gateway | Capabilities (hardware, loaded models with digests, sandbox and web runner records, features such as `embed_v1`), heartbeats, command results, job events | The gateway's keys; the node's files outside the commands it was sent |
| Gateway to node | Signed commands from a closed set (NODE-SPEC 3.2): `load_model`, `unload_model`, `run_inference`, `embed`, `run_job`, `web_fetch`, sessions, `eval_job`, cancels | Shell commands, file paths outside the sandbox, anything unsigned |
| Member to hub | Capacity records: per model the digests and node **counts** per level, free slots, quota left; answers to federated requests | Node ids, names, endpoints, hardware, users, keys, projects |
| Hub to member | `fed_infer`, `fed_cancel`, opt-in `fed_experience` | Any command that reads or changes the member's users, keys, files, nodes or settings |
| Site to hub (planned) | Read-only lists for the diagram and the placement table | The hub admin key; anything the browser can see (the site's server calls the hub) |

## 5. Counting gateways in a nested network

A child hub reports one capacity record upward, like any member. Its record adds (slice 7g, built 2026-11-12,
[federation-design.md](federation-design.md) section 9.3): `gateways` (itself plus the leaf gateways under it),
`depth` (hubs between it and its leaf gateways) and `kind` `hub`; each federated request carries `hub_path` (hub
ids, for the loop check). The root hub's total gateway count is
the sum of its direct members' `gateways` (a plain gateway counts 1). The placement function (section 9.4 of the
design) uses that total.

## 6. Limitations

* Capacity, models and gateway counts are self-reported by members and child hubs; the hub labels them
  `self_reported` and checks only their shape and bounds.
* A member operator at the right level can read the federated prompts their nodes serve (federation-design.md
  section 7).
* Only the Go gateway and the decentralized gateway can be federation members today; the Python, TypeScript and Rust
  gateways run alone.
