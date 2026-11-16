# Design: decentralized discovery, public network access and the `decentralized/` project

* **Status:** design (2026-11-09). Nothing here is built. Everything it describes is **off by default** and opt-in.
* **Decision record:** [ADR-021](../DECISIONS.md).
* **Builds on:** federation v1 ([federation-design.md](federation-design.md), built in PRs #109, #111, #113), trust levels
  ([gateway-trust-levels.md](gateway-trust-levels.md), [../public-network.md](../public-network.md)), the context pool
  ([context-pool.md](context-pool.md), ADR-020) and the fail-closed rules of ADR-013.
* **Source:** maintainer request 2026-11-09 ("opt in" discovery, public network access and a `decentralized/` project with
  a React front end and a TypeScript gateway).

## 1. Overview

Today a node attaches to one gateway that its operator configured by hand, and a gateway reaches other networks only
through a federation hub it was given a token for. This design adds two **independent, opt-in** layers and one new
project folder:

| Layer | Who opts in | What it does |
|---|---|---|
| **Discovery** (section 3) | a gateway (advertise) and a node (look up and auto-connect) | Gateways publish signed advertisements. A node that opted in finds gateways, measures latency itself and connects to the best one. |
| **Public network access** (section 4) | a gateway (offer capacity, and separately consume it) and a node (serve public-network requests) | A gateway that opted in may send a request to another discovered gateway, picked at random from the best-latency ones that have enough tiers and nodes. |
| **`decentralized/`** (section 5) | the maintainer | A React mobile-first front end and a TypeScript gateway server for the maintainer's own main gateway and the public site, with projects, persistent project memory and an admin view across gateways. |

Four separate switches, each default off, so a node or gateway can take part in one and not the others:

| Setting (proposed) | Where | Meaning |
|---|---|---|
| `GATEWAY_DISCOVERY_ADVERTISE` | gateway | publish this gateway's signed advertisement |
| `GATEWAY_PUBLIC_OFFER` | gateway | let other gateways send public-network requests to this gateway's eligible nodes |
| `GATEWAY_PUBLIC_CONSUME` | gateway | let this gateway forward public-origin requests to a discovered gateway |
| `discovery` (`off`, `suggest`, `auto`) | node | `suggest` lists gateways for the operator to confirm; `auto` also connects |
| `serve_public_network` | node | this node may run requests that came from the public network (default `false`) |

**Terms.** A **directory** is a plain HTTPS service that stores and serves signed advertisements. It is not a trust
anchor: it only helps find gateways. An **advertisement** is a small signed record a gateway publishes about itself.
A **public-origin request** is a request that entered at one gateway and is run at another because of the public
network feature (it is distinct from a request from a gateway's own users).

## 2. What exists, what is missing

Reused unchanged: Ed25519 gateway and node identities (NODE-SPEC), pinned gateway public keys, enrollment tokens and
approval, trust levels `private` > `trusted` > `public`, the fail-closed rule `no_eligible_node`, the federation member
protocol with its two-command allow-list (`fed_infer`, `fed_cancel`), per-member quotas and audit logs.

Missing: a way to find a gateway without being handed its address, key and token; a latency measurement a gateway
cannot fake; a node-side switch for public-network work; open joining (federation v1 needs a token per member); and a
front end for end users.

## 3. Discovery

### 3.1 Why not "STUN"

> **Superseded 2026-11-16** by [nat-traversal-design.md](nat-traversal-design.md) (ADR-026, proposed): since ADR-025
> many gateways are volunteers' home PCs behind NAT, so real STUN, hole punching and a relay are now designed. The
> bootstrap and registry described here stay as they are.

STUN reveals a host's public address to a peer behind NAT. Gateways are servers that already have a reachable address,
so there is nothing for STUN to solve. What is needed is a **bootstrap and registry**: where do I learn that gateway X
exists, with which key, and is it alive. The word "STUN-style" in the request is read as that (an open question for the
maintainer in section 9 asks to confirm it).

### 3.2 Options

| | A. Central directory run by the project | B. Operator-configured list of directories plus gossip | C. A full DHT (Kademlia, libp2p) |
|---|---|---|---|
| Works on day one | yes | yes (one directory is a list of one) | needs many peers and a heavy dependency |
| Single point of failure or control | yes | no: anyone can run a directory, a node uses several | no |
| Spoofing resistance | the directory could lie | advertisements are signed, so a directory cannot forge one, only hide one | signed records, but Sybil and eclipse attacks on the routing table |
| New dependency | none | none (HTTPS and Ed25519 already used) | yes, large (against CLAUDE.md section 2) |
| Effort | small | small to medium | large |

**Recommendation: B.** Phase 1 ships the directory service and the signed advertisement format. Peer exchange between
directories and gateways (gossip) is phase 2. A DHT stays an option for later; the advertisement format does not
depend on how records travel. There is **no hard-coded directory**: an operator sets `discovery_directories` (URLs
with an optional pinned directory key). The project may publish a recommended list in the docs, which the operator
copies on purpose.

### 3.3 The advertisement

A canonical-JSON record signed with the gateway's Ed25519 key (the same key nodes already pin):

| Field | Purpose |
|---|---|
| `v`, `gateway_id`, `public_key` | format version; the id is derived from the key, so an id cannot be claimed without the key |
| `endpoints` | HTTPS URLs for the API, the node attach port and the probe endpoint (section 3.4); no plain HTTP |
| `seq`, `issued_at`, `expires_at` | strictly increasing sequence, 24 h maximum lifetime; a directory keeps the highest `seq` per key and drops expired records (replay and stale-record defence) |
| `enrollment` | `closed` (needs a token the node has), `open` (any node may attach at trust `public`) or `approval` (attach, then wait for an admin) |
| `offers_public` | whether the gateway takes part in public network access (section 4) |
| `summary` | **self-reported** coarse numbers: model names, node counts per trust level, region label. Shown for ranking hints only and never used for a security decision. |
| `terms_url`, `contact` | the gateway's contributor terms and an abuse contact (optional) |
| `reach` | optional, added 2026-11-16 (ADR-026): `relays` (1 to 4 https URLs) and `rendezvous` (0 to 4). With relays listed, `endpoints` may use the relay name `<gateway_id>.reach.p2p-ai.invalid` of this advert's own id, so a gateway behind NAT is listed without port forwarding. See [nat-traversal-design.md](nat-traversal-design.md) |

An advertisement contains no user data, no node identities and no address of any node.

### 3.4 Latency is measured by the node, never advertised

A gateway can claim any latency. The node therefore measures it: `GET /v1/probe?nonce=...` on the advertised endpoint
returns the nonce signed with the gateway key plus a server timestamp. The node sends several probes, keeps the median
round trip, and rejects the gateway if the signature does not match the advertised key (so an attacker cannot answer
for someone else's key, and a replayed answer fails because the nonce is fresh). The probe endpoint is unauthenticated
by design, tiny, rate limited and does no work beyond one signature (NIST SC-5, CWE-400).

**Selection.** The node ranks gateways that pass the checks by median latency, then by `enrollment` mode it is
allowed to use. `suggest` mode stops there and shows the list. `auto` mode connects to the best one and keeps two
fallbacks; it re-probes on a slow schedule and moves only when another gateway is better by a margin (hysteresis, so
the node does not flap).

### 3.5 What auto-connect may and may not do

* Auto-connect applies only to gateways whose advertisement says `enrollment: open` or `approval`. A node never
  receives a token from a directory and never guesses one (CWE-798).
* A discovered gateway is a **stranger**. The node's operator sets a policy in the node config (proposed names):
  `discovery_min_terms` (require a `terms_url`), `discovery_allow_regions`, `discovery_denylist` (gateway ids) and
  `discovery_max_gateways` (default 1).
* The node pins the key from the advertisement and verifies it again at attach time. If the key at the endpoint
  differs from the advertised key the attach fails (spoofed endpoint, CWE-295).
* A node attached through discovery is `public` trust at that gateway until its operator approves it higher (the rule
  in public-network.md section 2.2: a node never chooses its own level).
* A node that is already attached to a configured gateway never leaves it because of discovery. Discovery adds a
  gateway only when `discovery: auto` and the configured gateway is absent or the operator listed it as `fallback`.

## 4. Public network access

### 4.1 The node-side opt-out

`serve_public_network` defaults to **false**. A node attached to a gateway that took part in the public network is
**never** given a public-origin request unless the node's operator turned this on. The node reports the setting in its
`hello`; the gateway treats it as a **restriction** the node asked for. This is safe to trust, because a value that only
reduces the node's own exposure cannot be abused (unlike a node's claim about its own trust level, which is ignored).
Defence in depth: every command the gateway signs carries an `origin` field (`own` or `public_network`), and a node with
`serve_public_network: false` refuses `public_network` commands locally and counts the refusal. The gateway stays
the enforcer (a lying gateway can mislabel an origin, which is why a node should not attach to a gateway it does not
trust).

### 4.2 Gateway side: offer and consume are separate

| Role | Behaviour | Fail-closed rule |
|---|---|---|
| **Offer** (`GATEWAY_PUBLIC_OFFER`) | Accepts public-origin requests from another gateway and runs them on nodes that have `serve_public_network: true` **and** are at trust `public` (or higher, if the operator set a floor) at this gateway. Uses the federation member code path, with a per-peer quota and an overall cap on public-origin share of capacity. | No eligible node means `503 no_eligible_node`, never a fallback to a node that did not opt in. |
| **Consume** (`GATEWAY_PUBLIC_CONSUME`) | For a request whose key allows public use, picks a peer gateway from discovery, sends a `fed_infer`-style command and relays the answer. | No peer means the request fails; it never runs on the gateway's own `private` or `trusted` nodes in place of the public path, and never the other way round. |

A request is allowed on the public network only if its API key was created with `min_trust: public` (the "user opts in
with a warning" rule, public-network.md section 2.3). `private` and `trusted` requests are never sent out.

### 4.3 Choosing the peer

1. Candidates: discovered gateways with `offers_public`, a valid advertisement, not on the denylist and not
   quarantined (section 6).
2. Filter by what is needed: the model, enough nodes and tiers. The advertised `summary` only pre-filters. The peer
   confirms live capacity in a short `capacity` exchange (same record as federation, section 2.2 of
   federation-design.md), so a gateway that overstates its capacity fails the exchange and takes a reputation strike.
3. Rank by the **requesting gateway's own latency measurement** (section 3.4) and pick **at random from the best
   few** (for example the best three), weighted by free capacity. Randomisation makes it harder to aim a flood at one
   gateway or to attract a victim's traffic by being the single fastest.
4. Retry on another candidate only for a failure before any token streamed, and never on a candidate of a lower level.

### 4.4 Privacy of public requests (stated plainly)

A public-network request is seen in plain text by the remote gateway and by its node. There is no end-to-end
encryption and no confidential computing on volunteer hardware (public-network.md section 1). The design therefore:
(a) allows it only for keys created with `min_trust: public` and a visible warning, (b) shows the user which level the
request ran at (never node names or addresses), (c) strips metadata before sending (no API key, no user id, no
project name, a per-request pseudonym as the hub already does), (d) sends no project files, workspace or context pool
content, only the prompt and attachments the user chose, and (e) keeps no prompt text in the directory, the discovery
layer or any log (CWE-532, CWE-359). A user who cannot accept this uses `trusted` or `private`.

## 5. The `decentralized/` project

A new top-level folder. It does not change the existing gateways, nodes or web app.

```
decentralized/
  README.md
  gateway/      TypeScript server (Node 22, tsc, node:test, no runtime framework)
  web/          React app, mobile first, one codebase for users and the admin area
  directory/    the discovery directory service (also TypeScript, same repo toolchain)
  protocol/     shared types and test vectors (advertisement, probe, public-origin envelope)
```

### 5.1 The gateway (`decentralized/gateway`)

One language, TypeScript, as requested. It is the maintainer's **main gateway**: the public face and the aggregate
view. It is a **new** server, not a rewrite of the small `P2P-AI-Gateways/TypeScript` conformance gateway and not a
wrapper around the Go gateway.

* **Compatibility is tested, not assumed.** It must pass the existing gateway conformance suite (129 cases) for the
  routes it implements, and share the advertisement and federation test vectors with the Go gateway.
* **Project work and persistent memory.** Projects, files and the context pool follow ADR-020: the same on-disk
  layout (blobs keyed by digest, tiered summaries, lexical and embedding indexes), one folder per project, removed
  with the project, untrusted-content marking, project roles checked on every call. A format-compatibility test
  against Go-written pools keeps the two implementations honest. This is the largest piece (phase 4).
* **Load balancing across opted-in gateways.** It speaks the discovery and public-offer protocols of section 3 and 4
  and, for its own users, treats discovered and federated gateways as capacity with a trust level. Its own nodes
  keep the private level.
* **Admin side.** One admin area (separate login, mandatory second factor, loopback or allow-listed network only by
  default) shows every connection and node from the gateways it knows. For the maintainer's own gateways the data is
  complete (it is the operator). For discovered gateways it shows only what they advertise and what this gateway
  itself observed (latency, success and failure counts, quota use). A remote gateway's node list is never fetched,
  because a stranger's gateway does not owe the maintainer that and the federation protocol has no command for it.
* **No new trust path.** The main gateway holds no special rights at other gateways. It enrolls like any member.

### 5.2 The web app (`decentralized/web`)

React with TypeScript, built with Vite, plain CSS or a small utility layer, **mobile first** (single column layout, large
touch targets, no hover-only controls, an offline-tolerant chat draft). Two areas, one build:

* **Public front end:** sign in, create or open a project, chat, read and edit files with the model, run tests and
  debug in a sandbox run, see the project's memory (what the context pool knows and when it was summarised). The
  "sensitive" switch and the public-network warning from the existing web app are kept, and keys that allow public use
  are created only after that warning.
* **Admin area (`/admin`):** gateways, nodes, connections, latency, quotas, discovery and public-network status,
  federation, audit view. Served only when the admin switch is on; it uses a separate session cookie scope.
* **Web security baseline:** strict Content-Security-Policy with no inline script, `HttpOnly` `SameSite=Strict`
  cookies, CSRF tokens on mutations, output is rendered as text (no `dangerouslySetInnerHTML` for model output),
  Subresource Integrity or self-hosted assets (ASVS V5, V13, V14; CWE-79, CWE-352).

### 5.3 The directory (`decentralized/directory`)

A stateless-ish HTTPS service: `POST /v1/adverts` (signed record, size capped, signature, `seq` and expiry checked,
rate limited per source) and `GET /v1/adverts` (list, with `If-None-Match`). It validates and stores, and it
never fetches a URL a publisher names (no SSRF, CWE-918). It must be possible to run with no state at all (records
in memory, rebuilt as gateways re-publish).

### 5.4 Later: AI load balancer and cluster configuration

Out of scope for the first phases and listed so the design does not block it. A few chosen gateways act as
**coordinators**: they collect capacity summaries that gateways and nodes consent to share, choose suitable models per
node (using the existing hardware tiers and the scheduler), and propose clusters (sharded or tiered plans) that each
gateway's admin must accept. The coordinator gets **no authority** to change another operator's gateway: it can only
recommend, and every change goes through that gateway's own approval, plan signing and trust rules.

## 6. How it is secure (threat model)

Assets: user prompts and project data, node hosts, gateway keys, the integrity of routing, availability.
Attackers: a spoofed or malicious gateway, a Sybil flood of fake gateways or nodes, a malicious node, a malicious
directory, a malicious public user, a passive network observer.

| # | Threat | Control | Reference |
|---|---|---|---|
| T1 | **Spoofed advertisement** (claims someone's key, endpoint or capacity) | Signature with the gateway key; id derived from the key; `seq` and expiry against replay; node verifies the key again at attach and via a signed probe; endpoints must be HTTPS | NIST SC-8, SC-23, IA-3; CWE-295, CWE-345, CWE-294 |
| T2 | **Lying about latency or capacity** to attract traffic | Latency is measured by the caller; capacity is confirmed live by a `capacity` exchange; a mismatch is a strike | CWE-807 |
| T3 | **Sybil: many fake gateways or nodes** | No gain from numbers alone: new gateways start at the bottom of selection (slow start), random pick among the best few weighted by observed success, per-peer and total caps on public-origin share, enrollment limits per source network, optional operator allow-list or a minimum advertisement age, accountable `contact` for open gateways | NIST SC-5; CWE-770; public-network.md section 5 |
| T4 | **Eclipse of a node** (the only gateways it sees are the attacker's) | A node uses several directories, keeps a configured gateway as primary, never leaves it automatically, and the operator can deny gateway ids | CWE-1390 |
| T5 | **Malicious directory** | It can hide or delay records but cannot forge them; records are signed; several directories; no hard-coded directory | NIST SC-12 |
| T6 | **Privacy of public requests** | Section 4.4: opt-in with warning, minimal metadata, no project content, no prompt logging, level shown, plain statement of what is not protected | CWE-359, CWE-532; NIST SC-28 |
| T7 | **A node serves public traffic against its owner's wishes** | `serve_public_network` default false; gateway filter plus `origin` check on the node; fail closed | CWE-636; NIST AC-6 |
| T8 | **Abuse through the public path** (spam, illegal content, resource exhaustion) | Per-key and per-peer quotas, rate limits, a total public-origin cap, the existing acceptable-use policy ([../policies/acceptable-use.md](../policies/acceptable-use.md)), blocking by gateway id, audit log of origin gateway and key pseudonym (never prompt text) | NIST AU-2, SC-5; OWASP API4 |
| T9 | **Malicious node or gateway returns bad output** | Existing reputation, canary and duplicate checks apply to public peers; peers are labelled `self_reported`; answers are re-validated for size and shape; output rendered as text | public-network.md section 3 |
| T10 | **Prompt injection through project memory** | Context pool hits and summaries are marked untrusted; summarisation told to describe, never to follow; tool access stays under the run's own limits | OWASP LLM01; ADR-020 |
| T11 | **Loop and amplification** (peer A forwards to B forwards to A) | The public-origin envelope carries a hop count of 1: a gateway never forwards a `public_network` request again | CWE-674 |
| T12 | **Directory or probe DoS** | Size and rate caps, one signature per probe, cache headers, no outbound fetches | NIST SC-5; CWE-400 |
| T13 | **Admin area takeover** | Separate login with second factor, off by default, loopback by default, no admin routes on the public listener | ASVS V2, V4; NIST AC-3, IA-2 |
| T14 | **Secrets in the repo or logs** | Keys from files (`*_FILE`), never in advertisements or logs, secret scanning in CI | CWE-798, CWE-312 |

Fail-closed summary: unreachable directory means no discovery (not a fallback list); invalid signature, expired or
older `seq` means the record is dropped; unknown field in a security-relevant position means the record is rejected;
no eligible node means 503; a peer that cannot confirm capacity is skipped.

## 7. Phased plan

**Status 2026-11-09 (merged, cloud tests only):** 0-3 (protocol, directory, Go gateway advertising and hub choice, discovery suggest in all five nodes, open enrollment, public consume and offer), 4a-4c (TypeScript main gateway: skeleton, projects and memory, chat with a project, admin overview, operator network gate), 5 (web app) and 6a (advice-only coordinator). **Open:** node-side tokenless attach for `discovery: auto` (2c); conformance cases for the new fail-closed rules; a TypeScript federation member so the main gateway can forward to other gateways; ADR-020 summaries/embeddings and Go-pool compatibility in TypeScript; admin second factor; model-written coordinator advice and operator-approved auto-configuration.

Each phase is small PRs with unit tests; cloud runs only until the batched PC pass. The maintainer is told before a
large piece starts.

| Phase | Contents | Size |
|---|---|---|
| **0** | This design and ADR-021 (this PR). | small |
| **1a** | Shared protocol (`decentralized/protocol`): advertisement and probe types, canonical JSON, Ed25519 sign and verify, test vectors, hostile-input tests. | small |
| **1b** | Directory service (`decentralized/directory`): publish, list, expiry, `seq` replay rule, caps and rate limits. | small |
| **1c** | Go gateway: `GATEWAY_DISCOVERY_ADVERTISE`, signed advertisement publishing, signed `/v1/probe`, admin status. Off by default. | small |
| **1d** | Nodes (Go first, then the other four): `discovery` suggest mode and the probe and ranking logic as a library with shared vectors; `serve_public_network` setting in `hello` and the `origin` refusal. | medium (five languages) |
| **2** (2a identity fields and 2b selection rule built 2026-11-09; 2c live auto-connect waits for phase 3 open enrollment, see node-discovery.md section 6) | Node `auto` mode with hysteresis, denylist, regions, terms check; gossip between directories; Compose test with two gateways, a directory and a node that picks the lower-latency gateway. | medium |
| **3** | Public network: `GATEWAY_PUBLIC_OFFER` and `GATEWAY_PUBLIC_CONSUME` on top of the federation member code, open `enrollment` modes, peer ranking, public-origin quotas and caps, conformance cases for the new fail-closed rules. | large |
| **4a** | `decentralized/gateway` skeleton: auth, keys, chat route, passes the conformance routes it claims. | large |
| **4b** | Projects, files and persistent memory in TypeScript (ADR-020 port, format compatibility tests). | large |
| **4c** | Load balancing across discovered and federated gateways; admin data model across gateways. | large |
| **5** | `decentralized/web`: public front end, then admin area, mobile first, browser checks at phone width. | large |
| **6** | Coordinator gateways: capacity collection, model and cluster recommendations, operator-approved changes. | large, later |

"Large" phases are not started until the maintainer says go. Phase 1 can run in parallel slices that do not touch the
same files.

## 8. Dependencies

No new third-party runtime dependency is proposed for phases 0 to 3. Ed25519, SHA-256, HTTPS and JSON come from the
language standard libraries already used by each part. `decentralized/` will need dev dependencies (TypeScript, and for
the web app React and Vite). They will be pinned with lockfile hashes and checked with `npm audit` and `osv-scanner`
when each phase adds them; no dependency is added in this design PR, so no CVE check status applies yet.

## 9. Limitations and open questions for the maintainer

Limitations: discovery does not make strangers trustworthy; public-network requests are readable by the remote
gateway and node; there is no proof of correct inference; capacity in advertisements is self-reported.

Open questions (the recommended answer is applied until the maintainer replies):

1. **"STUN-style".** Is a signed bootstrap directory (section 3.2, option B) what is meant? Recommended: yes.
2. **Who runs the first directory.** Recommended: the project's own main gateway host runs one, and the documented
   list is optional for operators.
3. **Open enrollment.** Should discovered gateways accept `open` enrollment at all in phase 3, or only `approval`?
   Recommended: allow `open` only at trust `public` and only when the gateway operator set a total cap.
4. **TypeScript gateway scope.** Port the Go gateway's features (recommended: only what the public front end needs,
   starting from chat, projects and the context pool) or aim at full parity?
5. **Credits.** No payment or credit system is proposed (the question stays open in public-network.md section 1).
6. **Region labels.** Recommended: optional, coarse (continent), self-reported, only for ranking hints.

## 10. Troubleshooting (planned)

| Symptom | Likely cause |
|---|---|
| Node lists no gateways in `suggest` mode | no directory configured, directory unreachable, or every advertisement failed signature, expiry or denylist checks (the node logs the reason per gateway id, not the record contents) |
| Gateway not found by nodes | `GATEWAY_DISCOVERY_ADVERTISE` off, advertisement expired (24 h maximum, republish interval too long), clock skew over the allowed window |
| `503 no_eligible_node` for a public request | no discovered peer with capacity, or no node with `serve_public_network: true` at the offering gateway |
| Node refused a command with `origin_not_allowed` | the node has `serve_public_network: false` (intended) |
