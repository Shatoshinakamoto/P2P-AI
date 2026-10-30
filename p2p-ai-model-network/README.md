# p2p-ai-model-network (Project B)

Control plane and product layer: gateway (scheduler, registry, plan signing), workers, Ollama-compatible API,
CLI/SDK, web UI. The language is chosen **per subsystem** (decision supersedes the earlier "Java primary").

| Folder | Language | Status (v0.1.0) |
|---|---|---|
| `protocol/` | Protobuf (language-neutral) | control.proto drafted, **not compiled here (no protoc)** |
| `gateway/` | Go | scheduler written + tests, **not compiled here (no Go toolchain)** |
| `worker/` | Go (+ C/C++ adapters) | policy gate written + tests, **not compiled here** |
| `adapters/` | C++ (llama.cpp/GGML, later vLLM/Ollama) | not started |
| `cli/`, `sdk/` | Go (SDK also TypeScript/Python) | not started |
| `web/` | TypeScript + React + Vite | not started |

Verify Go code: `cd gateway && gofmt -l . && go vet ./... && go test ./...` (same for `worker/`).
Read order: `../AI_INSTRUCTIONS.md`, `docs/PROJECT_MEMORY.md`, `docs/DECISIONS.md`, `docs/ROADMAP.md`, `docs/TODO.md`.
