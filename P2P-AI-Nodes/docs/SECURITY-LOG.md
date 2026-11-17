# Security log

## 2026-11-17 — Go node: workspace toolkit in a Windows AppContainer
- **Type:** hardening, CWE-250, CWE-732, CWE-636, NIST SC-7.
  - On Windows the toolkit runs in an AppContainer with no capabilities: no network, only its two folders, no child processes.
  - Under `auto`, a toolkit refused at the handshake is no longer retried without isolation.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-17, "Windows: workspace toolkit in an AppContainer").

## 2026-11-12 — Self-training: idle work stops at once on Windows too
- **Type:** patch, CWE-400.
  - On Windows a socket shutdown does not wake a blocked read, so the eval worker's backend request in the Python, Rust and C++ nodes waited for the backend's next byte at its deadline, on preemption and on shutdown. Now every wait is 100 ms at most before the abort flag is checked.
  - Accepted risk: a C++ TLS build on Windows with an `https` Ollama URL still waits up to the eval client's 120 s read limit for a silent backend.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-12, "Self-training: idle work stops at once on Windows too").

## 2026-11-12 — Rust and C++ nodes: time limit and output bound for hardware tools
- **Type:** patch (resource exhaustion), CWE-400, CWE-770, CWE-78.
  - The vendor tools (`nvidia-smi`, `rocm-smi`, PowerShell WMI, `vm_stat`) run at most 5 s, then are killed and reaped; failure or a time-out yields no reading (fail closed). At most 1 MiB of output is kept, the rest is drained so the tool cannot block on a full pipe. Stdin and stderr are the null device.
  - C++: no shell any more (`posix_spawnp` / `CreateProcessW` with an argument list); the pipe ends are not inherited by other children.
  - Resolves the accepted limit of the two self-training entries below ("the GPU vendor tool still runs without a time limit").
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-12, "Rust and C++ nodes: hardware tools get a time limit").

## 2026-11-12 — Idle-time self-training in the C++ node
- **Type:** hardening (controls of an opt-in feature, off by default) and accepted risk. CWE-636, CWE-770, CWE-400, CWE-1287, CWE-20, CWE-918, CWE-532, CWE-117, CWE-78.
  - The same controls as the other four nodes: opt-in block with strict types and closed ranges; idle judged only from the node's own readings, fail closed on an unknown power source; `eval_job` / `train_job` refused before any handler; an eval runs only a loaded, allowed model, one at a time, is stopped by real work within about 100 ms and never logs prompts or answers.
  - The eval request keeps the NODE-SPEC 10.1 address policy (one client per request), so stopping it touches no other request; it has a 5 s connect limit and a 120 s deadline per prompt.
  - Windows readings use fixed system calls; no program is run.
  - Accepted limits: no power-source or user-input reading on macOS (never idle there with the defaults); the GPU vendor tool still runs without a time limit, as in the heartbeat.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-12, "C++ node: idle-time self-training with the Go node's controls").

## 2026-11-12 — Idle-time self-training in the Rust node
- **Type:** hardening (controls of an opt-in feature, off by default). CWE-636, CWE-770, CWE-400, CWE-1287, CWE-20, CWE-918, CWE-295, CWE-444, CWE-532, CWE-117.
  - The same controls as the Go, Python and TypeScript nodes: opt-in block with strict types and closed ranges; idle judged only from the node's own readings, fail closed on an unknown power source; `eval_job` / `train_job` refused before any handler; an eval runs only a loaded, allowed model, one at a time, is stopped by real work within about 100 ms and never logs prompts or answers.
  - The eval request uses its own small client: the NODE-SPEC 10.1 address policy on every resolved address, certificate verification always on, strict and bounded HTTP framing, no redirects.
  - Windows readings use fixed system calls; no program is run.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-12, "Rust node: idle-time self-training with the Go node's controls").

## 2026-11-11 — Idle-time self-training in the TypeScript node
- **Type:** hardening (controls of an opt-in feature, off by default) and accepted risk. CWE-636, CWE-770, CWE-400, CWE-1287, CWE-20, CWE-1321, CWE-532, CWE-117.
  - The same controls as the Go and Python nodes: opt-in block with strict types and closed ranges; idle judged only from the node's own readings, fail closed on an unknown power source; `eval_job` / `train_job` refused before any handler; an eval runs only a loaded, allowed model, one at a time, is stopped by real work within about 100 ms and never logs prompts or answers.
  - Config block and command body are read by their own keys only (`__proto__` and inherited properties are ignored).
  - Accepted limit: no power-source or user-input reading on Windows and macOS (no program is run to find out); the node is never idle there with the defaults.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-11, "TypeScript node: idle-time self-training with the Go node's controls").

## 2026-11-11 — Idle-time self-training in the Python node; Go window parsing and peripheral batteries
- **Type:** hardening (controls of an opt-in feature, off by default) and patch (two Go node faults). CWE-636, CWE-770, CWE-400, CWE-1287, CWE-20, CWE-532, CWE-117.
  - Python node: opt-in block with strict types and closed ranges; idle judged only from the node's own readings and fail closed on an unknown power source; `eval_job` / `train_job` refused before any handler; an eval runs only a loaded, allowed model, one at a time, is stopped by real work within about 100 ms and never logs prompts or answers.
  - Go node: a time window with a sign is refused; a peripheral's battery no longer counts as the machine's.
  - Both nodes run the same 238 shared cases.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-11, "Python node: idle-time self-training with the Go node's controls").

## 2026-11-09 — Windows installer for the node
- **Type:** hardening (new build and installer); build tooling moved off a vulnerable pytest (CVE-2025-71176, fixed in 9.0.3; the build pins 9.2.0). Hash-pinned wheels-only build venv, per-user install with no elevation, one-folder build (no `%TEMP%` unpack), node found by the manager's own path, optional Authenticode with timestamp, SBOM, data folder kept on uninstall, manager log kept in a rotating owner-only file. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-09, "Windows installer for the node").

## 2026-11-08 — Envelope replay through re-cased nonce hex; TTL overflow; strict parsing
- **Type:** patch. CWE-294, CWE-190, CWE-20, CWE-1287, CWE-248.
  - Go, TypeScript, Rust and C++ keyed the replay cache on the received `nonce_hex` text, so an upper-case copy of a signed envelope was accepted again within its lifetime. All now key on the decoded nonce.
  - The TTL difference could overflow on unauthenticated input (Rust debug panic; Go and C++ wrap). It is now computed without overflow.
  - Every node now parses envelopes with the same strict rules, checked by 42 shared vectors.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Nodes: envelope replay through re-cased nonce hex, TTL overflow, strict envelope parsing").

## 2026-11-08 — Identity key file owner-only in Go, Rust, Python and TypeScript
- **Type:** hardening. CWE-732, CWE-522, CWE-59, CWE-367, CWE-20, CWE-400, CWE-226; TypeScript on Windows also CWE-78, CWE-427.
  - The key is created owner-only (POSIX `O_EXCL|O_NOFOLLOW` 0600; Windows `CREATE_NEW` with a protected owner-and-SYSTEM DACL).
  - It is loaded through one fd or handle that refuses links, directories, reparse points and FIFOs.
  - An unsafe file is tightened with a warning when this account owns it and refused otherwise; any error stops the node (exit 2).
  - The Windows paths are built but not yet run; they run on the PC with PR #44.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Nodes: owner-only identity key file in Go, Rust, Python and TypeScript").

## 2026-11-08 — Lifecycle: bounded shutdown, retries and reconnect
- **Type:** hardening. CWE-400, CWE-835, CWE-404, CWE-479, CWE-364.
  - Every wait and retry is bounded: 3 attempts, a 60 s backoff cap and a 5 s shutdown grace period.
  - Only network errors, 429 and 5xx are retried.
  - Running jobs end with `unavailable` on shutdown.
  - Signal handlers only set a flag.
  - Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Nodes: bounded graceful shutdown, bounded retries and jittered reconnect").

## 2026-11-08 — Resource admission: nodes refuse gateway overcommit
- **Type:** hardening. CWE-770, CWE-400, CWE-807, CWE-1287, CWE-190. `load_model` is refused on a busy machine or when the model can't fit in free RAM plus live free VRAM, and RAM use above `max_ram_util_pct` refuses work; every input comes from the node's own readings. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Nodes refuse gateway overcommit").

## 2026-11-08 — Rust node gateway TLS: CA file, client certificate and pin
- **Type:** hardening. CWE-295, CWE-297, CWE-287, CWE-208, CWE-601. The Rust node now trusts a private gateway CA, presents a client certificate (mTLS) and checks a leaf pin in addition to the WebPKI chain; there is no option that disables verification, and bad TLS files stop the node at start. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Rust node verifies the gateway with a CA file, pin and client certificate").

## 2026-11-08 — Rust and C++ `/status` report the same fields as the other nodes
- **Type:** accepted risk (information exposure on loopback). CWE-200 considered. The status server stays loopback-only (non-loopback `status_listen` is refused, CWE-668) and read-only. It now also returns hardware (CPU cores, RAM, GPU vendor, model, VRAM, backend), loaded model names and job counters, as the Go, Python and TypeScript nodes already did. A process of another local user could read these, as it can for those three nodes. It never returns key, token or config contents. The Rust server now reads until the end of the request headers with a 1 KiB cap and 2 s timeout (bounded, CWE-400), and serves a snapshot so local requests cannot drive Ollama calls.

## 2026-11-08 — Output-token cap per job
- **Type:** hardening. CWE-770, CWE-400, CWE-1287. A missing, zero, negative or huge `max_tokens` no longer leaves generation unbounded: the node caps it with `max_output_tokens`, always sends `num_predict`, refuses bad values and cuts the stream at the cap. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Nodes cap generated tokens per job").

## 2026-11-08 — Windows nodes: CPU overload policy works; C++ identity key owner-only ACL
- **Type:** patch
- **CVE / CWE / advisory:** CWE-732 (key readable by other local accounts), CWE-59 (link following), CWE-367, CWE-226; CWE-770 (overcommit: overload policy never fired on Windows). No CVE.
- **Severity:** not scored. Closes the `TODO(security)` from the 2026-11-02 "C++ node identity key file permissions" entry (Windows half).
- **Affected:** C++ `src/crypto.cpp`, `src/models.cpp`, `src/node.cpp`, `src/p2p.hpp`, `CMakeLists.txt`, tests; Go `internal/node/sys_windows.go`, `cpu_sampler.go`; Rust `src/models.rs`, `src/node.rs`; Python `p2pnode/hardware.py`; TypeScript `src/models.ts`; `spec/NODE-SPEC.md`, `spec/vectors.json`.
- **What changed:**
  - Windows C++ key: created with `CREATE_NEW` and the protected DACL `D:P(A;;FA;;;<user>)(A;;FA;;;SY)`. Loaded through `FILE_FLAG_OPEN_REPARSE_POINT` and checked on the same handle: regular disk file, ≤ 256 bytes, every allow ACE for the node account, SYSTEM or Administrators. Otherwise it is tightened when this account owns the file, with a warning to rotate the key, or refused. Seed buffers are wiped.
  - CPU: real Windows utilisation in all five nodes (NODE-SPEC 8.1). Invalid sample pairs never produce a reading.
- **Why it is secure now:** the signing seed is owner-only from creation on Windows as on POSIX (NIST SP 800-57, AC-6). The local overload policy sees real load, so it can refuse gateway overcommit (SC-5 resource availability).
- **Verification:** on the owner's Windows 11 PC, C++ `p2pnode_tests.exe` 39/39, including `windows_identity_key_file_owner_only_acl` (no Users/Everyone/Authenticated Users ACE after create), `..._tightened_when_inherited_acl` (an Everyone-readable file is fixed and still loads the same peer id) and `..._rejects_bad_files`. Live CPU readings with every core busy: Go 98.2 %, Rust 100 %, C++ 99.6 %, Python 30.4 %, TypeScript 23.9 %.
- **Remaining:** Go, Rust, Python and TypeScript key files on Windows still rely on the directory ACL (`TODO(security)`).

## 2026-11-08 — Node `ollama_url` SSRF policy
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-918 (server-side request forgery), CWE-20 (improper input validation), CWE-367 (check/use race via DNS rebinding), CWE-319 (clear-text transmission). No CVE.
- **Severity:** not scored. Before this change a node config or `P2P_NODE_OLLAMA_URL` value could point any node at cloud metadata, other host services or an internet host, and the node would send prompts there and trust the replies.
- **Affected:** P2P-AI-Nodes Python (`p2pnode/netpolicy.py`, `httpx.py`, `ollama.py`, `config.py`, `node.py`, GUI), TypeScript (`src/netpolicy.ts`, `http.ts`, `ollama.ts`, `config.ts`, `node.ts`), Go (`internal/node/netpolicy.go`, `httpc.go`, `ollama.go`, `config.go`, `node.go`), Rust (`src/netpolicy.rs`, `http.rs`, `ollama.rs`, `config.rs`, `node.rs`), C++ (`src/netpolicy.cpp`, `http.cpp`, `config.cpp`, `p2p.hpp`, `node.cpp`, `CMakeLists.txt`); `spec/NODE-SPEC.md`, `spec/vectors.json`, `spec/gen_vectors.py`.
- **What changed:** NODE-SPEC 10.1. A hand-written URL grammar, identical in all five languages (no userinfo, query, fragment, escapes, paths or ambiguous numeric hosts), refuses bad values at start. Every connection to Ollama resolves the host, checks each address (blocked always: `0.0.0.0/8`, `169.254.0.0/16`, multicast, `240.0.0.0/4`, `100.100.100.200`, `168.63.129.16`, `::`, `fe80::/10`, `ff00::/8`, `fd00:ec2::254`; IPv4-mapped and NAT64 unwrapped) and connects only to an allowed address. Public addresses need `ollama_allow_remote: true` and https.
- **Why it is secure now:** allow-list by address class at the trust boundary (NIST SP 800-53 SC-7, SI-10; OWASP API7:2023), checked on the address actually used (no rebinding window), failing closed.
- **Verification:** shared vectors pass in all five languages (Python 170 passed, TypeScript 73/0, Go and Rust suites ok, C++ `p2pnode_tests` 37/37 without TLS, 43/43 with TLS); DNS-rebinding tests in each language with a resolver returning `169.254.169.254`. The five-image Docker run is pending on the owner's PC.

## 2026-11-08 — Go node: workspace_tool and the fs-workspace toolkit
- **Type:** hardening (new command designed with these controls)
- **CVE / CWE / advisory:** none (project code); CWE-22, CWE-59, CWE-367, CWE-250, CWE-526, CWE-94, CWE-494, CWE-400, CWE-1333, CWE-209.
- **Severity:** no CVSS assigned. This is a new capability: model-written arguments act on files in a workspace on the node.
- **Affected:** `Go/internal/node/toolhost*.go`, `toolkits.go`, `workspace_tool.go`, `toolkits/fs-workspace/` (new); `config.go`, `node.go`, `workspace_sync.go`, `Go/cmd/p2pnode/main.go`.
- **What changed:**
  - The toolkit is embedded in the binary and its manifest is pinned.
  - The toolkit runs under the Node.js permission model:
    - it can read only its own folder and `workspace_root`, and write only `workspace_root`;
    - it cannot start child processes, workers or add-ons;
    - it gets a minimal environment;
    - on Linux, it gets an empty network namespace when allowed.
  - Every path argument is checked by the node and again by the toolkit. Links are never followed.
  - Messages, calls, time and disk use are bounded.
  - The node restarts the toolkit when it crashes, with a crash-loop limit.
  - Results are marked untrusted.
- **Why it is secure now:** NIST SP 800-53 AC-3, AC-6, SI-7, SI-10, SC-5, SC-7. Engineering controls, not a compliance claim.
- **Verification:** `go vet ./...` and `go test -race ./...` in `Go/` (`toolhost_test.go`); `node --test` in the toolkit folder; mutation checks; a run inside the hardened container. Details in the root `docs/CHANGELOG.md` of the same date.

## 2026-11-08 — Go node: workspace_delta
- **Type:** hardening (new command designed with these controls)
- **CVE / CWE / advisory:** none (project code); CWE-59 and CWE-367 (links and swapped files in the copy), CWE-22 and CWE-178 (names), CWE-345 (the copy must match the signed version), CWE-400 and CWE-770 (limits), CWE-209 (fixed errors).
- **Severity:** no CVSS assigned. New capability; the risk it addresses is a tool on the node planting a link in the copy so that a delta would read and send a file from outside it.
- **Affected:** `Go/internal/node/workspace_delta.go` (new), `Go/internal/node/workspace_sync.go`.
- **What changed:** the signed, policy-checked `workspace_delta` walks only a `prj-` copy whose manifest names the signed version and digest, under the copy's sync lock; links and special files stop it; each file must be the same inode when opened to hash and to upload; limits from the command are capped by the node's own.
- **Why it is secure now:** NIST SP 800-53 AC-3 (policy), SI-7 (integrity), SI-10 (input validation), SC-5 (bounded work). Engineering controls, not a compliance claim.
- **Verification:** `go vet ./...` and `go test -race ./...` in `Go/` (`workspace_delta_test.go`); 16 node mutation checks, all caught; local run and a Docker Compose check against the Go gateway (a link in the copy gave `failed_precondition`). Details in the root `docs/CHANGELOG.md` of the same date.

## 2026-11-08 — Go node: workspace_prune
- **Type:** hardening
- **CVE / CWE / advisory:** none (project code); CWE-459 (incomplete cleanup), CWE-22, CWE-362, CWE-770.
- **Severity:** no CVSS assigned. Copies of deleted or moved projects could stay on a node that was offline at the time.
- **Affected:** `Go/internal/node/workspace_prune.go` (new), `Go/internal/node/workspace_sync.go`.
- **What changed:** the signed, policy-checked `workspace_prune` removes `prj-` copies not on the gateway's keep-list; one malformed entry deletes nothing; busy copies are skipped.
- **Why it is secure now:** NIST SP 800-53 SI-12, SI-10, AC-3. Engineering controls, not a compliance claim.
- **Verification:** `go test -race ./...` in `Go/` (`workspace_prune_test.go`); mutation checks; local run against the Go gateway. Details in the root `docs/CHANGELOG.md` of the same date.

## 2026-11-08 — Go node: workspace copies and a policy gate on workspace commands
- **Type:** hardening (new commands designed with these controls, plus a missing policy check fixed)
- **CVE / CWE / advisory:** none (project code); CWE-862 (workspace commands skipped policy), CWE-22, CWE-41, CWE-59, CWE-67, CWE-178 (paths), CWE-345 and CWE-354 (integrity), CWE-400 and CWE-770 (limits), CWE-209 (error text).
- **Severity:** no CVSS assigned. Only the node's trusted gateway can send signed commands, so the policy gap was not reachable by other parties; it ignored the origin rule of `PRIVATE`, `TRUSTED` and `ADMIN_ONLY` nodes for workspace and archive commands.
- **Affected:** `Go/internal/node/workspace_sync.go` (new), `Go/internal/node/node.go`.
- **What changed:** policy op `WORKSPACE` for all workspace and archive commands; `workspace_materialize` re-validates the signed file list, downloads only granted files with the session token, reads at most the declared size plus one byte, checks every SHA-256, writes files `O_EXCL` 0600 in a hidden folder and swaps in only a complete tree; `workspace_drop` removes a copy. Errors are fixed codes and messages.
- **Why it is secure now:** NIST SP 800-53 AC-3 (policy on every command), SI-7 (integrity), SI-10 (input validation), SC-5 (bounded work). Engineering controls, not a compliance claim.
- **Verification:** `go vet ./...` and `go test -race ./...` in `Go/` (3 new tests in `workspace_sync_test.go`); mutation checks; a local run against the Go gateway. Details in the root `docs/CHANGELOG.md` and `docs/SECURITY-LOG.md` entries of the same date.

## 2026-11-08 — Node Manager control (start/stop, settings, token)
- **Type:** hardening (new write paths). CSRF-protected POSTs (exact Origin, JSON only, per-session token), node command fixed at launch (argv, no shell), allow-listed settings checked by the node validator, atomic owner-only writes, token never returned or logged. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Node Manager control").

## 2026-11-08 — Node Manager dashboard
- **Type:** hardening (new component). Loopback-only bind, single-use sign-in token, Host check (DNS rebinding), SameSite=Strict HttpOnly cookie, GET-only API, strict CSP, loopback-only status client without redirects and with size/time caps, allow-listed output; key and token files are never read. Full entry: [`../../docs/SECURITY-LOG.md`](../../docs/SECURITY-LOG.md) (2026-11-08, "Node Manager dashboard").

## 2026-11-02 — C++ node identity key file permissions
- **Type:** patch
- **CVE / CWE / advisory:** none (project code); CWE-732 (key file created world-readable), CWE-59 and CWE-367 (path could be redirected), CWE-226 (seed and signing key left in memory)
- **Severity:** no CVSS assigned. Local users on a shared POSIX host could read the node's Ed25519 seed and sign as the node.
- **Affected:** P2P-AI-Nodes/CPP/src/crypto.cpp, src/p2p.hpp (all versions before this change; POSIX builds)
- **What changed:** `Identity::load_or_create` now:
  - creates the key with `open(O_CREAT|O_EXCL|O_NOFOLLOW, 0600)` and fsyncs it;
  - loads it through `open` then `fstat`, requiring a regular file of at most 256 bytes with 64 hex characters;
  - tightens a group/other-accessible file owned by this user to 0600 with a warning, so upgrades keep working, and refuses one owned by another user;
  - wipes the hex text, the seed and (in `~Identity`) the signing key with `crypto_wipe`.
- **Why it is secure now:** the node's signing secret is owner-only from the moment it exists (NIST SP 800-57 key protection, AC-6), matching the Go, Python and TypeScript nodes, and checked again at every start. Windows still relies on directory ACLs (TODO(security)).
- **Verification:** `p2pnode_tests` 37/37 (TLS build) and 31/31 (no-TLS build) on Linux, including 3 new tests. Mutation checks, each made alone and reverted:
  - creating the file with 0644 and without `O_EXCL|O_NOFOLLOW` fails the creation test and the symlink test;
  - skipping the `fchmod` tightening fails the upgrade test.

## 2026-11-01 — Initial hardened node implementations
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-345, 294, 862, 400, 409, 494, 209, 668 addressed
- **Severity:** n/a
- **Affected:** all of P2P-AI-Nodes
- **What changed:** signed-command verification, default-deny policy, caps, loopback status, capped decompression.
- **Why it is secure now:** see [SECURITY.md](SECURITY.md).
- **Verification:** per-language test suites (see root README).

## 2026-11-01 — Accepted risks
- **Type:** accepted risk
- Rust/C++ lack mTLS and pinning (config rejects `tls.*`); C++ is plain HTTP (sidecar required); C++ key file permissions unrestricted.

## Dependency pins and CVE check status
No live CVE scan was run. C++: json 3.11.3, httplib 0.18.3, zlib 1.3.1, Monocypher 4.0.2 (SHA-256-pinned in `CPP/CMakeLists.txt`). Rust: `Cargo.lock`. TypeScript: `package-lock.json`. Run:
`cargo audit` (Rust), `govulncheck ./...` (Go), `npm audit` (TS), `pip-audit -r requirements.txt` (Py), `osv-scanner -r .` (all).
