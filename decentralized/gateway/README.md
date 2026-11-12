# decentralized/gateway

The decentralized main gateway: the chat API (OpenAI and Ollama compatible, from the original TypeScript gateway it builds on),
projects with files and persistent memory, optional email and password accounts (`DGW_ACCOUNTS`), the admin overview with peers and recommendations, signed node attachment for the
original nodes, federation membership and discovery advertising. It also serves the web app from `../web/dist`.

* Quick start: from the repository root, `node decentralized/run.mjs setup` then `node decentralized/run.mjs start`.
* By hand: `npm ci && npm run build && npm test`, then `node dist/src/main.js` with the `GATEWAY_*` and `DGW_*` settings.
* Every setting, how it is secured and troubleshooting: [docs/features/decentralized-gateway.md](../../docs/features/decentralized-gateway.md).
* Interop checks against the original parts: `scripts/interop-node.mjs <python|go|typescript|rust|cpp>` and
  `scripts/interop-go-hub.mjs <federation-hub binary>` (both wrapped by `run.mjs check-nodes` and `run.mjs check-hub`).

| Folder | Contents |
|---|---|
| `src/` | `main.ts` (entry), `dgateway.ts` (routes), `config.ts` (`DGW_*`), `node_attach.ts`, `federation.ts`, `advertiser.ts`, `peers.ts`, `coordinator.ts`, `advice.ts`, `projects.ts`, `missions.ts`, `totp.ts`, `static.ts` |
| `tests/` | one test file per part, run by `npm test` |
| `scripts/` | interop checks and a real-model check of the advice endpoint |
