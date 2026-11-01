# P2P node — TypeScript (Node.js ≥ 20)

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). No runtime dependencies beyond Node built-ins.

```
npm ci
npm run build                                  # tsc -> dist/
npm test                                       # build + node --test (unit + integration)
npm start -- --config node.json [--once] [--print-capabilities] [--version]
```
Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json). `P2P_REAL_OLLAMA=1` enables the real-Ollama test (otherwise skipped).
