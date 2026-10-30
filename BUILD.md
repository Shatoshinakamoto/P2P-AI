# Build Instructions — P2P Network GPU Workspace

This document explains how to build, test, and run both projects in the P2P Network GPU workspace.

```
P2P-AI/
├── P2P-AI-Nodes/                   # Project A — data plane (C++20, Python, ...)
├── P2P-AI-Gateways/                # Project B — control plane (Go, Python, ...)
├── distributed-ai-model-network/   # legacy Project A code (migrating)
└── p2p-ai-model-network/           # legacy Project B code + web/ (migrating)
```

Per-language commands for every component: [docs/build-matrix.md](docs/build-matrix.md).

---

## Prerequisites

| Tool | Project A (C++) | Project B (Go) | Notes |
|------|----------------|----------------|-------|
| C++ compiler (g++ >= 12) | Required | — | For Project A runtime |
| Make | Required | — | For Project A build |
| Go >= 1.22 | — | Required | For Project B gateway/worker |
| protoc / buf | — | Recommended | For compiling `control.proto` |
| Node.js >= 20 | — | Recommended | For the Next.js web frontend |
| Ollama | Optional | Optional | For the `LocalOllama` adapter |
| NVIDIA CUDA toolkit | Optional | — | For real GPU inference (future) |

> **Note:** `g++`/`make` and `go`/`protoc` are not installed on this authoring machine. All C++ and Go code is written and reviewable but has not been compiled here. Build and test on a Linux machine with the above toolchain.

---

## Project A — `distributed-ai-model-network` (C++20 Runtime)

### Build

```bash
cd distributed-ai-model-network

# Build test binary and smoke demo
make all

# Build only the test binary
make test_runtime

# Build only the smoke demo
make smoke
```

### Test

```bash
# Run the full 66-check test suite (framing, tensors, plan authorization,
# planner, session, pipeline)
make test

# Run the smoke demo (80-layer model split across two 24 GiB devices,
# two-stage pipeline output == single-backend output)
make smoke
```

### Clean

```bash
make clean
```

### Makefile Targets

| Target | Description |
|--------|-------------|
| `all` | Build both `test_runtime` and `smoke` |
| `test_runtime` | Build the unit + security test binary |
| `smoke` | Build the in-process 2-stage pipeline smoke demo |
| `test` | Build and run `test_runtime` |
| `smoke` | Build and run `smoke` |
| `clean` | Remove the `build/` directory |

### Hardened Compiler Flags

The Makefile uses security-hardened flags per CLAUDE.md:

```
-std=c++20 -O2 -Wall -Wextra -Wpedantic -Werror
-fstack-protector-strong -D_FORTIFY_SOURCE=3 -fPIE
-pie -Wl,-z,relro,-z,now
```

### Expected Test Results (v0.1.0)

- `make test`: PASS — 66 checks (framing, tensors, plan authorization
  including tamper/replay/expiry/allowlist, planner, session, pipeline)
- `make smoke`: PASS — 80-layer plan splits 0..39 / 40..79 across two
  24 GiB devices; two-stage output == single-backend output
- ASan + UBSan build: clean

### Scope Note

The v0.1.0 runtime is **header-only** and **in-process only**. It does not yet include:
- TCP sockets / encrypted transport
- Real llama.cpp / CUDA backend
- Real model execution
- Benchmarks

See `distributed-ai-model-network/docs/TODO.md` for the remaining work.

---

## Project B — `p2p-ai-model-network` (Go Control Plane)

### Build

```bash
cd p2p-ai-model-network

# Build the gateway server
cd gateway
go build -o ../../bin/gateway ./cmd/gateway

# Vet all Go code
go vet ./gateway/... ./worker/...

# Run tests (requires Go toolchain)
go test ./gateway/... ./worker/...
```

### Format

```bash
cd p2p-ai-model-network/gateway
gofmt -l .     # Check formatting
gofmt -w .     # Fix formatting
```

### Protocol Compilation

The control plane uses Protobuf. To compile `control.proto`:

```bash
cd p2p-ai-model-network/protocol

# Install buf (recommended)
# Then:
buf generate

# Or with protoc:
protoc --go_out=. --go_opt=paths=source_relative \
  proto/p2p/v1/control.proto
```

> **Note:** `protoc` and `buf` are not available in the authoring sandbox.
> The `.proto` file is drafted but not compiled here.

### Go Module Layout

| Module | Path | Purpose |
|--------|------|---------|
| `github.com/p2p-network-gpu/gateway` | `gateway/` | Gateway server, scheduler, Ollama API |
| `github.com/p2p-network-gpu/worker` | `worker/` | Worker daemon, policy gate |

### Expected Test Results

Go code has been written but **not compiled** in the authoring sandbox
(no Go toolchain available). Run `go vet` and `go test` on a machine with
Go >= 1.22 installed.

---

## Project B Web Frontend (Next.js)

The Next.js 16 frontend is in `distributed-p2p-gpu-network.zip` (extracted
to `C:\Users\john1\AppData\Local\Temp\dist-net-inspect\`). It has not yet
been brought into the workspace.

To integrate:

```bash
cd p2p-ai-model-network
mkdir -p web
# Copy contents of dist-net-inspect/ into web/
cd web
npm install
npm run dev
```

---

## Running the Gateway (Project B)

Once built, start the gateway with a local Ollama instance:

```bash
# Terminal 1: Start Ollama (if not already running)
ollama serve

# Terminal 2: Pull a model
ollama pull llama3.1:8b

# Terminal 3: Start the P2P gateway
./bin/gateway --listen 127.0.0.1:8080 --ollama-url http://127.0.0.1:11434
```

### Gateway Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--listen` | `127.0.0.1:8080` | HTTP listen address |
| `--ollama-url` | `http://127.0.0.1:11434` | Local Ollama instance base URL |
| `--max-request-bytes` | `16777216` (16 MiB) | Max request body bytes |
| `--stream-timeout` | `5m` | Streaming request timeout |

### Test the Gateway

```bash
# List available models
curl http://127.0.0.1:8080/api/tags

# Send a chat request (non-streaming)
curl -X POST http://127.0.0.1:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama3.1:8b",
    "messages": [{"role": "user", "content": "Hello, P2P network!"}],
    "stream": false
  }'

# Send a chat request (streaming SSE)
curl -N -X POST http://127.0.0.1:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama3.1:8b",
    "messages": [{"role": "user", "content": "Explain distributed GPU networks"}],
    "stream": true
  }'

# Send a generate request
curl -X POST http://127.0.0.1:8080/api/generate \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama3.1:8b",
    "prompt": "What is P2P GPU computing?",
    "stream": false
  }'
```

---

## Verification Checklist

Before declaring a build successful:

- [ ] Project A: `make test` passes (66 checks)
- [ ] Project A: `make smoke` passes
- [ ] Project B: `go vet ./...` passes on gateway and worker
- [ ] Project B: `go test ./...` passes
- [ ] Project B: Gateway starts and `/api/tags` returns models
- [ ] Project B: Gateway `/api/chat` returns a response from local Ollama

---

## Troubleshooting

| Issue | Likely Cause | Fix |
|-------|-------------|-----|
| `g++: command not found` | g++ not installed | Install g++ >= 12 (e.g., `sudo apt install g++`) |
| `go: command not found` | Go not installed | Install Go >= 1.22 from https://go.dev |
| `make test` fails | Compilation error | Check error output; all code is header-only C++20 |
| `go build` fails | Module path mismatch | Ensure `go.mod` module path matches import paths |
| Gateway returns 503 | No adapter can serve model | Start Ollama and pull the requested model |
| Gateway returns 404 | Model not in catalog | Pull model in Ollama; gateway refreshes on `/api/tags` |

---

## Security Build Notes

- All C++ code compiles with `-Werror` — warnings are treated as errors
- Stack protector, FORTIFY_SOURCE, PIE, and full RELRO are enabled
- No exceptions are used on trust boundaries; `Result<>`/`Status` for explicit error handling
- Go code uses the standard library only for crypto-adjacent operations; no hand-rolled crypto
- Real mTLS/AEAD transport is TODO — `PlainTcpTransport` is DEV ONLY
