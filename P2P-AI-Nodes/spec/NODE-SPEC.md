# P2P-AI-Nodes — Node Specification v0.1

Normative spec implemented identically by `Python/`, `TypeScript/`, `Go/`, `Rust/`, `CPP/`.
Control-plane messages are the JSON mapping of `p2p-ai-model-network/protocol/proto/p2p/v1/control.proto`
(read-only here). Conformance vectors: `spec/vectors.json` (every language's test suite consumes them).

## 1. Roles
A node supplies CPU/GPU capacity: it drives a **local Ollama** (`ollama_url`, default `http://127.0.0.1:11434`),
registers with a **gateway**, keeps **at most 2 models loaded** (hard cap, not configurable above 2), chooses models from
its hardware, enforces a **local resource policy**, and executes only **signed, typed commands**.
Node-initiated, outbound-only HTTP(S) — no inbound port is needed except the optional loopback status server.

## 2. Identity (CWE-321)
Ed25519 key; 32-byte seed stored hex in `identity_key_file` (created if absent). `peer_id` = first 40 hex chars of
`sha256(public_key)`.

## 3. Wire protocol (JSON over HTTP/1.1; bytes are hex unless suffixed `_b64`)
| Step | Request | Response |
|---|---|---|
| 1 | `POST /v1/node/hello` `{protocol_version:1, identity:{peer_id, public_key_hex, key_algorithm:"ed25519"}, client_nonce_hex(32B)}` | `{gateway_id, server_nonce_hex(32B)}` |
| 2 | `POST /v1/node/auth` `{peer_id, signature_hex}` | `{session_token}` |
| 3 | `POST /v1/node/capabilities` `Capabilities` | `{}` |
| 4 | `POST /v1/node/heartbeat` `{status: WorkerStatus}` | `{commands:[SignedEnvelope…]}` |
| 5 | `POST /v1/node/events` `{job_id, event}` | `{}` |
| 6 | `POST /v1/node/command_result` `{command_id, ok, error?:{code,message}, capabilities?}` | `{}` |

Steps 3-6 send `Authorization: Bearer <session_token>`. HTTP 401 ⇒ node re-runs steps 1-3. Failures ⇒ exponential backoff
(1 s → 60 s), never crash. Heartbeat interval default 5 s; the heartbeat response is the command channel.

**Auth signature** over `"P2PNODE-AUTH-V1" ‖ client_nonce ‖ server_nonce ‖ utf8(gateway_id)`.
The node refuses to proceed if `gateway_id` ≠ configured `gateway_id`.

**Capabilities** (`mode` ∈ PUBLIC|PRIVATE|TRUSTED|ADMIN_ONLY|DISABLED): `{peer_id, node_name, cpu_cores, system_ram_bytes,
devices:[{index,vendor,model,vram_total_bytes,vram_free_bytes,backend}], max_loaded_models, loaded:[{digest,name,vram_bytes}],
mode, recommended_models:[name], compression:["gzip"]}`.
Optional `platform`: the capability record v1 read from `platform_file` (section 10), sent unchanged. The Go gateway
validates it field by field and uses it only as a routing hint (`docs/features/peer-capabilities.md`).
Optional `sandbox` (Go node, when `sandbox_socket` is set and the runner answers): the runner's own
`GET /v1/sandbox/info` record `{version, network, limits{max_wall_s, max_steps, ...}, features, platform}`, to which the
node adds `node_features` (what the node itself handles: `inputs_v1` for inputs by reference, `workspace_v1` for
snapshots of a project copy when its workspace manager is on). The Go gateway sends
`run_job` only to a peer whose record has `network: "none"`, a `run_job` with `inputs` only when both `features` and
`node_features` list `inputs_v1` (`docs/features/sandbox-runner.md`), and one with `workspace` only when both list
`workspace_v1` and `limits.max_workspace_files` and `limits.max_workspace_bytes` are at least 1
(`docs/features/sandbox-workspace-tools.md`). The node re-sends its capabilities within 30 s
when the runner appears or goes away.
**WorkerStatus**: `{cpu_util_pct, gpu_util_pct, temperature_c, vram_free_bytes, loaded:[…], active_jobs}`.

### 3.1 SignedEnvelope
`{payload_b64, signature_hex, gateway_id, issued_at_unix, expires_at_unix, nonce_hex}`; payload = UTF-8 JSON `GatewayCommand`.
Signed bytes = `"P2PNODE-CMD-V1"(14 ASCII) ‖ u16be len(gateway_id) ‖ gateway_id ‖ i64be issued ‖ i64be expires ‖
u16be len(nonce) ‖ nonce ‖ payload`.
Verification order (fail closed, each failure is a distinct error): trusted `gateway_id` → TTL (`expires-issued` ≤ 300 s)
→ not from future (skew 30 s) → not expired → Ed25519 signature → nonce not replayed (bounded cache, 4096) → policy.

### 3.2 GatewayCommand
`{command_id, type, <body>}` where type is one of (closed set — the node itself never runs a shell, a program or a
file operation for a command):
`load_model{model:{name,digest}}`, `unload_model{digest}`,
`run_inference{job_id, model_digest, prompt | prompt_gzip_b64, options{max_tokens,temperature,context_tokens},
messages?, tools?, files?[{name, gzip_b64, sha256}], origin?}`, `cancel_job{job_id}`, `health_check{}`,
`run_job{job_id, wall_s, steps[{argv[], cwd?, timeout_s?}], files?[{name, gzip_b64, sha256}],
inputs?[{path, sha256, bytes, file_id}], input_grant?, env?{}, collect?[], stop_on_failure?, origin?}`, `cancel_run{job_id}`.
`messages`/`tools` are OpenAI/Ollama chat-style (agentic/tool-call friendly); `tools` are forwarded to Ollama `/api/chat`
and `tool_calls` come back in events. `origin` ∈ public|owner|trusted|admin (default `public`).

`run_job` (Go node only so far; `docs/features/sandbox-runner.md`): the node does **not** run it. Without
`sandbox_socket` it answers `permission_denied` / `sandbox_disabled`. With it, the node applies `mode` and the same
origin rule as `run_inference` (`DISABLED` ⇒ `disabled`, origin not served ⇒ `origin_denied`), allows one job at a time
(`resource_exhausted`), and passes the gateway's **SignedEnvelope unchanged** to the p2psandbox runner
(`POST /v1/sandbox/run {"envelope": …}` on the Unix socket). The runner verifies the envelope again with its own replay
cache, so neither the node nor a job can make it run anything the gateway did not sign. The node then sends
`command_result{ok:true, result:{evidence, artifact_zip_b64?}}` (`evidence.artifact` is
`{name, bytes, sha256, files:[{path, bytes, sha256}], skipped, truncated}`, one `files` entry per archive member, sorted
by path; the gateway checks each one against the archive), or `ok:false` with one of the codes
`invalid_argument, permission_denied, unauthenticated, expired, replay, resource_exhausted, internal, unavailable`
(any other runner code becomes `internal`; the runner's message is kept only up to 200 bytes). The node bounds the
runner's answer at 96 MiB and waits at most `wall_s` + 30 s.

Inputs by reference (`inputs` with `input_grant`, a 64-hex grant token): before forwarding, the node checks the list
(at most 256 entries; `sha256` 64 hex, `file_id` 32 hex, `bytes` a whole number ≥ 0, total at most 64 MiB; otherwise
`invalid_argument`), downloads each file from the gateway's node listener `GET /v1/node/files/{file_id}` with the
session token and `X-P2P-Grant: <input_grant>` (the workspace-sync download, section 3.4: size cap, SHA-256 check,
retries after 429/503) into a private temporary folder, and sends the content as `input_data` (one standard base64
string per input, in list order) next to the unchanged envelope: `POST /v1/sandbox/run {"envelope": …, "input_data": […]}`.
A download refused (403), gone (404/409) or not matching its digest is `aborted` / `a run input changed or is no longer
granted`; any other failure is `unavailable` / `run inputs could not be downloaded`. The temporary folder is removed
after the job. The runner checks each entry against the signed `inputs` (count, order, exact size, SHA-256) and writes
them with `files`; both share one count, byte budget and path namespace, and `path` must be canonical.

Workspace snapshots (`workspace: {workspace_id, max_files, max_bytes}`, Go node and runner 0.3.0+, for the gateway's
sandbox workspace tools): the steps run on a copy of the project copy `workspace_id` that this node holds (section 3.4).
The node checks the field (`workspace_id` a workspace-sync copy id, `prj-` and 32 hex; `max_files` 1-65536 and
`max_bytes` 1-268435456, whole numbers; otherwise `invalid_argument`). Without a workspace manager it answers
`failed_precondition`. It then takes the copy's workspace lock (busy: `aborted` / `workspace is busy`), lists every
regular file of the copy (a missing copy is `not_found`; a link, special file or name the runner refuses is
`failed_precondition`; more files or bytes than signed is `resource_exhausted`), re-opens each as the file it listed and
checks it still has the listed size and SHA-256 (`aborted` if not), releases the lock, and sends the files as
`workspace_files` (`[{path, data}]`, `data` standard base64, in path order; an empty copy is `[]`) next to the unchanged
envelope. The copy itself is never written: changes the steps make stay in the sandbox. The runner refuses a signed
`workspace` without `workspace_files`, and `workspace_files` without a signed `workspace`; it checks the count and
decoded size against the signed bounds and its own `P2P_SANDBOX_MAX_WORKSPACE_FILES` / `_BYTES`, canonical paths, no
repeats and no path that is also a folder of another one (against `files` and `inputs` too), and reports
`evidence.workspace: {workspace_id, files, bytes, manifest_sha256}` (the workspace-sync manifest digest of what it
received). Snapshot content cannot be checked against a signed hash (the node holds the copy); it is self-reported.

`cancel_run{job_id}` (Go node only so far): the gateway sends it when it stops waiting for a `run_job` (client gone,
timeout, peer offline). Without `sandbox_socket` it answers `permission_denied` / `sandbox_disabled`. With it, the node
passes the **SignedEnvelope unchanged** to `POST /v1/sandbox/cancel` on the runner's socket in every `mode` (stopping a
job never starts work), and answers `command_result{ok:true, result:{cancelled: bool}}` (`false` when that job is not
running; the runner then remembers the id for 2 minutes, so a `run_job` that arrives later does not run), or `ok:false`
with one of the codes above and the fixed message `sandbox refused the cancel`. The job's own `command_result` then
carries `evidence.status: "cancelled"`.

### 3.3 JobEvent (`event` object)
`{type: queued|scheduled|model_loading|token|completed|error, token?, tool_calls?, result_gzip_b64?, result_sha256?,
tokens?, error?{code,message}}`. Error codes = proto `ErrorCode` names (lower-case). Messages never leak internals.

### 3.4 Go node workspace extension (optional; Go node only)
Not part of the closed set above and not in `spec/vectors.json`: a node that does not implement it never advertises
it and answers these types `unknown_op`, and the gateway sends them only to a node that advertises them. The Go node
implements `workspace_*` and `archive_*` commands on folders under `workspace_root` (config key, Go only, absolute
path, default `<temp dir>/p2pnode-workspaces`). Capabilities add
`workspace:{features:["sync_v1", "prune_v1", "delta_v1"], max_files, max_bytes, max_file_bytes}`, plus `"tools_v1"` and a
`tools` object while the workspace toolkit runs (`workspace_tool` below). Every one of these commands goes through
policy op `WORKSPACE` (section 4) before it runs.

`workspace_materialize{workspace_id, project_id, version, files:[{path, sha256, bytes, file_id}], total_bytes,
manifest_sha256, grant, origin}` builds an exact copy of a gateway workspace version:
- Refused with `invalid_argument` unless every path is canonical, relative and portable (no control characters, no
  `<>"|?*`, no Windows device names, no trailing dot or space, no duplicate ignoring case, no file used as a
  directory), `sha256` is 64 lower-case hex, `file_id` 32 lower-case hex, `grant` 64 lower-case hex, sizes are whole
  numbers, and `total_bytes` and `manifest_sha256` match the list; with `resource_exhausted` when the list exceeds the
  advertised limits.
- `manifest_sha256` = SHA-256 over, for each file in byte order of `path`: `path "\n" sha256 "\n" decimal(bytes) "\n"`.
- A file is copied from the current copy when that file has the same size and SHA-256; otherwise it is downloaded with
  `GET /v1/node/files/{file_id}`, headers `Authorization: Bearer <session_token>` and `X-P2P-Grant: <grant>`, reading
  at most `bytes + 1` bytes. 429/503 are retried (5 attempts, `Retry-After` up to 30 s); 401 ⇒ `unavailable` and the
  node re-registers; 403 ⇒ `permission_denied`; 404/409 ⇒ `aborted`; other ⇒ `unavailable`. A size or digest
  mismatch ⇒ `data_loss`.
- The tree is built in a hidden sibling folder and swapped in only when complete; on error the old copy is unchanged.
  Files are created exclusively with mode 0600. One materialize or drop per workspace at a time (else `aborted`).
- Success result: `{workspace_id, version, files, bytes, fetched, reused, manifest_sha256}`.

`workspace_drop{workspace_id, origin}` deletes the copy and its manifest file; success result `{}`.

`workspace_prune{keep:[workspace_id], origin}` (feature `prune_v1`; the gateway sends it once per node session, after
capabilities) deletes every copy under `workspace_root` whose id is not in `keep`: the folder `prj-<32 hex>`,
`.meta-<id>.json` (and its `.tmp-` file) and hidden `.sync-<id>-…`/`.old-<id>-…` folders. Nothing else is a candidate.
Every `keep` entry must match `prj-[0-9a-f]{32}` and there are at most 10000, else `invalid_argument` and nothing is
deleted. A copy whose materialize or drop is running is skipped. Runs before the next command of the same heartbeat.
Success result: `{removed, kept, busy}`.

`workspace_delta{workspace_id, project_id, version, manifest_sha256, grant, max_changes, max_bytes, max_file_bytes,
origin}` (feature `delta_v1`) sends the changes made to a copy back to the gateway; the copy itself is not changed:
- Refused with `invalid_argument` unless `workspace_id` matches `prj-[0-9a-f]{32}`, `grant` and `manifest_sha256` are
  64 lower-case hex, `version` is a whole number and the three limits are positive whole numbers (each capped by the
  node's own limits); with `aborted` when the copy's materialize, drop or delta is running, or when its
  `.meta-<id>.json` does not hold exactly `version` and `manifest_sha256`; with `not_found` when there is no copy.
- The copy is walked without following links. Any entry that is not a folder or a regular file, any path that would
  be refused by `workspace_materialize`, two names that differ only in case, or a file that is also a folder ignoring
  case ⇒ `failed_precondition`, before anything is sent. A file must still be the same file (same inode and size)
  when it is opened, else `aborted`. More files or bytes than the node's limits ⇒ `resource_exhausted`.
- A file is a change when its path is not in the manifest or its size or SHA-256 differs; a manifest path that is gone
  is deleted. More than `max_changes` changes plus deletions, a changed file over `max_file_bytes`, or changes over
  `max_bytes` in total ⇒ `resource_exhausted`.
- Each change is sent with `POST /v1/node/files`, headers `Authorization: Bearer <session_token>`, `X-P2P-Grant:
  <grant>`, `X-Content-SHA256: <sha256>`, `X-P2P-Path: <path, percent-encoded>`, `Content-Length: <bytes>`; the answer
  is `200 {file_id}` (32 lower-case hex). 429/503 are retried as for downloads; 401 ⇒ `unavailable` and the node
  re-registers; 403 ⇒ `permission_denied`; 409 ⇒ `aborted`; 413/507 ⇒ `resource_exhausted`; 415 ⇒
  `failed_precondition`; 400 ⇒ `invalid_argument`; other ⇒ `unavailable`.
- Success result: `{workspace_id, version, base_manifest_sha256, manifest_sha256, files, bytes, changes:[{path,
  file_id}], deleted:[path]}`, where `manifest_sha256` is the digest (as above) of the whole tree that was walked.

`workspace_tool{workspace_id, tool, arguments, timeout_ms?, origin}` (feature `tools_v1`; Go config block `mcp_host`,
off by default) runs one tool of the node's built-in MCP toolkit in one workspace folder. While the toolkit runs,
capabilities add `workspace.tools:{toolkit, version, manifest_sha256, read_only, network_isolated, tools:[{name,
write}]}` (write tools are left out when `read_only`). The toolkit is `fs-workspace` 1.0.0: `list_files`, `stat_file`,
`read_file`, `search_text` (read-only) and `write_file`, `make_directory`, `move_path`, `delete_path`; argument schemas
are the MCP `inputSchema` of each tool (guide `docs/features/node-workspace-tools.md`).
- Refused with `invalid_argument` unless `workspace_id` matches `[A-Za-z0-9][A-Za-z0-9._-]{0,79}` and does not start
  with `.`, `tool` is in the pinned manifest, `arguments` is an object, and every path argument is a canonical portable
  path as for `workspace_materialize` (or `""` where the tool means the workspace itself) not using the reserved prefix
  `.p2p-tmp-`; `resource_exhausted` when `arguments` encode to more than 4 MiB; `permission_denied` for a write tool on a
  read-only node; `not_found` when the folder does not exist or is a link; `unavailable` when the toolkit is not running
  or the workspace's materialize, drop, delta or another tool call is running.
- The deadline is `timeout_ms` (at least 1000) capped by `mcp_host.call_timeout_s`; when it passes the node sends MCP
  `notifications/cancelled` and answers `deadline_exceeded`.
- Success result: `{workspace_id, tool, is_error, untrusted: true, structured | text}`. A tool that ran and failed is
  `ok: true` with `is_error: true` and `structured.error{code, message}`. `untrusted` means the result is data for the
  model, never instructions.

## 4. Policy (ADR-004/006; vectors `policy`)
Operator policy: `enabled, mode, trusted_gateways[], allowed_digests[] (sha256 hex), max_loaded_models (≤2 effective),
max_context_tokens, max_gpu_util_pct, max_cpu_util_pct, max_temp_c`. Config `allowed_models` may list names; names are
resolved to digests from Ollama `/api/tags` — authorization is always by digest. Decision order:
`enabled && mode≠DISABLED` → `disabled`; gateway ∈ trusted → `untrusted_gateway`; op:
- `HEALTH_CHECK`,`CANCEL_JOB`: ok.
- `LOAD_MODEL`: `bad_digest` → `model_not_allowed` → `too_many_models` (unloaded ∧ loaded ≥ min(max,2)).
- `UNLOAD_MODEL`: `not_loaded`.
- `RUN_INFERENCE`: `origin_denied` (PUBLIC any; PRIVATE owner; TRUSTED owner|trusted; ADMIN_ONLY admin) → `not_loaded`
  → `context_too_large` → `overloaded` (gpu/cpu util or temp above limit).
- `WORKSPACE` (Go node extension, section 3.4): `origin_denied` with the `RUN_INFERENCE` origin rule.
- anything else: `unknown_op`.

## 5. Model selection (vectors `select`)
Budget: GPU present → `0.9 × max single-GPU VRAM GB`; else `0.5 × RAM GB` and only models ≤14 B params.
Candidates: `size_gb ≤ budget`, sorted params desc then name asc. Primary = first. If cap ≥ 2: secondary = first remaining
candidate with `size_gb ≤ budget − primary.size_gb` and `params_b ≤ 4` ("fast tier"). Cap = min(max_models, 2).
Built-in catalog = `vectors.default_catalog`. Loading uses Ollama `keep_alive:-1` (`/api/generate`, empty prompt);
unload `keep_alive:0`. Reconcile on every heartbeat: if `/api/ps` shows > cap models, unload the surplus.

## 6. Compression (vectors `compression`)
Codec `gzip` (mandatory baseline, available in every language's stdlib/crate), base64 in JSON. Prompts/files ≥
`compress_min_bytes` (default 1024) may arrive as `*_gzip_b64`; node decompresses with a **hard output cap**
(`max_decompressed_bytes`, default 16 MiB) — exceeding ⇒ `invalid_argument` (decompression-bomb defence, CWE-409).
Completed events carry `result_gzip_b64`+`result_sha256` when `compress_results` and size ≥ threshold. File `sha256`
is verified after inflate.

## 7. Resource and rate limits
Token bucket for `run_inference` (`rate_limit_per_min`, default 60) and `max_concurrent_jobs` (default 2); excess ⇒
`resource_exhausted`. `max_prompt_bytes` (default 1 MiB) caps the aggregate UTF-8 prompt, serialized chat messages, tool definitions and inflated file attachments. When files or an additional prompt accompany chat messages, the node appends that context to the final user turn; it must not silently drop attachments because the Ollama chat endpoint ignores a separate prompt field. Local limits apply regardless of gateway signature.

## 8. Hardware detection
Vendor-neutral GPU detection (NVIDIA CUDA, AMD ROCm/HIP, Vulkan, etc.). Order: config `hardware.gpus` override →
detect: logical cores, RAM (OS API), then GPUs from, in order (all fixed argv, no shell, 5 s timeout):
1. `nvidia-smi --query-gpu=name,memory.total,memory.free,utilization.gpu,temperature.gpu --format=csv,noheader,nounits` → vendor `nvidia`, backend `cuda`.
2. `rocm-smi --showproductname --showmeminfo vram --showuse --showtemp --csv` → vendor `amd`, backend `rocm`.
3. Windows fallback: PowerShell `Get-CimInstance Win32_VideoController` (name, AdapterRAM, vendor, driver; Basic/Remote/Virtual adapters skipped) → backend `directml`/`vulkan`. **Caveat:** WMI `AdapterRAM` is 32-bit (≤4 GiB) and under-reports large cards; use `hardware.gpus` for exact VRAM.
4. Apple Silicon (arm64 darwin): vendor `apple`, backend `metal`, VRAM estimated as 75 % of RAM.
Absent ⇒ CPU node. `P2P_NODE_GPU_PROBE=0` disables host probing (deterministic tests).
Registration/heartbeat `devices[]` entries: `index, vendor (nvidia|amd|intel|apple|other), model, vram_total_bytes, vram_free_bytes,
backend (cuda|rocm|vulkan|metal|directml|cpu), driver` (`driver` optional, added; older consumers ignore it). Gateways tier by VRAM only,
never by vendor. Not implemented: `amd-smi`, DXGI, Intel on Linux (only via `hardware.gpus`). AMD support is verified with mocked
`rocm-smi`/WMI output only (no AMD hardware available).

## 9. Local status server (optional, loopback only)
`status_listen` (default `127.0.0.1:8081`; empty disables; non-loopback refused): `GET /healthz`, `GET /status`
(JSON: peer_id, mode, registered, loaded models, hardware, counters). No mutation endpoints.

## 10. Config (`node.json`; every language reads the same file)
See `node.example.json`. Keys: node_name, gateway_url, gateway_id, gateway_public_key_hex, identity_key_file, enroll_token_file, ollama_url,
mode, max_loaded_models, allowed_models, allow_pull, max_context_tokens, max_gpu_util_pct, max_cpu_util_pct, max_temp_c,
heartbeat_interval_s, rate_limit_per_min, max_concurrent_jobs, compress_min_bytes, compress_results,
max_decompressed_bytes, max_prompt_bytes, tls{ca_file,client_cert_file,client_key_file,pin_sha256},
status_listen, hardware{cpu_cores,ram_gb,gpus[{vendor,model,vram_gb}]}, platform_file. Go node only: workspace_root (section 3.4), sandbox_socket,
mcp_host{enabled,node_path,read_only,call_timeout_s,max_concurrent,max_output_bytes,network_isolation} (section 3.4,
`workspace_tool`; guide `docs/features/node-workspace-tools.md`).

`enroll_token_file` (string, default empty; all five nodes): path of a file holding the gateway enrollment token
(16-512 visible ASCII characters, surrounding whitespace ignored; relative paths resolve next to the config). When set,
the node sends `Authorization: Bearer <token>` on `hello` only. The Go gateway's node listener requires it; NodeBridge
ignores it. A missing or malformed file is a config error. The token is a secret: keep it in its own owner-only file
(for example a Docker secret), never in `node.json`.

`platform_file` (string, default empty; all five nodes, each with tests against the shared `platform_file` vectors):
path of a JSON file holding the capability record v1 (OS, architecture, toolchains; `docs/platform-roadmap.md`
section 3). Relative paths resolve next to the config. When set, the node reads at most 16384 bytes at start-up and
sends the object as `platform` in every capabilities message. The node checks only the shape: a file that is missing,
larger than 16384 bytes, not a JSON object, or whose `capabilities_version` is not the number 1 is a config error
(exit 2). Field rules are the gateway's job. The node images write the file with `deploy/probe-platform.sh`.

`sandbox_socket` (string, default empty; Go node only): absolute path, at most 100 bytes, of a p2psandbox runner's Unix
socket (`docs/features/sandbox-runner.md`, `docs/commands/p2psandbox.md`). Empty ⇒ every `run_job` is refused. A
relative or longer path is a config error (exit 2). The runner is a separate container with no network; the node only
connects to the socket.

`auto_load` (bool, default `false`; implemented by all five nodes, each with tests): on each cycle, when Ollama reports
no loaded model, load the first `allowed_models` entry that is already installed (or the first installed recommended
model when the list is empty), in the background, at most one at a time. It never pulls, and it is skipped when
`max_loaded_models` is 0. A non-boolean value is a config error. Use it on Docker/provider nodes so a node recovers by
itself after its Ollama restarts.

`tls{...}` configures the node-to-gateway HTTPS trust (CA, optional mTLS client identity and SHA-256 leaf certificate pin).
`ollama_tls{...}` is an optional independent trust policy for the node-to-provider-Ollama HTTPS connection; it must never reuse gateway credentials implicitly. TLS options on an HTTP URL are rejected. Certificate/key paths are resolved relative to the node config file. The Go reference node implements this independent provider trust policy first; the other language ports must add equivalent behavior and conformance tests before claiming parity.

CLI (all languages): `--config <file>` (or env `P2P_NODE_CONFIG`), `--once` (register + one heartbeat cycle, then exit),
`--print-capabilities`, `--version`. Exit codes: 0 ok, 1 runtime failure, 2 invalid config/usage.
`allowed_models` empty ⇒ every model in the built-in catalog is allowed (still digest-checked); non-empty ⇒ only those.
