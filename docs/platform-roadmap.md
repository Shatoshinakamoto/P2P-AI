# Platform Roadmap: Language-Aware Peers, Bundled Images, Gateway of Gateways, MCP Toolkits

**Status:** plan only. Nothing on this page is implemented unless a phase says so. Added 2026-11-07 from the
maintainer's product brainstorm; updated the same day with the gateway-to-node connection decision and a scan of all 122
Markdown files for goals. Every open goal, with its source, is in [MASTER-TODO.md](MASTER-TODO.md); the detailed test plan
is [../NEXT_TODO.md](../NEXT_TODO.md). Existing groundwork: [features/file-attachments-and-agentic-workspaces.md](features/file-attachments-and-agentic-workspaces.md)
(attachments, workspaces, ZIP handling) and [language-roadmap.md](language-roadmap.md) (which languages the gateways and nodes are written in).

## 0. All roadmaps and where goals live

| Document | What it plans | Status (2026-11-07) |
|---|---|---|
| This page | Product phases 0-7: dev stacks, capabilities, execution evidence, bundled images, MCP toolkits, release packages, gateway of gateways | Phase 0 done, phase 1 in progress, phase 2 done (probe jobs came with phase 4), phase 3 built except the web button, phase 4 parts 1 and 2 built (2026-11-08) and Docker-tested on the PC (2026-11-09) |
| [MASTER-TODO.md](MASTER-TODO.md) | Every open goal from every document, grouped, with its source | Refreshed 2026-11-07 |
| [../NEXT_TODO.md](../NEXT_TODO.md) | Ordered test ladder and release gates G0-G9, Docker profiles, evidence format, non-goals | G0-G3 met on one Windows host for the Python node |
| [../P2P-AI-Distributed/CPP/docs/ROADMAP.md](../P2P-AI-Distributed/CPP/docs/ROADMAP.md) | Sharded runtime milestones M0-M8 (two-GPU pipeline to public network) | M0 done; M1 partly (tail-stage worker, no head driver) |
| [GO_FILE_AGENT_HERMES_API.md](GO_FILE_AGENT_HERMES_API.md) | Files, artifacts, workspaces, agent runs, MCP host, Hermes | Design; workspace and ZIP engine exist in the Go node |
| [language-roadmap.md](language-roadmap.md) | Which language each part is written in; conformance suite | All 5 nodes and 4 gateways exist; conformance suite open |
| [latency-roadmap.md](latency-roadmap.md) | Measure first, then streaming, routing, compression, speculative decoding | Stage 0 (measurement) open |
| [gui-roadmap.md](gui-roadmap.md) | Node and gateway desktop GUIs | Prototypes only |

Gates and phases depend on each other: phase 1 below is NEXT_TODO gate G5 (language matrix), phase 6 needs G9
(production readiness), and the sharded runtime (M1+) waits for G6 (multi-node scheduling).

## 1. Overview

Today a user picks a **model**. The goal is that a user can also pick **what a peer can do**:

1. Peers advertise the programming languages and toolchains installed in their sandbox, and the OS of their image.
2. A user asks for "Python 3.13 + Node 22 on Debian, with tests run" and the gateway routes the job to a peer that has them.
3. The peer runs the work in its sandbox and returns **full evidence**: every command, its exit code, stdout, stderr,
   duration, and the files it produced, not just a pass/fail bit.
4. The peer compresses the produced files, sends them to the gateway, and the user downloads them from the web frontend.
5. Ready-made Docker images ship with toolchains and the node pre-installed, so anyone can join the developer network
   with one command.
6. Later, a public **gateway of gateways** aggregates independent gateway networks and a private operator website
   monitors them.
7. Pre-bundled **MCP toolkits** give peers a standard, curated set of tools for coding agents.

## 2. Image and container model

### Naming

| Image | Contents | Tag examples |
|---|---|---|
| `p2p-node:<lang>` | Peer node written in `<lang>` (cpp, go, rust, python, typescript) | `p2p-node:go`, `p2p-node:cpp` |
| `p2p-node:<lang>-<toolkit>-<os>` | Node plus a bundled sandbox toolkit and base OS | `p2p-node:go-dev-debian12`, `p2p-node:rust-python-ubi9` |
| `p2p-gateway:<lang>` | Gateway written in `<lang>` (go, rust, python, typescript) | `p2p-gateway:go` |
| `p2p-web` | The public web frontend (one image, TypeScript only) | `p2p-web:1.0.0` |
| `ollama/ollama` | Upstream Ollama, pinned by digest | unchanged |

The node's own language (how the node is written) and the sandbox toolkit (what it offers to users) are separate
choices. A Go node can offer a Python/Rust sandbox.

The current repo already has the first half: `GATEWAY_LANG` / `NODE_LANG` select `deploy/Dockerfile.gateway.<lang>`
and `deploy/Dockerfile.node.<lang>` ([configuration/docker-compose.md](configuration/docker-compose.md)).

### Development stack: exactly 4 containers per language under test

For each language being tested, one Compose project with four services:

```mermaid
flowchart LR
  subgraph dev["dev stack for LANG (one Compose project)"]
    web["web"] -->|web_control| gw["p2p-gateway:LANG"]
    node["p2p-node:LANG"] -->|enroll + jobs| gw
    node -->|provider_backend| ollama["ollama"]
  end
  user(("browser / API")) -->|127.0.0.1 only| web
  user -->|127.0.0.1 only| gw
```

Rules:
- One project per language (`p2p-dev-go`, `p2p-dev-rust`, ...) so several can run side by side with separate volumes and
  networks. Host ports come from Docker (ephemeral, loopback only), like `scripts/p2p.py docker-p2p` already does.
- The gateway never reaches Ollama directly (P2P-only rule from #36). Only the node can.
- **Decision (maintainer, 2026-11-07): no bridge container.** The Go gateway accepts nodes itself on a second port
  (`GATEWAY_NODE_LISTEN`, 8090; implemented in `node_attach.go`, commit `34121eb`). It creates its own command-signing
  key and publishes only the public key into a volume. Nodes mount that volume read-only at
  `/keys/gateway_public_key_hex` and present an enrollment token. The `bridge` and `bridge-keygen` services leave the
  root `docker-compose.yml`, so the dev stack is exactly gateway, p2p-node, ollama and web. PostgreSQL is not used by any
  service and may only come back as an optional, off-by-default profile. NodeBridge stays in the repository for the
  Python, TypeScript and Rust gateways until they gain the same built-in attachment or the bridge is retired by an ADR.

### How a node joins a gateway (plain language)

1. The gateway starts, makes a signing key it keeps to itself, and writes the matching public key to a shared file.
2. The node operator gets three things from the gateway operator: the gateway's node address (for example
   `https://gateway.example.org:8090`), that public key, and an enrollment token.
3. The node starts, makes its own identity key, and calls the gateway's node address. It shows the token, proves who it is
   by signing a challenge, and reports its hardware and the models its local Ollama has.
4. From then on the node keeps asking "any work for me?" at its heartbeat interval (5 seconds by default, 1 second in
   the Docker images). The gateway answers with signed jobs. The node
   checks each signature against the public key before it runs anything, sends the job to its own Ollama, and streams the
   answer back.
5. Because the node always calls out to the gateway, the node needs no open port, and the gateway never needs to reach
   the node's Ollama. If the node stops calling, the gateway stops sending it work within the heartbeat timeout.

### Production packaging: two products

| Product | Containers | Who runs it |
|---|---|---|
| **Peer node** | `p2p-node:<lang>[-toolkit-os]` + `ollama`, pointed at a remote gateway URL (TLS) with its public key and an enrollment token | Anyone contributing compute |
| **Peer gateway** | `p2p-gateway:<lang>` + `p2p-web` | Anyone running a network |

Each product is one Compose file (and later one installer). Because the dev stack already splits along this line, the
release split is just "the node half" and "the gateway half" of the dev stack.

## 3. Capability advertisement

**Implemented 2026-11-08 (phase 2)** as [features/peer-capabilities.md](features/peer-capabilities.md). Differences from
the proposal below: the record travels as `platform` in the capabilities message (not in every heartbeat; it is read
once at start-up); `sandbox` and `artifacts` are left out of v1 until the sandbox runner exists (phase 3), so no node
can advertise limits nobody enforces; the gateway listing is `GET /v1/peers/capabilities` (the `/v1/models?requirements=` filter followed 2026-11-11);
and probe jobs were not built then, so every record is `self_reported`. Since phase 4 part 2 the gateway probes a sandbox
runner's record before routing runs with requirements to it ([features/probe-jobs.md](features/probe-jobs.md)); the
node's own record stays `self_reported`.

A node adds a `capabilities` block to its existing enrollment / heartbeat. Proposed shape:

```json
{
  "capabilities_version": 1,
  "image": {"name": "p2p-node", "tag": "go-dev-debian12", "digest": "sha256:<image digest>"},
  "os": {"family": "linux", "distro": "debian", "version": "12", "arch": "amd64"},
  "node_language": "go",
  "toolchains": [
    {"language": "python", "version": "3.13.1", "tools": ["pip", "pytest"]},
    {"language": "javascript", "runtime": "node", "version": "22.11.0", "tools": ["npm"]},
    {"language": "rust", "version": "1.92.0", "tools": ["cargo"]}
  ],
  "sandbox": {"network": "none", "max_cpu": 2, "max_mem_mb": 4096, "max_wall_s": 600, "max_workspace_mb": 512},
  "artifacts": {"compression": ["zip", "gzip"], "max_artifact_mb": 256},
  "mcp_toolkit": {"name": "dev-core", "version": "1.0.0"}
}
```

Gateway side:
- `GET /v1/peers/capabilities` (and a filter on `/v1/models`) lists what is available.
- Chat / job requests can add `"requirements": {"languages": ["python>=3.12"], "os": "linux"}`. The gateway picks among
  matching peers by capacity, queue depth, failure history and policy.

**How it is kept honest:** a peer can lie about what it has. So:
1. Capabilities are **routing hints, never permissions** (already the rule in the attachments doc section 13).
2. Official images are **signed** (cosign) and publish a toolchain manifest. A peer reporting an official image digest is
   checked against the published manifest; anything else is shown as "self-reported".
3. The gateway runs a cheap **probe job** (`python --version`, etc.) when a peer first claims a toolchain, and records
   the real result.
4. Every job's evidence (section 4) shows what actually ran, so a wrong claim is visible and lowers the peer's score.

## 4. Execution evidence and artifact download

Job result, instead of a bare success flag:

```json
{
  "job_id": "job_...",
  "peer_id": "peer_...",
  "image_digest": "sha256:...",
  "steps": [
    {"cmd": ["pytest", "-q"], "cwd": "src", "exit_code": 1, "duration_ms": 2310,
     "stdout": "...", "stderr": "...", "truncated": false}
  ],
  "artifacts": [{"id": "art_...", "name": "project.zip", "bytes": 48213, "sha256": "..."}],
  "workspace_id": "ws_..."
}
```

Flow: peer runs the steps in the workspace, zips the outputs (the Go node's `CreateZip` exists), uploads the archive to
the gateway, the gateway stores it owner-scoped (the `/v1/files` store exists), and the web frontend shows a download
button (`GET /v1/files/{id}/content` exists; the web UI part does not).

Security requirements:
- Commands run only inside the sandbox, never on the host: no Docker socket, `cap_drop: ALL`, non-root, read-only root
  filesystem plus a workspace volume, network off by default, CPU/memory/time/disk limits (CIS Docker 5.x, NIST SC-39).
- Only the gateway can start a job, with a signed command (the gateway already signs node requests).
- Output is size-capped and truncated with a flag; logs are treated as untrusted text in the UI (escaped, CSP).
- Artifacts are hashed by the peer and re-hashed by the gateway; downloads are owner-only and expire.
- Secrets are never injected into sandboxes unless a later, explicit design allows scoped ones.

## 5. Public bundled developer images

"Free, one-command developer peer": a `p2p-node:<lang>-dev-<os>` image plus `ollama` with a coding model pre-selected.

- Toolkit presets: `dev-core` (git, python, node, build-essential), `dev-web`, `dev-systems` (gcc/clang, cmake, rust, go),
  `dev-data`. Each preset is one Dockerfile stage, pinned by digest, hash-locked installs.
- OS choice: Debian 12, Ubuntu 24.04, Red Hat UBI 9 (preferred for hardened deployments per CLAUDE.md), Alpine for slim
  images.
- Every image ships with an SBOM (CycloneDX), a trivy scan in the release pipeline, and a cosign signature.
- Start command: `python scripts/p2p.py peer up --toolkit dev-core --os debian12 --model <model>` (proposed).

## 6. Gateway of gateways

A public aggregator that independent gateways can join, plus a private operator website.

```mermaid
flowchart TB
  gg["Gateway of gateways (public)"] --- op["Operator website (private)"]
  gwa["Gateway A + web"] -->|outbound, mTLS| gg
  gwb["Gateway B + web"] -->|outbound, mTLS| gg
  gwa --- na["nodes"]
  gwb --- nb["nodes"]
```

Two website projects:
1. **Public web** (the current `P2P-AI-Web/TypeScript`): what each gateway operator runs, including file attachments
   and artifact downloads.
2. **Operator web**: a copy of the finished public web, extended to list all joined networks, their health, capacity and
   usage, and to route work across them.

**Important design change from the brainstorm:** the brainstorm says every gateway gives the aggregator *admin-level*
access and the aggregator is *hard-coded*. That makes one stolen aggregator key a takeover of every network at once,
and it removes operators' ability to leave. The recommended design:
- Joining is **opt-in** per gateway (`GATEWAY_FEDERATION_URL`, off by default). The official aggregator URL and its
  **public key** ship as the default value, so it is one switch, not hard-coded.
- The gateway connects **outbound** with mTLS and pins the aggregator key.
- The aggregator gets a **scoped federation role**, not admin: read health/capacity/usage, submit jobs under a
  per-network quota. No access to user accounts, API keys, files or node keys. Admin actions stay with each operator.
- Every federation call is audit-logged on both sides (NIST AU-2, AU-12); operators can revoke at any time.
- Cross-network files are not copied by default; the aggregator receives download links signed by the owning gateway.

The detailed design (protocol, command set, effective trust, settings, threat model, slices and open questions) is
[features/federation-design.md](features/federation-design.md).

## 7. Pre-bundled MCP toolkits

Curated, versioned sets of MCP servers that ship inside the dev images so coding agents get the same tools on every peer.

**Decided 2026-11-09:** [DECISIONS.md](DECISIONS.md) ADR-019 (one toolkit registry in `deploy/toolkits/`, models reach
tools only through the gateway-mediated loop, slices T1 to T4 and their owners) and ADR-020 (the context pool, the first
`gateway`-kind toolkit). The table below is the original plan; the registry page
[files/mcp-toolkits.md](files/mcp-toolkits.md) is the current list.

| Toolkit | Tools (examples) | Scope |
|---|---|---|
| `fs-workspace` | read, write, list, search, zip/unzip | the job workspace only |
| `exec-sandbox` | run command, run tests, capture logs | inside the sandbox, with limits |
| `git` | status, diff, commit inside the workspace | no push credentials by default |
| `lang-<x>` | language server / linter / formatter for Python, TS, Go, Rust, C++ | read-only analysis |
| `web-fetch` (optional) | fetch allow-listed docs | off by default, allow-list only |

Rules: each MCP server is pinned and signed like the image; the toolkit manifest is part of the capability record; tools
are confined to the workspace; anything with side effects outside the sandbox needs explicit user approval (as in the
attachments doc). The Node.js MCP host sidecar is already listed as planned in that doc.

## 8. Phases

| Phase | Deliverable | Depends on |
|---|---|---|
| 0 (done) | Per-language gateway/node Dockerfiles, `GATEWAY_LANG`/`NODE_LANG`, attachments store, Go workspace + ZIP engine; first real-Ollama Docker run (201/0, Windows); Go gateway built-in node attachment and node enrollment tokens (`34121eb`) | — |
| 1 | 4-container dev stack (gateway, p2p-node, ollama, web; no bridge); peer-node Compose file for a remote gateway; `p2p.py dev up --lang <x>`; Docker test matrix runs all 5 node languages; Linux run | current Docker tests green |
| 2 (done 2026-11-08, except probe jobs) | Capability record v1 in enrollment/heartbeat (all node languages); gateway listing + `requirements` routing. Built: `platform` in the capabilities message from `platform_file`, written by `deploy/probe-platform.sh`; Go gateway validation, `GET /v1/peers/capabilities`, `requirements` routing ([features/peer-capabilities.md](features/peer-capabilities.md)). Probe jobs move to phase 4 with the signed manifests | 1 |
| 3 (built 2026-11-08; web button built 2026-11-10) | Signed job command + sandbox runner + execution evidence; artifact upload and web download button. Built: `POST /v1/runs` in the Go gateway, signed `run_job` forwarded by the Go node to `p2psandbox` (no network, non-root, no capabilities, read-only root, cgroup and rlimit bounds), evidence for every step, the output ZIP stored in the artifact registry ([features/sandbox-runner.md](features/sandbox-runner.md)). Web download button: the Results page of the web app ([features/web-results.md](features/web-results.md)). Done since: all five node languages forward `run_job` (2026-11-11, Python, TypeScript, Rust and C++ without inputs or workspace; every node takes inputs by reference since 2026-11-12), cancel (`cancel_run`), the sandbox in the peer-node Compose file (`setup.sh --sandbox`) and run inputs by reference (`inputs: [{name, file_id}]`, the caller's stored files through a per-run grant); Landlock job confinement, so a job writes only inside its workspace (2026-11-12, [features/sandbox-runner.md](features/sandbox-runner.md#job-confinement)) | 2, workspace wiring |
| 4 (parts 1 and 2 built 2026-11-08) | Bundled dev images (`dev-core` first, Debian + UBI), SBOM, signing, probe jobs. Built: `dev-core` runner images for Debian 12 and UBI 9 as release images (SBOM, trivy gate, cosign signature through `scripts/release.py`), `SANDBOX_TOOLKIT` in `deploy/compose.yml` ([features/dev-images.md](features/dev-images.md)). Part 2: probe jobs check a runner's claimed toolchains, and runs with requirements match only what they confirmed ([features/probe-jobs.md](features/probe-jobs.md)). Signed toolchain manifests: gateway side built 2026-11-10 (level `manifest`, `requirements.verification`, [features/toolchain-manifests.md](features/toolchain-manifests.md)); `release.py manifest` writes and signs them (built 2026-11-10, real-cosign check on the PC open); the other presets are built too (`dev-web` Debian 12, `dev-systems` and `dev-data` on Debian 12, Ubuntu 26.04 and UBI 9; 2026-11-11) | 3 |
| 5 (part 1 built 2026-11-08) | MCP toolkits inside dev images (`fs-workspace`, `exec-sandbox` first). Built: `fs-workspace` in the Go node's MCP host (files stream, slices F1 and F2); `exec-sandbox` (`run_command`, `run_tests`) and read-only `git` (`git_status`, `git_diff`, `git_log`) as sandbox tools behind the same gateway route, run on a snapshot of the project's node copy in the copy's runner ([features/sandbox-workspace-tools.md](features/sandbox-workspace-tools.md)). Still to build: a git write tool, `lang-<x>`, the toolkit manifest in the capability record | 3, 4 |
| 6 (part 1 built 2026-11-09) | Release packaging: peer-node and peer-gateway products, installers. Built: one archive per product in the signed release (`release.py products`: the product's Compose folder from the release commit, images pinned to their published digests, start commands; [features/release-products.md](features/release-products.md)), next to the peer-node setup scripts, the public gateway Compose file and the Windows node installer. Done since: the peer-node setup scripts read the pinned images from the archive's `RELEASE-IMAGES.env`, and the archive lists every signed sandbox runner image (2026-11-12). The peer-gateway archive lists the signed web app images for its `web` profile (2026-11-12). Linux node package built 2026-11-12 (per-user `install.sh`, reproducible tar.gz, [features/node-linux-package.md](features/node-linux-package.md)). macOS package scripts written 2026-11-12 ([features/node-macos-package.md](features/node-macos-package.md)); still to do: the first build and install on a real Mac | 1–4 |
| 7 (designed 2026-11-09; 7a to 7j built) | Federation v1 (opt-in, scoped role) and the operator website. Design: [features/federation-design.md](features/federation-design.md) (member client, hub, Compose test, admin pages as slices 7a to 7d). Built in the Go gateway: the member client ([features/federation-member.md](features/federation-member.md)) and the hub ([features/federation-hub.md](features/federation-hub.md)); the Compose test with a hub and two members passes in the cloud ([commands/p2p-docker-federation.md](commands/p2p-docker-federation.md)); the admin GUI has a Federation tab for hubs and members ([features/gateway-admin-gui.md](features/gateway-admin-gui.md)). Since 2026-11-12 (O1-O4 answered, ADR-024): the Federation Hub slices 7e-7j, monitor role and clusters, project placement, nested hubs and the hub mode Compose test with the site ([commands/p2p-docker-hub-site.md](commands/p2p-docker-hub-site.md)). Open: real-model run, the PC run of the hub mode test | 6 |

Tracks that run beside the phases (details and sources in [MASTER-TODO.md](MASTER-TODO.md)):

| Track | Next milestone | Blocks |
|---|---|---|
| Testing (NEXT_TODO G0-G9) | Linux Docker run; streaming, cancellation and negative tests in Docker; browser test | every phase |
| Gateway API | `/v1/embeddings`, `/api/show`, `/api/ps`, live `/v1/models` catalog for Hermes | phase 3 (agents) |
| Files and agents | upload sessions, artifact registry, signed workspace commands | phase 3 |
| Node parity and security | Rust mTLS, C++ Windows TLS and key ACL, Windows CPU use | phase 6 |
| Operations | structured logs, tracing, backups | phase 6 |
| Supply chain | cosign checks, licence review, signed images with SBOM | phases 4 and 6 |
| Sharded runtime (M1-M8) | head-side driver after the plan-signing design; two-machine test | after G6 |
| Public network | trust domains, Sybil and abuse controls, reputation, accounting | before phase 7 opens to strangers |
| GUIs and latency | node first-run wizard; latency stage 0 measurements | phase 6 (installers) |

## 9. How it is secure (summary)

| Threat | Control | Reference |
|---|---|---|
| Peer lies about toolchains | Hints only, signed images, probe jobs, evidence | ASVS V1.4 (trust boundaries) |
| Sandbox escape / host damage | Non-root, no caps, no socket, read-only root, limits, no network by default | CIS Docker 5.x, NIST SC-39 |
| Path traversal / zip bombs in artifacts | Workspace path normalization, ZIP limits (Go node) | CWE-22, CWE-409 |
| Log/HTML injection from job output | Escape in UI, strict CSP, size caps | CWE-79, CWE-117 |
| Aggregator compromise | Scoped federation role, opt-in, pinned key, audit logs, revocation | NIST AC-6, AU-2 |
| Supply chain of bundled tools | Digest pins, hash-locked installs, SBOM, cosign, trivy | SLSA, NIST SP 800-161 |

## 10. Limitations and open questions

- GPU access inside sandboxes conflicts with strict isolation; decide per toolkit.
- Windows-container sandboxes are out of scope for v1 (Linux images only).
- Pricing/credits across federated networks are not designed.
- How long artifacts and workspaces are retained, and who pays for storage, is not decided.
- An attached node lives on one gateway replica (it is not shared through Redis). With several replicas behind a load
  balancer, a node's polls must reach the replica that holds it, or the attachment state must be shared. Not designed yet.
- A node reports its own hardware. Since 2026-11-08 the Go gateway can require admin approval per node and believe at
  most the approved hardware (`GATEWAY_NODE_REQUIRE_APPROVAL`, docs/features/node-approval.md). Still open: hardware
  attestation (signed GPU reports), and sharing approvals across gateway replicas.
- Whether the Python, TypeScript and Rust gateways get built-in node attachment or keep NodeBridge needs an ADR.
