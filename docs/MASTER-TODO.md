# P2P-AI Master TODO

Baseline: 2026-11-04.
- Compose gateway/web/ollama healthy.
- All gateway and most node tests pass.
- Node C++ blocked by missing compiler.
- Docker e2e must become node-first.

## P0
- [x] Install C/C++ compiler and run Node C++ tests (WinLibs GCC 16.2.0, 25 p2pnode tests passed).
- [ ] Restore or document CI workflow.
- [ ] Verify real Ollama with a pulled model.
- [ ] Keep generated artifacts untracked.

## Runtime C++
- [x] C++ runtime tests pass after WinLibs PATH and 1MB send chunk (8/8, including integration previously failing at TCP CWE-400 deadline).
Goal chain: node -> Ollama -> gateway -> web.
- [ ] Add node service to docker-compose.yml using deploy/Dockerfile.node.*.
- [ ] Generate node configs and identity seeds outside source control.
- [ ] Pull required model into Ollama before node registration.
- [ ] Start gateway, then node, then web.
- [ ] Update compose-smoke.py for node-first e2e.
- [ ] Verify gateway sees models from node heartbeat, not direct Ollama.
- [ ] Gate or document gateway->Ollama direct access as fallback-only.

## P2 Core functionality
- [ ] Go gateway missing OpenAI/Ollama endpoints listed in NEXT_TODO.
- [ ] Per-user key mode for web frontend.
- [ ] Rust mTLS and shared-state parity.
- [ ] Python/TS gateway shared state parity.
- [ ] All nodes against real Ollama.
- [ ] Windows CPU utilization in Go/Rust/C++.
- [ ] Node key file ACLs on Windows.
- [ ] Python node GUI launch.

## P3 Security and release gates
- [ ] Run gitleaks after each dependency change.
- [ ] Run CVE/dependency scans after installs.
- [ ] Pin all new image packages and lock hashes.
- [ ] Scan release artifacts and document scanner bypasses.

## P4 Distributed model (later)
- [ ] Head binary / gateway integration for sharded inference.
- [ ] Two-machine tail-stage / StageHead test.
- [ ] llama.cpp, CUDA, ROCm, Vulkan, Metal support.
- [ ] Hardware vectors for node recommendation logic.
- [ ] Sharded model tests and failure modes.

## P5 Planned file, workspace, and peer capability expansion (future)
- [ ] Signed gateway-to-node workspace/archive command transport.
- [ ] Generated artifact ZIP discovery, export, and download APIs.
- [ ] Wire workspace IDs and artifacts to chat, Jobs, SSE events, and Web UI.
- [ ] Peer-reported capability and language/toolchain discovery with server-side validation.
- [ ] Rich command execution evidence: exit code, stdout, stderr, generated files, runtime metadata.
- [ ] Language-aware peer routing without trusting peer self-reported capability.
- [ ] Pre-bundled language and runtime Docker image variants.
- [ ] Public aggregate gateway/network and artifact download workflow.

## Verification protocol
1. Narrowest component tests.
2. test-all.ps1 affected scope.
3. Node-first Docker e2e.
4. Security scans.
5. Update docs/changelog/security log.


