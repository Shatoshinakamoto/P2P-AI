# Gateway trust levels (`private`, `trusted`, `public`)

Status (2026-11-08): **built in the TypeScript, Rust and Python gateways** (Python since PR #45 merged). The Go
reference gateway follows next: the scheduler (#47) is merged, and the peer capability routing pull request (#49) is still open on the same code. The design, threat model and the parts that
are not built yet (bad-output checks, reputation, quarantine) are in [../public-network.md](../public-network.md).

## 1. Overview

Once strangers can run nodes, a prompt can reach a machine the operator does not control. Trust levels let the
operator say which machines may see which requests:

| Level | Who runs the node | Who can see prompts |
|---|---|---|
| `private` | the gateway operator (the gateway's own `GATEWAY_OLLAMA_URL` node) | only the operator |
| `trusted` | a contributor the operator knows (holder of the enrollment token, or raised by an admin) | the operator and that contributor |
| `public` | anyone who enrolled on an open network | anyone |

The order is `private` > `trusted` > `public`. A node may serve a request only if its level is equal to or higher than
the level the request needs. With the defaults (`GATEWAY_NODE_TRUST=trusted`, `GATEWAY_DEFAULT_MIN_TRUST=trusted`)
nothing changes for an existing network: every node and every key is `trusted`, and the static node is `private`,
which is higher.

## 2. How it works

```mermaid
flowchart LR
  k[API key: min_trust] --> r{required level R}
  h[X-P2P-Trust header] -->|can only raise| r
  r --> p[plan: candidates and distributed nodes with trust >= R]
  p -->|finals, tiered drafts, failover targets| n[nodes at level >= R]
  p -->|none at R, but some below| e[503 no_eligible_node]
  p -->|none at all| c[503 no_capacity]
```

1. **Node level.** The gateway sets it; the node has no say.
   - The static `GATEWAY_OLLAMA_URL` node is `private`.
   - A node that enrolls with `POST /v1/nodes/register` gets `GATEWAY_NODE_TRUST`. A `trust` field in the request body
     is ignored.
   - An admin can set one node's level with `POST /v1/admin/nodes/{id}/trust`. It applies to the next request.
   - A node that registers again under the same name gets a new record at `GATEWAY_NODE_TRUST`, so a promotion never
     outlives the record it was given to.
2. **Required level.** The key's `min_trust` (set by the admin who created it, else `GATEWAY_DEFAULT_MIN_TRUST`). The
   header `X-P2P-Trust` can raise it for one request, for example a "sensitive" conversation that sends `private`. A
   lower value than the key's is ignored; an unknown value is refused with 400.
3. **Routing.** `Registry.candidates` and `Registry.distributed` take the required level as an argument and drop every
   node below it. Everything else is planned from those lists: the climb order, the lower-tier draft nodes in `tiered`
   mode, every failover target, and the distributed cluster. So no stage of a request can reach a node below the
   level.
4. **No fallback.** When the filtered plan is empty the gateway answers 503. It asks the planner once more without
   the filter, only to choose the error code: `no_eligible_node` if lower-level nodes could have served the model,
   `no_capacity` if nothing could. That second answer is never used for routing.
5. **Visibility.** `GET /v1/models`, `GET /v1/models/{id}`, `GET /api/tags` and `GET /api/ps` show only models that
   nodes at or above the key's `min_trust` serve (the live catalog, [gateway-api-routes.md](gateway-api-routes.md)).
   Embeddings (`/v1/embeddings`, `/api/embed`, `/api/embeddings`) follow the same routing rule as chat: only nodes at
   or above the required level, else 503 `no_eligible_node`. `GET /v1/jobs/{id}` shows the required level (`trust`) and never names the nodes. `GET /v1/status` (admin)
   shows every node's `trust` and the two settings.

Code: `TypeScript/src/core.ts` (`Trust`, `parseTrust`, `meetsTrust`, `stricterTrust`, `KeyStore`, `Registry`),
`TypeScript/src/server.ts` (`plan`, `requiredTrust`, `setNodeTrust`, `infer`); `Rust/src/core.rs` (`Trust`,
`ApiKey::trust`, `KeyStore::create_with_trust`, `Registry::set_trust`), `Rust/src/server.rs` (`plan`,
`required_trust`, `set_node_trust`, `infer`); `Python/p2p_gateway/core.py` (`TRUST_LEVELS`, `parse_trust`,
`meets_trust`, `stricter_trust`, `KeyStore`, `Registry`), `Python/p2p_gateway/server.py` (`plan`, `required_trust`,
`node_set_trust`, `infer`), `Python/p2p_gateway/api_routes.py` (`catalog`, `embeddings`). Paths are under
`P2P-AI-Gateways/`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A node claims a higher level | The level never comes from the node: static node `private`, enrolled nodes `GATEWAY_NODE_TRUST`, otherwise only an admin. A `trust` field in the registration body is ignored | CWE-807, CWE-639 |
| Everyone with the shared enrollment token becomes `private` | `GATEWAY_NODE_TRUST=private` stops start-up; single nodes can be raised by an admin instead | NIST AC-6 |
| A sensitive request leaks to a lower node through a side path | One filter in the registry, used by every routing stage: finals, tiered drafts, failover, distributed | NIST AC-4 (information flow) |
| No node at the level, so the gateway quietly uses a lower one | Fail closed with 503 `no_eligible_node`; never a fallback | NIST SC-24, CWE-636 |
| A client lowers its key's level | The header can only raise (`max` of key and header) | CWE-285 |
| A typo such as `Private` silently gives weaker routing | Exact allow-list for the header, `min_trust` and the settings; anything else is 400 or a start-up error. A repeated header is refused | CWE-20 |
| A damaged or hand-edited state file widens a key | A missing or unknown stored `min_trust` gets `GATEWAY_DEFAULT_MIN_TRUST`, never `public`. In Rust a key without a level reads as `private` | CWE-1188 |
| Who changed a node's level is unknown | Every change is logged (`node trust changed: node_id=… name=… from=… to=…`) with gateway-validated values only | NIST AU-2, AU-3 |
| A user learns where their prompt ran | The job record shows the level, not the node | CWE-200 |
| A non-admin changes levels | `POST /v1/admin/nodes/{id}/trust` needs the admin key (401 without a key, 403 with a user key); failures feed the lockout | NIST AC-3, CWE-307 |

Writing code that follows these controls does not by itself make a deployment compliant with any standard; that needs
an assessment.

## 4. How to use it

### Settings

| Variable | Type | Default | Allowed | Required | Security impact |
|---|---|---|---|---|---|
| `GATEWAY_NODE_TRUST` | string | `trusted` | `trusted`, `public` | no | `public` for a network that strangers can join. Keep `trusted` only while every holder of the enrollment token is someone you trust with prompts. |
| `GATEWAY_DEFAULT_MIN_TRUST` | string | `trusted` | `private`, `trusted`, `public` | no | Never set `public` on a mixed network: every key without its own `min_trust` would then reach strangers' nodes. `private` keeps all traffic on the operator's node unless a key says otherwise. |

Both are read at start-up; restart the gateway to change them. Neither is a secret.

### Run a network that strangers can join

```bash
export GATEWAY_NODE_TRUST=public          # strangers' nodes start as public
export GATEWAY_DEFAULT_MIN_TRUST=trusted  # keys stay off public nodes unless an admin says otherwise
# ...the usual GATEWAY_ADMIN_KEY, GATEWAY_ENROLL_TOKEN, TLS settings, then start the gateway.
```

### Raise a known contributor's node

```bash
# Find the node id.
curl -s -H "Authorization: Bearer $ADMIN_KEY" https://gateway.example/v1/status | jq '.nodes[] | {id, name, trust}'
# Raise it (or lower it again with "public").
curl -s -H "Authorization: Bearer $ADMIN_KEY" -H 'Content-Type: application/json' \
  -d '{"trust":"trusted"}' https://gateway.example/v1/admin/nodes/<node id>/trust
```

The Go gateway's node-port approvals (`POST /v1/admin/nodes/approve`) will take a `trust` field when trust levels reach
the Go gateway.

### Keys and requests

```bash
# A key that may use public nodes (the web app should show a warning before it asks for one).
curl -s -H "Authorization: Bearer $ADMIN_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"demo","min_trust":"public"}' https://gateway.example/v1/admin/keys

# One sensitive request: only private nodes.
curl -s -H "Authorization: Bearer $KEY" -H 'X-P2P-Trust: private' -H 'Content-Type: application/json' \
  -d '{"model":"llama3.2:1b","messages":[{"role":"user","content":"..."}]}' \
  https://gateway.example/v1/chat/completions
```

### Tests

```bash
cd P2P-AI-Gateways/TypeScript && npm ci && npm test        # tests named "trust: ..."
cd P2P-AI-Gateways/Rust && cargo test --test e2e trust      # tests named trust_*
cd P2P-AI-Gateways/Python && python -m pytest -q tests/test_trust.py
```

They cover: the allow-lists and the settings; a public node never serving a `trusted` key (OpenAI and Ollama routes);
the header raising but never lowering; a refused unknown or repeated header; model lists filtered by level; admin-only
level changes, immediate lowering and reset on re-registration; the static node as `private`; tiered drafts and
failover never reaching a lower node; the distributed cluster; and state-file loading of old and damaged keys.

## 5. Dependencies

None added. The gateways use only what they already had (Node.js standard library; in Rust `serde` and
`serde_json`, already pinned in `Cargo.lock`; in Python the standard library and `aiohttp`, already pinned in
`requirements.txt`).

## 6. Limitations and known risks

- **Not in the Go gateway yet.** The Go reference gateway (the one the Compose stack runs) still routes to every node.
  Do not open a Go gateway to strangers until it has this too.
- **Levels live in memory.** An admin promotion is lost when the node registers again or the gateway restarts; the
  node then has `GATEWAY_NODE_TRUST` again. That is the safe direction, but the admin must raise it again.
- **Names are not identities.** A node that registers with another node's name replaces it (behaviour from before
  this change). The newcomer starts at `GATEWAY_NODE_TRUST`, so it gains no level, but it can push a promoted node out.
  Keep the enrollment token secret; the Go gateway's peer-id approvals are the stronger answer.
- **A public node reads every prompt it gets.** Trust levels decide who that is; they cannot make it private.
- **Not built yet** (see [../public-network.md](../public-network.md)): known-answer checks, duplicate checks,
  reputation, quarantine, the web app's "sensitive" switch and the plan-signing rule.
- The admin pages (`/admin`) do not show or change levels yet; use the API.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| 503 `no_eligible_node` | Nodes can serve the model, but none at the required level is online | Raise a node (`POST /v1/admin/nodes/{id}/trust`), add one at that level, or, if acceptable, give the key a lower `min_trust` |
| 503 `no_capacity` | No online node can serve the model at any level | Add a node with the model; check `GET /v1/status` |
| 400 `X-P2P-Trust must be private, trusted or public` | Unknown value (levels are lower case) or the header sent twice | Send one header with an exact value |
| A model is missing from `/v1/models` | Only lower-level nodes have it | Expected; raise a node or use a key with a lower `min_trust` |
| A promoted node is `public` again | It registered again, or the gateway restarted | Raise it again |
| Start-up error `GATEWAY_NODE_TRUST must be trusted or public` | `private` or another value | Use `trusted` or `public`; raise single nodes with the admin call |
