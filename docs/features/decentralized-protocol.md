# Decentralized protocol library (`decentralized/protocol`) — phase 1a

* **Status:** built 2026-11-09 (library and tests only; nothing calls it yet). Design: [decentralized-network-design.md](decentralized-network-design.md), [ADR-021](../DECISIONS.md).

## 1. Overview
A small TypeScript library with no runtime dependencies. It defines the **signed gateway advertisement**, the **signed latency probe**, canonical JSON, endpoint validation and the directory's replace rule. The directory (phase 1b), the Go gateway (1c) and the nodes (1d) will use it or reproduce its bytes from the shared test vectors.

## 2. How it works
* **Canonical JSON** (`canonical.ts`): keys sorted by UTF-8 bytes, no whitespace, safe integers only. `parseStrict` refuses duplicate keys, floats, deep nesting and input over the size cap.
* **Keys** (`keys.ts`): Ed25519 through `node:crypto`. The gateway id is the first 40 hex characters of SHA-256 of the public key, the same rule nodes use for peer ids. Base64 is accepted only in canonical form.
* **Advertisement** (`advert.ts`): signed bytes are `"P2PAD-V1\n"` plus the canonical JSON of every field except `sig`. `verifyAdvert` checks in a fixed order (size, JSON, unknown fields, shape, key, id, signature, then time) and returns an error code. Lifetime is at most 24 hours; `shouldReplace` keeps only a higher `seq`.
* **Hub fields:** `hub_url` (https, as every endpoint) and `hub_public_key` (64 lowercase hex) are both "" or both set; they say where public consumers join.
* **Node identity fields:** `node_gateway_id` (1-64 of `A-Za-z0-9._-`) and `node_public_key` (64 lowercase hex) are the identity a node pins when it attaches (the gateway's node-attach id and key). They are separate from `gateway_id` and `public_key`, which are the discovery signing identity. Added 2026-11-09 before any release, format version stays 1.
* **Client access** (`client_access`, added 2026-11-17, optional): an object of exactly seven keys (`mode`, `api_url`, `signup_url`, `features`, `terms_url`, `logs_prompts`, `retention_days`) in which the operator lists the gateway for users. Sent only when configured; a bad value refuses the record with `bad_shape`. Rules and vectors: [discovery-client-access.md](discovery-client-access.md). Format version stays 1.
* **Offers** (`offers`, added 2026-12-01, optional, ADR-037 P3c): exactly `{"sandbox": <bool>}`, the operator's signed statement that the gateway runs its own sandbox (a tools node beside or inside it), so a node with only models can be used for toolkits there. Gateways send it only as `{"sandbox": true}` when they have one; any other shape refuses the record with `bad_shape`. A hint for choosing a gateway (ADR-037 P4 auto-join), never a right. Vectors `advert_offers` and `advert_offers_refused` (5 cases), checked by the reference, the Go gateway and every node language. Parsers older than 2026-12-01 refuse records that carry it. Format version stays 1.
* **TLS pin** (`tls_pin_sha256`, added 2026-12-01, optional, ADR-037 P4): 64 lowercase hex, the SHA-256 of the DER leaf certificate the gateway serves on its endpoints. A gateway with its own private CA has no certificate a stranger's node can check against public roots; the pin is inside the signed body, so neither a directory nor the network can change it, and a node that auto-joins trusts exactly that leaf (Go node `tls.pin_only`). Any other form refuses the record with `bad_shape`. Vectors `advert_tls_pin` and `advert_tls_pin_refused` (6 cases: uppercase, short, long, not hex, empty, not a string), checked by the reference, the Go gateway and the Go node; the deprecated Python, TypeScript, Rust and C++ nodes accept it (no pinning there, ADR-034). Parsers older than 2026-12-01, and the P2P-AI-IDE, TandemForge and Nexus Engine parsers, refuse records that carry it. Format version stays 1.
* **Sandbox OSes** (`offers.sandbox_os`, added 2026-12-01, optional, ADR-039 M0): beside `offers.sandbox`, a list of 1-4 distinct values of `linux`, `windows`, `mac`, `universal`, allowed only when `sandbox` is true. It names which sandbox OSes the gateway's own sandbox runs, so a models-only node that wants a given OS can choose. Any other shape refuses the record with `bad_shape`. Vectors `advert_sandbox_os` and `advert_sandbox_os_refused` (6 cases). Parsers older than 2026-12-01 (M0) refuse records that carry it, so gateways emit it only when configured (from phase M3). Format version stays 1.
* **Role and open slots** (`role`, `open_slots`, added 2026-12-01, optional, ADR-039 M0): `role` is `gateway` (the meaning of a record without the field) or `dev-orchestrator`, one developer's owner-only hub that gathers volunteer nodes into capped class slots ([multi-upstream-dev-orchestrators-plan.md](multi-upstream-dev-orchestrators-plan.md)). `open_slots` is present **exactly** when the role is `dev-orchestrator`: an object with exactly the 13 keys below, each an integer from 0 to its cap (free places now, counts only, never node names). A dev-orchestrator record must have `offers_public` false, empty `hub_url` and `hub_public_key`, and no `client_access` (it is not a public gateway). Swarm places are part of their Nexus pool, so `swarm_big <= big_nexus`, `swarm_medium <= medium_nexus`, `swarm_small <= small_nexus`. Anything else refuses the record with `bad_shape`. Vectors `advert_dev_orchestrator`, `advert_gateway_role` and `advert_role_refused` (13 cases), checked by the reference, the Go gateway and the Go node. **Who uses it:** gateway peer lists and the Go gateway's hub choice skip dev-orchestrators; the Go node's auto-join skips them with the reason `dev-orchestrator (opt-in only)` (helping one is an owner opt-in, phase M1/M4); the deprecated Python, TypeScript, Rust and C++ nodes accept `role: gateway` and refuse dev-orchestrator records (they never join one, ADR-034). Parsers older than 2026-12-01 (M0) refuse records that carry either field, so gateways emit `role` only as a dev-orchestrator. Format version stays 1.

  | `open_slots` key | Cap | Pool |
  |---|---|---|
  | `big_nexus` / `big_ollama` | 10 / 5 | 600B+ models (big Nexus also holds swarm entry nodes) |
  | `medium_nexus` / `medium_ollama` | 20 / 10 | 30B to under 600B |
  | `small_nexus` / `small_ollama` | 40 / 20 | under 30B |
  | `swarm_big` / `swarm_medium` / `swarm_small` | 5 / 10 / 20 | Nexus nodes with a fully connected sliced swarm behind them, at most half of each Nexus pool |
  | `tools_linux` / `tools_windows` / `tools_mac` / `tools_universal` | 3 each | tool nodes per sandbox OS (a multi-OS node fills a place in each OS it offers) |
* **Probe** (`probe.ts`): the client sends a fresh 16-byte hex nonce; the gateway signs `"P2PPROBE-V1\n" + nonce + "\n" + ts + "\n" + gateway_id`. The client times the round trip and verifies the signature under the advertised key.
* **Placement** (`placement.ts`, added 2026-11-12): TypeScript mirror of the federation hub's project placement (federation-design.md section 9.4, Go `federation_hub_place.go`). `placeU`, `placeEligible`, `placeOrder` and `place(project, members, N, pin?)`. `u` takes the first 8 bytes of SHA-256(`p2p-place-v1` 0x00 project 0x00 member) as a BigInt, so all 64 bits are used before the one rounding to a double, as in Go. Ties are broken by member id, and N below 1 counts as 1. `tests/placement.test.ts` checks every case of `vectors/placement.json` (order and placed members exactly, scores within 1e-12 relative). The Federation Hub site uses it for its "what if" view; the hub's own placement stays the authority.
* **Endpoints** (`endpoint.ts`): HTTPS only, no userinfo or fragment, no localhost, private, link-local or metadata IPv4 addresses, no IPv6 or odd numeric literals.

## 3. How it is secure
| Control | Reference |
|---|---|
| Ed25519 from the platform crypto library, no custom crypto | NIST SC-13, CWE-327 |
| Signature over an unambiguous encoding; duplicate keys and floats refused | CWE-345, CWE-694, CWE-1286 |
| Id derived from the key, so an id cannot be claimed without the key | CWE-290 |
| Sequence number and expiry stop replay of old records; fresh nonce stops probe replay | CWE-294 |
| Unknown fields, oversize and deep input rejected; verification never throws and fails closed | CWE-20, CWE-400, CWE-674 |
| Endpoint rules against SSRF and credential leakage | CWE-918, CWE-522, CWE-319 |

`validateEndpoint` checks a hostname by form only. The connect-time half is `connectLookup(allowPrivate)` in the same
file (added 2026-11-17): a `lookup` function for `http`/`https`/`net` that fails with `EADDRNOTALLOWED` when any
resolved address is loopback, private, link-local, metadata, multicast, IPv4-mapped private, NAT64, 6to4 or Teredo,
so the address that is checked is the one the socket uses and a name that rebinds later is still refused (DNS
rebinding, CWE-918, CWE-367). The gateway's directory POSTs use it; the peer reader (`peers.ts`) and the TypeScript
node's discovery client (`discovery.ts`) have the same check of their own. Use it with `agent: false` so a pooled
socket made without the check is not reused.

## 4. How to use it
```
cd decentralized/protocol
npm ci
npm test            # builds and runs the 7 tests
npm run vectors     # regenerates vectors/vectors.json (fixed public test seed, INSECURE — DEV ONLY)
```
```ts
import { GatewayKey, signAdvert, verifyAdvert } from "./src/index.js";
const text = signAdvert(key, { endpoints, seq, issued_at, expires_at, enrollment: "approval", offers_public: false, summary, terms_url: "", contact: "" });
const r = verifyAdvert(text, Math.floor(Date.now() / 1000));
```
`vectors/vectors.json` holds a signed advertisement and a probe reply from a public test seed. Other languages must verify both and reproduce the canonical bytes.

`vectors/placement.json` holds the Federation Hub placement vectors (federation-design.md section 9.4): the Go hub
(`federation_hub_place.go`, `TestPlacementVectors`) and the site's TypeScript mirror must reproduce every order, score
(within 1e-12 relative) and placed list. It was made from the spec by a separate Python implementation, not by `npm run vectors`; change it only
with a spec change and update both implementations together.

## 5. Dependencies
Dev only: `typescript` ^5.6 and `@types/node` ^22, locked with integrity hashes in `package-lock.json` (same set as the existing TypeScript gateway). `npm audit` on 2026-11-09 found 0 vulnerabilities (live lookup). No runtime dependencies.

## 6. Limitations
Format version 1 only; the `v` field gates future changes. Summary numbers are self-reported and must never drive a security decision. The test seed is public.

## 7. Troubleshooting
| Symptom | Cause |
|---|---|
| `bad_signature` after editing a record | the signed bytes changed; re-sign with the gateway key |
| `bad_endpoint` in a lab | loopback or http is refused; the `allowPrivate` argument is INSECURE — DEV ONLY |
| `too_large` | the record is over 4096 bytes; trim the model list |
