# P2P-AI-Web (web frontend)

> Part of [P2P-AI](../README.md). **Use it:** [tutorial part 6](../tutorial.md#6-use-the-chat-website) · **Docker:** [development stack](../dockers.md#7-the-development-stack-with-a-real-ollama) · **API:** [web app routes](../docs/api/web.md) · **Settings:** [web-env](../docs/configuration/web-env.md)

The user-facing website and admin pages: accounts, chat with projects, API keys, usage, and the "join" page for compute
suppliers. In gateway mode it sends chats to a gateway in [`../P2P-AI-Gateways/`](../P2P-AI-Gateways/README.md); direct
(Ollama) and simulated modes are for development and demos.

The frontend stays TypeScript only ([docs/language-roadmap.md](../docs/language-roadmap.md)), so there is one
implementation:

| Dir | Stack | Run tests |
|---|---|---|
| [`TypeScript/`](TypeScript/README.md) | Next.js, React, `node:sqlite` (Node.js 22+) | `npm ci && npm run lint && npm run typecheck && npm test && npm run build` |

Moved here from `p2p-ai-model-network/web/` on 2026-11-08 to follow the `<Project>/<Language>/` folder convention
([docs/MASTER-TODO.md](../docs/MASTER-TODO.md) section 13, REQUIREMENTS R-063). The code did not change with the move,
apart from one path in a comment in `src/lib/db.ts`; git history follows the files (`git log --follow`).

Settings, security controls and the container build are in [`TypeScript/README.md`](TypeScript/README.md),
[docs/configuration/web-env.md](../docs/configuration/web-env.md) and [DEPLOYMENT.md](../DEPLOYMENT.md).
