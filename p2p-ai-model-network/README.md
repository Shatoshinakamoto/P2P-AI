# p2p-ai-model-network (legacy folder, was "Project B")

This folder held the first control-plane code. Most of it has moved (updated 2026-11-08):

- The gateways (scheduler, registry, plan signing, Ollama-compatible API) are in [`../P2P-AI-Gateways/`](../P2P-AI-Gateways/README.md).
  The Go gateway that used to be in `gateway/` here never compiled and was removed on 2026-11-08.
- Compute-supplier nodes are in [`../P2P-AI-Nodes/`](../P2P-AI-Nodes/README.md). The Go worker policy gate that was in
  `worker/` here was removed on 2026-11-08; its rules are in every node's policy and in the shared test vectors.
- The web app that was in `web/` here moved to [`../P2P-AI-Web/TypeScript/`](../P2P-AI-Web/TypeScript/README.md) on 2026-11-08.
- Architecture decisions are in one file for the whole repository: [`../docs/DECISIONS.md`](../docs/DECISIONS.md).

What is still here, until it moves to the `<Project>/<Language>/` layout ([MASTER-TODO](../docs/MASTER-TODO.md) section 13):

| Folder | Language | Status |
|---|---|---|
| `protocol/` | Protobuf | `control.proto` compiles and passes `buf lint` (2026-11-08); no code generated yet |
| `cli/` | JavaScript (Node.js) | `peer-agent.mjs` heartbeat agent; the planned Go CLI is not started |
| `database/` | SQL | PostgreSQL schema for later; the web app uses SQLite today |
| `adapters/`, `sdk/` | — | not started |

Build and test: [BUILD.md](BUILD.md).
Read order: `../AI_INSTRUCTIONS.md`, `docs/PROJECT_MEMORY.md`, `../docs/DECISIONS.md`, `../docs/MASTER-TODO.md`, `docs/TODO.md`.
