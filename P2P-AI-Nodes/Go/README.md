# P2P-AI-Nodes — Go Getting Started Guide

Welcome to the Go implementation of P2P-AI-Nodes (Project A)! Go is used for parts of the control plane and worker logic that benefit from Go's concurrency model and simplicity.

## What Is Project A in Go?

The Go version of Project A handles control plane logic for workers — things like reporting capabilities to the gateway, receiving signed execution plans, and managing local model state.

## Folder Structure

```
P2P-AI-Nodes/Go/
├── src/              # Go source files
├── include/          # Interface definitions
└── docs/             # Documentation
```

## Prerequisites

- Go 1.22 or later

## Build Instructions

```bash
cd P2P-AI-Nodes/Go

# Build
go build ./...

# Run tests
go test ./...

# Vet (check for issues)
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

## What to Implement

The Go worker package needs:
1. **Worker registration**: Register with the gateway
2. **Capability reporting**: Report GPU/CPU capabilities
3. **Signed plan verification**: Verify signed execution plans from gateway
4. **Model management**: Load/unload models on the worker
5. **Job execution**: Execute inference jobs assigned by the gateway

## Security Notes

- All crypto uses Go's standard library (crypto/ed25519, crypto/tls)
- Never hard-code keys or secrets
- All input is validated before processing
