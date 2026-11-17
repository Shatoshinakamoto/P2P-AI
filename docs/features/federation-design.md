# Design: federation v1 (gateway of gateways)

* **Status:** design (2026-11-09); slices 7a to 7d built, see the slice table. Platform roadmap phase 7 ([../platform-roadmap.md](../platform-roadmap.md)
  section 6). Open questions for the maintainer are in section 8. Slice 7a, the member client, is built in the Go
  gateway: [federation-member.md](federation-member.md) (it also defines the member protocol). Slice 7b, the hub, is
  built too: [federation-hub.md](federation-hub.md), with the `federation-hub` command (the O1 recommendation).
* **Decisions 2026-11-12:** the maintainer answered section 8. The Federation Hub becomes the public network's
  website and grows into a hierarchy of hubs with clusters and project placement: section 9 (design, not built).
  The whole network is drawn in [network-map.md](network-map.md).
* **Source:** the brainstorm's "gateway of gateways" and the safer design the roadmap already chose instead: opt-in,
  outbound, a scoped role and no admin access.

## 1. Overview

Today every P2P-AI network is one gateway with its own nodes. A user of network A cannot use a model that only
network B's nodes hold, and an operator with spare capacity cannot offer it beyond their own users.

Federation adds a **hub**: a service that independent gateways (**members**) can join, so that a request the hub
receives can run on any member network that serves the model at the trust level the request needs.

What federation v1 is:

* **Opt-in per member.** A gateway joins only when its operator configures a hub URL, the hub's public key and a hub
  enrollment token. Off by default; there is no hard-coded hub.
* **Outbound only.** The member connects to the hub, as a node connects to its gateway. A member needs no new open port.
* **A fixed, small command set.** The hub can ask a member to run an inference, and to cancel it. There is no command
  that reads or changes a member's users, keys, files, nodes or settings, so no hub key, stolen or not, can do that.
* **Under the member's limits.** Federated requests run on the member as one internal API key with the operator's caps,
  through the member's own scheduler, trust levels, model catalog, rate limits and usage records.
* **Leavable at any time** by either side, and every federated request is audit-logged on both sides.

What it is not (left for later, section 7): sandbox runs and files across networks, open joining by strangers,
payments between operators. The operator website (the Federation Hub site) and nested hubs are designed in section 9.

## 2. How it works

```mermaid
sequenceDiagram
  participant U as Hub user
  participant H as Hub
  participant M as Member gateway
  participant N as Member's node
  M->>H: hello (hub enrollment token), auth (member federation key)
  loop every heartbeat
    M->>H: capacity: models, node counts per trust level, free slots, limits
    H-->>M: queued signed commands (fed_infer, fed_cancel, opt-in fed_experience)
  end
  U->>H: POST /v1/chat/completions (model, X-P2P-Trust)
  H->>H: pick a member: model served, member trust and node trust high enough, capacity, member quota
  H-->>M: fed_infer (Ed25519 envelope signed with the hub command key)
  M->>M: verify envelope (pinned hub key, TTL, nonce), then run as key "federation"
  M->>N: run_inference (the member's own signed command)
  N-->>M: tokens
  M->>H: events: tokens, completed (bounded)
  H->>H: re-validate fields and sizes, label member and "self_reported"
  H-->>U: stream
```

### 2.1 Joining

The hub operator issues a **member enrollment token** (one per member, revocable). The member operator sets
(proposed names, section 5):

| Setting | Meaning |
|---|---|
| `GATEWAY_FEDERATION` | `off` (default) or `on` |
| `GATEWAY_FEDERATION_URL` | the hub's member address, `https://` only |
| `GATEWAY_FEDERATION_HUB_KEYS` | the hub's command public key (64 hex), or two during a rotation |
| `GATEWAY_FEDERATION_TOKEN_FILE` | file holding the member enrollment token (a file, never an environment value) |
| `GATEWAY_FEDERATION_KEY_FILE` | the member's own Ed25519 federation identity, created owner-only on first start |
| `GATEWAY_FEDERATION_CA_FILE`, `GATEWAY_FEDERATION_TLS_PIN_SHA256`, `GATEWAY_FEDERATION_CLIENT_CERT/KEY` | private CA, leaf pin and optional mutual TLS, as nodes have (NODE-SPEC section 10) |
| `GATEWAY_FEDERATION_PROXY` | `http://host:port` of a CONNECT proxy for the hub link only, usually the reach sidecar for a hub behind NAT (ADR-026 phase 3, [nat-traversal-design.md](nat-traversal-design.md#48-the-gateway-of-gateways-hub-and-hubs-behind-nat)); TLS stays verified inside the tunnel |

The member then speaks the node attachment protocol's shape to the hub (`hello` with the token, `auth` with a
challenge signed by its federation key, then heartbeats), on a separate hub listener and with separate keys. Reusing
that shape means reusing its tested controls: single-use nonces, session tokens, per-IP lockout, bounded queues
([node_attach.go](../../P2P-AI-Gateways/Go/internal/gateway/node_attach.go)). The hub keeps a member pending until its
operator approves it, as gateways do for nodes ([node-approval.md](node-approval.md)), and gives each member a trust
level (`trusted` for operators it has vetted, `public` otherwise).

### 2.2 What a member reports

Each heartbeat carries a **capacity record**: for each model the member offers to the federation, its name and catalog
digest (when the member uses a model catalog), how many nodes in service hold it at each trust level, and free slots;
plus the member's remaining federation quota and software version. It never carries node ids, addresses, hardware
details or user data: the hub needs to route, not to know the member's contributors.

### 2.3 Running a federated request

1. The hub picks a member whose record serves the model, whose own trust at the hub and whose node trust both meet
   the request's level, and which has free slots and quota left.
2. It queues a `fed_infer` command: `{request_id, model, messages or prompt, options, stream, min_trust, user}` where
   `user` is an opaque per-hub-user pseudonym (for the member's per-user fairness, never an identity).
3. The member verifies the envelope with the pinned hub key (the strict NODE-SPEC 3.1 parser: TTL, clock skew, nonce,
   signature), checks the command type against its allow-list and runs the request as its internal **federation key**:
   role `user`, `min_trust` at least `GATEWAY_FEDERATION_MIN_NODE_TRUST`, monthly token cap, rate limit and concurrency
   from `GATEWAY_FEDERATION_*` settings. From there it is an ordinary request on the member.
4. Tokens and the final result go back on the member's outbound connection (`POST` events, size-bounded). The hub
   rebuilds the answer from allow-listed fields and caps their size, as the gateway does for peer run results
   ([sandbox-runner.md](sandbox-runner.md)), and labels it with the member and `verification: self_reported`.
5. When the hub user disconnects, the hub sends `fed_cancel`; the member cancels its node job
   ([node-lifecycle.md](node-lifecycle.md)).

### 2.4 Effective trust

A federated prompt is seen by the member operator and by the member node that runs it. So the level a request gets is
the lower of the member's trust at the hub and the node's trust at the member: a `trusted` request needs a `trusted`
member *and* a member node at `trusted` or `private`. A `private` request is never federated (only the hub
operator's own machines are `private` to the hub).

### 2.5 Leaving and revocation

* Member: `GATEWAY_FEDERATION=off` and a restart, or the admin action `POST /v1/admin/federation/leave` (drops the
  connection at once, refuses queued commands, remembered across restarts).
* Hub: revoking a member ends its session and refuses its token; rotating the hub command key takes effect on members
  when they list the new key (`GATEWAY_FEDERATION_HUB_KEYS` holds two during the change).

## 3. How it is secure

| Threat (STRIDE) | Control | Reference |
|---|---|---|
| A stolen hub key takes over member networks (Elevation) | The protocol has no admin command; a member refuses every command type outside `fed_infer`, `fed_cancel` and (since 2026-11-11) `fed_experience`. The first two run only as its capped federation key, so a hub key can at most spend that quota. `fed_experience` is refused unless the member's operator opted in (`GATEWAY_EXPERIENCE_ACCEPT_TRUST`); with it a hub key can also place experience records in the member's separate foreign store: closed-shape data under caps that nothing executes or reads into a prompt ([network-self-training.md](network-self-training.md) section 2.1b) | NIST AC-6, AC-3; CWE-269 |
| Forged or replayed hub commands (Spoofing, Tampering) | Ed25519 envelopes verified with the pinned hub key by the strict NODE-SPEC 3.1 parser: TTL at most 300 s, nonce cache, decoded-nonce replay key | NIST SC-8, SC-13, IA-3; CWE-345, CWE-294 |
| A man in the middle on the member link | HTTPS required (no plaintext option), optional private CA, leaf pin and mutual TLS; envelopes are signed on top of TLS | NIST SC-8, SC-23; CWE-319, CWE-295 |
| A rogue member joins (Spoofing) | Per-member enrollment token from the hub operator, Ed25519 challenge, hub-side approval before any work; members start at `public` trust | NIST IA-3, AC-2; CWE-306 |
| A member reads or keeps prompts (Information disclosure) | Effective trust (section 2.4): requests go only to members, and member nodes, at the level the request needs; `private` requests never leave the hub. The hub sends a pseudonym, never the user's identity | NIST AC-4, SC-7; CWE-200 |
| A member lies about capacity or returns bad output (Repudiation, Tampering) | The record is a routing hint labelled `self_reported`; answers are rebuilt from allow-listed fields with size caps; the hub keeps per-member error and latency counts so operators can lower a member's trust or revoke it | NIST SI-10; CWE-345, CWE-20 |
| The hub floods a member (Denial of service) | The member's caps for the federation key (concurrency, rate, monthly tokens) and its normal admission control; bounded command queues and event sizes on both sides | NIST SC-5; CWE-770, CWE-400 |
| The hub learns the member's contributors | Capacity records carry counts per trust level, never node ids, addresses or hardware | NIST AC-4; data minimisation |
| No record of what was federated (Repudiation) | Both sides log every federated request (request id, member, model, token counts, outcome, duration) in the structured log; never prompt text | NIST AU-2, AU-3, AU-12; CWE-532 |
| A member cannot leave a compromised hub | Leave is a local switch or admin action, effective at once; nothing on the member depends on the hub | NIST AC-2(3) |

The member keeps every control it has today. Federation adds one internal key and one outbound client; it does not
open a port or add an inbound route.

## 4. How to use it (planned)

Hub operator: run the hub, issue a member token (`POST /v1/admin/federation/tokens`), approve the member when it
appears (`POST /v1/admin/federation/members/approve`), and give it a trust level. Built in slice 7b:
[federation-hub.md](federation-hub.md) section 4.

Member operator:

```bash
# deploy/gateway/.env (proposed settings, section 5)
GATEWAY_FEDERATION=on
GATEWAY_FEDERATION_URL=https://hub.example.org:8443
GATEWAY_FEDERATION_HUB_KEYS=<64 hex from the hub operator>
GATEWAY_FEDERATION_TOKEN_FILE=/run/secrets/federation_token
GATEWAY_FEDERATION_MAX_CONCURRENT=4
GATEWAY_FEDERATION_MONTHLY_TOKENS=5000000
GATEWAY_FEDERATION_MIN_NODE_TRUST=trusted
```

`GET /v1/admin/federation` shows the link state, the last capacity record sent, and the quota used.

## 5. Implementation plan

| Slice | Contents | Tests |
|---|---|---|
| 7a | Member client in the Go gateway: settings and validation, outbound attach to a hub, capacity records, `fed_infer` and `fed_cancel` under the federation key, audit log events, `GET /v1/admin/federation`, leave | a fake hub in Go tests: hostile commands (unknown types, bad signatures, replays, oversized fields), quota and cancel; admin wizard schema lists every new setting |
| 7b (built 2026-11-09) | Hub: member listener (the node attach pattern with its own keys and tags), enrollment tokens, member approval and trust, routing to members as registry entries per level, re-validation of results, per-member counters in the admin view. Members answer whole in this slice; token streaming and Prometheus metrics per member come later | Go tests with real member gateways and a hostile raw member; mutation checks of the approval, effective trust, caps, concurrency and re-validation |
| 7c | Compose overlay `deploy/compose.federation.yml` (a hub, two member gateways, each with a node and the mock Ollama) and smoke checks: enrollment and approval, effective trust, routing by model and level, streaming, plain chat only, revocation, hub restart. Built 2026-11-09: `scripts/p2p.py docker-federation` ([../commands/p2p-docker-federation.md](../commands/p2p-docker-federation.md)). Not yet in the Compose run: quota exhaustion, member leave (both in the Go tests) and hub key rotation | cloud Docker runs pass (Python and Go nodes, 52/52); a PC real-model run is still open |
| 7d | Hub admin pages (members, health, capacity, usage, tokens, revoke) in the admin GUI. Built 2026-11-09: the Federation tab of the Go gateway's admin page ([gateway-admin-gui.md](gateway-admin-gui.md)), hub and member views | `TestAdminPageFederationTab`; browser check against a real hub and member, 19/19 (2026-11-09) |
| 7e-7j | The Federation Hub site, nested hubs, clusters, project placement and the monitor key (maintainer decision 2026-11-12) | section 9.6 |
| later | runs and files across networks | section 7 |

## 6. Dependencies

Go standard library only, like the gateway (`crypto/ed25519`, `crypto/tls`). No new third-party code is planned.

## 7. Limitations and known risks

* **Members see federated prompts.** Effective trust limits which members get which requests, but a member operator
  at the right level can read the prompts their nodes serve. This is the same trade as `trusted` nodes today.
* **Self-reported capacity and answers.** v1 has no proof that a member ran the right model; the model catalog digest
  helps only when both sides use catalogs. Bad-output checks and reputation are on the public-network track
  ([../public-network.md](../public-network.md)).
* **No runs or files across networks in v1.** The roadmap's signed download links for cross-network files come with
  `fed_run` later.
* **No payments.** Usage is recorded on both sides; settling it between operators is out of scope.
* **One hub per member in v1.** Joining several hubs multiplies the quota questions; it can come later.
* **Not for strangers yet.** Open joining needs the public-network controls (Sybil resistance, abuse handling) first.

## 8. Questions for the maintainer (answered 2026-11-12)

The maintainer's answers are in the last column; section 9 turns O1 and O2 into a design.

| # | Question | Recommendation | Decision (2026-11-12) |
|---|---|---|---|
| O1 | Is the hub a separate command (`cmd/federation-hub` in the Go gateway module) or a mode of the gateway? | A separate command and image that reuses the gateway packages: a smaller attack surface and its own keys, with no duplicated code | The hub goes hand in hand with the decentralized "gateway of gateways" design: a public network of usable models, built easily and automatically from free volunteers. Kept as its own role and keys (`federation-hub`), deployed together with the decentralized site as **hub mode** (section 9.1) |
| O2 | Is the first operator website the hub's admin GUI, or a copy of the public web app as the brainstorm describes? | The admin GUI first (slice 7d); the web copy once federation has run for a while | A copy of the original website (same layout, design and functions) with the hub functions on top: the decentralized web frontend **is** the Federation Hub. Plus clusters of gateways, gateways of gateways, projects balanced over the pooled power, cluster management for a signed-in web admin, and a full network diagram (section 9) |
| O3 | Which member nodes may serve federated work by default? | Nodes at `trusted` or higher (`GATEWAY_FEDERATION_MIN_NODE_TRUST=trusted`); `public` nodes only when the operator lowers it | Trusted is fine: the default stays `trusted` |
| O4 | Should the project run an official hub, with its URL and key shipped as defaults? | Not before 7c has run; until then each member sets the URL and key explicitly | "It depends": decided per deployment. Nothing ships a hub URL or key as a default; an official hub can be offered later as a documented, opt-in preset (section 9.7) |

## 9. The Federation Hub as the public network (design, maintainer decision 2026-11-12)

Built so far: slice 7e (clusters, the monitor key role and the extended members list, 2026-11-12; see
[federation-hub.md](federation-hub.md) section 2.6). The rest is design. The decentralized site thread builds the website (`decentralized/web`,
`decentralized/gateway`); this thread builds the hub side in the Go gateway. The whole network, from the site down
to the node services, is drawn in [network-map.md](network-map.md).

### 9.1 What the maintainer asked for

1. The hub goes **hand in hand with the decentralized "gateway of gateways"**: a public network of usable models that
   free volunteers create easily and automatically (open joining and discovery, already built at `public` trust:
   [public-consume.md](public-consume.md), [node-discovery.md](node-discovery.md)).
2. The public website is a **copy of the original website** (P2P-Web layout, design and functions) with the hub on
   top, so the decentralized web frontend **is the Federation Hub**. The site already has the P2P-Web pages and
   accounts ([decentralized-web.md](decentralized-web.md), PRs #369 and #371).
3. **Clusters of gateways**, managed on the site by a signed-in web admin.
4. **Gateways of gateways**: a hub can itself be a member of a hub, so the network can keep growing; every gateway
   under a child hub counts in the total.
5. **Projects balanced over the pooled power**: the pool is divided equally over all projects of all users, and the
   number of gateways per project is estimated from the total projects and the total gateways.
6. A **full network diagram** from the top level down to gateways of gateways, P2P nodes and P2P gateways
   ([network-map.md](network-map.md), and a live one on the site drawn from the hub's data).

**Hub mode** is the deployment that puts these together: the Go `federation-hub`, the decentralized gateway with the
site, and a discovery directory, in one Compose project (`deploy/compose.hub-site.yml`, slice 7j, tested by
[`scripts/p2p.py docker-hub-site`](../commands/p2p-docker-hub-site.md)). The hub keeps its
own process, keys and listener (decision O1); the site reaches it only through the narrow links of section 9.2.

### 9.2 How the site and the hub connect

```mermaid
flowchart LR
  B["Browser<br/>(user or web admin)"] -->|"HTTPS, same origin"| S["decentralized/gateway<br/>+ decentralized/web"]
  S -->|"1. member link: its own nodes join the pool<br/>(DGW_FEDERATION, built)"| H["federation-hub (Go)"]
  S -->|"2. hub user key: project requests to the pool<br/>X-P2P-Project: pseudonym (planned)"| H
  S -->|"3. monitor key, GET only:<br/>members, clusters, placement (built; placement 7f)"| H
  WA["web admin action<br/>(create cluster, move member)"] --> S
  S -->|"4. hub admin key from a file,<br/>allow-listed admin calls (planned)"| H
```

1. **Member link** (built): the site's own nodes serve federated work like any member's.
2. **Pool requests** (planned): a project's chat on the site goes to the hub as a hub user, with the header
   `X-P2P-Project: <32 hex>`, a pseudonym the site computes as HMAC-SHA256(site secret, project id). The hub never sees
   a project id, name or owner; it only counts distinct pseudonyms (section 9.4).
3. **Monitor key** (built 2026-11-12, slice 7e): a hub key with the new role `monitor`. It may call only `GET` on
   `/v1/admin/federation/hub`, `/members`, `/clusters` and `/placement`; every other admin route answers 403. The site
   keeps it in a file setting (for example `DGW_HUB_MONITOR_KEY_FILE`), calls the hub from its server only, and passes
   allow-listed fields to the browser. The browser never holds a hub key.
4. **Admin actions** (planned): cluster changes need the hub admin key. The site may hold it in a file setting
   (`DGW_HUB_ADMIN_KEY_FILE`) for its web admin, sends only the allow-listed cluster calls of section 9.5 with it, and
   records each one in its own audit log with the web admin's account. An operator who does not want the site to hold
   the admin key leaves the setting empty and manages clusters in the hub's own admin page.

### 9.3 Gateways of gateways (nested hubs)

A Go gateway may run as a hub **and** as a member of another hub. The child hub's member client reports its own
capacity upward like any member: it builds the record from its catalog, which already counts its members' routing
entries at their effective trust, so the chain of trust levels is applied without a new rule.

| Addition | Where | Rule |
|---|---|---|
| `gateways` | capacity record | Leaf gateways under this member: 1 for a plain gateway, the sum over its approved, connected members for a hub (capped at 100 000) |
| `depth` | capacity record | 0 for a plain gateway, 1 + the largest `depth` of its members for a hub. A record with `depth` above 3 is not routed (`MaxFederationDepth`) |
| `kind` | capacity record | `go`, `decentralized` or `hub`; display only |
| `hub_path` | `fed_infer` | The ids of the hubs the request passed, root first, at most 4. A hub appends its own id before forwarding |

**Loop check (fail closed, CWE-835):** a hub refuses a `fed_infer` whose `hub_path` already holds its own id or has 4
entries, with `failed_precondition` / `federation_loop`. A gateway also refuses to start as a member of a hub whose
id equals its own hub id. Because every level only sends work downward and the depth is bounded, a request crosses
at most 4 hubs.

**Effective trust in a chain:** the level a request gets is the lowest along the whole chain: root's trust in the
child, the child's trust in its member, and that member's node level. A child can only lower what reaches its
members; it can never raise it.

**Built (slice 7g, 2026-11-12):** `P2P-AI-Gateways/Go/internal/gateway/federation_nested.go`. Two compatibility
rules were added: a hub lists `nested_v1` under `features` in its hello answer and members send the three record
fields only then (an older hub refuses unknown record fields); a hub sends `hub_path` only to members whose record
carried them. A hub's `gateways` counts itself plus its members. The upstream user pseudonym is passed through the
child's own HMAC, so one root user is one user at every level. The child's own dispatch repeats the loop check.

### 9.4 Project placement (a pure function)

The hub balances projects over the pool. Placement is **advice plus a routing preference**: the hub tries a project's
placed members first and falls back to every other eligible member, so a placement never makes a request fail. It
never moves files, memory or keys; those stay on the site.

**Inputs**

* `projects`: the active project pseudonyms the hub saw in the last 30 days (at most 100 000; the oldest are dropped
  first). `N` is their number. A project may carry a `cluster` pin set by the web admin.
* `members`: per direct member: `id`, `slots` (its reported `max_concurrent`, 0-64), `reliability` `r`, `online`,
  `cluster`, effective trust, and `gateways` (section 9.3).
* `r` is (ok + 1) / (ok + failed + 2) over the member's federated requests of the last 24 hours (a new member starts
  at 0.5).

**Function** `place(project, members, N) -> [member ids]`, for each project on its own:

1. **Eligible** members `E`: online, approved, `r >= 0.2`, `slots >= 1`, effective trust at least the level the
   project's requests need, and, when the project is pinned, in that cluster. `E` empty gives `[]`.
2. **Power** of a member: `P = slots x r`. **Share** of one project: `s = (sum of P over E) / N`.
3. **Bounds:** `k_min = min(2, |E|)` (two, so there is a failover), `k_max = min(8, |E|)`.
4. **Order** `E` by `score = -ln(u) / P`, smallest first, ties by member id, where
   `u = (first 8 bytes of SHA-256("p2p-place-v1" 0x00 project 0x00 member id) as an unsigned big-endian integer + 0.5) / 2^64`.
   This is weighted rendezvous hashing: each member is a project's first choice with probability `P / sum P`, so load
   follows power, and when a member joins or leaves only the projects that pick it change.
5. **Take** members in that order until the count is at least `k_min` and their power adds up to at least `s`, or the
   count reaches `k_max`.

The number of gateways behind a project is the sum of `gateways` over its members, and the hub reports the average
over all projects as `gateways_per_project`. Implementations use IEEE-754 double precision; the test vectors are made
with a margin of at least 1e-9 between neighbouring scores, so Go and TypeScript agree on every vector.

**Built (slice 7f, 2026-11-12):** `P2P-AI-Gateways/Go/internal/gateway/federation_hub_place.go`, with the vectors in
`decentralized/protocol/vectors/placement.json` (eight cases: this example with 4, 12 and 1 projects, a cluster pin,
the k_max and k_min bounds and an empty pool; plus three `u` values). A vector file entry holds the members, `N`, the
pin and, per project, the full order with scores and the placed members. In the hub, "effective trust" means the
member has a routing entry at or above the request's level. The header is read only when the hub is on. The cluster
pin comes in `X-P2P-Project-Cluster` (one value, empty or a cluster name; slice 7g PR), because `X-P2P-Cluster`
already is the tier routing switch.

**Worked example.** Six members; `gw-e` is below the reliability floor and `gw-f` is offline, so `E` holds four:

| Member | slots | r | P | Eligible |
|---|---|---|---|---|
| gw-a | 8 | 1.0 | 8.0 | yes |
| gw-b | 4 | 0.5 | 2.0 | yes |
| gw-c | 6 | 1.0 | 6.0 | yes |
| gw-d | 2 | 0.9 | 1.8 | yes |
| gw-e | 8 | 0.1 | 0.8 | no (`r < 0.2`) |
| gw-f | 8 | 1.0 | 8.0 | no (offline) |

The pool's power is 17.8. With **4 projects** each share is `s = 17.8 / 4 = 4.45`:

| Project | Order by score (score) | Placed | Power placed |
|---|---|---|---|
| proj-1 | gw-a (0.1036), gw-b (0.1591), gw-c (0.2081), gw-d (0.5447) | gw-a, gw-b | 10.0 |
| proj-2 | gw-b (0.0068), gw-c (0.0141), gw-a (0.1006), gw-d (2.5076) | gw-b, gw-c | 8.0 |
| proj-3 | gw-c (0.0135), gw-a (0.0832), gw-b (0.3719), gw-d (0.8891) | gw-c, gw-a | 14.0 |
| proj-4 | gw-d (0.0698), gw-a (0.1013), gw-c (0.1211), gw-b (0.3279) | gw-d, gw-a | 9.8 |

With **12 projects** (`proj-1` to `proj-12`) the share falls to 1.483, every project gets the two-member minimum, and
the members are picked 11 (gw-a), 7 (gw-c), 3 (gw-b) and 3 (gw-d) times: roughly in proportion to their power, with
the failover member adding to the strong ones. With **1 project** the share is the whole pool, so it gets all four.

### 9.5 Clusters

A cluster is a named group of direct members, made by the hub admin (or the web admin through the site, section 9.2
item 4). Clusters label and filter; they do not change trust.

| Route (built 2026-11-12) | Role | What it does |
|---|---|---|
| `GET /v1/admin/federation/clusters` | admin, monitor | `{clusters: [{name, label, members: [member_id], open}]}` |
| `POST /v1/admin/federation/clusters` `{name, label}` | admin | Create; `name` matches `^[a-z0-9][a-z0-9-]{0,31}$`, at most 64 clusters |
| `PATCH /v1/admin/federation/clusters/{name}` `{label}` | admin | Rename the label |
| `DELETE /v1/admin/federation/clusters/{name}` | admin | Only when empty (409 otherwise) |
| `POST /v1/admin/federation/members/cluster` `{member_id, cluster}` | admin | Move a member; `""` takes it out of any cluster |
| `GET /v1/admin/federation/placement` | admin, monitor | `{projects, gateways_total, power_total, share, gateways_per_project, sampled, members: [{member_id, cluster, kind, gateways, slots, reliability, eligible, power, projects}]}`: counts per member, never pseudonyms |
| `GET /v1/admin/federation/members` (extended) | admin, monitor | Adds `cluster`, `kind`, `gateways`, `depth`, `reliability` and, for a child hub, `children`: the counts its record reports (never its members' ids) |

Clusters are saved in the hub's members file (`GATEWAY_FEDERATION_HUB_MEMBERS_FILE`, owner-only, written atomically).
A member opened through open joining goes into the cluster named by `GATEWAY_FEDERATION_HUB_OPEN_CLUSTER` (default
`volunteers`), so volunteers appear in one place on the site.

### 9.6 Slices

| Slice | Owner | Contents | Tests |
|---|---|---|---|
| 7e (built 2026-11-12) | this thread | Hub: role `monitor` for keys, clusters (file, routes, open-joining cluster), extended members list (`kind`, `gateways`, `depth`, `reliability`, `cluster`) | Go tests: monitor key refused on every write route and on tokens, cluster name rules, file round trip, mutation checks |
| 7f (built 2026-11-12) | this thread | Placement: pure function, `X-P2P-Project` (32 hex only), bounded active-project set, routing preference, `GET .../placement`; vectors in `decentralized/protocol/vectors/placement.json` for the TypeScript mirror | the vectors, the worked example above, a fallback test (placed members busy), privacy test (no pseudonym in any admin answer) |
| 7g (built 2026-11-12) | this thread | Nested hubs: hub plus member in one gateway, `gateways`/`depth`/`kind` in the record, `hub_path` and the loop check, depth limit | three-level Go test (root, child, grandchild member), a two-hub loop refused, depth 4 refused |
| 7h | site thread | Federation Hub tab: live diagram from the monitor routes, cluster editing, placement table, "what if" view with the TypeScript mirror | site tests; checked against the vectors |
| 7i | site thread | Site to hub links: `DGW_HUB_MONITOR_KEY_FILE`, `DGW_HUB_ADMIN_KEY_FILE`, pool requests with the project pseudonym | site tests with a real Go hub |
| 7j (built 2026-11-12) | this thread | Hub mode: `deploy/compose.hub-site.yml` (hub, site, discovery directory, two members with nodes and the mock Ollama) and a smoke run, `scripts/p2p.py docker-hub-site` ([commands/p2p-docker-hub-site.md](../commands/p2p-docker-hub-site.md)). The site advertises itself in the directory. | cloud Docker 55/55 checks (2026-11-12); a PC run with images built from the Dockerfiles is next |

### 9.7 How it is secure

| Threat | Control | Reference |
|---|---|---|
| The browser or a stolen site session gets hub admin power | The browser never holds a hub key; reads use the `monitor` role (GET on four routes only); writes go through the site's server with an allow-list and the site's audit log, and need a web admin with TOTP | NIST AC-6, AC-3; OWASP API5; CWE-269 |
| The hub learns which user or project sent a prompt | `X-P2P-Project` is an HMAC pseudonym made by the site; the hub stores only a bounded set of them with a 30-day expiry and shows counts, never pseudonyms | NIST AC-4; data minimisation |
| A loop between hubs multiplies a request | `hub_path` loop check and depth limit 3, refused before any routing | CWE-835, CWE-400 |
| A child hub claims a huge pool to draw work | `gateways`, `slots` and `depth` are bounded and labelled `self_reported`; power uses measured reliability; the admin can lower its trust, move it to a cluster or revoke it | NIST SI-10; CWE-20 |
| Placement starves or pins a project | Placement is a preference with fallback to every eligible member; only an admin cluster pin is a hard filter | NIST SC-5 |
| A trust level is raised through nesting | Effective trust is the lowest level along the chain; nothing a member reports raises it | NIST AC-4; CWE-807 |

**Official hub (decision O4, "it depends"):** no hub URL or key is shipped as a default. When an official hub runs,
its URL and public key are published as an opt-in preset that an operator copies in on purpose; joining stays off
until then.

### 9.8 Open points (the recommended answer is applied until the maintainer says otherwise)

* Equal shares per project (as asked) or weighted by each project's recent use? Recommended: equal, as asked; a weight
  can be added later without changing the vectors' format.
* Should the site hold the hub admin key at all (section 9.2 item 4)? Recommended: optional and off by default; the
  hub's own admin page always works.
