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
**WorkerStatus**: `{cpu_util_pct, gpu_util_pct, temperature_c, vram_free_bytes, loaded:[…], active_jobs}`.

### 3.1 SignedEnvelope
`{payload_b64, signature_hex, gateway_id, issued_at_unix, expires_at_unix, nonce_hex}`; payload = UTF-8 JSON `GatewayCommand`.
Signed bytes = `"P2PNODE-CMD-V1"(14 ASCII) ‖ u16be len(gateway_id) ‖ gateway_id ‖ i64be issued ‖ i64be expires ‖
u16be len(nonce) ‖ nonce ‖ payload`.
Verification order (fail closed, each failure is a distinct error): trusted `gateway_id` → TTL (`expires-issued` ≤ 300 s)
→ not from future (skew 30 s) → not expired → Ed25519 signature → nonce not replayed (bounded cache, 4096) → policy.

### 3.2 GatewayCommand
`{command_id, type, <body>}` where type is one of (closed set — no shell/exec/file operation exists):
`load_model{model:{name,digest}}`, `unload_model{digest}`,
`run_inference{job_id, model_digest, prompt | prompt_gzip_b64, options{max_tokens,temperature,context_tokens},
messages?, tools?, files?[{name, gzip_b64, sha256}], origin?}`, `cancel_job{job_id}`, `health_check{}`.
`messages`/`tools` are OpenAI/Ollama chat-style (agentic/tool-call friendly); `tools` are forwarded to Ollama `/api/chat`
and `tool_calls` come back in events. `origin` ∈ public|owner|trusted|admin (default `public`).

### 3.3 JobEvent (`event` object)
`{type: queued|scheduled|model_loading|token|completed|error, token?, tool_calls?, result_gzip_b64?, result_sha256?,
tokens?, error?{code,message}}`. Error codes = proto `ErrorCode` names (lower-case). Messages never leak internals.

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

**Output-token cap** (vectors `max_tokens`; CWE-770). Config `max_output_tokens` (integer 1-1048576, default 4096; anything else
is a config error) bounds every generation. `options.max_tokens` absent or `null` ⇒ the limit; an integer ≥ 1 (an integral JSON number such as
`5.0` counts) ⇒ `min(value, limit)`; anything else (0, negative, fractional, string, boolean, array, object) ⇒
`invalid_argument` before Ollama is called. The node always sends the result to Ollama as `num_predict` (Ollama's own
default is unlimited), and it also stops reading the stream once that many tokens have arrived, in case the backend
ignores the option.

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

### 8.1 CPU utilisation (`cpu_util_pct`; vectors `cpu_util_windows`)
Reported in every heartbeat and used by the `overloaded` policy check (`max_cpu_util_pct`).
- Linux/macOS: 1-minute load average ÷ logical cores × 100, capped at 100.
- Windows (all five nodes): busy percent from two `GetSystemTimes` samples (100 ns ticks; kernel time includes idle
  time) taken at least 1 s apart: `100 × (1 − Δidle ÷ (Δkernel + Δuser))`. A pair with no elapsed time, a counter that
  went backwards, or Δidle > Δtotal gives no new reading and the previous value is kept. The node takes the first
  sample at start; until a second one exists the value is 0 (unknown, never blocks). The TypeScript node gets the same
  counters from `os.cpus()` (kernel = sys + irq + idle, user = user + nice).

## 9. Local status server (optional, loopback only)
`status_listen` (default `127.0.0.1:8081`; empty disables; non-loopback refused): `GET /healthz`, `GET /status`
(JSON: `peer_id`, `mode`, `registered`, `version`, `loaded` (model names), `hardware` {`cpu_cores`, `ram_gb`,
`gpus`: a list of objects with at least `vendor`, `model`, `vram_gb`}, `counters`, `active_jobs`). Every language
returns all of these keys. No mutation endpoints; never secrets (no key, token or config file contents).

## 10. Config (`node.json`; every language reads the same file)
See `node.example.json`. Keys: node_name, gateway_url, gateway_id, gateway_public_key_hex, identity_key_file, enroll_token_file, ollama_url,
mode, max_loaded_models, allowed_models, allow_pull, max_context_tokens, max_gpu_util_pct, max_cpu_util_pct, max_temp_c,
heartbeat_interval_s, rate_limit_per_min, max_concurrent_jobs, compress_min_bytes, compress_results,
max_decompressed_bytes, max_prompt_bytes, max_output_tokens, ollama_allow_remote, tls{ca_file,client_cert_file,client_key_file,pin_sha256},
status_listen, hardware{cpu_cores,ram_gb,gpus[{vendor,model,vram_gb}]}.

`enroll_token_file` (string, default empty; all five nodes): path of a file holding the gateway enrollment token
(16-512 visible ASCII characters, surrounding whitespace ignored; relative paths resolve next to the config). When set,
the node sends `Authorization: Bearer <token>` on `hello` only. The Go gateway's node listener requires it; NodeBridge
ignores it. A missing or malformed file is a config error. The token is a secret: keep it in its own owner-only file
(for example a Docker secret), never in `node.json`.

`auto_load` (bool, default `false`; implemented by all five nodes, each with tests): on each cycle, when Ollama reports
no loaded model, load the first `allowed_models` entry that is already installed (or the first installed recommended
model when the list is empty), in the background, at most one at a time. It never pulls, and it is skipped when
`max_loaded_models` is 0. A non-boolean value is a config error. Use it on Docker/provider nodes so a node recovers by
itself after its Ollama restarts.

`tls{...}` configures the node-to-gateway HTTPS trust (CA, optional mTLS client identity and SHA-256 leaf certificate pin).
`ollama_tls{...}` is an optional independent trust policy for the node-to-provider-Ollama HTTPS connection; it must never reuse gateway credentials implicitly. TLS options on an HTTP URL are rejected. Certificate/key paths are resolved relative to the node config file. The Go reference node implements this independent provider trust policy first; the other language ports must add equivalent behavior and conformance tests before claiming parity.

### 10.1 `ollama_url` policy (SSRF defence, CWE-918; vectors `ollama_url`)
The node only talks to its *own* provider Ollama. `ollama_allow_remote` (bool, default `false`; a non-boolean is a config
error) is the only switch. Every language implements the same two checks, and both fail closed.

**Config-time check of the URL text** (exit code 2 on failure). The URL is parsed by this rule, not by a URL library,
so that every language accepts exactly the same strings:
1. It starts with `http://` or `https://` (lower case).
2. The rest contains none of `@ ? # % \`, whitespace or control characters (no userinfo, query, fragment, escapes).
3. Authority = up to the first `/`; the path after it must be empty or `/`.
4. Host: `[v6]` (must parse as IPv6) or a name/IPv4 without `:`. Optional `:port` = 1-5 digits, 1-65535.
5. Host is lower-cased and one trailing `.` removed. A host made of digits and dots, or starting with `0x`, must be a
   strict dotted quad (four decimal octets 0-255, no leading zeros), else rejected (`127.1`, `2130706433`, `0x7f.0.0.1`,
   `010.0.0.1`). Names: labels of `[a-z0-9_-]`, 1-63 chars, not starting or ending with `-`, total ≤ 253.
6. Names `metadata`, `metadata.google.internal`, `metadata.goog`, `instance-data`, `instance-data.ec2.internal` are
   rejected. An IP literal must pass the address check below.

**Connect-time check of every resolved address** (DNS-rebinding safe: the node connects only to addresses that pass,
and fails the request when none do). IPv4-mapped (`::ffff:0:0/96`) and NAT64 (`64:ff9b::/96`) addresses are checked
as their embedded IPv4 address. Classes:
- *blocked, always*: `0.0.0.0/8`, `169.254.0.0/16` (cloud metadata), `224.0.0.0/4`, `240.0.0.0/4`, `100.100.100.200`,
  `168.63.129.16`, `::`, `fe80::/10`, `ff00::/8`, `fd00:ec2::254`.
- *local, allowed*: `127.0.0.0/8`, `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16`, `::1`, `fc00::/7` (Docker
  networks and `host.docker.internal` are in these ranges).
- *remote*: everything else, including CGNAT `100.64.0.0/10`. Allowed only when `ollama_allow_remote` is `true`
  **and** the URL is `https://` (prompts never cross the internet in clear text).

The policy covers `ollama_url` only; `gateway_url` is expected to be remote.

CLI (all languages): `--config <file>` (or env `P2P_NODE_CONFIG`), `--once` (register + one heartbeat cycle, then exit),
`--print-capabilities`, `--version`. Exit codes: 0 ok, 1 runtime failure, 2 invalid config/usage.
`allowed_models` empty ⇒ every model in the built-in catalog is allowed (still digest-checked); non-empty ⇒ only those.
