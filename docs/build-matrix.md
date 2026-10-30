# Build / Run / Test Matrix

Commands are from the repo's own READMEs and Makefile; none have been verified in CI yet (see [../STATUS.md](../STATUS.md)). Run from the repo root.

| Component | Toolchain | Install deps | Build | Test | Run |
|---|---|---|---|---|---|
| Nodes / C++20 | g++ >= 12, make, libsodium, OpenSSL, optional libzstd/liblz4 | distro packages | `cd P2P-AI-Nodes/CPP && make` (legacy: `distributed-ai-model-network`) | `make test smoke` | smoke binary |
| Nodes / Python | Python 3.10+ | `pip install -r P2P-AI-Nodes/Python/requirements.txt` | n/a | `pytest P2P-AI-Nodes/Python` (tests dir pending) | `python P2P-AI-Nodes/Python/src/worker.py --node-name N --gateway URL --tls-pin SHA256:.. --compute-mode gpu --vram-gb 24` |
| Nodes / Go, Rust, TypeScript | planned | | | | see [language-roadmap.md](language-roadmap.md) |
| Gateways / Go | Go 1.22+ | `go mod download` | `cd P2P-AI-Gateways/Go && go build ./cmd/gateway/ ./cmd/worker/` | `go test ./...` | `GATEWAY_LISTEN=0.0.0.0:8080 GATEWAY_OLLAMA_URL=http://localhost:11434 ./gateway` |
| Gateways / Python | Python 3.10+, FastAPI, uvicorn | `pip install -r P2P-AI-Gateways/Python/requirements.txt` | n/a | `pytest` (pending) | `python P2P-AI-Gateways/Python/src/gateway.py --listen 0.0.0.0:8080` (**no HTTP routes yet**) |
| Gateways / Rust, TypeScript | planned | | | | |
| web | Node 20+, npm, PostgreSQL 15+ | `cd web && npm install` | `npm run build` | `npm run typecheck && npm run lint` | `cp .env.example .env; npm run dev` (port 3000) |
| Full stack | Docker + Compose | | `docker-compose build` | `python3 test_integration.py` | `docker-compose up -d` |

## Gateway environment variables

`GATEWAY_LISTEN` (0.0.0.0:8080), `GATEWAY_OLLAMA_URL`, `GATEWAY_MAX_REQUEST_BYTES` (16777216), `GATEWAY_STREAM_TIMEOUT` (300s), `GATEWAY_TARGET_CLUSTER_SPLITS` (3, range 1–8), `GATEWAY_APEX_CLUSTER_MIN_VRAM_GB` (64, range 0–128), `GATEWAY_SHARD_WIRE_COMPRESSION` (zstd-json-binary), `GATEWAY_STRICT_MAX_MODELS_PER_PEER` (2), `GATEWAY_ENABLE_CPU_OFFLOAD_CLUSTER` (true).

## Security scans

```bash
govulncheck ./...            # Go
pip-audit -r requirements.txt  # Python
npm audit --omit=dev         # web
trivy fs .                   # all + containers
gitleaks detect              # secrets
```
Generate an SBOM with `syft . -o cyclonedx-json` (tooling not yet added to CI).
