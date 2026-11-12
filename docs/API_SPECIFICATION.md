# P2P Network GPU — Unified API Specification

> **Outdated (marked 2026-11-12). Do not build against this page.** It is the first design of the web app's API. Many
> of its routes, such as `/api/supply` and `/api/rate-limit`, were never built, and the base path and shapes differ
> from what runs today. The real routes are in [docs/api/](api/README.md): the web app's in
> [docs/api/web.md](api/web.md), the gateway's in [docs/api/gateway.md](api/gateway.md). The page is kept as a record.

This document defines the unified API specification that ALL language implementations (C++, Go, Python, TypeScript) MUST follow. Any deviation from this specification will cause incompatibility between components.

## 1. Base URL

```
{protocol}://{host}:{port}/api/v1
```

## 2. Authentication

All API requests require authentication via:
- **API Key**: Sent as `Authorization: Bearer <api_key>` header
- **Session Token**: Sent as `Authorization: Bearer <session_token>` header

## 3. Common Response Format

All API responses follow this JSON structure:

```json
{
  "success": true,
  "data": { ... },
  "message": "optional human-readable message",
  "timestamp": "2024-01-01T00:00:00Z",
  "request_id": "uuid-4-format"
}
```

Error responses:
```json
{
  "success": false,
  "error": {
    "code": "ERROR_CODE",
    "message": "Human readable error message",
    "details": { ... }
  }
}
```

---

## 3. Authentication Endpoints

### POST /api/auth/register

Register a new peer or user.

**Request Body:**
```json
{
  "node_name": "string",
  "compute_mode": "gpu|cpu|hybrid",
  "vram_gb": 24,
  "cpu_cores": 16,
  "ram_gb": 64,
  "region": "us-east",
  "os": "ubuntu-24.04",
  "bandwidth_mbps": 1000
}
```

**Response:**
```json
{
  "success": true,
  "data": {
    "peer_id": "uuid",
    "auth_token": "jwt_token",
    "expires_at": "ISO8601_timestamp"
  }
}
```

### POST /api/auth/login

Authenticate an existing peer or user.

**Request Body:**
```json
{
  "node_name": "string",
  "password": "string"
}
```

**Response:**
```json
{
  "success": true,
  "data": {
    "peer_id": "uuid",
    "auth_token": "jwt_token",
    "expires_at": "ISO8601_timestamp"
  }
}
```

---

## 4. Peer Management Endpoints

### GET /api/peers

List all peers in the network.

**Query Parameters:**
- `kind`: Filter by peer type (gpu, cpu, hybrid)
- `status`: Filter by peer status (online, degraded, offline, maintenance)
- `cluster_id`: Filter by cluster assignment

**Response:**
```json
{
  "success": true,
  "data": {
    "peers": [
      {
        "peer_id": "uuid",
        "node_name": "string",
        "kind": "gpu|cpu|hybrid",
        "vram_gb": 24,
        "cpu_cores": 16,
        "ram_gb": 64,
        "status": "online|degraded|offline|maintenance",
        "cluster_id": "uuid|null",
        "cluster_name": "string|null",
        "region": "string",
        "os": "string",
        "bandwidth_mbps": 1000,
        "last_heartbeat_at": "ISO8601",
        "created_at": "ISO8601"
      }
    ]
  }
}
```

### GET /api/peers/{peer_id}

Get details of a specific peer.

**Response:**
```json
{
  "success": true,
  "data": {
    "peer_id": "uuid",
    "node_name": "string",
    "kind": "gpu|cpu|hybrid",
    "gpu_name": "string|null",
    "vram_gb": number,
    "cpu_name": "string",
    "cpu_cores": number,
    "ram_gb": number,
    "os": "string",
    "bandwidth_mbps": number,
    "admin_status": "active|maintenance|disabled",
    "status": "online|degraded|offline|maintenance",
    "cluster_id": "uuid|null",
    "cluster_name": "string|null",
    "region": "string",
    "is_simulated": boolean,
    "models": [
      {
        "model_id": "uuid",
        "model_tag": "string",
        "model_name": "string",
        "status": "loading|ready|error",
        "tps": number
      }
    ],
    "created_at": "ISO8601",
    "last_heartbeat_at": "ISO8601|null"
  }
}
```

### POST /api/peers/{peer_id}/models

Load or unload a model on a peer.

**Request Body:**
```json
{
  "model_tag": "string",
  "action": "load|unload"
}
```

**Response:**
```json
{
  "success": true,
  "data": {
    "model_id": "uuid",
    "status": "loading|ready|failed",
    "estimated_load_time_seconds": number|null
  }
}
```

---

## 5. Cluster Management Endpoints

### GET /api/clusters

List all clusters in the network.

**Response:**
```json
{
  "success": true,
  "data": {
    "clusters": [
      {
        "cluster_id": "uuid",
        "name": "string",
        "kind": "gpu|cpu",
        "min_vram_gb": number,
        "min_ram_gb": number,
        "max_peers": number,
        "member_count": number,
        "online_peers": number,
        "total_vram_gb": number,
        "total_ram_gb": number,
        "color": "string",
        "created_at": "ISO8601"
      }
    ]
  }
}
```

### POST /api/clusters

Create a new cluster.

**Request Body:**
```json
{
  "name": "string",
  "kind": "gpu|cpu",
  "min_vram_gb": number,
  "min_ram_gb": number,
  "max_peers": number,
  "color": "string",
  "description": "string|null"
}
```

**Response:**
```json
{
  "success": true,
  "data": {
    "cluster_id": "uuid",
    "name": "string",
    ...
  }
}
```

### POST /api/clusters/{cluster_id}/peers/{peer_id}

Assign a peer to a cluster.

**Request Body:**
```json
{
  "peer_id": "uuid"
}
```

### DELETE /api/clusters/{cluster_id}/peers/{peer_id}

Remove a peer from a cluster.

---

## 6. Model Management Endpoints

### GET /api/models

List all available models in the catalog.

**Response:**
```json
{
  "success": true,
  "data": {
    "models": [
      {
        "tag": "string",
        "name": "string",
        "family": "string",
        "params_b": number,
        "quantization": "string",
        "vram_gb": number,
        "ram_gb": number,
        "context_k": number,
        "description": "string|null",
        "tier": "string",
        "available_peers": number,
        "cluster_names": ["string"]
      }
    ]
  }
}
```

### POST /api/models

Add a new model to the catalog (admin only).

**Request Body:**
```json
{
  "tag": "string",
  "name": "string",
  "family": "string",
  "params_b": number,
  "quantization": "string",
  "vram_gb": number,
  "ram_gb": number,
  "context_k": number,
  "description": "string|null",
  "tier": "string"
}
```

---

## 7. Inference Endpoints

### POST /api/chat

Submit an inference request (chat completion).

**Request Body:**
```json
{
  "model": "string",
  "prompt": "string",
  "stream": boolean,
  "mode": "replica|map_reduce|pipeline",
  "max_clusters": number,
  "heavy_cluster_min_vram_gb": number,
  "enable_apex_synthesis": boolean,
  "attachments": [
    {
      "name": "string",
      "type": "string",
      "size": number,
      "content": "string"
    }
  ],
  "project_id": "string|null",
  "user_id": "string"
}
```

**Response (Non-streaming):**
```json
{
  "success": true,
  "data": {
    "job_id": "uuid",
    "model": "string",
    "response": "string",
    "done": true,
    "stats": {
      "prompt_tokens": number,
      "predict_tokens": number,
      "tokens_per_sec": number,
      "shards": number,
      "clusters": ["string"],
      "peers": number,
      "duration_ms": number,
      "raw_kb": number,
      "compressed_kb": number
    }
  }
}
```

**Response (Streaming - SSE):**
```
data: {"type":"status","stage":"validate","progress":5,"message":"Validating request","logs":["// request job_id"}]

data: {"type":"token","text":"Hello"}

data: {"type":"done","stats":{...}}
```

### POST /api/generate

Text generation endpoint (similar to /api/chat but simpler).

**Request Body:**
```json
{
  "model": "string",
  "prompt": "string",
  "stream": boolean,
  "mode": "replica|map_reduce|pipeline",
  "max_clusters": number,
  "heavy_cluster_min_vram_gb": number,
  "enable_apex_synthesis": boolean,
  "attachments": []
}
```

**Response:**
Same as /api/chat

---

## 8. Usage Tracking Endpoints

### GET /api/usage

Get usage statistics for a user or project.

**Query Parameters:**
- `user_id`: string (required)
- `project_id`: string (optional)
- `period`: "day|week|month|year" (default: "month")

**Response:**
```json
{
  "success": true,
  "data": {
    "user_id": "string",
    "project_id": "string|null",
    "total_tokens_in": number,
    "total_tokens_out": number,
    "total_requests": number,
    "total_duration_ms": number,
    "tokens_this_month": number,
    "requests_this_month": number,
    "tokens_remaining": number|null,
    "requests_remaining": number|null,
    "is_rate_limited": boolean,
    "rate_limit_window": {
      "start": "ISO8601",
      "end": "ISO8601",
      "requests_count": number,
      "tokens_count": number,
      "max_requests": number|null,
      "max_tokens": number|null
    }
  }
}
```

### POST /api/usage

Record usage (called automatically by gateway).

**Request Body:**
```json
{
  "user_id": "string",
  "project_id": "string|null",
  "tokens_in": number,
  "tokens_out": number,
  "requests_count": number,
  "duration_ms": number
}
```

---

## 9. Rate Limit Endpoints

### GET /api/rate-limit

Check current rate limit status for a user.

**Query Parameters:**
- `user_id`: string (required)

**Response:**
```json
{
  "success": true,
  "data": {
    "allowed": boolean,
    "remaining": number,
    "reset_at": "ISO8601",
    "limit": number,
    "current": number,
    "tokens_remaining": number|null,
    "tokens_limit": number|null,
    "tokens_current": number
  }
}
```

### POST /api/rate-limit

Record rate limit usage.

**Request Body:**
```json
{
  "user_id": "string",
  "tokens": number,
  "blocked": boolean
}
```

---

## 10. Supply Compute Endpoints

### GET /api/supply

Get supply information for a user's peers.

**Query Parameters:**
- `user_id`: string

**Response:**
```json
{
  "success": true,
  "data": {
    "can_supply": boolean,
    "current_peers": number,
    "max_peers": number,
    "supplies_compute": boolean,
    "hardware_types": ["gpu","cpu"],
    "min_vram_gb": number,
    "min_ram_gb": number,
    "total_vram_gb": number,
    "total_ram_gb": number,
    "online_peers": number
  }
}
```

### POST /api/supply

Enroll as a compute supplier.

**Request Body:**
```json
{
  "user_id": "string",
  "node_name": "string",
  "region": "string",
  "kind": "gpu|cpu|hybrid",
  "gpu_name": "string|null",
  "vram_gb": number,
  "cpu_name": "string",
  "cpu_cores": number,
  "ram_gb": number,
  "os": "string",
  "bandwidth_mbps": number
}
```

**Response:**
```json
{
  "success": true,
  "data": {
    "peer_id": "string",
    "token": "string",
    "message": "string"
  }
}
```

---

## 11. Admin Endpoints

### GET /api/admin

Get admin dashboard statistics (admin only).

**Response:**
```json
{
  "success": true,
  "data": {
    "total_users": number,
    "total_projects": number,
    "total_conversations": number,
    "total_jobs": number,
    "total_tokens_out": number,
    "active_peers": number,
    "clusters_count": number,
    "models_count": number,
    "usage_by_user": [
      {
        "user_id": "string",
        "user_name": "string",
        "tokens_out": number,
        "requests_count": number
      }
    ],
    "usage_by_project": [
      {
        "project_id": "string",
        "project_name": "string",
        "tokens_out": number,
        "requests_count": number
      }
    ],
    "recent_jobs": [
      {
        "id": "string",
        "model": "string",
        "status": "string",
        "stage": "string",
        "progress": number,
        "shard_count": number,
        "clusters_used": number,
        "peers_used": number,
        "tokens_out": number,
        "duration_ms": number,
        "created_at": "ISO8601"
      }
    ]
  }
}
```

### POST /api/admin

Admin actions (user role management, block/unblock users, etc.).

**Request Body:**
```json
{
  "action": "set_user_role|set_user_limits|block_user|unblock_user",
  "target_user_id": "string",
  "new_role": "user|admin",
  "max_tokens_per_month": number|null,
  "max_requests_per_month": number|null
}
```

---

## 12. Error Codes

| Error Code | Description |
|------------|-------------|
| AUTH_REQUIRED | Authentication required |
| AUTH_FAILED | Authentication failed |
| PEER_NOT_FOUND | Peer not found |
| PEER_NOT_ELIGIBLE | Peer not eligible for this operation |
| MODEL_NOT_FOUND | Model not found |
| MODEL_NOT_ALLOWED | Model not allowed for this peer |
| RESOURCE_EXHAUSTED | Resource exhausted (VRAM, RAM, etc.) |
| RESOURCE_LIMIT_EXCEEDED | Resource limit exceeded |
| RATE_LIMIT_EXCEEDED | Rate limit exceeded |
| INVALID_REQUEST | Invalid request |
| INTERNAL_ERROR | Internal server error |
| SERVICE_UNAVAILABLE | Service unavailable |

---

## 📋 Implementation Checklist

Each language implementation MUST implement all endpoints listed above with the exact same request/response formats.

| Endpoint | C++ | Go | Python | TypeScript | Rust |
|----------|-----|----|--------|------------|------|
| POST /api/auth/register | ⬜ | ✅ | ✅ | ⬜ | ⬜ |
| POST /api/auth/login | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| GET /api/peers | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| GET /api/peers/{id} | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| POST /api/peers/{id}/models | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| GET /api/clusters | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| POST /api/clusters | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| POST /api/clusters/{id}/peers/{pid} | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| DELETE /api/clusters/{id}/peers/{pid} | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| GET /api/models | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| POST /api/models | ✅ | ✅ | ✅ | ⬜ | ⬜ |
| POST /api/chat | ✅ | ✅ | ✅ | ✅ | ⬜ |
| POST /api/generate | ✅ | ✅ | ✅ | ✅ | ⬜ |
| GET /api/usage | ✅ | ✅ | ✅ | ✅ | ⬜ |
| POST /api/usage | ✅ | ✅ | ✅ | ✅ | ⬜ |
| GET /api/rate-limit | ✅ | ✅ | ✅ | ✅ | ⬜ |
| POST /api/rate-limit | ✅ | ✅ | ✅ | ✅ | ⬜ |
| GET /api/supply | ✅ | ✅ | ✅ | ✅ | ⬜ |
| POST /api/supply | ✅ | ✅ | ✅ | ✅ | ⬜ |
| GET /api/admin | ✅ | ✅ | ✅ | ✅ | ⬜ |
| POST /api/admin | ✅ | ✅ | ✅ | ✅ | ⬜ |

**Status Key:**
- ✅ = Implemented
- ⬜ = Not yet implemented
