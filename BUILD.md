# Build Instructions — P2P-AI

How to build and test the parts of P2P-AI that are in use today. The exact commands for each component are in
[docs/build-matrix.md](docs/build-matrix.md); this page is the overview and the order to run them in.

(This page was rewritten on 2026-11-08. The old version described the "Project A / Project B" layout of October 2026,
a Go gateway in `p2p-ai-model-network/gateway` that never compiled (removed on 2026-11-08) and a web app that was not yet
in the repository.)

```
P2P-AI/
├── P2P-AI-Gateways/                # gateways: Go (reference, used in Docker), Python, TypeScript, Rust; NodeBridge (legacy)
├── P2P-AI-Nodes/                   # compute-supplier nodes: Python, Go, Rust, TypeScript, C++
├── P2P-AI-Distributed/CPP/   # C++20 sharded-inference runtime (stage worker, mTLS, GGUF)
├── P2P-AI-Web/TypeScript/       # Next.js web app
├── deploy/                         # Dockerfiles, component Compose stack, peer-node Compose file
└── scripts/                        # build, lint, test and Docker test runners
```

Removed on 2026-11-08: `p2p-ai-model-network/gateway` (legacy Go gateway that never compiled) and
`p2p-ai-model-network/worker` (legacy policy gate; every rule is in `P2P-AI-Nodes/Go/internal/node/policy.go` and in the
shared policy vectors all five nodes test). See [docs/MASTER-TODO.md](docs/MASTER-TODO.md) section 13.

---

## Prerequisites

Install only what you need for the part you build. `scripts/setup-toolchains.sh` (Linux/macOS) and
`scripts\setup-toolchains.ps1` (Windows) check and install them.

| Tool | Needed for |
|---|---|
| Go (module versions in each `go.mod`) | Go gateway, Go node |
| Rust (cargo) | Rust gateway, Rust node |
| Python 3.12+ | Python gateway, Python node, NodeBridge, test runners |
| Node.js 22+ | TypeScript gateway and node (20+), web app (22+, for `node:sqlite`) |
| CMake, Ninja, g++ 12+ (OpenSSL 3 for TLS on Linux) | C++ node, distributed runtime |
| Docker + Compose v2 | The full stack and the real-Ollama Docker test |
| Ollama | Only for running a node natively; the Docker stack brings its own |

C++ dependencies are downloaded by CMake as SHA-256-pinned tarballs. GPU toolkits (CUDA and others) are not used yet.

---

Step-by-step versions of this page: [docs/tutorials/contributor-setup.md](docs/tutorials/contributor-setup.md) (machine setup),
[docs/tutorials/language-dev-guide.md](docs/tutorials/language-dev-guide.md) (each project) and
[docs/tutorials/docker-environments.md](docs/tutorials/docker-environments.md) (every Docker layout).

## Build and test everything

```bash
scripts/build-all.sh        # Windows: scripts\build-all.ps1
scripts/lint-all.sh         # Windows: scripts\lint-all.ps1
scripts/test-all.sh         # Windows: scripts\test-all.ps1
```

`test-all` runs every component's unit tests: the four gateways, then the gateway conformance suite (the same requests
against all four, [docs/commands/gateway-conformance.md](docs/commands/gateway-conformance.md)), NodeBridge, the five
nodes, the C++ runtime and the web app. Flags
and environment variables: [scripts/README.md](scripts/README.md).

## Build one component

Change into the component's folder and use the commands in [docs/build-matrix.md](docs/build-matrix.md). Examples:

```bash
# Go gateway (the one the Docker stack runs)
cd P2P-AI-Gateways/Go && go vet ./... && go test -race ./... && go build -o gateway ./cmd/gateway

# Python node
cd P2P-AI-Nodes/Python && python -m pip install -r requirements.txt && python -m pytest tests

# C++ distributed runtime (CMake; the old Makefile still builds the header-only tests)
cd P2P-AI-Distributed/CPP && cmake -S . -B build -G Ninja && cmake --build build && ctest --test-dir build --output-on-failure
```

## Run the full stack with real Ollama (Docker)

```bash
python scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang python   # or go, rust, typescript, cpp
```

This builds the gateway, node, Ollama and web containers, pulls the model into the node's own Ollama and runs the
end-to-end checks. Setup, ports and the production layout: [DEPLOYMENT.md](DEPLOYMENT.md).

---

## Verification checklist

Before calling a build good (manual while GitHub Actions minutes are unavailable; see
[docs/MASTER-TODO.md](docs/MASTER-TODO.md), "Verification protocol"):

- [ ] `scripts/test-all.sh` (or `.ps1`) passes for the components you changed.
- [ ] `scripts/lint-all.sh` (or `.ps1`) is clean.
- [ ] The Docker test passes: `python scripts/p2p.py docker-p2p --model llama3.2:1b`.
- [ ] Security scans pass ([docs/build-matrix.md](docs/build-matrix.md), "Security scans").

---

## Troubleshooting

| Issue | Likely cause | Fix |
|---|---|---|
| `go test -race` fails with "cgo" or "C compiler" | `-race` needs a C toolchain | Install gcc (on Windows, WinLibs/MinGW) or run without `-race` locally |
| CMake configure fails downloading a dependency | No network, or a proxy blocks GitHub archive URLs | Run on a machine with network access; the hashes are pinned, so a mirror must serve the same files |
| C++ node builds without TLS on Windows | No OpenSSL in MinGW | Known limitation, see [docs/MASTER-TODO.md](docs/MASTER-TODO.md) section 5 |
| Go gateway stops with `startup error: attachment store` | Default folders are `/data/...` (container layout) | Set `GATEWAY_ATTACHMENT_DIR` and `GATEWAY_WORKSPACE_DIR` to writable folders |
| Web app fails on `node:sqlite` | Node.js older than 22 | Install Node.js 22 or newer |

---

## Security build notes

- C++ is built with `-Wall -Wextra -Werror`, `-fstack-protector-strong`, `-D_FORTIFY_SOURCE=3`, PIE and full RELRO
  (CLAUDE.md section 3).
- C++ dependency tarballs are pinned by SHA-256, so a changed download fails the build (SLSA, NIST SP 800-161).
- Go, Rust, Python and Node dependencies are pinned through `go.sum`, `Cargo.lock`, `requirements.txt` and
  `package-lock.json`. Scan them with the commands in [docs/build-matrix.md](docs/build-matrix.md).
- No component rolls its own cryptography: Go uses the standard library, the C++ code uses OpenSSL and libsodium.
