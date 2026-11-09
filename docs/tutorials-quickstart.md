# Beginner Tutorials: Run, Join, Chat, Contribute

Written for someone new to AI infrastructure. Unknown words are in the [glossary](glossary.md). More advanced tutorials (adapters, C++ channel, clusters): [tutorials.md](tutorials.md). What works today and what is still planned: [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) and [MASTER-TODO.md](MASTER-TODO.md). Rewritten 2026-11-08; the earlier version described an older state of the code.

## 1. Try the whole network on one machine (Docker)

You need Docker with Compose v2 and Python 3. This starts a gateway, one node, the node's own Ollama and the web app, runs every check, and cleans up:

```bash
python scripts/p2p.py docker-p2p --model llama3.2:1b                   # Python node
python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang go    # or rust, typescript, cpp
```
Success: the last line reports every check passed. The prompt goes client → gateway → node → the node's Ollama; the gateway itself never talks to Ollama. To keep the stack running and use it yourself, follow [DEPLOYMENT.md](../DEPLOYMENT.md#quick-start-docker-compose).

## 2. Run only a gateway (no Docker)

You need Go and [Ollama](https://ollama.com) with one small model. This is the quickest way to call the API; the gateway uses your local Ollama directly (the "direct" mode, for trying things out, not the P2P layout).

```bash
ollama pull llama3.2:1b
cd P2P-AI-Gateways/Go
go build -o gateway ./cmd/gateway
export GATEWAY_ADMIN_KEY="$(python3 -c 'import secrets; print(secrets.token_hex(24))')"   # keep it secret
export GATEWAY_ATTACHMENT_DIR=./data/attachments GATEWAY_WORKSPACE_DIR=./data/workspaces
GATEWAY_OLLAMA_URL=http://localhost:11434 ./gateway
curl -s http://localhost:8080/health                                       # {"status":"ok","nodes_online":1}
curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" http://localhost:8080/api/tags
```
Every API call except `/health` needs a key. Create a normal (capped) key for apps instead of using the admin key:
```bash
curl -s -H "Authorization: Bearer $GATEWAY_ADMIN_KEY" -X POST http://localhost:8080/v1/admin/keys -d '{"name":"me","monthly_token_cap":100000}'
```

## 3. Join a network as a compute supplier

A node connects **out** to a gateway, so your machine needs no open port. You run two containers: the node and its own Ollama.

1. Ask the gateway operator for three things: the gateway's node address (`https://<host>:8090`), its public key file, and an enrollment token (secret).
2. Follow [configuration/peer-node-compose.md](configuration/peer-node-compose.md): copy `deploy/peer-node/.env.example` to `.env`, put the token in `secrets/enroll_token`, download the models once, then `docker compose up -d`.
3. If your Ollama has a GPU, declare it with `P2P_NODE_GPUS` (for example `nvidia:RTX 4090:24`); the node cannot see a GPU that belongs to the Ollama container.
4. If the gateway requires approval, your node shows as "awaiting approval" until the operator approves its peer id. GPU memory decides the tier your node serves; CPU-only nodes are welcome in the lowest tier.
5. Privacy: your node sees the prompts it serves. Join only gateways you trust; trust domains are still planned.

The node checks the gateway's signature on every job and runs only the models you listed in `P2P_NODE_MODELS`; it never downloads models on its own.

## 4. Use the chat (web)

You need Node.js 22 or newer.

```bash
cd P2P-AI-Web/TypeScript && npm ci && cp .env.example .env
npm run dev                                       # open http://localhost:3000
```
The example `.env` runs a **simulated** network (`ENGINE_MODE=simulated`), so you can click through without any model. For real answers, set `GATEWAY_URL` and `GATEWAY_API_KEY` (gateway mode, a key from step 2) or `OLLAMA_URL` with `ENGINE_MODE=ollama`. There are no default accounts: put `ADMIN_EMAIL` and a 12+ character `ADMIN_PASSWORD` in `.env` for the first start, then remove them. Data is kept in SQLite at `DB_PATH`. Do not expose it to other machines without HTTPS; see [DEPLOYMENT.md](../DEPLOYMENT.md#production-checklist).

## 5. Call the API from your own code

Both the Ollama-style and the OpenAI-style APIs work, with streaming and tool calls (the tools run in your code, never on the gateway or the nodes):
```bash
K="Authorization: Bearer <your key>"
curl -s -H "$K" http://localhost:8080/api/chat -d '{"model":"llama3.2:1b","messages":[{"role":"user","content":"Hi"}],"stream":false}'
curl -s -H "$K" http://localhost:8080/v1/chat/completions -d '{"model":"llama3.2:1b","messages":[{"role":"user","content":"Hi"}]}'
```
Any OpenAI-compatible client works with base URL `http://localhost:8080/v1`. Every response carries an `X-Request-Id`; quote it when you report a problem. Full list: [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) section 3.

## 6. Contribute

1. Pick an item from [MASTER-TODO.md](MASTER-TODO.md) (security items marked `TODO(security)` are the most valuable).
2. Fork, branch (`git checkout -b feat/x`), change one thing, add a test.
3. Run the build and test commands for your component from [build-matrix.md](build-matrix.md).
4. Update the docs (CHANGELOG, and SECURITY-LOG for security changes), then open a pull request. Read [../CONTRIBUTING.md](../CONTRIBUTING.md) first.

## Troubleshooting

| Symptom | Fix |
|---|---|
| Gateway prints `configuration error: GATEWAY_ADMIN_KEY is required ...` | Set `GATEWAY_ADMIN_KEY` to at least 16 random characters. |
| Gateway prints `startup error: attachment store: ... permission denied` | Set `GATEWAY_ATTACHMENT_DIR` and `GATEWAY_WORKSPACE_DIR` to folders you can write (step 2). |
| `/health` shows `"nodes_online":0` | Start Ollama and check `GATEWAY_OLLAMA_URL` (step 2), or check the node's logs (step 1 or 3). |
| `401 invalid or missing API key` | Send `Authorization: Bearer <key>`. |
| `503 no capacity for this model` | No node serves that model: pull it into the node's Ollama and list it in the node's models. |
| `go: command not found` | Install Go from https://go.dev/dl/. |
| Web shows made-up peers | `ENGINE_MODE=simulated`; see step 4 for real answers. |

More: [tutorials index](tutorials/README.md) (contributor setup, per-language guide, all Docker layouts, running the signed release).
