# Platform Roadmap: Language-Aware Peers, Bundled Images, Gateway of Gateways, MCP Toolkits

**Status:** plan only. Nothing on this page is implemented unless a phase says so. Added 2026-11-07 from the
maintainer's product brainstorm. Live task tracking stays in [MASTER-TODO.md](MASTER-TODO.md) (section P5) and
[../NEXT_TODO.md](../NEXT_TODO.md). Existing groundwork: [features/file-attachments-and-agentic-workspaces.md](features/file-attachments-and-agentic-workspaces.md)
(attachments, workspaces, ZIP handling) and [language-roadmap.md](language-roadmap.md) (which languages the gateways and nodes are written in).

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
- The current root `docker-compose.yml` adds `ingress`, `bridge` and test helpers for the Python reference path. The
  4-container layout is a new, simpler file for language testing (proposed `deploy/dev/compose.<lang>.yml` or one file with
  `NODE_LANG`/`GATEWAY_LANG`); the full stack stays as the integration test.

### Production packaging: two products

| Product | Containers | Who runs it |
|---|---|---|
| **Peer node** | `p2p-node:<lang>[-toolkit-os]` + `ollama` | Anyone contributing compute |
| **Peer gateway** | `p2p-gateway:<lang>` + `p2p-web` | Anyone running a network |

Each product is one Compose file (and later one installer). Because the dev stack already splits along this line, the
release split is just "the node half" and "the gateway half" of the dev stack.

## 3. Capability advertisement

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
1. **Public web** (the current `p2p-ai-model-network/web`): what each gateway operator runs, including file attachments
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

## 7. Pre-bundled MCP toolkits

Curated, versioned sets of MCP servers that ship inside the dev images so coding agents get the same tools on every peer.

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
| 0 (done) | Per-language gateway/node Dockerfiles, `GATEWAY_LANG`/`NODE_LANG`, attachments store, Go workspace + ZIP engine | — |
| 1 | 4-container dev stack per language; `p2p.py dev up --lang <x>`; Docker test matrix runs all languages | current Docker tests green |
| 2 | Capability record v1 in enrollment/heartbeat (all node languages); gateway listing + `requirements` routing | 1 |
| 3 | Signed job command + sandbox runner + execution evidence; artifact upload and web download button | 2, workspace wiring |
| 4 | Bundled dev images (`dev-core` first, Debian + UBI), SBOM, signing, probe jobs | 3 |
| 5 | MCP toolkits inside dev images (`fs-workspace`, `exec-sandbox` first) | 3, 4 |
| 6 | Release packaging: peer-node and peer-gateway products, installers | 1–4 |
| 7 | Federation v1 (opt-in, scoped role) and the operator website | 6 |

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
