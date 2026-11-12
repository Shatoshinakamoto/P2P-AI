# Developer API reference

Every HTTP API in this repository, in one place. Use this section when you write a client, an integration, a test or a
new feature that calls one of the services. Added 2026-11-12.

New to the project? Read the [main README](../../README.md) and the [glossary](../glossary.md) first. To run the
services so you can call them, follow [tutorial.md](../../tutorial.md) or [dockers.md](../../dockers.md).

## The services and their pages

| Service | Where it runs | Default address | Who calls it | Page |
|---|---|---|---|---|
| **Go gateway, main API** (reference gateway) | `P2P-AI-Gateways/Go` | `127.0.0.1:8080` (`GATEWAY_LISTEN`) | apps, the web app, OpenAI and Ollama clients, operators | [gateway.md](gateway.md) |
| Python, TypeScript and Rust gateways | `P2P-AI-Gateways/{Python,TypeScript,Rust}` | `127.0.0.1:8080` | the same clients; a smaller route set | [gateway.md](gateway.md#other-gateway-languages) |
| **Go gateway, node port** (node attachment) | same process | `GATEWAY_NODE_LISTEN`, `8090` in Compose | P2P nodes (outbound only) | [node-port.md](node-port.md) |
| Go gateway, federation hub port | same process or `cmd/federation-hub` | `GATEWAY_FEDERATION_HUB_LISTEN` | member gateways | [node-port.md](node-port.md#federation-member-protocol) |
| NodeBridge (legacy adapter) | `P2P-AI-Gateways/NodeBridge` | `BRIDGE_LISTEN` | nodes, and the Python, TypeScript and Rust gateways | [node-port.md](node-port.md#nodebridge-legacy) |
| **P2P-AI-Web** (Next.js chat and admin app) | `P2P-AI-Web/TypeScript` | `3000` | browsers, scripts with a web API key | [web.md](web.md) |
| **Decentralized gateway** (public gateway and mobile app) | `decentralized/gateway` | `127.0.0.1:8180` (node port `127.0.0.1:8091`) | phones and browsers, nodes, a federation hub | [decentralized.md](decentralized.md) |
| Discovery directory | `decentralized/directory` | `127.0.0.1:8787` | gateways that advertise, nodes that discover | [decentralized.md](decentralized.md#discovery-directory) |
| Node status port | every node (`P2P-AI-Nodes/*`) | `127.0.0.1:8081` (`status_listen`) | the Node Manager, health checks | [node-local.md](node-local.md#node-status-port) |
| Node Manager (dashboard) | `P2P-AI-Nodes/Python/p2pmanager` | `127.0.0.1:8095` | the person who owns the node, in a browser | [node-local.md](node-local.md#node-manager) |
| Sandbox runner, web runner | `P2P-AI-Nodes/Go/cmd/p2psandbox`, `p2pweb` | Unix sockets | only the node next to them | [node-local.md](node-local.md#sandbox-runner) |
| Egress proxy | `P2P-AI-Nodes/Go/cmd/p2pegress` | `:3128` inside its network | the sandbox and web runners | [node-local.md](node-local.md#egress-proxy) |
| Ollama guard, ingress proxy, mock Ollama | `deploy/` | inside Compose networks | Compose stacks and tests | [node-local.md](node-local.md#deploy-helpers) |

Two wire protocols are not HTTP and are specified elsewhere:

* The sharded runtime's stage protocol (mTLS between stage workers):
  [protocol-v0.2.md](../../P2P-AI-Distributed/CPP/protocol/protocol-v0.2.md), commands in
  [p2p-stage-worker.md](../commands/p2p-stage-worker.md).
* The future gRPC control plane (`control.proto`): [protocol-and-api.md](../protocol-and-api.md). Nothing serves it yet.

Normative specifications, which win when this section and they disagree:

* Gateways: [P2P-AI-Gateways/SPEC.md](../../P2P-AI-Gateways/SPEC.md) (configuration, auth, every endpoint's fields).
* Nodes and the node port: [P2P-AI-Nodes/spec/NODE-SPEC.md](../../P2P-AI-Nodes/spec/NODE-SPEC.md).
* Signed adverts and probes: [decentralized-protocol.md](../features/decentralized-protocol.md).

## How the APIs fit together

```mermaid
flowchart LR
  C[OpenAI or Ollama client] -->|API key| G[Gateway :8080]
  B[Browser] -->|session cookie| W[Web app :3000]
  W -->|per-user gateway key| G
  N[P2P node] -->|calls out: enroll token, Ed25519 proof| NP[Gateway node port :8090]
  NP -.->|signed jobs on the heartbeat| N
  N -->|local only| O[Ollama]
  N -->|Unix socket| S[Sandbox / web runner]
  S -->|allow-listed hosts only| E[Egress proxy]
  M[Node Manager :8095] -->|127.0.0.1| ST[Node status :8081]
  P[Phone] --> D[Decentralized gateway :8180]
  D -->|publishes signed advert| DIR[Directory :8787]
  N -.->|reads adverts| DIR
```

A node never opens a port to the internet. It always calls the gateway, and the gateway hands work back on the node's
next heartbeat, signed with the gateway's key. That is why the node port has no "send a job to this node" route.

## Conventions shared by the gateways

**Authentication.** Send the key as `Authorization: Bearer <key>`. The gateways also accept `x-api-key: <key>`. Keys
have a role: `admin` (operator) or `user`. A key can carry a model allow-list. Keys are stored only as SHA-256 hashes
and are shown once, when they are created. Details: SPEC.md section 2.

| Credential | Looks like | Used on |
|---|---|---|
| Admin key | `GATEWAY_ADMIN_KEY`, set by the operator | `/v1/admin/*`, `/api/pull`, the admin page |
| User API key | returned once by `POST /v1/admin/keys` | inference, projects, files, runs |
| Metrics token | `GATEWAY_METRICS_TOKEN` | `GET /metrics` only |
| Enroll token | `GATEWAY_ENROLL_TOKEN` | node registration and attachment |
| Node token / node session | returned at registration or after `/v1/node/auth` | node heartbeats and results |
| Web session | `p2p_session` cookie plus `X-CSRF-Token` header | P2P-AI-Web routes in a browser |
| Web API key | `p2p_sk_...`, created in the web app | P2P-AI-Web routes from a script |

**Errors.** `/v1/*` routes answer `{"error": {"message", "type", "code"}}`. `/api/*` routes answer
`{"error": "message"}`, the way Ollama does. Messages never carry stack traces or internal paths.

| Status | Meaning |
|---|---|
| 400 | The request failed validation (unknown field, bad value, bad id format). |
| 401 | No key, or the key is wrong. Repeated failures lock the client IP out for a while. |
| 403 | The key is valid but not allowed (wrong role, project role too low, a feature needs a setting). |
| 404 | Not found, or not yours. A route that is switched off also answers 404 or 503, so it reveals nothing. |
| 409 | Conflict: a version changed, a build is already running, approval is off. |
| 413 | The body is larger than the limit. |
| 429 | Rate limit, quota or lockout. `Retry-After` says when to try again. |
| 502 | A node or upstream answered something invalid. |
| 503 | No capacity, or the feature is not enabled on this gateway. |

**Request ids.** The Go gateway puts `X-Request-Id` (`req-` plus 16 hex) on every response and in its access log. Quote
it when you report a problem.

**Streaming.** OpenAI-style routes stream Server-Sent Events (`data: {...}` lines, then `data: [DONE]`). Ollama-style
routes stream NDJSON (one JSON object per line). The Go gateway adds `: p2p {...}` comment lines with job progress,
which normal SSE clients ignore.

**Limits.** Every key has a request rate and, for users, an optional monthly token cap. Request bodies are capped
(`GATEWAY_MAX_REQUEST_BYTES`, 16 MiB by default). Output length is capped by `GATEWAY_MAX_OUTPUT_TOKENS`.

**Switched-off features.** Many routes exist only when the operator turns a feature on, for example `GATEWAY_AGENT_RUNS`,
`GATEWAY_CONTEXT_POOL` or `GATEWAY_MCP_ENDPOINT`. A route whose feature is off answers 404 or 503. Each route table says
which setting it needs.

## Quick start: call a gateway

From Go or a terminal, the `p2pai` client does the same calls with the transport rules built in
([features/client-sdk-go.md](../features/client-sdk-go.md), [commands/p2pai.md](../commands/p2pai.md)).

```bash
# Health (no key)
curl -s http://127.0.0.1:8080/health

# Create a user key (admin key from the operator's environment, never typed into a shared shell history)
curl -s -X POST http://127.0.0.1:8080/v1/admin/keys \
  -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"my-app","models":["llama3.2*"]}'

# List the models your key may use (OpenAI form)
curl -s http://127.0.0.1:8080/v1/models -H "Authorization: Bearer $P2P_KEY"

# Chat, OpenAI form, streaming
curl -sN http://127.0.0.1:8080/v1/chat/completions -H "Authorization: Bearer $P2P_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"model":"llama3.2:1b","stream":true,"messages":[{"role":"user","content":"Hello"}]}'

# Chat, Ollama form
curl -s http://127.0.0.1:8080/api/chat -H "Authorization: Bearer $P2P_KEY" \
  -d '{"model":"llama3.2:1b","stream":false,"messages":[{"role":"user","content":"Hello"}]}'
```

Any OpenAI SDK works with `base_url = "http://127.0.0.1:8080/v1"` and the key as the API key. Any Ollama client works
with `OLLAMA_HOST=http://127.0.0.1:8080` when it can send an `Authorization` header.

## How it is secure

The controls below hold across the APIs. Each page lists the controls of its own service.

* **Deny by default.** Every admin path is refused before routing unless the admin key is sent (CWE-862, NIST AC-3).
  Features that are off answer 404 or 503.
* **Object-level checks.** Files, artifacts, runs, projects and sessions are looked up by owner key or project role. Another
  key's id answers 404, so ids cannot be probed (OWASP API1:2023, CWE-639).
* **Input validation.** Ids, model names, paths and every body field are checked against allow-lists for type, length and
  format. Unknown fields are refused on the newer routes (CWE-20, ASVS V5).
* **Brute-force and flood limits.** Per-IP and per-key token buckets, concurrency caps and lockout after repeated
  authentication failures (CWE-307, CWE-770, OWASP API4:2023).
* **No secrets in answers or logs.** Keys and tokens are shown once and stored hashed. Logs record key ids, never keys
  (CWE-532, CWE-200).
* **Signed node work.** Nodes run only jobs signed by the gateway's Ed25519 key, with expiry and a one-time number
  (CWE-345, CWE-294).
* **Transport.** TLS 1.2 or newer is required on any non-loopback listener unless an explicit development override is
  set, which is marked INSECURE - DEV ONLY (CWE-319, NIST SC-8).

These controls follow the project standards. Formal compliance with NIST, STIG or OWASP ASVS still needs an assessment.

## How this reference is kept complete

[`scripts/check_api_docs.py`](../../scripts/check_api_docs.py) reads the source of every service and lists each route it
finds. It fails when a route is missing from that service's page here. Run it after you add or change a route:

```bash
python3 scripts/check_api_docs.py          # exit 1 and a list when something is missing
python3 scripts/check_api_docs.py --list   # every route found, and where
```

Command reference: [check-api-docs.md](../commands/check-api-docs.md). The check is lexical: it proves a route is named
here, not that the description is right. Review the text when you change a route's behaviour.

## Test evidence

* Route coverage run: see [docs/commands/check-api-docs.md](../commands/check-api-docs.md#test-evidence) for the
  `HistoryTest/runs/` folder of each run.
