# P2P Network GPU - Deployment Guide

Complete guide for deploying the P2P Network GPU distributed inference network in production.

> Component dev/integration containers (gateway + NodeBridge + node, CPU/mock only, not production): see [`deploy/README.md`](deploy/README.md).
>
> The root `docker-compose.yml` builds the supported Go gateway (`P2P-AI-Gateways/Go`) and needs `POSTGRES_PASSWORD`, `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN` and `GATEWAY_SIGNING_KEY` (each at least 16 random characters, from a secrets manager or `scripts/dev-stack`). The legacy `p2p-ai-model-network/gateway` steps further down are kept for history only; that code does not compile.

## Table of Contents

1. [Architecture Overview](#architecture-overview)
2. [System Requirements](#system-requirements)
3. [Quick Start (Docker Compose)](#quick-start-docker-compose)
4. [Manual Deployment](#manual-deployment)
5. [Configuration](#configuration)
6. [Security Considerations](#security-considerations)
7. [Monitoring & Observability](#monitoring--observability)
8. [Scaling](#scaling)
9. [Troubleshooting](#troubleshooting)
10. [API Reference](#api-reference)

---

## Architecture Overview

The P2P Network GPU consists of three main components:

```
┌─────────────────┐     HTTP/JSON      ┌──────────────────┐
│   Web Client    │ ─────────────────> │   Web Frontend   │
│   (React)       │   (Next.js 16)     │   (Next.js 16)   │
└─────────────────┘                    └────────┬─────────┘
                                               │ gRPC+mTLS
                                               ▼
                                   ┌──────────────────┐
                                   │   Go Gateway     │
                                   │   (Control Plane)│
                                   │   Port 8080      │
                                   └────────┬─────────┘
                                            │ direct data
                                            │ channel (no gateway)
                                            ▼
                                   ┌──────────────────┐
                                   │   C++ Runtime    │
                                   │   (Data Plane)   │
                                   │   Port 8081      │
                                   └──────────────────┘
                                            │
                                            ▼
                                   ┌──────────────────┐
                                   │   Ollama         │
                                   │   (LLM Backend)  │
                                   │   Port 11434     │
                                   └──────────────────┘
                                            │
                                            ▼
                                   ┌──────────────────┐
                                   │   PostgreSQL     │
                                   │   (Metadata DB)  │
                                   │   Port 5432      │
                                   └──────────────────┘
```

### Components

| Component | Language | Port | Purpose |
|-----------|----------|------|---------|
| Web Frontend | Next.js 16 + TypeScript | 3000 | User interface, chat, admin dashboard |
| Go Gateway | Go 1.22 | 8080 | Control plane, API gateway, authentication |
| C++ Runtime | C++20 | 8081 | Distributed inference data plane |
| Ollama | Go | 11434 | Local LLM inference backend |
| PostgreSQL | SQL | 5432 | Metadata, users, projects, usage tracking |
| Redis | Redis | 6379 | Caching, rate limiting (optional) |

---

## System Requirements

### Minimum Requirements

| Component | Minimum | Recommended |
|-----------|---------|-------------|
| CPU | 2 cores | 4+ cores |
| RAM | 4 GB | 8+ GB |
| Storage | 20 GB | 50+ GB SSD |
| Docker | 20.10+ | 24.0+ |
| Docker Compose | 2.0+ | 2.20+ |

### GPU Requirements (for workers)

| Tier | Minimum VRAM | Recommended VRAM | Use Case |
|------|-------------|-----------------|----------|
| Light | 8 GB | 16 GB | Small models (7B-13B) |
| Standard | 24 GB | 48 GB | Medium models (30B-70B) |
| Apex Prep | 64 GB | 80 GB | Large models (70B+) |
| Apex | 96 GB | 192 GB | Frontier models, synthesis |

---

## Quick Start (Docker Compose)

### 1. Clone and Navigate

```bash
cd /path/to/p2p-network-gpu
```

### 2. Configure Environment

```bash
cd p2p-ai-model-network/web
cp .env.example .env
```

Edit `.env` with your configuration:

```ini
# Database
DATABASE_URL=postgres://p2p:p2p_password@postgres:5432/p2p_network_gpu

# Ollama integration
OLLAMA_URL=http://ollama:11434

# Gateway URL
GATEWAY_URL=http://p2p-gateway:8080

# Next.js
NEXT_PUBLIC_APP_URL=http://localhost:3000
```

### 3. Start All Services

```bash
cd /path/to/p2p-network-gpu
docker-compose up -d
```

### 4. Verify Deployment

```bash
# Check all services are running
docker-compose ps

# Check gateway health
curl http://localhost:8080/api/tags

# Check web frontend
curl http://localhost:3000/

# Check C++ runtime
curl http://localhost:8081/
```

### 5. Access the Web Interface

Open your browser to: http://localhost:3000

Default credentials:
- **Admin**: admin@p2p-network-gpu.local / (any password)
- **Regular User**: user@p2p-network-gpu.local / (any password)

---

## Manual Deployment

### Prerequisites

#### C++ Runtime (Project A)

```bash
# Install dependencies
sudo apt-get install -y g++ make cmake libssl-dev libsodium-dev libzstd-dev liblz4-dev

# Build
cd distributed-ai-model-network
make all

# Run
./build/test_runtime
./build/smoke
```

### Go Gateway (Project B)

```bash
# Install Go 1.22+
# https://go.dev/dl/

cd p2p-ai-model-network/gateway
go mod tidy
go build -o gateway ./cmd/gateway/
./gateway --listen 0.0.0.0:8080 --ollama-url http://localhost:11434
```

### Web Frontend

```bash
cd p2p-ai-model-network/web
npm install
npm run dev
# Open http://localhost:3000
```

### Ollama Backend

```bash
# Install Ollama
curl -fsSL https://ollama.com/install.sh | sh

# Start Ollama
ollama serve

# Pull a model
ollama pull llama3.1:8b
```

### PostgreSQL

```bash
# Using Docker
docker run --name p2p-postgres \
  -e POSTGRES_DB=p2p_network_gpu \
  -e POSTGRES_USER=p2p \
  -e POSTGRES_PASSWORD=p2p_password \
  -p 5432:5432 \
  -d postgres:15-alpine
```

---

## Configuration

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `DATABASE_URL` | `postgres://p2p:p2p_password@localhost:5432/p2p_network_gpu` | PostgreSQL connection string |
| `OLLAMA_URL` | `http://localhost:11434` | Ollama backend URL |
| `GATEWAY_URL` | `http://localhost:8080` | Gateway URL for frontend |
| `NEXT_PUBLIC_APP_URL` | `http://localhost:3000` | Frontend URL |
| `GATEWAY_LISTEN` | `0.0.0.0:8080` | Gateway listen address |
| `GATEWAY_MAX_REQUEST_BYTES` | `16777216` | Max request body (16 MiB) |
| `GATEWAY_STREAM_TIMEOUT` | `300` | Stream timeout in seconds |
| `GATEWAY_TARGET_CLUSTER_SPLITS` | `3` | Max clusters per request |
| `GATEWAY_APEX_CLUSTER_MIN_VRAM_GB` | `64` | Minimum VRAM for apex cluster |
| `GATEWAY_SHARD_WIRE_COMPRESSION` | `zstd-json-binary` | Compression format |
| `GATEWAY_STRICT_MAX_MODELS_PER_PEER` | `2` | Max models per peer |
| `GATEWAY_ENABLE_CPU_OFFLOAD_CLUSTER` | `true` | Enable CPU offload cluster |

### Cluster Configuration

Clusters are defined in `web/public/clusters.csv`:

```csv
id,name,tier_type,min_vram_gb,max_peers,routing_strategy,status,description,created_at
1,Apex Aggregator Cluster-00,apex_aggregator,64,8,least_loaded_vram,healthy,High-VRAM master synthesis cluster,2026-10-28
2,Primary GPU Shard Cluster-01,standard_gpu,24,12,least_loaded_vram,healthy,GPU compute pool,2026-10-28
3,Secondary GPU Shard Cluster-02,standard_gpu,16,12,lowest_latency,healthy,Low-latency GPU shard pool,2026-10-28
4,CPU Edge & Context Offload Cluster-03,cpu_offload,0,16,round_robin,healthy,CPU mesh for inference,2026-10-28
```

### Gateway Configuration

Gateway config in `web/public/gateway_config.csv`:

```csv
id,gateway_peer_id,https_endpoint,tls_fingerprint,target_cluster_splits,apex_min_vram_gb,compression_format,auto_rebalance,enable_cpu_fallback,virtual_gpu_bridge_enabled,updated_at
1,12D3KooWNexusGatewayRoot99xTLS,https://gateway.ollamamesh.p2p:8443/v1,SHA256:...,3,64,zstd-json-binary,true,true,true,2026-10-28
```

---

## Security Considerations

### Transport Security

- All control plane traffic uses mTLS (mutual TLS)
- Data plane uses authenticated encrypted channels
- Peer identities verified via Ed25519 certificates
- Certificate revocation list (CRL) support

### Model Security

- Model identity verified via SHA-256 digest
- Signed execution plans prevent tampering
- Worker-side policy enforcement (ADR-006)
- Model allowlist per worker

### Access Control

- Role-based access control (admin/user)
- API key authentication for programmatic access
- Session-based authentication for web UI
- Rate limiting per user and per project

### Network Security

- All inter-service communication over internal Docker network
- No direct exposure of C++ runtime to internet
- Gateway is the only public-facing control plane endpoint

---

## Monitoring & Observability

### Health Checks

| Endpoint | Service | Description |
|----------|---------|-------------|
| `GET /api/tags` | Gateway | Returns available models |
| `GET /api/gateway/heartbeat` | Gateway | Gateway health status |
| `GET /api/health` | Web Frontend | Frontend health status |

### Metrics

The following metrics are available through the API:

- **Peer metrics**: Online status, VRAM usage, CPU load, temperature, active jobs
- **Cluster metrics**: Total VRAM, total RAM, throughput, online peers
- **Job metrics**: Status, duration, tokens generated, clusters used
- **Usage metrics**: Per-user and per-project token/request counts

### Logging

All services output structured logs to stdout. Configure your log aggregator (ELK, Loki, etc.) to collect from Docker containers.

---

## Scaling

### Horizontal Scaling

- **Gateway**: Run multiple gateway instances behind a load balancer
- **Workers**: Add more peer nodes to increase capacity
- **Frontend**: Scale Next.js instances behind a load balancer

### Cluster Management

Use the admin dashboard to:
- Create clusters for different hardware tiers
- Set minimum VRAM/RAM requirements per cluster
- Set max peers per cluster
- Configure routing strategy (least_loaded_vram, lowest_latency, round_robin)
- Rebalance peers across clusters

### Rate Limiting

Rate limits are configured per user:
- Default: 60 requests per minute
- Admins: 10,000 requests per minute
- Configurable per project

---

## Troubleshooting

### Common Issues

#### Gateway won't start

```
docker-compose logs p2p-gateway
```

Common causes:
- Ollama not running
- PostgreSQL not ready
- Invalid configuration

#### Web frontend can't connect to gateway

Check:
- `GATEWAY_URL` in `.env` matches gateway address
- Gateway is reachable from frontend container
- Firewall rules allow traffic

#### Workers not showing up

Check:
- Peer heartbeat is being sent
- Worker is enrolled via `/api/peers`
- Peer status is "online"

#### Inference failures

Check:
- Model is loaded on at least one peer
- Peer has sufficient VRAM/RAM
- Cluster assignment is correct
- Gateway can reach peers

### Logs

```bash
# All services
docker-compose logs

# Specific service
docker-compose logs p2p-gateway
docker-compose logs p2p-web
docker-compose logs p2p-runtime

# Follow logs
docker-compose logs -f
```

---

## API Reference

### Authentication

```
POST /api/auth?action=login    - Login
POST /api/auth?action=register - Register
DELETE /api/auth/logout        - Logout
```

### Models

```
GET    /api/models          - List models
POST   /api/models          - Create model (admin)
PATCH  /api/models/:id      - Update model (admin)
DELETE /api/models/:id      - Delete model (admin)
```

### Peers

```
GET    /api/peers          - List peers
POST   /api/peers          - Enroll peer
PATCH  /api/peers/:id      - Update peer
DELETE /api/peers/:id      - Delete peer
```

### Clusters

```
GET    /api/clusters          - List clusters
POST   /api/clusters          - Create cluster
PATCH  /api/clusters/:id      - Update cluster
DELETE /api/clusters/:id      - Delete cluster
POST   /api/clusters/rebalance  - Rebalance peers
```

### Chat (Inference)

```
POST /api/chat          - Send inference request (SSE streaming)
```

### Usage & Rate Limiting

```
GET    /api/usage                    - Get usage stats
POST   /api/usage                    - Record usage
POST   /api/usage/check              - Check usage limits
POST   /api/rate-limit               - Check rate limit
```

### Projects

```
GET    /api/projects          - List projects
POST   /api/projects          - Create project
PATCH  /api/projects/:id      - Update project
DELETE /api/projects/:id      - Delete project
PUT    /api/projects          - Add member to project
DELETE /api/projects?projectId=&userId=  - Remove member from project
```

### Supply Compute

```
GET    /api/supply?userId=     - Get supply info
POST   /api/supply             - Enroll as compute supplier
```

### Admin

```
GET    /api/admin?userId=     - Get admin stats
POST   /api/admin?action=     - Admin actions (set_role, set_limits, block, unblock)
```

---

## License

Open source. See individual project files for license information.

---

## Support

For issues and feature requests, please open an issue on the project repository.
