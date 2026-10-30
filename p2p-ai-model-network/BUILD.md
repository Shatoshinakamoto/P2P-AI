# Build Instructions — Project B (p2p-ai-model-network)

**Languages:** Go (gateway, worker, CLI), Protobuf (protocol), TypeScript (web)
**Build system:** Go modules + `go build`
**Target:** Linux, macOS, Windows (Go cross-compilation)

---

## Prerequisites

| Tool | Version | Purpose |
|------|---------|---------|
| Go | >= 1.22 | Compiler, test runner |
| protoc / buf | Recommended | Compile `control.proto` |
| Node.js | >= 20 | Web frontend (optional) |
| npm | >= 10 | Web frontend packages (optional) |

> **Note:** `go`/`protoc` are not installed on this authoring machine. All Go code is
> written and reviewable but has not been compiled here.

---

## Build

```bash
cd p2p-ai-model-network

# Build the gateway server
cd gateway
go build -o ../../bin/gateway ./cmd/gateway

# Build the worker daemon (when implemented)
cd ../worker
go build -o ../../bin/worker ./cmd/worker

# Vet all Go code
go vet ./gateway/... ./worker/...

# Format all Go code
gofmt -l .     # Check
gofmt -w .     # Fix
```

### Build Artifacts

| Binary | Path | Purpose |
|--------|------|---------|
| `gateway` | `bin/gateway` | Gateway server (Ollama-compatible API) |
| `worker` | `bin/worker` | Worker daemon (planned) |

---

## Test

```bash
cd p2p-ai-model-network

# Run all tests
go test ./gateway/... ./worker/...

# Run with verbose output
go test -v ./gateway/internal/ollama/...

# Run tests with race detector
go test -race ./gateway/... ./worker/...
```

### Test Coverage

| Package | Tests | Status |
|---------|-------|--------|
| `gateway/internal/ollama` | `handler_test.go` | Written, not compiled |
| `gateway/internal/scheduler` | `scheduler_test.go` | Written, not compiled |
| `worker/internal/policy` | `policy_test.go` | Written, not compiled |

---

## Protocol Compilation

The control plane uses Protobuf. To compile `control.proto`:

```bash
cd p2p-ai-model-network/protocol

# Using buf (recommended)
buf generate

# Using protoc directly
protoc --go_out=. --go_opt=paths=source_relative \
  proto/p2p/v1/control.proto
```

This generates Go code under `gen/p2p/v1/`.

> **Note:** `protoc` and `buf` are not available in the authoring sandbox.
> The `.proto` file is drafted but not compiled here.

---

## Go Module Layout

| Module | go.mod Path | Purpose |
|--------|-------------|---------|
| `github.com/p2p-network-gpu/gateway` | `gateway/go.mod` | Gateway server, scheduler, Ollama API |
| `github.com/p2p-network-gpu/worker` | `worker/go.mod` | Worker daemon, policy gate |

### Import Path Example

```go
import "github.com/p2p-network-gpu/gateway/internal/ollama"
```

---

## Web Frontend (Next.js 16)

The frontend is in `distributed-p2p-gpu-network.zip` (extracted to temp).
It has not yet been brought into the workspace.

```bash
cd p2p-ai-model-network
mkdir -p web
# Copy contents from dist-net-inspect/ into web/
cd web
npm install
npm run dev      # Start dev server on http://localhost:3000
npm run build    # Production build
npm run lint     # ESLint
npm run typecheck # TypeScript check
```

---

## Running the Gateway

```bash
# Terminal 1: Start Ollama
ollama serve

# Terminal 2: Pull a model
ollama pull llama3.1:8b

# Terminal 3: Start the gateway
./bin/gateway --listen 127.0.0.1:8080 --ollama-url http://127.0.0.1:11434
```

### Gateway Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--listen` | `127.0.0.1:8080` | HTTP listen address |
| `--ollama-url` | `http://127.0.0.1:11434` | Local Ollama base URL |
| `--max-request-bytes` | `16777216` | Max request body (16 MiB) |
| `--stream-timeout` | `5m` | Streaming timeout |

### Test Endpoints

```bash
# List models
curl http://localhost:8080/api/tags

# Chat (non-streaming)
curl -X POST http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{"model":"llama3.1:8b","messages":[{"role":"user","content":"Hi"}],"stream":false}'

# Chat (streaming SSE)
curl -N -X POST http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{"model":"llama3.1:8b","messages":[{"role":"user","content":"Hi"}],"stream":true}'
```

---

## Adding a New Go Package

1. Create the directory under `gateway/internal/` or `worker/internal/`
2. Add `package <name>` at the top of each `.go` file
3. Add `_test.go` files for unit tests
4. Run `go vet ./...` and `go test ./...`

---

## Troubleshooting

| Issue | Cause | Fix |
|-------|-------|-----|
| `go: command not found` | Go not installed | Install from https://go.dev |
| `go build` fails | Module path mismatch | Verify `go.mod` module matches imports |
| `go test` fails | Test compilation error | Check error output; fix imports/types |
| Gateway returns 503 | No adapter serves model | Start Ollama; pull the requested model |
| Gateway returns 404 | Model not in catalog | Pull model in Ollama; call `/api/tags` to refresh |
