# Go Gateway + Node: File, Workspace, Agent and Hermes Integration Specification

Status: requirements/design baseline; not implemented unless explicitly marked existing. Scope: canonical Go gateway and Go node. Other language ports follow only after Go acceptance.

## 1. Product outcome

Deliver a persistent, file-aware P2P agent platform:
1. Clients upload files once and reference them in later turns.
2. Gateway authenticates, authorizes, stores metadata/blobs and schedules jobs to eligible Go nodes.
3. Nodes materialize authorized inputs into isolated workspaces, inspect/read/search/extract them, call node-local Ollama and execute approved typed tools.
4. Generated files become durable artifacts with authenticated downloads and ZIP packaging.
5. A user's project workspace persists across turns and can resume on another node without cross-user access.
6. Hermes discovers live gateway models through OpenAI-compatible `/v1/models`, selects them in its model picker and optionally connects to a remote gateway MCP endpoint.
7. Gateway remains control plane; provider inference must flow Gateway → Go Node → node-local Ollama. No direct provider fallback in P2P-only mode.

## 2. Responsibility and trust boundaries

**Go gateway:** API/auth; tenant/project ACLs; live model catalog; upload sessions and durable blob metadata; quotas/checksums/retention; project/session/workspace metadata; scheduling, deadlines, cancellation and event replay; signed node commands; artifact registry/download; OpenAI-compatible Hermes provider; optional authenticated remote MCP endpoint.

**Go node:** verify gateway identity, signatures, expiry and replay; enforce local policy; validate file references/digests/size/scope; create isolated job/project workspaces; inspect/read/search/index/extract supported files; call only local Ollama; supervise a separate constrained Node.js MCP host; publish outputs as artifacts; enforce CPU/RAM/disk/PID/network/time/output limits.

**Node.js MCP host:** separate low-privilege process/container; fixed versioned tools; private IPC to Go supervisor; no gateway signing keys or user bearer tokens; no arbitrary shell, package installation or host filesystem access.

**Clients/Hermes/web:** upload and reference files, select models, observe progress and download artifacts. Never receive node credentials or host paths.

```text
Hermes / Web / API client
    | HTTPS + user API key
    v
Go Gateway (auth, catalog, ACL, blob store, jobs)
    | signed typed command + scoped expiring file references
    v
Go Node (local policy, isolated workspace, MCP supervisor)
    | local provider request
    v
Ollama → model output / tool proposals
    v
Node tools + artifact collection
    | signed events + hashes + bounded output
    v
Gateway artifact store → authorized download → client
```

## 3. Hermes model provider compatibility

Hermes supports custom OpenAI-compatible endpoints and live model discovery from the endpoint's `/models` route. Its custom provider config has an API base URL, API key and model catalog; model discovery can be disabled for static lists. See [Hermes provider docs](https://hermes-agent.nousresearch.com/docs/integrations/providers/) and [model configuration](https://hermes-agent.nousresearch.com/docs/user-guide/configuring-models). Hermes MCP configuration is a separate feature from provider configuration; see [Hermes MCP docs](https://hermes-agent.nousresearch.com/docs/user-guide/features/mcp/). citeturn951570search1 citeturn951570search2 citeturn951570search0

### Required gateway routes

| Method | Path | Purpose |
|---|---|---|
| GET | `/v1/models` | OpenAI-compatible live catalog |
| GET | `/v1/models/{model_id}` | Detailed capability metadata (extension) |
| GET | `/api/tags` | Ollama-compatible aggregate model inventory |
| GET | `/api/version` | Ollama-compatible version |
| GET | `/v1/capabilities` | API, streaming, tool, file, vision and artifact capabilities |
| GET | `/v1/nodes` | Admin-only node inventory |

### Catalog contract
- Return standard OpenAI list fields: `object=list`, `data[]`, each model's stable `id`, `object=model`, `created`, `owned_by`.
- Aggregate only models available on at least one online, eligible node. Expire stale entries on heartbeat timeout/model inventory change.
- Include namespaced extension metadata for context length, modalities, tool support, streaming, output limit, provider count, capability class and digest.
- Stable unique model IDs; handle same display name with different digests without ambiguity. Keep peer/digest routing internal.
- Model listing and inference must apply identical user entitlement rules. A user must not discover models they cannot invoke.
- Support ETag/conditional requests and short catalog TTL.
- Return proper OpenAI errors, tool-call deltas, finish reasons, usage and selected model ID in streaming and non-streaming responses.

Example Hermes config (illustrative):
```yaml
providers:
  p2p-network:
    api: https://gateway.example.com/v1
    api_key: ${P2P_GATEWAY_API_KEY}
    discover_models: true
model:
  provider: p2p-network
  default: <model-id-from-gateway>
```

### Two integration modes
1. **Hermes uses P2P inference:** Hermes calls `/v1/chat/completions`; Hermes-native/MCP tools execute in Hermes and results return as standard assistant tool calls plus `role=tool` messages.
2. **Hermes uses P2P project tools:** Hermes separately connects to the gateway's remote HTTP MCP endpoint. The gateway binds MCP sessions to user/project grants and dispatches typed tool work to a node. Hermes supports stdio and remote HTTP MCP; do not expose contributor nodes directly.

Provider setup does not install MCP tools. Document both configurations independently.

## 4. File upload and file metadata API

All resource routes must enforce owner/project ACLs on every call (BOLA/IDOR protection).

| Method | Path | Purpose |
|---|---|---|
| POST | `/v1/uploads` | Create resumable upload session; filename, size, media type, project, expected SHA-256 |
| PUT | `/v1/uploads/{id}/parts/{part}` | Upload bounded chunk with checksum |
| GET | `/v1/uploads/{id}` | Inspect received parts/expiry |
| POST | `/v1/uploads/{id}/complete` | Verify whole size/hash and finalize |
| DELETE | `/v1/uploads/{id}` | Abort and reclaim temporary data |
| POST | `/v1/files` | Simple multipart upload for small files |
| GET | `/v1/files` | List files visible to user/project |
| GET | `/v1/files/{id}` | Metadata/processing status |
| GET/HEAD | `/v1/files/{id}/content` | Authenticated original content |
| DELETE | `/v1/files/{id}` | Revoke/soft-delete; GC after retention/reference checks |

Upload requirements:
- Stream multipart/chunks; never buffer unbounded file bodies in gateway RAM.
- Enforce per-file/request/user/project/global byte quotas, concurrency caps, chunk size, upload expiry and abandoned-part cleanup.
- Verify declared and actual size, SHA-256, MIME sniffing and extension policy; sanitize display filename.
- Opaque IDs only; filename is metadata, never a storage path.
- Idempotent completion and safe retries; reject conflicting part writes.
- Quarantine until validation/scanning is complete. Optional malware scanner integration must expose pending/failed/clean states.
- Preserve originals; derived text, previews and extracted files are separate records.
- Deduplicate only within a safe authorization domain; do not leak cross-tenant file existence through timing or responses.

File record: `file_id, owner_id, project_id?, name, media_type, size_bytes, sha256, state, created_at, retention, source, derived_from?, scan_status, storage_version`. Never expose internal paths, object-store credentials or node mount paths.

## 5. File references in inference

- OpenAI-compatible requests accept `attachments: [{file_id, purpose?}]` as a documented extension; upload-then-reference is preferred.
- Ollama-compatible routes accept the same documented extension; native Ollama `images` remains separate.
- Resolve IDs to immutable authorized blobs and short-lived scoped node references; do not resend huge base64 files in every turn.
- Preserve conversation history. Insert extracted attachment context as explicitly untrusted content into the appropriate user turn.
- Aggregate prompt budget includes prompt, serialized messages, tool definitions, extracted attachment text and metadata.
- Return processing state, source references, generated artifacts and download metadata in job events and final response.
- SSE extension events must be namespaced/ignorable by ordinary OpenAI clients.

## 6. Artifacts and downloads

| Method | Path | Purpose |
|---|---|---|
| GET | `/v1/jobs/{job_id}/files` | List job artifacts |
| GET | `/v1/artifacts/{id}` | Artifact metadata |
| GET/HEAD | `/v1/artifacts/{id}/download` | Authenticated download; Range/ETag where practical |
| POST | `/v1/artifacts/{id}/share` | Optional short-lived revocable scoped link |
| DELETE | `/v1/artifacts/{id}` | Revoke/delete under retention policy |
| POST | `/v1/projects/{id}/exports` | Build ZIP/export artifact |

Artifact record: `artifact_id, job_id, owner_id, project_id, name, media_type, size_bytes, sha256, created_at, expires_at?, provenance`. Chat responses and web UI use structured artifact metadata and authenticated download URLs, not local filesystem paths. ZIPs are ordinary downloadable artifacts.

## 7. Persistent projects and workspaces

### Routes

| Method | Path | Purpose |
|---|---|---|
| POST/GET | `/v1/projects` | Create/list projects |
| GET/PATCH/DELETE | `/v1/projects/{id}` | Read/update/archive |
| POST/GET | `/v1/projects/{id}/sessions` | Create/list sessions |
| GET | `/v1/sessions/{id}` | Session continuation metadata |
| GET | `/v1/projects/{id}/workspace` | Workspace manifest/version |
| GET | `/v1/projects/{id}/workspace/files` | List workspace files |
| GET | `/v1/projects/{id}/workspace/files/{path...}` | Scoped file read/metadata |
| POST | `/v1/projects/{id}/snapshots` | Immutable snapshot |
| POST | `/v1/projects/{id}/restore` | Restore versioned snapshot |

Project = durable data scope; session = conversation/run history within project. Same user's later turns can resume the same project. Same model or display name never implies shared workspace.

Conceptual layout (all IDs generated server-side):
```text
workspace-root/tenants/<tenant-id>/projects/<project-id>/
  manifest.json
  snapshots/<snapshot-id>/
  current/
  sessions/<session-id>/history.jsonl
  jobs/<job-id>/{input,work,output,logs}/
```

Durable project state is authoritative in gateway-managed storage/configured durable backend. Nodes get isolated job overlays. On completion, nodes upload deltas/snapshots; gateway commits with expected base version. Concurrent runs use locks/branch semantics and must never silently overwrite. Node loss recovers from last committed snapshot; uncommitted local changes may be lost and reported. Keep structured project summaries, approved instructions and artifact refs; arbitrary model output is untrusted, not policy. Provide retention, export, deletion and reset.

Workspace confinement:
- Pre-opened root/capability; reject absolute paths, traversal, symlink escapes, device files and Windows alternate data streams.
- Least-privilege OS user, isolated container/mount namespace; read-only inputs and separate writable work/output.
- Disk/inode/file-count, CPU/RAM/PID, wall-clock and output limits.
- No host home/root, Docker socket, SSH/cloud credentials or gateway secrets mounted.
- Network egress denied by default; allow only explicit policy-approved endpoints.
- Immutable hash-verified snapshots and versioned writes.

## 8. File understanding and ZIP processing

Initial tools/capabilities:
- `workspace.list/stat/read/write/search/grep`
- `file.detect_type/extract_text/metadata/hash`
- `archive.inspect/list/extract/create`
- `artifact.register/list/publish/download_reference`
- Later: document chunking/indexing, semantic search, OCR, PDF page extraction, spreadsheet parsing and code-aware indexing.

Use explicit format handlers and size/page/row caps. Unsupported/encrypted files return explicit statuses, not bogus plain-text extraction. Preserve source file IDs and page/offset references for citations.

ZIP security:
- Reject absolute paths, `..`, drive/UNC paths, NUL, traversal, symlink/hardlink/device/socket/special entries.
- Reject duplicate paths, case-fold collisions and Windows reserved names.
- Reject encrypted entries unless a future explicit password flow exists.
- Cap entry count, path length, nesting depth, individual expanded size, total expanded bytes and compression ratio.
- Stream decompression; count actual output bytes, not archive claims; verify CRC.
- Extract into a fresh job directory; atomically promote only after validation; never overwrite without versioned write.
- ZIP creation excludes symlinks, secrets, caches and temporary files unless selected.

## 9. Agent execution API

| Method | Path | Purpose |
|---|---|---|
| POST | `/v1/agents/runs` | Start run with model, project, session, attachments and tool policy |
| GET | `/v1/agents/runs/{id}` | State/current step/result |
| GET | `/v1/agents/runs/{id}/events` | Replayable SSE |
| POST | `/v1/agents/runs/{id}/cancel` | Cancel run and child tools |
| POST | `/v1/agents/runs/{id}/approvals` | Approve/reject privileged action |
| GET | `/v1/agents/runs/{id}/tools` | Owner/admin tool proposals, policy and outcomes |
| GET | `/v1/agents/runs/{id}/artifacts` | Produced files |

Keep `/v1/chat/completions` for lightweight inference. Agent runs add durable lifecycle, project state, tool scheduling, approvals and artifacts. Chat may opt into a run or reference an existing session.

Event envelope: `event_id, run_id, job_id, correlation_id, parent_event_id?, sequence, timestamp, peer_id?, model_id?, type, payload`. Types: `run.created, run.queued, node.selected, file.validating, file.extracting, file.indexed, workspace.restored, workspace.changed, model.loading, inference.started, token.delta, tool.proposed, tool.approval_required, tool.started, tool.progress, tool.completed, tool.failed, artifact.created, archive.created, workspace.committed, run.completed, run.failed, run.cancelled`. Persist bounded ordered events; support Last-Event-ID replay. Never log prompts, secrets or full file bodies.

Tool policy:
- Model tool calls are proposals, not authority.
- Gateway validates name/schema against the enabled manifest and user/project grants.
- Node independently checks signed typed command and local policy.
- Read-only operations may auto-approve if configured. Writes/deletes, extraction, external network and side effects require policy-specific approval; destructive/external actions default to user approval.
- No arbitrary shell/exec, dynamic code, package install, plugin install or unrestricted process launch in normal MCP tools.
- Future code execution, if ever enabled, uses disposable sandbox, no host secrets, egress denied and explicit opt-in.
- Bound tool output; mark it untrusted when returned to model; redact secrets.

## 10. Node.js MCP host

Bundle a version-pinned Node.js MCP server/runtime with Go node distribution but run separately as low-privilege process/container. Go supervises it and remains identity/policy authority.

Host requirements:
- Start/stop/health-check; fixed versioned tool manifest.
- Scoped workspace capability and run ID via private local IPC; no gateway bearer/signing keys.
- Validate JSON schemas; per-tool timeout, output cap, concurrency and cancellation.
- Pin runtime/dependencies and lockfile; verify package integrity. No production-time `npx` downloads or auto-install.
- Minimal allowlisted environment; no inherited secrets.
- Optional MCP resources/prompts only when separately authorized.
- Crash/tool timeout fails safely and never crashes Go node.

Initial tool families:
1. Filesystem: list/stat/read bounded ranges/write atomically/mkdir/rename/copy/delete within project root.
2. Search: filename glob, literal/regex search with time/result caps, optional index.
3. Archives: inspect/list/extract/create ZIP under limits.
4. Project memory: read/update structured notes, summaries and manifest references, versioned/owner-scoped.
5. Artifacts: register output, list, create download reference, package selected paths.
6. Job: progress, cancellation check, bounded structured log.

Never expose host filesystem, arbitrary network fetch, shell, credential stores or Docker control.

## 11. Remote MCP gateway

Expose authenticated remote HTTP MCP endpoint for Hermes/other MCP clients. Bind each session to one user, project and permission set. Discovery lists only authorized tools; invocation re-checks ACLs. Add session expiry/revocation, request IDs, cancellation, rate limits, audit logs and protocol version negotiation. Hermes' provider and MCP configs are separate; document both.

## 12. Security/privacy controls

- Tenant isolation/object-level auth on every file/project/session/job/event/tool/artifact route.
- Scoped, short-lived, audience-bound file references: expiry, byte cap, digest and job binding.
- TLS in transit; configurable encryption at rest; rotate keys; separate blob encryption keys from node identity keys.
- SSRF-safe storage and provider handling; no client-supplied fetch URLs or redirects.
- Strict limits for request/header/multipart/chunk/JSON/archive/decompressed/extracted/output/event sizes.
- MIME sniffing and optional malware quarantine; extension alone is never trusted.
- Prompt-injection defense: files, archive entries, tool outputs and memory are untrusted data, never system policy.
- User approval for sensitive side effects; local node can deny even after approval.
- No arbitrary shell, host access, Docker socket, host process control or hidden remote command channel.
- Audit upload/read/extract/write/delete/approval/artifact/download/restore.
- Logs omit prompts, file contents, auth headers, tokens and secrets; metrics use bounded labels.
- User-visible retention/deletion/export; securely clean abandoned uploads and sandboxes.

## 13. Persistence/deployment

Logical stores:
- Relational metadata: projects, sessions, file records, uploads, jobs, approvals, artifacts, ACLs, event sequence.
- Blob/object storage: originals, derivatives, snapshots, outputs.
- Redis/equivalent: ephemeral coordination, rate limits, leases, event fan-out and locks; not durable file bytes.
- Node local restricted cache: active snapshots and models; reconstructible.
- Quotas and retention configurable.

Single-node development may use filesystem blobs plus SQLite/PostgreSQL adapter, but keep interfaces object-store compatible. Never store large file bytes in Redis or job JSON.

## 14. Acceptance tests

**Hermes/catalog**
- `/v1/models` only lists online/authorized models and updates after registration/inventory/expiry.
- Duplicate model names across nodes retain digest/peer mapping.
- Hermes discovers, selects and streams from a gateway model; tool-call round-trip returns to same conversation.
- Model offline fails bounded; never direct Ollama fallback.
- User A cannot discover/invoke User B's models/tools/files.

**Files/archives**
- Small multipart and large resumable upload, retries, idempotency, truncation, hash mismatch, quotas, expiry cleanup.
- Cross-tenant IDs denied as 404; revoked references fail at node.
- ZIP traversal, absolute paths, symlink, duplicate/case collision, nested bomb, entry/expanded limits rejected.
- Extraction/search returns source file/page/path references.
- Node verifies hash/bytes before materializing.

**Workspace/agent**
- Same user/project resumes across turns, node restart and eligible node migration.
- Different users/projects cannot enumerate/access each other.
- Concurrent runs detect version conflict.
- Cancellation stops inference and child tools; deadlines/resource limits enforced.
- Invalid tool schema, unauthorized tool, expired approval, replayed command and local denial rejected.
- MCP crash, timeout and oversized output fail safely.
- Generated files persist/download after node goes offline.
- ZIP contains only selected authorized files and is downloadable in web UI.
- Snapshot restore is immutable/versioned/audited.

**Full topology**
`Hermes/Web → Go Gateway → Go Node → Node.js MCP and/or node-local Ollama → Go Node → Gateway artifact store → client download`.
Prove execution with correlation ID, run ID, job ID, peer ID, model digest and provider evidence. Test Linux Docker, Windows 11 Docker Desktop and two-host deployment; include race, fuzz, malformed archives, crash/restart and resource exhaustion.

## 15. Delivery order

A. API/storage: freeze schemas; implement dynamic model catalog/Hermes; upload manager/blob interface/quotas; artifact download and ZIP export.  
B. Node file engine: isolated workspace; safe path APIs; type detection/text extraction/search; hardened ZIP; snapshot/delta recovery.  
C. Agent runtime: durable runs/sessions/events/approvals/cancel; Node.js MCP supervisor and fixed tools; remote gateway MCP endpoint.  
D. Acceptance: Hermes/web workflows, multi-node affinity/failover, security/retention/storage recovery, Linux/Windows/two-host. Then port specs/conformance to other languages.

## 16. Existing vs missing

Already specified:
- Gateway `/v1/models`, `/api/tags`, `/v1/chat/completions`, `/api/chat`, `/api/generate`, `/v1/jobs/{id}`; API-key auth; node registry; HMAC-signed gateway→node requests; client-executed tool calls.
- Node signed typed commands; local model policy; `run_inference` messages/tools/files; gzip/base64 file input; SHA-256 verification; decompression cap; prompt cap; token/tool-call events and compressed text result events.

Implemented in the Go gateway (2026-11-08, [features/upload-sessions.md](features/upload-sessions.md)):
- Resumable upload sessions (`/v1/uploads`) with per-part and whole-file SHA-256, per-key and global quotas, a file-type allow-list checked by content sniffing, quarantine with optional clamd scanning, and `GET/HEAD /v1/files/{id}/content` with Range and ETag. Owner = API key; filesystem blobs on one replica.
- Artifact registry (`/v1/artifacts`, `GET /v1/jobs/{id}/files`) and ZIP exports (`POST /v1/exports`) with a `SHA256SUMS` manifest and export expiry ([features/artifacts-and-exports.md](features/artifacts-and-exports.md)).
- Projects with owner/editor/viewer roles, versioned workspace manifests with `base_version` commits, snapshots, restore, project ZIP export and session records (section 7 routes, plus `DELETE /v1/projects/{id}/snapshots/{id}`; [features/projects-and-workspaces.md](features/projects-and-workspaces.md)). Records are immutable and owned by the project; storage is per replica.

Still required (order and decisions: [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md)):
- Durable shared blob storage for several replicas.
- Artifacts produced by jobs (node result path), share links.
- Workspace deltas from nodes, session history, node affinity and failover.
- Safe archive inspection/extraction and filesystem sandbox.
- Durable agent run lifecycle, approvals and event replay.
- Node.js MCP host, fixed tools and remote gateway MCP endpoint.
- Hermes live model catalog and full integration acceptance.
- Format extraction, optional malware scanning, retention/deletion and complete cross-platform isolation tests.

Do not mark Go production-ready until acceptance tests pass with recorded evidence.
