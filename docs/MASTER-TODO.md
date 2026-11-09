# P2P-AI Project To-Do and Goals

One list of every open goal in the project, collected from all 122 Markdown files in the repository on 2026-11-07
(root files, `docs/`, `docs/features/`, `docs/commands/`, `docs/configuration/`, `docs/files/`, `P2P-AI-Gateways/`,
`P2P-AI-Nodes/`, `P2P-AI-Distributed/` (then `distributed-ai-model-network/`), `p2p-ai-model-network/`, `deploy/`, `scripts/`). Each item names the
document it came from, so it can be checked against the detail there. The scan method and the list of source documents are
at the end ([Scan record](#scan-record)).

- **Detailed test plan and release gates:** [../NEXT_TODO.md](../NEXT_TODO.md) (gates G0-G9, test vocabulary, evidence format).
- **Product roadmap (phases):** [platform-roadmap.md](platform-roadmap.md). Other roadmaps are listed in its section 0.
- **Requirement status:** [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md). **Release checklist:** [production-readiness.md](production-readiness.md).

Legend: `[x]` done, with the evidence named · `[~]` partly done · `[ ]` open. An item is `[x]` only when code exists, a
test covers it and the test was run on a named machine (the NEXT_TODO truth rule).

## Where we are (2026-11-08)

- [PR #37](https://github.com/Shatoshinakamoto/P2P-AI/pull/37) was merged on 2026-11-08: `main` (`72c1954`) builds again and has the bridge-less layout, Docker-verified with all five node languages.
- Next on top of it (2026-11-08): admin approval of nodes with approved hardware limits, and node images that report their real hardware (PR #38, merged). See section 1.
- Then (2026-11-08): structured logs and request ids in the Go gateway (section 8), gateway-signed execution plans for the distributed runtime (section 10), and four out-of-date docs rewritten (section 14). PR #39 (merged), Docker-verified on the maintainer's PC with all five node images (193/0 each) and the plan-signing checks in the gateway image (8/0).
- First passing real-Ollama Docker run: `python scripts/p2p.py docker-p2p --model llama3.2:1b`, 201 PASS / 0 FAIL, on the maintainer's Windows 11 / Docker Desktop host (run 5). Path: gateway → NodeBridge → Python node → provider-local Ollama, with network-isolation, outage and recovery checks and the authenticated web smoke.
- The Go gateway now accepts nodes directly on its own node port (built-in node attachment, commit `34121eb`). Tested with unit tests, a local run of the real gateway binary with all five real node binaries, and Docker with each of the five node images (189/0 each, 2026-11-07).
- GitHub Actions minutes are used up (2026-11-02). Every test run is manual, on the maintainer's machine.

## Who is working on what (2026-11-08)

The open items are split into parallel work streams, one per section, so two streams never change the same thing. Each
stream opens its own small pull requests and ticks its items here when they merge.

| Sections | Work stream |
|---|---|
| 1 | Peer-node setup for compute suppliers (public gateway node port over TLS, two-host test, replicas) |
| 2 and 10 | Production readiness: test gates, the Docker test runs on the maintainer's PC, sharded inference |
| 3 (API routes, model catalog) | Gateway API routes |
| 3 (Prometheus metrics in the Python, TypeScript and Rust gateways), 3 and 5 (GUIs), 11, 12, 13, 14 | This to-do list: the items no other stream covers |
| 4 | File uploads, workspaces and MCP |
| 5 | Node hardening |
| 6 | Model scheduling and provisioning |
| 7 | Web app security |
| 8 and 9 | Signed production releases, operations |

Big items that need their own stream once they start: the gateway admin GUI (section 3), the node GUI and tray app
(section 5), and platform phases 2 to 7 (section 11).

## 1. Gateway ↔ node connection and the container layout (maintainer goal, 2026-11-07)

Goal: in development, only **gateway, p2p-node, ollama and web** containers. In production, a person who supplies compute
runs only **p2p-node and ollama** and points the node at a gateway somewhere else on the network.

- [x] Go gateway does what NodeBridge did, in process: node listener `GATEWAY_NODE_LISTEN` (8090), Ed25519 command signing with its own key, NODE-SPEC hello/auth/heartbeat/events/results, chat and streaming through attached nodes (`34121eb`; 14 tests in `node_attach_test.go`; local five-language run). (CHANGELOG 2026-11-07)
- [x] Gateway generates its node-signing key owner-only and publishes only the public key to a file (`GATEWAY_NODE_PUBKEY_FILE`) for nodes to mount. (SPEC.md)
- [x] Enrollment token required for a node to attach; `enroll_token_file` read by all five nodes. (NODE-SPEC section 10)
- [x] Compose: `bridge` and `bridge-keygen` removed from `docker-compose.yml` and `deploy/compose.yml`; gateway listens on 8080 (API) and 8090 (nodes) and joins `provider_control`; the `gateway_pub` volume is mounted read-only in the node at `/keys/gateway_public_key_hex`. The token is a Compose secret file in the peer-node file and an environment value in the dev stacks (moved to a tmpfs file by the entrypoint). Config-validated for every profile and node language. (maintainer request 2026-11-07)
- [x] PostgreSQL as an optional, off-by-default profile (`--profile postgres`): non-root, no capabilities, read-only root, password from a secret file (`python deploy/generate_env.py --postgres`), SCRAM-SHA-256, internal network only. Nothing connects to it yet. Verified on Linux Docker Engine 2026-11-08. (maintainer request 2026-11-07: "ignore the postgres but optionally include it"; docs/configuration/docker-compose.md)
- [x] Peer-node Compose file `deploy/peer-node/compose.yml`: `p2p-node` + `ollama` only, `https://` gateway required, token as a secret file, optional CA and pin. (docs/configuration/peer-node-compose.md)
- [x] Node images for every language (`deploy/Dockerfile.node.<lang>`) use one entrypoint, `deploy/node-native-entrypoint.sh`, that builds the node config from environment variables, including the enrollment token file. Run in front of the five real node binaries. (docs/commands/node-entrypoint.md)
- [x] Gateway container back to least privilege: no added capabilities, read-only root filesystem, tmpfs, in both Compose files. (CLAUDE.md section 3; docs/configuration/docker-compose.md)
- [x] Docker test (`--node-lang`), network checker (sidecar probes) and `deploy/smoke.py` reworked for the layout without a bridge. (maintainer request)
- [x] Docker run with each of the five node languages against real Ollama: 189 PASS / 0 FAIL for each of the Python, Go, Rust, TypeScript and C++ nodes (python, rust, typescript, cpp on `2d30100`; go on `f8a9305` after the musl regex fix), Windows 11 / Docker Desktop. Linux Docker Engine still open (section 2). (NEXT_TODO 0.6, A7, A9; STATUS.md)
- [ ] Stack e2e check equivalent to the maintainer's local `e2e_check.py` against the Compose stack (the host `matrix` still uses NodeBridge). (maintainer request)
- [x] Plain-language explanation of how a node finds and joins a gateway: DEPLOYMENT.md "How a node joins a gateway, in plain words", README.md, `docs/configuration/peer-node-compose.md`. (maintainer request)
- [x] NodeBridge marked legacy, kept only for the Python, TypeScript and Rust gateways (its README says so). ADR written: ADR-017 in [DECISIONS.md](DECISIONS.md), option A accepted by default 2026-11-08 (no answer within 5 minutes): retired from deployments, frozen and test-only, deleted once the other gateways attach natively or the host matrix stops needing it. The maintainer can still pick another option. (NEXT_TODO 1.4, 8.1)
- [x] Nodes declare their real hardware: the image entrypoint reports the container's cgroup CPU and memory limits (else the node detects them) and takes `P2P_NODE_CPU_CORES`, `P2P_NODE_RAM_GB` and `P2P_NODE_GPUS`; the fixed 2 cores / 4 GB / no GPU is gone. Docker run with all five images, 193/0 each. (docs/commands/node-entrypoint.md, 2026-11-08)
- [x] Public gateway Compose file `deploy/gateway/compose.yml`: TLS on the API and the node port, node port published, API on loopback, approval on by default, least privilege. Passes the one-host TLS test. (DEPLOYMENT.md production checklist; docs/configuration/gateway-compose.md, 2026-11-08)
- [ ] Gateway secrets as files (`GATEWAY_*_FILE`), so `deploy/gateway/compose.yml` can use Compose secrets instead of environment values. `TODO(security)` (docs/SECURITY-LOG.md 2026-11-08)
- [x] One-command setup for compute suppliers: `deploy/peer-node/setup.sh` and `setup.ps1` (validate, check the gateway key over TLS, write files with safe permissions, download the model, start). (docs/commands/peer-node-setup.md, 2026-11-08)
- [x] Removed `deploy/Dockerfile.gateway.fixed` and `deploy/entrypoint.sh` from the "Push" commit: nothing built or ran them, and the entrypoint changed ownership as root. (2026-11-08)
- [~] Two-host test: node on one machine, gateway on another, over TLS with a real certificate. Plan: [testing/two-host-tls-test-plan.md](testing/two-host-tls-test-plan.md). Stage 1 (one Linux host, separate Compose projects, test CA and pin, `scripts/peer-node-tls-test.sh`) passed 2026-11-08; stages 2 (LAN, private CA) and 3 (two networks, public CA) to run. **Pending, the maintainer runs it manually** (decided 2026-11-08): steps in [two-host-tls-test-plan.md, Steps](testing/two-host-tls-test-plan.md#steps), pass criteria and where to record results in the same file. (NEXT_TODO 0.4, P0.4; production-readiness Transport)
- [ ] `scripts/peer-node-tls-test.sh` with the Dockerfile-built images on a Linux machine with normal network access (the 2026-11-08 run used binaries copied onto the same base images). **Pending, the maintainer runs it manually** (decided 2026-11-08): `scripts/peer-node-tls-test.sh` without `--no-build`, see [commands/peer-node-tls-test.md, Examples](commands/peer-node-tls-test.md#examples); record the run in its Results table. (docs/commands/peer-node-tls-test.md)
- [ ] Windows: a full `setup.ps1` start on Docker Desktop against a real gateway (the 2026-11-08 run checked everything up to writing the files and `docker compose config`). **Pending, the maintainer runs it manually** as part of stage 2 of the two-host plan (the Windows PC as the node, step 5). (docs/commands/peer-node-setup.md)
- [x] Design for several gateway replicas with attached nodes: [features/gateway-replicas.md](features/gateway-replicas.md). Phase 0 (one replica for the node port) is the supported setup. (2026-11-08)
- [ ] Replicas phase 2: pending hellos, sessions, command queues and job events in Redis, so any replica serves any node (design section 3).
- [x] Per-node admin approval with approved hardware limits in the Go gateway: `GATEWAY_NODE_REQUIRE_APPROVAL`, `GATEWAY_NODE_APPROVALS_FILE`, `/v1/admin/nodes/{attached,approve,approved/{peer_id}}`. `deploy/compose.yml` smoke with approval on, 16/16 with each of the five node images on Windows Docker Desktop. (docs/features/node-approval.md, 2026-11-08)
- [ ] Hardware attestation (signed GPU reports or similar), so approved limits are not only an operator's judgment. (docs/features/node-approval.md limitations)
- [ ] Replicas phase 1: share node approvals across gateway replicas (Redis) and one command-signing key for all replicas with a start-up check. (docs/features/node-approval.md limitations; features/gateway-replicas.md section 3)

## 2. Testing and release gates

- [x] C/C++ compiler installed on the maintainer's machine; Node C++ tests pass (WinLibs GCC 16.2.0). (previous MASTER-TODO)
- [x] Real Ollama with a pulled model, node-first Docker run, gateway sees models only from the node heartbeat, direct Ollama disabled (`GATEWAY_P2P_ONLY`, direct mode only in `docker-compose.direct.yml`): Windows run 5, 201/0. (CHANGELOG 2026-11-07)
- [x] Generated build and test logs kept out of git (`.gitignore`, removed in `7daf652`). (CHANGELOG 2026-11-07)
- [x] PR #37 merged 2026-11-08 (`main` at `72c1954`), so `main` builds again. (maintainer)
- [~] Node identity seeds created by the node in its own volume; `deploy/node-config.json` still holds a public key from one particular run. (docs/SECURITY-LOG.md 2026-11-07)
- [~] Write down the manual test procedure that replaces CI while Actions minutes are unavailable; turn CI back on when they return. Written 2026-11-08: [manual-test-procedure.md](manual-test-procedure.md) (CI job to command map, PC suites, run rules, bundle transfer, one-at-a-time queue). Open: turn CI back on when minutes return. (previous MASTER-TODO P0)
- [ ] Same Docker run on Linux Docker Engine, and on a clean checkout on Windows and Linux. (NEXT_TODO P0.4, A7)
- [x] Machine-readable test report (JSON or JUnit) with commit, OS, tool versions, model digest and backend. Done 2026-11-08 as JSON for `docker-node`, `docker-p2p` and `docker-sharded` (`--report`, [commands/p2p-test-report.md](commands/p2p-test-report.md)); JUnit can be added when CI returns. (NEXT_TODO P0.2, P0.4)
- [~] Request attribution: one correlation id seen in gateway, node and Ollama for a test request. The Go gateway logs a request id and the job id and sends the id to HTTP nodes (2026-11-08); nodes do not log it yet. (NEXT_TODO P0.2, A3)
- [~] Streaming, Ollama `/api/generate` and cancellation in the Docker test. (NEXT_TODO P0.2) Added to `deploy/smoke.py` 2026-11-08: SSE and NDJSON streams of all four inference APIs, and dropped streams freeing the key's and the node's slots, proved against the mock's slow stream; 28/28 natively with the real gateway and the Python, Go, Rust and TypeScript nodes; in Docker, `deploy/compose.yml` with the Python node 28/28 (33/33 with approval on). Open: the real-model Docker run ([commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md)).
- [x] Negative tests in Docker: bad signature, wrong key, expired or replayed command, unknown model, stale node. (NEXT_TODO P0.2) `scripts/p2p.py docker-negative` added 2026-11-08: a test-only rogue gateway sends a real node 14 forged or disallowed commands, which it must refuse with the NODE-SPEC code while only the two valid jobs reach Ollama; rogue-node attacks on the gateway's node port are refused; a stale node's job fails within the heartbeat timeout. 35/35 natively with all five nodes, 35/35 in cloud Docker with the Python node, 9 of 9 mutants caught; two more cases (no `signature_hex`, upper-case nonce replay) after PR #44 make it 37 checks. Done 2026-11-09: 37/37 in Docker on the PC with all five node images ([commands/p2p-docker-negative.md](commands/p2p-docker-negative.md)).
- [x] Restart and key-rotation tests for node and gateway. (NEXT_TODO P0.2) `scripts/p2p.py docker-restart` added 2026-11-08: five phases (before, gateway restarted, gateway key rotated, node restarted, node key rotated) check stable identity and new sessions, API keys kept across a gateway restart, a node refusing every job of a gateway key it was not given (5xx, nothing reaches Ollama), a new peer after a node key rotation with the old record offline, and no job replayed across a restart. 34/34 in cloud Docker with the Python node and natively with all five nodes. Done 2026-11-09: 34/34 in Docker on the PC with all five node images ([commands/p2p-docker-restart.md](commands/p2p-docker-restart.md)).
- [ ] Real browser (Playwright) test through the P2P route, including that the browser cannot reach Ollama. (NEXT_TODO P0.3, A5)
- [ ] Host matrix: 4 gateways × 5 nodes against real Ollama (last run 2026-11-01, before the P2P-only changes); then the same in Docker. (NEXT_TODO P1.2, A10)
- [~] Multi-node test: two or more nodes with different models; scheduler picks the right one and fails over. (NEXT_TODO 0.4, G6) `scripts/p2p.py docker-multi` added 2026-11-08: two nodes with their own mock Ollamas; a model goes only to a node that offers it, the gateway fails over when a node's Ollama fails and fails closed when no other node offers the model, a stopped node leaves routing, and a restarted node keeps its identity. Docker in the cloud container with Python nodes: all four phases pass; 4 gateway and harness mutants and 5 runner mutants caught ([commands/p2p-docker-multi.md](commands/p2p-docker-multi.md)). Open: the other node languages in Docker, overload (a node at its in-flight limit), more than two nodes.
- [~] Runner options `--logs`, `--backend cpu|gpu`, `--no-pull`, `--report`; `doctor` checks; Docker Desktop WSL2 detection. `--report`, `--logs`, the doctor's Docker daemon check and the WSL 2 / Hyper-V detection done 2026-11-08 ([commands/p2p-test-report.md](commands/p2p-test-report.md)). Open: `--backend gpu` (needs GPU reservations in the Compose files) and `--no-pull`. (NEXT_TODO P0.4)
- [ ] Load, soak (24 h) and chaos tests. (NEXT_TODO section 6; production-readiness)
- [~] Fuzz the JSON, frame, GGUF and compression decoders. Done for the C++ runtime on 2026-11-08: six fuzz targets cover plans, frames, message bodies, GGUF, decompression, plan and trust files and command lines, as ctest replays plus libFuzzer with ASan and UBSan ([commands/runtime-fuzz-targets.md](commands/runtime-fuzz-targets.md)). They found a GGUF over-allocation, now fixed. Go gateway also done on 2026-11-08: five fuzz tests for chat requests, plan requests, node-port messages, node results and Redis records ([features/fuzz-testing.md](features/fuzz-testing.md)). Open: the Python, TypeScript and Rust gateways, the five nodes, and a CI job for coverage-guided runs once Actions is back. (NEXT_TODO section 6)
- [~] Cap generated tokens per request: neither the gateways nor the nodes bound `max_tokens` / `num_predict` (Ollama's -1 means no limit); only the job timeout does. Gateway side done in the Go and Python gateways by PR #45 (`GATEWAY_MAX_OUTPUT_TOKENS`, option ranges) and checked by `FuzzParseChatRequest`; TypeScript and Rust in PR #71; node side handed to section 5. (found by the Go fuzz work, 2026-11-08)

## 3. Gateway API and features

- [~] Missing API routes: `/v1/embeddings`, `/v1/completions`, `/api/show`, `/api/ps`, `/api/pull` (as an authorized node operation), `/api/embed*`. **All four gateways done** 2026-11-08 (Go and Python, then TypeScript and Rust; unit tests, [features/gateway-api-routes.md](features/gateway-api-routes.md)). Open: a Docker run with a real embedding model. (REQUIREMENTS R-009, R-020; NEXT_TODO P2)
- [~] Live `GET /v1/models` catalog filtered by what the key may use, with stable ids and stale-node expiry. **All four gateways done** 2026-11-08: per-key model allow-lists, ETag, `GET /v1/models/{id}`. Open: Hermes accepted end to end on a real install. (NEXT_TODO 0.5; GO_FILE_AGENT_HERMES_API.md)
- [~] Generation options validated and output length capped (`GATEWAY_MAX_OUTPUT_TOKENS`). **All four gateways done** 2026-11-08. Open: a node-side bound. (features/gateway-api-routes.md section 2.7)
- [ ] NODE-SPEC embedding command (and support in the five nodes), so attached nodes can serve `/v1/embeddings`; a node metadata command for `/api/show`. (features/gateway-api-routes.md section 6)
- [ ] Nodes keep heartbeating while a `load_model` pull runs (the Python node handles commands inside its heartbeat loop, so it drops out of routing during a download). (features/gateway-api-routes.md section 6)
- [x] Prometheus metrics in the Python, TypeScript and Rust gateways, same metric names and labels as Go: `GET /metrics` behind `GATEWAY_METRICS_TOKEN` in all four; unit and e2e tests in each language (2026-11-08). (features/gateway-metrics.md)
- [ ] Redis Sentinel and Cluster URLs. (features/gateway-shared-state.md)
- [ ] Rust gateway native TLS and header-read timeouts. (P2P-AI-Gateways/docs/SECURITY-LOG.md, LATENCY-SECURITY.md)
- [ ] Python gateway streams lower-tier progress like the others. (REQUIREMENTS R-015)
- [ ] ETA accuracy check; quality check of tier output against the original prompt. (REQUIREMENTS R-012, R-015)
- [ ] Per-peer compression negotiation; zstd and lz4 outside the C++ runtime; adaptive compression. (REQUIREMENTS R-042; features/compression.md)
- [ ] Separately sandboxed gateway tool executor (design only). (REQUIREMENTS R-023)
- [x] Gateway admin GUI (Go gateway): config wizard, cluster map, live job view, presets, node approval controls; deny-by-default admin guard. (docs/features/gateway-admin-gui.md, 2026-11-08)
- [ ] Gateway admin GUI follow-ups: same page for the Python, Rust and TypeScript gateways; optional admin source-address allow-list; job list across replicas; usage charts and audit log view (gui-roadmap phase 3). (docs/features/gateway-admin-gui.md section 6)

## 4. Files, workspaces, agents and MCP

From [GO_FILE_AGENT_HERMES_API.md](GO_FILE_AGENT_HERMES_API.md) section 16 and [features/file-attachments-and-agentic-workspaces.md](features/file-attachments-and-agentic-workspaces.md):

Design record and delivery order (slices A-H): [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md).

- [~] Upload sessions (multipart, resumable), quotas, checksums, quarantine and scanning state, owner and project access control, durable blob storage. Done in the Go gateway (slice A, [features/upload-sessions.md](features/upload-sessions.md)): sessions, quotas, SHA-256 per part and file, type allow-list, clamd quarantine, owner checks; unit and HTTP tests plus a local run of the real binary (2026-11-08). Project access control done (slice C, [features/projects-and-workspaces.md](features/projects-and-workspaces.md)). Open: shared storage for several replicas, a Docker run.
- [~] Artifact registry, authenticated downloads with Range, ZIP export, download button in the web app. Range/HEAD/ETag downloads done (slice A). Artifact registry, `GET /v1/jobs/{id}/files`, ZIP export with `SHA256SUMS` and export expiry done (slice B, [features/artifacts-and-exports.md](features/artifacts-and-exports.md)); unit and HTTP tests, mutation checks and a local run (2026-11-08). Open: web download button (needs per-user web keys, section 7) and jobs that produce artifacts (slice D).
- [~] Project and session workspaces: manifests, snapshots, node affinity, failover. Projects with owner, editor and viewer roles, versioned manifests with optimistic concurrency, snapshots, restore, project ZIP export and session records done in the Go gateway (slice C, [features/projects-and-workspaces.md](features/projects-and-workspaces.md)); unit and HTTP tests and mutation checks (2026-11-08). Copying a workspace version to a node done (slice D1, [features/node-workspace-sync.md](features/node-workspace-sync.md)): the node that holds the previous copy is preferred. Open: failover of a running job to another node and bringing node changes back (slice D2), session history (slice E2).
- [~] Signed gateway-to-node workspace and archive commands; workspace changes during inference. Done (slice D1, [features/node-workspace-sync.md](features/node-workspace-sync.md)): signed `workspace_materialize` and `workspace_drop` to the Go node with per-command fetch grants and end-to-end digest checks, and a policy gate on every Go node workspace and archive command; unit and HTTP tests, mutation checks, a local run of both binaries (2026-11-08). Keep-list on every node session and drop on move done (slice D2a, 2026-11-08). Deltas back to the gateway with version checks done (slice D2b, 2026-11-08: `workspace_delta`, `POST /v1/projects/{id}/workspace/sync/delta`, per-path merge, conflicts commit nothing). Open: workspace changes during inference, which come with write tools in agent runs (slice E2).
- [~] Durable agent runs: events, cancellation, deadlines, tool approvals, artifact tracking. Done in the Go gateway (slice E1, 2026-11-08, [features/agent-runs.md](features/agent-runs.md)): `/v1/agents/runs` with the read workspace tools, run records and event logs on disk, SSE with `Last-Event-ID` replay, cancellation, deadlines, the run's tool policy checked at creation and before each call, key, project role, rate limit and quota re-checked at every step, caps on steps, tool calls, context, results and stored runs, `gateway_restarted` after a restart; `GATEWAY_AGENT_RUNS`, off by default; unit and HTTP tests and mutation checks. Write tools with approvals done (slice E2, 2026-11-09): editors may name the write tools, every write call waits for an approve of the run's key with the digest of the arguments shown (`/v1/agents/runs/{id}/approvals`), reject and expiry go back to the model, role and access re-checked after the decision; unit and HTTP tests, mutation checks and a cloud Docker run. Open: artifact tracking (with slice G).
- [x] Node.js MCP host supervised by Go, fixed tools only; authenticated remote MCP endpoint on the gateway for Hermes. Done (slice F1, 2026-11-08, [features/node-workspace-tools.md](features/node-workspace-tools.md)): the `fs-workspace` toolkit (eight file tools, no npm packages) embedded in the Go node and run under the Node.js permission model with a pinned manifest, timeouts, caps and restart on crash; signed `workspace_tool`, feature `tools_v1`, config `mcp_host` (off by default); JS and Go tests, mutation checks and a run in the hardened container. Done (slice F2, 2026-11-08): Go gateway routes `GET /v1/projects/{id}/workspace/tools` and `POST …/workspace/tools/{tool}` (viewers read tools, editors write tools; the gateway's own tool table and a runner per tool kind, `sandbox` reserved for the sandbox runner; `GATEWAY_WORKSPACE_TOOLS`, off by default). Done (slice F3, 2026-11-08): the Go node image ships Node.js 22 (official `node:22-alpine`, pinned by digest, package managers removed) and the Compose files pass the tool settings through from `.env`. Agent runs use the read tools (slice E1) and the write tools behind approvals (slice E2). Done (slice G, 2026-11-09, [features/remote-mcp-endpoint.md](features/remote-mcp-endpoint.md)): remote MCP endpoint `/v1/projects/{id}/mcp` on the Go gateway (Streamable HTTP, tools only, sessions bound to one key, project and access value, read-only unless an editor asks for write access, `GATEWAY_MCP_ENDPOINT` off by default); tests, mutation check and a cloud Docker check with the MCP Python SDK.
- [~] Text extraction, search, optional malware scanning, retention and deletion. Optional clamd scanning done (slice A). Retention and deletion done in the Go gateway (slice H1, [features/retention-and-data-deletion.md](features/retention-and-data-deletion.md)): file and job-output retention (off by default), operator summary and purge of a key's data, orphaned-project list and ownership transfer; unit and HTTP tests, mutation checks and a local run (2026-11-08). Open: text extraction and search (slice H2, on the node with slice F).

## 5. Nodes

- [x] Rust node: CA file, client certificate (mTLS) and pin. (P2P-AI-Nodes/README.md; NEXT_TODO P1.3) Done 2026-11-08: rustls, [features/node-gateway-tls.md](features/node-gateway-tls.md).
- [ ] C++ node: TLS on Windows/MinGW, or a documented TLS sidecar. (P2P-AI-Nodes/CPP/README.md; features/node-gateway-tls.md)
- [x] C++ node: owner-only ACL on the identity key file on Windows. (P2P-AI-Nodes/docs/SECURITY-LOG.md) Done 2026-11-08: [features/node-windows-hardening.md](features/node-windows-hardening.md).
- [x] Go, Rust, Python, TypeScript nodes: owner-only ACL on the identity key file on Windows. Done 2026-11-08 (NODE-SPEC 2.1, [features/node-key-file.md](features/node-key-file.md), PR #44); the Windows tests passed on the owner's Windows 11 PC in all four languages.
- [x] Windows CPU utilization in the Go, Rust and C++ nodes (reads 0 today). (P2P-AI-Nodes/README.md; REQUIREMENTS R-006) Done 2026-11-08 in all five nodes: NODE-SPEC 8.1.
- [ ] Gateway certificate: backup pin and CRL/OCSP or short-lived certificates. (features/node-gateway-tls.md)
- [x] Same graceful shutdown, cancellation, retry and reconnect behaviour in every node. (NEXT_TODO P1.3) Done 2026-11-08: NODE-SPEC 11, [features/node-lifecycle.md](features/node-lifecycle.md).
- [x] Local policy enforced in every node: CPU, GPU, RAM, VRAM, temperature, queue; reject gateway overcommit. (NEXT_TODO P1.3) Done 2026-11-08: NODE-SPEC 4 and 8.2, `max_ram_util_pct`, [features/node-resource-admission.md](features/node-resource-admission.md).
- [x] Cap generated tokens per job in every node (`max_output_tokens`, always sent as `num_predict`). Found by the gateway fuzz tests. Done 2026-11-08: NODE-SPEC 7, [features/node-output-token-cap.md](features/node-output-token-cap.md).
- [x] `ollama_url` policy so a node cannot be pointed at host metadata or other remote hosts (SSRF). (NEXT_TODO P1.3) Done 2026-11-08: NODE-SPEC 10.1, [features/node-ollama-url-policy.md](features/node-ollama-url-policy.md).
- [ ] Real GPU tests for AMD, Intel and Apple (mocked today); `amd-smi` and DXGI detection. (NODE-SPEC section 8; REQUIREMENTS R-067)
- [x] Node GUI status dashboard: Node Manager, read-only, every node language (2026-11-08, [features/node-manager.md](features/node-manager.md)).
- [x] Node GUI tray app: start/stop of the node, settings form, enrollment token, log viewer (2026-11-08, [features/node-manager.md](features/node-manager.md)).
- [x] Node Manager on Windows: stop the node gracefully (start it in its own process group and send `CTRL_BREAK_EVENT`, then kill after the timeout). Done 2026-11-08 in PR #65: `p2pmanager/supervisor.py` attaches to the node's hidden console when the manager is windowed, stops hard only if the request cannot be delivered; the frozen smoke test checks it. (features/node-lifecycle.md section 6)
- [x] Node GUI installer for Windows (checksums, optional code signing): PR #65 (`P2P-AI-Nodes/Python/packaging/windows/`, docs/features/node-windows-installer.md). Built, silently installed, smoke-tested and uninstalled on the maintainer's Windows PC 2026-11-09 (Inno Setup 6.7.3, Python 3.12). (REQUIREMENTS R-066)
- [ ] Node GUI packages for macOS and Linux; look at the tray icon on a real desktop (Windows and Linux) and click through the Windows installer wizard once. (P2P-AI-Nodes/docs/GUI-PLAN.md; gui-roadmap.md; REQUIREMENTS R-066)
- [x] Installer or one-command setup for compute suppliers: `deploy/peer-node/setup.sh` / `setup.ps1` (2026-11-08). Packaged installers (tray app, signed release packages) stay with the node GUI item above and platform phase 6. (REQUIREMENTS R-001; platform-roadmap section 5; docs/commands/peer-node-setup.md)

## 6. Models and scheduling

From [../NEXT_TODO.md](../NEXT_TODO.md) section 4:

- [x] Model identity by SHA-256 digest; tags are display names only. Go gateway model catalog (`GATEWAY_MODEL_CATALOG_FILE`, [features/model-catalog.md](features/model-catalog.md)): pinned digests, unlisted models 404, nodes with another digest excluded; unit tests and a real-binary run in the cloud container 2026-11-08 (`deploy/compose.yml` settings with the Go node and approval on, smoke 27/27 with and without a catalog on `7eacd7c`, tag swap refused); PC Docker run 2026-11-09 on `0a4ba3d`: `docker-p2p` with the Python node 233 PASS / 0 FAIL. The model lists, `/api/show`, embeddings and admin `/api/pull` follow the catalog too. The Python, TypeScript and Rust gateways read the same file since 2026-11-09 (there only the local Ollama can prove a digest; [features/model-catalog.md](features/model-catalog.md) section 2.1): unit tests in each, conformance suite 129/129 each (also against the built images), and mutation checks.
- [~] Safe model provisioning: allow-listed sources, signed typed "prepare model" command, disk quotas, resumable downloads. Gateway side in the same change: allow-listed registry hosts, signed `load_model` auto-provisioning (`GATEWAY_MODEL_AUTO_PROVISION`) with back-off; admin `/api/pull` signs only the pinned digest under a catalog. Disk quotas and resumable downloads are node-side (section 5; Ollama resumes pulls).
- [x] Node states (provisioning, ready, busy, draining, quarantined); per-device free and reserved VRAM, never summed across peers. Go gateway `scheduler.go`, unit and HTTP tests 2026-11-08 ([features/gateway-scheduler.md](features/gateway-scheduler.md)); Docker run on the maintainer's PC 2026-11-08 (`1613a25` on main `0980834`): `docker-p2p --model llama3.2:1b` with the python and go node images 207/0 each, `deploy/compose.yml` with the Go node and node approval on 23/23. With Redis (`GATEWAY_REDIS_URL`), operator drain, quarantine and clear reach every replica (2026-11-09, section 2.8 of the scheduler guide); the automatic quarantine stays per replica. The Python, TypeScript and Rust gateways keep their simpler picker.
- [x] Scheduler scoring by fit, free memory, model affinity, measured speed, queue and failure rate, with an explanation of each choice. Same change (Go gateway): `POST /v1/admin/scheduler/explain`, `schedule` on admin job reads; same Docker run.
- [~] Reservations so concurrent requests cannot over-allocate VRAM; unload policy and idle TTL. Same change (`GATEWAY_MODEL_IDLE_TTL_SEC`, signed `unload_model` to attached nodes); same Docker run. Long-context requests reserve their KV-cache memory on the model's device (`GATEWAY_KV_CACHE_RATIO`, `GATEWAY_DEFAULT_CONTEXT_TOKENS`; [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.7), unit tests 2026-11-08, PC Docker run 2026-11-09 (`a22163e`, `docker-p2p` with the Python node 233 PASS / 0 FAIL). With several replicas (`GATEWAY_REDIS_URL`), running requests' memory on shared HTTP-registered nodes and operator drain/quarantine/clear are shared through Redis (section 2.8, 2026-11-09; unit and real-Redis tests, PC Docker run on `e542b41` 233 PASS / 0 FAIL). Open: attached nodes across replicas (replicas phase 2).
- [ ] Exercise the apex cluster with a real 64 GB+ fleet. (REQUIREMENTS R-005)

## 7. Web app

- [x] Per-user gateway credentials instead of one shared service key. Done 2026-11-08, features/per-user-gateway-keys.md. (production-readiness; NEXT_TODO P0.3)
- [x] MFA; written evaluation of Argon2id versus the current scrypt. Done 2026-11-08: features/mfa.md, features/password-hashing.md (Argon2id now the default). (production-readiness AuthN/Z; REQUIREMENTS R-054)
- [x] CSP without `unsafe-inline` (nonces). Done 2026-11-08, features/content-security-policy.md. (p2p-ai-model-network/docs/WEB_PLATFORM.md)
- [x] Read-only root filesystem for the web container (tmpfs for `.next/cache`). Done 2026-11-08 (configuration/docker-compose.md)
- [x] Web health separate from inference health (gateway, peer and model readiness). Done 2026-11-08, features/health-endpoints.md.
- [x] Guided onboarding page and "how to support the network" page; per-project instructions in chat projects. (REQUIREMENTS R-030, R-031, R-036) Done 2026-11-08: `/app/welcome`, public `/support`, `X-P2P-Project` on the compatible APIs ([features/onboarding.md](features/onboarding.md), [features/support-page.md](features/support-page.md), [features/project-instructions.md](features/project-instructions.md)).
- [x] Replace the experimental `node:sqlite`, or record it as an accepted risk. Done 2026-11-08: kept, ADR-018 in [DECISIONS.md](DECISIONS.md) and SECURITY-LOG. (WEB_PLATFORM.md)

## 8. Operations and observability

- [~] Structured JSON logs with request, job, node and model ids; never prompts, keys or seeds. Done for the Go gateway (`GATEWAY_LOG_FORMAT=json`, access log, `X-Request-Id`; features/gateway-structured-logs.md, 2026-11-08). Open: the other gateways, the nodes (log the request id they receive) and the web app. (NEXT_TODO 0.4, section 6; gateway-metrics.md)
- [ ] OpenTelemetry tracing from web to gateway to node to Ollama. (NEXT_TODO section 6)
- [x] Automated backup and restore of gateway state, node identity and web database. Done 2026-11-08: `scripts/backup.py` ([commands/backup.md](commands/backup.md)), restore tested on Docker Desktop. (production-readiness Ops)
- [x] Container checks: seccomp/AppArmor where supported, resource limits on every service. Done 2026-11-08: limits on every service of the three Compose files, `scripts/compose-hardening-check.py` (static and running). (NEXT_TODO section 6)

## 9. Supply chain and release

- [ ] Verify scanner downloads with cosign and signed checksums (SHA-256 pinned today). `TODO(security)` (features/ci-security-scanning.md; REQUIREMENTS R-056)
- [ ] Per-dependency licence review from the SBOM; CLA or DCO policy for contributors. (REQUIREMENTS R-017)
- [x] Pin or otherwise control OS packages installed in Dockerfiles. Debian/Ubuntu packages come from a dated archive snapshot (`deploy/apt-install-pinned.sh`, `ARG APT_SNAPSHOT`); the Go node installs nothing; `scripts/check-dockerfile-pins.py` in CI (2026-11-08; files/os-package-pinning.md)
- [x] Review unfixed HIGH/CRITICAL image findings that `--ignore-unfixed` lets through. (docs/SECURITY-LOG.md accepted risk) Done 2026-11-09: [files/image-vulnerability-review.md](files/image-vulnerability-review.md); re-review at every release.
- [x] Fix the fixable HIGH image findings before the first release (apt CVE-2026-109518 in every Debian/Ubuntu image, zlib1g in the Python images, pip and npm in the runtime stages). Done 2026-11-09 in PR #83: the rescan of all 15 images has no fixable HIGH or CRITICAL finding ([files/image-vulnerability-review.md](files/image-vulnerability-review.md)).
- [x] Signed images (cosign), an SBOM per image, release checksums. Done 2026-11-08: `scripts/release.py` and [features/release-process.md](features/release-process.md); offline path tested on Docker Desktop. (NEXT_TODO section 6; platform-roadmap section 5)
- [ ] Run `release.py publish` / `verify --images` against a real registry (GHCR) once, and commit the maintainer's `cosign.pub` as `docs/files/release-signing-key.pub`.
- [ ] SLSA provenance attestation and multi-arch release images.
- [ ] Run gitleaks and dependency scans after each dependency change. (previous MASTER-TODO P3)

## 10. Distributed (sharded) inference

From [../P2P-AI-Distributed/CPP/docs/TODO.md](../P2P-AI-Distributed/CPP/docs/TODO.md), its ROADMAP (M1-M8) and NEXT_TODO section 5. Not to start until the P0/P1 gates pass.

- [~] Head-side driver that runs the first stage and drives the tail-stage worker: `p2p_stage_head` takes a gateway-signed plan (`plan_b64` from `POST /v1/admin/plans`) and is tested with mock stages over loopback mTLS (2026-11-08; commands/p2p-stage-head.md). A two-container Docker test with the real model and a gateway-signed plan is written (`scripts/p2p.py docker-sharded`, commands/p2p-docker-sharded.md) and waits for its first run on the maintainer's PC. Open: that run, a real-model run on two machines, and the gateway starting it for the distributed tier. (REQUIREMENTS R-007, R-050)
- [~] Gateway signs execution plans (Ed25519), with leases and a journal; the gateway never carries tensors. Signing done in the Go gateway (admin endpoint, separate plan key, shared Go/C++ vector, 2026-11-08). Open: the gateway choosing stages from attached and approved nodes (only peers at the request's trust level, public-network.md 2.4), leases, a journal of issued plans, KMS/HSM for the plan key `TODO(security)`. (NEXT_TODO P3.2; features/gateway-plan-signing.md)
- [~] Protocol version negotiation (HELLO/CHALLENGE); token streaming and cancellation over the network; error frames on the wire. Error frames done 2026-11-08: the tail signs its refusal code once the head's Open has verified, and the head reports it ([protocol-v0.2.md](../P2P-AI-Distributed/CPP/protocol/protocol-v0.2.md) section 7). Open: version negotiation in the stage Open, streaming tokens to the caller, cancellation from the caller. (runtime TODO; protocol-v0.1.md; REQUIREMENTS R-053)
- [ ] KV-cache per stage; several sessions per worker. (runtime TODO)
- [ ] Verify the GGUF loader and stage tensor loading with real model files; digest check on every worker. (runtime TODO; gguf-inference.md)
- [~] mTLS on Windows; peer identity from SAN/URI (SPIFFE style) instead of the subject CN. Identity done 2026-11-08: the peer id is the `<id>` of the certificate's one URI SAN `spiffe://<trust-domain>/peer/<id>`, the CN is ignored, and both stage binaries take `--trust-domain`. Open: Windows. (features/mtls-transport.md)
- [ ] Two-machine CPU test over a LAN, then two machines with one NVIDIA GPU each. (NEXT_TODO P3.3; runtime TODO definition of done)
- [ ] GPU backends: CUDA, then ROCm/HIP, Vulkan, Metal; evaluate llama.cpp/ggml kernels. (NEXT_TODO P3.4; REQUIREMENTS R-067)
- [ ] Later milestones: 3+ stages, tensor parallelism, faster transport (QUIC, RDMA), checkpoints and session migration. (ROADMAP M2-M6)
- [x] Runtime threat-model checklist completed (actors, assets, boundaries, controls, accepted risks). Reviewed 2026-11-08 against the code: three overclaims corrected (TLS 1.3 at the client edge, an HSM for plan keys, tamper-evident logs), each control has its evidence, and the open gaps are listed there (no Windows stage build, trust levels not in the Go and Python gateways, CI scans off, logs not tamper-evident, old dev secrets in git history). (P2P-AI-Distributed/CPP/docs/THREAT-MODEL.md)

## 11. Platform roadmap (product)

Phases are in [platform-roadmap.md](platform-roadmap.md) section 8:

- [x] Phase 1: 4-container dev stack per language and a Docker test across all languages: done in section 1 (189/0, then 193/0, with each of the five node images, 2026-11-07 and 2026-11-08).
- [x] Phase 2: nodes advertise the languages and toolchains of their image; routing by requirements (2026-11-08, [features/peer-capabilities.md](features/peer-capabilities.md)).
- [ ] Phase 2 follow-ups: ~~probe jobs~~ (done for sandbox runners 2026-11-08, [features/probe-jobs.md](features/probe-jobs.md)); signed image manifests that raise a record above `probed`; a `/v1/models` filter by requirements; records in the Python, TypeScript and Rust gateways.
- [x] Phase 3: signed job command, sandbox runner, full execution evidence (commands, exit codes, output, files); artifact upload and download through the API (2026-11-08, [features/sandbox-runner.md](features/sandbox-runner.md)).
- [ ] Phase 3 follow-ups: a download button in the web app; `run_job` in the Python, TypeScript, Rust and C++ nodes and `/v1/runs` in their gateways; ~~cancelling a run~~ (done 2026-11-08: `cancel_run`, [features/sandbox-runner.md](features/sandbox-runner.md#cancel)); ~~the sandbox service in `deploy/peer-node/compose.yml`~~ (done 2026-11-08: profile `sandbox`, `setup.sh --sandbox`) and the root `docker-compose.yml`; ~~run inputs by reference~~ (done 2026-11-08: the caller's own records, [features/sandbox-runner.md](features/sandbox-runner.md#inputs-by-reference)), then project files as inputs; a separate UID per job (or gVisor) so a job cannot touch the runner.
- [~] Phase 4: bundled developer images (`dev-core` first, Debian and UBI) with SBOM and signatures. `dev-core` images for Debian 12 and UBI 9 written 2026-11-08 and added to the release images ([features/dev-images.md](features/dev-images.md)); toolchain probe jobs built 2026-11-08 ([features/probe-jobs.md](features/probe-jobs.md)); still to do: build both unmodified on the PC, signed toolchain manifests, the `dev-web`, `dev-systems` and `dev-data` presets.
- [~] Phase 5: pre-bundled MCP toolkits in the dev images (`fs-workspace`, `exec-sandbox` first). `fs-workspace` built by the files stream (slices F1 and F2, [features/node-workspace-tools.md](features/node-workspace-tools.md)); `exec-sandbox` (`run_command`, `run_tests`) and read-only `git` (`git_status`, `git_diff`, `git_log`) built 2026-11-08 as sandbox tools on a project's node copy ([features/sandbox-workspace-tools.md](features/sandbox-workspace-tools.md)); still to do: a git write tool (commit back to the copy), `lang-<x>` analysis toolkits, the toolkit manifest in the capability record (Docker check with a real runner done: smoke 43/43).
- [ ] Phase 6: peer-node and peer-gateway release packages and installers.
- [ ] Phase 7: gateway of gateways (opt-in, scoped role, not admin) and the private operator website.
- [x] Language plan: shared conformance suite (golden frames, signed plans, API fixtures) that every language must pass. Done 2026-11-08: node golden frames in `P2P-AI-Nodes/spec/vectors.json` (read by all five nodes' tests), the Go/C++ signed-plan vector, and the gateway API fixtures in `P2P-AI-Gateways/conformance/` (129 cases, including the routes PR #71 brought to TypeScript and Rust and, since 2026-11-09, `tiered` routing; Go, Python, TypeScript and Rust all pass; run by `scripts/test-all`). ([features/gateway-conformance.md](features/gateway-conformance.md); language-roadmap.md)
- [~] Latency stage 0: measure first-token time, tokens/s, per-hop latency and queue wait before tuning. (latency-roadmap.md; REQUIREMENTS R-016) Done 2026-11-09 in all four gateways (Go, Python, TypeScript, Rust, same names): dispatch wait, time to first token, node first chunk, node-reported load, prompt evaluation and tokens/s histograms on `/metrics`; `ttft_ms` in the Go access log ([features/gateway-metrics.md](features/gateway-metrics.md)). Left: attached nodes (Go gateway) forwarding Ollama's `load_duration`, `prompt_eval_duration` and `eval_duration` in their `completed` event (today only the token count arrives, so the node-reported histograms fill only for the static local Ollama and HTTP-registered nodes; a NODE-SPEC change in all five nodes); and a first baseline run to set targets.
- [ ] Clients: CLI, SDKs (Go, then TypeScript and Python). (p2p-ai-model-network/cli, sdk READMEs; commands.md)

## 12. Public network (before strangers can join)

- [x] Trust domains (private, trusted, public) and a rule that sensitive prompts never go to public nodes. Designed 2026-11-08 in [public-network.md](public-network.md) section 2 (node level set only by the operator, required level per key and per request, filter on every stage, no fallback). Built in all four gateways on 2026-11-08 ([features/gateway-trust-levels.md](features/gateway-trust-levels.md)): TypeScript and Rust (PR #69), Python (PR #74) and Go, with levels in approvals, the Redis shared registry, embeddings and workspace copies. The rule that a signed execution plan names only peers at the level moves to the head-side driver and stage choice in section 10, because the plan's peers are runtime peer ids the gateway does not map to levels yet. (security-model.md)
- [~] Defences against malicious node output (redundant sampling) and against fake identities (Sybil). Designed 2026-11-08 in [public-network.md](public-network.md) sections 3 and 5 (known-answer checks, duplicate checks on higher-level nodes, digest checks, enrollment limits, contributor accounts with MFA, slow start); not built. (security-model.md; THREAT-MODEL.md)
- [~] Reputation, quotas and resource accounting; credits or economics if wanted. Reputation, quarantine and a contribution ledger designed 2026-11-08 in [public-network.md](public-network.md) sections 4 and 6; credits are an open question for the owner. (ROADMAP M8; BEGINNERS_GUIDE.md)
- [~] Abuse policy, contributor consent and incident response: templates written 2026-11-08 in [policies/](policies/README.md) (acceptable use, contributor terms, incident response). An operator must fill in the contacts and retention periods and have them reviewed before publishing. Recording the accepted terms version in node approvals is still to build. (NEXT_TODO section 6)
- [ ] Full production-readiness checklist passed. (production-readiness.md)

## 13. Clean-up of legacy code

- [x] Legacy `p2p-ai-model-network/gateway` did not compile: removed 2026-11-08, with every doc, script and CI comment that pointed at it. Its scheduler ideas (affinity, caps, eviction) are already items in section 6; the old code is in git history at `d3d57a6`. (REQUIREMENTS R-063)
- [x] Move the web app and C++ runtime out of the legacy folders (`<Project>/<Language>/` convention). (REQUIREMENTS R-063; README.md) Web app done 2026-11-08: `p2p-ai-model-network/web` is now `P2P-AI-Web/TypeScript`, with the Compose file, CI paths, Dependabot, `scripts/*-all.*`, `scripts/p2p.py`, `scripts/release.py` and the docs updated. C++ runtime done 2026-11-08 after #52 merged: `distributed-ai-model-network/` is now `P2P-AI-Distributed/CPP/` (a new `P2P-AI-Distributed/` project), with both Dockerfiles, the Compose file, CI, Dependabot, `scripts/*-all.*`, the shared plan vector's path in the Go test, and the docs updated.
- [x] Project B leftovers: the gateway schedulers went with the legacy gateway; the worker policy gate in `p2p-ai-model-network/worker` was removed on 2026-11-08 after checking that every rule is in `P2P-AI-Nodes/Go/internal/node/policy.go` and in the shared policy vectors (`P2P-AI-Nodes/spec/vectors.json`) all five nodes test; `control.proto` stays as the schema NODE-SPEC and SPEC refer to, and since 2026-11-08 it compiles, passes `buf lint` and has a `buf breaking` check ([commands/proto-lint.md](commands/proto-lint.md)). (p2p-ai-model-network/docs/TODO.md)
- [x] One copy of the shared ROADMAP and DECISIONS files: the two DECISIONS files (whose ADR-011 to ADR-013 disagreed) are merged into [DECISIONS.md](DECISIONS.md) with a renumbering table; the identical ROADMAP copy in `p2p-ai-model-network/docs` is removed and `distributed-ai-model-network/docs/ROADMAP.md` (now `P2P-AI-Distributed/CPP/docs/ROADMAP.md`) kept (2026-11-08).
- [ ] Delete `P2P-AI-Gateways/NodeBridge` once no test needs it: the Python, TypeScript and Rust gateways attach nodes natively, or the host matrix stops sending node traffic through them. (DECISIONS.md ADR-017)

## 14. Documentation that is out of date

Found in the scan. Each one states something the code no longer matches:

- [x] `BUILD.md`: rewritten 2026-11-08 for the current layout (prerequisites, `build-all`/`test-all`, one component, Docker test, checklist).
- [x] `docs/architecture.md` "Not Included (TODO)" and `docs/network-api.md` ("429 rate limited (future)"): scope lists rewritten against `main`, and 429 described as it works today (2026-11-08).
- [x] `docs/tutorials-quickstart.md`: rewritten 2026-11-08 (Docker quick test, gateway without Docker, joining as a supplier, web, API, troubleshooting).
- [x] `docs/tutorials.md` Tutorial 6: rewritten 2026-11-08 with the real peer-node steps.
- [x] `docs/commands.md`: now starts with the commands that exist today; the planned CLI is marked as a design (2026-11-08).
- [x] `docs/build-matrix.md`: rewritten 2026-11-08 from every component's README; the made-up gateway variables are gone.
- [x] `P2P-AI-Gateways/SPEC.md`: linked to `docs/ROADMAP.md`, which does not exist; now points at the root `docs/platform-roadmap.md` and `docs/MASTER-TODO.md` (2026-11-07).
- [x] `p2p-ai-model-network/docs/SECURITY-LOG.md`: the zod 3 risk is recorded as closed (`zod ^4.6.7` in `P2P-AI-Web/TypeScript/package.json`, 2026-11-08).
- [x] `docs/REQUIREMENTS_TRACEABILITY.md` header: now records the green CI run (2026-11-02) and the Docker pass (2026-11-07); checked 2026-11-08.
- [x] `README.md`, `DEPLOYMENT.md`, `docs/universal-architecture.md`, `docs/configuration/docker-compose.md`, `deploy/README.md`, `scripts/README.md`, NEXT_TODO: rewritten for nodes attaching to the gateway directly (2026-11-07). Historical run records in STATUS.md still name NodeBridge, which is correct for those runs.

## Verification protocol (manual while Actions minutes are unavailable)

1. Narrowest component tests for what changed (`go test -race`, `cargo test`, `npm test`, `pytest`, CTest).
2. `scripts/test-all.sh` or `scripts\test-all.ps1` for the affected scope.
3. Node-first Docker test on the maintainer's machine: `python scripts/p2p.py docker-p2p --model llama3.2:1b`.
4. Security scans: gitleaks, `govulncheck`, `cargo audit`, `npm audit`, `pip-audit`, `trivy`.
5. Update CHANGELOG, SECURITY-LOG, STATUS and this file in the same change.

## Scan record

- **Date:** 2026-11-07, branch `claude/project-thread-b9d20m` at `34121eb`.
- **Files:** all 122 tracked `*.md` files (`git ls-files '*.md'`, 12,198 lines): root 9, `docs/` 46, `P2P-AI-Gateways/` 13, `P2P-AI-Nodes/` 14, `distributed-ai-model-network/` 19, `p2p-ai-model-network/` 19, `deploy/` 1, `scripts/` 1.
- **Method:** the planning documents were read in full (NEXT_TODO.md, STATUS.md, this file, platform-, GUI-, language- and latency-roadmap, production-readiness, both legacy TODO and ROADMAP files, the traceability matrix). Every other file was searched for unchecked boxes, `TODO` and `TODO(security)`, "planned", "future", "not implemented", "missing", "pending", "deferred", "known risk" and limitations sections, and each hit was read in context. The maintainer's requests from 2026-11-07 were added as section 1.
- **Left out on purpose:** checklists that are PR templates (CONTRIBUTING.md, BEGINNERS_GUIDE.md reading list) and dated history in CHANGELOG and SECURITY-LOG, except open accepted risks.
- **Main source documents:** NEXT_TODO.md, STATUS.md, docs/production-readiness.md, docs/REQUIREMENTS_TRACEABILITY.md, docs/platform-roadmap.md, docs/GO_FILE_AGENT_HERMES_API.md, docs/features/*.md, docs/SECURITY-LOG.md, P2P-AI-Nodes/README.md and docs/, P2P-AI-Gateways/SPEC.md and docs/, distributed-ai-model-network/docs/{TODO,ROADMAP,THREAT-MODEL,TEST_RESULTS}.md, p2p-ai-model-network/docs/{TODO,WEB_PLATFORM,SECURITY-LOG}.md.
