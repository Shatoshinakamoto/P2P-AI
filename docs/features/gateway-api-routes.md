# Model catalog, completions, embeddings, show, ps and pull (Go gateway)

## 1. Overview
Stock OpenAI and Ollama clients expect more than chat. Before this change the Go gateway answered `/v1/chat/completions`, `/api/chat`, `/api/generate`, `/v1/models`, `/api/tags` and `/api/version` only, so agents, retrieval (RAG) pipelines and the Ollama CLI failed on the first call to anything else. The model list was also the same for every key and did not say which models a key could actually use.

Added 2026-11-08 in the Go gateway (`P2P-AI-Gateways/Go/internal/gateway/api_*.go`):

| Route | Auth | What it does |
|---|---|---|
| `GET /v1/models` | key | OpenAI model list: the **live catalog**, filtered by the key's model allow-list, with `ETag` |
| `GET /v1/models/{id}` | key | One model; 404 when nobody serves it or the key may not use it |
| `GET /api/tags` | key | Ollama model list, same catalog |
| `GET /api/ps` | key | Ollama "running models": what online nodes have loaded |
| `POST /api/show` | key | Ollama model metadata |
| `POST /v1/completions` | key | Legacy OpenAI text completion (prompt in, text out), streaming or not |
| `POST /v1/embeddings` | key | OpenAI embeddings (`float` or `base64`) |
| `POST /api/embed` · `POST /api/embeddings` | key | Ollama embeddings (current and older form) |
| `POST /api/pull` | **admin** | Ask chosen nodes (or the gateway's own Ollama) to download and load a model |

API keys can now carry a **model allow-list** (`models` when the key is created). The list decides what the key sees in the catalog and what it may call, everywhere.

The Python, TypeScript and Rust gateways do not have these routes yet (see section 6).

## 2. How it works

### 2.1 The live catalog
```mermaid
flowchart LR
  R[Registry: every node] --> F{online?<br/>fewer than 3 failures?<br/>enough memory for the model?}
  F -- no --> X[left out]
  F -- yes --> A[aggregate per model:<br/>providers, clusters, digests]
  A --> K{key allow-list<br/>MayUse}
  K -- no --> X
  K -- yes --> L["/v1/models, /api/tags, /api/ps"]
```
* A model is listed when at least one node advertises it **and routing would pick that node now**: it heartbeated within `GATEWAY_HEARTBEAT_TIMEOUT_SEC`, has fewer than three recent failures, and has enough VRAM (or RAM for CPU nodes) for the model's size estimate. Distributed-cluster nodes count for the models they list.
* **Stale-node expiry:** a node that stops heartbeating leaves the catalog at the same moment routing stops using it (one heartbeat timeout). The registry deletes it after ten timeouts (`Registry.Rebalance`, unchanged).
* Each entry has the standard OpenAI fields (`id`, `object`, `created`, `owned_by`) and a namespaced extension `p2p`: `providers` (how many nodes serve it), `clusters`, `digests` (content digests reported by attached nodes, sorted) and `embeddings` (true when at least one provider can take embeddings, see 2.4). Ids are the model names nodes report, so they are stable while a node serves the model. `created` is the gateway start time.
* `ETag` is a hash of the key's answer. Send it back in `If-None-Match` and the gateway answers `304 Not Modified` when nothing changed. `Cache-Control: private, no-cache` and `Vary: Authorization, x-api-key`, because the answer depends on the key.
* `/api/ps` lists the same models (a node only advertises loaded models). Sizes are not reported by nodes and are 0.

### 2.2 Model allow-lists on keys
`POST /v1/admin/keys {"name": "...", "models": ["llama3.2:1b", "qwen2.5*"]}`:
* An entry is a model name, or a prefix ending in `*`. `:latest` is ignored on both sides (`llama3.2` and `llama3.2:latest` are the same model). `*` alone allows everything.
* No `models` (or an empty list) means every model, as before. Admin keys are never limited.
* At most 64 entries; each must match `^[A-Za-z0-9][A-Za-z0-9._:/@+-]{0,199}$` (plus an optional trailing `*`).
* The one check (`APIKey.MayUse`) is used by the catalog, `/v1/models/{id}`, `/api/show`, chat, generate, completions and embeddings. A model outside the list answers **404 "model not found"**, exactly like an unknown model.
* The list is stored with the key (state file and Redis). `GET /v1/admin/keys` shows it as `models` (`null` = every model). To change it, create a new key and delete the old one.

### 2.3 `/v1/completions`
The prompt becomes one user turn and runs through the normal inference path (`infer`): allow-list, rate limit, quota, concurrency slots, tier routing and failover, metering, job status (`X-P2P-Job-Id`, `/v1/jobs/{id}`). Only the response shape is different:
* non-streaming: `{"id":"cmpl-…","object":"text_completion","created","model","choices":[{"text","index":0,"logprobs":null,"finish_reason":"stop"|"length"}],"usage":{…}}`;
* streaming (`"stream": true`): SSE `data:` events of the same object with partial `text` and `finish_reason: null`, then one with the finish reason, a usage event when `stream_options.include_usage` is true, then `data: [DONE]`. The `: p2p {…}` status comments are sent as for chat.

Accepted fields: `model`, `prompt` (string, or a list of one string), `max_tokens` (default 16, as in the OpenAI API), `temperature` and `top_p` (0 to 2), `stop` (string or up to 4 strings), `seed`, `stream`, `stream_options`, `user` (ignored). Refused with 400 instead of silently ignored: `suffix`, `echo: true`, `logprobs`, `n` or `best_of` other than 1, several prompts, token-id prompts.

### 2.4 Embeddings
```mermaid
sequenceDiagram
  participant C as Client
  participant G as Gateway
  participant N1 as HTTP node A
  participant N2 as HTTP node B
  C->>G: POST /v1/embeddings {model, input[]}
  G->>G: auth, allow-list, rate limit, quota, slots
  G->>N1: POST /api/embed (HMAC-signed)
  N1-->>G: 404 (no embeddings here)
  G->>N2: POST /api/embed (HMAC-signed)
  N2-->>G: {embeddings[][], prompt_eval_count}
  G->>G: check count, equal length, finite values
  G-->>C: OpenAI / Ollama format, usage metered
```
* Sent to nodes reached **over HTTP**: the gateway's own Ollama (`GATEWAY_OLLAMA_URL`) and nodes registered with `POST /v1/nodes/register`. The request is the Ollama `/api/embed` body with the same HMAC headers as chat calls; client credentials are never forwarded.
* Nodes are tried in routing order. A connection error, 5xx or invalid answer counts as a node failure and the next node is tried. 404, 405 and 501 mean "this node does not offer embeddings": skipped, not counted as a failure. Any other 4xx answers 502.
* **Attached NODE-SPEC nodes are not used**: NODE-SPEC has a closed command set without an embedding command. A model only attached nodes serve answers `503 "no node serving this model offers embeddings"`.
* Formats: `/v1/embeddings` returns `{"object":"list","data":[{"object":"embedding","index","embedding"}],"model","usage":{"prompt_tokens","total_tokens"}}`; `encoding_format: "base64"` gives little-endian float32 in base64. `/api/embed` returns `{"model","embeddings":[[…]],"prompt_eval_count"}`; `/api/embeddings` (`prompt` instead of `input`) returns `{"embedding":[…]}`.
* Accepted: `input` (a string or 1 to 256 non-empty strings), `dimensions` (1 to 65536, forwarded), and for the Ollama forms `truncate` and `options.num_ctx`. Token-id inputs are refused.
* Prompt tokens are metered on the key (`prompt_eval_count`, else the usual estimate) and count toward the monthly cap.

### 2.5 `/api/show`
`POST /api/show {"model": "..."}` (or `"name"`). The model must be in the key's catalog, otherwise 404.
* When the gateway's own Ollama serves it, its metadata is returned, reduced to `parameters`, `template`, `details`, `model_info`, `capabilities` and `modified_at`. `modelfile` and `license` are never returned: the modelfile names paths on the gateway host.
* Otherwise (the model lives on contributor nodes, which have no metadata command) the answer is `{"details":{},"model_info":{},"capabilities":["completion"]}`.
* Both carry `p2p: {providers, clusters, digests}`.

### 2.6 `/api/pull` (admin)
```mermaid
sequenceDiagram
  participant A as Admin
  participant G as Gateway
  participant N as Attached node
  participant O as Node's Ollama
  A->>G: POST /api/pull {model, digest?, peer_ids[], local?}
  G->>G: admin key, validate, one pull at a time
  G->>N: signed load_model {model:{name,digest}} (next heartbeat)
  N->>N: policy: allow_pull? model allowed? digest allowed?
  N->>O: pull, then compare digest
  N-->>G: command_result ok / error code
  G-->>A: {status, results:[{target, ok, error}]}
```
Request: `{"model": "llama3.2:1b", "digest": "sha256:<64 hex>", "peer_ids": ["<40 hex>", …], "local": true}`. `name` is accepted for `model`. Give `peer_ids`, `local: true`, or both.
* **Attached nodes (`peer_ids`)**: the gateway sends the signed `load_model` command NODE-SPEC already defines and waits for the node's result (up to 30 minutes). The node decides: it downloads only when its operator set `allow_pull: true` and the model is in its `allowed_models` (or its built-in catalog when that list is empty), and it refuses the result unless the downloaded model has exactly the signed digest. Without `digest`, the gateway uses the digest an attached node already reports for that model name, so "copy this model to more nodes" needs no digest; a model no node reports needs one. Only approved peers get the command when node approval is on.
* **The gateway's own Ollama (`local: true`)**: Ollama `/api/pull` (not streamed). With `digest`, the gateway then checks `/api/tags`; a model with a different digest is deleted again (`/api/delete`) and the target fails with `digest_mismatch`. The catalog is refreshed at once.
* Answer: `{"status": "success"|"partial"|"failed", "model", "digest", "results": [{"target": "peer:<id>"|"local", "ok", "error"?}]}`. HTTP 200 when at least one target succeeded, 502 when none did. Error codes: the node's NODE-SPEC code (`permission_denied`, `invalid_argument`, `resource_exhausted`, …) or `not_attached`, `not_approved`, `node_busy` (command queue full), `timeout`, `cancelled`, `no_local_ollama`, `unreachable`, `pull_failed`, `digest_mismatch`.
* One pull at a time per gateway process: a second request gets `409` with `Retry-After: 30`.
* The node helper `nodeAttach.loadModel(ctx, peerID, name, digest, wait)` is the one place that sends `load_model`; the scheduler can reuse it.

## 3. How it is secure
Threat model (STRIDE, short): a user key tries to discover or use models it should not (information disclosure, elevation of privilege); a client sends oversized or odd bodies (denial of service, tampering); a contributor node returns bad vectors or huge answers (tampering, denial of service); someone uses pull to place unwanted content on nodes (tampering); details of the gateway host leak through metadata (information disclosure).

| Control | Where | Standard |
|---|---|---|
| One entitlement check for listing and use; refused = unknown (404) so allow-lists cannot be probed | `APIKey.MayUse`, `catalog`, `infer`, `embeddings`, `show` | OWASP API Security Top 10 (2023) API1/API5, CWE-639, CWE-204, NIST SP 800-53 AC-3, AC-6 |
| A stored allow-list that does not validate refuses the key instead of widening it | `KeyStore.load`, `decodeKey` | CWE-636 (fail closed), CWE-20 |
| Model names, allow-list entries, digests and peer ids checked against strict patterns; allow-list ≤ 64 entries | `modelNameRe`, `validModelScope`, `digestRe`, `peerIDRe` | CWE-20, CWE-117, OWASP ASVS V5.1 |
| Same rate limit, monthly quota and concurrency slots as chat for completions and embeddings; ≤ 256 inputs per embeddings call | `enforce`, `acquireSlots` | OWASP API4, CWE-770, NIST SC-5 |
| Node answers bounded (64 MiB embeddings, 4 MiB show) and validated (count, equal length, finite numbers) before use | `embedOnce`, `validVectors`, `localShow` | CWE-400, CWE-20, NIST SI-10 |
| Calls to HTTP nodes are HMAC-signed; client credentials never forwarded; redirects not followed | `embedOnce` (`SignRequest`), `pullLocal` | CWE-345, CWE-522, CWE-918 |
| `/api/show` never returns `modelfile`, `license`, peer ids or endpoints | `showFields` | CWE-200 |
| Pull: admin only; signed `load_model`; node checks its own policy and the digest; local digest checked and a mismatch deleted; one pull at a time; ≤ 64 targets | `pull`, `loadModel`, `pullLocal` | NIST AC-6, CWE-494, ADR-005, CWE-770 |
| Audit log of every pull request and every target's outcome, with the admin key id (never the key) | `pull` | NIST AU-2, AU-3 |
| Unsupported request features are refused with 400 instead of being ignored | `parseCompletion`, `parseEmbed` | CWE-20 |

These are engineering controls; they do not by themselves make a deployment compliant with any standard.

## 4. How to use it
Create a key that may use only two model families:
```bash
curl -s -X POST https://gateway.example.com/v1/admin/keys \
  -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"rag-service","models":["nomic-embed-text","llama3.2*"],"monthly_token_cap":5000000}'
```
List what that key can use, and revalidate cheaply:
```bash
curl -s -D headers.txt https://gateway.example.com/v1/models -H "Authorization: Bearer $KEY"
curl -s -o /dev/null -w '%{http_code}\n' https://gateway.example.com/v1/models \
  -H "Authorization: Bearer $KEY" -H "If-None-Match: $(grep -i '^etag' headers.txt | cut -d' ' -f2 | tr -d '\r')"   # 304
```
Text completion and embeddings with the OpenAI Python SDK:
```python
from openai import OpenAI
c = OpenAI(base_url="https://gateway.example.com/v1", api_key=KEY)
print(c.completions.create(model="llama3.2:1b", prompt="Say hi", max_tokens=20).choices[0].text)
vecs = c.embeddings.create(model="nomic-embed-text", input=["first", "second"]).data
```
Ollama clients (`OLLAMA_HOST` pointed at the gateway with the key in a proxy, or plain curl):
```bash
curl -s https://gateway.example.com/api/embed -H "Authorization: Bearer $KEY" -d '{"model":"nomic-embed-text","input":["a","b"]}'
curl -s https://gateway.example.com/api/show  -H "Authorization: Bearer $KEY" -d '{"model":"llama3.2:1b"}'
curl -s https://gateway.example.com/api/ps    -H "Authorization: Bearer $KEY"
```
Copy a model that one node already has to two more nodes, then pull a new one into the gateway's own Ollama with a pinned digest:
```bash
curl -s -X POST https://gateway.example.com/api/pull -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" \
  -d '{"model":"llama3.2:1b","peer_ids":["<peer id 1>","<peer id 2>"]}'
curl -s -X POST https://gateway.example.com/api/pull -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" \
  -d '{"model":"nomic-embed-text","digest":"sha256:<64 hex>","local":true}'
```
Peer ids are in `GET /v1/admin/nodes/attached`. On each node, the operator must set `allow_pull: true` and list the model in `allowed_models` (node config, [NODE-SPEC](../../P2P-AI-Nodes/spec/NODE-SPEC.md) section 10).

Hermes: point a custom provider at `https://<gateway>/v1` with a key and `discover_models: true`; it reads `/v1/models` ([GO_FILE_AGENT_HERMES_API.md](../GO_FILE_AGENT_HERMES_API.md) section 3).

## 5. Dependencies
None added. Go standard library only (`crypto/sha256`, `encoding/binary`, `encoding/base64`, `net/http`, `regexp`). Module dependencies are unchanged (`go.mod`/`go.sum` not touched), so the CVE status is that of the existing Go module set; `govulncheck` could not be fetched in the cloud session on 2026-11-08 (see the SECURITY-LOG entry).

## 6. Limitations and known risks
* **Go gateway only.** Python, TypeScript and Rust gateways still answer 404 for these routes and list every model for every key. Tracked in [MASTER-TODO.md](../MASTER-TODO.md) section 3.
* **No embeddings through attached nodes.** NODE-SPEC needs an embedding command (and the five node implementations need to support it) first. Until then, run embedding models on the gateway's own Ollama or on HTTP-registered nodes.
* **Pull and node heartbeats.** At least the Python node handles commands inside its heartbeat loop, so while it downloads a large model it stops heartbeating, and the gateway takes it out of routing until the download finishes. The pull itself still completes and is reported. Fixing this is a node change.
* **One model, two names.** A model reported as `m` by one node and `m:latest` by another shows twice in the catalog. Routing treats them as the same.
* **Digests are reported by nodes.** For attached nodes the digest in the catalog is what the node says it has loaded (the node verified it against Ollama). The gateway cannot check the bytes itself.
* **Allow-lists are per key, not per user.** The web app's users all share the web's gateway key unless it creates one key per user.
* **`/api/show` for contributor-only models is minimal.** Real metadata needs a node metadata command.
* **Batch completions** (several prompts in one request) are refused; send one request per prompt.

## 7. Troubleshooting
| Symptom | Cause and fix |
|---|---|
| `/v1/models` is empty | No node is online, nodes advertise no models yet (the local Ollama is refreshed every rebalance tick), the key's allow-list matches nothing, or nodes are too small for the model's size estimate (set `GATEWAY_MODEL_VRAM_GB`). Check `GET /v1/status` with the admin key. |
| 404 `model_not_found` for a model in `/api/tags` of the admin | The user key's allow-list does not include it. `GET /v1/admin/keys` shows the list. |
| 503 `no node serving this model offers embeddings` | Only attached nodes serve the model. Pull it into the gateway's Ollama (`/api/pull` with `local: true`) or an HTTP node. |
| 502 from embeddings | The node's answer was not valid (wrong vector count, mixed lengths, NaN), or every node failed. The gateway log shows nothing about the content by design; test the node's `/api/embed` directly. |
| 400 on `/v1/completions` | A field the gateway refuses (`suffix`, `echo`, `logprobs`, `n`>1, a list of prompts). The message names it. |
| `/api/pull` result `permission_denied` | The node's operator has `allow_pull: false` or the model is not in its `allowed_models`. |
| `/api/pull` result `invalid_argument` "digest mismatch" on a node, or `digest_mismatch` locally | The registry served different content than the digest you gave. Check the digest; the content was not kept. |
| `/api/pull` 409 | Another pull is running on this gateway; retry after it finishes. |
| `/api/pull` result `timeout` | The node did not report within 30 minutes, or it is offline. Check the node's log. |
