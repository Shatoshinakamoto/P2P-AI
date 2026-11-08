# Build Instructions — p2p-ai-model-network (legacy folder)

(Rewritten on 2026-11-08. The old page described building a Go gateway in `gateway/` that never compiled. That gateway
was removed; the supported gateways are in [`../P2P-AI-Gateways/`](../P2P-AI-Gateways/README.md). The build steps for
the whole repository are in the root [BUILD.md](../BUILD.md) and [docs/build-matrix.md](../docs/build-matrix.md).)

This folder still holds a few parts that have not moved to the `<Project>/<Language>/` layout yet
([docs/MASTER-TODO.md](../docs/MASTER-TODO.md) section 13):

| Folder | What it is | How to build or test it |
|---|---|---|
| `web/` | Next.js web app (users, API keys, chat through the gateway, admin pages) | see below and [web/README.md](web/README.md) |
| `worker/` | Go worker policy gate (digest allowlist, model cap, limits). The canonical node code is in `../P2P-AI-Nodes/` | `cd worker && go vet ./... && go test ./...` |
| `protocol/` | Control-plane schema `proto/p2p/v1/control.proto` (no code generated from it yet) | `cd protocol && npm ci --ignore-scripts && npm run lint` (see below) |
| `cli/` | `peer-agent.mjs`, the heartbeat agent the web app's "join" page tells suppliers to run | `node cli/peer-agent.mjs --gateway <url> --token <token>` (Node.js 18+, no dependencies) |
| `database/` | `schema.sql`, the PostgreSQL schema the web app may use in future (it uses SQLite today) | not run by any test |
| `adapters/`, `sdk/` | placeholders, nothing built | — |

---

## Prerequisites

| Tool | Version | Used for |
|------|---------|---------|
| Node.js | 22 or newer (`node:sqlite`) | `web/` |
| npm | comes with Node.js | `web/` dependencies, installed with `npm ci` from the lockfile |
| Go | 1.22 or newer | `worker/` |
| (buf) | pinned 1.74.0 via `protocol/package-lock.json` | `control.proto` checks; installed by `npm ci` |

---

## Web app

```bash
cd p2p-ai-model-network/web
npm ci                   # exact versions from package-lock.json (integrity-checked)
cp .env.example .env     # then set the secrets it lists; never commit .env
npm run dev              # http://localhost:3000
npm run lint
npm run typecheck
npm test                 # vitest unit and security tests
npm run build            # production build
```

Container build, settings and security notes: [web/README.md](web/README.md).

## Worker policy gate

```bash
cd p2p-ai-model-network/worker
gofmt -l .               # prints nothing when the code is formatted
go vet ./...
go test ./...
```

`scripts/test-all.sh` and CI run the same `go vet` and `go test`. The module is `github.com/p2p-network-gpu/worker`
(`worker/go.mod`) and has no third-party dependencies.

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
| `go: command not found` | Go not installed | Install Go 1.22 or newer from https://go.dev |
| Web app fails on `node:sqlite` | Node.js older than 22 | Install Node.js 22 or newer |
| `npm ci` fails | lockfile and `package.json` disagree | Do not hand-edit `package-lock.json`; run `npm install` in a branch and review the diff |
| Looking for `p2p-ai-model-network/gateway` | removed on 2026-11-08 | Use `P2P-AI-Gateways/Go` (`go run ./cmd/gateway`) |

## Security build notes

- `npm ci` installs only what the lockfile pins, with integrity hashes (SLSA, NIST SP 800-161).
- The web Dockerfile runs as a non-root user and removes package managers from the runtime image (see
  [web/README.md](web/README.md)).
- Keep `.env` out of git; the root `.gitignore` already ignores it.
