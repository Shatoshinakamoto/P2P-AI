# p2p-ai-model-network (removed 2026-11-12)

This was the first control-plane folder, once called "Project B". Its pages below are kept as they were when the folder
was removed. They are not updated and some of their paths no longer exist.

## What happened to each part

| Part | What it was | Now |
|---|---|---|
| `gateway/` | First Go gateway; it never compiled | Removed 2026-11-08. Use [`P2P-AI-Gateways/Go`](../../../P2P-AI-Gateways/README.md). |
| `worker/` | Go policy gate | Removed 2026-11-08. Its rules are in every node ([`P2P-AI-Nodes`](../../../P2P-AI-Nodes/README.md)). |
| `web/` | Web app | Moved 2026-11-08 to [`P2P-AI-Web/TypeScript`](../../../P2P-AI-Web/README.md). |
| `docs/DECISIONS.md`, `ROADMAP.md` | Decisions and roadmap | Merged into [docs/DECISIONS.md](../../DECISIONS.md) on 2026-11-08. |
| `protocol/` | `control.proto` with the pinned buf CLI | Moved 2026-11-12 to [`protocol/control/`](../../../protocol/README.md), unchanged. |
| `cli/peer-agent.mjs` | Heartbeat agent for the web app's legacy peer registry | Moved 2026-11-12 to `scripts/peer-agent.mjs` ([docs](../../commands/peer-agent.md)). |
| `database/schema.sql` | PostgreSQL schema for later | Moved 2026-11-12 to [`deploy/postgres/`](../../../deploy/postgres/README.md). |
| `adapters/`, `sdk/`, `cli/README.md` | Placeholders ("not started") | Removed 2026-11-12. The planned CLI and SDKs are tracked in [docs/MASTER-TODO.md](../../MASTER-TODO.md). |
| `README.md`, `BUILD.md`, `docs/README.md` | Pointers to the moved parts | Replaced by this page. |

## The kept pages

| Page | What it records |
|---|---|
| [CHANGELOG.md](CHANGELOG.md) | The folder's own change log up to 2026-11-08 |
| [SECURITY-LOG.md](SECURITY-LOG.md) | Its security changes; the repository log is [docs/SECURITY-LOG.md](../../SECURITY-LOG.md) |
| [TEST_RESULTS.md](TEST_RESULTS.md) | Its last test notes |
| [TODO.md](TODO.md) | Its open items when it was retired |
| [PROJECT_MEMORY.md](PROJECT_MEMORY.md) | The goal and design notes it started from |
| [WEB_PLATFORM.md](WEB_PLATFORM.md) | The first web platform guide; the current one is [P2P-AI-Web/README.md](../../../P2P-AI-Web/README.md) |
