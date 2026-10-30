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
├── .github/
│   └── workflows/
│       └── ci-cd.yml             # CI/CD pipeline
├── AI_INSTRUCTIONS.md            # Shared engineering rules (read first)
├── BUILD.md                      # Build, test, run instructions
├── CLAUDE.md                     # Secure development standards
├── CONTRIBUTING.md               # Contributing guide
├── DEPLOYMENT.md                 # Production deployment guide
├── docker-compose.yml            # Full stack deployment
├── FINAL_SUMMARY.md              # Complete project summary
├── NEXT_TODO.md                  # Next TODO list
├── README.md                     # This file
├── setup-p2p-network.sh          # Setup script
├── STATUS.md                     # Current status & handoff log
├── test_integration.py           # Integration test suite
├── docs/                         # Workspace-level documentation
│   ├── README.md                 # Documentation index
│   ├── api-reference.md          # Detailed API reference
│   ├── API_SPECIFICATION.md      # API specification
│   ├── architecture.md           # Full architecture overview
│   ├── BEGINNERS_GUIDE.md        # Beginner's guide
│   ├── commands.md               # CLI command reference
│   ├── DISTRIBUTED_MODEL_GUIDE.md # Distributed model execution guide
│   ├── FRONTEND_ARCHITECTURE.md  # Frontend architecture
│   ├── network-api.md            # Network API quick reference
│   ├── SECURITY.md               # Security policy & vulnerability reporting
│   ├── tutorials.md              # Step-by-step tutorials
│   └── features/                 # Feature-specific documentation
├── P2P-AI-Nodes/                 # Project A — Data plane / runtime (C++20, Python, …)
│   ├── README.md                 # Getting started guide
│   ├── CPP/                      # C++20 implementation (primary)
│   │   ├── README.md
│   │   ├── .env.example
│   │   ├── docs/                 # C++ documentation
│   │   ├── include/              # C++ headers
│   │   ├── protocol/             # Protocol definitions
│   │   ├── src/                  # C++ source files
│   │   └── tests/                # C++ tests
│   ├── Python/                   # Python implementation (worker + GUI)
│   │   ├── README.md             # Python getting started guide
│   │   ├── requirements.txt      # Python dependencies
│   │   ├── src/
│   │   │   ├── worker.py         # Worker daemon main loop
│   │   │   ├── pipeline_stage.py # Pipeline stage execution logic
│   │   │   ├── model_loader.py   # Model loading (GGUF, ONNX, GGML)
│   │   │   ├── transport.py      # Worker-to-worker data channel (mTLS)
│   │   │   └── pipeline_planner.py # Pipeline stage partitioning logic
│   │   ├── gui/
│   │   │   └── worker_gui.py     # Worker GUI application (Tkinter)
│   │   ├── tests/                # Python tests
│   │   └── docs/                 # Python documentation
│   ├── Go/                       # Go language folder (planned)
│   ├── Rust/                     # Rust language folder (planned)
│   └── TypeScript/               # TypeScript language folder (planned)
├── P2P-AI-Gateways/              # Project B — Control plane / product layer (Go, Python, …)
│   ├── README.md                 # Getting started guide
│   ├── Go/                       # Go implementation (primary)
│   │   ├── README.md
│   │   ├── cmd/
│   │   │   ├── gateway/main.go   # Gateway server entry point
│   │   │   └── worker/main.go    # Worker entry point
│   │   ├── internal/             # Internal packages (scheduler, cluster, compression, ollama)
│   │   ├── protocol/             # Protocol definitions
│   │   └── src/                  # Go source
│   ├── Python/                   # Python implementation (gateway + admin dashboard)
│   │   ├── README.md             # Python getting started guide
│   │   ├── requirements.txt      # Python dependencies
│   │   ├── src/
│   │   │   └── gateway.py        # Gateway server main loop
│   │   ├── gui/
│   │   │   └── admin_dashboard.py # Admin dashboard GUI (Tkinter)
│   │   ├── tests/                # Python tests
│   │   └── docs/                 # Python documentation
│   ├── Rust/                     # Rust language folder (planned)
│   └── TypeScript/               # TypeScript language folder (planned)
├── distributed-ai-model-network/ # Legacy — Project A (C++20 data plane)
│   ├── BUILD.md
│   ├── Dockerfile
│   ├── Makefile
│   ├── README.md
│   ├── docs/
│   ├── protocol/
│   └── runtime/
└── p2p-ai-model-network/         # Legacy — Project B (Go control plane)
    ├── BUILD.md
    ├── README.md
    ├── adapters/
    ├── cli/
    ├── database/
    ├── docs/
    ├── gateway/
    ├── protocol/
    ├── sdk/
    ├── web/
    └── worker/
```

## Two Projects + Web Frontend

| Project | Language | Purpose | Status |
|---------|----------|---------|--------|
| **P2P-AI-Nodes** | C++20, Python, TypeScript, Rust (planned) | Data plane / runtime — one model across GPUs via pipeline parallelism | Written, not compiled (no g++ on authoring machine) |
| **P2P-AI-Gateways** | Go, Python, TypeScript, Rust (planned) | Control plane — gateway, worker, Ollama-compatible API | Written, not compiled (no Go toolchain on authoring machine) |
| **web** | TypeScript + Next.js 16 | Frontend — dashboard, chat, cluster/peer/model management, usage tracking | Written, not installed (no npm on authoring machine) |

## Four Projects (from original design)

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
- **`/api/chat`** — Chat completion with SSE streaming
- **`/api/generate`** — Text generation
- **`/api/tags`** — Model catalog
- Standard Ollama request/response format

### Security
- **Ed25519 signatures**: Signed execution plans with libsodium
- **mTLS transport**: Authenticated encrypted worker-to-worker communication
- **Cryptographic model identity**: SHA-256 digest, not name
- **Worker-side policy enforcement**: Workers independently enforce policy
- **No arbitrary remote execution**: Typed operations only

---

## 🚀 Quick Start

### Prerequisites

- **C++20**: g++ ≥ 12, make ≥ 4.0
- **Go**: Go 1.22+
- **Python**: Python 3.10+, pip
- **TypeScript**: Node.js 20+, npm
- **Docker**: Docker Desktop or Docker Engine + Docker Compose
- **Database**: PostgreSQL 15+

### Quick Start Options

#### Option A: Full Stack with Docker Compose (Recommended)
```bash
cd C:\Users\john1\OneDrive\Documents\Default Project
docker-compose up -d
# Open http://localhost:3000 in your browser
```

### 2. Individual Project Setup

#### Project A — P2P-AI-Nodes (C++20 Data Plane)

```bash
cd P2P-AI-Nodes/CPP
make test smoke
```

#### Python Worker (Project A)

```bash
cd P2P-AI-Nodes/Python/src
pip install -r requirements.txt
python worker.py --node-name my-gpu-node --gateway http://localhost:8080 --tls-pin SHA256:xx:xx:xx --compute-mode gpu --vram-gb 24
```

#### Project B — P2P-AI-Gateways (Go Control Plane)

```bash
cd P2P-AI-Gateways/Go
go build ./cmd/gateway/
```

#### Python Gateway (Project B)

```bash
cd P2P-AI-Gateways/Python/src
pip install -r requirements.txt
python gateway.py --listen 0.0.0.0:8080 --ollama-url http://localhost:11434
```

#### Web Frontend (TypeScript + Next.js 16)

```bash
cd web
npm install
cp .env.example .env
# Configure DATABASE_URL and OLLAMA_URL in .env
npm run dev
# Open http://localhost:3000
```

---

## What's Included in Each Language

### Project A — P2P-AI-Nodes
| Language | Status | Files |
|----------|--------|-------|
| **C++20** | ✅ Primary | `CPP/src/*.cpp`, `CPP/include/p2pgpu/*.hpp` |
| **Python** | ✅ Written | `Python/src/worker.py`, `Python/gui/worker_gui.py` |
| **Go** | ⬜ Planned | — |
| **TypeScript** | ✅ Planned | `TypeScript/src/` |
| **Rust** | ✅ Planned | — |

### Project B — P2P-AI-Gateways
| Language | Status | Files |
|----------|--------|-------|
| **Go** | ✅ Primary | `Go/cmd/gateway/main.go`, `Go/internal/scheduler/` |
| **Python** | ✅ Written | `Python/src/gateway.py`, `Python/gui/admin_dashboard.py` |
| **TypeScript** | ✅ Planned | `TypeScript/src/` |
| **Rust** | ✅ Planned | — |

### Web Frontend
| Language | Status | Files |
|----------|--------|-------|
| **TypeScript + Next.js 16** | ✅ Primary | `web/src/app/`, `web/src/components/`, `web/src/lib/` |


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
