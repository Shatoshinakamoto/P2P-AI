# P2P Network GPU — Workspace

**P2P collection of GPU and CPU workloads for artificial intelligence.**

Build a secure, open-source distributed AI inference network in which one model can eventually execute across multiple physical GPUs. Workers supply GPU/CPU power; a verified gateway peer coordinates distribution; end users access the network through an Ollama-compatible API.

```
┌─────────────────┐     HTTP/JSON      ┌──────────────────┐
│   End User      │ ─────────────────> │   Gateway Peer   │
│  (Ollama API    │   (Ollama-compat)  │   (sole verified │
│   compatible)   │                    │   HTTPS peer)    │
└─────────────────┘                    └────────┬─────────┘
                                               │ gRPC+mTLS
                                               ▼
                                   ┌──────────────────┐
                                   │   Worker Peers   │
                                   │  (GPU + CPU)     │
                                   │  supply power    │
                                   └────────┬─────────┘
                                            │ direct data
                                            │ channel (no gateway)
                                            ▼
                                   ┌──────────────────┐
                                   │  Pipeline Stages │
                                   │  (model layers   │
                                   │   across GPUs)   │
                                   └──────────────────┘
                                            │
                                            ▼
                                   ┌──────────────────┐
                                   │   PostgreSQL     │
                                   │   (Metadata DB)  │
                                   │   Port 5432      │
                                   └──────────────────┘
```

## Repository Structure

```
Default Project/
├── AI_INSTRUCTIONS.md          # Shared engineering rules (read first)
├── CLAUDE.md                   # Secure development standards
├── STATUS.md                   # Current status & handoff log
├── BUILD.md                    # Build, test, run instructions
├── CONTRIBUTING.md             # Contributing guide
├── DEPLOYMENT.md               # Production deployment guide
├── docs/                       # Workspace-level documentation
│   ├── README.md               # Documentation index
│   ├── api-reference.md        # Detailed API reference
│   ├── network-api.md          # Network API quick reference
│   ├── commands.md             # CLI command reference
│   ├── tutorials.md            # Step-by-step tutorials
│   ├── architecture.md         # Full architecture overview
│   ├── SECURITY.md             # Security policy & vulnerability reporting
│   └── features/               # Feature-specific documentation
├── distributed-ai-model-network/   # Project A — C++20 data plane / runtime
│   ├── BUILD.md                # Project A build instructions
│   ├── Dockerfile              # Production Docker build
│   ├── Makefile                # Build/test/smoke targets
│   ├── protocol/protocol-v0.1.md   # Data-plane protocol v0.1
│   ├── docs/                   # PROJECT_MEMORY, DECISIONS, ROADMAP, TODO, CHANGELOG, SECURITY-LOG, TEST_RESULTS, features/
│   │   ├── THREAT-MODEL.md     # Threat model documentation
│   │   └── features/
│   ├── runtime/                # C++20 source (header-only)
│   │   ├── include/p2pgpu/*.hpp    # Framing, activation, execution plan, TCP channel, GGUF, llama adapter, signatures, mTLS transport
│   │   ├── src/*.cpp               # GGUF parser, llama adapter, TCP channel, cluster planner, compression, prompt verifier, Ed25519, mTLS transport
│   │   └── tests/test_runtime.cpp  # 100+ check test suite
│   └── runtime/include/p2pgpu/
│       ├── gguf.hpp                  # GGUF parser declarations
│       ├── llama_adapter.hpp         # llama adapter declarations
│       ├── tcp_channel.hpp           # TCP channel declarations
│       ├── cluster_planner.hpp       # 3-way cluster + apex cluster planning
│       ├── prompt_verifier.hpp       # prompt vs response verification
│       ├── compression.hpp           # compression layer declarations
│       ├── ed25519_verifier.hpp      # Ed25519 signature verifier declarations
│       └── mtls_transport.hpp        # mTLS transport declarations
├── p2p-ai-model-network/       # Project B — Go control plane / product layer
│   ├── BUILD.md                # Project B build instructions
│   ├── Dockerfile              # Production Docker build
│   ├── protocol/proto/p2p/v1/control.proto   # Control plane Protobuf schema
│   ├── gateway/
│   │   ├── go.mod
│   │   ├── cmd/gateway/main.go     # Gateway server entry point
│   │   ├── internal/scheduler/   # affinity/cap/eviction scheduler
│   │   ├── internal/cluster/     # 3-way cluster + apex scheduler
│   │   ├── internal/compression/ # compression configuration
│   │   └── internal/ollama/      # Ollama-compatible API facade
│   │       ├── types.go            # Chat/Generate/Tags types
│   │       ├── adapter.go          # Adapter interface + MultiAdapter
│   │       ├── local.go            # LocalOllama HTTP adapter
│   │       └── handler.go          # /api/chat, /api/generate, /api/tags
│   ├── worker/
│   │   └── internal/policy/        # Worker policy gate (digest allowlist, model cap)
│   ├── docs/                   # PROJECT_MEMORY, DECISIONS, ROADMAP, TODO, CHANGELOG
│   └── adapters/, cli/, sdk/   # placeholders (README only)
├── web/                        # Next.js 16 frontend
│   ├── package.json            # Node.js dependencies
│   ├── next.config.ts          # Next.js configuration
│   ├── tsconfig.json           # TypeScript configuration
│   ├── tailwind.config.ts      # Tailwind CSS configuration
│   ├── postcss.config.mjs      # PostCSS configuration
│   ├── .env.example            # environment variable template
│   ├── .gitignore              # git ignore rules
│   ├── README.md               # web frontend documentation
│   ├── src/
│   │   ├── app/                # Next.js App Router
│   │   │   ├── layout.tsx      # root layout
│   │   │   ├── page.tsx        # redirect to /dashboard
│   │   │   ├── globals.css     # tailwind CSS imports
│   │   │   ├── app/            # authenticated app routes
│   │   │   │   ├── layout.tsx  # app layout with sidebar
│   │   │   │   ├── dashboard/  # network overview dashboard (user + admin views)
│   │   │   │   ├── chat/       # distributed inference chat with project support
│   │   │   │   ├── clusters/   # cluster management (admin)
│   │   │   │   ├── models/     # model catalog management
│   │   │   │   ├── peers/      # peer node management (admin)
│   │   │   │   └── settings/   # user settings & API key management
│   │   │   └── api/            # API routes
│   │   │       ├── chat/route.ts           # SSE streaming inference with latency/compression
│   │   │       ├── clusters/route.ts      # cluster CRUD
│   │   │       ├── models/route.ts        # model CRUD
│   │   │       ├── peers/route.ts         # peer CRUD
│   │   │       ├── settings/route.ts      # gateway settings
│   │   │       ├── api-keys/route.ts      # API key management
│   │   │       ├── conversations/route.ts # conversation CRUD
│   │   │       ├── messages/route.ts      # message CRUD
│   │   │       ├── usage/route.ts         # usage tracking & limit checking
│   │   │       ├── rate-limit/route.ts    # rate limit checking & recording
│   │   │       ├── projects/route.ts      # project CRUD & membership
│   │   │       ├── supply/route.ts        # supply compute (GPU/CPU contribution)
│   │   │       ├── admin/route.ts         # admin dashboard stats & user management
│   │   │       └── auth/route.ts          # authentication (login, register, logout)
│   │   ├── components/         # React components
│   │   │   ├── sidebar.tsx         # navigation sidebar
│   │   │   ├── ui.tsx              # base UI components
│   │   │   ├── clusters-manager.tsx
│   │   │   ├── peers-manager.tsx
│   │   │   ├── models-manager.tsx
│   │   │   ├── chat-client.tsx     # distributed inference chat with project selection & usage display
│   │   │   └── settings-manager.tsx # user settings & API key management
│   │   ├── lib/                # business logic
│   │   │   ├── types.ts            # TypeScript type definitions (includes ProjectRow, UsageStatsRow, StageLatencies)
│   │   │   ├── scoring.ts          # peer/model scoring & cluster placement
│   │   │   ├── network.ts          # cluster placement, peer telemetry, rebalancing
│   │   │   ├── engine.ts           # distributed inference pipeline (latency, compression, retry, circuit breaker)
│   │   │   ├── inference.ts        # Ollama adapter
│   │   │   ├── queries.ts          # database queries
│   │   │   ├── auth.ts             # authentication helpers
│   │   │   ├── bootstrap.ts        # seed data loading from public CSVs
│   │   │   └── utils.ts            # shared utilities (clamp, newId, randInt, sleep)
│   │   └── db/                   # database layer
│   │       ├── index.ts            # connection & drizzle instance
│   │       └── schema.ts           # database schema (users, apiKeys, peers, clusters, models, peerModels, projects, projectMembers, conversations, messages, jobs, usageStats, rateLimits, settings)
│   └── public/                 # static assets & seed data
│       ├── clusters.csv            # cluster definitions (4-way tier design)
│       ├── gateway_config.csv      # gateway configuration (zstd compression, apex ≥64GB)
│       ├── peers.csv               # peer definitions (8 peers across 4 tiers)
│       └── workload_jobs.csv       # sample workload jobs with compression stats
├── .github/
│   └── workflows/
│       └── ci-cd.yml             # CI/CD pipeline
├── docker-compose.yml            # Full stack deployment
├── DEPLOYMENT.md                 # Production deployment guide
└── test_integration.py           # Integration test suite
```

## Two Projects + Web Frontend

| Project | Language | Purpose | Status |
|---------|----------|---------|--------|
| **distributed-ai-model-network** | C++20 | Data plane / runtime — one model across GPUs via pipeline parallelism | Written, not compiled (no g++ on authoring machine) |
| **p2p-ai-model-network** | Go + Protobuf | Control plane — gateway, worker, Ollama-compatible API | Written, not compiled (no Go toolchain on authoring machine) |
| **web** | TypeScript + Next.js 16 | Frontend — dashboard, chat, cluster/peer/model management, usage tracking | Written, not installed (no npm on authoring machine) |

## Four Products (from original design)

| Project | Purpose | Status |
|---------|---------|--------|
| **Project 1 — Supplier Daemon** | Software for anyone to supply GPU/CPU power to the network | Written (`web/src/app/api/supply/route.ts`) |
| **Project 2 — Gateway Peer** | Central orchestrator that clusters peers dynamically | Written (Ollama API facade + scheduler + cluster manager) |
| **Project 3 — Public API** | End-user Ollama-compatible gateway endpoint | Written (`/api/chat`, `/api/generate`, `/api/tags`) |
| **Project 4 — Ollama Fork** | Forked Ollama with P2PNetworkGPU virtual GPU adapter | Deferred (ADR-014: wrap first, fork only if needed) |

## Key Architectural Decisions (ADRs)

| ADR | Decision |
|-----|----------|
| ADR-001 | Gateway is control plane only — never relays tensor/activation payloads |
| ADR-002 | Pipeline parallelism first (not tensor parallelism) |
| ADR-003 | Backend-neutral runtime |
| ADR-004 | No arbitrary remote execution; typed operations only |
| ADR-005 | Model identity = cryptographic digest (SHA-256), never name |
| ADR-006 | Worker independently enforces authorization and resource policy |
| ADR-007 | Failure recovery = abort + reschedule |
| ADR-008 | Control/data plane separation |
| ADR-009 | Linux + NVIDIA CUDA, 2 machines, 1 GPU each |
| ADR-010 | Existing native backend first |
| ADR-011 | Languages chosen per subsystem |
| ADR-012 | Two projects (C++ runtime + Go control plane) |
| ADR-013 | Fail-closed verification until real crypto wired |
| ADR-014 | Ollama-compatible API facade; fork Ollama only after gap analysis |

## Key Features

### Distributed Inference
- **Pipeline parallelism**: Model layers partitioned across multiple GPUs
- **3-way cluster design**: Standard GPU → Aggregator → Apex Prep → Apex (≥64GB VRAM)
- **Direct worker-to-worker activation transfer**: Gateway never relays tensors (ADR-001)
- **Pipeline state machine**: Created → Authorized → Loading → Ready → Running → Completed

### Ollama Compatibility
- `/api/chat` — Chat completion with SSE streaming
- `/api/generate` — Text generation
- `/api/tags` — Model catalog
- Standard Ollama request/response format

### Security
- **Ed25519 signatures**: Signed execution plans with libsodium
- **mTLS transport**: Authenticated encrypted worker-to-worker communication
- **Digest-based model identity**: SHA-256, never human-readable names
- **Worker-side policy enforcement**: Workers validate all plans independently
- **No arbitrary remote execution**: Typed operations only
- **Replay protection**: Bounded replay cache with nonces and expiry

### User Management
- **Authentication**: Login/register with session cookies
- **Role-based access**: Admin vs regular user
- **API keys**: Programmatic access with key management
- **Usage tracking**: Per-user and per-project token/request counts
- **Rate limiting**: Per-user rate limits with circuit breaker
- **Usage caps**: Configurable monthly token/request limits per project

### Project Management
- **Create projects**: Group conversations and models
- **Project membership**: Add/remove users with roles (owner, admin, member, viewer)
- **Project limits**: Configurable token and request limits per project
- **Project-based chat**: Associate conversations with projects

### Peer Management
- **Peer enrollment**: Contribute GPU/CPU resources to the network
- **Model loading**: Load models on peers (max 2 per peer)
- **Cluster assignment**: Automatic hardware-based clustering
- **Health monitoring**: Heartbeat, temperature, load tracking

### Frontend Features
- **Dashboard**: Network overview with peer health, cluster capacity, recent jobs
- **Chat**: Distributed inference with SSE streaming, progress tracking, ETA
- **Clusters**: Admin view for cluster management and rebalancing
- **Models**: Model catalog with hardware compatibility
- **Peers**: Peer enrollment, model assignment, health monitoring
- **Settings**: User settings, API key management

---

## Quick Start

### 1. Build Project A (C++ Runtime)

```bash
cd distributed-ai-model-network
make test smoke
```

### 2. Build Project B (Go Gateway)

```bash
cd p2p-ai-model-network/gateway
go build -o gateway ./cmd/gateway
```

### 3. Run the Web Frontend

```bash
cd web
npm install
cp .env.example .env
# Configure DATABASE_URL and OLLAMA_URL in .env
npm run dev
# Open http://localhost:3000
```

### 4. Send an Inference Request

```bash
curl -X POST http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{"model":"llama3.1:8b","messages":[{"role":"user","content":"Hello!"}],"stream":false}'
```

### 5. Deploy with Docker Compose

```bash
docker-compose up -d
# Open http://localhost:3000
```

---

## Documentation

| Document | Location |
|----------|----------|
| Build instructions | `BUILD.md` |
| Contributing guide | `CONTRIBUTING.md` |
| Security policy | `docs/SECURITY.md` |
| Threat model | `distributed-ai-model-network/docs/THREAT-MODEL.md` |
| Architecture overview | `docs/architecture.md` |
| API reference | `docs/api-reference.md` |
| Network API calls | `docs/network-api.md` |
| CLI commands | `docs/commands.md` |
| Deployment guide | `DEPLOYMENT.md` |
| Tutorials | `docs/tutorials.md` |
| Documentation index | `docs/README.md` |
| Web frontend README | `web/README.md` |

## Handoff Order (for AI agents and new contributors)

1. `AI_INSTRUCTIONS.md`
2. `PROJECT_MEMORY.md` (both projects)
3. `DECISIONS.md` (both projects)
4. `ROADMAP.md` (both projects)
5. `TODO.md` (both projects)
6. `STATUS.md`
7. Relevant protocol/runtime source and tests

## License

Open source. See individual project files for license information.
