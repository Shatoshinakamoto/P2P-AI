# P2P-AI — Architecture Decisions

The one list of architecture decision records (ADRs) for the whole repository. Until 2026-11-08 there were two
copies, `distributed-ai-model-network/docs/DECISIONS.md` and `p2p-ai-model-network/docs/DECISIONS.md`. ADR-001 to
ADR-010 were the same in both. ADR-011 to ADR-013 had the same numbers but different decisions, and ADR-014 was in
only one of them. They are merged here:

| Here | Was in `distributed-ai-model-network` | Was in `p2p-ai-model-network` |
|---|---|---|
| ADR-001 to ADR-010 | same | same (ADR-009 had the older NVIDIA-only wording) |
| ADR-011 C++ runtime and data plane first | ADR-011 | part of ADR-011 "Languages chosen per subsystem" |
| ADR-012 Two projects, languages per subsystem | ADR-012 | ADR-011 and ADR-012, merged |
| ADR-013 Fail-closed verification until real crypto is wired | ADR-013 | none |
| ADR-014 Public API is Ollama-compatible | none | ADR-014 |
| ADR-015 Compression is optional, never needed for correctness | none (cited in code, never written down) | none (cited in code, never written down) |
| ADR-016 Request and model distribution before distributed execution | none | ADR-013 (renumbered) |

Code comments that cite ADR-012 or ADR-013 (in `P2P-AI-Distributed/CPP/runtime`, then `distributed-ai-model-network/runtime`) use the numbering of the
first column, so their meaning did not change. `runtime/include/p2pgpu/compression.hpp` (and the removed legacy
gateway's compression config) cited an "ADR-015" for optional compression that was in neither file; it is written down
below with that number, so the comment stays correct. Add new decisions at the end with the next number; do not reuse a
number. Status changes are dated.

## ADR-001 — Gateway Is Control Plane Only

Status: Accepted

The gateway coordinates peers, scheduling, model placement, sessions, and policy. It must not relay tensor/activation payloads during normal distributed execution.

Reason:
- avoids gateway bandwidth bottleneck
- improves scalability
- separates trust/control from high-volume data
- permits direct worker-to-worker transport

## ADR-002 — Pipeline Parallelism First

Status: Accepted

The first true distributed execution mode is pipeline parallelism.

Reason:
- lower communication frequency than tensor parallelism
- easier to implement
- better fit for ordinary LANs
- provides a concrete proof that one model can span multiple machines

Tensor parallelism remains a planned capability.

## ADR-003 — Backend-Neutral Runtime

Status: Accepted

Protocol and runtime abstractions must not depend on Ollama or llama.cpp.

Initial backend may be llama.cpp/GGML.

Reason:
- allows CUDA, ROCm, CPU, and future accelerators
- prevents protocol lock-in
- keeps project differentiator focused on distributed execution

## ADR-004 — No Arbitrary Remote Execution

Status: Accepted

Workers expose typed operations such as model loading, tensor allocation, graph execution, transfer, cancellation, and health reporting. They do not expose shell or arbitrary command execution.

Reason:
- limits attack surface
- protects contributor machines
- makes authorization enforceable

## ADR-005 — Model Identity Uses Cryptographic Digest

Status: Accepted

Human-readable model names are metadata. Cryptographic digests are integrity identifiers.

Reason:
- prevents silent model substitution
- enables content-addressed caching
- supports reproducible execution plans

## ADR-006 — Worker Enforces Local Policy

Status: Accepted

A gateway instruction is not sufficient authorization. The worker independently validates identity, signed plan, model digest, device assignment, session authorization, and local resource policy.

Reason:
- prevents a compromised gateway from becoming unrestricted root authority over every worker.

## ADR-007 — Initial Failure Recovery Is Abort + Reschedule

Status: Accepted

The first runtime does not attempt transparent mid-generation worker replacement. A failed session is safely terminated and may be rescheduled.

Reason:
- substantially simpler correctness model
- checkpointed distributed KV recovery is deferred until the basic runtime is proven.

## ADR-008 — Control/Data Plane Separation

Status: Accepted

Control messages and tensor/activation data use logically separate channels and responsibilities.

Reason:
- protects tensor throughput from control traffic
- simplifies observability
- enables future high-performance transports

## ADR-009 — Initial Hardware Target

Status: Accepted

First physical prototype targets Linux + a GPU (NVIDIA CUDA or AMD ROCm/HIP; Vulkan is the portable path, e.g. AMD on Windows) + two machines + one GPU per machine. The ComputeBackend plan is CPU, CUDA, ROCm/HIP, Vulkan, Metal (`BackendKind`); nothing is vendor-gated. Ollama already supports ROCm/Vulkan.

Reason:
- reduces platform complexity while proving the distributed architecture.

## ADR-010 — Existing Native Inference Backend First

Status: Accepted

Use an established inference backend for GPU math/model execution rather than initially implementing transformer kernels from scratch.

Reason:
- distributed runtime is the project's novel component
- avoids duplicating mature GPU kernel and quantization work

## ADR-011 — C++ Runtime and Data Plane First

Status: Accepted (supersedes the earlier "Java is the primary control/runtime language" working assumption)

The worker/runtime contract for sharded inference is built in C++20 first; the control plane follows once the worker
contract is known.

Reason:
- native GPU ecosystems (CUDA, llama.cpp/GGML, NCCL) are C/C++
- avoids JNI/FFM friction

## ADR-012 — Two Projects, Languages Per Subsystem

Status: Accepted. Layout updated 2026-11-08 (see below).

The work splits into a data plane (the C++ sharded runtime in `P2P-AI-Distributed/CPP`, and the compute-supplier
nodes) and a control plane (gateways, web, protocol). Each folder owns its language and toolchain. The execution-plan
schema is owned by the runtime; the control protocol carries it.

Languages as first chosen: Protobuf for the control protocol; Go for the gateway, worker, CLI and Ollama integration;
C++ for native inference adapters and the runtime; TypeScript and React for the web app; Python only for tooling and
benchmarks; Rust only if later justified by tests. Reason: Ollama is Go plus native C/C++, GPU ecosystems are native,
and a clean Go/C++ boundary is preferred over JNI/FFM.

Update 2026-11-08: the control plane now lives in `P2P-AI-Gateways/` (Go is the reference gateway; Python,
TypeScript and Rust gateways follow the same `SPEC.md`) and the nodes in `P2P-AI-Nodes/` (Python, Go, Rust,
TypeScript, C++), following the `<Project>/<Language>/` convention. The web app moved from `p2p-ai-model-network/web`
to `P2P-AI-Web/TypeScript` on 2026-11-08; the gateways sign execution plans in the format the C++ runtime verifies.

## ADR-013 — Fail-Closed Verification Until Real Crypto Is Wired

Status: Accepted. Updated 2026-11-08: real crypto is wired.

No hand-rolled cryptography. Until a vetted signature library is wired in, `DenyAllVerifier` rejects every plan, and
the test-only verifier is labeled INSECURE — DEV ONLY.

Update 2026-11-08: `Ed25519Verifier` (libsodium) verifies execution plans and stage messages, and `MtlsTransport`
(OpenSSL, TLS 1.3, POSIX only) authenticates and encrypts worker-to-worker traffic. Both are enabled by
configuration. The stage worker refuses to start without a valid trust file and a pinned key for each trusted
gateway (exit 2), so it still fails closed. `DenyAllVerifier` and `PlainTcpTransport` remain, the latter labeled
INSECURE — DEV ONLY.

## ADR-014 — Public API Is Ollama-Compatible; Do Not Fork Ollama Initially

Status: Accepted

Wrap and integrate Ollama first; consider a fork only after the protocol stabilizes. The gateways expose Ollama- and
OpenAI-compatible APIs.

## ADR-015 — Compression Is Optional and Configurable

Status: Accepted (recorded 2026-11-08; the decision was already cited in `runtime/include/p2pgpu/compression.hpp`)

Compression of prompts, attachments and activations is optional and set by configuration. It must never be needed for
correctness: the uncompressed path always works, and a peer that does not support a format gets uncompressed data.
Compressed data is identified by digest, not by name (ADR-005), and decompression is bounded to stop decompression
bombs (CWE-409, CWE-770). Today the gateways gzip node request bodies above `GATEWAY_COMPRESS_MIN_BYTES` when the node
accepts gzip, and the C++ runtime ships only the `NoCompression` passthrough ([features/compression.md](features/compression.md)).

## ADR-016 — Build Request and Model Distribution Before Distributed Model Execution

Status: Accepted (was ADR-013 in `p2p-ai-model-network/docs/DECISIONS.md`)

The network must be useful even if cross-machine tensor execution never becomes practical (design PDF section 27):
routing whole requests to nodes that each run a full model comes first, sharded inference second.

## ADR-017 — NodeBridge Lifecycle: Retire It From Deployments

* **Status:** Accepted, option A (2026-11-08), by the project's default rule: the maintainer was asked and option A applies until they choose otherwise. Changing it means updating this ADR.
* **Deciders:** the maintainer
* **Sources:** NEXT_TODO P1.4 ("versioned protocol ownership ADR") and 8.1, `docs/MASTER-TODO.md` section 1, `P2P-AI-Gateways/NodeBridge/README.md`

### Context

Nodes speak NODE-SPEC (`P2P-AI-Nodes/spec/NODE-SPEC.md`): they call out to `/v1/node/{hello,auth,capabilities,heartbeat,events,command_result}` and run only Ed25519-signed jobs. The gateways speak the older gateway contract (`P2P-AI-Gateways/SPEC.md`: `/v1/nodes/register|heartbeat`, with the gateway calling `<endpoint>/api/chat` under HMAC).

**NodeBridge** (`P2P-AI-Gateways/NodeBridge`, about 520 lines of Python) translates between the two. Since 2026-11-07 the **Go gateway** does the same job in process on its node port (`GATEWAY_NODE_LISTEN`, about 1,000 lines in `node_attach.go` plus 400 for approval), and no Compose file starts NodeBridge any more. Since 2026-11-08 the Go gateway also has node approval, and since this change it has a public Compose file with TLS on the node port.

The other three gateways (Python, TypeScript, Rust, together about 5,400 lines) still have no node port, so they reach nodes only through NodeBridge. Today NodeBridge is used only by the host test matrix (`scripts/e2e-matrix.*`, `scripts/e2e_tiers.py`).

NodeBridge as it stands has gaps the Go gateway does not: no TLS (its README says to put a reverse proxy in front), no per-IP hello rate limit, in-memory single process, no node approval, and it labels a normal Ollama worker in a way that can be mistaken for a sharded runtime worker (NEXT_TODO P1.4).

### Options

| | A. Retire NodeBridge from deployments (freeze, test-only, then delete) | B. Port node attachment to Python, TypeScript and Rust, then delete NodeBridge | C. Keep NodeBridge as a supported service |
|---|---|---|---|
| Work now | Small: mark it frozen and test-only, keep the matrix running | Large: about 1,400 lines of Go behaviour (attach, signing, approval, bounds) per language, three times, plus tests | Large: TLS, rate limits, approval, replicas, all in the bridge |
| Production surface | One gateway (Go) and no extra network service | Four gateways to secure and keep equal | Go gateway plus a second network service to secure and operate |
| Risk | The other gateways cannot serve real nodes until ported | Drift between four implementations of a security boundary | Two code paths for the same boundary (Go in process, bridge) |
| Fits the language plan | Yes: ports wait for the shared conformance suite (golden frames, signed plans) | Only once that suite exists | Works against it |

### Decision: A

1. The **Go gateway is the only production gateway** for node attachment. Every Compose file, the public gateway file and the peer-node installer target it.
2. **NodeBridge is frozen and test-only.** No new features; security fixes only. It must never be exposed beyond loopback or a private test network, and no deployment document may describe it as a way to run a gateway.
3. The Python, TypeScript and Rust gateways stay **reference implementations** for the API until each gets built-in attachment that passes the shared conformance suite (`docs/language-roadmap.md`: golden NODE-SPEC frames, signature vectors, approval and bounds tests). A port is a normal feature per language, in any order.
4. **NodeBridge is deleted** when no test needs it: either all three gateways attach natively, or the host matrix drops the non-Go gateways for node traffic.

### Consequences

* Security work on node attachment (TLS, approval, replicas, attestation) is done once, in Go.
* `scripts/e2e-matrix.*` keeps exercising NodeBridge with the Python, TypeScript and Rust gateways on loopback, so the protocol stays covered across languages until the ports land.
* The NodeBridge README already says "legacy adapter"; it gains a pointer to this ADR. P1.4's "NodeBridge horizontal-scaling strategy" and "bridge TLS/mTLS" items become void under A (they apply to the Go node port instead: [features/gateway-replicas.md](features/gateway-replicas.md), [configuration/gateway-compose.md](configuration/gateway-compose.md)).
* If the maintainer picks B or C instead, this ADR is updated and the work is added to `docs/MASTER-TODO.md` section 1.

### Security notes

Option A shrinks the attack surface (NIST SP 800-53 CM-7, SA-8 least functionality and secure design) and keeps one implementation of an authentication boundary (CWE-287/CWE-306 risks are reviewed once). It does not by itself make any gateway compliant with a standard.

## ADR-018 — Keep Node's Built-In `node:sqlite` for the Web App's Single-Node Store

Status: Accepted (2026-11-08). Recorded as an accepted risk in [SECURITY-LOG.md](SECURITY-LOG.md). It was written
as "ADR-015" and then "ADR-017" on the web branch; both numbers were taken on `main` first (compression and
NodeBridge), so it is ADR-018.

Context: `P2P-AI-Web/TypeScript/src/lib/db.ts` uses `node:sqlite` (`DatabaseSync`). It was flagged as
"experimental" when the app ran on Node 22. The runtime image now runs Node 26.13.0 (digest-pinned `node:26-alpine`),
where the module loads without an experimental warning (checked 2026-11-08 in the web image, SQLite 3.54.0). Upstream
PR nodejs/node#61262, "sqlite: mark as release candidate", moves it to stability 1.2 (release candidate). The exact
stability line in the v26 docs was not checked, because nodejs.org blocked the fetch.

Options:
1. Keep `node:sqlite`. No native addon, no extra supply chain, patched together with Node.
2. `better-sqlite3`: mature, but a native addon (prebuilt binaries or a compiler toolchain in the image build, one more
   package to track for CVEs). It gives no feature the app needs.
3. PostgreSQL (`p2p-ai-model-network/database/schema.sql`): needed only for several web replicas; adds a service to
   run and secure.

Decision: option 1. Constraints that keep the risk small:
- All SQL goes through `db.ts` (`all`/`get`/`run` with bound parameters, CWE-89), so a later swap touches one file.
- The Node major is pinned by the image digest and the CI web job runs the same major (26).
- Uses only the stable core API (`DatabaseSync`, `prepare`, `exec`); none of the `statement.set*` methods that upstream
  discussed removing.

Revisit when: a Node release changes the `node:sqlite` API, more than one web instance is needed (then PostgreSQL), or
SQLite needs encryption at rest beyond the volume (then the store, not the driver, changes).
