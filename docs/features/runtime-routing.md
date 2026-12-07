# Opt-in runtime routing: context buckets, exact KV, prefix affinity, tier spill

Added 2026-12-07 (thread "Finish remaining cloud roadmap items", batch B2). Owner choice the same day: build the
runtime pieces of proposed ADR-048, ADR-049 and ADR-050 as **opt-in switches**. Every switch is off by default, and
with all of them off the node and the gateway behave exactly as before.

## 1. Overview

| Piece | ADR | Where | Switch | What it fixes |
|---|---|---|---|---|
| Context buckets | 048 D32 | Go node | node.json `ctx_buckets: true` | Ollama reloads a model whenever `num_ctx` changes (55-62 s for a 32B model on the reference PC). Requests are rounded up to 2048 ... 131072, and a loaded runner whose context is big enough is reused. |
| Context affinity | 048 D32 | gateway | `GATEWAY_CTX_AFFINITY=on` | Prefers nodes whose loaded copy already has a big enough context (+10 score). |
| Result copy on request | 048 A6 | Go node + gateway | node.json `result_copy: "on_request"` | The gzip copy of every answer (`result_gzip_b64`) was uploaded even for streamed answers that never use it. |
| Concurrency from Ollama | 048 A7 | Go node | node.json `concurrency_from_ollama: true` | `max_concurrent_jobs` follows `OLLAMA_NUM_PARALLEL`, so the node takes as many jobs as its backend runs at once. |
| KV bytes per token | 048 D2 | Go node + gateway | `GATEWAY_KV_EXACT=on` | The node reports each loaded model's exact KV-cache size per token; the gateway uses it instead of the `GATEWAY_KV_CACHE_RATIO` rule of thumb. |
| Prefix affinity | 050 | gateway | `GATEWAY_PREFIX_AFFINITY=on` | Requests that share a long prefix (system prompt, earlier turns) go back to the node that already holds it in its KV cache. |
| Tier spill | 049 point 2 | gateway | `GATEWAY_TIER_SPILL_SEC=N` | When the smallest capable tier's best node has a long expected wait and a higher-tier node is idle, the idle node takes the job. |

ADR-049 point 1 (bandwidth-normalised speed), ADR-051 (registry facade and package split) and ADR-052 (routing
strategy default, already modelled in the private routing studio) are not part of this change.

## 2. How it works

```mermaid
flowchart LR
  C[Client request] --> P[plan: filters by trust, licence, origin, tools]
  P --> R[rankLocked: fit + score]
  R -->|GATEWAY_KV_EXACT| K[KV memory from node-reported bytes/token]
  R -->|GATEWAY_CTX_AFFINITY / PREFIX_AFFINITY| B[score bonus]
  R -->|GATEWAY_TIER_SPILL_SEC| S[idle higher-tier node first]
  S --> D[dispatch: run_inference, result_copy true when not streamed]
  D --> N[Go node: ctx bucket, result copy on request]
  N -->|success| X[prefix index: hashes -> node]
```

### 2.1 Go node (`P2P-AI-Nodes/Go/internal/node/runtime_hints.go`)

- **`ctx_buckets`**: before each inference the node picks the context (`pickCtx`):
  1. a loaded runner of the model whose context (from `/api/ps` `context_length`) is at least the request and at most
     `max_context_tokens` is reused as it is (also when the request sets no context);
  2. otherwise the request is rounded up to the next bucket of 2048, 4096, 8192, 16384, 32768, 65536, 131072, capped by
     `max_context_tokens` and never below the request.
- **`result_copy`**: `always` (default) or `on_request`. With `on_request` the completed event carries
  `result_gzip_b64` only when the signed command has `result_copy: true`. The gateway sets it for every non-streamed
  job (it can rebuild such an answer from the copy); streamed answers are already out, so the copy is skipped.
- **`concurrency_from_ollama`**: at start the node reads `OLLAMA_NUM_PARALLEL`; a whole number 1-64 becomes
  `max_concurrent_jobs`. Unset keeps the configured value; anything else stops start-up with a config error.
- **Reported hints**: every `loaded` entry (capabilities and heartbeat) may carry `context_tokens` and
  `kv_bytes_per_token`. The latter is `2 x block_count x head_count_kv x (embedding_length / head_count) x 2` bytes
  (K and V, f16 cache), read from the same allow-listed `/api/show` record as the model size, cached by digest.

### 2.2 Gateway (`P2P-AI-Gateways/Go/internal/gateway/runtime_routing.go`)

- **Hints**: `plan()` builds a request's hints once (`routeHintsFor`, cached on the request) and passes them to
  `CandidatesHint` -> `rankLocked`. Hints change scores and order only.
- **Context affinity**: +10 (`wCtx`) when the node's loaded copy of the model reports a context >= the request's
  `num_ctx`.
- **Exact KV**: the largest `kv_bytes_per_token` any node reported for the model, times
  (bucket(`num_ctx`) - `GATEWAY_DEFAULT_CONTEXT_TOKENS`), in GiB. Used in planning and in the reservation
  (`KVExtraGBFor` in `acquire`), so both agree. Models with no report keep the ratio estimate.
- **Prefix affinity**: the messages (role, NUL, text, record separator) are cut into 1 KiB blocks (at most 256);
  `h0 = SHA-256(salt || model)`, `h_i = SHA-256(h_{i-1} || block_i)`. Only full blocks count. After a successful answer
  every block hash lists the answering node first (at most 4 nodes). For the next request the longest known hash gives
  its nodes up to +20 (`wPrefix`, full at 8 blocks); every node also gets 0-2 from a rendezvous hash of the first
  block, so equal nodes split new prefixes evenly and a repeated prefix lands on the same node. The queue term (up
  to 30) still outweighs the bonus when that node is busy.
- **Tier spill**: after ranking, if the first candidate's expected wait (EWMA of its job wall time x in-flight / job
  slots) is above `GATEWAY_TIER_SPILL_SEC` and a candidate of a higher tier has nothing in flight, that candidate moves
  to the front; its explanation gets `spilled`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A false node report (`context_tokens`, `kv_bytes_per_token`) or a crafted prompt steers work to a node the request may not use | Bonuses and spill act only on candidates that passed every trust, licence, origin, tools and requirements filter; nothing is added | NIST AC-4, AC-6 |
| Prompt content leaks through the prefix index | Only SHA-256 hashes are stored, never text; a random per-start salt (crypto/rand) makes hashes useless outside this gateway; another model gives other hashes; hashes are never logged | CWE-200, ADR-050 point 3 |
| Memory growth from many prompts | At most `GATEWAY_PREFIX_AFFINITY_ENTRIES` hashes (LRU eviction one at a time, never a mass clear), 4 nodes per hash, 256 blocks per request | CWE-770, ADR-053 |
| Rounding lifts the operator's memory cap | A bucket is capped by `max_context_tokens`; requests above it were already refused (`context_too_large`) | CWE-770 |
| Hostile backend numbers (`/api/ps`, `/api/show`) | Whole numbers in fixed ranges only (context 1..2^20, each KV factor 1..65536, product in int64); the gateway clamps again (`wholeUpTo`, KV at most 16 MiB per token) | CWE-20, CWE-190 |
| Under-reported KV size overcommits a node | The per-device memory check still runs; the largest report for a model wins; Ollama's own memory estimate still guards loads | CWE-770 |
| A typo turns a switch silently off | Words must be `off`/`on`, numbers in range, else start-up fails; `OLLAMA_NUM_PARALLEL` garbage stops the node | CWE-20, fail closed |

## 4. How to use it

Gateway (env, for example in the gateway service of `compose.yml`):

```bash
GATEWAY_CTX_AFFINITY=on
GATEWAY_KV_EXACT=on
GATEWAY_PREFIX_AFFINITY=on
GATEWAY_PREFIX_AFFINITY_ENTRIES=65536
GATEWAY_TIER_SPILL_SEC=30
```

Go node (`node.json`):

```json
{
  "ctx_buckets": true,
  "result_copy": "on_request",
  "concurrency_from_ollama": true
}
```

with `OLLAMA_NUM_PARALLEL=4` in the node's environment for the last one. See `GET /v1/admin/scheduler/explain`
(components `prefix` and `ctx`, and `spilled`) to see the effect on one decision.

## 5. Dependencies

Standard library only (Go `crypto/sha256`, `crypto/rand`, `container/list`, `encoding/binary`). No new modules, so
no new CVE surface; checked 2026-12-07.

## 6. Limitations and known risks

- `kv_bytes_per_token` assumes an f16 KV cache. A backend run with `OLLAMA_KV_CACHE_TYPE=q8_0` or `q4_0` uses less, so
  the gateway reserves too much (safe side). Models with sliding-window or MLA attention also use less than reported.
- `/api/ps` reports `context_length` only on recent Ollama versions; without it the node only rounds requests up.
- Prefix hashes start empty after each gateway restart (the salt is not stored).
- Prefix affinity can concentrate load on one node; the queue term limits it. Measure before turning it on for a busy
  public network (ADR-050 consequence).
- Spill uses a simple wait estimate; trace replays (Brainstormed.md experiment queue) should tune the threshold.
- The settings are environment-only: they are not in the gateway's admin settings schema, so the desktop's Gateway
  settings page does not list them.

## 7. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| Gateway refuses to start: `GATEWAY_PREFIX_AFFINITY must be off or on` | Use the words `off` or `on` (not `true`/`1`). |
| Node refuses to start: `OLLAMA_NUM_PARALLEL must be a whole number from 1 to 64` | Fix or unset the variable, or turn `concurrency_from_ollama` off. |
| Context affinity has no effect | The node's Ollama does not report `context_length`; upgrade Ollama, or turn on `ctx_buckets` on the node. |
| Non-streamed answers fail with `data_loss` after `result_copy: on_request` | A token event was lost and the gateway did not ask for the copy: the gateway predates this change; update it or use `always`. |

## 8. Test evidence

- Gateway suite (go vet + go test ./..., 8/8 packages pass): [2026-12-07_202607Z_gateway_d266dc6](../../HistoryTest/runs/2026-12-07_202607Z_gateway_d266dc6/RUN.md).
- Go node suite (go vet + go test ./..., all packages pass): [2026-12-07_202851Z_node-go_d266dc6](../../HistoryTest/runs/2026-12-07_202851Z_node-go_d266dc6/RUN.md).
- New tests: gateway `runtime_routing_test.go` (settings, salted bounded prefix index, prefix and ctx ordering, trust
  filter kept, exact KV, tier spill, node report parsing, `result_copy` on non-streamed jobs); node
  `runtime_hints_test.go` (`pickCtx` incl. the max cap, settings and `OLLAMA_NUM_PARALLEL`, KV formula and hostile
  numbers, buckets in a real job, result copy on request, loaded-entry hints).
