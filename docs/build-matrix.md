# Build / Run / Test Matrix

Commands come from each component's README (checked 2026-11-08). Run them from the component's folder. GitHub Actions minutes are used up since 2026-11-02, so CI does not run these today; they are run by hand (see [MASTER-TODO.md](MASTER-TODO.md) section 2 for the latest recorded runs).

| Component | Toolchain | Install deps | Build | Test | Run |
|---|---|---|---|---|---|
| Gateway / Go (reference) `P2P-AI-Gateways/Go` | Go (module `go 1.26`) | `go mod download` | `go build -o gateway ./cmd/gateway` | `go vet ./... && go test -race ./...` (`-race` needs a C toolchain) | `GATEWAY_ADMIN_KEY=<16+ chars> GATEWAY_ATTACHMENT_DIR=./data/att GATEWAY_WORKSPACE_DIR=./data/ws ./gateway` |
| Gateway / Python `P2P-AI-Gateways/Python` | Python 3 (aiohttp) | `pip install -r requirements.txt` | n/a | `python -m unittest discover -s . -t . -p "test_*.py"` | `python -m p2p_gateway` (127.0.0.1:8080) |
| Gateway / Rust `P2P-AI-Gateways/Rust` | Rust (cargo) | fetched by cargo | `cargo build --release` | `cargo test` | `cargo run --release` |
| Gateway / TypeScript `P2P-AI-Gateways/TypeScript` | Node.js | `npm install` | `npm run build` | `npm test` | `npm start` |
| NodeBridge `P2P-AI-Gateways/NodeBridge` | Python 3 | `pip install -r requirements.txt` | n/a | see its README | Legacy: only for the Python, TypeScript and Rust gateways, which have no built-in node port. |
| Node / Python `P2P-AI-Nodes/Python` | Python 3 | `python -m pip install -r requirements.txt` | n/a | `python -m pytest tests` | `python -m p2pnode --config node.json` |
| Node / Go `P2P-AI-Nodes/Go` | Go 1.22+ | `go mod download` | `go build -o p2pnode ./cmd/p2pnode` | `go vet ./... && go test ./...` | `./p2pnode --config node.json` |
| Node / Rust `P2P-AI-Nodes/Rust` | Rust (cargo) | fetched by cargo | `cargo build --release` | `cargo test` | `cargo run --release -- --config node.json` |
| Node / TypeScript `P2P-AI-Nodes/TypeScript` | Node.js 20+ | `npm ci` | `npm run build` | `npm test` | `npm start -- --config node.json` |
| Node / C++17 `P2P-AI-Nodes/CPP` | CMake, Ninja, g++; OpenSSL 3 for TLS (not on Windows) | fetched by CMake as SHA-256-pinned tarballs | `cmake -S . -B build -G Ninja && cmake --build build` | `ctest --test-dir build --output-on-failure` | `build/p2pnode --config node.json` |
| Web app `p2p-ai-model-network/web` | Node.js 22+ (built-in `node:sqlite`); no database server | `npm ci` | `npm run build` | `npm run typecheck && npm run lint && npm test` (`npm run test:e2e` for Playwright) | `cp .env.example .env && npm run dev` (port 3000) |
| Full stack (Docker) | Docker + Compose v2 | | `docker compose --profile p2p-node build` | `python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <python\|go\|rust\|typescript\|cpp>` | `docker compose --profile p2p-node up -d` (see [DEPLOYMENT.md](../DEPLOYMENT.md)) |
| Component stack (Docker, mock Ollama) | Docker + Compose v2 | `python deploy/generate_env.py` | `docker compose -f deploy/compose.yml --env-file deploy/.env build` | `... --profile test run --rm smoke` | see [deploy/README.md](../deploy/README.md) |

Every node takes the same config keys ([P2P-AI-Nodes/spec/node.example.json](../P2P-AI-Nodes/spec/node.example.json)) and exits 0 (ok), 1 (runtime failure) or 2 (bad config). In Docker the node images build that config from `P2P_NODE_*` variables ([commands/node-entrypoint.md](commands/node-entrypoint.md)).

## Gateway configuration

All gateways read `GATEWAY_*` environment variables, listed with defaults in [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) section 1. `GATEWAY_ADMIN_KEY` (at least 16 characters) is always required. The Go gateway's default attachment and workspace folders are `/data/attachments` and `/data/workspaces` (the container layout); for a native run as a normal user set `GATEWAY_ATTACHMENT_DIR` and `GATEWAY_WORKSPACE_DIR` to writable folders, or it stops with `startup error: attachment store`.

(An older version of this page listed variables such as `GATEWAY_TARGET_CLUSTER_SPLITS` and `GATEWAY_STRICT_MAX_MODELS_PER_PEER`. No gateway reads them; tiers are set with `GATEWAY_CLUSTERS`.)

## Security scans

```bash
govulncheck ./...                                   # Go
pip-audit -r requirements.txt                       # Python
npm audit --omit=dev                                # web
cargo audit                                         # Rust
gitleaks git --config .gitleaks.toml --redact .     # secrets, full git history
trivy config --severity HIGH,CRITICAL .             # Dockerfile / IaC misconfigurations
trivy image --severity HIGH,CRITICAL --ignore-unfixed p2p-ai/gateway:dev   # images
```
CI runs all of these (jobs `security-scans`, `secret-scan`, `component-stack` and `build-images`) and uploads a CycloneDX SBOM when Actions minutes are available. Pinned scanner versions: `scripts/ci-install-scanners.sh`. Details: [features/ci-security-scanning.md](features/ci-security-scanning.md).
