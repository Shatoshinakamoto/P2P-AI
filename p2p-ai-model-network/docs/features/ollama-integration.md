# Ollama-Compatible API Integration

## Overview

The gateway exposes an Ollama-compatible HTTP API (`/api/chat`, `/api/generate`, `/api/tags`) so any Ollama client can use the P2P Network GPU network as a drop-in endpoint. Requests are routed through the gateway scheduler to worker peers running local Ollama models (or, in a future phase, to Project A's distributed pipeline runtime).

Per **ADR-014**, we do **not** fork Ollama initially. We wrap/integrate via a compatibility layer. A fork is considered only after a written gap analysis proves a required API/extension cannot be implemented at the gateway boundary.

## How it works

```
Client (Ollama-compatible) --> Gateway /api/chat or /api/generate
                                  |
                                  v
                          Handler validates + resolves model
                                  |
                                  v
                          MultiAdapter (tries adapters in order)
                                  |
                          +-------------------------------+
                          |                               |
                  LocalOllama adapter              WorkerAdapter (future)
                  (localhost:11434 HTTP)         (P2P control plane)
                          |                               |
                          v                               v
                  Local Ollama instance            Remote worker inference
                  returns Ollama-compatible        returns via signed plan
                  streaming JSON                   (Project A pipeline)
```

1. Client sends an Ollama-compatible request to the gateway.
2. The handler validates the body (size limits, required fields), resolves the model by tag or digest, and caps execution-mode parameters.
3. `MultiAdapter` selects the first adapter that can serve the model (`CanServe` checks digest allowlist per ADR-005).
4. The adapter runs inference (streaming or single-shot) and returns Ollama-shaped JSON/SSE.
5. The gateway streams tokens back to the client with optional P2P progress metadata (`stage`, `progress`, `eta_seconds`, `stats`).

## Components

| File | Purpose |
|---|---|
| `gateway/internal/ollama/types.go` | Ollama request/response types (`ChatRequest`, `GenerateRequest`, `ChatResponse`, `Stats`, `ModelSpec`, `ExecutionMode`) |
| `gateway/internal/ollama/adapter.go` | `Adapter` interface + `MultiAdapter` (fallback across backends) |
| `gateway/internal/ollama/local.go` | `LocalOllama` adapter — forwards to a locally running Ollama instance over HTTP |
| `gateway/internal/ollama/handler.go` | HTTP handlers (`Chat`, `Generate`, `Tags`) + SSE streaming |
| `gateway/internal/ollama/handler_test.go` | Unit tests for validation, routing, streaming, error mapping |

## Execution modes

| Mode | Description |
|---|---|
| `replica` (default) | Route to a single worker already serving the model. Throughput + availability. |
| `map_reduce` | Shard context across multiple workers; synthesize final answer on an apex peer (≥64–96 GB VRAM). |
| `pipeline` | Route through Project A's distributed pipeline runtime (future; not yet implemented). |

## How it is secure

- **CWE-20 / input validation:** every body is size-limited (default 16 MiB) before parsing; required fields enforced; unknown execution modes rejected.
- **CWE-400 / resource exhaustion:** stream timeouts (default 5 min), max cluster cap (8), per-request context limits.
- **ADR-005 / model identity:** models resolved by SHA-256 digest where available; tag-only fallback is less secure and logged.
- **ADR-004 / no arbitrary execution:** adapters expose only typed inference ops (chat/generate/tags). No shell, exec, or filesystem access.
- **ASVS V5 / NIST AC-3:** model must be in the adapter's allowlist (`CanServe`) before inference; unknown models return 404.
- **NIST SC-7:** LocalOllama connects only to a configured trusted base URL (localhost by default). User-supplied URLs are never accepted (no SSRF).
- Errors return safe messages only — no stack traces, host paths, keys, or prompt contents.
- Prompts and attachments are treated as untrusted data; never logged by default.

## How to use

```bash
# Start the gateway (build requires Go toolchain)
cd gateway
go run .

# Use with any Ollama client
curl http://localhost:8080/api/chat \
  -H "Content-Type: application/json" \
  -d '{
    "model": "llama3.1:8b",
    "messages": [{"role": "user", "content": "Explain P2P GPU networks"}],
    "stream": true
  }'

# List available models
curl http://localhost:8080/api/tags
```

## Mounting the handler

```go
import "github.com/p2p-network-gpu/gateway/internal/ollama"

local := ollama.NewLocalOllama("http://127.0.0.1:11434")
handler := ollama.NewHandler(ollama.HandlerOptions{
    Adapters: []ollama.Adapter{local},
})

mux := http.NewServeMux()
for pattern, hfn := range handler.Routes() {
    parts := strings.SplitN(pattern, " ", 2)
    mux.HandleFunc(parts[0]+ " "+parts[1], hfn)
}
http.ListenAndServe(":8080", mux)
```

## Limitations and known risks

- `LocalOllama` trusts the local Ollama instance; it does not sandbox it.
- Model allowlist is adapter-supplied and not yet verified against a central registry (worker registry is TODO).
- `map_reduce` and `pipeline` modes are accepted but not yet orchestrated across workers (scheduler + worker network are in progress).
- No authentication/mTLS on the HTTP API yet (TLS + peer auth is TODO for the gateway).
- Compression of prompts/files between gateway and workers is deferred (see roadmap M5).

## Troubleshooting

| Symptom | Likely cause | Fix |
|---|---|---|
| `connection refused` on `/api/tags` | Local Ollama not running | Start Ollama: `ollama serve` |
| `model not found` | Model not in adapter catalog / not loaded | Pull model in Ollama, or add adapter |
| `413 request body too large` | Prompt/attachments exceed 16 MiB | Increase `MaxRequestBytes` or shorten prompt |
| `no inference backend available` | No adapter can serve the model | Register a compatible adapter |
| `inference timed out` | Stream timeout exceeded | Increase `StreamTimeout` or use smaller model |
