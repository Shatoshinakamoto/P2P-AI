# Build Instructions — p2p-ai-model-network (legacy folder)

(Rewritten on 2026-11-08. The old page described building a Go gateway in `gateway/` that never compiled. That gateway
was removed; the supported gateways are in [`../P2P-AI-Gateways/`](../P2P-AI-Gateways/README.md). The build steps for
the whole repository are in the root [BUILD.md](../BUILD.md) and [docs/build-matrix.md](../docs/build-matrix.md).)

The legacy Go worker policy gate (`worker/`) was removed on 2026-11-08 too; its rules are in every node in
`../P2P-AI-Nodes/`. The web app that was in `web/` moved to [`../P2P-AI-Web/TypeScript/`](../P2P-AI-Web/TypeScript/README.md)
on 2026-11-08; its build steps are in that folder's README and in the root [BUILD.md](../BUILD.md). This folder still holds a few parts that have not moved to the `<Project>/<Language>/` layout yet
([docs/MASTER-TODO.md](../docs/MASTER-TODO.md) section 13):

| Folder | What it is | How to build or test it |
|---|---|---|
| `protocol/` | Control-plane schema `proto/p2p/v1/control.proto` (no code generated from it yet) | `cd protocol && npm ci --ignore-scripts && npm run lint` (see below) |
| `cli/` | `peer-agent.mjs`, the heartbeat agent the web app's "join" page tells suppliers to run | `node cli/peer-agent.mjs --gateway <url> --token <token>` (Node.js 18+, no dependencies) |
| `database/` | `schema.sql`, the PostgreSQL schema the web app may use in future (it uses SQLite today) | not run by any test |
| `adapters/`, `sdk/` | placeholders, nothing built | — |

---

## Prerequisites

| Tool | Version | Used for |
|------|---------|---------|
| Node.js | 22 or newer, as in the root [BUILD.md](../BUILD.md) (`cli/peer-agent.mjs` alone runs on 18+) | `protocol/` checks (npm comes with Node.js), `cli/peer-agent.mjs` |
| (buf) | pinned 1.74.0 via `protocol/package-lock.json` | `control.proto` checks; installed by `npm ci` |

---

## Control-plane schema

`protocol/proto/p2p/v1/control.proto` compiles and passes `buf lint` (STANDARD rules, two naming exceptions) since
2026-11-08. Nothing generates code from it yet. The buf CLI is pinned in `protocol/package-lock.json`:

```bash
cd p2p-ai-model-network/protocol
npm ci --ignore-scripts  # pinned buf CLI, integrity-checked, no install scripts
npm run lint             # buf build + buf lint
git fetch origin main && npm run breaking   # fails on changes that would break existing readers
```

Details: [docs/commands/proto-lint.md](../docs/commands/proto-lint.md) and
[docs/configuration/protocol-buf-yaml.md](../docs/configuration/protocol-buf-yaml.md).

---

## Troubleshooting

| Issue | Cause | Fix |
|-------|-------|-----|
| Looking for `p2p-ai-model-network/web` | moved on 2026-11-08 | Use `P2P-AI-Web/TypeScript` |
| `npm ci` fails | lockfile and `package.json` disagree | Do not hand-edit `package-lock.json`; run `npm install` in a branch and review the diff |
| Looking for `p2p-ai-model-network/gateway` | removed on 2026-11-08 | Use `P2P-AI-Gateways/Go` (`go run ./cmd/gateway`) |

## Security build notes

- `npm ci` installs only what the lockfile pins, with integrity hashes (SLSA, NIST SP 800-161).
- `npm ci --ignore-scripts` in `protocol/` runs no install scripts from dependencies.
