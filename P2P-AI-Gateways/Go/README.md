# P2P-AI-Gateways — Go Getting Started Guide

Welcome to the Go implementation of P2P-AI-Gateways (Project B)! Go is used for the gateway control plane — the coordinator that decides which workers run which jobs.

## What Is Project B?

Project B is the **control plane** — it makes decisions about scheduling, authentication, and job distribution. Workers connect to the gateway to receive work, and clients connect to the gateway to send inference requests.

Think of it like the brain of the network — it decides what work goes where.

## Folder Structure

```
P2P-AI-Gateways/Go/
├── cmd/gateway/      # Gateway server entry point
├── internal/         # Internal packages
│   ├── scheduler/    # Capability-based placement scheduler
│   ├── cluster/      # 3-way cluster + apex scheduler
│   ├── compression/  # Compression configuration
│   └── ollama/       # Ollama-compatible API facade
├── protocol/         # Protobuf control protocol
└── docs/             # Documentation
```

## Prerequisites

- Go 1.22 or later

## Build Instructions

```bash
cd P2P-AI-Gateways/Go

# Build gateway
go build -o gateway ./cmd/gateway/

# Run tests
go test ./...

# Vet
go vet ./...
```

### Install Go

Download from https://go.dev/dl/ or use your package manager:
```bash
# Ubuntu/Debian
sudo apt-get install golang-go

# macOS
brew install go
```

## What Each Package Does

| Package | Purpose | Skill Level |
|---------|---------|-------------|
| `cmd/gateway` | Gateway server entry point | Beginner |
| `internal/scheduler` | Capability-based job placement scheduler | Intermediate |
| `internal/cluster` | 3-way cluster + apex cluster routing | Intermediate |
| `internal/compression` | Compression configuration (zstd/lz4/toon) | Intermediate |
| `internal/ollama` | Ollama-compatible API facade | Intermediate |
| `protocol/` | Protobuf control protocol definitions | Advanced |

## What to Implement

The Go gateway needs:
1. **Worker enrollment**: Authenticate and enroll worker peers
2. **Capability reporting**: Accept worker capability reports
3. **Signed plans**: Issue signed execution plans to workers
4. **Session management**: Track active inference sessions
5. **Ollama API**: Expose Ollama-compatible HTTP endpoints
6. **Cluster management**: Group workers into clusters by hardware

## Security Notes

- All crypto uses Go's standard library (crypto/ed25519, crypto/tls)
- Never hard-code keys or secrets
- All input is validated before processing
