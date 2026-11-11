# Design: federation v1 (gateway of gateways)

* **Status:** design (2026-11-09); slices 7a to 7d built, see the slice table. Platform roadmap phase 7 ([../platform-roadmap.md](../platform-roadmap.md)
  section 6). Open questions for the maintainer are in section 8. Slice 7a, the member client, is built in the Go
  gateway: [federation-member.md](federation-member.md) (it also defines the member protocol). Slice 7b, the hub, is
  built too: [federation-hub.md](federation-hub.md), with the `federation-hub` command (the O1 recommendation).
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
payments between operators, and the separate operator website.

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
  M->>M: verify envelope (pinned hub key, TTL, nonce); run as key "federation"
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
| later | the operator website, runs and files across networks, open joining | section 7 |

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

## 8. Open questions for the maintainer

| # | Question | Recommendation |
|---|---|---|
| O1 | Is the hub a separate command (`cmd/federation-hub` in the Go gateway module) or a mode of the gateway? | A separate command and image that reuses the gateway packages: a smaller attack surface and its own keys, with no duplicated code |
| O2 | Is the first operator website the hub's admin GUI, or a copy of the public web app as the brainstorm describes? | The admin GUI first (slice 7d); the web copy once federation has run for a while |
| O3 | Which member nodes may serve federated work by default? | Nodes at `trusted` or higher (`GATEWAY_FEDERATION_MIN_NODE_TRUST=trusted`); `public` nodes only when the operator lowers it |
| O4 | Should the project run an official hub, with its URL and key shipped as defaults? | Not before 7c has run; until then each member sets the URL and key explicitly |
