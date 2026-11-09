# Model catalog: identity by SHA-256 digest, allow-listed sources, signed provisioning

Component: Go gateway (`P2P-AI-Gateways/Go/internal/gateway/models_catalog.go`). Added 2026-11-08.
Covers [MASTER-TODO.md](../MASTER-TODO.md) section 6 items "model identity by SHA-256 digest; tags are
display names only" and "safe model provisioning: allow-listed sources, signed typed prepare-model
command" (NEXT_TODO section 4). The file format is in [files/model-catalog.md](../files/model-catalog.md).
Builds on the scheduler ([gateway-scheduler.md](gateway-scheduler.md)).

## 1. Overview

A tag such as `llama3.2:1b` is only a name. Whoever controls a node, or a registry account, can put
other weights behind the same name. Before this change, the gateway routed by name alone.

With `GATEWAY_MODEL_CATALOG_FILE` the operator lists every model the gateway may serve. Each entry
is pinned to one SHA-256 digest (the Ollama manifest digest that `/api/tags` reports), and the file
names the registry hosts models may come from. Then:

- **Identity is the digest.** A catalog model is routed only to nodes that report exactly the
  pinned digest. A node that serves other content under the same tag gets no work (tag-swap
  defence). A model that is not in the catalog is answered with `404 model_not_found`.
- **Allow-listed sources.** Every entry's registry host must be in `allowed_sources`. The default
  is only `registry.ollama.ai`. Names cannot carry a URL scheme, port, IP address or credentials.
- **Signed provisioning (opt-in).** With `GATEWAY_MODEL_AUTO_PROVISION=true`, a request can arrive
  for a catalog model marked `auto_provision` that no node holds. The gateway then sends one
  approved attached node the signed NODE-SPEC command `load_model{model:{name,digest}}`. The node
  pulls only if its own operator allows it (`allow_pull`, `allowed_models`). It refuses the result
  unless the pulled content has exactly that digest (ADR-005). Meanwhile the client gets
  `503 model_provisioning` with `Retry-After: 15`.

## 2. How it works

```mermaid
sequenceDiagram
  participant C as client
  participant G as gateway
  participant N as attached node
  participant R as registry (allow-listed host)
  C->>G: chat model=new:1b
  G->>G: catalog: new:1b -> sha256:c..., auto_provision
  G->>G: scheduler: no node proves sha256:c...; pick node with room (score)
  G-->>C: 503 model_provisioning, Retry-After 15
  G->>N: signed load_model{name:new:1b, digest:c...} (next heartbeat)
  N->>R: ollama pull new:1b (only if allow_pull and allowed)
  N->>N: digest == c...? else refuse
  N->>G: command_result ok, then heartbeats report new:1b sha256:c...
  C->>G: chat model=new:1b (retry)
  G->>N: run_inference model_digest=c...
```

- **Which nodes can prove a digest.**
  - Attached nodes report `loaded[{name, digest, vram_bytes}]` in capabilities and heartbeats.
  - The built-in local Ollama (`GATEWAY_OLLAMA_URL`) reports digests in `/api/tags`, read every
    rebalance interval.
  - HTTP-registered nodes (`/v1/nodes/register`) report names only. Under a catalog they serve no
    catalog model, and the explain route says "node does not report the model's digest".
  - Distributed (sharded) workers are trusted for the digest because their signed execution plan
    carries it. They still need the model to be in the catalog.
- **Where it is checked.**
  - The scheduler's exclusion step (`catalogReasonLocked`) runs for every candidate. The reason
    shows in `POST /v1/admin/scheduler/explain`. The model lists use the same function.
  - Before a job is sent to an attached node, `dispatch` compares the node's current report with
    the pin again (defense in depth).
- **Choosing a provisioning target.** The target must be an attached, approved node at or above the
  request's trust level ([gateway-trust-levels.md](gateway-trust-levels.md)) that can be routed to,
  is not already provisioning, and has not refused this digest in the last 10 minutes. With no node
  at the level, the request gets `503 no_capacity` and nothing is loaded.
  It needs room on one GPU, where idle models may be evicted. The best scheduler score wins. The
  node shows as `provisioning` in `/v1/status` until it answers. The gateway runs at most one load
  per node and 8 in total. After a successful load the model counts as "settling" for two heartbeat
  timeouts, so a request in that gap does not start a second download.
- **Sizes.** An entry's `vram_gb` sizes the model for the scheduler unless `GATEWAY_MODEL_VRAM_GB`
  already sizes that name.

## 3. How it is secure

Threat model. The catalog file is operator configuration. Node reports and node command results are
untrusted. The registry is untrusted, so content is verified by digest. Clients choose model names,
which are untrusted.

| Threat | Control | Reference |
|---|---|---|
| Other weights served under a known tag (malicious node, compromised registry account) | the digest is the identity; only nodes reporting the pinned digest get work; dispatch re-checks; nodes verify the digest after pulling | CWE-494, CWE-345, ADR-005 |
| Downloads from arbitrary places (SSRF, untrusted registries) | registry host allow-list, default `registry.ollama.ai`; names cannot hold a scheme, port, IP or credentials | CWE-829, CWE-918 |
| Tampered allow-list | the file must not be group/other writable; checked on the open handle; at most 1 MiB and 1024 models; unknown fields, duplicates and bad entries stop start-up | CWE-732, CWE-367, CWE-20, CWE-636 |
| Clients offered models the gateway refuses, or an admin pull that signs a digest other than the pin | model lists, `/api/show` and embeddings apply the same catalog check as routing; `/api/pull` accepts only listed models and signs the pin | CWE-494, CWE-345, CWE-204 |
| Forged or replayed provisioning commands | `load_model` uses the existing Ed25519-signed, 60 s, nonce-protected envelopes; only approved nodes receive them | CWE-345, CWE-294, CWE-284, NIST SC-13 |
| Provisioning floods (a client asks for models over and over to make nodes download them) | opt-in; only catalog models marked `auto_provision`; one load per node, 8 in total; 10-minute back-off after a refusal; a settling window after success | CWE-770, NIST SC-5 |
| Error text from nodes in responses or logs | only an allow-listed, length-limited error code is kept | CWE-209, CWE-117 |
| Audit | every provisioning request and its outcome is logged with validated names | NIST AU-2, AU-12 |

These are engineering controls, not a compliance claim.

## 4. How to use it

1. Get the digests of the models you trust from a machine that has them:

   ```bash
   curl -s http://127.0.0.1:11434/api/tags | python3 -c 'import json,sys; [print(m["name"], m["digest"]) for m in json.load(sys.stdin)["models"]]'
   ```

2. Write the catalog (format: [files/model-catalog.md](../files/model-catalog.md)) and protect it:

   ```bash
   install -m 0644 -o root -g root models.json /etc/p2p-ai/models.json
   ```

3. Point the gateway at it. In Compose, mount it read-only and set `GATEWAY_MODEL_CATALOG_FILE=/etc/p2p-ai/models.json`.
   To let the gateway provision attached nodes, also set `GATEWAY_MODEL_AUTO_PROVISION=true`. This
   needs `GATEWAY_NODE_LISTEN`, and nodes must enable `allow_pull` themselves.
4. Check it:

   ```bash
   curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" http://127.0.0.1:8080/v1/admin/models/catalog
   curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -H 'Content-Type: application/json' \
     -d '{"model":"llama3.2:1b"}' http://127.0.0.1:8080/v1/admin/scheduler/explain
   ```

| Variable | Type | Default | Meaning |
|---|---|---|---|
| `GATEWAY_MODEL_CATALOG_FILE` | path | empty (off) | the allow-list; a bad or group/other-writable file stops start-up |
| `GATEWAY_MODEL_AUTO_PROVISION` | `true`/`false` | `false` | send signed `load_model` for `auto_provision` catalog models that no node holds; needs the catalog and `GATEWAY_NODE_LISTEN` |

Other gateway code can use `ModelCatalog.PinnedDigest(name)`. It returns the pinned digest, or
`ok=false` when a catalog is set and does not list the name.

The rest of the API follows the catalog too ([gateway-api-routes.md](gateway-api-routes.md)):

- `GET /v1/models`, `GET /v1/models/{id}`, `GET /api/tags`, `GET /api/ps` and `POST /api/show` list a
  model only when the catalog has it and a node in service proves the pinned digest.
- Embeddings (`/v1/embeddings`, `/api/embed`, `/api/embeddings`) answer 404 for models outside the
  catalog, like chat and completions.
- The admin `POST /api/pull` refuses models outside the catalog (404). It always signs the pinned
  digest: a request without `digest` uses the pin, and a different `digest` gets 400. The node shows
  as `provisioning` while it loads, and a success counts as settling, as for auto-provisioning.

## 5. Dependencies

None added (Go standard library: `encoding/json`, `regexp`, `os`). The dependency set and its CVE
status are unchanged. `govulncheck` could not reach `vuln.go.dev` from the build sandbox
(2026-11-08, HTTP 403). Run `cd P2P-AI-Gateways/Go && go run golang.org/x/vuln/cmd/govulncheck@latest ./...`.

## 6. Limitations and known risks

- **HTTP-registered nodes cannot serve catalog models.** They do not report digests. Attach them
  as NODE-SPEC nodes instead.
- **The digest is what Ollama reports.** That is the manifest digest, which covers the layer
  digests. A node that lies about its digest can still serve other content. The catalog stops
  honest-but-wrong nodes and swapped registry tags, not a malicious node operator. Use node approval
  ([node-approval.md](node-approval.md)) to decide whose nodes you trust.
- **Disk quotas and resumable downloads are the node's job.** Ollama resumes partial pulls, and the
  node's policy limits what it may pull. The gateway only asks.
- **One catalog per gateway, read at start.** Changing it means restarting the gateway. With
  several replicas, give every replica the same file.

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| Start-up fails with `model catalog (GATEWAY_MODEL_CATALOG_FILE): ...` | Read the message. It names the bad entry, a missing file, wrong permissions (`chmod 644`) or an unknown field. |
| `404 model not found` for a model nodes have | It is not in the catalog. Add it with its digest. |
| `503 no capacity` and explain says "differs from the catalog" | The node holds other content under that tag. Pull the pinned version on the node, or update the pin if the new digest is trusted. |
| explain says "node does not report the model's digest" | It is an HTTP-registered node. Use an attached node. |
| `503 model_provisioning` keeps repeating | Watch `GET /v1/admin/models/catalog` (`provisioning`) and the gateway log line `provision: model ... ok=false error=...`. A refusal (`permission_denied`, `invalid_argument` for a digest mismatch) backs off for 10 minutes. Enable `allow_pull` and allow the model on the node. |
