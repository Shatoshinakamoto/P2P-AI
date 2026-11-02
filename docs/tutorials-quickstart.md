# Beginner Tutorials: Run, Join, Chat, Contribute

Written for someone new to AI infrastructure. Unknown words are in the [glossary](glossary.md). More advanced tutorials (adapters, C++ channel, clusters): [tutorials.md](tutorials.md). Honesty note: parts marked **(prototype)** run only as a simulation/skeleton today; see [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md).

## 1. Run a gateway (the gatekeeper)

You need: [Go 1.22+](https://go.dev/dl/) and [Ollama](https://ollama.com) with one small model.

```bash
ollama pull llama3.2:1b            # a small model to test with
cd P2P-AI-Gateways/Go
go build -o gateway ./cmd/gateway/
GATEWAY_OLLAMA_URL=http://localhost:11434 ./gateway
curl http://localhost:8080/health   # expect {"status":"healthy",...}
curl http://localhost:8080/api/tags # lists models
```
Success: `/health` answers and `/api/tags` lists your model. Today the gateway forwards to one local Ollama (the network of peers is not wired yet).

## 2. Run a node (donate compute) (prototype)

```bash
cd P2P-AI-Nodes/Python
pip install -r requirements.txt
python src/worker.py --node-name my-pc --gateway http://localhost:8080 \
  --tls-pin SHA256:xx:xx --compute-mode gpu --vram-gb 24
```
The node registers and sends heartbeats. Real model execution is not implemented in Python yet; the C++ runtime (`make test smoke` in `P2P-AI-Nodes/CPP`) demonstrates a 2-stage pipeline in one process. Never expose a node port to the internet without the gateway's TLS pin and policy.

## 3. Join the network as a supplier

1. Check hardware: GPU VRAM decides your tier (>= 64 GB can join the apex cluster); CPU-only is welcome in the CPU cluster.
2. Install a node (tutorial 2), point it at the gateway you trust, verify the TLS pin the gateway operator publishes.
3. The operator (admin) assigns up to **2 models** to your node by digest. Your node refuses anything not on its allow-list.
4. Privacy: your node processes parts of other people's prompts. Join only trusted gateways until trust domains exist.

## 4. Use the chat (web)

```bash
cd p2p-ai-model-network/web && npm ci && cp .env.example .env   # data is SQLite at DB_PATH; set OLLAMA_URL
npm run dev                                       # open http://localhost:3000
```
There are no default accounts. Put `ADMIN_EMAIL` and a 12+ character `ADMIN_PASSWORD` in `.env` for the first start (an admin is created only if none exists), then remove them. Sign in, create a **project** (groups chats and limits), start a chat, watch the progress bar and ETA. Without `OLLAMA_URL` the app runs a **simulated** network. Do not expose it to other machines without HTTPS; see [DEPLOYMENT.md](../DEPLOYMENT.md#production-checklist).

## 5. Call the API from your own code

```bash
curl http://localhost:8080/api/chat -d '{"model":"llama3.2:1b","messages":[{"role":"user","content":"Hi"}],"stream":false}'
```
The OpenAI-style `/v1/chat/completions` and tool calling are specified in [protocol-and-api.md](protocol-and-api.md) but not implemented yet.

## 6. Contribute

1. Pick an item from [../NEXT_TODO.md](../NEXT_TODO.md) (P0 security items are the most valuable).
2. Fork, branch (`git checkout -b feat/x`), change one thing, add a test.
3. Run the build/test command for your language from [build-matrix.md](build-matrix.md).
4. Update the docs and the traceability status, then open a pull request. Read [../CONTRIBUTING.md](../CONTRIBUTING.md) first.

## Troubleshooting

| Symptom | Fix |
|---|---|
| `"ollama_reachable":false` | Start Ollama; check `GATEWAY_OLLAMA_URL`. |
| `go: command not found` | Install Go 1.22+. |
| `zstd not compiled in` | Build C++ with `-DHAVE_ZSTD -lzstd`. |
| Web shows fake peers | `OLLAMA_URL` unset, simulation mode. |
