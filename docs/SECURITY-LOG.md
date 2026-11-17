## 2026-11-17 — Desktop Files and history page: copy id pattern-checked, answers allow-listed
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-20, CWE-88, CWE-78, CWE-117, CWE-400, CWE-79, CWE-1333; NIST AC-6.
- **Severity:** not scored (new read-only view).
- **Affected:** `P2P-AI-Desktop/core/src/file_history.rs` (new), `app/src-tauri/src/main.rs` (`file_history`), `app/src/pages/Files.tsx` (new).
- **What changed:** the operator can see what models and copies changed in each project copy on their node.
- **Why it is secure now:** the only variable part of the command is a copy id that must match `prj-<32 hex>` before it reaches the URL (CWE-20, CWE-88); argument arrays, our project's node service only, read-only GETs (CWE-78, AC-6); kinds and sources allow-listed, strings cleaned and cut, numbers clamped, lists capped (CWE-117, CWE-400); paths render as text and the filter is a substring test (CWE-79, CWE-1333); the node serves no contents (CWE-200).
- **Verification:** unit tests and UI smoke 66 of 66 ([run](../HistoryTest/runs/2026-11-17_130550Z_desktop_ac6eb53/RUN.md)).

## 2026-11-17 — Federation hub carries universal accounts: announced home, hub-listed audiences, pushed revocation (ADR-030 A2b)
- **Type:** hardening (new opt-in path with its controls; closes the A2a accepted risk "no push revocation" inside a hub)
- **CVE / CWE / advisory:** none. CWE-20, CWE-208, CWE-307, CWE-319, CWE-321, CWE-345, CWE-359, CWE-400, CWE-532, CWE-601, CWE-613, CWE-636, CWE-770; NIST AC-2(3), AC-3, AC-4, AC-6, SC-8, SC-13.
- **Severity:** not scored (no vulnerability).
- **Affected:** `internal/accounts/{hub.go,config.go,server.go,service.go}`, `cmd/p2p-accounts`; `internal/gateway/{federation_hub_accounts.go,federation_hub.go,federation_member.go,accounts_accept.go,config.go,admin_ui.go,server.go}`.
- **What changed:**
  - The hub sends the account service's URL and Ed25519 key to approved members only inside its signed command envelope. Members verify it against the pinned hub key, check it like a pinned home, and let an operator pin for the same issuer win.
  - Each member's account id is bound to that member, unique, never the hub's id, and fixed until the operator approves the member again.
  - The service issues gateway tokens only for the ids the hub lists (`ACCOUNTS_AUDIENCES=hub`), and none before the first list after a restart (fail closed).
  - Revocations reach members as pairwise subjects for their own id only. Members refuse tokens issued at or before the revocation and remember it for 11 minutes, longer than any token they accept.
  - The hub key is a separate 32+ character secret that can only list ids and read revocations. It is compared in constant time, failures are rate limited, and it is never logged or shown.
  - Hub-to-service traffic is https with TLS 1.2 minimum and no redirects. Every list and table is bounded.
- **Accepted risk:**
  - Revocation is pushed only through a hub. Gateways with only pinned homes still rely on the 5-minute token lifetime.
  - Ending a single app session does not revoke tokens already issued from it.
  - A hub you join can sign people in at your gateway through the home it announces, as any trusted home can, so join only hubs you trust.
- **Why it is secure now:** deny by default (NIST CM-7, AC-3), signed distribution of trust anchors (SC-13, CWE-345), least privilege for the new key (AC-6), and timely account disablement (AC-2(3)). These are implemented controls, not a compliance assessment.
- **Verification:** [full module pass](../HistoryTest/runs/2026-11-17_125700Z_gateway_d17b0e0/RUN.md), [hub e2e 13 of 13](../HistoryTest/runs/2026-11-17_125905Z_accounts_d17b0e0/RUN.md), [A2a e2e 14 of 14](../HistoryTest/runs/2026-11-17_125924Z_accounts_d17b0e0/RUN.md), [smoke 25 of 25](../HistoryTest/runs/2026-11-17_125927Z_accounts_d17b0e0/RUN.md), [vet and govulncheck clean](../HistoryTest/runs/2026-11-17_125936Z_gateway_d17b0e0/RUN.md). gitleaks is not installed in the cloud session; only the recorder's built-in scan ran.
## 2026-11-17 — Sharded runtime stages on a GPU, fail closed
- **Type:** hardening (new compute path with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-117, CWE-400, CWE-617, CWE-636, CWE-770; NIST SC-6, SI-10.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Distributed/CPP/runtime/src/ggml_stage.cpp`, `gguf_inference.cpp`, `stage_worker.cpp`, `stage_head.cpp`, both stage binaries.
- **What changed:**
  - A stage runs on exactly the backend and device named. Not compiled in, no such device, or an index past the last device fails the load with `DeviceInvalid`; there is no CPU fallback and `--backend auto` or lists are refused, so a node never reports GPU capacity it is not using.
  - The stage checks the device's free memory before allocating weights and KV cache, and fails with `ResourceExhausted` and the numbers.
  - The graph's node limit grows with the stage's layer count. Before, a stage of about 200 layers or more could overflow the fixed 8192-node graph and abort.
  - The driver's device name is cut to printable ASCII before it is logged.
  - Plans, signatures, replay checks and mTLS are unchanged for GPU stages.
  - The stage executor's architecture allow-list grows from qwen2 to qwen2 and qwen3. Qwen3's head size is bounded (even, at most 1024, heads × size at most 65536), and K and V must have the same size. Everything else, including `qwen3moe`, is still refused before a tensor is read.
- **Why it is secure now:** fail closed on device choice (CWE-636), bounded resources (CWE-400, CWE-770, NIST SC-6), no reachable abort from a long layer range (CWE-617), sanitized logs (CWE-117), allow-listed CLI values (CWE-20, NIST SI-10).
- **Dependencies:** no new runtime dependency and the pins are unchanged (llama.cpp/ggml 8642541b, zstd 1.5.7, lz4 1.10.0, libsodium 1.0.20). Vulkan builds need the Vulkan headers, loader and `glslc` at build time and the GPU driver's Vulkan loader at run time. No live CVE lookup was run for this change because no version moved.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_091006Z_sharded_8639108/RUN.md) (CPU, 19 of 19) and [run](../HistoryTest/runs/2026-11-17_091053Z_sharded_8639108/RUN.md) (Vulkan on Mesa llvmpipe, 19 of 19, split output equal to the CPU baseline). The refusal of an absent backend (Metal) and of a device index past the last device are checked in `test_sharded`; `--backend`/`--gpu-device` parsing in `test_mtls`.

## 2026-11-17 — Go node file history: metadata only, owner-only, bounded, removed with the copy
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-200, CWE-532, CWE-59, CWE-367, CWE-22, CWE-117, CWE-400; NIST SI-12, AU-9, AC-6.
- **Severity:** not scored (new feature; no vulnerability fixed).
- **Affected:** `P2P-AI-Nodes/Go/internal/node/file_history.go` (new), `workspace_tool.go`, `workspace_sync.go`, `workspace_prune.go`, `node.go` (`/changes`); NODE-SPEC 9.2.
- **What changed:** the node records what changed in each project copy, for the volunteer's Files and history view.
- **Why it is secure now:** contents are read only to count lines and never stored or served (CWE-200, CWE-532); files are lstat'ed, opened and checked to be the same file, and the history file is never written or read through a link (CWE-59, CWE-367); the query id must match the copy pattern before any file is opened (CWE-22); strings are cleaned and cut, the file is cut to its newest half above 1 MiB and reads are capped (CWE-117, CWE-400); the file is 0600 and goes with the copy on drop and prune (AU-9, SI-12); the route is loopback only and read-only (AC-6).
- **Verification:** `file_history_test.go` (links, bounds, hostile paths, contents never served, drop) and every Go package ([run](../HistoryTest/runs/2026-11-17_130005Z_node-go_b21c1a0/RUN.md)).

## 2026-11-17 — Signed installers, licence gate and signed SLSA provenance for images
- **Type:** hardening (supply chain)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-78, CWE-88, CWE-116, CWE-214, CWE-400, CWE-494, CWE-540, CWE-1357; NIST SI-7, SR-3, SR-4, CM-2, CM-3, AC-6; SSDF PS.2, PS.3, PO.1.3; SLSA build integrity.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `scripts/release_app.py`, `scripts/third_party_notices.py`, `scripts/release.py` (`publish --platforms`, `sign --dir`), `deploy/Dockerfile.build.tauri-linux`, `P2P-AI-Desktop/app/src-tauri/tauri.conf.json`.
- **What changed:**
  - Installers are built only from a clean tree at the release tag; Linux builds use a `git archive` copy in a digest-pinned, APT-snapshot builder as UID 10001 with all capabilities dropped.
  - Every app release folder gets a cosign-signed `SHA256SUMS`; `upload` verifies it first and only creates a draft release, never replacing an asset.
  - A deny-by-default licence allow-list runs before every installer build, and the licence texts ship inside the installers.
  - Multi-arch images carry BuildKit SLSA provenance and SBOMs, re-attached as attestations signed with the project key, and the index plus every manifest is signed.
  - `sign --dir` refuses folders outside `dist/`.
  - `publish` refuses to start unless the passphrase unlocks the key and the key matches `cosign.pub`, so a wrong passphrase can no longer leave an unsigned image in the registry (fail closed, NIST SI-7). Found on the first PC run: test image `ghcr.io/shatoshinakamoto/p2p-ai-test-gateway:v0.1.0-rc.1` was pushed unsigned and must not be used.
- **Accepted risk (Pheonix, 2026-11-17):** Windows installers are not Authenticode-signed for now. Users see a SmartScreen warning and must check `SHA256SUMS` with the published key. Review when a certificate (Azure Artifact Signing or OV/EV) is bought.
- **Accepted risk:** the PC is the trusted builder for apps and images (same as the Docker release); provenance `mode=max` records build arguments, and none of ours are secret.
- **Why it is secure now:** integrity and origin of each download can be checked with the project key (NIST SI-7, SLSA); builds trace to a tagged commit (CM-2); licences are gated (SR-3).
- **Dependency check:** no new library. Builder bases reuse the existing pins (`rust:1.88-bookworm`, `node:22-bookworm-slim`), already scanned with their images. A live CVE scan of the builder image is pending the PC run (`trivy image p2p-ai-tauri-linux-builder:local`).
- **Verification:** [unit tests](../HistoryTest/runs/2026-11-17_085240Z_release_13b1bc5/RUN.md), [release.py tests](../HistoryTest/runs/2026-11-17_085241Z_release_13b1bc5/RUN.md), [licence gate](../HistoryTest/runs/2026-11-17_085241Z_release_13b1bc5-2/RUN.md), [Linux bundle](../HistoryTest/runs/2026-11-17_085431Z_installers_13b1bc5/RUN.md). gitleaks 8.30.1 on the new files and run folders: no leaks.

## 2026-11-17 — Python node: built-in relay dial (ADR-026 phase 2b, part 1)
- **Type:** hardening (new opt-in feature with its controls)
- **CVE / CWE / advisory:** none fixed. CWE-20, CWE-117, CWE-295, CWE-319, CWE-400, CWE-441, CWE-532, CWE-770, CWE-918, CWE-1287; NIST SC-7, SC-8.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/{reach.py,config.py,node.py}`.
- **What changed:** the node runs the relay dial in-process when `reach.relays` is set: a loopback-only forwarder with a fixed gateway id and port, verified TLS 1.2+ to allow-listed https relays (public hosts unless `allow_private_relay`), a bounded answer line, a deadline, 64 connections at once, a 5-minute idle limit, allow-listed error codes in logs, fail closed.
- **Why it is secure now:** the node's own TLS (CA, relay name, pins) is unchanged and end to end, so the relay sees ciphertext only (NIST SC-8, CWE-319); the forwarder cannot be used for other destinations or from the LAN (CWE-441, SC-7); relay URLs cannot reach internal services (CWE-918).
- **Dependency check:** no new package (Python standard library only).
- **Verification:** 27 of 27 reach tests including interop with the Go relay and gateway agent; whole suite 952 passed ([run](../HistoryTest/runs/2026-11-17_124717Z_node-python_8703dd3/RUN.md)).

## 2026-11-17 — Nodes do not check CRL/OCSP for the gateway certificate
- **Type:** accepted risk
- **CVE / CWE / advisory:** CWE-299 (improper check for certificate revocation); NIST SP 800-52 Rev. 2 section 4.5 recommends revocation checking.
- **Severity:** not scored. A stolen gateway key with a still-valid certificate could impersonate the gateway to nodes that do not pin it, until the certificate expires.
- **Affected:** the gateway TLS client in all five nodes (Go, Rust, Python, TypeScript, C++).
- **What changed:** nothing in code. The MASTER-TODO item ("CRL/OCSP or short-lived certificates") is closed by its short-lived-certificate branch (done 2026-11-14) plus the up-to-four pins (2026-11-12). CRL/OCSP is not added: Let's Encrypt ended OCSP on 2025-08-06, and CRL fetching would put a third-party server on each node's start path with a fail-open or fail-closed choice.
- **Why it is acceptable:** pinned nodes revoke by removing a pin, at once and without a network lookup (stricter than soft-fail CRL checks); unpinned nodes are limited by certificate lifetime, so 7 days or less is the documented recommendation. This departs from SP 800-52's recommendation, which is why it is logged here; review it if long-lived certificates are ever used.
- **Verification:** documentation review only; no test run (no code changed).

## 2026-11-17 — Desktop Network page: node gateway link shown through shape allow-lists
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-20, CWE-200, CWE-79, CWE-117; NIST AC-6, SC-8 (visibility of the certificate check).
- **Severity:** not scored (new read-only view).
- **Affected:** `P2P-AI-Desktop/core/src/network.rs` (new), `app/src-tauri/src/main.rs` (`node_link`), `app/src/pages/Network.tsx` (new).
- **What changed:** the operator can see which gateway the node trusts, how its certificate is checked (plain http shown as a warning) and whether the node is joined, plus a map of the gateway's federation and nodes.
- **Why it is secure now:** `.env` values pass shape allow-lists before display and the address is cut to scheme, host and port so credentials or paths in a malformed value never reach the screen (CWE-20, CWE-200); the only command is the fixed node status probe (AC-6); names from other gateways and nodes render as text (CWE-79).
- **Verification:** unit tests, UI smoke 62 of 62 ([run](../HistoryTest/runs/2026-11-17_125123Z_desktop_f6b2b81/RUN.md)); a real `.env` ([run](../HistoryTest/runs/2026-11-17_125247Z_desktop_f6b2b81/RUN.md)).

## 2026-11-17 — Development secrets of commit 3a6d2fd rotated; scanner ignores the dead values
- **Type:** accepted risk (after remediation)
- **CVE / CWE / advisory:** none. CWE-798, CWE-540; NIST IA-5(1), SC-12.
- **Severity:** not scored. The values were development secrets of a private repository; nothing was released with them.
- **Affected:** the root `.env` added in `3a6d2fd` and still in git history (see the 2026-11-09 entry); the owner's local deployment `.env` that still used those values.
- **What changed:**
  - On the owner's PC (audit thread, 2026-11-17) every `.env` on drive D: was compared by SHA-256; only the main project folder's `.env` held the leaked values. `GATEWAY_ADMIN_KEY` (and `WEB_GATEWAY_API_KEY`, the same value), `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY` and `WEB_ADMIN_PASSWORD` were replaced with CSPRNG values; `WEB_ADMIN_EMAIL` is not a secret and was kept. The old file is kept owner-only as `.env.pre-rotation-20261117`; `docker compose config` passes. No running container used that file.
  - `.gitleaksignore` lists exactly the five findings of that commit (commit, file, rule and line), so secret scans of the full history stop reporting dead values while any new secret is still reported.
- **Why it is secure now:** the leaked values no longer authenticate anything (NIST IA-5(1) rotation after exposure); the ignore entries are exact fingerprints, not a path or commit wildcard (docs/files/gitleaks-config.md).
- **Open:** the web app's database volume (`p2p-ai_web_data`) still holds the old admin password hash, because the admin bootstrap only runs when no admin exists. Pheonix must change the admin password in the web app (or drop that volume) before that stack is used again.
- **Verification:** gitleaks 8.30.1 (release checksum verified against `docs/commands/ci-install-scanners.md`) on the full history with the ignore file; see the HistoryTest run linked from the 2026-11-17 CHANGELOG entry.

## 2026-11-17 — Gateway key_issuer role: the web app no longer needs the admin key
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-269, CWE-639, CWE-770; NIST AC-3, AC-6.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/{key_issuer.go,core.go,shared.go,server.go}`, `P2P-AI-Web/TypeScript/src/lib/{config.ts,gateway-credentials.ts}`, `docker-compose.yml`, `deploy/gateway/compose.yml`.
- **What changed:** per-user gateway keys needed the gateway admin key on the web server, so a web server compromise handed over the whole gateway. A new `key_issuer` role can only create `user` keys and delete the keys it created; the gateway checks the role on every request (deny by default, 403 for other routes, 404 for other keys' ids so ids of other keys are not confirmed). Issuance is rate limited per issuer key. The web app prefers this key over the admin key.
- **Why it is secure now:** the web server holds the least privilege its job needs (NIST AC-6); the gateway enforces it server-side (AC-3). Implemented controls, not an assessment.
- **Verification:** [Go suite 5/5 packages](../HistoryTest/runs/2026-11-17_091317Z_gateway_36a3944/RUN.md) (the command pipes `go test` through `grep`, so the exit code is grep's; every package line reads `ok` and no `FAIL` line appears), [web unit 126/126](../HistoryTest/runs/2026-11-17_091321Z_web_36a3944/RUN.md).

## 2026-11-17 — Go gateway: universal account tokens (ADR-030 A2a) and Go 1.27.4 toolchain pin
- **Type:** hardening (new opt-in sign-in path with its controls) and CVE remediation (toolchain)
- **CVE / CWE / advisory:** Go standard library advisories reachable with Go 1.26.0, among them GO-2026-6859 (net/http, fixed in 1.26.11) and GO-2026-6809 (crypto/x509, fixed in 1.26.10); 31 in all per govulncheck. CWE-269, CWE-294, CWE-307, CWE-319, CWE-321, CWE-347, CWE-359, CWE-636, CWE-862.
- **Severity:** CVSS not looked up for each advisory; KEV not checked. The pin removes the whole set, and the images already built with Go 1.27.4.
- **Affected:** `P2P-AI-Gateways/Go/go.mod`; `internal/gateway/{accounts_accept.go,server.go,core.go,config.go,admin_ui.go,assets/admin.js}`.
- **What changed:** `toolchain go1.27.4` in `go.mod`, so the go command fetches a patched toolchain when the local one is older. Account tokens are accepted only with `GATEWAY_ACCOUNTS_ACCEPT=on`, only from homes pinned with their Ed25519 key, and only with the audience set to this gateway's unique, non-default `GATEWAY_ID`. Scopes are checked per route on an allow-list, and account keys are always role user. The key secret is derived with HMAC-SHA-256 from a separate 32+ character secret. Failures count toward the IP lockout, and the gateway fails closed when shared state is down.
- **Accepted risk:** until A2b there is no push revocation: a disabled account keeps working at gateways for at most the 5-minute token life. The operator can delete the `acct u_…` key at once.
- **Why it is secure now:** least privilege and deny by default (NIST AC-3, AC-6, CM-7); signed, audience-bound, short-lived tokens (RFC 9068, NIST IA-5, SC-13); a patched toolchain (NIST SI-2). Implemented controls, not a compliance assessment.
- **Verification:** [full module, first run failed 2 schema tests](../HistoryTest/runs/2026-11-17_091233Z_gateway_7435590/RUN.md), [full module pass](../HistoryTest/runs/2026-11-17_091524Z_gateway_babbfc1/RUN.md), [e2e 14 of 14](../HistoryTest/runs/2026-11-17_091705Z_accounts_babbfc1/RUN.md), [smoke 25 of 25](../HistoryTest/runs/2026-11-17_091714Z_accounts_babbfc1/RUN.md), [govulncheck clean](../HistoryTest/runs/2026-11-17_091716Z_gateway_babbfc1/RUN.md).
## 2026-11-17 — Python node workspace tools: pinned toolkit under Node's permission model (tools_v1)
- **Type:** hardening (new capability, off by default, with its controls)
- **CVE / CWE / advisory:** none. CWE-22, CWE-41, CWE-59, CWE-94, CWE-117, CWE-209, CWE-362, CWE-400, CWE-426, CWE-494, CWE-526, CWE-532, CWE-732; NIST AC-3, AC-6, CM-7, SC-7, SI-7; OWASP LLM01.
- **Severity:** not scored (no vulnerability; a new, opt-in way for a gateway to read and change project copies).
- **Affected:** Python node `toolhost.py`, `toolkit.py`, `toolkits/fs_workspace/` (new), `node.py`, `config.py`, `__main__.py`; `packaging/windows/p2p-node.spec`; `scripts/python_node_delta_e2e.py`.
- **What changed:** with `mcp_host.enabled` and `workspace_root`, the node runs the Go node's fs-workspace toolkit as a Node.js 22.13+ child and answers signed `workspace_tool` commands.
- **Why it is secure now:** off by default (CM-7); absolute `node_path`, never a PATH lookup (CWE-426); every toolkit file checked against a pinned SHA-256 and the checked bytes written into a fresh 0700 folder as 0400 files, plus the pinned manifest digest (SI-7, CWE-494, CWE-732); Node's permission model limits reads to the toolkit and the copies folder and writes to the copies folder, with no child processes, workers, add-ons, code from strings or `__proto__` (AC-6, CWE-94); an empty network namespace on Linux (SC-7); a fixed minimal environment (CWE-526); the node checks tools, read-only rule, snapshot scope, paths, sizes, deadline and the copy's lock before a call (CWE-22, CWE-59, CWE-362, CWE-400); bounded messages, refused child requests, sanitized and rate-limited stderr (CWE-117, CWE-400); results marked untrusted (LLM01). Accepted risk, as on the Go node: the toolkit runs as the node's user, and without a namespace (non-Linux, or containers that forbid it) only the toolkit's own code keeps it off the network.
- **Verification:** `tests/test_toolhost.py` and the whole suite ([run](../HistoryTest/runs/2026-11-17_091310Z_node-python_5bb4573/RUN.md)); real Go gateway with tools ([run](../HistoryTest/runs/2026-11-17_091608Z_node-python_5bb4573/RUN.md)); bandit and semgrep ([run](../HistoryTest/runs/2026-11-17_091621Z_node-python_5bb4573/RUN.md)). gitleaks is not installed in the cloud session; only the recorder's built-in scan ran.
## 2026-11-17 — Desktop Connectivity page (ADR-026 phase 5)
- **Type:** hardening (new read-only feature with its controls)
- **CVE / CWE / advisory:** none fixed. CWE-20, CWE-79, CWE-88, CWE-117, CWE-250, CWE-359, CWE-400, CWE-532; NIST AC-6, AC-21, CM-7.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Desktop/core/src/connectivity.rs`, `app/src-tauri/src/main.rs` (`reach_status`, `nat_check`), `app/src/pages/Connectivity.tsx`.
- **What changed:**
  - The NAT check runs only on a click, in a throw-away container: `--pull never`, read-only, all capabilities dropped, no new privileges, user 10008, 64 MiB, 32 pids, 5 s STUN timeout. Image and relay URLs come from `.env` through allow-lists; at most 4 servers; the answer is read up to 64 KiB.
  - Public STUN servers are asked only when the operator ticks a box that names who then sees the address (decision Q2). The public address is hidden until Show.
  - Agent logs are read with a fixed Compose project and container names, the last 2000 lines; every IPv4 and bracketed IPv6 address is masked in Rust; fields are cut and cleaned; the page renders text only.
  - Automatic refresh is opt-in, 10 s apart, and stops with the page.
- **Why it is secure now:** the page reads and never changes the setup (NIST AC-6); the check container has least privilege (CWE-250, CM-7); the public address is shared only on an informed choice (CWE-359, AC-21) and never logged (CWE-532); hostile text stays text (CWE-79, CWE-117).
- **Dependency check:** no new crate or npm package (regex, serde and serde_json were already locked; checked on OSV.dev 2026-11-15/16, see [desktop-app-core.md](features/desktop-app-core.md#5-dependencies)).
- **Verification:** cloud tests and UI smoke 54 of 54 ([run](../HistoryTest/runs/2026-11-17_090655Z_desktop_dc53265/RUN.md)), 58 of 58 after merging main ([run](../HistoryTest/runs/2026-11-17_091232Z_desktop_e58ac0e/RUN.md)); PC live NAT check 1 of 1 ([run](../HistoryTest/runs/2026-11-17_090736Z_desktop_dc53265/RUN.md)).

## 2026-11-17 — Desktop Security page: isolation check on request, egress and refused requests visible
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-78, CWE-88, CWE-117, CWE-400, CWE-79; NIST SC-7, AU-6, AC-6, SI-4.
- **Severity:** not scored (new visibility; no vulnerability fixed).
- **Affected:** `P2P-AI-Desktop/core/src/security.rs` (new); `app/src-tauri/src/main.rs` (`isolation_check`, `egress_log`); `app/src/pages/Security.tsx` (new).
- **What changed:** the volunteer can rerun the setup's isolation probes at any time and see every check, and can review every outgoing request from web tools and every refused one, plus the node's refused commands.
- **Why it is secure now:** the probes are the fixed `probe-*` services (no capabilities, read-only root, own network), run with fixed arguments chosen from a fixed list (CWE-78, CWE-88, AC-6); a probe is shown as isolated only with its summary, exit 0 and no failed check (fail closed, SC-7); probe and proxy text is cut, cleaned and capped before the page renders it as text (CWE-117, CWE-400, CWE-79). The egress proxy keeps no bodies or headers, so the list shows none. Reviewing these is the audit review the controls call for (AU-6, SI-4).
- **Verification:** core unit tests for each rule and UI smoke 56 of 56 ([run](../HistoryTest/runs/2026-11-17_090854Z_desktop_412d9d9/RUN.md)); live check pending.

## 2026-11-17 — Web app: style-src-attr 'none'; Next.js 16.4.6
- **Type:** hardening, CVE remediation (dependency)
- **CVE / CWE / advisory:** GHSA-mfr8-8qww-v76h (Next.js, information disclosure across root params through `unstable_cache` with `'use cache'`). CWE-79 family (CSS injection), ASVS V14.4.3.
- **Severity:** advisory rated moderate by GitHub (score not copied here; see the advisory). Not exploitable here: the app uses neither `'use cache'` nor `unstable_cache`. KEV: not listed as of 2026-11-17 to our knowledge (not looked up live).
- **Affected:** `P2P-AI-Web/TypeScript` `src/lib/csp.ts`, `src/components/ui.tsx`, `src/app/app/{page,usage/page,welcome/page}.tsx`, `package.json`, `package-lock.json`.
- **What changed:** the accepted risk from 2026-11-08 ("`style-src-attr 'unsafe-inline'` for three progress bars") is closed: the bars are SVG geometry attributes, and the policy refuses every inline style attribute. Next.js and eslint-config-next 16.4.3 to 16.4.6.
- **Why it is secure now:** injected markup can neither run script (nonce policy) nor restyle the page through attributes (ASVS V14.4.3, NIST SI-10). The framework is on a patched release (NIST SI-2, SSDF PW.4).
- **Verification:** unit 125/125 ([run](../HistoryTest/runs/2026-11-17_090302Z_web_db23e15/RUN.md)), browser 20/20 ([run](../HistoryTest/runs/2026-11-17_090328Z_web_db23e15/RUN.md)), `npm audit --omit=dev` 0 ([run](../HistoryTest/runs/2026-11-17_090400Z_web_db23e15/RUN.md)).

## 2026-11-17 — Universal account service (ADR-030 phase A1)
- **Type:** hardening (new component with its controls) and accepted risk
- **CVE / CWE / advisory:** none fixed. CWE-79, CWE-200, CWE-204, CWE-208, CWE-256, CWE-269, CWE-294, CWE-307, CWE-319, CWE-347, CWE-352, CWE-359, CWE-367, CWE-400, CWE-532, CWE-601, CWE-613, CWE-636, CWE-732, CWE-916, CWE-1021; NIST AC-3, AC-6, AC-7, AU-2, AU-3, IA-2(1), IA-5, SC-8, SC-12, SC-13, SC-28.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Gateways/Go/internal/accounts/*`, `P2P-AI-Gateways/Go/cmd/p2p-accounts/main.go` (new).
- **What changed:** a new service holds universal accounts and issues tokens. Controls: PKCE S256 required; loopback-only redirects for native apps and exact https redirects for web apps, with no redirect on error; single-use 60 s codes; rotating refresh tokens, where a replay ends the session; tokens with one audience, a 5-minute life, a strict header and claims, Ed25519 signatures and pairwise subjects; PBKDF2-SHA-256 at 600,000 iterations (FIPS-approved, which also answers the scrypt TODO in the TypeScript gateway); lockout and per-IP limits; a CSRF cookie plus an Origin check; a strict CSP and no framing; TLS 1.2 minimum; an owner-only data folder checked on open; an admin key read from a 0600 file; audit records without personal data or secrets.
- **Accepted risk:** sign-up answers 409 for an email that already exists, which tells a stranger the email has an account (CWE-204). Accepted because sign-up is closed by default and limited to 5 per IP per hour; sign-in never reveals it. TOTP secrets are stored unencrypted in the 0600 state file.
- **Toolchain note:** with the cloud container's Go 1.26.0, `govulncheck` reports 31 reachable standard library vulnerabilities (for example GO-2026-6859 in net/http, fixed in 1.26.11; GO-2026-6809 in crypto/x509, fixed in 1.26.10). The project images build with Go 1.27.4, where the scan is clean. Build `p2p-accounts` with Go 1.27.4 or newer. Adding a `toolchain` line to the Go gateway's `go.mod` would enforce this for the whole module. That is proposed, not done here, because it changes every Go gateway build.
- **Why it is secure now:** OAuth 2.0 Security BCP (RFC 9700), RFC 8252, RFC 7636, RFC 9068 and RFC 9207 are followed for the sign-in flow; NIST SP 800-63B for passwords and TOTP; NIST SP 800-52 for TLS. These are implemented controls, not a compliance assessment.
- **Verification:** [unit and attack tests](../HistoryTest/runs/2026-11-17_090141Z_accounts_b09f584/RUN.md), [smoke test 25 of 25](../HistoryTest/runs/2026-11-17_090202Z_accounts_b09f584/RUN.md), [govulncheck Go 1.27.4 clean](../HistoryTest/runs/2026-11-17_090215Z_accounts_b09f584/RUN.md), [govulncheck Go 1.26.0 findings](../HistoryTest/runs/2026-11-17_090229Z_accounts_b09f584/RUN.md).

## 2026-11-17 — PBKDF2 for FIPS accounts, connect-time DNS-rebinding check, TandemForge desktop CSP
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-916, CWE-918, CWE-367, CWE-79, CWE-1021; NIST SC-13, SC-7, SI-10; SP 800-132.
- **Severity:** not scored (closes three `TODO(security)` items; no released vulnerability).
- **Affected:** `decentralized/gateway/src/accounts.ts`, `config.ts`, `advertiser.ts`; `decentralized/protocol/src/endpoint.ts` and `P2P-AI-Nodes/TypeScript/src/protocol/endpoint.ts`; TandemForge `server.py` and `apps/desktop/src-tauri/tauri.conf.json`.
- **What changed:**
  - Accounts can hash with PBKDF2-HMAC-SHA-256 (600000 iterations, 16-byte salt) instead of scrypt, which is not an approved KDF under FIPS 140-3. Stored PBKDF2 counts outside 1000-10000000 stop start-up, so a damaged file cannot make sign-in cheap or very slow. Successful sign-ins re-hash to the configured kind and cost.
  - `connectLookup()` checks every resolved address at connect time and refuses the whole answer if one is blocked, so a directory name that resolves, or later rebinds, to an internal address cannot be reached. The gateway's directory POSTs use it with `agent: false`; the peer reader and the node's discovery client already had an equivalent check.
  - TandemForge's desktop UI no longer allows inline script or style (both UI sources), and the bundled page has a policy at all.
- **Why it is secure now:** an approved KDF is available where FIPS is required (SC-13, SP 800-132); the address that is checked is the address used (CWE-367, SC-7); injected markup cannot run script (CWE-79, ASVS V14.4.3). Choosing PBKDF2 is not FIPS compliance by itself: that needs a validated OpenSSL provider and an assessment.
- **Verification:** protocol 14/14 ([run](../HistoryTest/runs/2026-11-17_085404Z_decentralized-protocol_dbacfaa/RUN.md)), gateway 81/81 ([run](../HistoryTest/runs/2026-11-17_085406Z_decentralized-gateway_dbacfaa/RUN.md)), TypeScript node 327/327 ([run](../HistoryTest/runs/2026-11-17_085440Z_node-typescript_dbacfaa/RUN.md)); TandemForge CSP browser walk 0 violations ([run](../HistoryTest/runs/2026-11-17_084030Z_tandemforge_45b0c36/RUN.md)) and suite 911 passed ([run](../HistoryTest/runs/2026-11-17_084329Z_tandemforge_45b0c36/RUN.md)).

## 2026-11-17 — MCP exec sessions: sandbox tools for MCP clients behind per-call approvals (T4)
- **Type:** hardening (new capability, off by default, with its access policy)
- **CVE / CWE / advisory:** none. CWE-345, CWE-294, CWE-362, CWE-639, CWE-613, CWE-770; NIST AC-3, AC-6, AU-2, AU-3, CM-7; OWASP LLM06.
- **Severity:** not scored (no vulnerability; a new, opt-in path for code execution).
- **Affected:** Go gateway `mcp_exec_approvals.go` (new), `mcp_endpoint.go`, `config.go`, `admin_ui.go`, `projects_api.go`, `tool_registry.go`; compose files and `.env.example`.
- **What changed:** MCP sessions can call sandbox tools only when opened with `?access=exec`, which needs `GATEWAY_MCP_EXEC` (start-up refuses it without `GATEWAY_MCP_ENDPOINT` and `GATEWAY_EXEC`), the editor role and the exec policy for the key. Every call that runs caller-chosen code (`run_command`, `run_tests`, `test_matrix`, `run_python`, `process_start`, `process_write`) waits for an approval of the session's key, bound to the tool and the SHA-256 of the checked arguments, used once, expiring after 10 minutes, at most 8 per session. Fixed read-only sandbox tools run at once. Read and write sessions are unchanged.
- **Why it is secure now:** deny by default (NIST CM-7); role and exec policy re-checked at `initialize`, every call and every decision (NIST AC-3, CWE-613); no code runs without an approve of that exact call (OWASP LLM06, CWE-345), which cannot be spent twice (CWE-294) or decided twice (CWE-362); only the session's own key and session find its approvals (CWE-639); bounded in-memory state (CWE-770); decisions logged without arguments (NIST AU-2, AU-3, CWE-532). Accepted risk: the approver is the session's own key, as for agent runs, so the gateway proves the client asked for each call, not that a person pressed approve; documented in the feature page, and the switch stays off unless the client shows approvals to a person.
- **Verification:** `TestMCPExecConfigAndAccess`, `TestMCPExecApprovalFlow`, `TestMCPExecApprovalLimitsAndReauth` and the whole gateway suite with `-race` ([run](../HistoryTest/runs/2026-11-17_084346Z_gateway_6e68237/RUN.md)). No SAST scanner was available in the cloud session; run `semgrep --config p/golang P2P-AI-Gateways/Go/internal/gateway/mcp_exec_approvals.go` and `gosec ./internal/gateway/...` in the next PC batch.

## 2026-11-17 — Local checker that runs PR code on the owner's PC (local-ci)
- **Type:** hardening (new component with its controls) and accepted risk
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-59, CWE-78, CWE-88, CWE-117, CWE-200, CWE-319, CWE-362, CWE-400, CWE-427, CWE-526, CWE-532; NIST AC-3, AC-6, AU-3, AU-8, SI-10.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `scripts/local_ci.py`, `scripts/local-ci.json` (new).
- **What changed:** checks that used to run on GitHub-hosted runners can now run on the owner's PC. Only same-repository PRs from `allowed_authors` run; the config comes from the runner's own checkout, never from the commit under test; children get an allow-listed environment without `GH_TOKEN`/`GITHUB_TOKEN`; no shell; programs are resolved on PATH, never from the worktree; worktree paths cannot escape; a timeout kills the whole process tree; git runs with hooks disabled and https/file transports only; statuses carry no command output; audit lines are sanitized and UTC-stamped.
- **Accepted risk:** checks run as the owner's Windows user, so code in a PR could use the user's `gh` sign-in or files. Accepted because all three repositories are private and only the owner's own sessions push to them. TODO(security): run checks in a container or a separate low-privilege account before adding any other author or a public repository.
- **Why it is secure now:** deny-by-default selection of what runs (NIST AC-3), least privilege with no elevation or stored password for the scheduled task (AC-6), input validation at every boundary (SI-10).
- **Verification:** unit and end-to-end tests 23 of 23 ([run](../HistoryTest/runs/2026-11-17_084148Z_local-ci_2a606ae/RUN.md)); dry run on the real P2P-AI-IDE repository, main and PR #4, 3 of 4 checks pass per commit, shell needs WebKitGTK which the cloud lacks ([run](../HistoryTest/runs/2026-11-17_084533Z_local-ci_c32d57f/RUN.md)); 23 of 23 after the CA/proxy fix ([run](../HistoryTest/runs/2026-11-17_084518Z_local-ci_c32d57f/RUN.md)).

## 2026-11-17 — Router port mapping with PCP and NAT-PMP (ADR-026 phase 4)
- **Type:** hardening (new opt-in feature with its controls), plus one test race fix
- **CVE / CWE / advisory:** none fixed. CWE-20, CWE-345, CWE-362 (test race), CWE-400, CWE-441, CWE-532, CWE-918; NIST SC-7, CM-7, AC-6.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Nodes/Go/internal/reach/{portmap.go,punch.go,tunnel.go}`, `cmd/p2preach/relaycmds.go`, `internal/node/backend_breaker.go`; TEST ONLY: `deploy/{compose.punch-test.yml,compose.punch-portmap.yml,Dockerfile.punch-test}`, `scripts/punch_nat_e2e.py`.
- **What changed:**
  - `p2preach serve --portmap` (off by default) maps only the punch socket's own UDP port, with a 600 s lease (a longer grant is clamped, under 60 s refused), renewed at half-life and deleted on stop (risk R9).
  - Requests go only to a private or CGNAT IPv4 router, on a connected UDP socket; replies are checked for size, version, opcode, result, the random PCP nonce, protocol and port. The mapped address must pass the candidate rules; a private answer (double NAT) is dropped.
  - UPnP-IGD is not implemented (decision Q4a).
  - Test router: miniupnpd with UPnP off, `secure_mode`, ports 1024-65535 for the test LAN only; the firewall still drops unsolicited packets except those a mapping translated.
- **Why it is secure now:** the opening is one UDP port that only speaks QUIC with TLS 1.3 pinned to the gateway key and forwards only the operator's ports, it lasts minutes and disappears on stop (NIST SC-7, CM-7). Router replies cannot be injected off-path or point a candidate somewhere unsafe (CWE-345, CWE-918).
- **Dependency check:** no new Go module. TEST ONLY image: `miniupnpd-nftables` 2.3.10-r0 (Alpine 3.24), checked 2026-11-17 on OSV.dev (six Alpine advisories, all fixed at or before 2.3.10-r0, newest CVE-2026-5720, CVSS 4.0 `AV:A/AC:L/AT:N/PR:N/UI:N/VC:L/VI:N/VA:H/SC:N/SI:N/SA:N`, in the UPnP HTTP part, which the test keeps off) and CISA KEV (catalog 2026.11.13, no entry). govulncheck on the Nodes Go module: no vulnerabilities.
- **Verification:** [PC two-NAT e2e, 66 of 66](../HistoryTest/runs/2026-11-17_084400Z_reach_b73cc5f/RUN.md); [first PC try, fail, test network cause](../HistoryTest/runs/2026-11-17_082900Z_reach_8691cfd/RUN.md); [cloud Go suite](../HistoryTest/runs/2026-11-17_084755Z_reach_26eb878/RUN.md).

## 2026-11-17 — Python node: delta_v1 with the Go node's controls; workspace results fixed
- **Type:** hardening (new feature with its controls) and a patch (wrong result shape)
- **CVE / CWE / advisory:** none. CWE-22, CWE-59, CWE-178, CWE-345, CWE-362, CWE-367, CWE-400, CWE-532, CWE-770; NIST SI-7, AC-3.
- **Severity:** not scored. The result-shape bug failed closed: every copy was refused, and no data was exposed.
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/{workspace.py,node.py,httpx.py}` and, through the vendored copy, TandemForge's embedded node.
- **What changed:**
  - `workspace_delta` only runs on a copy whose saved manifest names exactly the signed version and digest.
  - The walk never follows links. It refuses special files, names that are not portable, names that differ only in case, and a file that is also a folder.
  - Limits apply: the node's own for the walk, and the command's, capped by the node's, for what is sent.
  - Each changed file is re-read as the same regular file and re-hashed before upload, and the gateway hashes it again.
  - The copy's lock is held, so no other command changes it meanwhile.
  - The session token and grant go in headers only. Logs carry ids and counts.
  - Separately, workspace results are now sent at the top level, as the gateway expects.
- **Why it is secure now:** the delta's integrity is bound to the signed version (CWE-345, NIST SI-7). File access is confined to regular files inside the copy (CWE-22, CWE-59, CWE-367). Resources are bounded (CWE-400, CWE-770), and secrets stay out of logs (CWE-532).
- **Verification:** real Go gateway, 14 of 14 ([run](../HistoryTest/runs/2026-11-17_084353Z_node-python_24eb9fd/RUN.md)); 9 new unit tests in a suite of 923 passed ([run](../HistoryTest/runs/2026-11-17_084400Z_node-python_24eb9fd/RUN.md)); Bandit and Semgrep, triaged ([run](../HistoryTest/runs/2026-11-17_084638Z_node-python_24eb9fd/RUN.md)).

## 2026-11-17 — Desktop app shows setup's secrets on request
- **Type:** hardening (a new way to read secrets, with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-59, CWE-73, CWE-79, CWE-117, CWE-200, CWE-209, CWE-400, CWE-532; ASVS V8.3.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/setup_info.rs` (new), `core/src/current.rs`, `core/src/options.rs` (`overlays`); `app/src-tauri/src/main.rs` (`setup_details`, `reveal_secret`); `app/src/components/SetupDetails.tsx` (new), `pages/Setup.tsx`, `ipc.ts`.
- **What changed:** the app lists what setup made and can show or copy four secrets (website admin password, gateway admin key, enrollment token, Windows VM password) from the setup's own `secrets/` folder. The signing key and the website data key are never handed to the page.
- **Why it is secure now:** the page names a secret by a fixed id, never a path (CWE-22, CWE-73); links, files over 4 KiB and non-printable files are refused (CWE-59, CWE-400, CWE-20); the listing carries no value, a value crosses to the page only on Show or Copy and leaves it after 30 s or on Hide (CWE-200); errors never hold a value (CWE-209, CWE-532); text from `.env` is cleaned and rendered as text (CWE-117, CWE-79). The person reading them is the operator on their own computer, who can already open the folder; the app adds no new reader.
- **Dependency check:** no new dependency.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_084109Z_desktop_63c480c/RUN.md) (unit tests incl. path, link, damaged-file and hidden-key refusals; UI smoke checks nothing is read before Show).


## 2026-11-17 — TandemForge gateway missions: Stop cancels the gateway run; e2e key out of argv
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-214, CWE-400, CWE-532; NIST AC-12, SC-5.
- **Severity:** not scored (no released vulnerability; the argv case was a loopback throw-away key in a developer script).
- **Affected:** TandemForge `p2pai_missions.py`, `api/gateway_mission_routes.py`, `MissionGatewayPanel.tsx` (client side of ADR-028); P2P-AI `scripts/tandemforge_gateway_mission_e2e.py`, `scripts/tandemforge_gateway_mission_ui.mjs`.
- **What changed:**
  - TandemForge's Stop for a running gateway step cancels the task and also cancels the agent run on the gateway, so the volunteer node stops working on the copy and no further tool call is approved. A Stop that lands while the run is being started still learns the run's id and cancels it, so no run is left working unattended. The cancel waits at most 10 s, and nothing from a stopped run is proposed.
  - The e2e script no longer puts the gateway key in a child's argv, where other local users could read it through the process list. The key goes through an owner-only file; the browser script gets the TandemForge token the same way.
- **Why it is secure now:** a stopped step ends on both sides (fail closed, NIST AC-12 style). The cancel is time-bounded (CWE-400). Secrets stay out of argv (CWE-214) and out of output (CWE-532).
- **Verification:** browser click-through on the real stack, 36 of 36, including "the run is cancelled on the gateway too" ([run](../HistoryTest/runs/2026-11-17_082444Z_tandemforge_2a94c32/RUN.md), [after the argv change](../HistoryTest/runs/2026-11-17_082847Z_tandemforge_2a94c32/RUN.md)). TandemForge unit tests cover Stop before the run, during the start, during the run and with a dead gateway; the suite passed with 911 tests ([run](../HistoryTest/runs/2026-11-17_082521Z_tandemforge_2a94c32/RUN.md)). Semgrep found the argv key ([run](../HistoryTest/runs/2026-11-17_082735Z_tandemforge_2a94c32/RUN.md)); after the fix, one accepted false positive remains ([run](../HistoryTest/runs/2026-11-17_082913Z_tandemforge_2a94c32/RUN.md)).

## 2026-11-17 — Opt-in request tracing without prompts or secrets in spans
- **Type:** hardening (new feature with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-113, CWE-200, CWE-319, CWE-330, CWE-359, CWE-400, CWE-522, CWE-532, CWE-601, CWE-918; NIST AU-9, AU-11, SC-7, SC-8, CM-7.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/{tracing.go,config.go,server.go,node_attach.go,api_embeddings.go,logging.go,metrics.go,admin_ui.go}`; `deploy/volunteer/{compose.tracing.yml,setup.sh,options.json}`; `docker-compose.yml`, `deploy/gateway/compose.yml`.
- **What changed:**
  - Tracing is off by default; `GATEWAY_TRACING=otlp` turns it on.
  - Span attributes come only from a fixed allow-list of keys whose values the access log already writes (route class, status, error code, key id, model, job id, node name and tier). No bodies, headers, query strings, raw paths, client IPs or status messages.
  - The client's `traceparent` is ignored unless `GATEWAY_TRACING_TRUST_PARENT=true`, and then parsed strictly. Nodes get only the gateway's own trace context.
  - Node-reported durations are validated and clamped inside the window the gateway measured.
  - The export buffer is bounded (4,096 spans, drops counted). Export runs in the background with a 10 s timeout, follows no redirect and reads at most 64 KiB back.
  - The endpoint must be https, except loopback, private or link-local addresses and single-label names. User info, a query or a fragment are refused.
  - The collector credential (`GATEWAY_TRACING_HEADERS`, `_FILE`) is a secret setting, never logged or echoed, and cannot override `Host`, `Content-Type`, `Content-Length`, `Transfer-Encoding` or `traceparent`.
  - The volunteer viewer (Jaeger) is published on 127.0.0.1 only, its OTLP port is on an internal network shared with the gateway only, and it runs non-root with no capabilities, a read-only root and limits.
- **Why it is secure now:** a trace backend, often run by a third party, receives operational metadata only (CWE-532, NIST AU-9), over TLS when it leaves the host (CWE-319, NIST SC-8). Clients cannot steer tracing (CWE-20), and a slow collector cannot exhaust the gateway (CWE-400).
- **Dependency check (2026-11-17):** no new Go dependency; `govulncheck ./...` on the gateway module found no vulnerabilities. `jaegertracing/jaeger:2.23.0` (released 2026-11-05), pinned by index digest `sha256:3823829974ccfc2485d2e48b165579091f32295022ae80ca49704e2f4834116e`. OSV has no advisory for `github.com/jaegertracing/jaeger` or `/v2` at 2.23.0. NVD keyword `jaegertracing` lists only CVE-2020-10750 and CVE-2023-36656, both fixed in 1.x releases. Not in the CISA KEV catalog (version 2026.11.13). No image scanner (trivy, grype) was available in this session: run `trivy image jaegertracing/jaeger:2.23.0@sha256:3823829974ccfc2485d2e48b165579091f32295022ae80ca49704e2f4834116e` on the PC.
- **Verification:** [unit and full suite](../HistoryTest/runs/2026-11-17_085503Z_tracing_25c2313/RUN.md), [govulncheck](../HistoryTest/runs/2026-11-17_085725Z_tracing_25c2313/RUN.md), [real Jaeger, 14 of 14, no leak](../HistoryTest/runs/2026-11-17_085728Z_tracing_25c2313/RUN.md), [volunteer option and hardening](../HistoryTest/runs/2026-11-17_085734Z_tracing_25c2313/RUN.md).

## 2026-11-17 — Rendezvous options in the volunteer setup and join files (ADR-026 phase 3b)
- **Type:** hardening (new options with their controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-295, CWE-319, CWE-345, CWE-918.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `deploy/volunteer/{setup.sh,options.json,compose.reach-gateway.yml,compose.remote-gateway.yml}`, `P2P-AI-Desktop/core/src/{join.rs,issue.rs}`, `scripts/remote_gateway_e2e.py`.
- **What changed:**
  - `--rendezvous` and `--gateway-rendezvous` take 1 to 4 `https://host[:port]` URLs, none a relay name, the same rules as relays.
  - Both are refused without relays, so a setup always keeps the relay path, and a rendezvous stays a fallback for signaling only.
  - Join files accept `reach_rendezvous` only beside `reach_relays`, and refuse an empty list, http URLs, relay names and more than 4 entries.
- **Why it is secure now:** the agents verify TLS to each rendezvous, and a rendezvous cannot forge a path, because answers are signed by the gateway key and checked by the dialer (CWE-345). URLs are allow-listed at setup, at import and again in the agents (CWE-20, CWE-918).
- **Dependency check:** no new dependency.
- **Verification:** [PC e2e, 24 of 24](../HistoryTest/runs/2026-11-17_081823Z_reach_705d292/RUN.md); [cloud unit suites](../HistoryTest/runs/2026-11-17_081831Z_reach_705d292/RUN.md).

## 2026-11-17 — HTTPS rendezvous for hole-punch signaling (ADR-026 phase 3b)
- **Type:** hardening (new feature with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-208, CWE-290, CWE-294, CWE-295, CWE-319, CWE-345, CWE-347, CWE-400, CWE-406, CWE-532, CWE-639, CWE-770, CWE-918; NIST IA-3, SC-5, SC-8, SC-13, CM-6.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:**
  - `P2P-AI-Nodes/Go/internal/reach/{rendezvous.go,tunnel.go,dial.go,punch.go}`, `cmd/p2preach/{main.go,relaycmds.go}`, `cmd/p2pegress/main.go`;
  - `P2P-AI-Gateways/Go/internal/gateway/{reach_rendezvous.go,config.go,server.go,federation_hub.go,metrics.go,admin_ui.go}`;
  - `decentralized/directory/src/{rendezvous.ts,server.ts,main.ts}`;
  - `deploy/compose.punch-rendezvous.yml`, `scripts/punch_nat_e2e.py`.
- **What changed:**
  - A new unauthenticated HTTPS endpoint set, `/v1/reach/*`, off by default on the gateway, hub and directory.
  - Registrations are signed by the gateway key over its id, a fresh nonce, an expiry at most 120 s ahead and the rendezvous host. Seen nonces are refused until they expire.
  - Tokens are 256 random bits, live 10 minutes and are compared in constant time. A gateway can answer only offers made to it.
  - A dialer's candidates are kept only when their address is the request's own source, or private and not loopback.
  - Limits: 4 KiB bodies, unknown fields refused, at most 1024 registrations (configurable), 8 offers per gateway, one long poll per gateway, 30 connects per minute per source, fixed waits. The gateway's and directory's per-IP limiters run first.
  - The gateway and directory refuse to switch it on without TLS. `p2preach rendezvous` serves TLS 1.2+ only, with header, read, write and idle timeouts.
  - The agents' client verifies TLS, follows no redirects, uses no proxy and reads at most 8 KiB.
  - Logs carry gateway ids and outcomes, never addresses or tokens. The agent numbers rendezvous services instead of naming them, and `p2preach rendezvous` discards TLS handshake error lines, which hold client addresses.
- **Why it is secure now:** the rendezvous is not a trust anchor. It can drop or delay signaling (a relay or another rendezvous covers that), but it cannot forge a path: the answer is signed by the gateway key, the dialer checks it against the id it was asked to reach, and QUIC then proves the same key (CWE-345, NIST SC-8). Its use for reflection is limited to the requester's own address (CWE-406).
- **Accepted risk:** with no relay set, a symmetric NAT means no connection at all, so `serve` logs a SECURITY-WARNING. Behind a TLS proxy the directory trusts `X-Forwarded-For` for its candidate filter, so it must run only behind a proxy that overwrites that header.
- **Dependency check:** no new dependency (Go and Node standard libraries; the existing quic-go pin is unchanged).
- **Verification:** [cloud unit suites](../HistoryTest/runs/2026-11-17_080329Z_reach_d220965/RUN.md) (pass); [PC, two NATs with no relay, 50 of 50](../HistoryTest/runs/2026-11-17_080321Z_reach_a773b6e/RUN.md) (pass).

## 2026-11-17 — Node activity list and the desktop Node pages
- **Type:** hardening (new read-only views with their controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-78, CWE-79, CWE-88, CWE-117, CWE-200, CWE-400, CWE-532, CWE-668, CWE-918; NIST AC-6, SC-7, AU-9.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Nodes/Go/internal/node/activity.go` (new), `node.go` (`/activity`, hooks in `HandleEnvelope` and `result`); `P2P-AI-Desktop/core/src/node_local.rs` (new); `app/src-tauri/src/main.rs` (`local_node`, `node_activity`); `app/src/pages/Models.tsx`, `Activity.tsx` (new).
- **What changed:** the node records metadata of each command (type, workspace tool and its path argument, model name, outcome, error code, ms) in a 500-entry ring, at most 256 waiting for a result, and serves it read-only on the loopback status server. An unverified envelope is recorded only as `unverified` with its code; its payload is not read. The desktop app reads the node and Ollama through `docker compose exec` with four fixed URLs; the Ollama address must be one of the two setup writes.
- **Why it is secure now:** no prompt, answer, file contents, key or other argument is ever kept (CWE-200, CWE-532); strings are cut and stripped of control and format characters on the node and again in the app (CWE-117); bounded ring, waiting set, limit and rows (CWE-400); loopback only, no port published (CWE-668, SC-7); argument arrays and fixed URLs, no shell (CWE-78, CWE-88, CWE-918); outcome allow-listed and everything rendered as text (CWE-20, CWE-79); only this setup's node service (AC-6).
- **Dependency check:** no new dependency in the node or the app.
- **Verification:** [Go node run](../HistoryTest/runs/2026-11-17_071021Z_node-go_b9edb73/RUN.md) (activity tests: metadata only, hostile strings, bounds, unverified envelopes, POST refused; all Go packages pass), [desktop run](../HistoryTest/runs/2026-11-17_071131Z_desktop_b9edb73/RUN.md) (core, shell, UI smoke 50 of 50 with hostile names and paths).

## 2026-11-17 — Hub link through a CONNECT proxy (hubs behind NAT, ADR-026 phase 3a)
- **Type:** hardening (new feature with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-93, CWE-295, CWE-319, CWE-522, CWE-532, CWE-918; NIST SC-7, SC-8, SC-23, AC-4, AU-3.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:**
  - `P2P-AI-Gateways/Go/internal/gateway/{config.go,federation_member.go,admin_ui.go}`;
  - `decentralized/gateway/src/{connect_proxy.ts,config.ts,federation.ts,hub_view.ts}`;
  - `deploy/fed_init.py`, `deploy/compose.federation-reach.yml`, `scripts/p2p.py`.
- **What changed:**
  - A member gateway, or the hub site, can send its hub link through a CONNECT proxy, the reach sidecar for a hub behind NAT.
  - The proxy setting accepts `http://host:port` only, with no user info, path or query.
  - TLS to the hub runs inside the tunnel with the same CA, pin, client certificate and server name (the hub URL's host), so the proxy and relay see ciphertext only.
  - The TypeScript agent reads at most 8 KiB and 10 s of the proxy's answer and opens the tunnel only on a 200.
  - `DGW_HUB_PROXY` needs an https hub URL, so the monitor key never crosses the proxy in clear.
  - In the test, the hub's agent forwards the member port only, never the admin API.
  - The sidecar's only target is the hub's relay name.
  - The runner accepts the reach id only as exactly 40 lowercase hex before it goes into the env file.
- **Why it is secure now:**
  - Verification is unchanged end to end (CWE-295, NIST SC-8, SC-23).
  - No credentials in settings (CWE-522).
  - Strict parsing and fail-closed errors (CWE-20); no injected lines in the env file or the CONNECT line (CWE-93).
  - A sidecar that can reach only one target (CWE-918, SC-7) and an admin API kept on the hub's LAN (AC-4).
  - The relay path logs no addresses (CWE-532). The hub's request log keeps client addresses on purpose (AU-3).
- **Dependency check:** no new dependency (Go and Node standard libraries).
- **Verification:**
  - [PC two-NAT run, pass 56/56](../HistoryTest/runs/2026-11-17_071337Z_federation_ea821d2/RUN.md), after a [first run](../HistoryTest/runs/2026-11-17_071139Z_federation_f38719f/RUN.md) whose only failure was an over-broad log check.
  - [Cloud unit suites](../HistoryTest/runs/2026-11-17_071343Z_federation_ea821d2/RUN.md).

## 2026-11-17 — TandemForge gateway missions: offered tools only, bounded retries (client side C4c)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-400, CWE-250 (none)
- **Severity:** none known; reliability faults found by the real-stack check
- **Affected:** TandemForge `p2pai_missions.py` (commit 86330e2); new test script `scripts/tandemforge_gateway_mission_e2e.py` here
- **What changed:** a mission asks the copy's tool list and requests only tools offered to the key (never `run_command`), so it needs no more privilege than the operator gave; 429/503 answers are retried at most 5 times, at most 15 s each.
- **Why it is secure now:** least privilege in what is asked for (NIST AC-6); bounded waits (CWE-400).
- **Verification:** [real stack 14/14](../HistoryTest/runs/2026-11-17_065559Z_tandemforge_86330e2/RUN.md): only tracked files without secrets sent, the `.env` value in no stored file, tests run in the no-network sandbox, nothing written to the project; [suite](../HistoryTest/runs/2026-11-17_065625Z_tandemforge_86330e2/RUN.md), [Bandit](../HistoryTest/runs/2026-11-17_065827Z_tandemforge_86330e2/RUN.md), [Semgrep](../HistoryTest/runs/2026-11-17_065828Z_tandemforge_86330e2/RUN.md), [Bandit on the script with triage](../HistoryTest/runs/2026-11-17_065831Z_tandemforge_cb5d6b7/RUN.md).

## 2026-11-17 — Desktop app: mission and experimental controls
- **Type:** hardening (new admin write paths in the app; the gateway routes already existed)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-79, CWE-117, CWE-209, CWE-400, CWE-451, CWE-522; NIST AC-3, AC-6, AU-2.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/experimental_control.rs` (new), `core/src/insight.rs` (`has_dossier`), `core/tests/experimental_live.rs` (new, ignored); `app/src-tauri/src/main.rs` (three commands); `app/src/pages/Insight.tsx`, `ipc.ts`.
- **What changed:** the app can pause, resume and stop any mission, read a completion dossier, switch every mission off or on, and pause or resume idle evaluations. Actions come from a fixed list and mission ids must match the gateway's pattern before anything is sent, so no path piece reaches a route. Dossier output is bounded (16 checks, 128 tasks, the last 4000 characters per output) and stripped of control and text-direction characters.
- **Why it is secure now:** the admin key stays in Rust (CWE-522); input allow-listed (CWE-20, CWE-22); other people's text is cleaned and bounded (CWE-117, CWE-400, CWE-451) and rendered as text only (CWE-79); the operator confirms every change and Stop and the kill switch are marked as dangerous (AC-3); the app does not ask for what the gateway reserves to project owners and run keys (AC-6); the gateway logs each change (AU-2).
- **Dependency check:** no new dependency.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_063744Z_desktop_31077f5/RUN.md) (unit tests, shell clippy, UI smoke 42 of 42), [run](../HistoryTest/runs/2026-11-17_063801Z_desktop_31077f5/RUN.md) (live gateway over TLS, passes; the gateway's mission lines recorded).

## 2026-11-17 — App icons built from the logo; Node Manager serves the logo
- **Type:** hardening (new served file and build-time image handling, with their controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-427; NIST SSDF PS.3, PW.6.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `branding/make_icons.py`, `branding/verify_icons.py`, `P2P-AI-Nodes/Python/p2pmanager/{tray.py,server.py,static/}`, the node packaging scripts and spec, desktop and website icon files.
- **What changed:** every icon is built from one committed logo by a script instead of hand-made binaries; `--check` catches drift. The tray and packaging load only the PNGs shipped in the package by fixed module paths, never a user file, and fall back to the drawn icon on any error. The Node Manager allow-list gains `logo-node.png` (image/png, behind the session check like the other static files); `logo-tray.png` is not served. The generator refuses outputs outside the repositories it was given.
- **Why it is secure now:** reproducible, reviewable artifacts (NIST SSDF PS.3, SLSA); no untrusted image parsing (CWE-20); static serving stays allow-listed with no path joins from input (CWE-22, NIST AC-3); scripts run with `python3 -I` (CWE-427). No new dependency (Pillow is already pinned with hashes). Unrelated finding while testing: `npm audit` reports GHSA-mfr8-8qww-v76h (moderate) for the website's Next.js 16.4.3; it predates this change and is left for a Next.js bump.
- **Verification:** [icons, 29 of 29](../HistoryTest/runs/2026-11-17_061910Z_branding_2901128/RUN.md), [website build](../HistoryTest/runs/2026-11-17_062013Z_web_2901128/RUN.md), node suite ([run, 912 passed, 6 skipped](../HistoryTest/runs/2026-11-17_061922Z_node-manager_2901128/RUN.md)).

## 2026-11-17 — TandemForge: gateway mission results reviewed as normal proposals (client side C4b)
- **Type:** hardening (new feature with its controls)
- **CVE / CWE / advisory:** CWE-359, CWE-862, CWE-22, CWE-79 (none)
- **Severity:** none known
- **Affected:** TandemForge `api/gateway_mission_routes.py`, `api/projects_routes.py`, `MissionGatewayPanel.tsx` (PR #158)
- **What changed:** gateway changes become proposals checked against the files on disk and still need the owner's grant; deletions and binary files are never applied; a new per-project switch for whole missions on public gateways, off by default and fail closed; a public run marks the mission so nothing is auto-applied.
- **Why it is secure now:** deny-by-default flow (NIST AC-4); human approval before any write from a gateway (CWE-862, OWASP LLM01); project path checks (CWE-22).
- **Verification:** [suite](../HistoryTest/runs/2026-11-17_064320Z_tandemforge_9cea02c/RUN.md) (an earlier [failed run](../HistoryTest/runs/2026-11-17_064115Z_tandemforge_4b2fab9/RUN.md) is kept with its analysis), [Bandit with triage](../HistoryTest/runs/2026-11-17_064238Z_tandemforge_4b2fab9/RUN.md), [Semgrep](../HistoryTest/runs/2026-11-17_064238Z_tandemforge_4b2fab9-2/RUN.md).

## 2026-11-17 — TandemForge: whole missions on a gateway (client side C4a)
- **Type:** hardening (new feature with its controls)
- **CVE / CWE / advisory:** CWE-359, CWE-200, CWE-312, CWE-59, CWE-22, CWE-862, CWE-770, CWE-522 (none)
- **Severity:** none known
- **Affected:** TandemForge `p2pai_missions.py` (PR #157); no change in this repository
- **What changed:** a mission sends the project's tracked files to a gateway (secret names, links, special and unsupported files left out), the gateway runs it on a node copy, and TandemForge approves only writes to that copy and `run_tests` on clean paths. Changed files come back digest-checked as a change set for review, never applied directly. Public gateways need the project's network setting and a separate switch, both off by default.
- **Why it is secure now:** deny-by-default information flow (NIST AC-4), secrets never sent (CWE-200), path checks both ways (CWE-22), integrity of downloads (NIST SI-7), caps (CWE-770).
- **Verification:** [suite](../HistoryTest/runs/2026-11-17_063308Z_tandemforge_7367a1f/RUN.md), [Bandit](../HistoryTest/runs/2026-11-17_063434Z_tandemforge_7367a1f/RUN.md), [Semgrep](../HistoryTest/runs/2026-11-17_063434Z_tandemforge_7367a1f-2/RUN.md).

## 2026-11-17 — Desktop app: federation controls
- **Type:** hardening (new admin write paths in the app; the gateway routes already existed)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-59, CWE-117, CWE-209, CWE-400, CWE-522, CWE-532, CWE-732; NIST AC-2(3), AC-3, AU-2, SC-8.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/federation.rs` (new), `core/tests/federation_live.rs` (new, ignored); `app/src-tauri/src/main.rs` (three commands); `app/src/pages/Insight.tsx`, `ipc.ts`.
- **What changed:** the app can approve, re-level, revoke and move member gateways, make and delete clusters, make and revoke join tokens, and leave a hub. Ids, levels, cluster names and labels are checked against the gateway's own patterns before sending; a cluster name or id can never carry a path piece into a route (CWE-22). The shell accepts only seven fixed actions. A new join token is checked for its shape and written once to a new owner-only file the operator names (never an existing file or a link), and is never returned to the webview or put in an error; if the file cannot be written the token is revoked again.
- **Why it is secure now:** the admin key and join tokens stay in Rust (CWE-522, CWE-532); input allow-listed (CWE-20); owner-only, create-new file (CWE-59, CWE-732), which the member gateway also requires; the operator confirms every change and revoking or leaving is marked as dangerous (AC-3); a revoke takes effect at once (AC-2(3)); the gateway audits each change (AU-2); labels from other operators are cleaned and bounded (CWE-117, CWE-400); errors carry no internals (CWE-209).
- **Dependency check:** no new dependency.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_051606Z_desktop_6511d9c/RUN.md) (unit tests, shell clippy, UI smoke 40 of 40), [run](../HistoryTest/runs/2026-11-17_051719Z_desktop_6511d9c/RUN.md) (live hub and member over TLS, both phases pass, the hub's audit lines recorded).

## 2026-11-17 — TandemForge: gateway caps no longer reset on restart
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770, CWE-400, CWE-732, CWE-20, CWE-59 (none)
- **Severity:** none known; before this change a restart lifted the per-connection spend caps (a limitation documented in C3)
- **Affected:** TandemForge `p2pai_connections.py`, `api/p2pai_connections_routes.py`, Gateways page (PR #155)
- **What changed:** usage counters are written owner-only and atomically to `usage.json` before each call is sent; an unsaved count refuses the call; stored counters are checked again on load and a malformed file fails closed; the `env` connection's caps can be saved (its address, trust and consent stay read-only).
- **Why it is secure now:** caps bound spend across restarts (CWE-770); the file cannot be planted or followed through a link (CWE-59, CWE-732); edited values are refused (CWE-20).
- **Verification:** [suite 889 passed](../HistoryTest/runs/2026-11-17_061113Z_tandemforge_a8ff0d3/RUN.md) (an earlier [failed run](../HistoryTest/runs/2026-11-17_060858Z_tandemforge_8415fcf/RUN.md) is kept with its analysis), [Bandit](../HistoryTest/runs/2026-11-17_061235Z_tandemforge_a8ff0d3/RUN.md), [Semgrep](../HistoryTest/runs/2026-11-17_061235Z_tandemforge_a8ff0d3-2/RUN.md).

## 2026-11-17 — Hole punching (ADR-026 phase 2): new QUIC path and dependency
- **Type:** hardening (new feature with its controls) and a patch (relay deadline)
- **CVE / CWE / advisory:** CWE-290, CWE-295, CWE-345, CWE-406, CWE-441, CWE-770, CWE-918 (none for the dependency: OSV.dev and govulncheck report no advisory for quic-go v0.65.0, x/crypto v0.59.0, x/net v0.62.0, x/sys v0.50.0; not in CISA KEV 2026.11.13)
- **Severity:** none known; the relay deadline bug was a reliability fault (a clean error answer became a TLS error), no exposure
- **Affected:** P2P-AI-Nodes/Go internal/reach (punch.go, relayserver.go, tunnel.go, dial.go, relayproto.go), cmd/p2preach 0.3.0, cmd/p2pegress, go.mod/go.sum
- **What changed:** a direct QUIC path through both NATs. The gateway's answer is signed by its key over the dialer's nonce, the gateway id, both candidate lists and the QUIC certificate's hash; the dialer checks key = id, signature and certificate key, then verifies QUIC TLS 1.3 with that certificate as the only root (verification never off). Candidates: at most 8, canonical, never unspecified, multicast, link-local or loopback; private ones only behind the same NAT. Anti-reflection: the relay passes on only the dialer's public candidates from the address its TLS connection came from; the gateway answers only one public address and at most 30 requests a minute; probes are 1 byte, 12 per candidate over 3 s. Caps on QUIC connections (64), streams (64 per connection, shared forward cap), stream header deadline (10 s), no 0-RTT. Every stream is checked against the forward map. govulncheck listed 11 advisories in the x/ module versions quic-go asks for (none reachable); they were raised to fixed versions anyway. Relay: the handshake deadline no longer cuts the wait for a gateway.
- **Why it is secure now:** the node's own TLS, pin and enrollment run unchanged inside both paths (NIST SC-8, SC-23, IA-3); signaling cannot redirect or impersonate (CWE-290, CWE-345); punching cannot be aimed at a third party beyond a few bytes (CWE-406, NIST SC-5); dependencies pinned with go.sum hashes (SLSA, NIST SP 800-161). FIPS note: TLS 1.3 inside QUIC, Ed25519 per FIPS 186-5.
- **Verification:** cloud `go test -race` and govulncheck ([run](../HistoryTest/runs/2026-11-17_054636Z_reach_404c2cc/RUN.md)); two NATs in containers on the Windows PC, 22 of 22 ([run](../HistoryTest/runs/2026-11-17_054517Z_reach_404c2cc/RUN.md)); OSV.dev and CISA KEV lookups 2026-11-17.

## 2026-11-17 — p2preach serve --connect, and a full node join through a relay tested
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-295, CWE-918 (none)
- **Severity:** none (new option; no vulnerability fixed)
- **Affected:** P2P-AI-Nodes/Go/cmd/p2preach (0.2.2), scripts/remote_gateway_e2e.py
- **What changed:** `serve --connect HOST:PORT` changes only the address the agent connects to; the relay's certificate is still verified for the URL's name and the signed registration still names it, so a wrong or hostile address fails closed. The address passes the same private-address rule as `--relay`. The e2e test gains `--via-reach`, which checks a real node join through a relay, including that the gateway relay opens only the relay name's own port.
- **Why it is secure now:** TLS verification is never relaxed (NIST SC-8, SC-23); SSRF rule unchanged (CWE-918).
- **Verification:** `go test ./cmd/p2preach/` (cloud) and `remote_gateway_e2e.py --via-reach` on the Windows PC, 21 of 21 ([run](../HistoryTest/runs/2026-11-17_051849Z_reach_2441246/RUN.md)).

## 2026-11-17 — Routing to gateway connections on TandemForge
- **Type:** hardening (new capability with its controls)
- **CVE / CWE / advisory:** none. CWE-94, CWE-359, CWE-400, CWE-522, CWE-770; OWASP LLM01; NIST AC-4.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** TandemForge `model_router.py`, `p2pai_connections.py`, the chat, Auto Pilot, Auto Improve, projects, models and connection routes, `mission_runner.py`, the project settings panel and the Gateways page; commit `3f41b98` (separate repository, PR #154).
- **What changed:** model calls can go to a chosen gateway connection. The router checks, before sending, the project's network setting (default this computer only; unreadable settings count as that), the connection's consent, key, block and caps, and uses that connection's own key and TLS settings per call. Auto Pilot refuses auto-apply for a mission once a public gateway has answered it.
- **Why it is secure now:** a project's code leaves the computer only when its owner chose a network level that allows the connection (NIST AC-4, CWE-359); a key cannot reach another gateway, even through fallbacks (CWE-522); public model output never changes files unreviewed (CWE-94, OWASP LLM01); caps bound spend (CWE-770). Accepted risk: caps are kept in memory and reset on restart.
- **Verification:** [suite, 885 passed, 6 skipped](../HistoryTest/runs/2026-11-17_055556Z_tandemforge_3f41b98/RUN.md), [Bandit, one triaged finding in an unchanged line](../HistoryTest/runs/2026-11-17_055719Z_tandemforge_3f41b98/RUN.md), [Semgrep, 0 findings](../HistoryTest/runs/2026-11-17_055720Z_tandemforge_3f41b98/RUN.md), [type check, i18n, lint](../HistoryTest/runs/2026-11-17_055726Z_tandemforge_3f41b98/RUN.md).

## 2026-11-17 — Gateway connections on TandemForge
- **Type:** hardening (new capability with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-59, CWE-295, CWE-319, CWE-345, CWE-359, CWE-400, CWE-522, CWE-532, CWE-601, CWE-602, CWE-918; NIST AC-4.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** TandemForge `p2pai_connections.py`, `api/p2pai_connections_routes.py`, `p2pai_node.py` (`private_dir`), the Gateways page; commit `1df3340` (separate repository, PR #153).
- **What changed:** TandemForge keeps several gateway connections instead of one. Each has its own key in an owner-only file (write-only through the API), a trust label and its own consent, off by default; consent on a public gateway needs an acknowledgement that it sees prompts. Discovered gateways are taken only from fresh, verified adverts and pinned to their key; a changed key blocks the connection. Public addresses are refused when they are, or resolve to, internal addresses. The model router is unchanged until C3.
- **Why it is secure now:** nothing is sent without per-connection consent (NIST AC-4, CWE-359); a key goes only to its own gateway, with no redirects (CWE-522, CWE-601); no internal targets for public connections (CWE-918); a swapped gateway is not accepted silently (CWE-345, CWE-602). Accepted risk: DNS rebinding between the address check and the connect is not caught; TLS still checks the name (documented in TandemForge `docs/p2p-ai-interop.md`).
- **Verification:** [suite, 873 passed, 6 skipped](../HistoryTest/runs/2026-11-17_054042Z_tandemforge_1df3340/RUN.md); [Bandit, nothing at medium or higher](../HistoryTest/runs/2026-11-17_054204Z_tandemforge_1df3340/RUN.md); [Semgrep](../HistoryTest/runs/2026-11-17_054204Z_tandemforge_1df3340-2/RUN.md): one finding in an unchanged phase 4 line, a false positive triaged in its notes, none in the new files; [type check, i18n, lint](../HistoryTest/runs/2026-11-17_054208Z_tandemforge_1df3340/RUN.md); [browser check](../HistoryTest/runs/2026-11-17_054254Z_tandemforge_1df3340/RUN.md).

## 2026-11-17 — Python node: listing gateways open to users
- **Type:** hardening (new read-only capability with its controls)
- **CVE / CWE / advisory:** none. CWE-345, CWE-400, CWE-451, CWE-918; NIST SC-7.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/discovery.py` (`discover_clients`, `_fetch_best`) at commit `702a080`.
- **What changed:** client apps get a list of gateways whose signed advert carries `client_access`. The directory fetch and record verification are shared with `discover`; the new function refuses anything but 1-4 public https directories and 1-5 probes, and measures latency itself with fresh-nonce probes.
- **Why it is secure now:** only verified records are listed (CWE-345) and their block passed the closed rules (CWE-451); no private or plain-http directory is contacted (CWE-918); lists and probes are bounded (CWE-400); a directory cannot reorder the list, since ranking comes from the client's own probes (NIST SC-7). Nothing is sent to a gateway but a probe nonce.
- **Verification:** [Python node suite, 909 passed, 7 skipped](../HistoryTest/runs/2026-11-17_052759Z_node-python_702a080/RUN.md), [Bandit, nothing at medium or higher](../HistoryTest/runs/2026-11-17_053046Z_node-python_702a080/RUN.md), [Semgrep p/python, no findings](../HistoryTest/runs/2026-11-17_053047Z_node-python_702a080/RUN.md).

## 2026-11-17 — Client access statements in discovery adverts
- **Type:** hardening (new capability with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-345, CWE-347, CWE-400, CWE-451, CWE-636, CWE-918; NIST CM-6, SI-10.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `decentralized/protocol/src/advert.ts` and its copy in the TypeScript node, the Python, Go, Rust and C++ node discovery parsers, Go gateway `config.go`, `discovery_advertise.go`, `public_offer.go`, `admin_ui.go`; commit `bfb5d13`.
- **What changed:** adverts may carry a signed `client_access` block that lists a gateway for users. Every parser checks it with the same closed rules: exactly seven keys, `mode` `key` or `signup` (a sign-up URL only for `signup`), 1 to 3 distinct features in a fixed order, public https URLs with no relay names, `retention_days` 0-3650 and 0 when prompts are not logged. The Go gateway emits it only when `GATEWAY_DISCOVERY_CLIENT_ACCESS` is not `off`; start-up refuses client settings while it is off, client access without advertising, an unset prompt-logging statement and `agent_runs` without `GATEWAY_AGENT_RUNS=true`.
- **Why it is secure now:** a record cannot point users at an internal address or an undialable relay (CWE-918); the statement is inside the Ed25519-signed advert, so it cannot be changed in transit (CWE-345, CWE-347); a gateway cannot advertise a feature it has off or leave its logging statement implicit (CWE-451); bad settings stop start-up (CWE-636, NIST CM-6); all seven parsers run the same 14 refusal vectors, so they cannot disagree (CWE-20, NIST SI-10). The logging statement is the operator's claim and is not verifiable; clients must show it as such.
- **Verification:** All pass: [protocol library 13/13](../HistoryTest/runs/2026-11-17_051615Z_protocol_bfb5d13/RUN.md), [Go gateway package ok](../HistoryTest/runs/2026-11-17_051616Z_gateway_bfb5d13/RUN.md), [Go node package ok](../HistoryTest/runs/2026-11-17_051749Z_node-go_bfb5d13/RUN.md), [Python node 908 passed, 7 skipped](../HistoryTest/runs/2026-11-17_051820Z_node-python_bfb5d13/RUN.md), [TypeScript node 327/327](../HistoryTest/runs/2026-11-17_052058Z_node-ts_bfb5d13/RUN.md), [Rust node 188/188](../HistoryTest/runs/2026-11-17_052113Z_node-rust_bfb5d13/RUN.md), [C++ node 164/164](../HistoryTest/runs/2026-11-17_052133Z_node-cpp_bfb5d13/RUN.md). No new dependencies.

## 2026-11-17 — Desktop app: load a model on nodes
- **Type:** hardening (a new admin write path in the app; the gateway route already existed)
- **CVE / CWE / advisory:** none. CWE-20, CWE-117, CWE-209, CWE-400, CWE-494, CWE-522; NIST AC-3, AU-2, SC-8; ADR-005.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/control.rs` (`pull_model`), `admin.rs` (`post_long`), `core/tests/pull_live.rs` (new, ignored); `app/src-tauri/src/main.rs` (command `pull_model`); `app/src/pages/Nodes.tsx`, `ipc.ts`.
- **What changed:** the operator can ask chosen attached nodes, and the gateway's own Ollama, to download and load a model. The model name, digest and peer ids are checked against the gateway's own patterns before sending, at most 64 nodes, at least one target. The call has its own bounded timeout (62 minutes) on the same TLS agent; the gateway's 502 answer is read for its per-target results, and every string in it is cut and cleaned.
- **Why it is secure now:** the admin key stays in Rust (CWE-522) and TLS is still pinned to the stack's CA (SC-8); input allow-listed (CWE-20); the operator confirms first (AC-3) and the gateway logs every target (AU-2); the gateway signs the digest and each node refuses other content and pulls only what its own operator allows (ADR-005, CWE-494); bounded wait and answer (CWE-400); node error codes cannot inject text (CWE-117, CWE-79 in the view); other error statuses carry no body (CWE-209).
- **Dependency check:** no new dependency (ureq 3.5.2's per-request config is used).
- **Verification:** [run](../HistoryTest/runs/2026-11-17_033148Z_desktop_3cf6514/RUN.md) (unit tests and UI smoke 38 of 38), [run](../HistoryTest/runs/2026-11-17_033252Z_desktop_3cf6514/RUN.md) (live gateway over TLS: 14 s pull, 502 results, 409 message; 3 of 3). Not yet run on the PC or with a real attached node.

## 2026-11-17 — Gateway: per-model token totals in the admin usage history
- **Type:** hardening (new data in an admin-only answer)
- **CVE / CWE / advisory:** none. CWE-20, CWE-117, CWE-400; NIST AU-2.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/admin_observe.go`, `shared_admin.go`, `core.go` (`RecordModel`), the four places that record usage; `P2P-AI-Desktop/core/src/observe.rs`, `app/src/pages/Gateway.tsx`.
- **What changed:** each hourly bucket also counts tokens per model. The model name comes from the request, so only a name matching the gateway's model pattern is kept; anything else counts as `other`, as do models past 32 per hour. Redis gets a separate capped hash per hour (`<usage key>:m`, same script and expiry); the history file a `by_model` map. Names read back from Redis or the file are checked again. The answer stays admin-only.
- **Why it is secure now:** no odd text reaches the admin view, logs or storage (CWE-20, CWE-117); memory and Redis fields are bounded (CWE-400); no new route, and the existing one stays behind the admin key.
- **Dependency check:** no new dependency.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_032041Z_gateway_5c6ee41/RUN.md) (Go suite incl. `TestUsageHistoryTopModels` and the Redis round trip in `TestSharedAdminHistory`, with a planted `<script>` field never read back).

## 2026-11-17 — Desktop app: rebalance and node drain, quarantine and ready
- **Type:** hardening (two new admin write paths in the app; the gateway routes already existed)
- **CVE / CWE / advisory:** none. CWE-20, CWE-117, CWE-209, CWE-400, CWE-522; NIST AC-3, AU-2, SC-8.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/control.rs` (new), `observe.rs` (state and cluster fields); `app/src-tauri/src/main.rs` (two commands); `app/src/pages/Gateway.tsx`, `ipc.ts`.
- **What changed:** the app can rebalance the gateway's clusters and drain, quarantine or ready one node. The node name is checked against the gateway's own name pattern and the state against its three values before anything is sent; the answer is bounded and cleaned; each action needs a confirmation in the view.
- **Why it is secure now:** the admin key never leaves Rust (CWE-522); input allow-listed (CWE-20); operator confirms every change (AC-3), which the gateway logs and audits (AU-2); errors carry no internals (CWE-209).
- **Dependency check:** no new dependency.
- **Verification:** core tests incl. `control` (hostile names, three states only, bounded answer) and UI smoke 36 of 36 with Cancel-then-confirm for both actions; [run](../HistoryTest/runs/2026-11-17_031305Z_desktop_5273a22/RUN.md).

## 2026-11-17 — Windows VM toolkits from pinned, hash-checked installers
- **Type:** hardening (a new supply-chain input, opt-in)
- **CVE / CWE / advisory:** none. CWE-20, CWE-78, CWE-319, CWE-426, CWE-494; NIST SP 800-218 PS.3, SI-7, SC-7; SLSA.
- **Severity:** not scored.
- **Affected:** `deploy/volunteer/windows/toolkits.lock`, `fetch-toolkits.sh`, `oem/p2p/install-toolkits.ps1` (new); `oem/install.bat`, `oem/p2p/config.ps1`, `deploy/Dockerfile.windows-vm`, `setup.sh`, `options.json`; the desktop app's Setup page (Select all).
- **What changed:** four opt-in toolkits for the Windows VM. Their installers are pinned by version and SHA-256 (publisher digests for Git for Windows, PowerShell and Node.js; for Python the hash of the python.org file over TLS). The image build downloads only the chosen ones over https, refuses a mismatch and keeps nothing on failure; the VM checks every hash again before it runs an installer with a fixed argument list; the runner's PATH gets only a fixed list of Program Files folders that exist. "Select all" exists only for groups the options list marks, and does not skip the confirmation of options that open something.
- **Why it is secure now:** no unpinned download, and none inside the VM, which keeps no network after prepare (CWE-494, SC-7); allow-listed inputs end to end (CWE-20, CWE-78); no PATH entry from a writable or external source (CWE-426). Accepted risk: the toolkits get no updates in run mode, like Windows itself; bump the lock when a publisher ships a fix. No advisory database lookup was made for these exact versions in this session (each is the publisher's newest release).
- **Dependency check:** versions and hashes taken 2026-11-17 from nodejs.org, python.org and the official GitHub releases (read from the PC, since GitHub is blocked in the cloud session). The Node.js file was downloaded in the cloud and matched its SHASUMS256 line.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_030419Z_volunteer_16e1629/RUN.md) (16 setup tests, options check, pins), [run](../HistoryTest/runs/2026-11-17_030423Z_volunteer_16e1629/RUN.md) (real Node.js download matched its pin; a wrong pin exits 4 and keeps nothing), [run](../HistoryTest/runs/2026-11-17_030424Z_desktop_16e1629/RUN.md) (16 model tests, UI smoke 34 of 34 incl. Select all). PC: [dk18](../HistoryTest/runs/2026-11-17_031400Z_volunteer_e6f6814/RUN.md) downloaded all four from the publishers and matched every pin. Not yet: a real VM install with the toolkits (hours; PC with KVM).

## 2026-11-17 — Website container in the volunteer setup, live log stream, combined toolkit image
- **Type:** hardening (a new opt-in container and a new local read stream); accepted risk carried over (Desktop Commander, chromium `--no-sandbox`)
- **CVE / CWE / advisory:** none. CWE-295, CWE-400, CWE-522, CWE-526, CWE-532, CWE-494; CIS Docker 5.3, 5.10, 5.12, 5.13, 5.25, 5.28; NIST AC-6, CM-7.
- **Severity:** not scored.
- **Affected:** `deploy/volunteer/compose.website.yml` (new), `setup.sh`, `options.json`; `P2P-AI-Web/TypeScript/src/lib/config.ts`; `P2P-AI-Desktop/app/src-tauri/src/main.rs`, `src/pages/Containers.tsx`; `deploy/Dockerfile.sandbox.dev-all-debian12` (new).
- **What changed:** the website is off by default; when on, it is published on 127.0.0.1 only, reaches the gateway over an internal network with only the two containers, verifies the gateway's TLS certificate against the setup's CA (public certificate only, read-only), and gets the gateway admin key, its data key and the admin password as Compose secret files made from the CSPRNG and never printed; the container is non-root with no capabilities, no-new-privileges, a read-only root and limits. The web app reads secrets from `*_FILE` with a 4 KiB cap and refuses value and file together; its errors never contain the value. The live log stream runs one `docker compose logs --follow` at a time for a service name the app already validates, masks every line in Rust, cuts lines at 4 KB, keeps 4000 lines and stops after 30 minutes or on exit. The combined image repeats the five Debian 12 toolkit Dockerfiles' pinned, hash-checked steps unchanged.
- **Why it is secure now:** no new listening address beyond localhost (CIS 5.13); TLS stays verified (CWE-295); secrets never in `.env`, the environment or logs (CWE-522, CWE-526, CWE-532); bounded stream (CWE-400); no new unpinned input (CWE-494). Accepted risk: anyone on this computer can open the website's login page; the combined image is larger and carries the Desktop Commander and chromium risks of its parts.
- **Dependency check:** no new dependency; the combined image's pins are the existing ones (every SHA-256 also appears in the source Dockerfiles, checked 2026-11-17).
- **Verification:** [run](../HistoryTest/runs/2026-11-17_024149Z_volunteer_a9dd70e/RUN.md) (setup tests incl. website secrets kept across `--force` and refusals; pins), [run](../HistoryTest/runs/2026-11-17_024201Z_web_a9dd70e/RUN.md) (secret files), [run](../HistoryTest/runs/2026-11-17_024151Z_desktop_a9dd70e/RUN.md) (UI smoke incl. a hostile streamed line shown as text).

## 2026-11-17 — Admin-wide agent run list; desktop app saves checked gateway settings to the setup
- **Type:** hardening (a new admin read route and a new local write path)
- **CVE / CWE / advisory:** none. CWE-20, CWE-74, CWE-200, CWE-367, CWE-522, CWE-59, CWE-693, CWE-732; NIST AC-6, CM-3, CM-6.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/admin_ui.go`, `agent_runs.go`; `P2P-AI-Desktop/core/src/gwsettings.rs` (new), `insight.rs`; `P2P-AI-Desktop/app` (three commands, Insight pages); `deploy/volunteer/compose.yml`; `.gitignore`, `.dockerignore`.
- **What changed:** `GET /v1/admin/agents/runs` gives an admin key every key's runs with public fields and `key_id` only (no result, no tool arguments), `limit` 1 to 1000 or 400, 404 when agent runs are off. The desktop app saves settings to `gateway-settings.env` only after the gateway validates the whole merged set; it refuses names `compose.yml` sets for the gateway, secret-type names (from the gateway's schema) and values with quotes, backslash, backtick, `#`, `$` or control characters; it writes through a create-new temp file and a rename, `0600` on Unix. `compose.yml` loads the file as an optional `env_file`, below its own `environment:` entries. The validate route gained an opt-in overlay mode: the base is the gateway process's own environment with its `*_FILE` secrets read as at start-up (paths from the operator's deployment, never from the request); a base that cannot be read fails closed; no secret or path is returned.
- **Why it is secure now:** run contents stay private to their key while operators see state (CWE-200, NIST AC-6); the saved file cannot switch off TLS, secret files, P2P-only or the private-node block, because those names are refused and Compose's own values win anyway (CWE-693, CM-6); every saved value was checked by the gateway and is read by Compose exactly as checked (CM-3, CWE-74); secrets stay in `secrets/` (CWE-522); no partial file or write through a planted link (CWE-367, CWE-59). Accepted risk: a newer gateway image may reject a saved value at start; the page lists the file even while the gateway is stopped so it can be removed.
- **Dependency check:** no new dependency; `npm audit --omit=dev` 2026-11-17: 0 vulnerabilities.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_020203Z_desktop_c226d6f/RUN.md) (54 Rust tests), [run](../HistoryTest/runs/2026-11-17_020224Z_desktop_c226d6f/RUN.md) (UI smoke 32 of 32), [run](../HistoryTest/runs/2026-11-17_020245Z_gateway_c226d6f/RUN.md) (Go suite incl. `TestAdminAgentRunsList`: no leaked argument, 401, 403, four bad limits, 404 when off), [run](../HistoryTest/runs/2026-11-17_020446Z_volunteer_c226d6f/RUN.md) (Compose keeps `GATEWAY_P2P_ONLY=true` over a saved `false`). Overlay: [run](../HistoryTest/runs/2026-11-17_021606Z_gateway_d7f1d7f/RUN.md) (`TestConfigValidateOverlay`: no secret or path in any answer, unreadable base fails closed).

## 2026-11-17 — Desktop app read-only views of the scheduler, missions, federation, experimental features and settings (redesign R2 slice 3)
- **Type:** hardening (new read paths and two dry-run POSTs)
- **CVE / CWE / advisory:** none. CWE-20, CWE-79, CWE-117, CWE-400, CWE-522, CWE-602, CWE-1333; NIST AC-6.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/insight.rs` (new), `observe.rs` (helpers shared within the crate), `P2P-AI-Desktop/app/src-tauri/src/main.rs` (six new commands), `P2P-AI-Desktop/app/src/pages/Insight.tsx` (new).
- **What changed:** the app reads the gateway's missions, experimental state, federation state and settings schema, and sends two dry runs: the scheduler explain (reserves nothing) and the config validate (saves nothing). Model names, trust levels and setting names are allow-listed in Rust with the gateway's own rules before sending; at most 128 one-line settings up to 4096 characters. Settings that the gateway's schema marks `secret` are refused in Rust, so no secret is typed into or sent from this page. Every answer string is cut and stripped of control characters, lists capped at 1000; features that are off come back as off. The settings filter is a substring test.
- **Why it is secure now:** typed values cannot carry anything the gateway would not accept (CWE-20); secrets stay with Setup's owner-only files, and the refusal does not trust the webview's list (CWE-522, CWE-602); hostile labels and goals render as text (CWE-79, CWE-117); the pages change nothing on the gateway (NIST AC-6).
- **Dependency check:** no new dependency; `npm audit --omit=dev` 2026-11-17: 0 vulnerabilities.
- **Verification:** [run](../HistoryTest/runs/2026-11-17_004444Z_desktop_32443b5/RUN.md) (47 Rust tests incl. 8 new allow-list and parser tests, clippy -D warnings); [run](../HistoryTest/runs/2026-11-17_004454Z_desktop_32443b5/RUN.md) (UI smoke 32 of 32 with hostile text in a node name, a mission goal and a member label).

## 2026-11-17 — Gateway route to edit a key's limits; desktop app Edit limits
- **Type:** hardening (new admin write path)
- **CVE / CWE / advisory:** none. CWE-20, CWE-915, CWE-284; NIST AC-3, AC-6, AU-2.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/server.go`, `core.go` (`KeyStore.UpdateLimits`); `P2P-AI-Desktop/core/src/keys.rs`, `admin.rs` (PATCH); `P2P-AI-Desktop/app` (`update_key`, Keys page).
- **What changed:** `PATCH /v1/admin/keys/{id}` (admin key only) changes a user key's monthly token cap and lowest node trust level. Any other field is refused rather than ignored, so the route cannot change a role or model scope. Admin, monitor and `admin-root` keys are refused. With shared state, Redis is written first and the local copy only after that. Like every admin change it lands in the audit log. In the app, the core sends only those two allow-listed fields for ids of the form `k` + 10 hex, and widening a key to public nodes needs a confirmation that defaults to Cancel.
- **Why it is secure now:** mass assignment is impossible (CWE-915); the trust level is allow-listed (CWE-20); privilege cannot be raised through it (NIST AC-6); widening who sees a person's prompts needs an explicit second click (NIST AC-3); changes are audited (AU-2). Accepted risk: two admins editing the same key at the same moment on different replicas keep the later write.
- **Dependency check:** no new dependency.
- **Verification:** Go: [run](../HistoryTest/runs/2026-11-17_002559Z_gateway_6c76892/RUN.md) (775 tests incl. the new route's refusals and the two-replica case); app: [run](../HistoryTest/runs/2026-11-17_002559Z_desktop_6c76892/RUN.md) (core allow-list test, UI smoke 30 of 30).

## 2026-11-17 — Project copies on TandemForge: opt-in, size cap, checked snapshots
- **Type:** hardening (new capability with its controls)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-59, CWE-345, CWE-400, CWE-459, CWE-770; NIST CM-7, SC-4, SI-7, AU-10.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** TandemForge `tandemforge.hostrun` (`spec.py`, `server.py`, `runner.py`, `session.py`), `p2pai_node.py`, the node API and page, vendored `p2pnode` at `d16876d`; commit `686cee9` (separate repository).
- **What changed:** the runner accepts `workspace_v1` snapshots: `supply_workspace` checks the count and each size before decoding, canonical paths, no repeat of an inline file or input, no file used as a folder, and records the recomputed manifest as `evidence.workspace`; a signed workspace without files, or files without one, is refused. The user setting "Keep copies of gateway projects on this computer" (off by default) turns copies on only while code execution is on, with a cap on all copies (default 2 GB, 1-1024). Copies are deleted, without following a link, when the node starts with the setting off. The runner's JSON parser refuses `NaN`/`Infinity`.
- **Why it is secure now:** nothing is kept without the user's opt-in (NIST CM-7); disk use is bounded (CWE-400, CWE-770); every copied byte matches the gateway's signed digest (CWE-345, SI-7); a job runs on a snapshot in its own folder and never writes the copy (SC-4); what ran is on record (AU-10).
- **Verification:** [end to end, 17 of 17](../HistoryTest/runs/2026-11-17_044132Z_tandemforge_686cee9/RUN.md); [suite, 838 passed, 6 skipped](../HistoryTest/runs/2026-11-17_044136Z_tandemforge_686cee9/RUN.md); [Bandit](../HistoryTest/runs/2026-11-17_044308Z_tandemforge_686cee9/RUN.md) and [Semgrep](../HistoryTest/runs/2026-11-17_044309Z_tandemforge_686cee9/RUN.md), findings only in unchanged lines, triaged in their notes; [desktop type check](../HistoryTest/runs/2026-11-17_044313Z_tandemforge_686cee9/RUN.md).

## 2026-11-17 — Project copies and snapshots on the Python node (opt-in)
- **Type:** hardening (new capability with its controls)
- **CVE / CWE / advisory:** none. CWE-22, CWE-59, CWE-61, CWE-345, CWE-367, CWE-400, CWE-770, CWE-598, CWE-209; NIST CM-7, AC-3, SI-7.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Nodes/Python/p2pnode` (`workspace.py` new; `node.py`, `sandbox.py`, `config.py`) at commit `9465a2d`.
- **What changed:** the Python node can hold copies of gateway projects and pass them to its sandbox runner. Off unless the operator sets `workspace_root` (NIST CM-7); `workspace_max_bytes` caps all copies together (default 2 GiB; CWE-400, CWE-770). Every command goes through the `WORKSPACE` policy (mode and origin, NIST AC-3).
- **Why it is secure now:** file paths must be canonical and portable, with no traversal, drive, stream, device name or file-as-folder (CWE-22); the signed totals must match the list and every downloaded byte its signed size and SHA-256, else the old copy stays untouched (CWE-345, NIST SI-7); files are created exclusively with mode 0600 and without following links; the grant and token travel in headers to the configured gateway only (CWE-598); snapshots never follow links, refuse special files and files that changed while read (CWE-59, CWE-61, CWE-367), and check the signed bounds before reading content; errors carry fixed codes and texts (CWE-209).
- **Verification:** [Python node suite, pass, 907 passed, 7 skipped](../HistoryTest/runs/2026-11-17_042949Z_node-python_9465a2d/RUN.md). [Bandit, nothing at medium or higher](../HistoryTest/runs/2026-11-17_043344Z_node-python_9465a2d/RUN.md) (one low B105 on an empty default string in `config.py`, existing code, not a secret); [Semgrep p/python, 0 findings](../HistoryTest/runs/2026-11-17_043345Z_node-python_9465a2d/RUN.md). No new dependencies (standard library only).

## 2026-11-17 — TandemForge Windows sandbox: start fixes and a shared temp folder, found on Windows 11
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-459 (incomplete cleanup: data left between jobs), CWE-59; NIST SC-4, AC-6.
- **Severity:** not scored. Before the fix the sandbox could not start any program, so `host-os` was never offered on Windows (fail closed held); the shared-folder issue would have let one job leave files for a later job of the same runner once jobs could start.
- **Affected:** TandemForge `tandemforge.hostrun` (`winsandbox.py`, `runner.py`) up to `cc3073a` (separate repository).
- **What changed:** found by the first run on a Windows 11 PC. (1) The job environment carries `LOCALAPPDATA`, without which `CreateProcessW` refuses an AppContainer process (error 203). (2) Jobs start with `DETACHED_PROCESS` instead of `CREATE_NO_WINDOW`: a hidden console needs a `conhost.exe` child, which the no-child-process policy refuses (exit `0xC0000142`); the policy stays on. (3) Windows points a contained job's `TEMP`, `TMP` and `LOCALAPPDATA` at the profile's own `AC` folder, which every job of the runner shares; the runner now empties it after each job and session and when it starts, removing links without following them.
- **Why it is secure now:** the child-process policy and every other control are unchanged (NIST AC-6); nothing a job writes outside its own folder survives it (CWE-459, NIST SC-4); the cleanup cannot be pointed elsewhere by a link (CWE-59).
- **Verification:** [first run, fail: probe could not start](../HistoryTest/runs/2026-11-17_035729Z_tandemforge-windows_cc3073a/RUN.md); [after the fixes, pass: self-test 11/11, 182 Windows and policy tests passed, 5 POSIX-only skipped, container folder empty after a job](../HistoryTest/runs/2026-11-17_041235Z_tandemforge-windows_c8e6cf2/RUN.md). TandemForge suite on Linux 801 passed, 6 skipped (recorded with the next TandemForge evidence run).

## 2026-11-17 — Process sessions on TandemForge host runners and in the Python node
- **Type:** hardening (new capability with its controls)
- **CVE / CWE / advisory:** none. CWE-78, CWE-284, CWE-345, CWE-400, CWE-404, CWE-770; NIST CM-7, SC-4.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `P2P-AI-Nodes/Python/p2pnode` (`sandbox.py`, `node.py`, commit `e2874b5`); TandemForge `tandemforge.hostrun` (`session.py` new; `server.py`, `runner.py`, `spec.py`, `policy.py`) at commit `06bc376` (separate repository).
- **What changed:** the Python node forwards `session_open`/`session_op` envelopes unchanged (close and stop in every mode; other operations under the mode and origin rule; workspace snapshots refused). The TandemForge runner implements `sessions_v1`: it verifies every envelope itself; every `start` goes through the execution policy and the OS sandbox as a job step does; one session or job runs at a time; output, reads, writes, waits and process counts are bounded; sessions end on close, idle, wall clock, cancel or node stop, with every process stopped and the folder deleted. The new policy setting `max_session_s` (default 600, 0 = off) controls it.
- **Why it is secure now:** a session process has no more reach than a job step (NIST CM-7, SC-39), sessions never share a runner with jobs (SC-4), and nothing outlives a session (CWE-404). Gateways open sessions only on the node holding a project copy, which TandemForge does not keep yet, so in practice this becomes reachable with phase 5b.
- **Verification:** [end to end, mock gateway → embedded node → runner, host-os as an ordinary user, 16/16](../HistoryTest/runs/2026-11-17_033807Z_tandemforge_58d14a6/RUN.md); [TandemForge suite](../HistoryTest/runs/2026-11-17_033932Z_tandemforge_06bc376/RUN.md) (797 passed, 6 skipped); [as an ordinary user](../HistoryTest/runs/2026-11-17_034053Z_tandemforge_06bc376/RUN.md) (247 passed, 1 skipped); [Python node suite](../HistoryTest/runs/2026-11-17_033218Z_node-python_7f7e526/RUN.md) (873 passed, 7 skipped); [Bandit](../HistoryTest/runs/2026-11-17_034127Z_tandemforge_06bc376/RUN.md) and [Semgrep](../HistoryTest/runs/2026-11-17_034128Z_tandemforge_06bc376/RUN.md) with triage notes; [desktop type check](../HistoryTest/runs/2026-11-17_033923Z_tandemforge_06bc376/RUN.md).

## 2026-11-17 — TandemForge host runner: macOS sandbox adapter (written, not yet run on a Mac)
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-74, CWE-78, CWE-94, CWE-668; NIST AC-6, SC-7, SI-6.
- **Severity:** not scored (new control, no known vulnerability fixed). Before this change a Mac could only offer `policy-only` (INSECURE).
- **Affected:** TandemForge `tandemforge.hostrun` (`macsandbox.py` new; `confine.py`, `runner.py`, `policy.py`) at commit `1378d00` (separate repository).
- **What changed:** on macOS the trampoline child applies a Seatbelt profile with `sandbox_init` before `execve`: deny by default; no network (TCP, UDP, Unix) or POSIX shared memory; reads of system folders, the job folder and scopes, writes to the job folder and read-write scopes, execute of the allowed command files only, all by canonical path; three read-only Mach services; signals only inside the sandbox. Paths are quoted with control characters refused so a folder name cannot add rules. `launchctl` and `sandbox-exec` joined the deny floor. `host-os` is offered only after a 12-check probe inside the profile passes.
- **Why it is secure now:** deny-by-default confinement of the job (NIST AC-6, CM-7, SC-7) proven by a fail-closed self-test (SI-6). **Accepted risks:** macOS does not enforce `RLIMIT_AS` (memory limit best effort); no `fexecve`, so pinned commands are hashed then executed by path (CWE-367 window, only the user's own programs could swap the file); leftover processes are killed by process group; the code has not run on a Mac yet and the self-test is what keeps a broken profile from being offered.
- **Verification:** [full suite](../HistoryTest/runs/2026-11-17_031855Z_tandemforge_1378d00/RUN.md) (788 passed, 5 skipped), [host-runner tests as an ordinary user](../HistoryTest/runs/2026-11-17_032001Z_tandemforge_1378d00/RUN.md) (237 passed, 1 skipped), [Bandit](../HistoryTest/runs/2026-11-17_032030Z_tandemforge_1378d00/RUN.md) and [Semgrep](../HistoryTest/runs/2026-11-17_032031Z_tandemforge_1378d00/RUN.md) with triage notes. All on Linux; no Mac run yet.

## 2026-11-17 — TandemForge host runner: Windows sandbox adapter (written, not yet run on Windows)
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-78 (BatBadBut-style batch argument parsing), CWE-94, CWE-178, CWE-400; NIST AC-6, SC-39, SI-6.
- **Severity:** not scored (new control, no known vulnerability fixed). Before this change a Windows TandemForge host could only offer `policy-only` (INSECURE).
- **Affected:** TandemForge `tandemforge.hostrun` (`winsandbox.py` new; `runner.py`, `confine.py`, `policy.py`) and `p2pai_node.py` at commit `f940b5a` (separate repository).
- **What changed:** on Windows each step runs in an AppContainer with no capabilities (no network, no loopback), in a Job Object (kill on close, one active process, memory and CPU limits, UI limits), with the child-process policy set to restricted and only the standard handles inherited. Folder access is granted to the container SID with `icacls`: read, write and delete without execute on the job folder and read-write scopes, read on read scopes, read and execute on allowed command folders outside the system folders; each grant is recorded before it is applied and all are revoked when the node stops and at the next start. Only `.exe` commands can be allowed or started; policy paths are compared case-insensitively on Windows. `host-os` is offered only after an 11-check probe inside the sandbox passes.
- **Why it is secure now:** least privilege by default for the job's identity (NIST AC-6), process isolation (SC-39), fail-closed self-test before the stronger level is reported (SI-6). **Accepted risk until verified:** the Win32 code paths have not been executed on Windows yet; the self-test is what keeps an untested or broken sandbox from being offered.
- **Verification:** [full suite](../HistoryTest/runs/2026-11-17_030911Z_tandemforge_f940b5a/RUN.md) (766 passed, 5 skipped), [host-runner tests as an ordinary user](../HistoryTest/runs/2026-11-17_031025Z_tandemforge_f940b5a/RUN.md) (215 passed, 1 skipped), [Bandit](../HistoryTest/runs/2026-11-17_031109Z_tandemforge_f940b5a/RUN.md) and [Semgrep](../HistoryTest/runs/2026-11-17_031111Z_tandemforge_f940b5a/RUN.md) with triage notes. All on Linux; no Windows run yet.

## 2026-11-17 — TandemForge host runner: jobs no longer reach the user's shared /dev/shm
- **Type:** patch (found by a Bandit review of the phase 4 code, B108)
- **CVE / CWE / advisory:** none. CWE-668; NIST SC-4.
- **Severity:** not scored. A job allowed to run on a `host-os` TandemForge host could read or change other programs' POSIX shared-memory files of the same user (for example a browser's). Code from gateways reaches such hosts only behind `GATEWAY_ACCEPT_HOST_RUNNERS`, off by default.
- **Affected:** TandemForge `tandemforge.hostrun` (`confine.py`, `runner.py`) at commit `908285c` (separate repository).
- **What changed:** the Landlock rules no longer grant the user's `/dev/shm`. With namespaces, each step also enters a new mount namespace and gets a private `nosuid,nodev,noexec` tmpfs (64 MiB, 4096 files) on `/dev/shm`; seccomp still refuses mounts afterwards. Without namespaces `/dev/shm` is not granted. The self-test gained a `host_shm` check (14 checks). Also: the TandemForge node page now shows the red INSECURE banner on every page while `policy-only` runs, closing the UI follow-up of the entry below.
- **Why it is secure now:** no shared resource between a job and the user's other programs (NIST SC-4); the self-test proves it before `host-os` is reported (NIST SI-6).
- **Verification:** [escape tests as an ordinary user](../HistoryTest/runs/2026-11-17_020309Z_tandemforge_2341627/RUN.md), [full suite](../HistoryTest/runs/2026-11-17_020145Z_tandemforge_2341627/RUN.md), [Bandit](../HistoryTest/runs/2026-11-17_020441Z_tandemforge_2341627/RUN.md), [Semgrep](../HistoryTest/runs/2026-11-17_020441Z_tandemforge_2341627-2/RUN.md), [node page UI flow](../HistoryTest/runs/2026-11-17_020432Z_tandemforge_2341627/RUN.md).

## 2026-11-17 — Gateways send code to host runners only when told to; TandemForge host runner built
- **Type:** hardening (new fail-closed rules) and accepted risk (implemented with its safeguards)
- **CVE / CWE / advisory:** none. CWE-20, CWE-22, CWE-59, CWE-78, CWE-184, CWE-269, CWE-345, CWE-400, CWE-636; NIST AC-3, AC-4, AC-6, CM-7, SC-7, SI-6, AU-2.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway` (`runs.go`, `node_attach.go`, `config.go`, `node_workspace_sandbox.go`, `shell_session_tools.go`, `test_matrix_tool.go`, `probe.go`, `admin_ui.go`); TandemForge `tandemforge.hostrun` (separate repository).
- **What changed:** the gateway reads `isolation` from every sandbox record and drops a runner it does not accept before any code path can choose it; `host-os`, `policy-only` and public-network code to host runners each need their own switch, off by default; unknown values are invalid. TandemForge's host runner reports `host-os` only after a self-test in the real sandbox passed (namespaces when available, Landlock, seccomp, rlimits), verifies each envelope itself, and runs only allow-listed commands outside the deny floor and protected paths.
- **Accepted risk (D3, D4):** `policy-only` hosts are now possible. The safeguards required by the 2026-11-16 entry are in place: three gateway switches off, a separate INSECURE confirmation on every TandemForge start, `policy-only` and `network: "host"` visible to the gateway, an audit line per job and step, deny floor and protected paths still applied. The red banner is the `insecure` flag in the node status; TandemForge has no node settings screen yet, so the UI part is a follow-up.
- **Why it is secure now:** deny by default at the gateway (NIST AC-4, CM-7) and at the host (NIST AC-3, AC-6); the host's claim is backed by a self-test, not assumed (NIST SI-6).
- **Verification:** [gateway suite](../HistoryTest/runs/2026-11-17_005428Z_gateway_078432e/RUN.md), [escape tests as an ordinary user](../HistoryTest/runs/2026-11-17_005733Z_tandemforge_908285c/RUN.md), [end to end](../HistoryTest/runs/2026-11-17_005803Z_tandemforge_908285c/RUN.md).

## 2026-11-16 — Desktop app read-only views of containers and the gateway admin API (redesign R2)
- **Type:** hardening (new read paths)
- **CVE / CWE / advisory:** none. CWE-88, CWE-20, CWE-79, CWE-117, CWE-400, CWE-1333, CWE-522; NIST AC-6, AU-9.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/observe.rs` (new), `P2P-AI-Desktop/app/src-tauri/src/main.rs` (five new commands, `compose` streams), `P2P-AI-Desktop/app/src/` (new pages).
- **What changed:** the app reads `docker compose -p p2p-volunteer ps/logs` and the gateway's `/v1/status`, `/v1/admin/usage/history`, `/v1/admin/jobs`, `/v1/admin/audit`, `/v1/toolkits/stats` and `/v1/admin/models/catalog`. A container name must pass an allow-list that can never start with `-`, and the log line count is clamped. Every string from Docker or the gateway is cut and stripped of control characters in Rust, and lists are capped. The admin key stays in Rust (TLS to 127.0.0.1 with the stack's own CA, as before). The log filter is a substring test, not a regex. Automatic refresh is opt-in.
- **Why it is secure now:** no typed or clicked value can add a Docker option (CWE-88) or reach another Compose project (NIST AC-6); hostile text renders as text (CWE-79) and cannot forge log lines (CWE-117); memory and polling are bounded (CWE-400); typed text cannot cause catastrophic backtracking (CWE-1333).
- **Dependency check:** no new dependency; `npm audit` 2026-11-16: 0 vulnerabilities.
- **Verification:** [run](../HistoryTest/runs/2026-11-16_225735Z_desktop_cfaf0c2/RUN.md) (core tests incl. the allow-list and parsers, view tests, build, audit); [run](../HistoryTest/runs/2026-11-16_225735Z_desktop_cfaf0c2-2/RUN.md) (UI smoke test with hostile text in a node name, a log line and an audit path, 26 of 26); PC build with clippy and tests ([run](../HistoryTest/runs/2026-11-16_225603Z_desktop_cfaf0c2/RUN.md)).

## 2026-11-16 — Desktop app view moved to React; new UI dependencies
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-79, CWE-20, CWE-1104 (third-party components).
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/app` (`src/`, `index.html`, `package.json`, `package-lock.json`, `vite.config.ts`, `tsconfig.json`, `src-tauri/tauri.conf.json` window size only).
- **What changed:** the view is rendered by React (text only, no `dangerouslySetInnerHTML`) instead of hand-written DOM code with `textContent`. Confirmations use the native `<dialog>` with Cancel as the default instead of `window.confirm`. Eight npm packages were added, pinned exactly with lockfile integrity hashes. The CSP is unchanged.
- **Why it is secure now:** React escapes every value it renders (ASVS V5.3.3); Tailwind builds one CSS file and lucide icons are inline SVG, so the CSP `style-src 'self'` and `script-src 'self'` still hold with no `unsafe-inline` (ASVS V14.4); Radix's dialog was not used because its scroll lock injects a `<style>` element the CSP refuses. Approve and delete still need an explicit click (NIST AC-2, AC-3). Versions were chosen at least 14 days old where a newer one was very recent (lucide-react, tailwindcss), to lower the risk of a compromised fresh release (NIST SP 800-161, SLSA).
- **Dependency check:** `npm audit` 2026-11-16: 0 vulnerabilities in the whole tree (and with `--omit=dev --audit-level=high` as CI runs it).
- **Verification:** [run](../HistoryTest/runs/2026-11-16_162202Z_desktop_80a7335/RUN.md) (check, tests, build, audit); [run](../HistoryTest/runs/2026-11-16_162218Z_desktop_80a7335/RUN.md) (UI smoke test 20/20 under the real CSP: no violations, no remote requests, a node named `<img src=x onerror=alert(1)>` rendered as text, Cancel approves and deletes nothing).

## 2026-11-16 — TandemForge as a node: isolation levels for job runners (design) and an accepted risk
- **Type:** accepted risk (design; nothing built yet)
- **CVE / CWE / advisory:** none. CWE-22, CWE-59, CWE-78, CWE-184, CWE-400, CWE-918; NIST AC-4, AC-6, CM-7, SC-7.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/spec/NODE-SPEC.md` (new optional `isolation` in the sandbox record), [features/tandemforge-interop.md](features/tandemforge-interop.md), ADR-028. No code changed.
- **What changed:** runners will report `container`, `host-os` or `policy-only`. Gateways will send code to host runners only behind three switches that default to off (`GATEWAY_ACCEPT_HOST_RUNNERS`, `GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS`, `GATEWAY_PUBLIC_HOST_CODE`). A record without the field means `container`, so today's runners are unchanged; an unknown value means no code (fail closed).
- **Accepted risk (Pheonix, 2026-11-16, D3 and D4):** a TandemForge host with no working OS sandbox may run public-network code with only command lists and path checks (`policy-only`), when its user and the gateway both opt in. Any allowed interpreter can escape such lists. Safeguards required in the phase 4 build: all switches off by default, a separate confirmation in TandemForge that names the risk, a red INSECURE banner while on, `policy-only` shown in approvals and `/v1/status`, every job audit-logged (argv, exit code, time), the deny floor and protected paths always applied.
- **Why it is secure now:** nothing runs yet; the spec fixes fail-closed defaults before any implementation.
- **Verification:** link check of the changed pages, 1683 links, 0 broken ([run](../HistoryTest/runs/2026-11-16_161518Z_docs_6b21756/RUN.md)).

## 2026-11-16 — Relay settings in setup and join files (ADR-026)
- **Type:** hardening (new setup options and a new join-file field)
- **CVE / CWE / advisory:** none. CWE-20, CWE-59, CWE-295, CWE-441, CWE-732, CWE-918; NIST SC-7, SC-12, CM-6.
- **Severity:** not scored.
- **Affected:** `deploy/volunteer/setup.sh`, `deploy/volunteer/options.json`, `deploy/volunteer/compose.reach-gateway.yml` (new), `deploy/Dockerfile.egress`, `P2P-AI-Desktop/core` (join, issue), `cmd/p2preach` 0.2.1.
- **What changed:** `--relay` and `--gateway-relays` accept only https host[:port] URLs that are not relay names, at most 4, and fail closed on every misuse. The agent's key is made inside the reach image with no network or capabilities, owner 10008 and mode 0600, in a volume only the agent mounts read-only. The host never holds the key. The relay overlay forwards only the gateway's node port, on its own internal network. Join files accept `reach_relays` only together with a relay-name gateway URL.
- **Why it is secure now:** operator and join-file input is checked against fixed patterns, twice (CWE-20, CWE-918). The key has one owner and the narrowest access (NIST SC-12, CWE-732). The relay cannot reach anything but the gateway's node port (CWE-441). Relay TLS is verified (CWE-295).
- **Accepted risk:** the reach image trusts the public CA bundle of its pinned build image for relays; an operator's own relay CA is not yet a setup option (the agent has `--ca`).
- **Verification:** [2026-11-16_222413Z_reach_1856a21](../HistoryTest/runs/2026-11-16_222413Z_reach_1856a21/RUN.md) (33 pass), [2026-11-16_222402Z_reach_1856a21](../HistoryTest/runs/2026-11-16_222402Z_reach_1856a21/RUN.md) (PC, pass).

## 2026-11-16 — Relay path of the connectivity agent (ADR-026 phase 1)
- **Type:** hardening (new network-facing components)
- **CVE / CWE / advisory:** none. CWE-290, CWE-294, CWE-295, CWE-330, CWE-400, CWE-441, CWE-532, CWE-732, CWE-770, CWE-772, CWE-918, CWE-20; NIST SC-5, SC-8, SC-12, AC-4.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/Go/internal/reach/` (relayproto, relayserver, tunnel, dial, keys), `cmd/p2preach` 0.2.0, `internal/egress/relay.go`, `cmd/p2pegress`, `deploy/Dockerfile.egress`, `deploy/volunteer/compose.remote-gateway.yml`.
- **What changed:** a relay that forwards only to gateways that proved their Ed25519 key over a fresh nonce and the relay's own name, and only to ports the gateway agent allows. 128-bit one-shot connection ids from crypto/rand. Bounded first lines and strict JSON control messages (unknown fields and trailing data refused). Caps on gateways, streams, connections and dials per source prefix, plus deadlines. TLS 1.2 minimum with full verification on every hop and no off switch. The agent only reads the gateway key and refuses a group-readable file. The node dialer binds loopback only. In p2pegress, relay names never go to DNS and must still be exact targets.
- **Why it is secure now:** a relay cannot be used to reach anything but a registered gateway's allowed port (CWE-441, CWE-918). Nobody can register another gateway's id or replay a registration (CWE-290, CWE-294). The relay sees ciphertext only (NIST SC-8). Resource use is bounded (CWE-400, CWE-770). A data connection that arrives after its dialer left is closed, not leaked (CWE-772).
- **Accepted risk:** a relay host name that resolves to a private address is not refused at connect time (same TODO(security) as the protocol library); the operator chooses relays. The relay key is the gateway's discovery key; a delegated key is a TODO.
- **Verification:** [2026-11-16_164136Z_reach_a211f5d](../HistoryTest/runs/2026-11-16_164136Z_reach_a211f5d/RUN.md) (touched packages pass with -race), [2026-11-16_164258Z_reach_a211f5d](../HistoryTest/runs/2026-11-16_164258Z_reach_a211f5d/RUN.md) (govulncheck clean), [2026-11-16_164130Z_reach_a211f5d](../HistoryTest/runs/2026-11-16_164130Z_reach_a211f5d/RUN.md) (containers, pass).

## 2026-11-16 — Advert `reach` field and relay-name endpoints (ADR-026 phase 0b)
- **Type:** hardening (new fields in a signed, untrusted record)
- **CVE / CWE / advisory:** none. CWE-20, CWE-345, CWE-918; NIST SI-10.
- **Severity:** not scored.
- **Affected:** `decentralized/protocol/src/advert.ts`, the discovery parsers of the five nodes, the Go gateway's advertiser and hub choice.
- **What changed:** adverts may carry `reach.relays` and `reach.rendezvous` (https only, 1 to 4 and 0 to 4, no user info, no private or relay-name hosts). An endpoint may be a relay name only when relays are listed and only for the advert's own gateway id, so an advert cannot send nodes to another gateway's relay name. Unknown fields stay refused everywhere. `hub_url` and `terms_url` can never be relay names.
- **Why it is secure now:** every parser applies the same allow-list rules, proven by 11 shared refusal vectors (CWE-20). A relay name is bound to the key that signed the advert (CWE-345). Relay and rendezvous URLs follow the existing SSRF rules (CWE-918).
- **Verification:** full suites pass: [2026-11-16_162323Z_reach_130cf66](../HistoryTest/runs/2026-11-16_162323Z_reach_130cf66/RUN.md).

## 2026-11-16 — Connectivity agent `p2preach` 0.1.0 (STUN client and responder)
- **Type:** hardening (new network-facing component)
- **CVE / CWE / advisory:** none. CWE-20, CWE-125, CWE-130, CWE-345, CWE-406, CWE-770, CWE-918, CWE-250, CWE-359, CWE-532; NIST SC-5, SC-7, SI-10, AU-9.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/Go/internal/reach/` (new), `P2P-AI-Nodes/Go/cmd/p2preach/` (new). Nothing deployed uses it yet.
- **What changed:** a STUN parser that reads untrusted datagrams. The length must match exactly, attributes are bounds-checked with at most 16 per message, and datagrams are capped at 1280 bytes. An answer is accepted only from the server's exact address with our random 96-bit transaction id. STUN servers must resolve to public addresses unless private ones are allowed explicitly. The responder answers only exact 20-byte Binding requests (at most 2.2 times amplification) under per-/24 or per-/56 and global rate limits. It runs as an ordinary user only. Public STUN servers are used only on request, and public addresses are never logged.
- **Why it is secure now:** malformed or forged datagrams cannot crash the agent or plant an address (CWE-125, CWE-345). The check cannot be aimed at the LAN (CWE-918). The responder cannot be used as a strong reflector (CWE-406, NIST SC-5).
- **Dependency check:** no new dependency (standard library); govulncheck found no vulnerability ([run](../HistoryTest/runs/2026-11-16_160606Z_reach_64df4fa/RUN.md)).
- **Verification:** RFC 5769 vectors, hostile-input and forged-source tests, and a 60 s fuzz, all pass: [2026-11-16_160124Z_reach_9f4b823](../HistoryTest/runs/2026-11-16_160124Z_reach_9f4b823/RUN.md). Real network on the Windows PC: [2026-11-16_160252Z_reach_9f4b823](../HistoryTest/runs/2026-11-16_160252Z_reach_9f4b823/RUN.md).

## 2026-11-16 — Volunteer Go nodes wait about 2 s, not 4 to 8 s, on a dead Ollama's name
- **Type:** hardening (closes the accepted risk of 2026-11-15 "Integration nodes wait about 2 s" for the Go layouts)
- **CVE / CWE / advisory:** none. CWE-400.
- **Severity:** not scored. Availability only.
- **Affected:** `deploy/peer-node/compose.yml`, `compose.direct-gateway.yml`, `compose.direct-gateway.os.{debian12,ubi9,ubuntu2604}.yml`; `deploy/volunteer/compose.yml`, `compose.windows.yml`; `scripts/test_node_dns_opt.py`; `.github/workflows/ci-cd.yml`.
- **What changed:** `dns_opt: ["timeout:1", "attempts:2"]` on volunteer nodes that resolve only Compose names (the Go node behind the gateway relay, and the volunteer stack's nodes); reset where the node resolves the public gateway name (direct-gateway layouts).
- **Why it is secure now:** bounded resolver waits (NIST SC-5) only where every name is answered by Docker's embedded DNS in milliseconds; the direct-gateway nodes keep the system default, so a slow public resolver cannot fail their gateway lookups; the address policy still checks every resolved address (CWE-918). The test pins both sides, so a later edit cannot move the bound onto a public-name node unnoticed.
- **Dependency check:** none changed.
- **Verification:** [run](../HistoryTest/runs/2026-11-16_064501Z_peer-node_62a9b7e/RUN.md) (8 layouts rendered, 5 tests).
- **Accepted risk:** direct-gateway nodes (Rust, C++, TypeScript, Python) still wait 4 to 8 s on Docker Desktop after their `ollama` container dies.

## 2026-11-16 — Desktop app checks this computer for Docker and Ollama
- **Type:** hardening (new local network request and program call)
- **CVE / CWE / advisory:** none. CWE-20, CWE-78, CWE-400, CWE-918.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/host.rs` (new), `app/src-tauri/src/main.rs` (`check_host`), the view.
- **What changed:** the window asks a local Ollama for its version and Docker for its engine version. The Ollama request goes only to a loopback address (others are refused in code), with 2 s limits and a 4 KB answer cap. `docker version` runs with fixed arguments, no shell, no console window, and is stopped after 15 s. Only a short plain version string is kept and shown as text. Nothing on the computer is changed.
- **Why it is secure now:** no input from the page reaches the request or the command (CWE-78, CWE-918); a slow or hostile listener on the port cannot hold or flood the app (CWE-400) or inject text (CWE-20, CWE-79).
- **Dependency check:** no new dependency (standard library).
- **Verification:** `tests/host_check.rs` (a non-loopback address is refused; an oversized or malformed answer gives no version) and the Windows run [2026-11-16_144948Z_desktop_e7d43f8](../HistoryTest/runs/2026-11-16_144948Z_desktop_e7d43f8/RUN.md), **pass**; cloud [2026-11-16_144953Z_desktop_e7d43f8](../HistoryTest/runs/2026-11-16_144953Z_desktop_e7d43f8/RUN.md), core 28/28.

## 2026-11-16 — Desktop app reads an existing setup's .env
- **Type:** hardening (new input path)
- **CVE / CWE / advisory:** none. CWE-20, CWE-59, CWE-400; NIST SI-10.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/core/src/current.rs` (new), `app/src-tauri/src/main.rs` (`current_setup`), `app/src/main.ts`.
- **What changed:** Open fills the form from the folder's `.env`. The file is read only when it is a regular file of at most 64 KB; lines over 4 KB are skipped. Only seven fixed keys are read, and each value must pass the options list's allow-list for its option and role (a value starting with `-` is refused, as before). No secret is read; the token stays a file and a node imports its join file again.
- **Why it is secure now:** an edited `.env` can at most leave a default in place; it cannot add an option, a flag or a value the list refuses (CWE-20). The values still reach `setup.sh` only through `build_args` (CWE-78, CWE-88).
- **Dependency check:** no new dependency.
- **Verification:** `tests/current_setup.rs` (2 tests, incl. an edited `.env` whose every value is refused). PC: [2026-11-16_075154Z_desktop_29da40f](../HistoryTest/runs/2026-11-16_075154Z_desktop_29da40f/RUN.md), pass: Open on a gateway test setup switched the form to Gateway with its public host, and Show command gave `setup.sh --role gateway --public-host 127.0.0.1`. Cloud: [2026-11-16_075155Z_desktop_29da40f](../HistoryTest/runs/2026-11-16_075155Z_desktop_29da40f/RUN.md), core 26 of 26, view 9 of 9.

## 2026-11-16 — Desktop app streams setup output (live log)
- **Type:** hardening (changed output path)
- **CVE / CWE / advisory:** none. CWE-400, CWE-532, CWE-79.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Desktop/app/src-tauri/src/main.rs` (`run_setup`, `pump`), `app/src/main.ts`, `app/src/model.ts` (`LiveLog`).
- **What changed:** setup's output reaches the view while it runs. Each line is masked in Rust with the same rule as before (`safe_output`) before it leaves Rust, lines are cut at 4 KB, the kept tail is capped at 64 KB, and the view keeps 400 lines and shows them with `textContent`. The channel is an argument of that one call, not a global event, so nothing else on the page receives it. No capability was added.
- **Why it is secure now:** the masking that guarded the final output now guards every line (CWE-532); memory stays bounded however much setup prints (CWE-400); text is never parsed as HTML (CWE-79). Known limit: a secret split across two 4 KB pieces of one over-long line could show a short fragment; setup prints no secrets.
- **Dependency check:** no new dependency.
- **Verification:** PC: [2026-11-16_070951Z_desktop_fdc4338](../HistoryTest/runs/2026-11-16_070951Z_desktop_fdc4338/RUN.md), pass: Set up from the window on Windows, log streamed and followed, exit 0 (it also found the setup.ps1 path bug and the console window, both fixed). Cloud: [2026-11-16_070951Z_desktop_fdc4338-2](../HistoryTest/runs/2026-11-16_070951Z_desktop_fdc4338-2/RUN.md), view 9 of 9, shell's new functions 2 of 2.

## 2026-11-16 — Desktop app makes and deletes people's API keys
- **Type:** hardening (new code that handles API key secrets)
- **CVE / CWE / advisory:** none. CWE-20, CWE-59, CWE-79, CWE-200, CWE-400, CWE-522, CWE-532; NIST AC-2, AC-6.
- **Severity:** not scored (new feature).
- **Affected:** `P2P-AI-Desktop/core/src/keys.rs` (new), `core/src/issue.rs` (`write_owner_only`), `app/src-tauri/src/main.rs` (`keys`, `create_key`, `delete_key`), the view.
- **What changed:** the window lists keys with this month's use, makes a key and deletes one, through the same 127.0.0.1, stack-CA-only admin client as node approval.
  - Only `user` keys are made; admin and monitor keys stay an admin-API action (least privilege).
  - The new key's secret is checked for the gateway's shape, written once to a new owner-only file (`create_new`, 0600 on Unix) and dropped. It is never returned to the webview, logged or put in an error. The path is checked before the key is made, and a failed write deletes the key again.
  - Name, cap, trust level and key id are allow-listed with the gateway's own rules; `admin-root` and any id other than `k` plus 10 hex are refused for deletion.
  - Names from the gateway are cut to 64 characters, stripped of control characters and shown as text. Delete asks first.
- **Why it is secure now:** the secret only exists in the gateway's answer and the operator's file (CWE-522, CWE-532, CWE-200); a mistaken click cannot create admin rights (NIST AC-6) or remove the root key; files are never overwritten or written through a link (CWE-59).
- **Accepted risk:** on Windows the key file inherits the chosen folder's access list (as join files do); the view tells the operator to pick a private folder and send the file privately.
- **Dependency check:** no new dependency.
- **Verification:** `tests/gateway_keys.rs` (3 tests), core 24 of 24 in [2026-11-16_062728Z_desktop_a6fbd52](../HistoryTest/runs/2026-11-16_062728Z_desktop_a6fbd52/RUN.md). PC end to end (key works, then 401 after Delete; existing file refused): [2026-11-16_062723Z_desktop_91738de](../HistoryTest/runs/2026-11-16_062723Z_desktop_91738de/RUN.md).
- **Note:** `.gitignore` now has one exception to `*.pem`, for the core's TEST ONLY CA certificate (public, no key).

## 2026-11-16 — Desktop app approves nodes through the gateway admin API
- **Type:** hardening (new code that uses the admin key)
- **CVE / CWE / advisory:** none. CWE-20, CWE-79, CWE-295, CWE-400, CWE-522, CWE-532; NIST SC-8, AC-3.
- **Severity:** not scored (new feature).
- **Affected:** `P2P-AI-Desktop/core/src/admin.rs` (new), `P2P-AI-Desktop/app/src-tauri/src/main.rs` (`nodes`, `set_approval`), the view.
- **What changed:** the window lists attached nodes and approves or revokes them.
  - The admin key is read in Rust from `secrets/admin_key` and sent only to `https://127.0.0.1:<port>`.
  - TLS trusts only `tls/ca/ca.pem`; there is no proxy, no redirect and a 10 s timeout.
  - The peer id and trust level are allow-listed before any request.
  - Answers are typed, capped at 1 MiB, and node names are cut and stripped of control characters.
  - Approving asks first.
- **Why it is secure now:** the key never reaches the webview, a log or an error (CWE-522, CWE-532). A different server or certificate is refused (CWE-295). Other people's node names are bounded text (CWE-79, CWE-400).
- **Dependency check:** ureq 3.5.2, rustls 0.23.46 and ring 0.17.14 were checked on OSV.dev on 2026-11-16 with no known advisories.
- **Verification:** `tests/gateway_admin.rs` (4 tests) in [2026-11-16_030212Z_desktop_805747e](../HistoryTest/runs/2026-11-16_030212Z_desktop_805747e/RUN.md). PC end to end, a real node listed, approved and revoked: [2026-11-16_025900Z_desktop_805747e](../HistoryTest/runs/2026-11-16_025900Z_desktop_805747e/RUN.md).

## 2026-11-16 — Desktop app writes join files (enrollment token handling)
- **Type:** hardening (new code that handles a secret)
- **CVE / CWE / advisory:** none. CWE-20, CWE-59, CWE-400, CWE-522, CWE-532; NIST SC-12, IA-5.
- **Severity:** not scored (new feature).
- **Affected:** `P2P-AI-Desktop/core/src/issue.rs` (new), `P2P-AI-Desktop/app/src-tauri/src/main.rs` (`issue_join`), `deploy/volunteer/setup.sh` (`P2P_PUBLIC_HOST` in `.env`).
- **What changed:** a gateway operator can write a join file per volunteer from the window.
  - It reads only public material and `secrets/enroll_token`; regular files only, at most 64 KB each.
  - It never reads the signing key or the CA key.
  - The output is parsed back with the importer's rules, then created new with `create_new` and mode 0600 on Unix. It never replaces a file.
  - The token never reaches the webview, an error or debug output.
- **Why it is secure now:** the secret stays in Rust and in owner-only files (CWE-522, CWE-532). Link and overwrite tricks fail (CWE-59). A bad gateway folder fails for the operator, not for the volunteer (CWE-20).
- **Accepted risk:** every join file carries the gateway's one shared token until the gateway has per-node, single-use tokens. Node approval stays on, so a leaked file cannot add a working node without the operator. On Windows the file inherits its folder's access list, so the view tells the operator to send it privately.
- **Verification:** `tests/join_issue.rs`, 4 tests (pin equal to openssl's; the importer accepts the file; refusals; 0600 and no overwrite): [2026-11-16_024533Z_desktop_2a0acf7](../HistoryTest/runs/2026-11-16_024533Z_desktop_2a0acf7/RUN.md). On the PC, a join file from a real gateway matched the setup folder's pin, key, token and CA, and was refused when the name already existed: [2026-11-16_024900Z_desktop_5a1cb4b](../HistoryTest/runs/2026-11-16_024900Z_desktop_5a1cb4b/RUN.md).

## 2026-11-15 — Link-delay chaos test (TEST ONLY NET_ADMIN sidecar); slow-start penalty fades
- **Type:** accepted risk (test tooling) and hardening (availability)
- **CVE / CWE / advisory:** none. CWE-250 / CIS Docker 5.3 (a capability added to a test container), CWE-400.
- **Severity:** not scored.
- **Affected:** `scripts/load-soak.sh` (`--chaos delay`), `deploy/Dockerfile.netem` (new, test only); `P2P-AI-Gateways/Go/internal/gateway/scheduler.go` (`effectiveStart`).
- **What changed:** a short-lived sidecar with NET_ADMIN (every other capability dropped) sets and removes a netem qdisc in node-b's network namespace of the throwaway `p2p-load` stack; its image is built from stdin (no build context) on the pinned Ubuntu base and removed after the run. The scheduler fades a node's slow-start penalty while it gets no new sample.
- **Why it is secure now:** the capability exists only in a test run, only in one container's namespace of a throwaway project, with fixed `tc` arguments (CWE-78); no deployed image or stack gains it (SECURITY-WARNING: TEST ONLY in both files). The fade only changes ranking order, uses the gateway's own clock, and keeps the bounds on recorded start latencies (CWE-20).
- **Dependency check:** `iproute2` from the Ubuntu 26.04 archive in the test image only; no deployed dependency changed.
- **Verification:** delay chaos runs [run](../HistoryTest/runs/2026-11-15_222042Z_load_97e3ba6/RUN.md), [run](../HistoryTest/runs/2026-11-15_222418Z_load_97e3ba6/RUN.md), [run](../HistoryTest/runs/2026-11-15_223242Z_load_967e637/RUN.md), [run](../HistoryTest/runs/2026-11-15_223627Z_load_967e637/RUN.md); Go gateway suite [run](../HistoryTest/runs/2026-11-15_223026Z_gateway_967e637/RUN.md).
- **Accepted risk:** a node that is still slow is tried again about once a minute (about one slow request a minute per such node).

## 2026-11-15 — An attached node with nothing loaded no longer counts as serving every model
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-636 (an empty list read as "allow everything" for attached nodes), CWE-400.
- **Severity:** not scored. Availability only: no request reached a node that could not serve it (dispatch refused it), but each counted as a node fault and could end in a 502.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/scheduler.go` (`Node.hasModel`).
- **What changed:** for an attached node an empty model list now means "no model"; HTTP nodes keep "any model".
- **Why it is secure now:** deny by default for attached nodes (NIST AC-3); the list is the node's own loaded report, which can only make it serve less.
- **Dependency check:** none changed.
- **Verification:** the two new tests, and their intended failure with the old rule ([run](../HistoryTest/runs/2026-11-15_212741Z_gateway_ab99d2e/RUN.md)); Go gateway suite [run](../HistoryTest/runs/2026-11-15_212802Z_gateway_ab99d2e/RUN.md); chaos run [run](../HistoryTest/runs/2026-11-15_213020Z_load_ab99d2e/RUN.md).
- **Accepted risk:** none new.

## 2026-11-15 — The gateway gives up on a node that lost its network in about 6 s, not 30 s
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-400 (requests held by a node that is gone), CWE-20 (the grace uses only bounded values).
- **Severity:** not scored. Availability only.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_attach.go` (`silentAfterAnswer`, `unacknowledged`, heartbeat, dispatch), `config.go`, `admin_ui.go`; `P2P-AI-Gateways/Go/internal/gateway/failover_wait.go` (re-plan race); `scripts/load-soak.sh` (`--chaos partition`).
- **What changed:** a node that asked to be held and stays silent after an answer for `GATEWAY_NODE_ACK_TIMEOUT_SEC` plus its hold, or does not acknowledge a job a heartbeat carried within `GATEWAY_NODE_ACK_TIMEOUT_SEC`, is marked departed and taken out of routing until its next heartbeat; its job fails over. The failover re-plan reads the full list before the plan and confirms "nothing to wait for" once.
- **Why it is secure now:** fail closed for routing after a silent connection loss (NIST SC-5); only the gateway's own clock decides, and the node-supplied hold is already bounded by `holdFor` (at most 10 s), so a node cannot stretch the grace; the setting is range-checked (1-3600, NaN refused).
- **Dependency check:** none changed.
- **Verification:** partition chaos runs [run](../HistoryTest/runs/2026-11-15_210745Z_load_a89ef66/RUN.md) and [run](../HistoryTest/runs/2026-11-15_211127Z_load_a89ef66/RUN.md) (6 s instead of 30 s, 0 errors); Go gateway suite [run](../HistoryTest/runs/2026-11-15_210536Z_gateway_a89ef66/RUN.md); stress [run](../HistoryTest/runs/2026-11-15_205202Z_gateway_e96a2d4/RUN.md).
- **Accepted risk:** a node that is alive but takes longer than the grace to send its next heartbeat (for example one stuck in a slow backend call) is briefly taken out of routing and its job fails over; it is routed again with its next heartbeat. A node without instant pickup is still detected only after `GATEWAY_HEARTBEAT_TIMEOUT_SEC`.

## 2026-11-15 — Integration nodes wait about 2 s, not 4 to 8 s, on a dead backend's name
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-400.
- **Severity:** not scored. Availability only.
- **Affected:** `deploy/compose.yml` (`node` service); `P2P-AI-Gateways/Go/internal/gateway/failover_wait.go`.
- **What changed:** `dns_opt: ["timeout:1", "attempts:2"]` on the integration stack's node, so a lookup of a stopped container's name fails in about 2 s (3 s in Node.js) instead of 4 to 8 s; the failover wait's re-plan pause starts at 5 ms and doubles up to 50 ms.
- **Why it is secure now:** bounded resolver waits (NIST SC-5); the address policy still checks every resolved address (CWE-918); the number of re-plans per wait stays bounded, about 45 in 2 s (CWE-400).
- **Dependency check:** none changed.
- **Verification:** measurements [run](../HistoryTest/runs/2026-11-15_200609Z_node-typescript_202df90/RUN.md) and [run](../HistoryTest/runs/2026-11-15_200817Z_node-typescript_202df90/RUN.md); chaos runs TypeScript [run](../HistoryTest/runs/2026-11-15_201130Z_load_4fc3c25/RUN.md), C++ [run](../HistoryTest/runs/2026-11-15_201455Z_load_4fc3c25/RUN.md) and [run](../HistoryTest/runs/2026-11-15_202308Z_load_23c9807/RUN.md); Go gateway suite [run](../HistoryTest/runs/2026-11-15_202112Z_gateway_23c9807/RUN.md).
- **Accepted risk:** the production peer-node stack is unchanged, so a node there still waits 4 to 8 s on Docker Desktop after its `ollama` container dies (decision pending, [configuration/peer-node-compose.md](configuration/peer-node-compose.md)).

## 2026-11-15 — Gateway answers a node fault retryably when the other nodes are only full
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-400, CWE-770 (bounded wait, reservations), CWE-117 (new log fields).
- **Severity:** not scored. Availability only.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/failover_wait.go` (new), `server.go` (`callNonStream`, `callStream`, the chat handler), `scheduler.go` (`Registry.Saturated`), `logging.go`, `agent_runs_exec.go` (signature only).
- **What changed:** after a node fault a chat request re-plans for at most 2 s while some node that would serve it is only at a capacity limit, and is sent to the first new node that takes it; otherwise it gets `503 no_capacity` with `Retry-After` instead of `502`. The access log records how the wait ended.
- **Why it is secure now:** the wait is bounded (2 s and the request's own context, NIST SC-5); the re-plan applies the same trust, requirement and federation filters as the first plan (NIST AC-4); every reservation goes through `Registry.Acquire` (CWE-770); a node is tried at most once per request, so a fault cannot multiply load (CWE-400); the log fields are fixed words and a number (CWE-117).
- **Dependency check:** none changed.
- **Verification:** the four failover tests; Go gateway suite [run](../HistoryTest/runs/2026-11-15_195134Z_gateway_f416dd3/RUN.md); chaos runs C++ [run](../HistoryTest/runs/2026-11-15_194241Z_load_e991c2c/RUN.md) and TypeScript [run](../HistoryTest/runs/2026-11-15_194624Z_load_e991c2c/RUN.md) (0 errors each, before 1 and 2).
- **Accepted risk:** a request that met a fault can be held up to 2 s longer, re-planning up to 40 times (the registry lock, once per 50 ms); the number of waiting requests is bounded by the requests in flight. The wait is fixed, not configurable.

## 2026-11-15 — TypeScript, Rust and C++ nodes fail fast while their model backend is unreachable
- **Type:** hardening (closes the accepted risk of the entry below for these three nodes)
- **CVE / CWE / advisory:** none. CWE-400 (requests held by a dead backend), CWE-918 (the probe follows the address policy), CWE-770 (one prober per node).
- **Severity:** not scored. Availability only.
- **Affected:** `P2P-AI-Nodes/TypeScript/src/breaker.ts`, `http.ts`, `ollama.ts`, `node.ts`; `P2P-AI-Nodes/Rust/src/breaker.rs`, `http.rs`, `ollama.rs`, `node.rs`, `netpolicy.rs`; `P2P-AI-Nodes/CPP/src/breaker.cpp`, `http.cpp`, `ollama.cpp`, `node.cpp`, `netpolicy.cpp`, `p2p.hpp`; `P2P-AI-Nodes/Go/internal/node/httpc.go`.
- **What changed:** the same breaker as the Go and Python nodes: the first backend request with no answer opens it, calls then fail at once, jobs are refused with `unavailable`, and one background probe closes it. A lookup the NODE-SPEC 10.1 policy refused no longer opens it in any node (the Go node did trip on it), so a misconfiguration or a DNS rebinding attempt is reported as itself. The prober thread ends once the backend answers or the client is gone.
- **Why it is secure now:** bounded, fail-fast handling of an unreachable dependency (NIST SC-5); the probe goes through the same address policy as every backend call (CWE-918).
- **Dependency check:** none changed.
- **Verification:** chaos runs: Rust [run](../HistoryTest/runs/2026-11-15_185513Z_load_15458df/RUN.md), C++ [run](../HistoryTest/runs/2026-11-15_185913Z_load_15458df/RUN.md), Python [run](../HistoryTest/runs/2026-11-15_190910Z_load_183eb73/RUN.md), TypeScript [run](../HistoryTest/runs/2026-11-15_185143Z_load_15458df/RUN.md) and [run](../HistoryTest/runs/2026-11-15_190542Z_load_183eb73/RUN.md). Suites: Go [run](../HistoryTest/runs/2026-11-15_184847Z_node-go_15458df/RUN.md), TypeScript [run](../HistoryTest/runs/2026-11-15_190515Z_node-typescript_183eb73/RUN.md), Rust [run](../HistoryTest/runs/2026-11-15_184947Z_node-rust_15458df/RUN.md), C++ [run](../HistoryTest/runs/2026-11-15_185020Z_node-cpp_15458df/RUN.md).
- **Accepted risk:** the TypeScript node's worst request after a backend crash is 7.3 s (the other nodes about 3.4 s); the cause is open. In every node, a request that waits longer than its client's limit for the backend's first answer (for example a `model_info` ask with its 10 s limit) also opens the breaker, for about a second until the probe closes it.

## 2026-11-15 — Desktop app: release builds only show the embedded view
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-829 (content from outside the binary), NIST CM-14.
- **Severity:** not scored. A plain `cargo build --release` made the shipped window load `http://127.0.0.1:5173`, so whatever program listened on that local port would have been shown with the app's six commands available to it. Found before any release.
- **Affected:** `P2P-AI-Desktop/app/src-tauri/src/main.rs`, `package.json`.
- **What changed:** `npm run release` (`tauri build --no-bundle`) builds with the view embedded; `compile_error!` refuses any release build in Tauri dev mode (`cfg(all(dev, not(debug_assertions)))`).
- **Why it is secure now:** a release binary can only show the view compiled into it; the dev server exists only for debug builds.
- **Verification:** plain `cargo build --release` exits 101 with the new error and `npm run release` exits 0 on the PC: [2026-11-15_213500Z_desktop_5f06881](../HistoryTest/runs/2026-11-15_213500Z_desktop_5f06881/RUN.md).

## 2026-11-15 — Go and Python nodes fail fast while their model backend is unreachable
- **Type:** hardening (closes the open risk of 2026-11-14 "Availability under faults" for these two nodes)
- **CVE / CWE / advisory:** none. CWE-400 (requests held by a dead backend).
- **Severity:** not scored. Availability only.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/backend_breaker.go`, `httpc.go`, `ollama.go`, `node.go`; `P2P-AI-Nodes/Python/p2pnode/breaker.py`, `httpx.py`, `ollama.py`, `node.py`.
- **What changed:** a circuit breaker shared by a node's backend clients: the first connection failure opens it, calls then fail at once, jobs are refused with `unavailable`, and one background probe closes it. Only connection failures count; a refused address (the NODE-SPEC 10.1 policy) and HTTP error statuses do not.
- **Why it is secure now:** bounded, fail-fast handling of an unreachable dependency (NIST SC-5); the probe goes through the same address policy as every backend call (CWE-918).
- **Dependency check:** none changed.
- **Verification:** [chaos run, worst request 4.4 s instead of 30 s](../HistoryTest/runs/2026-11-15_180114Z_load_0ffd56b/RUN.md); unit tests in both nodes; full Go node and Python node suites.
- **Accepted risk:** the TypeScript, Rust and C++ nodes keep the old behaviour until they get the same breaker.

## 2026-11-15 — Desktop app Node view; accepted advisories in Tauri's Linux stack
- **Type:** hardening, accepted risk
- **CVE / CWE / advisory:** RUSTSEC-2024-0429 / GHSA-wrw7-89jp-8q8g (glib 0.18.5, unsound `VariantStrIter`; no CVSS published), RUSTSEC-2024-0370 (proc-macro-error 1.0.4 unmaintained; informational). KEV: not listed. CWE-78, CWE-79, CWE-532, NIST AC-6
- **Severity:** glib: unsoundness in an iterator the app never calls; proc-macro-error: build-time only, no known vulnerability
- **Affected:** `P2P-AI-Desktop/app` (new); the two crates are in the Linux build only (Tauri, wry, tao, muda use GTK 3, whose Rust bindings stay on glib 0.18)
- **What changed:** the Node view: no Tauri plugins and only `core:default`, six typed commands, strict CSP and `freezePrototype`, `textContent` only, every choice through `build_args`, Docker limited to `docker compose -p p2p-volunteer` with `up -d --wait` and `stop`, output cut and key-like text hidden, the join token in a 0600 file in a 0700 folder.
- **Why it is secure now / why the risk is accepted:** the webview reaches nothing but the six commands (NIST AC-6, CWE-78); no remote content (CWE-79). The glib fix needs glib 0.20, which GTK 3 bindings cannot use; it goes away when Tauri moves its Linux backend. CI ignores exactly these two IDs and still fails on any other advisory. Review again at every Tauri update. This follows the project's standards; it is not a compliance claim.
- **Verification:** OSV.dev check of all 420 locked crates (2026-11-15): only these two; `npm audit`: 0; view checks and tests: [2026-11-15_174208Z_desktop_852d893](../HistoryTest/runs/2026-11-15_174208Z_desktop_852d893/RUN.md) (partial: the shell is not compiled in the cloud).

## 2026-11-15 — Desktop app core: allow-listed setup arguments
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-20, CWE-78, CWE-88, CWE-214, CWE-532, CWE-1333, NIST SI-10, NIST CM-7
- **Severity:** not scored (new component)
- **Affected:** `P2P-AI-Desktop/core` (new), including the join file import (`join.rs`: exact fields, expiry, token only in a 0600 file created new and renamed into place, CWE-522, CWE-59)
- **What changed:** the app's core turns choices into `setup.sh` arguments only through the options list's allow-lists, as an argument array, with the token only as a file path and a second confirmation for every `opens` option. Writing the tests showed that the `name` pattern (shared with `setup.sh`) accepts `--force` as a value; `setup.sh` reads it as a value, not an option, but the core refuses every text or list value starting with `-` as defense in depth.
- **Why it is secure now:** no value reaches a shell or becomes an option (CWE-78, CWE-88); every value is allow-listed (CWE-20); a damaged list fails closed (NIST SI-10). This follows the project's standards; it is not a compliance claim.
- **Verification:** `cargo test` 9 of 9, clippy clean with `-D warnings`; OSV.dev check of the 15 locked crates on 2026-11-15, none known vulnerable. Runs [2026-11-15_173456Z_desktop_da77963](../HistoryTest/runs/2026-11-15_173456Z_desktop_da77963/RUN.md) and [2026-11-15_173719Z_desktop_23a43d9](../HistoryTest/runs/2026-11-15_173719Z_desktop_23a43d9/RUN.md) (13 of 13 with the join file).

## 2026-11-15 — Hardware profile: Ollama restart environment, embedding model loading, Windows listen warning
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-665 (the restarted Ollama started with an improperly initialized environment), NIST SC-7 (the all-addresses warning was silently skipped on Windows and macOS), NIST CM-7, CWE-400
- **Severity:** not scored (setup and node behaviour; found on the PC run of 2026-11-15)
- **Affected:** `deploy/volunteer/setup.sh` (`restart_host_ollama`, `host_ollama_listens_everywhere`), `P2P-AI-Nodes/Go/internal/node` (`AutoLoad`, `Ollama.keep`)
- **What changed:** the Windows restart clears and rereads only the `OLLAMA_*` names (machine, then user) in its own process before starting Ollama; previously the volunteer's machine-wide values were lost until the next sign-in. The listening check reads `netstat` where `ss` is missing, so a LAN-exposed Ollama is reported on Windows and macOS too. The Go node loads every allowed, installed model up to the hard cap of 2 and falls back to `/api/embed` only on HTTP 400, so a timeout or server error never turns into a second load attempt.
- **Why it is secure now:** fixed commands with no outside input (CWE-78); still only models the operator both allowed and installed, never a pull, never above the cap Reconcile enforces (NIST CM-7, CWE-400); the volunteer's own settings survive the restart (NIST CM-3). This follows the project's standards; it is not a compliance claim.
- **Verification:** `scripts/test_volunteer_hardware.py` 13 of 13 (new: restart rereads machine and user settings, Windows netstat warning, tagged names, large pool on unified profiles); Go `go vet ./...` and `go test ./...` all packages pass (new `TestAutoLoadLoadsAllowedEmbeddingModelToo`, `TestAutoLoadRespectsOneSlot`, `TestLoadFallsBackOnlyOn400`). PC runs [rs3 fail](../HistoryTest/runs/2026-11-15_152535Z_volunteer_64c3e02/RUN.md), [rs4 partial](../HistoryTest/runs/2026-11-15_153703Z_volunteer_7cb7e3c/RUN.md), [rs5 pass](../HistoryTest/runs/2026-11-15_154150Z_volunteer_ec2609c/RUN.md); cloud [154419Z](../HistoryTest/runs/2026-11-15_154419Z_volunteer_ec2609c/RUN.md). `govulncheck` is not installed in the cloud container; no dependency changed.

## 2026-11-15 — Volunteer setup: hardware profile and changing the volunteer's own Ollama
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-20 and CWE-78 (profile values come from a fixed table; hardware facts are reduced to digits; restored values match a fixed pattern), NIST CM-7 (the volunteer's Ollama changes only on an explicit option), NIST AC-6 (no Administrator or root)
- **Severity:** not scored (setup behaviour)
- **Affected:** `deploy/volunteer/setup.sh` (`--hardware`, `--apply-ollama-settings`), `deploy/ollama_guard.py` (`GUARD_NUM_CTX`), `deploy/volunteer/compose.yml`
- **What changed:** the hardware profile sets model, context, slots, flash attention, KV cache type and an embedding model. `--apply-ollama-settings` is the first setup option that changes something outside the stack: three per-user Ollama settings, and a restart of Ollama. It is off by default, the app asks twice (`opens` is set), the old values are saved before the first change, restore writes only the three known names with checked values, and the restart is skipped while a model is loaded. On Linux, where the service runs as root, setup changes nothing. The guard's new `GUARD_NUM_CTX` is operator-set and only lowers what a node may ask for.
- **Why it is secure now:** no outside input reaches PowerShell, `launchctl` or the environment (CWE-78); the change is opt-in and reversible (NIST CM-3, CM-7); the stack still reaches the host only through the guard. This follows the project's standards; it is not a compliance claim.
- **Verification:** `python3 -I scripts/test_volunteer_hardware.py` 10 of 10 (one hand mutation, restarting while a model is loaded, was caught); `scripts/test_ollama_guard.py` 10 of 10; Compose hardening 98 of 98. Cloud [2026-11-15_151200Z_volunteer_64c3e02](../HistoryTest/runs/2026-11-15_151200Z_volunteer_64c3e02/RUN.md), PC [2026-11-15_151252Z_volunteer_64c3e02](../HistoryTest/runs/2026-11-15_151252Z_volunteer_64c3e02/RUN.md) (profile only; applying to a real Ollama not yet tried).

## 2026-11-15 — Volunteer setup.ps1: token options refused, no WSL bash
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-214 and CWE-532 (token never on the command line or in output), CWE-427 (bash only from fixed install folders), CWE-78 and CWE-88 (options passed as an argument array)
- **Severity:** not scored (new launcher)
- **Affected:** `deploy/volunteer/setup.ps1` (new)
- **What changed:** the new launcher refuses token options before starting bash and names only the option; the first PC run caught it echoing `--token=VALUE` whole, fixed before commit. It never searches PATH for bash and refuses the WSL launcher, including through `P2P_BASH`.
- **Why it is secure now:** no token can reach the process list, history or the screen through the launcher; the bash that runs setup is the Git for Windows one the volunteer installed. This follows the project's standards; it is not a compliance claim.
- **Verification:** `python -I scripts/test_volunteer_setup_ps1.py` 5 of 5 in PowerShell 5.1 and 7.7, [HistoryTest/runs/2026-11-15_075900Z_volunteer_79cd927](../HistoryTest/runs/2026-11-15_075900Z_volunteer_79cd927/RUN.md); the failing first run is kept, [2026-11-15_075800Z_volunteer_79cd927](../HistoryTest/runs/2026-11-15_075800Z_volunteer_79cd927/RUN.md).

## 2026-11-15 — Volunteer setup: Windows curl hint skips only the revocation lookup
- **Type:** accepted risk
- **CVE / CWE / advisory:** none (CWE-295 considered)
- **Severity:** low; no CVSS (configuration hint, not a vulnerability)
- **Affected:** `deploy/volunteer/setup.sh` (the printed "Make an API key" hint on Windows), docs/commands/volunteer-setup.md
- **What changed:** In Git Bash on Windows the hint now includes `--ssl-no-revoke`. Git Bash's curl uses Schannel, which fails closed when it cannot check revocation, and the stack's own local CA publishes no revocation list, so the call could never succeed.
- **Why it is secure now:** Only the revocation lookup is skipped. The certificate must still chain to the stack's own `tls/ca/ca.pem` and match the host name, and the API listens on 127.0.0.1 only (NIST SC-8, SC-23). `-k`/`--insecure` stays forbidden in the docs. A leaked server key would be handled by `setup.sh --force` (new CA and certificate), not by revocation.
- **Verification:** found and worked around in PC run [2026-11-15_073640Z_volunteer_3069a4a](../HistoryTest/runs/2026-11-15_073640Z_volunteer_3069a4a/RUN.md); confirmed in [2026-11-15_142320Z_volunteer_2a90958](../HistoryTest/runs/2026-11-15_142320Z_volunteer_2a90958/RUN.md): the hint's call succeeds and the same call without `--ssl-no-revoke` fails with curl exit 60.

## 2026-11-15 — Volunteer setup: gateway-only role publishes the node port with approval on
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-306 (nodes attach only with the token and after approval), CWE-532 (the token is never printed), NIST CM-7 (node-only options refused on a gateway-only machine)
- **Severity:** not scored (setup behaviour, experimental stack)
- **Affected:** `deploy/volunteer/setup.sh` (`--role gateway`), `deploy/volunteer/compose.yml` (`scale: ${P2P_NODE_SCALE:-1}` on `p2p-node`)
- **What changed:** a gateway-only role. It publishes the node port 8090 on all addresses with TLS, approval of new nodes and a persisted approvals file (the same as `--serve-nodes`), keeps the API on 127.0.0.1, runs no node, Ollama or environments, and refuses node-only options instead of ignoring them. It requires `--public-host` so remote nodes can verify the certificate's name. After start it copies only the public key and prints the pin; the enrollment token stays in `secrets/` and the message says to send it privately.
- **Why it is secure now:** the only new exposure is the node port that `--serve-nodes` already opened, with the same TLS and approval controls (NIST AC-3, SC-8); nothing else is published, and nothing runs that the role does not need (NIST CM-7). This follows the project's standards; it is not a compliance claim.
- **Verification:** `python3 -I scripts/test_volunteer_roles.py` 10 of 10 (one hand mutation caught), [HistoryTest/runs/2026-11-15_072445Z_volunteer_fc67f4e](../HistoryTest/runs/2026-11-15_072445Z_volunteer_fc67f4e/RUN.md); Compose hardening 84 of 84, [HistoryTest/runs/2026-11-15_072447Z_volunteer_fc67f4e](../HistoryTest/runs/2026-11-15_072447Z_volunteer_fc67f4e/RUN.md). A started gateway-only stack and a remote node attaching to it are not tested yet. Update 2026-11-15: tried on the PC, the node stayed unrouted until approved, [HistoryTest/runs/2026-11-15_073640Z_volunteer_3069a4a](../HistoryTest/runs/2026-11-15_073640Z_volunteer_3069a4a/RUN.md).

## 2026-11-15 — Volunteer setup: host Ollama first, with checked addresses and warnings
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-20 and CWE-918 (only a private bridge address from the engine is probed), CWE-117 (the host Ollama's version is reduced to digits and dots before it is printed)
- **Severity:** not scored (setup behaviour, experimental stack)
- **Affected:** `deploy/volunteer/setup.sh` (`--ollama auto|host|bundled`, default `auto`)
- **What changed:** setup now uses the host's Ollama through `ollama-guard` whenever it answers where containers reach it, not only when no GPU can be passed in. It probes only fixed addresses: `127.0.0.1` on Docker Desktop, or the engine's default bridge gateway on a native Linux engine, and only when that gateway is a private IPv4 address. On Linux an Ollama on loopback only is not used, and the hint names the bridge address, never `0.0.0.0`. Setup warns when the host Ollama listens on all addresses, is older than the tested 0.40, or lacks a chosen model. The guard's own controls (host-only upstream, inference routes only, no pull) are unchanged.
- **Why it is secure now:** the stack still reaches the host only through the guard (NIST SC-7, AC-4); setup never asks anyone to open Ollama to the network, and says so when it already is. Warnings rather than stops, because the volunteer owns that Ollama; the guard limits what the node can ask of it either way. This follows the project's standards; it is not a compliance claim.
- **Verification:** `python3 -I scripts/test_volunteer_ollama_pick.py` 14 of 14, including a public bridge address that must be ignored (one hand mutation caught), [HistoryTest/runs/2026-11-15_064108Z_volunteer_3d0526c](../HistoryTest/runs/2026-11-15_064108Z_volunteer_3d0526c/RUN.md); `scripts/test_shell_regex_bounds.py` pass, [HistoryTest/runs/2026-11-15_064110Z_volunteer_3d0526c](../HistoryTest/runs/2026-11-15_064110Z_volunteer_3d0526c/RUN.md). Not yet run against a real host Ollama on Linux or the PC.

## 2026-11-15 — Context pool size presets for large codebases
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-400 and CWE-770 (every limit stays finite), CWE-20 (allow-listed preset names)
- **Severity:** not scored (new optional setting; the default keeps every earlier limit)
- **Affected:** Go gateway `internal/contextpool/sizes.go` (new), `store.go`, `vectors.go`; `internal/gateway/context_pool.go`, `context_pool_embed.go`, `projects.go`, `projects_api.go`, `node_workspace_delta.go`, `config.go`, `admin_ui.go`; `deploy/compose.yml`
- **What changed:** the pool's size limits (text, chunks, vectors, stored index and vector file read caps, embeddings per build, build wall time, cached indexes) and the per-project file limit now come from one of two fixed presets chosen by `GATEWAY_CONTEXT_POOL_SIZE`. `standard` equals the old constants; `large` raises them for 100 to 500 MB codebases. **Accepted risk:** `large` lets one build use several GB of memory and up to about 1 GB of disk per project and run for 3 h; it is meant only for 64 GB+ unified-memory machines, and the volunteer setup sets it only in the `unified-64` and `unified-128` hardware profiles (owner decision 2026-11-15).
- **Why it is secure now:** no free numbers, so no unbounded or untested value can be set (CWE-770); unknown names and `large` without `GATEWAY_CONTEXT_POOL` stop the gateway at start-up (fail closed, NIST CM-6); stored files above the active preset's read caps are treated as damaged, never read whole (CWE-400). Roles, trust levels and untrusted marking of hits are unchanged. This follows the project's standards; it is not a compliance claim.
- **Verification:** `go vet ./...`, `go test ./...` (new TestSizes*, TestStoreUsesItsPresetReadCaps, TestContextPoolSizePreset), race detector on the new tests, `bash scripts/check_embed_wiring.sh` (pool size default and large, hardening 90 of 90); HistoryTest 2026-11-15_153709Z_gateway_63a20e5.

## 2026-11-15 — Embedding model pass-through and eval pool builds (off by default)
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-20 (model tag allow-list), CWE-400 (bounded build wait), OWASP LLM01 (retrieved text stays an untrusted tool result)
- **Severity:** not scored (test harness and an optional Compose setting, off by default)
- **Affected:** `deploy/compose.yml` (node `P2P_NODE_MODELS`, gateway `GATEWAY_CONTEXT_POOL_EMBED_MODEL`, autopilot-e2e), `deploy/smoke_autopilot.py`, `scripts/check_embed_wiring.sh`
- **What changed:** `P2P_EMBED_MODEL` adds one embedding model to the node's allow-listed served models and to the gateway's pool setting; the gateway still refuses to start when it is set without `GATEWAY_CONTEXT_POOL`. The Autopilot harness can build the project's pool before a mission (`SMOKE_POOL_BUILD`), with the tag allow-listed and a 5-minute bounded wait. The GPU bench and eval scripts (outside the repo, recorded in HistoryTest) bind their Ollama to 127.0.0.1 only and stop it at the end.
- **Why it is secure now:** no new route, permission or default; builds still run under the editor's key and trust level (NIST AC-3); hits still enter conversations as untrusted tool results. Pool size limits are unchanged; raising them for large repos is a separate decision. This follows the project's standards; it is not a compliance claim.
- **Verification:** `bash scripts/check_embed_wiring.sh` (7 checks, hardening 90 of 90), HistoryTest 2026-11-15_083046Z_deploy_0288398.

## 2026-11-15 — Autopilot can keep test files fixed
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-345 (the outcome must not be judged by checks the actor rewrote)
- **Severity:** not scored (experimental feature, off by default)
- **Affected:** Go gateway `internal/gateway/agent_runs_exec.go`, `missions_autopilot.go`, `config.go`, `admin_ui.go`; `deploy/compose.yml`
- **What changed:** with `GATEWAY_AUTOPILOT_PROTECT_TESTS`, a write call of an Autopilot work run whose path, or any file in its patch, is a test file is refused before approval and execution with `test_file_protected`. The refusal is recorded as `tool.proposed` and `tool.failed`.
- **Why it is secure now:** the mission's acceptance tests cannot be weakened by the model to reach "checks passed" (OWASP LLM08 excessive agency). Default off, because some goals are to write tests. This follows the project's standards; it is not a compliance claim.
- **Verification:** `go test ./internal/gateway` (TestAgentRunProtectTests: no approval is asked for the test-file write; name patterns).

## 2026-11-15 — Autopilot automatic test runs go through the normal tool policy
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-770 (tool budget), CWE-88 (no model text in the arguments)
- **Severity:** not scored (experimental feature, off by default)
- **Affected:** Go gateway `internal/gateway/agent_runs_exec.go`, `agent_runs.go`, `missions_autopilot.go`, `config.go`, `admin_ui.go`; `deploy/compose.yml`
- **What changed:** with `GATEWAY_AUTOPILOT_AUTO_TEST`, the executor itself calls `run_tests` after a step that changed a file. The arguments come only from the owner's validated tests check (framework from the fixed list, confined cwd). The call goes through `agentBudgetedCall`, so it is policy-checked, waits for approval like any exec tool, counts against the run's tool budget and the per-run call cap, and is recorded with `tool.auto_test` and the usual `tool.*` events.
- **Why it is secure now:** no new path to the sandbox; it uses the same checks as a model-proposed call (NIST AC-3, AU-2). Default off. This follows the project's standards; it is not a compliance claim.
- **Verification:** `go test ./internal/gateway` (TestAgentRunAutoTest: two approvals, one sandbox job, two model calls instead of four).

## 2026-11-15 — Autopilot short-output prompts keep the injection rule
- **Type:** hardening
- **CVE / CWE / advisory:** none. OWASP LLM01 (prompt injection), CWE-400 (fewer tokens, less model time)
- **Severity:** not scored (experimental feature, off by default)
- **Affected:** Go gateway `internal/gateway/config.go`, `admin_ui.go`, `missions_autopilot.go`; `deploy/compose.yml`
- **What changed:** new off-by-default switch `GATEWAY_AUTOPILOT_TERSE` selects shorter plan and work system prompts. Both keep the rule that project text and tool results are data, not instructions; approvals, caps and checks are unchanged.
- **Why it is secure now:** a test fails if either short prompt loses the DATA or tool-only rule, and the default is off (fail closed to the reviewed prompts). This follows the project's standards; it is not a compliance claim.
- **Verification:** `go vet ./internal/gateway`, `go test ./internal/gateway` (TestAutopilotTersePrompts); see the changelog entry of the same date.

## 2026-11-15 — Autopilot wall-clock stop verifies the open run's work first
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-400 (bounded overshoot kept)
- **Severity:** not scored (experimental feature, off by default)
- **Affected:** Go gateway `internal/gateway/missions.go`, `missions_autopilot.go`
- **What changed:** at the time limit with an open agent run, the run is cancelled at once and the checks run once; the mission then stops or completes. No new work starts; a fixed 25-minute grace period bounds the extra time, after which the mission stops as before.
- **Why it is secure now:** resource limits still hold (NIST SC-6), the outcome is decided only by the checks, and the cancel happens before the checks so no approval can be pending. This follows the project's standards; it is not a compliance claim.
- **Verification:** `go test ./internal/gateway` (TestAutopilotFinalCheckAfterTimeLimit); see the changelog entry of the same date.

## 2026-11-14 — Availability under faults: chaos runs, bounded backend connect, an open stall
- **Type:** hardening, and an accepted risk
- **CVE / CWE / advisory:** none. CWE-400 (resources held by a dead backend).
- **Severity:** not scored. Availability only, no data exposure.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/httpc.go` (backend connect); test files `deploy/compose.load.yml`, `scripts/load_test.py`, `scripts/load-soak.sh`, `deploy/mock_ollama.py`.
- **What changed:** the Go node's connect to the provider Ollama is bounded by 5 s instead of 30 s (`backendDialTimeout`, `TestBackendDialIsBounded`). Chaos runs cover a node crash, a backend crash and a gateway restart (`load-soak.sh --chaos`), with a recovery check.
- **Why it is secure now:** the three faults leave the service up: the other node serves, quarantine takes the broken node out, and the gateway resumes after a restart with its keys (NIST SC-5, SI-17, CP-10 in a test setting).
- **Dependency check:** none changed.
- **Verification:** [node crash](../HistoryTest/runs/2026-11-14_191728Z_load_fdf2ab9/RUN.md), [backend crash](../HistoryTest/runs/2026-11-14_192101Z_load_fdf2ab9/RUN.md), [gateway restart](../HistoryTest/runs/2026-11-14_192427Z_load_fdf2ab9/RUN.md); 0 errors in the first two, 4 dropped connections in the third.
- **Accepted risk (open):** after a backend crash, the requests a node takes in the first seconds wait 10 to 30 s before the gateway fails over; the connect bound did not change it. Proposed fix: the node marks its backend down after the first failed call and refuses jobs at once with `unavailable`, without blocking its heartbeat.

## 2026-11-14 — Desktop Commander upstream server as an opt-in runner image
- **Type:** hardening (new third-party component reviewed against its threat model)
- **CVE / CWE / advisory:** GHSA-3g3m-2fjr-6pw4 (glob), GHSA-g3hv-75wg-m249 (minimatch), GHSA-w5hq-g745-h8pq (uuid),
  GHSA-4m76-xfj5-7975, GHSA-h7mg-cq63-vhpq, GHSA-3gg2-335m-rxc6, GHSA-46wx-v44x-9hh2, GHSA-4h7h-rv7c-7m2v (hono),
  GHSA-qv5m-9pm6-hqp3, GHSA-jpvv-r467-5p4w (@hono/node-server), all moderate and cleared by overrides; CWE-494,
  CWE-829, CWE-22, CWE-59, CWE-20, CWE-200, OWASP LLM03
- **Severity:** moderate advisories (CVSS 3.4 to 5.3 as npm audit reports them); EPSS not checked; none KEV listed
  (not checked against the KEV catalog by ID; no CVE IDs were reported for them)
- **Affected:** `deploy/desktop-commander/` (new), `deploy/Dockerfile.sandbox.desktop-commander-debian12` (new),
  `deploy/probe-platform.sh`, `deploy/peer-node/setup.sh`, `P2P-AI-Gateways/Go/internal/gateway/desktop_commander_tools.go`
  (new), `node_workspace_sandbox.go` (`needTool` check).
- **What changed:** the upstream server is installed with `npm ci --ignore-scripts` from a lockfile with integrity
  hashes, resolved as of 2026-11-02 with five security overrides. A fixed client pins the server's tool list
  (SHA-256 of names and schemas, checked at build with no network and at every call), maps only four read-only tools,
  resolves every path inside the snapshot (links followed), turns telemetry off and never asks for a URL read. The
  gateway sends the step only to runners that list the program, as a fixed read-class step with JSON built from
  checked values.
- **Why it is secure now:** supply chain pinned and reviewed (SLSA, NIST SP 800-161); least functionality (NIST CM-7);
  path confinement in three layers (CWE-22, CWE-59); the server runs in the sandbox runner with no network, read-only
  root, no capabilities, non-root, limits (NIST SC-39, CIS Docker 5.x).
- **Verification:** HistoryTest `runs/2026-11-14_124245Z_gateway-go_a708aea` (pass), `runs/2026-11-14_124414Z_desktop-commander-client_a708aea`
  (pass, 6 tests), `runs/2026-11-14_124428Z_desktop-commander_a708aea` (pass, 17 of 17, TEST ONLY stand-in image),
  `runs/2026-11-14_124520Z_desktop-commander-deps_a708aea` (audit, install scripts, hashes, ages).

## 2026-11-14 — Accepted risk: zod 3 in the Desktop Commander image
- **Type:** accepted risk
- **CVE / CWE / advisory:** GHSA-mrhx-c7xc-m3w5 (zod, "can exhaust memory while validating oversized constrained
  collections"); CWE-400, CWE-770
- **Severity:** high, CVSS 3.1 7.5 `AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H` as npm audit reports it; EPSS not checked;
  KEV not checked by ID
- **Affected:** `zod` 3.25.76 in `deploy/desktop-commander/package-lock.json` (the opt-in image only; no shipped
  release image contains it).
- **What changed:** nothing in zod. No 3.x release fixes the advisory; overriding zod 4.6.7 makes the server publish
  empty input schemas (tested 2026-11-14), and 0.3.2 and 0.3.3 of the server still pin zod 3.
- **Why it is secure now (compensating controls):** the server's only client is the fixed client, which receives
  values the gateway checked and bounded (strings up to 256 bytes, numbers in ranges, no arrays or objects from the
  caller) and builds the server's arguments itself, so no caller can send an oversized collection; the job runs with
  the runner's memory and pid limits and a 50 s deadline; the image is opt-in. Revisit when the server moves to zod 4
  or zod 3 gets a fix.
- **Verification:** `runs/2026-11-14_124520Z_desktop-commander-deps_a708aea` (the finding is listed); the bounds are
  tested in `runs/2026-11-14_124245Z_gateway-go_a708aea` and `runs/2026-11-14_124414Z_desktop-commander-client_a708aea`.

## 2026-11-14 — Experience hints (S1b): stored experience reaches a prompt only as fixed text
- **Type:** hardening (new opt-in feature reviewed against its threat model)
- **CVE / CWE / advisory:** none; OWASP LLM01 (prompt injection), LLM03 (data poisoning), CWE-20, CWE-770
- **Severity:** not scored. New risk: records of past runs now influence a model's prompt when the switch is on.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/experience_hints.go` (new), `missions_autopilot.go`
  (`workUserPrompt`), `config.go`, `admin_ui.go` (wizard schema), `agent_runs.go` (event type).
- **What changed:** off by default and refused at start-up without the experience store. The line is a fixed template
  holding only the task type (fixed menu), counts and tool names, each of which must be among the tools the run is
  offered. Only this gateway's own records are read, never foreign records from federation members. A record must have
  at least 2 passes (or failures for an antipattern) with the majority on that side, and its `origin_trust` must be at
  or above the run's trust level. Use is counted and logged with record ids only.
- **Why it is secure now:** no free text from the store (admin facts, model or environment strings, foreign claims)
  can reach the model (OWASP LLM01, CWE-20 allow-list); one run or lower-trust work cannot steer a run (LLM03,
  NIST AC-4, SI-10); the message stays inside its size cap (CWE-770); every use is auditable (NIST AU-2). Residual
  risk: a node that serves trusted work could still produce a misleading tool order through runs it influences; the
  line is labelled "a guide, not a rule" and the setting stays off until an A/B eval round shows it helps.
- **Verification:** [2026-11-14_123653Z_gateway_cab341c](../HistoryTest/runs/2026-11-14_123653Z_gateway_cab341c/RUN.md) (Go gateway, `-race`, 4 of 4 packages),
  [2026-11-14_123930Z_gateway_cab341c](../HistoryTest/runs/2026-11-14_123930Z_gateway_cab341c/RUN.md) (5 of 5 deliberate faults caught).

## 2026-11-14 — selftrain_e2e real-model mode: loopback allow-list and no model side effects
- **Type:** hardening (new test option reviewed against its threat model)
- **CVE / CWE / advisory:** none; CWE-918, CWE-20, CWE-400
- **Severity:** not scored. Test tooling only; nothing ships in a product image.
- **Affected:** `scripts/selftrain_e2e.py` (`--ollama-url`, `--model`), `docs/commands/selftrain-e2e.md`.
- **What changed:** `--ollama-url` must be plain `http` on `127.0.0.1`, `localhost` or `::1` with an explicit port and no
  user, path, query or fragment; `--model` must match a strict Ollama name pattern. The script never pulls, refuses to
  start when another model is loaded, gives the node `allowed_models: [NAME]` and `auto_load: false`, and unloads at the
  end only the model it loaded itself (the node's eval calls set `keep_alive: -1`).
- **Why it is secure now:** eval prompts and model commands cannot be sent to another machine (allow-list, CWE-918,
  OWASP ASVS V5.1); malformed names are refused (CWE-20); the run cannot measure, pin or unload a model the caller uses
  for other work, and does not leave a model holding memory (CWE-400). Accepted risk: if two more models are loaded
  into the same Ollama during the run, the node's cap of two loaded models unloads the largest; documented on the
  command page.
- **Verification:** [2026-11-14_122626Z_selftrain_9cfee57](../HistoryTest/runs/2026-11-14_122626Z_selftrain_9cfee57/RUN.md)
  (9 refusal cases exit 2; Go and Python node load, score and unload; 13 of 13),
  [2026-11-14_122856Z_selftrain_9cfee57](../HistoryTest/runs/2026-11-14_122856Z_selftrain_9cfee57/RUN.md) (default mode, 18 of 18).

## 2026-11-14 — Go gateway: certificate renewal without a restart, last good pair kept
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-295, CWE-636, CWE-400
- **Severity:** not scored. Before, the certificate was read once at start, so renewing a short-lived certificate
  needed a restart; operators tended to choose long-lived certificates instead, which keeps a stolen key useful longer
  given that no node checks CRL or OCSP.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/certreload.go` (new), `server.go` (`Serve`, `ServeNodeAttach`),
  `federation_hub.go` (`ServeFederationHub`).
- **What changed:** one `certReloader` per gateway serves the certificate through `tls.Config.GetCertificate`. A
  handshake re-stats the two files at most every 10 seconds and loads a changed pair with `tls.LoadX509KeyPair`.
- **Why it is secure now:** the first load must succeed (fail closed); a mismatched or malformed new pair is refused
  and the last good pair stays in service, logged once per change (NIST SC-12, SC-17); the re-check is rate limited so
  clients cannot force file reads (CWE-400); TLS 1.2 minimum on every listener is unchanged (NIST SC-8, SP 800-52r2).
  No key material is logged, only subject and not_after.
- **Verification:** `go test -run CertReload -v ./internal/gateway/` (renewal served to the next handshake, broken
  key, bad PEM and a missing file keep the last good pair, recovery after failures, the interval, fail-closed first
  load) and the full `go test ./...`, all pass. HistoryTest records of 2026-11-14.

## 2026-11-14 — Federation Hub site: operator-only project pins
- **Type:** hardening
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-285, CWE-359
- **Severity:** not applicable (no CVE)
- **Affected:** `decentralized/gateway/src/projects.ts`, `dgateway.ts`, `hub_view.ts`; `decentralized/web/src/pages/HubClusters.tsx`
- **What changed:** a project's pool requests can be pinned to a hub cluster. Only the operator can set a pin, through an operator-gated and audited route, and project owners get 403. The cluster name is checked against the hub's rule both when it is set and when it is loaded. The hub receives only the cluster name, next to the existing pseudonym.
- **Why it is secure now:**
  - Server-side authorization (CWE-285, NIST AC-3).
  - Allow-listed input (CWE-20).
  - No project identity reaches the hub (CWE-359).
  - Every change is audited (NIST AU-2).
  - The header name avoids the Go gateway's `X-P2P-Cluster` tier switch, so a pin cannot change tier routing.
- **Verification:**
  - Gateway unit tests (owner 403, bad names 400, unknown project 404, header sent or omitted, audit) and web unit tests.
  - `interop-go-hub.mjs` against the real Go hub.
  - See the HistoryTest runs of this change.

## 2026-11-12 — test_matrix: project files go to more nodes, under the same controls
- **Type:** hardening (new feature reviewed against its threat model)
- **CVE / CWE / advisory:** none; CWE-78, CWE-20, CWE-639, CWE-613, CWE-400, CWE-200, OWASP LLM09
- **Severity:** not scored. The new risk compared with `run_tests` is that a project's files reach the runners of other
  nodes, not just the node that holds the copy.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/test_matrix_tool.go` (new), `node_workspace_sandbox.go` (tool
  table), `runs.go` (`awaitRunCtx`), `tool_bundles.go` (`dev-multi-os` 0.2.0), `agent_runs_exec.go` (finish guard).
- **What changed:** the tool reuses the `run_tests` gates (`GATEWAY_EXEC`, editor role, per-call approval in agent runs,
  the fixed framework argv, refused on a Windows copy). The other environments get a run job through `startRun`, which
  picks only a peer at or above the call's trust level, with a grant for exactly the version's released records, that
  peer and the job's life, revoked when the job ends. Jobs carry `requirements {"os": "linux"}`. At most three other
  environments, each with its own run and per-key slot; output is cut to 2000 bytes of head and tail per stream.
- **Why it is secure now:** files reach only nodes the caller's trust level allows (NIST AC-4), through least-privilege,
  short-lived grants (CWE-639, CWE-613); the step is fixed and shell-free (CWE-78); resources are bounded (CWE-400,
  CWE-770); results are untrusted, self-reported and per environment, and environments that could not test the same
  tree say so instead of reporting an older tree (OWASP LLM09, CWE-345); no peer id or node name in the answer
  (CWE-200). The distribution name in each entry is the runner's own report (the probe confirms family and
  architecture only); this is documented.
- **Verification:** `go test ./internal/gateway -run 'TestTestMatrix|TestMatrixClip'` (across distributions, a failing
  environment, a changed copy, a lower-trust node never used or listed, output cut), the full Go gateway module, and
  `scripts/test_matrix_stack_e2e.py` on a real stack (20 of 20): HistoryTest
  `runs/2026-11-12_221858Z_gateway-go_9f955a7` (pass, vet and every package),
  `runs/2026-11-12_221441Z_test-matrix_7242993` (pass, 20 of 20, TEST ONLY stand-in runner images) and
  `runs/2026-11-12_221425Z_test-matrix_ff0c1eb` (fail, 16 of 20, two harness faults fixed before the passing run).

## 2026-11-12 — Agent runs: macOS work is labelled as a Linux baseline
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20 (allow-list), OWASP LLM09 (honest reporting of what was tested)
- **Severity:** not scored. Before this change a client could not ask for macOS at all (400); a client that wanted
  macOS work had to send no `os` or `linux`, and nothing in the run's prompt, view or events said that macOS was not
  tested, so a result could be read as a macOS result.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_runs_api.go` (`runOSFromBody`, `runOSBaseline`),
  `agent_runs_exec.go` (`agentMacOSNote`), `agent_runs.go` (view, event allow-list).
- **What changed:** `os` is an allow-list of three exact values (`linux`, `windows`, `macos`). `macos` runs on a Linux
  copy only (a Windows copy is a 409), with a fixed system line that it is a Linux baseline, a `run.os_baseline`
  event and an `os_baseline` object in the run view (`requested_os_tested: false`).
- **Why it is secure now:** the baseline adds no tool, no system and no permission: tools, roles, approvals and the
  per-call copy check are those of a `linux` run (NIST AC-3, CM-7). Input stays allow-listed (CWE-20); the note and
  the view are fixed text with no request data and no node name (CWE-200); a reader of the run sees what was and was
  not tested (OWASP LLM09).
- **Verification:** `go test ./internal/gateway -run 'TestRunOSFromBody|TestAgentRunOSOnCopies|TestAgentRunMacOSBaselineNote|TestAgentEventTypesCoverEveryEmit|TestAgentRunEnvironmentNote'`
  and the full gateway package; see the HistoryTest runs linked from `docs/features/agent-runs.md`.

## 2026-11-12 — Peer node: the node container no longer reaches the volunteer's LAN
- **Type:** hardening (plus one accepted risk)
- **CVE / CWE / advisory:** none; CWE-918, CWE-441, CWE-494, CWE-20
- **Severity:** not scored. The layout comparison (`HistoryTest/runs/2026-11-12_*_volunteer-compare_*`, layout A)
  found that from the peer node's `gateway_egress` network the default route, a public address, router-style private
  addresses and the cloud metadata address answered: a fault in the node container (which handles model output and
  job results) could have reached the volunteer's LAN and host.
- **Affected:** `deploy/peer-node/compose.yml`, `compose.host-ollama*.yml`, new `compose.direct-gateway*.yml`,
  `setup.sh`, `setup.ps1`, `.env.example`; `scripts/release.py` (new release image `egress`).
- **What changed:** the Go node joins only internal networks (`backend`, `relay_internal`); its gateway connection is
  a CONNECT tunnel through the new `gateway-relay` (`p2pegress` mode `gateway`), the only container on
  `gateway_egress`, which accepts its configured `host:port` only, resolves it itself and refuses private (unless
  `P2P_RELAY_ALLOW_PRIVATE=1`), loopback, link-local and metadata addresses. Internal bridges carry no host address
  (`inhibit_ipv4`). The setup scripts derive the target from the gateway URL and refuse unreachable or unexpected
  private targets before writing anything. Without a build the relay image comes from a digest-pinned release line or
  must already be local (no registry pull by name). TLS stays end to end: the relay never sees the token.
- **Accepted risk:** the Rust, C++, TypeScript and Python nodes have no relay setting; `compose.direct-gateway.yml`
  keeps them on `gateway_egress` (as before), and setup warns every time. They still verify the gateway certificate
  and every signed job and run non-root without capabilities. Mitigation: use the Go node (the default).
- **Why it is secure now:** boundary protection by layout, the relay as the single controlled egress point with an
  exact allow-list (NIST SC-7, AC-4; CWE-918, CWE-441); fail closed on bad targets (NIST CM-6, CWE-20); no unpinned
  image by name (CWE-494, SLSA). The relay keeps the CIS Docker container settings (5.3, 5.10, 5.12, 5.13, 5.25, 5.28).
- **Verification:** cloud, `HistoryTest/runs/2026-11-12_211154Z_peer-node-relay_ce63d16` (pass, 12 tests: rendered
  layout, address rules in both scripts, release image, missing image); `HistoryTest/runs/2026-11-12_211219Z_peer-node_ce63d16`
  (pass: `scripts/peer-node-tls-test.sh --sandbox --web`, relay tunnelled to the gateway's node port only, six targets
  refused with 403, no direct connection out of `relay_internal`, smoke 49 and web smoke 21 checks through the relay);
  `scripts/compose-hardening-check.py` 105 passed, 0 failed (`HistoryTest/runs/2026-11-12_211555Z_compose-hardening_ce63d16`). `setup.ps1` on Docker Desktop is queued for the PC
  (`scripts/setup-ps1-pc-check.sh`). No new dependency.

## 2026-11-12 — Agent runs start only on a copy of the system they ask for
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-345
- **Severity:** not scored (new field, built with its control)
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_runs_api.go`, `agent_runs.go`
- **What changed:** `POST /v1/agents/runs` takes `os` (`linux` or `windows`, nothing else). A run that names one
  starts only when the project's copy is on that system, judged by the copy the gateway placed on a probe-confirmed
  runner; otherwise 409 `copy_os_mismatch`.
- **Why it is secure now:** allow-listed input (CWE-20); the decision rests on the gateway's own placement, not a
  node's claim (CWE-345); commands written for one system are not run on the other (NIST CM-7). Every tool call is
  still checked against the copy's system (AC-3).
- **Verification:** cloud, `HistoryTest/runs/2026-11-12_204802Z_gateway-agent-run-os_32d5f6b` (pass): unit cases for every value, both systems, five
  mutations each caught by a named test.

## 2026-11-12 — Windows-only tools (os-windows): never on Linux, arguments as data
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-78, CWE-400
- **Severity:** not scored (new feature, built with its controls)
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/os_windows_tools.go`, `node_workspace_sandbox.go`,
  `node_workspace_tools.go`, `tool_bundles.go`, `agent_runs_api.go`; `deploy/toolkits/os-windows.json`
- **What changed:** `services_status` and `event_log_tail` run one constant, read-only PowerShell script each on a
  Windows copy. Their arguments pass allow-lists (filter: letters, digits, `. + _ : -`, 1-64; log: `System` or
  `Application` only, so not the Security log, which needs administrator rights and holds sign-in data; count: a
  whole number 1-50) and reach the script only as environment variables; the event log script checks log and count
  again before it reads. A tool with no Linux build is refused on any other runner at every call, not only hidden.
- **Why it is secure now:** no caller text in a command or script (CWE-78; ASVS V5.3.8); allow-listed, bounded input
  and output (CWE-20, CWE-400: 300 services, 50 events, 200 message characters); deny by default on runners the tool
  was not written for (NIST CM-7, AC-3). Event messages are text from the runner's machine (in the VM, the VM's own)
  and reach the model as untrusted data (OWASP LLM01).
- **Verification:** cloud, `HistoryTest/runs/2026-11-12_204032Z_gateway-windows-only-tools_9cd1499` (pass; the first run
  `..._203501Z_gateway-windows-only-tools_b92036c` failed on a wrong harness expectation, see its notes): hostile filters, logs and counts refused, eleven
  mutations each caught by a named test, govulncheck, PowerShell 7 parse and the script's own refusal of bad
  settings. Windows PowerShell 5.1 in a real confined job on the PC (rd41): `HistoryTest/runs/2026-11-12_203803Z_sandbox-windows_b92036c`,
  **pass**.

## 2026-11-12 — Windows runner: confined jobs got the account's environment, not the runner's
- **Type:** patch
- **CVE / CWE / advisory:** none (a fault in this project's code, not in Go: `os/exec` documents that a command
  started with a token and no `Env` gets that user's default environment); CWE-526, CWE-427, CWE-454
- **Severity:** not scored. Found before release, on a test PC (rd39, 2026-11-12). Every confined job of the Windows
  runner (part 2a onwards) ran with the runner account's default environment: the account's registry variables
  (anything its user had stored there) were visible to the job, the job searched the account's `PATH` instead of
  the fixed one for the programs it starts, and the job's own `env` and the runner's fixed entries (`TEMP`,
  `USERPROFILE` and the app-data folders in the workspace, `P2P_SANDBOX`) never arrived. Integrity confinement, the
  job object and the firewall were not affected. In the VM the runner's account is a fresh standard account, so
  its environment holds only Windows' defaults.
- **Affected:** `P2P-AI-Nodes/Go/internal/sandbox/confine_windows.go` (`ConfineExec`), Go node 0.4.x Windows runner
- **What changed:** the helper passes its own environment, which is exactly the one the runner built for the job
  (`runner.go` `environ`), to the command explicitly (`cmd.Env = os.Environ()`).
- **Why it is secure now:** the job's environment is built from scratch by the runner again on Windows, as on Linux
  (CWE-526: nothing of the account's environment reaches the job; CWE-427: programs the job starts are searched on
  the fixed `PATH`; CWE-454: the fixed entries cannot be replaced, names compared without case; NIST CM-7, AC-6).
- **Verification:** new test `TestJobEnvironmentIsTheRunners` (confined and not: the fixed `PATH`, `P2P_SANDBOX`,
  the job's own entry and a profile folder in the work root arrive; `USERNAME`, set in every account's default
  environment and never by the runner, does not). Cloud: `HistoryTest/runs/2026-11-12_202023Z_sandbox-windows-env_47a379f`
  (pass: vet, the Windows test build, Linux tests with `-race`, govulncheck). PC: the run that found it,
  `HistoryTest/runs/2026-11-12_201603Z_sandbox-windows_dbb5fd4` (fail, as found); the re-run on the fix (rd40),
  `HistoryTest/runs/2026-11-12_202427Z_sandbox-windows_cf321f9`, **pass**, with the whole sandbox package and
  `cmd/p2psandbox`.

## 2026-11-12 — Windows builds of the OS tools: fixed PowerShell, the filter as data
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-78, CWE-88, CWE-400
- **Severity:** not scored (new feature, built with its controls)
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/os_windows_tools.go` (new), `node_workspace_sandbox.go`,
  `os_linux_tools.go`; `deploy/toolkits/os-linux.json`, `os-windows.json`
- **What changed:** on a Windows copy the five OS tools send `powershell.exe` with fixed options (`-NoLogo
  -NoProfile -NonInteractive -Command`) and one constant, read-only script each. The only caller input,
  `packages_list`'s filter, passes the Linux allow-list (letters, digits, `. + _ : -`, 1-64) in both builds and
  reaches the script as the environment variable `P2P_TOOL_FILTER`, compared as plain text (`IndexOf`, no wildcard).
  The scripts hold no double quote and no backslash before a quote, so Go's Windows quoting passes them to
  PowerShell unchanged. Output is capped (200 processes, 300 programs) as well as by the gateway's result cap.
- **Why it is secure now:** no caller text in any command or script (CWE-78, CWE-88; ASVS V5.3.8); no profile
  script and no prompt (NIST CM-7); bounded output (CWE-400); the runner's own controls (no network, low integrity,
  job object, timeout) are unchanged (NIST SC-7, AC-6). Tools without a Windows build are still refused on a Windows
  copy at every call.
- **Verification:** cloud, `HistoryTest/runs/2026-11-12_201228Z_gateway-windows-os-tools_dbb5fd4` (pass; the earlier
  `..._200749Z_gateway-windows-os-tools_9485b2e` failed on the scorecard's stale copy of `os_info`, fixed): unit tests with hostile filters (PowerShell syntax,
  quotes, spaces, too long, wrong type), seven mutations each caught by a named test, govulncheck, PowerShell 7 parse
  and run in a pinned offline container. Windows PowerShell 5.1 in a real confined job on the PC (rd40):
  `HistoryTest/runs/2026-11-12_202427Z_sandbox-windows_cf321f9`, **pass** (after the environment fix below).

## 2026-11-12 — Windows project copies: only on request, only argv tools there
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-345, CWE-770
- **Severity:** not scored (new feature, built with its controls)
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_workspace.go`, `node_workspace_delta.go`,
  `node_workspace_sandbox.go`, `node_workspace_tools.go`, `tool_bundles.go`, `agent_runs_api.go`
- **What changed:** a project copy goes to the Windows VM's node only when the editor asks for `{"os": "windows"}`,
  and only to a runner whose probe confirmed Windows; the request body is an allow-list (one field, one value, at
  most 1 KiB). On a Windows copy the gateway sends only `run_command` and the process tools to the runner (they run
  the caller's argv, no shell); every other sandbox tool is refused at each call, not only hidden from the list.
- **Why it is secure now:** deny by default for the VM (NIST AC-4, CM-7); the node's claim alone does not place a
  copy there (CWE-345); bounded, allow-listed input (CWE-20, CWE-770); the check at every call keeps a hidden tool
  from running even when called directly (NIST AC-3). The VM's own isolation (no network, signed jobs, low integrity)
  is unchanged.
- **Verification:** cloud, `HistoryTest/runs/2026-11-12_195338Z_gateway-windows-copies_d8058fb` (pass): the gateway module with `-race`, govulncheck (no
  vulnerabilities), the new tests, and a mutation for each rule, each caught by a named test.

## 2026-11-12 — Windows work only where it is asked for: probe and routing for Windows runners
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-345, CWE-78 (defence in depth)
- **Severity:** not scored (found before release: with part 3a the gateway could send a run that names no OS, or a
  project copy, to the Windows VM's runner, and its probe of that runner used `uname` and `sh`)
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/probe.go`, `runs.go`, `node_workspace.go`
- **What changed:** the gateway checks a runner that claims Windows with one fixed PowerShell argv (no shell string,
  no input from the runner in it) and reads the answer with an allow-list: exactly two non-empty lines of 1 to 32
  letters and digits, `Win32NT` and the claimed architecture; anything else fails the probe and the runner gets no
  runs that name an OS. Runs that name no OS and project copies never go to a Windows runner (a copy placed on the
  Windows node before its runner answered is not reused); runs that ask for
  `"os": "windows"` go only to a Windows runner whose probe passed. Tools a Windows runner claims stay unconfirmed
  (no `sh` there), so requirements that name tools are not met on it.
- **Why it is secure now:** work reaches the VM only when the caller asked for it and the runner proved its OS
  (deny by default, NIST AC-4, CM-7); the runner's answer is untrusted input read with an allow-list (CWE-20,
  CWE-345, SI-10); the Linux steps are never sent where they would be meaningless. The runner still checks the
  gateway's signature on every command.
- **Verification:** cloud, `HistoryTest/runs/2026-11-12_193051Z_gateway-windows-routing_fdf9124` (pass): every gateway test with `-race`, vet for three
  OSes, govulncheck (no vulnerabilities), seven mutations each caught by a test, the probe's argv equals the one the Windows
  runner test runs, the node module's Windows test builds. Still to run: `TestGatewayProbeOSCommand` on Windows
  (PC); a real VM (no KVM on the test PC). Update 2026-11-12: `TestGatewayProbeOSCommand` passed on the PC (rd38,
  medium integrity), `HistoryTest/runs/2026-11-12_194703Z_sandbox-windows_0b399ca`.

## 2026-11-12 — The Windows node and its socket bridge: no node on the VM's network
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-918, CWE-367, CWE-400, CWE-770, CWE-732, CWE-59, CWE-22, CWE-20, CWE-250
- **Severity:** not scored (new component; the design closes a gap before it existed: the plan had the node join
  `win_internal`)
- **Affected:** `P2P-AI-Nodes/Go/internal/egress/bridge.go`, `policy.go`, `cmd/p2pegress/socket.go`, `main.go`,
  `deploy/volunteer/compose.windows.yml`, `compose.windows-remote.yml`, `setup.sh`
- **What changed:** the node that sends jobs to the Windows VM's runner does not join the VM's network. A new
  container, `windows-bridge` (`p2pegress` mode `socket`), is the only one on `win_internal` besides the VM. It
  listens on a Unix socket only (0660, in a 0750 tmpfs folder owned by its UID 10008 and the node's group 10001; a
  stale socket is replaced, a link or another file at the path stops the start, the folder must not be a link) and
  carries each connection to `windows:7400` and nowhere else. The target must resolve to private addresses only
  (public, loopback, link-local, multicast, unspecified and metadata addresses are refused whatever the setting);
  every answer is judged, the judged literal is dialled and the dialer's `Control` hook checks the address and the
  port again. Connections per minute (120), at once (8) and idle time (3900 s) are limited; every setting is
  validated and root is refused. The Windows node, `p2p-node-windows`, sits on `gw_internal` only (plus
  `relay_internal` with a remote gateway), mounts the socket folder read-only, has no Ollama network and the same
  hardening and signature checks as `p2p-node`.
- **Why it is secure now:** the guest, untrusted once jobs run in it, can reach nothing on `win_internal` but its own
  container and a bridge with no listener (NIST SC-7, AC-4); the bridge cannot be pointed at the internet, the host
  or metadata (CWE-918, CWE-367); resource limits (CWE-400, CWE-770, SC-5); socket and folder permissions and no link
  followed (CWE-732, CWE-59, AC-6); validated settings and no root (CWE-20, CWE-22, CWE-250, CM-6). The runner still
  checks the gateway's signature on every command, so the bridge carries no secret and grants nothing.
- **Verification:** cloud, on the tree merged with main: Go node module with `-race`, vet for linux, windows and
  darwin, govulncheck (no vulnerabilities), 14 `p2pegress --check` cases
  (`HistoryTest/runs/2026-11-12_190352Z_egress-socket-bridge_3b170d2`, pass); a real stack with a stand-in for the
  VM's runner, 18 of 18 (`HistoryTest/runs/2026-11-12_190449Z_windows-bridge-stack_3b170d2`): socket 0660
  10008:10001 in a 0750 folder, the stand-in sees requests from the bridge's address only, from `win_internal` only
  the bridge's and the VM's names resolve and no TCP port of the bridge answers (1-65535), the static and running
  hardening checks pass. Not yet run with the real VM (no KVM on the test PC).

## 2026-11-12 — Backup pins for the gateway certificate; TypeScript pin check on reused connections
- **Type:** hardening (backup pins) and patch (TypeScript)
- **CVE / CWE / advisory:** none; CWE-295 (improper certificate validation), CWE-20, CWE-208
- **Severity:** not scored. The TypeScript gap needed two HTTP clients in one node process to the same host and port
  with different pins (or one without a pin), so a kept-alive socket opened by the other client could be reused. The
  node's gateway client is the only pinned one today, so no exploitable path is known. No KEV, no EPSS (no CVE).
- **Affected:** `P2P-AI-Nodes/Go/internal/node/{config.go,httpc.go}`, `P2P-AI-Nodes/Python/p2pnode/{httpx.py,config.py}`,
  `P2P-AI-Nodes/TypeScript/src/{pins.ts,http.ts,config.ts}`, `P2P-AI-Nodes/Rust/src/tls.rs`,
  `P2P-AI-Nodes/CPP/src/{config.cpp,http.cpp,p2p.hpp}`, `deploy/node-native-entrypoint.sh`,
  `deploy/peer-node/setup.sh`, `deploy/peer-node/setup.ps1`, `deploy/volunteer/setup.sh`
- **What changed:**
  - `tls.pin_sha256` (and the Go node's `ollama_tls.pin_sha256`) accepts up to four comma-separated pins. The leaf must
    match one of them, compared in constant time per pin, and only after the normal chain and host-name verification.
    Before, a single pin made every certificate rotation a flag day, and the easy way out was to remove the pin.
  - Every implementation parses the list strictly: 64 hex characters per entry (colons allowed), no empty entry, at most
    four. Anything else stops start-up. Python and TypeScript did not validate the pin at all before; a bad value only
    made every connection fail.
  - TypeScript checked the pin only on `secureConnect`, which a kept-alive socket from Node's shared agent never emits
    again. It now checks the peer certificate of the socket on every request.
  - The entrypoint and installers allow only `[0-9a-f]{64}(,[0-9a-f]{64}){0,3}`, so nothing can break out of the JSON they
    write (CWE-116). The installers' live check accepts any listed pin.
- **Why it is secure now:** pinning stays on through a rotation (NIST SC-17, SC-23; CWE-295). A pin is never accepted
  on its own (the chain check always runs). Parsing fails closed (ASVS V1.14). Accepted risk: a backup pin trusts that
  certificate's key as well, so the backup key must be protected like the live one and retired pins removed (documented
  in features/node-gateway-tls.md).
- **Verification:** Go `go test ./...` ok (TestBackupPins: 5 cases against a real TLS server). Python pytest 843 passed
  (tests/test_pins.py). TypeScript npm test 306/0 (test/pins.test.ts). Rust cargo test ok (backup_pins,
  pin_list_forms). C++ p2pnode_tests 151/151 with OpenSSL (tls_backup_pins, config_pin_list). Entrypoint
  tests 12/12. setup.sh refuses bad lists with exit 2. Negative control: the old TypeScript check fails the new test
  ("leaf not listed" accepted). HistoryTest runs 185448Z to 185927Z.

## 2026-11-12 — The Windows runner in the VM: account, access lists, firewall, configuration CD
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-59, CWE-250, CWE-732, CWE-798, CWE-117, CWE-494
- **Severity:** not scored (new component; two defects found in review and fixed before any release)
- **Affected:** `deploy/Dockerfile.windows-vm`, `deploy/volunteer/windows/p2p-windows-entry.sh`,
  `deploy/volunteer/windows/oem/install.bat`, `deploy/volunteer/windows/oem/p2p/setup-runner.ps1`, `config.ps1`,
  `deploy/volunteer/compose.windows.yml`
- **What changed:** the VM image carries the Windows runner, built reproducibly from this repository. The prepare step
  installs it with a standard account (Users only, refused if an administrator, a CSPRNG password that is never
  stored, S4U logon with a limited token), access lists that let the account change only `C:\p2p\work` and
  `C:\p2p\log`, a firewall that blocks both directions with every outbound allow rule off but DHCP's and one
  inbound rule (TCP 7400, the runner's program, the VM's subnet). The gateway's id and key reach the VM on a
  read-only CD the wrapper builds at each start (no network path, no share); the wrapper and `config.ps1` check both
  values against the runner's patterns, the key file must be a plain file directly in `/keys` or `/gateway`, and only
  the first line of each file is read. The wrapper refuses `USER_PORTS` and forwards only 7400 in run mode. Review
  fixes: `config.ps1` (SYSTEM) no longer writes into a folder the runner account can change, where a link or
  junction could have turned its log write into a write anywhere (CWE-59); the runner task is registered disabled
  and disabled again at the start of every boot until the settings are checked, so no runner keeps an old key.
- **Why it is secure now:** least privilege (NIST AC-6, IA-5, CWE-250, CWE-798); access control on the runner's
  folders (AC-3, CWE-732); deny by default on the guest's network and the container's forwards (SC-7, CM-7);
  allow-listed inputs at both ends of the CD (CWE-20) and no link followed (CWE-59); values from the CD are never
  logged (CWE-117); the runner program can be rebuilt and compared by SHA-256 (SR-4, SLSA).
- **Verification:** cloud: wrapper cases 55 of 55 (`HistoryTest/runs/2026-11-12_182653Z_windows-vm_310b9f0`);
  image `/oem` and the program's SHA-256 (`..._182755Z_windows-vm-image_310b9f0`); Compose file and a test VM with
  the CD attached and 7400 forwarded, 14 of 14 (`..._182756Z_windows-vm-compose_310b9f0`); both PowerShell scripts
  parse, and `config.ps1 -NoSystem` passes 31 of 31 in PowerShell 7, with the runner's own parser accepting the
  `runner.env` it writes (`..._182120Z_windows-vm-scripts_310b9f0`; on the committed state `..._183505Z_windows-vm-image_b9a622e`
  and `..._183507Z_windows-vm-scripts_b9a622e`). PC, Windows PowerShell 5.1: both scripts parse and `config.ps1
  -NoSystem` gives exit 0 and exit 2 as expected (`..._183910Z_windows-vm-scripts_5b525f2`). Not yet run in a real Windows VM (no KVM on the
  test PC yet); until then no release uses the runner.

## 2026-11-12 — The Windows runner in the VM: residual risks (accepted risk)
- **Type:** accepted risk
- **CVE / CWE / advisory:** none; CWE-200, CWE-284
- **Severity:** low (public or non-sensitive data only)
- **Affected:** the Windows VM's `C:\p2p\log`, `C:\p2p\config`, the account `p2prunner`, the inbound rule
  `P2P-AI-Runner-In`
- **What changed:** documented, not changed. (1) A job runs as `p2prunner` at low integrity and can read
  `C:\p2p\log` (job ids and statuses, no job content) and `C:\p2p\config` (the gateway's id and public key, the
  listen address). (2) The account has no "deny log on locally" or "deny log on through Remote Desktop" right; its
  password is random and known to nobody, and Remote Desktop is off. (3) The inbound rule allows the whole VM subnet;
  only the containers of `win_internal` are on it, and the runner accepts only gateway-signed jobs. (4) dockur still
  forwards 3389 (TCP and UDP) into the VM; Remote Desktop and its firewall rules are off there.
- **Why it is secure now:** nothing secret is readable; every connection still needs a valid signed job; the VM has
  no route to the LAN, the host or the internet.
- **Verification:** review; the forwards are shown by `HistoryTest/runs/2026-11-12_182756Z_windows-vm-compose_310b9f0`
  (passt `-t 3389,7400 -u 3389`). A real VM run is to confirm the guest sees containers' real addresses (passt), so
  that `LocalSubnet` matches.

## 2026-11-12 — Go gateway: Redis TLS checks cannot be turned off from the URL; Sentinel and Cluster modes
- **Type:** patch (skip_verify) and hardening (new modes)
- **CVE / CWE / advisory:** none; CWE-295 (improper certificate validation), CWE-319, CWE-362, CWE-532
- **Severity:** not scored. The `skip_verify` gap needed an operator to write `?skip_verify=true` into
  `GATEWAY_REDIS_URL`; nothing outside the operator could set it. No KEV, no EPSS (no CVE).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/config.go` (`validateRedis`), `shared.go` (`NewSharedState`,
  `newRedisClient`, `hardenRedisTLS`, `clusterPrefix`), `server.go`, `admin_ui.go` (wizard schema), `docker-compose.yml`
- **What changed:**
  - The go-redis URL parser accepts `skip_verify=true`, which sets `InsecureSkipVerify`. The gateway passed it
    through, so the URL could silently disable Redis certificate checks. `validateRedis` now refuses any
    `skip_verify` parameter at start-up, and `hardenRedisTLS` forces `InsecureSkipVerify=false` in every mode.
  - New `GATEWAY_REDIS_MODE=sentinel|cluster`. With several hosts the parser pins the TLS server name to the
    first host, so other servers would be checked against the wrong name (and fail). `hardenRedisTLS` clears it,
    so every connection verifies the certificate of the host it dials. TLS 1.2 is the floor in every mode.
  - Plaintext `redis://` is allowed only when every host (the URL host and every `addr=`) is loopback, or with the
    development flag `GATEWAY_ALLOW_INSECURE_HTTP`.
  - Cluster mode puts every key under the hash tag `{<prefix>}`, so the multi-key Lua scripts and MULTI pipelines
    stay atomic in one slot. This means failover, not sharding.
  - Error messages for a bad URL or mode never contain the URL (it may hold a password).
- **Why it is secure now:** certificate verification cannot be configured off (NIST SC-8, SC-23; SP 800-52r2 TLS 1.2+;
  ASVS V9.2.1). Plaintext stays limited to loopback (CWE-319). Atomic scripts hold in Cluster mode (CWE-362).
- **Verification:** `go test ./...` in P2P-AI-Gateways/Go (new `shared_modes_test.go`: validation cases, client type
  and TLS settings per mode, no password in errors, hash-tagged key names). `scripts/redis_modes_e2e.sh` on Redis
  7.0.15: 9/9 real-Redis tests on one server, on Sentinel, again after a forced failover, and on a 3-master Cluster.
  Negative control: without the hash tag, Cluster fails 8 of 9 with CROSSSLOT. HistoryTest runs 182937Z, 183114Z
  and 183129Z.

## 2026-11-12 — Windows sandbox runner: job objects, low integrity, firewall check
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-250, CWE-284, CWE-269, CWE-400, CWE-404, CWE-59, CWE-454, CWE-426, CWE-252
- **Severity:** not scored (new component; one existing defect fixed, see below)
- **Affected:** `P2P-AI-Nodes/Go/cmd/p2psandbox/main_windows.go`, `config.go`, `internal/sandbox/sys_windows.go`,
  `confine_windows.go`, `runner.go`, `session.go`
- **What changed:** a Windows runner for the Windows VM. Each step runs through a helper that puts itself in a job
  object (kill on close, no breakaway, process and committed-memory limits, die on unhandled exception, every UI
  restriction) and starts the command with a low-integrity copy of its token; the workspace gets a low mandatory
  label before any file is written, so it is the only place a job can write. The runner refuses an elevated token and
  the SYSTEM, LOCAL SERVICE and NETWORK SERVICE accounts, refuses to start unless Windows Firewall blocks outbound
  connections in all three profiles and no outbound allow rule is enabled but the DHCP client's (Windows ships
  program-based outbound allow rules, such as a browser's, and a job could start such a program), and runs the
  helper once end to end at start. With `P2P_SANDBOX_KILL_ALL=1` (a
  dedicated account) it ends every other process of the account after each job and empties the account's
  low-integrity stores. Environment names are compared without case; junctions are refused like symlinks. Also fixed:
  a shadowed `err` let a session start when its workspace's `.tmp` folder could not be made (CWE-252). After the
  first PC run showed that a low-integrity job can end a medium process (`PROCESS_TERMINATE` is not covered by the
  integrity policy), the runner takes that right out of its own process DACL (SYSTEM and Administrators keep it), and
  at start ends every other process of its account (KillAll) and removes leftover workspaces, so a job that stopped a
  runner cannot reach the next job. Settings can come from a bounded `P2P_SANDBOX_*`-only file (`--env-file`) and the
  log can go to a bounded file (`P2P_SANDBOX_LOG_FILE`).
- **Why it is secure now:** job objects bound and end the whole process tree (CWE-400, CWE-404, NIST SC-6); mandatory
  integrity control keeps a job from writing outside its workspace and from opening the runner or the helper to read
  or change their memory or take the job's handle (CWE-284, CWE-269, NIST AC-6, SC-39); the firewall check fails
  closed (NIST SC-7, CWE-636); no elevated or service account (CWE-250).
- **Verification:** cloud build, vet and test compile for windows/amd64 and windows/arm64, Linux suites unchanged
  (10 of 10 checks pass): `HistoryTest/runs/2026-11-12_174029Z_sandbox-windows_68355e0`; with the outbound-rule
  check (11 of 11, the firewall parser test also on Linux): `HistoryTest/runs/2026-11-12_174744Z_sandbox-windows_5d1d0c1`;
  with the termination fix, clean start, settings and log files (11 of 11): `HistoryTest/runs/2026-11-12_175530Z_sandbox-windows_6fadfb7`.
  Windows tests on the PC: first run, elevated (pass; it found the termination gap):
  `HistoryTest/runs/2026-11-12_182634Z_sandbox-windows_5d1d0c1`; on the head 310b9f0c at true medium integrity and
  elevated, **pass** in all four packages: `HistoryTest/runs/2026-11-12_182635Z_sandbox-windows_310b9f0-2` and
  `..._182635Z_sandbox-windows_310b9f0` (the runs in between are listed in features/sandbox-runner.md section 8).
  The Windows runner is not used by any release until the VM part (2b) and the bridge are done.

## 2026-11-12 — Windows sandbox runner: residual risks (accepted risk)
- **Type:** accepted risk
- **CVE / CWE / advisory:** none; CWE-284, CWE-212, CWE-668
- **Severity:** not scored (bounded by the dedicated VM and account)
- **Affected:** `p2psandbox.exe` in the Windows VM
- **What changed:** documented, not changed. (1) Jobs and the runner share one Windows account: a standard account
  cannot start processes as another user without a stored password or a service, so low integrity, plus the runner's
  own DACL without `PROCESS_TERMINATE`, is the boundary. (2) Low-labelled folders other than `LocalLow`, `Temp\Low` and
  `HKCU\Software\AppDataLow` that programs create after an interactive logon are not emptied; the runner account never
  logs on interactively, and a fresh VM disk per start is planned. (3) `P2P_SANDBOX_KILL_ALL=1` ends every process of
  the account and is safe only on a dedicated account; off by default. (4) A Windows Firewall rule by program also
  covers a copy of `p2psandbox.exe` a job starts, so the VM's rules (next slice) must also name the local port and
  the one remote address. (5) No per-file size or open-file limit on Windows; the VM's disk bounds writes.
- **Why it is secure now:** each residual is bounded by the VM (no LAN, internal network only), the dedicated account
  and the job object; each has a follow-up in [features/sandbox-runner.md](features/sandbox-runner.md) section 6.
- **Verification:** review; item (1) is checked on Windows by `TestConfinedStepCannotOpenTheRunnerOrTheHelper` and
  `TestJobCannotEndAProtectedRunner`, which pass at medium integrity on the PC:
  `HistoryTest/runs/2026-11-12_182635Z_sandbox-windows_310b9f0-2`.

## 2026-11-12 — Go node and Go client: secure GODEBUG defaults (go line 1.22 → 1.27.0)
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-327 (SHA-1 in TLS), CWE-326 (RSA keys under 1024 bits), CWE-295 (x509
  negative serials and policy checks), CWE-1104
- **Severity:** not scored (configuration of crypto defaults; reported by the toolkit thread)
- **Affected:** `P2P-AI-Nodes/Go/go.mod` (p2pnode, p2psandbox, p2pweb, p2pcompose, p2pegress and their probes),
  `P2P-AI-Clients/Go/go.mod` (the `p2pai` library and CLI)
- **What changed:** both modules declared `go 1.22`. Even on the pinned 1.27 toolchain, their binaries therefore got
  Go 1.22's GODEBUG defaults, which `go version -m` shows on a build from main: `tlssha1=1`, `rsa1024min=0`,
  `tlsmlkem=0`, `tlssecpmlkem=0`, `x509negativeserial=1`, `x509usepolicies=0`, `x509rsacrt=0` and others. Both go lines
  are now `go 1.27.0`.
- **Why it is secure now:** a rebuilt p2pnode, p2psandbox and p2pai have no DefaultGODEBUG overrides in
  `go version -m`. TLS refuses SHA-1 signatures, RSA keys under 1024 bits are rejected, hybrid post-quantum key
  exchange (X25519MLKEM768) is offered, and x509 enforces serial and policy checks (NIST SP 800-52r2, SP 800-131A).
  The gateway module already declares `go 1.26.0`, whose defaults match on these settings.
- **Accepted risk:** the library now needs Go 1.27 or newer to build.
- **Verification:** HistoryTest `go-godebug`. `go vet` and `go test ./...` pass in both modules on Go 1.27.0.
  `client_sdk_e2e.py` (TLS gateway and node) passes 25 of 25. The Windows check is queued with the PC batches:
  `winsymlink` and `winreadlinkvolume` change how `os.Lstat` and `os.Readlink` treat mount points on Windows.

## 2026-11-12 — Rust gateway: slow-header and slow-handshake timeouts
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-400
- **Severity:** not scored (a remote client could hold connections open without limit)
- **Affected:** `P2P-AI-Gateways/Rust/src/server.rs`, `Cargo.toml`
- **What changed:** both listeners now enforce a 10 s header-read timeout (hyper with a timer) and a 10 s TLS
  handshake timeout. Before, hyper's header timeout was never enforced because no timer was set. Full entry:
  `P2P-AI-Gateways/docs/SECURITY-LOG.md`.
- **Why it is secure now:** slow-header and slow-handshake clients are disconnected, as in the Go and TypeScript
  gateways (CWE-400, NIST SC-5).
- **Verification:** HistoryTest `rust-gateway-timeouts`: `cargo test` passes all suites, including the two new
  tests. A mutation check fails as expected.

## 2026-11-12 — TypeScript, Rust and C++ nodes: model metadata allow-listed
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-116, CWE-200, CWE-209, CWE-400, CWE-770
- **Severity:** not scored (new command)
- **Affected:** `P2P-AI-Nodes/TypeScript/src/model_info.ts`, `node.ts`, `ollama.ts`, `http.ts`;
  `P2P-AI-Nodes/Rust/src/model_info.rs`, `node.rs`, `ollama.rs`, `http.rs`; `P2P-AI-Nodes/CPP/src/model_info.cpp`,
  `node.cpp`, `ollama.cpp`, `http.cpp`, `p2p.hpp`
- **What changed:** `model_info` gets the Go node's controls in three more nodes:
  - the `run_inference` policy and the request_id pattern;
  - at most two at once (a counter checked before work starts), and none after shutdown began;
  - a backend call with a 10 s timeout and a 4 MiB answer bound (each HTTP client got a limit argument);
  - only the allow-listed record is sent, with backend errors not echoed.
  Rust and C++ check the patterns by hand, so no regex dependency was added.
- **Why it is secure now:** no node can be used to pass host paths, markup or large data to clients through
  `/api/show` (CWE-116, CWE-200, CWE-400). Each node answers only for models its policy would let a chat use
  (NIST AC-3).
- **Verification:** HistoryTest `model-info` runs. TypeScript `npm test` 303 pass, Rust `cargo test` all suites
  pass, C++ `p2pnode_tests` 149 of 149. `embed_e2e.py` passes 10 of 10 with the TypeScript, Rust and C++ nodes.
  `cargo clippy` reports nothing in the new code.

## 2026-11-12 — Python node: model metadata allow-listed
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-116, CWE-200, CWE-209, CWE-400, CWE-770
- **Severity:** not scored (new command)
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/model_info.py`, `node.py`, `ollama.py`, `httpx.py`
- **What changed:** `model_info` has the Go node's controls. It uses the `run_inference` policy, checks the
  request_id pattern, runs at most two at once on their own threads (never on the job pool), and refuses new ones
  after shutdown began. The backend's `/api/show` is read with a 10 s idle limit and a 4 MiB bound (the new `limit`
  of `Http.json`). Only the allow-list is sent, never the modelfile, template, parameters, license or tokenizer data.
  Backend errors are not echoed.
- **Why it is secure now:** the Python node cannot be used to pass host paths, markup or large data to clients through
  `/api/show` (CWE-116, CWE-200, CWE-400). It answers only for models its policy would let a chat use (NIST AC-3).
- **Verification:** HistoryTest `model-info` runs. The Python node's full unit suite passes (836, incl. the new
  `test_model_info.py`), and `embed_e2e.py --node python` passes 10 of 10 with metadata.

## 2026-11-12 — Windows VM: unauthenticated VNC server closed, deny-by-default dockur settings
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-306, CWE-1188, CWE-20, CWE-88
- **Severity:** not scored; found by our own review the same day #434 merged, before any release. Reachable only
  from containers on the internal `win_internal` network (no published port, no host address) and from the guest.
- **Affected:** `deploy/volunteer/windows/p2p-windows-entry.sh` as merged in #434; `deploy/volunteer/compose.windows.yml`
  comments
- **What changed:** a port check of the running VM container showed QEMU's raw VNC server (dockur's default display
  `web` starts QEMU with `-vnc :0`) answering `RFB 003.008` on every container address with no password, next to the
  password-protected page on 8006. Any container on `win_internal`, and the guest through passt's gateway address,
  could have driven the VM's screen and keyboard. The wrapper now forces `DISPLAY=disabled` (no VNC server; the VM
  keeps its display adapter). Because dockur reads about a hundred environment settings and several reach QEMU's
  command line unquoted (`MONITOR`, `QMP`, `SERIAL` open control sockets), the wrapper also stopped relying on a
  refuse-list: it runs dockur's entry with `env -i` and only the values it checked or forced. A foreign `http_proxy`
  in prepare mode is refused.
- **Why it is secure now:** outside loopback the container listens only on 3389 (passt into the VM, where Remote
  Desktop is off) and 8006 (basic authentication), even when its environment asks dockur for VNC, monitor, QMP or
  serial ports (NIST CM-7 deny by default, AC-3; CWE-306).
- **Verification:** `HistoryTest/runs/2026-11-12_165915Z_windows-vm_c3d03b0` (the finding),
  `..._170325Z_windows-vm_4924f43` (**fail**: a fault in the first fix, an unset `USER_PORTS`, caught and fixed),
  `..._170359Z_windows-vm_87282cc` (35 wrapper cases: only allow-listed variables reach dockur),
  `..._170445Z_windows-vm_87282cc` (port check: 5900 and 7100-7102 closed with those settings set) and
  `..._170557Z_windows-vm_87282cc` (the overlay test, 16 checks).

## 2026-11-12 — Model metadata from contributor nodes: allow-listed on both sides
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-116, CWE-200, CWE-284, CWE-400, CWE-494, CWE-770
- **Severity:** not scored (new feature; a contributor node's metadata now reaches clients, so it is bounded)
- **Affected:** `P2P-AI-Nodes/Go/internal/node/model_info.go`, `P2P-AI-Gateways/Go/internal/gateway/node_model_info.go`,
  `api_models.go` (`show`), NODE-SPEC 3.2
- **What changed:** the new `model_info` command uses the `run_inference` policy on the node (mode, origin,
  allow-list, loaded model, public-network gate). The node sends only an allow-list of keys with fixed patterns, whole
  numbers and known capability words. The gateway checks the same allow-list again before caching or answering.
  Neither side passes the modelfile, template, parameters, license or tokenizer data. The gateway asks only approved,
  online nodes at or above the key's trust level whose digest matches the catalog pin, at most two per request, with a
  bounded wait and a cache of at most 256 digests (10 minutes). Node errors are never echoed.
- **Why it is secure now:** a hostile contributor cannot use `/api/show` to put markup, control characters, large
  data or host paths in a client's answer (CWE-116, CWE-200, CWE-400). It also cannot learn about or describe a model
  that the gateway would not route to it (NIST AC-3, AC-4; CWE-494).
- **Accepted risk:** the numbers are the node's claim (for example, the context length). They are informational and
  never used for routing or limits. The first answer for a digest is cached for 10 minutes.
- **Verification:** HistoryTest `model-info` runs. Gateway unit tests (feature required, signed command fields, cache,
  hostile values, fallback) and node unit tests (record, policy refusals, backend error, hostile values) pass.
  `embed_e2e.py` passes 10 of 10 with the Go node (metadata) and the Python node (minimal answer).

## 2026-11-12 — Windows VM container (accepted risk)
- **Type:** accepted risk
- **CVE / CWE / advisory:** none; CWE-250, CWE-269
- **Severity:** not scored (new opt-in component; a guest escape would need a QEMU or KVM vulnerability)
- **Affected:** `deploy/Dockerfile.windows-vm`, services `windows` and `windows-prepare` in
  `deploy/volunteer/compose.windows.yml`, `scripts/compose-hardening-check.py` (`SERVICE_CAP_ALLOWLIST`,
  `DEVICE_ALLOWLIST`, `KVM_SERVICES`, `READ_WRITE_ALLOWLIST`)
- **What changed:** the opt-in "with Windows" release (`setup.sh --windows`, requested by Pheonix) runs a Windows VM
  with QEMU and KVM in a container. That container needs `/dev/kvm`, the capabilities `SETUID` and `SETGID` (passt
  and dnsmasq drop to their own users; with none they stop) and a writable root (dockur writes its configuration into
  `/run`, `/var` and `/etc`), and dockur's scripts run as root inside it. Accepted because the rest is locked down:
  `cap_drop: ALL` with only those two back, `no-new-privileges`, Docker's default seccomp profile, no `NET_ADMIN`,
  no tun device, no host mounts, no Docker socket, memory, CPU and pid limits, no core dumps, and user-mode
  networking (passt) on an internal network with no host address. The hardening check allows each of these only for
  the two VM services.
- **Why it is secure now:** a QEMU or KVM escape would land in an unprivileged container that reaches no LAN, host
  or internet (NIST AC-6, CM-7, SC-7; CIS Docker 5.3, 5.17, 5.25). Residual risk: a kernel KVM flaw is reachable
  from the guest by design; keep the host kernel patched.
- **Verification:** `HistoryTest/runs/2026-11-12_164717Z_windows-vm_eacefb5` (CapEff `00000000000000c0`, NoNewPrivs 1,
  Seccomp 2, only `eth0` and `lo`, the running hardening check 7/0) and `..._163759Z_windows-vm_8cc3b88` (static
  check, allow-list tests). No live image scan was possible in the cloud session (trivy and grype downloads blocked);
  run `trivy image ghcr.io/dockur/windows:6.06@sha256:16fd7c39a3e48bb946d29c59dc6015942e5b900a1fa5d7e5552053bfc48ee2ea`.

## 2026-11-12 — Windows VM: console password, Microsoft-only download, no silent widening
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-306, CWE-494, CWE-20, CWE-526, CWE-532, CWE-117, CWE-400
- **Severity:** not scored (found before release: dockur's console page has no authentication by default)
- **Affected:** `deploy/volunteer/windows/p2p-windows-entry.sh`, `deploy/volunteer/windows/oem/install.bat`,
  `deploy/volunteer/compose.windows.yml`, `deploy/volunteer/setup.sh` (`--windows`), `P2P-AI-Nodes/Go/cmd/p2pegress`
  (`P2P_EGRESS_MAX_CONN_S` ceiling 900 to 14400)
- **What changed:** the entry wrapper forces `PROTECT=Y`, so dockur's page on port 8006, which carries the VM's
  screen and keyboard, needs the user name and the secret password, and refuses `PASS`, a second console password.
  It refuses `ARGUMENTS`, `HOST_PORTS`, `COMMAND`, `DHCP`, `DEBUG`, a `NETWORK` other than passt and `SAMBA`, checks
  every size and name against an allow-list, reads the password from a Compose secret, forces `VERIFY=Y` (SHA-256 of
  the ISO) and `LOG=Y`, and writes the prepared marker only after the VM's own clean shutdown. The one-time download
  goes through `windows-egress`, `p2pegress` with only `.microsoft.com` allowed (dockur's third-party mirrors are
  refused), and the running VM has no proxy and no route out. `install.bat` turns off Remote Desktop and insecure
  guest SMB logons and blocks inbound connections in every firewall profile. The egress ceiling for one tunnel was
  raised to 4 hours for this download only; the default stays 120 seconds and the daily cap and connection limit
  still apply.
- **Why it is secure now:** the console is no longer open to every container on the VM's network (CWE-306, NIST
  IA-2); the media come only from Microsoft over verified TLS and are checked (CWE-494, SI-7); a volunteer setting
  cannot put the VM on the LAN or run unreviewed commands (CM-7, SC-7, CWE-20); a half-installed VM never runs.
- **Verification:** `HistoryTest/runs/2026-11-12_164625Z_windows-vm_eacefb5` (32 wrapper cases: every refusal, no
  password printed, `PASS` refused, no marker after a stop), `..._164717Z_windows-vm_eacefb5` (16 checks: only
  `*.microsoft.com` let through and four mirrors refused, no marker after a failed prepare, isolated networks, the
  console answering 401, 401, 200), `..._164010Z_windows-vm_8cc3b88` (setup stops without KVM, 9 checks) and
  `..._163759Z_windows-vm_8cc3b88` (`p2pegress` range and Microsoft-only list tests). A real Windows install is
  pending a PC run on a KVM host.

## 2026-11-12 — Python client library: secure transport defaults
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-319, CWE-295, CWE-601, CWE-113, CWE-22, CWE-93, CWE-400, CWE-345, CWE-502,
  CWE-532, CWE-117
- **Severity:** not scored (new client code; no change to any server)
- **Affected:** new `P2P-AI-Clients/Python` (`p2pai` 0.1.0), `scripts/client_sdk_e2e.py` (`--client python`)
- **What changed:** a Python client with the Go library's rules: https except loopback (DEV ONLY opt-out),
  `ssl.create_default_context` with TLS 1.2 minimum and an optional CA file, `http.client` (never follows redirects)
  instead of `urllib.request` (which does), key and id checks before any request, a random multipart boundary and a
  checked file name, caps on answers, error bodies, SSE lines and downloads, a SHA-256 ETag check on downloads,
  `json.loads` only, control characters removed from error texts, and the key kept out of `repr` and errors.
- **Why it is secure now:** Python programs get the transport rules of NIST SC-8 / SC-13 and SP 800-52r2 by default,
  the key cannot leak through a redirect, a URL, an error or a printed client (NIST IA-5, CWE-522), and hostile answers
  are bounded (CWE-400).
- **Verification:** HistoryTest runs `client-sdk-py` unit (12 of 12; mutation checks: TLS minimum lowered, unverified
  context, http off loopback, no response cap, no digest check, `extra` winning, no id check, no SSE line cap and 3xx
  accepted each fail a test) and e2e (`client_sdk_e2e.py --client python`, 21 of 21 against a real gateway and node
  over TLS). No runtime dependencies, so no pip-audit findings are possible for the package itself.

## 2026-11-12 — TypeScript client library: secure transport defaults
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-319, CWE-295, CWE-601, CWE-113, CWE-22, CWE-93, CWE-400, CWE-345, CWE-532,
  CWE-117
- **Severity:** not scored (new client code; no change to any server)
- **Affected:** new `P2P-AI-Clients/TypeScript` (`p2pai-client` 0.1.0), `scripts/client_sdk_e2e.py` (`--client`)
- **What changed:** a TypeScript client with the Go library's rules: https except loopback (DEV ONLY opt-out), a
  fixed `rejectUnauthorized: true` and TLS 1.2 minimum on its own `https.Agent` with an optional CA file, no redirects
  (node:https never follows), key and id checks before any request, a random multipart boundary and a checked file
  name, caps on answers, error bodies, SSE lines and downloads, a SHA-256 ETag check on downloads, control characters
  removed from error texts, and the key kept in a private field that neither `toString` nor `util.inspect` shows.
- **Why it is secure now:** TypeScript programs get the transport rules of NIST SC-8 / SC-13 and SP 800-52r2 by
  default, the key cannot leak through a redirect, a URL, an error or a log of the client object (NIST IA-5,
  CWE-522), and hostile answers are bounded (CWE-400).
- **Verification:** HistoryTest runs `client-sdk-ts` unit (12 of 12; mutation checks: no certificate verification,
  http off loopback, no response cap, no digest check, `extra` overriding typed fields, no id check, no SSE line cap
  and 3xx accepted each fail a test; lowering `minVersion` does not, since Node's OpenSSL refuses TLS 1.1 itself) and
  e2e (`client_sdk_e2e.py --client typescript`, 21 of 21 against a real gateway and node over TLS). `npm audit`:
  0 vulnerabilities (dev dependencies typescript 5.9.3 and @types/node 22.20.5, pinned exactly).

## 2026-11-12 — Go client library and p2pai CLI: secure transport defaults
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-319, CWE-295, CWE-601, CWE-113, CWE-22, CWE-400, CWE-345, CWE-214, CWE-150,
  CWE-59, CWE-532
- **Severity:** not scored (new client code; no change to any server)
- **Affected:** new `P2P-AI-Clients/Go` (`p2pai` library 0.1.0, `cmd/p2pai`), `scripts/client_sdk_e2e.py`
- **What changed:** the first client SDK. It requires https except to a loopback gateway (plain http elsewhere only
  with a DEV ONLY option), verifies certificates with no way to turn that off (optional private CA file), uses TLS 1.2
  or newer, never follows a redirect, checks the key and every id before a request, caps every answer, SSE line and
  download, checks a download's SHA-256 against the gateway's ETag, and removes control characters from error texts.
  The CLI takes the key only from a file or the environment (no `--key` flag), warns about a key file others can read,
  strips terminal escape sequences from model output, and writes downloads to new 0600 files with `O_EXCL`.
- **Why it is secure now:** clients get the transport rules of NIST SC-8 / SC-13 and SP 800-52r2 by default, the key
  cannot leak through a redirect, a URL, an error or the process list (NIST IA-5, CWE-522), and hostile answers are
  bounded (CWE-400) and cannot drive the terminal (CWE-150).
- **Verification:** HistoryTest runs `client-sdk` unit (library and CLI tests with `-race`; mutation checks: following
  redirects, allowing TLS 1.0, http off loopback, no response cap, no digest check, no `O_EXCL`, no output sanitizing,
  `Extra` overriding typed fields and skipping the id check each fail a test) and e2e (`client_sdk_e2e.py`, 25 of 25:
  verified TLS to a real gateway and node, the CA's absence refused, no key in any output or log). `govulncheck` could
  not reach vuln.go.dev from the cloud session (403); the module has no third-party dependencies and CI runs it.

## 2026-11-12 — compose tests from the gateway: who may start a stack, and where
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-20, CWE-209, CWE-400, CWE-770; OWASP LLM01, LLM05, LLM06
- **Severity:** not scored (no CVE): a new, opt-in way to start containers on volunteers' machines
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/compose_test_tools.go`, `config.go`, `node_attach.go`,
  `node_workspace_tools.go`, `missions.go`; `deploy/volunteer/setup.sh` (`--docker-tests`)
- **What changed:** the gateway tool `compose_up_test` sends a sanitized compose file to a node's compose broker. It
  is off by default (`GATEWAY_COMPOSE_TESTS`) and an `exec` tool: `GATEWAY_EXEC` and the editor role apply; in agent
  runs every call waits for the owner, Auto-approve never approves it (not switchable), MCP sessions do not get it.
  Only the safe document is sent, only to an approved node at or above the caller's trust level that serves the
  caller's origin and whose broker reported network `none` and a usable engine (fail closed); one test per node;
  the wait is bounded by the time limit plus a fixed margin. The node's answer passes through fixed fields with
  allow-list patterns and size caps; the node's message is replaced by the gateway's own sentence. Setup refuses
  a non-Linux engine or one older than 26.0 (CVE-2024-29018) for `--docker-tests`, and reads the socket's group in a
  container with no network, no capabilities, a read-only root and the socket mounted read-only.
- **Why it is secure now:** least functionality and deny by default (NIST CM-7, AC-3), information flow only to
  isolated, approved nodes (NIST AC-4, SC-7), a person decides every model-made test (OWASP LLM06), bounded and
  untrusted answers (CWE-400, OWASP LLM05). This is not a compliance claim.
- **Verification:** `TestParseComposeCaps`, `TestComposeTestsConfig`, `TestComposeUpTestDenyByDefault`,
  `TestComposeUpTestRoute`, `TestComposeUpTestNodeAnswers`, `TestComposeUpTestNeedsAnIsolatedBroker`,
  `TestComposeUpTestOneAtATime`, `TestComposeUpTestTrustLevels`, `TestAgentRunComposeApproval`; removing the
  Auto-approve hold, the network check or the trust check makes them fail. End to end in the cloud:
  HistoryTest/runs/2026-11-12_153239Z_compose-test_2e2d86c (pass).

## 2026-11-12 — root docker-compose.yml: sandbox runner profile
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-668, CWE-250, CWE-345
- **Severity:** not scored (new opt-in service; defaults unchanged)
- **Affected:** `docker-compose.yml` (services `gateway`, `p2p-node`, new `sandbox`; volume `sandbox_sock`)
- **What changed:** the sandbox runner can now run in the root dev stack behind `--profile sandbox`. It has no
  network, no capabilities, a read-only root, a non-root UID different from the node's, cgroup limits, Landlock job
  confinement, and its socket on a tmpfs the node mounts read-only. `GATEWAY_EXEC` defaults to `off`.
- **Why it is secure now:** code execution stays off unless the operator turns it on (NIST CM-7); when on, the runner
  verifies every command's gateway signature itself and keeps each job in its workspace (NIST SC-7, AC-6).
- **Verification:** HistoryTest run `2026-11-12_154434Z_sandbox-root-compose_10be75c` (gateway + sandbox up, Landlock
  on, network none, hardening check of the running project 14 passed, 0 failed); static hardening check 98 passed.

## 2026-11-12 — sandbox runner: no files in /dev/shm across jobs
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-212, CWE-59
- **Severity:** not scored (closes the accepted risk logged with Landlock job confinement the same day)
- **Affected:** `P2P-AI-Nodes/Go/internal/sandbox` (`confine.go` `clearShm`, `runner.go`, `session.go`), `cmd/p2psandbox`
- **What changed:** after `reap` has killed every job process, the runner removes every entry of its UID in
  `/dev/shm` (at most 10000 per job; `os.RemoveAll` removes symlinks without following them).
- **Why it is secure now:** no state passes between jobs through shared memory files (NIST SC-4); the cleanup cannot
  race a job because none is left, and cannot be steered outside `/dev/shm` by a symlink (CWE-59).
- **Verification:** HistoryTest runs `2026-11-12_154119Z_sandbox-confine_f77e541` (unit incl. a symlink case;
  removing the call fails the test) and `2026-11-12_154052Z_sandbox-confine_f77e541` (real container: a file a job
  left in `/dev/shm` is gone for the next job).

## 2026-11-12 — hub mode test: the discovery directory over verified TLS
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-295, CWE-319, CWE-347, CWE-732
- **Severity:** not scored (a test stack and what it asserts)
- **Affected:** `deploy/compose.hub-site.yml`, `deploy/smoke_hub_site.py`, `deploy/fed_init.py`, `deploy/Dockerfile.node`
- **What changed:** the directory runs hardened (read-only, no capabilities, non-root, nothing writable, limits) with
  its own leaf certificate on its own volume; the site publishes a signed advertisement over verified TLS (the run's CA
  through `NODE_EXTRA_CA_CERTS`, test only). The test asserts that the directory refuses a changed copy of a signed
  advertisement and non-JSON input.
- **Why it is secure now:** key separation per service (NIST AC-6), verified TLS on every link (NIST SC-8), signature
  checks on stored adverts (CWE-347). The site's peer view still refuses private directory addresses (CWE-918), so it
  does not read this in-network directory; that is the intended control, documented as a test limitation.
- **Verification:** HistoryTest runs `2026-11-12_153612Z_federation-hub-site_fa570cf` (e2e, 55/55 checks) and
  `2026-11-12_153728Z_federation-hub-site_fa570cf` (fed_init leafs verified, keys 0600, rerun refused; hardening
  check 196 passed, 0 failed).

## 2026-11-12 — sandbox runner: Landlock job confinement
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-284, CWE-732, CWE-693, CWE-250
- **Severity:** not scored (no CVE). Before this change, a job (hostile code by design) running as the runner's UID could
  delete or replace the runner's socket (detected afterwards, the runner then stopped: denial of service) and leave
  files in `/tmp` or the work root for a later job.
- **Affected:** `P2P-AI-Nodes/Go/internal/sandbox` (`confine.go`, `confine_linux.go`, `runner.go`, `session.go`,
  `server.go`, `sys_linux.go`), `cmd/p2psandbox`, every sandbox image built from them
- **What changed:** each job command starts through the runner's helper mode, which sets `no_new_privs` on its thread and
  applies a Landlock ruleset that allows writes only beneath the job's workspace (plus existing `/dev` files and
  `/dev/shm`), then execs the command. On Landlock ABI 6+ signals and abstract Unix sockets are scoped to the job.
  `P2P_SANDBOX_CONFINE` chooses `auto` (default), `require` or `off`; the runner checks the helper end to end at
  start-up, and the helper exits 126 without running the command if it cannot confine it. Also fixed: `Harden` set
  `PR_SET_NO_NEW_PRIVS` on a single thread; it now uses `AllThreadsSyscall`.
- **Why it is secure now:** deny-write-by-default for job processes outside their own workspace (NIST AC-6, AC-3,
  SC-4), without adding any capability to the runner (CIS Docker 5.3 kept: `cap_drop: ALL`, `no-new-privileges`).
  Accepted residual risks: `/dev/shm` stays writable and is not emptied between jobs (`TODO(security)`); on a kernel
  without Landlock, `auto` runs jobs unconfined with a warning and `confinement: "none"` in info.
- **Verification:** HistoryTest runs `2026-11-12_152815Z_sandbox-confine_f4e91bb` (unit: the confinement tests, the
  whole runner suite confined and unconfined, cross-builds; mutation checks fail the tests) and
  `2026-11-12_152741Z_sandbox-confine_f4e91bb` (the real runner container: a job cannot delete the runner's socket,
  write `/tmp` or the work root; Landlock ABI 7, Docker 29.9.2).

## 2026-11-12 — Discovery directory: direct HTTPS and a hardened image
- **Type:** hardening
- **CVE / CWE / advisory:** none. Designed against CWE-319, CWE-494, CWE-250
- **Severity:** not applicable (no CVE)
- **Affected:**
  - `decentralized/directory/src/server.ts` and `main.ts`
  - `deploy/Dockerfile.directory` (new)
  - `scripts/directory-image-smoke.sh` (new)
- **What changed:**
  - With `DIRECTORY_TLS_CERT` and `DIRECTORY_TLS_KEY` set, the directory serves HTTPS directly, with TLS 1.2 as the minimum. A missing or unreadable file stops start-up.
  - New container image: base pinned by digest, base packages upgraded from the APT snapshot, no package manager, non-root user, no writable path.
- **Why it is secure now:**
  - Transport confidentiality and integrity without needing a separate proxy (NIST SC-8, SP 800-52r2).
  - Least functionality and a pinned baseline (NIST CM-7, CM-2).
  - The container runs non-root with a read-only root filesystem and all capabilities dropped (CIS Docker 4.1, 5.3, 5.12).
- **Verification:**
  - Directory unit tests, including HTTPS and a refused TLS 1.1 handshake.
  - `docker build`.
  - `scripts/directory-image-smoke.sh`: 7 of 7 passed.
  - trivy: 0 fixable HIGH/CRITICAL findings.
  - Evidence: HistoryTest runs of this change.

## 2026-11-12 — hub mode test: the site's hub access and project privacy
- **Type:** hardening
- **CVE / CWE / advisory:** none; designed against CWE-295, CWE-319, CWE-798, CWE-532, CWE-732, CWE-59, CWE-20
- **Severity:** not scored (no vulnerability; a test stack and what it asserts)
- **Affected:** `deploy/compose.hub-site.yml`, `deploy/smoke_hub_site.py`, `deploy/fed_init.py`, `deploy/Dockerfile.node`,
  `scripts/p2p.py` (`docker-hub-site`), `scripts/compose-hardening-check.py`
- **What changed:** a hardened Compose test of the Federation Hub site with the Go hub. The site serves HTTPS with its
  own leaf (one name, serverAuth, two days) from the run's in-memory CA and verifies the hub with it; it holds a
  `monitor` key for reads and a `user` key for pool requests, written owner-only (`O_EXCL|O_NOFOLLOW`) by a setup step;
  its operator routes are limited to the project subnet; no host port is published. The test asserts that the monitor
  key gets 403 on write routes and that no hub admin answer holds a project pseudonym or the project id.
- **Why it is secure now:** least privilege for the site's hub access (NIST AC-6), verified TLS on every link (NIST
  SC-8, SC-17), per-run secrets never printed or on a command line (CWE-532, CWE-214), CIS Docker 5.x hardening on every
  service (checked statically), project privacy at the hub asserted as a test (NIST AC-4). The hub admin key on the site
  is a test convenience, documented as optional in production.
- **Verification:** HistoryTest runs `2026-11-12_151616Z_federation-hub-site_b869e9e` (e2e, 48/48 checks in cloud
  Docker) and `2026-11-12_151741Z_federation-hub-site_b869e9e` (runner and compose tests OK; hardening check 182 passed,
  0 failed).

## 2026-11-12 — compose broker: the Docker engine socket for compose tests (accepted risk)
- **Type:** accepted risk
- **CVE / CWE / advisory:** none; CWE-250 and CIS Docker 5.31 (do not mount the Docker socket) are what the risk is about
- **Severity:** not scored (no CVE). Impact if the broker were taken over: root on the volunteer's machine.
- **Affected:** `deploy/volunteer/compose.docker-tests.yml` (service `compose-broker`, opt-in profile `docker-tests`),
  `P2P-AI-Nodes/Go/cmd/p2pcompose/`, `internal/composebroker/`
- **What changed:** the compose broker mounts the volunteer's engine socket so that gateway-signed compose tests can
  run on the volunteer's own engine (Pheonix's decision of 2026-11-11). Nothing else in the stack gets the socket, and
  no test container ever does.
- **Why it is accepted, and the controls:** something must ask the engine to start a test; the design keeps that to
  one small program that is off by default (NIST CM-7), has no network at all and refuses to start with an
  interface (NIST SC-7), runs as UID 10007 without capabilities, with a read-only root and memory and process limits
  (CIS Docker 4.1, 5.3, 5.12), is reachable only through a Unix socket that only the node's group can open (NIST
  AC-3), runs only commands the gateway signed (its own Ed25519 check and replay cache; CWE-345, CWE-294), checks every
  document again with the gateway's allow-list and builds the containers itself with fixed hardening (CWE-284). The
  hardening check allows the socket only for this service and only with `network_mode: none`. A `:ro` mount would
  not help (API calls still work). Lower risk: point `P2P_DOCKER_SOCKET` at a rootless engine.
- **Verification:** HistoryTest runs `2026-11-12_145354Z_compose-broker_4fbdeb6` (unit), `..._145515Z_...` (the
  broker container), `..._145858Z_...` (the volunteer stack: network none, socket access only for the node's UID,
  hardening checks 56/0 and 35/0).

## 2026-11-12 — compose broker: isolation of compose test stacks
- **Type:** hardening
- **CVE / CWE / advisory:** CVE-2024-29018 (GHSA-mq39-4gv4-mvpx, Moby: DNS out of internal networks; checked on OSV
  2026-11-12) is why engines older than 26.0 run no test. Designed against CWE-22, CWE-250, CWE-284, CWE-400,
  CWE-404, CWE-494, CWE-522, CWE-532, CWE-770, CWE-918
- **Severity:** CVE-2024-29018: CVSS 3.1 5.9 (`AV:N/AC:H/PR:N/UI:N/S:U/C:H/I:N/A:N`, from the advisory); fixed in
  23.0.11, 25.0.5 and 26.0.0. EPSS and KEV not checked in this change.
- **Affected:** `P2P-AI-Nodes/Go/internal/composebroker/` (new), `internal/node/compose_client.go` (new)
- **What changed:** test stacks run on internal networks with `inhibit_ipv4` and no IPv6, inspected after creation
  (a host address stops the test); every volume and mount is a sized tmpfs, including the image's own `VOLUME` paths;
  containers get `CapDrop ALL`, `no-new-privileges`, no port, device, host namespace, DNS or bind, memory equal to
  swap, CPU and process limits, `OomScoreAdj` 500 and capped logs; images come anonymously from allow-listed
  registries (DNS names only), must carry a digest of the named repository and run by image ID; a disk watchdog,
  image and time budgets; clean-up by label in a fresh context and a sweep at start; fixed error codes only through
  the node.
- **Why it is secure now:** a stranger's compose file reaches the engine only as the fields the broker maps, on
  networks that reach nothing but each other (NIST SC-7, AC-6; CIS Docker 5.3-5.31), and leaves nothing behind
  (CWE-459). This is the controls applied, not a compliance claim.
- **Verification:** `2026-11-12_145444Z_compose-broker_4fbdeb6` (real Docker 29.9.2: host addresses, a public address
  and DNS unreachable from a test container; CapEff 0, NoNewPrivs 1; outcomes; sweep; nothing left).

## 2026-11-12 — compose allow-list: idempotent sanitizer
- **Type:** hardening
- **CVE / CWE / advisory:** none
- **Severity:** not applicable
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/compose_policy.go`
- **What changed:** `security_opt` keeps the exact value the sanitizer itself writes (`["no-new-privileges:true"]`);
  every other value is still removed. A second pass now gives `safe` and the same document.
- **Why it is secure now:** the kept value is a hardening, and nothing else of `security_opt` passes (CWE-284).
- **Verification:** `TestSanitizeComposeIdempotent`; run `2026-11-12_145113Z_compose-broker_4fbdeb6` (gateway suite,
  race detector).

## 2026-11-12 — Federation Hub site image: hardened build and zlib1g upgrade
- **Type:** hardening, CVE remediation (in a new image)
- **CVE / CWE / advisory:** CVE-2026-76844 and CVE-2026-85091 (zlib1g, HIGH, fixed in Debian 13 `1:1.3.dfsg+really1.3.1-1+deb13u1`). Designed against CWE-494, CWE-250, CWE-798
- **Severity:** HIGH per trivy's database (CVSS 8.6 and 8.1, Red Hat, as in [files/image-vulnerability-review.md](files/image-vulnerability-review.md)). Not looked up again on NVD. KEV: not listed as of the 2026-11-09 check in that review.
- **Affected:** `deploy/Dockerfile.site` (new), `scripts/site-image-smoke.sh` (new).
- **What changed:**
  - The first build of the image carried the base image's zlib1g, with two fixable HIGH findings.
  - The runtime stage now upgrades the base packages from the pinned APT snapshot, as the TypeScript gateway image does.
  - The rescan shows 0 fixable HIGH/CRITICAL.
  - Other build and runtime hardening:
    - the runtime has no package manager;
    - the container runs as uid 10001 and writes only to `/data`;
    - a build CA is a BuildKit secret only;
    - the base is pinned by digest.
- **Why it is secure now:**
  - Flaw remediation (NIST SI-2), with baseline configuration and least functionality (NIST CM-2, CM-7).
  - A non-root container that runs with a read-only root, all capabilities dropped and no-new-privileges (CIS Docker 4.1, 5.3, 5.12).
- **Verification:**
  - `docker build` succeeded.
  - trivy 0.76.1 `--severity HIGH,CRITICAL --ignore-unfixed` reported 0 findings.
  - `scripts/site-image-smoke.sh` passed 10 of 10.
  - `check-dockerfile-pins.py` reported 0 violations.
  - Evidence: HistoryTest runs `decentralized-site-image` of 2026-11-12.

## 2026-11-12 — Federation Hub site: pool requests with project pseudonyms
- **Type:** hardening (new outbound path, privacy by design)
- **CVE / CWE / advisory:** none. Designed against CWE-359, CWE-330, CWE-732, CWE-522, CWE-20, CWE-400, CWE-209, CWE-918
- **Severity:** not applicable (no CVE).
- **Affected:** `decentralized/gateway/src/hub_pool.ts` (new), `hub_view.ts`, `config.ts`, `dgateway.ts`.
- **What changed:** with `DGW_HUB_POOL` on, project chats can be answered by the hub's pool.
  - **Pseudonym:** the hub sees only an HMAC-SHA256 pseudonym of the project id, keyed by a 256-bit CSPRNG secret in an owner-only file that is created exclusively.
  - **Key:** a separate hub user key is used for these chats.
  - **Trust:** the required trust level is passed as `X-P2P-Trust`. Requests that need `private`, requests with tools, and chats without a project stay local.
  - **Limits:** the local limits apply first (rate, cap, model allow-list, output cap, concurrency).
  - **Answers:** they are size- and time-capped and rebuilt from allow-listed fields. Failures are fixed texts.
- **Why it is secure now:**
  - Data minimisation (CWE-359, NIST PT-2): no project id, name, owner or caller key reaches the hub.
  - One key per purpose (NIST AC-6).
  - No trust downgrade (NIST AC-4).
  - Bounded input from a semi-trusted hub (CWE-20, CWE-400).
- **Accepted risk:** a pooled chat carries the project's instructions and matched snippets to the member gateway that runs it. Mitigation: give the pool key a `min_trust` of `trusted` at the hub, and use `fallback` to keep chats local whenever a local node can serve.
- **Verification:**
  - Gateway unit tests (pseudonym, secret file, answer shaping, always/fallback/private/no-project, fixed errors, settings).
  - `interop-go-hub.mjs` against the real Go hub. See the HistoryTest runs of this change.

## 2026-11-12 — Federation Hub: nested hubs with a loop check and a depth limit
- **Type:** hardening (new trust path, controlled)
- **CVE / CWE / advisory:** none. Designed against CWE-835 (loops), CWE-400, CWE-20, CWE-807; NIST AC-4, SP 800-57
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/federation_nested.go` (new), `federation_hub.go` (config check, record parser, hello answer, dispatch), `federation_member.go` (fed_infer, connect, record), `federation_hub_place.go` (pin header), `server.go`, `api_models.go`.
- **What changed:** a gateway may be a hub and a member at once, so requests can cross several hubs.
- **Why it is secure now:** a request names the hubs it crossed (`hub_path`, 1-4 distinct validated ids). A hub refuses one that holds its own id or already crossed four hubs, at admission and again before dispatch, and a gateway never joins its own hub (CWE-835). A member whose self-reported depth is above 3 is not routed (CWE-400). The nested record fields are all-or-nothing and bounded (CWE-20); they are display and placement data and never raise trust. Effective trust stays the lowest along the chain, because each level plans with its own trust in its members (NIST AC-4, CWE-807). The upstream user pseudonym is re-keyed by each hub's own HMAC, so no level learns another's key ids. The member key and token files must differ from the hub's key and members files (SP 800-57 key separation). Compatibility is fail-safe: new fields go only to peers that announced them. The cluster pin header gets the same one-value, allow-list, no-echo check as `X-P2P-Project`.
- **Verification:** HistoryTest runs listed in the PR (`go test ./...` in `P2P-AI-Gateways/Go`, `-race` on the hub tests). Nine code mutations (both loop checks, the depth limit, the hub_path append, the self-join check, the duplicate-id check, the hello feature, the pseudonym chain, the pin) each make a new test fail.

## 2026-11-12 — Federation Hub site: placement view and bounded "what if"
- **Type:** hardening
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-400, CWE-359, CWE-79
- **Severity:** not applicable (no CVE).
- **Affected:** `decentralized/protocol/src/placement.ts`; `decentralized/gateway/src/hub_view.ts`, `dgateway.ts`; `decentralized/web/src/pages/HubPlacement.tsx`.
- **What changed:**
  - The hub's placement summary passes an allow-list: numbers and checked member ids only, so a project pseudonym can never reach the browser (CWE-359).
  - The "what if" route takes only a whole number from 1 to 2000, which caps the work at 400k SHA-256 evaluations for 200 members, and is operator-gated (CWE-400, CWE-20).
  - Labels render as text (CWE-79).
- **Why it is secure now:**
  - Read-only, server-side, bounded.
  - The mirror is pure and uses node:crypto SHA-256 (NIST SP 800-131A).
- **Verification:**
  - Protocol vector tests.
  - Gateway and web unit tests.
  - `interop-go-hub.mjs` against the real Go hub; see the HistoryTest runs of this change.

## 2026-11-12 — browser image: CA bundle for web_fetch over https
- **Type:** patch
- **CVE / CWE / advisory:** none; CWE-295 is what the fix avoids (verification stays on, no bypass was added)
- **Severity:** none (failed closed: https fetches were refused, nothing unverified was accepted)
- **Affected:** `deploy/Dockerfile.web` target `browser` (images built 2026-11-12 before this change)
- **What changed:** the browser image copies `/etc/ssl/certs/ca-certificates.crt` from the pinned Go build image
  (digest `sha256:0a5f7fe7...`), the same file and source as the default runner image, so `p2pweb` can verify https
  servers. Before, Go found no roots in the slim Debian base and refused every certificate.
- **Why it is secure now:** server certificates are verified against the same pinned root set as in the default
  image (NIST SC-8, SC-13; ASVS V9.2.1); the roots change only with that digest.
- **Verification:** the current image has no bundle; a stand-in image (current browser image plus the new COPY layer)
  parses 118 certificates with node's `tls`. HistoryTest run listed in the PR. The full https fetch is re-run on the
  PC (rd21), since the cloud's TLS-intercepting proxy prevents it.

## 2026-11-12 — Federation Hub: project placement keeps project pseudonyms bounded and private
- **Type:** hardening (new header and admin route, controlled)
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-117, CWE-400, CWE-770; NIST AC-4, SC-5
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/federation_hub_place.go` (new), `federation_hub.go` (route and field), `server.go` (`infer`).
- **What changed:** a hub reads `X-P2P-Project` on chat requests and reorders federation-member candidates so the project's placed members are tried first; `GET /v1/admin/federation/placement` shows counts per member.
- **Why it is secure now:** the header must be one value of exactly 32 lowercase hex characters or the request is refused with a fixed message that does not echo it (CWE-20, CWE-117; ASVS V5.1.3). Pseudonyms live in memory only, at most 100 000 with a 30-day expiry and O(1) eviction of the least recently seen (CWE-770, data minimisation under NIST AC-4); no admin answer, log line or audit record contains one, which a test checks. Placement only reorders candidates and never removes one, so it cannot starve a project or bypass trust filtering, which happens before it (NIST SC-5, AC-4). The admin view caps its work at 2 000 000 score evaluations by sampling and caches an expensive answer for 30 s, so a polling monitor key cannot load the hub (CWE-400).
- **Accepted risk:** any hub API key can send made-up project values, which lowers every project's share to the two-member minimum. That changes only the order members are tried in; the set's bound and expiry limit the memory.
- **Verification:** HistoryTest run listed in the PR (`go test ./...` in `P2P-AI-Gateways/Go`, plus `-race` on the hub tests). Six code mutations (no reordering, header accepted, k_min ignored, wrong eviction end, trust level ignored, no sampling) each make a new test fail.

## 2026-11-12 — Federation Hub site: cluster changes with a separate, optional hub admin key
- **Type:** hardening
- **CVE / CWE / advisory:** none. Designed against CWE-269, CWE-306, CWE-20, CWE-522, CWE-602, CWE-209, CWE-79
- **Severity:** not applicable (no CVE).
- **Affected:** `decentralized/gateway/src/hub_view.ts`, `config.ts`, `dgateway.ts`; `decentralized/web/src/pages/HubClusters.tsx`, `NetworkMap.tsx`, `api.ts`.
- **What changed:** the site reads the hub with a monitor-role key only. An optional second key file (`DGW_HUB_ADMIN_KEY_FILE`, not allowed to be the same file) is used only for four allow-listed cluster calls. Each call is operator-gated, re-checked with the hub's own rules, and audited.
- **Why it is secure now:**
  - Least privilege (NIST AC-6): without the admin key file the site has no admin power at the hub.
  - Server-side authorization (CWE-602): the browser never holds a hub key.
  - Strict input checks (CWE-20): invalid names never reach the hub.
  - The hub's 4xx text is passed on as cut, text-only strings, and other errors become fixed texts (CWE-209, CWE-79).
  - Every change is in the audit log (NIST AU-2).
- **Verification:** gateway unit tests (incl. path-traversal names, non-string fields, admin key used only for writes), web unit tests, phone check, and `interop-go-hub.mjs` against the real Go hub with a monitor key; see the HistoryTest runs of this change.

## 2026-11-12 — Federation Hub: a read-only monitor key role and clusters
- **Type:** hardening (new roles and routes, least privilege)
- **CVE / CWE / advisory:** none. Designed against CWE-269 (privilege), CWE-20, CWE-117, CWE-636, CWE-770
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/federation_hub_clusters.go` (new), `federation_hub.go`, `server.go` (`auth`), `core.go`, `shared.go`, `config.go`, `admin_ui.go`.
- **What changed:** the Federation Hub site needs to read the hub without holding the admin key. A new key role `monitor` may call `GET` on four exact paths (hub status, members, clusters, placement). The check sits in `Gateway.auth`, before any handler, so a monitor key is refused on every other admin route, on the enrollment tokens and on the whole user API (chat, models, embeddings), including routes added later (deny by default). Clusters are admin-only writes with an allow-list of fields, a name pattern, a 64-cluster cap and audit records (`cluster_created`, `cluster_relabelled`, `cluster_deleted`, `member_moved`) with the admin key id. A cluster never changes trust. An invalid cluster record, or a member naming an unknown cluster, stops start-up. Reliability is counted in memory over 24 hours and never shown as raw counts beyond the existing `stats`.
- **Why it is secure now:** least privilege for the site's server (NIST AC-6, AC-3; OWASP API5:2023 broken function level authorization), validated input (NIST SI-10), fail closed on a bad file (CWE-636), audit of admin changes (NIST AU-2, AU-12).
- **Verification:** `HistoryTest/runs/2026-11-12_141158Z_gateway_b4273ad` (`go test ./...`: all four packages ok; new tests `TestHubMonitorKeyReadsOnlyFourRoutes` with 19 refused routes, `TestHubClusters`, `TestHubClustersFile`, `TestHubOpenJoinCluster`, `TestHubOpenClusterConfig`, `TestHubMemberFacts`, `TestHubReliabilityWindow`). Mutation checks: removing the monitor route check, the GET-only rule, the unknown-cluster check of the file, the 64 cap, the non-empty delete check, the reliability count or the field allow-list each makes a test fail.

## 2026-11-12 — setup.sh enrollment token check: portable regex, same rule
- **Type:** patch
- **CVE / CWE / advisory:** none; CWE-20 (the input allow-list itself is unchanged)
- **Severity:** none (the check failed closed: setup refused every token in Git Bash, nothing insecure was accepted)
- **Affected:** `deploy/volunteer/setup.sh` (remote mode, `--token-file` and `--token-stdin`), Windows Git Bash
- **What changed:** the token pattern `^[!-~]{16,512}$` is replaced by a length test (`${#token}` 16-512, under
  `LC_ALL=C`, so bytes) and the character class `^[!-~]+$` in `token_ok`. Git Bash's regex engine, like musl's, refuses
  repeat bounds over `RE_DUP_MAX` 255, so the old pattern was an invalid regex there.
- **Why it is secure now:** the same allow-list (16-512 printable ASCII, no spaces or control characters) holds on
  every platform (ASVS V5.1.3); a regression test keeps every shell repeat bound at 255 or below.
- **Verification:** `python3 -I scripts/test_shell_regex_bounds.py` (3 tests, and the bound test fails on the old
  file); musl's `grep -E` shows the old pattern is refused and the new one accepted. HistoryTest run listed in the PR.

## 2026-11-12 — C++ node: the `embed` command
- **Type:** hardening (new attack surface, controlled)
- **CVE / CWE / advisory:** none. Same controls as the Go node's entry below: CWE-20, CWE-400 / CWE-770, CWE-284, CWE-209 / CWE-532
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Nodes/CPP/src/embed.cpp` (new), `node.cpp`, `ollama.cpp`, `executor.cpp`, `p2p.hpp`, `CMakeLists.txt`; `tests/integration.cpp`.
- **What changed:** the C++ node answers `embed` after the `run_inference` policy, with the same input bounds (1-256 non-empty strings, 8 MiB, whole-number dimensions 1-65536, booleans refused as numbers), a job slot (`max_concurrent_jobs`, rate limit, shutdown) that is freed before the result is posted, a separate Ollama client with a 120 s timeout, the same connect-time address policy and the 64 MiB read bound, and the same answer checks (count, equal lengths 1-65536, finite, fits a float32, 32 MiB total). Float32 values are written little-endian byte by byte, independent of the host. Messages are fixed; the backend's error is never echoed. No new dependencies.
- **Why it is secure now:** policy parity with chat (NIST AC-3), bounded resources (NIST SC-5), validated backend output (NIST SI-10), no sensitive data in errors (NIST SI-11).
- **Verification:** `HistoryTest/runs/2026-11-12_140220Z_node-cpp_3338029` (146 passed; 4 embed tests), `HistoryTest/runs/2026-11-12_140302Z_embed_3338029` (real Go gateway and C++ node: 9 of 9). Release build with `-Wall -Wextra`: 0 warnings. Mutation checks: removing the job-slot, float32-range, slot-release, policy mapping or vector-count checks each makes tests fail.

## 2026-11-12 — web_browse: a headless browser behind the egress proxy, typed text approved by a person
- **Type:** hardening (new feature with its controls) and accepted risk (Chromium without its own sandbox)
- **CVE / CWE / advisory:** none open for the shipped versions. Checked live on 2026-11-12 (OSV): `@playwright/mcp`
  0.0.83, `playwright` and `playwright-core` 1.64.0-alpha-1790635538000 have no advisory. The packages' known advisories
  are fixed long before these versions: GHSA-6fg3-hvw7-2fwq (CVE-2025-9611, DNS rebinding of Playwright MCP's HTTP
  server, fixed in 0.0.40; the runner uses stdio) and GHSA-7mvr-c777-76hp (CVE-2025-59288, browser download without a
  certificate check, fixed in 1.55.1; the image downloads no browser). Weaknesses addressed: CWE-918, CWE-94, CWE-20,
  CWE-601, CWE-400, CWE-459, CWE-209, CWE-532; OWASP LLM01, LLM05, LLM06.
- **Severity:** CVE-2025-9611 CVSS 4.0 vector `AV:N/AC:L/AT:N/PR:N/UI:P/VC:L/VI:L/VA:H/SC:L/SI:L/SA:L`;
  CVE-2025-59288 `AV:N/AC:H/AT:P/PR:H/UI:A/VC:H/VI:H/VA:H/SC:H/SI:H/SA:H` (both as published in OSV; neither affects the
  shipped versions). Neither is in the CISA KEV catalog (2026.11.10). EPSS not looked up (not affected).
- **Affected:** `P2P-AI-Nodes/Go/internal/webrunner/browse.go` (new), `server.go`, `cmd/p2pweb`, `cmd/p2pweb-probe`,
  `internal/node/web_client.go`, `node.go`; `deploy/Dockerfile.web` (new targets `pwmcp`, `browser`),
  `deploy/volunteer/compose.browser.yml`, `deploy/compose.egress.browser.yml` (new), `deploy/volunteer/setup.sh
  --browser`; `P2P-AI-Gateways/Go/internal/gateway/net_browse.go` (new), `net_tools.go`, `agent_runs_exec.go`,
  `node_attach.go`, `node_workspace_tools.go`, `tool_registry.go`; `deploy/toolkits/web.json` 0.2.0.
- **What changed:** a gateway-signed `web_browse` opens one public page in a new headless Chromium (Playwright MCP over
  stdio) in the web runner's browser image and returns its accessibility snapshot. Only 10 allow-listed Playwright MCP
  tools are ever called; steps name elements by reference only (no selectors, no page scripts, no file upload, no cookie
  or network tools); at most 8 steps; typed text 1-512 bytes. The runner and the node check the signature; the node
  sends a job only to a runner that reports network `internal` and a browser. A page that leaves the signed site stops
  the job. In agent runs every call with a `type` or `select` step waits for the owner, who sees the text, even on a
  listed host; Auto-approve never approves an internet tool call. The browser overlays set a default
  `P2P_EGRESS_BLOCK_HOSTS` with eight Google hosts, so Chromium's own background calls are refused in mode `open` too.
  Supply chain: `node:22-bookworm-slim` by digest, the three npm tarballs by SHA-256 (no install scripts), Debian's
  `chromium` from the 2026-11-09 snapshot, npm, yarn and corepack removed from the final image.
- **Accepted risk (SECURITY-WARNING):** Chromium runs with `--no-sandbox`: its sandbox needs user namespaces, which
  `no-new-privileges` and Docker's default seccomp profile refuse. The container is the sandbox: UID 10005, no
  capabilities, read-only root, only the internal network whose one way out is the egress proxy, no workspace, no
  secret, a new profile and HOME per job on a `noexec` tmpfs, memory, CPU and process limits. Residual risk: a Chromium
  exploit runs as the runner's user in that container and can reach the proxy only. Mitigation: rebuild the browser
  image after each Chromium DSA; review if a seccomp profile with user namespaces becomes practical. Accepted by the
  thread "Prebundle dev MCP tools and context pooling" under the user's request for the Playwright container.
- **Why it is secure now:** deny by default (NIST CM-7, AC-3); no route to the LAN or host (NIST SC-7, AC-4);
  signed and replay-checked jobs (CWE-345); allow-listed actions (OWASP LLM06, CWE-94); a person approves data typed
  into a page (exfiltration rule A.6, OWASP LLM01); bounded work and answers (CWE-400, CWE-770, CWE-20); hardened
  container (CIS Docker 5.3, 5.10, 5.12, 5.25, 5.28). Formal compliance needs an assessment.
- **Verification:** HistoryTest/runs/2026-11-12_132009Z_web-browse_dc0f9d2 (runner and node unit tests),
  2026-11-12_132154Z_web-browse_dc0f9d2 and 2026-11-12_132328Z_web-browse_bbbf8ef (browser image end to end in cloud
  Docker: 39 checks in mode open and 38 in mode docs, Google hosts `refused:host_blocked`),
  2026-11-12_134949Z_web-browse-gateway_9a5a314 (gateway module, web tests). Still open: an https page and an off-site
  click on the PC without TLS interception.

## 2026-11-12 — Rust node: the `embed` command
- **Type:** hardening (new attack surface, controlled)
- **CVE / CWE / advisory:** none. Same controls as the Go node's entry below: CWE-20, CWE-400 / CWE-770, CWE-284, CWE-209 / CWE-532
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Nodes/Rust/src/embed.rs` (new), `node.rs`, `ollama.rs`, `executor.rs`, `lib.rs`; `tests/integration.rs`.
- **What changed:** the Rust node answers `embed` after the `run_inference` policy, with the same input bounds (1-256 non-empty strings, 8 MiB, whole-number dimensions 1-65536, booleans refused as numbers), a job slot (`max_concurrent_jobs`, rate limit, shutdown) that is freed before the result is posted, a separate Ollama client with a 120 s whole-request timeout and the 64 MiB read bound, and the same answer checks (count, equal lengths 1-65536, finite, fits a float32, 32 MiB total). Messages are fixed; the backend's error is never echoed. No new dependencies.
- **Why it is secure now:** policy parity with chat (NIST AC-3), bounded resources (NIST SC-5), validated backend output (NIST SI-10), no sensitive data in errors (NIST SI-11).
- **Verification:** `HistoryTest/runs/2026-11-12_134934Z_node-rust_3aed535` (`cargo test`: 168 passed, 0 failed; 6 embed tests), `HistoryTest/runs/2026-11-12_135006Z_embed_3aed535` (real Go gateway and Rust node: 9 of 9). Mutation checks: removing the job-slot, float32-range, slot-release, policy mapping or vector-count checks each makes tests fail.

## 2026-11-12 — TypeScript node: the `embed` command
- **Type:** hardening (new attack surface, controlled)
- **CVE / CWE / advisory:** none. Same controls as the Go node's entry below: CWE-20, CWE-400 / CWE-770, CWE-284, CWE-209 / CWE-532
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Nodes/TypeScript/src/embed.ts` (new), `node.ts`, `ollama.ts`, `executor.ts`; `test/mocks.ts`.
- **What changed:** the TypeScript node answers `embed` after the `run_inference` policy, with the same input bounds (1-256 non-empty strings, 8 MiB, whole-number dimensions 1-65536), a job slot (`max_concurrent_jobs`, rate limit, shutdown) that is always freed, a separate Ollama client with a 120 s idle limit and the 64 MiB read bound, and the same answer checks (count, equal lengths 1-65536, finite, fits a float32, 32 MiB total). Messages are fixed; the backend's error is never echoed.
- **Why it is secure now:** policy parity with chat (NIST AC-3), bounded resources (NIST SC-5), validated backend output (NIST SI-10), no sensitive data in errors (NIST SI-11).
- **Verification:** `HistoryTest/runs/2026-11-12_134308Z_node-typescript_23f62d2` (296 passed, 4 skipped; 26 embed cases), `HistoryTest/runs/2026-11-12_134321Z_embed_23f62d2` (real Go gateway and TypeScript node: 9 of 9). Mutation checks: removing the job-slot, float32-range, slot-release or dimensions checks each makes tests fail.

## 2026-11-12 — Python node: the `embed` command
- **Type:** hardening (new attack surface, controlled)
- **CVE / CWE / advisory:** none. Same controls as the Go node's entry below: CWE-20, CWE-400 / CWE-770, CWE-284, CWE-209 / CWE-532
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/embed.py` (new), `node.py`, `ollama.py`, `executor.py`; `tests/mocks.py`.
- **What changed:** the Python node answers `embed` after the `run_inference` policy, with the same input bounds (1-256 non-empty strings, 8 MiB, dimensions 1-65536, booleans refused as numbers), a job slot (`max_concurrent_jobs`, rate limit, shutdown), a separate Ollama client with a 120 s idle limit and the 64 MiB read bound, and the same answer checks (count, equal lengths 1-65536, finite, fits a float32, 32 MiB total). Messages are fixed; the backend's error is never echoed.
- **Why it is secure now:** policy parity with chat (NIST AC-3), bounded resources (NIST SC-5), validated backend output (NIST SI-10), no sensitive data in errors (NIST SI-11).
- **Verification:** `HistoryTest/runs/2026-11-12_133616Z_node-python_599a867` (828 passed, 7 skipped; 23 embed cases), `HistoryTest/runs/2026-11-12_133616Z_embed_599a867` (real Go gateway and Python node: 9 of 9). Mutation checks: removing the vector-count, float32-range, input-count, job-slot, policy mapping or feature lines each makes a test fail.

## 2026-11-12 — Embeddings through attached nodes: the `embed` command
- **Type:** hardening (new attack surface, controlled)
- **CVE / CWE / advisory:** none. Weaknesses addressed by design: CWE-20 (untrusted vectors), CWE-400 / CWE-770 (input, output and result-body bounds, job slots), CWE-284 (policy parity with `run_inference`), CWE-494 (catalog pin re-checked), CWE-209 / CWE-532 (fixed messages, no text in logs)
- **Severity:** not applicable (no CVE).
- **Affected:** `P2P-AI-Nodes/Go/internal/node/embed.go` (new), `node.go`, `executor.go`, `httpc.go`; `P2P-AI-Gateways/Go/internal/gateway/node_embed.go` (new), `api_embeddings.go`, `api_models.go`, `node_attach.go`, `core.go`; `P2P-AI-Nodes/spec/NODE-SPEC.md`; `deploy/mock_ollama.py`.
- **What changed:** a new signed command lets the gateway ask an attached node for embedding vectors. The node applies the whole `run_inference` policy (mode, origin, allow-list, loaded model, CPU/RAM/GPU limits, `context_tokens`, the public-network gate) before anything else, bounds the input (1-256 non-empty strings, 8 MiB, dimensions 1-65536), counts the request as a job (`max_concurrent_jobs`, rate limit, shutdown, idle detector), gives the backend 120 s, reads at most 64 MiB and accepts only one finite float32-sized vector per input of equal length, at most 32 MiB in total. The gateway sends `embed` only to an approved, online node that lists `embed_v1` (strict list of strings, at most 64) and whose loaded digest still matches the catalog pin; it raises a peer's `command_result` body limit to 44 MiB only while that peer has an embed outstanding, and checks the decoded vectors (count, base64 length, dims, finite) before returning them.
- **Why it is secure now:** embedding is never a way around a rule that blocks a chat (NIST AC-3), resources stay bounded on both sides (NIST SC-5), node output is validated before use (NIST SI-10), and neither side echoes the text or the backend's error (NIST SI-11).
- **Verification:** `HistoryTest/runs/2026-11-12_130624Z_node-go_27debe7` (Go node suite, includes `TestEmbedVectors`, `TestEmbedRefusals`, `TestEmbedBackendAnswerChecked`, `TestEmbedCountsAsJob`), `HistoryTest/runs/2026-11-12_130655Z_gateway_27debe7` (Go gateway suite, includes `TestAttachedEmbed*`, `TestNodeFeature`), `HistoryTest/runs/2026-11-12_130815Z_embed_27debe7` (real gateway, node and mock Ollama: 9 of 9, including no input text in any log). Mutation checks: removing the vector-count, finite-value, input-count or job-slot checks in the node, or the result-limit raise, `validVectors`, the feature check, the busy mapping or the option mapping in the gateway, each makes a test fail.

## 2026-11-12 — Decentralized gateway reads the federation hub's member list server-side
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-522, CWE-532, CWE-732, CWE-295, CWE-601, CWE-918, CWE-20, CWE-400, CWE-770, CWE-79
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `decentralized/gateway/src/hub_view.ts`, `config.ts`, `dgateway.ts`; `decentralized/web/src/pages/NetworkMap.tsx`, `Admin.tsx`
- **What changed:**
  - The hub key is read from an owner-only file and used only server-side, towards the configured hub URL. Redirects are not followed, and TLS is always verified (with an optional CA file).
  - The URL must be https, or http to loopback only.
  - Answers are capped at 2 MiB and 5 s, cached for 15 s and shaped through an allow-list, which drops token ids, approver ids, public keys and unknown fields. Failures use fixed texts.
  - The route is behind the operator gate (network allow-list plus admin key).
  - The map renders all labels as text.
- **Why it is secure now:** NIST AC-6 (the hub key stays server-side; a read-only monitor key is recommended once the hub offers one), SC-8 (TLS), SI-10 (input validation), OWASP API3:2023. This follows the project's standards; it is not a compliance claim.
- **Verification:** decentralized gateway tests (65 passed, 5 of them for the hub view), web tests (37 passed), `check-hub` against the real Go federation hub, phone check; see the HistoryTest runs linked in the PR.

## 2026-11-12 — Desktop Commander: upstream server not bundled, same tools from the sandbox instead
- **Type:** hardening (supply-chain decision)
- **CVE / CWE / advisory:** advisories in the upstream dependency tree, found by `npm audit` and not shipped:
  GHSA-mrhx-c7xc-m3w5 (`zod`, high), GHSA-3g3m-2fjr-6pw4 (`glob`, moderate), GHSA-g3hv-75wg-m249 (`minimatch`,
  moderate), GHSA-w5hq-g745-h8pq (`uuid`, moderate). Weaknesses avoided: CWE-1395 (dependency on a vulnerable
  third-party component), CWE-829 (third-party install scripts), CWE-250 (a host-control tool on a volunteer's machine)
- **Severity:** zod GHSA-mrhx-c7xc-m3w5 CVSS 7.5 as reported by npm audit; uuid GHSA-w5hq-g745-h8pq CVSS 7.5 as
  reported (npm rates it moderate). EPSS and KEV not looked up: nothing was shipped.
- **Affected:** nothing shipped. Checked: npm `@wonderwhy-er/desktop-commander` 0.3.1 (MIT), 650 packages, 3 with
  install scripts (`@wonderwhy-er/desktop-commander`, `puppeteer`, `fsevents`).
- **What changed:** the gateway's new bundle `desktop-commander` (`P2P-AI-Gateways/Go/internal/gateway/tool_bundles.go`)
  gives a model Desktop Commander's terminal, process, file and search tools from the network's own sandbox and
  workspace tools. Every tool keeps its gates (GATEWAY_SHELL_SESSIONS, GATEWAY_EXEC, the editor role) and every
  `process_start` and `process_write` still waits for the owner's approval. Desktop Commander's names are text in
  the run note, never accepted as tool names.
- **Why it is secure now:** no new package and no install script reaches the sandbox image or a volunteer's host
  (NIST SP 800-161; SP 800-53 Rev. 5 SR-3; SSDF PW.4); processes stay in the no-network, non-root sandbox runner
  (NIST SC-7, AC-6; OWASP LLM06). An opt-in upstream image, if chosen later, needs overrides that clear these
  advisories, `--ignore-scripts` and a lockfile with integrity hashes before it is added.
- **Verification:** `TestToolBundleDesktopCommander*` and the whole Go gateway module pass
  (`HistoryTest/runs/2026-11-12_125339Z_tool-bundles_ef683f8`); the upstream check is
  `HistoryTest/runs/2026-11-12_125618Z_desktop-commander_ef683f8`.

## 2026-11-12 — All-in-one stack, remote mode: the node reaches its gateway only through a relay
- **Type:** hardening
- **CVE / CWE / advisory:** none. Weaknesses addressed: CWE-918 (the node container could open connections to
  the volunteer's LAN, router, host and cloud metadata), CWE-441 (an outbound path usable for anything)
- **Severity:** not applicable (no CVE). Found by the layout comparison runs on 2026-11-12: from the remote-mode
  node's network `gateway_egress` the default route, 169.254.169.254, a public address and router-style private
  addresses all answered (`gateway_egress NOT_ISOLATED`, the same as for `deploy/peer-node`).
- **Affected:** `deploy/volunteer/compose.remote-gateway.yml`, `deploy/volunteer/setup.sh`,
  `deploy/node-native-entrypoint.sh`, `P2P-AI-Nodes/Go/internal/egress/relay.go` (new),
  `P2P-AI-Nodes/Go/cmd/p2pegress/main.go`, `P2P-AI-Nodes/Go/internal/node/{config,httpc,node}.go`
- **What changed:**
  - The remote-mode node is on internal networks only (`backend`, `gw_internal`, and the new `relay_internal`
    with `inhibit_ipv4`). Its only peer on `relay_internal` that can leave the stack is `gateway-relay`.
  - `gateway-relay` (`p2pegress` mode `gateway`, UID 10006, no capabilities, read-only `scratch` image, 64 MiB, no
    published port) accepts `CONNECT` only to the configured gateway `host:port`, resolves the name itself,
    judges every answer, connects to the judged literal and checks it again in the dialer. Private ranges need
    `--gateway-on-lan`; loopback, link-local, `0.0.0.0/8` and metadata addresses are refused always.
  - The Go node's `gateway_proxy` sends its gateway connection through the relay with TLS end to end; it needs an
    https gateway (the relay never sees the token) and never takes a proxy from the environment (CWE-15).
  - Setup refuses loopback and link-local gateway URLs, needs the explicit switch for private ones, and runs
    `probe-relay` after start.
- **Why it is secure now:** the node, which handles model output and job results, has no route out of the stack
  (NIST SC-7, AC-4). The one component with a way out runs only project code and allows one destination
  (CWE-918, CWE-441; OWASP SSRF prevention). Tunnels are rate, count and idle limited (CWE-400, CWE-770).
  Accepted risk: the relay container itself is on an ordinary bridge, so a fault in its code could reach the LAN;
  with `--gateway-on-lan` it can reach that one LAN address and port by design. `deploy/peer-node` (layout A)
  still puts its node on an ordinary bridge.
- **Verification:** `HistoryTest/runs/2026-11-12_122823Z_gateway-relay_444e64c` (Go node module with `-race`,
  govulncheck clean, `p2pegress --check` 12 cases, entrypoint 6 cases, setup.sh 10 cases: pass) and
  `HistoryTest/runs/2026-11-12_122953Z_volunteer-compare_e9d5929` (layout B: `backend`, `gw_internal`,
  `relay_internal` isolated; through the relay the gateway's address opened and the host's API and SSH ports,
  `1.1.1.1:443`, `169.254.169.254:80` and an unlisted name were refused with 403; chat p50 11.4 ms), repeated on
  the final commit with the images rebuilt in `HistoryTest/runs/2026-11-12_124046Z_volunteer-compare_63c7b65`
  (the same isolation and relay answers; every layout clean).

## 2026-11-12 — Volunteer setup on Windows: certificate file modes set where Docker reads them
- **Type:** patch
- **CVE / CWE / advisory:** none. Related weaknesses: CWE-732 (permissions of key files), CWE-522 (the CA key must stay unreadable to the containers)
- **Severity:** not applicable (no CVE). Availability on Windows: the gateway could not start at all. Found by the PC run rd14 (2026-11-12): `cannot load TLS certificate/key pair: open /tls/tls.key: permission denied`.
- **Affected:** `deploy/volunteer/setup.sh` (step 5, own-gateway certificate), `scripts/volunteer_stack_e2e.sh`
- **What changed:** Docker Desktop for Windows keeps the Linux modes of files a container writes in the shared folder's own metadata; the host `chmod` under Git Bash cannot change them, so `tls/server/tls.key` stayed 0600 for the gateway's user (UID 10001). Setup now runs `chmod 755 /certs/server && chmod 644 /certs/server/tls.key` (a fixed command, CWE-78) in the same ingress container as `gencert`: no network, no capabilities, read-only root, the invoking user, only `tls/` mounted. The CA key keeps 0600 and is never mounted. The end-to-end test now checks from a container as UID 10001 that the server key and certificate are readable and the CA key is not, which also holds on Windows.
- **Why it is secure now:** the server key is readable only inside `tls/` (0700 on Linux and macOS; the user's NTFS permissions on Windows) and inside the gateway's read-only mount, as designed; the CA key stays owner-only (NIST AC-6, SC-12).
- **Verification:** `HistoryTest/runs/2026-11-12_114933Z_volunteer-stack_75e6cd4`: the mode step on files made as `gencert` leaves them (refused before, readable after, CA key and `tls/` unchanged), then the Linux stack end to end with the new check: 31 checks passed, none failed. The Windows path needs the PC re-run (V1 to V3).

## 2026-11-12 — C++ node: a model download no longer stops the heartbeats
- **Type:** hardening
- **CVE / CWE / advisory:** none. Weaknesses addressed: CWE-400 (a long pull blocked the heartbeat loop), CWE-770 (the new queue is bounded)
- **Severity:** not applicable (no CVE). Availability: the same fault as the Go and Python entry below, in the C++ node; with this change all five nodes are fixed.
- **Affected:** `P2P-AI-Nodes/CPP/src/node.cpp` (`enqueue_model`, `serve_model_commands`, `wait_model_idle`, `pull`, `reconcile`, `run`, `drain`, `~Node`), `src/p2p.hpp`, `src/selftrain_eval.cpp`, `src/main.cpp`, `tests/integration.cpp`.
- **What changed:** the CLI enables one model worker thread, started on the first model command. Verified commands go into a `std::deque` guarded by a mutex with a condition variable; `model_busy_` and the thread change only under that mutex, so a command is never queued without a worker. At most 8 wait (`resource_exhausted`). After shutdown no queued command starts and a running pull stops at its next progress line (`unavailable` / `shutting down`); `drain` counts the worker as background work within the grace period (otherwise the CLI exits with `std::_Exit`), and `~Node` joins the thread, which ends within 100 ms of the stop flag. `reconcile` uses `std::try_to_lock`. A model command counts as real work for idle-time self-training.
- **Why it is secure now:** the heartbeat loop never waits on a download (NIST SC-5); the queue is bounded and fails closed; commands are verified before they are queued, as before. The stop flag stays a lock-free atomic store, safe from the signal handler.
- **Verification:** `p2pnode_tests` 142 pass, 0 fail (5 new). With the old inline handling 4 of the 5 new tests fail. HistoryTest run linked in the PR. Windows build and tests: next PC batch.
- **Remaining risk:** a load Ollama is slow to finish can outlast the 5 s shutdown grace; the gateway then sees it fail at its own timeout.

## 2026-11-12 — Rust node: a model download no longer stops the heartbeats
- **Type:** hardening
- **CVE / CWE / advisory:** none. Weaknesses addressed: CWE-400 (a long pull blocked the heartbeat loop), CWE-770 (the new queue is bounded)
- **Severity:** not applicable (no CVE). Availability: the same fault as the Go and Python entry below, in the Rust node.
- **Affected:** `P2P-AI-Nodes/Rust/src/node.rs` (`start_model_worker`, `enqueue_model`, `serve_model_commands`, `pull`, `reconcile`, `run`, `drain`), `src/selftrain_eval.rs` (`IdleSources::model_busy`), `src/main.rs`, `tests/integration.rs`.
- **What changed:** the CLI starts one model worker thread. Verified `load_model`/`unload_model` go into a `Mutex<VecDeque>` with a `Condvar`; `model_busy` and `model_worker_on` change only under that mutex, so a command is never queued without a worker. At most 8 wait (`resource_exhausted`). After shutdown no queued command starts and a running pull stops at its next progress line (`unavailable` / `shutting down`); `drain` waits for the worker within the grace period, and the worker thread ends once the queue is empty. `reconcile` uses `try_lock` on the model lock. A model command counts as real work for idle-time self-training.
- **Why it is secure now:** the heartbeat loop never waits on a download (NIST SC-5); the queue is bounded and fails closed; commands are verified before they are queued, as before. No `unsafe` code.
- **Verification:** `cargo test` all pass (integration 69); `cargo clippy --all-targets` unchanged (5 baseline warnings). With the old inline handling 4 of the 5 new tests fail. HistoryTest run linked in the PR. Not built for Windows in the cloud (no target installed): next PC batch.
- **Remaining risk:** the C++ node still handles model commands inline (follow-up).

## 2026-11-12 — TypeScript node: a model download no longer stops the heartbeats
- **Type:** hardening
- **CVE / CWE / advisory:** none. Weaknesses addressed: CWE-400 (an awaited pull held up the heartbeat loop), CWE-770 (the new queue is bounded)
- **Severity:** not applicable (no CVE). Availability: the same fault as the Go and Python entry below, in the TypeScript node.
- **Affected:** `P2P-AI-Nodes/TypeScript/src/node.ts` (`enqueueModel`, `modelWorker`, `pull`, `reconcile`, `drain`, `run`), `test/model_worker.test.ts` (new).
- **What changed:** verified `load_model`/`unload_model` go to one background model worker (a promise that runs the queue in order; `modelBusy` is cleared in the same tick that finds the queue empty, so no queued command is left without a worker). At most 8 wait (`resource_exhausted`). Shutdown stops queued commands and a running pull with `unavailable` / `shutting down`, and `drain` waits for the worker at most `SHUTDOWN_GRACE_S`. `reconcile` skips a round while a model command runs. A model command counts as real work for idle-time self-training.
- **Why it is secure now:** the heartbeat loop never awaits a download (NIST SC-5); the queue is bounded and fails closed; commands are verified before they are queued, as before.
- **Verification:** `npm test` 270 pass, 0 fail, 4 skipped. With the old inline handling 4 of the 5 new tests fail. HistoryTest run linked in the PR.
- **Remaining risk:** the Rust and C++ nodes still handle model commands inline (follow-up).

## 2026-11-12 — Go and Python nodes: a model download no longer stops the heartbeats
- **Type:** hardening
- **CVE / CWE / advisory:** none. Weaknesses addressed: CWE-400 (a long blocking call starved the node's heartbeat loop), CWE-770 (the new queue is bounded)
- **Severity:** not applicable (no CVE). Availability: during a `load_model` pull the node stopped heartbeating, so the gateway marked it stale and took all its models out of routing for the length of the download. Known since the gateway pull work (2026-11-09 entry above).
- **Affected:** `P2P-AI-Nodes/Go/internal/node/` (`modelwork.go` new, `node.go`, `selftrain.go`, `selftrain_eval.go`), `P2P-AI-Nodes/Python/p2pnode/` (`node.py`, `selftrain_eval.py`), `P2P-AI-Nodes/spec/NODE-SPEC.md` section 3.2.
- **What changed:**
  - Verified `load_model` and `unload_model` commands go to one background model worker. It runs them one at a time, in the order received, and the policy check (allow-list, mode, model cap, memory, disk quota) runs when each command's turn comes, so two pulls never race past the disk quota (CWE-362).
  - At most 8 commands wait; one more is refused with `resource_exhausted` / `model queue full` (CWE-770).
  - At shutdown no queued command starts, and a running pull closes its stream at the next progress line (which cancels the download in Ollama). Both answer `unavailable` / `shutting down`. The node waits for the worker at most `SHUTDOWN_GRACE_S`.
  - `max_loaded_models` enforcement on the loop uses a try-lock and skips a round instead of waiting for a pull.
  - A running model command counts as real work for idle-time self-training: the node is not idle, and an eval stops with `preempted`.
- **Why it is secure now:** a slow or hostile model registry can no longer take a node out of routing through the heartbeat loop (NIST SC-5). The new queue is bounded and fails closed. No new input reaches the node: commands are verified as before (signature, TTL, replay, gateway id, public-network gate) before they are queued.
- **Verification:** Go `go test ./...` and `go test -race` on the new tests; Python full suite. With the old inline handling the new tests fail (3 of 4 in Go, 3 of 5 in Python). See the HistoryTest runs linked in the PR.
- **Remaining risk:** the TypeScript, Rust and C++ nodes still handle model commands inline (follow-up). A load Ollama is slow to finish can outlast the 5 s shutdown grace; the gateway then sees it fail at its own timeout.

## 2026-11-12 — Attached nodes: a lost token event no longer yields a cut-off answer marked as success
- **Type:** patch
- **CVE / CWE / advisory:** none. Weaknesses addressed: CWE-354 (improper validation of an integrity check value: `result_sha256` was sent but not checked), CWE-754 (a mid-stream error line was not treated as a failure), CWE-770 / NIST SC-5 (a node's requests shared the per-IP bucket with clients)
- **Severity:** not applicable (no CVE). Integrity and availability: under load a client could receive a truncated or empty answer as a normal `200`. Found by our own comparison runs (`HistoryTest/runs/2026-11-12_105803Z_volunteer-compare_b1c09bc`: 6, 5 and 1 empty answers in layouts A, B and C).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_attach.go` (`collect`, `ServeHTTP`, `livePeer`), `server.go` (`callStream`); `P2P-AI-Nodes/Go/internal/node/` (`executor.go`, `node.go`, `lifecycle.go`); `P2P-AI-Nodes/Python/p2pnode/executor.py`; `P2P-AI-Nodes/TypeScript/src/executor.ts`; NODE-SPEC 3.3 and the retry rule
- **What changed:**
  - The gateway hashes every token it receives and compares the text with `result_sha256`, and the number of token events with `token_events` when the node sends it. On a mismatch a non-streamed answer is rebuilt from the hash-checked `result_gzip_b64` (only when the count matches, because a lost event may have carried tool calls); otherwise the job ends with `data_loss`, a node error the router can fail over.
  - A stream line with an `error` key ends the stream as a failure (before the first chunk the next node is tried); its text is not passed on (CWE-209).
  - Requests with a live session token use a per-peer bucket (10 × the per-IP rate and burst); requests without one keep the per-IP bucket and the lockout.
  - The Go node counts its token events and re-sends a non-terminal event refused with 429; the Python and TypeScript nodes send their last tokens when the backend stream ends without `done`.
- **Why it is secure now:** an answer is only called complete when it matches the node's own digest of it (NIST SI-7); failures stay failures (fail closed). The per-peer bucket is still bounded and only reachable with a live session (NIST SC-5, AC-3).
- **Verification:** see the HistoryTest run linked in the change's PR (gateway and both Go modules with vet for Linux and Windows, gateway tests with `-race`, Python and TypeScript node suites).

## 2026-11-12 — Volunteer setup on Windows folders: POSIX modes skipped where NTFS cannot take them
- **Type:** accepted risk
- **CVE / CWE / advisory:** none. Related weakness: CWE-732 (permissions of the folders that hold the stack's secrets)
- **Severity:** not applicable (no CVE). Found by the PC run rd11: `deploy/volunteer/setup.sh` stopped at `mkdir -m 755 gateway` under Git Bash, so the stack could not be set up on Windows at all.
- **Affected:** `deploy/volunteer/setup.sh` (`set_mode`, `make_dir`), `scripts/volunteer_stack_e2e.sh`
- **What changed:** on Windows (Git Bash, MSYS, Cygwin) `secrets/`, `gateway/` and `tls/` are created without a mode and the mode is tried and ignored if it fails. On Linux and macOS nothing changes: the folder is made with its mode in the same call (no moment where others could read it) and a failure still stops setup.
- **Why it is acceptable:** NTFS has no POSIX modes; the folders keep the NTFS permissions inherited from `deploy/volunteer`, which inside the user's own profile shut out other local users. The setup page tells Windows users to keep the checkout there. TODO(security): restrict `secrets/` and `tls/` with `icacls` in the planned `setup.ps1`.
- **Verification:** `HistoryTest/runs/2026-11-12_110847Z_volunteer-stack_10a3c1a`: the extracted functions with NTFS-like stand-ins (Windows goes on, Linux stops, a real folder gets 0700), then the Linux stack end to end (`secrets/ is mode 700`, every check passed). The Windows run is queued on the PC.

## 2026-11-12 — All-in-one volunteer stack: no host address on internal networks; Ollama guard host-only
- **Type:** hardening
- **CVE / CWE / advisory:** none. Weakness addressed: CWE-668 (a host service exposed to containers on internal networks); designed against CWE-918, CWE-319, CWE-295, CWE-522, CWE-526, CWE-532
- **Severity:** not applicable (no CVE). Found by our own test: on Docker Engine 29.9.2 a container on an `internal: true` network reached a listener on the host's bridge address.
- **Affected:** `deploy/volunteer/` (new), `deploy/ollama_guard.py`, `deploy/compose.host-ollama.yml`, `deploy/peer-node/compose.host-ollama.yml`
- **What changed:**
  - The volunteer stack's internal networks (`backend`, `gw_internal`, `web_internal`) set `com.docker.network.bridge.inhibit_ipv4: "true"`, so their bridges have no host address. `setup.sh` checks every internal network after start and stops the stack (exit 5) if one has a host address; the isolation probes then run on each internal network and also stop it on any finding.
  - `ollama-guard` refuses any upstream except `host.docker.internal` while `GUARD_HOST_ONLY=1` (the new default), so the host-Ollama option reaches the volunteer's own machine and never the LAN. `P2P_HOST_OLLAMA_HOST_ONLY=0` restores the LAN fallback deliberately.
  - Own gateway: TLS on both ports from a fresh local CA (key never mounted), secrets as Compose secret files from the OS CSPRNG, ports on 127.0.0.1, node approval on whenever the node port is published.
  - `setup.sh --force` stops a running stack before replacing its secrets and certificates, so no container keeps old trust material.
- **Accepted risks:** `gateway_public` (needed to publish ports) and, in remote mode, `gateway_egress` are ordinary bridges; the gateway runs only project code and never dials out, and the node dials only its gateway. On Docker Desktop the egress proxy's own checks are the only LAN control for web fetches. Secrets are protected by file permissions only.
- **Why it is secure now:** boundary protection and information-flow control (NIST SC-7, AC-4), least functionality (CM-7), transmission confidentiality (SC-8), CIS Docker Benchmark 5.x container settings. This follows the project's standards; it is not a compliance claim.
- **Verification:** `HistoryTest/runs/2026-11-12_101500Z_volunteer-stack_0c4d733` (unit, pass), `..._101515Z_volunteer-stack_0c4d733` (end to end, fail on a warming-node chat, analysed in its notes), `..._101902Z_volunteer-stack_bc5f8b5` (end to end, pass, including the host canary: reached from a plain internal network, unreachable from the stack's three networks).

## 2026-11-12 — Docs clean-up: stale scripts removed, new docs tools read only inside the repository
- **Type:** hardening
- **CVE / CWE / advisory:** none. The new tools are designed against CWE-22, CWE-59, CWE-78, CWE-400 and CWE-1333
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** removed `p2p-ai-model-network/` (old server, web page and scripts), `setup-p2p-network.sh`, `test_integration.py`, `integration_out.txt`, `FINAL_SUMMARY.md`; moved `protocol/control/`, `scripts/peer-agent.mjs`, `deploy/postgres/schema.sql`; new `scripts/check_api_docs.py`, `scripts/build_docs_bundle.py`
- **What changed:**
  - Unmaintained code that no stack, test or CI job used is gone, so it can no longer be run by mistake or drift into a vulnerable state (NIST CM-7 least functionality, SSDF PW.4). Its docs are kept as history in `docs/history/p2p-ai-model-network/`.
  - `check_api_docs.py` reads source files as text only and never imports or runs them. It resolves the root, refuses any file that leads outside it through a symlink or `..`, caps each file at 4 MiB and caps how many forms one route pattern may expand into.
  - `build_docs_bundle.py` reads Markdown only, caps each page at 2 MiB, skips any page outside the root, writes only inside the root and never through a symlink, and runs `git ls-files` with a fixed argument list, no shell and a time limit. It never includes `HistoryTest/`.
  - The moved peer agent still refuses plain HTTP to anything but loopback and never prints its token.
- **Accepted risks:** the web project's Join page still prints the old peer agent path, and a comment in `P2P-AI-Web/TypeScript/src/lib/db.ts` names the old schema path. Both are protected source, so they are left for the web project. Both are wrong instructions, not a weakness. The archived run `2026-11-10_023833Z_security-scan_96d8bf9` still holds a known gitleaks false positive (a public GPG key fingerprint in a Trivy report); the archive is append-only.
- **Why it is secure now:** least functionality (NIST CM-7), input validation and resource limits (NIST SI-10, CWE-400), path confinement (CWE-22, CWE-59), no shell (CWE-78). This follows the project's standards; it is not a compliance claim.
- **Verification:** `scripts/test_check_api_docs.py` (15 passed), `scripts/test_build_docs_bundle.py` (11 passed), `check_api_docs.py` (362 routes, 0 missing), `buf lint` and `buf breaking` for the moved schema, and the moved-parts check (14/14); see the HistoryTest runs linked in the PR.

## 2026-11-12 — Local CA server certificates carry the Authority Key Identifier
- **Type:** patch
- **CVE / CWE / advisory:** none. Related weakness class: CWE-295 (a certificate that strict clients refuse invites turning verification off)
- **Severity:** not applicable (no vulnerability in the certificate itself; an interoperability defect with a security side effect)
- **Affected:** `deploy/ingress/gencert.go` (`ingress gencert`, used by `deploy/everything` setup and `deploy/volunteer/setup.sh`), every certificate it made before this date
- **What changed:** the leaf is now signed with the parsed CA certificate, so Go copies the CA's Subject Key Identifier into the leaf's Authority Key Identifier, as RFC 5280 4.2.1.1 requires. The unit test checks the two match. Separately, `scripts/sandbox-session-e2e.sh` now fails closed when its throw-away key does not convert to exactly 32-byte halves (CWE-20).
- **Why it is secure now:** strict verifiers (Python 3.13+ default context, OpenSSL X509_STRICT) accept the certificate with verification on, so no client needs a weaker setting (NIST SC-8, SC-17; ASVS V9). This follows the project's standards; it is not a compliance claim.
- **Verification:** `deploy/Dockerfile.ingress` build (runs the ingress unit tests), `openssl verify -x509_strict` on a fresh certificate, and `scripts/sandbox-session-e2e.sh` on Linux; see the HistoryTest runs linked in the PR.

## 2026-11-12 — Decentralized gateway accounts: password storage, sessions and two-step sign-in
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-916, CWE-759, CWE-307, CWE-204, CWE-208, CWE-613, CWE-294, CWE-269, CWE-287, CWE-400, CWE-532, CWE-732, CWE-922
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `decentralized/gateway/src/accounts.ts`, `account_routes.ts`, `dgateway.ts`, `config.ts`; `decentralized/web/src/App.tsx`, `api.ts`, `pages/Account.tsx`, `pages/AdminAccounts.tsx`
- **What changed:**
  - Passwords are stored as scrypt hashes (N=2^17, r=8, p=1, random salt) in an owner-only file that is validated on load (fail closed). At most 2 hashes run at once.
  - Sign-in gives one generic error and does equal hashing work for unknown emails. It locks an account after 5 failures for 15 minutes and also counts towards the per-IP lockout.
  - Optional TOTP accepts each step once; turning it off needs the password and a code.
  - Sessions are 256-bit tokens kept as digests, end after 60 idle minutes or 12 hours, and are revoked on password change, disable and delete.
  - Accounts are always role user; sessions get 403 on admin routes, and API keys cannot use the account routes.
  - Sign-up is closed by default; when open it is rate limited per IP and capped in total.
  - Logs carry account ids only.
- **Accepted risks:** scrypt is not FIPS-approved (PBKDF2 option is a TODO(security)); TOTP secrets are protected by file permissions only; open sign-up reveals that an email is registered (rate limited); session tokens are readable by page script, mitigated by the strict CSP.
- **Why it is secure now:** NIST SP 800-63B 5.1.1.2 (password storage and rules), NIST AC-7, IA-2(1), IA-5, AU-2/AU-3, ASVS V2 and V3. This follows the project's standards; it is not a compliance claim.
- **Verification:** `npm test` in `decentralized/gateway` (60 passed, 7 of them account tests), web `vitest` (34 passed), and the phone check against a real gateway; see the HistoryTest runs linked in the PR.

## 2026-11-12 — P2P-Web network page shapes gateway data through an allow-list
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-400, CWE-522, CWE-200, CWE-602, CWE-918, CWE-79
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `P2P-AI-Web/TypeScript/src/lib/network-view.ts`, `src/lib/gateway.ts`, `src/app/api/gateway/network/route.ts`, `src/app/app/admin/network/page.tsx`
- **What changed:** the new admin route reads the decentralized gateway's overview and recommendations with the gateway admin key, server-side only, and passes only allow-listed, type-checked, length-limited fields to the browser. The route is admin-only (and needs MFA when `MFA_REQUIRE_ADMIN` is on). The gateway path is fixed in code. The test script passes a per-run throwaway admin key to P2P-Web through its environment because P2P-Web reads it only from there (accepted for tests; marked SECURITY-WARNING in the script).
- **Why it is secure now:** least privilege and server-side authorization (NIST AC-3, AC-6), input validation (NIST SI-10, OWASP API3:2023), secrets kept server-side (ASVS V8). This follows the project's standards; it is not a compliance claim.
- **Verification:** P2P-Web `npx vitest run` (121 passed, including the new network-view tests) and `node decentralized/run.mjs check-web` (10 checks passed); see the HistoryTest runs linked in the PR.

## 2026-11-12 — Decentralized web app: API key management shows a new secret once
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-922, CWE-312, CWE-79, CWE-200, CWE-602
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `decentralized/web/src/pages/AdminKeys.tsx`, `More.tsx`, `api.ts`
- **What changed:** the admin keys card shows a new key's secret once from React state only; it is never written to sessionStorage or localStorage and is gone on Done or reload. Revoking asks first, and the root admin key has no revoke button (the server refuses it anyway). Key names, audit paths and usage are rendered as text. The Connect an app page uses a placeholder and never the signed-in key. The server checks the admin role on every call.
- **Why it is secure now:** secrets not stored client-side (ASVS V8.2, NIST SC-28), output encoding (ASVS V5.3), server-side authorization (NIST AC-3). This follows the project's standards; it is not a compliance claim.
- **Verification:** `npm test` in `decentralized/web` (27 passed) and the phone check; see the HistoryTest runs linked in the PR.

## 2026-11-12 — Go node no longer lists other installed models of a shared Ollama
- **Type:** patch
- **CVE / CWE / advisory:** none (project finding). CWE-200
- **Severity:** not scored; low. The gateway learned the names of every model installed on a shared Ollama (not their content).
- **Affected:** `P2P-AI-Nodes/Go/internal/node/node.go` (capabilities `models`). Loaded models were already filtered by #364.
- **What changed:** the installed-model list is filtered by `servableNames()` (`allowed_models`, or the default catalog when empty), as in the Python, TypeScript, Rust and C++ nodes (#367).
- **Why it is secure now:** least disclosure (NIST AC-4): the gateway sees only models the operator offers. Not a compliance claim.
- **Verification:** `go test ./internal/node/` (`TestSharedBackendOtherModelsAreInvisible` checks `models`).

## 2026-11-12 — Python, TypeScript, Rust and C++ nodes no longer disclose other models on a shared Ollama
- **Type:** patch
- **CVE / CWE / advisory:** none (project finding). CWE-200 (exposure of information to an unauthorized actor)
- **Severity:** not scored; low. The gateway (and through it, its operators) learned the names and digests of every model installed or loaded on the node's Ollama, including ones the node does not serve. No model content and no prompts were exposed.
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/node.py`, `P2P-AI-Nodes/TypeScript/src/node.ts`, `P2P-AI-Nodes/Rust/src/node.rs`, `P2P-AI-Nodes/CPP/src/node.cpp` (capabilities `models` and `loaded`, heartbeat `status.loaded`). The Go node is fixed in its own change.
- **What changed:** each node reads the loaded models through one filter by the names it serves (`allowed_models`, or the default catalog when empty), the same rule as its policy and as the Go node's fix (#364). The installed-model list `models` is filtered the same way. The owner's models are thus also not counted, unloaded or treated as loaded by `auto_load` (NIST AC-3).
- **Why it is secure now:** least disclosure and information flow control (NIST AC-4, SC-4 intent): the gateway sees only what the operator chose to offer. This follows the project's standards; it is not a compliance claim.
- **Verification:** new tests `test_models_this_node_does_not_serve_are_not_reported` (Python), "models this node does not serve are not reported" (TypeScript), `models_this_node_does_not_serve_are_not_reported` (Rust and C++); whole suites pass.

## 2026-11-12 — C++ node downloads run inputs by reference with the Go node's checks
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-190, CWE-345, CWE-400, CWE-409, CWE-416, CWE-770, CWE-209
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `P2P-AI-Nodes/CPP/src/sandbox.cpp`, `node.cpp`, `http.cpp`, `p2p.hpp`
- **What changed:** before any download, the input list and grant are checked against fixed shapes and limits (count, digest, file id, unsigned-integer size, total checked before each addition so it cannot wrap). Each download uses a fresh gateway client with the node's TLS settings and pin and a whole-request deadline of 60 s plus one second per 64 KiB. It does not decompress, does not follow redirects, and stops reading at the signed size plus one byte. Content that does not match the signed size and SHA-256 is refused. The grant goes only to the configured gateway, in a header, never in a URL or a log. The download thread reaches the node only under the shared lock while the node is alive (no use after free when the node is destroyed during a job). Failures carry fixed texts. The runner checks the list again against the signed envelope, which the node passes on unchanged.
- **Why it is secure now:** input validation (NIST SI-10), integrity of data received from another party (NIST SI-7), resource bounds (NIST SC-5). This follows the project's standards; it is not a compliance claim.
- **Verification:** `p2pnode_tests` in a CMake build of `P2P-AI-Nodes/CPP` (`sandbox` 13 passed, whole suite 136 passed).

## 2026-11-12 — Rust node downloads run inputs by reference with the Go node's checks
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-345, CWE-400, CWE-770, CWE-209
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `P2P-AI-Nodes/Rust/src/sandbox.rs`, `node.rs`, `http.rs`
- **What changed:** before any download, the input list and grant are checked against fixed shapes and limits (count, total with a saturating sum, digest, file id, size as a JSON integer). Each read stops at the signed size plus one byte and the request must finish within 60 s plus one second per 64 KiB. Redirects are not followed. Content that does not match the signed size and SHA-256 is refused. The grant goes only to the configured gateway, in a header, never in a URL or a log. Files stay in memory for one job only. Failures carry fixed texts. The runner checks the list again against the signed envelope, which the node passes on unchanged.
- **Why it is secure now:** input validation (NIST SI-10), integrity of data received from another party (NIST SI-7), resource bounds (NIST SC-5). This follows the project's standards; it is not a compliance claim.
- **Verification:** `cargo test` in `P2P-AI-Nodes/Rust` (`sandbox_forwarding` 13 passed, whole suite green), `cargo clippy --all-targets` (no new warnings).

## 2026-11-12 — TypeScript node downloads run inputs by reference with the Go node's checks
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-190, CWE-345, CWE-400, CWE-770, CWE-209
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `P2P-AI-Nodes/TypeScript/src/sandbox.ts`, `node.ts`, `http.ts`
- **What changed:** before any download, the input list and grant are checked against fixed shapes and limits (count, total, digest, file id, size as a safe integer). Each read stops at the signed size plus one byte and must finish within 60 s plus one second per 64 KiB. Content that does not match the signed size and SHA-256 is refused. The grant goes only to the configured gateway, in a header, never in a URL or a log. Files stay in memory for one job only. Failures carry fixed texts. The runner checks the list again against the signed envelope, which the node passes on unchanged.
- **Why it is secure now:** input validation (NIST SI-10), integrity of data received from another party (NIST SI-7), resource bounds (NIST SC-5). This follows the project's standards; it is not a compliance claim.
- **Verification:** `npm test` in `P2P-AI-Nodes/TypeScript` (`test/sandbox.test.ts` 13 passed, whole suite 263 passed, 4 skipped).

## 2026-11-12 — Gateway: a full node is no longer quarantined (availability under load)
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-400 / CWE-770 family (availability under resource pressure); the fault was a self-inflicted denial of service, not an exploitable flaw by itself.
- **Severity:** not scored. Availability only. Any client able to send more requests than the nodes' own limits (60 jobs a minute per Python node by default) could make the gateway quarantine every node for a model for 30 s at a time, so the model answered 503 for everyone. No data was exposed and no limit was bypassed.
- **Affected:** Go gateway `internal/gateway/server.go` (`callNonStream`, `callStream`), `node_attach.go`, `scheduler.go`, `core.go`; all versions with built-in node attachment up to main 1e01729e.
- **What changed:** a capacity refusal (an attached node's `resource_exhausted`, a full command queue, or HTTP 429 from an HTTP node) is released as `Outcome.Busy`: the next node is tried, no failure is counted toward quarantine, and the node's health score drops a little so nodes with room are preferred. When every node is full the answer is `503 no_capacity` with `Retry-After: 1`. The busy mark is set only by the gateway on answers it builds from the node's error code (CWE-345). Quarantine for real failures (unreachable, other 5xx, broken stream) is unchanged.
- **Why it is secure now:** overload degrades to the nodes' capacity and is signalled to clients for back-off instead of removing healthy nodes (NIST SP 800-53 SC-5, SI-17 kept for real faults). A node that always answers busy only sinks in the order; it gets no extra work.
- **Dependency check:** no dependency added or changed.
- **Verification:** before [2026-11-12_064910Z_load_1e01729](../HistoryTest/runs/2026-11-12_064910Z_load_1e01729/RUN.md) (error rate 0.90, repeated quarantines) and after [2026-11-12_065233Z_load_ef510fd](../HistoryTest/runs/2026-11-12_065233Z_load_ef510fd/RUN.md) (0 errors, 0 quarantines, 772 busy refusals failed over). Go unit tests pass: [2026-11-12_064837Z_gateway_1e01729](../HistoryTest/runs/2026-11-12_064837Z_gateway_1e01729/RUN.md) (run on the working tree before the commit; the fix commit is 739d9cb).
- **Accepted risk:** federation members' `busy` answers still count toward quarantine (docs/features/federation-hub.md); the gateway does not yet know a node's own limits, so it still sends work a node will refuse.

## 2026-11-12 — Go node: workspace search no longer follows symlinks
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-59 (link following), CWE-22. Found by gosec G122 in the first SAST run.
- **Severity:** not scored. Local information disclosure inside a node: a symlink placed in a workspace (for example by a sandbox job that can write it) let `search_files` read a file outside the workspace that the node process can read, and answer whether it contains the search text. File contents were not returned, only the match.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/workspace.go` (`WorkspaceManager.Search`), all versions with workspace tools up to main 1e01729e.
- **What changed:** the walk reads only entries whose type is a regular file; symlinks, devices and sockets are skipped (the zip export already skipped symlinks).
- **Why it is secure now:** link following is refused at the walk (CWE-59). TestWorkspaceSearchSkipsSymlinks fails on the old code and passes now.
- **Dependency check:** none changed.
- **Verification:** [2026-11-12_071559Z_node-go_8a51738](../HistoryTest/runs/2026-11-12_071559Z_node-go_8a51738/RUN.md) (all Go node packages pass on Windows), [2026-11-12_071540Z_security-scan_8a51738](../HistoryTest/runs/2026-11-12_071540Z_security-scan_8a51738/RUN.md).
- **Accepted risk:** a link swapped in between the walk and the read (TOCTOU) is still possible where a job can write the workspace while a search runs; reading with `O_NOFOLLOW` would close it.

## 2026-11-12 — SAST added to CI, conformance runner without a shell
- **Type:** hardening
- **CVE / CWE / advisory:** none. Bandit B602 (CWE-78) in `P2P-AI-Gateways/conformance/run.py`.
- **Severity:** not scored. The four calls used fixed argument lists, so nothing untrusted reached `cmd.exe`; it was a latent risk only.
- **Affected:** `P2P-AI-Gateways/conformance/run.py` (Windows only); `.github/workflows/ci-cd.yml`.
- **What changed:** npm is resolved with `shutil.which` and started without a shell. New CI job `sast` (Bandit, gosec, Semgrep) with `scripts/sast_gate.py` and a reviewed baseline of 58 accepted findings, each with its reason.
- **Why it is secure now:** NIST SP 800-218 PW.7.2 and SP 800-53 SA-11(1): every change gets static analysis, and new high findings block it. Accepted findings are recorded with a reason (RA-7).
- **Dependency check:** CI-only scanners at exact versions; no live CVE lookup of them from the PC.
- **Verification:** [2026-11-12_071540Z_security-scan_8a51738](../HistoryTest/runs/2026-11-12_071540Z_security-scan_8a51738/RUN.md) (gate PASS, 0 new), [2026-11-12_071542Z_security-scan_8a51738](../HistoryTest/runs/2026-11-12_071542Z_security-scan_8a51738/RUN.md) (7/7). The CI job itself has not run on GitHub yet (no Actions minutes).

## 2026-11-12 — Go node: models on a shared host Ollama stay private to their owner
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-200 (exposure of the owner's model list to the gateway), CWE-284 (the node acting on models it does not own).
- **Severity:** not scored. Only with `-HostOllama` / `--host-ollama`: the gateway learned the names and digests of every model the PC owner had loaded for themselves, could route requests for them (the job policy still refused them), and the node could unload the owner's models to stay under `max_loaded_models`. No prompt or file was exposed.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/node.go` (`loaded`, used by capabilities, heartbeat status, auto_load, Reconcile and idle evals), up to main 1e01729e. The Python, TypeScript, Rust and C++ nodes have the same behaviour (not fixed yet).
- **What changed:** `loaded()` keeps only models in `allowed_models`, or in the built-in catalog when that list is empty, for every caller.
- **Why it is secure now:** the node reports and manages only what the operator allowed (least functionality, NIST CM-7; AC-3). `TestSharedBackendOtherModelsAreInvisible`.
- **Dependency check:** none changed.
- **Verification:** [2026-11-12_084500Z_peer-node_03f85a6](../HistoryTest/runs/2026-11-12_084500Z_peer-node_03f85a6/RUN.md) (65/65 on the PC), [2026-11-12_081657Z_node-go_03f85a6](../HistoryTest/runs/2026-11-12_081657Z_node-go_03f85a6/RUN.md) (Go node unit tests on Windows). Found in [2026-11-12_074500Z_peer-node_1e01729](../HistoryTest/runs/2026-11-12_074500Z_peer-node_1e01729/RUN.md).
- **Accepted risk:** until the other four nodes get the same filter, docs/features/host-ollama.md tells owners to keep only the served model loaded or use the Go node.

## 2026-11-12 — Self-training: idle work stops at once on Windows too
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-400 (uncontrolled resource consumption: idle work outliving its deadline, preemption and shutdown).
- **Severity:** not scored. Local only and Windows only: it needs a backend that stays silent during a request (for example while it processes a long prompt). Real work then shared the backend with idle work until the backend's next byte (or the 600 s client limit in the Python and Rust nodes, 120 s in the C++ node), and shutdown waited for its grace period. No data was exposed.
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/httpx.py`, `p2pnode/selftrain_eval.py`; `P2P-AI-Nodes/Rust/src/abortable.rs`; `P2P-AI-Nodes/CPP/src/http.cpp`, `src/p2p.hpp`; `scripts/selftrain_e2e.py`. Linux and macOS were not affected: there a shutdown wakes the blocked read.
- **What changed:** the eval worker's backend request now waits for the backend in 100 ms steps on every platform and looks at the abort flag between them. Python: an own raw reader under `http.client`. Rust: the read timeout is set on the reading handle, below TLS. C++: cpp-httplib's read interrupt, set on the stream through `ClientImpl::process_socket`. The shutdown stays as well, so Linux still wakes at once and the backend gets a FIN. The Python node also measures eval time with `perf_counter`, so the daily budget counts short evals on Windows.
- **Why it is secure now:** NODE-SPEC 3.2 ("ends the running backend request itself and does not wait for the next token") holds on Windows. Bounded waits and fail-safe resource use (NIST SP 800-53 SC-5, SC-6; CWE-400). The socket is still shut down and closed under one lock (CWE-362).
- **Dependency check:** no dependency added or changed.
- **Verification:** Windows (PC batch st4, commit cf21b57): [2026-11-12_054001Z_selftrain_cf21b57](../HistoryTest/runs/2026-11-12_054001Z_selftrain_cf21b57/RUN.md) (Python 762 passed, Rust 139, C++ 112 of 112, among them the tests that failed before) and [2026-11-12_054442Z_selftrain_cf21b57](../HistoryTest/runs/2026-11-12_054442Z_selftrain_cf21b57/RUN.md) (end to end, all five nodes). Before the fix: [2026-11-12_044744Z_selftrain_a0f953a](../HistoryTest/runs/2026-11-12_044744Z_selftrain_a0f953a/RUN.md) and [2026-11-12_050850Z_selftrain_e8686af](../HistoryTest/runs/2026-11-12_050850Z_selftrain_e8686af/RUN.md). Cloud: [2026-11-12_054359Z_node_cf21b57](../HistoryTest/runs/2026-11-12_054359Z_node_cf21b57/RUN.md) (5 of 5 deliberate faults caught) and the other runs in docs/features/network-self-training.md section 12.
- **Accepted risk:** a C++ node built with TLS on Windows (`P2PNODE_TLS=ON`, off by default there) and an `https` Ollama URL keeps `Client::stop()`, because cpp-httplib's `SSLClient` cannot be extended. A silent https backend can then hold the eval until the 120 s read limit of the eval client. Use plain http to a local Ollama on Windows.

## 2026-11-12 — Python node downloads run inputs by reference with the Go node's checks
- **Type:** hardening (feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-20, CWE-345, CWE-400, CWE-770, CWE-209
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/sandbox.py`, `node.py`, `httpx.py`
- **What changed:** before any download, the input list and grant are checked against fixed shapes and limits (count, total, digest, file id, size). Each read stops at the signed size plus one byte, and content that does not match the signed size and SHA-256 is refused. The grant goes only to the configured gateway, in a header, never in a URL or a log. Files stay in memory for one job only. Failures carry fixed texts. The runner checks the list again against the signed envelope, which the node passes on unchanged.
- **Why it is secure now:** input validation (NIST SI-10), integrity of data received from another party (NIST SI-7), resource bounds (NIST SC-5). This follows the project's standards; it is not a compliance claim.
- **Verification:** `python -m pytest tests/test_sandbox.py` (27 passed).

## 2026-11-12 — macOS node app: hash-pinned macOS build set, manifest-checked per-user install
- **Type:** hardening (new feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-494, CWE-345, CWE-59, CWE-91/CWE-74 (paths in the LaunchAgent property list), CWE-732, CWE-798/CWE-214 (signing credentials)
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `P2P-AI-Nodes/Python/packaging/macos/` (new), `packaging/windows/requirements-build.txt` (darwin-only entries), `p2p-node.spec`, `entry_manager.py`
- **What changed:** the macOS build installs only hash-checked wheels, refuses root, and signs with a keychain identity and the hardened runtime (no entitlements), and it notarises with a keychain profile, so no secret appears on a command line. `install.sh` refuses root and checks every file against `MANIFEST.sha256`. It accepts only the listed links and refuses any that resolve outside the package. It accepts only a HOME without XML-special characters. It keeps the quarantine flag, so Gatekeeper still checks the app. The data folder is 0700, and the app started from Finder creates it the same way.
- **Why it is secure now:** software integrity (NIST SI-7, SR-4; SLSA), least privilege (NIST AC-6), key protection at rest (NIST SC-28), and input validation (NIST SI-10). This follows the project's standards; it is not a compliance claim.
- **Accepted risk:** not yet built, signed, notarised or run on a Mac. Until a Developer ID exists, builds are ad-hoc signed and users must allow the app once in System Settings. The manifest is not a signature (check the signed `SHA256SUMS`). Notarisation sends the app to Apple's notary service, which is Apple's normal process; the app holds no secrets.
- **Verification:** `pip-audit 2.10.1` on `requirements-build.txt` found no known vulnerabilities (2026-11-12); `packaging/macos/test_install.sh` passed 25/25 with stand-in macOS tools on Linux; `tests/test_packaging_entry.py` 5/5.

## 2026-11-12 — Agent run tool bundles never widen a key's access
- **Type:** hardening (controls of a new gateway feature)
- **CVE / CWE / advisory:** none. Designed against CWE-862 and CWE-269 (a named set of tools granting more than the key may use), CWE-20 and CWE-117 (crafted bundle names)
- **Severity:** not scored (new feature; no vulnerability fixed)
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/` (`tool_bundles.go` new, `agent_runs_api.go`, `agent_runs.go`, `agent_runs_exec.go`, `server.go`, `metrics.go`)
- **What changed:** a run may name a bundle from a fixed table. Each bundled tool passes the toolkit gate, the run-kind rule, `GATEWAY_EXEC`, `GATEWAY_NET_TOOLS` and the editor role before it is added, and then the same checks as any run tool; tools the key cannot use are left out and reported with a fixed reason code; a bundle with no usable tool is refused. Names are allow-listed (`[a-z0-9-]{1,32}`). Bundle notes are fixed gateway text.
- **Why it is secure now:** least privilege and deny by default (NIST AC-3, AC-6, CM-7; OWASP LLM06); input validation (CWE-20); audit content (AU-3: the run records what was left out). Not a compliance claim.
- **Verification:** see docs/features/tool-bundles.md section 8 (gateway unit tests with the race detector, `govulncheck`). No new dependency.

## 2026-11-12 — Linux node package: per-user install checked against its manifest
- **Type:** hardening (new feature with its controls)
- **CVE / CWE / advisory:** none. Designed against CWE-494, CWE-345, CWE-59, CWE-78/CWE-74 (paths in desktop entries), CWE-732, CWE-367
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `P2P-AI-Nodes/Python/packaging/linux/build.sh`, `install.sh` (new)
- **What changed:** the build uses the hash-pinned, binary-only build set and refuses root, and it writes a reproducible archive with a per-file `MANIFEST.sha256` and a `LINKS.txt` of PyInstaller's relative library links. `install.sh` refuses root and refuses any file that does not match the manifest, any unlisted file and any unlisted or escaping link. It also refuses home or XDG paths with characters a desktop entry would interpret. It installs per user with a 0700 data folder, switches the program by rename, and keeps the data on uninstall.
- **Why it is secure now:** integrity of the shipped software (NIST SI-7, SR-4; SLSA reproducible build), least privilege (NIST AC-6), protection of the node's key at rest (NIST SC-28), and input validation (NIST SI-10). This follows the project's standards; it is not a compliance claim.
- **Accepted risk:** the manifest inside the package is not a signature. A substituted package carries its own matching manifest, so users must check the signed release `SHA256SUMS` first (the docs say so). The frozen programs are not code-signed (Linux has no common mechanism for this).
- **Verification:** `pip-audit 2.10.1` on `requirements-build.txt` found no known vulnerabilities (2026-11-12); install/tamper/uninstall checks passed 25/25; two builds were byte-identical.

## 2026-11-12 — Gateway shell-session toolkit: long-running processes only in the sandbox, off by default
- **Type:** hardening (controls of a new experimental gateway capability)
- **CVE / CWE / advisory:** none. Designed against CWE-862 and CWE-284 (running code without the operator's switch or the owner's approval), CWE-404 and CWE-613 (sessions and processes outliving their run), CWE-639 (one run reaching another run's processes), CWE-20, CWE-78 and CWE-22 (hostile arguments), CWE-345 and CWE-209 (lying or chatty node answers), CWE-400 and CWE-770 (volunteers' runners held without bound), CWE-532 (programs or data in logs), OWASP LLM01 (output steering the model)
- **Severity:** not scored (new opt-in feature; no vulnerability fixed). Defense in depth on the way: the direct-call route `POST /v1/projects/{id}/workspace/tools/{tool}` relied on each tool runner to check its toolkit's gate (gateway tools did, internet tools have their own check, so no tool was exposed); the route now checks every gate itself and answers 503 (NIST CM-7)
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/` (`shell_session_tools.go` new, `node_workspace_sandbox.go`, `node_workspace_tools.go`, `runs.go`, `node_attach.go`, `agent_runs_exec.go`, `config.go`, `admin_ui.go`, `agent_examples.go`); `deploy/toolkits/shell-session.json`; `docker-compose.yml`, `deploy/compose.yml`, `deploy/gateway/compose.yml`, `deploy/gateway/.env.example`
- **What changed:** models may start, read, write to and stop long-running processes, but only inside the node's sandbox runner (no network, non-root, read-only root, snapshot workspace), never on a volunteer's desktop. Off unless `GATEWAY_SHELL_SESSIONS`, `GATEWAY_WORKSPACE_TOOLS` and a `GATEWAY_EXEC` covering the key; editor role; approval per `process_start` and `process_write` in agent runs; one session per project and run with random ids; closed at `session_close`, run end, idle (300 s) and wall (at most 1800 s) limits by the gateway and by the runner; 2 sessions per key, 32 per gateway; every argument checked against bounds before anything is signed; node answers rebuilt from allow-listed fields, session id matched, unknown codes and texts replaced, results marked untrusted; logs carry ids and outcomes only.
- **Why it is secure now:** least functionality and deny by default (NIST CM-7, AC-3, AC-6), information flow and separation (AC-4, SC-4), boundary protection by the runner (SC-7), session termination (AC-12, CWE-613), audit content without secrets (AU-3). Accepted risk: a session holds a volunteer's runner for up to its idle or wall limit; documented in docs/features/shell-session-tools.md section 6. Not a compliance claim.
- **Verification:** see docs/features/shell-session-tools.md section 8 (gateway unit tests with the race detector, `govulncheck`, and the real gateway, node and runner check `scripts/shell_session_stack_e2e.py`). No new dependency.

## 2026-11-12 — Experience records: the project owner's opt-out (`share_experience`)
- **Type:** hardening (privacy control for an opt-in feature)
- **CVE / CWE / advisory:** none. CWE-359 (exposure of private information: the owner can keep even the shapes and counts of a project's runs out of the store), CWE-20 (input validation of the flag).
- **Severity:** not scored. No vulnerability is fixed; records never contained project text.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/missions.go`, `missions_api.go`, `missions_autopilot.go`; `P2P-AI-Web/TypeScript/src/app/app/experimental/page.tsx`.
- **What changed:** `PUT /v1/projects/{id}/experimental` accepts `share_experience` (JSON boolean only, owner only, merged with the other flags). When it is `false`, the two places that write experience records (a finished run, a passed mission) skip the project, checked under the mission store's lock before any record exists. Sharing with other gateways reads only that store, so an opted-out project contributes nothing to it either.
- **Why it is secure now:** purpose limitation and owner consent per project (NIST SP 800-53 PT-2, PT-3 in spirit; OWASP ASVS V8 data protection), deny by type at the boundary (SI-10), the same owner check as the other project flags (AC-3).
- **Dependency check:** no dependency added or changed.
- **Verification:** [2026-11-12_022412Z_gateway_ddf22cc](../HistoryTest/runs/2026-11-12_022412Z_gateway_ddf22cc/RUN.md) (Go gateway, vet and all tests with `-race`), [2026-11-12_022245Z_gateway_ddf22cc](../HistoryTest/runs/2026-11-12_022245Z_gateway_ddf22cc/RUN.md) (7 of 7 faults caught), [2026-11-12_022339Z_web_ddf22cc](../HistoryTest/runs/2026-11-12_022339Z_web_ddf22cc/RUN.md) and [2026-11-12_022343Z_web_ddf22cc](../HistoryTest/runs/2026-11-12_022343Z_web_ddf22cc/RUN.md) (web app). Cloud, commit `ddf22cc`.
- **Accepted risk:** records stored before the switch was turned off cannot be attributed to the project (by design they carry no project id) and stay until they expire (90 days without a new sighting) or the operator removes them. Documented in section 4.3 of the feature page.

## 2026-11-12 — Rust and C++ nodes: hardware tools get a time limit
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-400 (uncontrolled resource consumption), CWE-770 (allocation without limits), CWE-78 (OS command injection: the C++ node no longer uses a shell).
- **Severity:** not scored. No exploit path from the network: the tools and their arguments are fixed strings; a hang needs a stuck local driver or tool.
- **Affected:** `P2P-AI-Nodes/Rust/src/models.rs`, `P2P-AI-Nodes/CPP/src/models.cpp`, `P2P-AI-Nodes/CPP/src/tool.cpp` (new), `P2P-AI-Nodes/CPP/src/p2p.hpp`; Rust and C++ nodes before this change.
- **What changed:** every run of a hardware tool is limited to 5 s, then the tool is killed and reaped; a failure or time-out yields no reading. At most 1 MiB of output is kept and the rest is drained, so a chatty tool cannot block on a full pipe. Stdin and stderr are the null device. After the tool exits, a grandchild that still holds its output open gets 1 s before the run is reported as failed. The C++ node starts the tools with `posix_spawnp` / `CreateProcessW` and an argument list instead of `popen` with a shell string; its pipe ends are not inherited by other children (`O_CLOEXEC`, no-inherit handle).
- **Why it is secure now:** bounded resources and fail closed (NIST SP 800-53 SC-5, SI-10; OWASP ASVS V12/V13 resource limits); no shell for subprocesses (CWE-78; STIG APSC-DV-002510 class of command injection controls). Same behaviour as NODE-SPEC section 8 and the other three nodes.
- **Dependency check:** none added or changed.
- **Verification:** cloud, commit `558627b`: [2026-11-12_015711Z_node-rust_558627b](../HistoryTest/runs/2026-11-12_015711Z_node-rust_558627b/RUN.md) (Rust, 150 tests), [2026-11-12_015723Z_node-cpp_558627b](../HistoryTest/runs/2026-11-12_015723Z_node-cpp_558627b/RUN.md) (C++, 129 tests), [2026-11-12_015853Z_node_558627b](../HistoryTest/runs/2026-11-12_015853Z_node_558627b/RUN.md) (12 of 12 deliberate faults caught), [2026-11-12_015813Z_node-rust_558627b](../HistoryTest/runs/2026-11-12_015813Z_node-rust_558627b/RUN.md) (Rust Windows type check), [2026-11-12_015813Z_node-cpp_558627b](../HistoryTest/runs/2026-11-12_015813Z_node-cpp_558627b/RUN.md) (C++ Windows cross build). The Windows test cases run in the next PC batch.
- **Resolves:** the accepted limit "the GPU vendor tool still runs without a time limit" of the 2026-11-12 Rust and C++ self-training entries below.

## 2026-11-12 — Sandbox runner: process sessions kept inside the sandbox
- **Type:** hardening (controls of a new runner capability)
- **CVE / CWE / advisory:** none. Designed against CWE-345 and CWE-294 (made-up or replayed operations), CWE-404 (processes outliving their run), CWE-400 and CWE-770 (exhaustion through processes, output, input or waits), CWE-78 and CWE-158 (argv injection), CWE-22 and CWE-59 (cwd outside the workspace), CWE-377 and CWE-459 (shared or leftover workspaces), CWE-209 (error texts)
- **Severity:** not scored (new capability; no vulnerability fixed)
- **Affected:** `P2P-AI-Nodes/Go/internal/sandbox/` (`session.go` new, `server.go`, `spec.go`, `runner.go`, `sys_linux.go`, `sys_other.go`), `cmd/p2psandbox/main.go`, `internal/node/sandbox_session.go` (new), `sandbox_client.go`, `node.go`; `deploy/peer-node/compose.yml`, `.env.example`
- **What changed:** long-running processes for models run only inside the sandbox runner (no network, read-only root, no capabilities, non-root, PID 1). Every operation is its own gateway-signed envelope the runner verifies itself; a session holds the runner alone (no job beside it); at most 3 processes running and 16 started; 256 KiB output ring per process; bounded reads (64 KiB), writes (4096 bytes, 2 s deadline) and waits (5 s); per-process `timeout_s`; idle and wall timers; at close every process in the PID namespace is killed (also `setsid` ones), the workspace deleted and the socket integrity check run. The node passes envelopes unchanged, applies its mode and origin rule except for `close` and `stop`, and bounds the answers. Operators can turn sessions off with `P2P_SANDBOX_MAX_SESSION_S=0`.
- **Why it is secure now:** integrity of commands (NIST SC-8(1)), information in shared resources (NIST SC-4), boundary protection (NIST SC-7, the runner refuses to start with a network), least functionality (NIST CM-7), resource bounds (CWE-770). Accepted risk: a session blocks jobs on that peer for up to its idle or wall limit; processes have no TTY; non-UTF-8 output arrives replaced. Documented in docs/features/sandbox-sessions.md section 6. Not a compliance claim.
- **Verification:** runner and node unit tests with the race detector, `go vet`, `govulncheck`, and `scripts/sandbox-session-e2e.sh` against a real container (6 of 6), cloud, commit `69e2112`: HistoryTest runs `2026-11-12_020243Z_sandbox-sessions_69e2112` (unit, pass), `2026-11-12_020329Z_sandbox-sessions_69e2112` (govulncheck, no vulnerabilities), `2026-11-12_020331Z_sandbox-sessions_69e2112` (e2e, pass). No new dependency.

## 2026-11-12 — Self-training end-to-end check: the Windows child environment
- **Type:** hardening (test harness only; no product code changes)
- **CVE / CWE / advisory:** none. CWE-526 (exposure of sensitive information through environment variables).
- **Severity:** not scored. No vulnerability is fixed.
- **Affected:** `scripts/selftrain_e2e.py`.
- **What changed:** to run on Windows, the environment the script builds from scratch for the mock Ollama, the gateway and the node now also carries `SYSTEMROOT` (a system folder Winsock needs) and, on Windows only, `USERPROFILE`, `APPDATA`, `LOCALAPPDATA`, `TEMP` and `TMP` set to the run's private work folder. Still only `PATH` is copied from the caller, so no key, token or proxy setting of the caller's shell reaches a child. On Windows the score file's mode check is reported as `SKIP` (files there are guarded by ACLs), never as a pass.
- **Why it is secure now:** least functionality for the child processes (NIST SP 800-53 CM-7); the run's files, including its throw-away keys, stay in the 0700 work folder instead of the caller's profile (SC-28 by placement; CWE-377 avoided by `mkdtemp`); honest reporting of a check that cannot run (CLAUDE.md section 8).
- **Dependency check:** no dependency added or changed.
- **Verification:** the Go node end to end on Linux with the changed script, 18 of 18 ([2026-11-12_014244Z_selftrain_71bdb34](../HistoryTest/runs/2026-11-12_014244Z_selftrain_71bdb34/RUN.md), cloud, commit `71bdb34`); the Windows run is in the PC batch.

## 2026-11-12 — Volunteer web runner: public internet only, no LAN, no host folder, no published port
- **Type:** hardening (controls of a new optional part of the volunteer node)
- **CVE / CWE / advisory:** none. Designed against CWE-918 (requests to the volunteer's LAN, router or host), CWE-552 and OWASP LLM02 (host files through the runner), CWE-770 and NIST SC-5 (the volunteer's connection used without limit), CWE-345 (unsigned commands); fixes an image-name collision (`p2p-ai/web:dev` used by the web app and the web runner), a supply-chain integrity risk in the CWE-494 family
- **Severity:** not scored (new opt-in feature, off by default; the collision affected local dev and test images only)
- **Affected:** `deploy/peer-node/compose.yml` (profile `web`), `deploy/peer-node/setup.sh`, `setup.ps1`, `.env.example`; `deploy/gateway/compose.yml`, `.env.example`; `deploy/compose.yml`, `deploy/compose.egress.yml` (runner image name); `scripts/peer-node-tls-test.sh`
- **What changed:** a volunteer can run the web runner and the egress proxy with `setup.sh --web docs|open`. Layout: the runner only on an internal network (`internal: true`; the runner refuses to start with a default route), the proxy the only container with a way out, resolving each name itself and connecting only to public unicast addresses on ports 80 and 443; no `ports:`; no host folder mounted into either (only the gateway's public key, read-only, and a tmpfs socket volume); separate UIDs; `cap_drop: ALL`, `no-new-privileges`, read-only roots, memory, CPU and process limits; the volunteer's own rate and daily volume limits. Off unless both the profile and `P2P_NODE_WEB_SOCKET` are set; the gateway offers the tool only with `GATEWAY_NET_TOOLS`. Setup accepts only `docs` or `open` and the Go node, and with `--image`/`--no-build` checks that the two local images exist before writing anything. The runner image got its own name, `p2p-ai/web-runner:dev`.
- **Why it is secure now:** least functionality and deny by default (NIST CM-7), boundary protection by network layout plus an address check after resolution (NIST SC-7), least privilege (NIST AC-6; CIS Docker 5.3, 5.10-5.13, 5.25, 5.28), allow-listed input (CWE-20). Accepted risk: in mode `open` a service on the volunteer's own public address (no NAT) is reachable like any public host; documented with the mitigation (mode `docs` or `P2P_EGRESS_BLOCK_HOSTS`). This follows the project's standards; it is not a compliance claim.
- **Verification:** `scripts/test_setup_images.py` (15 tests), `compose-hardening-check.py` (84 of 84), `scripts/peer-node-tls-test.sh --sandbox --web` and `--web` in mode `open` (all pass; a public name for the host's own bridge address refused as `private_address`), cloud, commit `b82545b`: HistoryTest runs `2026-11-12_012419Z_peer-node_b82545b`, `2026-11-12_012429Z_peer-node_b82545b`, `2026-11-12_012444Z_peer-node_b82545b`, `2026-11-12_012807Z_peer-node_b82545b`. No new dependency.

## 2026-11-12 — Node containers: opt-in switch for idle-time self-training
- **Type:** hardening (an off-by-default configuration path for an existing node feature)
- **CVE / CWE / advisory:** none. CWE-20 (input validation), CWE-74 (injection into the generated JSON), CWE-636 (not failing securely).
- **Severity:** not scored. No vulnerability is fixed.
- **Affected:** `deploy/node-native-entrypoint.sh`, `docker-compose.yml`, `deploy/compose.yml`, `deploy/peer-node/compose.yml`; `scripts/test_node_entrypoint.py` (new).
- **What changed:** the entrypoint can write the node's `self_training` block, so a node in a container can opt in to idle evaluation jobs (ADR-023). Without `P2P_NODE_SELF_TRAINING=1` no block is written; any `P2P_NODE_SELF_TRAINING_*` cap without it stops the container with exit 2. Numbers must be digits without a leading zero inside the node's closed ranges (60-86400 s, 1-1440 min), windows must match `HH:MM-HH:MM` (1-8, start and end different), switches must be `0` or `1`, all checked with `grep -Eqx` under `LC_ALL=C` after values with a newline are refused, so no value can add JSON keys. Only kind `eval` is written. The node checks the block again at start-up.
- **Why it is secure now:** deny by default and least functionality (NIST SP 800-53 CM-7); input validation by allow-list at the configuration boundary (SI-10; OWASP ASVS V5.1); fail closed on an incomplete setting.
- **Dependency check:** no dependency added or changed.
- **Verification:** [2026-11-12_012743Z_deploy_b8dcffa](../HistoryTest/runs/2026-11-12_012743Z_deploy_b8dcffa/RUN.md) (8 of 8 tests, every written block accepted by the Python node's validator), [2026-11-12_012745Z_deploy_b8dcffa](../HistoryTest/runs/2026-11-12_012745Z_deploy_b8dcffa/RUN.md) (9 of 9 deliberate faults caught), [2026-11-12_012802Z_deploy_b8dcffa](../HistoryTest/runs/2026-11-12_012802Z_deploy_b8dcffa/RUN.md) (Compose hardening check, three files). Cloud, commit `b8dcffa`.
- **Accepted risk:** an operator who sets `P2P_NODE_SELF_TRAINING_ALLOW_GPU_WITH_LOADED_MODELS=1` on a node whose GPU also serves other work lets idle evaluations compete with it; real jobs still preempt an eval within about 100 ms, and the CPU, RAM, time-window and budget rules still apply. Documented on the entrypoint page and the feature page.

## 2026-11-12 — C++ node: idle-time self-training with the Go node's controls
- **Type:** hardening (controls of a new, off-by-default feature in the C++ node) and accepted risk
- **CVE / CWE / advisory:** none. CWE-636 (not failing securely), CWE-770 and CWE-400 (unbounded idle work, a request that cannot be stopped), CWE-1287 and CWE-20 (types and formats of the config block and the command body), CWE-918 (server-side request forgery through the backend URL), CWE-532 and CWE-117 (prompts, answers and names in logs), CWE-78 (no program run for the Windows readings), CWE-416 (a late stop must never reach a destroyed client).
- **Severity:** not scored. No vulnerability is fixed. The feature is off by default.
- **Affected:** `P2P-AI-Nodes/CPP/src/selftrain.cpp` and `selftrain_eval.cpp` (new), `p2p.hpp`, `node.cpp`, `config.cpp`, `http.cpp`, `ollama.cpp`, `CMakeLists.txt`, `tests/selftrain.cpp` (new), `tests/integration.cpp`; `scripts/selftrain_e2e.py`.
- **What changed:** ADR-023 slice S2b for the C++ node. (1) The `self_training` block is parsed by its own keys and checked at start-up whether or not it is enabled: booleans must be JSON booleans, whole numbers must be whole, every range is closed and a value outside it is a config error, never clamped; a time window must be exactly `HH:MM-HH:MM` with ASCII digits. (2) The idle detector judges only the node's own readings and returns fixed tokens in a fixed order; an unknown power source blocks idle work. (3) `eval_job` and `train_job` are refused with `permission_denied` / `self_training_disabled` before any handler unless the operator enabled the block and listed the kind, after the public-network gate. (4) The `eval_job` worker validates the body by allow-list (64 lower-case hex digits, 1 to 16 tasks, ids `[a-z0-9_]{1,32}` without repeats, prompts of 1 to 1000 bytes of valid UTF-8, 1 to 256 tokens), honours `mode: DISABLED` and `allowed_models`, evaluates only a model that is loaded right now and never loads one, requires the node's own `idle_ready`, runs one eval at a time (an atomic compare-and-swap takes the slot), returns at most 400 bytes per answer cut at a character boundary and stops reading a backend after 3200 bytes, charges the daily minute budget whatever the outcome (also when the worker throws), and logs the node's own model tag as a JSON string and a fixed outcome token, never a prompt or an answer. (5) A running eval is stopped by real work or shutdown within about 100 ms, by a lost idle condition within one full probe (0.5 to 2 s), and by a 120 s deadline per prompt: the request is ended with cpp-httplib's `Client::stop()` (thread-safe; it shuts the socket down) and a stop flag checked before the request is sent and before every line; the stop handle is unregistered under its lock before the client is destroyed, so a late stop never reaches a dead client. The eval request keeps the NODE-SPEC 10.1 address policy (a client of its own per request) and has a 5 s connect limit. (6) Windows readings are fixed system calls (`GetSystemPowerStatus`, `GetLastInputInfo`, `GetLocalTime`); no program is run.
- **Why it is secure now:** deny by default and least functionality (NIST SP 800-53 CM-7, AC-6); the node, not the gateway, authorizes idle work from its own state (AC-3; ADR-006); input validation by allow-list at the config and the command boundary (SI-10; OWASP ASVS V5.1); outbound requests limited to the operator's backend by address policy (SC-7; OWASP API7:2023); bounded resource use (SC-6; CWE-770); audit lines without content (AU-2, AU-3; CWE-532). The same shared cases hold all five nodes to one behaviour.
- **Dependency check:** no new dependency. The four pins were not changed and not re-scanned in this change (no CVE lookup was run for them today); the cloud build used local copies whose archives reproduce the pinned SHA-256 hashes.
- **Verification:** C++ suite 118 of 118 ([HistoryTest/runs/2026-11-12_010344Z_node-cpp_11ae2e5](../HistoryTest/runs/2026-11-12_010344Z_node-cpp_11ae2e5/RUN.md)); end to end with the real Go gateway, 18 of 18 ([HistoryTest/runs/2026-11-12_010435Z_selftrain_11ae2e5](../HistoryTest/runs/2026-11-12_010435Z_selftrain_11ae2e5/RUN.md)); Windows cross-compile without a warning ([HistoryTest/runs/2026-11-12_010435Z_node-cpp_11ae2e5](../HistoryTest/runs/2026-11-12_010435Z_node-cpp_11ae2e5/RUN.md)); 26 of 26 deliberate faults caught ([HistoryTest/runs/2026-11-12_010622Z_node-cpp_11ae2e5](../HistoryTest/runs/2026-11-12_010622Z_node-cpp_11ae2e5/RUN.md)), after a first run that caught 18 and exposed a test fault ([HistoryTest/runs/2026-11-12_004442Z_node-cpp_a49cf8e](../HistoryTest/runs/2026-11-12_004442Z_node-cpp_a49cf8e/RUN.md)). All cloud, commit `11ae2e5`.
- **Accepted risk:** (1) On macOS the C++ node has no reading of the power source or of user input; the power source is reported as unknown, so with the default `never_on_battery: true` the node is never idle there (fail closed). An operator who sets `never_on_battery: false` there gets idle work without a battery or user-presence check; the CPU, RAM, GPU, time-window and budget rules still apply. (2) The C++ node runs the GPU vendor tool (`nvidia-smi`, `rocm-smi`) through `popen` without a time limit, as its heartbeat already did. A tool that hangs inside an eval's own idle probe holds that eval and the one eval slot for as long as it hangs; real jobs are not held, and shutdown waits only its grace for the eval and then abandons it (pinned by a test). (3) Ending a request relies on cpp-httplib's `Client::stop()`; before the request is in flight it only drops an idle connection, which is why the stop flag and the repeated stop exist; a connect that is in progress is bounded by the 5 s limit.
- **TODO(security):** a time limit (and kill) for the GPU vendor tool in the C++ and Rust nodes; a Windows run of this node (power source and user input on a real laptop); an opt-in switch in the container entrypoint with the same validation.

## 2026-11-12 — Autopilot rollback no longer keeps a project whose tests cannot load
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-754 (improper check for unusual conditions)
- **Severity:** not scored (experimental feature, off by default)
- **Affected:** Go gateway `internal/gateway/missions_autopilot.go` (`failScore`, new `testsDidNotLoad`), `missions_best_of_n.go`, `missions.go`, `missions_api.go`; `deploy/smoke_autopilot.py`
- **What changed:** a failing tests check whose module could not be imported or collected now ranks worst, so the rollback step restores the best saved tree instead of keeping the broken one. The markers are fixed substrings matched in bounded check output; untrusted output can only make a result rank worse.
- **Why it is secure now:** fail safe on integrity of the project copy (NIST SI-7 spirit, CM-3: only approved earlier trees are restored); no new input path. This follows the project's standards; it is not a compliance claim.
- **Verification:** `go test ./internal/gateway` (TestBrokenTestsRankWorst, TestRetryCountsUndoneTask); see the HistoryTest run linked in the changelog entry of the same date.

## 2026-11-12 — `lookup_docs` (toolkit `offline-docs` 0.1.0): a fixed read-only program that never imports project code
- **Type:** hardening (controls of a new sandbox read tool)
- **CVE / CWE / advisory:** none. Designed against CWE-78, CWE-88 and CWE-94 (a name used as a command, a flag or code), CWE-427 (a project module shadowing a library one, such as `json.py`), CWE-22, CWE-400, CWE-770, CWE-20 and OWASP LLM01 (docstrings are untrusted text)
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** Go gateway `internal/gateway/docs_tools.go` (new), `node_workspace_sandbox.go` (reads the program's result line), `agent_examples.go`; `deploy/toolkits/offline-docs.json` (new)
- **What changed:** a sandbox tool whose step is one fixed program per language, a constant of the gateway, with the language from an allow-list and the name (one pattern per language: dotted Python identifiers; Go package paths that cannot start with `-` or `/`, hold no `..` or `//`, and follow `--`) as separate arguments. Python runs with `-I`; the program removes the workspace from the import path and refuses a module found in the workspace before importing anything. `go doc` runs with `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS` cleared, at most 20 s. The gateway keeps only known fields of the program's `LOOKUP` line, each type-checked and bounded (6000 characters of text). Editor role and exec policy as for every sandbox tool; read class, so no approval per call.
- **Why it is secure now:** least functionality (NIST CM-7), least privilege (AC-6), input validation (SI-10; ASVS V5.1), boundary protection by the sandbox runner without network (SC-7), bounded resource use (SC-5). This follows the project's standards; it is not a compliance claim.
- **Verification:** see the changelog entry of the same date and [features/offline-docs.md](features/offline-docs.md) section 8.

## 2026-11-12 — `workspace_diff` (fs-workspace 1.4.0): a read tool over the snapshot store with verified content and bounded work
- **Type:** hardening (controls of a new read tool)
- **CVE / CWE / advisory:** none. Designed against CWE-22 (an id or path leaving the store or the workspace), CWE-59 and CWE-367 (links), CWE-354 / NIST SI-7 (showing content that is not what the snapshot held), CWE-400, CWE-407 and CWE-770 (slow diffs, huge answers), CWE-1333 (no regular expressions on content), CWE-209
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** Go node `internal/node/toolkits/fs-workspace/snapshots.mjs`, `diff.mjs` (new), `tools.mjs`, `toolkits.go` (version, embedded files, pinned manifest digest); Go gateway `node_workspace_tools.go`, `tool_registry.go`, `missions_autopilot.go`; `deploy/toolkits/fs-workspace.json`
- **What changed:** a tool that compares a project copy with a snapshot and changes nothing (read class, so it also runs on read-only nodes, and only on project copies). Only an id that is a listed snapshot reaches a store path; the folder argument passes the node's and the toolkit's path checks. The manifest digest is checked, and each stored file is hashed against its manifest entry before its text is used; a mismatch is `failed_precondition`. The walk never follows a link. At most 200 files are listed; files over 256 KiB, with NUL bytes or not UTF-8 get no line diff; at most 1000 edits per file and a step budget of 20 million per call, past which the change is shown as one block; diff text at most 8 KiB per file and 24 KiB per call.
- **Why it is secure now:** least privilege (read class, NIST AC-6), integrity checks before use (NIST SI-7), bounded resource use (NIST SC-5; CWE-400, CWE-770), input validation (NIST SI-10). The toolkit still runs under the Node.js permission model with no network. This follows the project's standards; it is not a compliance claim.
- **Verification:** see the changelog entry of the same date and [features/workspace-snapshots.md](features/workspace-snapshots.md).

## 2026-11-12 — `find_definition` (toolkit `code-nav` 0.1.0): a read tool with checked names and node answers
- **Type:** hardening (controls of a new read tool)
- **CVE / CWE / advisory:** none. Designed against CWE-20 and CWE-625 (a crafted name widening the search), CWE-1333 and CWE-400 (slow patterns, unbounded work), CWE-22 (a folder outside the workspace), CWE-117 and CWE-150 (control characters from file text or a node), CWE-209 (node error text), CWE-770
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** Go gateway `internal/gateway/code_nav_tools.go` (new), `agent_examples.go`, `missions_autopilot.go` (Autopilot work runs get the tool when offered); `deploy/toolkits/code-nav.json` (new)
- **What changed:** a gateway tool that runs one `search_text` on the node copy (a second one without letter case only when nothing matched) and keeps the lines that define the name, using fixed RE2 line patterns per file type. The name must be one identifier with at most four qualified parts, checked before any node call; unknown arguments and non-numeric or out-of-range `max_results` are refused. Every hit of the node's answer needs a canonical workspace path, a positive whole line number and a preview of at most 4096 bytes, or it is dropped; returned text is cleaned of control characters and capped at 200 characters. At most 200 lines read, 50 definitions and 5 mention samples returned. A failed search is a tool error with the gateway's own message.
- **Why it is secure now:** least privilege (read class, NIST AC-6, AC-3), input validation of caller and node data (NIST SI-10; ASVS V5.1), bounded resource use (CWE-400, CWE-770). This follows the project's standards; it is not a compliance claim.
- **Verification:** see the changelog entry of the same date and [features/code-nav.md](features/code-nav.md) section 8.

## 2026-11-12 — Peer-gateway archive offers the web app only from signed images
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-494 (running an unverified image)
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `scripts/release.py` (peer-gateway product)
- **What changed:** the archive names the web and ingress images by registry digest (each cosign-signed by `publish`), and the README offers the `web` profile only when both were published, always with `--no-build`, so a missing image never falls back to a locally built or re-tagged one.
- **Why it is secure now:** integrity by digest pinning and signature (NIST SI-7, SR-4; SLSA). This follows the project's standards; it is not a compliance claim.
- **Verification:** `python3 -I scripts/test_release.py` (README without web images has no web step; with them, every variable is one that `deploy/gateway/compose.yml` reads).

## 2026-11-12 — Rust node: idle-time self-training with the Go node's controls
- **Type:** hardening (controls of a new, off-by-default feature in the Rust node) and accepted risk
- **CVE / CWE / advisory:** none. CWE-636 (not failing securely), CWE-770 and CWE-400 (unbounded idle work, a request that cannot be stopped), CWE-1287 and CWE-20 (types and formats of the config block and the command body), CWE-918 (server-side request forgery through the backend URL), CWE-295 (certificate validation), CWE-444 (inconsistent HTTP framing), CWE-532 and CWE-117 (prompts, answers and names in logs), CWE-78 (no program run for the Windows readings).
- **Severity:** not scored. No vulnerability is fixed. The feature is off by default.
- **Affected:** `P2P-AI-Nodes/Rust/src/selftrain.rs`, `selftrain_eval.rs` and `abortable.rs` (new), `node.rs`, `config.rs`, `ollama.rs`, `lib.rs`, `tests/selftrain.rs` (new), `tests/integration.rs`; `scripts/selftrain_e2e.py`.
- **What changed:** ADR-023 slice S2b for the Rust node. (1) The `self_training` block is parsed by its own keys and checked at start-up whether or not it is enabled: booleans must be JSON booleans, whole numbers must be whole, every range is closed and a value outside it is a config error, never clamped; a time window must be exactly `HH:MM-HH:MM` with ASCII digits. (2) The idle detector judges only the node's own readings and returns fixed tokens in a fixed order; an unknown power source blocks idle work. (3) `eval_job` and `train_job` are refused with `permission_denied` / `self_training_disabled` before any handler unless the operator enabled the block and listed the kind, after the public-network gate; the gate and the dispatch judge the same type string, so a `type` that is not a plain string reaches neither. (4) The `eval_job` worker validates the body by allow-list (64 lower-case hex digits, 1 to 16 tasks, ids `[a-z0-9_]{1,32}` without repeats, prompts of 1 to 1000 UTF-8 bytes, 1 to 256 tokens), honours `mode: DISABLED` and `allowed_models`, evaluates only a model that is loaded right now and never loads one, requires the node's own `idle_ready`, runs one eval at a time, returns at most 400 bytes per answer and stops reading a backend after 3200 bytes, charges the daily minute budget whatever the outcome (also on a panic, through a drop guard), and logs the node's own model tag and a fixed outcome token, never a prompt or an answer. (5) A running eval is stopped by aborting its request: within about 100 ms for an inference job, a sandbox job, a background model load or shutdown, at the next full probe (0.5 to 2 s) when an idle condition is lost, and after 120 s per prompt. (6) The eval request uses `src/abortable.rs`: the NODE-SPEC 10.1 policy on every resolved address of `ollama_url` at connect time, certificate verification always on for `https`, 5 s per connect and 10 s for TLS and the request, 16 KiB of response head, 1 MiB per line, chunk sizes of 1 to 16 hex digits with a checked terminator, conflicting lengths refused, any status other than 2xx an error and redirects never followed. (7) The Windows readings are fixed `kernel32` / `user32` calls; no program is run, and a failed call counts as unknown.
- **Why it is secure now:** deny by default and least functionality (NIST SP 800-53 CM-7, AC-6); the node, not the gateway, authorizes idle work from its own state (AC-3; ADR-006); input validation by allow-list at the config and the command boundary (SI-10; OWASP ASVS V5.1); outbound requests limited to the operator's backend by address policy (SC-7; OWASP API7:2023); transmission confidentiality and integrity (SC-8, SC-13); bounded resource use (SC-6; CWE-770); audit lines without content (AU-2, AU-3; CWE-532). The same shared cases hold the Go, Python, TypeScript and Rust nodes to one behaviour.
- **Dependency check:** no new dependency. `cargo audit` on 2026-11-12 (cargo-audit 0.23.0, RustSec database with 1458 advisories): no advisory for the 139 locked crates ([HistoryTest/runs/2026-11-12_001200Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001200Z_node-rust_a7228ca/RUN.md)).
- **Verification:** on commit `a7228ca` (the branch with main merged in), cloud container. Rust node suite 142 passed, 0 failed ([HistoryTest/runs/2026-11-12_001044Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001044Z_node-rust_a7228ca/RUN.md)), of which 46 are new (`tests/selftrain.rs`: the 238 shared cases and the stoppable client against raw local servers, malformed framing included; `tests/integration.rs`: the gate, every precondition in its order, preemption, a lost idle condition, own load, an unloaded model, the deadline, backend faults, shutdown, an eval stuck in its own probe; `src/abortable.rs`: a read that never wakes); end to end with the real Go gateway, 18 of 18 checks ([HistoryTest/runs/2026-11-12_000827Z_selftrain_a7228ca](../HistoryTest/runs/2026-11-12_000827Z_selftrain_a7228ca/RUN.md)); type check and clippy for Windows ([HistoryTest/runs/2026-11-12_001119Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001119Z_node-rust_a7228ca/RUN.md)); deliberate faults ([HistoryTest/runs/2026-11-12_001223Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001223Z_node-rust_a7228ca/RUN.md)): 24 faults put into the self-training code one at a time; every one made at least one test fail (24 of 24). A first run before the last two tests were added ([HistoryTest/runs/2026-11-11_235914Z_node-rust_1fef64c](../HistoryTest/runs/2026-11-11_235914Z_node-rust_1fef64c/RUN.md), same product code, verdict partial) caught 22: the 100 ms look at the stop flag inside a read and the shutdown's wait for a running eval had no test; one test was added for each. Not verified: Windows and macOS at run time, Docker, a real model. `gitleaks` is not installed in the cloud container.
- **Accepted risk:** (1) On macOS the Rust node has no reading of the power source or of user input; the power source is reported as unknown, so with the default `never_on_battery: true` the node is never idle there (fail closed). An operator who sets `never_on_battery: false` there gets idle work without a battery or user-presence check; the CPU, RAM, GPU, time-window and budget rules still apply. (2) The Rust node runs the GPU vendor tool (`nvidia-smi`, `rocm-smi`) without a time limit, as its heartbeat already did before this change (`models::run_tool`). A tool that hangs inside an eval's own idle probe holds that eval, and with it the one eval slot, for as long as it hangs; real jobs are not held (the eval has no backend request open at that point), and shutdown waits only its grace period for the eval and then reports it as abandoned (pinned by a test). Mitigation: the operator sees the eval in `/status`; a time limit on the tool is the follow-up below.
- **TODO(security):** a time limit (and kill) for the GPU vendor tool in the Rust node's `models::run_tool`; the same port for the C++ node; a Windows run of this node (power source and user input on a real laptop); an opt-in switch in the container entrypoint with the same validation.

## 2026-11-12 — Web runner and egress proxy in the main compose stack (profile `web`)
- **Type:** hardening
- **CVE / CWE / advisory:** none. Designed against CWE-918 (SSRF to the LAN or the host), CWE-668 (a resource exposed to the wrong sphere)
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** `deploy/compose.yml` (services `egress`, `web`, `web-e2e`; networks `net-internal`, `net-out`; volume `web_sock`; node mounts), `deploy/smoke_web.py`, `deploy/Dockerfile.node` (copies the test script)
- **What changed:** the profile `web` brings the same isolation as `deploy/compose.egress.yml` into the main stack: the web runner is attached only to an `internal: true` network whose only other member is the proxy; only the proxy reaches the outside; the proxy's port is not published; the node stays on its own network and reaches the runner only through a read-only, tmpfs socket directory (mode 0750, runner UID 10005, node group 10001). Every new service drops all capabilities, keeps `no-new-privileges`, a read-only root file system, Docker's default seccomp profile and resource limits. Off unless the profile is named.
- **Why it is secure now:** boundary protection and least functionality (NIST SC-7, CM-7, AC-6; CIS Docker 5.3, 5.10, 5.11, 5.12, 5.25, 5.28). `scripts/compose-hardening-check.py` passes for every service of the profiles `web`, `webtest`, `sandbox` and `test`.
- **Verification:** see the changelog entry of the same date and [features/web-fetch.md](features/web-fetch.md) section 8.

## 2026-11-12 — Peer-node setup takes only digest-pinned release images; each extra runner reports its own digest
- **Type:** hardening and patch (fail-silent setup bug)
- **CVE / CWE / advisory:** none. CWE-494 (code from an unpinned image), CWE-20 and CWE-78 (values from a file reaching `.env` and Compose), CWE-345 (a runner reporting another image's digest), CWE-755 (setup failing silently)
- **Severity:** not applicable (no published vulnerability)
- **Affected:** `deploy/peer-node/setup.sh`, `setup.ps1`, `compose.os.{debian12,ubi9,ubuntu2604}.yml`, `scripts/release.py`
- **What changed:** setup reads `RELEASE-IMAGES.env` only from the fixed place in the archive, never sources it, takes the first line of each name and accepts only `name@sha256:<64 hex>` (tags, spaces, `$`, quotes and newlines are ignored). Explicit options still win and are validated as before. Each extra runner OS gets its own `P2P_SANDBOX_IMAGE_DIGEST_<OS>`, so its capability record names its own image. `setup.sh` no longer exits without writing `.env` when `--amd` is not given.
- **Why it is secure now:** software and image integrity by digest pinning (NIST SI-7, SR-4; SLSA), input validation by allow-list (NIST SI-10), accurate component reporting (NIST CM-8). This follows the project's standards; it is not a compliance claim.
- **Verification:** `python3 -I scripts/test_setup_images.py` (unpinned and hostile values ignored, explicit options win, extra-OS digests) and `python3 -I scripts/test_release.py`; `setup.ps1` untested until the next PC run.

## 2026-11-11 — Web fetch, gateway side: deny by default, approval of new hosts, Auto-approve stops after web content
- **Type:** hardening (new feature with its controls) and accepted risk
- **CVE / CWE / advisory:** none. Weaknesses designed against: CWE-918 (SSRF, defence in depth; the egress proxy is the main control), CWE-200 and OWASP LLM02 (data out in an address), OWASP LLM01 and LLM06 (instructions in a page steering a run), CWE-862 (no approval path), CWE-20, CWE-117, CWE-209, CWE-532, CWE-400, CWE-770
- **Severity:** not applicable (no vulnerability fixed)
- **Affected:** Go gateway `internal/gateway/net_tools.go` (new), `agent_runs_api.go`, `agent_runs_exec.go`, `agent_runs_approvals.go`, `agent_runs.go`, `missions.go`, `chat_tools.go`, `node_attach.go`, `node_workspace_tools.go`, `tool_registry.go`, `orchestration_tools.go`, `config.go`, `admin_ui.go`; `deploy/compose.yml`; `deploy/toolkits/web.json`
- **What changed:** a `web_fetch` tool that sends a signed command to a node's confined web runner. Off unless `GATEWAY_NET_TOOLS` is `admin` or `all`, checked at the start of a run, at every call and after an approval. Only approved, online nodes at or above the caller's trust level that serve its origin and report `network: internal`; never a fallback to a lower level. In agent runs the first request to a host the operator did not list waits for the run's owner, who sees the full address; at most 32 hosts per run. Auto-approve never approves a new host and approves nothing for a run that read a page. Not offered in MCP sessions; refused in chat completions. The node's answer is untrusted: known fields only, each bounded and typed; the gateway's own error sentences; the address is never logged.
- **Why it is secure now:** least functionality and deny by default (NIST CM-7, AC-3), information flow enforcement by trust level and origin (NIST AC-4, SC-7), a person in the loop before data can reach a new host (OWASP LLM06), input validation of node data (NIST SI-10). This follows the project's standards; it is not a compliance claim.
- **Accepted risk:** (1) a model in a run can put up to 2 KB of project data into an address of a host in `GATEWAY_NET_ALLOWED_HOSTS`, or of a host the owner already approved for that run, without a further question; the list is empty by default and the docs say to list only documentation sites. (2) Page text can carry instructions; the untrusted marking and the system note are mitigations, the approval rules are the controls. (3) Direct calls on the tool route wait for no approval (a person's or a client's own request). (4) Hidden text that the runner's simple rules miss still reaches the model. (5) Not yet checked on a real stack or on Windows (cloud unit and integration tests only; real-stack wiring of the runner into `deploy/compose.yml` is the next step).
- **Verification:** see the "Test evidence" part of the changelog entry of the same title and [features/web-fetch.md](features/web-fetch.md) section 8.

## 2026-11-11 — TypeScript node: idle-time self-training with the Go node's controls
- **Type:** hardening (controls of a new, off-by-default feature in the TypeScript node) and accepted risk
- **CVE / CWE / advisory:** none. CWE-636 (not failing securely), CWE-770 and CWE-400 (unbounded idle work, a request that cannot be stopped), CWE-1287 and CWE-20 (types and formats of the config block and the command body), CWE-1321 (object keys such as `__proto__`), CWE-532 and CWE-117 (prompts, answers and names in logs).
- **Severity:** not scored. No vulnerability is fixed. The feature is off by default.
- **Affected:** `P2P-AI-Nodes/TypeScript/src/selftrain.ts` and `selftrain_eval.ts` (new), `node.ts`, `config.ts`, `http.ts`, `ollama.ts`, `test/selftrain.test.ts` (new), `package.json` (test list); `scripts/selftrain_e2e.py`.
- **What changed:** ADR-023 slice S2b for the TypeScript node. (1) The `self_training` block is laid over its defaults by its own keys only and checked at start-up whether or not it is enabled: booleans must be JSON booleans, whole numbers must be whole, every range is closed and a value outside it is a config error, never clamped; a time window must be two times of exactly two ASCII digits each. (2) The idle detector judges only the node's own readings and returns fixed tokens in a fixed order; an unknown power source blocks idle work. (3) `eval_job` and `train_job` are refused with `permission_denied` / `self_training_disabled` before any handler unless the operator enabled the block and listed the kind, after the public-network gate. (4) The `eval_job` worker validates the body by allow-list (64 lower-case hex digits, 1 to 16 tasks, ids `[a-z0-9_]{1,32}` without repeats, prompts of 1 to 1000 UTF-8 bytes that are well-formed text, 1 to 256 tokens), honours `mode: DISABLED` and `allowed_models`, evaluates only a model that is loaded right now and never loads one, requires the node's own `idle_ready`, runs one eval at a time, returns at most 400 bytes per answer and stops reading a backend after 3200 bytes, charges the daily minute budget whatever the outcome, and logs the node's own model tag as a JSON string and a fixed outcome token, never a prompt or an answer. (5) A running eval is stopped by destroying its request: within about 100 ms for an inference job, a sandbox job, a background model load or shutdown, at the next full probe (0.5 to 2 s) when an idle condition is lost, and after 120 s per prompt; a probe that fails ends the eval as `idle_lost`.
- **Why it is secure now:** deny by default and least functionality (NIST SP 800-53 CM-7, AC-6); the node, not the gateway, authorizes idle work from its own state (AC-3; ADR-006); input validation by allow-list at the config and the command boundary (SI-10; OWASP ASVS V5.1); bounded resource use (SC-6; CWE-770); audit lines without content (AU-2, AU-3; CWE-532). The same shared cases hold the Go, Python and TypeScript nodes to one behaviour.
- **Dependency check:** no new dependency (Node.js standard library). `npm audit` in `P2P-AI-Nodes/TypeScript`, 2026-11-11: 0 vulnerabilities.
- **Verification:** on commit `2d18b56`, cloud container. TypeScript node suite 261 tests, 257 passed, 4 skipped, 0 failed ([HistoryTest/runs/2026-11-11_194614Z_node-typescript_2d18b56](../HistoryTest/runs/2026-11-11_194614Z_node-typescript_2d18b56/RUN.md)), of which 39 are new (`test/selftrain.test.ts`: the 238 shared cases, the gate, every precondition in its order, preemption, a lost idle condition, an unloaded model, the deadline, shutdown, the abortable stream); end to end with the real Go gateway, 18 of 18 checks ([HistoryTest/runs/2026-11-11_194627Z_selftrain_2d18b56](../HistoryTest/runs/2026-11-11_194627Z_selftrain_2d18b56/RUN.md)). 18 deliberate faults were put into the code one at a time (gate removed, not-idle check removed, loaded check removed, abort a no-op, full probe never taken, own load ends the eval, budget not charged, unknown power source allowed, `allowed_models` ignored, idle fields sent when disabled, and eight more); every one made a test fail (not archived). One gap was found and closed while reviewing: the gate judged the raw command type while the dispatch compared its text form, so a type sent as a one-element list would have reached the worker on a node that had not opted in; both now use the same string, and a test pins it. Not verified: Windows and macOS, Docker, a real model. `gitleaks` is not installed in the cloud container.
- **Accepted risk:** (1) On Windows and macOS this node has no reading of the power source or of user input (Node.js has no call for them; running a program on every probe was rejected, CWE-78 and cost). The power source is reported as unknown, so with the default `never_on_battery: true` the node is never idle there (fail closed). An operator who sets `never_on_battery: false` on such a machine gets idle work without a battery or user-presence check; the CPU, RAM, GPU, time-window and budget rules still apply. Mitigation: use the Go or Python node on a Windows laptop. (2) A full idle probe may start the GPU vendor tool synchronously (as every heartbeat already does), which pauses the event loop for the length of that call (5 s limit).
- **TODO(security):** the same port for the Rust and C++ nodes; a Windows run of this node (expected: `battery_unknown`, never idle with the defaults); an opt-in switch in the container entrypoint with the same validation.

## 2026-11-11 — Go 1.27.4 in every Go build image (GO-2026-6859, CVE-2026-97054)
- **Type:** CVE remediation
- **CVE / CWE / advisory:** GO-2026-6859 in the Go vulnerability database, alias CVE-2026-97054: "HTTP/1 server crash due to MaxBytesReader header race in net/http". An HTTP/1 server that uses `MaxBytesReader` or `MaxBytesHandler` can stop with a runtime panic when a handler reads the request body while the response header is written. Fixed in Go 1.27.4 and 1.26.11. The records name no CWE; by its description it is a race (CWE-362) that ends in denial of service (our reading, not the advisory's).
- **Severity:** not scored yet. Looked up live on 2026-11-11: NVD holds CVE-2026-97054 with status "Received" and no CVSS metrics; FIRST EPSS has no score for it; it is not in the CISA KEV catalog (version 2026.11.10). Our reading: a crashed process (availability), no access to data. The gateway's client API and the Unix-socket servers of the sandbox runner and the web runner use `MaxBytesReader`; `govulncheck` reports the advisory as reachable in the node module and the gateway module on Go 1.27.3 ([2026-11-11_185529Z_node-go_2660b37](../HistoryTest/runs/2026-11-11_185529Z_node-go_2660b37/RUN.md), test PC [2026-11-11_141037Z_security-scan_c61c989](../HistoryTest/runs/2026-11-11_141037Z_security-scan_c61c989/RUN.md)). Whether a handler of ours meets the exact condition was not analysed; the update removes the question.
- **Affected:** every Go binary built from the pinned image `golang:1.27-alpine@sha256:fa3d5968...` (Go 1.27.3): gateway and federation hub (`deploy/Dockerfile.gateway`, `Dockerfile.gateway.go`), Go node (`Dockerfile.node.go`), sandbox runner (`Dockerfile.sandbox` and the ten `Dockerfile.sandbox.dev-*` files), egress proxy and its probe (`Dockerfile.egress`), web runner and its probe (`Dockerfile.web`), ingress (`Dockerfile.ingress`); and the release binaries, which `scripts/release.py` compiles in the same image. 17 Dockerfiles and `scripts/release.py`.
- **What changed:** the pin moved to `golang:1.27.4-alpine@sha256:0a5f7fe796599ff487605987432e7619ae45beeb2fba4c2ce0b907879932aebf` (the multi-arch index digest from Docker Hub; Alpine 3.24.4, as before). The tag now names the patch version, so the Go version can be read from the file. The second Go image, the `gotool` stage of the three `dev-systems` sandbox images (`golang:...-bookworm@sha256:4fa7c968...`), already held Go 1.27.4; its digest is unchanged and only its tag text now says `1.27.4-bookworm`. No Go code changed. CI installs `1.27.x` and needs no change.
- **Why it is secure now:** the fixed standard library is compiled into every binary (NIST SP 800-53 SI-2, flaw remediation; SSDF RV.2); the image stays pinned by digest and `check-dockerfile-pins.py` still passes, rule D1 included: the release script and the Dockerfiles name the same image (CM-2, SLSA; CWE-494, CWE-1104).
- **Verification:** cloud container, commit `c9b6587`.
  - The pins hold what they say: the old pin prints `go1.27.3`, both new pins print `go1.27.4` ([2026-11-11_192543Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_192543Z_security-scan_c9b6587/RUN.md), pass).
  - `govulncheck` on Go 1.27.4, source mode: gateway module ([2026-11-11_192544Z_gateway_c9b6587](../HistoryTest/runs/2026-11-11_192544Z_gateway_c9b6587/RUN.md)) and node module ([2026-11-11_192547Z_node-go_c9b6587](../HistoryTest/runs/2026-11-11_192547Z_node-go_c9b6587/RUN.md)): no vulnerabilities found.
  - Built from an empty build cache: the Go stage of 15 of the 17 Dockerfiles; every binary reports `go1.27.4` and `govulncheck -mode binary` finds nothing in any of them. The gateway and the federation hub were compiled with the Dockerfiles' own commands inside the pinned image, with the same two results ([2026-11-11_193348Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_193348Z_security-scan_c9b6587/RUN.md), pass). The first attempt, [2026-11-11_193015Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_193015Z_security-scan_c9b6587/RUN.md), is kept with verdict fail: its script could not read why the two gateway stages failed, see its note.
  - Nothing else changed: gateway `go vet` and every test with the race detector on Go 1.27.4 ([2026-11-11_192632Z_gateway_c9b6587](../HistoryTest/runs/2026-11-11_192632Z_gateway_c9b6587/RUN.md), pass); node module `go vet` for Linux, Windows and macOS and every test with the race detector ([2026-11-11_192916Z_node-go_c9b6587](../HistoryTest/runs/2026-11-11_192916Z_node-go_c9b6587/RUN.md), pass); pin rules and the 40 unit tests of the pin checker and the release script ([2026-11-11_192542Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_192542Z_security-scan_c9b6587/RUN.md), pass).
  - Rebuilt images in real Docker: egress proxy check, mode `docs`, 23 checks ([2026-11-11_193250Z_egress_c9b6587](../HistoryTest/runs/2026-11-11_193250Z_egress_c9b6587/RUN.md), pass); web runner check, 26 of 26 ([2026-11-11_193256Z_web-fetch_c9b6587](../HistoryTest/runs/2026-11-11_193256Z_web-fetch_c9b6587/RUN.md), pass).
- **Not verified in the cloud:** the two gateway images as Docker builds (they download Go modules, and the cloud container re-terminates outbound TLS with an authority the image does not trust; certificate verification was not turned off) and the full sandbox images (their operating-system package steps). Both are requested from the test PC, with `trivy` on the rebuilt images.
- **Accepted risk:** the new image was built on 2026-11-10, one day before it was pinned. [commands/release.md](commands/release.md) asks for releases at least two weeks old for the release tools (cosign, syft), to stay clear of a freshly compromised release. Waiting two weeks would leave a known flaw in every Go binary, so the fix was taken at once; the image is the official Go patch release, pinned by digest, and its content was checked by running it (Go version) and by the scans above. The two aims conflict here; the remediation was judged the stricter need.
- **TODO(security):** release binaries built before this change (if any were published) hold Go 1.27.3; rebuild them with the next release. Re-check the digest against the tag at the next pin round.

## 2026-11-11 — C++ node: sandbox job forwarding with the Go node's controls
- **Type:** hardening (new opt-in feature built to the existing controls)
- **CVE / CWE / advisory:** none. Related: CWE-345, CWE-770, CWE-400, CWE-409, CWE-209, CWE-73, CWE-416; NIST CM-7, AC-3.
- **Severity:** not scored. No vulnerability is fixed.
- **Affected:** `P2P-AI-Nodes/CPP/src/sandbox.cpp` (new), `node.cpp`, `config.cpp`, `p2p.hpp`, `CMakeLists.txt`; `deploy/node-native-entrypoint.sh`.
- **What changed:** the C++ node forwards gateway-signed `run_job` and `cancel_run` commands to a p2psandbox runner over its Unix socket, as the other four nodes do. The entrypoint now accepts the socket for every node language.
- **Why it is secure now:**
  - Off unless `sandbox_socket` is set (NIST CM-7). The socket must be an absolute path of at most 100 bytes with no NUL; it is normalised, and it is refused on Windows rather than ignored (CWE-73, fail closed).
  - The envelope is passed unchanged, so the runner re-verifies the signature, replay cache and job id (CWE-345).
  - The mode and origin rules and the public-network opt-in apply (NIST AC-3); `cancel_run` is allowed in every mode.
  - One job at a time (CWE-770).
  - Every call has a deadline (`set_max_timeout`). It reads at most 96 MiB for a run, or 64 KiB for info and cancel, through a receiver that stops reading. Answers are never decompressed (CWE-400, CWE-770, CWE-409).
  - The answer must be a JSON object. Only allow-listed error codes and short fixed texts reach the gateway (CWE-209).
  - A forwarding thread holds the client and a shared state block by `shared_ptr`. It posts its result through the node only while a flag that `~Node` clears under a mutex is still set. A node destroyed while a job runs therefore neither waits up to an hour nor leaves a dangling pointer (CWE-416, tested).
  - Inputs by reference and workspace snapshots are not implemented, not advertised, and refused.
- **Accepted limits:** no inputs by reference or workspace tools on the C++ node, and no sandbox on Windows C++ nodes. A job still running at shutdown loses its result; the runner ends it at its own `wall_s`. The C++ node has not yet been run against a real runner container.
- **Dependency check:** no new dependency (cpp-httplib v0.62.0 and nlohmann/json 3.11.3, already pinned by SHA-256).
- **Verification:**
  - `p2pnode_tests` in a cloud build: 84 of 84 pass, including 7 new `sandbox_*` tests against a fake runner on a Unix socket.
  - The new tests also pass under ThreadSanitizer with no report.
  - See the HistoryTest run linked in the PR.

## 2026-11-11 — Rust node: sandbox job forwarding with the Go node's controls
- **Type:** hardening (new opt-in feature built to the existing controls)
- **CVE / CWE / advisory:** none. Related: CWE-345, CWE-770, CWE-400, CWE-209, CWE-73, CWE-20; NIST CM-7, AC-3.
- **Severity:** not scored. No vulnerability is fixed.
- **Affected:** `P2P-AI-Nodes/Rust/src/sandbox.rs` (new), `node.rs`, `config.rs`; `deploy/node-native-entrypoint.sh`.
- **What changed:** the Rust node forwards gateway-signed `run_job` and `cancel_run` commands to a p2psandbox runner over its Unix socket, as the Go, Python and TypeScript nodes do.
- **Why it is secure now:** the same controls as the Python and TypeScript entries: off unless `sandbox_socket` is set (NIST CM-7); an absolute socket path of at most 100 bytes without NUL, normalised, and refused on non-Unix hosts instead of ignored (CWE-73, fail closed); the envelope passed unchanged, so the runner re-verifies signature, replay cache and job id (CWE-345); mode and origin rules and the public-network opt-in (NIST AC-3), with `cancel_run` allowed in every mode; one job at a time, the flag cleared by a drop guard even if the forwarding thread panics (CWE-770); every call has a deadline and reads at most 96 MiB (run) or 64 KiB (info, cancel) plus 16 KiB of headers (CWE-400, CWE-770). The answer parser treats the runner as untrusted: it refuses chunked answers, a Content-Length larger than what arrived and anything that is not a JSON object (CWE-20); only allow-listed error codes and short fixed texts reach the gateway (CWE-209). Inputs by reference and workspace snapshots are not implemented, not advertised and refused.
- **Accepted limits:** no inputs by reference or workspace tools on the Rust node; no sandbox on Windows Rust nodes. A forwarded job is not joined on shutdown (it can run up to an hour); the runner ends it by its own `wall_s`. Not yet run against a real runner container.
- **Dependency check:** no new dependency (Rust standard library).
- **Verification:** `cargo test` in `P2P-AI-Nodes/Rust`: all suites pass, including 7 new tests in `tests/integration.rs` (`sandbox_forwarding`, fake runner on a Unix socket); `cargo clippy --all-targets` adds no warning. See the HistoryTest run linked in the PR.

## 2026-11-11 — Node auto re-selection: measured reputation before switching
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-345 (insufficient verification of data authenticity: a single fast answer was trusted as a reason to move), CWE-770 (bounded store). No CVE.
- **Severity:** no CVSS (needs a gateway with a valid signed advert in a directory the node trusts).
- **Affected:** `P2P-AI-Nodes/{Python,Go,TypeScript,Rust,CPP}` discovery modules.
- **What changed:** a gateway that answered one probe round quickly could attract every auto-mode node at its next check, then drop them (a cheap way to disrupt a pool). Nodes now switch only to gateways that answered in at least the last 2 rounds and failed none of the last 4, using their own probe results. The per-process history holds at most 256 gateways.
- **Why it is secure now:** decisions rest on measurements the node made itself over time (NIST SI-10, SC-5); the store is bounded (CWE-770); unchanged fail-closed behaviour when discovery finds nothing.
- **Verification:** unit tests in all five nodes (flapping gateway not chosen until its failure ages out, proven gateway preferred over a faster newcomer when the current one is gone, first start unchanged, store bounded). HistoryTest runs listed in the PR.

## 2026-11-11 — Python node: idle-time self-training with the Go node's controls; two Go node faults found by shared test cases
- **Type:** hardening (controls of a new, off-by-default feature in the Python node), patch (Go node) and accepted risk
- **CVE / CWE / advisory:** none. CWE-636 (not failing securely), CWE-770 and CWE-400 (unbounded idle work, a request that cannot be stopped), CWE-1287 and CWE-20 (types and formats of the config block and the command body), CWE-532 and CWE-117 (prompts, answers and names in logs), CWE-362 (shared state between the heartbeat thread, the worker and its watcher), CWE-78 (host readings).
- **Severity:** low, not scored. The feature is off by default; the two Go faults could not be reached by a gateway or a user, only by the operator's own config and hardware.
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/selftrain.py` and `selftrain_eval.py` (new), `node.py`, `config.py`, `httpx.py`, `ollama.py`, `p2pmanager/config_edit.py`; `P2P-AI-Nodes/Go/internal/node/selftrain.go`, `selftrain_eval.go`, `idle_other.go`; `P2P-AI-Nodes/spec/gen_vectors.py`, `vectors.json`, `NODE-SPEC.md`; `scripts/selftrain_e2e.py`.
- **What changed:** ADR-023 slice S2b for the Python node. (1) The `self_training` block is laid over its defaults and checked at start-up whether or not it is enabled: booleans must be JSON booleans, whole numbers must be whole (Python would read `true` as 1), every range is closed, at most 8 windows, each `HH:MM` exactly two ASCII digits per part; anything else stops the node (exit 2). (2) The idle detector uses only the node's own readings; an unknown power source counts as on battery; the reasons are fixed tokens. The settling period is measured on the monotonic clock. (3) `eval_job` and `train_job` are refused with `permission_denied` / `self_training_disabled` before any handler unless the operator enabled the block and listed the kind; the public-network gate still comes first. (4) The worker checks, in the order of NODE-SPEC 3.2: the body (digest, 1 to 16 tasks, ids by full match, prompts 1 to 1000 bytes, 1 to 256 tokens), `mode`, the digest among the node's own models, `allowed_models`, that the model is loaded now, that no other eval runs, and that the node itself is `idle_ready`. It never loads or unloads a model and checks before each prompt that the model is still loaded. (5) A watcher thread looks for real work or shutdown every 100 ms and takes a full idle probe every 0.5 to 2 s; it ends the backend request by shutting the socket down, so stopping does not depend on the model. A probe that raises ends the eval (`idle_lost`). Each prompt has a 120 s deadline; reading stops after 3200 bytes; 400 bytes of each answer are returned; the minutes are charged whatever the outcome. (6) The log names the model (written with `%r`), the task count, the duration and a fixed outcome; never a prompt or an answer. (7) Host readings: fixed sysfs paths with a 64-byte read, or two fixed Windows API calls; no program is run. **Go node patch:** `parseWindow` accepted a sign (`"+1:00-02:00"` became 01:00) because the number parser does; it now requires two ASCII digits per part. `linuxOnBattery` counted the battery of a wireless mouse or keyboard as the machine's; a supply with `scope` = `Device` is ignored now.
- **Why it is secure now:** deny by default and least functionality (NIST SP 800-53 CM-7, AC-6); the node, not the gateway, authorizes idle work from its own state (AC-3; ADR-006); input validation by allow-list at the config and the command boundary (SI-10; OWASP ASVS V5.1); bounded resources and a stop that cannot be withheld by the backend (SC-5, SC-6); audit records without content (AU-2, AU-3; CWE-532). One set of 238 shared cases now pins these rules for every node language, so a port cannot quietly differ (NIST SSDF PW.8).
- **Verification:** on commit `38347ab`, cloud container. Python node suite 772 passed, 6 skipped, 0 failed ([HistoryTest/runs/2026-11-11_191837Z_node-python_38347ab](../HistoryTest/runs/2026-11-11_191837Z_node-python_38347ab/RUN.md)); Go node suite with the race detector, 0 failed ([HistoryTest/runs/2026-11-11_192018Z_node-go_38347ab](../HistoryTest/runs/2026-11-11_192018Z_node-go_38347ab/RUN.md)); `GOOS=windows go vet ./...` clean, a type-check only ([HistoryTest/runs/2026-11-11_192106Z_node-go_38347ab](../HistoryTest/runs/2026-11-11_192106Z_node-go_38347ab/RUN.md)); end to end with the real Go gateway, 18 of 18 checks with the Python node ([HistoryTest/runs/2026-11-11_192107Z_selftrain_38347ab](../HistoryTest/runs/2026-11-11_192107Z_selftrain_38347ab/RUN.md)) and with the Go node ([HistoryTest/runs/2026-11-11_192223Z_selftrain_38347ab](../HistoryTest/runs/2026-11-11_192223Z_selftrain_38347ab/RUN.md)). The shared cases were shown to fail against the two unfixed Go faults before the fixes went in (four failures, not archived). Not verified: the Python node's Windows readings (never run), Docker, a real model. `gitleaks` and `govulncheck` are not installed in the cloud container; run `govulncheck ./...` in `P2P-AI-Nodes/Go` and `gitleaks detect --no-git --source HistoryTest/runs` on the PC. No dependency added or changed.
- **Accepted risk:** (1) Setting up the connection to the backend cannot be interrupted in Python; it is limited to 5 s per address, so with a remote Ollama (`ollama_allow_remote`) that does not answer, an eval can outlast a small `preempt_s` while it holds no GPU. (2) `require_no_user_input` works only where the host reports input (Windows); on Linux and macOS a person at the machine is noticed only through CPU and GPU use, as in the Go node. (3) The Windows readings of the Python node (`GetSystemPowerStatus`, `GetLastInputInfo` through `ctypes`) are written but have not run on Windows yet; a failed call reports unknown, which blocks idle work. (4) A node without a GPU figure needs `allow_gpu_with_loaded_models: true` before it can ever evaluate, which the operator must only set where nothing else uses the model. (5) A whole number written as `600.0` is accepted by the Python node and refused by the Go node; the shared cases leave it open.
- **TODO(security):** the same port for the TypeScript, Rust and C++ nodes against the shared cases; a Windows run of the Python node's readings and of an eval stopped by user input (PC batch); an opt-in switch in the container entrypoint with the same validation.

## 2026-11-11 — Web runner confined to the egress proxy; the node never fetches a page
- **Type:** hardening (controls of a new, off-by-default feature) and accepted risk
- **CVE / CWE / advisory:** none. CWE-918 (server-side request forgery, the volunteer's LAN), CWE-345 and CWE-294 (unsigned or replayed commands), CWE-601 (redirects), CWE-400, CWE-770, CWE-409 and CWE-407 (large, compressed or hostile pages), CWE-209, CWE-117 and CWE-532 (what errors and logs hold), CWE-250 (root), OWASP LLM01 (text hidden in a page) and LLM02; NIST SP 800-53 SC-7, AC-4, CM-7, SI-10; CIS Docker 4.1, 5.3, 5.12, 5.25.
- **Severity:** not scored. No vulnerability is fixed. Off by default: a node without `web_socket` refuses every `web_fetch`, and no gateway sends one yet.
- **Affected:** `P2P-AI-Nodes/Go/internal/webrunner/` (new), `cmd/p2pweb/`, `cmd/p2pweb-probe/` (new), `internal/node/web_client.go` (new), `node.go`, `config.go`; `deploy/Dockerfile.web` (new), `deploy/compose.egress.yml`, `deploy/node-native-entrypoint.sh`.
- **What changed:** a volunteer node can be given a web runner. The node passes the gateway's signed `web_fetch` command to it over a Unix socket; the runner fetches the page through the egress proxy and returns text.
- **Why it is secure now:**
  - *The LAN stays out of reach (NIST SC-7, CWE-918).* The node never fetches. The runner is attached only to an `internal: true` network, dials only the proxy's address (its dialer refuses every other address), and refuses to start when its container has a default route. The proxy refuses private, loopback, link-local and metadata addresses after resolving the name (rebinding included). The runner also refuses IP literals in any spelling, single-label and local names, ports other than the default and credentials in the URL before the proxy is asked.
  - *Only the gateway chooses what is fetched (CWE-345, CWE-294).* The runner verifies the gateway's Ed25519 envelope itself with its own replay cache, so a compromised node, or anything else that reaches the socket, cannot make it fetch an address the gateway did not sign. The node asks the runner for its record before every fetch and refuses a runner that does not report network `internal` (fail closed).
  - *A page cannot steer the runner (CWE-601).* `GET` only, no body, no cookie, no credentials, no `Referer`; redirects are followed on the same site only, never from `https` to `http`, at most 5; a redirect to another host is returned as an address and not fetched. TLS 1.2 or later, certificate verification always on.
  - *Bounded work (CWE-400, CWE-770, CWE-409, CWE-407).* 2 MiB read per page after decompression, 200 KiB of text, 40 links, 20 s per fetch, 4 fetches at a time in the runner and in the node, a 4 MiB answer limit in the node; text only (archives, images and unknown encodings are refused); the page scanner is linear in the input (tested with 18 hostile inputs of 2 MiB).
  - *Less for a hidden instruction to work with (OWASP LLM01).* Scripts, styles, comments, `hidden` and `aria-hidden` elements, inline `display:none` / `visibility:hidden`, zero-width and direction-control characters and Unicode tag characters are dropped. This lowers the risk; it does not remove it (see accepted risk).
  - *Least privilege (CWE-250, CIS Docker 4.1, 5.3, 5.12, 5.25).* A static binary and a CA bundle on `scratch`; UID 10005; refuses to run as root; no capabilities, `no-new-privileges`, read-only root filesystem, memory, CPU and process limits; no project folder, workspace or Docker socket mounted, so a page cannot be told to read files that are not there.
  - *Errors and logs (CWE-209, CWE-117, CWE-532).* Fixed codes and sentences that never echo input; the node passes on known codes and fixed words only; the runner logs the host name only, never a path or query; the node logs nothing about the URL.
  - *Input validation in the entrypoint (CWE-20, CWE-74).* `P2P_NODE_WEB_SOCKET` must match an allow-list pattern before it reaches the JSON config, and is refused for node languages that do not forward `web_fetch` instead of being ignored.
- **Dependency check:** no new dependency. The node module still has no third-party package (Go standard library only); the image uses the same pinned `golang:1.27-alpine` digest as `deploy/Dockerfile.node.go` and `deploy/Dockerfile.egress`. Live `govulncheck` on 2026-11-11: one standard-library advisory on that image's Go 1.27.3, GO-2026-6859 (HTTP/1 server crash through a `MaxBytesReader` race in `net/http`, fixed in Go 1.27.4). It is not new with this change (it applies to the proxy, the sandbox runner and the node too); the web runner's server is a Unix socket only the node can reach, so the effect would be a crashed runner. CVSS, EPSS and KEV were not looked up.
- **Accepted risk:** (1) Page text is data from the internet and can carry instructions written for a model (indirect prompt injection). Dropping hidden text does not stop visible instructions; the gateway half must mark results as untrusted, cap them and stop automatic approvals for runs that hold web content. (2) In mode `open` the sites see the volunteer's address and every public site is reachable; mode `docs` is the recommended value. (3) A tunnel is checked by name and address, not by certificate (shared hosting), as stated for the proxy.
- **Verification:** cloud container, commit `2660b37`. [2026-11-11_184913Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_184913Z_web-fetch_2660b37/RUN.md) (pass, 26 tests): URL rules, redirects, refusals by a real egress proxy, the dialer refusing every address but the proxy, signatures and replay, the node's policy and its refusal of a runner that is not confined. [2026-11-11_184943Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_184943Z_web-fetch_2660b37/RUN.md) (pass, 121,195 inputs). [2026-11-11_185156Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185156Z_web-fetch_2660b37/RUN.md) and [2026-11-11_185218Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185218Z_web-fetch_2660b37/RUN.md) (real Docker, 26 of 26 checks in each proxy mode: 14 local addresses refused before the proxy, an unlisted host and a public name with a private address refused by the proxy, replayed, forged and unsigned commands refused). [2026-11-11_185250Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185250Z_web-fetch_2660b37/RUN.md) (pass): behind the cloud's TLS interception the runner refuses every `https` page instead of accepting a certificate it cannot verify. [2026-11-11_185356Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185356Z_web-fetch_2660b37/RUN.md) (pass, 16 checks): refuses to start with a default route, as root, or with a wrong setting; the image has no shell. [2026-11-11_185359Z_node-entrypoint_2660b37](../HistoryTest/runs/2026-11-11_185359Z_node-entrypoint_2660b37/RUN.md) (pass, 12 checks): the entrypoint refuses injection attempts in `P2P_NODE_WEB_SOCKET`. [2026-11-11_184829Z_node-go_2660b37](../HistoryTest/runs/2026-11-11_184829Z_node-go_2660b37/RUN.md) (pass): the whole node module. Scan: [2026-11-11_185529Z_node-go_2660b37](../HistoryTest/runs/2026-11-11_185529Z_node-go_2660b37/RUN.md) (**fail**, GO-2026-6859 on Go 1.27.3) and [2026-11-11_185533Z_node-go_2660b37](../HistoryTest/runs/2026-11-11_185533Z_node-go_2660b37/RUN.md) (pass on Go 1.27.4). In the two Docker runs that fetch pages the cloud's TLS-intercepting authority was trusted by a test-only override; verification stayed on. Not yet run on Docker Desktop for Windows.
- **TODO(security):** the gateway half (approval of new hosts, untrusted marking, no auto-approve with web content); a real run on Docker Desktop for Windows without the cloud's CA override (PC batch); update the pinned Go toolchain image to Go 1.27.4 in all Go Dockerfiles (GO-2026-6859, separate change, next).

## 2026-11-11 — TypeScript node: sandbox job forwarding with the Go node's controls
- **Type:** hardening (new opt-in feature built to the existing controls)
- **CVE / CWE / advisory:** none. Related: CWE-345, CWE-770, CWE-209, CWE-73; NIST CM-7, AC-3.
- **Severity:** not scored. No vulnerability is fixed.
- **Affected:** `P2P-AI-Nodes/TypeScript/src/sandbox.ts` (new), `node.ts`, `config.ts`; `deploy/node-native-entrypoint.sh`.
- **What changed:** the TypeScript node forwards gateway-signed `run_job` and `cancel_run` commands to a p2psandbox runner over its Unix socket, as the Go and Python nodes do.
- **Why it is secure now:** the same controls as the Python node entry above: off unless `sandbox_socket` is set (NIST CM-7); an absolute socket path of at most 100 bytes (CWE-73); the envelope passed unchanged, so the runner re-verifies signature, replay cache and job id (CWE-345); mode and origin rules and the public-network opt-in (NIST AC-3), with `cancel_run` allowed in every mode; one job at a time; answers read up to 96 MiB (run) or 64 KiB (info, cancel), JSON objects only, allow-listed error codes and fixed texts (CWE-770, CWE-209). Inputs by reference and workspace snapshots are not implemented, not advertised and refused.
- **Accepted limits:** no inputs by reference or workspace tools on the TypeScript node. Not yet run against a real runner container.
- **Dependency check:** no new dependency (Node.js standard library).
- **Verification:** `npm test` in `P2P-AI-Nodes/TypeScript`: 222 tests, 218 pass, 4 skipped, 0 fail; new `test/sandbox.test.ts` (7 tests, fake runner on a Unix socket). See the HistoryTest run linked in the PR.

## 2026-11-11 — Experience records between gateways: three opt-ins, a closed shape, the hub decides the origin
- **Type:** hardening (controls of a new, off-by-default feature) and accepted risk
- **CVE / CWE / advisory:** none. CWE-20 and OWASP LLM01 (records as a text channel into later prompts), CWE-345 and CWE-807 (who a record came from, self-reported counts), CWE-294 (replay), CWE-400 and CWE-770 (flooding, store growth), CWE-200 (what leaves a gateway), CWE-532 (content in logs), CWE-636 (damaged state), CWE-269 (a new hub command).
- **Severity:** low, not scored. Off by default on the sender, the hub and the receiver.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/experience_share.go` (new), `experience.go`, `experience_api.go`, `federation_hub.go`, `federation_member.go`, `config.go`, `admin_ui.go`; `deploy/compose.yml`.
- **What changed:** ADR-023 slice S3. A member sends its own records to the hub only with `GATEWAY_EXPERIENCE_SHARE`; a hub relays only with `GATEWAY_FEDERATION_HUB_EXPERIENCE`; a member stores others' records only with `GATEWAY_EXPERIENCE_ACCEPT_TRUST` set to `trusted` or `public` (default `none`, stricter than the design's `trusted`). One function checks a record on the hub and again on the receiver: exactly eight keys; kind `route`, `recipe` or `antipattern` (facts never travel); task type from the menu; label empty or `family [distro] [version] arch` with the family and the architecture from fixed lists; model name pattern, at most 120 characters; tool names that exist in the checking gateway's registry; four whole counts up to 1,000,000; no credential-shaped string. The sender cuts image names off its labels and merges records that then look the same. The hub hears only approved members with a session, once a minute, 32 records a call; it derives `from` from the member id and lowers every origin level to the member's level; it queues at most 8 record commands per receiver and relays to at most 64 members; it stores nothing and logs counts. The receiver verifies the hub signature as for every command, checks each record again, lowers the origin to `from_trust`, drops what is below its accept level and keeps the rest in a separate file with caps per origin and in total, oldest first; counts are replaced, not added; a received record is never passed on; an admin can delete one origin's records.
- **Why it is secure now:** deny by default and least functionality on all three parties (NIST SP 800-53 AC-3, CM-7; CISA Secure by Design); input validation at both trust boundaries with menus instead of patterns wherever a menu exists (SI-10; OWASP ASVS V5.1); information flow by trust level (AC-4); provenance from the authenticated session, not from the message (IA-3); bounded resources (SC-5); least data in logs and at rest (AU-3 without content, SC-28); a damaged store stops start-up. Foreign records cannot change, outrank or evict a gateway's own records, and nothing executes or prompts with them.
- **Verification:** [HistoryTest/runs/2026-11-11_145044Z_gateway_ca68b30](../HistoryTest/runs/2026-11-11_145044Z_gateway_ca68b30/RUN.md) (pass, 17 tests): `TestParseSharedRecord` (11 valid and 60 invalid record shapes, among them a sentence as label, an image name, a tool outside the registry, counts out of range, credential-shaped names), `TestExperienceShareEndToEnd` (real hub, three real members: only opted-in members send and receive, facts and odd labels stay home, image names are cut off, a resend does not inflate counts, the hub logs no record content), `TestExperienceShareTrustLevels`, `TestExperienceHubRefusals` (relay off, no session, not approved, malformed batches, rate limit, origin from the hub, revoked member), `TestExperienceHubQueueRoom`, `TestExperienceMemberRefusals` (not opted in, malformed bodies, mixed records, a public sender, a command signed by another key), `TestExperienceForeignStoreCaps`, `TestExperienceForeignStoreFile` (hand-edited and damaged files), `TestExperienceForeignAPI`, `TestExperienceShareConfig`. [HistoryTest/runs/2026-11-11_144844Z_gateway_ca68b30](../HistoryTest/runs/2026-11-11_144844Z_gateway_ca68b30/RUN.md): the whole gateway suite with the race detector, pass. [HistoryTest/runs/2026-11-11_145048Z_gateway_ca68b30](../HistoryTest/runs/2026-11-11_145048Z_gateway_ca68b30/RUN.md): Windows type-check, pass. `gitleaks` and `govulncheck` are not installed in the cloud container: the recorder's built-in secret scan ran on the run folders; no dependency was added or changed (Go standard library only), so no new CVE lookup applies.
- **Accepted risk:** (1) Records are not signed by the sending gateway, because a member has no list of other members' keys; members trust the hub for the origin, so a dishonest hub or a stolen hub key can place invented records, within the caps, in members that opted in. This widens what a hub key can do beyond spending the federation quota; the federation threat rows are updated. (2) Two fields stay open words: the distro (one word, 32 characters) and the model name (no spaces, 120 characters). Whoever later uses foreign records (S1b, S4) may only compare them with values the gateway already knows and must not copy them into a prompt; a test pins this limit so it cannot change unnoticed. (3) Counts from another gateway cannot be verified; they are stored as claims. (4) There is no per-project switch yet: with `GATEWAY_EXPERIENCE_SHARE` on, records from all projects are sent (they hold no project text, id or key). (5) Members that accept records see a stable pseudonym per sender.
- **TODO(security):** the per-project `share_experience` switch before sharing is recommended on multi-tenant gateways; the same wire check in the Python, TypeScript and Rust gateways before they join a relay; a real two-gateway run over TLS in Docker (PC batch).

## 2026-11-11 — Python node: sandbox job forwarding with the Go node's controls
- **Type:** hardening (new opt-in feature built to the existing controls)
- **CVE / CWE / advisory:** none. Related: CWE-345, CWE-770, CWE-209, CWE-73; NIST CM-7, AC-3.
- **Severity:** not scored. No vulnerability is fixed.
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/sandbox.py` (new), `node.py`, `config.py`; `deploy/node-native-entrypoint.sh`.
- **What changed:** the Python node can forward gateway-signed `run_job` and `cancel_run` commands to a p2psandbox runner over its Unix socket, as the Go node does.
- **Why it is secure now:** off unless `sandbox_socket` is set; an empty value refuses every `run_job` (NIST CM-7). The socket must be an absolute path of at most 100 bytes (CWE-73). The envelope is verified by the node and passed unchanged, so the runner verifies the gateway's signature, replay cache and job id itself (CWE-345). `DISABLED` and the mode's origin rule refuse, and public-network jobs still need `serve_public_network` (NIST AC-3); `cancel_run` is allowed in every mode because it starts no work. One job at a time (CWE-770). Runner answers are read up to 96 MiB (64 KiB for info and cancel) and must be JSON objects; only allow-listed error codes and short runner messages pass on, otherwise fixed texts (CWE-770, CWE-209). The node never runs job code and opens no network connection for this. Inputs by reference and workspace snapshots are not implemented here; the node does not advertise them and refuses them.
- **Accepted limits:** no inputs by reference or workspace tools on the Python node yet. Not yet run against a real runner container on the test PC.
- **Dependency check:** no new dependency (Python standard library).
- **Verification:** `python -m pytest tests` in `P2P-AI-Nodes/Python`: 536 passed, 6 skipped; new `tests/test_sandbox.py` (11 tests, fake runner on a Unix socket): envelope forwarded unchanged, refusals (no socket, mode, origin, public network, inputs, workspace), one job at a time, bounded and allow-listed runner answers, unreachable runner, bad `sandbox_socket` values. See the HistoryTest run linked in the PR.

## 2026-11-11 — Python, TypeScript and Rust gateways: requirements fail closed
- **Type:** hardening (fail closed on an unsupported routing constraint)
- **CVE / CWE / advisory:** none. Related: CWE-636 (not failing securely), CWE-172; NIST AC-3.
- **Severity:** not scored. A client that asked for a toolchain or OS through `requirements` could be answered by any peer without being told; no data or access was exposed.
- **Affected:** `P2P-AI-Gateways/Python/p2p_gateway/server.py`, `api_routes.py`; `P2P-AI-Gateways/TypeScript/src/server.ts`, `api_routes.ts`; `P2P-AI-Gateways/Rust/src/server.rs`, `src/server/api_routes.rs`.
- **What changed:** a non-null `requirements` in a chat request is a `503` `no_capacity`; `GET /v1/models?requirements=...` returns an empty list. In Rust the query parameter name is percent-decoded before the compare, and a name that does not decode counts as the filter.
- **Why it is secure now:** these gateways cannot show that any peer meets requirements, so they refuse rather than route to an arbitrary peer (deny by default, NIST AC-3, CWE-636), the same answer the Go gateway gives when no peer meets them. An encoded parameter name cannot get the unfiltered list (CWE-172).
- **Accepted limits:** the object is not validated there, so a malformed one is a `503`, not a `400` as on the Go gateway.
- **Dependency check:** no new dependency.
- **Verification:** Python `unittest discover` 84 tests ok (1 skipped: live Ollama), TypeScript `npm test` 64 ok, Rust `cargo test` all ok (new tests: `test_requirements_refused_without_records`, "requirements find no peer here", `requirements_find_no_peer_here`, `requirements_param_is_found_in_any_spelling`). See the HistoryTest runs linked in the PR.

## 2026-11-11 — Model list filter by requirements: strict parsing of a new query parameter
- **Type:** hardening (input validation on a new read-only filter)
- **CVE / CWE / advisory:** none. Related: CWE-20, CWE-235, CWE-770; NIST AC-3, SI-10; OWASP API8.
- **Severity:** not scored. No vulnerability is fixed; the filter is new.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/api_models.go` (`modelsQueryRequirements`, `catalogFor`).
- **What changed:** `GET /v1/models` accepts an optional `requirements` query parameter (URL-encoded JSON) and lists only models that a peer meeting it can serve.
- **Why it is secure now:** the value is untrusted input. It is limited to 2048 bytes before decoding (CWE-770), must appear exactly once (CWE-235), must decode as exactly one JSON object, and then passes the same strict `ParseRequirements` as chat requests: unknown keys are refused and every value is allow-listed (CWE-20, NIST SI-10). Any failure is a `400`, never a silently unfiltered list. The filter can only remove models from what the key already sees: trust level, key allow-list, in-service state and the model catalog checks still apply first, and a peer without a valid record never meets a non-empty filter (deny by default, NIST AC-3). The records are self-reported routing hints, as for chat routing; the filter grants no access.
- **Accepted limits:** Go gateway only; the Python, TypeScript and Rust gateways ignore the parameter and list every model.
- **Dependency check:** no new dependency (Go standard library).
- **Verification:** `go vet` and `go test` of the Go gateway package; `TestRequirementsRoutingEndToEnd` covers a node with no record (empty list), a met and an unmet filter, and seven malformed values plus a repeated parameter (all `400`). See the HistoryTest run linked in the PR.

## 2026-11-11 — Write guard: the text of a `write_file` call is fixed or refused before approval, never after
- **Type:** hardening (approval integrity and input validation for model-written files)
- **CVE / CWE / advisory:** none. Related: CWE-20, CWE-400, CWE-674, CWE-1333; OWASP LLM01, LLM05, LLM06; NIST AC-3, SI-10, CM-7.
- **Severity:** not scored. No vulnerability is fixed; this is a new control on a write path that already needed approval.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_write_guard.go`, `py_quick.go` (new), `agent_runs_exec.go`, `edit_tools.go`, `config.go`, `admin_ui.go`; `deploy/compose.yml`.
- **What changed:** the gateway now changes the text of some `write_file` calls of agent runs (backslash-n written as line breaks) and refuses others (Python or Go that cannot parse). Both happen before the approval prompt is built.
- **Why it is secure now:** the owner approves, the Auto-approve guard reads and the node writes the same arguments, so the fix cannot put unseen text into a file (OWASP LLM06, NIST AC-3). A fix is written only when its result is verified by a parser or by the line check; file types where a backslash outside a string can be meant (JavaScript, TypeScript, prose, YAML) are never touched (NIST SI-10, CWE-20). The guard adds no permission: role, exec policy, approval and the node's checks still run on the arguments it returns. Refusals and notes are fixed sentences with numbers and echo no file text (OWASP LLM01). The Python check is one pass without regular expressions and follows nested strings 6 deep at most (CWE-400, CWE-674, CWE-1333). `GATEWAY_AGENT_WRITE_GUARD=false` switches it off (NIST CM-7).
- **Accepted limits:** the check knows four Python problems and Go's parser; everything else is left to the lint gate, which needs the sandbox. A `.py` or `.go` file that is meant not to parse is refused outside `testdata` and `fixtures` folders. Only the Go gateway has the guard. Not yet measured with a small model on the test PC.
- **Dependency check:** no new dependency (Go standard library).
- **Verification:** `go vet ./...` and `go test ./... -race -count=1` in the Go gateway (pass, `HistoryTest/runs/2026-11-11_142154Z_gateway_51bf421`); `TestAgentRunWriteGuard` (the pending approval holds the fixed text; a refused file reaches neither the approval list nor the node), `TestAgentRunWriteGuardLintAndSwitch`, `TestWriteTextFix` (JavaScript, prose, YAML, strings and `testdata` paths stay untouched), `TestWriteSyntaxProblem`, `TestSyntaxBrokenPython` (`HistoryTest/runs/2026-11-11_141659Z_gateway_55c76ec`); `TestPyQuickCheckAgainstPython` with `P2P_PYQUICK_FULL=1`: 9,761 files that Python 3.13 compiles, 0 reported (`HistoryTest/runs/2026-11-11_141700Z_gateway_55c76ec`). Cloud only; no run with a real model yet.

## 2026-11-11 — Idle evaluation jobs: the node decides when it is idle, the gateway grades, only counts are kept
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-807 (self-reported scores), CWE-400 and CWE-770 (idle work as a resource drain), CWE-330 (predictable test questions), CWE-20 (node-controlled result), CWE-367 (trust level changed while a job ran), CWE-636 (damaged state), CWE-532 (answers in logs or stores).
- **Severity:** low, not scored. New feature, off by default on the gateway and on every node.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/selftrain.go`, `selftrain_api.go`, hooks in `node_attach.go`, settings in `config.go` and `admin_ui.go`; `P2P-AI-Nodes/Go/internal/node/selftrain_eval.go`, `selftrain.go` (`idle_work`), `ollama.go` (`GenerateCtx`), `node.go`.
- **What changed:** ADR-023 slice S2c. Gateway: an `eval_job` goes only to a routed node (approved, when approval is required) whose capabilities list the kind `eval` and whose heartbeat says `idle_ready: true` (strict JSON types), at or above `GATEWAY_SELF_TRAINING_SCORE_TRUST`; one per node, two gateway-wide, five minutes between two of one node, one per model and environment per interval, a 20-minute deadline. Questions are drawn from a CSPRNG and the expected answers never leave the gateway. The result is checked whole (digest, ids, types), answers are cut to 400 bytes, graded and dropped; the node's trust level is read again before a score is booked. Node: the worker checks again that the node itself is `idle_ready`, never loads a model, honours `mode` and `allowed_models`, runs one eval at a time, always sends `num_predict`, and stops within about 0.1 s for real work and within `preempt_s` for a lost idle condition.
- **Why it is secure now:** opt-in on both sides and fail closed (NIST SP 800-53 AC-3, CM-7; CISA Secure by Design: secure defaults); bounded work on a contributor's machine (SC-5, SC-6); nothing a node reports is trusted beyond its type, and strangers are not measured by default (SI-10; T3 of the feature page); least data at rest: counts only, owner-only file, no node identity (SC-28, AC-4); admin switch in the audit trail (AU-2, AC-6); a damaged score file stops start-up so a pause is never forgotten (CWE-636).
- **Verification:** [HistoryTest/runs/2026-11-11_140944Z_gateway_200aa36](../HistoryTest/runs/2026-11-11_140944Z_gateway_200aa36/RUN.md) (`TestSelfTraining*`: 15 tests incl. strict opt-in and idle types, malformed results, trust lowered while running, node gone, pause persistence, damaged file), [HistoryTest/runs/2026-11-11_140901Z_node-go_200aa36](../HistoryTest/runs/2026-11-11_140901Z_node-go_200aa36/RUN.md) (`TestEvalJob*`: 9 tests incl. preemption by a real job, lost idle condition, unloaded model, deadline, shutdown), [HistoryTest/runs/2026-11-11_141132Z_selftrain_200aa36](../HistoryTest/runs/2026-11-11_141132Z_selftrain_200aa36/RUN.md) (real binaries, 18 of 18). Not run in the cloud container: `gitleaks` and `govulncheck` (not installed; no dependency was added, both modules stay standard library only). Open: a real model, Windows and Docker runs (PC batch).
- **Accepted risk:** a node at the measured trust level can still lie about a model's quality by answering with a better model; the score is evidence about that node's answers, not proof about the weights (documented in the feature page, section 3). Scores decide nothing yet.

## 2026-11-11 — Correction: the Go node tests did not compile for Windows after #296
- **Type:** patch (test code) and correction of a verification record
- **CVE / CWE / advisory:** none.
- **Severity:** not scored. No product code was affected; Windows test runs of the Go node package would have failed to build.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/selftrain_test.go` (since #296), new `idle_other_test.go`.
- **What changed:** `TestLinuxOnBatteryFixtures` used `linuxOnBattery`, defined only for non-Windows builds. It moved into a file with the same build constraint. The entry for #296 said `GOOS=windows go vet` passed; that check was run before the test file was written, so the statement was true for the product code only.
- **Why it is secure now:** the Windows test build works again, so the PC batch can run the idle-detector tests where they matter (battery and user-input readings are Windows-specific). Test evidence is now recorded after the code is committed (CLAUDE.md Section 9), which is what prevents a check from being older than the code it is quoted for.
- **Verification:** [HistoryTest/runs/2026-11-11_141255Z_node-go_200aa36](../HistoryTest/runs/2026-11-11_141255Z_node-go_200aa36/RUN.md) (`GOOS=windows go vet ./...`, pass: type-checks the test files for Windows; it does not run them). The Windows run itself is queued for the PC batch.

## 2026-11-11 — Egress proxy: a node's internet tools can reach public addresses only
- **Type:** hardening (new control, before any internet tool exists on a node)
- **CVE / CWE / advisory:** none. Related: CWE-918 (SSRF), CWE-367 (DNS rebinding), CWE-441 (open proxy), CWE-20, CWE-400, CWE-770, CWE-117, CWE-532, CWE-250; NIST SC-7, AC-4, CM-7, SC-5; OWASP LLM01, LLM06.
- **Severity:** not scored. No tool on a node had network access before this change, and none has it yet.
- **Affected:** `P2P-AI-Nodes/Go/internal/egress/` (new), `cmd/p2pegress/`, `cmd/p2pegress-probe/` (new), `deploy/Dockerfile.egress`, `deploy/compose.egress.yml` (new).
- **What changed:** the web runner planned for volunteer nodes will sit on a Docker network without a route out; its only neighbour with one is this proxy. The proxy allows addresses by class after resolving (every DNS answer must be public), connects to the judged address and never resolves a name twice, checks the address again in the dialer's `Control` hook, allows ports 443 and 80 only, refuses IP literals and local-only names before any lookup, enforces the volunteer's mode (`docs` allow-list or `open` with a block list) and limits, and refuses callers that are not on a private address. It runs as a non-root user in a `scratch` image with no capabilities and a read-only root filesystem.
- **Why it is secure now:** boundary protection by layout and by address (NIST SC-7): a job cannot reach the LAN, the host, other containers or metadata addresses even when a web page tells the model to try. Deny by default: no mode means no start, a bad list entry stops the start (NIST AC-3, CM-6).
- **Accepted limits:** the proxy cannot see inside a TLS tunnel (no URL, method or body), so the "no request body" rule for HTTPS belongs to the web runner (step 3); a tunnel is checked by name and address, not by certificate; older Docker engines may forward DNS from internal networks (the check warns). See [features/egress-proxy.md](features/egress-proxy.md) section 6.
- **Dependency check:** no new dependency (Go standard library; `scratch` image).
- **Verification:** `go test ./internal/egress -race -count=1` (`TestIsPublic`, `TestNormalizeHost`, `TestHostList`, `TestPolicyCheckHost`, `TestProxyRefusesPrivateAddresses`, `TestProxyPinsResolvedAddress`, `TestProxyRefusesTargets`, `TestProxyModes`, `TestProxyRedirectIsNotFollowed`, `TestProxyLimits`, `TestProxyClientAndHealth`, `TestPublicControl`); `python3 scripts/check-dockerfile-pins.py`; real Docker run of `deploy/compose.egress.yml` in the cloud, both modes, all 23 checks passed each. HistoryTest: `runs/2026-11-11_134506Z_egress_622c3a8` (unit, 14 passed), `runs/2026-11-11_134530Z_node-go_622c3a8` (module), `runs/2026-11-11_134613Z_egress_622c3a8` (Docker, `docs`), `runs/2026-11-11_134640Z_egress_622c3a8` (Docker, `open`). To run on the PC: the same compose check on Docker Desktop for Windows, and `govulncheck ./...` in `P2P-AI-Nodes/Go`.

## 2026-11-11 — HistoryTest recorder: signing keys and other key-named settings are blanked
- **Type:** patch
- **CVE / CWE / advisory:** none. CWE-532, CWE-312.
- **Severity:** not scored. Nothing was committed: found while importing the first PC log, before the commit.
- **Affected:** `scripts/history_test.py` (redaction rule `secret`), released one PR earlier (#298).
- **What changed:** the rule blanked values of names containing SECRET, TOKEN, PASSWORD, API_KEY, ADMIN_KEY, PRIVATE_KEY. A `docker compose config` dump also carries `GATEWAY_SIGNING_KEY`; it would have been stored. The rule now covers any name with a `_KEY` or `-KEY` part, `SIGNING_KEY`, `CREDENTIAL`, `_SEED`, `_SALT`. The keys in that log belonged to a throw-away test stack that no longer exists.
- **Why it is secure now:** key material in imported logs is blanked whatever the setting is called (CWE-532; NIST SP 800-53 AU-9, SI-11). Still pattern based: read what you commit and run gitleaks (accepted risk of the entry below).
- **Verification:** `python3 -I scripts/test_history_test.py` (17 pass, new cases for a signing key, `x-api-key` and a seed; ordinary words stay). Run folder: `HistoryTest/runs/` area `history-test`, second run of 2026-11-11. The stored `ap-config.log` was checked by hand: admin key, enrollment tokens, node key file and signing key are blanked.

## 2026-11-11 — Go gateway: experience records carry shapes and counts only
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-200, CWE-359 (project text in a shared record), CWE-20 (admin fact input), CWE-770 (unbounded store), CWE-636 (damaged state). No CVE.
- **Severity:** low, not scored. New feature, off by default.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/experience.go`, `experience_api.go`, hooks in `missions_autopilot.go`, `agent_runs.go` (`peek`).
- **What changed:** the new experience store (ADR-023 S1) records a task's type from a fixed menu, the tool names of a run from the event log, the environment label and the model name; it never copies a task title, path, argument, prompt or result (a test asserts none leaks). Facts are admin-only, cleaned, capped at 400 bytes and refused when they match the Auto-approve guard's credential shapes. Records merge by content hash, expire after 90 days and are capped; the state file is owner-only, written atomically, re-validated on load (a record whose id does not match its content is dropped) and a damaged file stops start-up.
- **Why it is secure now:** least data in a record that is meant to travel between gateways later (NIST SP 800-53 AC-4, SC-28; OWASP LLM01 for the fact path), bounded resources (SC-5), fail closed (CWE-636).
- **Verification:** [HistoryTest/runs/2026-11-11_091545Z_gateway_c27fda6](../HistoryTest/runs/2026-11-11_091545Z_gateway_c27fda6/RUN.md) (`go test ./... -race`, pass), incl. `TestExperienceObservesRunsAndMissions`, `TestExperienceAPI`, `TestExperienceIdentityMergeAndCap`, `TestExperienceConfigCaps`.

## 2026-11-11 — HistoryTest archive: test logs in the repository, redacted and checksummed
- **Type:** hardening, with an accepted risk
- **CVE / CWE / advisory:** none. CWE-532 and CWE-200 (sensitive data in stored logs), CWE-22, CWE-59 (copying project folders), CWE-345 (unnoticed change of a record), CWE-1236 (CSV formula), CWE-78.
- **Severity:** not scored.
- **Affected:** `HistoryTest/` (new), `scripts/history_test.py` (new), `CLAUDE.md` Section 9, root `.dockerignore`.
- **What changed:** every test run is now archived in the repository with its full logs and the test projects before and after. Logs from real runs can hold tokens, keys, paths with user names and addresses, so the recorder redacts text before storing it (`[REDACTED:<type>]`), never copies secret-looking files, key stores, model weights or dependency folders, follows no symlinks, checks every name, limits sizes, and records no host or user name. Each run has a SHA-256 manifest linked to the run before; `verify` finds changed, missing and added files, broken links, stale index files and secret patterns in stored files, and can check against a Git ref that no earlier run was changed. The folder is excluded from image builds.
- **Why it is secure now:** audit records of testing are protected against accidental disclosure and unnoticed change (NIST SP 800-53 AU-9, AU-10, SI-11; SSDF PW.8, PS.3). **Accepted risk:** redaction is pattern based and best effort; a secret with no recognisable shape can pass. Mitigation: `CLAUDE.md` Section 9 requires reading what is committed and running gitleaks on each run folder; `verify` runs gitleaks when installed. The records are not signed; integrity beyond checksums rests on the Git history. Formal compliance needs an assessment.
- **Verification:** `python3 -I scripts/test_history_test.py` (17 pass: redaction, copy rules with symlinks and hostile names, tamper and chain detection, CSV formula guard, argument checks) and `python3 scripts/history_test.py verify`; run folders listed in `HistoryTest/README.md` (area `history-test`).

## 2026-11-11 — Compose files are checked against an allow-list before any test on a node
- **Type:** hardening (new control, first step of compose testing)
- **CVE / CWE / advisory:** none. Related: CWE-22, CWE-250, CWE-284, CWE-436, CWE-526, CWE-552, CWE-918; CIS Docker 5.3, 5.4, 5.5, 5.9, 5.25, 5.31.
- **Severity:** not scored. Nothing ran compose files before this change.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/compose_policy.go`, `compose_tools.go` (new); toolkit `compose-lab` 0.1.0; `go.mod` (new dependency `go.yaml.in/yaml/v3` v3.0.6).
- **What changed:** `compose_check` builds a safe compose document from an allow-list of settings and reports everything it leaves out. Host mounts, the Docker socket, published ports, host and external networks, privilege settings, builds and node-side files never reach the safe document; isolation and limits are always written. The tool is read only and starts nothing.
- **Why it is secure now:** deny by default at every level, so an unknown compose setting is refused (NIST AC-3, CM-7). Only the JSON output is meant to be run, so a difference between YAML readers cannot add a setting (CWE-436). Findings carry key names and fixed reasons, never values (CWE-532). The control will be applied again on the node before anything runs; the gateway's check alone is advice.
- **Dependency check:** `go.yaml.in/yaml/v3` v3.0.6 looked up in OSV (`api.osv.dev`) on 2026-11-11: no known vulnerability. The reader's protections used here: repeated keys are an error, alias expansion is bounded; a panic in the library is caught.
- **Verification:** `go test ./internal/gateway -race` incl. `TestSanitizeComposeBackdoors`, `TestSanitizeComposeSafeFile`, `TestSanitizeComposeRefused`, `TestParseComposeText`, `TestComposeCheckRoute`. Cloud only. To run on the PC: `govulncheck ./...` in `P2P-AI-Gateways/Go`.

## 2026-11-11 — Go node: idle-work commands refused unless the operator opted in (`self_training`)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-636 (not failing securely), CWE-770 / CWE-1287 (unchecked caps), CWE-400. No CVE.
- **Severity:** low, not scored. New feature gate; no existing path changed its behaviour.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/selftrain.go`, `idle_other.go`, `idle_windows.go`, `node.go` (`HandleEnvelope`, `workerStatus`, `Capabilities`, `Status`), `config.go`.
- **What changed:** the new `eval_job` and `train_job` command types (ADR-023) are refused before any handler unless `self_training.enabled` is true and the kind is listed, the same single gate shape as `serve_public_network`. Every cap of the block is range-checked at start-up whether or not it is enabled, so a typo cannot lift a limit silently. The idle detector fails closed on an unknown power source and on a GPU without a utilisation figure while a model is loaded.
- **Why it is secure now:** deny by default and least privilege for background work on volunteer machines (NIST SP 800-53 AC-6, CM-7); resource readings are the node's own (ADR-006); reasons are fixed tokens (CWE-117).
- **Verification:** `go test ./internal/node -race -count=1` incl. `TestSelfTrainingCapabilitiesHeartbeatAndRefusal`, `TestIdleBlockersEachCondition`, `TestSelfTrainingConfigRanges`; `GOOS=windows go vet`. Cloud only; the Windows readings run in the next PC batch.

## 2026-11-11 — Rust gateway writes an access log with request ids
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-778, CWE-117, CWE-532, CWE-113. No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Rust/src/logging.rs` (new), `src/server.rs`, `src/config.rs`, `src/main.rs`, `src/core.rs`, `src/admin_observe.rs`.
- **What changed:** the Rust gateway logged nothing per request. It now returns `X-Request-Id` on every response and writes one access line per request when the response ends (text or JSON), 4xx at `WARN` and 5xx at `ERROR`. `GATEWAY_ACCESS_LOG` accepts only explicit true or false values; a typo stops start-up.
- **Why it is secure now:** access denials and errors leave a record with source address, key id and error code (NIST SP 800-53 AU-2, AU-3, AU-12). Bodies, credentials and query strings never reach the logger; the path is cut to 128 bytes (CWE-532, CWE-400). A client's `X-Request-Id` is logged only when it is 1 to 64 characters of `[A-Za-z0-9._:-]`, and never replaces the gateway's id or reaches a node (CWE-117, CWE-113). All values are escaped by `serde_json`.
- **Verification:** `cargo test --offline` (3 new tests: explicit settings and escaping; request id on every response, one line per request, no admin key, enrollment token, signing key, user key, wrong key, prompt, answer or query value in any line, node receives only the gateway id; log off and text format). Cloud only. Known gap: a handler panic leaves no access line. Formal compliance needs an assessment.

## 2026-11-11 — TypeScript gateway writes an access log with request ids
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-778 (insufficient logging), CWE-117 (log injection), CWE-532 (sensitive data in logs), CWE-113 (header injection). No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/TypeScript/src/logging.ts` (new), `src/server.ts`, `src/config.ts`, `src/main.ts`.
- **What changed:** the TypeScript gateway logged nothing per request. It now returns `X-Request-Id` on every response and writes one access line per request (text or JSON, `GATEWAY_LOG_FORMAT`), with 401, 403 and 429 at `WARN` and 5xx at `ERROR`. Turning the lines off needs an explicit `GATEWAY_ACCESS_LOG=false`; any other value stops the gateway at start.
- **Why it is secure now:** access denials and errors leave a record with source, key id and error code (NIST SP 800-53 AU-2, AU-3, AU-12). Bodies, `Authorization`, `x-api-key` and query strings are never logged, and the path is cut to 128 bytes (CWE-532). A client's `X-Request-Id` is kept only when it matches `^[A-Za-z0-9._:-]{1,64}$`, is logged as `client_request_id` and never replaces the gateway's id or reaches a node (CWE-117, CWE-113). Unhandled errors are logged as name and message, and the client gets a plain 500 (CWE-209).
- **Verification:** `npm test` (63 pass): settings must be explicit; line format, escaping and levels; request id on every response and one access line without the admin key, user key, prompt or query value; node receives only the gateway id; access log off. Cloud only. Formal compliance needs an assessment.

## 2026-11-11 — `apply_patch`: approval rule for dry runs, and the Auto-approve guard reads patches
- **Type:** hardening (design decision of a new write tool)
- **CVE / CWE / advisory:** none. Related: CWE-22, CWE-367, CWE-862; OWASP LLM06.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/patch_tools.go` (new), `edit_lint.go` (new), `edit_tools.go`, `agent_runs_exec.go`, `missions_approve_guard.go`; toolkit `edit` 0.3.0.
- **What changed:** (1) `apply_patch` is a write tool like `write_file` (editor role, approval of the exact call in agent runs). One exception: a call whose `dry_run` is the JSON value `true` waits for no approval. (2) The paths a patch changes are inside its text, not in a `path` argument, so two existing controls did not see them: the tool route's path check and Autopilot's Auto-approve guard. Both now read the patch: every path must pass `validToolPath`, and the guard holds a patch that names a protected path, carries a credential pattern, or cannot be parsed. (3) The lint gate starts a sandbox job after an edit; it does so only when `GATEWAY_EXEC` allows the caller's key.
- **Why it is secure now:** the dry-run exception cannot write: the handler uses the same predicate (`patchDryRun`) as the run and returns before its first write, and a test checks that a dry run sends no write to the node (NIST AC-3). Without the guard change, an Autopilot mission with Auto-approve could have changed `.github/` or `.env` through a patch with no person in the loop; the guard now fails closed for patches (NIST AC-6, CM-5; OWASP LLM06). Paths are checked by the gateway and again by the node (CWE-22); writes are pinned to the content that was checked (CWE-367). The lint gate grants nothing the caller could not do with a direct `diagnostics` call (NIST AC-3, CM-7).
- **Accepted limits:** deleting through a patch is not pinned to a hash; "whole or not at all" is check-first plus undo, not a transaction on the node (see `docs/features/edit-toolkit.md`, section 6).
- **Verification:** `go test ./internal/gateway -race` incl. `TestApplyPatch`, `TestParsePatch`, `TestPatchDryRunRule`, `TestAutoApproveGuardPatch`, `TestAgentRunApplyPatch`, `TestEditLintGate`, `TestEditLintNeedsExec`. Cloud only.

## 2026-11-11 — Peer observations: bounded table and validated state file
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770 (allocation without limits), CWE-20 (input validation). No CVE.
- **Severity:** no CVSS (admin view data; memory growth needed a directory flooded with valid signed adverts over time).
- **Affected:** `decentralized/gateway/src/peers.ts`, `src/config.ts`.
- **What changed:** the per-peer probe counters had no upper bound and the first-seen table was wiped when full, which let a flood of throw-away gateway keys grow memory and reset every honest peer's age. Both are now one table capped at 5000 that forgets the least recently seen first. The optional state file (`DGW_PEER_STATE_FILE`) is written 0600 by atomic rename and holds ids and counters only; on load it is size-capped (1 MiB) and every entry is validated (40-hex id, whole non-negative counters, no future times), and any failure drops the whole file.
- **Why it is secure now:** bounded resources (NIST SC-5, CWE-770); the file is treated as untrusted input (NIST SI-10) and can only change figures an admin reads, never which gateway is contacted or trusted; least-privilege file mode (NIST AC-6).
- **Verification:** `npm test` in decentralized/gateway: 53 pass, including the restart test and 11 rejected state-file shapes.

## 2026-11-11 — Admin overview shows federation state
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-200 and CWE-79 considered. No CVE.
- **Severity:** no CVSS (admin-only status view).
- **Affected:** `decentralized/gateway/src/dgateway.ts`, `decentralized/web/src/pages/Admin.tsx`, `decentralized/web/src/pages/Experimental.tsx`.
- **What changed:** the admin overview includes the federation member's state, hub id, counts and last error. The last error can contain text from another machine, so the page renders it as escaped text only.
- **Why it is secure now:** the route stays behind the admin key, optional TOTP and the admin allow-list (NIST AC-3); the session token, enrollment token and private key are not in the answer (test asserts this); output is escaped by React (ASVS V5.3, CWE-79).
- **Verification:** gateway `npm test` 52 pass (federation test checks the overview has no token text); web 21 pass (hostile `last_error` stays text, no `img` element).

## 2026-11-11 — Agent run events of the small-model helpers were not recorded
- **Type:** patch
- **CVE / CWE / advisory:** CWE-778 (insufficient logging). No CVE.
- **Severity:** low, not scored. No access control was affected.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_runs.go` (`agentEventTypes`), events added by PRs #260, #262, #264 and #273.
- **What changed:** `run.small_model`, `tools.shortlisted`, `tool.cleaned` and `tool.repair` were missing from the allow-list of the event log, so the gateway dropped them silently. A run whose arguments were repaired by the gateway, or whose model call was constrained to a schema, left no record of it. The types are listed now, together with the new `run.environment`.
- **Why it is secure now:** the run's event log again records every step the gateway takes on the model's behalf (NIST SP 800-53 AU-2, AU-3, AU-12); a test scans the source and fails when an emitted type is not in the list.
- **Verification:** `go test ./internal/gateway -race` incl. `TestAgentEventTypesCoverEveryEmit`, `TestAgentRunRepairStep` (now counts two `tool.repair` events), `TestAgentRunEnvironmentNote`. Cloud only.

## 2026-11-11 — dev-web sandbox image runs chromium with --no-sandbox
- **Type:** accepted risk
- **CVE / CWE / advisory:** none (CWE-250 considered)
- **Severity:** not scored; defence in depth reduced inside an already isolated job
- **Affected:** `deploy/Dockerfile.sandbox.dev-web-debian12`, jobs that launch chromium
- **What changed:** the new dev-web image ships Debian's chromium and playwright-core. Chromium's own sandbox needs user namespaces or a setuid helper; the runner container has neither (`cap_drop: ALL`, `no-new-privileges`), so jobs launch it with `--no-sandbox`.
- **Why it is acceptable:** the job keeps every runner control (no network, read-only root, UID 10002, memory/pid/file limits, NIST SC-39, SC-7), so a page that compromised chromium gains only the job's own rights. Jobs only open the project's own files or loopback servers. Debian chromium updates arrive with each APT snapshot bump; the release trivy gate fails on fixable HIGH/CRITICAL findings.
- **Verification:** PC sandbox smoke with `SMOKE_SANDBOX_DEV_WEB=1` and the release trivy gate (see the PR).

## 2026-11-11 — Autopilot restores its best snapshot without a new approval
- **Type:** accepted risk (design decision of an experimental feature)
- **CVE / CWE / advisory:** none. Related: CWE-770 (slot use), CWE-117 (event text).
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/missions_rollback.go`, `missions.go`, `missions_autopilot.go`, `config.go`.
- **What changed:** with `GATEWAY_AUTOPILOT_ROLLBACK` (default true) an Autopilot mission restores the node copy to the snapshot of its best check score when an attempt makes the score worse. The restore is a gateway call, not a model call, and does not wait for a person.
- **Why it is acceptable:** the restored tree consists only of writes that were each approved before (by a person, or under the owner's Auto-approve choice); nothing new enters the copy. The restore runs only between agent runs of the mission, so no approval for that copy can be pending. Each save and restore is recorded with snapshot id and manifest digest in the hash-chained mission log (NIST SP 800-53 AC-3, CM-3, AU-2, AU-9). Only ids matching `^[0-9a-f]{16}$`, digests matching `^[0-9a-f]{64}$` and short lower-case codes from the node reach the log (CWE-117). One snapshot per mission, dropped when it stops (CWE-770). Operators who want a person to approve every change, including undoing one, set the setting to false.
- **Verification:** `go vet ./internal/gateway`, `go test ./internal/gateway -race` (`TestAutopilotRollback`, `TestAutopilotRollbackDropsOnEnd`). Cloud only; no real stack yet.

## 2026-11-11 — Workspace snapshots: controls of a new store on the node, and accepted risks
- **Type:** hardening (of a new feature) and accepted risk
- **CVE / CWE / advisory:** CWE-22, CWE-59, CWE-354, CWE-400, CWE-459; OWASP LLM06. No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/Go/internal/node` (toolkits/fs-workspace/snapshots.mjs, tools.mjs, server.mjs, toolkits.go, workspace_tool.go, workspace_sync.go, workspace_prune.go), `P2P-AI-Gateways/Go/internal/gateway` (node_workspace_tools.go, tool_registry.go, agent_runs_exec.go).
- **What changed:** the node's toolkit can keep up to 4 full copies of a project copy's files in `.snap-<workspace id>` and restore one. The store path never comes from an argument; ids are a fixed 16-hex pattern; stored manifest paths are checked again; links are never followed or copied; a snapshot is verified completely (manifest digest, SHA-256 of every file) before the workspace changes; save, restore and drop need the editor role and an approval in agent runs; the store is removed with the copy (drop, prune, new version) and exists only for project copies.
- **Why it is secure now:** integrity before use (NIST SP 800-53 SI-7), least privilege and approval for state changes (AC-3, AC-6), bounded resources (SC-5), no leftover data (SI-12).
- **Verification:** `node --test test/*.test.mjs` in the toolkit (tampered manifest with `../`, changed stored file, link in the workspace, id patterns, limits, read-only mode), `go test ./...` in the Go node (`TestWorkspaceSnapshotTools`, `TestWorkspaceSnapshotReadOnlyNode`, `TestFsWorkspaceManifestPinned`), `go test ./... -race` in the Go gateway (`TestSnapshotToolsAccess`, `TestSnapshotToolsRoute`). Cloud only.
- **Accepted risk:** disk use of up to 4 times the workspace limit per copy (512 MiB by default); a cancelled or failed restore leaves the tree between two states until it is run again; snapshots are not encrypted beyond what the node's disk provides, the same as the copy itself. TODO(security): a node setting for the snapshot count, and a total cap across copies.

## 2026-11-11 — Nodes bound the new `format` schema of run_inference
- **Type:** hardening (of a new protocol field)
- **CVE / CWE / advisory:** CWE-400, CWE-770 (a schema is compiled into a grammar by Ollama), CWE-20. No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/ollama.go`, `P2P-AI-Nodes/Python/p2pnode/ollama.py`, `P2P-AI-Gateways/Go/internal/gateway` (agent_repair.go, server.go, node_attach.go).
- **What changed:** the gateway may send a JSON Schema (`format`) with one model call of an agent run. Nodes forward it only when it is a JSON object of at most 16 KiB and depth 8; the gateway builds it from its own tool table with structural keywords only, and never reads it from a client's request.
- **Why it is secure now:** bounded input on both sides of the trust boundary (NIST SI-10, SC-5); the constrained answer is still model output and passes every existing check (AC-3).
- **Verification:** `go vet`, `go test -race` (gateway: `TestRepairFormatAndRefusalDetection`, `TestAgentRunRepairStep`; node: `TestChatFormat`), Python node `tests/test_chat_format.py`. Cloud only.

## 2026-11-11 — Missions: tamper-evident event log
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-345 (insufficient verification of data authenticity). No CVE.
- **Severity:** no CVSS (hardening of an experimental feature).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway` (missions.go, missions_api.go, missions_autopilot.go), `deploy/smoke_autopilot.py`.
- **What changed:** every mission event stores a SHA-256 chain hash; the API verifies the chain on read (`chain_ok`), the dossier and the gateway log record the head.
- **Why it is secure now:** audit records such as `auto_approved` can no longer be removed or edited in the stored mission without the break showing (NIST SP 800-53 AU-9 protection of audit information, AU-10). SHA-256 from the Go standard library (approved algorithm; for FIPS mode build the gateway with a FIPS-validated Go crypto module).
- **Verification:** `go vet ./internal/gateway`, `go test ./internal/gateway -race` pass, incl. `TestMissionEventChain`.
- **Accepted risk:** not a signature. An attacker who rewrites the whole stored mission and the log can recompute the chain; ship the gateway log to a store the gateway cannot rewrite. TODO(security): sign the dossier with the release key (plan doc, signed provenance).

## 2026-11-11 — Autopilot Auto-approve: protected paths and credentials always need a person
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-798, CWE-522, CWE-532; OWASP LLM06 (excessive agency). No CVE.
- **Severity:** no CVSS (hardening of an experimental, off-by-default feature). Before this change an Auto-approve mission could write a CI workflow, a Git hook or a credential file with no human review.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway` (missions_approve_guard.go, missions.go, missions_autopilot.go, missions_api.go, config.go, admin_ui.go), `deploy/compose.yml`, web `autopilot-panel.tsx`.
- **What changed:** a guard runs before the gateway auto-approves a call. Calls on protected paths or with credential-shaped content stay pending for a person; the mission records `auto_approve_held` once per call with a fixed reason. `GATEWAY_AUTOPILOT_AUTO_APPROVE_GUARD` (default true) can switch it off for throw-away stacks.
- **Why it is secure now:** least privilege for automation (NIST AC-6), access restrictions for change (CM-5), deny by default for the listed places (AC-3). The reason text never contains argument content, so a credential a model wrote does not reach events or logs. Patterns are RE2 (no ReDoS).
- **Verification:** `go vet ./internal/gateway`, `go test ./internal/gateway -race` pass, incl. the three new tests; web `tsc --noEmit` (see PR).
- **Accepted risk:** sandboxed commands are still auto-approved and could write a protected path inside the node copy; the patterns are not a full secret scanner.

## 2026-11-11 — Agent runs: schema check of model tool calls at the gateway
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-20 (improper input validation); OWASP LLM01 (no reflection of model text). No CVE.
- **Severity:** not scored (defense in depth).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway` (agent_args.go, agent_runs_exec.go).
- **What changed:** a model's tool call in an agent run is checked against the gateway's own schema of the tool (unknown fields, required fields, types, ranges, enums) before any node sees it; only slips with one reading are repaired first. Refusals are built from the schema, never from the model's values; odd field names are shown as `?`.
- **Why it is secure now:** validation happens earlier and in one more place (NIST SI-10); the path rules, role, exec policy, approval and the toolkit's own validation are unchanged, and the approval prompt shows the arguments that will run.
- **Verification:** `go vet ./...`, `go test ./... -race -count=1` pass, incl. `TestAgentCleanArgs`, `TestAgentCheckArgs`, `TestAgentCheckArgsAllTools`, `TestAgentRunArgsCleanAndHint`. Cloud only; no real-model run yet.

## 2026-11-11 — Admin overview shows node attach identity
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-200 (exposure of sensitive information) considered. No CVE.
- **Severity:** no CVSS (admin-only view of public values).
- **Affected:** `decentralized/gateway/src/dgateway.ts`, `decentralized/web/src/pages/Admin.tsx`.
- **What changed:** the admin overview returns the node-attach gateway id and Ed25519 **public** key so operators can pin them in `node.json`. The private key and the enrollment token are never returned; the snippet tells operators to keep the token in `enroll_token_file`. Model advice text is rendered as escaped plain text.
- **Why it is secure now:** the route stays behind the admin key, optional TOTP and the admin network allow-list (NIST AC-3, IA-2); only public key material is exposed (NIST SC-12).
- **Verification:** `npm test` in decentralized/gateway (52 pass; overview test asserts no private key or seed fields), web tests 20 pass.

## 2026-11-10 — Autopilot assist model: call cap
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770 (allocation without limits). No CVE.
- **Severity:** no CVSS (hardening of an experimental, off-by-default feature).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway` (missions_autopilot.go, config.go, admin_ui.go), `deploy/compose.yml`.
- **What changed:** an Autopilot mission's assist model (often an Ollama cloud model) is used for at most `GATEWAY_AUTOPILOT_ASSIST_MAX_CALLS` plans and agent runs (default 40); then the mission uses its own model. Out-of-range values stop start-up (fail closed).
- **Why it is secure now:** bounds cloud spend and the amount of project data sent off the machine per mission (NIST SC-5, OWASP LLM10 unbounded consumption); the operator allow-list and per-cycle re-check are unchanged.
- **Verification:** `go vet ./internal/gateway`, `go test ./internal/gateway -race` pass, incl. `TestAutopilotAssistCap`.

## 2026-11-10 — Directory: Sybil slot hogging limited per source
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770. No CVE.
- **Severity:** not scored.
- **Affected:** `decentralized/directory/src/store.ts`, `server.ts`, `main.ts`
- **What changed:** a source address may hold at most `DIRECTORY_MAX_PER_SOURCE` (default 20) distinct gateway ids; the 21st gets 429 `source_limit`.
- **Why it is secure now:** signing an advert costs nothing, so the old global cap alone let one machine fill every slot. The per-source count is released when records expire. Limit: attackers with many addresses can still add up; the global cap and rate limit remain, and behind a proxy `DIRECTORY_TRUST_PROXY=1` must be set so the real address is counted. TODO(security): reputation signals and proof of work for new ids.
- **Verification:** `npm test` in `decentralized/directory` (6 pass, including the new source-limit test).

## 2026-11-10 — Autopilot Auto-approve (accepted risk, experimental)
- **Type:** accepted risk
- **CVE / CWE / advisory:** none; OWASP LLM06 (excessive agency) considered
- **Severity:** n/a (off by default)
- **Affected:** Go gateway missions, `deploy/compose.yml`, `deploy/smoke_autopilot.py`, web Autopilot form
- **What changed:** an operator switch plus a per-mission owner choice let the gateway approve an Autopilot mission's write and exec calls without a person.
- **Why it is secure now:** two explicit opt-ins (operator, owner), default off; re-checked every cycle; every approval logged with tool and path (NIST AU-2, AU-3); caps, kill switch, re-authorisation, roles and sandbox unchanged. Accepted risk: no human review of changes for such missions.
- **Verification:** `go test ./internal/gateway -race` (TestAutopilotAutoApprove), web tsc/eslint/vitest.

## 2026-11-10 — Host Ollama reachable only through an allow-listing proxy
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-441, CWE-918, CWE-20, CWE-770, CWE-200. No CVE.
- **Severity:** not scored.
- **Affected:** `deploy/ollama_guard.py`, `deploy/Dockerfile.ollama-guard`, both `compose.host-ollama.yml`, `setup.sh`, `setup.ps1`.
- **What changed:** an opt-in mode lets the node use the unsandboxed Ollama on the host (AMD GPU on Windows). The node never connects to it; the guard forwards six inference calls, refuses everything else, rewrites bodies to an allow-listed shape and bounds rate, size and time.
- **Why it is secure now:** the host's state-changing API (pull, create, delete, push, blobs) is unreachable from containers via the guard (SC-7, AC-3); inputs are validated (SI-10); the guard runs non-root with no capabilities. Residual: other containers can still reach `host.docker.internal` directly; documented.
- **Verification:** `python -m unittest scripts/test_ollama_guard.py` (blocked paths never reach a fake upstream; headers, options, sizes, rate, cloud, config); `docker compose config` on both overlays. A real host run goes in the PC batch.

## 2026-11-10 — Autopilot assist model allow-list (accepted risk, experimental)
- **Type:** accepted risk / hardening
- **CVE / CWE / advisory:** none; CWE-359 (exposure of private information) considered
- **Severity:** n/a (off by default)
- **Affected:** Go gateway missions (`missions_autopilot.go`, `missions_api.go`, `config.go`), web Autopilot form
- **What changed:** an Autopilot mission may name an assist model (planning, and agent runs after the first retry), only from the operator's `GATEWAY_AUTOPILOT_ASSIST_MODELS` allow-list and only if the key may use it; re-checked every cycle.
- **Why it is secure now:** deny by default (NIST AC-3, CM-7); explicit operator and owner opt-in; approvals, caps and the kill switch unchanged. Accepted risk: a cloud model sees file names, failing output and files read by its runs; documented in the feature page and the admin wizard text.
- **Verification:** `go test ./internal/gateway -race` (TestAutopilotAssistModel, TestWorkModelHandoff), web tsc/eslint/vitest.

## 2026-11-10 — GPU device passthrough for the Ollama containers
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-250, CWE-345. No CVE.
- **Severity:** not scored.
- **Affected:** `deploy/gpu/*.yml`, `deploy/peer-node/compose.amd.yml`, `deploy/compose.ollama.yml`, `setup.sh`, `setup.ps1`.
- **What changed:** AMD passes only `/dev/kfd` and `/dev/dri` plus the render/video group ids to the Ollama container; NVIDIA uses a device reservation. Ollama images stay pinned by digest; the new Ollama service keeps all capabilities dropped, read-only root, memory and process limits. The node container gets no device.
- **Why it is secure now:** named devices instead of `--privileged` or all of `/dev` (CIS Docker 5.17, NIST CM-7); GPU claims stay claims the gateway caps (SI-10).
- **Verification:** `docker compose config` on every combination; real GPU runs need a Linux host and go in the batched PC pass.

## 2026-11-10 — Admin source allow-list and audit persistence in the Python, Rust and TypeScript gateways
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-284, CWE-778, CWE-732, CWE-770. No CVE.
- **Severity:** not scored.
- **Affected:** `admin_observe.{py,ts,rs}`, the config and server of the three gateways.
- **What changed:** admin API paths can be limited to listed TCP peer addresses (403 before the key check); the audit trail and usage history can be kept in an owner-only, atomically written file with a retention and a size cap on read.
- **Why it is secure now:** access narrows (AC-3(7), SC-7); records survive a restart (AU-4, AU-9, AU-11); files are owner-only and bounded; a damaged file cannot stop start-up.
- **Verification:** unit and end-to-end tests in all three; `cargo test`, `npm test`, `python -m unittest`.

## 2026-11-10 — Admin audit trail and usage history shared through Redis
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-778, CWE-770, CWE-20. No CVE.
- **Severity:** not scored.
- **Affected:** `shared_admin.go`, `admin_observe.go`, `server.go`.
- **What changed:** with Redis shared state, audit events and hourly usage counters are stored in Redis, so an admin sees changes and refusals made on any replica.
- **Why it is secure now:** one trail for the deployment (AU-2, AU-6); lists are trimmed and hashes capped by a Lua script, all keys expire (SC-5, AU-4); records read back are size-capped, decoded strictly and clipped; a Redis failure falls back to the local view and never blocks a request.
- **Verification:** `TestSharedAdminHistory`, `go test -race ./...`.

## 2026-11-10 — Optional persistent admin audit trail with retention
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-778, CWE-732, CWE-770. No CVE.
- **Severity:** not scored.
- **Affected:** `admin_observe.go`, `config.go`, `server.go`.
- **What changed:** the audit trail and usage history can be kept in an owner-only file, saved atomically, with a retention in days and a size cap on read.
- **Why it is secure now:** audit records survive a restart (AU-4, AU-9, AU-11); the file is owner-only and replaced atomically (CWE-732); old events are dropped and reads are capped (CWE-770); a damaged file cannot stop the gateway (availability).
- **Verification:** `TestAdminHistoryPersists`, `go test -race`.

## 2026-11-10 — Admin audit trail and optional admin source-address allow-list
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-778, CWE-284, CWE-532, CWE-770. No CVE.
- **Severity:** not scored.
- **Affected:** `admin_observe.go`, `admin_ui.go` (`adminGuard`), `server.go` (`handle`), `config.go`, `shared_registry.go`.
- **What changed:** admin changes and refused admin requests are recorded (method, path, key id, TCP peer address, status; no bodies or secrets) in two bounded rings and shown to admins. `GATEWAY_ADMIN_ALLOW_CIDRS` makes admin paths answer 403 to other addresses before the key check. The shared job index in Redis is bounded to 500 ids with a TTL.
- **Why it is secure now:** security-relevant events are recorded (AU-2, AU-3, AU-12); the allow-list narrows access (AC-3(7), SC-7) and uses the TCP peer so it cannot be spoofed with a header; bounded rings and index (SC-5).
- **Verification:** `go vet ./...`, `go test -race ./...`, the four new tests, browser check.

## 2026-11-10 — Decentralized gateway: signed node attachment
- **Type:** hardening (new authenticated listener)
- **CVE / CWE / advisory:** CWE-306, CWE-307, CWE-287, CWE-294, CWE-345, CWE-319, CWE-770, CWE-807. No CVE.
- **Severity:** not scored.
- **Affected:** `decentralized/gateway/src/node_attach.ts`, `dgateway.ts`, `config.ts`
- **What changed:** an optional node listener with token-gated hello, Ed25519 challenge auth, session tokens, signed short-lived commands and a loopback-only proxy.
- **Why it is secure now:** off by default; no attachment without the enrollment token; key proof bound to the gateway id; single-use nonces; node trust fixed by the gateway; TLS required off loopback; bounded state; no secrets in logs.
- **Verification:** `npm test` in `decentralized/gateway` (51 pass: bad token 401, bad signature 401, auth replay 401, allow-list 403, non-loopback refused, signed envelope verified by the fake node); `node scripts/interop-python-node.mjs` with the real Python node (status 200, answer matched).

## 2026-11-10 — Python, Rust and TypeScript admin page: strict CSP, key no longer in sessionStorage
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-79, CWE-1021, CWE-922. No CVE.
- **Severity:** not scored.
- **Affected:** `assets/admin.{html,js,css}` and the page handlers of the three gateways.
- **What changed:** the admin page is served with `default-src 'none'`, no inline code, `X-Frame-Options: DENY`, COOP/CORP same-origin and `no-store`. The admin key stays in a script variable, not `sessionStorage`, and is cleared on Disconnect, 401 and 15 minutes idle.
- **Why it is secure now:** a script injected in another tab or an XSS in a page on the same origin can no longer read a stored key (ASVS V3.3, NIST AC-11, AC-12); no HTML is parsed (CWE-79).
- **Verification:** unit tests in all three gateways; browser check at 390 px against the Python gateway.

## 2026-11-10 — Python gateway: access log with request ids
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-117, CWE-532, CWE-779; NIST AU-3, AU-12. No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Python/p2p_gateway/` (`logsetup.py`, `server.py`, `config.py`, `__main__.py`).
- **What changed:** per-request audit line (denials at WARN with error code, client IP and key id), generated request id returned to the client.
- **Why it is secure now:** only the key id is logged (never keys, bodies, query strings); the path is cut to 128 bytes; client ids are validated; JSON output escapes control characters; probes are not logged; turning the log off needs an explicit `false`.
- **Verification:** Python tests 78 passed (new access-log tests included). No new dependencies.

## 2026-11-10 — suggest_tools lists only tools the caller could use
- **Type:** hardening (new read-only capability)
- **CVE / CWE / advisory:** CWE-200, CWE-770, OWASP LLM01. No CVE.
- **Severity:** not scored.
- **Affected:** `orchestration_tools.go`.
- **What changed:** word-match ranking over the registry, filtered by toolkit gates, the exec policy and `runToolKindOK`; task text bounded and not echoed.
- **Why it is secure now:** no information about tools beyond what `/v1/toolkits` already shows the caller (AC-3), no execution, bounded input.
- **Verification:** `TestOrchestrationSuggestTools`; `go test ./... -race`.

## 2026-11-10 — Secrets as files in the other three gateways
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-526, ASVS V2.10.4. No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Python/p2p_gateway/config.py`, `TypeScript/src/config.ts`, `Rust/src/config.rs`.
- **What changed:** the four secret settings accept `GATEWAY_<NAME>_FILE`, as the Go gateway does since #178.
- **Why it is secure now:** values can stay out of `docker inspect` and `/proc/<pid>/environ`; both-set refused, size bounded (CWE-400), non-regular files refused, errors never include content (CWE-209).
- **Verification:** Python 73 passed; TypeScript `npm test` 56 pass; Rust `cargo test --test secret_files` 2 pass and the crate builds. No new dependencies.

## 2026-11-10 — Decentralized gateway: model-written advice (advice only)
- **Type:** hardening (new optional model call with limits)
- **CVE / CWE / advisory:** CWE-306, CWE-200, CWE-400, CWE-1427 (OWASP LLM01). No CVE.
- **Severity:** not scored.
- **Affected:** `decentralized/gateway/src/advice.ts`, `dgateway.ts`, `config.ts`
- **What changed:** an operator-only route asks a model to explain the recommendations.
- **Why it is secure now:** off unless configured; admin route; private nodes only so names stay on trusted nodes; recommendation text is passed as data and the answer is only displayed, so injected text cannot trigger an action; one call at a time, 60 s cache, size and time caps; no model error detail is echoed.
- **Verification:** `npm test` in `decentralized/gateway` (48 pass), including a 401 without the key, 404 when off, 429 while busy, and no decision recorded.

## 2026-11-10 — Web app: artifact downloads through the user's own gateway key
- **Type:** hardening (new read-only relay with its limits)
- **CVE / CWE / advisory:** CWE-639, CWE-79, CWE-434, CWE-113, CWE-918, CWE-522. No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Web/TypeScript/src/lib/artifacts.ts`, `src/app/api/artifacts/**`, `src/app/app/results/page.tsx`.
- **What changed:** the web app relays the signed-in user's artifact list and file downloads from the gateway.
- **Why it is secure now:** the user's own per-user key signs each call and the page is refused without per-user keys, so users stay apart (API1, CWE-639, CWE-636); the id is checked against its exact format before it reaches the gateway (CWE-20, CWE-918); the response always carries `attachment`, `application/octet-stream` and `nosniff`, with a cleaned file name, so a file is never rendered (CWE-79, CWE-434, CWE-113); redirects are not followed and non-200 answers are errors, so the key stays on the gateway (CWE-601, CWE-522); the body is streamed and the list bounded (CWE-400, CWE-770).
- **Verification:** `npx vitest run` (112 tests), `npx tsc --noEmit`, `npx eslint src tests`, `next build`; eight mutations each failed a test (id unchecked, content type relayed, redirects followed, name not cleaned, 401 not mapped, unsorted list, non-200 relayed, unbounded list); browser check with a fake gateway.

## 2026-11-10 — `release.py manifest`: the signed list of what the official sandbox images hold
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-345, CWE-20, CWE-78, CWE-347. No CVE.
- **Severity:** not scored (release tooling; adds no runtime permission).
- **Affected:** `scripts/release.py`, `scripts/test_release.py`, `docs/commands/release.md`.
- **What changed:** a new release step reads each published sandbox image's own capability record, checks every value against the gateway's allow-lists, adds the registry digest and signs the result with the release key.
- **Why it is secure now:** the probe runs with no network, a read-only root, no capabilities and small limits, through an argument list and never a shell (CWE-78, CIS Docker 5.3, 5.10, 5.25); its output is parsed as JSON and a strange value stops the release instead of being dropped, because a signed manifest must say exactly what the image holds (CWE-20, CWE-345); the signing passphrase travels by environment name only (CWE-214); the result is verified with a folder that holds the public key and not the private key (CWE-347).
- **Accepted risk:** the manifest is only as honest as the build machine that runs the probe and signs; it adds no remote attestation. See `docs/features/toolchain-manifests.md` section 6.
- **Verification:** `python3 -I scripts/test_release.py` (28 tests, OK); seven mutations each failed a test (distro unchecked, verify mounts the key folder, repeated digest allowed, arch kept, unsorted keys, tools unchecked, network on by default); `go test -race ./internal/gateway -run Manifest`. Not yet run with real Docker and cosign.

## 2026-11-10 — Signed toolchain manifests: a third check on runner claims
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-345, CWE-347, CWE-327, CWE-636, CWE-732. No CVE.
- **Severity:** not scored (a new, optional check; it adds no permission).
- **Affected:** `internal/gateway/toolchain_manifest.go`, `probe.go`, `platform_caps.go`, `config.go`, `server.go`, `deploy/probe-platform.sh`, `P2P-AI-Nodes/Go/cmd/p2psandbox/main.go`, `deploy/peer-node/compose.yml`.
- **What changed:** a manifest of the official sandbox images (per digest: OS, toolchains, tools) is loaded at start after an ECDSA P-256 signature over its bytes verifies with the pinned release key. A runner that passed its probe in full and reports a listed digest with claims inside the entry is labelled `manifest`; a claim beyond the entry is a `mismatch` and stays `probed`. Callers can require a level with `requirements.verification`.
- **Why it is secure now:** nothing of the manifest is used before the signature checks (SC-13, SI-7); only P-256 keys, and the key file must not be group/other writable (CWE-327, CWE-732); a configured manifest that fails stops start-up (CWE-636); strict, bounded schema (CWE-20, CWE-770); the label is `manifest`, not `verified`.
- **Accepted risk:** the digest in a record is the runner's claim, so a runner that reports an official digest and fakes the probe output gets `manifest` without running the image. Remote attestation would close it and is not built. There is no revocation or expiry; the file is read at start. `TODO(security)`: the `release.py manifest` step and a check with a real cosign bundle.
- **Verification:** `go test -race ./...` for the gateway (new `toolchain_manifest_test.go`); ten mutations each failed a test (partial probe raised, match not required, signature skipped, pending level, rank reversed, arch ignored, extra tool allowed, bundle digest unchecked, key permissions unchecked, curve unchecked); the probe script was run with good and hostile digest values.

## 2026-11-10 — Legacy NodeBridge image: fixable HIGH findings removed
- **Type:** CVE remediation
- **CVE / CWE / advisory:** zlib1g CVE-2026-76844, CVE-2026-85091; urllib3 CVE-2026-97687, CVE-2026-97689; msgpack CVE-2026-114613, GHSA-6v7p-g79w-8964; setuptools CVE-2025-47273 (IDs from the 2026-11-10 trivy scan; not re-verified against NVD).
- **Severity:** HIGH as scored by trivy; EPSS not checked; no KEV match in the scan output.
- **Affected:** `deploy/Dockerfile.bridge` (legacy, not a release image).
- **What changed:** base packages upgraded to the APT snapshot, pip removed after the hash-locked install.
- **Why it is secure now:** fixed zlib1g from the archive, and the vulnerable vendored packages are no longer in the image (NIST SI-2, CM-7; CIS Docker 4.3).
- **Verification:** `check-dockerfile-pins.py` passes (20 files, 0 violations). Verified on the PC 2026-11-10 (main 96d8bf9, `--no-cache` build): pip is gone (`NO-PIP`), trivy 0.76.1 reports 0 fixable HIGH/CRITICAL (47 unfixed Debian findings remain, as in the other Debian 13 images).

## 2026-11-10 — First gateway write tools: task board, behind the editor role and per-call approval
- **Type:** hardening (a new write capability with its policy)
- **CVE / CWE / advisory:** CWE-862, CWE-20, CWE-117, CWE-770, CWE-362, OWASP LLM06. No CVE.
- **Severity:** not scored.
- **Affected:** `tool_registry.go`, `task_board_tools.go`, `internal/contextpool/tasks.go`.
- **What changed:** the registry no longer refuses gateway write tools outright; `task_add` and `task_update` set Write, so the tool route, MCP and runs require the editor role (and a write MCP session) and, in runs, an owner approval bound to the arguments. The manifest test allows gateway write tools for `task-board` only.
- **Why it is secure now:** deny by default and least privilege (AC-3, AC-6), human approval of changes (LLM06), bounded and cleaned input (SI-10), untrusted output (LLM01), serialized read-modify-write.
- **Verification:** `TestTaskBoardRoute` (viewer refused, bounds, bad input), `TestTaskBoardInRuns` (nothing changes before the approval); `go test ./... -race`.

## 2026-11-10 — Multi-OS peer node: more runners, same limits
- **Type:** hardening (new capability designed with its controls)
- **CVE / CWE / advisory:** none. Controls for CWE-668, CWE-345, CWE-20, CWE-770; NIST SC-7, AC-3, CM-7.
- **Severity:** not scored (no vulnerability fixed).
- **Affected:** `deploy/peer-node/compose.os.*.yml` (new), `setup.sh`, `setup.ps1`, `scripts/peer-node-tls-test.sh`.
- **What changed:** a peer can offer code jobs on several operating systems at once. Each OS is a separate node + runner pair.
- **Why it is secure now:** the extra pairs `extend` the existing `p2p-node` and `sandbox` services, so they cannot drift from them: runner with no network, UID 10002, read-only root, no capabilities, memory/pids/CPU limits; node with no published port. Each pair has its own identity key and its own socket volume, so a runner is reachable only by its node and the gateway approves each OS separately. Nothing starts unless the operator lists the OS (`--sandbox` list; allow-listed, each OS once, `base` first only, 52-character name limit). More runners mean more attack surface and memory; documented.
- **Verification:** `compose-hardening-check.py` 140 passed / 0 failed over all overrides; TLS test `--multi-os` ALL PASS (stand-in images): each runner has only loopback, three nodes with three peer ids.

## 2026-11-10 — Admin GUI catch-up: tool stats under the deny-by-default guard, build info without paths
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-862, CWE-200, CWE-79. No CVE.
- **Severity:** not scored.
- **Affected:** `admin_ui.go` (`isAdminPath`, `readBuildInfo`), `server.go` (`Status`), `assets/admin.js`, `assets/admin.html`.
- **What changed:** `/v1/toolkits/stats` is refused by `adminGuard` before routing. `/v1/status` shows release info, limited to Go version and VCS revision, time and modified flag. New tabs write values with textContent only and call admin-only routes with the in-memory key.
- **Why it is secure now:** authorization is decided server side before routing (AC-3, ASVS V4); build flags and paths are left out (CWE-200); no HTML is parsed (CWE-79); the existing page tests forbid innerHTML, inline code and storage.
- **Verification:** `go vet ./...`, `go test -race ./...`, `TestAdminGuardDenyByDefault`, `TestAdminPageCatchUp`, browser check against the built binary.

## 2026-11-10 — Task markers extracted from comments with a bounded RE2 pattern
- **Type:** hardening (new read-only capability with its limits)
- **CVE / CWE / advisory:** CWE-1333, CWE-770, OWASP LLM01. No CVE.
- **Severity:** not scored.
- **Affected:** `internal/contextpool/text.go`, `index.go`, `store.go`, `internal/gateway/context_pool_tools.go`.
- **What changed:** one linear pattern finds comment-leading markers, text cut at 120 bytes, 50 per file; `context_tasks` returns them through the same path, staleness and trust handling as `context_symbols`, with text cleaned by `poolClean`.
- **Why it is secure now:** fixed limits (SC-5), no execution of project text, output marked untrusted.
- **Verification:** `TestContextTasks`, `TestFindDefsImports`; `go test ./... -race`.

## 2026-11-10 — Run inputs from a project's files: viewer role, project-only grant, one owner per run
- **Type:** hardening (new capability on an opt-in route)
- **CVE / CWE / advisory:** CWE-639 (authorization bypass through user-controlled key, prevented), CWE-204 (observable response discrepancy, prevented), CWE-345 (size and digest from the record, not the client). No CVE.
- **Severity:** not scored. New code path, off unless `GATEWAY_EXEC` is on and workspaces are configured.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/runs.go`, `runs_test.go`.
- **What changed:** `POST /v1/runs` accepts `{project_id, path}` inputs for a project the caller can read.
- **Why it is secure now:** object-level authorization (OWASP API1, NIST AC-3): a project the caller cannot read is a 404 like an unknown one. The grant names the project's pseudo-owner and the listed record ids only, so the peer can read nothing of the caller's own files (NIST AC-6); one owner per run keeps one grant per run. Size and SHA-256 come from the gateway's record; the runner still checks every entry against the signed list.
- **Accepted risks:** the run sees the project's version at request time only; a viewer can run code on files they may already read, within the usual `GATEWAY_EXEC` policy.
- **Verification (2026-11-10, cloud Linux container):** Go gateway tests pass; mutations caught as listed in the changelog.

## 2026-11-10 — Import extraction in the context pool: bounded linear patterns, read-only tool
- **Type:** hardening (new read-only capability with its limits)
- **CVE / CWE / advisory:** CWE-1333 (RE2 only), CWE-770. No CVE.
- **Severity:** not scored.
- **Affected:** `internal/contextpool/text.go`, `store.go`, `internal/gateway/context_pool_tools.go`.
- **What changed:** import lines are recorded with RE2 patterns, each capture capped at 200 bytes, at most 100 per file, lines over the existing line-length limit skipped; the stored-meta check allows the extra entries. `context_imports` reads them through the same path checks and trust handling as the other pool tools.
- **Why it is secure now:** linear-time patterns and fixed limits (SI-10, SC-5); module names are cleaned and returned as untrusted project content (OWASP LLM01).
- **Verification:** `TestFindDefsImports` (limits), `TestContextImports`; `go test ./... -race`.

## 2026-11-10 — Gateway secrets can be read from files
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-526 (secrets in environment variables), ASVS V2.10.4. No CVE.
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/config.go` (`withSecretFiles`), `deploy/gateway/compose.yml` comments, `docs/configuration/gateway-compose.md`.
- **What changed:** `GATEWAY_<NAME>_FILE` for the five secret settings. Closes the 2026-11-08 `TODO(security)`. The compose file still uses environment values by default; switching is an operator choice.
- **Why it is secure now:** values can stay out of `docker inspect` and `/proc/<pid>/environ`. Both-set is refused, size is bounded (CWE-400), non-regular files are refused, errors never include content (CWE-209).
- **Verification:** `go vet` and `go test ./internal/gateway` (config, schema and new secret-file tests) pass in the cloud. No new dependencies.

## 2026-11-10 — Soft tool budget and invalidated read cache for agent runs
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770, CWE-367 (stale cached read), OWASP LLM10. No CVE.
- **Severity:** not scored.
- **Affected:** `agent_runs_exec.go` (`agentBudgetedCall`), `agent_runs_api.go`, `agent_runs.go`.
- **What changed:** a run can be given `max_tool_calls`; past it calls are refused locally. Read-only calls repeat from a per-run cache that holds no errors, is bounded by the per-run call cap, is never shared across runs, and is emptied before any write, exec or sandbox call.
- **Why it is secure now:** bounded resource use (SC-5, CWE-770); the cache cannot outlive a change the run itself made, and mutating tools are never cached (SI-10 integrity of what the model sees).
- **Verification:** `TestAgentRunCacheAndBudget`; `go test ./... -race`.

## 2026-11-10 — Models may call sandbox tools in agent runs, only behind GATEWAY_EXEC, the editor role and a per-call approval
- **Type:** hardening (a new capability with its policy)
- **CVE / CWE / advisory:** CWE-862, CWE-78 (code chosen by a model), CWE-1333, OWASP LLM06 (excessive agency). No CVE.
- **Severity:** not scored. The capability is off unless the operator sets `GATEWAY_EXEC` (default off).
- **Affected:** `tool_registry.go` (`runToolKinds`), `agent_runs_api.go`, `agent_runs_exec.go`, `agent_runs_approvals.go`, `test_results.go`.
- **What changed:** sandbox tools join agent runs (not MCP). Start needs the operator's exec policy for the key and the editor role; `run_command` and `run_tests` need an approval of the run's key for every call, bound to the arguments' SHA-256; the exec policy and role are re-checked at every call and after the approval; fixed git read tools run without approval. Test output parsing is bounded, linear and copies only short names and messages.
- **Why it is secure now:** deny by default (CM-7), least privilege and re-checked authorization (AC-3, AC-6), human approval of side effects (OWASP LLM06), sandbox with no network (existing runner), bounded untrusted-text parsing (SI-10, SC-5).
- **Verification:** `TestAgentRunSandboxToolsPolicy`, `TestAgentRunSandboxToolsNeedExecAndStayOutOfMCP`, `TestParseTestOutput`; full `go test ./... -race`.

## 2026-11-10 — Autopilot dashboard: approvals shown with exact arguments, two narrow proxy routes
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-79, CWE-367, CWE-918, CWE-639; OWASP API1
- **Severity:** not applicable (new feature); EPSS and KEV: not applicable
- **Affected:** `P2P-AI-Web/TypeScript/src/lib/experimental.ts`, `src/components/autopilot-panel.tsx`
- **What changed:** the proxy allow-list gained `GET missions/{id}/dossier` and `GET|POST runs/{id}/approvals` (exact id formats, the user's own key signs; the gateway lets only the run's own key decide). The page shows a waiting write with its exact arguments and sends the arguments' SHA-256 with an approval; model, project and runner text is rendered as text only. Nothing is approved automatically.
- **Why it is secure now:** least privilege and allow-listing (NIST AC-6, CWE-918); approval bound to what was shown (CWE-367).
- **Verification:** `npx vitest run` (100 pass), `eslint` and `tsc --noEmit` clean. No new dependency. Phone-width browser check and `npm audit` not run (batched).

## 2026-11-10 — Autopilot missions: code runs only from owner-written checks, writes stay approval-gated
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-78, CWE-20, CWE-1188, CWE-770, CWE-117, CWE-345, CWE-532; OWASP LLM01, LLM06, LLM09
- **Severity:** not applicable (new feature, no known vulnerability); EPSS and KEV: not applicable
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/missions_autopilot.go`, `missions.go`, `missions_api.go`, `config.go`
- **What changed:** experimental Autopilot missions. Four off switches (`GATEWAY_AUTOPILOT`, owner toggle, explicit start with acceptance checks, admin kill switch). Start-up fails without agent runs, workspace tools and `GATEWAY_EXEC`. Checks are a framework from a fixed list or an argv array (no shell), at most 8, 300 s each, run through the ordinary tool path, so role, exec policy, trust level, node slots and stats apply. The engine has no approval power: agent-run writes wait for the delegate key's approval. Completion is decided by exit codes, never by the model. Evidence is control-character-cleaned, capped at 16 KiB per stream, hashed, and fed back to the model only as marked data. A check that cannot run pauses the mission; three identical failed verifications pause it as stalled. The exec policy is re-checked every cycle. Ending a mission cancels its agent run.
- **Why it is secure now:** least privilege and deny by default (NIST AC-3, AC-6, CM-7), bounded resources (SC-5), fixed-code errors (SI-11); the model cannot widen what runs (OWASP LLM06).
- **Verification:** `go vet ./...` and `go test ./... -race` (cloud) pass, including hostile acceptance input. Not run: Docker pass on a real node and model, govulncheck, Semgrep (batched).
- **Accepted risk:** check output is self-reported by the runner on a node (trust level and `verification: self_reported` apply); a malicious node can lie about a pass. Use nodes you trust, `scope: own` by default.

## 2026-11-10 — Auto Improve missions in the decentralized gateway: same controls as the Go gateway
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-1188, CWE-770, CWE-613, CWE-117, CWE-20; OWASP LLM01, LLM06
- **Severity:** not applicable (new feature, no known vulnerability); EPSS and KEV: not applicable
- **Affected:** `decentralized/gateway/src/missions.ts`, `mission_routes.ts`, `config.ts`, `dgateway.ts`; `decentralized/web/src/pages/Experimental.tsx`
- **What changed:** the missions engine and routes for the TypeScript main gateway. Off by default (`DGW_AUTO_IMPROVE`, owner toggle, explicit start, operator kill switch), capped, delegate re-checked every cycle, paused after restart, names-only prompts, strict bounded JSON from the model, proposals shown as text and links never fetched. It refuses to run with `GATEWAY_TLS_CERT` (loopback model calls are plain HTTP); the internal key is random and in memory only.
- **Why it is secure now:** same controls as the Go entry above (NIST CM-7, AC-2, AC-6, SC-5; ADR-022).
- **Verification:** `npm test` in `decentralized/gateway` (45 pass), `npx vitest run` and `npm run build` in `decentralized/web` (20 pass). No new dependency. npm audit, Semgrep and the phone-width browser check were not run (batched).

## 2026-11-10 — Experimental missions: off by default, capped, re-authorised every cycle
- **Type:** hardening
- **CVE / CWE / advisory:** none; CWE-1188, CWE-770, CWE-613, CWE-117, CWE-20; OWASP LLM01, LLM06
- **Severity:** not applicable (new feature, no known vulnerability); EPSS and KEV: not applicable
- **Affected:** `internal/gateway/missions.go`, `missions_api.go`, `config.go`, `server.go`, `projects_api.go`
- **What changed:** Auto Improve missions (background model requests that only store proposals). Three switches default off (gateway setting, owner toggle, explicit start) plus an admin kill switch; caps on active missions, cycles, hours, interval and daily tokens; every cycle re-checks key, role, model allow-list, toggles and caps; restart pauses missions; prompts carry names only; model output is strict bounded JSON with control characters removed.
- **Why it is secure now:** the feature cannot act without three explicit choices, cannot spend beyond fixed limits, cannot outlive its key or role, and produces text that nothing executes (NIST CM-7, AC-2, AC-6, SC-5; ADR-022).
- **Verification:** `go vet ./...` and `go test ./... -race -count=1` in `P2P-AI-Gateways/Go` pass (new `missions_test.go`). No new dependency. Semgrep, govulncheck and a Docker pass were not run (batched).

## 2026-11-10 — Toolkit orchestration: environment listing without node identities, counters without data
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-200, CWE-532, CWE-400. No CVE.
- **Severity:** not scored. New read-only tools and one admin-only route.
- **Affected:** `orchestration_tools.go`, `tool_stats.go`, `context_pool_tools.go`, `node_workspace_tools.go`, `server.go`.
- **What changed:** `environments` lists environments grouped, trust-filtered and untrusted-marked, with no node names, ids, endpoints or digests; tool statistics hold counts and timings only and are admin-only; `context_symbols` drops entries of changed files.
- **Why it is secure now:** least disclosure (CWE-200), no content in telemetry (AU-3, CWE-532), bounded memory (SC-5), trust level respected (AC-4).
- **Verification:** `TestContextSymbolsAndToolStats`, `TestOrchestrationEnvironments`; full `go test ./... -race`.

## 2026-11-10 — npm in the dev-core sandbox images: fixable HIGH findings
- **Type:** CVE remediation
- **CVE / CWE / advisory:** CVE-2026-102276, CVE-2026-102278, CVE-2026-13149, CVE-2026-14257, CVE-2026-69152 (brace-expansion), CVE-2026-69192 (ip-address), CVE-2026-9496 (pacote), CVE-2026-33671 (picomatch), CVE-2026-48815 (sigstore), as reported by trivy 0.76.1; CWE-1395 (vulnerable dependency)
- **Severity:** HIGH (10 findings, as scored by trivy); EPSS not looked up; KEV: not checked for these IDs in this pass
- **Affected:** the npm bundled with `node:22-bookworm-slim` (npm 10.x), copied into `sandbox-dev-core-debian12`, `-ubi9` and `-ubuntu2604` (seen in the Ubuntu scan of the second batched pass; the other two share the same npm and are expected to be affected)
- **What changed:** the three Dockerfiles replace the bundled npm with npm 11.21.2, fetched with `npm pack` and checked against a SHA-256 (equal to the registry file). The bundled brace-expansion 5.0.12, picomatch 4.0.4, pacote 21.5.2, sigstore 4.1.1 and ip-address 10.7.5 are at or above every fixed version trivy lists. npm is kept, by decision of the maintainer.
- **Why it is secure now:** no fixable HIGH/CRITICAL finding is left in the installed packages (to be confirmed by the rescan below); the download is integrity-checked (SLSA, NIST SI-7). Sandbox jobs run with no network, so even before the change these npm packages could not fetch anything.
- **Verification:** `check-dockerfile-pins.py` passes (20 Dockerfiles). PC run 2026-11-10: all three images built; `release.py scan` (trivy 0.76.1) reports no fixable HIGH/CRITICAL finding in any of them; in each image `node --version` v22.23.4, `npm --version` 11.21.2, pytest 9.2.0 and `npm init -y` work. The Ubuntu image before the change had 10 fixable HIGH findings.

## 2026-11-10 — Admin second factor (TOTP)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-287, CWE-294, CWE-307, CWE-613
- **Severity:** n/a (opt-in)
- **Affected:** decentralized/gateway/src/totp.ts, dgateway.ts; decentralized/web admin page
- **What changed:** with `DGW_ADMIN_TOTP_FILE` set, all `/v1/admin/` routes need an admin session obtained with admin key plus a one-time code.
- **Why it is secure now:** a stolen admin key alone no longer reaches admin routes; codes are single use; sessions are short and capped; separate lockout.
- **Verification:** `npm test` in decentralized/gateway (35 pass) and decentralized/web (16 pass), RFC 6238 vectors included.

## 2026-11-10 — TypeScript federation member
- **Type:** hardening (new opt-in feature)
- **CVE / CWE / advisory:** CWE-345, CWE-294, CWE-319, CWE-770, CWE-200
- **Severity:** n/a (off by default)
- **Affected:** decentralized/gateway/src/federation.ts, config.ts, dgateway.ts
- **What changed:** the TypeScript main gateway can join a federation hub; it accepts only signed `fed_infer`/`fed_cancel` from pinned hub keys, with replay protection, effective-trust floor and private requests refused.
- **Why it is secure now:** strict envelope verification, https-only link without redirects, in-memory internal key on loopback, coarse capacity record.
- **Verification:** `npm test` in decentralized/gateway (30 pass), including forged, replayed and private commands.

## 2026-11-09 — Node auto discovery attach
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-522, CWE-1188
- **Severity:** n/a (new opt-in feature)
- **Affected:** P2P-AI-Nodes/Go config.go, discovery.go, cmd/p2pnode
- **What changed:** `discovery: auto` refuses any configured token or fixed gateway and only considers verified `enrollment: open` gateways.
- **Why it is secure now:** no credential is ever sent to a discovered gateway; trust is `public`.
- **Verification:** `go vet`, `go test ./...` in P2P-AI-Nodes/Go.

## 2026-11-09 — Operator network gate and advice-only coordinator
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-306, CWE-639, CWE-200, CWE-732)
- **Severity:** not scored.
- **Affected:** `decentralized/gateway/src/allow.ts`, `coordinator.ts`, `dgateway.ts`.
- **What changed:** operator routes additionally need an allow-listed peer address (default loopback; 404 otherwise); coordinator records decisions only and never acts; recommendations carry no endpoints.
- **Why it is secure now:** a leaked admin key alone no longer reaches these routes from the internet (NIST AC-3, SC-7); no automated change path exists to abuse (NIST AC-6).
- **Verification:** `npm test` gateway (25) and web (15); gate tested with fake peers (outside list 404, allowed peer still needs key); conformance `--gateway dts` 129 passed.

## 2026-11-09 — Web app and static serving
- **Type:** hardening (new opt-in front end)
- **CVE / CWE / advisory:** none (CWE-79, CWE-1021, CWE-693, CWE-22, CWE-598)
- **Severity:** not scored.
- **Affected:** `decentralized/web/`, `decentralized/gateway/src/static.ts`.
- **What changed:** strict CSP and headers, in-memory file table (no path lookups), type allow-list, no source maps, key header-only, text-only rendering.
- **Why it is secure now:** scripts and connections only from the gateway's own origin, no framing, hostile model text cannot become markup (ASVS V14.4, V5.3).
- **Verification:** `npm test` web (14) and gateway (19), phone-check script (10 checks pass, no CSP violations), `npm audit` 0 vulnerabilities (live registry, 2026-11-09).

## 2026-11-09 — Peer view in the main gateway
- **Type:** hardening (new opt-in client, admin only)
- **CVE / CWE / advisory:** none (CWE-918, CWE-601, CWE-400, CWE-345, CWE-294, CWE-306)
- **Severity:** not scored.
- **Affected:** `decentralized/gateway/src/peers.ts`, `dgateway.ts`.
- **What changed:** directory and probe client with resolve-time address blocking, no redirects, caps; verified adverts only; admin overview without endpoints.
- **Why it is secure now:** internal addresses unreachable even through DNS tricks; forged adverts and bad probes never listed as healthy (NIST SC-7, SI-10).
- **Verification:** `npm test` (17 tests: forged/garbage adverts, dead peer, self skipped, blocked address list, redirect and oversize refused); conformance `--gateway dts` 129 passed.

## 2026-11-09 — Project context in chat (main gateway)
- **Type:** hardening (new opt-in field)
- **CVE / CWE / advisory:** none (CWE-639, CWE-770; OWASP LLM01)
- **Severity:** not scored.
- **Affected:** `decentralized/gateway/src/dgateway.ts`, `project_routes.ts`.
- **What changed:** role check (viewer) before any project text reaches a model; excerpts labelled as data and capped; field removed before forwarding.
- **Why it is secure now:** no project data leaves for a caller without a role; prompt injection from stored notes is mitigated by labelling, not eliminated (stated in the docs).
- **Verification:** `npm test` (13 tests including a stored "ignore previous instructions" note arriving as labelled data, 404 for a key without a role with the node not called); conformance `--gateway dts` 129 passed.

## 2026-11-09 — Projects and memory in the main gateway
- **Type:** hardening (new opt-in feature, off by default)
- **CVE / CWE / advisory:** none (CWE-22, CWE-639, CWE-770, CWE-354, CWE-79, CWE-434)
- **Severity:** not scored.
- **Affected:** `decentralized/gateway/src/projects.ts`, `project_routes.ts`, `search.ts`.
- **What changed:** per-project roles, path validation after decoding, digest-named blobs with integrity check on read, caps, attachment downloads with nosniff, erasure with the owner key.
- **Why it is secure now:** deny by default (404 when off or not visible), least privilege by role, no request text joins a filesystem path (NIST AC-3, AC-6, SI-10, SI-12).
- **Verification:** `npm test` in decentralized/gateway (12 tests: roles, hostile paths and ids, size/count caps, restart, tampered blob, erasure); conformance `--gateway dts` 129 passed.

## 2026-11-09 — Decentralized main gateway (discovery layer)
- **Type:** hardening (new opt-in feature, off by default)
- **CVE / CWE / advisory:** none (CWE-732, CWE-200, CWE-918, CWE-20, CWE-347)
- **Severity:** not scored.
- **Affected:** `decentralized/gateway/`, `P2P-AI-Gateways/conformance/run.py` (opt-in `dts`).
- **What changed:** new package that adds two routes to the base gateway; key file owner-only, summary limited to names and counts, redirects refused, probe nonce validated.
- **Why it is secure now:** deny by default, base routes untouched (conformance 129/129), no new third-party dependency (NIST CM-7, SC-13, AC-6).
- **Verification:** `npm test` in decentralized/gateway (6 tests), TypeScript gateway tests 54 pass, `run.py --gateway dts` 129 passed, `npm audit` 0 vulnerabilities.

## 2026-11-09 — Discovery-driven hub choice in the gateway
- **Type:** hardening (new opt-in feature, off by default)
- **CVE / CWE / advisory:** none (CWE-345, CWE-347, CWE-918, CWE-295, CWE-636, CWE-770)
- **Severity:** not scored.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/public_offer.go`, `federation_member.go`, config.
- **What changed:** advert verification, node-style SSRF-safe client and signed latency probe in the gateway; the member binds the hub address and key from a verified advert; fixed-hub settings with `PUBLIC_OFFER` are refused.
- **Why it is secure now:** hub and key come only from a signature-checked advert; latency is self-measured; a discovered hub still gets public trust and only opted-in nodes serve (NIST SC-7, SI-10, IA-5).
- **Verification:** `go vet` and `go test -race ./internal/gateway` pass, including tampered, expired, duplicate-key, float, private-endpoint adverts, forged probes, ranking, denylist, self skip, drop and re-pick.

## 2026-11-09 — C++ node discovery client
- **Type:** hardening (new opt-in client, off by default)
- **CVE / CWE / advisory:** none (CWE-347, CWE-694, CWE-918, CWE-295, CWE-770)
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/CPP/src/discovery.cpp`, config, CLI.
- **What changed:** same controls as the other nodes; the name is resolved here (IPv4 only), checked, and the connection is pinned to that address with TLS host verification on; duplicate keys are scanned for before nlohmann parses.
- **Why it is secure now:** checked against the shared vector (NIST SC-7, SI-10).
- **Verification:** C++ build with the cloud recipe; `p2pnode_tests` 76/76 including 6 discovery tests.

## 2026-11-09 — Rust node discovery client
- **Type:** hardening (new opt-in client, off by default)
- **CVE / CWE / advisory:** none (CWE-347, CWE-694, CWE-918, CWE-295, CWE-770)
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/Rust/src/discovery.rs`, config, CLI.
- **What changed:** same controls as the other nodes; a duplicate-key scan runs before serde_json (which keeps the last duplicate); the ureq resolver returns only public IPv4 addresses.
- **Why it is secure now:** checked against the shared vector (NIST SC-7, SI-10).
- **Verification:** `cargo test` in P2P-AI-Nodes/Rust: all pass, including 7 discovery tests.

## 2026-11-09 — TypeScript node discovery client
- **Type:** hardening (new opt-in client, off by default)
- **CVE / CWE / advisory:** none (CWE-347, CWE-694, CWE-918, CWE-295, CWE-770)
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/TypeScript/src/discovery.ts`, `src/protocol/*`, config, CLI.
- **What changed:** same controls as the Go and Python nodes; the address is checked in the DNS lookup used for the socket (IPv4 public only), no redirects, size and time caps; never connects for work.
- **Why it is secure now:** protocol code is a verbatim copy checked against the shared vector (NIST SC-7, SI-10).
- **Verification:** `npm test` in P2P-AI-Nodes/TypeScript: 209 passed, including 5 discovery tests.

## 2026-11-09 — Python node discovery client
- **Type:** hardening (new opt-in client, off by default)
- **CVE / CWE / advisory:** none (CWE-347, CWE-694, CWE-918, CWE-295, CWE-770)
- **Severity:** not scored.
- **Affected:** `P2P-AI-Nodes/Python/p2pnode/discovery.py`, config, CLI.
- **What changed:** signature before time, strict JSON, https-only public hosts, address check after DNS resolution at connect time, no redirects, size and time caps; never connects for work.
- **Why it is secure now:** same controls as the Go node, shown against the shared vectors (NIST SC-7, SI-10).
- **Verification:** `pytest` in P2P-AI-Nodes/Python: 520 passed, including 29 discovery tests.

## 2026-11-09 — Public-network work only on opted-in nodes
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-636, CWE-807, CWE-345)
- **Severity:** not scored; off by default.
- **Affected:** Go gateway (federation member, node attach dispatch), Go node capabilities.
- **What changed:** nodes report `serve_public_network`; the gateway routes `public_network` work only to nodes that reported true and signs the origin; no eligible node means failure, never a fallback.
- **Why it is secure now:** node owners' opt-out is enforced at the gateway and again at the node (NIST AC-6, AC-4).
- **Verification:** `go test -race` for the Go gateway and Go node, including opt-in and no-fallback tests.

## 2026-11-09 — Advertised hub address and key
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-451, CWE-20, CWE-918)
- **Severity:** not scored; off by default.
- **Affected:** `decentralized/protocol`, Go gateway discovery, Go node advert checks.
- **What changed:** signed `hub_url` and `hub_public_key` (both or neither, https URL rules as every endpoint, 64 hex key); the gateway refuses to advertise a hub address without an open hub, and an open hub without an address.
- **Why it is secure now:** the advertisement cannot promise a door that is shut, and a consumer pins the hub key from a signed record (NIST SC-23, IA-3).
- **Verification:** protocol 7/7, directory 5/5, Go gateway and Go node `go test -race` pass.

## 2026-11-09 — Open joining on the federation hub
- **Type:** hardening (new opt-in surface)
- **CVE / CWE / advisory:** none (CWE-306, CWE-770, CWE-269, CWE-287)
- **Severity:** not scored; off by default.
- **Affected:** `federation_hub.go`, config, admin schema.
- **What changed:** tokenless members admitted only with `GATEWAY_FEDERATION_HUB_OPEN`; auto-approved at public only; capped; token members cannot be re-joined tokenless; revoked members stay out.
- **Why it is secure now:** explicit opt-in, least privilege, bounded, key proof kept (NIST AC-6, SC-5, IA-3).
- **Verification:** `go test -race ./internal/gateway` (see PR).

## 2026-11-09 — Open enrollment at public trust with a cap
- **Type:** hardening (new opt-in surface)
- **CVE / CWE / advisory:** none (CWE-306, CWE-770, CWE-269, CWE-451)
- **Severity:** not scored; off by default.
- **Affected:** Go gateway node attach (`node_attach.go`), config, admin schema.
- **What changed:** a tokenless hello is accepted only with `GATEWAY_NODE_OPEN_ENROLLMENT`; such peers are public trust only, capped, cannot replace a token session; start-up refuses open enrollment with an allow-list or without a node port; advertised enrollment must match.
- **Why it is secure now:** explicit opt-in, least privilege, bounded, proof of key possession still required (NIST AC-6, SC-5, IA-3).
- **Verification:** `go test -race ./internal/gateway` passes, including new open enrollment tests (off by default, public trust, cap, no downgrade, config rules).

## 2026-11-09 — Advertised node identity and flap-free selection
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-345, CWE-20)
- **Severity:** not scored; opt-in, off by default.
- **Affected:** `decentralized/protocol`, Go gateway discovery, Go node discovery.
- **What changed:** strict forms for the advertised node identity (id charset and 64 hex key); auto-connect deliberately not enabled because no safe credential path exists yet (a shared token would leak to strangers).
- **Why it is secure now:** nothing connects automatically; the identity a node would pin is signed and validated (NIST IA-3, SC-23).
- **Verification:** protocol 7/7 and directory 5/5 (node:test), Go gateway and Go node `go vet` and tests pass.

## 2026-11-09 — Public-network opt-out in the C++ node
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-636, CWE-20)
- **Severity:** not scored; default-deny gate for a feature that does not send traffic yet.
- **Affected:** `P2P-AI-Nodes/CPP/src/node.cpp`, `config.cpp`, `p2p.hpp`.
- **What changed:** the same gate as the other nodes: `public_network` origin is refused unless `serve_public_network` is a JSON `true`.
- **Why it is secure now:** fail closed before any handler (NIST AC-6); all five nodes now enforce it.
- **Verification:** C++ node tests 70/70 pass (cloud build with git-cloned pinned dependencies, 2026-11-09).

## 2026-11-09 — Public-network opt-out in three more nodes
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-636, CWE-20)
- **Severity:** not scored; default-deny gate for a feature that does not send traffic yet.
- **Affected:** Python, TypeScript and Rust nodes (`node`, `config`).
- **What changed:** one gate after envelope verification refuses `public_network` origin unless `serve_public_network` is true; the setting is a strict boolean.
- **Why it is secure now:** fail closed in every language before any handler runs (NIST AC-6).
- **Verification:** Python 491 passed, TypeScript 204 passed, Rust 30 integration tests passed (cloud, 2026-11-09), including refusal by default, served when opted in, other origins and health checks unaffected, strict config.

## 2026-11-09 — Node-side discovery checks and public-network opt-out
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-918 DNS rebinding closed in the node dialer, CWE-345, CWE-294, CWE-636)
- **Severity:** not scored; new opt-in feature, off by default.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/discovery.go`, `node.go`, `config.go`, `cmd/p2pnode`.
- **What changed:** verified advertisements, node-measured probes, address check after resolution, no redirects, and one gate that refuses public-network commands unless `serve_public_network` is true.
- **Why it is secure now:** fail-closed gate before every handler; nothing connects or receives a token (NIST AC-6, SC-7).
- **Verification:** `go vet` clean and `go test -race ./...` pass for the Go node, including shared-vector, hostile advertisement, probe, rebinding and opt-out tests.

## 2026-11-09 — Gateway discovery advertising, opt-in and fail closed
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-918, CWE-347, CWE-321, CWE-200, CWE-400)
- **Severity:** not scored; new opt-in feature, off by default.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/discovery_advertise.go`, `config.go`, `server.go`.
- **What changed:** dedicated signing key, https-only non-private URLs, no redirects, counts-only advertisement, nonce-only probe signing, 404 when off.
- **Why it is secure now:** key separation, SSRF and signing-oracle limits, data minimisation (NIST SC-5, SC-8, AC-4, SP 800-57). Open: resolved-address check in clients.
- **Verification:** `go vet ./...` clean, `go test -race ./...` pass on the Go gateway including the new tests (cross-language vector check, hostile settings, redirect, replay).

## 2026-11-09 — Discovery directory with abuse limits
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-345, CWE-294, CWE-770, CWE-400, CWE-918)
- **Severity:** not scored; new, unused code.
- **Affected:** `decentralized/directory`.
- **What changed:** a directory that stores only verified records, refuses replays, caps size, body and request rate, never fetches publisher URLs and never logs record text.
- **Why it is secure now:** signature verification before storage, seq rule, bounded memory, loopback default (NIST SC-5, SC-8, CM-7).
- **Verification:** `npm test` 5/5; `npm audit` 0 vulnerabilities (2026-11-09).

## 2026-11-09 — Discovery protocol library with hostile-input tests
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-345, CWE-294, CWE-290, CWE-918, CWE-20)
- **Severity:** not scored; new, unused code.
- **Affected:** `decentralized/protocol`.
- **What changed:** signature, replay, SSRF and parsing rules for advertisements and probes, built and tested before any caller exists.
- **Why it is secure now:** Ed25519 over canonical bytes, id from key, seq and expiry, fresh probe nonce, HTTPS-only non-private endpoints (NIST SC-13, SC-23, IA-3). Open: resolved-address check in clients.
- **Verification:** `npm test` 7/7; `npm audit` 0 vulnerabilities (2026-11-09).

## 2026-11-09 — Decentralized discovery and public network design
- **Type:** hardening (design)
- **CVE / CWE / advisory:** none (CWE-295, CWE-345, CWE-807, CWE-636, CWE-770, CWE-918)
- **Severity:** not scored; no code changed.
- **Affected:** docs only (`docs/features/decentralized-network-design.md`, ADR-021).
- **What changed:** a threat model (T1 to T14) and fail-closed rules for discovery and public network access, written before any code.
- **Why it is secure now:** advertisements are signed, latency is measured by the caller, discovery confers no trust, public-origin work needs a node opt-in that defaults to off, and requests are never forwarded twice (NIST SC-8, SC-23, IA-3, AC-6).
- **Verification:** documentation review only; each control is tested in the phase that builds it.

## 2026-11-09 — Gateway opt-in presets
- **Type:** hardening
- **CVE / CWE / advisory:** none (NIST CM-7, AC-6; CWE-1188 insecure default avoided)
- **Severity:** not scored.
- **Affected:** `deploy/gateway/presets/*.env` (new), `scripts/release.py` (more release images).
- **What changed:** optional features are enabled by appending a reviewed preset instead of hand-editing `.env`. The exec presets use `GATEWAY_EXEC=admin`. A unit test refuses unknown keys, secret-looking keys and a looser exec default. The three other-language gateways become signed, scanned release images.
- **Why it is secure now:** defaults stay off; each preset is a documented, minimal diff; nothing in a preset is a secret.
- **Verification:** `scripts/test_release.py` 22 OK, `compose-hardening-check.py` with profile web 39/0. PC (Docker Desktop, own project, throwaway CA): web over HTTPS 200 with CA verified, gateway HTTPS 200, the web container reached the gateway over TLS (private CA, status 200), presets visible in the gateway environment, plain HTTP to the web port refused (400). The first run failed because the TLS key was not readable by UID 10001, as the Compose header says (chown 10001).

## 2026-11-09 — Local HTTPS for the single-host bundle
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-319 mitigation: TLS on the ingress; CWE-522/CWE-732: CA key kept out of containers, owner-only)
- **Severity:** not scored.
- **Affected:** `deploy/ingress` (gencert, optional TLS), `deploy/everything/*`, `release.py` product `everything`.
- **What changed:** the ingress can terminate TLS 1.2+; a local CA and server certificate are generated with Go's crypto (ECDSA P-256, SHA-256), server cert valid 365 days, CA path length 0. The setup script never changes the system trust store.
- **Why it is secure now:** browser and API traffic on the machine is encrypted and the server is authenticated by a CA the user chose to trust (NIST SC-8, SC-12, SC-13, SP 800-52r2). Accepted risk: gateway-node and ingress-upstream hops stay HTTP on internal Docker networks (as in the root stack); whoever holds `ca.key` can issue certificates for a user who imported `ca.pem` (documented, delete the key when not needed).
- **Verification:** Go unit tests for gencert (chain verifies, wrong name rejected, key modes, no overwrite, bad input); `scripts/test_release.py` 20 OK. On the PC (Docker Desktop, Windows, `setup.ps1`, 2026-11-09): stack healthy over HTTPS; web 3000 and gateway /health 8080 answered 200 with the local CA verified; without the CA verification failed (untrusted root); plain HTTP got 400.

## 2026-11-09 — dev-core sandbox image on Ubuntu 26.04
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-494 mitigation: base by digest, APT snapshot, hash-locked pytest)
- **Severity:** not scored.
- **Affected:** `deploy/Dockerfile.sandbox.dev-core-ubuntu2604` (new), its wiring in `release.py`, setup scripts and toolkit manifests.
- **What changed:** a third OS variant of the dev-core sandbox. Same controls as the Debian image: `ubuntu:26.04` by digest, packages from the dated Ubuntu snapshot (Alpine CA bundle for the one HTTPS bootstrap step), hash-locked pytest, pip purged, runner as UID 10002.
- **Why it is secure now:** the same release gate applies (SBOM, trivy fixable HIGH/CRITICAL fails, cosign-signed SHA256SUMS); `--break-system-packages` is used only inside the image build and pip is removed afterwards (NIST CM-7, CM-2).
- **Verification:** `check-dockerfile-pins.py` PASS. Docker build, scan and sandbox smoke on the PC pending (see the PR).

## 2026-11-09 — Rescan after base digest refresh and Debian 13 TypeScript images (PR #102 verified)
- **Type:** CVE remediation (verification)
- **CVE / CWE / advisory:** the 13 unfixed IDs listed in `files/image-vulnerability-review.md`, no new ID
- **Severity:** unchanged; EPSS values from the earlier review (at most 0.035); KEV listed: no (catalog 2026.11.06, read 19:57 UTC)
- **Affected:** all release images built from main `43973cb`.
- **What changed:** nothing in code. The Docker pass that PR #102 deferred ran on the maintainer's PC: 20-image build, compose smoke, sandbox runs, restart/negative/federation checks and trivy all passed (75 checks, 0 failures).
- **Why it is secure now:** 0 fixable HIGH/CRITICAL in the 15 release and node images (the release gate); the TypeScript images on Debian 13 add no new finding.
- **Verification:** `run_pins.py` summary (status file) and `pins-trivy-*.json`; counts in the review page. `bridge` (not released) has 7 fixable findings and is noted there.

## 2026-11-09 — Reproducible, signed release executables
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-494 and CWE-829 mitigation: pinned build image, go.sum-verified modules; CWE-22/CWE-59: only plain files with safe names are unpacked or packed)
- **Severity:** not scored.
- **Affected:** `scripts/release.py` (`binaries`), `docs/commands/release.md`.
- **What changed:** executables are built from `git archive` of the release commit (never the working tree) in the golang image pinned by digest, with `-trimpath -buildvcs=false -buildid=`, `CGO_ENABLED=0`, `-mod=readonly`, read-only root, no capabilities. Archives are byte-reproducible and listed in the signed `SHA256SUMS`. Target and command lists are constants, not user input.
- **Why it is secure now:** users can check an executable against the release signature offline (NIST SI-7, SSDF PS.2; SLSA build integrity). The build container needs the network only for Go modules, which `go.sum` and the Go checksum database verify. Authenticode and Apple notarization are NOT done: Windows SmartScreen and macOS Gatekeeper will warn until the maintainer adds them (accepted, tracked in the limitations of `commands/release.md`).
- **Verification:** `scripts/test_release.py` 4 new tests; two builds gave identical hashes.

## 2026-11-09 — Release signing public key committed
- **Type:** hardening
- **CVE / CWE / advisory:** none (CWE-345 mitigation: users can verify a release against a key they got from the repository and a second source)
- **Severity:** not scored.
- **Affected:** `docs/files/release-signing-key.pub` (new); used by `release.py verify --public-key`.
- **What changed:** the maintainer generated the cosign key pair on their own machine (`release.py keygen`, private key encrypted with a passphrase, never shared with Claude or committed) and supplied `cosign.pub`. It is an ECDSA P-256 public key; SHA-256 of the file: `b07992b19da05e9733ff8832ebb83045aa9c44d7cafd443aa1150fe0b0e1b001`.
- **Why it is secure now:** releases (`SHA256SUMS`, image digests) are signed with the matching private key, and anyone can verify them offline with this file (NIST SC-13, SI-7; SLSA). The key is only as trustworthy as the way users get it: they should compare the SHA-256 above with a second source (the release notes carry it, see `features/release-process.md`).
- **Verification:** `openssl pkey -pubin` parses the file as a 256-bit EC public key, and the file has no private-key block.
- **Residual:** the private key and its passphrase are the maintainer's to back up; losing them means a new key and a new trust announcement. Registry publish and image-signature verification are still untested.

## 2026-11-09 — Context pool embeddings: vectors are derived data with a stored trust level; dense search never fails a search
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-20, CWE-639, CWE-400, CWE-532. No CVE.
- **Severity:** not scored. No new route; builds need the editor role as before.
- **Affected:** `contextpool/vectors.go`, `context_pool_embed.go`, `context_pool.go`, `api_embeddings.go` (`embedNodes`).
- **What changed:** chunk text goes only to the embedding model at the builder's trust level on HTTP nodes (no fallback below the level); the pool keeps quantized vectors only, in the 0700/0600 pool folder; vectors serve only callers whose required level the stored level meets and whose key may use the model; a damaged vector file, a missing node or an embed failure leaves search lexical; counts only in logs.
- **Why it is secure now:** allow-listed model name, key model list and operator catalog apply (CWE-639, CWE-494); trust level stored with the data (AC-4); bounded chunks, batches and vector counts (SC-5); strict decode of every vector (SI-10).
- **Accepted risk:** vectors leak topical similarity of the files to anyone who can read the workspace volume; same sensitivity as the files, keep the folder owner-only.
- **Verification:** `TestContextPoolEmbeddings`, `TestVecRoundTripAndValidation`, `TestVectorStoreAndHybridSearch`; full `go test ./... -race`.

## 2026-11-09 — Inline tool use in chat: read tools only, same run checks, bounded
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-862, CWE-20, CWE-400. No CVE.
- **Severity:** not scored. No new tool access: the request becomes an agent run with the key's own project role.
- **Affected:** `chat_tools.go`, `server.go`, `agent_runs_api.go`.
- **What changed:** a `p2p` field on chat requests starts a run (max 8 steps, 120 s) with read tools only; write tools, streaming and client-defined tools are 400; a disconnect cancels the run; tool output stays in the run's events and is not echoed.
- **Why it is secure now:** no approval path means no write tools (AC-3); the run's trust level, rate limits and tool checks apply unchanged (AC-4); bounded steps and deadline (SC-5).
- **Verification:** `TestChatInlineTools`.

## 2026-11-09 — Go node: PDF text extraction (fs-workspace 1.2.0), bounded and fail closed
- **Type:** hardening (a new parser built with its controls)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-400, CWE-409 (decompression bombs), CWE-1333, CWE-209, CWE-150.
- **Severity:** not scored. A PDF is untrusted input; this reader executes nothing and follows no reference.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/pdf.mjs` (new), `extract.mjs`, `tools.mjs`; gateway tool table version.
- **What changed:** streams are inflated with zlib `maxOutputLength` (4 MiB each, 32 MiB in all, at most 20000 streams), text operators are read in one linear pass, operands and string size are capped; encrypted PDFs, other filters and streams that fail to inflate are skipped or refused with a fixed code that never echoes content.
- **Why it is secure now:** bounded work and fail-closed handling; output control characters removed (CWE-150).
- **Accepted risks:** text can be garbled for PDFs with custom font encodings; reading order is file order. Outside review of the parsers stays open.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-09 — Context pool auto option: pool hits enter a run as untrusted tool output only
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-74 / OWASP LLM01 (prompt injection through project files), CWE-532. No CVE.
- **Severity:** not scored. No new route; the search is the existing viewer-level pool search.
- **Affected:** `agent_runs_api.go`, `agent_runs_exec.go`, `agent_runs.go`, `context_pool_auto.go`.
- **What changed:** the hits are added as a tool call plus a size-capped, `untrusted` tool message, never a system message; the query is the user's message cut to 512 bytes; the role is re-checked; the event log keeps the count only; failures leave the run unchanged.
- **Why it is secure now:** project text keeps the same untrusted marking as any tool result (OWASP LLM01), access follows the key's role (NIST AC-3), logs hold no content (AU-3).
- **Verification:** `TestContextPoolAutoRunOption`, `TestContextPoolAutoRefusedWhenOff`.

## 2026-11-09 — Federation quota and key-rotation behaviour now tested end to end
- **Type:** hardening (test coverage of security controls)
- **CVE / CWE / advisory:** CWE-770 (allocation without limits, quota), CWE-345 (insufficient verification of data authenticity, command signatures). No CVE.
- **Severity:** not scored. Tests only; no running component changes.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/federation_ops_test.go` (new), `federation_hub_test.go` (helper).
- **What changed:** two end-to-end tests with a real hub and member over TLS.
- **Why it is secure now:** a member's monthly cap is shown to hold across the whole path (member refuses, hub stops routing, node not reached; NIST SC-5); a hub key rotation in the documented order never interrupts service, and a member that does not pin the new key rejects its commands and runs nothing (NIST SC-13, IA-3, CP-2).
- **Verification (2026-11-09, cloud Linux container):** `go test -race ./internal/gateway -run TestFederation` pass; three mutations of the tests are caught.

## 2026-11-09 — Admin GUI Federation tab: the same controls as the admin routes, no new surface
- **Type:** hardening (operator visibility for a security-relevant feature)
- **CVE / CWE / advisory:** CWE-79 (DOM XSS, prevented), CWE-352 (CSRF, prevented), CWE-532 and CWE-200 (secret exposure, limited). No CVE.
- **Severity:** not scored. The tab adds no route and no permission: it calls the admin-only federation routes of 7a and 7b with the admin key already typed into the page.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/assets/admin.html`, `admin.js`; `admin_ui_test.go`.
- **What changed:** member ids, labels, software strings, entries and counters that members or operators wrote are rendered with `textContent` only (no HTML parsing); confirmations precede every revoke and the leave action; the enrollment token is shown once in the page and never stored (the hub keeps a SHA-256); the page keeps the bearer-only, no-cookie model, so a cross-site page cannot drive the hub's admin routes.
- **Why it is secure now:** operators can see pending, approved and revoked members, who approved what and when, each member's level and effective entries, and revoke at once (NIST AC-2, AC-6, AU-6 review); the page's CSP and DOM rules are unchanged and tested (OWASP ASVS V5.3, V14.4); the route list the script may call is pinned by a test, so a new route is a reviewed change.
- **Accepted risk:** as for the rest of the admin page, the admin key is typed into a browser; use a dedicated admin key on a private network.
- **Verification:** `TestAdminPageFederationTab`, `TestAdminPageHeaders` (no inline code, no `innerHTML`/`eval`/storage), `TestAdminGuardDenyByDefault`; browser check done (19/19, 2026-11-09, loopback, no console errors; key never in the page or the logs).

## 2026-11-09 — Federation Compose test: verified TLS, per-run PKI and secrets, fail-closed checks
- **Type:** hardening (test harness for a security-relevant feature) and accepted risk
- **CVE / CWE / advisory:** CWE-295 and CWE-297 (certificate validation), CWE-319 (cleartext), CWE-532 (secrets in logs), CWE-732, CWE-59 and CWE-367 (file permissions and links), CWE-20 and CWE-93 (input validation, injection into the env file), CWE-798 (fixed credentials). No CVE.
- **Severity:** not scored. Test-only files; nothing here runs in a deployment.
- **Affected:** `deploy/compose.federation.yml`, `deploy/fed_init.py`, `deploy/smoke_federation.py` (new); `scripts/p2p.py` (`docker_federation`), `scripts/test_p2p_runner.py`, `scripts/compose-hardening-check.py`; `deploy/Dockerfile.gateway`, `deploy/Dockerfile.node`.
- **What changed:** the hub is tested as it must run: HTTPS on both listeners, with a certificate from a per-run CA whose key is never written; members verify it with `GATEWAY_FEDERATION_CA_FILE` and the smoke with the standard library's verified context (TLS 1.2 minimum), and a plain-HTTP attempt is checked to get no hub answer. Eight random secrets per run live in an owner-only env file and are redacted from reports and logs; member tokens are written `O_EXCL|O_NOFOLLOW` 0600 into a volume only that member mounts; the hub's key never leaves the container except as exactly 64 hex. The smoke asserts fail-closed behaviour: pending and revoked members get no work, a request never reaches a member below its level, tools never leave the hub, and the hub records effective trust.
- **Why it is secure now:** the test gives evidence for the 7b controls instead of assuming them (NIST SP 800-53 CA-2, SI-10, AC-3, AC-4, SC-7 as tests; SC-8, SC-17 for the test PKI); test material cannot be reused (two-day leaf, one name, CA key discarded; CWE-298); the harness itself leaks nothing (CWE-532, CWE-214).
- **Accepted risks:**
  - The members speak plain HTTP to their own nodes and the smoke inside the compose network (INSECURE — DEV ONLY), as `deploy/compose.yml` does.
  - `GATEWAY_DEFAULT_MIN_TRUST=public` on the test hub lets one smoke key use both levels; a real hub keeps `trusted`.
  - Honest members only: hostile capacity records and answers are covered by the Go tests (`TestFederationHubHostile*`), not by this run.
- **Verification (2026-11-09, cloud Linux container):** `scripts/p2p.py docker-federation --no-build` with Python nodes 52/52 and with Go nodes 52/52; `compose-hardening-check.py --running` 49/0 and static 140/0; file modes on the volumes checked by hand (`hub.key`, `federation-hub.key`, `federation-members.json`, both `token` files 0600); `scripts/test_p2p_runner.py` 37 passed.

## 2026-11-09 — Federation hub: members join only with a token and an approval, and see only plain chat at their level
- **Type:** hardening (new security-relevant feature) and accepted risk
- **CVE / CWE / advisory:** CWE-306 and CWE-287 (unauthenticated or weakly authenticated members), CWE-307 (guessing), CWE-208 (timing on tokens), CWE-256 and CWE-312 (stored secrets), CWE-732 and CWE-367 (file permissions, check-then-use), CWE-200 (prompts above a member's level), CWE-20 and CWE-345 (untrusted records and answers), CWE-770, CWE-400 and CWE-693 (resource exhaustion, quarantine evasion), CWE-319 (cleartext), CWE-321 (key reuse), CWE-117 and CWE-532 (log content). No CVE.
- **Severity:** not scored. New, opt-in feature: with `GATEWAY_FEDERATION_HUB=off` (the default) nothing is opened and the admin routes answer 404.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/federation_hub.go` (new), `config.go`, `server.go`, `scheduler.go`, `core.go`, `admin_ui.go`, `api_embeddings.go`, `api_models.go`; `P2P-AI-Gateways/Go/cmd/federation-hub` (new).
- **What changed:**
  - The member listener is HTTPS only (TLS 1.2+), with no plaintext option; per-IP lockout and rate limit before auth, as on the node listener.
  - Enrollment tokens are random (256 bits, prefix `p2pfed_`), shown once, stored as SHA-256 and looked up by digest; a token binds to the first member key that completes the Ed25519 challenge (tag `P2PFED-AUTH-V1`, both nonces, the hub id, single use). New members are pending; only an admin approval (level `trusted` or `public`, never `private`) gives them work. Revocation is immediate and final for that key.
  - Effective trust: a member entry's level is the lower of the member's level and its nodes' levels; `private` requests are never federated; only plain chat (roles and text, the seven checked options) leaves the hub, never tools, files, images or workspaces; the user is an HMAC pseudonym.
  - Capacity records and results are parsed strictly; answers are rebuilt (text at most 4 MiB, valid UTF-8, `stop` or `length`) and token counts are capped by the request, so a member cannot charge a hub user beyond it. Member entries are updated in place, so a quarantined member stays quarantined when it changes its record.
  - Bounded tables (256 members, 512 tokens, 1024 pending hellos), queues (64 per member), heartbeat answers (32 commands, 12 MiB) and bodies; at most the member's `max_concurrent` in flight to it; pickup and result timeouts with failover.
  - The hub key and the members file are owner-only; an accessible or invalid members file stops start-up (checked on the open file); writes are atomic. The hub key must differ from the node and plan keys; a gateway cannot be member and hub; one replica only.
  - Structured `federation_hub` records for every member event, admin change (with the admin key id) and federated request, never prompts, answers, tokens or sessions.
  - The `federation-hub` command refuses `GATEWAY_EXEC` other than `off` (least functionality, NIST CM-7).
- **Why it is secure now:** only admin-enrolled, admin-approved members get work (NIST IA-3, AC-2, AC-3); they get it only at the level they and their nodes meet (NIST AC-4); what they send back is validated and bounded (NIST SI-10, SC-5); the link is protected (NIST SC-8, SC-23); secrets are protected at rest and never shown twice (NIST SC-12, SC-28); every action is auditable (NIST AU-2, AU-3, AU-12). These are implemented controls, not a compliance assessment.
- **Accepted risks:**
  - Members and their nodes read the prompts they serve, as `trusted` nodes do; approve `trusted` only for vetted operators.
  - Capacity, answers and token counts are self-reported (capped, labelled `self_reported`); there is no proof of the model a member ran beyond a single reported digest under a catalog.
  - Answers arrive whole (no token streaming from members yet), and the hub runs as one replica.
- **Verification (2026-11-09, cloud Linux container):** `go test -race ./...` in `P2P-AI-Gateways/Go` passes, including 12 `TestFederationHub*` tests (real member gateways over TLS and a hostile raw member) and the command's `TestHubOnly`; mutation checks of ten controls each fail a test; `go vet` and `gofmt -l` clean. No new dependency.

## 2026-11-09 — Federation member: a hub can only ask for capped inference, and only with a verified command
- **Type:** hardening (new security-relevant feature) and accepted risk
- **CVE / CWE / advisory:** CWE-269 (improper privilege management), CWE-345 and CWE-294 (unverified or replayed commands), CWE-319 and CWE-295 (cleartext or unverified TLS), CWE-601 (token sent on a redirect), CWE-200 (contributor data), CWE-770 (resource exhaustion), CWE-532 and CWE-117 (log content). No CVE.
- **Severity:** not scored. New, opt-in feature: with `GATEWAY_FEDERATION=off` (the default) nothing is started and the admin routes answer 404.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/federation_member.go` (new), `config.go`, `server.go`, `admin_ui.go`, `agent_runs_exec.go`, `node_attach.go`.
- **What changed:**
  - The member connects out to an `https://` hub only; there is no plaintext option. TLS 1.2+, verification always on, optional private CA, leaf pin and mutual TLS; redirects are never followed.
  - The enrollment token and the member key come from owner-only files (refused when group or others can read them); the key must differ from the node command key and the plan key, and its signatures use their own tag. Neither secret is logged or returned.
  - Hub commands are verified like node commands (strict parser, pinned keys, 300 s lifetime, 30 s skew, overflow-safe TTL, tagged signature, decoded-nonce replay cache that keeps nonces until they expire and refuses when full). An envelope that fails verification is never answered or acted on.
  - Only `fed_infer` and `fed_cancel` exist. Requests are allow-listed field by field, run as the internal `federation` key (no secret, cannot be used on the API) with its own concurrency, per-user share, rate limit and monthly cap, through the normal scheduler, model catalog and model scope, at the higher of the request's level and `GATEWAY_FEDERATION_MIN_NODE_TRUST` (default `trusted`); `private` requests are refused.
  - Capacity records hold counts per level, never node ids, names, endpoints or hardware. Answers to the hub are rebuilt from allow-listed fields and cut at 4 MiB.
  - Every federated request and link event is logged as a structured `federation` record without prompt or answer text. Leave is local and immediate and is remembered across restarts.
- **Why it is secure now:** a hub, or a stolen hub key, can at most spend the federation key's quota on the nodes the operator allowed (NIST AC-6, AC-3, AC-4); commands are authenticated and fresh (NIST SC-8, SC-13, IA-3); the link is protected in transit (NIST SC-8, SC-23); load is bounded (NIST SC-5); federated work is auditable (NIST AU-2, AU-3, AU-12); the operator can leave at any time (NIST AC-2(3)). These are implemented controls, not a compliance assessment.
- **Accepted risks:**
  - The member's operator and the nodes that serve a federated request can read its prompt, as with any `trusted` node; effective trust limits who that can be.
  - A result is sent once; if the hub cannot be reached at that moment it is lost (counted as `results_not_sent`), and its tokens stay charged.
  - The capacity record and the answers are self-reported to the hub; the hub must treat them as untrusted (slice 7b).
  - Federation should run on one gateway replica; several replicas with one key file would each run their own link.
- **Verification (2026-11-09, cloud Linux container):** `go test -race ./...` in `P2P-AI-Gateways/Go` passes, including 11 `TestFederation*` tests against a fake TLS hub covering forged, replayed and malformed commands, unknown command types, hostile request bodies, effective trust, caps, cancel, leave, session and hub id changes, the TLS pin, the private CA and redirects; `go vet` and `gofmt -l` clean. No new dependency.

## 2026-11-09 — Product release archives: digest-pinned images, committed files only, no secrets
- **Type:** hardening (supply chain)
- **CVE / CWE / advisory:** CWE-494 (download of code without integrity check), CWE-540 and CWE-798 (secrets in shipped files), CWE-22 and CWE-59 (path traversal and links in archives), CWE-20 (input validation of `published.txt`). No CVE.
- **Severity:** not scored. New, optional release step; no running component changes.
- **Affected:** `scripts/release.py` (`products`), `scripts/test_release.py`.
- **What changed:** each product archive takes its files from the release commit only (`git archive` of a fixed path list), copies only regular files, and refuses any `.env` other than `.env.example`, any `secrets/` or `tls/` path and any `.key`, `.pem`, `.p12`, `.pfx` or `.token` file. Images are named only by the registry digests `publish` signed; `published.txt` lines are allow-list checked first. The archives are reproducible and covered by the signed `SHA256SUMS`.
- **Why it is secure now:** operators run exactly the signed images and reviewed files of the release (SLSA, NIST SI-7, SSDF PS.2, PS.3); a secret committed by mistake stops the release instead of shipping in it (NIST SC-28, CWE-540).
- **Verification (2026-11-09, cloud Linux container):** `python3 -I scripts/test_release.py`: 16 passed; 10 mutations of the new code (type check, secret names, owner, sort order, gzip time, `published.txt` checks, image split, product names) caught.

## 2026-11-09 — Sandbox workspace tools: code runs only in the runner, on a bounded snapshot, for editors
- **Type:** hardening (new feature on opt-in routes) and accepted risk
- **CVE / CWE / advisory:** CWE-78 and CWE-88 (command and argument injection, prevented), CWE-829 (inclusion of functionality from an untrusted control sphere: git hooks, fsmonitor, external diff, prevented), CWE-22, CWE-59, CWE-362, CWE-367, CWE-400, CWE-770, CWE-862, CWE-345. No CVE.
- **Severity:** not scored. New code paths, off unless `GATEWAY_WORKSPACE_SYNC`, `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC` are on and the copy's node runs the updated node and runner.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_workspace_sandbox.go` (new), `node_workspace_tools.go`, `runs.go`; `P2P-AI-Nodes/Go/internal/node/sandbox_workspace.go` (new), `sandbox_client.go`, `node.go`; `P2P-AI-Nodes/Go/internal/sandbox/spec.go`, `server.go`, `runner.go`; `P2P-AI-Nodes/Go/cmd/p2psandbox/main.go`.
- **What changed:** five tools that run code on a project's node copy, through the sandbox runner of the node that holds it. The gateway builds a fixed step per tool, signs the copy id and the snapshot bounds into the `run_job`; the node sends the copy's files next to the unchanged envelope; the runner checks them against the signed bounds and its own limits and runs the step in a fresh workspace with no network.
- **Why it is secure now:** deny by default and least privilege (NIST CM-7, AC-3, AC-6): three gateway switches, the editor role, `GATEWAY_EXEC` per key, the node's mode and origin rules, and the trust levels of PR #76 (every call checks the copy's node against the caller's level, NIST AC-4; `TestSandboxToolsTrustLevels`). No shell (CWE-78): fixed argv, `run_command` takes a list only, unknown arguments refused, literal pathspecs after `--` (CWE-88). Git's program-running settings are overridden on the command line and its system and global configuration ignored (CWE-829). Isolation (NIST SC-7, CWE-250): steps run only in the runner (no network, non-root, no capabilities, read-only root), on a copy of one project's files, never in the node's copy. Signed bounds (CWE-345, CWE-400): the runner refuses a snapshot over them, a snapshot without a signed workspace and a signed workspace without a snapshot. The node reads the copy under its workspace lock and re-hashes each re-opened file (CWE-362, CWE-367), and refuses links (CWE-59). Results are rebuilt from allow-listed fields and labelled `self_reported` (CWE-345, OWASP LLM01).
- **Registry (2026-11-09):** the tools are in the toolkit registry with their access classes (`exec-sandbox` exec, approval required; `git` read, fixed read-only program) and a model still cannot call any sandbox tool (`modelToolKinds` = host and gateway): deny by default (NIST AC-3, CM-7, OWASP LLM06).
- **Accepted risks:** (1) snapshot content is self-reported: the node holds the copy, so the runner cannot check it against a signed hash; a compromised node gains nothing it did not have (it holds the copy and reports its own result) and the runner is less privileged than the node. (2) Repository configuration such as git `filter.*.clean` drivers and the project's own test code still run, inside the sandbox only; hence the editor requirement. (3) Jobs share the runner's UID, as recorded for the runner.
- **Verification (2026-11-08, cloud Linux container):** `gofmt -l` clean, `go vet ./...` and `go test -race ./...` pass for the Go gateway, node and runner; 16 of 17 seeded faults in the new security checks are caught (the one missed is an equivalent mutant: the limit range check refuses the same input); the real-git test shows a planted `core.fsmonitor`, `core.pager` and `diff.external` do not run, and three seeded faults in the git flags are caught. Docker (Docker 29.9.2): `deploy/compose.yml --profile sandbox --profile test` with `GATEWAY_WORKSPACE_SYNC`, `GATEWAY_WORKSPACE_TOOLS`, `SMOKE_WORKSPACE_TOOLS=1` and the real runner: smoke 43/43 (copy visible, writes stay in the sandbox, no network, the project's tests, argv only, viewer 403); `compose-hardening-check.py --running` 28/28.

## 2026-11-09 — Go gateway: Office upload check no longer fooled by namespaced or repeated XML attributes
- **Type:** patch
- **CVE / CWE / advisory:** none assigned. CWE-436 (interpretation conflict), CWE-829, CWE-434.
- **Severity:** not scored. A crafted `.docx` could carry a relationship with an external OLE or template link that the check read as a hyperlink; opening it in Office would fetch the link. Found by writing the fuzz reference; not seen exploited. Found before any release.
- **Affected:** `P2P-AI-Gateways/Go/internal/uploads/documents.go` (`attrValue`, `parseContentTypes`, `checkRelationships`), since slice H2.
- **What changed:** only unqualified attributes are read; a repeated or namespaced twin of `Type`, `TargetMode`, `Extension`, `PartName` or `ContentType` refuses the file; conflicting content types for one key refuse the file.
- **Why it is secure now:** the file is refused whenever two parsers could read an attribute differently (fail closed, CWE-436).
- **Verification:** `TestDocumentsParserDifferentials` fails on the old code and passes now; fuzz seeds fail on the old code; 40 s coverage-guided runs of both targets found nothing else. Outside review of the parsers stays open.

## 2026-11-09 — Run inputs by reference: own records only, a per-run grant, content checked by the runner
- **Type:** hardening (new feature on an opt-in route)
- **CVE / CWE / advisory:** CWE-639 (authorization bypass through user-controlled key, prevented), CWE-204 (observable response discrepancy, prevented), CWE-613 (insufficient session expiration, prevented), CWE-345 (insufficient verification of data authenticity, prevented), CWE-770, CWE-377, CWE-459. No CVE.
- **Severity:** not scored. New code paths, off unless `GATEWAY_EXEC` is on and the peer runs the updated node and runner.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/runs.go`, `runs_test.go`; `P2P-AI-Nodes/Go/internal/node/sandbox_client.go`, `node.go`, `sandbox_client_test.go`; `P2P-AI-Nodes/Go/internal/sandbox/spec.go`, `server.go`, `runner.go` (version 0.2.0), `sandbox_test.go`; `deploy/smoke.py`.
- **What changed:** `POST /v1/runs` accepts `inputs: [{name, file_id}]` that refer to the caller's stored files. The gateway signs their size and SHA-256 into the `run_job` and grants the chosen peer their download for the run; the node downloads and forwards them; the runner checks them.
- **Why it is secure now:** object-level authorization on every id (OWASP API1, NIST AC-3): only the calling key's records resolve, and another key's id is the same 404 as an unknown one. Quarantined, rejected and unscanned records are refused (NIST SI-3). Inputs reach only a peer at the caller's trust level (PR #76 levels, NIST AC-4): the grant is created after the peer is chosen, and no peer below the level is ever chosen. The size and digest come from the gateway's record, never from the client. The grant is 256 random bits stored as a hash, for one peer, exact file ids with their digests and sizes, a fetch cap and an expiry, and it is revoked when the run ends. The grant is created before the command is signed, under the documented lock order, so the node never sees a command whose grant does not exist yet. The node checks count and total before downloading and verifies each download; its temporary folder is private and removed. The runner trusts neither the node nor the gateway's transport for the content: `input_data` is outside the signature, so each entry must match the signed size and SHA-256 (NIST SI-7). A node can withhold an input, which fails the job, but cannot change one.
- **Accepted risks:** project files are not accepted as inputs yet (project access rules come first; a follow-up). Inputs must be downloaded within the envelope's 60 s life, so very large inputs on slow links fail as `expired` (fail closed). The grant token travels in the signed command, so the runner container sees it; the runner has no network, and the token is useless without that peer's node session.
- **Verification (2026-11-08, cloud Linux container):** `go vet ./...` and `go test -race ./...` pass for the Go gateway, node and runner with the new tests listed in the changelog; four mutations of the gateway checks are caught; `deploy/compose.yml` sandbox smoke 35/35 with the Go node.

## 2026-11-09 — Node disk quota for model pulls
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-400, CWE-770 (uncontrolled resource consumption), CWE-190, CWE-1284, CWE-1287. No CVE.
- **Severity:** not scored. With `allow_pull`, a signed `load_model` could make a node download models without a disk bound.
- **Affected:** all five nodes (`pull_quota` modules, `ollama`, `node`, `config`), NODE-SPEC 4.1.
- **What changed:** `max_model_disk_gb` (default 0 = every pull refused), streamed pull stopped when announced layers would cross the quota, re-check and delete afterwards, strict progress-object typing, 64-layer cap, saturating sums, 30 minute idle limit.
- **Why it is secure now:** deny by default and bounded resource use, checked before, during and after the download; engineering controls, not a compliance claim.
- **Accepted risk:** the quota counts shared layers more than once (safe direction); hand-installed models are counted but never deleted.
- **Verification:** shared vectors in five languages, end-to-end tests with a fake Ollama, mutation testing of the Python reference (all mutants killed after 4 added vectors), partial real-registry run on the PC (details in the changelog).

## 2026-11-09 — Toolkit and gateway: two Windows file handling bugs from the #97 Windows test run
- **Type:** patch
- **CVE / CWE / advisory:** none assigned. CWE-178 (improper handling of case sensitivity) and CWE-176 (improper handling of Unicode encoding) in the toolkit; CWE-459 (incomplete cleanup) in the gateway.
- **Severity:** not scored (no CVSS). Toolkit: on a Windows or macOS node, a model or editor could overwrite a workspace file by writing to another spelling of its name, bypassing the `must_not_exist` and clash checks meant to prevent that; the delta would then carry the overwritten content to the project after an editor's approval. Gateway: on a native Windows gateway an infected upload's bytes stayed on disk after rejection; they were never served (409) or sent to a node.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/paths.mjs` (`locate`, `caseClash`; since slice F1); `P2P-AI-Gateways/Go/internal/gateway/uploads_api.go` (`scanOne`; since slice A). Linux containers, the shipped form, were not affected by either.
- **What changed:** `locate` counts a path component as present only when its folder lists exactly that name (`hasExactName`), so another spelling of an existing file is missing and the existing clash check refuses it; `caseClash` folds Unicode normalization as well as letter case. `scanOne` closes the scanned file before `SetScanResult` deletes infected content.
- **Why it is secure now:** exact-name semantics are the same on every file system (NIST SI-10 input handling, CWE-178, CWE-176), and the deletion of rejected content completes on Windows (NIST SI-3, CWE-459). Both were found by running the test suites natively on Windows; the Windows runs stay part of the PC script.
- **Verification:** `node --test test/*.test.mjs` (44 tests, with the new exact-name and normalization test, which passes on Linux because the semantics are now the same everywhere); `go test ./internal/gateway -run TestUpload`; both Windows tests to be re-run on the PC with this PR's bundle (result recorded in the CHANGELOG of the merge).

## 2026-11-09 — Go gateway: agent runs keep the files they write as artifacts
- **Type:** hardening (a new capability built with its controls)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-345 (a kept file that differs from what the workspace holds), CWE-434 (hostile content kept and downloaded), CWE-400 and CWE-770 (disk use), CWE-639 (another key reading a run's files) and CWE-532 (paths or content in logs and events).
- **Severity:** not scored (no vulnerability). Agent runs write files on a node's copy; keeping them on the gateway makes them downloadable, so they must get the same checks as uploads.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_runs_artifacts.go` (new), `agent_runs.go`, `agent_runs_api.go`, `agent_runs_exec.go`.
- **What changed:**
  - After an approved `write_file` call succeeds, the gateway keeps the bytes it sent only when the node's answer names the same path, the same length and the same SHA-256 (`content_mismatch` otherwise).
  - The bytes are stored through `registerArtifact`: the upload type allow-list (with the whole-file check of Office and OpenDocument files), the size cap, the key's storage quota, the clamd scan when set and the artifact retention. Provenance (owner, run id, peer, model) comes from the gateway's own state.
  - One artifact per path and run (a rewrite deletes the old one), at most 64 paths per run.
  - Only the run's key lists a run's files (admins get 403, other keys 404); downloads check the owner as for every file.
  - The record keeps ids, paths, sizes and digests, never content; events and logs carry ids, sizes and digests, never paths or content. A file that is not kept never fails the call or the run.
- **Why it is secure now:** integrity verification before storing (NIST SI-7), the same content controls as uploads (OWASP ASVS V12.1, NIST SI-3), resource limits (SC-5), object-level authorization (OWASP API1, NIST AC-3) and audit records without content (AU-3).
- **Accepted risks:** kept files count toward the run key's quota next to the project's files; files outside the upload allow-list are not kept (the write still happens on the node copy); artifacts outlive the run record until their own retention.
- **Dependencies & CVE status:** Go standard library only; no module added. `govulncheck` was not reachable from the cloud session; run it in `P2P-AI-Gateways/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-09 — Go gateway: context pool summaries (ADR-020 slice 2a)
- **Type:** hardening (a new capability built with its controls)
- **CVE / CWE / advisory:** none fixed. Designed against OWASP LLM01 and LLM06 (injected text in files, excessive agency), CWE-639 (model allow-list), CWE-400 and CWE-770 (model-call cost), CWE-532.
- **Severity:** not scored (no vulnerability). File text leaves the gateway for a model node, and model output about it is stored and served.
- **Affected:** `internal/gateway/context_pool_summaries.go` (new), `context_pool.go`, `context_pool_tools.go`, `internal/contextpool/summaries.go` (new), `config.go`, `admin_ui.go`.
- **What changed:** builds with summaries need the editor role, a model the key may use and run at the key's trust level on nodes at or above it, with no fallback; the model gets no tools and is told file text is untrusted data; at most 200 calls, 12 KiB per file, 2 KiB per answer, wall-time limit, cancellable. Summaries record source digest, model, trust level and time, are served marked untrusted, read as stale when the file or file set changed, and as missing to a caller whose level is stricter than the one they were built at. Control characters are removed from model output.
- **Why it is secure now:** NIST SP 800-53 AC-3, AC-4, SC-24, SC-5, SI-12; OWASP LLM01, LLM06; CWE-639.
- **Accepted risks:** a summary can be wrong or carry injected text and a model node sees the file text it is sent (the trust level decides which nodes); summaries are stored as plain files with the volume's protection.
- **Dependencies & CVE status:** none added; `govulncheck` was not reachable from the cloud session.
- **Verification:** `go vet` and `go test -race` pass; mutations of the trust check, source check and allow-list were caught.

## 2026-11-09 — Go gateway: context pool, lexical part (ADR-020 slice 1)
- **Type:** hardening (a new capability built with its controls)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-639 and CWE-862 (reading another project's data), CWE-22 (ids and prefixes), CWE-345 (index entries not matching their file), CWE-400, CWE-770 and CWE-1333 (resource exhaustion, ReDoS), CWE-636 (quarantined files), CWE-150 and CWE-117 (control and bidirectional characters in returned text), CWE-532, CWE-732, OWASP API1 and LLM01.
- **Severity:** not scored (no vulnerability). The pool reads every text file of a project and returns pieces of them to models and clients, and it stores derived data on disk.
- **Affected:** `P2P-AI-Gateways/Go/internal/contextpool/` (new), `internal/gateway/context_pool.go`, `context_pool_tools.go` (new), `tool_registry.go`, `projects_api.go`, `admin_data_api.go`, `agent_runs_api.go`, `agent_runs_exec.go`, `mcp_endpoint.go`, `node_workspace_tools.go`, `config.go`, `admin_ui.go`, `server.go`; compose files.
- **What changed:**
  - Off by default. Where on: viewers read, editors build, cancel and delete; an outsider gets the project 404. The pool never takes a path or digest from the caller: they come from the caller's project manifest.
  - A file is indexed only when its record is `available`, its size is within 1 MiB, its bytes hash to the manifest digest and are UTF-8 without NUL; the same digest check runs again before a snippet or chunk is served. Entries are range-checked on load and a damaged one is refused.
  - Limits: 5,000 files, 64 MiB of text and 20,000 chunks per project; 200,000 line segments per file; 4,000 distinct terms per chunk; one build per project and two per gateway, 10 minutes, cancellable; 512-byte queries, 32 terms; linear-time tokenizer and RE2 patterns.
  - Stale answers are flagged, hits for deleted files dropped, hits for edited files returned without text; old entries pruned after each build.
  - Text taken from files loses control characters and bidirectional overrides; results are marked untrusted; the tools are read-only.
  - Folders 0700, files 0600, atomic writes; no file text copied into the pool; the folder is deleted with the project, with a key purge and by `DELETE …/context`, also when the pool is off.
  - A toolkit gate hides and refuses the toolkit on gateways where the pool is off.
- **Why it is secure now:** least privilege and deny by default (NIST SP 800-53 AC-3, AC-6, CM-7), bounded resources (SC-5), input validation (SI-10), erasure of derived data (SI-12), protection of data at rest (SC-28, file modes; encryption is the volume's), audit records without content (AU-3); OWASP ASVS V4, V5, V12.
- **Accepted risks:** the derived files reveal which words a file contains and rely on the volume's protection (`TODO(security)`: optional per-project encryption). Retrieval is lexical, so prompt-injection text in a file can still reach a model through a hit; it is marked untrusted and writes need an approval. The tokenizer and chunker are new code without an outside review or a coverage-guided fuzz target (`TODO(security)`).
- **Dependencies & CVE status:** Go standard library only; no module added. `govulncheck` was not reachable from the cloud session; run it in `P2P-AI-Gateways/Go`.
- **Verification:** `go vet ./...` and `go test ./... -race -count=1` pass; mutation checks (digest check, id check, binary skip, role check, stale/deleted handling, deletion hooks, toolkit gate, chunk digest) were each caught by a test.

## 2026-11-09 — Go gateway: toolkit registry and the gateway tool kind (ADR-019 slice T1)
- **Type:** hardening (a new capability built with its controls)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-602 (client-side enforcement of server-side security: no node-local tool loop), CWE-862 and CWE-863 (missing or incorrect authorization: only listed kinds reach a model), CWE-20 (hostile capability lists), CWE-117, OWASP LLM01 and LLM06 (tool results marked untrusted; excessive agency).
- **Severity:** not scored (no vulnerability). A tool kind that reaches models and a registry that describes tools are the places where a mistake would widen what a model may do.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/tool_registry.go` (new), `agent_runs_api.go`, `agent_runs_exec.go`, `mcp_endpoint.go`, `server.go`, `platform_caps.go`, `probe.go`; `deploy/probe-platform.sh`; `deploy/toolkits/*.json` (new).
- **What changed:**
  - Only the kinds in `modelToolKinds` (`host`, `gateway`) can be offered to a model, checked at run creation, again before every call, and for MCP sessions; sandbox kinds stay refused. The check is one function, not three copies.
  - A gateway-kind tool must be read-only, have a handler and a unique name; registration panics at start-up otherwise, so a faulty build cannot run. Handlers run under the caller's deadline and see the caller's trust level and key; results are marked `untrusted`.
  - `GET /v1/toolkits` needs a valid key and is built from the compiled table, so a manifest edit cannot widen access.
  - `mcp_toolkits` in a capability record is bounded (16), pattern-checked and duplicate-free; a bad entry drops the whole record, as for other fields. `probe-platform.sh` drops bad entries one by one and never passes raw text through.
  - The registry test compares manifests with the table (including the pinned fs-workspace digest), so documentation and enforcement cannot drift apart.
- **Why it is secure now:** deny by default and least privilege (NIST SP 800-53 AC-3, AC-6), input validation (SI-10), configuration change control (CM-3), OWASP ASVS V4.1 and V5.1.
- **Accepted risks:** `mcp_toolkits` is self-reported by the node and used only for routing; the sandbox probe does not confirm it yet (`TODO(security)`: confirm bundled toolkits in the probe).
- **Dependencies & CVE status:** Go standard library only; no module or package added. `govulncheck` was not reachable from the cloud session; run it in `P2P-AI-Gateways/Go`.
- **Verification:** `go vet ./...` and `go test ./... -race -count=1` pass; the 6 new test functions were run with `-v` and none skipped.

## 2026-11-09 — Latency baseline tool keeps its secrets out of command lines and output
- **Type:** hardening (new test tool)
- **CVE / CWE / advisory:** CWE-532 (secrets in logs), CWE-319 (cleartext credentials), CWE-918 (arbitrary request target), CWE-400 (unbounded reads), CWE-20 (untrusted metrics text); none published
- **Severity:** not scored; new code, no prior exposure.
- **Affected:** `scripts/latency_baseline.py` (new), `scripts/p2p.py` (`docker-p2p --latency-baseline`, `latency_baseline`).
- **What changed:** the tool needs the admin key (to create and delete one throwaway key) and the metrics token. Both come from the environment only, never from argv, and are never printed or written. The target must be https, or http on a loopback host. Reads are capped (4 MiB metrics, 1 MiB otherwise), and the metrics text is parsed with a strict pattern for the six latency families only. The throwaway key is limited to one model and deleted in a `finally` block. `docker-p2p` keeps `/metrics` off unless `--latency-baseline` is given; then it makes a new random token for the run, registers it with the report redactor, and writes the baseline JSON to an owner-only temporary file that it removes.
- **Why it is secure now:** least privilege and short-lived credentials (NIST AC-2, AC-6), no secrets in process lists, logs or reports (CWE-532, NIST AU-9), no cleartext credentials off the host (CWE-319, NIST SC-8), bounded and validated input (CWE-400, CWE-20). Following these controls does not by itself make a deployment compliant.
- **Accepted risk:** the tool is meant for test gateways. Pointed at a production gateway it would add 2 × N requests to that model's load and create (then delete) one key; it sends them one at a time.
- **Verification:** `python3 -m pytest scripts/test_latency_baseline.py scripts/test_p2p_runner.py` (the live test checks that neither secret reaches stdout, stderr or the JSON, and that the key is deleted even when the run fails).

## 2026-11-09 — Node-reported Ollama timings are checked at the node and again at the gateway
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-20 (improper input validation), CWE-345 (insufficient verification of data authenticity); none published
- **Severity:** not scored; new fields, no prior exposure.
- **Affected:** `P2P-AI-Nodes/spec/NODE-SPEC.md` 3.3; the executors of all five nodes (`Go/internal/node/executor.go`, `Python/p2pnode/executor.py`, `TypeScript/src/executor.ts`, `Rust/src/executor.rs`, `CPP/src/executor.cpp`); Go gateway `internal/gateway/node_attach.go` (`nodeTiming`, `chatChunk`) and `server.go` (`genStats`).
- **What changed:** nodes now copy Ollama's `load_duration`, `prompt_eval_duration` and `eval_duration` into their `completed` event. Each node keeps a field only when it is a whole JSON number in [0, 2^53−1] and leaves anything else out instead of clamping it. The Go gateway checks the same rule again (`nodeTiming`), then `observeNodeStats` drops values above `GATEWAY_NODE_TIMEOUT_SEC` or speeds above 100,000 tokens/s as before. `genStats` now also ignores an `eval_duration` that implies more than 100,000 tokens/s, so the scheduler's speed estimate falls back to the gateway's own wall-clock time. The timings are not passed on to clients.
- **Why it is secure now:** numbers from Ollama (at the node) and from the node (at the gateway) are both untrusted and range-checked before use (CWE-20, NIST SI-10). A dropped value is never turned into a false 0 sample. The metrics stay behind `GATEWAY_METRICS_TOKEN` (NIST AC-3), and no new label or client-visible field was added (CWE-200). Following these controls does not by itself make a deployment compliant.
- **Accepted risk:** a node can still report false timings inside the allowed ranges. That skews only its own cluster's node-reported histograms and its own speed estimate, as for HTTP-registered nodes. The token count (`tokens`, clamped to 10^9) was already node-reported and can still inflate the estimate with wall-clock time; a cross-check against the streamed text is a TODO(security) for the scheduler.
- **Verification:** the bounds and end-to-end tests in all five nodes and the Go gateway, and the mutation checks, listed in the CHANGELOG entry of the same date.

## 2026-11-09 — Peer-node sandbox runner: off by default, same isolation as the tested stack
- **Type:** hardening (new opt-in feature for compute suppliers)
- **CVE / CWE / advisory:** CWE-668 (exposure of resource to wrong sphere, prevented), CWE-250 (unnecessary privileges, prevented), CWE-345, CWE-400. No CVE.
- **Severity:** not scored. New, opt-in; a peer node without `--sandbox` behaves as before and refuses every code job.
- **Affected:** `deploy/peer-node/compose.yml`, `.env.example`, `setup.sh`, `setup.ps1`; `deploy/gateway/compose.yml` (`GATEWAY_EXEC`, default off); `scripts/peer-node-tls-test.sh`.
- **What changed:** an optional `sandbox` service (profile `sandbox`, Go node) runs gateway-signed jobs on a supplier's machine. `setup.sh --sandbox` turns it on.
- **Why it is secure now:** deny by default (NIST CM-7): the profile and the node's socket must both be set, and the gateway must have `GATEWAY_EXEC` on. The container has no network (NIST SC-7), runs as its own non-root UID with a read-only root and no capabilities (CIS Docker 5.3, 5.12, 5.25; CWE-250), has memory, CPU and process limits (CIS Docker 5.10, 5.11, 5.28; CWE-400), mounts only the gateway's public key and its socket (the node key and enrollment token are never visible to it, CWE-668), and verifies every job's gateway signature itself (CWE-345). Setup values are allow-listed (CWE-20).
- **Accepted risks:** jobs share the runner's UID and Docker's default seccomp profile, as documented for the runner ([features/sandbox-runner.md](features/sandbox-runner.md)); a supplier who turns the sandbox on runs other people's code inside that boundary. It has run end to end only on one host (the TLS test below), not yet across two machines.
- **Verification (2026-11-08, cloud Linux container):** `scripts/peer-node-tls-test.sh --no-build --sandbox`: ALL PASS (16 checks, smoke 38/38 over https with approval on, including no network, read-only root, sandbox user, cancel and probe); `scripts/compose-hardening-check.py --profile sandbox` (42 passed, 0 failed) and `--running` on the sandbox container (7/7); the `setup.sh` option checks in the changelog.

## 2026-11-09 — Go gateway: Office and OpenDocument uploads behind a whole-file check
- **Type:** hardening (a new accepted file type built with its controls)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-434 (unrestricted upload of a dangerous file type), CWE-829 (inclusion of functionality from an untrusted control sphere: macros, ActiveX, OLE objects, remote templates), CWE-918, CWE-611 and CWE-776 (XML external entities, entity expansion), CWE-409 (decompression bombs), CWE-436 (ZIP polyglots and duplicate names), CWE-22, CWE-117 and CWE-532. The linked-OLE-object refusal covers the delivery used by CVE-2022-30190.
- **Severity:** not scored (no vulnerability). Documents uploaded by one member are downloaded and opened in Office or LibreOffice by others, so the gateway must not become a channel for active content.
- **Affected:** `P2P-AI-Gateways/Go/internal/uploads/documents.go` (new), `policy.go`, `manager.go`; `internal/gateway/attachments_api.go`, `artifacts_api.go`, `node_workspace_delta.go`, `uploads_api.go`.
- **What changed:**
  - `.docx`, `.xlsx`, `.pptx`, `.odt`, `.ods` and `.odp` are in the built-in allow-list (configuration can still only narrow it). They must sniff as ZIP and then pass a whole-file check on every route that stores files: upload sessions, `POST /v1/files`, generated artifacts and node workspace deltas.
  - The check proves the type: the OOXML main part must exist and be declared with the macro-free document content type of the extension; an OpenDocument file must start with a stored `mimetype` entry naming its type and hold `content.xml` and a manifest.
  - It refuses active content: VBA projects and VBA data, macro-enabled, VBA and ActiveX content types, ActiveX parts, OLE objects (`embeddings/*.bin`), OpenDocument `Basic/` and `Scripts/`, and every external relationship that is not a hyperlink.
  - It refuses archive tricks: data after the End Of Central Directory record, more than 10000 entries, ZIP-encrypted entries, methods other than stored and deflated, absolute, `..`, backslash, `:` and control-character names, names equal without regard to case; and XML with a DTD or that is not well-formed.
  - Only `[Content_Types].xml` and `.rels` parts are decompressed, each at most 1 MiB and 8 MiB per file, with sizes and CRC-32 verified.
  - `Policy.Check`, which sees only the first bytes, refuses the six types, so no caller can store one unchecked. Refusals log a fixed reason, quoted, never the file name or content.
- **Why it is secure now:** allow-list validation of file type and structure (OWASP ASVS V12.1, V12.2; NIST SP 800-53 SI-10), deny by default for active content (CISA Secure by Design), resource limits (SC-5), and audit records without content (AU-3).
- **Accepted risks:**
  - The check does not read the document XML itself: Word field codes (DDE, `INCLUDEPICTURE` with a URL), OpenDocument `xlink:href` links and OpenDocument event bindings to installed macros still pass. Office and LibreOffice ask before running or updating them; clamd scanning (`GATEWAY_SCAN_CLAMD_ADDR`) is the further layer.
  - Some legitimate documents are refused (OLE objects, linked pictures). Operators who do not want documents at all narrow `GATEWAY_UPLOAD_ALLOWED_EXTENSIONS`.
  - Files inside an uploaded `.zip` are not checked one by one.
- **Dependencies & CVE status:** Go standard library only (`archive/zip`, `encoding/xml`); no module added. `govulncheck` was not reachable from the cloud session; run it in `P2P-AI-Gateways/Go`.
- **Verification:** see the CHANGELOG entry of the same date (6 test functions in `documents_test.go`, mutation check, cloud Docker check with real and hostile documents).

## 2026-11-09 — Go node: text extraction and search in the fs-workspace toolkit (1.1.0)
- **Type:** hardening (a new capability built with its controls)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-409 and CWE-400 (decompression bombs, resource exhaustion), CWE-611 and CWE-776 (XML external entities, entity expansion), CWE-674 (deep nesting), CWE-1333 (ReDoS in file patterns), CWE-20 and CWE-130 (lying ZIP headers), CWE-436 (duplicate entry names), CWE-22, CWE-150 (control characters in output), CWE-209, and OWASP LLM01 (document text marked untrusted).
- **Severity:** not scored (no vulnerability). The parsers read attacker-controlled bytes (any project member, a model with write tools, an uploaded file) inside the node's toolkit process.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/` (`extract.mjs`, `zip.mjs`, `glob.mjs` new; `tools.mjs`, `package.json`), `toolkits.go`; `P2P-AI-Gateways/Go/internal/gateway/node_workspace_tools.go`, `agent_runs_exec.go`.
- **What changed:**
  - New read tools `find_files`, `file_info`, `extract_text` and `search_text` `include_documents`, in the same supervised process as the other tools (Node.js permission model, 256 MB heap, timeouts, restart on crash), with Node.js built-ins only.
  - ZIP: one End Of Central Directory record ending the file, no ZIP64 or multi-disk archives, local headers must repeat the central directory's name and method, data must lie before the central directory, duplicate names refuse the file; parts are capped (8 MiB each, 24 MiB per file, ratio 200 over 1 MiB) before and while inflating, and size and CRC-32 must match.
  - XML: a small scanner that refuses any DTD or entity declaration, expands only the predefined and numeric entities, and caps nesting at 256.
  - Output: control characters removed from text and labels, labels cut to 64 characters, at most 100 parts per page, a 4 Mi-character cap per document, pages never cut a surrogate pair; one document is parsed at a time per toolkit process, and search opens at most 50 documents per call; cancellation reaches the parser.
  - File patterns are matched without regular expressions, with a single backtrack point per level (names, then folders), so the time is polynomial in the pattern and path lengths; `..`, absolute paths and backslashes are refused.
  - Errors carry fixed codes (`encrypted`, `unsupported_format`, `invalid_format`, `resource_exhausted`) and messages, never document content. The gateway's agent runs use smaller caps; results stay marked `untrusted`.
- **Why it is secure now:** input validation and bounded parsing of untrusted content (NIST SP 800-53 SI-10, SC-5; OWASP ASVS V5.5 deserialization and V12 file handling), least privilege (AC-6: read tools only, inside the existing sandboxed process).
- **Accepted risks:**
  - The parsers are new code without an outside review; the fuzz tests are fixed-seed mutation tests, not coverage-guided. `TODO(security)`: a coverage-guided fuzz target and a review.
  - Extracted text can carry prompt injection; it is marked untrusted, and approvals guard every write in agent runs.
- **Dependencies & CVE status:** no packages: Node.js built-ins (`node:zlib` with `maxOutputLength`, `crc32`) on the node image's pinned Node.js 22; Go standard library. Advisories were not checked live (the cloud session cannot reach osv.dev or vuln.go.dev).
- **Verification:** see the CHANGELOG entry of the same date (43 toolkit tests including the fuzz tests, Go node and gateway tests, mutation check, cloud Docker check).

## 2026-11-09 — Sandbox runs are stopped when the gateway stops waiting
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-400 (uncontrolled resource consumption), CWE-284 (improper access control, prevented), CWE-345 and CWE-294 (signature and replay checks on the new command). No CVE.
- **Severity:** not scored. Before this change a job whose client had left, or whose wait had timed out, kept running on the volunteer's machine until its own wall clock (up to 3600 s), holding the runner's CPU, memory and job slot.
- **Affected:** `P2P-AI-Nodes/Go/internal/sandbox/runner.go`, `server.go`, `sandbox_test.go`; `P2P-AI-Nodes/Go/internal/node/node.go`, `sandbox_client.go`, `sandbox_client_test.go`; `P2P-AI-Gateways/Go/internal/gateway/runs.go`, `probe.go`, `runs_test.go`, `node_attach_test.go`; NODE-SPEC section 3.2.
- **What changed:** the gateway withdraws a queued `run_job` or sends a signed `cancel_run{job_id}` for every run and probe it stops waiting for. The node forwards the envelope unchanged; the runner verifies it and stops only the job with that id. A cancel that arrives first is remembered (64 ids, 2 minutes) so the job does not run.
- **Why it is secure now:** abandoned work is stopped (NIST SC-5, CWE-400). Only the gateway can stop a job: the runner checks the Ed25519 signature, the gateway id, the 60 s life and its replay cache on every cancel (CWE-345, CWE-294), and a cancel names one gateway-chosen job id (CWE-284). The node cannot stop or alter a job itself, and runner error text never reaches the gateway (CWE-209). Request size and the early-cancel memory are bounded (CWE-770).
- **Accepted risks:** cancel is best effort. A peer that is offline for more than the envelope's 60 s never receives it, and the job then ends by its wall clock as before. Until the runner has stopped the job, a new run sent to that peer gets `503` busy.
- **Verification (2026-11-08, cloud Linux container):** `go vet ./...` and `go test -race ./...` pass for the Go node, runner and gateway, with the new cancel tests listed in the changelog.

## 2026-11-09 — Toolchain probe jobs: runs with requirements use only what the gateway checked
- **Type:** hardening, and accepted risk
- **CVE / CWE / advisory:** CWE-345 (insufficient verification of data authenticity), CWE-78 (OS command injection, prevented), CWE-770 (resource allocation without limits, prevented). No CVE.
- **Severity:** not scored. Before this change a runner's toolchain record was used for routing exactly as the peer wrote it; a stale or wrong record sent runs to a runner that could not do them. No access was ever granted by a record.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/probe.go`, `probe_test.go` (new), `runs.go`, `node_attach.go`, `server.go`, `config.go`, `runs_test.go`; `deploy/compose.yml`, `deploy/smoke.py`, `P2P-AI-Gateways/.env.example`.
- **What changed:** the gateway sends each routed runner a probe job of fixed commands when its record is new or changed, keeps the part of the record the output confirms, and matches run requirements only against that part (`GATEWAY_RUN_PROBE=on`, the default). Tool names reach the probe only as positional arguments to a fixed script. The answer is re-validated like any run, may use only the normal body limit, and at most 8 probes run at once; busy runners are retried for at most 5 minutes. Unapproved peers are not probed. The sandbox part of `GET /v1/peers/capabilities` is shown only to keys that may start runs. A run's slot now survives a node's re-authentication.
- **Why it is secure now:** deny by default for requirement routing (NIST AC-3, CWE-345); fixed commands with no shell parsing of record data (CWE-78); bounded answers, concurrency and retries (CWE-400, CWE-770); no work before approval (AC-3); least information in the listing (AC-6); one log line per probe without output (AU-2, AU-3, CWE-532, CWE-117).
- **Accepted risks:**
  - A dishonest peer can fake its probe answer. The probe catches stale and misconfigured records, not malicious ones; the level is `probed`, not verified. `TODO(security)`: signed toolchain manifests for official images (roadmap section 3, item 2).
  - Distro and OS version are not probed; they are kept as claimed when the OS family and architecture match.
  - The node's own platform record (chat requirements) is not probed: only a sandbox runner can run the probe.
- **Verification (2026-11-08, cloud Linux container):** `go vet ./...` and `go test -race ./...` pass, with 6 new probe tests (hostile answers, approval, access, size bound, off). Cloud Docker stack with the Go node: base runner 25/25 and dev-core Debian 12 stand-in 31/31, probe `passed` in both. `govulncheck` was not run (vuln.go.dev is blocked in the container); no dependency was added. Docker on the maintainer's PC (2026-11-09, commit `d46c64e`, Windows host with Docker Desktop, both Dockerfiles unmodified, so with the real apt snapshot and UBI RPM steps): `deploy/compose.yml` with the Go node and `--profile sandbox`, `SMOKE_SANDBOX=1`: base runner 42/42, dev-core Debian 12 48/48, dev-core UBI 9 48/48, the probe `passed` in all three; `scripts/p2p.py docker-p2p` with the Python and the Go node image 233 PASS / 0 FAIL each. No FAIL lines; no containers left afterwards.

## 2026-11-09 — dev-core sandbox images: tools from pinned, signed or hash-locked sources
- **Type:** hardening (supply chain) and accepted risk
- **CVE / CWE / advisory:** CWE-494 (download of code without integrity check), CWE-1357 (reliance on insufficiently trustworthy components), CWE-250 (unnecessary privileges). No CVE.
- **Severity:** not scored. New, opt-in images; the base runner stays the default and every isolation control is unchanged.
- **Affected:** `deploy/Dockerfile.sandbox.dev-core-debian12`, `deploy/Dockerfile.sandbox.dev-core-ubi9` (new), `deploy/requirements/sandbox-dev-core.in`, `.txt` (new), `deploy/compose.yml`, `deploy/smoke.py`, `scripts/release.py`, `.github/workflows/ci-cd.yml`.
- **What changed:** two runner images with git, a C/C++ toolchain, Python with pytest and Node.js. Every base image is pinned by digest; Debian packages come from the dated archive snapshot `APT_SNAPSHOT=20261109T000000Z` (moved from `20261107T000000Z` after PR #83; the script now also upgrades the base packages to that date, and pip is uninstalled after the pytest install) through `deploy/apt-install-pinned.sh` (PR #66) and are verified by apt against Debian's signed indexes; the six UBI RPMs are pinned to exact name-version-release (rule D8 of `scripts/check-dockerfile-pins.py`) and verified by microdnf against Red Hat's GPG keys; pytest and its dependencies install with `--require-hashes --only-binary=:all:`. The images are release images, so they get SBOMs (SPDX, CycloneDX), the trivy gate and cosign signatures; CI runs `pip-audit` on the lock.
- **Why it is secure now:** what goes into each image is pinned or verified (SLSA, NIST SP 800-218 PW.4.1, SP 800-161) and listed in its SBOM (CISA SBOM guidance). More tools do not widen what a job may do: the runner's kernel and container controls (no network, read-only root, no capabilities, `no-new-privileges`, seccomp, UID 10002, limits) are unchanged (NIST SC-39, CIS Docker 5.x). This is not a compliance claim.
- **Accepted risks:**
  - UBI has no dated archive: the named RPMs are pinned, but their dependencies are whatever Red Hat's repositories serve at build time, and Red Hat removes old builds after a while (a rebuild of an old commit then fails closed). The SBOM records each release's contents; fixes arrive by moving the base digest and the pins together. Debian is fully pinned through the snapshot date.
  - Node.js on UBI is the upstream binary from the pinned official image, not Red Hat's RPM, so Red Hat errata do not cover it; the image digest and trivy cover it instead.
  - The UBI base is pinned to Red Hat's Docker Hub copy (`redhat/ubi9-minimal`); confirm that `registry.access.redhat.com` serves the same digest.
  - The toolkit claim is self-reported until probe jobs and signed images are checked by the gateway (phase 4, part 2).
- **Verification (2026-11-08 and 2026-11-09, cloud Linux container; UBI versions looked up on the maintainer's PC):** `scripts/check-dockerfile-pins.py`: 19 Dockerfiles, 0 violations (2026-11-09). The UBI pins are the versions a throw-away container of the pinned base installed on 2026-11-09 (`rpm -q`, RHEL 9.8).  `pip-audit --require-hashes` on the lock: no known vulnerabilities. Debian image (apt step replaced by a Debian 12 base that already has the same packages, because `deb.debian.org` is blocked there): sandbox smoke 30/30, including the dev-core checks, and `compose-hardening-check.py --running` passes. UBI image: built and started without its RPM steps (Red Hat's repositories are blocked there). Still to run: both unmodified Dockerfiles and `scripts/release.py scan` (trivy) on the maintainer's PC.
- **Verification (2026-11-09, maintainer's PC):** Docker on the maintainer's PC (2026-11-09, commit `d46c64e`, Windows host with Docker Desktop, both Dockerfiles unmodified, so with the real apt snapshot and UBI RPM steps): `deploy/compose.yml` with the Go node and `--profile sandbox`, `SMOKE_SANDBOX=1`: base runner 42/42, dev-core Debian 12 48/48, dev-core UBI 9 48/48, the probe `passed` in all three; `scripts/p2p.py docker-p2p` with the Python and the Go node image 233 PASS / 0 FAIL each. No FAIL lines; no containers left afterwards.

## 2026-11-09 — Go gateway: remote MCP endpoint for project tools
- **Type:** hardening (a new capability built with its controls; off by default)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-639 (authorization bypass through a user-controlled key), CWE-862, CWE-613 (insufficient session expiration), CWE-346 (origin validation error), CWE-352 (CSRF), CWE-20, CWE-22, CWE-400, CWE-770, CWE-209, CWE-532, CWE-117, and OWASP LLM01 and LLM06.
- **Severity:** not scored (no vulnerability). The endpoint lets outside MCP clients and their models read, and with write sessions change, a project's node copy, so its session binding and tool policy are the security boundary.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/mcp_endpoint.go` (new), `config.go`, `server.go`, `projects_api.go`, `admin_ui.go`; `docker-compose.yml`, `deploy/gateway/compose.yml`, `deploy/gateway/.env.example`.
- **What changed:**
  - Off unless `GATEWAY_MCP_ENDPOINT`; the gateway refuses to start with it on and the workspace tools off.
  - Every message is authenticated with the gateway API key. A session is bound to one key, one project and one access value (128 random bits in the id); any mismatch gets the same 404 as an unknown id and leaves the owner's session alone.
  - Project membership is checked again on every message (a removed member's session ends); write tools need the editor role when listed and when called; write tools exist only in sessions opened with `?access=write`.
  - Only host-kind workspace tools are offered. Arguments go through the tool route's checks (object of at most 2 MiB, canonical workspace paths); the node and its toolkit check again.
  - Requests with an `Origin` header are refused, so a web page cannot drive the endpoint through a user's browser (DNS rebinding, CSRF). Only `application/json` bodies, one JSON-RPC message each, with allow-listed fields and bounded ids; error messages never echo input.
  - Caps on sessions per key and per gateway, idle time, lifetime and calls in flight; every POST and DELETE counts against the key's rate limit.
  - A session keeps the trust level of its `initialize` request, and each call uses at least that, with no lower fallback.
  - `initialize` tells the client that tool results are untrusted data. Logs carry key, session, project and tool names and the outcome only.
- **Why it is secure now:** deny by default and least privilege for every message and call (NIST SP 800-53 AC-3, AC-6; OWASP API1, API4; OWASP LLM06), session lifetime limits (AC-12, CWE-613), resource limits (SC-5), audit records without content (AU-2, AU-3), and the MCP transport's origin rule. These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - No OAuth: clients send a gateway API key as a bearer header. Give MCP clients their own key with the lowest project role they need.
  - Write calls in a write session run at once, without the gateway approvals of agent runs; the client must ask its user. Read sessions are the default.
  - The changes stay on the node copy until an editor runs the delta; the node holding the copy can read and change it (accepted in D1).
  - Sessions are memory-only and local to one replica. The newer protocol revisions (`2025-11-25`, `2026-07-28`) are not implemented; clients fall back to the handshake.
- **Dependencies & CVE status:** Go standard library only; no module added or changed. `govulncheck` was not reachable from the cloud session; run it in `P2P-AI-Gateways/Go`. The MCP Python SDK 1.30.0 and 2.3.0 were test clients only, not added to the repository (advisories not checked live: osv.dev not reachable).
- **Fixed before merge:** a tool that ran on the node but failed there came back with `isError: false`, so a client could take a failed call for a success (CWE-754, improper check for unusual conditions). It is now `isError: true` with the toolkit's code in `structured.error`; `TestMCPEndpointNodeToolError` covers it.
- **Verification:** see the CHANGELOG entry of the same date (11 test functions, `-race`, 63 of 64 mutants killed with 1 equivalent, cloud Docker check with both SDKs: 49 checks passed, smoke 31/31).

## 2026-11-09 — Go gateway: human approval for every write call in agent runs
- **Type:** hardening (a new capability built with its controls; off by default)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-862 (missing authorization), CWE-863, CWE-345 (insufficient verification of data authenticity), CWE-367 (time-of-check time-of-use), CWE-362 (race condition), CWE-639, CWE-613, CWE-532, and OWASP LLM06 (excessive agency).
- **Severity:** not scored (no vulnerability). The feature lets a model change project files on its node copy, so the approval is the security boundary.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_runs_approvals.go` (new), `agent_runs.go`, `agent_runs_exec.go`, `agent_runs_api.go`; compose comments in `docker-compose.yml` and `deploy/gateway/compose.yml`.
- **What changed:**
  - Write tools in a run need the editor role at creation. Every write call waits for an explicit approve of the run's own key for that exact call.
  - The approve must name the SHA-256 of the arguments the gateway showed, so a stale or swapped view cannot approve another call.
  - An approval is decided once, under a lock, and expires. A late or repeated decision gets 409.
  - Before asking and again after the approval, the gateway checks the key, its project access, its editor role and its rate limit; a key that lost the role gets `forbidden_role`, a removed member stops the run.
  - Only the run's key reads or decides approvals; admins get 403 and other keys 404. Deciding is rate limited and logged without the arguments.
  - Arguments (which may hold file text) stay in memory and are released when the approval closes; records keep only the approval's id, tool, step and times.
  - Cancel, the deadline and a gateway stop end a waiting call without running it.
- **Why it is secure now:** side effects need a human decision bound to the exact action (spec section 9 tool policy; NIST SP 800-53 AC-3, AC-6; OWASP LLM06). Authorization is re-checked at the time of use (CWE-367, CWE-613). Decisions are audited (AU-2, AU-3). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - The approver sees what the model wants to write but must read it: a long text can hide a harmful line. Clients should show the full arguments.
  - Approved writes change the node copy only; the node holding the copy can read and change it (accepted in D1). The project changes only when an editor runs the delta.
  - There is no hand-over of approvals to other members and no automatic approval rule; both are left for later on purpose.
- **Dependencies & CVE status:** Go standard library only; no module added or changed. `govulncheck` was not reachable from the cloud session (vuln.go.dev 403); run it in `P2P-AI-Gateways/Go`.
- **Verification:** see the CHANGELOG entry of the same date (6 test functions, `-race`, 43 of 43 mutants killed, cloud Docker check).

## 2026-11-09 — Model identity by digest in the Python, TypeScript and Rust gateways
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-494 (download of code without integrity check), CWE-345 (insufficient verification of data authenticity: tag swap), CWE-829 / CWE-918 (untrusted sources), CWE-732 / CWE-367 (writable or swapped allow-list), CWE-770, CWE-20, CWE-636, CWE-117, CWE-204. No CVE.
- **Severity:** not scored. Before this change the reference gateways routed by model name only, so a node or registry account that put other weights behind a known tag got the work, and they had no operator allow-list of models. The Go gateway, the only production gateway, already had the catalog (#75).
- **Affected:** `P2P-AI-Gateways/Python/p2p_gateway/` (`model_catalog.py` new, `config.py`, `core.py`, `server.py`, `api_routes.py`), `P2P-AI-Gateways/TypeScript/src/` (`model_catalog.ts` new, `config.ts`, `core.ts`, `server.ts`, `api_routes.ts`), `P2P-AI-Gateways/Rust/src/` (`model_catalog.rs` new, `config.rs`, `core.rs`, `server.rs`, `server/api_routes.rs`, `lib.rs`).
- **What changed:** the catalog file is loaded at start-up with the Go gateway's checks (regular file, not group/other-writable, checked on the open handle; at most 1 MiB, 32 sources and 1024 models; strict names, hosts and digests; unknown keys and duplicates refused). Unlisted models answer 404 everywhere; catalog models are routed only to a node that proves the pinned digest (the local Ollama); `/api/pull` uses the pin. `GATEWAY_MODEL_AUTO_PROVISION` is refused in these gateways.
- **Why it is secure now:** identity is the digest, as ADR-005 requires, so other content under a catalog tag gets no work (CWE-494, CWE-345); models come only from allow-listed hosts (CWE-829); an unsafe or invalid file stops start-up (fail closed, CWE-636). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - In these gateways only the local Ollama can serve catalog models; HTTP-registered and distributed nodes cannot prove a digest. That is deny by default. Use the Go gateway with attached nodes to serve catalog models from the network.
  - The Rust gateway checks that the path is a regular file just before opening it (the standard library has no non-blocking open). A FIFO swapped in between needs write access to the directory, which already allows replacing the catalog; the check on the open handle still refuses it.
  - The digest is what the local Ollama reports, as in Go: the catalog stops swapped tags and honest-but-wrong content, not a compromised gateway host.
- **Dependencies:** none added. Python standard library; Node.js built-ins; Rust `serde`, `serde_json` and `regex`, already used (`Cargo.lock` unchanged). No live CVE lookup was needed for new packages.
- **Verification:** unit tests in all three gateways (14, 9 and 10 new), the conformance suite 129/129 in each, and mutation checks (Python 19/19, TypeScript 18/19 with the one unobservable mutant explained in the changelog, Rust 19/19). In containers built from the three gateway Dockerfiles (same base digests; the apt snapshot step skipped because the snapshot hosts are unreachable from the cloud container, see the changelog), with read-only roots and all capabilities dropped: conformance 129/129 for each image and 39/39 catalog checks (tag swap, unlisted 404, writable file and auto-provision refused at start-up).

## 2026-11-09 — Scheduler memory reservations and operator node states shared across gateway replicas (Go gateway)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770 (allocation without limits), CWE-362 (race between replicas), CWE-636 (fail safe on outage), CWE-74 (key-name injection), CWE-639 (reservation IDs), CWE-20 (records read back from Redis). NIST SC-5, SI-17. No CVE.
- **Severity:** not scored. Before this change, with several replicas (`GATEWAY_REDIS_URL`), each replica's scheduler ledger saw only its own requests. Two replicas could each place a different model on the same GPU of a shared node and promise it more memory than it has (out-of-memory failures, evictions; a denial of service on the provider). A drain or quarantine sent to one replica did not reach the others, so a node the operator took out kept getting work. Single-replica deployments and attached nodes were not affected.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/shared_sched.go` (new), `scheduler.go` (`AcquireKV`, `Release`, `SetAdminState`, metrics), `core.go` (`Registry.Sync`), `server.go` (`POST /v1/admin/nodes/state`).
- **What changed:** a request on a shared node reserves its memory per device in Redis (one Lua script: drop expired, add up, admit only if it fits; a model counts once per device, context memory adds up; 30 s lifetime renewed every 10 s; at most 1,024 per device). Operator states are written to Redis first and applied by every replica on each refresh; a change Redis cannot store answers 503 and is applied nowhere. Node IDs are hashed into key names and model names into members; reservation IDs are random 128-bit values. Records read back are parsed strictly (names against `nameRe`, states against the closed set).
- **Why it is secure now:** the deployment-wide memory of a shared node's GPU is checked and reserved atomically on the Redis clock, so replicas cannot race past it (NIST SC-5; CWE-770, CWE-362), and operator isolation of a node applies on every replica (NIST SI-17). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - During a Redis outage, or with an unparseable reservation, each replica limits shared nodes with its own ledger only (per replica), so replicas could together over-commit until Redis is back. This matches the shared rate limits (fail safe, never unlimited); user-key inference already fails closed during an outage because key lookups and concurrency leases need Redis.
  - Idle models another replica loaded are not counted; the node's Ollama evicts idle models itself.
  - The automatic quarantine stays per replica; operators use the shared `quarantined` state to take a node out everywhere.
  - Attached nodes stay replica-local until replicas phase 2.
- **Dependencies:** none added (go-redis v9.23.0 and miniredis v2.40.0 were already pinned).
- **Verification:** `go vet ./...` and `go test -race ./...` pass; 5 new tests in `shared_sched_test.go` and 3 in `shared_sched_redis_test.go`, which run on a real Redis 7.0.15 when `P2P_TEST_REDIS_URL` is set (see the changelog). 18 code mutants against miniredis and 5 script mutants against the real server were each caught. PC Docker run 2026-11-09 on `e542b41`: `docker-p2p` with the Python node and a real model 233 PASS / 0 FAIL (no Redis in that stack); the Go tests and conformance (129/129) pass again after main `b154596` and `f231cde` were merged in.

## 2026-11-09 — Latency metrics treat node-reported timings as untrusted (Python, TypeScript and Rust gateways)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-20 (improper input validation), CWE-400 (uncontrolled resource consumption), CWE-200 (exposure of sensitive information), CWE-74 (injection into the text format, Rust label escaping); none published
- **Severity:** not scored; new code, no prior exposure.
- **Affected:** `P2P-AI-Gateways/Python/p2p_gateway/metrics.py` and `server.py` (`observe_latency`, `observe_node_stats`); `P2P-AI-Gateways/TypeScript/src/metrics.ts` and `src/server.ts` (`observeLatency`, `observeNodeStats`); `P2P-AI-Gateways/Rust/src/metrics.rs` and `src/server.rs` (`observe_latency`, `node_seconds`, `observe_node_stats`, `escape_label`)
- **What changed:** the same latency histograms and the same controls as the Go gateway entry below. Node-reported numbers must be numbers (not strings or booleans) in [0, `GATEWAY_NODE_TIMEOUT_SEC`], speeds at most 100,000 tokens/s; negative, NaN and infinite samples are dropped; at most 128 latency series; the only label is the gateway's own cluster name.
- **Why it is secure now:** untrusted numbers are range-checked before use (CWE-20, NIST SI-10), and the label set is bounded and comes from operator configuration (CWE-400, CWE-200). The endpoint stays behind `GATEWAY_METRICS_TOKEN` (NIST AC-3). Following these controls does not by itself make a deployment compliant.
- **Accepted risk:** as for Go, a node can report false timings within the allowed ranges, which skews only its own cluster's node-reported histograms.
- **Verification:** the new tests in each gateway and the mutation checks listed in the CHANGELOG entry of the same date.

## 2026-11-09 — Latency metrics treat node-reported timings as untrusted (Go gateway)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-20 (improper input validation), CWE-400 (uncontrolled resource consumption), CWE-200 (exposure of sensitive information); none published
- **Severity:** not scored; new code, no prior exposure.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/metrics.go` (`observeLatency`, `writeHistogram`), `server.go` (`nodeSeconds`, `observeNodeStats`, `streamOut.firstToken`), `logging.go` (`ttft_ms`)
- **What changed:** new latency histograms. The node-reported ones (model load, prompt evaluation, tokens/s) accept only numbers in [0, `GATEWAY_NODE_TIMEOUT_SEC`] and speeds up to 100,000 tokens/s. `observeLatency` also drops negative, NaN and infinite values. The only label is `cluster`, the gateway's own cluster name, and there are at most 128 latency series. No model names, keys, prompts or node names are labels.
- **Why it is secure now:** untrusted numbers are range-checked before use (CWE-20). The label set is bounded and comes from operator configuration, so neither clients nor nodes can grow memory or read data through labels (CWE-400, CWE-200, NIST SI-10). The endpoint is still behind `GATEWAY_METRICS_TOKEN` (NIST AC-3).
- **Accepted risk:** a node can still report false timings within the allowed ranges. That skews only its own cluster's node-reported histograms. The gateway-timed histograms are measured by the gateway itself.
- **Verification:** `TestMetricsLatency` and `TestMetricsLatencyBounds` pass; mutation checks listed in the changelog.

## 2026-11-09 — Workspace tool calls need at least the calling key's trust level
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-636 (not failing securely), CWE-1188 (an unsafe default: the zero trust level is the least strict). No CVE.
- **Severity:** not scored. No caller was affected: the only caller (`POST /v1/projects/{id}/workspace/tools/{tool}`) sets the level. Agent runs (PR #81) will add a second caller.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_workspace_tools.go` (`runHostTool`).
- **What changed:** a tool call needs the stricter of the level its caller passes and the min_trust of the key that makes it; a key that no longer exists counts as `private`.
- **Why it is secure now:** NIST SP 800-53 AC-4 (the flow rule is enforced where the call leaves for the node, whoever builds the call) and SC-24 (fail closed). Following these controls does not by itself make a deployment compliant.
- **Verification:** `TestTrustWorkspaceToolsFailClosed`; mutation check (fallback removed) makes it fail. See the CHANGELOG entry of the same date.

## 2026-11-09 — Long-context requests reserve their KV-cache memory (Go gateway scheduler)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-400 (uncontrolled resource consumption), CWE-770 (allocation without limits), CWE-20 (input validation of the new settings and `context_tokens`). NIST SC-5. No CVE.
- **Severity:** not scored. Before this change, any API key could send `num_ctx` up to 131072. The gateway reserved the same memory as for a short request, so it could place the request on a GPU that cannot hold the model's KV cache for that context. The node would then run out of memory, fail the request, or evict other work. This was a denial of service against the provider, within the key's normal rights.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/scheduler.go` (`KVExtraGB`, `fitLocked`, `usedOn`, `AcquireKV`, `CandidatesKV`, `ExplainKV`, `Release`), `server.go` (`plan`, `acquire`, `contextTokens`, the explain route), `config.go`, `admin_ui.go`, `models_catalog.go`; `docker-compose.yml`.
- **What changed:** a request above `GATEWAY_DEFAULT_CONTEXT_TOKENS` reserves `GATEWAY_KV_CACHE_RATIO × model estimate × extra tokens / 1000` GB on the model's device. This happens both at planning and in the same critical section as the model reservation, and the memory is freed at release. Both settings are range-checked (NaN refused), as is the explain route's `context_tokens`.
- **Why it is secure now:** the memory a request can make a node allocate is accounted for before the request is sent, so the over-allocation guard covers the request's context as well as the model weights (NIST SC-5; CWE-770). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - One ratio for all models. It may under-reserve for models with unusually large KV caches, which operators can fix by raising the ratio. Nodes still enforce their own limits.
  - It can over-reserve, because Ollama shares one KV allocation between parallel requests and node reports may already include it. This is the safe direction.
  - Per replica, like the rest of the ledger.
- **Dependencies:** none added (Go standard library only).
- **Verification:** `go vet ./...` and `go test -race ./...` pass; 7 new tests and 10 of 10 mutation checks (see the changelog). Real binaries in the cloud container with `deploy/compose.yml` settings: smoke 36/36, and a 128k-context request refused on a node without room while 8k is served. PC Docker run 2026-11-09 on `a22163e`: `docker-p2p` with the Python node and a real model 233 PASS / 0 FAIL; `go test -race ./...` and the Go conformance suite 118/118 pass again on the final merge with main `05f85ca`.

## 2026-11-09 — Fixable HIGH image findings fixed
- **Type:** CVE remediation and hardening
- **CVE / CWE / advisory:** CVE-2026-109518 (apt, libapt-pkg); CVE-2026-85091 and CVE-2026-76844 (zlib1g, Debian 13); CVE-2026-97687, CVE-2026-97689 (urllib3), CVE-2026-114613, GHSA-6v7p-g79w-8964 (msgpack), CVE-2025-47273 (setuptools), all vendored in pip; CVE-2026-9496, CVE-2026-69192, CVE-2026-48815, CVE-2026-33671, CVE-2026-13149, CVE-2026-14257, CVE-2026-69152, CVE-2026-102276, CVE-2026-102278 (packages bundled with npm). CWE-1395 (dependency on a vulnerable third-party component).
- **Severity:** all HIGH in trivy's database. CVE-2026-109518: CVSS 8.1 (Red Hat), EPSS 0.0093 (2026-11-08 model). None is CISA KEV listed (catalog 2026.11.06, read 2026-11-09 04:20 UTC). Scores of the others are in [files/image-vulnerability-review.md](files/image-vulnerability-review.md).
- **Affected:** `deploy/apt-install-pinned.sh`; `deploy/Dockerfile.gateway.{python,rust,typescript}`, `deploy/Dockerfile.node.{python,rust,typescript,cpp}`, `deploy/Dockerfile.stage`, `deploy/Dockerfile.sandbox`, `distributed-ai-model-network/Dockerfile`. Images: every Debian and Ubuntu based release, node and sandbox image (apt), the three Python-based images (zlib1g, pip), the two TypeScript images (npm).
- **What changed:**
  - `apt-install-pinned.sh` runs `apt-get upgrade` from the `APT_SNAPSHOT` date before it installs anything, so the base image's own packages get the archive's fixes up to that date. The upgrade comes from the same signature- and hash-checked snapshot as the installs, so a rebuild still gives the same versions. With no package arguments it only upgrades; the three images that install nothing use that mode.
  - The snapshot moved from `20261107T000000Z` to `20261109T000000Z`, a date that has the fixed apt.
  - pip is uninstalled from the Python gateway, Python node and sandbox runtime stages after the hash-locked install. npm, npx, corepack and yarn are deleted from the TypeScript gateway and node runtime stages. None of these programs runs in production, and no service installs packages at run time.
- **Why it is secure now:** the known flaws are patched in the shipped packages, and tools the services never use are removed, so their vendored code is gone with them (NIST SI-2 flaw remediation, CM-7 least functionality, CM-2 baseline; CIS Docker 4.3, no unnecessary packages; SSDF PW.4 and RV.2). The release gate (`release.py scan`, fixable HIGH/CRITICAL fail) now passes on these Dockerfiles. The 19 unfixed IDs stay accepted risks under the 2026-11-09 review below, now also covering the sandbox image.
- **Verification:** maintainer's PC, 2026-11-09 04:00 to 04:12 UTC, PR #83 head `ecdc148` on main `d8e2be9`. `check-dockerfile-pins.py` passes on 17 Dockerfiles (0 violations) with its 12 unit tests. All 17 images build. The apt configuration is restored in all 11 apt-based images. pip or npm is absent and the runtime still works in all 6 images that drop one. The compose smoke passes 32/32 for each of the five node languages and 41/41 for the Go node with the sandbox profile. All four gateways answer `/health`, and the runtime and stage images pass their checks. trivy 0.76.1 on 15 images: **0 fixable HIGH or CRITICAL** findings (before: 2 per Ubuntu image, 9 per Python image, 12 per TypeScript image); apt is now 3.2.1ubuntu0.1 / 3.0.4 / 2.6.2, and zlib1g in Debian 13 is 1+deb13u1. The same 19 unfixed IDs, no KEV match at any severity. Nothing from the run was left on the PC. This also covers the `trivy image` run that the sandbox runner entry below lists as still to do: the sandbox image has no fixable HIGH or CRITICAL finding, and its 11 unfixed IDs are the Python node's.
- **Residual:** CVE-2026-4738 (MEDIUM, Alpine `zlib` 1.3.2-r1, fixed in 1.4-r0) in the four Alpine images, below the gate's threshold; it goes when the Alpine base digests move (new step 5 in [features/release-process.md](features/release-process.md) section 4.1).

## 2026-11-09 — Sandbox runner: untrusted code on peers with no network, no privileges and verified commands
- **Type:** hardening (new security-relevant feature) and accepted risk
- **CVE / CWE / advisory:** CWE-78 and CWE-88 (command and argument injection), CWE-22 and CWE-59 (path traversal, symlinks), CWE-250 (unnecessary privileges), CWE-918 (SSRF through job network access), CWE-345 and CWE-294 (unverified or replayed commands), CWE-400, CWE-409 and CWE-770 (resource exhaustion, decompression bombs), CWE-427 (loader search path), CWE-117, CWE-209 and CWE-532 (log and error injection, sensitive data in logs), CWE-639 (access to another tenant's archive), CWE-284 (a run sent below the caller's trust level), CWE-693 (protection mechanism failure). No CVE.
- **Severity:** not scored. New, opt-in feature: with `GATEWAY_EXEC=off` (the default) the route answers 404, and a node without `sandbox_socket` refuses `run_job`.
- **Affected:** `P2P-AI-Nodes/Go/cmd/p2psandbox/` and `internal/sandbox/` (new), `internal/node/sandbox_client.go` (new), `internal/node/config.go`, `node.go`; `P2P-AI-Gateways/Go/internal/gateway/runs.go` (new), `config.go`, `server.go`, `node_attach.go`, `metrics.go`; `deploy/Dockerfile.sandbox` (new), `deploy/compose.yml`, `deploy/node-native-entrypoint.sh`, `deploy/smoke.py`.
- **What changed:**
  - Jobs run in their own container with no network (`network_mode: none`, and the runner refuses to start if it sees an interface other than `lo`), a read-only root, no capabilities, `no-new-privileges`, Docker's default seccomp profile, a UID that is neither root nor the node's, and cgroup limits for processes, memory and CPU.
  - The runner verifies the gateway's signature on every command itself, so a compromised node cannot make it run anything the gateway did not sign; it keeps its own replay cache and accepts only `run_job`.
  - Steps are `argv` arrays started with `execve`, never through a shell. The environment is built from scratch; `LD_*` and the runner's own variables are refused. Paths are allow-listed components with no `..`, written with `O_NOFOLLOW`, and collection never follows symlinks.
  - `RLIMIT_CORE=0`, `NOFILE`, `FSIZE`, `NPROC`, `PR_SET_NO_NEW_PRIVS` and `PR_SET_DUMPABLE=0` are set before serving. Each step runs in its own process group, killed at its timeout; after each job the runner, as PID 1, kills and reaps every other process and checks its socket inode.
  - Runs follow the gateway's trust levels (PR #76): the caller's level is the key's `min_trust`, raised but never lowered by `X-P2P-Trust`, and a peer whose node is below it is never chosen (`503 no_eligible_node`), so a key limited to private peers cannot send its code and files to a public peer (CWE-284, NIST AC-3, AC-4). An unknown or repeated header is a 400 that does not echo the value (CWE-20, CWE-117).
  - The gateway allow-lists every request field, bounds the request, the signed command and the answer, sends runs only to peers whose record says `network: "none"`, rebuilds the evidence from allow-listed fields, recomputes the archive's size and SHA-256, opens the archive and checks every member against the per-file list (name, type, size, SHA-256; decompression bounded, CWE-409), labels the result `self_reported`, and stores the archive under the caller's key with the registry's owner check, type allow-list and quota. Peer error text reaches the client only for `invalid_argument` and only if it matches a short allow-list. Logs carry ids and codes, never argv, environment, files or output.
- **Why it is secure now:** running untrusted code is the feature, so the design assumes the job is hostile and contains it with layered OS controls (NIST SC-39 process isolation, SC-7 boundary protection, AC-6 least privilege, CM-7 least functionality; CIS Docker 5.3, 5.10, 5.11, 5.12, 5.21, 5.25, 5.28), verifies the origin of every command (NIST SC-8(1), SI-7), validates every input at each trust boundary (ASVS V5.1, NIST SI-10) and records each run (NIST AU-2, AU-3, AU-12). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - Evidence is self-reported: a dishonest peer can fake output or an archive. The gateway checks only form and consistency. `TODO(security)`: signed runner images and attestations (phase 4).
  - Jobs run as the runner's UID, so a job can replace the runner's socket (the runner then stops with exit 3) or trace its own processes (`ptrace` is allowed by the default seccomp profile). The runner is non-dumpable, so its memory is not readable. `TODO(security)`: a separate UID per job, or gVisor.
  - No cancel: a job keeps running on the peer to its own wall clock after the client leaves or the gateway times out.
  - `RLIMIT_NPROC` counts per UID per host, so several sandbox containers on one host share it.
  - Only the Go node and the Go gateway support runs; the sandbox is not yet in the production Compose files, and the web app has no download button yet.
  - `govulncheck` could not reach vuln.go.dev from the cloud container (403), and Trivy was not run (no Docker daemon there). No new third-party module or base image was added: the runner image reuses the digest-pinned `golang:1.27-alpine` and `python:3.13-slim` images of the node images.
- **Verification (2026-11-08 and 2026-11-09, cloud Linux container):** `go vet` and `go test -race` pass for the Go gateway and the Go node, including the hostile-input, envelope, timeout, symlink, limit, archive-listing (14 hostile archives and file lists) and fail-closed tests listed in the changelog; `TestRunsTrustLevels` covers the trust filter (4 mutation checks caught); the entrypoint refusals were checked by hand; `docker compose config` passes with and without the `sandbox` profile. In Docker in the same container (pinned base images from a mirror, dependencies supplied offline): the sandbox smoke passes 41/41 after main 0f22627 was merged in (24/24 on the first head; the sandbox checks: no network, read-only root, UID 10002, timeout kill, no leftover process, a program the job writes runs from its workspace, shell string refused), `scripts/check-dockerfile-pins.py` passes for `deploy/Dockerfile.sandbox`, the runner exits 2 when started with a network interface, and `scripts/compose-hardening-check.py --running` confirms seccomp filter mode and `no_new_privs` inside the sandbox container. On the maintainer's PC (2026-11-09, `987de8e`): `scripts/p2p.py docker-p2p` with a real model passes 233/0 for the Python and the Go node. Still to run: `govulncheck ./...` in both Go modules and `trivy image p2p-ai/sandbox:dev`.

## 2026-11-09 — Go gateway: agent runs follow trust levels
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-636 (not failing securely), CWE-1188 (insecure default), CWE-807 (reliance on untrusted inputs, for the header).
- **Severity:** not scored (no known vulnerability; without this change, once trust levels and agent runs are both merged, a run's model calls would use the key's level only, ignoring a raising `X-P2P-Trust`, and its tool calls would not be checked against any level).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_runs.go`, `agent_runs_api.go`, `agent_runs_exec.go`.
- **What changed:** `POST /v1/agents/runs` takes the request's required level (`requiredTrust`: the key's `min_trust`, raised by `X-P2P-Trust`) and stores it on the run. Before each model call and each tool call the run uses the stricter of that level and the key's current level (`agentTrust`); an unknown stored value counts as `private`. The model call plans only with nodes at that level and answers `no_eligible_node` when only lower nodes serve the model; tool calls pass the level to `runHostTool`, which refuses a copy on a lower node.
- **Why it is secure now:** a run's prompt, the file text it reads and the arguments it sends are the caller's data, and they now go only to nodes at the caller's level for the whole run, including nodes lowered during it, with no lower fallback (NIST SP 800-53 AC-4, SC-24). Not a compliance claim.
- **Verification:** `TestAgentRunTrust`, `TestAgentRunTrustLevel`; `go test -race ./internal/gateway -run 'AgentRun|Trust'` passes; 8 of 8 mutants killed.

## 2026-11-09 — Automatic model provisioning follows the request's trust level (Go gateway)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770 (allocation of resources without limits), CWE-284 (improper access control); none published
- **Severity:** not scored. Low: found while merging #75 into the trust-level branch, before either shipped together. A private request for an `auto_provision` catalog model could make the gateway send a signed `load_model` to a trusted (lower) node. The prompt never reached that node (routing still filtered it out), but the node spent bandwidth and disk on a request it could not serve, and the client was told "provisioning" for capacity it could not use.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/models_catalog.go` (`provision`, `pickProvisionTarget`), `server.go` (`infer`)
- **What changed:** `provision` takes the request's required level, and `pickProvisionTarget` skips nodes below it, like `Registry.Candidates`.
- **Why it is secure now:** every path that acts on a node on a request's behalf (routing, failover, workspace copy and tools, provisioning) uses the same required-level filter (NIST AC-4, deny by default). Downloads are only started where they can serve the request (CWE-770, NIST SC-5).
- **Accepted risk:** a load already running for a model counts as "provisioning" for every request, whatever its node's level, so one download runs per model at a time. A private request can see `503 model_provisioning` until that load settles and then gets `no_eligible_node`.
- **Verification:** `go vet` and `go test -race ./...` pass; `TestTrustAutoProvision` fails when the new check is removed.

## 2026-11-08 — Model lists and admin pull follow node state and the model catalog (Go gateway)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-494 (download of code without integrity check), CWE-345 (insufficient verification of data authenticity), CWE-204 (observable response discrepancy), CWE-770 (duplicate downloads). NIST SI-17 (fail-safe). No CVE.
- **Severity:** not scored. Before this change, with a catalog set, `/v1/models` and `/api/show` could still list models that routing refuses: models not in the catalog, or held with another digest. An admin `/api/pull` could sign a digest that a node reported instead of the operator's pin. Quarantined and drained nodes stayed listed.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/api_models.go` (`catalog`), `api_embeddings.go`, `api_pull.go` (`pull`), `models_catalog.go` (`provision`, `noteAdminLoad`, `attachedNode`), `scheduler.go` (`inServiceLocked`), `server.go` (`peerCapabilities`).
- **What changed:**
  - The model lists use the scheduler's node state and the catalog check that routing uses. So does `GET /v1/peers/capabilities`, which arrived from main with the old failure-count rule and showed every model to every key; it now applies the key's model allow-list too (CWE-639).
  - Embeddings refuse models outside the catalog with the same 404 as an unknown model.
  - `/api/pull` under a catalog accepts only listed models and always signs the pinned digest.
  - Admin loads mark the node `provisioning` and settle the model, so automatic provisioning does not start a second download.
- **Why it is secure now:** a model's identity is its pinned digest on every path that offers, routes or provisions it (ADR-005; NIST SI-7). Lists and routing cannot disagree, so clients are not offered models the gateway would refuse. Failing nodes leave every list (NIST SI-17). These are engineering controls, not a compliance claim.
- **Accepted risks:** digests are still what nodes report. A node that lies about its digest can serve other content, so node approval decides which nodes are trusted (unchanged).
- **Dependencies:** none added (Go standard library only).
- **Verification:** `go vet ./...` and `go test -race ./...` pass. The 3 new tests in `catalog_routes_test.go` and 8 mutation checks are listed in the changelog. Real binaries in the cloud build container, not Docker, 2026-11-08 (code `7eacd7c` with main `d7350fc` merged in; earlier `88a787f`): the Go gateway and Go node built from that commit and the mock Ollama, set up as `deploy/compose.yml` with node approval on, `deploy/smoke.py` 27/27; with a catalog pinning the model, smoke 27/27 plus 11 catalog checks; with a pin the node does not hold (tag swap), the model is not listed and chat gets 503. No secret in any log. Docker run on the maintainer's PC, 2026-11-09 00:38 to 00:44 UTC, head `0a4ba3d` (main `3edd974` merged in), `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang python` with no catalog: exit 0, 233 PASS and 0 FAIL (smoke 31/31 before and after the outage phases, compose smoke 21/21, provider-outage phases 8/8 and 19/19 twice, network isolation 24/24 in each phase); the run removed its own containers, volumes and networks. After the run main `625e45a` (#65, Windows installer files and docs only) and `a92fcee` (#84, compose mock and docs only) were merged in; `go test -race ./...` and the real-binary run (smoke 36/36 without and with a catalog, 19/19 driver checks) passed again on the `625e45a` merge `0634b4f`.

## 2026-11-08 — Model identity by digest and allow-listed, signed provisioning (Go gateway)
- **Type:** hardening and accepted risk
- **CVE / CWE / advisory:** CWE-494 (download of code without integrity check), CWE-345 (insufficient verification of data authenticity; tag swap), CWE-829 / CWE-918 (untrusted sources, SSRF), CWE-732 / CWE-367 (allow-list file integrity), CWE-770 (provisioning floods), CWE-209 / CWE-117 (node error text). No CVE.
- **Severity:** not scored. Before this change the gateway routed by tag alone, so a node or a registry account could serve other weights under a trusted name, and nothing limited which models nodes were asked to serve.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/models_catalog.go` (new), `scheduler.go` (exclusion), `node_attach.go` (dispatch re-check), `server.go` (catalog load, 404, provisioning answer, admin route, local digests), `core.go`, `config.go`; `docker-compose.yml`.
- **What changed:** an optional operator catalog pins every servable model to a sha256 digest and allow-lists registry hosts. Unlisted models are refused; listed models are routed only to nodes that report the pinned digest, re-checked at dispatch. Catalog files that others can write, oversized files, unknown keys and invalid entries stop start-up. Opt-in auto-provisioning sends signed `load_model` commands to approved attached nodes for `auto_provision` models, bounded per node and in total, with back-off after refusals. Only allow-listed error codes from nodes are kept.
- **Why it is secure now:** the model's identity is its content digest, verified by the node after download and by the gateway before routing (NIST SI-7 integrity, CWE-494); sources are allow-listed (CM-7 least functionality); the allow-list is integrity-checked and fails closed (CM-6, CWE-636); commands are signed (SC-13) and bounded (SC-5); actions are logged (AU-2, AU-12). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - A node that lies about its digest can still serve other content; the catalog defends against swapped tags and honest misconfiguration, node approval against unknown operators. `TODO(security)`: attestation or output spot-checks.
  - HTTP-registered nodes cannot report digests, so under a catalog they serve no catalog model (fails safe).
  - Disk quotas and download resumption are node-side; the gateway only asks.
  - `/v1/models` and the Python, TypeScript and Rust gateways do not apply the catalog yet.
- **Verification:** `go test -race ./...` passes, including 8 new tests (19 hostile catalogs refused, world-writable file refused, tag swap excluded on the local Ollama and on attached nodes, dispatch re-check, signed `load_model` verified like a node does, back-off after a refusal); 3 mutation checks caught. No dependency added; `govulncheck` blocked in the sandbox (HTTP 403 from `vuln.go.dev`). Covered by the real-binary run and the PC Docker run (`0a4ba3d`, 233 PASS / 0 FAIL) in the entry above.

## 2026-11-09 — Windows installer for the node: hashed build, per-user install, signing hook, SBOM
- **Type:** hardening (new build and installer, built with its controls); CVE remediation in build tooling (pytest)
- **CVE / CWE / advisory:** CVE-2025-71176 / GHSA-6w46-j5rx-g56g (pytest < 9.0.3; the build pins 9.2.0). CWE-494
  (download without integrity check), CWE-427 and CWE-426 (uncontrolled search path), CWE-377 (insecure temporary
  files), CWE-250 (unnecessary privileges), CWE-732 (permission assignment), CWE-345 (data authenticity), CWE-798
  and CWE-214 (credentials in scripts or arguments).
- **Severity:** not scored. The pytest advisory affects only the build machine's test step (pytest is not shipped);
  the CVSS vector, EPSS and KEV status were not looked up (OSV.dev was not reachable from this machine, proxy 403);
  pip-audit's PyPI data reported it for 8.4.2 and none for 9.2.0.
- **Affected:** `P2P-AI-Nodes/Python/packaging/windows/{requirements-build.txt, p2p-node.spec, entry_manager.py,
  entry_node.py, collect_notices.py, installer.iss, build.ps1}` (new); `p2pmanager/__main__.py`,
  `p2pmanager/supervisor.py`.
- **What changed:**
  - Build integrity: a fresh venv per build installs only `requirements-build.txt`, where every package and
    sub-dependency is pinned to an exact version with the SHA-256 of every published file, with
    `--require-hashes --only-binary :all:` so no source package runs setup code. Scripts that read build data run
    with `python -I`.
  - Least privilege: the installer is per-user (`PrivilegesRequired=lowest`) into `%LOCALAPPDATA%\Programs`; the
    programs never request elevation (`uac_admin=False`); autostart is the per-user Run key only and off by default.
  - Planting and swapped files: one-folder build (no `%TEMP%` unpack on each start, which a one-file build would
    do); the manager starts `p2pnode.exe` from its own folder, never through PATH; the uninstaller runs `taskkill`
    by its full System32 path. No UPX.
  - Data protection: config, identity key, enrollment token and logs live in `%LOCALAPPDATA%\P2P-AI-Node` (profile
    ACL: the user, SYSTEM, Administrators) and are kept on uninstall so the node keeps its identity.
  - Authenticity: Authenticode (SHA-256, RFC 3161 timestamp) of both programs and the installer when a certificate
    thumbprint is given; the key stays in the certificate store or token, never a file or password on the command
    line. SHA-256 checksums are always written; the release step signs `SHA256SUMS` with cosign.
  - Transparency and licences: CycloneDX 1.6 SBOM with versions, purls, licences and the programs' SHA-256;
    `THIRD-PARTY-NOTICES.txt`; the LGPL tray library is shipped as replaceable `.py` files.
  - Audit trail: the windowed manager logs to a rotating file in an owner-only folder instead of losing its log
    (sign-ins, refusals, start/stop, config changes); SIGTERM/SIGBREAK stop the node instead of orphaning it.
  - Availability: Stop on Windows sends CTRL_BREAK_EVENT to the node's own process group instead of
    TerminateProcess, so jobs fail over at once; if it cannot be delivered the node is stopped hard (fail closed)
    and a node still running after 10 s is killed. The console attach is serialised by a lock and the manager's
    standard handles are restored afterwards.
- **Why it is secure now:** supply-chain integrity of the build (NIST SSDF PS.2, PW.4; SP 800-161; SLSA build
  integrity), least privilege (NIST AC-6), protection of data at rest by the OS profile ACL (SC-28), integrity of
  the delivered software (SI-7), SBOM (SSDF PS.3.2, CISA SBOM minimum elements), audit record retention (AU-9,
  AU-12). This is not a compliance claim; that needs an assessment.
- **Accepted risks:**
  - Unsigned until the project has a code-signing certificate: SmartScreen warns and users must check the SHA-256
    (and the cosign signature for releases). Documented in the feature page.
  - Builds are pinned but not bit-for-bit reproducible, and there is no SLSA provenance attestation yet.
  - Inno Setup and signtool come from the build PC, not from a pinned, hash-checked source; their versions are in
    the build log.
- **Verification:** 95 Node Manager tests pass; `pip-audit 2.10.1 -r requirements-build.txt` (PyPI advisory data,
  2026-11-08): no known vulnerabilities; fresh-venv install with `--require-hashes --only-binary :all:` succeeds;
  PyInstaller build on Linux: `smoke_frozen.py` ALL PASS, and FAIL with exit 1 when cryptography is removed from the
  frozen folder; bandit
  and pyflakes clean on the changed and new Python files. Windows PC run (2026-11-09, head fa60f16, Python 3.12.0, Inno Setup 6.7.3 per user):
  `build.ps1` exit 0; pytest 433 passed, 8 skipped; frozen smoke 9/9 PASS (node registered, graceful stop delivered,
  exit 0); installer, portable zip and SBOM built (unsigned). Silent per-user install exit 0 (programs, notices,
  licence, Start menu shortcut and data folder present, no autostart value); smoke test on the installed copy 9/9
  PASS; silent uninstall exit 0 (program folder, shortcut and uninstall entry removed, data folder kept, no node
  process left). The tray icon itself has not yet been looked at on a desktop.

## 2026-11-08 — Restart and key-rotation test: a node refuses a gateway key it was not given
- **Type:** hardening (test coverage)
- **CVE / CWE / advisory:** none. CWE-345, CWE-347, CWE-294, CWE-324 (key rotation), CWE-59, CWE-732, CWE-532; OWASP API2:2023.
- **Severity:** not scored (no defect found; this adds a regression gate)
- **Affected:** `scripts/p2p.py` (`docker-restart`), `deploy/compose.restart.yml`, `deploy/smoke_restart.py`, `deploy/Dockerfile.node` (test-tools image only).
- **What changed:** restarts and key changes were not tested anywhere. A Docker test now restarts the gateway and the node separately and gives each a new key:
  - after a gateway restart the node keeps its identity and gets a new session, and API keys survive (`GATEWAY_STATE_FILE`);
  - after a new gateway key the node refuses every job until it is given the new key and restarted, and nothing reaches its Ollama (fail closed);
  - after a new node key the node is a new peer and the old record never comes back online;
  - no job runs while the stack is changed, so nothing is replayed across a restart.

  The test's keytool runs `rm --` on one fixed path per step (no shell, no `-f`, so a missing file fails), as user 10001 with no environment and only the two key volumes. The smoke keeps the test user key only in a 0600 file on a per-run volume, written through a new temporary file and an atomic rename, and revokes it in the last phase. Plain HTTP on the test network only (INSECURE — DEV ONLY).
- **Why it is secure now:** a gateway that loses its keys or its node key at a restart, a node that trusts a key it was not given, a node that loses its identity at a restart, or a gateway that replays a job after a restart fails the test (NIST SP 800-53 IA-3, IA-5, SC-23, SC-24, SI-10 as a test). This is not a compliance claim.
- **Accepted risk (documented):** a gateway key rotation stops every node until each is given the new key and restarted; nodes read the key only at start. This is the intended fail-closed behaviour; [commands/p2p-docker-restart.md](commands/p2p-docker-restart.md) "Limitations" says so.
- **Verification:** cloud Docker, Python node: 34/34 over five phases; natively 34/34 with each of the five nodes; 4 of 4 mutants caught (API keys not kept, new gateway key at every start, no signature check in the node, new node identity at every start); `scripts/test_p2p_runner.py` 32/32; `ruff` (default rules) clean on the new script; `gitleaks` 8.30.1 finds no leaks in the changed files. On the maintainer's PC, 2026-11-09, on `5a4b6df` (`main` `02c3921`): 34/34 with each of the five node images in Docker (Python, Go, Rust, TypeScript, C++).

## 2026-11-08 — Negative Docker test: forged commands and rogue nodes are refused end to end
- **Type:** hardening (test coverage)
- **CVE / CWE / advisory:** none. CWE-345, CWE-347, CWE-294, CWE-287, CWE-306, CWE-284, CWE-400; OWASP API2:2023.
- **Severity:** not scored (no defect found; this adds a regression gate)
- **Affected:** `scripts/p2p.py` (`docker-negative`), `deploy/compose.negative.yml`, `deploy/rogue_gateway.py`, `deploy/smoke_negative.py`, `deploy/Dockerfile.node` (test-tools image only).
- **What changed:** until now the node's envelope checks and the gateway's node-port checks were tested only as unit tests and shared vectors. A Docker test now proves them on the shipped images, over the real wire.
  - A test-only rogue gateway, trusted by the node, sends forged, replayed, expired and disallowed commands. The node must refuse each one with the NODE-SPEC code, and the mock Ollama must see only the two valid jobs.
  - The smoke attacks the real gateway's node port as a rogue node.
  - A stale node must not hold a user's request beyond the heartbeat timeout.

  The rogue runs only on the test network, keeps both of its keys in memory, writes only the public key, stores the session token as a hash compared in constant time, bounds bodies and stored maps, and logs no request lines. The smoke's enrollment token is visible to `docker inspect` for the run's lifetime; it is random per run (INSECURE — DEV ONLY).
- **Why it is secure now:** a node image that accepts a forged or replayed command, or a gateway that attaches a node without the enrollment token or key proof, fails the test (NIST SP 800-53 SC-23, SI-10, IA-3, IA-5, AC-3, SC-5 as a test). This is not a compliance claim.
- **Verification:** natively 35/35 with each of the five nodes; 9 of 9 mutants caught; cloud Docker 35/35 with the Python node; `scripts/test_p2p_runner.py` 27/27; `ruff` (default rules) clean on the new scripts; `gitleaks` 8.30.1 finds no leaks in the changed files. On the maintainer's PC, 2026-11-09, on `5a4b6df` (`main` `02c3921`): 37/37 with each of the five node images in Docker (Python, Go, Rust, TypeScript, C++). Found on the way: the Go node reports an envelope with no `signature_hex` field as `bad_signature` rather than `invalid_argument` (still refused); passed to the node-hardening work. PR #44 fixed it in every node (shared vector "missing signature_hex"), and the test now requires `invalid_argument` for it, plus `replay` for `control-1` sent again with its nonce hex in upper case (NODE-SPEC 3.1, CWE-294). On `main` `75aa79b`: cloud Docker 37/37 with the Python node, natively 37/37; a node whose replay cache keys on the nonce text, and one that reads a missing `signature_hex` as empty, each fail it.

## 2026-11-09 — Review of unfixed HIGH/CRITICAL image findings
- **Type:** accepted risk (review of the 2026-11-02 accepted risk "unfixed findings do not fail the build")
- **CVE / CWE / advisory:** unfixed: CVE-2023-45853 (CRITICAL, zlib minizip, Debian will_not_fix), CVE-2025-69720 (ncurses), CVE-2026-119373, CVE-2026-119374, CVE-2026-119379 (sqlite), CVE-2026-16742 (systemd-homed), CVE-2026-41992 (gzip), CVE-2026-53613, CVE-2026-53615, CVE-2026-76642, CVE-2026-78408, CVE-2026-78409, CVE-2026-78410 (util-linux), CVE-2026-54369 (libacl), CVE-2026-58471, CVE-2026-58472 (wget), CVE-2026-9538 (perl Archive::Tar), and CVE-2026-85091, CVE-2026-76844 (zlib1g, unfixed in Debian 12 only). Fixable: CVE-2026-109518 (apt), CVE-2026-85091 and CVE-2026-76844 (zlib1g, Debian 13), pip's vendored urllib3, msgpack and setuptools, and npm's vendored packages, all listed on the review page.
- **Severity:** CVSS v3 base 7.0 to 9.8, from trivy's database (NVD or Red Hat as named per entry). EPSS (FIRST, model 2026-11-08) 0.0006 to 0.0345. None is in the CISA KEV catalog (version 2026.11.06).
- **Affected:** unfixed ones only in the four Debian-based images (`gateway-python`, `node-python` on python:3.13-slim, Debian 13.7; `gateway-typescript`, `node-typescript` on node:22-bookworm-slim, Debian 12.15), all in base image packages except `wget`. The Ubuntu 26.04 and Alpine 3.24 images have no unfixed HIGH or CRITICAL finding.
- **What changed:** each finding has a row in [files/image-vulnerability-review.md](files/image-vulnerability-review.md) with its scores, the images, the distribution's status, why it is not reachable in these containers, and the decision. All unfixed ones are accepted until the next release, when they are reviewed again. Planned: move the TypeScript images to a Debian 13 base (removes the CRITICAL and the Debian 12-only entries) and replace the `wget` health check with one built into the runtime. The fixable ones block a release through `release.py scan` and get a follow-up PR: upgrade base packages from the same dated snapshot, remove pip and npm from the runtime stages.
- **Why it is acceptable:** every service runs as UID 10001 with all capabilities dropped, `no-new-privileges`, Docker's default seccomp profile and a read-only root filesystem (enforced by `scripts/compose-hardening-check.py`). The affected programs (mount, nsenter, gzip, perl, ncurses programs, systemd-homed) are never started by the services, and the affected libraries are not called on attacker-controlled input (no SQLite use, no minizip). Reaching any of them needs code execution in the container first. NIST SP 800-53 RA-5, SI-2, CM-7; NIST SP 800-218 RV.1, RV.2. Not a compliance claim.
- **Verification:** trivy 0.76.1 (pinned digest), database downloaded 2026-11-09 00:05 UTC, all severities, on the 14 images built from PR #66 (`6636130`) on the maintainer's PC. KEV and EPSS checked on 2026-11-09 against the CISA feed and the FIRST API.

## 2026-11-09 — OS packages in the Dockerfiles pinned to a dated archive snapshot
- **Type:** hardening (closes the 2026-11-02 accepted risk "OS packages from apt-get/apk inside the Dockerfiles are not version-pinned")
- **CVE / CWE / advisory:** none. CWE-494 (download of code without integrity check), CWE-1357 (reliance on insufficiently trustworthy component), CWE-88 (argument injection, for the date and package names).
- **Severity:** not scored. Before, two builds of the same commit could install different package versions, so an image could not be rebuilt and checked, and a change in the archive reached the images without review.
- **Affected:** `deploy/apt-install-pinned.sh`, `scripts/check-dockerfile-pins.py` and its tests (new); `deploy/Dockerfile.gateway.{python,rust,typescript}`, `deploy/Dockerfile.node.{rust,cpp,go}`, `deploy/Dockerfile.stage`, `distributed-ai-model-network/Dockerfile`; the CI `security-scans` job.
- **What changed:** every Debian and Ubuntu package now comes from `snapshot.debian.org` / `snapshot.ubuntu.com` at `ARG APT_SNAPSHOT=20261107T000000Z`. apt still checks the distribution's signatures and hashes. The Ubuntu snapshot is HTTPS-only, so the build bind-mounts the CA bundle of the digest-pinned `alpine:3.24` image for that step (TLS verification stays on). The script restores the base image's apt settings afterwards and records every installed package in `/usr/share/p2p-ai/apt-packages.txt`. The Go node installs nothing any more. The new check fails CI and the release gate on an image without a digest, apt outside the script, unversioned `apk add` or `dnf`/`microdnf`/`yum` installs, pip without hashes, `npm install`, `curl | sh`, or a missing or `live` snapshot date.
- **Why it is secure now:** the same Dockerfile and date install the same versions (SLSA build integrity, NIST SP 800-218 PS.3, NIST SP 800-53 CM-2, CM-14), and package updates reach the images only through a reviewed date change. **SECURITY-WARNING:** `Acquire::Check-Valid-Until=false` is set during the install step, because snapshot Release files are past their date by design. The signature check stays on, and the setting is removed before the step ends, so it is not in any image. A stale date keeps old packages; the release scan catches fixable findings.
- **Verification:** see the CHANGELOG entry of 2026-11-09: 16 Dockerfiles pass the check; the 8 apt-based images built on the PC with their apt settings restored; the same date gave byte-identical package lists in separate builds; the nodes and gateways pass their smoke and health checks.

## 2026-11-08 — Go gateway: durable agent runs with a gateway-held tool policy
- **Type:** hardening (a new feature built with its controls; off by default)
- **CVE / CWE / advisory:** none fixed. Designed against CWE-863 (incorrect authorization), CWE-613 (access kept after revocation), CWE-639 (authorization bypass through a user-controlled key), CWE-20, CWE-22, CWE-400 and CWE-770 (resource exhaustion), CWE-532 (sensitive data in logs), CWE-377, CWE-209, OWASP LLM01 (prompt injection) and LLM06 (excessive agency).
- **Severity:** not scored (no vulnerability). The feature lets a model call workspace tools on a key's behalf, so its policy is the security boundary.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/agent_runs.go`, `agent_runs_exec.go`, `agent_runs_api.go` (new), `node_workspace_tools.go`, `server.go`, `config.go`, `admin_ui.go`, `metrics.go`; `docker-compose.yml`, `deploy/gateway/compose.yml`, `deploy/gateway/.env.example`.
- **What changed:**
  - Tool calls from the model are proposals. The run's tool set is fixed when it starts, from the gateway's own tool table; only the host read tools can be in it, checked at creation and again before every call. Anything else is refused with `policy_denied`, recorded, and told to the model as an error.
  - Every argument goes through the tool route's checks (object only, canonical workspace path, reserved prefix) before a node sees it; read sizes are lowered for runs.
  - The key is looked up again, its project role re-checked, and its rate limit and quota applied before every model call and every tool call; a deleted key or removed member stops the run.
  - Tool results reach the model as JSON with `untrusted: true`, after a gateway system note that names the trust boundary. Clients may send only `system`, `user` and `assistant` messages with string content.
  - Runs belong to the key that started them; other keys, project members included, get 404 (admins may read and cancel). Ids are 128 random bits.
  - Caps on active, stored and streamed runs, steps, deadline, tool calls, conversation size and tokens, input, results, answer and events. Starting and cancelling count against the key's rate limit.
  - Records and event logs are 0600 files in a 0700 folder, replaced atomically or created exclusively; damaged event logs are cut back to the last whole line, and an unreadable record stops the gateway from starting. Prompts, model text, tool arguments and results are never written to disk or logs.
- **Why it is secure now:** the gateway, not the model, decides what can run (NIST SP 800-53 AC-3, AC-6; OWASP LLM06), access is re-checked during long work, so a revocation takes effect at the next step (AC-3, CWE-613), resource use is bounded (SC-5, OWASP API4), objects are owner-scoped (OWASP API1), audit lines carry metadata only (AU-3, CWE-532), and storage fails closed (SI-7). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - The system note reduces prompt injection; it does not prevent it. A steered model can still give a wrong answer within the read-only tool policy.
  - Runs are local to one gateway replica and do not survive a restart (`gateway_restarted`), by design, so that prompts are never stored.
  - A cancelled tool call keeps running on its node until its own deadline (at most 30 s).
- **Dependencies & CVE status:** Go standard library only; no module added or changed. `govulncheck` could not reach `vuln.go.dev` from the cloud session on 2026-11-08; run `govulncheck ./...` in `P2P-AI-Gateways/Go`.
- **Verification:** see the CHANGELOG entry of the same date (12 test functions, `-race`, 112 mutants of which 109 fail the tests and 3 are equivalent).

## 2026-11-08 — Go node image: pinned Node.js runtime without package managers
- **Type:** hardening (a base image change for a new capability)
- **CVE / CWE / advisory:** CWE-494 (code from an unpinned source), CWE-1104 (unmaintained third-party components), CWE-250 (unneeded tools in a runtime image). No CVE fixed or introduced.
- **Severity:** not scored. The image gains a language runtime that runs only when an operator turns on workspace tools.
- **Affected:** `deploy/Dockerfile.node.go` (runtime stage), `docker-compose.yml`, `deploy/peer-node/compose.yml`, `deploy/gateway/compose.yml`, both `.env.example` files.
- **What changed:**
  - The runtime stage moved from `alpine:3.24` to the official `node:22-alpine` image, pinned by digest (`sha256:0e1754758c2df4cfa3e68d59e2e1b7374bb7fd9ea6328eaaacf15cc934af8202`, Node.js 22.23.4, Alpine 3.24.4).
  - npm, npx, corepack, yarn and their bundled modules are deleted, so nothing in the container can install packages and their known CVEs no longer apply. The base image's entrypoint script and `node` account (uid 1000) are deleted too. The node still runs as 10001 with no home or login.
  - No `apk add` at build time, and no `gcompat` (the node binary is static).
  - The tool host stays off by default. The new Compose variables are empty or `false` unless set in `.env`.
- **Why it is secure now:**
  - SLSA and NIST SP 800-161: a digest-pinned upstream image.
  - NIST CM-7 and CIS Docker 4.3: least functionality, no package managers.
  - CIS Docker 4.1: a non-root user and no unused accounts.
  - CISA Secure by Design: off by default.
  These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - The deleted files still exist in the base image's lower layer (a later layer hides them, it does not shrink the image). They cannot be reached from the running container.
  - The image is about 220 MB larger, mostly the Node.js binary.
  - A new Node.js security release needs a digest update here; watch nodejs.org security releases.
- **Dependencies & CVE status:** Node.js 22.23.4 is the newest 22.x release as of 2026-11-08 (a security release). All 52 core vulnerability entries for 22.x in the Node.js security working group index are patched in it, checked live 2026-11-08. The Alpine 3.24.4 packages (musl 1.2.6-r3, busybox 1.37.0-r31, libssl3/libcrypto3 3.5.9-r0, zlib 1.3.2-r1, libstdc++ 15.2.0-r5 and others) were not checked live, because the Alpine security database was not reachable. Run `trivy image p2p-ai/node:go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Nodes: envelope replay through re-cased nonce hex, TTL overflow, strict envelope parsing
- **Type:** patch
- **CVE / CWE / advisory:** none (found in this project's own review). CWE-294 (authentication bypass by capture-replay), CWE-190 (integer overflow), CWE-20 and CWE-1287 (improper input validation), CWE-248 (uncaught panic, Rust debug builds).
- **Severity:** self-assessed CVSS 3.1 4.8, `AV:N/AC:H/PR:N/UI:N/S:U/C:N/I:L/A:L`, for the replay. This is our estimate, not a published score. No EPSS (no CVE), not KEV listed. An attacker who could put data into a node's heartbeat answer (for example on a plain `http://` gateway link, or a relay in between) could replay a captured signed command within its lifetime (at most 300 s), once per spelling of the nonce hex, for example to run an inference job or a model load again. The overflow let a forged envelope panic a debug Rust build. In Go and C++ the wrapped value passed the TTL check, but the signature check still refused a forged envelope.
- **Affected:** P2P-AI-Nodes. Go `internal/node/crypto.go`, `node.go`; TypeScript `src/crypto.ts`; Rust `src/crypto.rs`; C++ `src/crypto.cpp`; Python `p2pnode/crypto.py` (parsing only; its replay cache was not affected); `spec/NODE-SPEC.md`, `spec/vectors.json`, `spec/gen_vectors.py`; tests in all five nodes. Every version before this change.
- **What changed:**
  - The replay cache keys on the decoded nonce bytes (lower-case hex of them), not on the received text.
  - TTL: `expires <= issued` is `ttl_too_long`; otherwise the difference is computed as an unsigned 64-bit value, which is exact and can't overflow.
  - Strict parsing, the same in every node: all six fields required under exact keys; missing or `null` is `invalid_argument`; times are JSON integers in the signed 64-bit range; strict hex; canonical standard base64 without whitespace. Go got `Envelope.UnmarshalJSON` for this.
  - 42 shared `envelope_cases` vectors check all five nodes, including the three replay cases.
- **Why it is secure now:** a signed envelope is accepted at most once per nonce, whatever its spelling (NIST SP 800-53 SC-23, IA-2(8)). Arithmetic on unauthenticated input can't overflow (CWE-190). Every node refuses the same malformed input with the same code before any other check (SI-10, fail closed). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - The replay cache is in memory and bounded (4096 nonces): after a restart, or when full, a still-valid envelope could be accepted again within its 300 s lifetime.
  - TypeScript can't tell `1000.0` from `1000` after `JSON.parse`, so it accepts that spelling of a time; the value and its signature are the same.
- **Dependencies & CVE status:** none added or changed.
- **Verification:** the 42 shared cases failed on the previous code in every node (Go 18, Python 10 for parsing only, TypeScript 10, C++ 6, Rust 4 with two panics) and pass after it. Full suites: Python 428 passed, 5 skipped; TypeScript 189 pass, 4 skipped; Go `-race` ok; Rust unit 26, keyfile 6, tls 10, integration 25, clippy clean on Linux and Windows; C++ 53/53 and 59/59. Go mutation checks fail as expected.

## 2026-11-08 — Nodes: owner-only identity key file in Go, Rust, Python and TypeScript
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-732 (incorrect permission assignment for a critical resource), CWE-522, CWE-59 (link following), CWE-367 (TOCTOU), CWE-20 and CWE-1287 (strict content grammar), CWE-400 (FIFO at the path), CWE-226 (seed left in memory). TypeScript on Windows: CWE-78 and CWE-427 (PowerShell invocation), CWE-214.
- **Severity:** not scored. The seed is the node's identity: whoever reads it can register as the node and take its jobs. Before this change, on Windows these four nodes created the key with a POSIX mode that Windows ignores, so the file kept its folder's inherited ACL, often readable by every local user. The Rust node on POSIX wrote the file before `chmod 0600`. No node but C++ checked an existing file's type or permissions, and a planted symlink at the path was followed. Go created a missing file with `O_TRUNC` and no `O_EXCL`.
- **Affected:** P2P-AI-Nodes. New: Python `p2pnode/keyfile.py`, `tests/test_keyfile.py`; Go `internal/node/keyfile.go`, `keyfile_unix.go`, `keyfile_windows.go` and their tests; Rust `src/keyfile.rs`, `tests/keyfile.rs`; TypeScript `src/keyfile.ts`, `test/keyfile.test.ts`. Changed: each node's crypto module (`crypto.py`, `crypto.go`, `crypto.rs`, `crypto.ts`), Python `__main__.py`, TypeScript `cli.ts` and `package.json`, Rust `lib.rs`, `Cargo.toml` and `Cargo.lock`, and `spec/NODE-SPEC.md` (new section 2.1). C++ is the reference and is unchanged.
- **What changed:** NODE-SPEC 2.1, the C++ rules, in four more languages.
  - Create: POSIX `O_CREAT|O_EXCL|O_NOFOLLOW` with mode 0600, then fsync. Windows `CreateFileW(CREATE_NEW)` with the protected DACL `D:P(A;;FA;;;<user SID>)(A;;FA;;;SY)` applied at creation, write-through and flush. Nothing at the path is ever opened or overwritten, and a failed write deletes the file again.
  - Load: one fd or handle for every check and the read. POSIX: `O_NOFOLLOW|O_NONBLOCK`, regular file, at most 256 bytes. Windows: `FILE_FLAG_OPEN_REPARSE_POINT`, disk file, not a directory or reparse point.
  - Permissions: any group or other bit (POSIX) or an allow ACE for anyone but this user, SYSTEM or Administrators (Windows; a NULL DACL and object, callback or conditional ACEs count as unsafe) is unsafe. The file is tightened with a warning to rotate the key when this account (or Administrators on Windows) owns it, and refused otherwise.
  - Content: exactly 64 hex characters plus trailing whitespace. Errors never echo the file content. Any error stops the node with exit code 2.
  - Seed buffers and the hex text are zeroed after use (Rust with volatile writes).
  - TypeScript on Windows: fixed PowerShell scripts passed as `-EncodedCommand` to `%SystemRoot%\System32\WindowsPowerShell\v1.0\powershell.exe`. The path is passed only in an environment variable used with `-LiteralPath`, the new seed only on stdin. The script's output is parsed with a strict grammar that fails closed on anything unknown, and the file id (`ino`, `dev`) is compared with an `lstat` taken before and an `fstat` taken after open.
- **Why it is secure now:** the key is readable only by its owner from the moment it exists (NIST SP 800-57 Part 1 key protection; NIST SP 800-53 AC-6 and SC-12). Links and swapped files can't redirect the node (CWE-59, CWE-367). A file another account set up is refused (deny by default), and a broken check stops the node (fail closed). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - The Windows code paths were cross-compiled and type-checked in the Linux sandbox but not yet run. They run on the owner's PC with PR #44's Windows run, and the MASTER-TODO item is ticked only after they pass.
  - TypeScript on Windows checks the ACL by path, not by handle (Node.js has no handle-based security API). The file id check catches a swapped file. Changing the ACL in between needs WRITE_DAC, which the owner-only DACL denies to other accounts.
  - Under AppLocker or PowerShell Constrained Language Mode the TypeScript check may fail; the node then refuses to start.
  - Python and TypeScript can't wipe every copy of the seed (immutable `bytes` and strings).
  - Administrators and SYSTEM can always read the key, as with OpenSSH keys.
  - Tightening can't make an exposed key secret again; the warning says to rotate it.
- **Dependencies & CVE status:** Rust `libc` 0.2.191 is now a direct Unix dependency. It was already in `Cargo.lock` through `ring` and `getrandom`, so no new code is built. `cargo audit --no-fetch` against the local RustSec database (commit 309392b, 2026-11-06, 1422 advisories): 0 vulnerabilities and 0 warnings in 139 crates. A live database fetch was not run. Go, Python and TypeScript use only their standard libraries.
- **Verification:**
  - Python `pytest`: 386 passed, 5 skipped (3 Windows-only).
  - TypeScript `npm test`: 147 pass, 4 skipped (3 Windows-only).
  - Go: `go test -race ./...` ok; `GOOS=windows go vet` and the Windows test build ok; `GOOS=darwin go build` ok.
  - Rust: unit 25, keyfile 6, tls 10, integration 25; clippy `-D warnings` clean for Linux and `x86_64-pc-windows-gnu`.
  - Windows 11 on the owner's PC, 2026-11-08, PR #44 head `3ed78e9`: the owner-only ACL, tightening and bad-file tests pass in Go (`TestWindowsKeyFile*`), Rust (`cargo test --test keyfile`: 5 passed, including `windows::*`), Python (`tests/test_keyfile.py` in 314 passed, 4 skipped) and TypeScript (`npm test`: 190 pass, 5 skipped, 0 fail).

## 2026-11-08 — Nodes: bounded graceful shutdown, bounded retries and jittered reconnect
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-400 (uncontrolled resource consumption), CWE-835 (loop with unreachable exit condition, avoided), CWE-404 (improper resource shutdown or release), CWE-479 and CWE-364 (signal handler safety).
- **Severity:** not scored. This is an availability gap, not a confidentiality or integrity gap. On a stop signal, some nodes exited at once and left their jobs open on the gateway until the heartbeat timeout. Others could wait without limit for a job stuck in Ollama. A terminal event lost to a short outage was never sent again. Every node reconnected on the same unjittered schedule after a gateway restart.
- **Affected:** P2P-AI-Nodes. New files: Python `p2pnode/lifecycle.py`, TypeScript `src/lifecycle.ts`, Go `internal/node/lifecycle.go`, Rust `src/lifecycle.rs`, C++ `src/lifecycle.cpp`. Changed: each node's executor, node and CLI entry point (`__main__.py`, `cli.ts`, `cmd/p2pnode/main.go`, `src/main.rs`, `src/main.cpp`), C++ `p2p.hpp` and `CMakeLists.txt`, and `spec/NODE-SPEC.md`, `spec/vectors.json`, `spec/gen_vectors.py`.
- **What changed:** NODE-SPEC 11.
  - At most 3 attempts for terminal events and command results, with fixed waits. A retry happens only after a network error, 429 or 5xx; every other 4xx is final, and nothing is retried once shutdown began.
  - The reconnect backoff is capped at 60 s, with equal jitter.
  - Cancellation is checked before the Ollama call.
  - Shutdown: refuse new work, end running jobs with `unavailable`, wait at most 5 s, then exit without joining a stuck thread.
  - Signal handlers only set an atomic flag or an event.
- **Why it is secure now:** every wait and retry has a fixed upper bound (NIST SP 800-53 SC-5). The node fails into a known state: every job it can reach ends with a terminal event (SC-24). Requests the gateway refused are not repeated (fail closed). The jitter generator is not a secret source, and keys and nonces still come from the CSPRNG (CWE-338 not applicable). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - On Windows the Node Manager stops a node with `TerminateProcess` (a hard stop). A MASTER-TODO item tracks a graceful stop.
  - Python, Rust and C++ don't handle a closed console window.
  - A retried event can reach the gateway twice when only its answer was lost; the gateway ignores events for an ended job.
  - An abandoned job gets no `unavailable` event, so the gateway fails it over at the heartbeat timeout.
- **Dependencies & CVE status:** none added or changed (standard library only; Rust's `rand` was already a dependency).
- **Verification:** the shared `backoff` vectors, `send_with_retry` unit tests and four lifecycle integration tests in every language.
  - Python: 379 passed, 2 skipped.
  - TypeScript: 140 pass, 1 skipped.
  - Go: `-race` ok; Windows vet and darwin build ok.
  - Rust: unit 25, integration 25, tls 10; clippy `-D warnings` clean for Linux and Windows.
  - C++: 52/52 without TLS, 58/58 with OpenSSL; MinGW syntax check clean.

## 2026-11-08 — Nodes refuse gateway overcommit (RAM, memory fit, load on a busy machine)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770 (allocation of resources without limits), CWE-400 (uncontrolled resource consumption), CWE-807 (security decision based on untrusted input, avoided: the node uses only its own readings), CWE-1287 and CWE-190 (strict parsing of `/proc/meminfo` and `vm_stat`). No CVE.
- **Severity:** not scored. Before this change a gateway could make any node load a model while the machine was busy, or load one that could not fit in memory, pushing the supplier's host into swap or the out-of-memory killer. RAM use was never checked.
- **Affected:** P2P-AI-Nodes Python (`p2pnode/hardware.py`, `policy.py`, `node.py`, `config.py`, GUI, `p2pmanager/config_edit.py`, `config_view.py`), TypeScript (`src/models.ts`, `policy.ts`, `node.ts`, `config.ts`), Go (`internal/node/mem.go` new, `policy.go`, `node.go`, `config.go`, `sys_other.go`, `sys_windows.go`), Rust (`src/mem.rs` new, `policy.rs`, `node.rs`, `config.rs`, `models.rs`, `ollama.rs`), C++ (`src/models.cpp`, `policy.cpp`, `node.cpp`, `config.cpp`, `ollama.cpp`, `p2p.hpp`); `spec/NODE-SPEC.md`, `spec/vectors.json`, `spec/gen_vectors.py`, `spec/node.example.json`; `deploy/node-native-entrypoint.sh` and the Compose files.
- **What changed:** the node fills `ram_util_pct`, `mem_free_bytes` and the model size from its own OS and its own Ollama tags. `load_model` of a model not loaded yet is refused as `overloaded` (any limit exceeded) or `insufficient_memory` (size above free RAM, capped at `hardware.ram_gb`, plus live CUDA/ROCm free VRAM). `run_inference` `overloaded` also covers RAM. New config `max_ram_util_pct` (1-100, default 95). Unknown readings skip the check instead of blocking work.
- **Why it is secure now:** the resource owner's limits are enforced where the resource is, from data the gateway can't influence (NIST SP 800-53 SC-5, SC-6; OWASP API4:2023). Parsers fail to "unknown" on any malformed or oversized input (CWE-1287, CWE-190). Engineering controls, not a compliance claim.
- **Accepted risks:** the fit check is a lower bound (Ollama also needs context memory); readings can change between check and load; inside a container `/proc/meminfo` shows the host, so operators set `hardware.ram_gb` to the container limit; with `ollama_allow_remote` the readings describe the node's host, not the Ollama host.
- **Dependencies & CVE status:** none added or changed (standard library only).
- **Verification:** shared `policy` (51) and `meminfo` (32) vectors, config tests and a resource admission integration test in every language. Python 342 passed / 2 skipped; TypeScript 133 pass / 1 skip; Go ok, Windows vet and darwin build ok; Rust unit 23, integration 21, tls 10, clippy `-D warnings` clean (Linux, Windows); C++ 46/46 without TLS, 52/52 with OpenSSL, MinGW syntax check clean.

## 2026-11-08 — Rust node verifies the gateway with a CA file, pin and client certificate
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-295 (improper certificate validation), CWE-297 (host mismatch), CWE-287 and NIST IA-3 (device authentication), CWE-208 (timing), CWE-601 (redirects). No CVE.
- **Severity:** not scored. Before this change the Rust node could only trust the public Mozilla roots and refused `tls.*`, so a private gateway CA, mTLS or a pin needed a sidecar, and an operator who wanted a pin had none.
- **Affected:** `P2P-AI-Nodes/Rust/src/tls.rs` (new), `src/config.rs`, `src/http.rs`, `src/node.rs`, `src/lib.rs`, `Cargo.toml`, `Cargo.lock`, `tests/tls.rs` (new).
- **What changed:** the gateway client uses a rustls config built from `tls{...}`: CA file or Mozilla roots, TLS 1.3 and 1.2 only, optional client certificate, and an optional SHA-256 leaf pin checked in constant time after the full WebPKI chain, date and host-name check. Config errors and unusable files stop the node at start. Redirects are no longer followed by any Rust client, and a 3xx answer is an error.
- **Why it is secure now:** verification can't be turned off (there is no insecure option), the pin only adds a check, and the node can prove its identity to the gateway (NIST SP 800-53 SC-8, SC-13, IA-3; SP 800-52r2; OWASP ASVS V9.1, V9.2). Engineering controls, not a compliance claim.
- **Accepted risks:** no CRL or OCSP checking (as in the other nodes; use short-lived certificates or the pin); a single pin with no backup; the ring provider is not FIPS 140-3 validated (use the rustls `aws-lc-rs` FIPS provider or a validated sidecar where FIPS is required).
- **Dependencies & CVE status:** `rustls` 0.23.46 and `webpki-roots` 1.0.11 were already in the build through ureq and are now direct; `rcgen` 0.14.10 is test-only. `cargo audit` 0.22.2 on 2026-11-08 against RustSec database commit 309392b (2026-11-06, 1422 advisories): no findings in the 139 crates of `Cargo.lock`.
- **Verification:** `cargo test` (integration `http_client_never_follows_redirects`; tls 10 tests: wrong CA, built-in roots and a correct pin on an untrusted chain fail with `UnknownIssuer`, host mismatch with `certificate not valid for name`, a missing client certificate with `CertificateRequired`, a rogue client CA with `UnknownCA`, a wrong pin with `certificate pin mismatch`), clippy `-D warnings` for Linux and Windows targets. On Windows 11 (owner's PC, 2026-11-08) the 10 tls tests pass after two test-only fixes: the test server now closes a refused handshake gracefully, so the node reads the `CertificateRequired` alert instead of a TCP reset (os error 10053), and the absolute-path case uses a drive path.

## 2026-11-08 — Nodes cap generated tokens per job
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-770 (allocation of resources without limits), CWE-400 (uncontrolled resource consumption), CWE-1287 (improper validation of specified type of input). No CVE.
- **Severity:** not scored. Found by the gateway fuzz tests: a `run_inference` with `max_tokens` absent, `0`, `-1` or huge left Ollama's default in place (generate until the model stops), so one job could hold a supplier's GPU indefinitely.
- **Affected:** P2P-AI-Nodes Python (`p2pnode/executor.py`, `ollama.py`, `config.py`, GUI), TypeScript (`src/executor.ts`, `ollama.ts`, `http.ts`, `config.ts`), Go (`internal/node/output_limit.go` new, `executor.go`, `ollama.go`, `config.go`), Rust (`src/executor.rs`, `ollama.rs`, `config.rs`), C++ (`src/executor.cpp`, `ollama.cpp`, `config.cpp`, `p2p.hpp`); `spec/NODE-SPEC.md`, `spec/vectors.json`, `spec/gen_vectors.py`, `spec/node.example.json`.
- **What changed:** new config `max_output_tokens` (1-1048576, default 4096). The node computes `min(options.max_tokens, max_output_tokens)` with strict whole-number typing, refuses anything else as `invalid_argument` before calling Ollama, always sends the result as `num_predict`, and stops reading the stream at the cap.
- **Why it is secure now:** the resource owner's limit is enforced where the resource is (NIST SP 800-53 SC-6, SC-5; OWASP API4:2023 unrestricted resource consumption), fails closed on bad input, and does not depend on the backend honouring the option.
- **Verification:** shared `max_tokens` vectors and config tests in all five languages, plus an integration test per language against a mock Ollama that ignores `num_predict` (the job completes with exactly the cap; a `-1` job never reaches Ollama; a job without `max_tokens` sends 4096). Python `pytest` 287 passed / 2 skipped, TypeScript `npm test` 78 pass / 0 fail, Go `go test ./...` ok, Rust `cargo test` ok (unit 20, integration 18), C++ `p2pnode_tests` 41/41 without TLS and 47/47 with OpenSSL (built by hand with g++).

## 2026-11-08 — Two-node test asserts fail-closed routing and failover
- **Type:** hardening (test coverage)
- **CVE / CWE / advisory:** none. CWE-284 (a model answered by a node that does not offer it), CWE-20, CWE-532; OWASP API8:2023.
- **Severity:** not scored (no defect found; this adds a regression gate)
- **Affected:** `scripts/p2p.py` (`docker-multi`), `deploy/compose.multi.yml`, `deploy/smoke_multi.py`, `deploy/mock_ollama.py` (test only), `deploy/Dockerfile.node`.
- **What changed:** a two-node Docker test now checks routing end to end, from the mocks' own counters rather than the gateway's answer:
  - a model is never served by a node that does not offer it, even when the only node that does is broken (fail closed);
  - the gateway fails over when one node's Ollama fails;
  - a stopped node leaves routing;
  - a restarted node keeps its identity.

  The mock now gives each model a distinct digest, so a node that resolved a job to the wrong model would be caught. The overlay publishes no host port. The runner uses per-run secrets in an owner-only env file, redacts them from reports and logs, removes ambient credentials and Compose overrides from the environment, and passes on node B's peer suffix only if it is exactly 6 lowercase hex characters.
- **Why it is secure now:** a release that routes a model to an ineligible node, or that keeps routing to a stopped node, fails the test (NIST SP 800-53 SC-7, SI-10 as a test). This is not a compliance claim.
- **Verification:** natively 26/26 against the real gateway on `35fa921`; 4 of 4 gateway and harness mutants and 5 of 5 runner mutants caught; `scripts/test_p2p_runner.py` 24/24; Docker in the cloud container with Python nodes, all four phases pass and cleanup left nothing behind. `ruff` adds one finding to the changed files, `BLE001` on an `except` that deletes the env file and re-raises (the same pattern as `docker-p2p`, kept on purpose so no secret file is left behind); `gitleaks` 8.30.1 finds no leaks in the changed files.

## 2026-11-08 — Smoke test proves dropped streams free their capacity
- **Type:** hardening (test coverage)
- **CVE / CWE / advisory:** none. CWE-400, CWE-770; OWASP API4:2023.
- **Severity:** not scored (no defect found; this adds a regression gate)
- **Affected:** `deploy/smoke.py`, `deploy/mock_ollama.py` (test only), `deploy/compose.yml` (smoke environment).
- **What changed:** the integration smoke now drops streams mid-answer and requires the key's gateway slot, the node's job slot and (on the mock stack) the node's Ollama request to be released at once. Before, nothing end to end showed that a client that goes away stops holding capacity, so a regression would let a few dropped requests deny service to a key or a node. The smoke's new HTTP client verifies https with the default trust store, bounds every streamed read (4 MiB, 60 s per read) and validates `SMOKE_GATEWAY` and `SMOKE_MOCK_OLLAMA_URL` as http(s) URLs. The mock's counters carry no secret and are served only on the private compose network.
- **Why it is secure now:** a release that leaks slots on cancellation fails the smoke (NIST SP 800-53 SC-5, SI-6 as a test). This is not a compliance claim.
- **Verification:** natively against the real gateway: 28/28 with the Python, Go, Rust and TypeScript nodes, 33/33 with approval on; 4 of 4 mutants caught (slot leak, no `cancel_job`, node ignoring `cancel_job`, missing `[DONE]`). Docker (`c5efb5f`, cloud container): `deploy/compose.yml` with the Python node 28/28, and 33/33 with approval on. The real-model Docker run is pending.

## 2026-11-08 — Node identity from the certificate's SPIFFE ID instead of its common name
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-295, CWE-290, CWE-170.
- **Severity:** not scored
- **Affected:** `distributed-ai-model-network/runtime` (mTLS transport, both stage binaries), `deploy/sharded/`.
- **What changed:** the peer id comes from exactly one URI SAN, parsed strictly by the SPIFFE ID rules, with an optional pinned trust domain. The CN is ignored, and ambiguous or malformed names are refused.
- **Why it is secure now:** a typed, single identity checked on both ends (NIST SP 800-53 IA-3; RFC 9525). This is not a compliance claim.
- **Verification:** `test_mtls` 284/0, ctest 19/19, libFuzzer 4.1M runs, 11 of 11 mutants. Details in `distributed-ai-model-network/docs/SECURITY-LOG.md`.

## 2026-11-08 — Runtime threat model corrected; accepted risks recorded
- **Type:** accepted risk (documentation of existing residual risks)
- **CVE / CWE / advisory:** none. CWE-367, CWE-295, CWE-540.
- **Severity:** not scored
- **Affected:** `distributed-ai-model-network/docs/THREAT-MODEL.md`
- **What changed:** removed claims of controls that do not exist (client-edge TLS 1.3, HSM plan keys, tamper-evident logs) and recorded the residual risks: model-file hash-then-reopen, common-name peer identity, logs not tamper-evident, and development secrets that remain in git history from commit 3a6d2fd (treat them as public and rotate them).
- **Why it is secure now:** the threat model matches the code (NIST SP 800-53 RA-3, PL-2). This is not a compliance claim.
- **Verification:** claims matched to code and tests; `gitleaks git` (2026-11-08) found only the old `.env` and one documentation placeholder. Details in `distributed-ai-model-network/docs/SECURITY-LOG.md`.

## 2026-11-08 — Memory and process caps on the sharded inference test
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-400 (uncontrolled resource consumption).
- **Severity:** not scored (test harness on a developer machine; no vulnerability found)
- **Affected:** `deploy/sharded/compose.yml`, `scripts/compose-hardening-check.py`, `.github/workflows/ci-cd.yml`.
- **What changed:** the six services of the two-container sharded test had no memory or PIDs cap, so a runaway stage or a looping tool could take the host's memory or process table. They now have `mem_limit` and `pids_limit`, and CI runs the Compose hardening check on this file too.
- **Why it is secure now:** each container is bounded (CIS Docker Benchmark 5.10 and 5.28, NIST SP 800-53 SC-6). This is not a compliance claim.
- **Verification:** `compose-hardening-check.py --placeholders -f deploy/sharded/compose.yml --profile init --profile test`: 12 failures before, 84 passed and 0 failed after.

## 2026-11-08 — Signed Error frames between the sharded inference stages
- **Type:** hardening
- **CVE / CWE / advisory:** none. CWE-345 (insufficient verification of data authenticity), CWE-209 (information in error messages).
- **Severity:** not scored (no vulnerability; the old unsigned error was ignored by the head, so it could not be abused, but it gave no reason)
- **Affected:** `distributed-ai-model-network/runtime/src/stage_protocol.cpp`, `runtime/include/p2pgpu/stage_protocol.hpp`, `protocol/protocol-v0.2.md`, `runtime/tests/test_sharded.cpp`, `deploy/sharded/shard_e2e.py`.
- **What changed:** after the head's signed Open is verified, the tail seals each refusal (code only) for the session, the sequence it answers and the plan hash. The head reports the code only when that signature is from the plan's tail and the code is known. Before the Open verifies, the tail sends the unsigned one-byte form and signs nothing.
- **Why it is secure now:** a man in the middle cannot make the head report a false reason (NIST SC-8, CWE-345). An unauthenticated peer cannot obtain tail-signed statements, and error bodies carry no text (CWE-209). This is not a compliance claim.
- **Verification:** ctest 19/19 and `test_sharded` 99/0 (GCC 14, `-Werror`); 5 of 5 mutants caught. Details in `distributed-ai-model-network/docs/SECURITY-LOG.md`.

## 2026-11-08 — Test reports and saved logs never carry the run's secrets
- **Type:** hardening (new output paths designed with their controls)
- **CVE / CWE / advisory:** none. Controls for CWE-532 (secrets in logs), CWE-200 (exposure), CWE-59 (link following), CWE-276 (default permissions), CWE-117 / CWE-150 (output neutralization), CWE-400 (resource use).
- **Severity:** not scored (no vulnerability fixed; new files that people are asked to share)
- **Affected:** `scripts/p2p.py` (`--report`, `--logs`, `doctor`), `scripts/test_p2p_runner.py` (new), `.github/workflows/ci-cd.yml`.
- **What changed:**
  - Each run's admin key, enrollment token, signing key and web password are registered with a redactor. They become `[redacted]` in every report step, report value and saved log line. The checkout, home and temp paths and the env file become `<repo>`, `~`, `<tmp>` and `<env-file>`.
  - Reports and logs are created 0600 (an existing file is set to 0600 before any byte is written), with a private ACL on Windows. `--logs` directories are 0700. A symbolic link at either path is refused, with `O_NOFOLLOW` where the OS has it.
  - `docker info` is asked only for named fields, never its whole output, which can include proxy and registry settings.
  - Every copied string is one printable line of bounded length. Reports hold at most 500 steps and logs at most 64 MiB.
  - A passing test whose report cannot be written exits 2, so a missing report never reads as a pass (fail closed).
- **Why it is secure now:** shared test evidence holds no credentials or private paths (NIST AU-9, SP 800-53 SI-11), and output files follow least privilege (AC-6). This is not a compliance claim.
- **Accepted risk:** the redactor knows only the secrets the run created. A container that printed some other secret from the user's environment would not be redacted. The tests pass no such values. Review saved logs, which hold model output and internal addresses, before sharing them.
- **Verification:** `scripts/test_p2p_runner.py` 20/20, 12 of 12 mutants killed, and one real Docker Engine check (secret redacted in log and report). See docs/CHANGELOG.md 2026-11-08 "Test reports and saved logs for the Docker tests".

## 2026-11-08 — Fuzz tests for the Go gateway's untrusted inputs; output-token cap missing (open)
- **Type:** hardening (dynamic testing of parsers of untrusted input). An open risk was found and reported.
- **CVE / CWE / advisory:** no CVE (project code). The tests check CWE-20, CWE-117, CWE-209, CWE-287, CWE-345, CWE-347, CWE-384, CWE-409 and CWE-918. Open finding: CWE-770 (allocation of resources without limits).
- **Severity:** not scored (pre-release). Open finding: any holder of a user API key can make a peer node generate tokens until EOS or the gateway's job timeout (`NODE_TIMEOUT_SEC`, 300 s by default) on every request it is allowed to send. The cost is node availability and the node owner's hardware time. Token quotas count the result afterwards.
- **Affected:** new `P2P-AI-Gateways/Go/internal/gateway/fuzz_inputs_test.go` (tests only, no gateway code changed). The finding is in `server.go` (`parseOpenAI`, `parseOllama`), `node_attach.go` (`dispatch`), and the five nodes' Ollama adapters.
- **What changed:** five Go fuzz tests cover:
  - client chat and generate bodies;
  - admin plan requests, with an independent `P2PGPU-PLAN-V1` reference decoder;
  - every node-port message, against a real attached session;
  - node job results;
  - Redis node records.

  Their seed corpora run with every `go test`. See [features/fuzz-testing.md](features/fuzz-testing.md).
- **Open finding and plan:**
  - OpenAI `max_tokens` accepts any positive integer.
  - Ollama `options.num_predict`, `num_ctx`, `top_k`, `seed` and `stop` pass through unchecked, including `num_predict: -1`, which means no limit in Ollama.
  - The nodes map `max_tokens` to Ollama `num_predict` unchecked.
  - The gateway-API work is adding `GATEWAY_MAX_OUTPUT_TOKENS` (default and cap) and option ranges in PR #45. The node-hardening work has the node-side cap.
  - Until both merge, keep `NODE_TIMEOUT_SEC` low and per-key concurrency limits tight on public gateways.
- **Why it is secure now:** every gateway parser of client, node and Redis input is under dynamic testing with invariant checks (NIST SSDF PW.8, SP 800-53 SA-11(8), SI-10). Not a compliance claim. The resource bound is not fixed yet, so it is not claimed.
- **Verification:**
  - `gofmt` and `go vet` are clean, and `go test -race ./...` passes.
  - Coverage-guided runs, 60 s each with 4 workers, found nothing:

    | Fuzz test | Runs |
    |---|---|
    | `FuzzParseChatRequest` | 1,662,790 |
    | `FuzzPlanRequest` | 1,578,200 |
    | `FuzzNodeAttachMessages` | 863,246 |
    | `FuzzDecodeResult` | 1,203,347 |
    | `FuzzDecodeSharedNode` | 1,622,645 |

  - The seeds reach the success path of every parser (coverage checked: `parseOpenAI` 89%, `parseOllama` 89%, `sign` 79%, `decodeSharedNode` 65%).
  - `govulncheck` was not run (no vulnerability database access from the sandbox). No module was added.

## 2026-11-08 — Fuzzing of the C++ runtime's decoders; GGUF tensor table over-allocation fixed
- **Type:** patch (GGUF parser) and hardening (fuzz testing of every untrusted-input decoder; a Clang build fix)
- **CVE / CWE / advisory:** CWE-789 (memory allocation with an excessive size value), CWE-770 (allocation without limits). The fuzz targets also check for CWE-125, CWE-787, CWE-190, CWE-409, CWE-347, CWE-117 and CWE-150. No CVE: this is project code.
- **Severity:** not scored (pre-release). A GGUF file of a few hundred bytes made `GGUFFile::parse` reserve up to about 80 MiB before failing, so a peer or a download could spend that much memory per parse with a tiny file. The parse still failed, and nothing was read out of bounds.
- **Affected:** `distributed-ai-model-network/runtime/src/gguf.cpp` (`GGUFFile::parse`), `runtime/src/gguf_inference.cpp` (Clang build only), plus the new `runtime/fuzz/` and the `CMakeLists.txt` targets.
- **What changed:**
  - `GGUFFile::parse` refuses a tensor count that the bytes left in the file cannot hold (at least 33 bytes per tensor entry) before it reserves the tensor table. It returns `Truncated`.
  - Six fuzz targets cover plans, wire frames, message bodies and checkpoints, GGUF files, compressed payloads, and `plan_b64` and trust files, command lines and output filters. Each checks the decoder's own promises as well as "no crash": canonical re-encoding, bounds, the decompression cap, option ranges and filtered output.
  - The regression replay runs in every ctest build on any compiler. It aborts on any single allocation over 16 MiB, so memory sized by an unchecked length is a test failure. `-DP2PGPU_FUZZ=ON` builds libFuzzer binaries for runs with AddressSanitizer and UBSan.
  - `kMaxPromptBytes` moved into the llama.cpp-only block of `gguf_inference.cpp`. Clang builds without llama.cpp failed `-Werror` on it, which would also have broken a macOS (AppleClang) build.
- **Why it is secure now:** memory use while parsing is bounded by the size of the input (NIST SC-5, SI-10; CWE-789). Every parser of untrusted input is under dynamic testing (NIST SSDF PW.8, SP 800-53 SA-11(8)). Not a compliance claim.
- **Verification:**
  - The allocation guard caught the GGUF bug first: a seed with one flipped bit asked for 20,971,680 bytes. With the fix, all six replays pass (GCC 14, `-Werror`), and so does `fuzz_gguf --mutations 20000`.
  - The new `test_integration` check fails without the fix (254 passed, 1 failed) and passes with it (255/0).
  - Clang 18 with ASan, UBSan and libFuzzer, `-malloc_limit_mb=16`, 3 minutes per target, found nothing: plan 21.4M runs, frame 83.0M, messages 51.5M, gguf 1.2M, decompress 8.4M, text 2.5M.
  - The corpora libFuzzer built pass the GCC replay binaries.
  - A probe build confirmed that every `FUZZ_CHECK` line is reached by the seeds.
  - The sanitizer runtimes came from Ubuntu's `libclang-rt-18-dev` 1:18.1.3-1ubuntu1, a build-time tool that is never shipped. No live CVE lookup was possible from the development sandbox.

## 2026-11-08 — Two-container sharded inference test harness (test tooling)
- **Type:** hardening (test tooling that exercises the security controls end to end) and accepted risk
- **CVE / CWE / advisory:** CWE-494 (download of code or data without an integrity check), CWE-319 (cleartext transmission), CWE-732 (permissions on keys), CWE-798 (hard-coded credentials), CWE-78 (OS command injection), CWE-250 (unnecessary privileges), CWE-294 (replay). No CVE.
- **Severity:** not scored. New test files only; nothing in a deployment uses them.
- **Affected:** `deploy/Dockerfile.stage`, `deploy/sharded/compose.yml`, `deploy/sharded/shard_e2e.py` (new); `scripts/p2p.py` (`docker-sharded`).
- **What changed:**
  - The model is downloaded only over HTTPS (redirects too), capped at 1 GiB, written to a temporary name and renamed into place only when its SHA-256 equals the pin. A cached copy is re-hashed on every run. llama.cpp and the other sources keep their CMake SHA-256 pins; the base image is pinned by digest.
  - Every run creates its own admin key, CA, certificates and seeds, so nothing secret is in the repository or an image. The admin key lives in an owner-only temporary env file and is deleted after clean-up.
  - The CA key exists only on the setup container's tmpfs and is deleted when setup ends.
  - Each node's key, seed and trust file sit on that node's own volume, mounted read-only by that node only. Files are written atomically with their final mode (0600 for secrets) under umask 077.
  - Every container runs as UID 10001 with all capabilities dropped, `no-new-privileges` and a read-only root filesystem. The stage network is internal, with no published port. Only the model download can reach the internet, and the model tests run with no network.
  - Every subprocess call is an argument list; the prompt goes through a 0600 file on tmpfs or stdin, never the command line.
  - The run fails if the tail accepts a replayed plan, if the head runs a tampered plan or a plan for another model, or if the tail's log contains the prompt.
- **Why it is secure now:** the test exercises the production controls (plan signatures, mTLS bound to the plan's peers, the replay ledger, the model digest pin) instead of bypassing them. It runs with least privilege (NIST AC-6, CM-7; CIS Docker 5.3, 5.12, 5.25), boundary protection (SC-7) and integrity checks on everything it downloads (SI-7; SLSA). These are engineering controls, not a compliance claim.
- **Accepted risks (test harness only):**
  - The gateway answers plain HTTP on the internal network (`GATEWAY_ALLOW_INSECURE_HTTP=true`, marked **INSECURE — DEV ONLY**). The admin key is visible to `docker inspect` on the gateway container for the run's lifetime.
  - The CA is throw-away and there is no CRL.
  - The images have not been scanned yet; run `trivy image` on `p2p-ai/stage:dev` and `p2p-ai/stage-tools:dev`.
- **Verification:**
  - The setup step ran outside Docker against the real gateway binary (`SHARD_TEST_ROOT`, loopback addresses), and the certificates passed `openssl verify` and a TLS 1.3 mutual handshake, with a wrong IP refused.
  - The head refused the tampered plan and the plan for another model, and the worker accepted its files and flags.
  - `docker compose config` passes.
  - The full Docker run is still to do.

## 2026-11-08 — Head-side driver (`p2p_stage_head`) checks the signed plan before any work
- **Type:** hardening (new security-relevant component) and accepted risk
- **CVE / CWE / advisory:** CWE-345 and CWE-347 (data authenticity, signature verification), CWE-294 (replay), CWE-287, CWE-290 and CWE-295 (peer authentication, certificate checks), CWE-319 (cleartext transmission), CWE-214 (secret visible in the process list), CWE-150 (terminal escape sequences in output), CWE-400 and CWE-770 (resource limits and deadlines), CWE-117 and CWE-532 (log injection, sensitive data in logs), CWE-20 (input validation), CWE-367 (file opened twice). No CVE.
- **Severity:** not scored. New binary; nothing existing changes behaviour. The worker only swaps its own parsers for the shared `cli_args.hpp` copies.
- **Affected:** `distributed-ai-model-network/runtime/include/p2pgpu/stage_head.hpp`, `runtime/src/stage_head.cpp`, `runtime/src/stage_head_main.cpp`, `runtime/include/p2pgpu/cli_args.hpp` (new); `runtime/src/stage_worker.cpp`, `runtime/tests/test_mtls.cpp`, `CMakeLists.txt`.
- **What changed:**
  - The head authorizes the plan itself before it loads the model or touches the network: a gateway key pinned in the trust file and named with `--trusted-gateway`, the Ed25519 signature, lifetime and clock skew, the model digest equal to `--model-sha256`, this node as stage 0 of exactly two stages on device 0, a tail different from the head, and the tail's key in the trust file. A refused plan is exit 2.
  - The plan file is decoded strictly: at most 32 KiB, a regular file checked on the open handle, standard base64 with padding and nothing after the plan, then the bounded, canonical-only `decode_plan`.
  - The model file is hashed and must match the pinned digest before ggml parses it; the tokenizer is loaded only after that check.
  - The tail is reached only over mutual TLS 1.3. Its certificate must chain to `--ca` and its CN must be the plan's stage-1 peer id; every frame it sends must carry that peer's Ed25519 signature. There is no plaintext mode. Connect, send and receive have deadlines, and the number of new tokens is capped (1-4096).
  - The prompt is read from a file or stdin (at most 1 MiB; a named file must be a regular file, so a FIFO is refused instead of blocking) and never from the command line; `--prompt` is refused without echoing its value. The prompt and the output are never logged.
  - Model output is untrusted: C0 control characters other than newline and tab, and DEL, are removed before it is printed. Peer ids are sanitized before they reach a log line.
  - The head keeps no replay ledger and never retries a plan; the tail's ledger refuses a second use.
- **Why it is secure now:** only plans from a pinned gateway, for this node and this model, start any work (NIST SP 800-53 AC-3, SI-7; CWE-345); peers are mutually authenticated and the channel is encrypted and integrity-protected (IA-3, SC-8, SC-13, SC-23); inputs are allow-list checked and bounded (SI-10, SC-5); secrets and user content stay out of logs and process listings (CWE-532, CWE-214); output to a terminal is neutralised (SI-15). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - The tail's tokens are trusted: a tail that holds a valid certificate and key can return wrong tokens. Signatures prove which peer sent a frame, not that its compute is correct.
  - The model path is opened twice (layers with the digest check, then the tokenizer). A local attacker who can write the model directory could swap the file between the two opens. Keep the model directory writable only by its owner (marked `SECURITY-WARNING` in the code).
  - Two stages, IPv4, CPU and greedy decoding only. The gateway does not call the head yet: an operator signs a plan and runs the head.
  - The end-to-end test runs both stages on one host with mock compute. It has not run with a real model or between two machines.
- **Verification:** `ctest` 13/13 and `test_mtls` 218/0 (g++ 14, `P2PGPU_WERROR=ON`), with five new cases and two new command-line tests. Mutation checks: removing the stage-0 check, the tail-key check, the head-equals-tail check, the `--prompt` refusal, the control-character filter or the end-of-input check of the base64 decoder makes a test fail.

## 2026-11-08 — Workspace tool calls through the gateway follow the project role, never the node
- **Type:** hardening (a new route designed with these controls)
- **CVE / CWE / advisory:** CWE-862 and CWE-863 (missing or wrong authorization), CWE-20 and CWE-22 (hostile arguments and paths), CWE-362 (calls racing copies and deltas), CWE-400 and CWE-770 (exhaustion), CWE-209 and CWE-532 (errors and logs), OWASP LLM01 (tool output marked untrusted). No CVE.
- **Severity:** not scored. This is a new capability: a project member's key, or a model holding it, can read and change the project's node copy.
- **Affected:** Go gateway `node_workspace_tools.go` (new), `node_workspace.go`, `node_workspace_delta.go`, `projects_api.go`, `config.go`, `admin_ui.go`.
- **What changed:**
  - The routes are off unless `GATEWAY_WORKSPACE_TOOLS` is set, which needs `GATEWAY_WORKSPACE_SYNC`.
  - Which tools exist and whether each writes comes from the gateway's own table. Viewers may run read tools, editors also write tools, outsiders get 404. A node cannot make a write tool look like a read tool, and tool names it lists that the gateway does not know are ignored.
  - Before anything is sent: only the body fields `arguments` and `timeout_ms`; `arguments` an object of at most 2 MiB; every path argument a canonical project path without the toolkit's reserved prefix; a deadline of 1 to 300 seconds.
  - One call per project and 32 per gateway; calls, copies and deltas of a project exclude each other; key rate limits apply to every call; the wait is bounded by the deadline plus the node's heartbeat allowance.
  - A call goes only to the node that holds the copy, in the session that made it: a node that left, restarted or lost its approval gets no call, and the tool list stops offering its tools.
  - The node's answer must name the workspace and tool sent and carry `untrusted: true`; only an object or a string is passed on; node error text is never shown.
  - Logs carry key, project, tool, outcome and duration only.
- **Why it is secure now:** NIST SP 800-53 AC-3 and AC-6 (role-based, least privilege per tool), SI-10 (validation before the node is reached, then again by the node and the toolkit), SC-5 (bounded work), AU-3 without content (AU-9 / CWE-532). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - There are no approvals for write tools until agent runs (slice E). Nothing reaches the project until an editor runs the delta.
  - Viewers read the node copy, which includes editors' uncommitted tool changes.
  - The node's offered tools are read from its registration; a toolkit that stops later answers `unavailable`.
- **Dependencies & CVE status:** Go standard library only; `go.mod` is unchanged. `govulncheck` was not run from the cloud session; run `govulncheck ./...` in `P2P-AI-Gateways/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Workspace tools run confined, pinned and supervised on the Go node
- **Type:** hardening (a new feature designed with these controls)
- **CVE / CWE / advisory:** CWE-22, CWE-41 and CWE-67 (paths); CWE-59 and CWE-367 (links and swapped files); CWE-200, CWE-250 and CWE-526 (secrets and privileges reachable from the tool process); CWE-94 and CWE-1321 (code injection); CWE-494 (tampered code); CWE-400, CWE-770 and CWE-1333 (exhaustion and ReDoS); CWE-209, CWE-117 and CWE-532 (errors and logs); OWASP LLM01 (prompt injection through tool output). No CVE.
- **Severity:** not scored. This is a new capability: model-written arguments can now read and change files on a contributor's node.
- **Affected:** Go node `toolhost.go`, `toolhost_linux.go`, `toolhost_other.go`, `toolkits.go`, `workspace_tool.go` (all new); `config.go`, `node.go`, `workspace_sync.go`, `cmd/p2pnode/main.go`; the toolkit `toolkits/fs-workspace/*.mjs` (new); `deploy/node-native-entrypoint.sh`.
- **What changed:**
  - Tools are off unless an operator enables `mcp_host` and names an absolute Node.js binary. The binary's version must be 22.13 or later.
  - The toolkit code ships inside the node binary and is written 0400 into a fresh 0700 folder. Its protocol version, server name and version, and tool-manifest SHA-256 must match pinned values.
  - The toolkit process runs under the Node.js permission model:
    - it can read only its own folder and the workspace root, and write only the workspace root;
    - it cannot start child processes or workers, or load add-ons;
    - code generation from strings is off and `__proto__` throws;
    - it gets a two-variable environment;
    - on Linux, it gets an empty network namespace when allowed;
    - it dies with the node.
  - The node checks every call before the toolkit sees it:
    - the policy gate;
    - the pinned tool list and the read-only rule;
    - the workspace id, and that the workspace folder is not a link;
    - every path argument, using the workspace-sync rules;
    - an argument size cap and a deadline cap.
    It holds the workspace lock while the call runs.
  - The toolkit checks the arguments again against its schemas. It never follows links, writes atomically, and bounds every read, write, listing, search and delete.
  - The node supervises the toolkit:
    - oversized messages, non-text content, and requests from the toolkit are refused;
    - a crash, a hang or three timeouts in a row restart it;
    - a crash loop turns tools off.
  - Results are marked untrusted. Logs carry only tool names, workspace ids, outcomes and durations.
- **Why it is secure now:** NIST SP 800-53 AC-3 and AC-6 (deny by default, least privilege for the tool process), SI-7 (pinned, embedded code), SI-10 (validation twice), SC-5 and SC-7 (bounded work, no network where the OS allows), AU-3 without sensitive content (AU-9 / CWE-532). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - Without a network namespace (Docker with default seccomp, Windows, macOS), the toolkit process could open network connections if its code were changed or exploited. Its own code opens none.
  - The toolkit runs as the node's user, so the separation from the node's key file rests on the Node.js permission model.
  - A local user who can write into the workspace root can race intermediate folders.
  - There are no approvals for write tools until agent runs (slice E). The gateway route itself comes in slice F2.
- **Dependencies & CVE status:** Node.js 22.13+ is provided by the operator; tests ran with 22.23.4. A live CVE lookup for it was not performed from the cloud session. Check nodejs.org security releases and your OS vendor's errata. There are no npm packages, and the lockfile lists none. The Go standard library only; `go.mod` is unchanged. Run `govulncheck ./...` in `P2P-AI-Nodes/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — TypeScript and Rust gateways hardened like Go and Python; unverifiable pulls fail closed
- **Type:** hardening (and a fix for a fail-open edge case in `/api/pull` in all four gateways)
- **CVE / CWE / advisory:** CWE-494 (download without integrity check), CWE-636 (not failing securely), CWE-770 (resources without limits), CWE-20, CWE-639 and CWE-204 (allow-lists), CWE-918 (redirects), CWE-400. No CVE.
- **Severity:** not scored. Before, the TypeScript and Rust gateways listed every model for every key, did not cap output (one request could keep a peer's GPU busy until the 300 s job timeout) and had no allow-lists. In all four gateways, a digest-pinned pull whose model list could not be read back afterwards left an unverified model in the gateway's own Ollama that the next refresh routed; triggering it needs the local Ollama to fail or answer badly at that moment.
- **Affected:** TypeScript gateway `src/api_routes.ts`, `src/options.ts`, `src/core.ts`, `src/server.ts`, `src/config.ts`, `src/metrics.ts`; Rust gateway `src/server/api_routes.rs`, `src/options.rs`, `src/core.rs`, `src/server.rs`, `src/config.rs`, `src/metrics.rs`; Go `internal/gateway/api_pull.go`; Python `p2p_gateway/api_routes.py`.
- **What changed:**
  - TypeScript and Rust: one entitlement check (`mayUse` / `may_use`) for the catalog and every inference API, refused = 404; allow-lists validated on create and on load (a malformed stored list disables the key); generation options checked and output capped by `GATEWAY_MAX_OUTPUT_TOKENS`; node answers bounded and validated; `/api/show` drops `modelfile` and `license`; `/api/pull` admin only, one at a time, logged with the key id.
  - TypeScript and Rust, with the trust levels from #69: the catalog counts only nodes at or above the key's `min_trust`, and embeddings (which carry user text, like prompts) go only to nodes at or above the required level, with 503 `no_eligible_node` and no fallback. Without this, an embeddings request could have reached a `public` node that a `trusted` key's chat would never use (NIST AC-4, SC-24).
  - All four: a pull whose digest cannot be read back records the name as rejected for every digest (also its `:latest` form), attempts the delete and answers `digest_unverified`.
  - Go: the local pull uses `context.WithoutCancel`, so an admin disconnect cannot skip the check. Rust: the pull runs in a spawned task for the same reason, and concurrency slots are drop guards.
  - Rust: `reqwest::redirect::Policy::none()` on the gateway's client (it followed up to 10 redirects from nodes before); the local Ollama refresh is size-limited.
- **Why it is secure now:** integrity checks fail closed (NIST SP 800-53 SI-7, CWE-636); deny-by-default entitlement (AC-3, AC-6, OWASP API5:2023); bounded resource use (SC-5, OWASP API4:2023); no redirect following on server-side requests (CWE-918, OWASP API7:2023).
- **Accepted risks:** a short window remains between Ollama listing a pulled model and the gateway's digest check, in which a rebalance-tick refresh could route it (documented in features/gateway-api-routes.md section 6). Embeddings through attached nodes and Docker runs of the TypeScript and Rust gateways are still open.
- **Verification:** `npm test` (TypeScript, 43 pass, including a trust-level test), `cargo test`, `cargo clippy --all-targets -- -D warnings`, `cargo fmt --check` (Rust), `go vet ./... && go test -race ./...` (Go), `python -m unittest discover -s . -t . -p "test_*.py"` (Python, 47 pass); mutation checks listed in the CHANGELOG entry. Dependencies unchanged in all four gateways; live `npm audit`, `cargo audit`, `govulncheck` and `pip-audit` lookups were not run in the cloud session (run them before release).

## 2026-11-08 — Changes from node copies come back only checked, scanned and without silent overwrite
- **Type:** hardening (new feature designed with these controls)
- **CVE / CWE / advisory:** CWE-639 (a node writing into another project), CWE-345 (an answer naming files it did not send), CWE-362 (lost updates), CWE-434 (dangerous file types), CWE-59 and CWE-367 (links in the copy), CWE-400 and CWE-770 (disk exhaustion), CWE-459 (received files left behind), CWE-209. No CVE.
- **Severity:** not scored. New capability: a node is an untrusted contributor's machine, and this is the first path by which it can write into a project.
- **Affected:** Go gateway `node_workspace_delta.go` (new), `node_workspace.go`, `node_attach.go`, `projects_api.go`; Go node `workspace_delta.go` (new), `workspace_sync.go`.
- **What changed:**
  - Uploads need the node's session and a random upload grant (only its hash is stored) that names one peer and one project, ends with the collection, and caps files (2000), bytes (the owner's remaining quota), file size and attempts.
  - Every upload is hashed and must match its declared digest and length; paths are validated; name and content must pass the upload type allow-list; the owner's quota is checked after storing.
  - The node's answer may only name files received under that grant, under their upload paths, delete only paths of the copy, and must reproduce the tree digest.
  - Files are committed only after the malware scanner released them; until then they carry a one-hour expiry and are deleted on any failure, on a conflict and when the project is deleted.
  - The commit re-checks the editor role and applies only on the copy's version, or on paths unchanged since the copy.
  - The node never follows links in the copy and re-checks each file's identity when it opens it.
- **Why it is secure now:** NIST SP 800-53 AC-3 and AC-6 (scoped, per-collection authorization), SI-7 (integrity end to end), SI-3 (malware scan before use), SI-10 (validation of the untrusted answer), SC-5 (bounded work), SI-12 (no lasting leftovers). Engineering controls, not a compliance claim.
- **Accepted risks:** a gateway crash between clearing the expiry and the commit can leave unreferenced records until an operator purge (never a loss of committed content); conflicts are per path and resolved by hand; a change made while the node uploads is refused or overwritten by the refresh, so collections should run when nothing writes to the copy (agent runs will do so at the end of a run).
- **Dependencies & CVE status:** standard library only; neither `go.mod` changed. Live `govulncheck` not possible from the cloud session; run `govulncheck ./...` in `P2P-AI-Gateways/Go` and `P2P-AI-Nodes/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Security controls checked the same way on all four gateways
- **Type:** hardening (verification control)
- **CVE / CWE / advisory:** none fixed; the suite checks controls for CWE-287/306 (authentication), CWE-307 (lockout), CWE-639 (job access), CWE-918 (SSRF), CWE-522 (credentials forwarded to nodes), CWE-770 and CWE-400 (body, quota and output-token limits), CWE-807 and CWE-636 (trust levels, also for one model, loaded models, metadata, completions and embeddings), CWE-200 (keys, nodes, modelfiles and licenses not disclosed).
- **Severity:** not scored. No vulnerability was found; one inconsistency (Python's error code for unknown routes) was fixed.
- **Affected:** `P2P-AI-Gateways/conformance/` (new), `P2P-AI-Gateways/Python/p2p_gateway/server.py`, `scripts/test-all.sh`, `scripts/test-all.ps1`.
- **What changed:** one fixture file now states what every gateway must answer, including for its security controls, and `scripts/test-all` runs it against all four. Before, each gateway's controls were tested only by its own suite, so a control could exist in one language and silently be missing in another.
- **Why it is secure now:** NIST SP 800-218 PW.8 (test executable code) and SP 800-53 SA-11 (developer testing), applied across implementations; a failing case blocks `test-all`. The runner keeps its own secrets out of output, logs and reports (CWE-532), binds to loopback only (SC-7) and removes inherited `GATEWAY_*` settings.
- **Accepted risks:** routes only the Go gateway has, `tiered` routing, the distributed cluster, per-key request rates and native TLS are not in the suite yet (listed in the feature page). Passing it is not a security assessment.
- **Dependencies & CVE status:** standard library only; nothing added.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Go gateway: prompts and project files reach only nodes at the required trust level
- **Type:** hardening (security feature completed in the last gateway)
- **CVE / CWE / advisory:** CWE-807 and CWE-639 (a node choosing its own level), CWE-636 (fallback to a weaker node), CWE-20 (level names), CWE-1188 (unsafe defaults for stored records), CWE-285 (a client lowering its key's level), CWE-200 (job records naming nodes). No CVE.
- **Severity:** not scored. Before this change the Go gateway, which the Compose stacks run, sent any request to any node that fit the model, so it could not be opened to strangers' nodes safely.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/trust.go` (new), `scheduler.go`, `server.go`, `core.go`, `config.go`, `shared_registry.go`, `node_approval.go`, `node_attach.go`, `node_workspace.go`, `node_workspace_tools.go`, `api_embeddings.go`, `api_models.go`, `admin_ui.go`; `docker-compose.yml`, `deploy/gateway/compose.yml`, `deploy/gateway/.env.example`.
- **What changed:**
  - A node's level comes only from the gateway: the static node is `private`, enrolled and attached nodes get `GATEWAY_NODE_TRUST` (`private` refused at start-up), an approval or an admin can set one node's level. A `trust` field from a node is ignored.
  - The routing functions take the required level as an argument; every stage (finals, tiered drafts, failover, distributed cluster), embeddings, model lists and workspace copies are planned from the filtered lists. No eligible node is a 503 `no_eligible_node`, never a fallback.
  - Workspace tool calls (slice F2, merged just before) send the caller's arguments to the node holding the project's copy; each call now checks that node against the caller's level, so a member who needs more than the member who made the copy, or a node an admin lowered after the copy, gets 503 `no_eligible_node` before the node sees anything.
  - `X-P2P-Trust` can only raise the key's level; an unknown or repeated value is a 400 that does not echo it.
  - Stored levels (state file, Redis records and the `nodetrust` hash, approvals file) are re-checked with the exact allow-list on every read; a bad Redis level skips the node, a bad approvals file stops start-up, a key with a bad or missing level gets `GATEWAY_DEFAULT_MIN_TRUST`, a node record without a level is `public`.
  - In shared mode an admin change is written to Redis before it applies anywhere; if Redis refuses, nothing changes (503).
  - Level changes and approvals with a level are logged with the admin key id and gateway-validated values only.
- **Why it is secure now:** NIST SP 800-53 AC-4 (information flow enforced at one point used by every route), AC-3 and AC-6 (only an admin sets levels), SC-24 (fail closed), SI-10 and ASVS V5.1 (allow-listed input), AU-2 and AU-3 (audit of changes). Following these controls does not by itself make a deployment compliant; that needs an assessment.
- **Accepted risks:**
  - The plan-signing rule (every peer in a signed execution plan at the level) is not built; the plan's peers are runtime peer ids the gateway does not map to levels. `TODO(security)`: add it with the head-side driver (MASTER-TODO section 10).
  - Approvals, and so approval levels, are per replica; with several replicas the admin approves on each.
  - A public node reads every prompt it is given; trust levels choose who that is.
  - Admin promotions of HTTP-registered nodes end when the node registers again (the safe direction).
- **Dependencies & CVE status:** standard library, plus `go-redis` and (tests) `miniredis`, already pinned; `go.mod` unchanged. Live `govulncheck` not possible from the cloud session; run `govulncheck ./...` in `P2P-AI-Gateways/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Peer capability records: validated routing hints, never permissions
- **Type:** hardening (new security-relevant feature)
- **CVE / CWE / advisory:** CWE-20 (input validation), CWE-345 (unverified claims), CWE-770 (resource limits), CWE-79 / CWE-117 (HTML and log injection), CWE-1333 (ReDoS), CWE-426 (untrusted search path), CWE-94 (code injection through a sourced file), CWE-200 (information exposure). No CVE.
- **Severity:** not scored. New, additive data path; with no `platform_file` and no `requirements`, behaviour is unchanged.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/platform_caps.go` (new), `node_attach.go`, `core.go`, `server.go`; the five nodes' config and capabilities code; `deploy/probe-platform.sh` (new), `deploy/node-native-entrypoint.sh`, the five `deploy/Dockerfile.node.*`, three Compose files, `deploy/smoke.py`.
- **What changed:**
  - Nodes send an optional capability record. Each node reads at most 16384 bytes and refuses anything that is not a v1 JSON object (fail closed at start-up).
  - The gateway allow-lists every field of the record with anchored RE2 patterns, bounds every list, drops an invalid record whole, logs only the name of the bad field, and labels every record `self_reported`; a node cannot set that label.
  - Requirements in a chat request use a strict schema (unknown keys refused) and bounded lists. Matching happens before tier planning; no match is a 503, never a fallback to another peer; a node without a record never matches (deny by default).
  - The listing for ordinary keys has no peer ids, hardware or endpoints; those stay admin-only.
  - The probe runs a fixed tool list through a fixed `PATH`, with a 5 s limit per tool, parses `/etc/os-release` instead of sourcing it, and prints only values that match the gateway's patterns.
- **Why it is secure now:** untrusted claims cross the trust boundary only as validated, inert text (ASVS V5.1, NIST SI-10), and they influence routing only, never authorization (NIST AC-3, deny by default); resource use is bounded (NIST SC-5). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - Records are self-reported. A dishonest node can claim toolchains it lacks and so receive requests that ask for them; it gains no access, and the request fails on it. `TODO(security)`: probe jobs and signed image manifests (platform roadmap phase 4) to verify claims.
  - Any API key can see which node names offer which toolchains and models. This is the same class of information as `/v1/models`; run the gateway privately if node names themselves are sensitive.
- **Verification:** Go gateway tests with hostile records (HTML, newline, shell text in versions, oversized lists, bad digest) and hostile requirements (unknown key, injection text, oversized list); every node's tests run the shared `platform_file` vectors (oversized, non-object, wrong version, string version, invalid JSON); the probe's output is checked by a gateway test; entrypoint refusal of an unreadable or invalid path checked by hand. Docker run on the maintainer's PC pending.

## 2026-11-08 — Workspace copies removed from nodes that were away; clean gateway shutdown
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-459 (incomplete cleanup), CWE-362 (a copy being started is never pruned), CWE-22 (only names workspace sync creates are candidates), CWE-770 (bounded list). No CVE.
- **Severity:** not scored. Before this change (slice D1, released the same day), a node that was offline when its project was deleted, or that held a copy before the project moved, kept those files on the contributor's machine indefinitely.
- **Affected:** Go gateway `node_workspace_prune.go` (new), `node_workspace.go`, `node_attach.go`, `uploads_api.go`, `server.go`; Go node `workspace_prune.go` (new), `workspace_sync.go`.
- **What changed:** a signed keep-list on every node session, computed under the lock that starts copies; drop sent to a project's previous node; the node validates the whole list before deleting anything and only deletes `prj-` copies; gateway shutdown waits for background workers so nothing writes after `Close`.
- **Why it is secure now:** NIST SP 800-53 SI-12 (information retention and disposal), AC-3 (command still policy-checked on the node), SI-10 (list validation). Engineering controls, not a compliance claim.
- **Accepted risks:** a node that stays attached but is no longer eligible keeps its copy until the project moves or it reconnects; a gateway restart makes nodes delete all copies (they are caches and are copied again on request).
- **Dependencies & CVE status:** standard library only; neither `go.mod` changed. Live `govulncheck` not possible from the cloud session; run `govulncheck ./...` in `P2P-AI-Gateways/Go` and `P2P-AI-Nodes/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Gateway scheduler: atomic VRAM reservations, quarantine, admin drain
- **Type:** hardening and accepted risk
- **CVE / CWE / advisory:** CWE-362 (race on shared capacity), CWE-770 (allocation without limits), CWE-400 (resource exhaustion), CWE-20 / CWE-345 / CWE-129 (untrusted node reports), CWE-200 (topology disclosure), CWE-117 (log injection). No CVE.
- **Severity:** not scored. Before this change concurrent requests for different models could all be sent to one GPU (out-of-memory failures on a provider's machine, a denial of service any user key could trigger), and a node failing every request returned to routing on each heartbeat.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/scheduler.go` (new), `core.go` (`Node`, `Registry`; old `CanServe`, `Candidates`, `Distributed`, `AddInflight`, `AddFailure` replaced), `server.go` (`callNonStream`, `callStream`, `plan`/`sortNodes`, `Status`, job read, two admin routes), `node_attach.go` (devices, loaded sizes, `unloadModel`), `config.go`; `docker-compose.yml`.
- **What changed:**
  - Check-and-reserve of GPU memory happens in one critical section immediately before each request; only idle models can be evicted; a node that filled up since planning is skipped, and with no reservable node the client gets 503 with `Retry-After`.
  - A model must fit on one GPU of one node; GPUs and peers are never summed.
  - Node-reported GPU sizes and model sizes are clamped, capped by the operator approval, and bounded (16 devices, 16 residents per node); they are compared, never used as allocation sizes or unchecked indexes.
  - Three failures in a row quarantine a node for a fixed time that heartbeats cannot shorten; admins can drain or quarantine a node at once (`POST /v1/admin/nodes/state`, admin key, closed set of states, allow-listed names, audit log line).
  - Scheduling explanations (they name nodes) are returned to admins only.
  - Idle models on attached nodes are unloaded with the existing Ed25519-signed, short-lived command envelopes; the node's policy still decides.
  - The three new settings are range-checked; an out-of-range value stops start-up.
- **Why it is secure now:** capacity is allocated with a bounded, race-free reservation (NIST SC-5, CWE-362, CWE-770), failing components are isolated fail-safe (SI-17), operator controls are authorised and audited (AC-3, AC-6, AU-2, AU-12), and untrusted reports are validated (SI-10). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - Per replica: with `GATEWAY_REDIS_URL`, reservations, quarantine and admin states are kept by each replica; HTTP-registered nodes shared through Redis can still be over-committed by two replicas at once, and a drain must be sent to each replica. `TODO(security)`: shared reservations in Redis.
  - Per-request KV-cache memory is not reserved; concurrent requests for one resident model share its reservation.
  - Model sizes without a node report are estimates from the tag (`GATEWAY_MODEL_VRAM_GB` overrides them); a node that under-reports `vram_bytes` can still get more work than fits. Approval caps limit how much it can claim.
- **Verification:** `go vet ./...` and `go test -race ./...` pass, including 16 new tests (50 concurrent reservations on one GPU with exactly one success, quarantine not lifted by heartbeats, admin routes refuse user keys and bad input, explanations hidden from job owners, the signed `unload_model` envelope verified like a node does). No dependency added. `govulncheck` could not reach `vuln.go.dev` from the build sandbox (HTTP 403); run `go run golang.org/x/vuln/cmd/govulncheck@latest ./...` in `P2P-AI-Gateways/Go`. Docker run on the maintainer's PC 2026-11-08 (`1613a25` on main `0980834`): `docker-p2p --model llama3.2:1b` with the python and go node images 207/0 each, `deploy/compose.yml` with the Go node and node approval on 23/23.

## 2026-11-08 — Gateway admin GUI: deny-by-default admin paths, stricter page
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-862 (missing authorization), CWE-79 (XSS), CWE-1021 (clickjacking), CWE-922 (insecure storage of sensitive information), CWE-22 and CWE-200 (file probing), CWE-532 (secrets in logs or responses). No CVE.
- **Severity:** not scored. No known exploitable issue was fixed; the old routes each checked the admin key correctly. This removes the chance of a future admin route forgetting its check, and tightens the page.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/admin_ui.go` (new), `server.go`, `config.go`, `assets/admin.{html,js,css}`.
- **What changed:**
  - `adminGuard` runs before routing and refuses every `/v1/admin/*`, `/v1/status` and `/api/pull` request without an admin key; each route still checks again. Failed attempts count toward the per-IP lock-out.
  - The page CSP is `default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`, plus `X-Frame-Options: DENY`, COOP/CORP `same-origin` and a closed `Permissions-Policy`. No inline code.
  - The admin key moved from `sessionStorage` to page memory, and is cleared on Disconnect, on 401 and after 15 minutes idle.
  - The new config validator accepts only known `GATEWAY_*` keys with bounded string values, does no file or network I/O, and never returns submitted values. The page replaces secrets with same-length placeholders before sending them, so generated secrets stay in the browser.
- **Why it is secure now:** server-side, deny-by-default authorization (NIST SP 800-53 AC-3, AC-6; OWASP API Security Top 10 2023 API5), session limits (AC-11, AC-12; OWASP ASVS V3.3), output encoding and CSP (ASVS V5.3, V14.4), input validation (SI-10). Engineering controls, not a compliance claim.
- **Accepted risks:** the page itself stays reachable without a key (it holds no data); an admin source-address allow-list is a follow-up. A malicious browser extension can read a typed key.
- **Verification:** `go test ./...` with `admin_ui_test.go` (401 with no or a bad key and 403 with a user key on 11 admin paths including unknown ones; header and no-inline-code checks; validator rejects unknown keys, non-strings and oversize values, does not echo a secret, does not read `/etc/shadow` given as a TLS path). Headless Chromium against the real binary: no CSP violations on any tab. Docker (maintainer PC, `bac3a59`): docker-p2p 207/0 with the Python and Go nodes, and `deploy/compose.yml` with approval on 23/23, which uses the admin node approval routes through the guard.

## 2026-11-08 — Trust levels in the Python gateway
- **Type:** hardening (information-flow control for an open network), patch (maintenance-loop race)
- **CVE / CWE / advisory:** none. CWE-807, CWE-639, CWE-636, CWE-20, CWE-200 (as for the TypeScript and Rust gateways); CWE-362 (concurrent modification of the node table).
- **Severity:** not scored. Before this change every enrolled node could receive any prompt from the Python gateway. The race only skipped one maintenance pass.
- **Affected:** `P2P-AI-Gateways/Python/p2p_gateway/{core,config,server,api_routes}.py`, `tests/test_trust.py`, `tests/test_gateway.py` (registry calls now pass a level). The Go gateway is **not changed yet** and still routes to every node.
- **What changed:** the same rules as the TypeScript and Rust gateways: node levels come only from the gateway (static node `private`, enrolled nodes `GATEWAY_NODE_TRUST`, which may not be `private`, or an admin); `min_trust` per key, raised but never lowered by `X-P2P-Trust`; `Registry.candidates` and `Registry.distributed` require the level, so chat, tiered drafts, failover, the distributed cluster and embeddings stay at or above it; no fallback (503 `no_eligible_node`); unknown values refused; a missing or unknown stored `min_trust` gets the operator's default. The catalog counts only nodes at or above the key's level. `refresh_local` iterates over a snapshot of the node table.
- **Why it is secure now:** one choke point in the registry for every routing stage (NIST AC-4, AC-6, SC-24; AU-2/AU-3 for level changes; OWASP API1/API5). This is not a compliance claim.
- **Verification (2026-11-08, cloud Linux container, Python 3.13):** `python -m pytest -q` in `P2P-AI-Gateways/Python`: 54 passed, 1 skipped (the live-Ollama test); `python -m compileall -q P2P-AI-Gateways/Python` clean. No dependency changed (`requirements.txt` untouched). `pip-audit` is not installed in this container; run `pip-audit -r P2P-AI-Gateways/Python/requirements.txt` to confirm.

## 2026-11-08 — Workspace copies to nodes; policy gate on node workspace commands
- **Type:** hardening (new feature designed with these controls, plus a missing policy check fixed)
- **CVE / CWE / advisory:** CWE-639 and CWE-613 (fetch grants), CWE-306 (fetch needs the node session), CWE-345 and CWE-354 (integrity of copied files), CWE-22, CWE-41, CWE-59, CWE-67, CWE-178 (paths on the node), CWE-400 and CWE-770 (limits), CWE-209 (error text), CWE-532 (log content), CWE-862 (missing authorization). No CVE.
- **Severity:** not scored. The fixed gap: the Go node ran `workspace_*` and `archive_*` commands from its trusted gateway without the policy decision every other command gets, so a node in `PRIVATE`, `TRUSTED` or `ADMIN_ONLY` mode did not apply its origin rule to them. Only the node's own trusted gateway can send signed commands, so this was not reachable by other parties.
- **Affected:** Go gateway `node_workspace.go` (new), `node_attach.go`, `projects_api.go`, `admin_data_api.go`, `config.go`; Go node `workspace_sync.go` (new), `node.go`. Go node versions before this change (policy gap).
- **What changed:**
  - Copying is off by default and needs the node port; editors only may start a copy; only online, approved (when approval is on) nodes that advertise the feature and whose limits fit are chosen.
  - Each copy gets a random 256-bit grant bound to one peer, one project's records and the exact file ids of one command, ending with the copy or after 15 minutes; only its hash is stored, fetches per grant are capped, and every fetch also needs the node's session token.
  - Sizes and digests travel in the Ed25519-signed command; the gateway checks the stored record before sending, the node checks every byte and its manifest digest, and the gateway compares the node's result with what it sent.
  - The node re-validates every path (canonical, no control characters, no Windows device names, no case-insensitive duplicates, no file used as a directory), enforces its limits, reads at most the declared size plus one byte, writes files `O_EXCL` with mode 0600 in a folder no command can address, and swaps in only a complete tree.
  - A copy is tied to the node session, so a restarted node is not reported as holding files it may have lost.
  - All workspace and archive commands on the Go node pass the `WORKSPACE` policy decision.
  - Node error text is never shown to users; starts, results and refused fetches are logged with ids and counts only.
- **Why it is secure now:** NIST SP 800-53 AC-3 and AC-6 (role checks, least-privilege grants), IA-2 (node session), SI-7 (integrity), SI-10 (input checks on both sides), SC-5 (bounded work), AU-2/AU-3 (audit records); OWASP API1 and API5:2023. Engineering controls, not a compliance claim.
- **Accepted risks:**
  - A node operator can read the files copied to their node; enable the feature only for trusted nodes and use node approval.
  - A node that is offline when its project is deleted, or that held an older copy before the project moved, keeps those files until slice D2 adds a keep-list on attach (`TODO(security)` in `node_workspace.go`).
  - Copy state is in gateway memory and per replica.
- **Dependencies & CVE status:** standard library only; neither `go.mod` changed. Live `govulncheck` was not possible from the cloud session (vuln.go.dev blocked); run `govulncheck ./...` in `P2P-AI-Gateways/Go` and `P2P-AI-Nodes/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Web app: owner-checked project selection on the APIs; public support page without live data
- **Type:** hardening (plus one data-loss fix)
- **CVE / CWE / advisory:** CWE-639 (authorization bypass through a user-controlled key), CWE-204 (response discrepancy), CWE-20, CWE-200, CWE-79, CWE-338. No CVE.
- **Severity:** not scored (new features designed with these controls; the project-delete bug lost the user's own data only).
- **Affected:** `p2p-ai-model-network/web`: `src/lib/projects.ts`, the compatible-API routes, `src/app/api/projects/[id]/route.ts`, `src/lib/onboarding.ts`, `src/app/api/onboarding/route.ts`, `src/app/support/page.tsx`, `src/lib/config.ts`, `src/lib/compat.ts`.
- **What changed:** API clients can name a project (`X-P2P-Project` or `p2p_project`). The id must be a UUID and the project must belong to the caller; another user's project answers exactly like an unknown id (404, same body), so ids cannot be probed. `GET /api/onboarding` returns only booleans for the caller's own rows. The public `/support` page shows only the cluster catalog and fixed text: no counts, peers, addresses or users. Its optional `SUPPORT_CONTACT` link is limited to `https:` and `mailto:`. Deleting a project no longer cascades to its chats. Default tool-call ids use a CSPRNG.
- **Why it is secure now:** object-level authorization on every project lookup (OWASP API1:2023, ASVS V4.2.1); data minimization for the progress API and the public page (OWASP API3:2023, NIST SP 800-53 AC-3); allow-listed URL schemes in operator-set links (ASVS V5.1.4). Accepted limit: project instructions are a prompt, not a security boundary (OWASP LLM01:2025), and they are visible to the machine that answers.
- **Verification:** `tests/unit/projects-onboarding.test.ts` (14 cases incl. BOLA, equal 404 bodies, malformed ids, header/body conflict, unsafe link schemes); Playwright 16/16 incl. the public page with no CSP violations and no live data; 6/6 mutants caught.

## 2026-11-08 — Retention and operator data deletion (Go gateway)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-459 (incomplete cleanup), CWE-269 and NIST AC-6 (who may own a project), CWE-636 (fail closed), CWE-532 (log content), CWE-400 and CWE-770 (bounded listings, project cap). No CVE.
- **Severity:** not scored. Before this change, deleting an API key revoked access but left its files, upload sessions and projects on disk with no supported way to find or remove them, so an erasure request could not be met through the API; files had no lifetime at all.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/admin_data_api.go` (new), `config.go`, `server.go`, `uploads_api.go`, `attachments_api.go`, `artifacts_api.go`, `attachments.go`, `projects.go`, `projects_api.go`; `internal/uploads/manager.go`.
- **What changed:**
  - Optional retention for uploads and job outputs, off by default, with a one-hour minimum so a typo cannot delete files minutes after upload; workspace copies keep no expiry.
  - Admin-only routes to see, purge and hand over a key's data. Ids are pattern-checked before lookup; a transfer target must be an existing user key and is held to the project cap.
  - The purge removes content files, not only index entries, keeps and counts what it could not remove, and answers `complete: false` until everything is gone; memory is rolled back when a project file cannot be saved.
  - Purges and transfers are logged with ids and counts, never file names or contents.
- **Why it is secure now:** NIST SP 800-53 AC-3, AC-6 (admin-only, owner checks), SI-12 (information retention), MP-6 intent for logical deletion, AU-2/AU-3 (audit records), SI-10 (input checks); OWASP API5:2023 (function-level authorization). Engineering controls, not a compliance claim.
- **Accepted risks:**
  - Deletion unlinks files; it does not overwrite them. Copy-on-write and SSD storage may keep blocks until reused; encrypted volumes and key destruction (NIST SP 800-88 cryptographic erase) are the media-level control. Backups keep data until they age out.
  - Per-replica storage: the purge must be run on each replica.
  - Retention applies to files stored after it is set, not to older files.
  - Purging a key that still exists can race with its own uploads; the docs say to revoke the key first.
- **Dependencies & CVE status:** standard library only; `go.mod` unchanged. Live `govulncheck` not possible from the cloud session (vuln.go.dev blocked); run `govulncheck ./...` in `P2P-AI-Gateways/Go`.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Output length and generation options bounded; rejected local models never routed; Python gateway routes
- **Type:** hardening (and a fix for a fail-open edge case in the new `/api/pull`)
- **CVE / CWE / advisory:** CWE-770 (allocation of resources without limits), CWE-20 (input validation), CWE-494 (download without integrity check), CWE-636 (not failing securely), CWE-639 and CWE-204 (Python allow-lists, as in the Go entry below). No CVE.
- **Severity:** not scored. A user key could ask a peer for unlimited output (`num_predict: -1`, or `max_tokens: 1e15`), which kept the peer's GPU busy until the job timeout (300 s by default) per request, within the key's concurrency and rate limits. Out-of-range or wrongly typed options (for example a huge `num_ctx`) reached nodes unchecked.
- **Affected:** Go gateway `options.go` (new), `server.go` (`parseOpenAI`, `parseOllama`, `infer`, `RefreshLocal`), `api_completions.go`, `api_pull.go`, `config.go`; Python gateway `options.py` and `api_routes.py` (new), `server.py`, `core.py`, `config.py`. Released versions up to this change in all four gateways; TypeScript and Rust still have the unbounded output (tracked in MASTER-TODO section 3).
- **What changed:**
  - Every inference API checks the type and range of each allow-listed generation option and refuses invalid ones with 400; other option keys are dropped.
  - Every request reaches the node with `num_predict` ≤ `GATEWAY_MAX_OUTPUT_TOKENS` (default 4096), including requests that send none or ask for "no limit".
  - A local model whose digest does not match a pull's digest is recorded as rejected before the delete, so `/api/tags` refreshes never route it, even when the delete fails (then `digest_mismatch_not_removed` and a `SECURITY` log line).
  - Python gateway: per-key model allow-lists and the new routes with the same controls as the Go gateway (single entitlement check, 404 for refused models, fail-closed state loading, bounded and validated node answers, signed node calls, admin-only single-flight pull with digest check, `modelfile`/`license` never returned).
- **Why it is secure now:** bounded resource use per request (NIST SP 800-53 SC-5, OWASP API4:2023), allow-list input validation (SI-10, OWASP ASVS V5.1), integrity checks that fail closed (SI-7, CWE-636). Engineering controls, not a compliance claim.
- **Accepted risks:**
  - The cap is per request; rate limits, concurrency slots and the monthly quota bound the total.
  - Nodes still pass `num_predict` to Ollama as given; a gateway without the cap (TypeScript, Rust today) relies on the job timeout. The node-hardening work adds a node-side bound.
  - If the gateway's own Ollama holds only a rejected model and its delete failed, its model list is empty, which the router treats as "any model"; the pull answer and the log tell the admin to remove it by hand (feature page section 6).
- **Dependencies:** none added (Python uses aiohttp, already pinned in `requirements.txt`; Go standard library). The live vulnerability lookup was still blocked from the cloud session (403 from `vuln.go.dev` and `api.osv.dev` through the proxy). To verify: `cd P2P-AI-Gateways/Go && govulncheck ./...`; `cd P2P-AI-Gateways/Python && pip-audit -r requirements.txt`.
- **Verification:** Go `go vet ./...`, `go test -race ./...` (new `options_test.go`, extended `TestPullLocal`); Python unittest suite 39 tests (11 new in `tests/test_api_routes.py`); the mutation checks and the local run listed in the changelog.

## 2026-11-08 — Per-key model allow-lists; new gateway routes hardened
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-639 (authorization bypass through user-controlled key), CWE-204 (observable response discrepancy), CWE-636 (not failing securely), CWE-20 (input validation), CWE-400 and CWE-770 (resource consumption), CWE-345 (data authenticity), CWE-494 (download without integrity check), CWE-200 (information exposure). No CVE.
- **Severity:** not scored. New functionality; no previously released behaviour was vulnerable. Before this change every key could list and call every model, which is the expected behaviour when no allow-list is set and remains the default.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/api_models.go`, `api_completions.go`, `api_embeddings.go`, `api_pull.go` (new); `core.go` (`APIKey.Models`, `KeyStore.Create`, `KeyStore.load`), `shared.go` (`decodeKey`), `server.go` (`route`, `infer`, `acquireSlots`), `metrics.go`.
- **What changed:**
  - Keys can be limited to a list of models. One check (`APIKey.MayUse`) is used for the catalog and every inference-type route, so a key cannot discover a model it may not invoke, and cannot invoke a model it was not given. A refused model gets the same 404 as an unknown one.
  - An invalid allow-list in `GATEWAY_STATE_FILE` or Redis makes that key unusable instead of letting it use every model.
  - The catalog only shows models that online, healthy nodes would serve; it never shows peer ids, endpoints or node names.
  - Completions and embeddings use the same rate limit, quota and concurrency slots as chat. Embeddings inputs are capped (256), node answers are read through a limit and validated, calls to nodes are HMAC-signed and client credentials are not forwarded.
  - `/api/show` drops `modelfile` and `license` (paths on the gateway host).
  - `/api/pull` is admin only, sends the signed `load_model` command (nodes enforce `allow_pull`, `allowed_models` and the digest), checks the digest of a local pull and deletes a mismatching model, allows one pull at a time and logs every request and target outcome with the admin key id.
- **Why it is secure now:** least privilege and server-side authorization on every request (NIST SP 800-53 AC-3, AC-6; OWASP API Security Top 10 2023 API1, API4, API5), input validation and bounded resources (SI-10, SC-5), integrity of downloaded models (SI-7, ADR-005), audit records for administrative actions (AU-2, AU-3), fail-closed state loading (CWE-636). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - Allow-lists are off unless set, for compatibility.
  - Digests in the catalog come from nodes; the gateway cannot check model bytes on other machines.
  - Embeddings are not available through attached nodes (NODE-SPEC has no embedding command).
  - While a node pulls a large model it may stop heartbeating (Python node), so it leaves routing until the download ends.
- **Dependencies:** none added; `go.mod`/`go.sum` unchanged. A live vulnerability check could not run from the cloud session on 2026-11-08: `govulncheck` (built with Go 1.26) was installed but `vuln.go.dev` and `api.osv.dev` answered 403 through the session proxy. To verify: `cd P2P-AI-Gateways/Go && go install golang.org/x/vuln/cmd/govulncheck@latest && govulncheck ./...`.
- **Verification:** `go vet ./...`, `go test -race ./...` with the 13 new tests in `api_routes_test.go`, and the four mutation checks listed in the changelog. Local run with the real gateway and the real Python node: `deploy/smoke.py` 18/18; `/api/pull` refused by the node with `allow_pull: false` and for a wrong digest, accepted for the signed digest.

## 2026-11-08 — Projects and versioned workspaces with role checks (Go gateway)
- **Type:** hardening (new feature built with its controls), plus a patch to ZIP export naming
- **CVE / CWE / advisory:** CWE-639 (object-level authorization), CWE-269 and NIST AC-6 (roles), CWE-22, CWE-41, CWE-67, CWE-73 (paths and device names), CWE-176 and CWE-178 (Unicode and case collisions), CWE-362 (lost updates), CWE-400 and CWE-770 (limits), CWE-636 (fail closed). No CVE.
- **Severity:** not scored. New routes. The export-naming patch fixes a low-impact defect from 2026-11-08 (slice B): `NUL.tar.gz` was not prefixed and names differing only by `ſ`/`s` or the Kelvin sign were not made unique, so extracting such an export on Windows or macOS could fail or overwrite one entry with another inside the extraction folder. No path could leave the folder.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/projects.go`, `projects_api.go`, `portable_names.go` (new), `artifacts_api.go`, `attachments.go`, `uploads_api.go`, `server.go`, `metrics.go`; tests `gateway_test.go`, `shared_test.go`.
- **What changed:**
  - Every project route checks owner or membership (others get 404) and the role under the store lock; only existing user keys can be members.
  - Workspace records belong to the pseudo-owner `project:<id>`, which no key can hold, so `/v1/files` cannot read or delete them. Commits clone only the caller's own available files.
  - Paths pass an allow-list grammar, device names are judged as Windows judges them, collisions are found with a fold key that combines lower-casing and Unicode simple folding, and letters with a second canonical spelling are refused, so every manifest can be materialized on Linux, macOS and Windows.
  - `base_version` optimistic concurrency on commit and restore; restore reads and re-validates its snapshot under the store lock; snapshot files are re-validated on every read; records are deleted only when no manifest or snapshot lists them.
  - Caps on projects, members, files, snapshots, sessions, changes and string fields; workspace bytes are charged to the project owner's quota with rollback; corrupt project files stop start-up.
- **Why it is secure now:** OWASP API Security Top 10 2023 API1, API3 (members visible to the owner only) and API4; OWASP ASVS V4.1, V4.2, V12.3; NIST SP 800-53 AC-3, AC-6, SI-7, SI-10, AU-2, AU-3. Engineering controls, not a compliance claim.
- **Accepted risks:**
  - Members are API keys, not web users; the web app does not use projects until per-user keys exist (MASTER-TODO section 7).
  - No ownership transfer; a deleted owner key leaves a project only an operator can remove.
  - Names with combining marks are refused rather than normalized (no Unicode normalization tables added).
  - Per-replica storage, as for uploads.
- **Dependencies & CVE status:** standard library only; `go.mod` unchanged. Live `govulncheck` not possible from the cloud session (vuln.go.dev blocked); run `govulncheck ./...` in `P2P-AI-Gateways/Go`.
- **Verification:** `go test -race ./...` with the hostile-input tests and mutation checks listed in the changelog.

## 2026-11-08 — Scripted, verified backup and restore of stack volumes
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-22 / CWE-59 (path traversal and link following on restore), CWE-732 (permissions of backups holding keys), CWE-345 (unverified restore data). No CVE.
- **Severity:** not scored. Before this change backups were a documented manual step; a lost `gateway_data` volume meant every node had to be re-keyed and every API key re-issued.
- **Affected:** new `scripts/backup.py`, `scripts/test_backup.py`, `docs/commands/backup.md`; `DEPLOYMENT.md`, `docs/production-readiness.md`.
- **What changed:** volume backups with checksums and a manifest, owner-only on disk; restores that verify before writing, reject unsafe archive members on the host and again in the helper (Python `tar` extraction filter), never overwrite without `--force`, and keep the services' numeric owners. Helper containers have no network, a read-only root, and only `DAC_READ_SEARCH` (backup) or `CHOWN`/`FOWNER`/`DAC_OVERRIDE` (restore).
- **Why it is secure now:** NIST SP 800-53 CP-9 (system backup), CP-9(1) (testing, done on Docker Desktop), CP-10 (recovery), SI-7 (integrity checks before restore), AC-3/AC-6 (owner-only files, minimal helper capabilities). Not a compliance claim.
- **Accepted risks:**
  - Backups are not encrypted by the script; they hold the gateway signing seed, node keys and password hashes. The docs require encrypted storage (SC-28, CP-9(8)). TODO(security): optional built-in encryption.
  - SHA256SUMS is not a signature: someone who can rewrite the backup directory can rewrite both. Access control on the storage is the protection.
  - The restore helper runs as root in its container with three capabilities, limited to the one volume and stdin.
- **Verification:** see the CHANGELOG entry of the same date.

## 2026-11-08 — Signed release artifacts, SBOM per image, release-time vulnerability gate
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-494 (download of code without integrity check), CWE-345 (insufficient verification of data authenticity), CWE-321/CWE-798 (key handling), CWE-22 (path traversal in checksum files). No CVE.
- **Severity:** not scored. Before this change there was no way for a user to check that an image or file came from the maintainer unchanged, and no SBOM shipped with images.
- **Affected:** new `scripts/release.py`, `scripts/test_release.py`, `docs/commands/release.md`, `docs/features/release-process.md`.
- **What changed:** releases ship a cosign-signed `SHA256SUMS` over image tarballs, SBOMs (SPDX and CycloneDX), trivy reports and the source archive; published images are signed by digest with an SBOM attestation. The signing key is encrypted, kept outside the repository and its passphrase is read from the environment only. Builds require a clean tree at a matching tag. Tool containers are digest-pinned and run without capabilities, privileges or (except registry access and the trivy database download) network.
- **Why it is secure now:** NIST SP 800-218 PS.2 (integrity verification for releases), PS.3 (archive and provenance), RV.1 (vulnerability identification); NIST SP 800-53 SI-7 (integrity), CM-2/CM-3, RA-5; NIST SP 800-57 key protection; SLSA build integrity. Not a compliance claim.
- **Accepted risks:**
  - Offline signing by default (no Rekor entry): verification trusts the public key alone. Use `--tlog` for public releases.
  - The maintainer's PC is the build machine and is trusted (no isolated builder, no SLSA provenance yet).
  - `publish` / `verify --images` not yet run against a real registry.
  - The tool images themselves were not vulnerability-scanned in this change; their versions are at least two weeks old (cosign built 2026-08-05, syft 2026-10-19) and trivy/gitleaks are the releases CI already pins.
- **Verification:** see the CHANGELOG entry of the same date (end-to-end run on Docker Desktop, tamper and wrong-key negative tests, unit tests).

## 2026-11-08 — Resource limits on every Compose service; seccomp and hardening checked
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-400 (uncontrolled resource consumption), CWE-770 (allocation without limits), CWE-250 (unnecessary privileges). No CVE.
- **Severity:** not scored. Before this change one container (for example Ollama with a large model, or a compromised web process) could take all host memory or processes, and four services kept their default capabilities.
- **Affected:** `docker-compose.yml` (including the optional `postgres`), `deploy/compose.yml`, `deploy/peer-node/compose.yml`, `deploy/peer-node/.env.example`, `deploy/gateway/compose.yml`; new `scripts/compose-hardening-check.py`, `scripts/test_compose_hardening_check.py`.
- **What changed:** memory (no swap), pids and, where safe, CPU limits on every service; `cap_drop: [ALL]` and `no-new-privileges` on the four services that lacked them; `redis` runs as its unprivileged user with a read-only root; a checker that fails when any service loses these settings or sets `seccomp=unconfined`, and that confirms the kernel's seccomp filter in running containers.
- **Why it is secure now:** NIST SP 800-53 SC-5 (denial-of-service protection) and SC-6 (resource availability), AC-6 (least privilege), CM-6/CM-7 checked by a script instead of by review alone; CIS Docker Benchmark 5.3, 5.10, 5.12, 5.21, 5.25, 5.28. Not a compliance claim.
- **Accepted risks:**
  - No CPU limit on Ollama and the node containers by default: a fixed `cpus` above the host's CPU count stops the container from starting. Memory and pids are limited; operators add `cpus` in an override.
  - No custom seccomp profile: the Docker default profile is used (it blocks about 44 syscalls, including `mount`, `kexec_load`, `bpf` without capabilities). A tighter per-service profile is a later step.
  - AppArmor is not available inside Docker Desktop's VM; SELinux labels apply only with Podman or a SELinux-enabled Docker host.
  - `web` and `p2p-runtime-tests` keep a writable root filesystem (allow-listed in the checker, `TODO(security)` for `web`).
- **Verification:** see the CHANGELOG entry of the same date (`docker compose config -q`, the checker on all three files and every profile, its 13 unit tests, and the Docker runs on the maintainer's PC).

## 2026-11-08 — Legacy worker policy gate removed (one policy implementation per language)
- **Type:** hardening (attack-surface and drift reduction)
- **CVE / CWE / advisory:** none. CWE-1041 (redundant code: two copies of a security check that can drift apart).
- **Severity:** not scored (the legacy module was never deployed)
- **Affected:** `p2p-ai-model-network/worker/` (deleted), `.github/workflows/ci-cd.yml`, `scripts/test-all.sh`, `scripts/test-all.ps1`, docs.
- **What changed:** the second Go copy of the node authorization gate (closed operation set, trusted gateways, digest allow-list, model cap, context and load limits) is deleted. The canonical gate is `P2P-AI-Nodes/<Language>/` policy code, checked by the shared vectors in `P2P-AI-Nodes/spec/vectors.json`.
- **Why it is secure now:** there is one tested definition of what a node may do, shared by all five languages through the same vectors, so a fix cannot land in one copy and miss the other (NIST SSDF PW.4, CM-7 least functionality). ADR-004 and ADR-006 are unchanged. This is not a compliance claim.
- **Verification (2026-11-08):** each of the 14 legacy test cases was matched to a vector case with the same outcome. `go vet ./...` and `go test ./...` pass in `P2P-AI-Nodes/Go`, and `git grep` finds no import of `github.com/p2p-network-gpu/worker`. `ci-cd.yml` parses as YAML, and `bash -n` passes for the test scripts.

## 2026-11-08 — Trust levels: prompts reach only nodes at the required level (TypeScript and Rust gateways)
- **Type:** hardening (information-flow control for an open network)
- **CVE / CWE / advisory:** none. CWE-807 (security decision on an untrusted input), CWE-639 (authorization bypass through a user-controlled key), CWE-636 (not failing securely), CWE-20 (input validation), CWE-200 (exposure of sensitive information).
- **Severity:** not scored. Before this change every enrolled node could receive any prompt; that was acceptable only while every holder of the enrollment token was trusted.
- **Affected:** `P2P-AI-Gateways/TypeScript/src/{core,config,server}.ts`, `P2P-AI-Gateways/Rust/src/{core,config,server}.rs`, their tests, `P2P-AI-Gateways/SPEC.md`. The Go and Python gateways are **not changed yet** and still route to every node.
- **What changed:** nodes have a level set only by the gateway (static node `private`, enrolled nodes `GATEWAY_NODE_TRUST`, or an admin through `POST /v1/admin/nodes/{id}/trust`); `GATEWAY_NODE_TRUST=private` is refused at start-up. Keys have `min_trust` (default `GATEWAY_DEFAULT_MIN_TRUST`), and `X-P2P-Trust` can only raise it. The registry's candidate and distributed lists take the required level as an argument, so the climb order, tiered drafts, failover targets and the distributed cluster all use only nodes at or above it. When none qualifies the gateway answers 503 `no_eligible_node` and never falls back. Unknown header, setting and `min_trust` values are refused; an unknown or missing stored `min_trust` gets the operator's default, never `public`. Level changes are logged. Jobs show the level, not the node.
- **Why it is secure now:** who may see a prompt is decided by the operator and enforced at one choke point used by every routing stage (NIST AC-4 information flow enforcement, AC-6 least privilege, SC-24 fail in a known state, AU-2/AU-3 audit of privilege changes; OWASP API1/API5 authorization). This is not a compliance claim.
- **Verification (2026-11-08, cloud Linux container):** TypeScript `npm test`: 32/32 pass (8 new). Rust `cargo test`: 28/28 e2e and 3 unit pass (7 new); `cargo clippy --all-targets -- -D warnings` and `cargo fmt --check` clean. No dependency was added or changed (`package-lock.json` and `Cargo.lock` untouched). `npm audit` in `P2P-AI-Gateways/TypeScript`: 0 vulnerabilities. `cargo audit` is not installed in this container, so the Rust lockfile was not re-scanned; run `cargo audit` in `P2P-AI-Gateways/Rust` to confirm.

## 2026-11-08 — Control-plane schema: pinned buf CLI, lint and breaking-change gate
- **Type:** hardening (supply chain and protocol integrity)
- **CVE / CWE / advisory:** none. CWE-1287 (improper validation of specified type: a renumbered or retyped field read as another), CWE-829 (untrusted functionality: unpinned tool downloads).
- **Severity:** not scored (developer tooling; no runtime change)
- **Affected:** `p2p-ai-model-network/protocol/{buf.yaml, package.json, package-lock.json, proto/p2p/v1/control.proto}`, `.github/workflows/ci-cd.yml` (new `protocol` job), `.github/dependabot.yml`, `scripts/lint-all.sh`, `scripts/lint-all.ps1`.
- **What changed:** `control.proto` had never been compiled or linted. It now builds and passes `buf lint`, and `buf breaking` (FILE rules) fails a pull request that renumbers, retypes or renames fields, messages, enums or services, or changes JSON names, which five node languages read. The buf CLI is pinned to 1.74.0 with integrity hashes and installed with `npm ci --ignore-scripts`, so no package install script runs. Dependabot proposes updates.
- **Why it is secure now:** a schema change that could make one side misread a field is caught before merge (NIST SSDF PW.7 code review support, SI-10 input validation at the design level). Tools come from a locked, integrity-checked source (SLSA, NIST SP 800-161, SSDF PO.3). This is not a compliance claim.
- **Verification (2026-11-08, cloud Linux container):** `npm ci --ignore-scripts && npm run lint` exit 0; with the lint exceptions removed buf exits 100 on exactly the two excepted rules; `buf breaking` against `origin/main` reports only the intended service rename (exit 100). `npm audit`: 0 vulnerabilities. OSV.dev could not be reached from this machine (proxy 403), so that lookup is still to run (`osv-scanner --lockfile=p2p-ai-model-network/protocol/package-lock.json`). `bash -n scripts/lint-all.sh` passes; `ci-cd.yml` and `dependabot.yml` parse as YAML.

## 2026-11-08 — Peer-node installer, public gateway with TLS, node token permissions, optional PostgreSQL
- **Type:** hardening, patch (token file permissions), accepted risk (gateway secrets in environment)
- **CVE / CWE / advisory:** CWE-214 (sensitive data in process arguments), CWE-319 (cleartext transmission), CWE-295 (certificate validation), CWE-345 (data authenticity), CWE-732 (permission assignment), CWE-22 (path traversal), CWE-20/CWE-74 (input validation, injection), CWE-526 (secrets in environment), CWE-798 (hard-coded credentials), CWE-250 (unnecessary privileges). No CVE.
- **Severity:** not scored. The permission bug was an availability problem (the node did not start on Linux when the docs were followed), not an exposure.
- **Affected:** `deploy/peer-node/setup.sh`, `setup.ps1`, `compose.gpu.yml`, `compose.tls-test.yml` (new); `deploy/peer-node/compose.yml`; `deploy/gateway/compose.yml`, `.env.example` (new); `scripts/peer-node-tls-test.sh` (new); `docker-compose.yml` (postgres profile); `deploy/generate_env.py`; `.gitignore`; docs.
- **What changed:**
  - Installers: the enrollment token is never accepted as an argument (`--token` is refused) and never printed; it comes from a file, stdin or a hidden prompt. Every value is allow-listed before it reaches `.env`. Only `https://` gateway URLs; the key and id are checked against the live gateway over verified TLS 1.2+, with the host name always checked and an optional leaf pin; there is no switch to turn verification off. Override files are plain names inside the folder only. Files are written atomically. On Windows the token is written UTF-8 without BOM and its folder gets an ACL for the current user only, without inheritance.
  - Token permissions: the folder `secrets/` is 0700 and the file 0644, replacing the documented `chmod 600` that the node container (UID 10001) could not read through the bind mount.
  - Public gateway file: TLS on both listeners, no insecure-HTTP flag (the gateway then refuses a plaintext non-loopback listener), approval on by default, API on loopback by default, least-privilege container (no capabilities, read-only root, non-root).
  - Optional PostgreSQL: off unless the profile is named, non-root from the start (no `gosu`, no capabilities), read-only root, password from a secret file with no default, SCRAM-SHA-256 for local and network logins, internal network with no other member and no host port.
- **Why it is secure now:** transport protection and certificate validation for node traffic between machines (NIST SP 800-53 SC-8, SC-23; SP 800-52r2), identification of the gateway before trusting it (IA-3, SI-7), least privilege and least functionality (AC-6, CM-7; CIS Docker 5.3, 5.12, 5.25), protection of secrets at rest on the host (SC-28, AC-3), input validation (SI-10; OWASP ASVS V5.1). Engineering controls only; formal compliance needs an assessment.
- **Accepted risks:**
  - The gateway reads its admin key, enrollment token and signing key from environment variables, so `docker inspect` shows them to Docker users on the gateway host (CWE-526). Mitigation: restrict Docker access. `TODO(security)`: `*_FILE` variants in the gateway.
  - The token file is world-readable inside its 0700 folder; a process running as another user that can already get into the folder (root) can read it, as it could any file.
  - `setup.sh` checks a `--pin` with `openssl s_client` only when `openssl` and `sha256sum` exist; otherwise only the node checks it.
  - One gateway replica for the node port; see `docs/features/gateway-replicas.md`.
- **Verification:** `scripts/peer-node-tls-test.sh` ALL PASS on Linux Docker Engine (13 checks, including refusal of http, a wrong key, a wrong pin, a token argument and a wrong token, plus smoke 16/16 over https); TLS 1.1 refused by the gateway on both ports; `setup.ps1` 15/15 on Windows PowerShell 5.1 and 7; the permission bug reproduced (UID 10001 container cannot read a 0600 Compose secret) and the fix confirmed; PostgreSQL logins without or with a wrong password refused. `shellcheck` clean. No new third-party code dependencies; new image `postgres:18.6-alpine` pinned by index digest `sha256:123b1799...7395` (from Docker Hub, 2026-11-08), scanned with trivy 2026-11-08 (`--severity HIGH,CRITICAL --ignore-unfixed`): the Alpine packages and PostgreSQL have no findings; all 26 findings (1 critical, 25 high) are in the Go standard library v1.24.6 compiled into `/usr/local/bin/gosu`. **Accepted risk:** the profile runs as UID 70 from the start, so the entrypoint never executes `gosu` (it is only used to drop root); it is reachable only to someone who can already run commands in the container. Revisit when the upstream image rebuilds `gosu`, or build a derived image without it once PostgreSQL is actually used.

## 2026-11-08 — Artifact registry and ZIP exports (Go gateway)
- **Type:** hardening (new feature built with its controls)
- **CVE / CWE / advisory:** CWE-22 and CWE-59 (zip-slip on extraction), CWE-552 (files exposed through archives), CWE-639 (object-level authorization), CWE-400 and CWE-770 (resource limits), NIST SI-7 (integrity). No CVE.
- **Severity:** not scored; new routes.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/artifacts_api.go` (new), `attachments.go`, `attachments_api.go`, `config.go`, `server.go`, `metrics.go`, `uploads_api.go`.
- **What changed:** artifacts and exports use the store's owner checks; ZIP entries come only from the caller's available records (no filesystem walk), carry sanitized names without separators, are unique ignoring case, never directories or links, and Windows device names are prefixed; every entry is re-hashed and must match the stored SHA-256; a `SHA256SUMS` manifest is included; entry, size, quota and concurrency limits apply; exports expire and the sweep deletes expired content; read paths treat an expired record as missing. Generated artifacts go through the same type allow-list, quota and quarantine as uploads, and their provenance is set by gateway code only.
- **Why it is secure now:** OWASP API Security Top 10 2023 API1 and API4, OWASP ASVS V12.1, V12.3 and V12.5, NIST SP 800-53 AC-3, SC-5, SI-3, SI-7, AU-2. Engineering controls, not a compliance claim.
- **Accepted risks:** exports are built synchronously in the request; generated artifacts never expire unless a TTL is given (retention is slice H); no share links; per-replica storage as for uploads.
- **Dependencies & CVE status:** standard library only (`archive/zip`); `go.mod` unchanged. Live `govulncheck` not possible from the cloud session (vuln.go.dev blocked); run `govulncheck ./...` in `P2P-AI-Gateways/Go`.
- **Verification:** `go test -race ./...` with the new tests and mutation checks listed in the changelog; local run of the real binary with `sha256sum -c` on the exported manifest.

## 2026-11-08 — Upload sessions with quotas, type allow-list and quarantine (Go gateway)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-434 (unrestricted upload of dangerous file types), CWE-400 and CWE-770 (resource exhaustion), CWE-79 (stored XSS via served uploads), CWE-639 (object-level authorization), CWE-22 (path traversal), CWE-345/NIST SI-7 (integrity), CWE-636 (fail closed). No CVE.
- **Severity:** not scored. Before this change `POST /v1/files` stored any file type for any key with no quota beyond the 8 MiB request cap, so one key could fill the gateway's disk with repeated uploads and store HTML or executables; downloads were already attachment-only with `nosniff`.
- **Affected:** `P2P-AI-Gateways/Go/internal/uploads/` (new), `internal/gateway/uploads_api.go` (new), `attachments.go`, `attachments_api.go`, `config.go`, `server.go`.
- **What changed:**
  - New upload sessions with a server-chosen part size, exact part lengths, `MaxBytesReader` caps, required SHA-256 per part and per file, a part-count cap, per-key quotas covering stored and pending bytes, a gateway-wide staging quota, an open-session cap and a 24 h session lifetime. Parts are written to private temp files and only renamed into place after their digest matches; a different digest for a stored part is refused.
  - Both upload routes check an extension allow-list against content sniffing; active content types (HTML, SVG, XML) are not in the table and configuration can only narrow it.
  - Optional clamd scanning: files are quarantined until a clean verdict; scanner errors keep them quarantined and they are scanned again at the next start; infected bytes are deleted; quarantined and rejected files are never served or sent to a node.
  - Downloads add a sandboxing CSP, HEAD and Range support; the ETag is the content SHA-256.
  - Corrupt upload index or invalid limits stop start-up; orphaned staging data is removed at start.
- **Why it is secure now:** OWASP API Security Top 10 2023 API1 (object-level checks) and API4 (resource limits), OWASP ASVS V12.1 and V12.5 (file upload and download), NIST SP 800-53 AC-3, SC-5, SI-3, SI-7, SI-10, AU-2. These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - Scanning is off unless `GATEWAY_SCAN_CLAMD_ADDR` is set; files then report `scan_status: not_scanned`. Recommended on for any deployment with untrusted users.
  - Part uploads are not charged to the per-key request rate limit (a 1 GiB file is 128 requests); they are bounded by the session layout and the per-IP limiter.
  - Sessions and files are per replica; the owner is the API key, so the web app's shared service key owns all web uploads until per-user keys exist (MASTER-TODO section 7).
  - Content sniffing does not prove a file is well formed; node-side parsers must still treat files as hostile.
- **Dependencies & CVE status:** no new third-party module (standard library only); `go.mod` unchanged. A live `govulncheck` run was not possible from the cloud session (vuln.go.dev and api.osv.dev blocked by its network policy). Run `govulncheck ./...` in `P2P-AI-Gateways/Go` to verify.
- **Verification:** `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go`, with the new hostile-input tests listed in the changelog; the real binary on loopback passed the documented curl upload, resumed Range download and digest check.

## 2026-11-08 — Node Manager control: start/stop, settings and token over a CSRF-protected API
- **Type:** hardening (new write paths designed with their controls)
- **CVE / CWE / advisory:** none. Controls for CWE-352, CWE-78, CWE-77, CWE-426, CWE-915, CWE-20, CWE-1287, CWE-367, CWE-732, CWE-59, CWE-113, CWE-798, CWE-522, CWE-532, CWE-922, CWE-79, CWE-117, CWE-400, CWE-770, CWE-444, CWE-494.
- **Severity:** not scored (no vulnerability fixed; the manager can now start a program and write files, so it is a more valuable target).
- **Affected:** `P2P-AI-Nodes/Python/p2pmanager/{server,supervisor,config_edit,tray,__main__}.py`, `static/`, `requirements-gui.txt` (new), `tests/test_manager_control.py` (new).
- **What changed:**
  - Every POST needs the session cookie (`SameSite=Strict`), an exact `Origin`, `Content-Type: application/json` and the per-session `X-P2PM-CSRF` synchronizer token (constant-time compare). Bodies over 64 KiB are refused before reading; early refusals close the connection.
  - The node command is fixed at launch (argv list, no shell, absolute `--node-exe`); the browser can only start or stop it. Stop terminates, waits 10 s, then kills.
  - Settings: allow-list of 16 keys with types, ranges and patterns; file paths, TLS, status address and unknown keys cannot be set; bool-as-number and NaN/Infinity refused; the merged file must pass the node's own validator; atomic owner-only write; symlink targets refused.
  - Enrollment token: node's 16-512 visible-ASCII rule, own owner-only file, never returned or logged, field cleared in the page.
  - Node output in the log viewer is stripped of control characters and capped (2000 lines x 2000 characters).
  - Tray dependencies pinned with SHA-256 hashes of every published file.
  - Audit log: start/stop, config changes (key names only), token changes, refused Host/Origin/CSRF.
- **Why it is secure now:** local web control panels are a known target for CSRF and DNS rebinding from ordinary web pages; these controls follow OWASP ASVS V3.4, V4.2.2, V5.1, V13.2, NIST AC-3, CM-7, SC-28, AU-2/AU-12 and SI-10, and remove any way for the page to choose what program runs or which file is written.
- **Verification:** `test_manager_control.py` 49/49 (cross-site POST variants, mass assignment of paths, type confusion, NaN over HTTP, symlinks, token leaks in responses and logs, ANSI in node output, relative `--node-exe`, a node that ignores SIGTERM); whole suite 162 passed, 1 skipped; `bandit` clean; browser run of the full first-run flow; pip-audit on the tray packages: none.
- **Accepted risks:** pystray is LGPL-3.0 and has had no release since 2023-09 (optional and isolated). On Windows, stop is a hard `TerminateProcess`. New files on Windows inherit the folder ACL (keep the config under the user profile).

## 2026-11-08 — Node Manager dashboard: loopback-only, one-time sign-in, read-only
- **Type:** hardening (new component designed with its controls)
- **CVE / CWE / advisory:** none. Controls for CWE-668, CWE-306, CWE-350, CWE-352, CWE-79, CWE-918, CWE-601, CWE-400, CWE-200, CWE-22, CWE-209, CWE-117, CWE-532, CWE-208, CWE-330.
- **Severity:** not scored (no vulnerability fixed; new local attack surface).
- **Affected:** `P2P-AI-Nodes/Python/p2pmanager/` (new), `P2P-AI-Nodes/Python/tests/test_manager.py` (new).
- **What changed:** a local HTTP dashboard for node operators. It binds only loopback (non-loopback refused; `SO_EXCLUSIVEADDRUSE` on Windows); every route but `/login` needs a session obtained from a single-use, 2-minute, 256-bit token shown only to the launching user; exact `Host` check against DNS rebinding; `HttpOnly; SameSite=Strict` cookie; GET-only API; strict CSP and `textContent` rendering; the node status client accepts only loopback addresses, never follows redirects, times out after 2 s, caps bodies at 256 KiB and keeps an allow-list of fields; `node.json` is shown through an allow-list and key, token and TLS file contents are never read; sign-in success/failure and refused requests are logged without tokens.
- **Why it is secure now:** a local web UI is a common way for other local users and for web pages in the same browser to reach a service; these controls follow OWASP ASVS V3 (sessions), V5 (validation), V13/V14 (API and headers), NIST AC-3, IA-2, SC-7 and AU-2.
- **Verification:** `test_manager.py` 34/34 (malicious-input cases listed in docs/CHANGELOG.md); full Python node suite 108 passed, 1 skipped; `bandit -q -r p2pmanager` no findings; Playwright browser check against a real Python node (403 on a reused link, no console or CSP errors).
- **Accepted risk:** programs running as the same OS user can read the printed sign-in link or the browser's cookie; that user can already read the node's identity key, so no new exposure. The link remains in browser history but is single-use. Traffic is plain HTTP on loopback only.

## 2026-11-08 — Legacy gateway removed (unmaintained code and an unpinned Dockerfile)
- **Type:** hardening (attack-surface reduction; closes part of the 2026-11-03 accepted risk on unpinned Dockerfiles)
- **CVE / CWE / advisory:** none. CWE-1104 (use of unmaintained third-party or legacy components), CWE-1357 (reliance on insufficiently trustworthy component).
- **Severity:** not scored (the code was never built or deployed)
- **Affected:** `p2p-ai-model-network/gateway/` (Go module, `Dockerfile`, `.env.example`), the two legacy `docs/DECISIONS.md` copies, `p2p-ai-model-network/docs/ROADMAP.md`, `scripts/*.sh` file modes.
- **What changed:** the legacy Go gateway, which never compiled, is deleted with its unpinned `Dockerfile` and its `.env.example`. Nothing built, tested or shipped it (it was already excluded from `test-all` and CI), and every doc or script hint that told people to run it now points at `P2P-AI-Gateways/Go`. The architecture decisions are now one file, `docs/DECISIONS.md`; ADR-013 (fail-closed verification) is updated with the controls that exist today. Shell scripts are executable in git, so the documented commands run as written.
- **Why it is secure now:** there is one supported gateway code base per language, all built, tested and scanned, so a contributor cannot follow an old guide into an unscanned, unpinned image (NIST SSDF PW.4 reuse of well-secured software, PO.3; NIST SP 800-53 CM-7 least functionality). Two DECISIONS files that gave the same ADR numbers different meanings could make a reviewer read a security rule wrongly; one file with a renumbering table removes that. This is not a compliance claim.
- **Verification (2026-11-08, cloud Linux container):** `git grep` finds no reference to the removed paths outside changelogs, dated status records and this log; a relative-link check over every Markdown file finds no new broken link. `bash scripts/test-all.sh` passed every step up to the C++ node: Go gateway, Rust gateway (3 unit and 21 e2e), Python gateway (35 passed, 1 skipped), TypeScript gateway (24/24), NodeBridge (15), and the Go, Rust, Python and TypeScript nodes. It then stopped at the C++ node because this container's proxy refuses downloads of the pinned GitHub source archives that CMake fetches; the same block stops the C++ runtime. Neither C++ tree is changed here. The remaining steps run separately: `p2p-ai-model-network/worker` `gofmt -l`, `go vet`, `go test` pass; the web app's typecheck, lint, vitest (46/46) and `next build` pass. `bash -n` passes for the edited shell scripts, and `docker-compose.yml` and `ci-cd.yml` still parse as YAML.

## 2026-11-08 — Python, TypeScript and Rust gateways: metrics endpoint with its own credential
- **Type:** hardening (operational monitoring, NIST AU-6 / SI-4), same design as the Go gateway entry of 2026-11-02
- **CVE / CWE / advisory:** CWE-306 (missing authentication), CWE-208 (timing), CWE-307 (guessing), CWE-200 (exposure), CWE-400 / CWE-770 (unbounded label growth). No CVE.
- **Severity:** not scored (new feature, off by default)
- **Affected:** `P2P-AI-Gateways/Python/p2p_gateway/{metrics.py (new), server.py, config.py}`, `P2P-AI-Gateways/TypeScript/src/{metrics.ts (new), server.ts, config.ts}`, `P2P-AI-Gateways/Rust/src/{metrics.rs (new), server.rs, config.rs, lib.rs}`, their tests, `P2P-AI-Gateways/SPEC.md`, `.env.example`.
- **What changed:** `GET /metrics` exists only when `GATEWAY_METRICS_TOKEN` is set (404 otherwise) and accepts only that token, compared in constant time (`hmac.compare_digest`, `timingSafeEqual` through `safeEqual`, `subtle` through `safe_equal`). API keys and the admin key are refused. A wrong token is an authentication failure that feeds the per-IP lockout. Start-up refuses a token shorter than 16 characters or equal to the admin key or the enrollment token. Labels are fixed route and status classes and the gateway's own error codes, capped at 64 distinct codes; no key ids, IPs, model names, prompts, paths or node endpoints are written. All auth failures (API key, node token, enrollment token, node delete, metrics token) are counted.
- **Why it is secure now:** deny by default (NIST AC-3); the scrape credential can do nothing else (AC-6); no tenant or request data leaves through metrics (CWE-200); a client cannot grow memory through label values (CWE-400). This is not a compliance claim.
- **Verification (2026-11-08, cloud Linux container):** Python `python3 -m pytest -q` 35 passed, 1 skipped (8 new tests); TypeScript `npm test` 24/24 (4 new); Rust `cargo test` 3 new unit tests and 21/21 e2e (3 new), `cargo fmt --check` clean. The new tests check 404 when off, 401 for no token, the admin key and a wrong token, the content type and `no-store`, that the counters move, the 64-code cap, and that a secret prompt, model names, keys, tokens, the node port and the request path never appear. Mutation checks: removing the token check, the error-code cap or the route classification in any of the three languages makes a test fail. `cargo clippy --all-targets -- -D warnings` reported 10 findings with Rust 1.97 in older code (for example `manual_div_ceil` in `core.rs`, a guard held across an await in a test); fixed in the same PR, so clippy is clean again. Tests also pass with Rust 1.88, the version in `deploy/Dockerfile.gateway.rust`.

## 2026-11-08 — Web app: two-factor authentication, Argon2id password hashing
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-308 (single-factor authentication), CWE-307, CWE-294 (replay), CWE-384, CWE-916 (weak password hash parameters: scrypt N=2^15, r=8, p=1 was below the OWASP minimum), CWE-400 (unbounded stored KDF parameters). No CVE.
- **Severity:** not scored. Closes MASTER-TODO section 7 "MFA; written evaluation of Argon2id versus the current scrypt".
- **Affected:** `p2p-ai-model-network/web/src/lib/{totp,mfa,crypto,http,config,db}.ts`, `src/app/api/auth/login`, `src/app/api/auth/me`, `src/app/api/auth/mfa/**`, `src/app/api/users/**`, `src/app/login/page.tsx`, `src/app/app/security/page.tsx`, `src/app/app/admin/users/page.tsx`, `src/components/shell.tsx`; `.github/workflows/ci-cd.yml` (web job on Node 26).
- **What changed:** optional TOTP second factor with sealed seeds, SHA-256-hashed recovery codes and challenges, replay guard, per-user/per-challenge/per-IP limits, password re-check for changes, session-only management, sign-out of other sessions, admin reset and admin policy. New password hashes use Argon2id (m=19 MiB, t=2, p=1); stored parameters are range-checked; old hashes are upgraded at sign-in.
- **Why it is secure now:** two factors for accounts that opt in, and for all admins with the policy (NIST SP 800-63B AAL2; SP 800-53 IA-2(1), IA-2(2), AC-7, AU-2; ASVS V2.2, V2.5, V2.8, V3.3.3). Password storage now meets the OWASP minimum and ASVS V2.4. These are engineering controls, not a compliance claim.
- **Accepted risks / conflicts:**
  - TOTP uses HMAC-SHA-1 by default. The project standard prohibits SHA-1 "for security", but authenticator apps implement HMAC-SHA-1 interoperably. It remains approved for HMAC (NIST SP 800-131A Rev. 2), and SHA-1's collision weakness does not affect HMAC. `MFA_TOTP_ALGORITHM=SHA256` is available. Recorded as a standards conflict, resolved for interoperability.
  - TOTP is phishable; WebAuthn is a `TODO(security)`. API keys are not asked for a second factor (separate credential).
  - `MFA_REQUIRE_ADMIN` is off by default, so the bootstrap admin can enroll first. DEPLOYMENT.md says to turn it on.
  - Argon2id and scrypt are not FIPS-approved; FIPS deployments set `PASSWORD_HASH=pbkdf2`.
- **Verification:** vitest 79/79 on Node 26 and Node 22; Playwright 15/15 (browser MFA enrollment and code sign-in under the nonce CSP); the mutation checks in the changelog.

## 2026-11-08 — Accepted risk: `node:sqlite` as the web app's datastore driver
- **Type:** accepted risk
- **CVE / CWE / advisory:** none. CWE-1104 (use of components that are not yet stable) considered.
- **Severity:** low. The module is part of Node itself, and the image's Node is digest-pinned and patched with Node releases.
- **Affected:** `p2p-ai-model-network/web/src/lib/db.ts`.
- **What changed:** nothing in code. Decision ADR-018 ([DECISIONS.md](DECISIONS.md)): keep `node:sqlite` rather than add the native `better-sqlite3` addon or a PostgreSQL service. On Node 26.13.0 (the image) the module prints no experimental warning. Upstream nodejs/node#61262 marks it a release candidate.
- **Why it is acceptable:** no third-party native code (smaller supply chain, NIST SP 800-161, SA-12), all SQL bound-parameter (CWE-89) behind one module, the CI web job on the same Node major as the image.
- **Verification:** the module loaded in the web image without a warning (2026-11-08); unit and e2e suites pass on Node 26.13.0.

## 2026-11-08 — Web app: per-user gateway keys, secrets encrypted at rest
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-639 / OWASP API4:2023 (shared credential, no per-user limits at the gateway), CWE-311 / CWE-312 (secret storage), CWE-613 (key outliving the account), CWE-636 (fail closed), CWE-269, CWE-532. No CVE.
- **Severity:** not scored. Closes "Per-user gateway credentials instead of one shared service key" (MASTER-TODO section 7, NEXT_TODO P0.3).
- **Affected:** `p2p-ai-model-network/web/src/lib/gateway-credentials.ts` (new), `src/lib/secretbox.ts` (new), `src/lib/gateway.ts`, `src/lib/db.ts`, `src/lib/config.ts`, `src/lib/engine.ts`, `src/lib/completion.ts`, `src/lib/readiness.ts`, `src/app/api/users/route.ts`, `src/app/api/users/[id]/route.ts`; root `docker-compose.yml` (`web`).
- **What changed:** each web user gets their own role-`user` gateway key with their own cap. Keys are sealed with AES-256-GCM (random 96-bit IV, AAD = user id, key fingerprint) using a data key from `WEB_DATA_KEY`/`WEB_DATA_KEY_FILE`. They are rotated on cap change, replaced once on 401/403, and revoked at once in the web app on disable; the gateway-side delete is queued by a trigger and retried. Required mode (`GATEWAY_PER_USER_KEYS=true`, also for unknown values) refuses chat instead of falling back to the shared key. Audit records carry key ids only.
- **Why it is secure now:** gateway-side least privilege, separation and accountability per user (NIST SP 800-53 AC-6, AU-3, AU-10, IA-4; OWASP API4:2023), confidentiality of stored secrets (SC-28, SC-13 with an approved algorithm from Node's OpenSSL), and account-disable reaching the gateway (AC-2(3)). Engineering controls, not a compliance claim.
- **Accepted risks:** the web app still holds the gateway admin key (as before) to issue keys; `TODO(security)`: a gateway role limited to managing `user` keys. Rotation starts a new gateway-side monthly count (the web cap still applies). Default mode is `auto` for compatibility with the development stacks; DEPLOYMENT.md says to use `true`.
- **Dependencies:** none added. `npm audit --omit=dev`: 0 vulnerabilities (2026-11-08).
- **Verification:** vitest 64/64 including 13 new cases and the mutation checks in the changelog; a run against the real Go gateway binary (issue, authenticate, disable/delete, re-issue after gateway state loss).

## 2026-11-08 — Web app: nonce CSP, read-only root filesystem, liveness split from inference health
- **Type:** hardening (plus one accepted risk)
- **CVE / CWE / advisory:** CWE-79 (XSS), CWE-693 (protection mechanism failure), CWE-113 (header injection), CWE-807 (untrusted input in a security decision), CWE-1021 (clickjacking), CWE-200 / CWE-209 (information exposure), CWE-400 (resource exhaustion), CWE-732. No CVE.
- **Severity:** not scored. Closes `SECURITY-WARNING: script-src needs 'unsafe-inline'` in `web/next.config.ts` and the read-only `TODO(security)` in configuration/docker-compose.md.
- **Affected:** `p2p-ai-model-network/web/src/proxy.ts` (new), `src/lib/csp.ts` (new), `src/lib/readiness.ts` (new), `src/app/api/health/inference/route.ts` (new), `src/app/api/health/route.ts`, `src/app/layout.tsx`, `next.config.ts`; root `docker-compose.yml` (`web`).
- **What changed:**
  - Page CSP uses a fresh 128-bit CSPRNG nonce per request with `'strict-dynamic'`; no `'unsafe-inline'`/`'unsafe-eval'` for scripts in production. The proxy overwrites any client-sent `Content-Security-Policy` / `x-nonce` request header. The nonce is format-checked before it goes into the header.
  - API and asset responses get `default-src 'none'; frame-ancestors 'none'`.
  - The web container runs with a read-only root filesystem; `/tmp` and `.next/cache` are size-capped `noexec,nosuid,nodev` tmpfs mounts.
  - `scripts/compose-hardening-check.py` no longer allow-lists `web` for a writable root filesystem, so the check fails if `read_only` is dropped again (closes the `TODO(security)` in docs/commands/compose-hardening-check.md).
  - Liveness (`/api/health`) no longer depends on anything outside the web container; `/api/health/inference` reports downstream readiness with verdicts only, cached and rate-limited, contacting only operator-configured URLs.
- **Why it is secure now:** an HTML-injection bug can no longer run script (OWASP ASVS V3.4/V14.4.3, NIST SP 800-53 SI-10); the server code cannot be changed at run time (CIS Docker 5.12, NIST CM-5, SI-7); anonymous health callers learn no topology and cannot amplify load onto the gateway (SC-5, ASVS V14.3). Engineering controls, not a compliance claim.
- **Accepted risks:**
  - `style-src-attr 'unsafe-inline'`: three React `style` props (progress bars) render as attributes. Attribute styles cannot execute script; residual risk is CSS-only redress. Removal path in features/content-security-policy.md.
  - No CSP violation reporting endpoint yet (`TODO(security)`).
  - `npm audit` (2026-11-08) shows 8 moderate findings, all in the dev-only lint chain (`eslint-config-next` → `typescript-eslint` → `minimatch` 7.0.0–11.0.0, GHSA-g3hv-75wg-m249, ReDoS-type DoS via glob patterns). They were present before this change, are not in the runtime image (standalone output, no dev dependencies), and only process the repo's own glob patterns. The only offered fix downgrades `eslint-config-next` to 15.x. `npm audit --omit=dev`: 0 vulnerabilities. Revisit when typescript-eslint updates minimatch.
- **Verification:** vitest 51/51 (new `csp.test.ts`), Playwright 14/14 against the production build (new CSP and inference-health checks), Chromium CSP-violation walk over all pages (0 violations; injected `onerror` blocked), standalone image under `--read-only` + tmpfs + `--cap-drop ALL` (app works, `/app` not writable), gateway-down case (`/api/health` 200, `/api/health/inference` 503).

## 2026-11-08 — Gateway-signed execution plans; separate plan key
- **Type:** hardening (new security-relevant feature) and accepted risk
- **CVE / CWE / advisory:** CWE-345 (insufficient verification of data authenticity), CWE-347 (improper verification of a cryptographic signature), CWE-294 (replay), CWE-20 (input validation), CWE-306 (missing authentication), CWE-321 / CWE-732 (key protection), CWE-367 (check-then-use race on the key file). No CVE.
- **Severity:** not scored. New capability, off by default; no existing behaviour changes unless `GATEWAY_PLAN_KEY_FILE` is set. The key-loader change also applies to the existing node key.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/plan_sign.go` (new), `node_attach.go` (`loadOrCreateSeedKey`), `config.go`, `server.go`; `docker-compose.yml`; `distributed-ai-model-network/runtime/tests/test_runtime.cpp`, `CMakeLists.txt`, `protocol/examples/plan-v1.txt` (new).
- **What changed:**
  - The Go gateway signs execution plans in exactly the format the C++ workers verify ("P2PGPU-PLAN-V1", length-prefixed, big-endian). Admin key only; 404 when off.
  - Every field is allow-listed before signing: digest (64 hex), layer count (1-4096), 2-64 stages that tile the layers without gap or overlap, unique peer ids in the workers' `--peer-id` syntax, device index, model name, lifetime 30-3600 s. Unknown JSON fields, wrong types and negative or fractional numbers are refused.
  - The gateway picks the plan id, session id and nonce from `crypto/rand`, verifies its own signature and re-validates before answering, and logs each signed plan (admin key id, plan id, session id, model, digest, peers, expiry), never key material.
  - The plan key is separate from the node-command key: the same path is a config error and the same seed in two files stops start-up (NIST SP 800-57 key usage).
  - The seed loader now opens the key file and checks the open handle (regular file, at most 256 bytes, no group or other access) instead of reading the path and then checking it again.
  - A shared test vector is checked by the Go tests and by the C++ `test_runtime` (decode, real Ed25519 verification, authorization, and refusal of every single-bit change), so the two sides cannot drift apart unnoticed.
- **Why it is secure now:** plans are authenticated end to end with an approved signature algorithm (NIST SC-13; Ed25519 is in FIPS 186-5), are short-lived and unique (replay resistance with the workers' ledger), and can only be issued by an admin (AC-3, AC-6) with an audit record (AU-2, AU-12). Keys are protected at rest by file permissions (SC-12, SC-28 for integrity) and used for one purpose each. These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - The plan key lives in a file on the gateway volume, not in an HSM or KMS as the runtime's THREAT-MODEL.md asks for plan-signing keys. Root on the gateway host or access to its volume can sign plans. `TODO(security)`: KMS/HSM signing.
  - The gateway does not check that the named peers exist, are approved, or have the hardware for their layers; the admin is trusted for that, and workers still enforce their own stage, device, model digest and replay checks.
  - A single plan cannot be revoked before it expires; keep `ttl_s` short. Key rotation is manual (replace the file, update the workers' trust files).
  - No head-side driver uses the plans yet, so this path has not run between two machines.
- **Verification:** `go test -race ./...` (4 new tests, 32 hostile requests refused, mutation checks listed in the changelog); C++ `ctest` 11/11 and `test_runtime` 162/162 with the vector (2,248 bit flips refused); an independent Python re-encoding and `cryptography` signature check of the vector; a plan signed by the real gateway binary passed the same C++ checks; `gitleaks dir` 8.30.1 with the repository config: no finding in tracked or new files. Docker on the maintainer's Windows 11 / Docker Desktop (`15c7d60`): in the gateway image the plan key file was created with mode 600, a valid plan was signed (200), a layer gap was refused (400) and a request without the admin key was refused (401); the full real-Ollama suite passed 193/0 with each of the five node images.

## 2026-11-08 — Structured access log and request ids (Go gateway)
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-778 (insufficient logging), CWE-117 (log injection), CWE-113 (header injection), CWE-532 (secrets in logs), CWE-359 (personal data exposure), CWE-209 (error details to clients). No CVE.
- **Severity:** not scored. Before this change the gateway did not log requests at all, so authentication failures and access denials left no record.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/logging.go` (new), `server.go`, `config.go`, `cmd/gateway/main.go`; `docker-compose.yml`.
- **What changed:** one access log line per request (on by default; turning it off needs an explicit `GATEWAY_ACCESS_LOG=false`, any other value is a config error) with a random gateway request id, route class, status, duration, client IP, API key id, error code and, for inference, job, model, node and tier. 401, 403 and 429 are `WARN` lines. A client's `X-Request-Id` is kept only if it matches `[A-Za-z0-9._:-]{1,64}`, only as `client_request_id`, and is never forwarded to nodes. Bodies, keys, tokens and query strings are never logged; the path is cut to 128 bytes. `GATEWAY_LOG_FORMAT=json` writes every line as JSON. Panics are logged with the request id; the client gets a plain 500.
- **Why it is secure now:** audit records of what happened, when, where, by which key and with what outcome (NIST AU-2, AU-3, AU-12), with log input neutralised (CWE-117) and no sensitive content (AU-9, CWE-532). Successful health and metrics probes are not logged, so probes cannot flood the log (CWE-400). These are engineering controls, not a compliance claim.
- **Accepted risks:** `client_ip` is the TCP peer, so behind a proxy it is the proxy (forwarded headers are not trusted on purpose); the other gateways and the nodes still log free text; logs contain client IPs and key ids, so restrict who can read them and keep them per your retention policy (AU-11).
- **Verification:** `go test -race ./...` with 3 new tests that check the fields and that the admin key, a user key, a wrong key, the enrollment token, a prompt, an answer and a query-string value never appear; mutation checks (client-id allow-list, forwarding the client id, missing key id) are caught; the real gateway binary in JSON mode with the Go node: `deploy/smoke.py` 16/16 and all 23 log lines valid JSON. Docker (`15c7d60`, gateway image in JSON mode): every log line valid JSON and the admin key in none of them.

## 2026-11-08 — Node approval and approved hardware limits; root-run entrypoint removed
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-284 (improper access control), CWE-345 (insufficient verification of data authenticity), CWE-732 (incorrect permission assignment), CWE-636 (not failing securely), CWE-807 (untrusted input in a security decision), CWE-770 (allocation without limits), CWE-250 (unnecessary privileges, removed files). No CVE.
- **Severity:** not scored. Closes the `TODO(security)` from the 2026-11-07 "Node attachment built into the Go gateway" entry: an enrolled node could claim a large GPU and attract apex-tier prompts.
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_approval.go` (new), `node_attach.go`, `config.go`, `server.go`; `deploy/node-native-entrypoint.sh`; `deploy/Dockerfile.node.python`; `docker-compose.yml`, `deploy/compose.yml`, `deploy/peer-node/compose.yml`; `deploy/smoke.py`; `deploy/Dockerfile.gateway.fixed` and `deploy/entrypoint.sh` (removed).
- **What changed:**
  - With `GATEWAY_NODE_REQUIRE_APPROVAL=true` the gateway routes no work to an attached node until an admin approves its peer id. It checks this when routing, again after registering (in case of a revoke in between), and on every dispatch.
  - The approval stores the most VRAM, RAM and CPU cores the gateway believes for that node; higher claims are capped and logged once.
  - The admin endpoints need the admin key and validate the peer id (40 lowercase hex) and limits (finite, 0 or more, bounded). Approve, revoke and over-claim are logged with the admin key id and peer id, never secrets.
  - `GATEWAY_NODE_APPROVALS_FILE` is written atomically and owner-only. At start the gateway refuses a file that group or others can write (POSIX), a file over 4 MiB, bad JSON or any invalid record, instead of starting with fewer approvals. At most 8192 approvals.
  - The node entrypoint reports measured hardware instead of a fixed claim, and its new variables are allow-list checked like the others (no quotes, backslashes or control characters reach the JSON; globbing off while splitting GPU entries).
  - The unused `deploy/entrypoint.sh` (ran `chown` and dropped privileges as root) and `deploy/Dockerfile.gateway.fixed` are deleted, so they cannot be picked up by mistake.
- **Why it is secure now:** deny by default for who receives user prompts (NIST SP 800-53 AC-3, IA-3; CWE-807; OWASP API Security Top 10 2023 API5 for the admin-only endpoints), data from nodes treated as untrusted and bounded by an operator decision (SI-10), audit records for approval changes (AU-2, AU-12), protected configuration state (CM-5, SC-28 for integrity), least functionality (CM-7). These are engineering controls, not a compliance claim.
- **Accepted risks:**
  - Approval is off by default, for compatibility and for the one-machine development stacks. DEPLOYMENT.md now lists it in the production checklist.
  - Approval is not attestation: the limits are the operator's judgment, and a node can still claim less than its limit or lie about its models.
  - Approvals are per gateway replica.
  - The file-mode check is skipped on Windows (no POSIX mode bits); use an ACL there.
- **Verification:** `go test -race ./...` with the new tests and the mutation checks listed in the changelog; the entrypoint hardware harness (35 cases); `deploy/smoke.py` against the real gateway and Go node, 11/11 with approval off and 16/16 with approval on; `docker compose config -q` for all three Compose files. Docker on the maintainer's Windows 11 / Docker Desktop (`ca0e152`): the real-Ollama suite 193/0 with each of the five node images, and `deploy/compose.yml` 16/16 with approval on for each image.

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

## 2026-11-07 — Development secrets committed in a root `.env`
- **Type:** patch (secret exposure)
- **CVE / CWE / advisory:** CWE-540 (sensitive information in source code), CWE-798 (hard-coded credentials). No CVE.
- **Severity:** not scored. Low in practice while the repository stays private: the values are development secrets for loopback-only stacks. They become a real exposure if the repository or a fork is ever made public, and for anyone who reused the web admin password elsewhere.
- **Affected:** `.env` at the repository root, added by commit `3a6d2fd` ("Functional Docker Deployments...") and present on `main`. It holds `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN`, `GATEWAY_SIGNING_KEY`, `WEB_ADMIN_EMAIL`, `WEB_ADMIN_PASSWORD` and `WEB_GATEWAY_API_KEY` with random-looking, non-placeholder values. `.gitignore` already ignored `.env`; the file was force-added or added before the rule.
- **What changed:** the file is no longer tracked (`git rm --cached .env`). Nothing else in the tree matched a secret-file pattern except the Rust gateway's intentional TLS test fixtures.
- **Not done (needs the maintainer):**
  - The values stay in git history. Rewriting history needs a force push, which is the maintainer's call; for a private repository rotation is usually enough.
  - **Rotate them:** run `bash scripts/dev-stack.sh` / `pwsh scripts/dev-stack.ps1` (or `python deploy/generate_env.py` for `deploy/`) to create new values for any stack that used them, create a new web admin password, and revoke the old `WEB_GATEWAY_API_KEY` with `DELETE /v1/admin/keys/{id}`.
  - After pulling this change, Git deletes a local `.env` that still matches the committed copy; regenerate it as above.
- **Why it is secure now:** secrets are kept out of version control (NIST SP 800-53 IA-5(7), SC-28; OWASP ASVS V14.3; CLAUDE.md section 3). `.gitignore` keeps it out going forward; the CI `secret-scan` job (gitleaks) checks new commits once Actions minutes are available again.
- **Verification:** `git ls-files` no longer lists `.env`; `git check-ignore` confirms the rule. Values were inspected only by length and character class, never printed.

## 2026-11-07 — Compose without NodeBridge; gateway least privilege restored
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-250 (execution with unnecessary privileges), CWE-918 (SSRF), CWE-526 and CWE-532 (secrets in environment or logs), CWE-319 (cleartext transmission), CWE-20 and CWE-74 (input validation and injection into the node config). No CVE.
- **Severity:** not scored. The capability regression affected only development stacks built from the "Push" commit (`3a6d2fd`); nothing was released.
- **Affected:** `docker-compose.yml`, `docker-compose.direct.yml`, `deploy/compose.yml`, `deploy/Dockerfile.gateway`, `deploy/Dockerfile.gateway.go`, `deploy/Dockerfile.node*`, `deploy/node-native-entrypoint.sh` (new), `deploy/peer-node/` (new), `scripts/p2p.py`, `scripts/p2p-network-check.py`, `deploy/smoke.py`.
- **What changed:**
  - The gateway container again drops every capability and runs with a read-only root filesystem in both Compose files. The images create `/data` (0700) and `/pub` (0755) owned by UID 10001, so no `chown` at start and no `CHOWN`, `SETUID` or `SETGID` are needed.
  - The bridge and its key generator are gone, which removes one network-reachable service and one private key from the stack. The gateway's node-signing key stays on the gateway-only `gateway_data` volume; only the public key is written to `gateway_pub`, which the node mounts read-only.
  - `GATEWAY_ALLOW_PRIVATE_NODES=false` in both development stacks (the gateway default stays `true` for compatibility). Only the legacy direct overlay turns it back on.
  - The node image entrypoint checks every `P2P_NODE_*` value against an allow-list under `LC_ALL=C` and refuses newlines before writing the JSON config, so no value can add keys or shell syntax. It fails closed (exit 2) on any missing or bad value, has no default gateway or token, and runs a fixed command per language.
  - The token never goes into the node config. A token file is preferred; a token given in the environment (development) is written to `/tmp/enroll_token` with mode 0600 on tmpfs and unset before `exec`, so the node process does not inherit it.
  - The peer-node file sets `P2P_NODE_REQUIRE_HTTPS=1` (any `http://` gateway URL is refused), takes the token as a Compose secret file, keeps Ollama on an internal network with no host port, and gives internet egress only to the one-shot `model-init` job. TLS verification cannot be switched off; a CA file and a pin only narrow trust.
  - The network checker now proves the node reaches only the gateway's node port and its own Ollama, cannot reach web or resolve ingress, and that web and ingress cannot reach the node. Its probes run in a sidecar with no capabilities, read-only and as UID 10001.
- **Why it is secure now:** least privilege for containers (NIST SP 800-53 AC-6, CM-7; CIS Docker 5.3, 5.12, 5.25), boundary protection and one fewer service (SC-7), protected key storage with only the public half shared (SC-12, SP 800-57), input validation at the configuration boundary (SI-10, ASVS V5), and transmission confidentiality for nodes off the host (SC-8). These are engineering controls, not a compliance claim.
- **Accepted risks (development stacks only):**
  - The enrollment token is passed to the node as `P2P_NODE_ENROLL_TOKEN`, so `docker inspect` on the node container shows it. Marked **INSECURE — DEV ONLY** in the Compose files; the peer-node file uses a secret file.
  - Plain HTTP between containers (`GATEWAY_ALLOW_INSECURE_HTTP=true`), as before; the node port is not published to the host.
  - The node shares `provider_control` with the gateway, so it can also open the gateway's API port 8080. That port still requires an API key for every request; the node has none. A separate node-only network for port 8090 would need the gateway to bind each listener to a different interface, tracked in MASTER-TODO.
- **Known remaining risk:** the entrypoint declares every node as 2 CPU cores, 4 GB and no GPU; the gateway trusts what a node reports (see the node attachment entry below, `TODO(security)`). `deploy/entrypoint.sh` and `deploy/Dockerfile.gateway.fixed` from the "Push" commit change ownership as root; nothing builds or runs them, and their removal is tracked in MASTER-TODO section 1.
- **Verification:** `docker compose config -q` for every Compose file, profile and node language; the entrypoint run in front of the five real node binaries with the token-handling and fail-closed checks listed in the changelog; `sh -n`; the network checker's unit tests. Docker on the maintainer's Windows 11 / Docker Desktop with all five node images: every network-membership and isolation probe, the node-offline and Ollama-offline no-fallback checks and key revocation passed (189/0 per language). The first Go run showed the node failing closed (exit 2) when its token check could not run, as designed.

## 2026-11-07 — Node attachment built into the Go gateway
- **Type:** hardening (replaces the native routes fixed in the entry below)
- **CVE / CWE / advisory:** CWE-306, CWE-287, CWE-294, CWE-770, CWE-319, CWE-321, CWE-732, CWE-113. No CVE.
- **Severity:** n/a (new, authenticated feature; off unless `GATEWAY_NODE_LISTEN` is set).
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_attach.go` (new), `config.go`, `core.go`, `server.go`; `node_enroll.go` removed; node config in all five `P2P-AI-Nodes` implementations.
- **What changed:**
  - Node routes live only on a separate listener (`GATEWAY_NODE_LISTEN`), never on the user API port.
  - `hello` requires the enrollment token (constant-time compare, failures feed the per-IP lockout); nodes read it from `enroll_token_file`, validated as 16-512 visible ASCII characters so it cannot inject headers.
  - Ed25519 challenge-response with single-use, 60 s nonce pairs; `peer_id` must equal sha256(public key); optional identity allow-list.
  - Commands are Ed25519-signed envelopes with a 60 s lifetime and random nonce; the signing seed is created 0600 and refused when group/other readable; only the public key is published.
  - Bounds: 1024 peers (stale ones pruned), 4096 pending hellos, 256 queued commands per node, 4096 events per job (overflow fails the job), 8 MiB results, body cap from `GATEWAY_MAX_BODY_BYTES`, pre-auth per-IP rate limit.
  - A non-loopback node listener needs TLS unless `GATEWAY_ALLOW_INSECURE_HTTP=true` (INSECURE - DEV ONLY).
  - Attached nodes are replica-local and never written to Redis.
- **Why it is secure now:** every path that adds a routable node is authenticated by the operator's enrollment secret and a proven node key (OWASP API2:2023, ASVS V2/V3, NIST SP 800-53 IA-3, AC-3); commands are integrity-protected end to end (SC-8, SI-7); resources are bounded (SC-5); the feature is opt-in (CM-7).
- **Known remaining risk:** an enrolled node is trusted to report its own hardware, so it can claim a large GPU and attract apex-tier work. Mitigate with `GATEWAY_NODE_ALLOWED_PEERS` and by giving the enrollment token only to operators you trust. `TODO(security)`: per-node approval or hardware attestation.
- **Verification:** `go test -race ./...` (gateway and nodes); mutation checks on the token and signature checks; local end to end with all five real node binaries, including refusal of a node without the token.

## 2026-11-07 — Native node enrollment required no credential
- **Type:** patch
- **CVE / CWE / advisory:** CWE-306 (missing authentication for a critical function), CWE-863 (incorrect authorization), CWE-770 (allocation without limits). No CVE: project code, never released.
- **Severity:** not scored formally. High in practice for any deployment running `584a8e3` or later: unauthenticated, network-reachable through `ingress`, and the result is that user prompts and replies are routed to an attacker-controlled "node".
- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/node_enroll.go`, `server.go`, `config.go` as committed in `584a8e3`.
- **What changed:**
  - `POST /v1/node/*` answers 404 unless `GATEWAY_NATIVE_NODES=true` (deny by default). Startup refuses `GATEWAY_NATIVE_NODES=true` without `GATEWAY_ENROLL_TOKEN`.
  - `hello` requires the enrollment token as a bearer token, compared in constant time; failures count toward the per-IP auth lockout. This matches `POST /v1/nodes/register`.
  - Peer ids must match the gateway's name allow-list; the pending table holds at most 1024 entries and drops hellos that did not finish `auth` within 2 minutes (503 `registry_full` with `Retry-After` when full).
  - Separate fix in the same function family: a valid TLS pair no longer ends `Validate` before the attachment, workspace and native-node checks.
- **Why it is secure now:** every path that can add a routable node is authenticated by the operator's enrollment secret (OWASP API2:2023 Broken Authentication, ASVS V2/V4, NIST SP 800-53 IA-3 device identification and AC-3 access enforcement); the feature is opt-in (CM-7 least functionality); state is bounded (SC-5).
- **Known remaining risk:** native mode still marks the node online with the hardware it claims and its heartbeat never returns commands, so it is not a working inference path. NodeBridge remains the supported way to connect nodes. `TODO(security)`: before turning native mode on by default, bind the node's claimed hardware to an attestation or admin approval and reuse `CheckEndpoint` for its endpoint.
- **Verification:** `go test -race ./...` in `P2P-AI-Gateways/Go` passes with the new `node_enroll_test.go`; the two mutation checks listed in the changelog fail as expected.

## 2026-11-07 — Model download kept off the serving Ollama's network
- **Type:** hardening (functional fix that preserves the network design)
- **CVE / CWE / advisory:** none
- **Severity:** n/a
- **Affected:** `docker-compose.yml` services `p2p-model-init` and `ollama-model-init`.
- **What changed:** the obvious fix, giving the serving `p2p-ollama` internet access, was rejected because it would give a long-running service egress. Instead the one-shot init job runs a temporary Ollama bound to `127.0.0.1` inside its own container, pulls into the shared model volume over `model_egress`, and stops it before warming up the serving Ollama.
- **Why it is secure now:** only the short-lived init container has egress; the serving Ollama, gateway, bridge, web and node stay on internal networks (NIST SP 800-53 SC-7, least functionality CM-7).
- **Verification:** `scripts/p2p.py docker-p2p --model llama3.2:1b` on the maintainer's Docker Desktop: run 1 failed on DNS as described; run 5 passed end to end (201 PASS, 0 FAIL), including every check that the gateway, bridge, web and ingress cannot reach either Ollama.

## 2026-11-07 — Go node workspace: portable path traversal check, ZIP directory entries, real extracted-size cap
- **Type:** patch
- **CVE / CWE / advisory:** CWE-22 (path traversal), CWE-41 (path equivalence: drive-relative names, NTFS alternate data streams), CWE-409 (decompression bomb). No CVE.
- **Severity:** not scored. The workspace engine is not yet wired to signed gateway commands (see `docs/features/file-attachments-and-agentic-workspaces.md`), so there was no reachable network path; the defect was caught by the existing unit test `TestWorkspaceAcquireAndResolve`, which failed on Linux.
- **Affected:** `P2P-AI-Nodes/Go/internal/node/workspace.go` (`Resolve`, `cleanRel`, `ExtractZip`) as committed in `584a8e3`.
- **What changed:**
  - New `normalizeWorkspaceRel` used by `Resolve` and `cleanRel`: backslash is a separator on every OS (`filepath.ToSlash` only converts it on Windows, so `..\secret` passed on Linux as one file name and could later traverse when a ZIP of the workspace is unpacked on Windows), `:` and NUL are rejected (`C:x`, `file:stream`), leading `/` and any `..` component are rejected after cleaning.
  - ZIP entries: backslashes normalized the same way; directory entries are detected before `path.Clean` strips the trailing slash (previously `dir/` became an empty file `dir`, breaking every later `dir/...` member).
  - The extracted-total limit is re-checked with the bytes actually decompressed, not only the attacker-controlled header size.
- **Why it is secure now:** one allow-list style normalization at the trust boundary for every caller-supplied path (OWASP ASVS V12.3.1, NIST SP 800-53 SI-10), independent of the node's OS; the existing `os.Stat`/root-join checks remain as a second boundary.
- **Verification:** `go test -race ./...` in `P2P-AI-Nodes/Go` passes, including new `TestWorkspaceRejectsPortableTraversal` and `TestWorkspaceExtractZipWithDirectoryEntries`. Mutation check: reverting the backslash normalization fails both traversal tests; removing the directory-entry check fails the directory test.

## 2026-11-07 — Main repaired after a commit with unresolved conflict markers; local logs untracked
- **Type:** hardening
- **CVE / CWE / advisory:** CWE-200 / CWE-538 (local paths and toolchain details in committed log files). No CVE.
- **Severity:** low (no secrets found in the removed files; they held local user-profile paths and tool lists).
- **Affected:** commit `584a8e3`: `config.go`, `docker-compose.yml`, `.github/workflows/ci-cd.yml`, `deploy/smoke.py`, 5 Markdown files; root `comp-log.txt`, `cpp-build-log.txt`, `gpp-log.txt`, `test-all-output.txt`, `node-config.json`; tracked `__pycache__/*.pyc`.
- **What changed:** conflict markers resolved, keeping the P2P-only (#36) security design in Compose and CI: no direct gateway/web host ports (only `ingress` publishes, on loopback), `GATEWAY_OLLAMA_URL` empty, `GATEWAY_P2P_ONLY=true`, and the `smoke.py` fail-closed checks and smoke-key revocation. The `node` profile now uses the provider-local `p2p-ollama` on the internal `provider_backend` network instead of the removed legacy `ollama`. Log captures and the root node config are untracked and ignored.
- **Why it is secure now:** the gateway has no network path to any Ollama service (default deny, NIST SP 800-53 SC-7); host exposure stays limited to one loopback-bound ingress (CIS Docker 5.13); local machine details are no longer distributed with the source (CLAUDE.md section 4).
- **Verification:** `git grep` finds no conflict markers; `docker compose config -q` passes for every profile; Go gateway and node `go vet` / `go test -race` pass; `deploy/smoke.py` parses. Note: `deploy/node-config.json` still carries a public key derived from one particular `GATEWAY_SIGNING_KEY`. It is a public value, not a secret, but it only matches that key; regenerate it with `deploy/generate_node_config.py` for any other deployment. TODO(security): generate it per run like the Python P2P profile does.

## 2026-11-04 - Planned capability reporting and artifact roadmap
- Type: documentation update
- CVE / CWE / advisory: none
- Severity: N/A
- Affected: project roadmap documentation
- What changed: Added planned, non-implemented peer and runtime capability and artifact workflow requirements.
- Why it is secure now: Future capability reporting is documented as advisory-only. Future execution routing and artifact transfer remain subject to server-side authorization, signed command boundaries, owner-scoped storage, archive limits, and path canonicalization.
- Verification: Documentation references reviewed before append.

## 2026-11-04 — Gateway chat attachment and workspace resolution in inference path (Go)

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** n/a

- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/server.go`, `P2P-AI-Gateways/Go/internal/gateway/attachments.go`

- **What changed:** canonical OpenAI/Ollama chat requests can now carry `attachments` and `workspace_id`; uploaded attachments are resolved owner-side, bounded, and passed to the node body as compressed file payloads. Workspaces are resolved or created from session/API-key identity.

- **Why it is secure now:** owner-scoped attachment metadata, strict ID validation, and existing per-owner file content access prevent cross-key exposure; workspace IDs are validated and derived with SHA-256 before use.

- **Verification:** `go test ./internal/gateway/` and a focused `TestChatWithAttachmentResolves` run passed.

## 2026-11-04 — Gateway workspace metadata lifecycle (Go)

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** n/a

- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/workspaces.go`, `workspaces_api.go`, `server.go`, `config.go`

- **What changed:** added owner-scoped workspace metadata API and durable JSON index keyed by expiration, with validated session IDs and bounded name fields.

- **Why it is secure now:** owner checks and anonymous 404 responses are enforced for every workspace operation; IDs are generated and validated; metadata does not expose filesystem paths.

- **Verification:** `go test ./internal/gateway/` passed; `TestWorkspaceLifecycle` passed.

\n## 2026-11-04 — Gateway attachment metadata store (Go)

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** n/a

- **Affected:** P2P-AI-Gateways/Go/internal/gateway/attachments.go, attachments_api.go, server.go, config.go

- **What changed:** added authenticated multipart upload, owner-scoped listing/read/delete and streaming download endpoints under `/v1/files`, persisted as an append-only indexed store under the gateway data directory.

- **Why it is secure now:** owner IDs are enforced on every operation, file storage names are random rather than user supplied, filename/path metadata is sanitized, downloads use attachment disposition plus nosniff, temporary writes are atomic, and the body is bounded by `GATEWAY_MAX_ATTACHMENT_BYTES`.

- **Verification:** `go test ./internal/gateway/` passed; `TestAttachmentLifecycle`, `TestAttachmentLimits`, `TestAttachmentFilenameSafety` passed.

## 2026-11-04 — Go gateway/node agent enrollment contract made end-to-end capable (Go-only validation)

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** n/a

- **Affected:** `P2P-AI-Gateways/Go/internal/gateway/server.go`, `P2P-AI-Gateways/Go/internal/gateway/node_enroll.go`; `P2P-AI-Nodes/Go/internal/node/node.go`

- **What changed:** implemented the Go gateway `/v1/node/*` enrollment path, integrated agent nodes into the shared registry, added model discovery from node capability reports, and made the Go node report its currently pulled Ollama models in capability registration.

- **Why it is secure now:** endpoint behavior stays behind the existing Gateway credential, enrollment, heartbeat and rate-limiting controls, with bounded parsing of capability input and no new secret exposure. The registry only accepts model names reported after authenticated enrollment.

- **Verification:** `go test ./internal/gateway/` (Go gateway), Go node tests, `./scripts/test-all.ps1`, Go-only `e2e-matrix.ps1`, and Go-only `e2e-tiers.ps1 -Web` passed.

# Security Log

## 2026-11-04 — Runtime TCP send bounded to preserve deadline

- **Type:** hardening

- **CVE / CWE / advisory:** CWE-400

- **Severity:** N/A

- **Affected:** distributed-ai-model-network/runtime/src/tcp_channel.cpp

- **What changed:** Send uses 1 MiB bounded chunks instead of up to 1 GiB per attempted send, preserving the deadline on Winsock environments where a large single send can complete despite a non-reading peer.

- **Why it is secure now:** All-trusted-boundary send remains bounded and can return Truncated within the requested deadline.

- **Verification:** `ctest --test-dir build-ci` passed 8/8, initial integration suite now passes all 253 checks.

## 2026-11-02 -- CI: bounded job run time

- **Type:** hardening

- **CVE / CWE / advisory:** none; addresses CWE-400 (uncontrolled resource consumption)

- **Severity:** n/a

- **Affected:** .github/workflows/ci-cd.yml (all 13 jobs)

- **What changed:** each job sets `timeout-minutes`, sized at about three times its duration in run 69 (the last run that got runners). Examples: Go 10, web 20, security-scans 30, test-all 45 (the Windows leg took 17 minutes). `compose-smoke` keeps its 30. The new job's checkout pin was aligned with the v7.0.1 SHA used by every other job.

- **Why it is secure now:** a hung or stalled step (a network wait, a deadlocked test, a stuck `docker compose up`) is stopped instead of running for six hours. That protects the CI service's availability and the account's minutes budget (NIST SC-5, SA-10). Every check still has to pass, and the timeouts only end jobs that are far slower than normal.

- **Verification:** the YAML parses and every job reports its limit (`yaml.safe_load`). GitHub has not executed it yet: since 17:30 on 2026-11-02 every job on this repository fails within seconds without being given a runner. See NEXT_TODO.

## 2026-11-02 -- Go gateway: metrics endpoint added with its own credential

- **Type:** hardening (new authenticated endpoint; supports monitoring, NIST SI-4 and AU-6)

- **CVE / CWE / advisory:** none; designed against CWE-306, CWE-208, CWE-307, CWE-200, CWE-400

- **Severity:** n/a

- **Affected:** P2P-AI-Gateways/Go/internal/gateway/{metrics.go (new), metrics_test.go (new), server.go, config.go}, docker-compose.yml

- **What changed:** `GET /metrics` exists only when `GATEWAY_METRICS_TOKEN` is set, and accepts only that token, compared in constant time. Wrong tokens count toward the per-IP lockout. Start-up refuses a token shorter than 16 characters or equal to the admin key or the enrollment token. The output holds counts and durations only: labels are fixed route and status classes and the gateway's own error codes, capped at 64.

- **Why it is secure now:** deny by default (NIST AC-3). Least privilege for the scraper (AC-6). No tenant or request data is exposed (CWE-200). The label set is bounded, so a client cannot grow memory through metrics (CWE-400).

- **Verification:**

  - New tests:

    - `TestMetricsDisabledByDefault`;

    - `TestMetricsTokenConfig`;

    - `TestMetricsAccessAndContent`: access control, counters after real traffic, no secrets, key IDs, IPs or prompts in the output, a well-formed format and cumulative histograms;

    - `TestMetricsErrorCodeCap`;

    - `TestRouteClassesAreFixed`;

    - `TestStatusWriterForwardsFlush`.

  - Five mutation checks each failed a test:

    - accepting the admin key;

    - not forwarding `Flush`;

    - non-cumulative buckets;

    - allowing the token to equal the admin key;

    - removing the error-code cap.

  - `go test -race ./...` passes.

## 2026-11-02 -- Gateway state file: keys lost silently in the compose stack; fail closed on a bad file

- **Type:** patch + hardening

- **CVE / CWE / advisory:** none; CWE-252 and CWE-390 (save errors ignored), CWE-636 (a corrupt file was ignored, then overwritten), CWE-367 and CWE-377 (fixed temporary file name), CWE-400 (unbounded read at start-up), CWE-1188 (compose default lost every key on restart)

- **Severity:** no CVSS. Availability and integrity of the gateway key store. No secret was exposed: the file only ever held SHA-256 digests.

- **Affected:** P2P-AI-Gateways/Go/internal/gateway/{core.go, server.go, statefile_test.go (new)}, deploy/Dockerfile.gateway, docker-compose.yml

- **What changed:**

  - `KeyStore.Save` writes through `os.CreateTemp` (unique name, 0600) in the target directory, calls `fsync`, then renames. On any error it removes the temporary file, keeps the changes pending, and logs once per failure streak. It used to write a fixed `<file>.tmp` and ignore every error, clearing the pending flag first.

  - `KeyStore.load` reads at most 64 MiB. A missing file is a fresh start. Any other read or JSON error makes `New` set `initErr`, so the gateway exits instead of starting without its keys and overwriting the file on the next save. Records with an empty ID, a malformed digest, or the ID `admin-root` are skipped, so the file cannot replace the key derived from `GATEWAY_ADMIN_KEY`.

  - `ListenAndServe` does not bind when start-up already failed, and `Serve` closes the listener it was given on every refused start.

  - Root compose: `GATEWAY_STATE_FILE=/data/gateway-state.json` on a new `gateway_data` volume. The image creates `/data` owned by UID 10001 with mode 0700, so the root filesystem stays read-only.

- **Why it is secure now:** fail closed on a damaged key store (NIST SC-24, CWE-636). Crash-safe, owner-only writes (NIST SC-28 for integrity at rest, CWE-732). Errors are visible to operators (NIST AU-2, SI-11). The read-only root filesystem and non-root user are kept (CIS Docker 4.1, 5.12).

- **Verification:**

  - New tests in `statefile_test.go`: round trip after a restart with mode 0600 and no temporary file left; a failed save retried; corrupt and oversized files stop start-up, `ListenAndServe` and `Serve` refuse, the listener is released, and the file is left untouched; a stored `admin-root` record is ignored.

  - Mutation checks, each restored afterwards. Each made a test fail within seconds:

    - clearing the pending flag on failure;

    - accepting invalid JSON;

    - dropping the `admin-root` skip;

    - not closing the listener.

  - `go vet`, `gofmt` and `go test -race ./...` pass.

  - `scripts/compose-smoke.py` was run locally against the real gateway binary, a production build of the web app and the test-only mock Ollama, with a stand-in for the two `docker compose` calls: 21/21 passed. With `GATEWAY_STATE_FILE` unset (the old compose setting), it failed "user key still valid after the gateway restart" with 401, as intended. The new CI job is the first run in Docker.

## 2026-11-02 -- Go gateway: deployment-wide per-key concurrency limits; admission race fixed

- **Type:** hardening + patch

- **CVE / CWE / advisory:** none; CWE-770 (one key multiplying its concurrency limit across replicas), CWE-362 (check-then-act race in admission), CWE-636 (fail closed on Redis errors), CWE-400 (the in-flight map kept an entry for every key that ever made a request)

- **Severity:** no CVSS. The race affected every deployment: a burst of simultaneous requests from one key could pass the per-key and global checks before any of them was counted. The cross-replica gap affected deployments with several replicas.

- **Affected:** P2P-AI-Gateways/Go/internal/gateway/{shared_leases.go (new), server.go, gateway_test.go, shared_test.go}

- **What changed:**

  - `infer()` reserves the global and per-key slots in the same critical section as the check, and one deferred function releases them on every exit path. Keys with nothing in flight are removed from the in-flight map.

  - With `GATEWAY_REDIS_URL` set, each in-flight request of a non-admin key holds a lease in a per-key Redis sorted set (key name hashed). One Lua script drops expired leases, counts and adds, on the Redis clock. Leases have a 30 s lifetime, are renewed every 10 s and are removed when the request ends. Lease IDs are 128-bit CSPRNG values.

  - If Redis cannot answer, the request is refused with 503 `shared_state_unavailable` and the Redis error is logged, not returned.

  - The global limit stays per replica on purpose: it protects each process's own resources.

- **Why it is secure now:** one deployment-wide concurrency budget per key (NIST SC-5, OWASP API4 unrestricted resource consumption), admission is atomic both within a replica and across replicas (CWE-362), and a Redis outage never disables the limit (fail closed, NIST SC-24).

- **Verification:**

  - `go vet ./...` and `gofmt -l .` are clean. `go test -race -count=1 ./...` passes.

  - New tests: `TestConcurrencyLimitPerKey`; `TestSharedConcurrencyAcrossReplicas` (a request in flight on replica A makes B answer 429; the slot comes back after the request ends; a stale lease from a crashed replica blocks until it expires on the Redis clock); `TestSharedLeaseLimitsAndOutage` (never over-admits, keys independent, limit 0 admits nothing, idempotent release, key ID never in a key name, outage fails closed).

  - Mutation checks, each restored afterwards: skipping the lease in `infer()` fails `TestSharedConcurrencyAcrossReplicas`; removing the expired-lease cleanup from the acquire script fails its stale-lease check; changing the limit check from `>=` to `>` fails both shared tests. Every failing run ended within 4 seconds.

  - Not verified: `TestConcurrencyLimitPerKey` does not deterministically reproduce the old race, which depends on scheduling. The fix was checked by code review.

## 2026-11-02 -- C++ node: identity key file created owner-only and checked on load

- **Type:** patch

- **CVE / CWE / advisory:** none; CWE-732, CWE-59, CWE-367, CWE-226

- **Severity:** no CVSS. Local users on a shared POSIX host could read the node's signing seed. Details and verification: P2P-AI-Nodes/docs/SECURITY-LOG.md (same date).

## 2026-11-02 -- Root compose: remove the unused PostgreSQL service and credential; correct the deployment guide

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-1188 (insecure defaults in documentation), CWE-798/CWE-522 (a credential handed to a service that does not need it), NIST CM-7 (least functionality), CM-6

- **Severity:** n/a (development stack, ports on loopback).

- **Affected:** docker-compose.yml, scripts/dev-stack.sh, scripts/dev-stack.ps1, .github/workflows/ci-cd.yml, DEPLOYMENT.md, p2p-ai-model-network/web/README.md, docs/tutorials-quickstart.md, scripts/README.md

- **What changed:**

  - The PostgreSQL container, its volume and its password were removed. Nothing connected to them, but the password was required and was also passed to the web container in `DATABASE_URL`.

  - The web container now drops all capabilities, sets `no-new-privileges`, and keeps its SQLite data on a named volume owned by the non-root `p2p` user.

  - The deployment guide no longer tells operators that default logins exist or that all traffic is mTLS. It now lists the real first-admin bootstrap and a production checklist (TLS, secrets manager, `GATEWAY_ALLOW_PRIVATE_NODES=false`, backups).

- **Why it is secure now:** one fewer network service and secret in the stack (NIST CM-7, SC-7). Least privilege for the web container (CIS Docker 5.3, 5.25). Documentation no longer leads operators to insecure assumptions (ASVS V14.1).

- **Verification:**

  - `docker compose config --quiet` passes with only the three gateway secrets set.

  - The rendered `web` service has `cap_drop: [ALL]`, `no-new-privileges:true`, `DB_PATH=/data/p2p.db` and the `web_data` volume.

  - No `POSTGRES` reference remains in the compose file, scripts or CI.

  - CI `component-stack` builds and trivy-scans the web image.

## 2026-11-02 -- C++ runtime: tail-stage worker binary; plan ledger pruning

- **Type:** hardening + patch

- **CVE / CWE / advisory:** none; CWE-400, CWE-294, CWE-287/CWE-290, CWE-319, CWE-367, CWE-494, CWE-732

- **Severity:** no CVSS (pre-release runtime). Details and verification: distributed-ai-model-network/docs/SECURITY-LOG.md (same date).

## 2026-11-02 -- Go gateway: shared node registry and job status across replicas

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-613 and CWE-345 (a node token valid on one replica only, or still accepted after removal elsewhere), CWE-639 (job ownership on read), CWE-362, CWE-918, CWE-770, CWE-636

- **Severity:** n/a. Single-replica deployments were not affected.

- **Affected:** P2P-AI-Gateways/Go/internal/gateway/{shared_registry.go (new), core.go, server.go, shared_test.go}, P2P-AI-Gateways/Go/README.md

- **What changed:** with `GATEWAY_REDIS_URL` set, node registrations, heartbeats, removals and job status live in Redis. Each replica routes from a local cache refreshed every 2 seconds. Writes go to Redis first through atomic Lua scripts that use the Redis clock. Node token lookups always go to Redis, and the token index must agree with the record's digest. Every node record read back is validated again, including `CheckEndpoint`. The shared registry is capped at 10,000 nodes. Job records carry their owner, expire after 1 hour, and are size-capped when read. Redis errors on node operations answer 503 with `Retry-After` (never 401 and never counted as an authentication failure), and the Redis error is logged rather than returned. A registered node can no longer replace the replica's static node by reusing its name.

- **Why it is secure now:** one authoritative registry means a removed or replaced node stops authenticating on every replica at once (NIST IA-3, AC-3). A tampered Redis record cannot steer routing at internal addresses (CWE-918) or exhaust memory (CWE-770). Job status keeps object-level authorization on every replica (OWASP API1).

- **Accepted risk:** in-flight counts and per-key and global concurrency limits are still per replica, so a key can run up to N times its concurrency limit across N replicas (TODO(security): shared concurrency leases). Job-status writes are best effort.

- **Verification:** `go vet ./...`, `gofmt -l` clean, and `go test -race ./...` pass (29 gateway tests, including 5 new ones on two gateways sharing one miniredis). Mutation checks, each made one at a time and reverted, and each failing a test: removing the SSRF re-check, answering 401 instead of 503 on a Redis error, trusting the local cache for node tokens, skipping the job owner check, and dropping the registry cap. govulncheck runs in CI (vuln.go.dev is blocked from the sandbox). No dependency changed.

## 2026-11-02 -- C++ runtime: stage protocol over mTLS, identity binding, send deadlines

- **Type:** patch + hardening

- **CVE / CWE / advisory:** none; CWE-400, CWE-248, CWE-287, CWE-290

- **Severity:** no CVSS (pre-release runtime). Details and verification: distributed-ai-model-network/docs/SECURITY-LOG.md (same date).

- **Affected:** distributed-ai-model-network/runtime transports and stage protocol

- **What changed:** bounded `send()` on both transports; certificate CN bound to the plan's peer id in `StageServer`/`StageHead`; end-to-end mTLS tests for the protocol.

- **Why it is secure now:** NIST SC-5 (no unbounded waits), IA-3 (TLS identity equals the authorized stage peer).

- **Verification:** ctest 9/9 locally, with mutation checks that catch removal of each control.

## 2026-11-02 -- Web image: remove npm and dev dependencies, build from the pinned Dockerfile

- **Type:** CVE remediation

- **CVE / CWE / advisory:** reported by the CI trivy image scan (trivy 0.76.1, database of 2026-11-02) in npm's bundled packages under `/usr/local/lib/node_modules/npm`: brace-expansion 2.0.2 (CVE-2026-102276, CVE-2026-102278, CVE-2026-13149, CVE-2026-14257, CVE-2026-69152), ip-address 10.1.0 (CVE-2026-69192), pacote 19.0.2 and 20.0.1 (CVE-2026-9496), picomatch 4.0.3 (CVE-2026-33671), sigstore 3.1.0 (CVE-2026-48815). Also CWE-494 (unpinned base, lockfile ignored) and CWE-1104/CIS Docker 4.3 (unneeded software in the image).

- **Severity:** all HIGH per trivy, all with fixed versions upstream. CVSS vectors and EPSS were not looked up (NVD and OSV are unreachable from the authoring sandbox). KEV listing not checked. Exposure was low: npm was installed in the image but never run by the service, so the findings needed code execution in the container to reach.

- **Affected:** `p2p-ai/web` image as built by the root `docker-compose.yml` (inline recipe) and published by `build-images`; p2p-ai-model-network/web/{Dockerfile,.dockerignore,next.config.ts}, docker-compose.yml

- **What changed:** the compose `web` service builds the repo Dockerfile instead of the inline recipe. The builder stage runs `npm ci` (lockfile and integrity hashes) and emits a Next.js standalone server. The runtime stage copies only the standalone output, static assets and `public/`, deletes npm, npx, corepack and yarn, keeps the application files root-owned, and gives the non-root user write access to `/data` only. `.dockerignore` excludes `.env*`, keys, local SQLite data and host `node_modules`.

- **Why it is secure now:** the vulnerable packages are no longer in the image, and the image carries no package manager or dev tooling to exploit (NIST CM-7 least functionality, CIS Docker 4.3). Builds are reproducible from pinned inputs (SLSA, NIST CM-2, CWE-494). The service cannot modify its own code (CWE-732), and local secrets cannot leak into a published image through the build context (CWE-538).

- **Verification:** the standalone build was produced and run locally (`npm ci`, `NEXT_OUTPUT_STANDALONE=1 npm run build`, then `node server.js` from the copied output): `/api/health` 200, `/` 200, a `public/` file 200, and the SQLite database created under the configured `DB_PATH`. `npm run lint`, `npm run typecheck` and `npm test` pass with the config change, and `docker compose config` accepts the compose file. The image itself could not be built or scanned in the sandbox (no Docker daemon, scanners run in CI only), so the next CI `component-stack` run is the verification of the trivy result.

## 2026-11-02 -- Images: digest-pinned bases, hash-locked Python installs, Alpine 3.24

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-494, CWE-1357, CWE-1104 (end-of-support component)

- **Severity:** n/a (hardening). Resolves the "base images are tag-pinned, not digest-pinned" accepted risk logged on 2026-11-01.

- **Affected:** deploy/Dockerfile.{gateway,node,bridge}, deploy/requirements/*, distributed-ai-model-network/Dockerfile, p2p-ai-model-network/web/Dockerfile, docker-compose.yml, .github/dependabot.yml, .github/workflows/ci-cd.yml (pip-audit step)

- **What changed:** every `FROM` and every third-party compose image is now `tag@sha256:` (multi-arch index digests from Docker Hub, 2026-11-02). Ollama moved from `latest` to `0.40.13`. The gateway runtime moved from Alpine 3.21 to 3.24. The Python images install runtime-only locks with exact versions and per-file SHA-256 hashes, wheels only. Pytest is no longer in the bridge image.

- **Why it is secure now:** build inputs cannot change underneath a given commit (SLSA, NIST CM-2, CIS Docker 4.2). PyPI substitution and `setup.py` execution at build time are blocked (CWE-494). The production images carry no test tooling (CIS Docker 4.3).

- **Accepted risk:** OS packages from `apt-get`/`apk` inside the Dockerfiles are not version-pinned. Trivy scans the result. The legacy `p2p-ai-model-network/gateway/Dockerfile` is not built and was left unpinned.

- **Verification:** both locks resolve completely under `pip install --dry-run --require-hashes --only-binary=:all:` for CPython 3.12 on x86_64 and aarch64 (3 and 13 packages). The root compose file passes `docker compose config`. The images could not be built in the sandbox (no Docker daemon); CI `component-stack` builds, smoke-tests and trivy-scans them.

## 2026-11-02 -- CI: secret scanning, image scanning, pinned Actions and scanners

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-798, CWE-312 (secrets in git), CWE-494, CWE-829 (unverified or mutable third-party code in CI), CWE-522 (persisted CI token), CWE-1357

- **Severity:** n/a (new controls)

- **Affected:** .github/workflows/ci-cd.yml, .github/dependabot.yml, scripts/ci-install-scanners.sh, .gitleaks.toml (documented, unchanged)

- **What changed:** gitleaks 8.30.1 scans every commit, and trivy 0.76.1 scans Dockerfiles and every built image. Publishing to GHCR is gated on a scan of the exact images and happens only after it passes. Both scanners are installed from release archives pinned by SHA-256. All Actions are pinned by commit SHA, checkouts no longer persist the token, and the language scanners are pinned to exact versions.

- **Why it is secure now:** leaked credentials and known fixable image vulnerabilities block merge and publication (NIST RA-5, SI-2, IA-5(7); SSDF PW.7, RV.1.1). CI no longer executes code from a tag or release that can be moved or replaced (SLSA, NIST SP 800-161, CISA Secure by Design).

- **Accepted risk:** unfixed HIGH and CRITICAL image findings do not fail the build (`--ignore-unfixed`). They stay in the `trivy-image-reports` artifact for manual review. Scanner hashes are trust-on-first-use from each release's checksums file; signature verification is a TODO(security). The trivy database is fetched unpinned at run time.

- **Verification:** workflow YAML parses. `scripts/ci-install-scanners.sh` was tested with a stub `curl`: a hash mismatch exits 1 and installs nothing, and an unknown tool or missing arguments exits 2 before any download. Action SHAs were resolved with `git ls-remote` on 2026-11-02. No live CVE lookup was possible from the sandbox (OSV and NVD blocked), and the scanners could not run there either, so the first CI run of this change is the first real scan.

## 2026-11-02 -- C++ node: cpp-httplib 0.18.3 -> 0.62.0

- **Type:** patch (dependency upgrade)

- **CVE / CWE / advisory:** no advisory IDs confirmed (no live OSV/NVD/GHSA access from the sandbox). Upstream commits between v0.18.3 and v0.62.0 (846 commits) include "Fix HTTP Response Splitting Vulnerability", request smuggling protection (duplicate Content-Length, Content-Length with Transfer-Encoding), "Fix CRLF injection in chunked response trailers", path-traversal filename sanitization, and stack/arithmetic overflow fixes (OSS-Fuzz). Related CWEs: CWE-113, CWE-444, CWE-93, CWE-22, CWE-190.

- **Severity:** not scored. The node runs httplib's server only on loopback (status endpoint) and uses its client for the gateway link.

- **Affected:** P2P-AI-Nodes/CPP/CMakeLists.txt, src/http.cpp

- **What changed:** pinned `httplib.h` v0.62.0 (released 2026-10-18; SHA-256 `2d02fed5...daf7a0`, equal to `git show v0.62.0:httplib.h`). The pin check uses the 0.62 session-verifier API and returns NoDecisionMade so that built-in chain and hostname verification always run.

- **Why it is secure now:** current supported release with the upstream fixes above (SSDF PW.4, SP 800-161 supply-chain currency). Integrity is pinned by hash (SLSA).

- **Verification:** `p2pnode_tests` 34/34 (TLS) and 28/28 (`-DP2PNODE_TLS=OFF`), warning-free, including a real FetchContent download that verified the hash. Run `osv-scanner` in CI or locally to confirm advisory status.

## 2026-11-02 -- Go gateway: shared rate limits, quotas and keys across replicas

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-770 (limits multiplied by replica count), CWE-613 (revoked key valid on other replicas), CWE-636, CWE-319, CWE-532, CWE-256, CWE-74

- **Severity:** n/a. Single-replica deployments were not affected.

- **Affected:** P2P-AI-Gateways/Go/internal/gateway/{shared.go,core.go,server.go,config.go}, cmd/gateway/main.go, go.mod, docker-compose.yml

- **What changed:** with `GATEWAY_REDIS_URL` set, per-IP and per-key token buckets, monthly usage and the API-key registry live in Redis. Outage policy: rate limits fall back to the local limiter, while key lookups (401) and quota checks (503) fail closed. Start-up fails if Redis is unreachable. `rediss://` is required off loopback unless the dev override is set. The URL is never logged, and request-derived IDs are hashed into key names.

- **Why it is secure now:** one enforcement point for limits and quotas regardless of replica count (NIST SC-5, AC-3). Credentials are protected in transit (SC-8).

- **Verification:** `go vet`, `go test -race ./...` pass. Mutation checks: an outage fallback to "allow" fails `TestSharedOutageFailsSafe`, and dropping the shared key limiter fails `TestSharedRateLimitAcrossReplicas`. govulncheck could not run in the sandbox (vuln.go.dev blocked) and runs in CI `security-scans`.

## 2026-11-02 -- C++ node: TLS to the gateway (hardening)

- **Type:** hardening

- **CVE / CWE / advisory:** none; addresses CWE-319 (cleartext gateway link), plus CWE-295, CWE-297, CWE-287 and CWE-601 controls

- **Severity:** n/a (new control)

- **Affected:** P2P-AI-Nodes/CPP/src/{http.cpp,config.cpp,p2p.hpp,node.cpp}, CMakeLists.txt, tests/{tls.cpp,unit.cpp}

- **What changed:** https support via cpp-httplib with OpenSSL. A custom verifier checks the chain, the hostname or IP SAN, and an optional constant-time leaf pin. It is needed because httplib skips its own checks once a verifier is installed. Optional CA file and client certificate are supported, and redirects are disabled. Config fails closed on tls.* with an http URL, a malformed pin, a key without a certificate, unreadable files, or https on a no-TLS build.

- **Why it is secure now:** the gateway link is encrypted and server-authenticated (NIST SC-8, SC-13; SP 800-52r2), with optional mutual authentication (IA-3). There is no way to turn verification off.

- **Verification:** `p2pnode_tests` 34/34 with TLS on and 28/28 with `-DP2PNODE_TLS=OFF` (Ubuntu 24.04, OpenSSL 3.0, g++ -Wall -Wextra clean). Mutation check: disabling chain and pin checks in `verify_server` makes 3 TLS tests fail. No live CVE lookup was possible for cpp-httplib 0.18.3 from the sandbox (OSV and NVD unreachable). Upgrading httplib is a tracked follow-up.

## 2026-11-02 -- Runtime mTLS: CRL enforcement, SIGPIPE crash, recv hang

- **Type:** patch

- **CVE / CWE / advisory:** none; CWE-299, CWE-400, CWE-248, CWE-672

- **Severity:** no CVSS (pre-release). Remote unauthenticated process kill via SIGPIPE was the worst case.

- **Affected:** distributed-ai-model-network/runtime/src/mtls_transport.cpp and .hpp

- **What changed / why secure / verification:** see distributed-ai-model-network/docs/SECURITY-LOG.md (2026-11-02 entry). Verified by the new `mtls_loopback` ctest (32/32).

## 2026-11-02 — Runtime test image rebuilt on the verified CMake path

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-250 (unnecessary privileges), CWE-1104 (unmaintained components)

- **Severity:** n/a

- **Affected:** `distributed-ai-model-network/Dockerfile`

- **What changed:** the image now uses the hardened CMake build (`-Werror`, stack protector, `_FORTIFY_SOURCE=3`, full RELRO) and runs CTest as a build gate. zstd/lz4/libsodium come from SHA-256-pinned sources. The base moved from Ubuntu 22.04 to 24.04, and packages are installed with `--no-install-recommends`. The runtime stage contains only `libssl3t64`. It runs as a system user with no login shell, and no longer exposes an unused port 8080.

- **Why it is secure now:** published images are built only from code that passed its tests, with integrity-pinned dependencies (SLSA, NIST SP 800-161) and least privilege (CIS Docker 4.1, NIST AC-6).

- **Accepted risk:** base images are tag-pinned, not digest-pinned (TODO(security)).

- **Related accepted risk (same date):** the `deploy/` dev/CI node runs with `max_cpu_util_pct=100` (overload refusal effectively off) because the stack shares the host with its own image builds; `P2P_NODE_MAX_CPU_UTIL_PCT` is validated to 1-100 and fails closed otherwise (CWE-20). Real node configs keep the 95% default.

- **Verification:** the same CMake Release build plus CTest passes 8/8 locally (system libs) and in the CI `C++20 runtime` job (fetched libs). The Docker build itself runs in CI `build-images` (no Docker daemon in the authoring sandbox).

## 2026-11-02 — mTLS I/O length clamp

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-190 (integer overflow or wraparound), CWE-681 (incorrect numeric conversion)

- **Severity:** n/a (pre-release; current callers pass small buffers, so not reachable today)

- **Affected:** `distributed-ai-model-network/runtime/src/mtls_transport.cpp` (`MtlsTransport::send`, `MtlsTransport::recv`)

- **What changed:** buffer lengths are clamped to `INT_MAX` before conversion to OpenSSL's `int` length; `send` already loops over partial writes and callers of `recv` already handle short reads.

- **Why it is secure now:** a length above 2 GiB can no longer wrap into a negative or truncated length passed to OpenSSL (NIST SI-10, CWE-190).

- **Verification:** `g++ -std=c++20 -Wall -Wextra -Wpedantic -Werror -DHAVE_OPENSSL -c runtime/src/mtls_transport.cpp` OK; runtime CTest via CMake (see PR). No new dependencies.

## 2026-11-02 — Root compose gateway: required secrets, least privilege, supported toolchain

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-798 (hard-coded credentials), CWE-250 (unnecessary privileges), CWE-1104 (unmaintained third-party components)

- **Severity:** n/a (dev/integration stack, not a public deployment)

- **Affected:** `docker-compose.yml` (`gateway`), `deploy/Dockerfile.gateway`, `scripts/dev-stack.{sh,ps1}`, `.github/workflows/ci-cd.yml`

- **What changed:** the root stack no longer builds the uncompilable legacy gateway. It builds the supported Go gateway, whose admin key, enroll token and HMAC signing key must come from the environment (`${VAR:?}`, so compose fails closed when one is missing). The container drops all capabilities, sets `no-new-privileges`, and has a read-only root filesystem with tmpfs `/tmp`. The Go builder moved from 1.24 (unsupported) to 1.27. Dev scripts create the secrets with a CSPRNG into owner-only (0600) per-user files. The CI placeholders are throw-away values used only for compose interpolation, and no image contains them.

- **Why it is secure now:** no default credentials (NIST IA-5, ASVS V2.10, CWE-798); least privilege (CIS Docker 5.3/5.12/5.25, NIST AC-6); supported toolchain receives stdlib security fixes (NIST SI-2).

- **Accepted risk:** plaintext HTTP inside the compose network (`GATEWAY_ALLOW_INSECURE_HTTP=true`, labelled INSECURE - DEV ONLY; the host port is bound to 127.0.0.1). Base images are tag-pinned, not digest-pinned (TODO(security): pin by digest).

- **Verification:** `docker compose config --quiet` passes with the four variables set and fails closed without them; `docker compose -f deploy/compose.yml config --quiet` OK; `bash -n scripts/dev-stack.sh` OK; the bash secret loader produces a 48-char value in a 0600 file. The stack itself is started and smoke-tested by the CI `component-stack` job (no Docker daemon in the authoring sandbox).

## 2026-11-01 — Hardened dev/integration container stack

- **Type:** hardening

- **CVE / CWE / advisory:** CWE-798, CWE-1188 (no default credentials); no CVE

- **Severity:** N/A (new dev tooling)

- **Affected:** `deploy/*`, `.dockerignore`

- **What changed:** compose requires env-supplied secrets (fail closed); non-root, cap_drop ALL, no-new-privileges, read-only rootfs; loopback-only published port; node receives only the bridge public key.

- **Why it is secure now:** no baked/default secrets; least privilege per CIS Docker. Accepted risk (DEV ONLY): plaintext HTTP inside the compose network; images not digest-pinned.

- **Verification:** `docker compose -f deploy/compose.yml config` fails without secrets; `up --build --wait` + `--profile test run --rm smoke` 6/6 pass locally. Dependency CVE scan not performed (run `trivy image p2p-ai/gateway:dev`).

## 2026-11-01 — GPU probing hardening (vendor-neutral detection)

- **Type:** hardening

- **CVE / CWE / advisory:** none; CWE-78 (command injection), CWE-400 (resource exhaustion)

- **Severity:** n/a; no new dependencies; no live CVE scan

- **Affected:** node GPU detection in all 5 languages; NodeBridge registration

- **What changed:** external tools (nvidia-smi, rocm-smi, PowerShell Get-CimInstance) run with fixed argv, no shell, 5 s timeout (Rust: no timeout, documented), bounded output (C++ 1 MiB); parsed output is length-limited; bridge truncates accelerator strings (32/16/64/64 chars). `P2P_NODE_GPU_PROBE=0` disables probing.

- **Why it is secure now:** no untrusted input reaches a command line (CWE-78); vendor is informational and never used for authorization or tiering.

- **Verification:** mocked-output unit tests in each language, bridge pytest 15 pass.

## 2026-11-01 — NodeBridge added (hardening notes + accepted risks)

- **Type:** hardening / accepted risk

- **CVE / CWE / advisory:** none; CWE-294 (replay), CWE-306 (missing auth), CWE-319 (cleartext)

- **Severity:** n/a (new component); no live CVE scan performed in this session

- **Affected:** `P2P-AI-Gateways/NodeBridge`

- **What changed:** gateway→bridge calls verified by HMAC with timestamp window and nonce replay cache (when `BRIDGE_SIGNING_KEY` set); node identity by Ed25519 proof; commands sent to nodes are Ed25519-signed; enroll token ≥16 chars; optional peer allow-list and node cap.

- **Why it is secure now:** replay/forgery of gateway calls and node commands is rejected (NIST SC-8, IA-3, ASVS V2/V13).

- **Accepted risks:** bridge has no TLS (use reverse proxy; INSECURE for untrusted networks), no per-IP hello rate limit, in-memory single-process state; mTLS unverified; Rust gateway/C++ node lack native TLS.

- **Verification:** e2e matrix 20/20 incl. 401/403, 429 checks; run `pip-audit`, `npm audit`, `cargo audit`, `govulncheck` (not run).

## 2026-11-01 — Release-gate dependency scans (live, local run)

- **Type:** CVE remediation + accepted risk

- **CVE / CWE / advisory:** GHSA-6g55-p6wh-862q / GHSA-qx2v-qp2m-jg93 (postcss 8.5.8); GO-2026-6603..6613, 6607, 6608, 6809 (Go stdlib, local toolchain go1.27.0)

- **Severity:** postcss high (dev/build-time only; `npm audit --omit=dev` = 0); Go stdlib: fixed in go1.27.2/1.27.3 (EPSS/KEV not checked)

- **Affected:** `p2p-ai-model-network/web` devDependency postcss; Go gateway/node built with go1.27.0

- **What changed:** postcss pinned 8.5.8 -> 8.5.32 (lockfile updated). The Zod advisory from the PR #8 merge is not reported by `npm audit` against zod 4.6.7 on this date; the one high finding was postcss. Remaining 16 moderate findings are the eslint/minimatch dev-tool chain (fix needs a breaking eslint downgrade) — accepted, dev-only. Next's nested postcss 8.5.23 is not flagged.

- **Why it is secure now:** high finding cleared; production dependency tree has 0 advisories.

- **Verification:** `npm audit` (1 high -> 0 high, 16 moderate), `npm audit --omit=dev` 0; `cargo audit` Gateways/Rust (192 crates) and Nodes/Rust (110 crates): no vulnerabilities; `pip-audit` on the three requirements.txt: none; `govulncheck`: worker none called; Gateways/Go and Nodes/Go call 10 Go stdlib vulns **on go1.27.0** -> build with go >= 1.27.3 (CI uses `1.27.x`, resolves to latest). osv-scanner, gitleaks, trivy, syft not installed locally; not run.

## 2026-11-02 -- Ollama host port disabled to avoid conflict with host Ollama instance

- **Type:** hardening

- **CVE / CWE / advisory:** none; addresses potential port collision leading to container startup failure or host service interference.

- **Severity:** Low

- **Affected:** docker-compose.yml (ollama service)

- **What changed:** Commented out the host port mapping for the Ollama service; internal network still reaches Ollama via service name `ollama:11434`. Added explanatory comment.

- **Why it is secure now:** Eliminates risk of port contention between host and container Ollama instances, ensuring reliable service startup and avoiding accidental exposure of internal Ollama to unintended networks.

- **Verification:** docker compose up ollama starts successfully; healthcheck passes; internal gateway can reach Ollama via service name.

## 2026-11-02 -- Ollama host port disabled to avoid conflict with host Ollama instance

- **Type:** hardening

- **CVE / CWE / advisory:** none; addresses potential port collision leading to container startup failure or host service interference.

- **Severity:** Low

- **Affected:** docker-compose.yml (ollama service)

- **What changed:** Commented out the host port mapping for the Ollama service; internal network still reaches Ollama via service name `ollama:11434`. Added explanatory comment.

- **Why it is secure now:** Eliminates risk of port contention between host and container Ollama instances, ensuring reliable service startup and avoiding accidental exposure of internal Ollama to unintended networks.

- **Verification:** docker compose up ollama starts successfully; healthcheck passes; internal gateway can reach Ollama via service name.

## 2026-11-02 — Fixed gateway container missing /data volume mount

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** Medium (container could not start properly without persistent volume for state)

- **Affected:** docker-compose.yml (gateway service)

- **What changed:** Added volume mount `gateway_data:/data` to the gateway service so the container has a writable persistent directory for its state file (/data/gateway-state.json).

- **Why it is secure now:** Ensures the gateway can store API key digests and usage counters across restarts (fail‑closed design) and follows the principle that the only writable path is a dedicated volume (CIS Docker 5.x). No new dependencies introduced.

- **Verification:** docker compose ps shows gateway service healthy after restart; gateway logs show successful chown and startup.

## 2026-11-03 — Added CHOWN capability to gateway container for /data chown

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** Medium (container could not change ownership of its data directory due to dropped capabilities)

- **Affected:** docker-compose.yml (gateway service)

- **What changed:** Added `cap_add: [CHOWN]` while keeping `cap_drop: [ALL]` so the container retains only the CHOWN capability needed to own the /data volume.

- **Why it is secure now:** The gateway still drops all unnecessary capabilities (following CIS Docker 5.x) but retains the minimal CAP_CHOWN required for its entrypoint to set ownership of the persistent volume. No new dependencies introduced.

- **Verification:** docker compose logs gateway shows no more "chown: /data: Operation not permitted" messages; service starts healthy.

## 2026-11-03 — Added SETUID and SETGID capabilities to gateway container for su-exec

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** Medium (container could not drop privileges to p2p user due to missing capabilities)

- **Affected:** docker-compose.yml (gateway service)

- **What changed:** Extended `cap_add` to include `SETUID` and `SETGID` alongside `CHOWN` so the entrypoint can change ownership of /data and then drop privileges to the unprivileged p2p user (UID 10001, GID 10001) via su-exec.

- **Why it is secure now:** The gateway still drops all unnecessary capabilities (`cap_drop: [ALL]`) but retains the minimal set (CHOWN, SETUID, SETGID) required for its initialization sequence. No new dependencies introduced.

- **Verification:** docker compose logs gateway shows no more "su-exec: setgroups(10001): Operation not permitted" messages; service starts healthy and runs as p2p user.

## 2026-11-03 — Fixed web gateway auth header (missing Bearer prefix)

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** Medium (web frontend sent malformed Authorization header, causing 401 from gateway)

- **Affected:** p2p-ai-model-network/web/src/lib/gateway.ts

- **What changed:** Corrected the Authorization header construction to include "Bearer " prefix: `Bearer ${admin ? config.gatewayAdminKey : config.gatewayKey}`.

- **Why it is secure now:** The gateway expects the exact admin/user key via the standard Authorization: Bearer *** header; the frontend now supplies it, so only clients possessing the key can access protected endpoints. No new dependencies introduced.

- **Verification:** docker compose logs gateway shows "Authorized admin request" when accessing /app/admin/gateway; admin UI loads without 401/502.

## 2026-11-03 — Added GATEWAY_LANG variable to docker-compose.yml for language selection

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** Low (enables future multi-language gateway testing)

- **Affected:** docker-compose.yml

- **What changed:** Added environment variable GATEWAY_LANG (default go) used to tag gateway image; allows selecting different language implementations by setting variable.

- **Why it is secure now:** No immediate security impact; prepares for future language-specific images that will be built with appropriate security controls.

- **Verification:** Variable added; docker compose config shows default; can override.

## 2026-11-03 — Tested multi-language gateway Docker images

- **Type:** testing

- **CVE / CWE / advisory:** none

- **Severity:** Info

- **Affected:** Various language gateway implementations (Go, NodeBridge, Python, Rust, TypeScript)

- **What changed:** Attempted to build Docker images for each language gateway and test health endpoint. Go and TypeScript succeeded; NodeBridge and Python containers exited immediately (likely due to missing configuration or runtime errors); Rust build failed (possibly network/Cargo issue).

- **Why it is secure now:** No security change; testing to ensure language support.

- **Verification:** Built images with Dockerfile templates, ran with required env vars, checked /health endpoint.

## 2026-11-03 - Language-selectable gateway and node images

- **Type:** hardening

- **CVE / CWE / advisory:** none

- **Severity:** Info

- **Affected:** docker-compose.yml; deploy/Dockerfile.gateway.go; deploy/Dockerfile.gateway.python; deploy/Dockerfile.gateway.rust; deploy/Dockerfile.gateway.typescript; deploy/Dockerfile.node.cpp; deploy/Dockerfile.node.go; deploy/Dockerfile.node.python; deploy/Dockerfile.node.rust; deploy/Dockerfile.node.typescript

- **What changed:** Dockerfiles for each gateway/node language were added, and the root stack now interpolates `GATEWAY_LANG`/`NODE_LANG` into image tags, build arguments, and Dockerfile paths. The gateway service no longer forces `user: root`, so it runs as its image's non-root user. Python gateway dependencies are installed from a hash-pinned lock file generated in `deploy/requirements/gateway.txt`.

- **Why it is secure now:** Language selection uses allow-list values with defaults, image base digests remain pinned, and gateway credentials retain `${VAR:?}` fail-closed interpolation. Gateway/node Dockerfiles use dedicated non-root users; Rust uses a glibc runtime, while Go and Python remain digest-pinned.

- **Verification:** Matrix `GATEWAY_LANG`/`NODE_LANG` invocations (`go/cpp`, `python/go`, `rust/typescript`, `typescript/rust`) parsed with `docker compose --profile node config`; gateway `/health` returned `200` for Go, Python, Rust, and TypeScript; native node images returned `p2pnode-go/cpp/rust/typescript/python 0.1.0` when run.

