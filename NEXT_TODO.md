# P2P-AI — Master Engineering TODO and Test Plan

**Canonical living plan:** this file is the authoritative ordered execution checklist for the repository.
**Last audited:** 2026-11-07 (all 122 Markdown files scanned for goals; the grouped list of every open goal is [docs/MASTER-TODO.md](docs/MASTER-TODO.md)). Earlier audit: 2026-11-04.
**Working branch:** `claude/project-thread-b9d20m` ([PR #37](https://github.com/Shatoshinakamoto/P2P-AI/pull/37): repairs `main` after the conflicted "Push" commit, first passing real-Ollama Docker run, Go gateway built-in node attachment). GitHub Actions minutes are used up (2026-11-02), so runs are manual on the maintainer's machine.
**Architecture references:** [universal architecture](docs/universal-architecture.md), [requirements traceability](docs/REQUIREMENTS_TRACEABILITY.md), [production readiness](docs/production-readiness.md), [distributed runtime TODO](P2P-AI-Distributed/CPP/docs/TODO.md), [sharded inference design](P2P-AI-Distributed/CPP/docs/features/sharded-inference.md), [prior-work audit](docs/INTEGRATION_AUDIT_PREVIOUS_WORK.md).

> **Truth rule:** a checkbox is complete only when code exists, an automated test covers it, the test was actually run on a named environment, and the result/evidence is recorded in `STATUS.md`. A mock, simulation, compile-only check, host test, or single-machine test must never be described as a real multi-machine/GPU/sharded test. Keep partial work as `[~]`, not `[x]`.

## 0. Product goal and architecture invariants

### 0.1 Near-term live inference path (P2P node is mandatory)

The normal request path we must validate is:

```text
Browser
  |
  v
Fixed-upstream ingress :3000
  |
  v
Web frontend ---------------------+
  |                               |
  v                               |
P2P Gateway <---------------------+
  ^
  |
API client -> ingress :8080

P2P Gateway responsibilities: authentication, quotas, scheduling, routing and API compatibility.
      ^
      |  node port 8090: the node calls out (enroll, heartbeat, results);
      |  signed jobs come back on the heartbeat
      |
P2P Node (outbound authenticated peer, local policy, job executor)
      |
      v
Provider-local Ollama server (model inference on that provider's CPU/GPU)
```

The node owns the connection to its local Ollama server and initiates its connection to the peer control endpoint. The ingress proxy is a fixed-upstream host entry only; it is not part of the P2P compute/control protocol and cannot reach provider networks. Since 2026-11-07 the Go gateway speaks the outbound NODE-SPEC protocol itself (Ed25519 node identity, gateway-signed commands) on its node port (`GATEWAY_NODE_LISTEN`, 8090): the gateway queues a signed command for the node, the node collects it on its next heartbeat, invokes its configured Ollama instance, and streams result events back to the gateway. No Compose file starts NodeBridge any more. NodeBridge, the earlier separate adapter between NODE-SPEC and the gateway's registration/HMAC endpoint contract, remains for the Python, TypeScript and Rust gateways only.

**Mandatory acceptance rules:**
- Gateway static/direct Ollama registration is disabled in every P2P integration test (`GATEWAY_OLLAMA_URL=`).
- A test must prove the gateway has a registered, online node whose advertised endpoint is the bridge endpoint for that node.
- A successful inference must be attributable to a node job and an Ollama request, not just a non-empty gateway response.
- Stop or disconnect the node and prove inference fails closed (503/appropriate unavailable response); it must not fall back to a gateway-local Ollama or simulated answer.
- Stop Ollama while keeping gateway/bridge/node alive and prove inference fails with a bounded, useful error.
- Web inference must use `GATEWAY_URL`; production Docker configuration must not provide the web app a direct `OLLAMA_URL` route.
- The gateway must not be able to reach the provider Ollama service at the network layer. Test this, do not rely only on an empty environment variable.
- The bridge must not need access to Ollama. Only the provider node needs both the bridge/control network and its local Ollama network.

### 0.2 Future distributed-model path

The gateway remains the control-plane authority: peer authentication, capability inventory, model/digest registry, policy checks, placement, quotas/accounting, signed plan issuance, cancellation and failure handling.

For sharded inference, the gateway must **not** relay tensor/activation payloads. It authorizes a signed plan; the assigned P2P workers establish authenticated worker-to-worker data-plane sessions and send activations directly to the next stage. The first real target remains Linux + NVIDIA CUDA + two physical machines + one GPU per machine + pipeline parallelism. CPU-only local/LAN tests are useful stepping stones but are not evidence of distributed GPU execution.

Never treat aggregate VRAM as one memory pool. Every worker independently verifies its stage assignment, model digest, layer range, device assignment, resource policy, session expiry and cancellation. No arbitrary shell/process/binary execution is permitted.

### 0.3 Language ownership (keep the canonical implementations)

| Component | Canonical source | Language / responsibility |
|---|---|---|
| Primary gateway | `P2P-AI-Gateways/Go/` | Go: reference control plane and first production candidate |
| Gateway parity ports | removed 2026-11-17 (ADR-031) | Go is the only gateway; the TypeScript code is now `decentralized/gateway-core` |
| Compute nodes | `P2P-AI-Nodes/Python/`, `TypeScript/`, `Go/`, `Rust/`, `CPP/` | Five node implementations implementing NODE-SPEC; Ollama adapter and local policy |
| Protocol translation | removed 2026-11-17 (ADR-031) | NodeBridge is gone; nodes attach to the Go gateway's node port |
| Web frontend | `P2P-AI-Web/TypeScript/` | TypeScript / Next.js: user/admin UX; must route inference through gateway mode |
| Distributed runtime | `P2P-AI-Distributed/CPP/runtime/` | C++20: stage execution, GGUF/GGML, planning, framed transport, mTLS |
| Shared protocol | `P2P-AI-Nodes/spec/`, `P2P-AI-Distributed/CPP/protocol/` | Versioned JSON conformance vectors + binary stage protocol |

Do not revive `p2p-ai-model-network/gateway/`: it never compiled, is superseded by `P2P-AI-Gateways/Go/` and was deleted on 2026-11-08 (still in git history before that date). Do not duplicate the C++ runtime into a second implementation tree. Migrate only after a tested replacement and reference audit.


### 0.5 Go file / workspace / agent / Hermes feature expansion

Full requirements and proposed API inventory: `docs/GO_FILE_AGENT_HERMES_API.md`. This is a design baseline, not an implementation-complete claim.

- [ ] Dynamic, entitlement-filtered `GET /v1/models` catalog for Hermes discovery; stable model IDs, node/model digest mapping, capabilities and stale-node expiry.
- [ ] Hermes integration acceptance: custom OpenAI-compatible provider, live model discovery/selection, streaming, tool-call round trips and documented separate remote MCP setup.
- [ ] Gateway file upload lifecycle: multipart + resumable chunks, quotas, checksums, quarantine/scanning state, owner/project ACLs and durable blob storage.
- [ ] Gateway artifact registry and authenticated download/Range support; artifact metadata in chat/job responses and web UI.
- [ ] Project/session APIs and durable workspace manifests, snapshots/deltas, optimistic concurrency, node affinity and failover.
- [ ] Go node isolated workspace, path confinement, bounded file type detection/text extraction/search and attachment source references.
- [ ] Go node hardened ZIP inspect/list/extract/create: traversal, symlink, duplicate/case collision, encrypted archive, nested archive and zip-bomb defenses.
- [ ] Durable agent run lifecycle, event replay, cancellation/deadlines, tool approvals and artifact tracking.
- [ ] Version-pinned Node.js MCP host supervised by Go; fixed workspace/search/archive/project-memory/artifact tools; no arbitrary shell/host filesystem access.
- [ ] Authenticated remote HTTP MCP endpoint on gateway for Hermes; bind every session/tool call to user, project and permission scope.
- [ ] End-to-end file-to-artifact workflow tests, tenant isolation, persistent same-project continuity, cross-node recovery, Linux/Windows Docker and two-host acceptance.

**Implementation order:** Hermes catalog/API + blob/file/artifact foundations → Go node file/workspace engine → Node.js MCP and agent orchestration → full integration/production acceptance. Other language parity remains blocked until Go acceptance.

### 0.4 Go-first reference implementation — active execution order

**Decision:** finish and production-qualify `P2P-AI-Gateways/Go/` and `P2P-AI-Nodes/Go/` before implementing parity work in Python, TypeScript, Rust or C++. Go is the normative executable reference; shared specs and conformance vectors remain language-neutral. Do not mark a feature complete merely because a non-Go port already has a version of it.

**Go gateway completion gates**
- [ ] Audit every package and route against `P2P-AI-Gateways/SPEC.md`, `docs/universal-architecture.md`, `docs/security-model.md`, `docs/production-readiness.md` and `docs/REQUIREMENTS_TRACEABILITY.md`; map each requirement to Go source, tests and evidence.
- [~] Go gateway now has `GATEWAY_P2P_ONLY`: startup rejects any non-empty `GATEWAY_OLLAMA_URL`; root P2P Compose enables it and the explicit direct-compatibility overlay disables it. Unit tests added; CI/runtime tests pending. Still prove unavailable peers produce bounded 503 responses and that all gateway ports enforce the same policy before language parity.
- [~] Complete native NODE-SPEC peer enrollment/authentication and signed-command lifecycle, or formally retain NodeBridge as a versioned, secured component with explicit compatibility tests. Do not leave two undocumented protocol contracts. **2026-11-07:** the Go gateway implements NODE-SPEC natively on its own node listener (`GATEWAY_NODE_LISTEN`, `node_attach.go`, commit `34121eb`): enrollment token, Ed25519 auth and signed commands, bounded queues, replay cache, failover within the heartbeat timeout. 14 UNIT/COMPONENT tests and an INTEGRATION-LOCAL run with all five real node binaries and a mock Ollama. Docker and real-Ollama runs pending; NodeBridge remains for the other three gateways (see 0.6).
- [ ] Complete capability/model-digest registry, model placement, worker load/unload, capacity-aware scheduling, queueing, retry/reschedule, health/heartbeat expiry and deterministic cancellation.
- [ ] Complete OpenAI/Ollama API compatibility, streaming, tool-call round trips (client-executed only), usage metering, per-key/IP quotas, job status and API error semantics.
- [ ] Complete durable state, Redis multi-replica behavior, key rotation/revocation, safe restart/recovery, migration/versioning and backup/restore tests.
- [ ] Complete secure transport and identity lifecycle: TLS policy, optional mTLS, gateway signing-key persistence/rotation, peer binding, replay protection, expiry, authorization and secret-file permissions.
- [ ] Add bounded structured logs, end-to-end correlation IDs, request/job/node/provider attribution, traces and metrics without logging prompts, credentials, private keys or unbounded attacker-controlled labels.
- [~] Go gateway and Go node HTTP clients now reject redirects; gateway tests assert a node redirect target never receives inference traffic, and node tests assert provider redirect targets are not contacted. CI execution pending. Remaining adversarial cases: SSRF, request/response size limits, decompression bombs, replay, stale sessions, spoofed peer IDs, compromised gateway credentials, Redis failure, race conditions and resource exhaustion.

**Go node completion gates**
- [~] Add independently configurable provider-Ollama TLS trust (CA, optional client certificate and SHA-256 leaf pin); reject TLS options on plaintext URLs; prevent HTTP redirects from forwarding prompts or credentials. Automated tests added; CI execution pending.
- [ ] Audit and complete PeerIdentity/key storage, outbound authenticated transport, gateway identity pinning, enrollment/session renewal and safe key rotation.
- [ ] Complete CapabilityAgent and ResourceMonitor for CPU, RAM, per-device VRAM/utilization/temperature, network health and backend/driver reporting on Linux, Windows and macOS; distinguish real hardware evidence from mocked probes.
- [ ] Complete ModelManager digest verification, allowlist enforcement, pull policy, two-model hard cap, model reconciliation and recovery after Ollama restart.
- [ ] Complete OllamaAdapter for chat/generate, streaming, tool calls, model inventory/load/unload, timeout/error mapping and provider attribution.
- [~] Go JobExecutor now counts prompt + messages + tool definitions + inflated files against `max_prompt_bytes`, rejects malformed/oversized message/tool collections, and appends prompt/file context to the final user turn instead of silently dropping attachments on the Ollama `/api/chat` path. Focused tests added; CI execution pending. Remaining: queue/admission, cancellation propagation, deadlines, output caps, backpressure and graceful shutdown.
- [ ] Complete JobReporter event delivery, retry/backpressure and durable correlation between command ID, job ID, peer ID and provider request.
- [ ] Complete LocalPolicyEngine fail-closed authorization for every typed operation, model digest, origin, context, temperature/utilization and stale/replayed command; no shell, arbitrary process, file or plugin execution.
- [ ] Add cross-platform tests for identity-file ACLs/permissions, config path resolution, TLS/mTLS, resource sampling, cancellation, concurrent commands and crash/restart behavior.

**Go reference acceptance (must pass before language parity work)**
- [ ] `go test -race ./...`, `go vet ./...`, static/security scans and reproducible builds for both canonical Go modules.
- [ ] Real Ollama integration: Go gateway → secured bridge/native peer protocol → Go node → provider-local Ollama; verify unique correlation ID and node/provider-side execution evidence.
- [ ] Negative tests: gateway cannot reach provider Ollama; node-offline and Ollama-offline fail closed; no static/local fallback; redirects, invalid certificates and untrusted gateway identities are rejected.
- [~] Multi-node tests: at least two independent Go nodes with different capabilities/models; scheduler chooses the eligible node, handles overload/offline transitions, and never treats aggregate VRAM as one device. 2026-11-08: `scripts/p2p.py docker-multi` covers eligible-node choice, Ollama-down failover, node offline and same-identity restart with two nodes (Python nodes in Docker; `--node-lang go` selects Go nodes). Open: a Go-node Docker run, overload, and the VRAM rule ([docs/commands/p2p-docker-multi.md](docs/commands/p2p-docker-multi.md)).
- [ ] Docker acceptance on Linux Docker Engine and Windows 11 Docker Desktop, followed by a two-host LAN acceptance run. Preserve sanitized logs, OS/toolchain, commit SHA, model digest and backend.
- [ ] Update the requirements traceability matrix and production-readiness checklist with source/test/evidence references. Only then start parity sprints for Python, TypeScript, Rust and C++.

### 0.6 Gateway ↔ node connection layout (maintainer decision, 2026-11-07)

Development stack: **gateway, p2p-node, ollama, web** only (PostgreSQL optional and off by default). Production peer node:
**p2p-node + ollama**, pointed at a remote gateway. The gateway owns the node protocol; there is no bridge container.

- [x] Go gateway built-in node attachment and published public key; `enroll_token_file` in all five nodes (`34121eb`; INTEGRATION-LOCAL, see 0.4).
- [~] Root Compose without `bridge`/`bridge-keygen`; gateway on 8080 + 8090; key volume mounted at `/keys/gateway_public_key_hex`; gateway back to `cap_drop: ALL`, read-only root filesystem; `deploy/compose.yml` likewise. The enrollment token is a Compose secret file in the peer-node file; the dev stacks pass it as an environment value that the entrypoint moves to an owner-only tmpfs file (dev only). `docker compose config` passes for every profile and node language; the root stack passed the Docker run with all five node languages and `deploy/compose.yml` passed its smoke (9/9) with all five (2026-11-07, see STATUS.md).
- [~] Peer-node Compose file for a remote gateway: `deploy/peer-node/compose.yml` (node + Ollama only, `https://` required, token as a secret file). Config-validated; not yet run against a remote gateway.
- [x] One node entrypoint for all five node images (`deploy/node-native-entrypoint.sh`); Docker runner (`--node-lang`), network checker and smoke updated for the new layout. Docker-verified with every image (2026-11-07).
- [x] DOCKER-INTEGRATION run with each node language: 189 PASS / 0 FAIL for each of the Python, Go, Rust, TypeScript and C++ nodes (python, rust, typescript, cpp on `2d30100`; go on `f8a9305` after the musl regex fix). Windows 11 / Docker Desktop.
- [ ] MULTI-HOST run (gateway and node on different machines, TLS on the node port).
- [x] ADR: port built-in attachment to the Python/TypeScript/Rust gateways or retire NodeBridge. *(Resolved & superseded by ADR-031, 2026-11-17: Go is the sole gateway; Python/TS/Rust gateways and NodeBridge retired.)*
- [ ] Design attached nodes across several gateway replicas (attachment state is per replica today).

**Ordering constraint:** finish ordinary Ollama-backed distributed worker inference and all Go reference acceptance gates first. Model sharding / tensor or pipeline parallelism remains a later phase and must use the separate C++ data plane; do not fake it by splitting requests across ordinary Ollama workers.

---

## 1. Current audited baseline — do not overstate

### 1.1 Existing evidence (historical; rerun on current branch before release)

- [x] Go, Python, Rust and TypeScript gateways exist with OpenAI/Ollama-compatible APIs, tier routing, auth, limits and unit/mock-node tests (see `STATUS.md`; the previous 20-combination matrix is historical evidence).
- [x] Python, TypeScript, Go, Rust and C++ node implementations exist and share NODE-SPEC/conformance vectors; each has unit/mock gateway/mock Ollama tests.
- [x] Node implementations support outbound hello/auth/capabilities/heartbeat, Ed25519 command verification, local policy, model inventory/management and Ollama chat/generate execution.
- [x] NodeBridge exists and has unit tests; it translates outbound NODE-SPEC peers to the gateway's registration + HMAC endpoint contract.
- [x] Go gateway supports persistent local state and optional Redis shared state for selected registry/job/key/usage/limit data.
- [x] Web application has local-auth/session/CSRF and a gateway mode; when `GATEWAY_URL` is configured, `engine.ts` delegates inference to `gatewayRun`.
- [x] C++ runtime contains a pipeline planner, GGUF parser, Qwen2 GGML stage executor, signed execution-plan verification, stage protocol, mTLS transport, replay ledger and a tail-stage worker binary.
- [x] Previous host test evidence is recorded in `STATUS.md`; previous Windows-host 20/20 gateway×node Ollama matrix and tier/web tests are not Docker or multi-machine proof.
- [~] PR #30 merged the first real-Ollama Docker profile; PR #31 merged provider-network segmentation, fixed-upstream ingress and network probes. PR #33 adds default-deny gateway Ollama networking, a running legacy canary, per-run project/secrets/ports, Windows ACL handling, smoke-key cleanup and authenticated web-server chat through the P2P node. No current Docker network probe or complete P2P inference run has recorded a successful execution.
- [~] Earlier archive Go packages (peer identity/deployment and Ed25519 signing-key store) passed isolated `go test ./...` and `go vet ./...`; they are not yet integrated into canonical modules.
- [~] New fixed-upstream ingress proxy: four Go unit tests, `go test -race`, and `go vet` passed locally with Go 1.23.2; Dockerfile build uses Go 1.27 and repeats unit tests. Container image build and host port/network validation remain pending.
- [~] P2P Docker launcher now generates per-run credentials, unique Compose project/volume names, requests Docker-assigned ephemeral loopback ports, and applies POSIX 0600 / Windows icacls restrictions to the temporary secret file. Compose port discovery feeds the network checker. Runtime validation and actual Windows ACL verification remain pending.
- [~] Root gateway has no direct Ollama network membership or Ollama dependency by default; the legacy direct path is isolated in docker-compose.direct.yml. P2P tests run a live legacy Ollama canary to prove the gateway cannot reach either canary or provider Ollama. Runtime proof remains pending.
- [~] P2P smoke API keys are revoked in a finally block and checked for 401 after revocation; this code path has not yet been executed in Docker.
- [ ] Re-run all claims against the current branch and attach exact logs, OS/toolchain, commit SHA and model/backend to the evidence.

### 1.2 Known gaps confirmed by source/docs

- [~] Root Compose now has a P2P-specific `p2p-ollama` service and segmented internal `web_control`, `gateway_bridge`, `direct_ollama`, `provider_control`, and `provider_backend` networks. Web cannot reach bridge; bridge cannot reach web; node can reach bridge and provider Ollama but cannot reach gateway/web; gateway can reach bridge but not provider Ollama. A fixed-upstream ingress joins web_control + host_access and is the only service publishing host ports. One-shot model-init containers alone receive model_egress. The legacy direct Ollama service is on its own direct_ollama network. Docker execution/network probes have not yet run.
- [~] Removed `OLLAMA_URL` from the root web service so web gateway mode has no direct Ollama URL available. A runtime/config assertion and browser negative test are still pending.
- [ ] Current P2P Docker smoke calls the gateway API directly; it does not prove the browser/web chat route reaches the same P2P node.
- [~] Current P2P Docker smoke checks online registration and a non-empty completion. Network-isolation probes are now implemented but not run. It still needs stronger request attribution, node-offline/no-fallback tests, Ollama-down tests, and streaming/cancellation assertions.
- [ ] Current Docker P2P profile exercises the Python node only. It does not test all five node languages in containers.
- [ ] NodeBridge is a single-process, in-memory stateful protocol adapter; it has no native TLS (for the Go gateway it is replaced by built-in node attachment, which has native TLS and per-IP limits but is also per replica; see 0.6) and currently expects models already loaded in local Ollama (or configured digest-based load support).
- [ ] NodeBridge currently advertises only `gpu` or `cpu` kinds (operator profile override notwithstanding); it does not map a real distributed worker into the fourth distributed cluster.
- [ ] NodeBridge has no durable peer/job/session state or multi-replica coordination; restart/reconnect semantics need explicit tests.
- [ ] Gateway ↔ bridge ↔ node contract is transitional and duplicated across two protocol shapes. Long-term decision: gateway implements NODE-SPEC natively or a versioned bridge service becomes a supported first-class component. Do not remove bridge until all four gateways and five nodes have an agreed, tested contract.
- [ ] The C++ distributed runtime is not wired to the live gateway/node job lifecycle. The tail-stage worker exists; a head-side driver/gateway plan issuer is missing.
- [ ] Current real sharded design is a limited two-stage Qwen2 CPU prototype, greedy decoding, not production, not multi-machine verified, not GPU-enabled and not connected to gateway/web.
- [ ] The runtime's llama.cpp integration/backend flags exist in CMake, but this is not proof that the sharded stage executor uses llama.cpp or has working CUDA/ROCm/Vulkan/Metal stage execution.
- [ ] TLS/mTLS parity remains incomplete: Rust node CA/client-cert/pin done 2026-11-08 (rustls); C++ Windows TLS and Windows key ACL are gaps; NodeBridge transport is HTTP; WAN certificates and cross-platform mTLS are not yet proven.
- [ ] Windows CPU utilization: fixed 2026-11-08 (NODE-SPEC 8.1). Still open: real GPU vendor paths beyond mocked detection need hardware tests.
- [ ] The legacy web/runtime folders remain in use. Migration/naming cleanup is secondary to proving functionality.

---

## 2. P0 — Make the P2P Docker topology truthful and observable

**Priority:** highest. Complete before broadening language matrices or adding features.

### P0.1 Network segmentation and bypass prevention

- [~] Replace the shared Compose network with explicit internal networks: `web_control` (web/gateway/ingress), `gateway_bridge` (gateway/Redis; it carried NodeBridge until 2026-11-07), `provider_control` (gateway node port/node), and `provider_backend` (node/provider-local Ollama). Added separate `direct_ollama`, `model_egress`, and `host_access` networks for legacy direct development, one-shot model downloads, and the ingress proxy. Runtime Docker tests remain pending.
- [~] Default-deny the gateway's direct Ollama route: removed gateway membership in `direct_ollama`, removed its Ollama dependency, and set `GATEWAY_OLLAMA_URL` empty by default. Legacy direct compatibility is now an explicit `docker-compose.direct.yml` overlay and `direct-ollama` profile. Runtime Compose validation remains pending.
- [~] Strengthen bypass testing: P2P Docker tests now start a live legacy Ollama canary on `direct_ollama` while provider Ollama runs on `provider_backend`; network probes require gateway, web, ingress and node to fail to reach the legacy canary, while only the node can reach provider Ollama. Docker execution remains pending.
- [~] Call direction (bridge-less, 2026-11-07): the node initiates every NODE-SPEC call to the gateway's node port; nothing calls the node. The network checker asserts web→gateway, node→gateway:8090, that the gateway reports the node attached, that the node cannot reach web or resolve ingress, and that web and ingress cannot reach the node. Node probes run in a sidecar in the node's network namespace (the Go, Rust and C++ images have no Python). Runtime tests remain pending.
- [~] Removed `OLLAMA_URL` from the web service. Add a fail-closed gateway-mode assertion and browser test.
- [~] The P2P launcher sets `GATEWAY_OLLAMA_URL=` explicitly; the root gateway defaults to empty and is not attached to any Ollama network. Validate this with Compose config and gateway registry inspection.
- [~] Added `scripts/p2p-network-check.py`: gateway/web/ingress/node must not reach the running legacy Ollama canary; gateway/web/ingress must not reach provider Ollama; only the node can reach provider Ollama. Web must reach the gateway API; the node must reach the gateway's node port and be attached; host ports must reach ingress, and the node protocol must not be served through it (404). Run on Docker Desktop and Linux before marking complete.
- [~] Fixed Compose network-name normalization: the checker now strips the exact per-run project prefix instead of splitting at the last underscore (which corrupted `provider_backend`, `gateway_bridge`, and other names). Added unit cases for multi-underscore names, foreign network attachments, and similarly prefixed projects; CI runs them. Actual Docker membership verification remains pending.
- [ ] Add a config-level assertion that the gateway registry has no static Ollama peer and every advertised compute endpoint maps to a live attached node.
- [~] Gateway/web containers no longer publish host ports. Only fixed-upstream ingress publishes loopback gateway/web ports; verify on Windows 11 Docker Desktop and Linux Docker Engine.
- [~] Ensure Compose project name, volumes, networks and generated secrets are unique per test run (random project, fresh secret file, Docker-assigned ports; POSIX 0600 and Windows icacls ACL implemented; runtime/ACL validation pending).

**Acceptance:** a compromised/misconfigured gateway cannot connect directly to provider Ollama through Docker networking; only the provider node can. P2P inference still succeeds.

### P0.2 Strengthen the single-node real-Ollama Docker test

- [ ] Split the smoke into independently reportable checks with machine-readable JSON/JUnit output and retained sanitized logs.
- [ ] Preflight: Docker Engine/Compose versions, model name, free disk/RAM, selected backend, CPU/GPU visibility, required secrets and ports.
- [~] Start the legacy Ollama canary and provider-local Ollama on separate isolated networks; wait on both `/api/version` endpoints; pull the exact model only on provider Ollama; verify `/api/tags` digest, warm it and confirm `/api/ps` shows it resident.
- [ ] Start gateway with static Ollama disabled; assert health and verify no direct Ollama config.
- [~] Gateway node port: verify `/health` on 8090 and that only the public key is exposed (`gateway_pub` volume, `/v1/node/identity`); the private node-signing key stays on the gateway-only `gateway_data` volume (replaces the NodeBridge step, 2026-11-07).
- [ ] Start the P2P node; verify it can reach its local Ollama and bridge, completes Ed25519 hello/auth, publishes capabilities and model digest, and stays online for several heartbeat intervals.
- [~] Smoke now requires exactly one online node named docker-live-node and verifies that it advertises the selected model; extend status assertions to model digest, capacity and bridge endpoint, then execute in Docker.
- [ ] Submit a unique request nonce/marker through gateway; assert the bridge audit/job record, node job event/counter and Ollama request attribution all match the same request/job correlation ID.
- [~] Verify both non-streaming and streaming OpenAI-compatible requests; verify Ollama-compatible `/api/chat` and `/api/generate` through the gateway. In `deploy/smoke.py` since 2026-11-08 (`stream_checks`); passes in Docker on the mock stack (`deploy/compose.yml`); the real-model Docker run is pending.
- [ ] Verify response is non-empty, model identity is correct, usage counts are nonzero/consistent, and stream terminates correctly.
- [ ] Add a test-only node-side inference counter/trace ID (no prompt or secrets in logs) so test evidence proves the node executed the job.
- [~] Added a P2P smoke mode that stops the only node, waits for it to be offline, and requires a 5xx inference failure; the Docker runner/CI now run this case. Runtime execution pending.
- [~] Added a P2P smoke mode that keeps the node online, stops provider-local Ollama and requires a 5xx inference failure; runner/CI restart Ollama and node, recheck isolation, and require inference recovery. Runtime execution pending.
- [~] Negative: wrong bridge signature, wrong node public key, expired command, replayed command, invalid digest, unknown model, and offline/stale peer must be rejected. 2026-11-08: `scripts/p2p.py docker-negative` (no bridge any more: the rogue gateway forges the gateway's signed commands) covers all of these: 35/35 natively with all five nodes and in Docker with the Python node; the other four node images still need their Docker run ([docs/commands/p2p-docker-negative.md](docs/commands/p2p-docker-negative.md)).
- [~] Test cancellation: cancel client stream, verify gateway cancels job, bridge sends signed `cancel_job`, node releases its slot and Ollama stream stops or is drained safely. In `deploy/smoke.py` since 2026-11-08 (`cancellation_checks`; the gateway sends `cancel_job` itself, there is no bridge): the key's and the node's slots come back at once, and on the mock stack the node closes its Ollama request. Passes in Docker on the mock stack; the real-model Docker run is pending.
- [~] Test restart: restart node, bridge, and gateway independently; verify re-registration, fresh session credentials, stable node identity, no stale jobs, and fail-closed behavior during reconnect. 2026-11-08: `scripts/p2p.py docker-restart` (there is no bridge any more; the gateway signs jobs itself) restarts the gateway and the node separately and checks re-registration under the same identity, a user key kept across the gateway restart, and that no job runs between phases. 34/34 in Docker with the Python node and natively with all five nodes; the other four node images still need their Docker run ([docs/commands/p2p-docker-restart.md](docs/commands/p2p-docker-restart.md)).
- [~] Test bridge key rotation and node key rotation; verify old identity cannot impersonate the new one. 2026-11-08, same command: after a new gateway key the node, which still trusts the old one, refuses every job (5xx, nothing reaches Ollama) until it is restarted with the new key; after a new node key the node is a new peer and the old record stays offline. That another key cannot act as a given peer is checked by `docker-negative` (auth signed by another key, peer id not matching the key).
- [ ] Test resource pressure: CPU/memory limits, worker queue saturation, max active jobs, timeout, request/body limits and graceful shutdown.
- [~] Smoke-created API keys are revoked in a finally block and a follow-up request verifies 401 after revocation; execute against Docker and confirm DELETE semantics in all gateway implementations.
- [ ] Assert diagnostics never contain bearer tokens, private key seeds, prompt content, or raw model data.

**Acceptance:** a reproducible Docker run proves User/API → gateway → bridge → P2P node → real Ollama, and all bypass/offline/negative tests fail safely.

### P0.3 Exercise the real web frontend through the P2P route

- [~] P2P runner now bootstraps a unique web admin and invokes the shared web smoke against the base-only Compose project; it creates a temporary gateway API key and recreates web with that key. Confirm the key role is least-privilege and verify `GATEWAY_URL`/absence of `OLLAMA_URL` from the built container.
- [~] P2P runner now executes authenticated web-server HTTP tests for login, session, CSRF, model listing and `/api/chat`, including after a gateway restart. Real browser automation, streaming, progress events and job-record assertions remain open.
- [~] Docker network probes enforce web→gateway and deny web→bridge/Ollama; the web `/api/chat` smoke now runs in the P2P-only Compose project. Add a shared correlation-ID assertion across web, gateway, bridge, node and Ollama.
- [~] Shared smoke tests OpenAI-compatible gateway chat and web `/api/chat` in the P2P-only project; execute on Docker and add streamed Ollama-compatible response coverage.
- [~] P2P runner now checks node-offline and provider-Ollama-offline failures at both gateway API and authenticated web `/api/chat` layers, including gateway restart persistence. Still add missing/invalid web service key, gateway-down, timeouts, and explicit no-fallback proof for every gateway language.
- [~] Network isolation preflight now requires both the legacy Ollama canary and provider-local Ollama containers to be running before interpreting reachability probes; verify this preflight on Docker Desktop and Linux.
- [~] Network checker now inspects each running container and requires exact Docker network membership (no extra attachments) for gateway, bridge, web, ingress, node and both Ollama services; verify on Docker Desktop and Linux.
- [ ] Verify web health does not imply inference health; surface distinct gateway/peer/model readiness.
- [ ] Verify per-user limits and gateway service-key limits are applied correctly; track the existing single `web-service` key limitation and implement per-user gateway credentials or a carefully scoped service identity.
- [ ] Add a real browser test that confirms the frontend cannot connect to either Ollama service directly.

**Acceptance:** browser chat returns real Ollama tokens only when a live P2P node is registered; taking the node offline makes web chat fail visibly and predictably.

### P0.4 Make the Docker runner reliable on Windows 11 and Linux/macOS

- [~] GitHub Actions now invokes the same `scripts/p2p.py docker-p2p` acceptance runner developers use, avoiding a second hand-maintained P2P startup sequence. Actual workflow result is pending; test `scripts/p2p.py` and `scripts/p2p.sh` from clean checkouts on Windows 11 PowerShell, Ubuntu, and macOS.
- [~] Fix free-port race: launcher now requests Docker-assigned ephemeral loopback ports and discovers actual mappings after startup; Docker Desktop/Linux execution still pending.
- [~] Use unique per-run Compose project names and unique env/secret files; launcher no longer uses shared `deploy/.env` for P2P runs. POSIX 0600 / Windows ACL restrictions are now applied before writing secret bytes; if teardown fails, preserve the private env file and print a recovery command. Verify Windows ACLs and signal/exception cleanup at runtime.
- [~] Isolate teardown to the random per-run Compose project, explicitly activate all profiles used by the test during `compose down`, and remove its volumes/secret file by default; failed teardown retains the private env file for recovery. Add explicit signal/exception and Windows ACL tests before considering complete.
- [ ] Add `--keep`, `--logs`, `--model`, `--backend cpu|gpu`, `--no-pull` and `--report` options with documented semantics.
- [ ] Detect Docker Desktop WSL2 engine vs native Linux engine; show actionable diagnostics for unavailable daemon, wrong context, insufficient disk/RAM and GPU runtime.
- [ ] Make shell scripts quote paths with spaces and handle PowerShell execution policy without requiring global policy changes.
- [ ] Make setup idempotent; pin Python/npm dependencies; never run global pip installs; use project `.venv`.
- [ ] Add workspace doctor checks for Docker Compose, Ollama, NVIDIA Container Toolkit, ROCm, Vulkan, CMake/Ninja, Go, Rust, Node and Python with optional vs required dependencies clearly distinguished.
- [ ] Produce one standard test report path with commit SHA, OS, architecture, tool versions, model digest, backend and result per test.

**Acceptance:** clean-clone setup and test commands work on Windows 11 and Linux; interrupted tests clean up safely and preserve useful diagnostics.

---

## 3. P1 — Component integration and language parity

### P1.1 Re-establish a clean baseline for every language

- [ ] Run the root test runner from a clean checkout; record all current results rather than copying old counts.
- [ ] Gateways: Go `go test -race ./...`, `go vet ./...`, `govulncheck`; Python unit tests + type/lint checks; TypeScript build/test/audit; Rust `cargo test`, clippy and cargo-audit.
- [ ] Nodes: Python pytest/type/lint; TypeScript build/test/audit; Go test/race/vet/vulncheck; Rust test/clippy/audit; C++ CMake/Ninja/CTest + sanitizer build where supported.
- [ ] Web: `npm ci`, typecheck, lint, unit tests, Playwright, production build and dependency audit.
- [ ] NodeBridge: unit tests, type/lint/security checks, integration tests and dependency audit.
- [ ] Runtime: CMake configure/build, CTest, ASan/UBSan where supported, fuzz targets and real-GGUF tests when fixtures are available.
- [ ] Run Windows and Linux separately; add macOS where the supported backend/toolchain applies.
- [ ] Establish a shared result format and fail CI if a required test is skipped unexpectedly.

### P1.2 Run the complete gateway × node interoperability matrix

Current code has four gateway implementations and five node implementations. NodeBridge is the compatibility boundary today.

- [~] Hardened `scripts/e2e-matrix.py` so every gateway starts with `GATEWAY_OLLAMA_URL` explicitly empty and the matrix requires exactly one expected online node advertising the selected model; run the 20 combinations on a named host and retain results.
- [ ] Host matrix against a real local Ollama: Go/Python/Rust/TypeScript gateways × Python/TypeScript/Go/Rust/C++ nodes (20 combinations).
- [ ] Repeat the matrix in Docker with real Ollama; build each selected gateway/node image from source.
- [ ] Verify each combination uses the same NODE-SPEC version, signed command vectors, gateway registration, model digest, request, streaming result and cancellation semantics.
- [ ] Test model-not-present, unsupported model, stale heartbeat, restart, timeout, overload and authentication failures for every node language.
- [ ] Compare request/response semantics and error taxonomy across all gateways; no gateway should silently route to static Ollama in P2P mode.
- [ ] Run a cross-version compatibility matrix (current protocol + previous supported protocol); reject unknown major versions.
- [ ] Record any intentionally unsupported capability (TLS/mTLS, backend, streaming) as an explicit conformance failure or capability downgrade, never silently pass.

**Acceptance:** 20/20 combinations pass a shared real-Ollama suite on host and in the supported Docker matrix; all combinations prove the node path.

### P1.3 Close known language-specific security/functionality gaps

- [x] Rust node: implement or formally defer CA-file, client certificate/mTLS and SPKI pin support; update NODE-SPEC capability reporting and conformance tests. Done 2026-11-08: implemented with rustls (leaf-certificate pin, as in the other nodes), `tests/tls.rs`.
- [ ] C++ node: complete TLS for Windows/MinGW (or ship a separately hardened TLS sidecar with a documented trust boundary); test cert verification and pinning.
- [x] (2026-11-08) C++ node: owner-only identity key permissions/ACL on Windows; reject reparse-point/symlink attacks and unsafe ACLs.
- [x] (2026-11-08, NODE-SPEC 8.1) Go/Rust/C++ nodes: implement correct Windows CPU utilization instead of reporting zero; add Windows tests.
- [ ] Verify Python GUI actually launches on Windows and Linux; test configuration persistence and secret redaction.
- [x] Add consistent graceful shutdown, cancellation, retry/backoff and reconnect behavior across all nodes. (2026-11-08: NODE-SPEC 11 in all five nodes; see docs/features/node-lifecycle.md.)
- [ ] Ensure all nodes enforce max-two-loaded-models locally; test concurrent model load races and reconciliation.
- [x] (2026-11-08, NODE-SPEC 4 and 8.2) Ensure all nodes enforce CPU/GPU/RAM/VRAM/temperature/queue policy locally; reject gateway overcommit.
- [x] (2026-11-08, NODE-SPEC 10.1) Verify local Ollama URL validation prevents unintended remote SSRF or access to host metadata; make local-provider endpoint configurable but policy-controlled.
- [ ] Standardize structured, redacted logs and stable health/status schema across languages.

### P1.4 Protocol ownership and NodeBridge lifecycle

- [ ] Write a versioned protocol ownership ADR: keep NodeBridge as a first-class service or converge gateway implementations to consume NODE-SPEC directly.
- [ ] Document exact message lifecycle: hello → challenge → auth → capabilities → registration → heartbeat → signed command → events/result → cancel.
- [ ] Add conformance tests that compare each language's canonical serialized bytes and signatures.
- [ ] Add bounded per-peer queues, backpressure, job deduplication, idempotency keys and explicit queue-full responses.
- [ ] Add peer/session expiry, stale registration cleanup, reconnect fencing and key rotation.
- [ ] Add durable job/session/peer state or explicitly define restart recovery semantics; test process crash between command dispatch and result.
- [ ] Add NodeBridge horizontal-scaling strategy (shared state/leases or one bridge per gateway shard); no sticky in-memory assumptions without documentation.
- [ ] Add bridge TLS/mTLS for any cross-host deployment; private Docker HTTP is dev-only.
- [ ] Add per-IP hello/auth rate limits, bounded replay cache, bounded request/event queues and request body/decompression limits.
- [ ] Fix distributed cluster advertisement: bridge must not label a normal Ollama worker as a sharded runtime worker.

---

## 4. P2 — Real model provisioning, capability and scheduling

- [ ] Define model registry identity by immutable SHA-256 digest plus publisher/source metadata; model tags are display names only.
- [ ] Implement safe model provisioning: allowlisted model source, pull authorization, disk quotas, checksum/signature verification, resumable downloads, cancellation and cleanup.
- [ ] Ensure the gateway can request model preparation through a signed typed command; the node independently checks allowlist, disk, memory, backend and policy.
- [ ] Add node states: discovered, authenticated, provisioning, ready, busy, overloaded, draining, offline, quarantined.
- [ ] Ensure status reports distinguish total VRAM, free VRAM, currently reserved VRAM and per-model capacity; never sum peer VRAM as a single device.
- [ ] Add hardware capability reporting for NVIDIA, AMD, Intel and Apple with real hardware tests; keep mocked detection tests clearly labeled.
- [ ] Implement scheduler scoring using compatibility, per-device free memory, model affinity, measured tokens/sec, queue depth, temperature, latency, bandwidth and failure rate.
- [ ] Add placement explainability: why a node was selected/rejected and which constraint was decisive.
- [ ] Add reservations/leases so concurrent requests cannot over-allocate VRAM or load the same model beyond policy.
- [ ] Test CPU-only nodes and mixed CPU/GPU nodes separately.
- [ ] Add model unload/eviction policy, idle TTL and maximum two loaded models per node.
- [ ] Implement and test missing Ollama-compatible endpoints according to priority: `/api/show`, `/api/ps`, `/api/pull`, embeddings endpoints; ensure pull is an authorized node operation, not gateway filesystem access.

---

## 5. P3 — Distributed runtime integration (do not jump here until P0/P1 gates pass)

### P3.1 Make the existing C++ prototype reproducible

- [ ] Re-run CMake/CTest baseline from clean Windows and Linux builds; record which tests are mock, in-process, loopback, real-model and mTLS.
- [ ] Verify pinned GGUF parser against known valid/invalid model fixtures and fuzz malformed offsets, tensor sizes, quantization metadata and integer overflows.
- [ ] Verify model SHA-256 at each worker before loading; fail closed on mismatch or file replacement.
- [ ] Run the optional real Qwen2 GGUF test with a recorded model digest; compare token output against a trusted single-machine baseline.
- [ ] Measure per-stage load time, weight bytes, KV-cache bytes, peak RSS/VRAM, prompt prefill latency and tokens/sec.
- [ ] Validate the pipeline planner with heterogeneous capacity, reserve margins, KV-cache growth, topology latency and failure cases.
- [ ] Keep the current supported scope explicit: two stages, Qwen2, greedy decoding, CPU reference path unless a tested GPU backend is selected.

### P3.2 Complete head-side execution and gateway authorization

- [ ] Implement a head-stage process/library runner that loads only its assigned first layer range and drives `StageHead`.
- [ ] Define the gateway control API for capability inventory, placement request, plan creation, signed plan delivery, worker lease and session status.
- [ ] Integrate the recovered Ed25519 signing-key store selectively into the canonical Go gateway (after code review and API adaptation); keep assignment-signing keys separate from API keys and NodeBridge identity.
- [ ] Add signed plan schema with protocol version, plan/session IDs, model digest, stage assignments, peer IDs, device IDs, layer ranges, memory reservations, expiry, nonce, gateway signer ID and transport requirements.
- [ ] Gateway signs canonical deterministic plan bytes; head and tail independently verify trusted gateway key, signature, expiry, replay ledger, digest, own stage range, peer identities and resource policy.
- [ ] Use durable worker leases and deployment journal to avoid duplicate stage assignments and stale plans after gateway restart.
- [ ] Implement session cancellation and bounded cleanup on either peer disconnecting.
- [ ] Ensure the gateway sends control messages only; head connects directly to tail over mTLS and activation payloads never traverse the gateway.
- [ ] Add a test harness that captures network interfaces/bytes and proves no tensor/activation frame is sent to the gateway.

### P3.3 Two-machine CPU/LAN then GPU/LAN proof

- [ ] Two Linux machines on a controlled LAN; one head worker and one tail worker; real model too large for the configured per-worker layer allocation (or explicitly state if it fits individually).
- [ ] Install model file on both machines; verify identical SHA-256; load only assigned stage tensors on each machine.
- [ ] Establish mutual TLS 1.3 with CA validation, client certificates, certificate-to-peer-ID binding, revocation/rotation and no plaintext fallback.
- [ ] Gateway signs the execution plan; both workers independently reject tampered/expired/replayed/unauthorized plans.
- [ ] Head sends activation tensors directly to tail; tail returns token IDs directly to head; gateway carries no activation bytes.
- [ ] Compare output tokens with the single-machine baseline; record acceptable numeric/output tolerance and exact model/runtime/compiler versions.
- [ ] Kill head, tail, gateway and network links separately; prove cancellation, lease expiry, no stale execution and safe retry/reschedule.
- [ ] Only after CPU/LAN proof, run Linux + NVIDIA CUDA with one GPU per physical machine; record nvidia-smi, driver/CUDA versions, VRAM and throughput.
- [ ] Add a third peer and validate 3+ pipeline stages before attempting tensor parallelism.
- [ ] Publish raw benchmark data and limitations; do not claim WAN viability without measurements.

### P3.4 GPU/backend roadmap

- [ ] Establish one backend interface and capability contract for CPU, CUDA, ROCm/HIP, Vulkan and Metal.
- [ ] First backend: Linux NVIDIA CUDA; prove a single stage matches CPU/reference output and respects memory budgets.
- [ ] Next: AMD ROCm/HIP on real AMD hardware; then Vulkan; then Apple Metal.
- [ ] Keep backend selection explicit and fail closed if a requested backend is unavailable; no silent CPU fallback.
- [ ] Add per-backend CI where runners/hardware exist; otherwise publish reproducible manual test plans and mark unverified.
- [ ] Evaluate llama.cpp/ggml integration against the existing Qwen2 stage executor; reuse mature kernels where layer-range support and correctness permit, do not assume generic llama.cpp RPC is secure.
- [ ] Benchmark quantization, activation dtype, compression, batch size and KV-cache strategies.

### P3.5 Multi-peer reliability and scaling

- [ ] Persistent KV-cache ownership and session state per stage.
- [ ] Checkpoint and restart semantics; stage replacement and session migration.
- [ ] Multi-session worker scheduling with fair queueing and isolation.
- [ ] Adaptive compression negotiation (gzip baseline; zstd/lz4 where both peers advertise support).
- [ ] WAN-aware scheduling based on measured bandwidth, RTT, jitter and loss; reject impractical placements.
- [ ] Benchmark 2, 3, 4+ peers; compare single-machine, multi-GPU same-host, LAN and WAN.
- [ ] Evaluate tensor parallel collectives (all-reduce/all-gather/reduce-scatter) only after pipeline parallelism is correct and measured.

---

## 6. P4 — Operations, security and release readiness

- [x] Add OpenTelemetry trace IDs across gateway → node → Ollama; never log prompts, API keys, private seeds or raw activations. Done 2026-11-17 for the Go gateway (opt-in, docs/features/request-tracing.md).
- [ ] Tracing follow-ups: the website starts traces and sends `traceparent`; Python, TypeScript and Rust gateways; federated member gateways join the hub's trace; an explicit `max_traces` for the local viewer.
- [ ] Structured JSON logs with event IDs, peer IDs, job IDs, stage IDs, model digest, timings and sanitized errors.
- [ ] Prometheus metrics for node/bridge/gateway queue, active jobs, retries, timeouts, inference tokens/sec, memory and failures.
- [ ] Load tests: ramp concurrency, burst traffic, long prompt, long generation, slow worker, slow Ollama, bridge overload and gateway saturation.
- [ ] Soak tests: 24h minimum initially; memory/FD/queue/replay-cache/lease growth and reconnect cycles.
- [ ] Chaos tests: kill containers, restart Docker daemon, drop packets, delay/reorder traffic, fill disk, exhaust memory and rotate credentials.
- [ ] Threat-model review: malicious gateway, malicious worker, compromised bridge, replay, request tampering, forged capability reports, model poisoning, supply-chain compromise, SSRF, decompression bombs, resource exhaustion and denial of service.
- [ ] Fuzz JSON/protobuf/frame decoders, GGUF parser, compression, canonical serialization, signature verification and protocol state machines.
- [ ] Verify container non-root, read-only root FS, no capabilities, seccomp/AppArmor where supported, resource quotas, read-only model mounts and least-privilege network membership.
- [ ] Verify TLS minimum versions, hostname validation, CA pin/rotation, mTLS identity binding, revocation and fail-closed certificate errors.
- [ ] Verify backup/restore of gateway state, bridge state, node identity, plan ledger, model metadata and web DB.
- [ ] Complete dependency/license review, SBOM, signed image provenance, scanner signature verification and release artifact checksums.
- [ ] Complete public network abuse policy, trust domains, contributor consent, quotas/accounting, reputation and incident response.
- [ ] Complete production readiness checklist before public exposure.

---

## 7. Ordered test ladder and release gates

Do not skip a gate because a later demo appears to work.

| Gate | Test level | Required proof | Blocks next gate? |
|---|---|---|---|
| G0 | Static/unit | All modules build, unit tests pass, vectors match | Yes |
| G1 | Node ↔ local Ollama | Each node language reaches a real local Ollama; correct model/digest, load/unload, streaming | Yes |
| G2 | Node ↔ NodeBridge | All node languages authenticate, register capabilities, heartbeat, receive signed command and stream events | Yes |
| G3 | Gateway ↔ NodeBridge ↔ node ↔ Ollama | Direct Ollama disabled and network-isolated; inference attributable to node; offline tests fail closed | Yes |
| G4 | Web ↔ gateway ↔ node ↔ Ollama | Browser chat and APIs use gateway only; no direct Ollama route; negative tests | Yes |
| G5 | Docker language matrix | 4 gateways × 5 nodes with real Ollama, shared contract and reports | Yes for parity claim |
| G6 | Multi-node scheduling | Multiple independent Ollama providers, distinct identities, placement/failover/load accounting | Yes |
| G7 | C++ sharding local/LAN | Real GGUF stages, signed plans, direct mTLS worker-to-worker activation flow | Yes |
| G8 | Two-machine GPU | Two physical GPU hosts, model split, output correctness, gateway not in tensor path | Yes for distributed GPU claim |
| G9 | Scale/production | Soak, chaos, security, backups, observability, deployment hardening | Yes for public release |

### Test classification vocabulary

Every test result must be labeled exactly as one of:
- **UNIT** — isolated function/class with mocks or fakes.
- **COMPONENT** — one service with its direct dependency mocked or local.
- **INTEGRATION-LOCAL** — real services on one host/container network.
- **DOCKER-INTEGRATION** — real built containers with service networking and persistent volumes.
- **HARDWARE** — actual CPU/GPU device and driver exercised.
- **MULTI-HOST** — two or more physical/VM hosts communicating over a real network.
- **DISTRIBUTED-SHARD** — a model is partitioned and actual activation/tensor data crosses workers.
- **SECURITY-NEGATIVE** — intentionally invalid identity/plan/request/network path is rejected.
- **LOAD/SOAK/CHAOS** — performance, duration or failure-injection evidence.

A passing UNIT test never upgrades a MULTI-HOST or DISTRIBUTED-SHARD status.

---

## 8. Standard Docker test profiles to implement

| Profile | Services | Purpose |
|---|---|---|
| `component-mock` | Gateway + NodeBridge + one node + mock Ollama | Fast deterministic component CI; never evidence of real inference |
| `p2p-real-ollama` | Web + gateway + bridge + node + real Ollama, segmented networks | Canonical single-node P2P flow; node is the only path to Ollama |
| `p2p-negative` | Same stack plus test controller | Stop node/Ollama, invalid credentials, replay, cancellation, no-fallback assertions |
| `p2p-language` | Parameterized gateway/node image pair + real Ollama | Cross-language container matrix |
| `p2p-multi-node` | Gateway + bridge + 2+ node/Ollama provider pairs | Scheduling, capacity, failover, provider isolation |
| `runtime-two-stage` | Gateway plan issuer + head + tail + real GGUF | Signed two-stage local/LAN pipeline; no gateway tensor relay |
| `runtime-gpu` | GPU-enabled head/tail workers + real GGUF | Actual CUDA/ROCm/etc. backend and VRAM execution |
| `runtime-chaos` | Any distributed profile + fault injector | Peer loss, replay, slow links, restart, disk/memory pressure |

All real profiles must:
1. use per-run unique project/network/volume names and generated secrets;
2. pull a model once and pin its digest for the test;
3. use resource limits and health/readiness checks;
4. capture sanitized logs and machine-readable results;
5. tear down only resources created by that test;
6. preserve model cache only when explicitly requested;
7. never publish Ollama, bridge or worker ports to the host by default;
8. never silently downgrade to mock, simulation, direct Ollama or CPU when GPU was requested.

---


## 8.1 Architecture guardrails and design decisions for implementation

- The production provider topology is provider-owned: the P2P node is configured with a provider-local Ollama endpoint and is the only service allowed to reach that endpoint. Gateway and web must not share a network with provider inference services.
- The web app sends inference only to the gateway (GATEWAY_URL); it must not have OLLAMA_URL, direct provider addresses, or a test-only local fallback in P2P mode.
- The gateway's node port (and NodeBridge for the other gateways) is a protocol endpoint, not a compute worker and not an Ollama proxy. It receives authenticated node events and maps gateway inference requests to signed node commands.
- Keep the current Go gateway as the reference control plane while enforcing API/protocol conformance across Python, TypeScript and Rust gateways. Keep all five node languages as separately tested implementations; a Python Docker test never validates the other node languages.
- For the Go gateway the maintainer decided on 2026-11-07 to move NodeBridge's job into the gateway and drop the bridge from Compose (section 0.6). Keep NodeBridge for the Python, TypeScript and Rust gateways until they have built-in attachment or an ADR retires it; retiring it needs the complete matrix to pass first.
- For true model sharding, gateway issues signed plans and controls leases only. Head/tail workers establish authenticated direct data-plane connections; tensor/activation frames must never transit gateway, web or NodeBridge.
- First distributed target: two Linux hosts, one GPU each, pipeline parallelism, existing native backend/C++ runtime. CPU/in-process/loopback simulations are stepping stones, not proof of distributed GPU support.
- Never infer capability from reported aggregate VRAM. Placement uses per-device capacity and reserves. A node independently enforces model digest, assigned layers/device, memory, policy, plan expiry, replay and cancellation.
- No arbitrary shell, command, binary, filesystem or tool execution on provider nodes. Remote operations remain typed and allowlisted.

## 9. Active sprint — do these in order

- [~] **A1 — Implemented in Compose:** segmented internal networks, separate provider Ollama, fixed-upstream ingress and gateway default-deny Ollama networking. Added a live legacy Ollama canary so probes test that the gateway cannot reach any Ollama service, not merely that one is stopped. Network checks also verify web→gateway, gateway→bridge, node→bridge, no node→gateway bypass, no web↔bridge path, bridge peer registration and host ingress reachability. Docker Desktop host-port publishing and runtime probes remain pending.
- [~] **A2 — Removed `OLLAMA_URL` from the web container; gateway direct Ollama networking is now disabled by default.** Legacy direct mode requires an explicit Compose overlay. Run fail-closed gateway-mode assertions and registry inspection next.
- [ ] **A3 — Strengthen P2P smoke instrumentation** with correlation IDs, node execution proof, model digest and bridge/gateway registry assertions.
- [~] **A4 — Added negative no-node and no-provider-Ollama smoke cases** that require 5xx rather than a direct fallback, followed by service restart, peer re-registration, network checks and a successful recovery inference. Execute on Docker Desktop/Linux and confirm exact failure taxonomy.
- [~] **A5 — Web-server P2P smoke added:** authenticated session/CSRF, model listing and `/api/chat` now run through the base-only Compose project, followed by gateway restart and a second network-isolation check. Add Playwright/browser automation, streaming/progress and cross-service correlation IDs.
- [~] **A6 — Make runner secrets, Compose project names and ports per-run isolated**; random project, disposable secrets, POSIX/Windows ACLs, Docker-assigned ports and scoped volume cleanup are implemented; verify Ctrl-C/termination and both host platforms.
- [~] **A7 — Run P2P Docker integration on Windows 11 Docker Desktop and Linux Docker Engine**; record results. **Windows 11 / Docker Desktop passed 2026-11-07:** `scripts/p2p.py docker-p2p --model llama3.2:1b`, 201 PASS / 0 FAIL (run 5; DOCKER-INTEGRATION + SECURITY-NEGATIVE, Python node via NodeBridge; see STATUS.md). Linux Docker Engine not run. **Bridge-less layout, 2026-11-07:** 189 PASS / 0 FAIL for each of the Python, Go, Rust, TypeScript and C++ nodes (python, rust, typescript, cpp on `2d30100`; go on `f8a9305` after the musl regex fix).
- [ ] **A8 — Obtain the first passing CI Docker P2P integration result** and resolve all failures before marking PR #33 ready. Blocked: GitHub Actions minutes are used up (2026-11-02); the manual Windows run (A7) stands in until CI returns.
- [~] **A9 — Run each node language against the same real Ollama profile**, first host-based then containerized. Containerized done 2026-11-07 on Windows Docker Desktop (189 PASS / 0 FAIL for each of the Python, Go, Rust, TypeScript and C++ nodes (python, rust, typescript, cpp on `2d30100`; go on `f8a9305` after the musl regex fix)); Linux Docker Engine pending.
- [ ] **A10 — Run gateway × node interoperability matrix and publish conformance report.**

**Do not start distributed sharding implementation until A1–A8 are stable.** The sharded runtime design is already present; first we need a trustworthy provider and orchestration path to attach it to.

---

## 10. Completion tracking and evidence format

For every completed item, append/update `STATUS.md` and the relevant traceability row with:

```text
Task ID:
Commit / PR:
Test classification:
Host OS + architecture:
Toolchain / Docker / driver:
Gateway language + node language:
Model tag + immutable digest:
Backend (CPU/CUDA/ROCm/Vulkan/Metal):
Command:
Result (PASS/FAIL/SKIP):
Assertions passed / failed:
Log/report artifact:
Known limitations:
```

Rules:
- Check off only the smallest independently verifiable task.
- A failed test stays visible with the failure reason and a linked issue/task.
- A skipped test is not a pass.
- Update this file, `STATUS.md`, and `docs/REQUIREMENTS_TRACEABILITY.md` in the same PR whenever a requirement's state changes.
- Update the component-specific TODO/ROADMAP/TEST_RESULTS files when changing that component.
- Keep old test evidence dated; do not rewrite historic claims as if they were run on the current commit.
- Every code change includes tests and docs; every protocol change includes versioning/conformance vectors.
- Use a feature branch and reviewable PRs; do not push unreviewed architecture changes directly to `main`.

## 11. Explicit non-goals until the foundations pass

- No Ollama fork/virtual-GPU work until adapter gap analysis justifies it (ADR-014).
- No arbitrary remote shell, process, binary or plugin execution on volunteer nodes.
- No gateway relay of tensor/activation payloads.
- No Internet-wide tensor parallelism claims before LAN and WAN benchmarks.
- No claim that aggregate VRAM equals one contiguous GPU.
- No GPU backend marked supported based on detection alone.
- No model pull from arbitrary URLs or untrusted registries.
- No public volunteer network deployment before identity, isolation, quota, abuse and recovery controls are tested.

---

## 12. Source-of-truth document map

- Current handoff and historical test evidence: [STATUS.md](STATUS.md)
- Requirement ownership and evidence: [docs/REQUIREMENTS_TRACEABILITY.md](docs/REQUIREMENTS_TRACEABILITY.md)
- Release gate: [docs/production-readiness.md](docs/production-readiness.md)
- Network and control/data plane: [docs/universal-architecture.md](docs/universal-architecture.md)
- Gateway contract: [P2P-AI-Gateways/SPEC.md](P2P-AI-Gateways/SPEC.md)
- Node contract and vectors: [P2P-AI-Nodes/spec/NODE-SPEC.md](P2P-AI-Nodes/spec/NODE-SPEC.md), [vectors.json](P2P-AI-Nodes/spec/vectors.json)
- Node attachment: [docs/api/node-port.md](docs/api/node-port.md) (NodeBridge removed, ADR-031)
- Docker topology: [docs/configuration/docker-compose.md](docs/configuration/docker-compose.md)
- Real P2P smoke: [docs/commands/p2p-docker-smoke.md](docs/commands/p2p-docker-smoke.md)
- C++ runtime TODO: [P2P-AI-Distributed/CPP/docs/TODO.md](P2P-AI-Distributed/CPP/docs/TODO.md)
- Sharded runtime limitations: [P2P-AI-Distributed/CPP/docs/features/sharded-inference.md](P2P-AI-Distributed/CPP/docs/features/sharded-inference.md)
- Prior archive recovery: [docs/INTEGRATION_AUDIT_PREVIOUS_WORK.md](docs/INTEGRATION_AUDIT_PREVIOUS_WORK.md)
