# Network API Calls — P2P Network GPU

> **Superseded on 2026-11-12 by [docs/api/](api/README.md),** which lists every route of every service and is checked
> against the source. This page is kept for its `curl` examples. Where the two disagree, `docs/api/` is right.

Quick reference for every network API call in the system, including request
shapes, response shapes, and example `curl` commands.

---

## Client API (Ollama-Compatible HTTP)

Base: `http://<gateway>:8080`

### 1. List Models — `GET /api/tags`

**Purpose:** Discover available models across all adapters.

**Request:** None (GET with no body)

**Response:**
```json
{
  "models": [
    {
      "name": "llama3.1:8b",
      "modified_at": "2026-10-29T12:00:00Z",
      "size": 4697620480,
      "digest": "sha256:a1b2c3...",
      "available_peers": 2,
      "clusters": ["gpu-cluster-1"],
      "tier": "standard"
    }
  ]
}
```

**Example:**
```bash
curl http://localhost:8080/api/tags
```

---

### 2. Chat Completion — `POST /api/chat`

**Purpose:** Run a chat completion through the P2P network.

**Request:**
```json
{
  "model": "llama3.1:8b",
  "messages": [
    {"role": "system", "content": "You are a helpful assistant."},
    {"role": "user", "content": "What is P2P GPU computing?", "attachments": []}
  ],
  "stream": true,
  "mode": "replica",
  "max_clusters": 3,
  "heavy_cluster_min_vram_gb": 64,
  "enable_apex_synthesis": true,
  "options": {
    "temperature": 0.7,
    "num_predict": 128,
    "top_p": 0.9,
    "num_ctx": 4096
  }
}
```

**Response (streaming, SSE):**
```
data: {"type":"status","stage":"validate","progress":5,"message":"Request accepted"}

data: {"type":"token","token":"P2P"}

data: {"type":"token","token":" GPU"}

data: {"type":"done","progress":100,"stats":{"shards":1,"clusters":["gpu-cluster-1"],"peers":1,"duration_ms":850}}
```

**Example:**
```bash
curl -N -X POST http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{"model":"llama3.1:8b","messages":[{"role":"user","content":"Hello"}],"stream":true}'
```

---

### 3. Text Generation — `POST /api/generate`

**Purpose:** Run a single-prompt generation.

**Request:**
```json
{
  "model": "llama3.1:8b",
  "prompt": "Explain distributed inference in two sentences.",
  "stream": false,
  "options": {"temperature": 0.7, "num_predict": 64}
}
```

**Response:**
```json
{
  "model": "llama3.1:8b",
  "created_at": "2026-10-29T12:00:00Z",
  "response": "Distributed inference splits a model across multiple GPUs...",
  "done": true,
  "stats": {...}
}
```

**Example:**
```bash
curl -X POST http://localhost:8080/api/generate \
  -H "Content-Type: application/json" \
  -d '{"model":"llama3.1:8b","prompt":"Hello, world!","stream":false}'
```

---

## Control Plane (gRPC + Protobuf over mTLS)

Defined in `protocol/control/proto/p2p/v1/control.proto`.

### Worker Registration Flow

1. **Worker → Gateway:** `HELLO` (peer ID, public key, nonce, capabilities)
2. **Gateway → Worker:** `CHALLENGE` (server nonce, gateway ID)
3. **Worker → Gateway:** `REGISTER` (Ed25519 signature over both nonces)
4. **Gateway → Worker:** `REGISTRATION_RESULT` (peer status, enrollment credential)
5. **Worker → Gateway:** `CAPABILITIES` (devices, models, resource limits)

### Inference Flow

1. **Client → Gateway:** `POST /api/chat` or `/api/generate`
2. **Gateway → Worker:** `PLAN_OFFER` (signed execution plan in `SignedEnvelope`)
3. **Worker → Gateway:** `PLAN_ACCEPT` or `PLAN_REJECT`
4. **Gateway → Worker:** `SESSION_OPEN`
5. **Worker → Worker:** Direct activation frames (data plane, bypasses gateway)
6. **Worker → Gateway:** `STAGE_STATUS`, `TOKEN` events
7. **Worker → Gateway:** `SESSION_CLOSED` or `DONE`

---

## Data Plane (Framed Binary TCP)

Defined in `P2P-AI-Distributed/CPP/protocol/protocol-v0.1.md`.

### Activation Frame (worker → worker)

Sent directly between workers, never through the gateway.

**Binary frame:** 32-byte header + activation payload.

**Example flow:**
1. Worker A encodes activation frame (session_id=42, sequence=0, payload=activations)
2. Worker A sends via `Channel.send_frame()`
3. Worker B receives via `Channel.recv_frame()`
4. Worker B decodes, validates CRC + sequence, forwards to its backend
5. Worker B sends result frame back to Worker A

---

## Error Responses

All API errors return a JSON body:

```json
{"error": "<human-readable safe message>"}
```

| HTTP Status | Meaning |
|-------------|---------|
| 400 | Invalid request body or missing required fields |
| 404 | Model not found / not available on any peer |
| 413 | Request body too large (> 16 MiB) |
| 429 | Rate limited: per-key request or token rate, monthly token quota, too many concurrent requests, or too many failed logins. A `Retry-After` header (seconds) is sent when the gateway knows when to retry. |
| 503 | No inference backend available |
| 504 | Inference timed out |
