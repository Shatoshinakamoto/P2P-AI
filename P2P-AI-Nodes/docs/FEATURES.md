# Node features

## How it works
```mermaid
sequenceDiagram
  Node->>Gateway: hello (client nonce, identity)
  Gateway-->>Node: gateway_id, server nonce
  Node->>Gateway: auth (Ed25519 signature over nonces + gateway_id)
  Node->>Gateway: capabilities (hardware, loaded, recommended models)
  loop heartbeat
    Node->>Gateway: heartbeat (status)
    Gateway-->>Node: signed command envelopes
    Node->>Ollama: load/unload/generate/chat
    Node->>Gateway: events, command_result
  end
```
Nodes are outbound-only (node-initiated HTTP), so contributors need no open inbound port.

## Model management
- Hard cap of **2 loaded models** (`min(max_loaded_models, 2)`); surplus is unloaded each cycle (largest first).
- Recommendation from hardware: budget 0.9×largest-GPU VRAM, or 0.5×RAM (≤14B params) on CPU-only; secondary model must be ≤4B params and fit the remaining budget. Example: 4 cores/16 GB/no GPU → `llama3.1:8b` + `llama3.2:3b`.
- Allowed models come from `allowed_models` (or the default catalog); digests must match Ollama's. Only these models are reported to the gateway (capabilities `models`/`loaded`, heartbeat `loaded`), so other models on a shared Ollama stay private. `allow_pull` is off by default and a pulled digest must equal the signed one.
- Optional `auto_load` (off by default, all five nodes): when Ollama has no model loaded, for example after it restarts, the node loads the first allowed model that is already installed, in the background. It never pulls.

## Model disk quota
`max_model_disk_gb` bounds the disk installed models may use when `allow_pull` downloads one (NODE-SPEC 4.1, all five nodes); 0 refuses every pull.

## Resource policy
Modes `PUBLIC|PRIVATE|TRUSTED|ADMIN_ONLY|DISABLED` (origin gating), context-token limit, GPU/CPU/RAM/temperature ceilings (`max_ram_util_pct` added 2026-11-08), `max_concurrent_jobs`, token-bucket `rate_limit_per_min`, loopback-only status.

Resource admission (NODE-SPEC 4 and 8.2): `load_model` of a model not loaded yet is refused as `overloaded` on a busy machine and as `insufficient_memory` when the model's own Ollama size is bigger than free RAM plus live free CUDA/ROCm VRAM. Every reading comes from the node, never from the gateway. See [../../docs/features/node-resource-admission.md](../../docs/features/node-resource-admission.md).

## Identity key file
NODE-SPEC 2.1, the same in all five nodes: the seed file is created owner-only in the same call that creates it (POSIX `O_EXCL|O_NOFOLLOW` 0600, Windows `CREATE_NEW` with a protected DACL for this account and SYSTEM), checked and read through one handle (regular file, no link or reparse point, at most 256 bytes, 64 hex characters), and an unsafe file is tightened with a warning when this account owns it and refused otherwise. See [../../docs/features/node-key-file.md](../../docs/features/node-key-file.md).

## Signed command envelopes
NODE-SPEC 3.1, the same in all five nodes and checked by the shared `envelope_cases` vectors: all six envelope fields are required under their exact keys, with strict types (integer times in the signed 64-bit range), strict hex and canonical base64, or the envelope is `invalid_argument`. The TTL difference is computed without overflow, and the replay cache keys on the decoded nonce, so a re-cased copy of a signed envelope is a `replay`. See [../../docs/features/node-command-envelopes.md](../../docs/features/node-command-envelopes.md).

## Lifecycle
NODE-SPEC 11, the same in all five nodes: jittered reconnect backoff (1 s doubling to 60 s), at most 3 attempts for terminal job events and command results (0.5 s, then 1 s; only after a network error, 429 or 5xx), cancellation checked before the Ollama call and after every chunk, and a graceful shutdown on SIGINT/SIGTERM (Windows Ctrl+C/Ctrl+Break) that ends running jobs with `unavailable` and exits within 5 s. See [../../docs/features/node-lifecycle.md](../../docs/features/node-lifecycle.md).

## Idle-time self-training (opt-in, all five nodes)
NODE-SPEC 3.2 (`eval_job`) and 10 (`self_training`), ADR-023: off by default. An operator who sets `"self_training": {"enabled": true}` lets the node report when it is idle by its own readings (`idle_ready` and `idle_blocked_by` in the heartbeat and on `/status`) and answer a few short fixed questions for a loaded model while idle (`eval_job`), under caps for time of day, minutes per day, battery, user input and GPU use. Real work stops an idle job within about 100 ms. Nothing is trained, loaded or downloaded. All five run the 238 shared `self_training` cases of `spec/vectors.json`. The TypeScript node reads the power source on Linux only (unknown, so never idle with the defaults, on Windows and macOS); the Rust and C++ nodes read it on Linux and Windows (unknown on macOS), as the Go and Python nodes do. Guide: [`../../docs/features/network-self-training.md`](../../docs/features/network-self-training.md).

## Compression
Prompts and files travel as gzip+base64 with a decompression cap (`max_decompressed_bytes`, default 16 MiB) and sha256 verification; results are gzip-compressed above `compress_min_bytes` with `result_sha256`.

## API surfaces (node side)
Ollama-style: `/api/generate` for plain prompts, `/api/chat` when `messages`/`tools` are present; tool calls from the model are streamed back as token events carrying `tool_calls`. Options map `max_tokens→num_predict`, `temperature`, `context_tokens→num_ctx`. OpenAI-style `/v1/chat/completions` translation is a **gateway** responsibility; the node's job payload (messages, tools, options) is the superset it needs.

## Latency
Streaming with token batching (8 tokens or 200 ms), models kept resident (`keep_alive:-1`), heartbeat default 5 s. Every node asks the gateway to hold its heartbeat (instant pickup, NODE-SPEC 4: the Go node since 2026-11-12, the other four since 2026-11-15), so a gateway that supports it (the Go gateway) hands a job over at once; with a gateway that does not, commands wait for the next heartbeat (lower `heartbeat_interval_s` for latency at the cost of traffic). First measurements against real Ollama (2026-11-09, the Docker P2P stack, whose node images poll every second): time to first token p50 0.66 to 0.80 s for a 1B model on the CPU, of which about 0.6 s is the poll wait; see [../../docs/latency-roadmap.md](../../docs/latency-roadmap.md).

The `completed` event also carries Ollama's own `load_duration`, `prompt_eval_duration` and `eval_duration` (nanoseconds) from its final chunk, the same in all five nodes (NODE-SPEC 3.3, added 2026-11-09). A field is sent only when Ollama reported it as a whole number in [0, 2^53−1]; anything else is left out (CWE-20). The gateway range-checks them again and uses them for its latency histograms and speed estimate only ([../../docs/features/gateway-metrics.md](../../docs/features/gateway-metrics.md)).

## Troubleshooting
- Exit 2: invalid config (message on stderr). Exit 1 with `--once`: gateway unreachable/auth failed.
- `unauthenticated` results: wrong `gateway_public_key_hex`, clock skew >30 s, or TTL >300 s.
