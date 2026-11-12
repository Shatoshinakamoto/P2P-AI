# API Reference — P2P Network GPU

> **Superseded on 2026-11-12 by the developer API reference, [docs/api/](api/README.md),** which lists every route of
> every service and is checked against the source. This older page is kept for its request and response examples of
> the Ollama-style routes and its summary of the control and data planes. Where the two disagree, `docs/api/` and the
> source are right.

This document describes all network API calls in the P2P Network GPU system.

## Overview

The system exposes two API layers:

| Layer | Protocol | Port | Purpose |
|-------|----------|------|---------|
| **Client API** | HTTP/JSON (Ollama-compatible) | 8080 | End-user inference via Ollama-compatible endpoints |
| **Control Plane** | gRPC + Protobuf over mTLS | TBD | Worker-to-gateway control messages |
| **Data Plane** | TCP (framed binary) | TBD | Worker-to-worker activation transfer |

---

## 1. Client API — Ollama-Compatible HTTP

Base URL: `http://<gateway-host>:8080`

All endpoints return standard HTTP status codes. Error bodies are
`{"error": "<safe message>"}` — no stack traces or internals leaked.

### POST /api/chat

Chat completion endpoint, compatible with Ollama's `/api/chat`.

**Request Body:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `model` | string | Yes | Model tag or digest (e.g., `"llama3.1:8b"`) |
| `messages` | array | Yes | Array of `{role, content, attachments?}` |
| `stream` | boolean | No | If true, returns SSE stream (default: false) |
| `format` | string | No | Output format (e.g., `"json"`) |
| `options` | object | No | Inference options (seed, temperature, etc.) |
| `mode` | string | No | Execution mode: `"replica"` (default), `"map_reduce"`, `"pipeline"` |
| `max_clusters` | int | No | Max clusters for map_reduce (default: 3, max: 8) |
| `heavy_cluster_min_vram_gb` | int | No | Apex cluster VRAM threshold (default: 64) |
| `enable_apex_synthesis` | bool | No | Enable apex cluster final synthesis (default: true) |

**Message Object:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `role` | string | Yes | `"system"`, `"developer"`, `"user"`, `"assistant"`, `"tool"` |
| `content` | string | Yes | Message text content |
| `attachments` | array | No | Array of attachment references (see below) |

**Attachment Reference:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `attachment_id` | string | Yes | Opaque UUID from upload |
| `sha256` | string | Yes | SHA-256 hex digest of attachment |
| `byte_length` | int | Yes | Size in bytes |
| `media_type` | string | Yes | MIME type (e.g., `"text/plain"`) |
| `display_name` | string | No | Human-readable filename |
| `purpose` | string | Yes | `"context"`, `"image_input"`, `"reference"`, etc. |

**Response (non-streaming):**

```json
{
  "model": "llama3.1:8b",
  "created_at": "2026-10-29T12:00:00Z",
  "message": {"role": "assistant", "content": "..."},
  "done": true,
  "stage": "compose",
  "progress": 100,
  "eta_seconds": null,
  "stats": {
    "prompt_tokens": 100,
    "predict_tokens": 50,
    "shards": 3,
    "clusters": ["gpu-cluster-1"],
    "peers": 3,
    "duration_ms": 1250,
    "raw_kb": 4.5,
    "compressed_kb": 1.2
  }
}
```

**Response (streaming):**

Server-Sent Events (SSE) with `data: <JSON>` frames. Event types:
- `status` — pipeline stage progress (`validate`, `route`, `shard`, `dispatch`, `aggregate`, `compose`)
- `token` — generated text token
- `done` — completion with final stats
- `error` — error message

**Example:**

```bash
curl -X POST http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama3.1:8b",
    "messages": [{"role": "user", "content": "Explain P2P GPU networks"}],
    "stream": true,
    "mode": "replica"
  }'
```

### POST /api/generate

Generate endpoint, compatible with Ollama's `/api/generate`.

**Request Body:**

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `model` | string | Yes | Model tag or digest |
| `prompt` | string | Yes | Prompt text |
| `stream` | boolean | No | If true, returns SSE stream |
| `system` | string | No | System instruction |
| `template` | string | No | Prompt template |
| `context` | array | No | Context token IDs |
| `options` | object | No | Inference options |
| `mode` | string | No | Execution mode (default: `"replica"`) |

**Response:** Same shape as `/api/chat` but with `response` field instead of `message`.

### GET /api/tags

List available models across all adapters.

**Response:**

```json
{
  "models": [
    {
      "name": "llama3.1:8b",
      "modified_at": "2026-10-29T12:00:00Z",
      "size": 8589934592,
      "digest": "sha256:aaaa...",
      "available_peers": 3,
      "clusters": ["gpu-cluster-1"],
      "tier": "standard"
    }
  ]
}
```

---

## 2. Control Plane API — gRPC + Protobuf

Defined in `protocol/control/proto/p2p/v1/control.proto`.

**Service:** `Gateway`

**RPC:** `GatewayService.Connect(stream WorkerToGateway) returns (stream GatewayToWorker)` (service renamed from `Gateway` on 2026-11-08; not implemented yet)

A single bidirectional streaming RPC over mTLS. Workers register, send
heartbeats, receive signed commands, and report job events.

### Message Types

| Message | Direction | Purpose |
|---------|-----------|---------|
| `HELLO` | Worker → Gateway | Registration attempt with peer identity |
| `CHALLENGE` | Gateway → Worker | Single-use challenge for authentication |
| `REGISTER` | Worker → Gateway | Signed registration response |
| `REGISTRATION_RESULT` | Gateway → Worker | Enrollment result + credential |
| `CAPABILITIES` | Worker → Gateway | Device/model capability report |
| `HEARTBEAT` | Worker → Gateway | Periodic health/status update |
| `PLAN_OFFER` | Gateway → Worker | Signed execution plan |
| `PLAN_ACCEPT` | Worker → Gateway | Plan acceptance |
| `PLAN_REJECT` | Worker → Gateway | Plan rejection |
| `PLAN_REVOKE` | Gateway → Worker | Plan revocation |
| `SESSION_OPEN` | Gateway → Worker | Distributed session start |
| `SESSION_READY` | Worker → Gateway | Stage ready for execution |
| `SESSION_CANCEL` | Either → Either | Cancel a session |
| `SESSION_CLOSED` | Worker → Gateway | Session terminated |
| `ATTACHMENT_MANIFEST` | Gateway → Worker | Scoped attachment reference |
| `STAGE_STATUS` | Worker → Gateway | Per-stage progress |
| `TOKEN` | Worker → Gateway | Generated token |
| `USAGE` | Worker → Gateway | Resource usage report |
| `ERROR` | Either → Either | Error info |
| `DONE` | Worker → Gateway | Job complete |
| `TOOL_CALL_PROPOSED` | Worker → Gateway | Proposed tool call |
| `TOOL_CALL_APPROVED` | Gateway → Worker | Approved tool call |
| `TOOL_CALL_REJECTED` | Gateway → Worker | Rejected tool call |
| `TOOL_RESULT` | Worker → Gateway | Tool execution result |
| `ARTIFACT_READY` | Gateway → Worker | Generated artifact available |
| `ARTIFACT_REVOKED` | Gateway → Worker | Artifact revoked |
| `DATA_CHANNEL_OFFER` | Worker → Worker | Direct channel setup |
| `DATA_CHANNEL_ACCEPT` | Worker → Worker | Channel accepted |
| `CREDIT` | Worker → Worker | Flow-control credit |
| `TRANSFER_ACK` | Worker → Worker | Transfer acknowledgment |

### Worker Commands (Gateway → Worker)

All commands are wrapped in `SignedEnvelope` with Ed25519 signature:

| Command | Fields | Description |
|---------|--------|-------------|
| `LoadModel` | `ModelDescriptor` | Load a model by digest |
| `UnloadModel` | `digest` | Unload a model |
| `RunInference` | `job_id`, `model_digest`, `prompt`, `options` | Run inference |
| `CancelJob` | `job_id` | Cancel a running job |
| `HealthCheck` | — | Health probe |

---

## 3. Data Plane API — Framed Binary TCP

Defined in `P2P-AI-Distributed/CPP/protocol/protocol-v0.1.md`.

### Frame Format (32-byte header, big-endian)

| Offset | Size | Field | Description |
|--------|------|-------|-------------|
| 0 | 4 | magic | `0x50325047` ("P2PG") |
| 4 | 2 | version | `1` (v0.1) |
| 6 | 2 | type | 1=Activation, 2=Cancel, 3=Ack, 4=Error |
| 8 | 8 | session_id | Authorized session ID |
| 16 | 8 | sequence | Strictly monotonic per session |
| 24 | 4 | payload_len | Max 256 MiB, validated before allocation |
| 28 | 4 | crc32 | CRC-32 of payload (accidental corruption only) |

### Activation Payload

```
dtype u8 | rank u8 | dims u32[rank] | raw bytes
```

| dtype | Value |
|-------|-------|
| F32 | 1 |
| F16 | 2 |
| BF16 | 3 |
| I8 | 4 |

### Session State Machine

```
Created → Authorized → Loading → Ready → Running → Completed
                                    ↘
                              Cancelled / Failed (terminal)
```

### Error Codes

| Code | Meaning |
|------|---------|
| `BadMagic` | Invalid frame magic |
| `UnsupportedVersion` | Wrong protocol version |
| `UnknownMessageType` | Unknown frame type |
| `PayloadTooLarge` | Payload exceeds cap |
| `Truncated` | Incomplete frame |
| `ChecksumMismatch` | CRC32 mismatch |
| `SequenceReplay` | Replayed sequence number |
| `SequenceGap` | Out-of-order sequence |
| `InvalidPlan` | Plan structure invalid |
| `PlanExpired` | Plan past expiry |
| `BadSignature` | Invalid plan signature |
| `ModelNotAllowed` | Model not in allowlist |
| `NotAssigned` | Peer not assigned to plan |
| `DeviceInvalid` | Invalid device index |
| `InsufficientCapacity` | Model doesn't fit device |
| `LatencyTooHigh` | Link latency exceeds threshold |
| `ResourceExhausted` | Credits/cache full |

---

## 4. Security Boundaries

| Boundary | Protection |
|----------|------------|
| Client → Gateway | TLS 1.3, input size limits, input validation |
| Gateway → Worker | mTLS, signed execution plans, worker-side policy |
| Worker → Worker | Direct TCP, frame validation, credit flow control |
| Worker local | Digest allowlist, model cap, context limits, temp/util limits |

**Never exposed:** shell execution, arbitrary process execution, arbitrary
binary execution, unrestricted filesystem access.
