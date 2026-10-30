# P2P-AI-Gateways — Go Control Plane / Product Layer

A Python implementation of the P2P-AI-Gateways gateway server that coordinates workers,
schedules jobs, and exposes an Ollama-compatible API.

## Overview

The gateway is the central coordinator of the P2P Network GPU network. It:
- Authenticates and enrolls worker peers
- Receives capability reports from workers
- Issues signed execution plans to workers
- Maintains model catalog and availability
- Routes inference requests to appropriate workers
- Tracks usage and enforces rate limits
- Exposes Ollama-compatible HTTP API

## Folder Structure

```
P2P-AI-Gateways/
├── Go/                    # Go language folder (primary implementation)
│   ├── cmd/
│   │   └── gateway/main.go     # Gateway server entry point
│   │   ├── internal/
│   │   │   ├── scheduler/   # Capability-based placement scheduler
│   │   │   ├── cluster/     # 3-way cluster + apex cluster routing
│   │   │   └── compression/ # Compression configuration
│   │   ├── internal/ollama/ # Ollama-compatible API facade
│   │   └── protocol/
│   │       └── p2p/v1/control.proto   # Data-plane protocol v0.1
│   ├── README.md
│   ├── worker/
│   │   └── internal/policy/        # Worker policy gate (digest allowlist, model cap)
│   └── docs/                   # PROJECT_MEMORY, DECISIONS, ROADMAP, TODO, CHANGELOG
├── Python/                 # Python language folder (new)
│   ├── src/
│   │   └── gateway.py          # Gateway server main loop
│   ├── gui/
│   │   └── admin_dashboard.py  # Admin dashboard GUI
│   ├── tests/
│   ├── docs/
│   └── README.md           # Python getting started guide
├── TypeScript/               # TypeScript language folder (planned)
│   ├── src/
│   │   ├── lib/
│   │   ├── components/
│   │   └── README.md
│   └── .env.example
```

## Quick Start

### Go Gateway

```bash
cd P2P-AI-Gateways/Go
go build ./cmd/gateway/
```

### Python Gateway

```bash
cd P2P-AI-Gateways/Python/src
pip install -r requirements.txt
python gateway.py --listen 0.0.0.0:8080 --ollama-url http://localhost:11434
```

### Python Admin Dashboard GUI

```bash
cd P2P-AI-Gateways/Python/gui
python admin_dashboard.py
```

## Components Overview

| Component | Purpose | Language |
|-----------|---------|----------|
| `gateway.py` | Gateway server main loop | Python |
| `scheduler.go` | Capability-based placement scheduler | Go |
| `cluster.go` | 3-way cluster + apex cluster routing | Go |
| `compression.go` | Compression configuration (zstd/lz4/toon) | Go |
| `ollama.py` | Ollama-compatible API facade | Python |
| `admin_dashboard.py` | Admin dashboard GUI | Python |
| `worker_gui.py` | Worker GUI application | Python |

## Security Principles

- All cryptography uses Python's `cryptography` library — never roll your own crypto
- mTLS for worker-to-gateway communication
- API key authentication for programmatic access
- Session-based authentication for web UI

## How to Contribute

1. Read `README.md` to understand the architecture
2. Read `P2P-AI-Gateways/Go/README.md` for the Go reference implementation
3. Pick an item from `NEXT_TODO.md`
4. Make changes, test, and submit a pull request
