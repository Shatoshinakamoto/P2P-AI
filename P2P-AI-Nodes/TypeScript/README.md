# P2P node — TypeScript (Node.js ≥ 20)

Implements [`../spec/NODE-SPEC.md`](../spec/NODE-SPEC.md). No runtime dependencies beyond Node built-ins.

```
npm ci
npm run build                                  # tsc -> dist/
npm test                                       # build + node --test (unit + integration)
npm start -- --config node.json [--once] [--print-capabilities] [--version]
```
Idle-time self-training (off by default): `"self_training": {"enabled": true}` in `node.json` lets the node report when it is idle and answer short evaluation questions for a loaded model while nothing else runs (`src/selftrain.ts`, `src/selftrain_eval.ts`; NODE-SPEC 3.2 and 10). `GET /status` shows `self_training.idle_blocked_by`, the reasons it is not idle. This node reads the power source on Linux only: on Windows and macOS it reports `battery_unknown` and is never idle unless `never_on_battery` is set to `false` (use the Go or Python node on a Windows laptop). Guide: [`../../docs/features/network-self-training.md`](../../docs/features/network-self-training.md) section 2.3c.

Exit codes: 0 ok, 1 runtime failure, 2 bad config. Config: [`../spec/node.example.json`](../spec/node.example.json). `P2P_REAL_OLLAMA=1` enables the real-Ollama test (otherwise skipped).
