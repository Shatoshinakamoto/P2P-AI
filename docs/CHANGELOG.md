## 2026-11-17 - Go is the only gateway (ADR-031)

Pheonix's choice of 2026-11-17 on the decision card ("Go only, retire the rest"). Decision: [DECISIONS.md ADR-031](DECISIONS.md#adr-030--ship-the-go-gateway-only-retire-the-python-typescript-and-rust-gateways-and-nodebridge).

### Removed
- `P2P-AI-Gateways/Python`, `P2P-AI-Gateways/Rust` and `P2P-AI-Gateways/NodeBridge`; `deploy/Dockerfile.gateway.{python,rust,typescript}`, `deploy/Dockerfile.bridge`, `deploy/bridge_keygen.py`, `deploy/requirements/{bridge.in,bridge.txt,gateway.txt}`. The last commit with them is 56e497b.
- The `gateway-python`, `gateway-rust` and `gateway-typescript` release images (`scripts/release.py`).
- `scripts/e2e-tiers.ps1` and `scripts/e2e_tiers.py`: they needed NodeBridge's made-up hardware profiles and request log. A Go node-port version is a follow-up in [MASTER-TODO.md](MASTER-TODO.md).

### Changed
- `P2P-AI-Gateways/TypeScript` moved to `decentralized/gateway-core` (same package `p2p-gateway`): the decentralized gateway and the site image (`deploy/Dockerfile.site`) build on it. Its TLS test pair moved with it from the Rust gateway's fixtures (`.gitleaks.toml` updated).
- `scripts/e2e-matrix.py` attaches each node language straight to the Go gateway's node port (`GATEWAY_NODE_LISTEN`, enrollment token in an owner-only file), with no bridge; `scripts/e2e-matrix.ps1` is now a wrapper around it.
- The conformance runner defaults to `go`; `--gateway dts` builds `decentralized/gateway-core`.
- `scripts/test-all.*`, `lint-all.sh`, `build-all.sh`, `p2p.py setup|matrix`, `check_api_docs.py`, `decentralized/run.mjs setup`, CI jobs and audits, and the docs point at the Go gateway only.
- `scripts/local-ci.json` (merged from main): the `test-all` checks install only the Python node's requirements.
- `scripts/e2e_check.py`: a tool round trip that answers with `content: null` is a failed check instead of a crash.
- `docs/api/node-port.md` documents the decentralized gateway's loopback `/n/{secret}/api/chat` proxy route (it was only documented under NodeBridge).

### Tests
- Conformance: Go 129 of 129 and decentralized gateway 129 of 129 [run](../HistoryTest/runs/2026-11-17_084851Z_gateway-conformance_8120fba/RUN.md).
- `decentralized/gateway-core` 64 of 64 and `decentralized/gateway` 80 of 80 [run](../HistoryTest/runs/2026-11-17_084928Z_decentralized-gateway_8120fba/RUN.md).
- Node matrix on the Go node port with a mock Ollama, Python, Go and TypeScript nodes: 17 of 18 checks each; the one miss is the mock's tool answer (partial) [run](../HistoryTest/runs/2026-11-17_085018Z_e2e-matrix_8120fba/RUN.md).
- Script tests: 3 failures, all the same on main 56e497b (partial) [run](../HistoryTest/runs/2026-11-17_085151Z_scripts_5110a8c/RUN.md). An earlier run of these was recorded wrongly as pass and is marked invalid [run](../HistoryTest/runs/2026-11-17_085039Z_scripts_8120fba/RUN.md).

## 2026-11-17 - Sharded runtime: a stage can run on a GPU

Pheonix chose Vulkan first, the project's own stage runtime (not llama.cpp RPC), Qwen3 next, and tests on the PC only for now. Plan: "Sharded inference and GPU backends plan" (project doc). Guide: [sharded-inference.md, GPU stages](../P2P-AI-Distributed/CPP/docs/features/sharded-inference.md#gpu-stages).

### Added
- C++ stage executor: `GgmlStageConfig::backend` and `gpu_device_index`. A stage's weights and KV cache go to one GPU device (Vulkan, ROCm/HIP, CUDA or Metal, as compiled in), and each step runs through a ggml scheduler with the CPU as fallback.
- `p2p_stage_worker` and `p2p_stage_head`: `--backend cpu|vulkan|rocm|hip|cuda|metal` and `--gpu-device N` ([worker](commands/p2p-stage-worker.md), [head](commands/p2p-stage-head.md)). A startup line names the device and how much memory the stage uses.
- `resolve_inference_device()` (gguf_inference.hpp): the device rule the whole-model engine already used, shared with the stages.
- `test_sharded`: `P2PGPU_TEST_STAGE_BACKEND`, `P2PGPU_TEST_HEAD_GPU`, `P2PGPU_TEST_TAIL_GPU` run the real-model split on a GPU and compare it with single-node llama.cpp on the CPU. For the PC run with a 32B model: `P2PGPU_TEST_SPLIT` (uneven split), `P2PGPU_TEST_MAX_MODEL_GIB` and `P2PGPU_TEST_BASELINE=0`, plus a tokens-per-second line.
- Stage executor: Qwen3 dense models (`qwen3`): a norm on each Q and K head, no biases, and the head size from `attention.key_length` ([guide](../P2P-AI-Distributed/CPP/docs/features/sharded-inference.md#qwen3-dense)).

### Changed
- Weights the device cannot use for their op stay in host memory. Example: the 0.5B model's 145 MB output matrix is larger than the software Vulkan driver's largest storage buffer, so it stays on the CPU.
- Stages check the device's free memory before allocating, and the graph size grows with the stage's layer count.

### Fixed
- `test_inference` assumed no GPU device would ever be present. With one, loading its non-runnable test file gives `ModelNotAllowed`, which is right.

### Tests
- S0, before the change: the real Qwen2.5-0.5B split on the CPU, 19 of 19 suites ([run](../HistoryTest/runs/2026-11-17_085509Z_sharded_7d7ef72/RUN.md)).
- CPU build after the change: 19 of 19 ([run](../HistoryTest/runs/2026-11-17_090744Z_sharded_b2cf6ca/RUN.md); re-run [run](../HistoryTest/runs/2026-11-17_091006Z_sharded_8639108/RUN.md)).
- Vulkan build, both stages on Vulkan with Mesa's software driver: first run 18 of 19 because of the test expectation above ([run](../HistoryTest/runs/2026-11-17_090832Z_sharded_b2cf6ca/RUN.md)), re-run 19 of 19 plus the whole-model Vulkan smoke ([run](../HistoryTest/runs/2026-11-17_091053Z_sharded_8639108/RUN.md)). The split's 12 tokens equal the CPU baseline.
- Test knobs for the PC run: 19 of 19 with an uneven 16:8 split ([run](../HistoryTest/runs/2026-11-17_124621Z_sharded_b0085b4/RUN.md)); 19 of 19 after freeing the first stage pair before the tamper check ([run](../HistoryTest/runs/2026-11-17_125010Z_sharded_620d6a9/RUN.md)).
- Qwen3-0.6B split 14:14: the same 12 tokens as single-node llama.cpp, on the CPU ([run](../HistoryTest/runs/2026-11-17_125720Z_sharded_9ff9c55/RUN.md)) and with both stages on Vulkan ([run](../HistoryTest/runs/2026-11-17_125859Z_sharded_9ff9c55/RUN.md)). Each run also has the full ctest with Qwen2, 19 of 19.
- Not yet run on a real GPU. The 7900 XT + RX 580 run on Pheonix's PC is next (single host).

## 2026-11-17 - Go node: file history of project copies

### Added
- NODE-SPEC 9.2 and the Go node's file history (gap G2 for the desktop Files and history page): every file a workspace tool created, changed, moved or deleted, folders made, snapshot restores and copy refreshes, with sizes and line counts, kept per project copy in `.hist-<id>.jsonl` and served on the loopback status server as `GET /changes`. Metadata only; removed with the copy.

### Tests
- Cloud: 4 new tests and every Go package ([run](../HistoryTest/runs/2026-11-17_130005Z_node-go_b21c1a0/RUN.md)).

## 2026-11-17 - Desktop app and IDE installers, licence gate, multi-arch images with signed provenance

Thread "Ship signed installers and releases". Pheonix's choice (2026-11-17): the first installers have no Authenticode
signature; cosign-signed `SHA256SUMS` only.

### Added
- `scripts/release_app.py` (`build`, `sign`, `verify`, `upload`): Windows NSIS/MSI and Linux .deb/.rpm installers for the
  desktop app (`--app desktop`, tag `desktop-vX.Y.Z`) and the IDE (`--app ide --repo ...`), with LICENSE, NOTICE, notices,
  SBOM and build info; signed with the project cosign key; uploaded to a **draft** GitHub release with `gh`
  ([command](commands/release-app.md), [feature](features/desktop-installers.md)). Optional `--sign-thumbprint` for Authenticode later.
- `deploy/Dockerfile.build.tauri-linux`: pinned, non-root build environment for the Linux packages.
- `scripts/release-pc.ps1`: runs the build, sign, publish and upload stages on the Windows PC, reading the cosign passphrase and GHCR token with `Read-Host -AsSecureString` ([command](commands/release-pc.md)).
- `scripts/third_party_notices.py`: deny-by-default licence gate and `THIRD-PARTY-NOTICES.txt`, now committed in
  `P2P-AI-Desktop/app/src-tauri/` and bundled into the app ([command](commands/third-party-notices.md)).
- `release.py publish --platforms linux/amd64,linux/arm64`: multi-arch images with buildx, `cosign sign --recursive`, and
  cosign-signed SLSA provenance and SBOM per platform; `verify --images` checks them ([command](commands/release.md)).
- `release.py sign --dir` (a folder inside `dist/` only).
- Licence review of what ships: [files/licence-review.md](files/licence-review.md).

### Changed
- `tauri.conf.json` of the desktop app: publisher, licence, per-user NSIS install, SHA-256 signing digest, licence resources.
- `release.py publish` checks that `COSIGN_PASSWORD` unlocks `cosign.key` and that it matches `cosign.pub` before it builds or pushes anything. The first PC run pushed a test image and only then failed to sign it.
- The Linux builder now uses `rust:1.93-bookworm`; Tauri 2.12 needs Rust 1.90 or later, and the first PC build failed on 1.88.
- `release-pc.ps1` works in Windows PowerShell 5.1 without `-Root`, and has a `rotate-key` stage.

### Tests
- Cloud: release_app and notices unit tests 12 of 12 ([run](../HistoryTest/runs/2026-11-17_085240Z_release_13b1bc5/RUN.md)); release.py
  35 of 36, the one failure is on main already (desktop-commander sandbox missing from `IMAGES`)
  ([run](../HistoryTest/runs/2026-11-17_085241Z_release_13b1bc5/RUN.md)); licence gate on the desktop app
  ([run](../HistoryTest/runs/2026-11-17_085241Z_release_13b1bc5-2/RUN.md)); Linux .deb/.rpm build with the licence files installed
  ([run](../HistoryTest/runs/2026-11-17_085431Z_installers_13b1bc5/RUN.md); an earlier attempt is marked invalid:
  [run](../HistoryTest/runs/2026-11-17_085339Z_installers_13b1bc5/RUN.md)). Windows installers, the Docker builder, signing and the
  upload are pending the first PC run.
- PC, first run: desktop Windows NSIS + MSI built; the Linux builder failed on Rust 1.88 (fixed: 1.93); a GHCR test push succeeded but signing failed on the passphrase, leaving an unsigned test image (fixed: key check before push) ([run](../HistoryTest/runs/2026-11-17_124411Z_installers_db30056/RUN.md)). Cloud unit tests after the fixes ([run](../HistoryTest/runs/2026-11-17_124344Z_release_479c891/RUN.md)).

## 2026-11-17 - Opt-in end-to-end request tracing (OpenTelemetry)

From the resolved-threads audit (2026-11-17): tracing across the gateway, nodes and the desktop app, opt-in, with no prompt contents or secrets in spans. Feature page: [features/request-tracing.md](features/request-tracing.md).

### Added
- Go gateway: `GATEWAY_TRACING=otlp` records a span tree per request (`gateway.request`, one `node.attempt` per node tried, and for attached nodes `node.ack_wait`, `node.generate` and the node-reported `backend.load`, `backend.prompt_eval`, `backend.eval`) and sends it as OTLP/HTTP JSON to `GATEWAY_TRACING_ENDPOINT`. Also `GATEWAY_TRACING_SAMPLE`, `GATEWAY_TRACING_TRUST_PARENT`, `GATEWAY_TRACING_SERVICE_NAME` and the secret `GATEWAY_TRACING_HEADERS(_FILE)` ([configuration/gateway-tracing.md](configuration/gateway-tracing.md)). Standard library only.
- HTTP nodes, the local Ollama and embedding calls receive a W3C `traceparent`; attached nodes in all five languages need no change.
- Access log lines of traced requests carry `trace_id`; `/metrics` gets `p2p_gateway_trace_spans_exported_total`, `p2p_gateway_trace_spans_dropped_total` and `p2p_gateway_trace_export_failures_total`; the admin settings catalog lists the tracing keys.
- Volunteer setup: `setup.sh --tracing` and the desktop app's **Request tracing** checkbox (Extras, experimental) add `deploy/volunteer/compose.tracing.yml`, a local Jaeger 2.23.0 viewer at `http://localhost:16686` (127.0.0.1 only).
- `docker-compose.yml` and `deploy/gateway/compose.yml` pass the tracing keys through from `.env`.
- `scripts/tracing_e2e.py`: the tracing against a real Jaeger ([command](commands/tracing-e2e.md)).

### Tests
- Cloud: Go gateway vet, full suite and 15 tracing tests passed ([run](../HistoryTest/runs/2026-11-17_085503Z_tracing_25c2313/RUN.md); recorded as fail because a pinned old govulncheck could not load the module, re-run passed: [govulncheck](../HistoryTest/runs/2026-11-17_085725Z_tracing_25c2313/RUN.md)). Real Jaeger 14 of 14 ([run](../HistoryTest/runs/2026-11-17_085728Z_tracing_25c2313/RUN.md)). Volunteer option, compose hardening and desktop core ([run](../HistoryTest/runs/2026-11-17_085734Z_tracing_25c2313/RUN.md)). A data race in the exporter's start, found with `-race`, is fixed; tracing tests 30 times with `-race` and the full suite pass ([run](../HistoryTest/runs/2026-11-17_124915Z_tracing_644074c/RUN.md)).

## 2026-11-17 - Security to-do sweep, part 5: p2psandbox firewall note

### Changed
- `P2P-AI-Nodes/Go/cmd/p2psandbox/main_windows.go`: the `TODO(security)` about firewall rules that name the program
  also covering a copy of it is closed. The VM setup (`deploy/volunteer/windows/oem/p2p/setup-runner.ps1`, step 4)
  already names the local port and `LocalSubnet` in the only allow rule, which is inbound; the comment now says so.
  Comment only, no code change. Checked with gofmt and `GOOS=windows go vet` ([run](../HistoryTest/runs/2026-11-17_125639Z_node-go_8018c5b/RUN.md)).

## 2026-11-17 - Python node: built-in relay dial (ADR-026 phase 2b, part 1)

Pheonix: D8 "both" (2026-11-16: ship `p2preach` first, then a native Python dial side) and "Keep moving forward with the rest" (2026-11-17).

### Added
- Python node: `reach` block in `node.json` (`relays`, `ca_file`, `allow_private_relay`). The node reaches a gateway behind NAT through its relays by itself, without a separate `p2preach dial` process; TLS to the gateway stays end to end ([feature](features/python-node-reach.md), NODE-SPEC section 10).
- `p2pnode/reach.py` and `tests/test_reach.py`, including an interop test with the real `p2preach relay` and `p2preach serve` (set `P2PREACH_BIN`).

### Tests
- Cloud: 27 of 27 reach tests with the Go interop, whole Python node suite 952 passed ([run](../HistoryTest/runs/2026-11-17_124717Z_node-python_8703dd3/RUN.md)); 969 passed after merging main ([run](../HistoryTest/runs/2026-11-17_125153Z_node-python_ddcfc2b/RUN.md)).

## 2026-11-17 - Security to-do sweep, part 4: gateway certificate revocation decided

### Changed
- The open CRL/OCSP item for the gateway certificate is closed as an accepted risk: nodes rely on pins and short-lived
  certificates instead ([features/node-gateway-tls.md](features/node-gateway-tls.md#why-nodes-do-not-check-crl-or-ocsp)). Docs only, no code change.

## 2026-11-17 - Desktop app: Network page

### Added
- Network page (redesign R6). On a node: which gateway the node works for, the address it dials, local or through the relay, how the gateway's certificate is checked, and whether the node is joined. With a gateway: a map of the hub, this gateway, its member gateways and its nodes by cluster.
- Core `network.rs` and the shell command `node_link` (51 commands in all; the count in `main.rs` was also behind by two since the Connectivity page).

### Tests
- Cloud: core and shell, node unit tests 17 of 17, UI smoke 62 of 62 ([run](../HistoryTest/runs/2026-11-17_125123Z_desktop_f6b2b81/RUN.md)); the node link from a real setup's `.env` on the PC ([run](../HistoryTest/runs/2026-11-17_125247Z_desktop_f6b2b81/RUN.md)).

## 2026-11-17 - Housekeeping: web search and Context7 lookup, Linux image builds, large-repo pool test

### Added
- Go gateway tools `web_search` and `docs_lookup` (toolkits `web-search`, `docs-lookup` 0.1.0), off by default: a `web_fetch` of the operator's template `GATEWAY_NET_SEARCH_URL` / `GATEWAY_NET_DOCS_URL` (for example DuckDuckGo HTML, SearXNG, Context7), with the caller's words escaped for their place and the first call per run to the provider's host waiting for the owner ([feature](features/web-search.md)).
- `TestLargeRepoBuild`: context pool build, load, search and rebuild on a large real corpus, run on demand with `CONTEXTPOOL_LARGE_REPO`.
- `.gitleaksignore` for the five rotated development values of commit `3a6d2fd` ([files](files/gitleaks-config.md)).

### Changed
- UBI 9 sandbox images: `gcc` pin 11.5.0-14.el9 to 11.5.0-17.el9_9 (the old build left the repositories) ([pins](files/os-package-pinning.md)).

### Fixed
- Context pool: a no-change rebuild read again every file refused for its content (3 418 of 43 390 in the large test); those keep their verdict now while path and digest match ([feature](features/context-pool.md)).

### Tests
- Cloud image builds, first on real images: desktop-commander-debian12 ([run](../HistoryTest/runs/2026-11-17_084403Z_sandbox-images_975420c/RUN.md)), dev-all-debian12 ([run](../HistoryTest/runs/2026-11-17_084939Z_sandbox-images_cc11aa0/RUN.md)), dev-core-debian12 ([run](../HistoryTest/runs/2026-11-17_084837Z_sandbox-images_975420c/RUN.md)), dev-core-ubuntu2604 ([run](../HistoryTest/runs/2026-11-17_084940Z_sandbox-images_cc11aa0-2/RUN.md)), dev-core-ubi9 after three failed attempts that are kept with notes ([run](../HistoryTest/runs/2026-11-17_091251Z_sandbox-images_bee8953/RUN.md)).
- Desktop Commander end-to-end on the real image, 17 of 17 ([run](../HistoryTest/runs/2026-11-17_084845Z_desktop-commander_975420c/RUN.md)); test matrix on the three real dev-core images, 20 of 20 ([run](../HistoryTest/runs/2026-11-17_091317Z_test-matrix_bee8953/RUN.md)).
- Gateway and contextpool packages pass ([run](../HistoryTest/runs/2026-11-17_091331Z_gateway_bee8953/RUN.md)); large-repo test fail then pass after the fix ([run](../HistoryTest/runs/2026-11-17_091512Z_contextpool_bee8953/RUN.md), [run](../HistoryTest/runs/2026-11-17_124409Z_contextpool_1f024b5/RUN.md)).
- Licence review unit tests 11 of 11 ([run](../HistoryTest/runs/2026-11-17_091628Z_licence-review_bee8953/RUN.md)); report regenerated after Next.js 16.4.6, unchanged, 1 package still open ([run](../HistoryTest/runs/2026-11-17_091629Z_licence-review_bee8953/RUN.md)).
- gitleaks 8.30.1 full history: the rotated values are ignored; 45 older findings remain, sampled as test fixtures and placeholders, handed to the security thread for triage ([run](../HistoryTest/runs/2026-11-17_091632Z_secrets_bee8953/RUN.md)).

## 2026-11-17 - Per-dependency licence review

### Added
- `scripts/licence_review.py` ([command](commands/licence-review.md)): lists every third-party package of the shipped npm, Cargo, Go and hash-locked Python lockfiles with its licence and checks it against the new [licence policy](files/licence-policy.md). Unknown or missing licences are "review", never guessed as allowed. Report: [files/dependency-licences.md](files/dependency-licences.md); exceptions: [files/licence-exceptions.txt](files/licence-exceptions.txt). Unit tests in `scripts/test_licence_review.py`.

### Findings
- 2 283 packages: 2 197 allowed, 84 conditional (MPL-2.0 CSS crates in the desktop shell, LGPL `sharp-libvips` prebuilt libraries, `lightningcss` build tools), 1 accepted, 1 open: `buffers` 0.1.1 in the Desktop Commander image declares no licence.

## 2026-11-17 - Security to-do sweep, part 3: gateway `key_issuer` role for per-user keys

### Added
- Go gateway role `key_issuer`: it may `POST /v1/admin/keys` for role `user` only (the new key records the issuer as `issuer`) and `DELETE /v1/admin/keys/{id}` for keys it created (any other id answers 404). Every other route answers 403; 5 requests/s, burst 20, per issuer key. Only an admin can create one ([SPEC](../P2P-AI-Gateways/SPEC.md), [API](api/gateway.md)).
- Web app `GATEWAY_KEY_ISSUER_KEY` (and `_FILE`): when set, per-user gateway keys are issued and revoked with it instead of `GATEWAY_ADMIN_KEY`, so the web server no longer needs the admin key for them ([config](configuration/web-env.md), [feature](features/per-user-gateway-keys.md)). Both compose files pass `WEB_GATEWAY_KEY_ISSUER_KEY`.

### Tests
- Go gateway `go vet` and `go test ./...`, 5 of 5 packages ok, with 4 new key_issuer tests ([run](../HistoryTest/runs/2026-11-17_091317Z_gateway_36a3944/RUN.md)).
- Web unit tests 126 passed, with the new issuer-key test ([run](../HistoryTest/runs/2026-11-17_091321Z_web_36a3944/RUN.md)).

## 2026-11-17 - local-ci: fixes from the first PC passes

### Fixed
- `CARGO_TARGET_DIR` is now opt-in per check (`shared_cargo_target`, on for the IDE's Rust checks). Set for every check, it made P2P-AI's gateway conformance step miss the Rust binary in `./target` (false failures on PRs #563 and #564).
- New step key `if_file`: a step whose file the commit lacks is skipped (older PR branches without `scripts/test_local_ci.py`), and `venv` steps skip requirement files the commit lacks (PR #559).

### Tests
- PC, first scheduled passes over 10 commits: IDE 3 of 3 commits green; P2P-AI and TandemForge red on real findings, listed in the run ([run](../HistoryTest/runs/2026-11-17_085636Z_local-ci_debaf30/RUN.md)).
- Cloud: 24 of 24 ([run](../HistoryTest/runs/2026-11-17_124605Z_local-ci_dcf890c/RUN.md)).
## 2026-11-17 - Desktop app: Security page checked on real stack output

### Tests
- Windows PC, setup from main 9891896a with web tools: the isolation probes run with the app's arguments (3 networks, 20 checks each, all isolated) and real egress proxy lines (3 refused) are read correctly by core `security.rs`; new `tests/security_live.rs`, ignored by default ([run](../HistoryTest/runs/2026-11-17_124343Z_desktop_2c13468/RUN.md)).

## 2026-11-17 - Go gateway accepts universal account tokens (ADR-030 phase A2a); Go 1.27.4 pinned

### Added
- Go gateway: `GATEWAY_ACCOUNTS_ACCEPT` (off by default), `GATEWAY_ACCOUNTS_HOMES` and `GATEWAY_ACCOUNTS_KEY` (or `_FILE`). A 5-minute token from a pinned account service becomes that account's own user key on the gateway, so caps, usage, projects and trust work as for any key. Scopes are checked per route, and admin, node and federation routes refuse these tokens ([feature](features/gateway-universal-accounts.md), [settings](configuration/gateway-compose.md)). The three settings are in the gateway's settings schema, so the desktop app's Gateway settings page shows them.
- `scripts/gateway_accounts_e2e.py` ([command](commands/gateway-accounts-e2e.md)).

### Changed
- `P2P-AI-Gateways/Go/go.mod` has `toolchain go1.27.4`: Go 1.26.0 to 1.26.10 have standard library vulnerabilities that reach the gateway.

### Tests
- Full Go gateway module: the first run failed 2 settings-schema tests, which were fixed ([run](../HistoryTest/runs/2026-11-17_091233Z_gateway_7435590/RUN.md)); after the fix all packages pass ([run](../HistoryTest/runs/2026-11-17_091524Z_gateway_babbfc1/RUN.md)).
- Real gateway with the real account service: 14 of 14 ([run](../HistoryTest/runs/2026-11-17_091705Z_accounts_babbfc1/RUN.md)). Account service smoke test: 25 of 25 ([run](../HistoryTest/runs/2026-11-17_091714Z_accounts_babbfc1/RUN.md)).
- `go vet` and `govulncheck` on the whole module with the pinned toolchain: no vulnerabilities ([run](../HistoryTest/runs/2026-11-17_091716Z_gateway_babbfc1/RUN.md)).

## 2026-11-17 - Python node: workspace tools (tools_v1)

The Python node, which TandemForge embeds, now runs the gateway's workspace file tools like the Go node (ADR-028 client
side; Pheonix chose on 2026-11-17 to reuse the Node.js toolkit).

### Added
- `p2pnode/toolhost.py`: the fs-workspace toolkit under Node.js 22.13+ with the Go node's flags, environment,
  handshake, manifest pin, limits and supervision, and the signed `workspace_tool` command with the Go node's checks.
  `tools_v1` and the `tools` description are advertised only while the toolkit runs.
- `p2pnode/toolkit.py` and `p2pnode/toolkits/fs_workspace/`: a byte-for-byte copy of the Go node's toolkit, every
  file pinned by SHA-256; the manifest digest uses Go's JSON encoding, so one pin serves both nodes.
- `mcp_host` in the Python node's `node.json` (same keys and ranges as the Go node; needs `workspace_root`).
- `scripts/python_node_delta_e2e.py --tools [--node]`: the edits are made through the real Go gateway's tool routes.
- The PyInstaller build of the Python node ships the toolkit files.

### Tests
- Cloud: Python node suite 940 passed, 9 skipped ([run](../HistoryTest/runs/2026-11-17_091310Z_node-python_5bb4573/RUN.md)).
- Cloud: real Go gateway with tools 19 of 19 ([run](../HistoryTest/runs/2026-11-17_091608Z_node-python_5bb4573/RUN.md)), without
  tools 14 of 14 ([run](../HistoryTest/runs/2026-11-17_091615Z_node-python_5bb4573/RUN.md)).
- Cloud: bandit (Low only, reviewed) and semgrep (clean) ([run](../HistoryTest/runs/2026-11-17_091621Z_node-python_5bb4573/RUN.md)).
## 2026-11-17 - Desktop Connectivity page (ADR-026 phase 5)

Pheonix: "Keep moving forward with the rest" (2026-11-17); decision Q2 (public STUN opt-in).

### Added
- Desktop app: the **Connectivity** page, in every role. "Can others reach me?" runs the reach image's NAT check against this setup's relays (public STUN servers only when ticked; the public address hidden until Show), lists the setup's relays and rendezvous, and shows what the gateway's and node's connectivity agents report: relay tunnel, rendezvous, punches, direct and relayed connections, router mapping ([feature](features/desktop-app.md)).
- `p2p_desktop_core::connectivity`: `.env` allow-lists, the locked-down `docker run` arguments, the `natcheck --json` parser, address masking and the agent log parser ([core](features/desktop-app-core.md#connectivity-connectivity-added-2026-11-17)); Tauri commands `reach_status` and `nat_check`.
- `core/tests/natcheck_live.rs` (ignored by default, `P2P_LIVE_DOCKER=1`): the NAT check with the real reach image.

### Changed
- Docs: the desktop app has fifty commands with the Security page (the pages said thirty-nine and forty-two).

### Tests
- Cloud: core, shell and view tests, UI smoke 54 of 54 ([run](../HistoryTest/runs/2026-11-17_090655Z_desktop_dc53265/RUN.md)); after merging the Security page, 58 of 58 ([run](../HistoryTest/runs/2026-11-17_091232Z_desktop_e58ac0e/RUN.md); two earlier tries failed on formatting and a duplicate helper, see their notes).
- PC: the NAT check live with Docker, 1 of 1 ([run](../HistoryTest/runs/2026-11-17_090736Z_desktop_dc53265/RUN.md)).

## 2026-11-17 - Desktop app: Security page

### Added
- Security page (redesign R3, V10 and V7), for every role: **Run the isolation check** runs this setup's isolation probes again and shows each network's checks; **Outgoing requests** lists what web tools sent through the egress proxy, refused ones marked, with a filter; on a node, the refused commands by reason; with a gateway, a pointer to the Audit log.
- Core `security.rs` (probe choice from `.env`, fixed probe arguments, fail-closed probe parsing, egress log parsing) and the shell commands `isolation_check` and `egress_log` (48 commands in all).

### Tests
- Cloud: core and shell fmt, clippy and tests, node unit tests 16 of 16, UI smoke 56 of 56 with two new checks ([run](../HistoryTest/runs/2026-11-17_090854Z_desktop_412d9d9/RUN.md)). Not yet run against a live stack.

## 2026-11-17 - Security to-do sweep, part 2: web app without inline style attributes; Next.js 16.4.6

### Changed
- The web app's page CSP is `style-src-attr 'none'` (was `'unsafe-inline'`). The four bars that used `style` props (usage limits, usage chart, chat stage progress, getting started) are SVG attributes now, through the new `Fill` and `Columns` components ([features/content-security-policy.md](features/content-security-policy.md)).

### Security
- Next.js 16.4.3 to 16.4.6 (and `eslint-config-next`): GHSA-mfr8-8qww-v76h, moderate, affects 16.3.0-16.4.4. The app does not use the affected `unstable_cache` path.

### Tests
- Cloud: unit 125 passed ([run](../HistoryTest/runs/2026-11-17_090302Z_web_db23e15/RUN.md)); browser suite 20 passed with the new no-style-attribute check ([run](../HistoryTest/runs/2026-11-17_090328Z_web_db23e15/RUN.md)); `npm audit --omit=dev` 0 ([run](../HistoryTest/runs/2026-11-17_090400Z_web_db23e15/RUN.md)).

## 2026-11-17 - Universal accounts phase A1: the account service (`p2p-accounts`)

Pheonix took the recommended answers to ADR-030's U1-U6 (2026-11-17); this is the first phase.

### Added
- `P2P-AI-Gateways/Go/cmd/p2p-accounts` and `internal/accounts`: the home of universal accounts ([feature](features/account-service.md), [command](commands/p2p-accounts.md), [data files](files/account-service-data.md)). It has email + password accounts (PBKDF2-HMAC-SHA-256, 600,000 iterations), optional TOTP, a sign-in page with OAuth 2.0 code + PKCE for the IDE, TandemForge, the desktop app, the CLI and listed web apps, refresh tokens that rotate with replay detection, 5-minute Ed25519 access tokens for one gateway with a different user id per gateway, an account API (profile, password, TOTP, sessions), an admin API, and JSON audit records.
- `scripts/account_service_smoke.py` ([command](commands/account-service-smoke.md)).

### Tests
- Unit and attack tests with the race detector, 12 of 12 test functions ([run](../HistoryTest/runs/2026-11-17_090141Z_accounts_b09f584/RUN.md)).
- Real binary smoke test, 25 of 25 checks ([run](../HistoryTest/runs/2026-11-17_090202Z_accounts_b09f584/RUN.md)).
- `govulncheck` with Go 1.27.4: no vulnerabilities ([run](../HistoryTest/runs/2026-11-17_090215Z_accounts_b09f584/RUN.md)). With the container's Go 1.26.0: 31 standard library findings, so build with Go 1.27.4+ ([run](../HistoryTest/runs/2026-11-17_090229Z_accounts_b09f584/RUN.md)).

## 2026-11-17 - Desktop app: Node pages and Sign-ins and keys checked on a real stack

### Tests
- Windows PC, real setup from main 4a3de497 (node plus gateway, llama3.2:1b, website): Sign-ins and keys, the website read back on Open, Models and Activity, 5 of 5 ([run](../HistoryTest/runs/2026-11-17_085719Z_desktop_4a3de49-2/RUN.md)); build ([run](../HistoryTest/runs/2026-11-17_085719Z_desktop_4a3de49/RUN.md)).
- Found while testing: back-to-back chat requests can fail with 502 when the node accepts a job after the gateway's 5 s wait (the node took 9.4 s); handed to the real-model and soak test thread.

## 2026-11-17 - Security to-do sweep, part 1: FIPS password hash option, DNS-rebinding check, TandemForge CSP

From the resolved-threads audit; Pheonix: "finish those for me" (2026-11-17).

### Added
- `DGW_ACCOUNTS_HASH=scrypt|pbkdf2` on the decentralized gateway: `pbkdf2` stores new passwords as PBKDF2-HMAC-SHA-256 with 600000 iterations for FIPS 140-3 deployments. Both kinds always verify, and each person's hash moves to the chosen kind at their next sign-in ([features/decentralized-accounts.md](features/decentralized-accounts.md)).
- `connectLookup()` and `addressBlocked()` in the shared protocol library (and the TypeScript node's identical copy): a connect-time check of the resolved address against loopback, private, link-local, metadata, multicast, NAT64, 6to4 and Teredo ranges ([features/decentralized-protocol.md](features/decentralized-protocol.md)).

### Changed
- The TypeScript gateway posts its advertisement to directories through `connectLookup` (it used `fetch`, which had no address check), still without redirects.
- TandemForge (its PR #161, merged): the desktop UI has a strict Content-Security-Policy on both of its sources (bundled `csp` was `null`; the backend's dropped `'unsafe-inline'`).

### Tests
- Cloud: protocol 14 passed ([run](../HistoryTest/runs/2026-11-17_085404Z_decentralized-protocol_dbacfaa/RUN.md)), decentralized gateway 81 passed ([run](../HistoryTest/runs/2026-11-17_085406Z_decentralized-gateway_dbacfaa/RUN.md)), TypeScript node 327 passed ([run](../HistoryTest/runs/2026-11-17_085440Z_node-typescript_dbacfaa/RUN.md)).
- TandemForge: all 17 pages under the new CSP with 0 violations plus a negative control ([run](../HistoryTest/runs/2026-11-17_084030Z_tandemforge_45b0c36/RUN.md)); backend 911 passed, 6 skipped ([run](../HistoryTest/runs/2026-11-17_084329Z_tandemforge_45b0c36/RUN.md)). Two earlier suite runs are kept as invalid (test setup).

## 2026-11-17 - Universal accounts design (ADR-030, accepted)

Pheonix asked for one account kept on the gateway of gateways, used by P2P-AI, the IDE and TandemForge (2026-11-17).

### Added
- [features/universal-accounts-design.md](features/universal-accounts-design.md): home account service beside a hub, browser sign-in with PKCE, 5-minute tokens for one gateway with pairwise subjects, encrypted temporary copies on visited gateways (key in memory, purged after 24 h), changes pushed back within seconds with conflicts kept as versions, git history with quotas, proposed gateway settings, threat model, phases A0-A7 and choices U1-U6.
- ADR-030 in [DECISIONS.md](DECISIONS.md), accepted 2026-11-17 when Pheonix took the recommended answers to U1-U6; the IDE plan's section 13 links the design.

## 2026-11-17 - MCP exec sessions: models call sandbox tools with per-call approvals (T4)

Toolkit phase T4 (ADR-019): models could call sandbox tools only in agent runs. MCP clients such as the P2P-AI IDE (phase I5) can now too.

### Added
- `GATEWAY_MCP_EXEC` (default `false`; needs `GATEWAY_MCP_ENDPOINT` and `GATEWAY_EXEC`): MCP sessions opened with `?access=exec` by an editor whose key the exec policy covers. They list the write tools plus the sandbox tools (`run_command`, `run_tests`, `test_matrix`, `run_python`, git reads, `diagnostics`, `lookup_docs`, OS info, shell sessions where on) ([features/remote-mcp-endpoint.md](features/remote-mcp-endpoint.md#exec-sessions-sandbox-tools-with-approvals)).
- Per-call approvals in exec sessions, with the same shape as agent-run approvals: a call that runs caller-chosen code answers the tool error `approval_pending` with `approval_id` and `arguments_sha256`; `GET`/`POST /v1/projects/{id}/mcp/approvals` (with `Mcp-Session-Id`) lists and decides; the same call again runs once.
- `tools/list` gives each tool `_meta["p2p-ai/approval"]` (`auto`, `session`, `required`); `GET /v1/toolkits` gives `mcp_sessions` per tool.

### Tests
- Cloud: `go vet` and `go test ./... -race` of the Go gateway module ([run](../HistoryTest/runs/2026-11-17_084346Z_gateway_6e68237/RUN.md)).

## 2026-11-17 - Automatic checks again, without GitHub Actions (local-ci)

Pheonix: "We dont have github action usage available. But i have gh logged in on this pc if that helps" (2026-11-17). Every Actions job in all three repositories stops with "recent account payments have failed or your spending limit needs to be increased".

### Added
- `scripts/local_ci.py` and `scripts/local-ci.json`: a checker for the owner's PC that runs the old CI checks on main and on every open PR head in P2P-AI, TandemForge and P2P-AI-IDE, and posts the results as commit statuses `local-ci` and `local-ci/<check>` (REST API, no Actions minutes). Subcommands `once`, `check-config`, `status`, `print-task` ([command](commands/local-ci.md), [configuration](configuration/local-ci.md), [feature](features/local-ci.md)).
- `scripts/test_local_ci.py`: config allow-lists, fork and author filters, token scrubbing, timeouts, and a full pass against a local origin with a fake `gh`.

### Tests
- Cloud: 23 of 23 ([run](../HistoryTest/runs/2026-11-17_084148Z_local-ci_2a606ae/RUN.md)).
- Cloud dry run on the real P2P-AI-IDE repository, main and PR #4: core, webview and supply-chain pass; shell fails as expected without WebKitGTK in the cloud ([run](../HistoryTest/runs/2026-11-17_084533Z_local-ci_c32d57f/RUN.md)). Tests after the CA/proxy fix: 23 of 23 ([run](../HistoryTest/runs/2026-11-17_084518Z_local-ci_c32d57f/RUN.md)).

## 2026-11-17 - Router port mapping with PCP and NAT-PMP (ADR-026 phase 4)

Pheonix: "Keep moving forward with the rest" (2026-11-17); decision Q4a (PCP and NAT-PMP, opt-in, no UPnP-IGD).

### Added
- `p2preach serve --portmap off|auto|ROUTER` (default `off`): maps the punch socket's UDP port on the home router with PCP, falling back to NAT-PMP, and offers the mapped address as the first punch candidate. A punch now also works when the dialer is behind a symmetric NAT ([features/reach-portmap.md](features/reach-portmap.md), [commands/p2preach.md](commands/p2preach.md#serve-router-port-mapping---portmap-phase-4)).
- `deploy/compose.punch-portmap.yml` and `scripts/punch_nat_e2e.py --scenario portmap` (also in `all`): miniupnpd on router A, NAT B symmetric ([config page](configuration/compose-punch-portmap.md)).

### Changed
- `deploy/compose.punch-test.yml`: no host masquerade on the test `wan` network. Docker's host rule rewrote new flows forwarded into a LAN, which hid any port mapping; the earlier scenarios were not affected ([config page](configuration/compose-punch-test.md)).
- `deploy/Dockerfile.punch-test`: adds `miniupnpd-nftables` and `nftables` (test image only).

### Fixed
- `P2P-AI-Nodes/Go/internal/node`: the breaker's probe interval is atomic; a test changed it while a prober from an earlier test read it (a data race under `go test -race`).

### Tests
- PC, all five two-NAT scenarios: 66 of 66; with the router mapping, the punch succeeded through a symmetric NAT and the mapping was gone after the agent stopped ([run](../HistoryTest/runs/2026-11-17_084400Z_reach_b73cc5f/RUN.md)). The first try failed on the test network's masquerade ([run](../HistoryTest/runs/2026-11-17_082900Z_reach_8691cfd/RUN.md)).
- Cloud: Nodes Go module with `-race`, vet, gofmt, govulncheck clean ([run](../HistoryTest/runs/2026-11-17_084755Z_reach_26eb878/RUN.md)).

## 2026-11-17 - Python node brings copy changes back (delta_v1)

### Added
- Python node: `workspace_delta` (`delta_v1`). It sends the files that changed in a project copy back to the gateway, as the Go node does. Copies now save their manifest (`entries` in `.meta-<id>.json`) ([feature](features/node-workspace-sync.md#python-node)).
- `scripts/python_node_delta_e2e.py`: the Python node and a real Go gateway, copy, edit, delta, copy back ([command](commands/python-node-delta-e2e.md)).

### Fixed
- Python node: the results of workspace commands go at the top level of the command result, as the Go node sends them. Before, they were nested under `result`, so a real Go gateway refused every copy from a Python node (`manifest_mismatch`). Unit tests with the mock gateway had not caught it; the new real-stack check did.

### Tests
- Real Go gateway: 14 of 14 ([run](../HistoryTest/runs/2026-11-17_084353Z_node-python_24eb9fd/RUN.md)).
- Python node suite: 923 passed, 9 skipped ([run](../HistoryTest/runs/2026-11-17_084400Z_node-python_24eb9fd/RUN.md)).

## 2026-11-17 - Desktop app: Sign-ins and keys; Open keeps the website and Windows choices

Pheonix's ask of 2026-11-17: the values the setup makes, such as the website admin e-mail and password, should be visible in the desktop app. Guide: [features/desktop-app.md](features/desktop-app.md).

### Added
- Setup page, **Sign-ins and keys**: the website address and admin e-mail, gateway API, id and address for nodes, node name and models, Windows VM user, and the secrets setup made (website admin password, gateway admin key, node enrollment token, Windows VM password) masked until **Show**, with **Copy**. The signing key and website data key are listed as never shown.
- Core module `setup_info.rs`; Rust commands `setup_details` and `reveal_secret` (46 in all).

### Fixed
- Open read back only seven settings, so an existing setup's Website box, its admin e-mail and the Windows VM choices showed as defaults and Set up again with Replace dropped them. They now come back from `.env` (`COMPOSE_FILE`, `WEBSITE_ADMIN_EMAIL`, `P2P_WINDOWS_*`).

### Tests
- Core, shell and UI smoke 52 of 52 ([run](../HistoryTest/runs/2026-11-17_084109Z_desktop_63c480c/RUN.md)).


## 2026-11-17 - Node Manager and the old Compose stacks are deprecated

Pheonix's answers to the two calls ADR-025 left open: "Retire it, desktop app only" (Node Manager) and "Deprecate now, remove later" (`deploy/peer-node`, `deploy/everything`, `deploy/gateway`). Recorded as the ADR-025 follow-up in [DECISIONS.md](DECISIONS.md).

### Deprecated
- The Python Node Manager (`p2pmanager`): its dashboard shows a fixed notice, it logs one warning at start, and the Windows installer's welcome page says so. It still works; it is removed in a later release. Use the P2P-AI desktop app.
- `deploy/peer-node`, `deploy/everything` and `deploy/gateway`: their setup scripts print a notice on stderr only (stdout and exit codes unchanged), their READMEs and `deploy/gateway/compose.yml` carry a banner, and the release archives' README-RELEASE.txt starts with a deprecation line. Removed after the next release; use `deploy/volunteer` and the desktop app.

### Changed
- The website's Support page lists the desktop app instead of the Node Manager.

### Removed
- Dependabot PR #62 closed: it bumped `@bufbuild/buf` in `p2p-ai-model-network/protocol`, a folder that no longer exists.


## 2026-11-17 - TandemForge gateway missions: Stop, and the panel checked in a browser

### Added
- `scripts/tandemforge_gateway_mission_e2e.py --ui [--shots DIR]`: TandemForge's backend serves its built UI with a per-launch token, and the new `scripts/tandemforge_gateway_mission_ui.mjs` clicks through the mission's gateway panel in Chromium on the real Go gateway, Go node and sandbox runner, including Stop ([command](commands/tandemforge-gateway-mission-e2e.md)).

### Changed
- The e2e script hands the gateway key to its TandemForge child through an owner-only file instead of argv (`--client WORK URL KEY_FILE`).

### Tests
- Cloud, real stack with the browser: 36 of 36 ([run](../HistoryTest/runs/2026-11-17_082444Z_tandemforge_2a94c32/RUN.md), [after the argv change](../HistoryTest/runs/2026-11-17_082847Z_tandemforge_2a94c32/RUN.md)). The first browser run failed and found a TandemForge Stop gap, fixed in TandemForge `2a94c32` ([run](../HistoryTest/runs/2026-11-17_082158Z_tandemforge_73a7764/RUN.md)). TandemForge suite 911 passed, 6 skipped ([run](../HistoryTest/runs/2026-11-17_082521Z_tandemforge_2a94c32/RUN.md)).

## 2026-11-17 - Volunteer setup points gateways and nodes at a rendezvous (ADR-026 phase 3b)

Pheonix: "Keep moving forward with the rest" (2026-11-17).

### Added
- `setup.sh --rendezvous URL[,URL...]` (a gateway behind NAT, with `--relay`) and `--gateway-rendezvous` (its nodes, with `--gateway-relays`): rendezvous services as a fallback for the hole-punch signaling ([commands/volunteer-setup.md](commands/volunteer-setup.md)). They are written as `P2P_REACH_RENDEZVOUS` and `P2P_RELAY_REACH_RENDEZVOUS` and passed to the reach agent (`--rendezvous`) and the node's gateway relay (`P2P_EGRESS_REACH_RENDEZVOUS`).
- The desktop app's options list gets both, and join files carry `reach_rendezvous` (only with `reach_relays`).
- `remote_gateway_e2e.py --via-reach` also runs a throw-away `p2preach rendezvous` and checks the new options.

### Tests
- PC: full node join through a relay with the rendezvous configured, 24 of 24 ([run](../HistoryTest/runs/2026-11-17_081823Z_reach_705d292/RUN.md)).
- Cloud: volunteer reach and options tests, desktop core 75 passed ([run](../HistoryTest/runs/2026-11-17_081831Z_reach_705d292/RUN.md)).

## 2026-11-17 - Rendezvous for hole punching, beside the relays (ADR-026 phase 3b)

Pheonix's choice of 2026-11-17 ("Both so there is fallbacks here"): relays keep carrying the punch signaling, and an HTTPS rendezvous is a second path, or the only one where no relay is set. Specification: [features/reach-rendezvous.md](features/reach-rendezvous.md).

### Added
- The `/v1/reach/*` rendezvous protocol (register, inbox long poll, answer, connect) in `P2P-AI-Nodes/Go/internal/reach/rendezvous.go`, with the client side for both agents. Shared vectors in `decentralized/protocol/vectors/reach-rendezvous.json`.
- `p2preach rendezvous` (standalone service) and `--rendezvous`, `--stun` on `p2preach serve` and `dial`. `--relay` is now optional when a rendezvous is given ([commands/p2preach.md](commands/p2preach.md#rendezvous-punch-signaling-over-https-phase-3b)).
- `P2P_EGRESS_REACH_RENDEZVOUS` and `P2P_EGRESS_REACH_STUN` for the reach sidecar ([commands/p2pegress.md](commands/p2pegress.md)).
- Go gateway and hub: `GATEWAY_REACH_RENDEZVOUS`, `_HOST`, `_MAX` (off by default; needs TLS), on the API listener and the hub member listener, with admin settings rows.
- TypeScript directory: `DIRECTORY_REACH_RENDEZVOUS`, `_HOST`, `_MAX` (off by default; needs HTTPS).
- `deploy/compose.punch-rendezvous.yml` and `scripts/punch_nat_e2e.py --scenario rendezvous|rendezvous-dir|all`: two NATs with no relay at all ([config page](configuration/compose-punch-rendezvous.md)).

### Fixed
- `docs/CHANGELOG.md`: removed merge-conflict markers left at the top by an earlier merge on this branch.

### Tests
- PC, all four two-NAT scenarios: 50 of 50. With no relay, the first connection already went over the punched QUIC path, through the Go rendezvous and through the TypeScript directory ([run](../HistoryTest/runs/2026-11-17_080321Z_reach_a773b6e/RUN.md)).
- Cloud: Go reach agent and commands (also `-race`), Go gateway, TypeScript directory 13 of 13 ([run](../HistoryTest/runs/2026-11-17_080329Z_reach_d220965/RUN.md)).

## 2026-11-17 - Desktop app: mission and experimental controls checked on the PC

### Tests
- Real Windows window against a real Go gateway over TLS: pause, resume, stop, missions off and on, idle evaluations paused and resumed, 7 of 7 ([run](../HistoryTest/runs/2026-11-17_075711Z_desktop_b34c26b/RUN.md)); release build ([run](../HistoryTest/runs/2026-11-17_075702Z_desktop_b34c26b/RUN.md)).

## 2026-11-17 - Node activity list (G1) and the desktop app's Models and Activity pages (R3)

Pheonix's go-ahead of 2026-11-17 ("keep moving forward ... a few tabs are missing there for the node"). Plan: [restructure/desktop-visibility-and-redesign.md](restructure/desktop-visibility-and-redesign.md) (R3, gap G1, pages V2/V3 and V8).

### Added
- Go node: **`GET /activity`** on the loopback status server (NODE-SPEC 9.1): the last 500 commands the gateway sent, newest first, with the command, workspace tool and path, model name, outcome (ok, refused, failed, forwarded), error code and time taken. Never contents. New file `internal/node/activity.go`.
- Desktop app, **Models** page (Node, Both): served models, what Ollama holds on disk and in memory, and this computer's CPU, memory and GPU readings, read through the node container.
- Desktop app, **Activity** page (Node, Both): the node's activity list with a refused-and-failed filter; on a gateway-only computer it points to Live jobs and the Audit log.
- Core module `node_local.rs`; Rust commands `local_node` and `node_activity` (44 commands in all); `bytesText()` in view.ts.

### Tests
- Go node: activity tests and every Go package pass ([run](../HistoryTest/runs/2026-11-17_071021Z_node-go_b9edb73/RUN.md)); a first attempt stopped on an unformatted file already on main and is kept with a note ([run](../HistoryTest/runs/2026-11-17_071002Z_node-go_b9edb73/RUN.md)).
- Desktop: core and shell tests, UI smoke 50 of 50 ([run](../HistoryTest/runs/2026-11-17_071131Z_desktop_b9edb73/RUN.md)). A live check against a running node stack is still to do.

## 2026-11-17 - Hubs behind NAT: members reach a hub through a relay (ADR-026 phase 3a)

Pheonix's ask of 2026-11-17 ("Continue on with phase 3"). Design: [features/nat-traversal-design.md](features/nat-traversal-design.md#48-the-gateway-of-gateways-hub-and-hubs-behind-nat).

### Added
- `GATEWAY_FEDERATION_PROXY` (Go member gateway), `DGW_FEDERATION_PROXY` (TypeScript member) and `DGW_HUB_PROXY` (Federation Hub site): an `http://host:port` CONNECT proxy for the hub link only. With the reach sidecar (`p2pegress` gateway mode with relays) as the proxy, a member reaches a hub behind NAT at `https://<hub id>.reach.p2p-ai.invalid:8443` with no port forwarded at the hub. TLS to the hub is still verified inside the tunnel.
- `decentralized/gateway/src/connect_proxy.ts`: the CONNECT agent for Node's https (standard library only).
- `deploy/fed_init.py`: `FED_INIT_HUB_REACH_ID` adds the hub's relay name to its test certificate.
- `deploy/compose.federation-reach.yml` and `scripts/p2p.py docker-federation --via-reach`. The hub is behind one NAT and both members behind another, with a relay between them. All federation phases run through the relay, then checks prove the relay path was used ([command page](commands/p2p-docker-federation.md#through-a-relay---via-reach), [config page](configuration/compose-federation-reach.md)).

### Tests
- PC: [first run](../HistoryTest/runs/2026-11-17_071139Z_federation_f38719f/RUN.md) failed one over-broad log check (the hub's audit log records client addresses by design), with everything else passing. [Rerun](../HistoryTest/runs/2026-11-17_071337Z_federation_ea821d2/RUN.md): 56/56 pass. The hole punch to the hub succeeded and later links went over QUIC.
- Cloud: Go gateway, TypeScript gateway and runner suites ([run](../HistoryTest/runs/2026-11-17_071343Z_federation_ea821d2/RUN.md)).

## 2026-11-17 - TandemForge missions checked on a real gateway, node and sandbox (ADR-028 C4c)

### Added
- `scripts/tandemforge_gateway_mission_e2e.py` ([commands/tandemforge-gateway-mission-e2e.md](commands/tandemforge-gateway-mission-e2e.md)):
  TandemForge's mission client against this checkout's Go gateway, Go node and sandbox runner with a scripted model.

### Fixed (TandemForge PR, commit 86330e2)
- Found by this check: missions asked for `run_tests` even where the key may not execute, and a 429 on an approval
  ended the mission. The client now asks only for offered tools and retries 429/503 after `Retry-After` (bounded).

### Test evidence
- [Real stack, 14 passed, 0 failed](../HistoryTest/runs/2026-11-17_065559Z_tandemforge_86330e2/RUN.md);
  [TandemForge suite, 906 passed, 6 skipped](../HistoryTest/runs/2026-11-17_065625Z_tandemforge_86330e2/RUN.md);
  [Bandit, no issues](../HistoryTest/runs/2026-11-17_065827Z_tandemforge_86330e2/RUN.md);
  [Semgrep, 0 findings](../HistoryTest/runs/2026-11-17_065828Z_tandemforge_86330e2/RUN.md);
  [Bandit on the script, fail on a triaged false positive](../HistoryTest/runs/2026-11-17_065831Z_tandemforge_cb5d6b7/RUN.md).

## 2026-11-17 - Desktop app: mission and experimental controls (admin port step 4)

Pheonix's go-ahead of 2026-11-17 ("Continue on with the next steps"). Guide: [features/desktop-app.md](features/desktop-app.md), core: [features/desktop-app-core.md](features/desktop-app-core.md).

### Added
- Desktop app, Missions page: **Pause**, **Resume** and **Stop** any mission (only the actions its state allows; each asks first, Stop in red) and **Dossier**, an Autopilot mission's completion record with its check output shown as text.
- Desktop app, Experimental page: **Switch every mission off** / **Switch missions on** (the gateway's kill switch) and **Pause** / **Resume idle evaluations** ("auto-train", admin-only).
- Core module `experimental_control.rs`; Rust commands `mission_action`, `mission_dossier` and `experimental_switch` (42 commands in all); `has_dossier` on mission rows; the ignored live test `core/tests/experimental_live.rs`.

### Not ported, on purpose
- A project's Autopilot and Auto Improve switches, starting a mission, proposals and step approvals: the gateway gives them to the project's owner or editor or the run's own key, never the admin key, so they stay in the website and TandemForge.

### Tests
- Cloud: core and shell tests, UI smoke 42 of 42 ([run](../HistoryTest/runs/2026-11-17_063744Z_desktop_31077f5/RUN.md)); live against a real Go gateway over TLS ([run](../HistoryTest/runs/2026-11-17_063801Z_desktop_31077f5/RUN.md)). An earlier run that skipped the core tests after a format failure is marked invalid ([run](../HistoryTest/runs/2026-11-17_063632Z_desktop_c90ddbe/RUN.md)).

## 2026-11-17 - Desktop app: the logo in the window header

Follow-up to "One logo for every app" (Pheonix's ask of 2026-11-17), now that the desktop redesign PR is merged.
Guide: [features/branding.md](features/branding.md).

### Changed
- The desktop app's sidebar header shows the P2P-AI logo with the desktop badge (`public/logo.png`, built by
  `branding/make_icons.py`) instead of the inline drawn mark; the webview also gets it as its tab icon.

### Tests
- `tests/ui-smoke.mjs`: new check that the logo loads same-origin under the app's CSP; the two XSS checks that
  allowed no `<img>` at all now ignore only the logo (`img:not([src="/logo.png"])`), so an injected image still
  fails. First run failed 38/4 on exactly those checks
  ([run](../HistoryTest/runs/2026-11-17_065057Z_desktop_cec3362/RUN.md)); after the fix 42 of 42, unit tests 16 of
  16 ([run](../HistoryTest/runs/2026-11-17_065217Z_desktop_3a2d436/RUN.md)).

## 2026-11-17 - One logo for every app

Pheonix's ask of 2026-11-17: "For our logo across all applications is this" (the brain with network nodes) and "add
something to it to make it different for each one"; for the tray, the app badge goes in the upper-left because the
status light takes the lower-right. Guides: [features/branding.md](features/branding.md),
[commands/make-icons.md](commands/make-icons.md), [files/branding-assets.md](files/branding-assets.md).

### Added
- `branding/p2p-ai-logo.png` (the official logo), a transparent cut-out and per-app reference images.
- `branding/make_icons.py`: builds every icon from the logo (`--check` finds stale icons, `--ide-root` and
  `--tandemforge-root` also write the P2P-AI-IDE and TandemForge icons) and `branding/verify_icons.py` (sizes, formats, transparency, badge colours).
- Website: `favicon.ico`, `icon.png` and `apple-icon.png` with the globe badge (Next.js app-router conventions).
- TandemForge (Pheonix said yes, 2026-11-17): the logo with an orange anvil badge, in the TandemForge repository.
- Node Manager: the dashboard shows the logo with the Node badge in its tab and header (`/static/logo-node.png`,
  allow-listed, needs a session).

### Changed
- Desktop app icons: the logo with the monitor badge, now the full Tauri set (PNG sizes, `icon.ico`, `icon.icns`).
- Node tray: the logo with the Node badge upper-left and the status light (green, amber, red, grey) lower-right;
  falls back to the old drawn dot if the logo file is missing.
- Node installers and packages (Windows `.exe`, macOS app, Linux menu entry): the logo with the Node badge
  (`tray.make_app_icon`); the PyInstaller spec bundles the two logo PNGs.

### Removed
- `P2P-AI-Desktop/app/tools/make_icon.py` (placeholder icon drawer), replaced by `branding/make_icons.py`.

### Tests
- Icons up to date and verified for P2P-AI and the IDE, 29 of 29
  ([run](../HistoryTest/runs/2026-11-17_061910Z_branding_2901128/RUN.md)).
- Icons for P2P-AI, the IDE and TandemForge, 52 of 52
  ([run](../HistoryTest/runs/2026-11-17_063109Z_branding_ca04a40/RUN.md)); TandemForge webview build emits the new
  tab icon ([run](../HistoryTest/runs/2026-11-17_063055Z_tandemforge_bfb41ca/RUN.md)).
- Website build emits all three icons ([run](../HistoryTest/runs/2026-11-17_062013Z_web_2901128/RUN.md)).
- Node Python suite with the new tray, app icon and dashboard logo tests ([run, 912 passed, 6 skipped](../HistoryTest/runs/2026-11-17_061922Z_node-manager_2901128/RUN.md)).

## 2026-11-17 - TandemForge runs mission steps on a gateway from the mission view (ADR-028 C4b)

TandemForge PR #158: a mission panel runs the next step on a gateway (agent run on a node copy) and turns the changed
files into normal proposals for review; a per-project switch (off by default) gates whole missions on public
gateways. No change in this repository.

### Test evidence
- [Suite at 4b2fab9, fail (settings test), analysed](../HistoryTest/runs/2026-11-17_064115Z_tandemforge_4b2fab9/RUN.md);
  [suite at 9cea02c, 904 passed, 6 skipped](../HistoryTest/runs/2026-11-17_064320Z_tandemforge_9cea02c/RUN.md);
  [Bandit, fail on an unchanged, triaged line](../HistoryTest/runs/2026-11-17_064238Z_tandemforge_4b2fab9/RUN.md);
  [Semgrep, 0 findings](../HistoryTest/runs/2026-11-17_064238Z_tandemforge_4b2fab9-2/RUN.md);
  [type check, i18n, lint](../HistoryTest/runs/2026-11-17_064242Z_tandemforge_4b2fab9/RUN.md).

## 2026-11-17 - TandemForge runs missions on a gateway: backend client (ADR-028 C4a)

Pheonix's ask of 2026-11-17: the gateway orchestrates missions, volunteer nodes do the work; decisions D1-D5 in the
TandemForge plan doc. TandemForge PR #157.

### Added
- TandemForge `p2pai_missions.py`: uses this repository's projects, workspace sync and delta, and agent runs
  ([agent-runs.md](features/agent-runs.md), [node-workspace-sync.md](features/node-workspace-sync.md)) to run an
  Auto Pilot mission on a gateway connection, with file tools and `run_tests`, and brings the changed files back for
  review. No gateway change.

### Test evidence
- [Suite, 899 passed, 6 skipped](../HistoryTest/runs/2026-11-17_063308Z_tandemforge_7367a1f/RUN.md);
  [Bandit, no issues](../HistoryTest/runs/2026-11-17_063434Z_tandemforge_7367a1f/RUN.md);
  [Semgrep, 0 findings](../HistoryTest/runs/2026-11-17_063434Z_tandemforge_7367a1f-2/RUN.md).

## 2026-11-17 - Desktop app: federation controls (admin port step 3)

Pheonix's go-ahead of 2026-11-17 ("Move forward with step 3"). Guide: [features/desktop-app.md](features/desktop-app.md), core: [features/desktop-app-core.md](features/desktop-app-core.md).

### Added
- Desktop app, Federation page: on a hub, **Approve**, change the level of, **Revoke** and move member gateways between clusters; **Clusters** with **Make cluster** and **Delete** (empty only); **Join tokens** with **Revoke** and **Write token file** (the token goes from Rust into a new owner-only file and never reaches the page). On a member, **Leave hub**. Each change asks first.
- Core module `federation.rs`; Rust commands `federation_lists`, `federation_change` and `create_federation_token` (39 commands in all); the ignored live test `core/tests/federation_live.rs`.

### Fixed
- Federation page: a waiting member the hub already reports as public now gets **Approve** at level public (it had none); writing a token file refreshes the **Join tokens** count too. Both found by the PC window check.

### Tests
- Cloud: core and shell tests, UI smoke 40 of 40 ([run](../HistoryTest/runs/2026-11-17_051606Z_desktop_6511d9c/RUN.md)); live against a real Go hub and member gateway over TLS, the member joining with the token file the app wrote ([run](../HistoryTest/runs/2026-11-17_051719Z_desktop_6511d9c/RUN.md)).
- PC (Windows, commit 17b2e9e): build ([run](../HistoryTest/runs/2026-11-17_062139Z_desktop_17b2e9e/RUN.md), partial: the source bundle lacked `deploy/volunteer`), tests re-run with it, all pass ([run](../HistoryTest/runs/2026-11-17_062139Z_desktop_17b2e9e-2/RUN.md)); window check of the real app against a real hub and member gateway: cluster, token file, join, approve, move, revoke and delete all worked ([run](../HistoryTest/runs/2026-11-17_062139Z_desktop_17b2e9e-3/RUN.md), partial: two UI bugs, fixed below).
- After the fixes: UI smoke 40 of 40, which now covers both ([run](../HistoryTest/runs/2026-11-17_062005Z_desktop_e05a099/RUN.md)); the same test against the old page fails both Federation checks.

## 2026-11-17 - TandemForge saves gateway usage counters (ADR-028 C3 follow-up)

Pheonix's ask of 2026-11-17: "create a persistent saved limit and usage counter". TandemForge PR #155.

### Changed
- TandemForge saves each gateway connection's calls and output tokens (last minute, today, in total) in an owner-only
  `usage.json` before every call, so the per-connection caps hold across restarts. A call whose count cannot be saved
  is refused; a malformed counters file is refused, not reset. The Gateways page shows the counters, can reset them,
  and can save caps for the gateway from settings.

### Test evidence
- [Suite at 8415fcf, fail (3 phase 1 provider tests, in-memory case)](../HistoryTest/runs/2026-11-17_060858Z_tandemforge_8415fcf/RUN.md);
  [suite at a8ff0d3 after the fix, 889 passed, 6 skipped](../HistoryTest/runs/2026-11-17_061113Z_tandemforge_a8ff0d3/RUN.md);
  [Bandit, no issues](../HistoryTest/runs/2026-11-17_061235Z_tandemforge_a8ff0d3/RUN.md);
  [Semgrep, 0 findings](../HistoryTest/runs/2026-11-17_061235Z_tandemforge_a8ff0d3-2/RUN.md);
  [type check, i18n, lint](../HistoryTest/runs/2026-11-17_061024Z_tandemforge_8415fcf/RUN.md).

## 2026-11-17 - Hole punching through both NATs (ADR-026 phase 2)

Pheonix's ask of 2026-11-17: "Move on to phase two". Guides: [commands/p2preach.md](commands/p2preach.md),
[features/nat-traversal-design.md](features/nat-traversal-design.md).

### Added
- `p2preach` 0.3.0: a direct QUIC path between the node's agent and the gateway's agent through both NATs (UDP hole
  punching). The first connection uses the relay; the punch runs in the background and new connections use QUIC when
  it works; symmetric NATs and blocked UDP stay on the relay. Signaling rides the relay connection (`PUNCH`, a signed
  answer with the gateway's QUIC certificate). `relay --stun` (STUN on the relay's port, on), `serve --punch`,
  `--punch-bind`, `dial --punch` (on). p2pegress: `P2P_EGRESS_REACH_PUNCH` (on), so volunteer nodes punch too.
- `deploy/compose.punch-test.yml`, `deploy/Dockerfile.punch-test` and `scripts/punch_nat_e2e.py` (TEST ONLY): two NAT
  routers in containers; cone pair punches (17 ms), symmetric pair falls back, 22 of 22 on the Windows PC
  ([run](../HistoryTest/runs/2026-11-17_054517Z_reach_404c2cc/RUN.md)).
- Dependency: `github.com/quic-go/quic-go` v0.65.0 with `golang.org/x/crypto` v0.59.0, `x/net` v0.62.0, `x/sys`
  v0.50.0 (OSV, govulncheck and KEV checked 2026-11-17).

### Fixed
- Relay: the 10 s handshake deadline also covered the wait for a gateway's data connection, so the relay's
  `ERR timeout` answer was cut mid-record and the dialer saw `tls: bad record MAC`. The wait now has its own deadline
  (`RelayConfig.HandshakeWait`, test `TestRelayAnswersTimeoutCleanly`).

### Tests
- Cloud: punch upgrade, fallback, forged answers, candidate rules, relay and gateway refusals, race detector, whole
  module, govulncheck ([run](../HistoryTest/runs/2026-11-17_054636Z_reach_404c2cc/RUN.md); the run before it failed
  only in its own Python step, see its notes).

## 2026-11-17 - A full node join through a relay (ADR-026)

Pheonix's ask of 2026-11-17: finish a full node join through a relay alongside phase 2. Guides:
[commands/remote-gateway-e2e.md](commands/remote-gateway-e2e.md), [commands/p2preach.md](commands/p2preach.md).

### Added
- `scripts/remote_gateway_e2e.py --via-reach`: a real volunteer node stack joins a gateway it knows only by its relay
  name, through a reach relay and the gateway's agent, with enrollment, approval, a chat, a restart and the relay's
  target policy checked. Windows PC: 21 of 21 ([run](../HistoryTest/runs/2026-11-17_051849Z_reach_2441246/RUN.md)).
- `p2preach` 0.2.2: `serve --connect HOST:PORT` connects to another address than the relay URL's (split DNS, tests);
  the certificate and the signed registration still use the URL's name.

## 2026-11-17 - TandemForge routes work to gateway connections (ADR-028 C3)

Changes are in the TandemForge repository (commit `3f41b98`, PR #154); this repository gets the test evidence.

### Added
- Model refs `p2pai:<connection>/<model>` in every TandemForge model picker; a per-project setting for which
  gateways may answer (this computer only by default, my gateways, public gateways too), enforced by the router;
  calls-per-minute and daily output-token caps per connection; Auto Pilot never auto-applies edits a public gateway
  helped write.

### Security
- SECURITY-LOG 2026-11-17 (routing to gateway connections on TandemForge).

### Test evidence
- [suite, 885 passed, 6 skipped](../HistoryTest/runs/2026-11-17_055556Z_tandemforge_3f41b98/RUN.md), [Bandit, one triaged finding in an unchanged line](../HistoryTest/runs/2026-11-17_055719Z_tandemforge_3f41b98/RUN.md), [Semgrep, 0 findings](../HistoryTest/runs/2026-11-17_055720Z_tandemforge_3f41b98/RUN.md), [type check, i18n, lint](../HistoryTest/runs/2026-11-17_055726Z_tandemforge_3f41b98/RUN.md).

## 2026-11-17 - TandemForge keeps several gateway connections (ADR-028 C2)

Changes are in the TandemForge repository (commit `1df3340`, PR #153); this repository gets the test evidence.

### Added
- TandemForge's new **P2P-AI gateways** page and `/api/p2pai/connections/*`: connections added from discovery
  (`discover_clients`, pinned gateway key), on this computer or network, or by address; one owner-only key each;
  trust labels `mine`, `local`, `public`; consent off by default, plus an acknowledgement for public gateways.
  TandemForge vendors the Python node at `429f874`.

### Security
- SECURITY-LOG 2026-11-17 (gateway connections on TandemForge).

### Test evidence
- [suite, 873 passed, 6 skipped](../HistoryTest/runs/2026-11-17_054042Z_tandemforge_1df3340/RUN.md), [Bandit](../HistoryTest/runs/2026-11-17_054204Z_tandemforge_1df3340/RUN.md),
  [Semgrep, fail on one triaged false positive in an unchanged line](../HistoryTest/runs/2026-11-17_054204Z_tandemforge_1df3340-2/RUN.md),
  [type check, i18n, lint](../HistoryTest/runs/2026-11-17_054208Z_tandemforge_1df3340/RUN.md), [browser check](../HistoryTest/runs/2026-11-17_054254Z_tandemforge_1df3340/RUN.md).

## 2026-11-17 - Python node lists gateways open to users (ADR-028 C2)

### Added
- `p2pnode.discovery.discover_clients(directories, probes=3)`: verified, self-probed list of gateways whose advert
  carries `client_access`, for client apps such as TandemForge
  ([discovery-client-access.md](features/discovery-client-access.md)). Verified adverts now keep `contact` and the
  node counts.

### Test evidence
- [Python node suite, 909 passed, 7 skipped](../HistoryTest/runs/2026-11-17_052759Z_node-python_702a080/RUN.md), [Bandit, nothing at medium or higher](../HistoryTest/runs/2026-11-17_053046Z_node-python_702a080/RUN.md), [Semgrep p/python, no findings](../HistoryTest/runs/2026-11-17_053047Z_node-python_702a080/RUN.md).

## 2026-11-17 - Gateways can list themselves for users (`client_access`, ADR-028 C1)

### Added
- Optional signed `client_access` block in the discovery advert: how people get access (`key` or `signup`), the API
  URL, the features (`chat`, `openai_api`, `agent_runs`), the terms and the operator's prompt-logging statement.
  Off by default; the Go gateway emits it with `GATEWAY_DISCOVERY_CLIENT_ACCESS=key|signup` and the other
  `GATEWAY_DISCOVERY_CLIENT_*` settings ([discovery-client-access.md](features/discovery-client-access.md)).
- Shared vectors `advert_client` and `advert_client_refused` (14 cases), run by the TypeScript library and node, the
  Python, Go, Rust and C++ nodes and the Go gateway's hub choice.

### Changed
- Every advert parser accepts the new key and refuses a bad block with `bad_shape`. Parsers older than this refuse
  a record that carries it, which is why it is off by default.

### Security
- SECURITY-LOG 2026-11-17 (client access statements in adverts).

### Test evidence
- All pass: [protocol library 13/13](../HistoryTest/runs/2026-11-17_051615Z_protocol_bfb5d13/RUN.md), [Go gateway package ok](../HistoryTest/runs/2026-11-17_051616Z_gateway_bfb5d13/RUN.md), [Go node package ok](../HistoryTest/runs/2026-11-17_051749Z_node-go_bfb5d13/RUN.md), [Python node 908 passed, 7 skipped](../HistoryTest/runs/2026-11-17_051820Z_node-python_bfb5d13/RUN.md), [TypeScript node 327/327](../HistoryTest/runs/2026-11-17_052058Z_node-ts_bfb5d13/RUN.md), [Rust node 188/188](../HistoryTest/runs/2026-11-17_052113Z_node-rust_bfb5d13/RUN.md), [C++ node 164/164](../HistoryTest/runs/2026-11-17_052133Z_node-cpp_bfb5d13/RUN.md). No new dependencies.

## 2026-11-17 - Plan for an agentic IDE (docs only)

Requested by Pheonix on 2026-11-17. Nothing is built. Pheonix answered D1-D4 the same day (ADR-029): Monaco with
VS Code / VSCodium extension support in Tauri, a side VSCodium / VS Code extension, a new `P2P-AI-IDE` repository,
configurable local or gateway agent tools, key-per-gateway sign-in now and universal accounts sketched for later.

### Added
- `docs/restructure/agentic-ide-plan.md`: an end-user IDE app (Tauri + React + Monaco with a VS Code-style layout),
  chat with history, local and gateway-side agent work, Autopilot and Auto Improve switches, local / public / manual
  gateways, TandemForge reach through gateways, threat model, phases I0-I7, side track X and decisions D1-D4. `docs/DECISIONS.md`: ADR-029. Linked from `docs/README.md`.

### Test evidence
- Link check of the new page: `HistoryTest/runs/2026-11-17_025908Z_docs_4e61a2b` (319 links, 0 missing); after the answers `HistoryTest/runs/2026-11-17_043350Z_docs_c64d52c` (356 links, 0 missing).

## 2026-11-17 - Volunteer setup: live logs, the website as an opt-in container, and every Linux toolkit in one list

Pheonix's asks of 2026-11-17: real-time container logs, the website (P2P-AI-Web) next to the all-in-one setup's gateway, and checkbox control of the extra containers and node toolkits. Guides: [features/desktop-app.md](features/desktop-app.md), [configuration/volunteer-compose.md](configuration/volunteer-compose.md), [features/dev-images.md](features/dev-images.md).

### Added
- Desktop app, Containers page: **Follow** streams one container's new log lines live (`docker compose logs --follow`), masked, up to 4000 lines in the view, stopped after 30 minutes or on exit. Rust commands `follow_logs` and `stop_logs` (33 commands in all).
- `deploy/volunteer/compose.website.yml` and `setup.sh --website --website-admin-email ADDRESS` (roles both and gateway): the website on `http://localhost:3000`, on an internal network with the gateway only, TLS checked against the setup's own CA, secrets as files. Setup page group **Extra containers** with the Website checkbox (off by default).
- Web app: `GATEWAY_ADMIN_KEY_FILE` and `ADMIN_PASSWORD_FILE` (`secretFromEnv`, either the value or the file, never both).
- Windows VM toolkits (Pheonix's choice 2026-11-17, "Setup downloads them"): `setup.sh --windows-git`, `--windows-python`, `--windows-node`, `--windows-pwsh` and four checkboxes in the Setup page's Windows VM group, with a **Select all** button (only for groups marked `select_all` in `options.json`). The VM image build downloads the chosen installers, pinned in the new `deploy/volunteer/windows/toolkits.lock` (Git for Windows 2.56.1, Python 3.14.10, Node.js 26.13.1 LTS, PowerShell 7.7.0), and refuses any SHA-256 mismatch; the VM's first logon checks them again and installs them (`oem/p2p/install-toolkits.ps1`); the runner's PATH gets their folders ([files/windows-toolkits-lock.md](files/windows-toolkits-lock.md)).
- Go gateway: `GET /v1/admin/usage/history` also answers `top_models` (ten heaviest models in the window). The hourly history counts tokens per model (at most 32 per hour; others and malformed names as `other`), in memory, in Redis with shared state, and in the admin history file (`by_model`). Desktop app: **Top models, 24 h** on Gateway overview, ported from the website's admin page. Cloud: Go suite ([run](../HistoryTest/runs/2026-11-17_032041Z_gateway_5c6ee41/RUN.md)), desktop core and view, UI smoke 36 of 36 ([run](../HistoryTest/runs/2026-11-17_032216Z_desktop_5c6ee41/RUN.md)).
- Desktop app, Nodes page: **Load a model on nodes** (admin port step 2, the gateway's equivalent of the website's model slots): pick a model, an optional digest and the attached nodes (and the gateway's own Ollama), confirm, and see each target loaded or failed. Core `control::pull_model` on `POST /api/pull` with its own 62-minute timeout (`Admin::post_long`), and the ignored live test `core/tests/pull_live.rs`; Rust command `pull_model` (36 commands in all). Cloud: core and view tests, UI smoke 38 of 38 ([run](../HistoryTest/runs/2026-11-17_033148Z_desktop_3cf6514/RUN.md)); live against a real Go gateway over TLS, 3 of 3 ([run](../HistoryTest/runs/2026-11-17_033252Z_desktop_3cf6514/RUN.md)); one earlier record marked invalid ([run](../HistoryTest/runs/2026-11-17_033123Z_desktop_3064ea8/RUN.md)).
- Desktop app, Gateway overview: **Rebalance** and each node's **Drain**, **Quarantine** and **Ready**, ported from the website's admin pages (each asks first); the node table shows the scheduler state and cluster. Core module `control.rs`; Rust commands `gateway_rebalance` and `set_node_state` (35 commands in all). Cloud: core and view tests, UI smoke 36 of 36 ([run](../HistoryTest/runs/2026-11-17_031305Z_desktop_5273a22/RUN.md)).
- `--linux` and the Setup page's Linux list: `dev-data-debian12`, `dev-systems-debian12`, `dev-web-debian12`, `desktop-commander-debian12` and `dev-all-debian12` ("Everything"), the new `deploy/Dockerfile.sandbox.dev-all-debian12` with every Debian 12 toolkit in one image.

### Tests
- PC: the website for real, dk16 found a setup bug at the probe step ([run](../HistoryTest/runs/2026-11-17_024827Z_volunteer_a9dd70e/RUN.md), partial), fixed and passing in dk17 ([run](../HistoryTest/runs/2026-11-17_030830Z_volunteer_ceb78be/RUN.md)); Windows toolkits stage: dk17 found the missing parent folder ([run](../HistoryTest/runs/2026-11-17_030930Z_volunteer_ceb78be/RUN.md), fail), dk18 downloaded all four and matched every pin ([run](../HistoryTest/runs/2026-11-17_031400Z_volunteer_e6f6814/RUN.md)); app build dk17, every step ok ([run](../HistoryTest/runs/2026-11-17_031000Z_desktop_ceb78be/RUN.md)).
- Windows toolkits, cloud: [run](../HistoryTest/runs/2026-11-17_030419Z_volunteer_16e1629/RUN.md) (16 setup tests, options check, pins), [run](../HistoryTest/runs/2026-11-17_030423Z_volunteer_16e1629/RUN.md) (real Node.js download matched its pin; a wrong pin exits 4 and keeps nothing), [run](../HistoryTest/runs/2026-11-17_030424Z_desktop_16e1629/RUN.md) (16 model tests, UI smoke 34 of 34 incl. Select all).
- Cloud: options check, 13 setup tests, Dockerfile pins (the new file passes; 9 older findings) ([run](../HistoryTest/runs/2026-11-17_024149Z_volunteer_a9dd70e/RUN.md)); core tests and UI smoke 32 of 32 ([run](../HistoryTest/runs/2026-11-17_024151Z_desktop_a9dd70e/RUN.md)); web secret-file tests 4 of 4 ([run](../HistoryTest/runs/2026-11-17_024201Z_web_a9dd70e/RUN.md)).

## 2026-11-17 - Desktop app: Agent runs page and saving gateway settings (redesign R2)

The next steps of [restructure/desktop-visibility-and-redesign.md](restructure/desktop-visibility-and-redesign.md) (G-5, G-14). Guide: [features/desktop-app.md](features/desktop-app.md).

### Added
- Go gateway: `GET /v1/admin/agents/runs?limit=N` (admin only) lists every key's agent runs, newest first, with counts per state and approvals waiting; never a run's result or tool arguments. 404 when agent runs are off ([api/gateway.md](api/gateway.md)).
- Desktop app page **Agent runs** on that route, and **Save to this setup** plus **Saved in this setup** on Gateway settings: settings that pass the gateway's check are kept in `deploy/volunteer/gateway-settings.env` and apply on the next Start ([configuration/gateway-settings-env.md](configuration/gateway-settings-env.md)).
- Core module `gwsettings.rs`; Rust commands `gateway_agent_runs`, `gateway_saved_settings`, `save_gateway_settings` (31 commands in all).
- `deploy/volunteer/compose.yml`: the gateway loads the optional `gateway-settings.env` (`env_file`, `required: false`); its own `environment:` entries still win. `.gitignore` and `.dockerignore` list the file.
- Go gateway: `POST /v1/admin/config/validate` takes `"overlay": true` and then judges the proposal on top of its own running settings.

### Fixed
- Found in the PC window check: checking or saving one setting always failed with "GATEWAY_ADMIN_KEY is required", because the gateway judged the proposal as a whole configuration on its own. The app now asks for overlay mode, and sends removed settings as empty values so a removal is checked too.

### Tests
- Cloud: core fmt, clippy, 54 Rust tests ([run](../HistoryTest/runs/2026-11-17_020203Z_desktop_c226d6f/RUN.md)); view tests 15, build, audit 0, UI smoke 32 of 32 ([run](../HistoryTest/runs/2026-11-17_020224Z_desktop_c226d6f/RUN.md)); Go gateway suite ([run](../HistoryTest/runs/2026-11-17_020245Z_gateway_c226d6f/RUN.md)); Compose precedence check ([run](../HistoryTest/runs/2026-11-17_020446Z_volunteer_c226d6f/RUN.md)). After the overlay fix: Go gateway suite with `TestConfigValidateOverlay` ([run](../HistoryTest/runs/2026-11-17_021606Z_gateway_d7f1d7f/RUN.md)); core tests ([run](../HistoryTest/runs/2026-11-17_021745Z_desktop_d7f1d7f/RUN.md)). PC: builds dk13 ([run](../HistoryTest/runs/2026-11-17_020500Z_desktop_c226d6f/RUN.md)) and dk14 with the fix ([run](../HistoryTest/runs/2026-11-17_021545Z_desktop_d7f1d7f/RUN.md)), 58 Rust tests each, release exe; real window check, 5 of 5: a saved setting reached the running gateway and `P2P_ONLY=false` was refused ([run](../HistoryTest/runs/2026-11-17_022200Z_desktop_d7f1d7f/RUN.md)). Build dk12 of the earlier window-check fixes passed too ([run](../HistoryTest/runs/2026-11-17_015600Z_desktop_e072fff/RUN.md)).

## 2026-11-17 - Desktop app: Why this node?, Missions, Federation, Experimental and Gateway settings (redesign R2, slice 3)

More R2 pages from [restructure/desktop-visibility-and-redesign.md](restructure/desktop-visibility-and-redesign.md) (G-4, G-8, G-13, G-14, G-16). Guide: [features/desktop-app.md](features/desktop-app.md).

### Added
- Pages **Why this node?** (the scheduler's dry-run explanation for a model: candidates with score parts, nodes left out with reasons), **Missions** (Autopilot and auto-improve missions with checks, tasks and tokens), **Federation** (member link, hub members, discovery), **Experimental** (which features are on, limits, idle evaluation pass rates) and **Gateway settings** (every setting with default, range and help, presets, and a check of planned values that saves nothing). Read-only; gateway roles only.
- Core module `insight.rs` and Rust commands `gateway_explain`, `gateway_missions`, `gateway_experimental`, `gateway_federation`, `gateway_settings`, `check_settings` (28 commands in all).

### Fixed
- Found in the real window check on the PC: Home now reads its container table again after Start or Stop in the header; the page header keeps its buttons on one line beside a long description; Why this node? says when no node is registered.

### Changed
- On windows 800 px and wider the sidebar keeps to the window's height and scrolls on its own.

### Tests
- Cloud: core fmt, clippy, 47 Rust tests ([run](../HistoryTest/runs/2026-11-17_004444Z_desktop_32443b5/RUN.md)); view tests 15, build, audit 0, UI smoke 32 of 32 ([run](../HistoryTest/runs/2026-11-17_004454Z_desktop_32443b5/RUN.md)). PC real window check of every R2 page, 18 of 21 with three findings fixed ([run](../HistoryTest/runs/2026-11-17_013300Z_desktop_32443b5/RUN.md)); UI smoke 32 of 32 after the fixes ([run](../HistoryTest/runs/2026-11-17_013706Z_desktop_02be839/RUN.md)). PC: full build, clippy, 51 Rust tests, release exe ([run](../HistoryTest/runs/2026-11-17_004554Z_desktop_32443b5/RUN.md)).

## 2026-11-17 - TandemForge keeps project copies (opt-in, ADR-028 phase 5b)

Changes are in the TandemForge repository (commit `686cee9`); this repository gets the test evidence and docs.

### Added
- TandemForge's host runner offers `workspace_v1` (4096 files, 32 MiB per snapshot); its embedded Python node (vendored
  at `d16876d`) keeps project copies when the user turns on "Keep copies of gateway projects on this computer" and code
  execution is on, capped at 2 GB by default (1-1024 GB).

### Security
- SECURITY-LOG 2026-11-17 (project copies on TandemForge).

### Test evidence
- `HistoryTest/runs/2026-11-17_044132Z_tandemforge_686cee9` (end to end, 17/17), `..._044136Z_...` (suite, 838 passed,
  6 skipped), `..._044308Z_...` and `..._044309Z_...` (Bandit, Semgrep, triaged), `..._044313Z_...` (desktop type check).

## 2026-11-17 - Python node keeps project copies (opt-in, ADR-028 phase 5b)

### Added
- The Python node answers `workspace_materialize`, `workspace_drop` and `workspace_prune` (`sync_v1`, `prune_v1`) and
  sends a copy's files with `run_job` and `session_open` (`workspace_v1`). Off by default: new config keys
  `workspace_root` (empty = off) and `workspace_max_bytes` (all copies together, default 2 GiB).
- NODE-SPEC section 3.4 and section 10 describe the Python node's part.

### Security
- SECURITY-LOG 2026-11-17 (project copies on the Python node).

### Test evidence
- `HistoryTest/runs/2026-11-17_042949Z_node-python_9465a2d` (Python node suite, 907 passed, 7 skipped)), `..._043344Z_...` (Bandit), `..._043345Z_...` (Semgrep).

## 2026-11-17 - TandemForge Windows sandbox checked on Windows 11

Changes are in the TandemForge repository (commit `c8e6cf2`); this repository gets the test evidence and docs.

### Fixed
- TandemForge's Windows host runner could not start any sandboxed program (missing `LOCALAPPDATA`, and a hidden
  console the no-child-process policy refuses); jobs now start detached with `LOCALAPPDATA` set.
- The AppContainer's own folder (a job's `TEMP` on Windows) is emptied after each job and session.

### Security
- SECURITY-LOG 2026-11-17 (TandemForge Windows sandbox start fixes and shared temp folder).

## 2026-11-17 - TandemForge process sessions (ADR-028 phase 5a)

Changes are in the TandemForge repository (commit `06bc376`); this repository gets the test evidence and docs.

### Added
- TandemForge host runners offer `sessions_v1` (policy setting `max_session_s`, default 600 s); its embedded Python
  node forwards sessions (this repository, PR #528).

### Security
- SECURITY-LOG 2026-11-17 (process sessions).

### Test evidence
- `HistoryTest/runs/2026-11-17_033807Z_tandemforge_58d14a6` (end to end, 16/16; `..._033735Z_..._e2874b5` is kept and
  marked invalid), `..._033932Z_..._06bc376` (suite), `..._034053Z_...` (as an ordinary user), `..._034127Z_...` and
  `..._034128Z_...` (Bandit, Semgrep), `..._033923Z_...` (desktop type check).

## 2026-11-17 - Python node forwards process sessions (sessions_v1)

### Added
- The Python node (`P2P-AI-Nodes/Python/p2pnode`) forwards `session_open` and `session_op` to its sandbox runner
  unchanged, as the Go node does, and lists `sessions_v1` in `sandbox.node_features`. A `session_open` gets
  `input_data` for inputs by reference exactly as a `run_job`. `close` and `stop` are accepted in every mode; other
  operations follow the mode and origin rule; a workspace snapshot is refused (`failed_precondition`).
- The node passes through the runner codes `not_found`, `aborted` and `failed_precondition` too (as the Go node).
- Used by TandemForge, which embeds this node (ADR-028 phase 5).

## 2026-11-17 - TandemForge macOS sandbox adapter for host-runner jobs

Changes are in the TandemForge repository (commit `1378d00`); this repository gets the test evidence and docs.

### Added
- TandemForge host runner on macOS: a deny-by-default Seatbelt profile per step (no network or shared memory; reads,
  writes and execute by path), a 12-check self-test before `host-os`. Written and unit-tested on Linux; not yet run on
  a Mac.

### Security
- SECURITY-LOG 2026-11-17 (macOS sandbox adapter).

### Test evidence
- `HistoryTest/runs/2026-11-17_031855Z_tandemforge_1378d00` (suite), `..._032001Z_...` (as an ordinary user),
  `..._032030Z_...` and `..._032031Z_...` (Bandit, Semgrep, with triage notes).

## 2026-11-17 - TandemForge Windows sandbox adapter for host-runner jobs

Changes are in the TandemForge repository (commit `f940b5a`); this repository gets the test evidence and docs.

### Added
- TandemForge host runner on Windows: AppContainer without capabilities, Job Object limits, no child processes,
  recorded and revoked folder grants, an 11-check self-test before `host-os`. Written and unit-tested on Linux; not yet
  run on Windows.

### Security
- SECURITY-LOG 2026-11-17 (Windows sandbox adapter).

### Test evidence
- `HistoryTest/runs/2026-11-17_030911Z_tandemforge_f940b5a` (suite), `..._031025Z_...` (as an ordinary user),
  `..._031109Z_...` and `..._031111Z_...` (Bandit, Semgrep, with triage notes).

## 2026-11-17 - TandemForge node page, INSECURE banner and a private /dev/shm for host-runner jobs

Changes are in the TandemForge repository (commit `2341627`); this repository gets the test evidence and docs.

### Added
- TandemForge's P2P-AI node page (status, consents, join file, discovery, execution policy editor, self-test) and an
  app-wide red INSECURE banner while a node runs `policy-only`.

### Security
- TandemForge host runner: jobs get a private `/dev/shm`, never the user's shared one (SECURITY-LOG 2026-11-17).

### Test evidence
- `HistoryTest/runs/2026-11-17_020145Z_tandemforge_2341627` (suite), `..._020309Z_...` (as an ordinary user),
  `..._020432Z_...` (UI flow; `..._020329Z_...` is kept and marked invalid), `..._020330Z_...` (smoke),
  `..._020441Z_...` and `..._020441Z_...-2` (Bandit, Semgrep, with triage notes).

## 2026-11-17 - Gateways decide whether host runners get code; TandemForge runs jobs (ADR-028 phase 4)

Pheonix's go for phase 4 (2026-11-16, "You can continue work in the background"). The host runner is in the
TandemForge repository; this repository gets the gateway side.

### Added
- Go gateway: the sandbox record's `isolation` (NODE-SPEC section 3) is read and enforced. `container` (or no field)
  as before; `host-os` only with `GATEWAY_ACCEPT_HOST_RUNNERS`; `policy-only` (which must report `network: "host"`)
  only with `GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS` as well; code with origin `public_network` reaches either only with
  `GATEWAY_PUBLIC_HOST_CODE`. All three default to off; the narrower two refuse to start without the first. An unknown
  isolation makes the record invalid. A peer whose runner is not accepted is treated as having no runner.
- `GET /v1/peers/capabilities` lists each runner's `isolation`; the admin settings page lists the three switches.

### Tests
- Go gateway suite, every package ok, with `host_runner_test.go` ([run](../HistoryTest/runs/2026-11-17_005428Z_gateway_078432e/RUN.md)).
- TandemForge `908285c`: suite 719 passed, 5 skipped ([run](../HistoryTest/runs/2026-11-17_005613Z_tandemforge_908285c/RUN.md));
  host runner and OS sandbox escape tests as an ordinary user, 168 passed, 1 skipped ([run](../HistoryTest/runs/2026-11-17_005733Z_tandemforge_908285c/RUN.md));
  end to end through this gateway, 21 of 21 checks ([run](../HistoryTest/runs/2026-11-17_005803Z_tandemforge_908285c/RUN.md)).

### Documentation
- Design page phase 4 built, with its limitations; NODE-SPEC section 3 says who sends `isolation`;
  [configuration/gateway-compose.md](configuration/gateway-compose.md) documents the three switches.

## 2026-11-16 - Desktop app: Containers and logs, Gateway overview, Live jobs and Audit log (redesign R2)

Phase R2 of [restructure/desktop-visibility-and-redesign.md](restructure/desktop-visibility-and-redesign.md), started after Pheonix said "Yes start it and continue on". Guide: [features/desktop-app.md](features/desktop-app.md).

### Added
- Pages **Containers and logs** (state, health, image; newest log lines of one container with a text filter), **Gateway overview** (version, nodes online, 24 h tokens and requests with an hourly chart, nodes, heaviest keys), **Live jobs**, **Audit log** (filter by kind), **Toolkit calls** (per-tool counters and the newest calls) and **Model catalog** (allowed models, digests, pulls in progress). All read-only, with opt-in 5 s refresh.
- Rust commands `update_key`, `containers`, `container_logs`, `gateway_overview`, `gateway_jobs`, `gateway_audit`, `gateway_tools`, `gateway_models`; core module `observe.rs` that parses and bounds the answers.
- `tests/view.test.ts` (pages per role, container tone, durations, compact numbers, log filter).

- **Edit limits** on the API keys page: a user key's monthly tokens and lowest node trust, in place; widening to public nodes asks first.
- Go gateway: `PATCH /v1/admin/keys/{id}` changes a user key's `monthly_token_cap` and `min_trust` in place (only those two fields; user keys only; Redis-backed with shared state). The Python, TypeScript and Rust gateways do not have it yet.

### Changed
- Start and Stop stream Docker's output into the live log line by line, like Set up.
- The page grows with long content, so the sidebar runs to the bottom.

### Fixed
- Home's "Running now" showed the shared Setup log (after Show command, the command); it now shows its own container table.

### Tests
- Cloud: core 33 tests, view 15 tests, build, audit 0 ([run](../HistoryTest/runs/2026-11-16_225735Z_desktop_cfaf0c2/RUN.md)); UI smoke test 26 of 26 ([run](../HistoryTest/runs/2026-11-16_225735Z_desktop_cfaf0c2-2/RUN.md)). PC: full build, clippy, tests and release exe ([run](../HistoryTest/runs/2026-11-16_225603Z_desktop_cfaf0c2/RUN.md)). Edit limits: core 36 tests, UI smoke 30 of 30 ([run](../HistoryTest/runs/2026-11-17_002559Z_desktop_6c76892/RUN.md)); PC build of everything ([run](../HistoryTest/runs/2026-11-17_002838Z_desktop_b6434c1/RUN.md)); Go gateway 775 tests ([run](../HistoryTest/runs/2026-11-17_002559Z_gateway_6c76892/RUN.md)). Slice 2: core 35 tests, UI smoke 28 of 28 ([run](../HistoryTest/runs/2026-11-16_230702Z_desktop_aa2a4a6/RUN.md)).

## 2026-11-16 - Desktop app: React + TypeScript view with the approved look (redesign R1)

Phase R1 of [restructure/desktop-visibility-and-redesign.md](restructure/desktop-visibility-and-redesign.md) (ADR-027), after Pheonix approved the mockup. Guide: [features/desktop-app.md](features/desktop-app.md).

### Changed
- `P2P-AI-Desktop/app`: the view is now React 19 + TypeScript with Tailwind CSS 4: a sidebar with the Node/Both/Gateway switch and the pages, light and dark themes (follow the system by default), a message bar for results and errors. Every control of the first page moved without changing what it does: Setup (folder, Docker and Ollama line, join file import, all choices with hover hints, Replace, Show command, Set up, Start, Stop, Status, live log), Nodes and join files, API keys for people. Start and Stop are also in the header.
- Confirmations (approve a node, delete a key, the double question for options that open something) use an in-app dialog whose default answer is Cancel, instead of `window.confirm`.
- Window 1200 x 820 (was 1000 x 760), at least 900 x 600.

### Added
- Pages for Home (Docker and Ollama check, container status) and Settings (theme); the planned pages are in the sidebar marked "soon".
- `tests/ui-smoke.mjs` (`npm run ui-smoke`): the built view under the app's CSP in headless Chromium with a mocked IPC layer, 10 checks in light and dark, screenshots.

### Removed
- `src/main.ts` (replaced by `src/main.tsx`, `src/App.tsx` and `src/pages/`).

### Dependencies
- react 19.3.1, react-dom 19.3.1, @radix-ui/react-tooltip 1.4.1, lucide-react 1.66.0; dev: tailwindcss 4.3.4, @tailwindcss/vite 4.3.4, @types/react 19.3.0, @types/react-dom 19.3.0. All pinned exactly; `npm audit` 0 vulnerabilities on 2026-11-16.

### Tests
- Cloud: type check, 10 view tests, build, `npm audit` ([run](../HistoryTest/runs/2026-11-16_162202Z_desktop_80a7335/RUN.md)); UI smoke test 20 of 20 ([run](../HistoryTest/runs/2026-11-16_162218Z_desktop_80a7335/RUN.md)). PC: full build, view tests 10/10, audit 0, clippy, cargo test 4/4, release exe ([run](../HistoryTest/runs/2026-11-16_162414Z_desktop_93ba9bd/RUN.md)); real window checked, 7 of 7 ([run](../HistoryTest/runs/2026-11-16_164000Z_desktop_93ba9bd/RUN.md)).

## 2026-11-16 - TandemForge finds gateways and reaches gateways behind NAT (ADR-028 phase 3)

Pheonix's "Continue" of 2026-11-16. The code is in the TandemForge repository; it vendors the Python node from
`9ff43ce` (with `gateway_dial`) and builds `p2preach` from the same commit.

### Tests
- TandemForge suite at `d188007`: 554 passed, 1 skipped ([run](../HistoryTest/runs/2026-11-16_235457Z_tandemforge_d188007/RUN.md)).
- End to end through a real relay, as an ordinary user: 13 of 13 checks ([run](../HistoryTest/runs/2026-11-16_235607Z_tandemforge_d188007/RUN.md)).
  The recorder was given 15 by mistake; a dated note in the run corrects it.

### Documentation
- Design page: phase 3 built, with its limitations. NAT design section 9 corrected: `p2preach dial` is a plain
  forwarder, so the Python node needed `gateway_dial`.

## 2026-11-16 - Python node: `gateway_dial` for gateways behind NAT (ADR-026, ADR-028 phase 3)

For TandemForge phase 3 (Pheonix's "Continue", 2026-11-16), and usable by any Python node outside the volunteer stack.

### Added
- Python node setting `gateway_dial` (NODE-SPEC section 10): a loopback `host:port` that the gateway connection's TCP
  goes to, for `p2preach dial` in front of a gateway reached as `https://<id>.reach.p2p-ai.invalid:PORT`. TLS still
  checks the gateway URL's host name, the CA and the pins end to end. Only `127.0.0.1`, `[::1]` and `localhost`; needs
  an https gateway URL; refused with `discovery: "auto"`.
- Python node discovery entries carry `relays` (the advert's relay URLs, else an empty list)
  ([features/node-discovery.md](features/node-discovery.md)).

### Tests
- Python node suite: 869 passed, 7 skipped, including 15 new `gateway_dial` tests through a real TLS server and a plain
  TCP forwarder ([run](../HistoryTest/runs/2026-11-16_234940Z_node-python_d26ae89/RUN.md)).

## 2026-11-16 - TandemForge can join a gateway as an inference-only node (ADR-028 phase 2)

Continues Pheonix's go of 2026-11-16. The code is in the TandemForge repository: the Python node `p2pnode` is copied
there unchanged (hash-checked, with this repository's LICENSE and NOTICE), with join file import, an own node key,
consent on every start and no runner socket. This repository holds the test evidence and the design page update
([features/tandemforge-interop.md](features/tandemforge-interop.md)).

### Tests
- TandemForge Python suite at `db3d82b`: 535 passed, 1 skipped ([run](../HistoryTest/runs/2026-11-16_231002Z_tandemforge_db3d82b/RUN.md)).
- End to end against a real Go gateway with TLS, a pin and node approval on: 12 of 12 checks ([run](../HistoryTest/runs/2026-11-16_231117Z_tandemforge_db3d82b/RUN.md)).

### Documentation
- Design page: phase 2 built; limitation recorded that gateways never send `owner` or `trusted` origins, so `PRIVATE`
  and `TRUSTED` nodes get no chat work.

## 2026-11-16 - TandemForge can use a P2P-AI gateway as a model provider (ADR-028 phase 1)

Pheonix's go on 2026-11-16 ("merge them and continue on"). The code is in the TandemForge repository (provider `p2pai`);
this repository holds the test evidence and the design page update ([features/tandemforge-interop.md](features/tandemforge-interop.md)).

### Tests
- TandemForge Python suite at `f5b9b8e`: 493 passed, 1 skipped ([run](../HistoryTest/runs/2026-11-16_225523Z_tandemforge_f5b9b8e/RUN.md)).
- End to end against a real Go gateway built from this repository's main, with the test-only mock Ollama: 7 of 7 checks, including egress refusal and a refused wrong key ([run](../HistoryTest/runs/2026-11-16_225631Z_tandemforge_f5b9b8e/RUN.md)).

## 2026-11-16 - Design: TandemForge as a P2P-AI node (phase 0)

Asked by Pheonix on 2026-11-16; Pheonix answered the eight design questions the same day (ADR-028). Design: [features/tandemforge-interop.md](features/tandemforge-interop.md). The TandemForge side is ADR-0006 in that repository.

### Added
- NODE-SPEC section 3: optional `isolation` in the runner's sandbox record (`container`, `host-os`, `policy-only`), and the gateway rules and three switches (all off by default) that will decide which peers get code. No runner or gateway sends or reads it yet.
- ADR-028 and the design page: TandemForge embeds the Python node, shares inference by default, runs code only through a runner chosen by isolation level, connects through `p2preach`.

### Security
- Accepted risk recorded: public-network code on list-only (`policy-only`) TandemForge hosts when both sides opt in ([SECURITY-LOG](SECURITY-LOG.md)).

### Tests
- Link check of the design page, NODE-SPEC, DECISIONS.md and this file: 1683 links, 0 broken ([run](../HistoryTest/runs/2026-11-16_161518Z_docs_6b21756/RUN.md)).

## 2026-11-16 - Setup and join files fill in the relay for a gateway behind NAT (ADR-026)

A volunteer gateway with no forwarded port is now set up with one option, and node operators get everything from the
join file. Guide: [commands/volunteer-setup.md](commands/volunteer-setup.md).

### Added
- `setup.sh --relay URL` (own gateway, with `--serve-nodes`): makes the agent's key in its own volume, adds the relay name to the gateway certificate, adds `deploy/volunteer/compose.reach-gateway.yml` (the `reach-agent` container) and writes `P2P_REACH_RELAY`, `P2P_REACH_KEY_VOLUME` and `P2P_REACH_NAME`. With role `gateway`, `--public-host` becomes optional.
- `setup.sh --gateway-relays LIST` (node for a relay-name gateway URL): writes `P2P_RELAY_REACH_RELAYS`.
- `options.json`: both options (experimental) and the `https_list` pattern; the desktop app shows them.
- Join files: optional `reach_relays`. The app writes them for a gateway behind NAT and turns them into `--gateway-relays`.
- `p2preach keygen` (0.2.1). The reach image gains an empty owner-only `/key`.

### Tests
- Cloud: [run](../HistoryTest/runs/2026-11-16_222413Z_reach_1856a21/RUN.md), 33 passed.
- Windows PC, a real gateway set up with `--relay` and reached through a relay: [run](../HistoryTest/runs/2026-11-16_222402Z_reach_1856a21/RUN.md), pass.

## 2026-11-16 - `p2preach` 0.2.0: reach a gateway behind NAT through a relay (auto-connect phase 1)

Step three of ADR-026. A gateway with no open port holds an outbound tunnel to a relay, and nodes reach it through
that relay with their own TLS end to end. Guide: [commands/p2preach.md](commands/p2preach.md).

### Added
- `p2preach relay`, `serve` (gateway side) and `dial` (node side), in `P2P-AI-Nodes/Go/internal/reach` (relay protocol, relay server, tunnel, dialer, key and CA loaders).
- p2pegress mode gateway: `P2P_EGRESS_REACH_RELAYS` and `P2P_EGRESS_REACH_CA` carry targets named `<gateway id>.reach.p2p-ai.invalid` through relays. The volunteer overlay passes `P2P_RELAY_REACH_RELAYS`.
- `deploy/Dockerfile.egress` target `reach` (the agent on `scratch`, UID 10008). Both images now carry the CA bundle of the pinned build image.
- `deploy/compose.reach-test.yml` (TEST ONLY) and [configuration/compose-reach-test.md](configuration/compose-reach-test.md).

### Changed
- Design: the relay reads a `DIAL` line inside its own TLS instead of the node's SNI (section 4.6 "As built").

### Tests
- Cloud, race detector: [run](../HistoryTest/runs/2026-11-16_164136Z_reach_a211f5d/RUN.md) (all touched packages pass; one unrelated node test race, see notes). govulncheck: [run](../HistoryTest/runs/2026-11-16_164258Z_reach_a211f5d/RUN.md).
- Windows PC containers: [run](../HistoryTest/runs/2026-11-16_164130Z_reach_a211f5d/RUN.md), pass.

### Dependencies
- None (Go standard library).

## 2026-11-16 - Signed adverts can name a gateway behind NAT (auto-connect phase 0b)

Step two of ADR-026. A gateway that has no public address can now say in its signed advert which relays reach it. Guide: [features/nat-traversal-design.md](features/nat-traversal-design.md).

### Added
- The optional `reach` object (`relays`, 1 to 4 https URLs; `rendezvous`, 0 to 4) and relay-name endpoints `<gateway_id>.reach.p2p-ai.invalid`, in the reference library (`decentralized/protocol/src/advert.ts`) with two new shared vectors (`advert_reach`, and 11 refusal cases in `advert_reach_refused`).
- Parsers in the five nodes (Go, Python, TypeScript, Rust, C++), each tested against the shared vectors.
- Go gateway: `GATEWAY_DISCOVERY_REACH_RELAYS` and `GATEWAY_DISCOVERY_REACH_RENDEZVOUS` (config wizard group `discovery`). With relays set, the public URLs may be empty and the advert uses relay-name endpoints. The hub choice skips relayed gateways for now.

### Unchanged
- Adverts without `reach` are byte for byte the same as before, and the original vectors did not change.

### Tests
- Full suites of the reference library, directory, decentralized gateway, five nodes and Go gateway, all pass ([run](../HistoryTest/runs/2026-11-16_162323Z_reach_130cf66/RUN.md)).

## 2026-11-16 - `p2preach` 0.1.0: NAT check and STUN responder (auto-connect phase 0a)

The first step of ADR-026, which Pheonix accepted on 2026-11-16 ("Go with recommendations"). Guide: [commands/p2preach.md](commands/p2preach.md).

### Added
- `P2P-AI-Nodes/Go/internal/reach`: a STUN codec (RFC 8489 Binding, checked against the RFC 5769 test vectors, fuzzed), the NAT check (open, cone, symmetric, unknown or no_udp, from one socket per IP family), and a rate-limited STUN responder.
- `P2P-AI-Nodes/Go/cmd/p2preach`: `natcheck` (public STUN servers only with `--use-public-stun`; JSON for the desktop app) and `stun-serve`.
- Design: phase 2b, a native Python dial side for TandemForge (Pheonix's answer D8 "both" in the TandemForge interop thread).

### Tests
- Cloud: 17 tests and a 60 s fuzz, pass ([run](../HistoryTest/runs/2026-11-16_160124Z_reach_9f4b823/RUN.md)).
- Windows PC, real network: IPv4 cone NAT (hole punching should work) and IPv6 without translation ([run](../HistoryTest/runs/2026-11-16_160252Z_reach_9f4b823/RUN.md)).

### Dependencies
- None (Go standard library).

## 2026-11-16 - Design: auto-connect without port forwarding (STUN, hole punching, relay)

Requested by Pheonix. Design only, nothing built. Pheonix accepted every recommended answer the same day ("Go with recommendations"), so ADR-026 is accepted and phases 0 and 1 come next. Guide: [features/nat-traversal-design.md](features/nat-traversal-design.md).

### Added
- `docs/features/nat-traversal-design.md`: the connectivity ladder (LAN, port-forwarded, opt-in router mapping, STUN hole punching over QUIC, relay), one Go connectivity agent at the edge so gateways and nodes in every language need no code change, rendezvous on directories and hubs, relays as an opt-in role of public gateways, what TandemForge's rooms design contributes, threat model R1 to R12, phases 0 to 8 per language, and seven questions for Pheonix.
- `docs/DECISIONS.md`: ADR-026 (accepted 2026-11-16).

### Changed
- `docs/features/decentralized-network-design.md` section 3.1 ("Why not STUN"): marked superseded by the new design.

### Tests
- Dependency lookup for the proposed `quic-go` v0.65.0 against OSV.dev and the CISA KEV catalog: no advisory affects it ([run](../HistoryTest/runs/2026-11-16_151904Z_reach-design_66e7b44/RUN.md)).

### Dependencies
- None added. `quic-go` is proposed for phase 2 only.

## 2026-11-16 - Plan: what the desktop app shows, and a React + TypeScript redesign

Asked by Pheonix on 2026-11-16. Plan only. Pheonix answered the four decisions the same day (ADR-027; first numbered 026, renumbered because the NAT traversal design took 026 on main): Tailwind 4 + owned Radix components, a new node activity list, mockup then port then new pages, metadata only.
Plan: [restructure/desktop-visibility-and-redesign.md](restructure/desktop-visibility-and-redesign.md).

### Added
- A catalog of what volunteers (14 items) and gateway operators (16 items) should be able to see beyond container logs: jobs, signed commands, MCP toolkit calls, file changes, a git-style project history, sandbox sessions, egress, models, hardware, contribution, audit, security events, network; each tagged with the route that already gives it or the gap.
- Seven gaps outside the app (node activity ring, live file changes, current readings in `/status`, persistent counters, project version history, node refusals upstream, admin event stream).
- The redesign: React 19 + TypeScript, Tailwind 4 and Radix primitives, sidebar pages per role, light and dark themes, phases R0 to R6 starting with a port that changes no behaviour.

### Tests
- Link check of the plan and the restructure goals page, 37 links, 0 broken, after fixing one old anchor ([run](../HistoryTest/runs/2026-11-16_151549Z_docs_86dc692/RUN.md)); again with DECISIONS.md after ADR-027 ([run](../HistoryTest/runs/2026-11-16_154408Z_docs_013145c/RUN.md)).

## 2026-11-16 - Volunteer nodes get the DNS bound; a full network keeps answering "busy" at once

Pheonix's decisions on the two open items of the 2026-11-15 entries below. Guides: [configuration/peer-node-compose.md](configuration/peer-node-compose.md), [configuration/volunteer-compose.md](configuration/volunteer-compose.md), [features/gateway-scheduler.md](features/gateway-scheduler.md).

### Changed
- `deploy/peer-node/compose.yml`: the node sets `dns_opt: ["timeout:1", "attempts:2"]` in the default layout (the Go node behind the gateway relay resolves only `ollama` and `gateway-relay`), so a dead `ollama` container costs about 2 s instead of 4 to 8 s before the node fails jobs over. `compose.direct-gateway.yml` and its three per-OS twins reset it (`dns_opt: !reset []`): there the node resolves the public gateway name itself.
- `deploy/volunteer/compose.yml` and `compose.windows.yml`: the same bound on `p2p-node` and `p2p-node-windows`, which are always the Go node on internal networks.
- Admission: no change on purpose. When every node for a model is only full and nothing failed, the gateway keeps answering `503 no_capacity` with `Retry-After` at once; it does not queue requests (decided 2026-11-16).

### Added
- `scripts/test_node_dns_opt.py`: renders the integration, peer-node and volunteer layouts with `docker compose config` and checks where the bound applies; CI runs it.

### Tests
- `scripts/test_node_dns_opt.py`, 5 tests ([run](../HistoryTest/runs/2026-11-16_064501Z_peer-node_62a9b7e/RUN.md)). The setup.sh tests (`test_peer_node_relay.py`, `test_volunteer_roles.py`) cannot run on the Windows PC, where a plain `bash` starts WSL's; that run is kept as invalid ([run](../HistoryTest/runs/2026-11-16_064114Z_peer-node_3453c84/RUN.md)), and the Linux retest runs them.

- Linux retest in the cloud container on the rebased branch: `test_node_dns_opt.py` 5/5, `test_peer_node_relay.py` 10 pass and 2 skipped (setup.ps1 checks, no Docker daemon there), `test_volunteer_roles.py` 10/10 ([run](../HistoryTest/runs/2026-11-16_070124Z_peer-node_d194c90/RUN.md)).

### Dependencies
- None. `!reset` needs Docker Compose 2.24 or later, which the peer-node stack already needs for `!override` (`compose.host-ollama.os.*.yml`).

## 2026-11-16 - Desktop app: checks this computer for Docker and Ollama

Restructure step 6 (phase 1) to-do. Guide: [features/desktop-app.md](features/desktop-app.md)

### Added
- `p2p-desktop-core`: `host` module (a local Ollama's version over loopback HTTP with a 2 s limit; Docker's engine version from `docker version`).
- Desktop app: a line above the settings says whether Docker is running and whether a local Ollama answers, checked when the window opens and on every Open; a fourteenth command, `check_host`.

### Test evidence
- Windows PC, **pass**: the window read "Docker 29.9.2 is running. Ollama 0.40.16 is on this computer; a node uses it first.", matching `docker version` and Ollama's `/api/version` ([run](../HistoryTest/runs/2026-11-16_144948Z_desktop_e7d43f8/RUN.md)). Cloud: core 28/28, view 10/10, clippy and fmt clean ([run](../HistoryTest/runs/2026-11-16_144953Z_desktop_e7d43f8/RUN.md)).

## 2026-11-16 - Desktop app: Open shows an existing setup's choices

Restructure step 6 (phase 1) to-do. Guide: [features/desktop-app.md](features/desktop-app.md)

### Added
- `p2p-desktop-core`: `current` module. It reads an existing setup's role and seven choices back from its `.env` (node name, gateway id, public host, models, hardware profile, gateway address, pin). Each value must pass the options list's allow-list or it is dropped.
- Desktop app: **Open** on a folder that already has a setup fills the form with those choices and switches to its role, through a thirteenth command, `current_setup`.

### Test evidence
- PC: [2026-11-16_075154Z_desktop_29da40f](../HistoryTest/runs/2026-11-16_075154Z_desktop_29da40f/RUN.md), pass: Open on a gateway test setup switched the form to Gateway with its public host, and Show command gave `setup.sh --role gateway --public-host 127.0.0.1`. Cloud: [2026-11-16_075155Z_desktop_29da40f](../HistoryTest/runs/2026-11-16_075155Z_desktop_29da40f/RUN.md), core 26 of 26, view 9 of 9.

## 2026-11-16 - Desktop app: live setup log

Restructure step 6 (phase 1) to-do. Guide: [features/desktop-app.md](features/desktop-app.md)

### Changed
- **Set up** now shows setup's output line by line while it runs, instead of only when it ends. `run_setup` reads stdout and stderr at the same time, masks each line (`[hidden]` for key-like runs), cuts lines at 4 KB and sends them over a Tauri channel that belongs to that one call; the view keeps the newest 400 lines (`LiveLog`). Setup's stdin is now closed, so a question it should never ask ends it instead of hanging. The log follows the newest line unless you scrolled up to read, and on Windows setup no longer opens a console window of its own.

### Fixed
- **Set up** from the window failed at once on Windows ("the value of argument drive is null"): the folder path from `canonicalize` has the `\\?\` prefix, and PowerShell then gives `setup.ps1` an empty `$PSScriptRoot` drive. The app now passes the plain path (`D:\...`). Found with the live log on the PC; Set up had not been pressed in the window before.

### Test evidence
- PC: [2026-11-16_070951Z_desktop_fdc4338](../HistoryTest/runs/2026-11-16_070951Z_desktop_fdc4338/RUN.md), pass: Set up from the window on Windows, log streamed and followed, exit 0 (it also found the setup.ps1 path bug and the console window, both fixed). Cloud: [2026-11-16_070951Z_desktop_fdc4338-2](../HistoryTest/runs/2026-11-16_070951Z_desktop_fdc4338-2/RUN.md), view 9 of 9, shell's new functions 2 of 2.

## 2026-11-16 - Desktop app, Gateway view: API keys for people

Restructure step 7 (phase 2), third part. Guide: [features/desktop-app.md](features/desktop-app.md)

### Added
- `p2p-desktop-core`: `keys` module. It lists a gateway's API keys with this month's use (`GET /v1/admin/keys` joined with `GET /v1/admin/usage`), makes a **user** key (name, optional monthly token cap, optional lowest node trust level) and deletes one. The new key goes straight from the gateway's answer into a new owner-only file the operator names; if that file cannot be written, the key is deleted again. The root admin key cannot be deleted from the app.
- `issue::write_owner_only`, the shared "new file, owner only, never overwrite" writer, now used for join files and key files.
- Desktop app: an **API keys for people** box in the Gateway and Node-and-gateway views (Make key, Refresh, Delete with a confirmation), backed by three new commands, `keys`, `create_key` and `delete_key` (twelve in all).

### Test evidence
- Cloud: [2026-11-16_062728Z_desktop_a6fbd52](../HistoryTest/runs/2026-11-16_062728Z_desktop_a6fbd52/RUN.md), core 24 of 24 (`tests/gateway_keys.rs`, 3 new) and view 8 of 8. PC: [2026-11-16_062723Z_desktop_91738de](../HistoryTest/runs/2026-11-16_062723Z_desktop_91738de/RUN.md), pass: a key was made, used (200), deleted and refused (401) against a real gateway.

### Fixed
- `P2P-AI-Desktop/core/tests/data/test-ca.pem` (a throwaway TEST ONLY CA certificate) is now committed. `.gitignore`'s `*.pem` had kept it out, so the core's tests did not compile in a fresh checkout; found on the PC.

## 2026-11-16 - Desktop app, Gateway view: approve nodes

Restructure step 7 (phase 2), second part. Guide: [features/desktop-app.md](features/desktop-app.md)

### Added
- `p2p-desktop-core`: `admin` module. It lists the nodes attached to a gateway and approves or revokes one through the gateway's admin API on 127.0.0.1. It uses TLS to the stack's own CA only, with no proxy, no redirects and a 10 s limit. The peer id and trust level are allow-listed, and answers are typed and capped.
- Desktop app: a **Nodes** box in the Gateway and Node-and-gateway views (Refresh, Approve with a confirmation, Revoke, and a trust level), backed by two new commands, `nodes` and `set_approval`.

### Test evidence
- Cloud: [2026-11-16_030212Z_desktop_805747e](../HistoryTest/runs/2026-11-16_030212Z_desktop_805747e/RUN.md). PC: [2026-11-16_025900Z_desktop_805747e](../HistoryTest/runs/2026-11-16_025900Z_desktop_805747e/RUN.md), pass: a real node was listed, approved and revoked in the window.

### Dependencies
- Core: ureq 3.5.2 (default features off) with rustls 0.23.46 and ring 0.17.14. That is 32 more crates in the core and 22 more in the app. OSV.dev, 2026-11-16: none of the core's 59 crates has a known advisory. For the app's 444, only the two accepted GTK 3 advisories remain.

## 2026-11-16 - Desktop app, Gateway view: write join files

Restructure step 7 (phase 2), first part. Guide: [features/desktop-app.md](features/desktop-app.md)

### Added
- `p2p-desktop-core`: `issue` module. It builds a `p2p-join/1` file from a gateway's setup folder: gateway id, `https://<public host>:8090`, public key, the SHA-256 pin of the TLS certificate, the CA certificate, the enrollment token and an expiry of 1 to 720 hours. The file is parsed back with the importer's own rules and written new, owner-only.
- Desktop app: a **Join files for volunteers** box in the Gateway and Node-and-gateway views, and a seventh command, `issue_join`. The page gets the gateway id, URL and expiry, never the token.
- Fixed: sections the view hides (join file import in the Gateway view, the join file box in the Node view) no longer show, because `[hidden]` now wins over `section { display: flex }`.
- `deploy/volunteer/setup.sh`: `.env` now records `P2P_PUBLIC_HOST`, which no container reads; the app uses it for join files.

### Test evidence
- Cloud: [2026-11-16_024533Z_desktop_2a0acf7](../HistoryTest/runs/2026-11-16_024533Z_desktop_2a0acf7/RUN.md), 17 of 17 core tests. PC: [2026-11-16_024900Z_desktop_5a1cb4b](../HistoryTest/runs/2026-11-16_024900Z_desktop_5a1cb4b/RUN.md), partial: a real gateway's join file was written and imported back, and the hidden-section bug was found. [2026-11-16_025700Z_desktop_a5008be](../HistoryTest/runs/2026-11-16_025700Z_desktop_a5008be/RUN.md), pass, after the fix.

### Dependencies
- Core: sha2 0.10.9 and base64 0.23.1. The Tauri shell already locked these versions, so the app has no new crates. OSV.dev, 2026-11-16: none of the core's 27 locked crates has a known advisory.

## 2026-11-15 - Link-delay chaos test; a node that was slow for a while gets work again

Covers the "packet delay and partial loss" gap of [commands/load-test.md](commands/load-test.md). Guide: [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.4.

### Added
- `scripts/load-soak.sh --chaos delay`: node-b's link gets 200 ms ±50 ms of delay and 5 % packet loss for the middle third of the run, set with `tc netem` from a short-lived TEST ONLY sidecar in node-b's network namespace (every capability dropped except NET_ADMIN). `deploy/Dockerfile.netem` is the Ubuntu base the node images already pin, plus `iproute2`; it is built for the run and removed after it.

### Fixed
- Go gateway: the part of a node's start latency above the quickest node's fades with a 10 s half-life while the node gets no new sample. Before, a node that was slow for a while stayed ranked last after it recovered, because it got no work and so no new measurement. The explanation shows `start_s_effective` next to `start_s`.

### Results
node-b's link delayed and lossy from 60 s to 120 s; 4 clients at 1.5 req/s for 180 s.
- First runs, Go and Python nodes ([run](../HistoryTest/runs/2026-11-15_222042Z_load_97e3ba6/RUN.md), [run](../HistoryTest/runs/2026-11-15_222418Z_load_97e3ba6/RUN.md)): 271 of 271 and 268 of 268, 0 errors, p95 unchanged. The two requests node-b took right after the delay began needed 3 to 8 s; then the scheduler moved the work to node-a (89 to 2). After the link recovered, node-b got 1 and 0 of about 90 requests in the last minute.
- With the fading penalty ([run](../HistoryTest/runs/2026-11-15_223242Z_load_967e637/RUN.md), [run](../HistoryTest/runs/2026-11-15_223627Z_load_967e637/RUN.md)): 271 of 271 and 269 of 269, 0 errors; node-b got 21 and 35 of about 88 requests in the last minute, rising over about 30 s.

### Tests
- `TestSchedulerSlowStartFadesWithoutNewSamples`, `TestEffectiveStart`. Go gateway suite [run](../HistoryTest/runs/2026-11-15_223026Z_gateway_967e637/RUN.md).

### Open
- The first requests sent over a link that just became slow still take seconds (TCP retransmissions under loss) before the scheduler has measured it; hedging (asking a second node) is not done.

### Dependencies
- `iproute2` from the pinned Ubuntu 26.04 base, in the test-only netem image only (not in any deployed image).

## 2026-11-15 - An attached node that reports nothing loaded is no longer sent jobs

Closes the "Open" item of the DNS-bound entry below, whose explanation was wrong: the gateway does plan attached nodes by the models they report loaded on every heartbeat. Guide: [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.3.

### Fixed
- Go gateway: `hasModel` read an empty model list as "any model", a convention for HTTP nodes that do not report their models. An attached node whose backend had died reports nothing loaded, so it counted as serving every model: the scheduler kept planning it, and the gateway refused each such job itself ("model not loaded on node") and counted a node fault toward quarantine. An attached node with an empty list now serves nothing. With no other node the request gets `503 no_capacity` (or `model_provisioning` when the catalog allows), not `502`. HTTP nodes are unchanged.

### Results
- The backend-crash chaos run with C++ nodes ([run](../HistoryTest/runs/2026-11-15_213020Z_load_ab99d2e/RUN.md)): 0 errors, failover waits during the outage 1 instead of 45, p95 in the outage windows 14 ms instead of 28 ms ([run](../HistoryTest/runs/2026-11-15_202308Z_load_23c9807/RUN.md)). 2 of 274 requests got a retryable `503 no_capacity` at the crash moment, when node-b was correctly out of the plan and node-a was at its job limit for an instant; before, such requests were rescued by the failover wait after the fault the bug caused.

### Open
- Whether a request should wait briefly for a node that is only full when there was no fault (an admission queue) instead of getting `503` with `Retry-After` at once: a policy decision.

### Tests
- `TestHasModelEmptyListMeansNoneForAnAttachedNode`, `TestAttachedNodeWithNothingLoadedIsNotPlanned`; both fail with the old rule restored ([run](../HistoryTest/runs/2026-11-15_212741Z_gateway_ab99d2e/RUN.md), an intended failure). Go gateway suite [run](../HistoryTest/runs/2026-11-15_212802Z_gateway_ab99d2e/RUN.md).

### Dependencies
- None.

## 2026-11-15 - Network-partition chaos test; a node that loses its network is given up on in about 6 s, not 30 s

Covers the "network loss between gateway and node" gap of [commands/load-test.md](commands/load-test.md). Guide: [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.3.

### Added
- `scripts/load-soak.sh --chaos partition`: node-b is disconnected from the stack's own network at a third of the run and connected again at two thirds (a pulled cable: its open connections get no answer and no reset). Plain `docker network` commands on the throwaway project's network only.
- Go gateway: `GATEWAY_NODE_ACK_TIMEOUT_SEC` (default 5, 1-3600; also in the admin console's config schema).

### Fixed
- Go gateway: a node that asked to be held (instant pickup) and does not heartbeat again within `GATEWAY_NODE_ACK_TIMEOUT_SEC` plus the hold it asked for is taken out of routing until its next heartbeat, and the job waiting for it fails over. Also, a job a heartbeat answer carried to a node that does not acknowledge it within `GATEWAY_NODE_ACK_TIMEOUT_SEC` fails over the same way. Before, both waited the whole heartbeat timeout (30 s by default).
- Go gateway: a race in the failover wait's re-plan (PR 500): a node freed between the two registry reads was in neither list, so the wait ended with a 502. Seen once in the full suite ([run](../HistoryTest/runs/2026-11-15_204830Z_gateway_1188958/RUN.md)); then 120 of 120 under load ([run](../HistoryTest/runs/2026-11-15_205202Z_gateway_e96a2d4/RUN.md)).

### Results
node-b disconnected at 60 s and connected again at 120 s; 4 clients at 1.5 req/s for 180 s.
- First runs, Go and Python nodes: 252 of 252, 0 errors, but the two requests sent to node-b after the disconnect waited 30 s and the dip window served 22 requests instead of 44 ([run](../HistoryTest/runs/2026-11-15_203513Z_load_f8ad853/RUN.md), [run](../HistoryTest/runs/2026-11-15_203846Z_load_f8ad853/RUN.md)).
- With the delivery-based timeout only, no change ([run](../HistoryTest/runs/2026-11-15_205604Z_load_e96a2d4/RUN.md), [run](../HistoryTest/runs/2026-11-15_205946Z_load_e96a2d4/RUN.md)): node-b's held heartbeat had ended just after the disconnect, so the job queued afterwards was never carried to it.
- With the silent-after-answer rule: 270 of 270, 0 errors, those two requests waited 6 s, the dip window served 42 ([run](../HistoryTest/runs/2026-11-15_210745Z_load_a89ef66/RUN.md), [run](../HistoryTest/runs/2026-11-15_211127Z_load_a89ef66/RUN.md)).

### Tests
- `TestJobThatASilentNodeNeverAcknowledgesFailsOver`, `TestJobForANodeThatDidNotComeBackAfterItsHoldFailsOver`, `TestNodeThatComesBackAfterEachHoldStaysRouted`, `TestQueuedCommandIsNotTimedBeforeDelivery`, `TestNodeAckTimeoutConfig`. Go gateway suite [run](../HistoryTest/runs/2026-11-15_210536Z_gateway_a89ef66/RUN.md); the run that caught the missing config schema entry is kept ([run](../HistoryTest/runs/2026-11-15_204558Z_gateway_38a12d5/RUN.md)).

### Not covered
- Packet delay and partial loss (they need `tc netem` and a capability in the stack); a node without instant pickup still counts as gone only after `GATEWAY_HEARTBEAT_TIMEOUT_SEC`.

### Dependencies
- None.

## 2026-11-15 - A dead backend costs the integration stack's nodes about 2 s, not 4 to 8 s

Closes the TypeScript node's open finding of the entries below. Guide: [configuration/deploy-compose.md](configuration/deploy-compose.md) (`node`), [commands/load-test.md](commands/load-test.md) (Results).

### Found
- A diagnostic run with temporary timing logs in the TypeScript node ([run](../HistoryTest/runs/2026-11-15_200014Z_load_202df90/RUN.md)) showed the cause of its 7.3 s: the first lookup of the stopped backend's name took 7.95 s to fail, inside the heartbeat cycle, so the jobs just sent to the node waited with it.
- Measured on Docker Desktop ([run](../HistoryTest/runs/2026-11-15_200609Z_node-typescript_202df90/RUN.md)): a lookup of a stopped container's name fails after about 4 s or about 8 s, varying per query, with glibc and Node.js alike (Node's c-ares resolver: 9 s). Every node language can hit the 8 s; the TypeScript runs kept hitting it. With the resolver options `timeout:1 attempts:2` it fails in a steady 2.0 s with glibc and 3.0 s with Node.js ([run](../HistoryTest/runs/2026-11-15_200817Z_node-typescript_202df90/RUN.md)).

### Changed
- `deploy/compose.yml`: the node service sets `dns_opt: ["timeout:1", "attempts:2"]`; the load, chaos and multi-node stacks inherit it. Every name a node resolves there is a compose service. The production peer-node stack is unchanged, because there the node may resolve a public gateway name (open decision, [configuration/peer-node-compose.md](configuration/peer-node-compose.md)).
- Go gateway: the failover wait re-plans after 5 ms first and doubles the pause up to 50 ms (it was a flat 50 ms). The access log showed that every waiting request waited exactly 50 ms, although the full node freed its slot after one short job.

### Results
Backend of node-b killed at 60 s and back at 120 s, 4 clients at 1.5 req/s for 180 s.
- TypeScript: 272 of 272, worst request 1.4 s (was 7.3 s) ([run](../HistoryTest/runs/2026-11-15_201130Z_load_4fc3c25/RUN.md)).
- C++: 272 of 272, worst 2.4 s (was 3.4 s) ([run](../HistoryTest/runs/2026-11-15_201455Z_load_4fc3c25/RUN.md)); with the shorter first pause the p95 during the outage is 28 ms instead of 63 ms ([run](../HistoryTest/runs/2026-11-15_202308Z_load_23c9807/RUN.md)).

### Open
- During the outage the gateway still tries node-b first for some requests. It plans attached nodes by the models they reported at attach, while dispatch checks the models they report loaded now, so it refuses the job itself ("model not loaded on node") and counts a fault. Planning by the loaded list touches auto-provisioning, so it is left for a separate change.

### Tests
- `TestFailoverWaitFindsAShortlyFullNodeQuickly`; Go gateway suite ([run](../HistoryTest/runs/2026-11-15_202112Z_gateway_23c9807/RUN.md)).

### Dependencies
- None.

## 2026-11-15 - A node fault no longer answers 502 when the other nodes are only full

Fixes the second open finding of the entry below. Guide: [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.3.

### Fixed
- Go gateway: after a node fault, a chat request (streaming or not) re-plans every 50 ms, for at most 2 s, while some node that would serve it is only at a capacity limit (`GATEWAY_NODE_MAX_INFLIGHT`, or the node's own job or rate limit), and goes to the first node it has not tried that takes it. If none does in time, the answer is `503 no_capacity` with `Retry-After: 1` instead of `502 upstream_error`. A request with no such node gets the old answer at once.

### Added
- Access log: `failover_wait` (`node_found` or `gave_up`) and `failover_wait_ms` on a request that waited ([features/gateway-structured-logs.md](features/gateway-structured-logs.md)).

### Results
- The backend-crash chaos runs again: C++ 272 of 272 ([run](../HistoryTest/runs/2026-11-15_194241Z_load_e991c2c/RUN.md)) and TypeScript 268 of 268 ([run](../HistoryTest/runs/2026-11-15_194624Z_load_e991c2c/RUN.md)), 0 errors; before, 1 and 2 requests were answered 502. The TypeScript node's 7.3 s worst request is unchanged (the other open finding).

### Tests
- `TestFailoverWaitsForAFullNodeAfterAFault`, `TestFailoverWaitEndsWithARetryable503`, `TestFailoverDoesNotWaitWithoutAFullNode` (streaming and not; the access log fields too) and `TestRegistrySaturated`. Go gateway suite: [run](../HistoryTest/runs/2026-11-15_195134Z_gateway_f416dd3/RUN.md).

### Not changed
- Agent runs, embeddings and the tiered pre-stage keep the old failover (no wait).

### Dependencies
- None.

## 2026-11-15 - The backend-crash fix reaches the TypeScript, Rust and C++ nodes

Closes the "Not done" item of the entry below. Guide: [commands/load-test.md](commands/load-test.md), Results.

### Fixed
- TypeScript, Rust and C++ nodes: the circuit breaker on the provider-Ollama connection that the Go and Python nodes got earlier today. The first backend request that gets no answer at all opens it; every backend call then fails at once with "backend unreachable", the heartbeat reports no loaded model, `run_inference` is refused with `unavailable`, and a probe (`GET /api/version` every second, through its own client with the same address policy) closes it. HTTP error statuses and requests the node stopped itself do not trip it.
- Go, TypeScript, Rust and C++ nodes: a lookup whose every address the NODE-SPEC 10.1 policy refused no longer opens the breaker, so the caller sees the policy error instead of "backend unreachable" (the Python node already worked this way).
- TypeScript node: when the breaker opens, requests still resolving the backend name or connecting fail at once too (Node.js resolves names on 4 threads, so such requests could queue behind each other's slow lookups). A request that has connected is left alone.
- C++ tests: `self_training_stops_reading_a_backend_that_ignores_the_token_cap` failed on the PC ([run](../HistoryTest/runs/2026-11-15_184034Z_node-cpp_5e1e4cb/RUN.md)). Its mock slept 1 ms per streamed line, and on Windows a 1 ms sleep lasted a 15.5 ms timer tick, so the 640 lines the node reads took 9.9 s, the test's whole wait. The mock now pauses every 32 lines.

### Results
Backend of node-b killed at 60 s and back at 120 s; 4 clients at 1.5 req/s for 180 s; test-only mock backend.
- Rust: 272 of 272, 0 errors, worst request 3.4 s ([run](../HistoryTest/runs/2026-11-15_185513Z_load_15458df/RUN.md)).
- C++: 271 of 272, worst 3.4 s; 1 request answered 502 ([run](../HistoryTest/runs/2026-11-15_185913Z_load_15458df/RUN.md)).
- Python (the first chaos run of its breaker): 271 of 272, worst 3.4 s; 1 request answered 502 ([run](../HistoryTest/runs/2026-11-15_190910Z_load_183eb73/RUN.md)).
- TypeScript: 268 of 268, worst 7.3 s ([run](../HistoryTest/runs/2026-11-15_185143Z_load_15458df/RUN.md)); rerun 266 of 268, 2 answered 502 after 7.3 s ([run](../HistoryTest/runs/2026-11-15_190542Z_load_183eb73/RUN.md)).
- Go (earlier today): 270 of 270, worst 4.4 s. Before the breaker the worst request was 30 s.

### Open
- TypeScript node: right after its backend dies, node-b stops answering for about 9 s, so two requests waited 7.3 s until the gateway gave up on it. Run natively, the node refuses a job 3 ms after its breaker opens, so the stall is somewhere else, and the node logs nothing there. Cause not found yet.
- Gateway: when the only other node is at its own job limit, a node fault is answered 502 (`upstream_error`) instead of a retryable 503 or a wait for room. All three 502s above had `node_attempts=1`.

### Tests
- TypeScript: `test/backend_breaker.test.ts` (8). Rust: `tests/breaker.rs` (4) and `run_inference_is_unavailable_while_the_backend_is_down`. C++: `backend_breaker_fails_fast_and_recovers`, `backend_breaker_ignores_http_errors`, `backend_breaker_ignores_policy_refusals`, `run_inference_is_unavailable_while_the_backend_is_down`. Go: `TestBackendBreakerIgnoresPolicyRefusals`.
- Suites on the PC: Go node ([run](../HistoryTest/runs/2026-11-15_184847Z_node-go_15458df/RUN.md)), TypeScript 308 passed and 17 skipped ([run](../HistoryTest/runs/2026-11-15_190515Z_node-typescript_183eb73/RUN.md)), Rust 169 passed ([run](../HistoryTest/runs/2026-11-15_184947Z_node-rust_15458df/RUN.md)), C++ 137 of 137 ([run](../HistoryTest/runs/2026-11-15_185020Z_node-cpp_15458df/RUN.md)).

### Dependencies
- None.

## 2026-11-15 - Desktop app: first use of the window on the PC

Pheonix asked for the window to be opened once before PR 497 merges. Guide: [features/desktop-app.md](features/desktop-app.md)

### Fixed
- The release `p2p-desktop.exe` showed "can't reach this page": it was built with plain `cargo build --release`, which leaves Tauri in dev mode, so the window loaded `127.0.0.1:5173`. New `npm run release` (`tauri build --no-bundle`) embeds the view, and the shell now refuses to compile a release build in dev mode (`compile_error!`).
- Node view: the gateway id now sits under "Join someone else's gateway" instead of a "Your own gateway" group a node-only computer does not have.
- Status says "Nothing of this setup is running yet." instead of only an exit code when nothing exists.

### Test evidence
- [2026-11-15_212700Z_desktop_200686a](../HistoryTest/runs/2026-11-15_212700Z_desktop_200686a/RUN.md) **fail** (the dev-server window), [2026-11-15_212900Z_desktop_1180e96](../HistoryTest/runs/2026-11-15_212900Z_desktop_1180e96/RUN.md) partial (window works, two small findings), [2026-11-15_213500Z_desktop_5f06881](../HistoryTest/runs/2026-11-15_213500Z_desktop_5f06881/RUN.md) **pass**.

## 2026-11-15 - A crashed model backend no longer stalls jobs for 10-30 s (Go and Python nodes)

Found by the chaos runs of 2026-11-14 (an open finding until now). Guide: [commands/load-test.md](commands/load-test.md), Results.

### Fixed
- Go and Python nodes: a circuit breaker on the provider-Ollama connection. When the backend container dies, its Compose name stops resolving, and on Docker Desktop each lookup then takes about 4 s before it fails ([measured](../HistoryTest/runs/2026-11-15_175800Z_load_8c66a44/RUN.md)); a node made several backend calls per job, so jobs waited 10 to 30 s before the gateway failed over. Now the first failed connect opens the breaker: every backend call fails at once, the heartbeat reports no loaded model, `run_inference` is refused with `unavailable`, and a probe (`GET /api/version` every second) closes it when the backend answers again. HTTP error statuses do not trip it.
- The same chaos run with Go nodes: worst request 4.4 s instead of 30 s, 270 of 270 answered, 0 errors ([run](../HistoryTest/runs/2026-11-15_180114Z_load_0ffd56b/RUN.md)). The remaining 4.4 s is the one lookup that opens the breaker.

### Not done
- The TypeScript, Rust and C++ nodes do not have the breaker yet; they still pay the lookup on every backend call after a crash.

### Tests
- Go: `TestBackendBreakerFailsFastAndRecovers`, `TestBackendBreakerIgnoresHTTPErrors`. Python: `tests/test_backend_breaker.py` (3).

### Dependencies
- None.

## 2026-11-15 - Nodes report their job limits; the gateway respects them

Requested by Pheonix on 2026-11-15 (load balancing for heavy traffic, step 3 of the plan). Guide: [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.3; NODE-SPEC section 2 (`limits`) and 7.

### Added
- All five nodes: capabilities carry `limits` `{max_concurrent_jobs, rate_limit_per_min}`.
- Go gateway: a node at its own concurrency limit, or whose mirrored token bucket is empty, is skipped and shown in the scheduler explanation; a busy refusal empties the mirror.

### Tests
- Go gateway: `TestJobLimitsOf`, `TestSchedulerRespectsTheNodesJobLimit`, `TestSchedulerRespectsTheNodesRateLimit`, `TestSchedulerBusyEmptiesTheRateMirror`, `TestSchedulerWithoutReportedLimits`, `TestNodeAttachReadsTheNodesJobLimits`. One capabilities test per node language.

### Dependencies
- None.

## 2026-11-15 - Desktop app core

### Added
- `P2P-AI-Desktop/core`: the desktop app's Rust core (restructure step 6, phase 1). It reads `deploy/volunteer/options.json`, checks every choice against the list's allow-lists, `requires` rules, roles and second confirmations, and builds `setup.sh`'s argument list, never a shell string. The token is passed only as `--token-file PATH`, and values starting with `-` are refused ([features/desktop-app-core.md](features/desktop-app-core.md)).
- Join file import (`p2p-join/1`): exact fields with fixed shapes, `https://` only, expiry, one CA certificate and never a key. The token goes into a new owner-only file, and the fields become `node`-role setup choices.
- `P2P-AI-Desktop/app`: the Node view (phase 1). A Tauri window with a Node / Node and gateway / Gateway switch draws one control per options-list entry with its hover hint, imports a join file, previews and runs setup, and starts, stops and checks the `p2p-volunteer` containers. No Tauri plugins; strict CSP ([features/desktop-app.md](features/desktop-app.md)).
- CI: `cargo audit` also covers `P2P-AI-Desktop/core` and, with two accepted advisories ignored, the Tauri shell; a new `desktop` job type-checks, tests, builds and audits the view and lints and tests the shell; the generic Rust loop skips the shell (it needs webkit2gtk).

### Test evidence
- Cloud: [2026-11-15_173456Z_desktop_da77963](../HistoryTest/runs/2026-11-15_173456Z_desktop_da77963/RUN.md) (fmt, clippy with warnings as errors, 9 of 9 tests); with the join file: [2026-11-15_173719Z_desktop_23a43d9](../HistoryTest/runs/2026-11-15_173719Z_desktop_23a43d9/RUN.md) (13 of 13); Node view: [2026-11-15_174208Z_desktop_852d893](../HistoryTest/runs/2026-11-15_174208Z_desktop_852d893/RUN.md) (partial: view checks pass, the Tauri shell is not compiled in the cloud). Windows PC build: [2026-11-15_175837Z_desktop_200686a](../HistoryTest/runs/2026-11-15_175837Z_desktop_200686a/RUN.md) (pass: clippy clean, 2 shell tests, release exe, core 13 of 13; the first two tries are archived as fail and partial).

## 2026-11-15 - Hardware profile: fixes from the first run on a real Ollama

### Fixed
- `setup.sh --apply-ollama-settings` on Windows: the restarted Ollama inherited setup's own environment, so it ran without the new values and also without machine-wide ones such as `OLLAMA_NUM_PARALLEL=6` (it fell back to 1). The restart now clears the `OLLAMA_*` names in its own process and reads them again from the machine and then the user settings before it starts the tray app.
- Go node: with the profile's embedding model in `allowed_models`, the node never loaded or advertised it, and the gateway's embeddings answered 503 `no_capacity`. `auto_load` now loads every allowed, installed model up to `min(max_loaded_models, 2)` (only one when no list is set), and `Load`/`Unload` use `/api/embed` when `/api/generate` answers 400, as Ollama does for embedding-only models ([NODE-SPEC section 10](../P2P-AI-Nodes/spec/NODE-SPEC.md)).
- `setup.sh`: the warning for an Ollama listening on all addresses used `ss`, which Windows and macOS lack, so it never showed there. It now reads `netstat` on those systems.
- The restart message no longer says "new settings" after a restore.
- `setup.sh` writes every model name with its tag (`embeddinggemma` becomes `embeddinggemma:latest`): the node and the gateway compare names exactly, so the untagged embedding model was never matched to the loaded one (PC run rs4).

### Added
- The `unified-64` and `unified-128` profiles set `GATEWAY_CONTEXT_POOL_SIZE=large` (code search for 100 to 500 MB repositories, Pheonix 2026-11-15; read by the gateway from PR #496); the others set `standard`.

### Test evidence
- PC: [rs3, fail](../HistoryTest/runs/2026-11-15_152535Z_volunteer_64c3e02/RUN.md) (the three findings), [rs4, partial](../HistoryTest/runs/2026-11-15_153703Z_volunteer_7cb7e3c/RUN.md) (restart and warning fixed; untagged embedding name), [rs5, pass](../HistoryTest/runs/2026-11-15_154150Z_volunteer_ec2609c/RUN.md) (apply with the owner's machine settings kept, embeddings 200 with 2 vectors of 768 dims, restore exactly as before).
- Cloud: [2026-11-15_154419Z_volunteer_ec2609c](../HistoryTest/runs/2026-11-15_154419Z_volunteer_ec2609c/RUN.md) (volunteer tests, guard tests, Go vet and tests).

## 2026-11-15 - Volunteer setup: hardware profile

### Added
- `deploy/volunteer/setup.sh --hardware auto|cpu|gpu-small|gpu-large|unified-64|unified-128`. One choice that sets the coding model (unless `--models` is given), context per task, tasks at once, flash attention, KV cache type and, with the own gateway, an embedding model plus the context pool. `auto` picks from the GPU memory the chosen Ollama can use (NVIDIA, AMD on Linux and Windows) or from total memory on Apple Silicon. The `unified-*` profiles are experimental. The spec came from the GPU optimization thread, the choices from Pheonix ([commands/volunteer-setup.md](commands/volunteer-setup.md#hardware-profiles)).
- `setup.sh --apply-ollama-settings` ("Apply these settings to my Ollama"): sets `OLLAMA_NUM_PARALLEL`, `OLLAMA_FLASH_ATTENTION` and `OLLAMA_KV_CACHE_TYPE` on the volunteer's own Ollama (Windows, macOS) and restarts it only when no model is loaded. The old values are saved in `host-ollama-settings.saved`, and a later run without the option puts them back. On Linux, setup prints the systemd drop-in instead.
- `ollama-guard`: `GUARD_NUM_CTX` (`P2P_HOST_OLLAMA_NUM_CTX`) writes the profile's context into every chat and generate call to the host Ollama and caps `num_ctx` there ([features/host-ollama.md](features/host-ollama.md)).
- `deploy/volunteer/compose.yml`: the bundled Ollama takes `P2P_OLLAMA_CONTEXT_LENGTH`, `P2P_OLLAMA_NUM_PARALLEL`, `P2P_OLLAMA_FLASH_ATTENTION` and `P2P_OLLAMA_KV_CACHE_TYPE`; the guard takes `GUARD_NUM_CTX`; the gateway takes `GATEWAY_CONTEXT_POOL` and `P2P_EMBED_MODEL` ([configuration/volunteer-compose.md](configuration/volunteer-compose.md)).
- `options.json` entries `hardware` and `apply-ollama-settings` (28 entries); `scripts/test_volunteer_hardware.py` (10 tests), in CI.

### Changed
- The default served model is now the profile's model (`qwen2.5-coder:7b` on every non-unified profile) instead of `llama3.2:1b`. `--models llama3.2:1b` keeps the old behaviour. Pheonix confirmed this default on 2026-11-15.

### Test evidence
- Cloud: [2026-11-15_151200Z_volunteer_64c3e02](../HistoryTest/runs/2026-11-15_151200Z_volunteer_64c3e02/RUN.md) (hardware tests 10 of 10, guard 10 of 10, options check, Compose hardening 98 of 98, earlier volunteer tests).
- PC: [2026-11-15_151252Z_volunteer_64c3e02](../HistoryTest/runs/2026-11-15_151252Z_volunteer_64c3e02/RUN.md) (auto picked gpu-large from 20 GB; a gpu-small start made the host Ollama load qwen2.5-coder:7b with 16384 context; chat 4 of 4). `--apply-ollama-settings` and the embedding model are not yet tried on a real machine.

## 2026-11-15 - setup.ps1 keeps running when its output is redirected

### Fixed
- `deploy/volunteer/setup.ps1`: under Windows PowerShell 5.1 with output redirected (as the desktop app will run it), the first line setup wrote to stderr stopped the launcher with `NativeCommandError` while bash kept running. The launcher now runs bash with `ErrorActionPreference` `Continue` and returns `setup.sh`'s exit code. New test `test_stderr_redirected_keeps_setup_exit_code` (6 tests now).

### Test evidence
- PC: [2026-11-15_142205Z_volunteer_12eb676](../HistoryTest/runs/2026-11-15_142205Z_volunteer_12eb676/RUN.md) (**fail**, found it) and [2026-11-15_142320Z_volunteer_2a90958](../HistoryTest/runs/2026-11-15_142320Z_volunteer_2a90958/RUN.md) (tests 6 of 6 in PowerShell 5.1 and 7.7; a real start through `setup.ps1`, the `--ssl-no-revoke` hint confirmed, chat 4 of 4).

## 2026-11-15 - Volunteer setup from PowerShell

### Added
- `deploy/volunteer/setup.ps1`: a Windows launcher that finds Git for Windows' `bash.exe` (fixed install folders only, never the WSL launcher; `P2P_BASH` to choose one) and runs `setup.sh` with the same options, so there is one implementation and one options list. It refuses `--token`, `--enroll-token`, `--token=` and `--token-stdin` before starting bash, naming only the option ([commands/volunteer-setup-ps1.md](commands/volunteer-setup-ps1.md)). The restructure plan's step 2 changed from a full PowerShell copy to this launcher.
- `scripts/test_volunteer_setup_ps1.py` (Windows only; 6 tests after the stderr fix below), in CI on `windows-latest`.

### Test evidence
- PC: [2026-11-15_075800Z_volunteer_79cd927](../HistoryTest/runs/2026-11-15_075800Z_volunteer_79cd927/RUN.md) (**fail**, found the `--token=VALUE` echo, fixed before commit) and [2026-11-15_075900Z_volunteer_79cd927](../HistoryTest/runs/2026-11-15_075900Z_volunteer_79cd927/RUN.md) (5 of 5, PowerShell 5.1 and 7.7).

## 2026-11-15 - Volunteer setup tried on a real PC: host Ollama and the gateway role

### Changed
- `deploy/volunteer/setup.sh` prints `curl --ssl-no-revoke --cacert ...` in its "Make an API key" hint when it runs in Git Bash on Windows: Schannel cannot look up revocation for the stack's local CA and refused the call (curl exit 60). The chain and host name are still verified.
- [commands/volunteer-setup.md](commands/volunteer-setup.md): new "Troubleshooting on Windows (Git Bash)" section (the curl error, two copies on one machine need their own `COMPOSE_PROJECT_NAME`, the WSL `bash`, `down` against `down -v`). Restructure pages and [features/volunteer-all-in-one.md](features/volunteer-all-in-one.md) record the PC results.

### Test evidence
- PC: [2026-11-15_073312Z_volunteer_3069a4a](../HistoryTest/runs/2026-11-15_073312Z_volunteer_3069a4a/RUN.md) (default setup picked the host Ollama 0.40.16, no bundled Ollama container, probes isolated, chat 4 of 4) and [2026-11-15_073640Z_volunteer_3069a4a](../HistoryTest/runs/2026-11-15_073640Z_volunteer_3069a4a/RUN.md) (gateway-only stack, node-only copy joining over the LAN, unrouted until approved, then chat 4 of 4).

## 2026-11-15 - Volunteer setup roles: both, node, gateway

### Added
- `deploy/volunteer/setup.sh --role both|node|gateway` (restructure step 2). `both` (default) and `node` (default with `--gateway-url`) are what setup did before. `gateway` runs a gateway only, for other machines' nodes: it needs `--public-host`, publishes the node port 8090 with approval on and an approvals file, runs no node, Ollama or environments, refuses node-only options, sends `--dev-tools` runs to the joined nodes, and after start copies the gateway's public key to `gateway/` and prints what node operators need, without the token ([commands/volunteer-setup.md](commands/volunteer-setup.md)).
- `P2P_NODE_SCALE` in `deploy/volunteer/compose.yml` (`scale` of `p2p-node`, default 1; `0` for the gateway role). A count rather than a profile, so a `.env` from an older setup still starts its node.
- `role` entry in `deploy/volunteer/options.json` (the app's Node and Gateway switch); option `roles` now use `both`, `node`, `gateway`. `scripts/test_volunteer_roles.py` (10 tests), in CI.

### Test evidence
- Cloud: [2026-11-15_072445Z_volunteer_fc67f4e](../HistoryTest/runs/2026-11-15_072445Z_volunteer_fc67f4e/RUN.md) (roles, 10 of 10), [2026-11-15_072446Z_volunteer_fc67f4e](../HistoryTest/runs/2026-11-15_072446Z_volunteer_fc67f4e/RUN.md) (earlier volunteer checks rerun, 27 of 27), [2026-11-15_072447Z_volunteer_fc67f4e](../HistoryTest/runs/2026-11-15_072447Z_volunteer_fc67f4e/RUN.md) (Compose hardening, 84 of 84). Started for real on the PC the same day (see the entry above).

## 2026-11-15 - Volunteer options list for the desktop app

### Added
- `deploy/volunteer/options.json`: every user-facing `deploy/volunteer/setup.sh` choice (25) with a label, a plain-words hover hint, its group, default, allowed values, whether it is experimental, and what it opens. The desktop app will draw its controls from it; setup flags it never offers are listed with the reason ([files/volunteer-options.md](files/volunteer-options.md)).
- `scripts/volunteer_options.py check` (the list must match `setup.sh`'s flags, choices, ranges and patterns, and the Compose profiles) and `render`, which generates [run-without-the-app.md](run-without-the-app.md), the one reference page for running setup without the app ([commands/volunteer-options.md](commands/volunteer-options.md)). Both run in CI, with `scripts/test_volunteer_options.py` (13 tests).

### Test evidence
- Cloud: [2026-11-15_064636Z_volunteer_9d49247](../HistoryTest/runs/2026-11-15_064636Z_volunteer_9d49247/RUN.md) (13 of 13, check and render pass), [2026-11-15_064636Z_volunteer_9d49247-2](../HistoryTest/runs/2026-11-15_064636Z_volunteer_9d49247-2/RUN.md) (Ollama pick 14 of 14 rerun), [2026-11-15_064637Z_docs_9d49247](../HistoryTest/runs/2026-11-15_064637Z_docs_9d49247/RUN.md) (docs checks).

## 2026-11-15 - Volunteer setup uses the host's Ollama first; options list planned for the desktop app

### Changed
- `deploy/volunteer/setup.sh`: new `--ollama auto|host|bundled` (default `auto`). `auto` now uses the Ollama already on this host, through `ollama-guard`, whenever it answers where containers can reach it, with any GPU: `127.0.0.1:11434` on Docker Desktop, the Docker bridge address on a native Linux engine. The bundled Ollama starts only when there is none. Before, the host Ollama was used only when no GPU could be passed into Docker. `--host-ollama` stays as an alias of `--ollama host` for one release. The NVIDIA GPU claim is filled from `nvidia-smi` on both paths ([commands/volunteer-setup.md](commands/volunteer-setup.md), restructure step 1).
- Setup warns, without stopping, when the host Ollama is older than 0.40, lacks a chosen model (it prints the `ollama pull` to run on the host), or listens on all addresses. On Linux an Ollama on `127.0.0.1` only is not used, and setup prints the bridge address to bind instead, never `0.0.0.0`.
- Restructure plan: section 7 of [restructure/README.md](restructure/README.md) makes the desktop app the front door. One options list (`deploy/volunteer/options.json`, planned) with hover hints and an experimental heading drives both the app and `setup.sh`, and one generated reference page replaces the many "how to run it" Compose instructions.

### Added
- `scripts/test_volunteer_ollama_pick.py` (14 tests, stub docker, curl, nvidia-smi and ss; no daemon), run in the CI scripts job.

### Test evidence
- Cloud: [2026-11-15_064108Z_volunteer_3d0526c](../HistoryTest/runs/2026-11-15_064108Z_volunteer_3d0526c/RUN.md) (14 of 14), [2026-11-15_064110Z_volunteer_3d0526c](../HistoryTest/runs/2026-11-15_064110Z_volunteer_3d0526c/RUN.md) (regex bounds). Not yet run with a real host Ollama on Linux or the PC.

## 2026-11-15 - Restructure plan: one volunteer Docker setup and one desktop app

### Added
- `docs/restructure/README.md`: the restructure goals and steps, built from the all-in-one volunteer design: one release Docker setup (`deploy/volunteer`) that uses the host's Ollama first, and one desktop app. It says plainly that the Go node's lead in the load and chaos runs comes mostly from instant pickup, which only the Go node has.
- `docs/restructure/docker-consolidation.md` and `docs/restructure/desktop-app.md`: the two plans.
- ADR-025 in `docs/DECISIONS.md`: Pheonix's four answers of 2026-11-15 (one universal app with a header switch; all five node languages with Go the default; keys, join files and TLS certificates in the app; Docker control limited to our own containers).
- A "Next goal" section in the root README.

### Changed
- `docs/gui-roadmap.md` points to the new desktop app plan.

### Test evidence
- Cloud: [2026-11-15_061128Z_docs_1c2a877](../HistoryTest/runs/2026-11-15_061128Z_docs_1c2a877/RUN.md) (DOCUMENTATION.md up to date, API docs check 380 routes 0 missing, 0 broken links in the changed pages).

## 2026-11-15 - GPU speed-ups measured; embedding model wiring for Autopilot (off by default)

### Added
- `GATEWAY_CONTEXT_POOL_SIZE` (`standard` by default, or `large`): fixed size presets for the context pool. `standard` keeps every earlier limit; `large` fits 100 to 500 MB codebases (512 MiB of text, 120,000 chunks and vectors, 3 h builds, 50,000 files per project) and is meant only for the unified-memory hardware profiles (owner decision 2026-11-15). Passed through `deploy/compose.yml` ([features/context-pool.md](features/context-pool.md#size-presets), [configuration/gateway-compose.md](configuration/gateway-compose.md)).
- `P2P_EMBED_MODEL` in `deploy/compose.yml` (empty by default): an embedding model the node also serves, passed to the gateway as `GATEWAY_CONTEXT_POOL_EMBED_MODEL` for hybrid keyword plus meaning search ([features/embedding-retrieval.md](features/embedding-retrieval.md), [configuration/deploy-compose.md](configuration/deploy-compose.md)).
- `SMOKE_POOL_BUILD` and `SMOKE_EMBED_MODEL` in `deploy/smoke_autopilot.py`: build the project's context pool before the mission so Autopilot work runs start with its top hits; run lines now count `context.injected` ([commands/smoke-autopilot.md](commands/smoke-autopilot.md)).
- `scripts/check_embed_wiring.sh`: cloud check of that wiring.
- [features/gpu-speedups.md](features/gpu-speedups.md): GPU settings bench, the GPU quick eval round, the MoE experiment and draft hardware profiles.

### Test evidence
- Windows PC, RX 7900 XT, same model: [2026-11-15_080219Z_perf_d2491a3](../HistoryTest/runs/2026-11-15_080219Z_perf_d2491a3/RUN.md) (settings bench: 106 tok/s at 3.7K tokens, q8_0 -4%), [2026-11-15_081050Z_autopilot_d2491a3](../HistoryTest/runs/2026-11-15_081050Z_autopilot_d2491a3/RUN.md) (quick round on the GPU: 4 of 6 passed, 6 task runs in 4.7 min against 25.2 min on CPU), [2026-11-15_082232Z_perf_d2491a3](../HistoryTest/runs/2026-11-15_082232Z_perf_d2491a3/RUN.md) (MoE qwen3-coder:30b, labeled experiment, partial).
- Windows PC, embedding retrieval: [2026-11-15_140747Z_perf_d2491a3](../HistoryTest/runs/2026-11-15_140747Z_perf_d2491a3/RUN.md) (right file in the top 5 for 18 to 19 of 20 questions; embeddinggemma indexes 4.8 MB/min beside the coding model).
- Cloud: [2026-11-15_153709Z_gateway_63a20e5](../HistoryTest/runs/2026-11-15_153709Z_gateway_63a20e5/RUN.md) (size presets: go vet, full Go suite, race on the new tests, compose pass-through, hardening 90 of 90; pass).
- Cloud: [2026-11-15_083046Z_deploy_0288398](../HistoryTest/runs/2026-11-15_083046Z_deploy_0288398/RUN.md) (compose interpolation with and without the embedding model, compose hardening 90 of 90).

## 2026-11-15 - Autopilot: `GATEWAY_AUTOPILOT_PROTECT_TESTS` (experimental, off)

### Added
- `GATEWAY_AUTOPILOT_PROTECT_TESTS` (default false): Autopilot work runs may not write test files (`test_*.py`, `*_test.go`, `*.test.js` and the like). Such a write is refused at once with `test_file_protected` instead of costing a cycle. In the final speed-up batch, one inventory sample spent a whole cycle editing `test_shop.py`. Passed through `deploy/compose.yml` ([configuration/gateway-compose.md](configuration/gateway-compose.md), [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md)).

### Test evidence
- Cloud: [2026-11-15_073237Z_autopilot_b864104](../HistoryTest/runs/2026-11-15_073237Z_autopilot_b864104/RUN.md) (vet, TestAgentRunProtectTests and the other new tests, full gateway package with the race detector, compose hardening check).

## 2026-11-15 - Instant pickup in every node language; the scheduler ranks nodes by how soon they start

Requested by Pheonix on 2026-11-15 (route traffic by what the chaos and load runs showed about node languages). Guides: NODE-SPEC section 4 "Instant pickup", [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.4.

### Added
- Python, TypeScript, Rust and C++ nodes: instant pickup. `run` sends `wait_ms` (the heartbeat interval, at most 10 s) with each heartbeat; a gateway that supports it hands a queued job over at once. Housekeeping runs at most once per interval; a held heartbeat ends at once when shutdown begins; a gateway that claims a hold but answers early with nothing cannot make the node spin. Before, these nodes picked a job up only at their next heartbeat (about 1 s in the test stacks, 5 s by default), while the Go node took about 10 ms.
- Go gateway scheduler: a `latency` score component (weight 20): the node's measured start latency relative to the quickest online node. The explanation shows it and `start_s`.

### Measured on the PC (Docker Desktop, two nodes per run against the Go gateway, 4 clients at 3 requests a second, 60 s, test-only mock Ollama)
Every run answered 180 of 180. Before this change the Python node's answers took about 1 s (p50 1,021 ms, [2026-11-12](../HistoryTest/runs/2026-11-12_065233Z_load_ef510fd/RUN.md)).

| Node language | p50 of answered requests | Run |
|---|---|---|
| Python | 12.3 ms | [2026-11-15_075322Z_load_55cbe5b](../HistoryTest/runs/2026-11-15_075322Z_load_55cbe5b/RUN.md) |
| TypeScript | 12.8 ms | [2026-11-15_075503Z_load_55cbe5b](../HistoryTest/runs/2026-11-15_075503Z_load_55cbe5b/RUN.md) |
| Rust | 7.3 ms | [2026-11-15_075630Z_load_55cbe5b](../HistoryTest/runs/2026-11-15_075630Z_load_55cbe5b/RUN.md) |
| C++ | 8.8 ms | [2026-11-15_075827Z_load_55cbe5b](../HistoryTest/runs/2026-11-15_075827Z_load_55cbe5b/RUN.md) |
| Go | 7.6 ms | [2026-11-15_080015Z_load_55cbe5b](../HistoryTest/runs/2026-11-15_080015Z_load_55cbe5b/RUN.md) |

Suites on the same commit (Windows): Python 819 passed ([run](../HistoryTest/runs/2026-11-15_080201Z_node-python_55cbe5b/RUN.md)), TypeScript 299 passed and 0 failed ([run](../HistoryTest/runs/2026-11-15_074744Z_node-typescript_55cbe5b/RUN.md)), Rust 163 passed ([run](../HistoryTest/runs/2026-11-15_074812Z_node-rust_55cbe5b/RUN.md)), C++ 132 of 132 twice ([run](../HistoryTest/runs/2026-11-15_080443Z_node-cpp_55cbe5b/RUN.md)), Go node and Go gateway all packages ([node](../HistoryTest/runs/2026-11-15_075017Z_node-go_55cbe5b/RUN.md), [gateway](../HistoryTest/runs/2026-11-15_075053Z_gateway_55cbe5b/RUN.md)). Rust clippy with Rust 1.99 reports 3 lints in code this change does not touch ([run](../HistoryTest/runs/2026-11-15_074857Z_node-rust_55cbe5b/RUN.md)).

### Not done
- Routing by the node's language: the measured start latency covers what the language changed, a node cannot claim it, and it also separates nodes of one language on different hardware. See the scheduler page.

### Tests
- Per node: hold asked and the sleep skipped, sleep without a hold, no spin on an early held answer, shutdown cuts a held heartbeat short, `cycle`/`--once` never ask, `wait_ms` capping (Python 6, TypeScript 6, Rust 6, C++ 6). Go gateway: `TestSchedulerPrefersTheNodeThatStartsSooner`, `TestSchedulerUnmeasuredStartIsNeutral`, `TestSchedulerStartFromAWholeAnswer`.

### Dependencies
- None.

## 2026-11-15 - Autopilot quick eval round 2; `GATEWAY_AUTOPILOT_TERSE` now shortens only the work prompt

### Changed
- `GATEWAY_AUTOPILOT_TERSE` no longer changes the plan prompt; the work prompt is still the short one. Quick round 2 showed that the short plan prompt gave plans that named no file or function ("Identify issues" three times on inventory), while plans are a small share of the generated tokens ([features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md), [configuration/gateway-compose.md](configuration/gateway-compose.md)).

### Test evidence
- Windows PC, quick round 2 (short prompts on, same model on CPU): [2026-11-15_045200Z_autopilot_bcb91d2](../HistoryTest/runs/2026-11-15_045200Z_autopilot_bcb91d2/RUN.md). 1 of 3 passed against 2 of 3 in round 1. There were 43% fewer generated tokens, and task time fell from 1,421 s to 795 s.
- Cloud: [2026-11-15_054248Z_autopilot_411c6a9](../HistoryTest/runs/2026-11-15_054248Z_autopilot_411c6a9/RUN.md) (vet, TestAutopilotTersePrompts, full gateway package, compose hardening check).

## 2026-11-15 - Autopilot: Auto-approve missions look every 2 seconds

### Changed
- An Auto-approve mission (eval and throw-away stacks) looks at its running agent run every 2 s and waits 2 s after a plan, instead of 10 s and 20 s. The mission clock ticks every second instead of every 5. Quick round 1 spent about 270 of its 1,421 task seconds waiting for these looks. Missions with a person approving keep the old pace ([features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md)).

### Test evidence
- Cloud: [2026-11-15_045628Z_autopilot_197e7ce](../HistoryTest/runs/2026-11-15_045628Z_autopilot_197e7ce/RUN.md) (vet, TestAutopilotPace, the full gateway package with the race detector).

## 2026-11-15 - Autopilot quick eval round 1 recorded

### Test evidence
- Windows PC, quick tier, same 7B model on CPU: [2026-11-15_035700Z_autopilot_d543eb2](../HistoryTest/runs/2026-11-15_035700Z_autopilot_d543eb2/RUN.md). 2 of 3 passed (calc, inventory); two_files stopped at its 3-cycle cap. The round took 41 minutes instead of 4 to 8 hours; the three tasks took 24 of them. This is the baseline for quick round 2 (short-output prompts on).

## 2026-11-15 - CPU speed-ups: where eval time goes, Ollama settings benchmark, ranked plan

Ranks 4 to 7 of the plan (approved by Pheonix 2026-11-15; ranks 2 and 3 are in the Go gateway, Autopilot thread):

### Added
- `deploy/ollama_replay.py`, `deploy/Dockerfile.ollama-replay`, `deploy/compose.replay.yml` ([command page](commands/ollama-replay.md)): record, replay or hybrid proxy between node and Ollama, so engine-only eval rounds replay recorded answers. Test only.
- `deploy/compose.ollama.yml`: `P2P_OLLAMA_NUM_PARALLEL` (empty by default, so existing stacks are unchanged).
- `deploy/ollama_guard.py`: operator-only `GUARD_NUM_GPU` / `GUARD_NUM_THREAD` (from `P2P_HOST_OLLAMA_NUM_GPU` / `_NUM_THREAD` in `compose.host-ollama.yml`) for CPU-only eval rounds on the host Ollama; the node still cannot set them.
- `scripts/cpu_bench.py --api llamacpp`: times a llama.cpp server (speculative decoding with a draft model), with draft acceptance counts and an answer digest to check answers are identical.
- Cloud unit run [2026-11-15_041929Z_scripts_6d9fdc1](../HistoryTest/runs/2026-11-15_041929Z_scripts_6d9fdc1/RUN.md) (23 of 23 pass).

Requested by Pheonix (faster CPU eval rounds with the same model). Page: [features/cpu-speedups.md](features/cpu-speedups.md).

### Test evidence
- PC final batch [2026-11-15_064806Z_autopilot_86b6177](../HistoryTest/runs/2026-11-15_064806Z_autopilot_86b6177/RUN.md) (partial): 3 of 6 passed, 6 task runs in 25 min two at a time, setup 0.8 min, replay 21 of 36 hits.
- PC bench round 3/3b [2026-11-15_054049Z_perf_c405caa](../HistoryTest/runs/2026-11-15_054049Z_perf_c405caa/RUN.md) (partial): speculative decoding about 2x decode with answers not byte-identical; a container reaches a second native Ollama on 127.0.0.1:11600, so the final eval batch uses it.

### Added
- `scripts/cpu_bench.py` ([command page](commands/cpu-bench.md)) and `scripts/test_cpu_bench.py`: times a loopback Ollama on fixed, agent-sized prompts; prefill and decode separately, prefix reuse and parallel slots. Test only, standard library only. Cloud unit run [2026-11-15_035805Z_scripts_d543eb2](../HistoryTest/runs/2026-11-15_035805Z_scripts_d543eb2/RUN.md) (6 of 6 pass).
- PC records [2026-11-15_032019Z_perf_d543eb2](../HistoryTest/runs/2026-11-15_032019Z_perf_d543eb2/RUN.md) (partial) and [2026-11-15_033737Z_perf_d543eb2](../HistoryTest/runs/2026-11-15_033737Z_perf_d543eb2/RUN.md) (pass): `qwen2.5-coder:7b` decodes at 4.6 to 5.8 tok/s with any thread count, batch size, flash attention, KV cache type, or native Windows instead of Docker; native Windows reads prompts up to 1.9 times faster. Round 8 spent 79% of its time in the model and about 85% of that writing tokens.

## 2026-11-15 - Autopilot: `GATEWAY_AUTOPILOT_AUTO_TEST` (experimental, off) and two measured non-changes

### Added
- `GATEWAY_AUTOPILOT_AUTO_TEST` (default false): after an Autopilot work-run step that changed a file, the gateway runs `run_tests` with the mission's tests check and shows the result to the model with that step's tool results. New event `tool.auto_test`; `deploy/smoke_autopilot.py` counts it on its `INFO run` lines (`auto_test=`). Passed through `deploy/compose.yml`. In eval round 8, 30% of all generated tokens were "done" replies that the finish guard sent back for a test run or a change, so this cuts model calls without changing the model ([features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md), [configuration/gateway-compose.md](configuration/gateway-compose.md), [features/agent-runs.md](features/agent-runs.md)).

- `scripts/autopilot_log_replay.py`: replay analysis of archived eval logs (token split per round, stall-limit replay), read only ([commands/autopilot-log-replay.md](commands/autopilot-log-replay.md)).

### Not changed, measured
- No answer cap for tool steps: the longest single answer in round 8 was 906 tokens, so a safe cap saves nothing.
- No tighter eval stall rule yet: replayed on the round 5 to 8 logs, "end after 2 verifications" would have ended 12 of 19 passing tasks too early, and "after 4" would have ended 4 of them.

### Test evidence
- Cloud: [2026-11-15_041805Z_autopilot_fe4443c](../HistoryTest/runs/2026-11-15_041805Z_autopilot_fe4443c/RUN.md) (vet, TestAgentRunAutoTest and the full gateway package, compose hardening check).
- Log replay: [2026-11-15_042043Z_autopilot_4ec9b54](../HistoryTest/runs/2026-11-15_042043Z_autopilot_4ec9b54/RUN.md). The first try, [2026-11-15_041929Z_autopilot_fe4443c](../HistoryTest/runs/2026-11-15_041929Z_autopilot_fe4443c/RUN.md), is marked invalid because it ran the script from a scratch folder.

## 2026-11-15 - Autopilot: `GATEWAY_AUTOPILOT_TERSE` short-output prompts (experimental, off)

### Added
- `GATEWAY_AUTOPILOT_TERSE` (default false): short plan and work prompts that ask the model for fewer written tokens (1 to 3 short tasks; no step explanations or repeated code, one short closing line). Model writing is about 85% of Autopilot model time on the PC's CPU, so this is the first speed lever to try without a GPU, with the same model. Off keeps the original prompts unchanged. Passed through `deploy/compose.yml`; documented in [configuration/gateway-compose.md](configuration/gateway-compose.md) and [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md).

### Test evidence
- Cloud: [2026-11-15_040027Z_autopilot_8fddde3](../HistoryTest/runs/2026-11-15_040027Z_autopilot_8fddde3/RUN.md) (vet, TestAutopilotTersePrompts, full gateway package, compose hardening check); the first try [2026-11-15_035850Z_autopilot_8fddde3](../HistoryTest/runs/2026-11-15_035850Z_autopilot_8fddde3/RUN.md) is marked invalid (wrong check argument).

## 2026-11-15 - Self-training check: an eval stops when idle is lost

### Added
- `scripts/selftrain_e2e.py --expect-idle-lost window|user_input` (and `--hang S`): the mock answers slowly, then the
  node's time window closes (any OS) or a zero-pixel mouse move is made (Windows) while the eval runs; the check is
  that the node stops it (`idle_lost`), the gateway counts it as aborted and stores no score
  ([selftrain-e2e.md](commands/selftrain-e2e.md)).
- `deploy/mock_ollama.py`: `MOCK_OLLAMA_HANG_S` (0-120, default 0), a wait before each `/api/generate` answer
  ([configuration/deploy-compose.md](configuration/deploy-compose.md)).

### Fixed
- `selftrain_e2e.py`: the settling check waits up to 120 s for the node's first idle reading (a TypeScript node under
  load answered before it, and the Go node on the PC took about a minute to answer); after an abort it polls up to
  20 s for the reason under test; in `user_input` mode, input just before the run also counts as "not idle yet".

### Test evidence
- Cloud: [2026-11-15_030425Z_selftrain_8eac299](../HistoryTest/runs/2026-11-15_030425Z_selftrain_8eac299/RUN.md),
  [2026-11-15_030425Z_selftrain_774cbca](../HistoryTest/runs/2026-11-15_030425Z_selftrain_774cbca/RUN.md),
  [2026-11-15_032350Z_selftrain_6af7f1f](../HistoryTest/runs/2026-11-15_032350Z_selftrain_6af7f1f/RUN.md).
- Windows PC batch st6: [2026-11-15_025447Z_selftrain_8eac299](../HistoryTest/runs/2026-11-15_025447Z_selftrain_8eac299/RUN.md)
  (every node stopped the eval with `idle_lost`; 90 passed, 4 check-timing misses).
- Windows PC batch st6b: [2026-11-15_032329Z_selftrain_fc9727a](../HistoryTest/runs/2026-11-15_032329Z_selftrain_fc9727a/RUN.md)
  (the four misses again with the fixed script, 68 of 68).

## 2026-11-15 - Autopilot evals: quick tier and `SMOKE_MAX_CYCLES` (shorter PC runs, same model)

### Added
- `deploy/autopilot_evals.py`: `TIERS` (`quick`: calc, two_files, inventory; `standard`: all ten), checked by `scripts/check_autopilot_evals.py`.
- `deploy/smoke_autopilot.py`: `SMOKE_MAX_CYCLES` (default 6, 1 to 20) sets the mission's cycle cap; the quick tier uses 3 with `SMOKE_AP_TIMEOUT_S=1200`, about 45 minutes per round on the PC's CPU instead of 4 to 8 hours. [commands/smoke-autopilot.md](commands/smoke-autopilot.md) section "Eval tiers" lists the settings and other time savers (GPU through host Ollama with the same model, build once).

## 2026-11-15 - Autopilot: final check after the time limit; eval round 8 (experience-hints A/B) recorded

### Fixed
- Go gateway: when the wall-clock limit (`max_minutes` / `max_hours`) passes while an agent run is open, the mission cancels the run, verifies its work once and only then stops (completed if the checks pass). Bounded by a 25-minute grace period; event `final_check`. Test `TestAutopilotFinalCheckAfterTimeLimit`; cloud run [2026-11-15_024925Z_autopilot_2c780b5](../HistoryTest/runs/2026-11-15_024925Z_autopilot_2c780b5/RUN.md) (pass).

### Added
- PC record [2026-11-14_193900Z_autopilot_e0bb96f](../HistoryTest/runs/2026-11-14_193900Z_autopilot_e0bb96f/RUN.md): experience hints on (B arm). Seed phase 4 of 5; weak tasks 1 of 10 (round 7, hints off: 2 of 10). No measurable gain from the hints at this sample size; `GATEWAY_EXPERIENCE_HINTS` stays off by default.

## 2026-11-14 - Chaos and Go-node load runs on the PC; mock Ollama check in CI

Requested by Pheonix on 2026-11-12 and 2026-11-14 (enterprise-release outline: load, soak and chaos tests). Guide: [commands/load-test.md](commands/load-test.md).

### Fixed
- Compose mock Ollama: #481 gave `deploy/mock_ollama.py` the attributes the node suite's shared handler reads (`active`, `active_lock`, `closing`, the `embed_`/`show_` overrides); before it every Compose stack using the mock failed to start on main 20c981a4. `scripts/test_mock_ollama.py`, which caught it, now runs in the CI `scripts` job and in the manual test procedure.
- `deploy/compose.load.yml` keeps API keys in `GATEWAY_STATE_FILE`, so a gateway restart in a chaos run behaves as in production.
- `scripts/load-soak.sh`: its background jobs no longer hold the caller's output, so the HistoryTest recorder can save its capture on Windows.

### Added
- `scripts/load_test.py --require-recovery`: the last full window must be served without errors.
- Go node: the TCP connect to the provider Ollama is bounded by 5 s (was 30 s). It did not remove the backend-crash stall it was aimed at (below); it stays as a bound.

### Tests
- PC, two Go nodes: capacity (0 errors, p95 18.5 ms), shedding (0 errors, only 429/503), node crash, backend crash and gateway restart (each recovered). Runs in [commands/load-test.md](commands/load-test.md), Results.
- Open finding: after a backend crash, the requests a node takes in the first seconds wait 10 to 30 s before the gateway fails over.

### Dependencies
- None.

## 2026-11-14 - Self-training checks: blocked mode, Docker test, Windows batch st5

### Added
- `scripts/selftrain_e2e.py --expect-blocked battery_unknown|user_input`: one idle rule keeps its default and the
  check is that the node stays held and nothing is sent ([selftrain-e2e.md](commands/selftrain-e2e.md)).
- `scripts/p2p.py docker-selftrain` and `deploy/smoke_selftrain.py`: the two-node compose stack with
  `GATEWAY_SELF_TRAINING=true` and both node containers opted in through `P2P_NODE_SELF_TRAINING=1`; checks the score
  rows, the mocks' generation counts and the pause switch ([p2p-docker-selftrain.md](commands/p2p-docker-selftrain.md)).

### Changed
- `selftrain_e2e.py`: the first node status may take up to the settling period, and against a real Ollama a first
  status with no reason listed yet counts as "not idle" (both seen on the PC in batch st5,
  [2026-11-14_190938Z_selftrain_e60e0de](../HistoryTest/runs/2026-11-14_190938Z_selftrain_e60e0de/RUN.md)).

### Fixed
- `scripts/p2p.py docker-selftrain` accepts `--report` and `--logs` like the other Docker tests (the option loop
  missed the new parser, so the first Windows attempt in batch st5b stopped with exit 2).

### Test evidence
- Windows PC batch st5b: [2026-11-14_191935Z_selftrain_10fdd6b](../HistoryTest/runs/2026-11-14_191935Z_selftrain_10fdd6b/RUN.md)
  (70 passed, 0 failed, 5 skipped: blocked modes, real qwen2.5:3b on the Go and Python nodes); batch st5c, the Docker
  test: [2026-11-14_193553Z_selftrain_97df769](../HistoryTest/runs/2026-11-14_193553Z_selftrain_97df769/RUN.md) (9 of 9).

## 2026-11-14 - Test-only mock Ollama answers again

### Fixed
- `deploy/mock_ollama.py` (test only): its `Mock` class gains `closing`, `active` and `active_lock`, which the shared
  handler in `P2P-AI-Nodes/Python/tests/mocks.py` reads since 9f40706. Without them every request raised
  AttributeError, so native e2e scripts (for example `scripts/selftrain_e2e.py`) timed out waiting for the mock and
  compose stacks with the mock got no answers. It also gains the `/api/show` and `/api/embed` override attributes
  (`show_reply`, `show_status`, `embed_reply`, `embed_status`, all "no override") that the drift check
  `scripts/test_mock_ollama.py` asks for since 599a867. Test evidence: [2026-11-14_190052Z_deploy_77da3b1](../HistoryTest/runs/2026-11-14_190052Z_deploy_77da3b1/RUN.md)
  (9 of 9), [2026-11-14_190057Z_selftrain_77da3b1](../HistoryTest/runs/2026-11-14_190057Z_selftrain_77da3b1/RUN.md) (18 of 18).

## 2026-11-14 - Compose passes `GATEWAY_EXPERIENCE_HINTS`; smoke counts experience hints

### Fixed
- `deploy/compose.yml`: the gateway service now passes `GATEWAY_EXPERIENCE_HINTS` (default `false`), as [configuration/gateway-compose.md](configuration/gateway-compose.md) already documented; before, the setting could not be switched on in the compose stack.

### Changed
- `deploy/smoke_autopilot.py`: each `INFO run` line also counts `run.experience_hint` events (`experience_hint=N`), for the experience-hints A/B eval round.

### Test evidence
- Cloud: [2026-11-14_185003Z_autopilot_c6a5c9e](../HistoryTest/runs/2026-11-14_185003Z_autopilot_c6a5c9e/RUN.md) (pass); the first attempt [2026-11-14_184947Z_autopilot_c6a5c9e](../HistoryTest/runs/2026-11-14_184947Z_autopilot_c6a5c9e/RUN.md) is marked invalid (harness gave no placeholder values).

## 2026-11-14 - Python node tests: no mock request thread outlives the suite

### Fixed
- `P2P-AI-Nodes/Python/tests/mocks.py`: the mock Ollama's `hang` and `chunk_delay` slept in its request threads with
  `time.sleep`, so a 3-5 s hang near the end of the run was still asleep when Python exited. On Windows the thread
  woke during finalization, wrote a traceback and crashed the interpreter after every test had passed
  (`_enter_buffered_busy ... daemon threads`, exit code -1073740791, PC batch rd47). The waits are now on an event
  that `close()` sets, `close()` waits up to 5 s for running handlers, and a client that went away ends a handler
  quietly. Test code only; no product change.

## 2026-11-14 - Node Manager: refused POSTs reach the client on Windows

### Fixed
- `p2pmanager/server.py`: a POST refused before its body was read (Host, session, Origin, content type, CSRF) closed
  the socket with the body still unread, so Windows reset the connection and the client lost the refusal
  (`ConnectionAbortedError: [WinError 10053]`, about 1 in 6 runs of `test_post_requires_session_origin_type_and_csrf`
  in PC batch rd45). The handler now reads and drops a declared body of at most 64 KiB, with a 2 s timeout, before it
  answers; larger or undeclared bodies are still left unread and the connection is still closed (CWE-400, CWE-444)
  ([node-manager.md](features/node-manager.md)).
- `tests/test_manager_control.py`: the oversize POST check (413) sends headers only over a raw socket, so no unread
  body is left for Windows to reset on (1 in 10 runs of `test_post_body_limits` in PC batch rd46).

## 2026-11-14 - Packaged manager entry: macOS defaults are POSIX paths on every host

### Fixed
- `P2P-AI-Nodes/Python/packaging/windows/entry_manager.py` built the macOS default `--config` path with `os.path.join`,
  which uses backslashes when the shared entry is imported on Windows, so three `MacosDefaults` tests failed in the
  Windows PC batches (rd38 to rd44). It now uses `posixpath`; a new test checks the default with `ntpath` as
  `os.path`, and the folder-mode test (POSIX modes) is skipped on Windows ([node-macos-package.md](features/node-macos-package.md)).
  Cloud run: `HistoryTest/runs/2026-11-14_125316Z_python-node-packaging_f21733a` (pass, 6 tests); the Windows rerun is for the PC batch.

## 2026-11-14 - Desktop Commander upstream, opt-in

### Added
- Opt-in runner image `desktop-commander-debian12` (`deploy/Dockerfile.sandbox.desktop-commander-debian12`):
  dev-core-debian12 plus the real Desktop Commander MCP server 0.3.1 from a hash-locked npm tree
  (`deploy/desktop-commander/`, 630 packages, install scripts off, security overrides for glob, minimatch, uuid, hono
  and @hono/node-server) and a fixed client, `/usr/local/bin/desktop-commander`, that pins the server's tool list.
  The build fails unless the tool list has the reviewed digest ([desktop-commander-pin.md](files/desktop-commander-pin.md)).
- Toolkit `dc-upstream` 0.1.0: `dc_read_file` (PDF, Word and Excel too), `dc_list_directory`, `dc_get_file_info`
  and `dc_search`, read class, sent only to runners whose probe lists `desktop-commander`
  ([desktop-commander-upstream.md](features/desktop-commander-upstream.md)). The `desktop-commander` bundle stays the
  default. Decision of 2026-11-14: "ours now, upstream opt-in later".
- `scripts/desktop_commander_stack_e2e.py`: a real-stack check of the four tools
  ([desktop-commander-stack-e2e.md](commands/desktop-commander-stack-e2e.md)).

### Changed
- `deploy/probe-platform.sh` lists `desktop-commander` as a javascript tool when the program exists.
- `deploy/peer-node/setup.sh --sandbox` accepts `desktop-commander-debian12` (alone). `setup.ps1` does not yet.

## 2026-11-14 - Experience hints in Autopilot work runs (ADR-023 S1b, opt-in)

### Added
- `GATEWAY_EXPERIENCE_HINTS` (default `false`, needs `GATEWAY_EXPERIENCE=true`): each Autopilot work run's task gets
  one fixed line naming the tool order of this gateway's own best-supported recipe (at least 2 passes) and failed
  pattern (at least 2 failures) for the same task type, environment and model, before the copied DATA. Own records
  only, tool names the run is offered only, records from lower-trust work never used for a higher-trust run. Each use
  raises the record's `evidence.used` and is logged as the run event `run.experience_hint` (record ids only). Off keeps
  the work-run prompt byte-for-byte unchanged, so Autopilot eval rounds stay comparable
  ([network-self-training.md](features/network-self-training.md) section 2.1c,
  [gateway-compose.md](configuration/gateway-compose.md)). Test evidence:
  [2026-11-14_123653Z_gateway_cab341c](../HistoryTest/runs/2026-11-14_123653Z_gateway_cab341c/RUN.md), [2026-11-14_123930Z_gateway_cab341c](../HistoryTest/runs/2026-11-14_123930Z_gateway_cab341c/RUN.md).

### Changed
- The work-run user message is built by `workUserPrompt` (missions_autopilot.go); same bytes as before with hints off.

## 2026-11-14 - selftrain_e2e: real-model mode

### Added
- `scripts/selftrain_e2e.py --ollama-url http://127.0.0.1:PORT --model NAME`: the idle-eval end-to-end check against an
  Ollama already running on the same machine, with a model already installed there, instead of the mock. The script
  loads the model when it is not loaded and unloads it at the end; any score from 0 to 8 passes and the mock's
  generation counter check is reported as SKIP. It never pulls, and it refuses to start when another model is loaded
  ([selftrain-e2e.md](commands/selftrain-e2e.md)). Test evidence:
  [2026-11-14_122626Z_selftrain_9cfee57](../HistoryTest/runs/2026-11-14_122626Z_selftrain_9cfee57/RUN.md),
  [2026-11-14_122856Z_selftrain_9cfee57](../HistoryTest/runs/2026-11-14_122856Z_selftrain_9cfee57/RUN.md).

## 2026-11-14 - Go gateway: renewed TLS certificates without a restart

### Changed
- The Go gateway reloads `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` when either file changes (checked at most every
  10 seconds, from the handshake), on the API, node and federation hub listeners. A broken new pair is refused and the
  last good one stays in service. Short-lived certificates no longer need a restart
  ([node-gateway-tls.md](features/node-gateway-tls.md#gateway-certificate-renewal-without-a-restart)).

## 2026-11-14 - Federation Hub site: project pins

### Added
- `PUT /v1/admin/hub/projects/{id}/cluster`: the web admin can pin a project's pool requests to a gateway cluster on the
  hub. Pinned requests carry `X-P2P-Project-Cluster`. The project view shows `cluster`.
- Admin > Gateway clusters > **Project pins** in the decentralized web app (shown while `DGW_HUB_POOL` is on).

### Changed
- `interop-go-hub.mjs` pins the site's project to a cluster and checks that the real Go hub still answers through the pool.

## 2026-11-12 - test_matrix: the project's tests on every Linux environment

### Added
- Workspace tool `test_matrix {framework, cwd?}` (toolkit `exec-sandbox` 0.3.0). It runs `run_tests` on the project
  copy and, when the copy's tree is exactly the project's current version, the same fixed step on one runner of every
  other Linux distribution the network offers (at most three), as run jobs with the version's files as inputs by
  reference. The answer has one entry per environment (environment line, tree, status, exit code, test counts, head
  and tail of the output), `tested_on` and `not_tested_on`, and never a merged verdict. Environments that cannot test
  the tree are listed with a fixed reason (`copy_has_changes`, `copy_not_current`, `busy`, `too_large`, ...).
  Item 10 of the tool capability plan, for Linux ([test-matrix.md](features/test-matrix.md)).
- `scripts/test_matrix_stack_e2e.py`: a real-stack check with one Go gateway and one Go node and runner per Linux image
  ([test-matrix-stack-e2e.md](commands/test-matrix-stack-e2e.md)).

### Changed
- Bundle `dev-multi-os` 0.2.0: `test_matrix` replaces `run_tests` (it runs `run_tests` on the copy too).
- The agent-run finish guard counts `test_matrix` as a test, like `run_tests`.

## 2026-11-12 - Agent runs: macOS requests run on Linux as a labelled baseline

### Added
- `POST /v1/agents/runs` takes `"os": "macos"`. There is no macOS environment on the network (a macOS VM is licensed
  only on Apple hardware), so the run works on the project's Linux copy, the copy a `linux` run needs, and is labelled
  as a baseline: its system note says that commands and tests run on Linux and asks the model to say so in its
  answer; the event `run.os_baseline` records it; the run view gains `os_baseline` (`tested_on: linux`,
  `requested: macos`, `requested_os_tested: false`, `reason: no_macos_environment`). This builds "macOS as a labelled
  Linux baseline" from the all-in-one volunteer request ([agent-runs.md](features/agent-runs.md), "macOS runs are a
  Linux baseline").

### Changed
- A run with `"os": "macos"` on a project copied to a Windows runner is refused with 409 `copy_os_mismatch` and the
  request that moves the copy back. Every other spelling (`macOS`, `darwin`) stays a 400; the message now lists the
  three values.

## 2026-11-14 - Multi-node suite with every node language on the PC; chaos option for the load test

Requested by Pheonix on 2026-11-12 and 2026-11-14 (enterprise-release outline: test across node languages, chaos tests).

### Added
- `scripts/load-soak.sh --chaos node|backend|gateway`: kills node-b, kills its backend, or restarts the gateway during the load, and logs each step ([commands/load-test.md](commands/load-test.md)). Not run yet: the PC's Docker is busy with Autopilot evals; the runs follow.

### Tests
- `scripts/p2p.py docker-multi` in Docker on the Windows PC with the Python, Go, Rust, TypeScript and C++ node images: 26 of 26 checks each ([commands/p2p-docker-multi.md](commands/p2p-docker-multi.md), Verification).

### Dependencies
- None.

## 2026-11-12 - Peer node: the gateway relay is the node's one way out

### Security
- `deploy/peer-node/compose.yml`: the node container no longer joins `gateway_egress`, the ordinary bridge from which
  it could reach the volunteer's LAN, router and host (layout comparison, layout A). The Go node joins `backend` and
  the new internal `relay_internal` only; the new service `gateway-relay` (`p2pegress` in mode `gateway`, UID 10006,
  no port, read-only, no capabilities) is the only container on `gateway_egress` and tunnels to the gateway's
  `host:port` (`P2P_RELAY_TARGETS`) and nothing else. `backend`, `relay_internal` and `web_internal` get no host
  address on their bridges (`inhibit_ipv4`). `P2P_NODE_GATEWAY_PROXY=http://gateway-relay:3128`.

### Added
- `setup.sh --gateway-on-lan` / `setup.ps1 -GatewayOnLan`: a gateway on a private address (LAN, VPN, this machine,
  `host.docker.internal`); writes `P2P_RELAY_ALLOW_PRIVATE=1`. Both scripts derive `P2P_RELAY_TARGETS` from the
  gateway URL (port 443 by default) and refuse loopback, `localhost`, `0.*` and link-local always, a private address
  literal without the switch, and a port outside 1-65535 (exit 2, before anything is written).
- `compose.direct-gateway.yml` and `compose.direct-gateway.os.<os>.yml`: the old direct layout for the Rust, C++,
  TypeScript and Python nodes, which have no relay setting; the setup scripts add them with a warning (accepted risk).
- Release image `egress` (`scripts/release.py`), listed in the peer-node archive as `P2P_EGRESS_IMAGE`; the setup
  scripts copy a digest-pinned value to `.env`. Without it, a start with `--image` / `--no-build` needs
  `p2p-ai/egress:dev` on the host (exit 1 before anything is written; never a registry pull by name).
- `scripts/test_peer_node_relay.py` (12 tests, including `setup.ps1` in PowerShell 7.4 in the pinned container).

### Changed
- `compose.host-ollama.yml` and `compose.host-ollama.os.<os>.yml` list the relay in their `depends_on: !override`
  (and `compose.host-ollama.yml` the web runner, which it used to drop).
- `scripts/peer-node-tls-test.sh` always builds the relay image, passes `--gateway-on-lan`, and checks the relay
  layout and its tunnels (R1-R7); `scripts/setup-ps1-pc-check.sh` passes `-GatewayOnLan`, builds `p2p-ai/egress:dev`
  and checks the relay and the refusals; `scripts/volunteer_compare.sh` layout A passes `--gateway-on-lan` and gets
  the relay probe; `scripts/compose-hardening-check.py --placeholders` sets `P2P_RELAY_TARGETS`.
- Docs: [configuration/peer-node-compose.md](configuration/peer-node-compose.md),
  [commands/peer-node-setup.md](commands/peer-node-setup.md), [commands/peer-node-tls-test.md](commands/peer-node-tls-test.md),
  [commands/setup-ps1-pc-check.md](commands/setup-ps1-pc-check.md), [commands/volunteer-compare.md](commands/volunteer-compare.md),
  [commands/compose-hardening-check.md](commands/compose-hardening-check.md), [commands/p2pegress.md](commands/p2pegress.md),
  [commands/release.md](commands/release.md), [features/egress-proxy.md](features/egress-proxy.md),
  [features/release-products.md](features/release-products.md), [features/volunteer-all-in-one.md](features/volunteer-all-in-one.md),
  `deploy/peer-node/README.md`, `deploy/peer-node/.env.example`.

## 2026-11-12 - Agent runs name the operating system they need

### Added
- Go gateway, `POST /v1/agents/runs` takes `"os"`: `"linux"` or `"windows"` (`agent_runs_api.go` `runOSFromBody`).
  The run starts only when the project's copy is on that system; otherwise 409 `copy_os_mismatch` with the sync
  request that moves the copy. Any other value is a 400. The run view shows `os`.

### Changed
- Docs: [features/agent-runs.md](features/agent-runs.md) (start body, troubleshooting),
  [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md) (how it works item 7, security row,
  troubleshooting, test evidence), [api/gateway.md](api/gateway.md), `P2P-AI-Gateways/docs/CHANGELOG.md`.

### Tests
- Cloud: `HistoryTest/runs/2026-11-12_204802Z_gateway-agent-run-os_32d5f6b` (pass): the gateway module with `-race`, vet for three OSes, govulncheck, five
  mutations each caught by a named test.

## 2026-11-12 - Windows-only inspection tools: services and event log (toolkit os-windows 0.1.0)

### Added
- Go gateway, toolkit `os-windows` 0.1.0 (`P2P-AI-Gateways/Go/internal/gateway/os_windows_tools.go`), two read tools
  for a project copy on the Windows VM's runner, one fixed Windows PowerShell script each: `services_status` (name,
  status, start type and display name of each service, at most 300; optional literal `filter`) and `event_log_tail`
  (the newest `count` 1-50, default 20, events of the `System` or `Application` `log`: UTC time, level, source, id,
  first line of the message). The arguments pass allow-lists and travel in the job environment.
- `windowsOnlyTool` (`node_workspace_sandbox.go`): a sandbox tool with a Windows build and no Linux one is refused on
  a Linux copy at every call (409 `tool_unavailable`), shown as unavailable there, refused when an agent run names it,
  and skipped by bundles with the new reason `windows_only`.
- Node module, `TestGatewayOSToolScripts`: four more subtests run both scripts in a real confined job on Windows.

### Changed
- `deploy/toolkits/os-windows.json`: status `available`, version 0.1.0.
- Docs: [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md) (how it works item 6, security row,
  limitations, troubleshooting, test evidence), [files/mcp-toolkits.md](files/mcp-toolkits.md),
  [features/tool-bundles.md](features/tool-bundles.md) (`windows_only`),
  [features/toolkit-orchestration.md](features/toolkit-orchestration.md),
  [features/node-net-compose-desktop-design.md](features/node-net-compose-desktop-design.md),
  `P2P-AI-Gateways/docs/CHANGELOG.md`.

### Tests
- Cloud, on commit b92036c: `HistoryTest/runs/2026-11-12_204032Z_gateway-windows-only-tools_9cd1499` (pass; the first run
  `..._203501Z_gateway-windows-only-tools_b92036c` failed on a wrong harness expectation, see its notes): the gateway module with `-race`, vet for three
  OSes, govulncheck, eleven mutations each caught by a named test, the seven Windows scripts identical in both
  modules, PowerShell 7 parsing them and the event log script refusing bad settings. PC (rd41, Windows 11, medium
  integrity): `HistoryTest/runs/2026-11-12_203803Z_sandbox-windows_b92036c` (pass: all ten script subtests, both event logs readable at low integrity, the whole
  sandbox package).

## 2026-11-12 - OS inspection tools in the Windows VM (Windows VM release, part 3d)

### Added
- Go gateway, Windows builds of the `os-linux` toolkit's tools (`P2P-AI-Gateways/Go/internal/gateway/os_windows_tools.go`):
  on a project copy on a Windows runner, `os_info`, `packages_list`, `disk_usage`, `processes` and `toolchains` run
  one fixed Windows PowerShell script each (`powershell.exe -NoLogo -NoProfile -NonInteractive -Command`) instead of
  `sh -c`, under the same names. `os_info` reads the edition, version, build (with a Windows 11 note for build 22000
  or later) and architecture; `packages_list` the installed programs from the Uninstall keys (at most 300);
  `disk_usage` each ready drive; `processes` at most 200; `toolchains` twelve programs and their first version line.
  `packages_list`'s filter goes in the job environment (`P2P_TOOL_FILTER`), never in the script.
- `sandboxToolSpec.buildWindows` (`node_workspace_sandbox.go`): a sandbox tool with a Windows build is allowed on a
  Windows copy and sends that build there; a Linux copy keeps the `sh` build.
- Node module, `TestGatewayOSToolScripts` (`P2P-AI-Nodes/Go/internal/sandbox/sys_windows_test.go`): runs each of the
  five scripts in a real confined job on Windows (PC batch).

### Changed
- Toolkit `os-linux` 0.2.0 (manifest `os`: `linux` and `windows`; descriptions say how each system answers). The
  `os-windows` manifest stays planned, now for the Windows-only `services_status` and `event_log_tail`.
- On a Windows copy the `dev-multi-os` bundle keeps `os_info`, `toolchains` and `packages_list`.
- `TestGatewayOSToolScripts` runs each script as its own subtest.
- `deploy/toolcall-tasks.json`: the scorecard's copy of `os_info` takes the new description (regenerated with
  `UPDATE_SCORECARD_TOOLS=1`).
- Docs: [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md) (part 3d, security row, limitations,
  troubleshooting, test evidence), [files/mcp-toolkits.md](files/mcp-toolkits.md),
  [features/tool-bundles.md](features/tool-bundles.md), [features/toolkit-orchestration.md](features/toolkit-orchestration.md),
  [features/node-net-compose-desktop-design.md](features/node-net-compose-desktop-design.md),
  [features/tool-capability-plan.md](features/tool-capability-plan.md), `P2P-AI-Gateways/docs/CHANGELOG.md`;
  [features/volunteer-all-in-one.md](features/volunteer-all-in-one.md) and `deploy/volunteer/README.md` no longer say
  the Windows runner is still to come.

### Fixed
- Windows sandbox runner, job helper (`P2P-AI-Nodes/Go/internal/sandbox/confine_windows.go` `ConfineExec`): a
  confined step now gets the environment the runner built for it (the fixed `PATH`, the workspace's `TEMP` and
  profile folders, `P2P_SANDBOX`, the job's `env`). It got the account's default environment instead, because Go's
  `os/exec` builds that for a command started with a token when no environment is given. Found by the PC run of
  `TestGatewayOSToolScripts` (rd39: `packages_list`'s filter never arrived). New Windows test
  `TestJobEnvironmentIsTheRunners`, confined and not.

### Tests
- Cloud, on commit dbb5fd4 (main 9485b2e plus this change): `HistoryTest/runs/2026-11-12_201228Z_gateway-windows-os-tools_dbb5fd4` (pass; the earlier
  `..._200749Z_gateway-windows-os-tools_9485b2e` failed on the scorecard's stale copy of `os_info`, fixed): the whole gateway module with `-race`, vet for three
  OSes, govulncheck, seven mutations each caught by a named test, the scripts byte-identical in the gateway and the
  node's Windows test, PowerShell 7 parsing all five and running three in a pinned, offline container.
- PC (Windows 11, medium integrity): rd39 `HistoryTest/runs/2026-11-12_201603Z_sandbox-windows_dbb5fd4` (fail: the
  filter never reached the job, which found the environment bug); rd40 on the fix
  `HistoryTest/runs/2026-11-12_202427Z_sandbox-windows_cf321f9` (pass: every tool, the environment test confined and
  not, the whole sandbox package and `cmd/p2psandbox`).

## 2026-11-12 - Desktop Commander's tools in the Windows VM (Windows VM release, part 3c)

### Added
- Go gateway, `POST /v1/projects/{id}/workspace/sync` takes an optional body `{"os": "windows"}`
  (`node_workspace.go` `readSyncOptions`): the copy goes to a node whose sandbox runner the probe confirmed as
  Windows, and only there; the view shows `"os": "windows"`. No other field or value is accepted (400), the body is
  at most 1 KiB (413). A copy refreshed after a delta keeps its system.
- On a Windows copy only `run_command` and the process tools run in the sandbox (`node_workspace_sandbox.go`
  `windowsSandboxTool`); the other sandbox tools run Linux commands and are refused at every call (409
  `tool_unavailable`), left out of the tool list, refused when an agent run names them, and left out of bundles with
  the new skip reason `not_on_windows`. The `desktop-commander` bundle keeps all 16 tools there.

### Changed
- Docs: [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md) (part 3c, how to use it, security row,
  limitations, troubleshooting), [features/node-workspace-sync.md](features/node-workspace-sync.md),
  [features/tool-bundles.md](features/tool-bundles.md), [api/gateway.md](api/gateway.md), `P2P-AI-Gateways/docs/CHANGELOG.md`.

### Tests
- Cloud, on main after PR #451: `HistoryTest/runs/2026-11-12_195338Z_gateway-windows-copies_d8058fb` (pass): the whole gateway module with `-race`, vet for
  three OSes, govulncheck, fourteen mutations (3b and 3c rules), each caught by a named test. An earlier run on a local
  commit, `..._194614Z_gateway-windows-routing_b596f44`, had one invalid mutation (the mutant did not build), see its
  notes; the harness now counts a mutation only when a named test fails.

## 2026-11-12 - Windows work goes to the Windows node only (Windows VM release, part 3b)

### Added
- Go gateway, probe of a Windows runner (`P2P-AI-Gateways/Go/internal/gateway/probe.go`): a runner whose record says
  `os.family` `windows` gets one PowerShell step for its OS (`[Environment]::OSVersion.Platform` and the OS
  architecture) instead of `uname -s -m`, and no `sh -c` tool step. The answer must be exactly two lines of letters
  and digits, `Win32NT` and the claimed architecture (`X64` = `amd64`, `Arm64` = `arm64`, `X86` = `386`); Python is
  checked with `python --version`. See [features/probe-jobs.md](features/probe-jobs.md) section "Windows runners".
- `P2P-AI-Nodes/Go/internal/sandbox/sys_windows_test.go` `TestGatewayProbeOSCommand`: the Windows runner runs the
  gateway's exact PowerShell argv and answers `Win32NT` and its architecture (runs on Windows, next PC batch).

### Changed
- Go gateway, `POST /v1/runs` (`runs.go`): a run whose `requirements` name no OS never goes to a Windows runner (its
  steps are almost always POSIX commands); when only Windows runners match, the answer is 503 `no_capacity` and says
  to ask for `{"os": "windows"}`. A run that asks for Windows goes only to a Windows runner whose probe confirmed it.
- Go gateway, project copies (`node_workspace.go`, `sync_v1`): never placed on a Windows runner; a copy placed on
  the Windows node before its runner answered is not reused once the runner reports Windows (the next copy start
  moves it).
- Docs: [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md) (status "parts 1, 2a, 2b, 3a and 3b",
  how routing works, how to send a Windows run, a security row, limitations, troubleshooting),
  [features/probe-jobs.md](features/probe-jobs.md), [features/sandbox-runner.md](features/sandbox-runner.md),
  [api/gateway.md](api/gateway.md) (`POST /v1/runs` takes `requirements`), `P2P-AI-Gateways/docs/CHANGELOG.md`.

### Tests
- Cloud, on the tree merged with main: `HistoryTest/runs/2026-11-12_193051Z_gateway-windows-routing_fdf9124` (pass): gateway module with `-race`, vet
  for linux, windows and darwin, govulncheck (no vulnerabilities), seven mutations (each removed rule makes its test
  fail), the probe argv equals the Windows test's, and the node module builds the Windows test. Earlier runs:
  `..._192120Z_gateway-windows-routing_cfa31a1` (fail, one harness fault, a dash shell quirk, see its notes) and
  `..._192601Z_gateway-windows-routing_cfa31a1` (pass, before the late-copy rule).
- Still to run: `TestGatewayProbeOSCommand` on Windows (PC batch). Update 2026-11-12: passed on the PC (rd38),
  `HistoryTest/runs/2026-11-12_194703Z_sandbox-windows_0b399ca`.

## 2026-11-12 - Installers: --ca-file and --pin with --lang rust

### Fixed
- `deploy/peer-node/setup.sh` and `setup.ps1` no longer refuse `--ca-file` / `--pin` (`-CaFile` / `-Pin`) with
  `--lang rust`. The refusal dated from before the Rust node's own `tls{...}` support (2026-11-08). New
  `RustNodeTakesTheTlsBlock` in `scripts/test_node_entrypoint.py`: the TLS block the entrypoint writes (CA file and two
  pins) is loaded by the real Rust node (`--print-capabilities`), and a bad pin list or a missing CA file stops it.

## 2026-11-12 - The Windows node and its socket bridge (Windows VM release, part 3a)

### Added
- `p2pegress` mode `socket`, the **socket bridge** (`P2P-AI-Nodes/Go/internal/egress/bridge.go`,
  `cmd/p2pegress/socket.go`): it listens on a Unix socket only (mode 0660) and carries every connection to one
  configured private `host:port`. Settings `P2P_EGRESS_SOCKET`, `P2P_EGRESS_SOCKET_TARGET`,
  `P2P_EGRESS_RATE_PER_MIN` (120), `P2P_EGRESS_MAX_CONNS` (8), `P2P_EGRESS_IDLE_S` (3900); `--healthcheck` checks
  that the socket exists without connecting; one log line per connection (`kind=bridge`); refusal code
  `address_not_allowed` ([commands/p2pegress.md](commands/p2pegress.md), [features/egress-proxy.md](features/egress-proxy.md)
  section 2.2).
- `compose.windows.yml`, profile `windows`: `windows-bridge` (the bridge, the only container on `win_internal`
  besides the VM, target `windows:7400`) and `p2p-node-windows` (a second node of the volunteer, `<name>-windows`,
  its own identity key, the VM's cores and memory, the bridge's socket as its sandbox, on `gw_internal` only), and
  the volumes `windows_sock` (tmpfs, 10008:10001, 0750) and `node_windows_data`.
- `deploy/volunteer/compose.windows-remote.yml`: with a remote gateway the Windows node uses the gateway relay like
  `p2p-node`; `setup.sh --windows --gateway-url ...` lists it after `compose.windows.yml`.

### Changed
- `setup.sh --dev-tools` turns on runs for admin keys (`GATEWAY_EXEC=admin`) also when `--windows` is the only
  environment (`--linux off`); compose tests follow the same rule.
- [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md): status "parts 1, 2a, 2b and 3a", how the
  Windows node reaches the runner, new security rows, limitations (tested with a stand-in, a second node to
  approve), troubleshooting; [configuration/volunteer-compose.md](configuration/volunteer-compose.md): the two
  services, the overlay, networks and volumes. The `windows` service's key file note now says `/keys` or `/gateway`
  (corrected; part 2b accepts both).

### Tests
- Cloud, on the tree merged with main: Go checks of the node module with the bridge
  (`HistoryTest/runs/2026-11-12_190352Z_egress-socket-bridge_3b170d2`, pass) and a stack with the own gateway, the
  mock Ollama and a stand-in for the VM's runner (`HistoryTest/runs/2026-11-12_190449Z_windows-bridge-stack_3b170d2`,
  18 of 18). Earlier runs: `..._185800Z_egress-socket-bridge_3af3362` (pass), `..._185511Z_windows-bridge-stack_3af3362`
  (fail, harness faults, see its notes) and `..._185640Z_windows-bridge-stack_3af3362` (pass).

## 2026-11-12 - Backup pins for the gateway certificate (all five nodes)

### Added
- `tls.pin_sha256` takes up to four pins separated by commas: the current gateway certificate plus backups. The leaf
  must match one of them, after the chain and host-name checks. A rotation therefore needs no node change at the moment
  the gateway switches certificates. Go, Python, TypeScript, Rust and C++ nodes; `P2P_NODE_TLS_PIN_SHA256` in the
  container entrypoint; `--pin` / `-Pin` in `deploy/peer-node/setup.sh`, `setup.ps1` and `deploy/volunteer/setup.sh`
  (the live certificate check accepts any listed pin). NODE-SPEC section 10 describes the format
  ([features/node-gateway-tls.md](features/node-gateway-tls.md#backup-pins-and-certificate-rotation)).

### Fixed
- TypeScript node: the certificate pin is now checked on every request. Before, it was checked only when a new TLS
  connection finished its handshake, so a request on a kept-alive connection opened by another client to the same
  host skipped the pin. Found by the new backup-pin test.
- Python and TypeScript nodes: a malformed `tls.pin_sha256` is now a config error at start-up (before, it only made
  every connection fail).

## 2026-11-12 - The Windows runner in the VM (Windows VM release, part 2b)

### Added
- The Windows VM image builds `p2psandbox.exe` from this repository in a first stage (the pinned Go 1.27.4 image, no
  cgo, `-buildvcs=false -trimpath`, empty build id) and puts it in `/oem/p2p`; a local build with the same flags has
  the same SHA-256 (`deploy/Dockerfile.windows-vm`; [files/windows-vm-oem.md](files/windows-vm-oem.md#check-the-runner-program)).
- `deploy/volunteer/windows/oem/p2p/setup-runner.ps1`: run once by `install.bat` in the prepare step. It creates the
  standard account `p2prunner` (Users only, a random password that is never stored), `C:\p2p` with access lists
  (the account changes only its work and log folders), the firewall (both directions blocked, no outbound allow rule
  but DHCP's, one inbound rule for TCP 7400 to the runner from the VM's subnet) and two scheduled tasks: "P2P-AI
  config" (SYSTEM, at start) and "P2P-AI runner" (the account, S4U logon, limited token, registered disabled).
- `deploy/volunteer/windows/oem/p2p/config.ps1`: at every start of the VM it stops and disables the runner task,
  sets the firewall again, reads the gateway's id and key from the configuration CD, checks them, writes
  `C:\p2p\config\runner.env` and starts the runner on the VM's own address, port 7400.
- The entry wrapper builds the runner's read-only configuration CD (label `P2PCONFIG`, `gateway.id` and
  `gateway.pub`) at every start of the running VM from `P2P_WINDOWS_GATEWAY_ID` and the key file, and attaches it to
  QEMU with one fixed option; it forwards the runner's TCP 7400 into the VM.
- `compose.windows.yml`, service `windows`: `P2P_WINDOWS_GATEWAY_ID`, `P2P_WINDOWS_GATEWAY_PUBKEY_FILE`, the
  `gateway_pub` volume at `/keys` and the public `./gateway` folder at `/gateway` (both read-only), and a soft
  dependency on the own gateway.

### Changed
- `install.bat`: the firewall blocks outbound connections too (`blockinbound,blockoutbound`); a new step 4 runs
  `setup-runner.ps1`; the marker and the shutdown are steps 5 and 6.
- The entry wrapper refuses `USER_PORTS` unless empty and sets it itself (none in prepare mode, 7400 in run mode),
  instead of passing on a checked list of up to four ports.

### Fixed
- Found in review before the first release: `config.ps1` logged to `C:\p2p\log`, a folder the runner account can
  change, as SYSTEM (CWE-59); it now writes only to `C:\p2p\config`. A runner started by the every-minute trigger
  before `config.ps1` ran would have kept the last start's gateway key; the task is now disabled until each start's
  settings are checked. Tests: [HistoryTest/runs/2026-11-12_182120Z_windows-vm-scripts_310b9f0](../HistoryTest/runs/2026-11-12_182120Z_windows-vm-scripts_310b9f0/RUN.md),
  [..._182653Z_windows-vm_310b9f0](../HistoryTest/runs/2026-11-12_182653Z_windows-vm_310b9f0/RUN.md),
  [..._182756Z_windows-vm-compose_310b9f0](../HistoryTest/runs/2026-11-12_182756Z_windows-vm-compose_310b9f0/RUN.md).

## 2026-11-12 - Go gateway: Redis Sentinel and Redis Cluster for shared replica state

### Added
- Go gateway: `GATEWAY_REDIS_MODE` (`single` default, `sentinel`, `cluster`) says how `GATEWAY_REDIS_URL` is read.
  Sentinel takes the Sentinels' addresses and `?master_name=` and follows a failover; Cluster takes seed nodes.
  More hosts go in repeated `?addr=host:port`. In cluster mode every key carries the `{<prefix>}` hash tag, so the
  multi-key Lua scripts and MULTI pipelines stay in one slot. Single-server key names are unchanged. The setup wizard
  schema and the root `docker-compose.yml` pass the new setting through
  ([features/gateway-shared-state.md](features/gateway-shared-state.md#sentinel-and-cluster)).
- `scripts/redis_modes_e2e.sh`: runs the gateway's real-Redis tests on throwaway local servers in all three modes,
  including a forced Sentinel failover ([commands/redis-modes-e2e.md](commands/redis-modes-e2e.md)). The real-Redis
  tests now also cover keys and quotas, the rate limit, the node registry, job status and concurrency leases, using
  the same checks as the miniredis tests.

### Security
- The Redis URL can no longer turn off TLS certificate checks with `skip_verify` (refused at start-up, and forced
  off in the client). See SECURITY-LOG.

## 2026-11-12 - Windows sandbox runner (Windows VM release, part 2a)

### Added
- `p2psandbox.exe`: the sandbox runner built for Windows, for the "with Windows" release's VM
  (`P2P-AI-Nodes/Go/cmd/p2psandbox/main_windows.go`, `internal/sandbox/sys_windows.go`, `confine_windows.go`). It
  serves the same gateway-signed jobs on a TCP port (`P2P_SANDBOX_LISTEN`, default `127.0.0.1:7400`). Every step runs
  through a job helper in a kill-on-close job object (process, memory and UI limits, no breakaway) at low integrity;
  each workspace is the only low-labelled folder. It refuses an elevated or service account and refuses to start
  unless Windows Firewall blocks outbound connections in every profile and has no outbound allow rule but the DHCP
  client's (a rule by program would let a job out). New settings `P2P_SANDBOX_PATH`,
  `P2P_SANDBOX_MAX_JOB_MEMORY_MB` and `P2P_SANDBOX_KILL_ALL`; info reports `confinement: "job_object"`
  ([features/sandbox-runner.md](features/sandbox-runner.md#windows-runner),
  [commands/p2psandbox.md](commands/p2psandbox.md#windows-p2psandboxexe)).
- `p2psandbox.exe --env-file PATH` (settings from a file, for a scheduled task, which has no environment;
  `envfile.go`, also tested on Linux) and `P2P_SANDBOX_LOG_FILE` (log and start-up messages to a file, moved aside
  over 8 MiB).
- The Windows runner takes the right to end it out of its own process's access list, and before serving ends what an
  earlier run left (with KillAll every other process of its account, then leftover workspaces); the PC test showed
  that Windows lets a low-integrity job end a medium process.
- Windows-only tests (`sys_windows_test.go`, `main_windows_test.go`); they run on the PC. Cloud build, vet and test
  compile: [HistoryTest/runs/2026-11-12_174029Z_sandbox-windows_68355e0](../HistoryTest/runs/2026-11-12_174029Z_sandbox-windows_68355e0/RUN.md).

### Changed
- The runner's PATH lookup, command resolution and job environment go through small per-platform functions
  (`sys_linux.go`, `sys_windows.go`, `sys_other.go`); Linux behaviour is unchanged. `cmd/p2psandbox/config.go` holds
  the settings both platforms share.

### Fixed
- Sandbox sessions: an error making the session workspace's mode or its `.tmp` folder was hidden by a shadowed
  variable and ignored; it now fails the session open (CWE-252).
- `safeJoin` also refuses irregular entries (Windows junctions), not only symlinks.
- Go node module tests on a Windows checkout: the compose broker's policy copy check ignores line endings (Git for
  Windows checks files out with CRLF), and the web runner's command line test skips on Windows (the web runner runs
  only in its Linux image). Found by the PC run rd30;
  [HistoryTest/runs/2026-11-12_175806Z_node-windows-portability_733ca15](../HistoryTest/runs/2026-11-12_175806Z_node-windows-portability_733ca15/RUN.md).

## 2026-11-12 - Go node and Go client modules declare go 1.27.0

### Changed
- `P2P-AI-Nodes/Go/go.mod` and `P2P-AI-Clients/Go/go.mod`: `go 1.22` → `go 1.27.0`. Their binaries now build with
  Go 1.27's secure GODEBUG defaults instead of Go 1.22's (no SHA-1 in TLS, RSA ≥ 1024, ML-KEM key exchange, stricter
  x509). Go 1.27 or newer is required to build them ([build-matrix.md](build-matrix.md)).

## 2026-11-12 - Rust gateway: header-read and TLS handshake timeouts

### Fixed
- Rust gateway: a client that never finishes its request headers is disconnected after 10 s, on the plain and the
  TLS listener. A TLS handshake must finish within 10 s. Both listeners now run on axum-server, and `hyper-util` is a
  direct dependency (same locked version) for the timer ([P2P-AI-Gateways/docs/TLS.md](../P2P-AI-Gateways/docs/TLS.md)).
  MASTER-TODO "Rust gateway native TLS and header-read timeouts" is done.

## 2026-11-12 - TypeScript, Rust and C++ nodes answer `model_info`

### Added
- The TypeScript (`src/model_info.ts`), Rust (`src/model_info.rs`) and C++ (`src/model_info.cpp`) nodes answer
  `model_info` and list `model_info_v1`. All five nodes now give the Go gateway's `/api/show` metadata. They use the
  same allow-list, the `run_inference` policy, at most two at once, and a 10 s / 4 MiB bound on the backend call. The
  HTTP clients take an answer limit: TypeScript `Http.json(limit)`, Rust `Client::json_limit`, C++
  `HttpClient::call(limit)`. `scripts/embed_e2e.py` expects metadata from every node.

## 2026-11-12 - Python node answers `model_info` (NODE-SPEC 3.2 "Model metadata")

### Added
- Python node: the `model_info` command and the feature `model_info_v1` (`p2pnode/model_info.py`), with the Go node's
  allow-list, the `run_inference` policy, at most two at once and a 4 MiB / 10 s bound on the backend's `/api/show`.
  `Http.json` takes an optional `limit`. `scripts/embed_e2e.py` expects metadata from the Python node too.

## 2026-11-12 - Windows VM: no VNC server, deny-by-default settings

### Fixed
- `deploy/volunteer/windows/p2p-windows-entry.sh`: QEMU's VNC server is off (`DISPLAY=disabled`); it listened on
  every address of the VM container with no password. dockur's entry now runs with `env -i` and only the checked
  and forced settings, so no other dockur variable reaches QEMU; a foreign `http_proxy` in prepare mode is refused
  ([files/windows-vm-oem.md](files/windows-vm-oem.md), [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md)).

### Changed
- [features/volunteer-windows-vm.md](features/volunteer-windows-vm.md): Docker Desktop on Windows 11 gives
  containers KVM only where its WSL 2 engine exposes `/dev/kvm`; the project's test PC does not.

## 2026-11-12 - Model metadata from attached nodes (`/api/show`)

### Added
- NODE-SPEC 3.2 "Model metadata": the `model_info{request_id, model_digest, origin?}` command and the capabilities
  feature `model_info_v1`. The Go node answers it with an allow-listed record of its backend's `/api/show` (details,
  a few numeric `model_info` fields such as the context length, and capabilities).
- Go gateway: `POST /api/show` asks up to two attached nodes that list `model_info_v1` when its own Ollama does not
  have the model, checks the record again and caches it per digest for 10 minutes
  ([features/gateway-api-routes.md](features/gateway-api-routes.md) section 2.5).
- `deploy/mock_ollama.py` answers `POST /api/show`; `scripts/embed_e2e.py` checks `/api/show`
  ([commands/embed-e2e.md](commands/embed-e2e.md)).

## 2026-11-12 - Windows VM release, part 1: the VM frame

### Added
- The "with Windows" release's Windows VM ([features/volunteer-windows-vm.md](features/volunteer-windows-vm.md)):
  `deploy/Dockerfile.windows-vm` (dockur/windows 6.06 pinned by digest, plus the project's entry wrapper and
  first-logon script, [files/windows-vm-oem.md](files/windows-vm-oem.md)) and `deploy/volunteer/compose.windows.yml`
  (profiles `windows-prepare`, `windows`, `probe-windows-prep`; networks `win_prep`, `win_internal`, `win_out`;
  secret `windows_password`) ([configuration/volunteer-compose.md](configuration/volunteer-compose.md)).
- `setup.sh --windows` with `--windows-version`, `--windows-ram`, `--windows-cpus`, `--windows-disk` and
  `--windows-prepare-minutes`: checks KVM and memory before writing anything and stops with exit 2 and the steps to
  turn KVM on; prepares the VM once through the Microsoft-only proxy; then runs it isolated
  ([commands/volunteer-setup.md](commands/volunteer-setup.md)).
- Probes `probe-windows` and `probe-windows-prep` ([commands/isolation-probe.md](commands/isolation-probe.md)).

### Changed
- `p2pegress`: `P2P_EGRESS_MAX_CONN_S` allows up to 14400 seconds (was 900), for the Windows ISO download
  ([commands/p2pegress.md](commands/p2pegress.md)); new `main_test.go`.
- `scripts/compose-hardening-check.py`: per-service capability allow-list (`SETUID`, `SETGID` for the VM services),
  a devices check (`/dev/kfd`, `/dev/dri`, and `/dev/kvm` for the VM services only) and read-write entries for the VM
  services ([commands/compose-hardening-check.md](commands/compose-hardening-check.md)).
- [features/compose-broker.md](features/compose-broker.md): PC run rd27 shows `compose_up_test` through the gateway
  on the PC's Docker Desktop.

## 2026-11-12 - Client e2e download check on Windows

### Fixed
- `scripts/client_sdk_e2e.py`: the `p2pai files download` check compares the bytes everywhere and the 0600 mode only
  off Windows, where NTFS has no POSIX mode bits (PC run rd27 failed that one check)
  ([commands/client-sdk-e2e.md](commands/client-sdk-e2e.md)).

## 2026-11-12 - Python client library

### Added
- `P2P-AI-Clients/Python`: the Python client `p2pai` (standard library only, Python 3.9+): models, chat (whole and as
  an iterator of stream chunks), embeddings, usage, jobs, files, projects, sandbox runs and `raw`, with the same
  transport rules as the Go and TypeScript libraries ([features/client-sdk-python.md](features/client-sdk-python.md)).
- `scripts/client_sdk_e2e.py --client python` (`tests/e2e_driver.py`) ([commands/client-sdk-e2e.md](commands/client-sdk-e2e.md)).

### Changed
- `scripts/test-all.sh` / `.ps1`: a "Clients Python" step; `ci-cd.yml`: the package in the Python matrix and in the
  Bandit scan. MASTER-TODO "Clients: CLI, SDKs" is done.

## 2026-11-12 - TypeScript client library

### Added
- `P2P-AI-Clients/TypeScript`: the TypeScript client `p2pai-client` for Node.js 20+, with no runtime dependencies
  (models, chat whole and as an async iterator of stream chunks, embeddings, usage, jobs, files, projects, sandbox runs,
  `raw`), the same transport rules as the Go library ([features/client-sdk-typescript.md](features/client-sdk-typescript.md)).
- `scripts/client_sdk_e2e.py --client typescript`: the same end-to-end calls through the TypeScript library
  (`test/e2e_driver.ts`) ([commands/client-sdk-e2e.md](commands/client-sdk-e2e.md)).

### Changed
- `scripts/test-all.sh` / `.ps1`: a "Clients TS" step; `ci-cd.yml`: the package in the TypeScript matrix and the
  `npm audit` loop.

## 2026-11-12 - Go client library and the p2pai CLI

### Added
- `P2P-AI-Clients/Go`: the Go client library `p2pai` (standard library only) for chat (whole and streamed over SSE),
  models, embeddings, usage, job progress, files, projects and sandbox runs, plus `Raw` for other `/v1` routes
  ([features/client-sdk-go.md](features/client-sdk-go.md)).
- `p2pai`, the command-line client built on it: `health`, `models`, `chat`, `embed`, `usage`, `job`, `files`,
  `projects`, `run`, `version`; the key comes from a file or `P2P_AI_KEY`, never from a flag
  ([commands/p2pai.md](commands/p2pai.md)).
- `scripts/client_sdk_e2e.py`: the CLI against a real Go gateway and Go node over TLS with a CA made per run
  ([commands/client-sdk-e2e.md](commands/client-sdk-e2e.md)).
- `P2P-AI-Clients/README.md`, and the folder in the README map and the documentation bundle.

### Changed
- `scripts/test-all.sh` / `.ps1`: a "Clients Go" step; `ci-cd.yml`: the module in the Go matrix, govulncheck and
  gosec (with the SAST gate).

## 2026-11-12 - Compose tests from the gateway: `compose_up_test` and `setup.sh --docker-tests`

Requested by Pheonix (2026-11-11 and 2026-11-12: Docker compose tests on volunteer machines, secured and isolated,
no access to the volunteer's files or LAN). Design part B, step 5, gateway half.

### Added
- Go gateway: toolkit `compose-test` 0.1.0 (new kind `compose`) with the tool `compose_up_test {path, check?,
  timeout_s?}`: reads the project's compose file from the copy, makes it safe exactly as `compose_check` does, and
  sends the signed `compose_up_test` command to an approved node at the caller's trust level whose compose broker
  reported network `none` and a usable engine; one test per node; `timeout_s` lowered to the node's limit; the answer
  has the outcome, each service's state, exit code and log tail, the check's output, the sanitizer's findings and a
  notice, all as untrusted data ([features/compose-broker.md](features/compose-broker.md)).
- `GATEWAY_COMPOSE_TESTS` (default `false`; needs `GATEWAY_NODE_LISTEN`, `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC`),
  in the admin wizard schema and the gateway compose files
  ([configuration/gateway-compose.md](configuration/gateway-compose.md)).
- `deploy/toolkits/compose-test.json` registry entry; the registry test now knows the `compose` kind and allows exec
  tools only in sandbox and compose toolkits ([files/mcp-toolkits.md](files/mcp-toolkits.md)).
- `deploy/volunteer/setup.sh --docker-tests`: checks for a Linux engine 26.0 or later, builds the broker image, reads
  the socket's group with `p2pcompose --socket-gid`, writes the overlay into `.env`, and with `--dev-tools` turns the
  tool on for the own gateway ([commands/volunteer-setup.md](commands/volunteer-setup.md)).
- `scripts/volunteer_stack_check.py --compose` and `scripts/volunteer_stack_e2e.sh --docker-tests`: compose tests
  through the gateway's HTTPS API, end to end ([commands/volunteer-stack-check.md](commands/volunteer-stack-check.md)).

### Changed
- Agent runs: every `compose_up_test` call waits for the run owner; Autopilot's Auto-approve never approves one,
  with its guard on or off. MCP sessions do not get the tool.
- `compose-lab` manifest text: running the safe file is the `compose-test` toolkit, no longer "planned".

## 2026-11-12 - Root docker-compose.yml: the sandbox runner (profile sandbox)

### Added
- `docker-compose.yml`: the `sandbox` service (profile `sandbox`, off by default) with the same hardening as in
  `deploy/compose.yml`, the `sandbox_sock` volume, `P2P_NODE_SANDBOX_SOCKET` on `p2p-node` and `GATEWAY_EXEC` /
  `GATEWAY_RUN_PROBE` on the gateway (defaults `off` and `on`, so nothing changes unless asked for)
  ([configuration/docker-compose.md](configuration/docker-compose.md)).

## 2026-11-12 - Sandbox runner: /dev/shm emptied after every job

### Changed
- `p2psandbox` empties `/dev/shm` after every job and session (when it is PID 1), the one place outside its workspace a
  confined job may write, so nothing written there reaches the next job
  ([features/sandbox-runner.md](features/sandbox-runner.md#job-confinement)).

## 2026-11-12 - Hub mode: the discovery directory in the Compose test (slice 7j, part 2)

### Added
- `deploy/compose.hub-site.yml`: the discovery directory (`p2p-ai/directory:dev`) with its own TLS leaf; the site
  signs an advertisement and publishes it there every 60 s ([configuration/compose-hub-site.md](configuration/compose-hub-site.md)).
- `deploy/smoke_hub_site.py`: seven directory checks (verified HTTPS, the site's signed advertisement and endpoints,
  a changed copy refused, a non-JSON post refused); the site phase now has 23 checks
  ([commands/p2p-docker-hub-site.md](commands/p2p-docker-hub-site.md)).
- `deploy/fed_init.py`: optional `FED_INIT_DIRECTORY_OUT` for the directory's certificate (name `directory`).

### Changed
- `deploy/Dockerfile.node`: a `/dirtls` directory owned by UID 10001.

## 2026-11-12 - Sandbox runner: Landlock job confinement

Platform roadmap phase 3 follow-up ("a separate UID per job, so a job cannot touch the runner").

### Added
- Job confinement in `p2psandbox` (`internal/sandbox/confine.go`, `confine_linux.go`): every job step and session
  process starts through the runner's Landlock helper mode, so it may write only beneath its own workspace (plus
  existing files under `/dev` and `/dev/shm`). No capability is needed. `P2P_SANDBOX_CONFINE=auto|require|off`
  (default `auto`); `GET /v1/sandbox/info` reports `confinement` and `landlock_abi`
  ([features/sandbox-runner.md](features/sandbox-runner.md#job-confinement), [commands/p2psandbox.md](commands/p2psandbox.md)).
- `TestConfineE2E` in `scripts/sandbox-session-e2e.sh` ([commands/sandbox-session-e2e.md](commands/sandbox-session-e2e.md)).

### Fixed
- `Harden` set `no_new_privs` on one thread of the runner only; it now sets it on every thread.

## 2026-11-12 - Discovery directory image and direct HTTPS

### Added
- `deploy/Dockerfile.directory`: the discovery directory image. It uses the pinned Debian 13 Node base, runs as uid 10001,
  needs no writable path, and has no package manager ([files/directory-image.md](files/directory-image.md)).
- `DIRECTORY_TLS_CERT` and `DIRECTORY_TLS_KEY`: the directory can serve HTTPS itself (TLS 1.2 or newer).
- `scripts/directory-image-smoke.sh`: a hardened smoke test of the image.

## 2026-11-12 - Hub mode: Federation Hub site Compose test (slice 7j)

Platform roadmap slice 7j ([features/federation-design.md](features/federation-design.md) section 9.6).

### Added
- `deploy/compose.hub-site.yml`: a test overlay that adds the Federation Hub site (`p2p-ai/site:dev`,
  `deploy/Dockerfile.site`) to the federation test stack, with its own TLS certificate, a monitor key, a pool user key
  and (test only) the hub admin key for cluster changes ([configuration/compose-hub-site.md](configuration/compose-hub-site.md)).
- `deploy/smoke_hub_site.py`: phases `site-setup` (the hub makes the site's keys; the monitor key cannot write) and
  `site` (the site's hub view with `kind`, `gateways` and `depth`, placement, what-if, a cluster made and a member
  moved through the site, a project chat answered by the hub's pool, no project pseudonym in the hub's admin answers).
- `scripts/p2p.py docker-hub-site` ([commands/p2p-docker-hub-site.md](commands/p2p-docker-hub-site.md)): runs the
  stack end to end, 48 checks.
- `deploy/fed_init.py`: optional `FED_INIT_SITE_OUT`, the site's key and certificate (name `site`) from the run's CA.

### Changed
- `deploy/Dockerfile.node`: a `/site` directory owned by UID 10001 and `smoke_hub_site.py` in the test-tools image.
- `scripts/compose-hardening-check.py`: `SITE_ADMIN_KEY` is a placeholder variable for `--placeholders`.

## 2026-11-12 - Compose broker: extra probe addresses for the isolation test

### Added
- `P2P_COMPOSE_IT_PROBE_URLS` (test only) for `TestEngineStackIsolated`: addresses the test stack must not reach, such
  as the LAN router and the PC's own LAN address on Docker Desktop, where the engine runs in a VM
  ([commands/p2pcompose.md](commands/p2pcompose.md), "Tests"). Only `http://IPv4[:port][/path]`, at most 16 (the URLs
  go into a shell script inside the test container, CWE-78).

### Fixed
- The engine tests printed the pointer of an optional exit code in their log instead of the number.

## 2026-11-12 - Compose broker: Docker compose tests on the volunteer's engine (node half)

Requested by Pheonix (2026-11-11, compose tests on volunteer nodes without access to their files or LAN; decided: the
volunteer's own engine behind a broker). Design part B, step 5.

### Added
- `p2pcompose` (`P2P-AI-Nodes/Go/cmd/p2pcompose/`, `internal/composebroker/`): the compose broker. It verifies the
  gateway's Ed25519 envelope itself, checks the document again with the gateway's allow-list (`policy.go`, a copy kept
  equal by `TestPolicyMatchesGateway`), builds every Engine API object itself, pulls images anonymously from the
  volunteer's registries and runs them by image ID, makes internal networks without a host address (checked after
  creation) and tmpfs volumes, starts services in `depends_on` order, runs one check (exec, exit code or "all up"),
  reports states, exit codes and bounded logs, and removes everything by label; a sweep at start. Limits for
  services, memory, CPU, disk, images, volumes and time. Flags `--check`, `--healthcheck`, `--socket-gid`,
  `--version` ([commands/p2pcompose.md](commands/p2pcompose.md)).
- `deploy/Dockerfile.compose-broker`: static binary on `scratch`, user 10007.
- Go node: `compose_socket` (`P2P_NODE_COMPOSE_SOCKET` in the image entrypoint) and command `compose_up_test`,
  forwarded unchanged to the broker after the node's mode and origin rules, one at a time, only to a broker that
  reports network `none` and a usable engine; capabilities record `compose` (NODE-SPEC sections 3, 3.2, 10).
- `deploy/volunteer/compose.docker-tests.yml` (profile `docker-tests`): the broker with no network, a read-only root,
  no capabilities, its socket on a tmpfs volume only the node's group can open, and the engine socket.
- `scripts/compose-hardening-check.py`: `DOCKER_SOCKET_ALLOWLIST` (`compose-broker` may mount the socket, only with
  `network_mode: none`), `--helper-image` and a host `/proc` fallback for `scratch` images in running mode.
- Docs: [features/compose-broker.md](features/compose-broker.md), [commands/p2pcompose.md](commands/p2pcompose.md),
  "Docker tests overlay" in [configuration/volunteer-compose.md](configuration/volunteer-compose.md), registries in
  [files/compose-allowlist.md](files/compose-allowlist.md).

### Changed
- Gateway `compose_policy.go`: the sanitizer keeps its own `security_opt: ["no-new-privileges:true"]`, so a second
  pass over a sanitized document is `safe` and unchanged (the broker's check).

## 2026-11-12 - Federation Hub site image

### Added
- `deploy/Dockerfile.site`: the image of the decentralized gateway with the web app. It uses the pinned Debian 13 Node
  base and OS packages upgraded from the APT snapshot, runs as uid 10001 with state under `/data`, and has no package
  manager ([files/site-image.md](files/site-image.md)).
- `scripts/site-image-smoke.sh`: a hardened smoke test of the image ([commands/site-image-smoke.md](commands/site-image-smoke.md)).

## 2026-11-12 - Federation Hub site: pool requests (slice 7i)

### Added
- `DGW_HUB_POOL` (`off` | `fallback` | `always`), `DGW_HUB_USER_KEY_FILE` and `DGW_HUB_PROJECT_SECRET_FILE` on the
  decentralized gateway: project chats answered by the federation hub's pool as a hub user, with `X-P2P-Project`
  (HMAC-SHA256 pseudonym of the project id) and `X-P2P-Trust`; answers marked `X-P2P-Route: hub-pool`
  (`decentralized/gateway/src/hub_pool.ts`).
- Admin > Project placement says whether project chats use the hub's pool.
- Network map and hub view show child hubs (kind `hub`, with gateways and depth) from nested hubs (slice 7g).

### Changed
- `interop-go-hub.mjs` answers a site project chat through the real Go hub's pool and checks the hub counts its
  pseudonym, never its id.

## 2026-11-12 - Federation Hub: nested hubs (gateways of gateways, slice 7g) and the project cluster pin

### Added
- Go gateway (`federation_nested.go`): a gateway may be a Federation Hub and a member of another hub at once. Its
  capacity record adds `gateways`, `depth` and `kind`, sent only to a hub whose hello answer lists `nested_v1`;
  every `fed_infer` to a nested-aware member carries `hub_path`. A hub refuses work that crossed it or four hubs
  (`federation_loop`), never joins itself, and does not route a member deeper than 3.
- The hub's hello answer lists `features: ["nested_v1"]`.
- `X-P2P-Project-Cluster` on a hub: the web admin's cluster pin for a project (one value, empty or a cluster name).
- Tests: `TestNestedHubsThreeLevels` (root, child hub, grandchild over TLS: record facts, `hub_path` [root, child],
  the answer, loops, self-join), `TestNestedHubDepthAndRecords`, `TestParseHubPath`, `TestHubPlacementPin`.

### Changed
- `GATEWAY_FEDERATION=on` together with `GATEWAY_FEDERATION_HUB=on` is now accepted (it was refused); the member key
  and token files must differ from the hub key and members files.
- The members list and placement view take `kind`, `gateways` and `depth` from a nested-aware member's record.

### Fixed
- `/v1/models` on a hub and a hub-member's capacity record now list models served only by federation members: the
  catalog no longer applies the local memory check to member entries, matching routing (`api_models.go`).
- Test helper: the raw member verifies commands with its own hub's id (it had `hub-1` fixed).

## 2026-11-12 - Federation Hub site: project placement (slice 7h, part 2)

### Added
- `decentralized/protocol/src/placement.ts`: TypeScript mirror of the hub's placement function (federation-design.md
  9.4), checked against every case of `decentralized/protocol/vectors/placement.json`.
- Admin > **Project placement** in the decentralized web app: the hub's active projects per member gateway (slots,
  reliability, power, projects), and a "what if" for another number of projects.
- `GET /v1/admin/hub/what-if?projects=N` on the decentralized gateway (operator only, N 1-2000, advice only).

### Changed
- `GET /v1/admin/hub` also returns the hub's `placement` summary (counts only, never pseudonyms; `null` on an older hub).
- `interop-go-hub.mjs` sends `X-P2P-Project` with its chat and checks the real hub's placement and the what-if view.

## 2026-11-12 - PC follow-ups: CA bundle in the browser image, Git Bash in the token test

Reported by the PC test thread (runs rd21 and rd22).

### Fixed
- `deploy/Dockerfile.web` target `browser`: `p2pweb` had no CA bundle (the slim Debian base has none), so every
  https `web_fetch` in the browser image failed certificate verification and ended as `unreachable`; `web_browse`
  was not affected (Chromium has its own root store). The image now gets the same `/etc/ssl/certs/ca-certificates.crt`
  as the default runner image, from the pinned Go build image.
- `scripts/test_shell_regex_bounds.py` ran plain `bash`, which on Windows can be the WSL launcher. It now uses
  `P2P_TEST_BASH`, else Git Bash on Windows, else `bash` on `PATH`, never `System32\bash.exe`.

## 2026-11-12 - Federation Hub: project placement and the placement view (slice 7f)

### Added
- Go gateway (`federation_hub_place.go`): the hub balances projects over its members' pooled power with weighted
  rendezvous hashing (federation-design.md section 9.4). A chat request to a hub may carry `X-P2P-Project` (the
  site's 32-hex project pseudonym); the hub tries that project's placed members first and keeps every other member as
  the fallback. Gateways without the hub ignore the header.
- `GET /v1/admin/federation/placement` (admin, monitor): projects, pool power, share per project, gateways per
  project and per-member counts. Never a pseudonym.
- `decentralized/protocol/vectors/placement.json`: eight placement cases (the worked example with 4, 12 and 1
  projects, a cluster pin, the k_min and k_max bounds, an empty pool) for the Go hub and the site's TypeScript mirror.
- Tests: `TestPlacementVectors`, `TestPlacementWorkedExample`, `TestHubProjectsSet`, `TestHubProjectHeader`,
  `TestHubPlacementRouting` (placed member first, fallback when both placed members are busy, no pseudonym in any
  admin answer or log), `TestHubPlacementViewBound`, `TestHubPlacementTrust`.
- Docs: [features/federation-hub.md](features/federation-hub.md) section 2.7, federation-design.md 9.4 to 9.6, the
  API index, decentralized-protocol.md.

### Changed
- `TestHubMonitorKeyReadsOnlyFourRoutes` now expects 200 on the placement route.

## 2026-11-12 - Federation Hub site: gateway clusters (slice 7h, part 1)

### Added
- Admin > **Gateway clusters** in the decentralized web app: the hub's clusters with their member gateways; with
  `DGW_HUB_ADMIN_KEY_FILE` the web admin creates, renames and deletes clusters and moves member gateways between them.
- Decentralized gateway routes `POST /v1/admin/hub/clusters`, `PATCH|DELETE /v1/admin/hub/clusters/{name}` and
  `POST /v1/admin/hub/members/cluster` (operator only, re-validated, audited), sent to the hub with the admin key.
- Setting `DGW_HUB_ADMIN_KEY_FILE` (optional; reads keep using the monitor key).

### Changed
- `GET /v1/admin/hub` also returns `clusters`, `can_edit_clusters` and the hub's 7e member fields (`kind`, `cluster`,
  `gateways`, `depth`, the hub's own reliability). The network map groups member gateways under their clusters.
- `interop-go-hub.mjs` now uses a real monitor key (and checks the hub refuses it for admin changes), and creates,
  relabels and joins a cluster through the site against the real Go hub.

## 2026-11-12 - Federation Hub: clusters, the monitor key role and the extended members list (slice 7e)

### Added
- Go gateway (`federation_hub_clusters.go`): API keys with role `monitor` may call `GET` on exactly
  `/v1/admin/federation/hub`, `/members`, `/clusters` and `/placement`; every other route answers 403. This is the
  read-only key the Federation Hub site keeps on its server.
- Clusters of member gateways: `GET` and `POST /v1/admin/federation/clusters`, `PATCH` and `DELETE
  /v1/admin/federation/clusters/{name}`, `POST /v1/admin/federation/members/cluster`. Saved in the members file;
  at most 64, names `^[a-z0-9][a-z0-9-]{0,31}$`, only empty clusters can be deleted.
- `GATEWAY_FEDERATION_HUB_OPEN_CLUSTER` (default `volunteers`, `none` = off): the cluster open-joined members go into.
- The members list adds `cluster`, `kind`, `gateways`, `depth` and `reliability` (24-hour window).
- Docs: [features/federation-hub.md](features/federation-hub.md) section 2.6, the members file page, the API index,
  public-consume.md and federation-design.md section 9.

## 2026-11-12 - setup.sh: the enrollment token check works in Git Bash

Reported by the PC test thread (remote-mode check rd20 on Windows).

### Fixed
- `deploy/volunteer/setup.sh` stopped with exit 2 for every enrollment token in Git Bash ("invalid repetition
  count(s)"): the pattern `^[!-~]{16,512}$` has a bound over 255, which Git Bash and musl refuse (POSIX only
  guarantees `RE_DUP_MAX` 255). The 16-512 length is now checked with `${#token}` and the characters with
  `^[!-~]+$` (`token_ok`); the rule is the same.

### Added
- `scripts/test_shell_regex_bounds.py`: fails when a shell script in `deploy/` or `scripts/` uses a regex repeat
  bound over 255, and checks `token_ok` with short, long, 512-character and space-holding tokens.

## 2026-11-12 - C++ node answers `embed`: embeddings on all five nodes (NODE-SPEC 3.2)

### Added
- C++ node (`src/embed.cpp`): the `embed` command under the `run_inference` policy, as a counted job on a job thread
  with a 120 s backend timeout, and `features: ["embed_v1"]` in capabilities. Same bounds and answer checks as the
  other four nodes; 4 integration tests in `tests/integration.cpp`. `scripts/embed_e2e.py --node cpp` passes, so every
  node of the network can now serve `/v1/embeddings`, `/api/embed`, `/api/embeddings` and the context pool's dense
  retrieval through the Go gateway.
- Test mock Ollama (`tests/integration.cpp`): `/api/embed`, with knobs for an invalid or failing backend.

## 2026-11-12 - web_browse: the Playwright container of the all-in-one stack

Requested by Pheonix on 2026-11-12 (keep the Playwright container in the all-in-one volunteer stack).

### Added
- `web_browse` in the toolkit `web` 0.2.0 ([features/web-browse.md](features/web-browse.md)): one public page opened in
  a volunteer node's headless browser, up to 8 allow-listed steps (`click`, `hover`, `type`, `press`, `select`, `wait`,
  `back`) on element references, and the page back as an accessibility snapshot (untrusted text). Gateway:
  `net_browse.go`; only nodes whose `net` record lists `web_browse` with a valid `browser` record get a job. Registry
  approval `new_host_or_input`: in agent runs a call that types or selects waits for the owner, even on a listed host.
- Web runner `p2pweb` 0.2.0: `POST /v1/web/browse` with Playwright MCP 0.0.83 and Debian's Chromium, a new browser and
  temporary HOME per job, allow-listed MCP tools only, a stop when the page leaves the site
  ([commands/p2pweb.md](commands/p2pweb.md)). Settings `P2P_WEB_BROWSER`, `P2P_WEB_BROWSER_TIMEOUT_S`,
  `P2P_WEB_BROWSER_MAX_CONCURRENT`; the probe's browser checks (`P2P_WEB_PROBE_BROWSE_URL`,
  `P2P_WEB_PROBE_BROWSE_UNTRUSTED_URL`).
- `deploy/Dockerfile.web` targets `pwmcp` and `browser` (npm tarballs pinned by SHA-256, Chromium from the Debian
  snapshot); `deploy/volunteer/compose.browser.yml` and `setup.sh --browser`
  ([configuration/volunteer-compose.md](configuration/volunteer-compose.md) "Browser overlay"); the test overlay
  `deploy/compose.egress.browser.yml`.

### Changed
- The Go node forwards `web_browse` to `/v1/web/browse` only when its runner lists `web_browse`; `browser_unavailable`
  passes through.
- The browser overlays set a default `P2P_EGRESS_BLOCK_HOSTS` (eight Google hosts Chromium calls by itself).
- The agent system note now also asks the model never to type secrets or file contents into a page.

## 2026-11-12 - remote-mode end-to-end check against a gateway on the host's LAN address

Asked for by the PC test thread (the remote-mode PC check of the gateway relay needs a gateway on the PC's own address).

### Added
- `scripts/remote_gateway_e2e.py` ([commands/remote-gateway-e2e.md](commands/remote-gateway-e2e.md)): a throw-away
  native Go gateway (admin API on 127.0.0.1, node port on one private LAN address, test CA, approval on), `setup.sh`'s
  refusals (private URL without `--gateway-on-lan`, loopback, plain http), `setup.sh --gateway-on-lan --mock-ollama`
  with its probes, attach, approval, a chat, the relay's `kind=relay ... outcome=ok` line, a node restart, and a
  CONNECT probe from `relay_internal` that only the gateway's node port passes. Works with Docker Desktop and Git Bash
  on Windows as well as Linux. Unit tests: `scripts/test_remote_gateway_e2e.py`.

## 2026-11-12 - Rust node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- Rust node (`src/embed.rs`): the `embed` command under the `run_inference` policy, as a counted job on its own
  thread with a 120 s backend timeout, and `features: ["embed_v1"]` in capabilities. Same bounds and answer checks as
  the Go, Python and TypeScript nodes; 4 integration tests in `tests/integration.rs` and 2 unit tests in
  `src/embed.rs`. `scripts/embed_e2e.py --node rust` passes.
- Test mock Ollama (`tests/integration.rs`): `/api/embed`, with knobs for an invalid or failing backend.

## 2026-11-12 - TypeScript node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- TypeScript node (`src/embed.ts`): the `embed` command under the `run_inference` policy, as a counted job answered
  in the background with a 120 s backend idle limit, and `features: ["embed_v1"]` in capabilities. Same bounds and
  answer checks as the Go and Python nodes; 26 cases in `test/embed.test.ts`. `scripts/embed_e2e.py --node
  typescript` passes.
- Test mock Ollama (`test/mocks.ts`): `/api/embed`, with knobs for an invalid or failing backend.

## 2026-11-12 - Python node answers `embed` (NODE-SPEC 3.2 "Embeddings")

### Added
- Python node (`p2pnode/embed.py`): the `embed` command under the `run_inference` policy, as a counted job off the
  heartbeat loop with a 120 s backend idle limit, and `features: ["embed_v1"]` in capabilities. Same bounds and
  answer checks as the Go node; 23 cases in `tests/test_embed.py`. `scripts/embed_e2e.py --node python` passes.
- Test mock Ollama (`tests/mocks.py`): `/api/embed`, with knobs for an invalid or failing backend.

## 2026-11-12 - Embeddings on attached nodes (NODE-SPEC `embed`, Go node and Go gateway)

### Added
- NODE-SPEC 3.2 "Embeddings": the signed `embed{request_id, model_digest, input[], truncate?, dimensions?,
  options?{context_tokens}, origin?}` command and the capabilities `features` list with `embed_v1`.
- Go node (`P2P-AI-Nodes/Go/internal/node/embed.go`): `embed` under the same policy as `run_inference`, counted as a
  job, off the heartbeat loop with a 120 s backend deadline; answers `{dims, vectors_b64[], prompt_eval_count}`
  (little-endian float32, base64).
- Go gateway (`node_embed.go`): `/v1/embeddings`, `/api/embed`, `/api/embeddings` and the context pool's dense retrieval
  use attached nodes that list `embed_v1`; the catalog's `p2p.embeddings` counts them
  ([features/gateway-api-routes.md](features/gateway-api-routes.md) section 2.4).
- `scripts/embed_e2e.py` ([commands/embed-e2e.md](commands/embed-e2e.md)) and `/api/embed` in the test-only
  `deploy/mock_ollama.py`.

### Changed
- `api_embeddings.go`: an attached node that answers busy (`resource_exhausted`) or refuses for its own policy is
  skipped without counting a failure.

## 2026-11-12 - Federation Hub design and the network map (maintainer decisions O1-O4)

### Added
- [features/network-map.md](features/network-map.md): the whole network from the Federation Hub site down to hubs,
  clusters, gateways, the five node types and each node's services, with the trust level and what travels on every link.
- [features/federation-design.md](features/federation-design.md) section 9: the Federation Hub as the public network's
  website (site-to-hub links with a read-only monitor key), nested hubs with a depth limit and loop check, clusters,
  and project placement as a pure function with a worked example; slices 7e to 7j split between the hub and the site.
- ADR-024 in [DECISIONS.md](DECISIONS.md).

### Changed
- federation-design.md section 8: the four questions are answered (O1 hub with the decentralized network in hub mode,
  O2 the decentralized web frontend is the Federation Hub, O3 `trusted` stays the default, O4 no default hub).

### Fixed
- federation-design.md: the sequence diagram did not render (a `;` inside a message ends a Mermaid statement).

## 2026-11-12 - decentralized site as Federation Hub: network map

### Added
- Admin > **Network map** in the decentralized web app: one tree from the federation hub through its member gateways down to this gateway's nodes, plus the other gateways found through discovery. Works with no hub (this gateway only), as a hub member (`DGW_FEDERATION`) and with the hub's full member list.
- `GET /v1/admin/hub` on the decentralized gateway with settings `DGW_HUB_ADMIN_URL`, `DGW_HUB_MONITOR_KEY_FILE`, `DGW_HUB_CA_FILE`: reads the Go federation hub's member list server-side and passes only allow-listed fields.
- `check-hub` (`interop-go-hub.mjs`) now also proves the member reads the real Go hub's member list and finds itself in it.

## 2026-11-12 - Desktop Commander's tools in the sandbox: bundle `desktop-commander`

Requested by Pheonix on 2026-11-12 (Desktop Commander in each environment of the all-in-one volunteer stack).

### Added
- Tool bundle `desktop-commander` 0.1.0 for agent runs ([features/tool-bundles.md](features/tool-bundles.md) section
  1.1): the 16 sandbox and workspace tools that cover Desktop Commander's terminal, process, file and search tools
  (`process_start` ... `session_close`, `read_file`, `write_file`, `replace_in_file`, `find_files`, `search_text` and
  more), with a note mapping Desktop Commander's tool names to ours. Same gates and approvals as any run tool; the
  Desktop Commander names are not accepted as tool names. Listed by `GET /v1/agents/bundles`.

### Changed
- Docs: the upstream Desktop Commander server (0.3.1, MIT) was checked and is not bundled yet (650 npm packages,
  2 high and 4 moderate advisories); [features/volunteer-all-in-one.md](features/volunteer-all-in-one.md),
  [features/node-net-compose-desktop-design.md](features/node-net-compose-desktop-design.md) section C and
  [features/tool-capability-plan.md](features/tool-capability-plan.md) say where Desktop Commander's tools come from.

## 2026-11-12 - gateway relay: the all-in-one stack's remote-mode node has no route to the LAN

### Added
- `p2pegress` mode `gateway`, the **gateway relay** ([features/egress-proxy.md](features/egress-proxy.md) section 2.1,
  [commands/p2pegress.md](commands/p2pegress.md)): a CONNECT-only relay to 1-8 exact `host:port` targets
  (`P2P_EGRESS_GATEWAY_TARGETS`). Public addresses only, or private ones with `P2P_EGRESS_GATEWAY_ALLOW_PRIVATE=1`;
  loopback, link-local and cloud metadata never. Tunnels per minute (120), at once (16) and an idle timeout
  (`P2P_EGRESS_IDLE_S`, 300 s) are limited; TLS stays end to end.
- Go node setting `gateway_proxy` (NODE-SPEC section 10) and entrypoint variable `P2P_NODE_GATEWAY_PROXY`
  ([commands/node-entrypoint.md](commands/node-entrypoint.md)): the gateway connection goes as a CONNECT tunnel
  through that relay. Needs an https `gateway_url` and a fixed gateway; never taken from `HTTP(S)_PROXY`.
- `deploy/volunteer/setup.sh --gateway-on-lan` for a gateway on a private address (LAN, VPN, this host), and
  `probe-relay` on the new `relay_internal` network ([commands/volunteer-setup.md](commands/volunteer-setup.md)).
- Comparison harness: layout B asks the relay for tunnels it must refuse (`relay.json`, a row in `compare.md`),
  and every layout's container logs are kept in the output folder ([commands/volunteer-compare.md](commands/volunteer-compare.md)).

### Changed
- `deploy/volunteer/compose.remote-gateway.yml`: the node no longer joins the outbound bridge `gateway_egress`. It
  joins `relay_internal` (internal, no host address), and the new `gateway-relay` service is the only container on
  `gateway_egress` ([configuration/volunteer-compose.md](configuration/volunteer-compose.md), keys
  `P2P_RELAY_TARGETS`, `P2P_RELAY_ALLOW_PRIVATE`, `P2P_RELAY_RATE_PER_MIN`, `P2P_RELAY_MAX_CONNS`, `P2P_RELAY_IDLE_S`).
- `setup.sh` remote mode writes the relay target from `--gateway-url` (port 443 when none), refuses a loopback or
  link-local gateway, and needs `--gateway-on-lan` for a private address (exit 2 otherwise).

## 2026-11-12 - End-to-end check: a node stays routable during a model download

### Added
- `scripts/pull_heartbeat_e2e.py` ([commands/pull-heartbeat-e2e.md](commands/pull-heartbeat-e2e.md)): real Go gateway, a real node (`--node go|python|typescript|rust|cpp`), an admin `/api/pull` of a slow mock download, and `GET /v1/status` every second; the node must stay online the whole time. Go and Python pass; the old inline handling fails it.
- `deploy/mock_ollama.py`: `MOCK_OLLAMA_SLOW_PULL_S` (0-900) streams `/api/pull` progress lines 0.5 s apart (test-only).

### Changed
- `scripts/selftrain_e2e.py`: the build and node start code moved into `build()` and `node_command()` (shared with the new script); `http()` takes an optional JSON body. Behaviour unchanged.

## 2026-11-12 - instant job pickup for attached nodes (Go gateway, Go node)

### Added
- Instant pickup (NODE-SPEC section 3, chosen by Pheonix on 2026-11-12): the Go node sends `wait_ms` (its heartbeat interval, at most 10 s) with each heartbeat, and the Go gateway holds the heartbeat until a command is queued or the wait ends, then answers with `held: true`. A job now reaches the node in milliseconds instead of at its next heartbeat (up to 5 s with the default interval). The hold is capped at 10 s and a third of `GATEWAY_HEARTBEAT_TIMEOUT_SEC`, one per peer at a time, and ends when the node disconnects or the gateway stops. The node skips its sleep only after a real hold (never after an early, empty `held`), cuts a held heartbeat short at shutdown, and runs model housekeeping at most once per interval. Other nodes and gateways ignore the fields and keep polling ([api/node-port.md](api/node-port.md), [latency-roadmap.md](latency-roadmap.md)).
- `scripts/test_volunteer_compare.py`: unit tests of the comparison harness (error labels, the error-code filter, the paced sequential loop against a fake HTTPS gateway).

### Changed
- Comparison harness: an error label now carries the gateway's error code (`429 rate_limit_exceeded`, `503 no_capacity`, `502 upstream_error`), so a safety limit is told from a fault; only short lower-case codes are kept from the untrusted answer. Sequential chats start at most every 250 ms (`--seq-interval-ms`), under the per-key limit, so a fast layout measures latency and not the limit ([commands/volunteer-compare.md](commands/volunteer-compare.md)).
- Measured with the mock Ollama: a chat through an attached Go node takes about 11 ms instead of about 5 s, in every layout ([features/volunteer-all-in-one.md](features/volunteer-all-in-one.md) section 8).

### Fixed
- Go gateway: a node that had just stopped stayed routable for the whole heartbeat timeout (30 s by default), so work sent to it waited and then failed with `502 upstream_error` (found by the comparison runs: layout B ran right after layout A's node left the shared gateway). A node that closes its held heartbeat is now out of routing at once and counts as offline until its next heartbeat, and a request waiting for that node's acknowledgement fails over within about a second ([api/node-port.md](api/node-port.md)).
- `deploy/volunteer/setup.sh` on Windows: the gateway restarted with `open /tls/tls.key: permission denied` (PC run rd14), because Docker Desktop keeps the Linux modes of container-written files apart from NTFS and the Git Bash `chmod` did nothing. Setup now sets the modes inside the same locked-down container that made the certificate; the end-to-end test checks, as the gateway's user, that the server key is readable and the CA key is not ([commands/volunteer-setup.md](commands/volunteer-setup.md)).

## 2026-11-12 - C++ node keeps heartbeating during a model download

### Fixed
- C++ node: `load_model` and `unload_model` run on a model worker thread (`std::deque` + `std::condition_variable`), as in the other four nodes (NODE-SPEC 3.2 "Model commands"): in order, at most 8 waiting, stopped at shutdown with `unavailable` / `shutting down`, `reconcile` uses `std::try_to_lock`, and a model command counts as real work for idle-time self-training. The CLI calls `Node::start_model_worker()`; without it model commands run inline as before. All five nodes now keep heartbeating during a model download.

## 2026-11-12 - Rust node keeps heartbeating during a model download

### Fixed
- Rust node: `load_model` and `unload_model` run on a model worker thread, as in the Go, Python and TypeScript nodes (NODE-SPEC 3.2 "Model commands"): in order, at most 8 waiting, stopped at shutdown with `unavailable` / `shutting down`, `reconcile` uses `try_lock` and skips a round during a pull, and a model command counts as real work for idle-time self-training. The CLI starts the worker (`Node::start_model_worker`, which needs the node in an `Arc`); a `Node` used without it handles model commands inline as before. The C++ node follows.

## 2026-11-12 - TypeScript node keeps heartbeating during a model download

### Fixed
- TypeScript node: `load_model` and `unload_model` run on a background model worker, as in the Go and Python nodes: in order, at most 8 waiting (`resource_exhausted` / `model queue full`), stopped at shutdown with `unavailable` / `shutting down`. `reconcile` skips a round while a model command runs, and a model command counts as real work for idle-time self-training (NODE-SPEC 3.2 "Model commands"). The Rust and C++ nodes follow.

## 2026-11-12 - Go and Python nodes keep heartbeating during a model download

### Fixed
- Go and Python nodes ran `load_model` and `unload_model` inside the heartbeat loop. A pull that downloads for minutes stopped the heartbeats, so the gateway took the node out of routing until the download ended. Both nodes now hand model commands to one background model worker, which runs them in the order received with the policy check at their turn ([features/node-lifecycle.md](features/node-lifecycle.md) step 7).

### Changed
- NODE-SPEC 3.2 "Model commands": at most 8 model commands wait behind the running one (`resource_exhausted` / `model queue full` after that). At shutdown no queued command starts, a running pull stops at its next progress line, and both answer `unavailable` / `shutting down`. Enforcing `max_loaded_models` skips a heartbeat round while a model command runs. A running model command counts as real work for idle-time self-training. `--once` still waits for the model commands it received.
- The TypeScript, Rust and C++ nodes are unchanged so far (MASTER-TODO, features/gateway-api-routes.md section 6).

## 2026-11-12 - attached nodes: no cut-off answer returned as success; a node's own rate bucket

### Fixed
- The gateway returned a chat as `200` with missing or no text when one of an attached node's token events was lost on the way (found by the comparison runs: the per-IP limit refused some with 429). It now checks every answer against the `completed` event's `result_sha256` and, when sent, the new `token_events` count; a non-streamed answer is rebuilt from `result_gzip_b64` when possible, otherwise the job fails as a node error and the gateway may try another node.
- A node stream that failed part way (an `{"error": ...}` line, from an attached node or Ollama) ended the client's stream with a clean `done`; it now ends with an error.
- Python and TypeScript nodes did not send their last tokens when the backend's stream ended without a `done` chunk; they now send every token, each once.

### Changed
- Node port: a request with a live session token is charged to that node's own rate bucket (ten times the per-IP rate and burst) instead of the per-IP bucket it shared with API clients and other nodes on the same address.
- Go node: sends `token_events` in `completed`, and sends a non-terminal job event again after a 429 (at most 3 attempts, 0.5 s and 1 s apart). NODE-SPEC 3.3 and the retry rule describe both ([features/node-lifecycle.md](features/node-lifecycle.md), [api/node-port.md](api/node-port.md)).

## 2026-11-12 - all-in-one volunteer stack, slice 2: comparison runs; setup on Windows folders

### Added
- `scripts/volunteer_compare.sh` and `scripts/volunteer_compare.py`: today's layout (`deploy/peer-node` with a separate `deploy/gateway`) against the all-in-one node in remote mode and the all-in-one stack with its own gateway, measured by the same code: setup time, readiness, sequential and concurrent chat latency, code jobs, containers, memory, published ports and an isolation probe on each node network ([commands/volunteer-compare.md](commands/volunteer-compare.md)). Results and findings in [features/volunteer-all-in-one.md](features/volunteer-all-in-one.md) section 8.

### Fixed
- `deploy/volunteer/setup.sh` stopped on Windows (Git Bash on NTFS) at `mkdir -m`, which cannot apply a POSIX mode there (PC run rd11). Modes are now tried and skipped on Windows only; on Linux and macOS a mode that cannot be set still stops setup. `volunteer_stack_e2e.sh` skips its 0700 check on Windows and says so.

### Found (fixes follow)
- Every job waits for the next node heartbeat (about 5 s each, in every layout).
- Under concurrent load the gateway returned some chats as `200` with no text: the per-IP limit refused a node's token events and the loss went unnoticed.
- In remote mode (today's peer node and the all-in-one node with a separate gateway) the node's network reaches the LAN and the cloud metadata address.

## 2026-11-12 - all-in-one volunteer stack, slice 1 (Linux); Ollama guard host-only

### Added
- `deploy/volunteer/` (experimental): one compose file with profiles (`ollama`, `init`, `host-ollama`, `gateway`, `linux`, `web`, `probe`), overlays for NVIDIA, AMD ROCm, a remote gateway and a test-only mock Ollama, and `setup.sh`, which detects the GPU and a host Ollama, writes `.env` and owner-only secrets, makes a local CA for its own gateway (TLS on 8080 and 8090), builds, starts and checks isolation. See [features/volunteer-all-in-one.md](features/volunteer-all-in-one.md), [commands/volunteer-setup.md](commands/volunteer-setup.md), [configuration/volunteer-compose.md](configuration/volunteer-compose.md).
- `deploy/volunteer/isolation_probe.py` and the `probe-*` services: from each internal network, no default route, and metadata, public, router, LAN, `host.docker.internal` and bridge addresses unreachable ([commands/isolation-probe.md](commands/isolation-probe.md)).
- `scripts/volunteer_stack_check.py` (API, chat and code jobs over HTTPS against the stack's CA) and `scripts/volunteer_stack_e2e.sh` (setup, checks, host canary, teardown) ([commands/volunteer-stack-check.md](commands/volunteer-stack-check.md), [commands/volunteer-stack-e2e.md](commands/volunteer-stack-e2e.md)).
- Links from [dockers.md](../dockers.md) section 3, [deploy/README.md](../deploy/README.md) and [tutorial.md](../tutorial.md) part 4.

### Changed
- `ollama-guard`: new `GUARD_HOST_ONLY` (default `1`): the upstream must be `host.docker.internal`, never a LAN address. Set through `P2P_HOST_OLLAMA_HOST_ONLY` in the peer-node and root host-Ollama overlays; `0` restores the old LAN fallback ([features/host-ollama.md](features/host-ollama.md)).

### Fixed (found by the new tests)
- Internal Docker networks still gave the host an address on their bridge, so a container could reach a host service listening on all addresses. The volunteer stack's internal networks set `com.docker.network.bridge.inhibit_ipv4`, and setup fails closed when an internal network has a host address.
- `setup.sh --force` on a running stack left containers with the old certificate and keys; it now stops the stack first.

## 2026-11-12 - one tutorial, one Docker guide, an API reference for every service, and one documentation file

### Added
- [tutorial.md](../tutorial.md) at the repository root: setup and usage in 13 parts, from a first one-machine run to lending a computer, the chat website, the API, the decentralized gateway, a signed release and a first code change.
- [dockers.md](../dockers.md) at the repository root: every Docker layout in one guide (peer node, peer gateway, everything bundle, dev stacks, GPUs, sandboxes, web runner, test layouts, optional services, what each container can reach, troubleshooting).
- [docs/api/](api/README.md): a developer API reference for every route of every service (gateway, node port, node-local and deploy services, decentralized gateway and directory, web app), written for an average reader.
- `scripts/check_api_docs.py` with 15 unit tests: fails when a route in the source has no entry in `docs/api/`. 362 routes, 0 missing. See [commands/check-api-docs.md](commands/check-api-docs.md). CI runs it in the `scripts` job.
- [DOCUMENTATION.md](../DOCUMENTATION.md): every Markdown page in one file, in 11 parts, generated by `scripts/build_docs_bundle.py` (11 unit tests, `--check` for staleness). See [commands/build-docs-bundle.md](commands/build-docs-bundle.md). Marked `linguist-generated` in `.gitattributes`.
- A README for each `deploy/` stack folder (peer-node, gateway, everything, gpu, sharded, ingress, toolkits, requirements, postgres) and for `protocol/`.
- Command pages [commands/generate-env.md](commands/generate-env.md) and [commands/peer-agent.md](commands/peer-agent.md).

### Changed
- `README.md` rewritten as a map of the whole repository: what it is, a "Start here" table, how it works, a quick start, every folder and how it is secure.
- `deploy/README.md` now lists every stack and every file in the folder. No files were moved, because CI, the static analysis baseline and the project code pin their paths.
- Each project README (gateways, nodes, web, distributed, decentralized) opens with one line on how to use it, run it in Docker and call its API. Only README and spec text changed in those folders, no source code.
- `docs/tutorials/docker-environments.md`, `docs/tutorials-quickstart.md`, `docs/tutorials.md` and `docs/BEGINNERS_GUIDE.md` are now short pages that map each old section to its new place. `docs/api-reference.md`, `docs/network-api.md`, `docs/API_SPECIFICATION.md` and `docs/protocol-and-api.md` carry banners that point at `docs/api/`.
- The control-plane schema moved from `p2p-ai-model-network/protocol/` to `protocol/control/`. CI, Dependabot, `scripts/lint-all.sh` and `lint-all.ps1` use the new path. `buf lint` passes and `buf breaking` against the old folder shows no change.
- The legacy peer agent moved to `scripts/peer-agent.mjs`, and the database schema to `deploy/postgres/schema.sql`.
- Fixed broken anchors in `CONTRIBUTING.md` and `DEPLOYMENT.md`, and old paths in the specs, decisions, roadmaps and test procedures.

### Removed
- With the owner's approval: the `p2p-ai-model-network/` folder (its old server, web page and scripts were replaced by the gateways and P2P-AI-Web; its docs are kept in [history/p2p-ai-model-network/](history/p2p-ai-model-network/README.md)), and the stale root files `FINAL_SUMMARY.md`, `integration_out.txt`, `setup-p2p-network.sh` and `test_integration.py`.

### Known follow-ups
- The web project's Join page still prints `node cli/peer-agent.mjs`, and a comment in `P2P-AI-Web/TypeScript/src/lib/db.ts` names the old schema path. Both are in protected source and are left for the web project.

## 2026-11-12 - local CA certificates pass strict verifiers; session test works with a Windows openssl

### Fixed
- `ingress gencert` (`deploy/ingress/gencert.go`): the server certificate had no Authority Key Identifier, because it was signed with the CA template instead of the parsed CA certificate. Python 3.13+ (strict verification by default) and `openssl verify -x509_strict` refused it with "Missing Authority Key Identifier". The leaf now carries it, and `gencert_test.go` checks it equals the CA's Subject Key Identifier. Certificates made earlier keep working for Go, curl and browsers; delete the TLS folder and rerun setup to replace them. See [features/everything-bundle.md](features/everything-bundle.md).
- `scripts/sandbox-session-e2e.sh` under Git Bash: key generation failed on the PC (round rd9, item K) when a Windows `openssl` was first on `PATH`, because it cannot open `/tmp/...` paths. openssl paths now go through `cygpath -m`, the DER forms are written to files instead of piped, genpkey errors are shown, and the script stops if either key half is not 32 bytes. See [commands/sandbox-session-e2e.md](commands/sandbox-session-e2e.md).
- `docs/CHANGELOG.md`: removed merge-conflict markers that were committed at the top of this file; both sides are kept.

## 2026-11-12 - decentralized gateway and web app: email and password accounts

### Added
- `DGW_ACCOUNTS=on` (off by default): email and password accounts on the decentralized gateway. Each account is linked to its own user key, so quotas, usage, projects and the chat APIs work unchanged. Sign-up closed by default (`DGW_ACCOUNTS_SIGNUP`), optional two-step sign-in with an authenticator app, operator routes to create, disable and delete accounts. Settings `DGW_ACCOUNTS_FILE`, `_SIGNUP`, `_MAX`, `_MONTHLY_CAP`, `_SESSION_HOURS`. See [features/decentralized-accounts.md](features/decentralized-accounts.md).
- Web app: sign in with Email, Create account (when open) or API key; More > Account (change password, two-step sign-in); Admin > Accounts.
- `run.mjs start` turns accounts on in development (`.dev/accounts.json`), with `--signup closed|open`.
- The phone check signs up a new person, chats and opens the Account page.

## 2026-11-12 - P2P-Web works with the decentralized gateway and shows its network

### Added
- P2P-Web admin page **Decentralized network** (`/app/admin/network`, API `GET /api/gateway/network`): own nodes, other gateways with latency and reputation, recommendations, attach-a-node settings and federation state, read from a decentralized gateway. See [features/p2p-web-decentralized-network.md](features/p2p-web-decentralized-network.md).
- `node decentralized/run.mjs check-web` (`gateway/scripts/interop-p2p-web.mjs`): P2P-Web with the decentralized gateway as `GATEWAY_URL`, checked in Chromium at phone width.
- Tutorial step 6b and a P2P-Web row in `decentralized/README.md`.

## 2026-11-12 - decentralized web app: P2P-Web pages ported

### Added
- More tab (`decentralized/web/src/pages/More.tsx`): Getting started checklist with live progress, Usage for this key, Connect an app (OpenAI and Ollama endpoints, project field), Lend your computer, About.
- Admin > API keys (`AdminKeys.tsx`): create keys (role, monthly token cap) with the secret shown once, revoke with confirmation, usage per key, audit log. Uses the base gateway routes `/v1/usage`, `/v1/admin/usage`, `/v1/admin/keys`, `/v1/admin/audit`.
- Parity table in [features/decentralized-web.md](features/decentralized-web.md).

### Changed
- The bottom tab bar sizes tabs by label so five tabs fit on a 320 px phone.

## 2026-11-12 - Go node lists only the installed models it serves

### Fixed
- Go node (`internal/node/node.go`): capabilities `models` listed every installed model of a shared Ollama; it now lists only `allowed_models` (or the default catalog when empty), as the other four nodes do since #367. All five nodes now match ([`P2P-AI-Nodes/spec/NODE-SPEC.md`](../P2P-AI-Nodes/spec/NODE-SPEC.md) section 10).

### Test evidence
- Cloud: `TestSharedBackendOtherModelsAreInvisible` extended; `go test ./...` in `P2P-AI-Nodes/Go` passes. HistoryTest link in the PR.

## 2026-11-12 - Python, TypeScript, Rust and C++ nodes report only the models they serve

### Fixed
- The Python, TypeScript, Rust and C++ nodes listed every model of the local Ollama to the gateway: all installed models in capabilities `models`, and all loaded models in capabilities `loaded` and heartbeat `status.loaded`. On an Ollama shared with other programs or users, that disclosed models the node does not serve. They now see only models in `allowed_models`, or in the default catalog when that list is empty: the same set the policy serves. As in the Go node's fix (#364), the filter applies to every caller, so an owner's own model on a shared Ollama also no longer counts against `max_loaded_models`, is never unloaded by the node and no longer stops `auto_load`. Unlike the Go node, these four also filter the installed-model list `models`. [`P2P-AI-Nodes/spec/NODE-SPEC.md`](../P2P-AI-Nodes/spec/NODE-SPEC.md) section 10 says so.

### Test evidence
- Cloud: one new test per node (shared Ollama with an extra model, empty and set `allowed_models`); whole suites pass (Python 798, TypeScript 264, Rust all, C++ 137). HistoryTest links in the PR.

## 2026-11-12 - decentralized/: one run script, tutorial, and proof the original nodes and Go gateway connect

### Added
- `decentralized/run.mjs`: `setup`, `test`, `start` (gateway + web app with dev secrets in `decentralized/.dev/`), `node-config` (a `node.json` for an original node), `directory`, `check-nodes`, `check-hub`. Plain Node.js, same on Linux, macOS and Windows. See [commands/decentralized-run.md](commands/decentralized-run.md).
- Tutorial [tutorials/decentralized-quickstart.md](tutorials/decentralized-quickstart.md): build, start and sign in, attach an original node in any language, prove all nodes, join an original Go federation hub, discovery, production checklist, troubleshooting.
- A README in each part (`gateway/`, `web/`, `directory/`, `protocol/`); `decentralized/README.md` rewritten as the entry point with a table of how each original part connects.
- Directory test: the advert the original Go gateway signs (shared vector) is accepted.

### Changed
- `gateway/scripts/interop-python-node.mjs` became `interop-node.mjs <python|go|typescript|rust|cpp> [--bin path]`: the real original node in any of the five languages attaches over the signed node protocol and answers a chat. All five pass.
- `P2P-AI-Nodes/Go/.gitignore` ignores the local `p2pnode` build that the check uses.

## 2026-11-12 - C++ node: sandbox runs with inputs by reference (all five nodes now)

### Added
- C++ node (`src/sandbox.cpp`, `node.cpp`, `http.cpp`, `p2p.hpp`): `run_job` with `inputs` and `input_grant`, with the same checks and limits as the other nodes. Before any download the node checks the list: at most 256 entries and 64 MiB (checked without overflow), digests, file ids, unsigned-integer sizes and the grant shape. It downloads each file from `GET /v1/node/files/{file_id}` with the session token and `X-P2P-Grant`, using a fresh client with a whole-request deadline and no decompression, and reads at most the signed size plus one byte. It checks size and SHA-256 and sends the content to the runner as `input_data`. The capability record lists `node_features: ["inputs_v1"]`. Retries: up to five attempts on 429/503. A 403, 404, 409 or a mismatch is `aborted`; a 401 makes the node register again. The download thread has its own gateway client and a copy of the token, so it stays safe when the node object is destroyed while a job runs. With this change every node language takes runs with inputs by reference.

### Changed
- [features/sandbox-runner.md](features/sandbox-runner.md) (limitations), [configuration/deploy-compose.md](configuration/deploy-compose.md) (`NODE_LANG`; `SMOKE_SANDBOX_NO_INPUTS` is no longer needed for any current node image), `deploy/smoke.py` header, [platform-roadmap.md](platform-roadmap.md) phase 3.

### Test evidence
- Cloud: `p2pnode_tests sandbox` 13/13 against the mock gateway and a fake runner (six new: good path including an empty file; changed digest, longer file, wrong grant, unknown file and server error; 503/429 retry and give-up; eleven malformed lists; empty inputs; expired session); the whole C++ suite passes (136/136). HistoryTest links in the PR.

## 2026-11-12 - Rust node: sandbox runs with inputs by reference

### Added
- Rust node (`src/sandbox.rs`, `node.rs`, `http.rs`): `run_job` with `inputs` and `input_grant`, with the same checks and limits as the Go, Python and TypeScript nodes. Before any download the node checks the list: at most 256 entries and 64 MiB, digests, file ids, JSON-integer sizes and the grant shape. It downloads each file from `GET /v1/node/files/{file_id}` with the session token and `X-P2P-Grant`, reading at most the signed size plus one byte within a whole-request deadline. It checks size and SHA-256 and sends the content to the runner as `input_data`. The capability record lists `node_features: ["inputs_v1"]`. Retries: up to five attempts on 429/503. A 403, 404, 409 or a mismatch is `aborted`; a 401 makes the node register again.

### Changed
- [features/sandbox-runner.md](features/sandbox-runner.md) (limitations), [configuration/deploy-compose.md](configuration/deploy-compose.md) (`SMOKE_SANDBOX_NO_INPUTS` now only for `cpp`), `deploy/smoke.py` header, [platform-roadmap.md](platform-roadmap.md) phase 3.

### Test evidence
- Cloud: `tests/integration.rs` `sandbox_forwarding` 13/13 against the mock gateway and a fake runner (six new: good path including an empty file; changed digest, longer file, wrong grant, unknown file and server error; 503/429 retry and give-up; eleven malformed lists; empty inputs; expired session); the whole Rust suite passes; `cargo fmt --check` and `cargo clippy` add no warnings. HistoryTest links in the PR.

## 2026-11-12 - TypeScript node: sandbox runs with inputs by reference

### Added
- TypeScript node (`src/sandbox.ts`, `node.ts`, `http.ts`): `run_job` with `inputs` and `input_grant`, with the same checks and limits as the Go and Python nodes. Before any download the node checks the list: at most 256 entries and 64 MiB, digests, file ids, whole-number sizes and the grant shape. It downloads each file from `GET /v1/node/files/{file_id}` with the session token and `X-P2P-Grant`, reading at most the signed size plus one byte within a total deadline. It checks size and SHA-256 and sends the content to the runner as `input_data`. The capability record lists `node_features: ["inputs_v1"]`. Retries: up to five attempts on 429/503. A 403, 404, 409 or a mismatch is `aborted`; a 401 makes the node register again.

### Changed
- [features/sandbox-runner.md](features/sandbox-runner.md) (limitations), [configuration/deploy-compose.md](configuration/deploy-compose.md) (`SMOKE_SANDBOX_NO_INPUTS` now only for `rust` and `cpp`), `deploy/smoke.py` header, [platform-roadmap.md](platform-roadmap.md) phase 3.

### Test evidence
- Cloud: `test/sandbox.test.ts` 13/13 against a mock gateway and a fake runner (good path including an empty file; changed digest, longer file, wrong grant, unknown file and server error; 503/429 retry and give-up; eleven malformed lists; empty inputs; expired session); the full TypeScript node suite passes. HistoryTest links in the PR.

## 2026-11-12 - Sandbox session check runs under Git Bash on Windows

Found in PC round rd8: item K never started, because `bash` on the PC's path is the WSL launcher without a distribution, and the script was not ready for Git Bash.

### Fixed
- `scripts/sandbox-session-e2e.sh`: the e2e client is built with `GOOS=linux` (it runs in a Linux container; on Windows the build made a Windows binary, and the test file's `linux` build tag left it empty); under Git Bash (MSYS) host paths go through `cygpath -m` and MSYS argument rewriting is off, so `docker.exe` and `go.exe` get Windows paths and container paths stay as written. No change on Linux ([commands/sandbox-session-e2e.md](commands/sandbox-session-e2e.md)).

## 2026-11-12 - `setup.ps1` checked end to end on Windows against a TLS gateway; two fixes

Requested by Pheonix on 2026-11-12 (enterprise-release outline: Windows and real-stack checks). Guide: [commands/setup-ps1-pc-check.md](commands/setup-ps1-pc-check.md).

### Added
- `scripts/setup-ps1-pc-check.sh`: runs [testing/setup-ps1-pc-check-plan.md](testing/setup-ps1-pc-check-plan.md) on a Windows PC, with `deploy/gateway/compose.yml` (TLS from a throwaway CA, approval on) as the gateway host and `setup.ps1` in a fresh clone as the node host, in PowerShell 5.1 and 7.
- `deploy/peer-node/compose.host-ollama.os.{debian12,ubi9,ubuntu2604}.yml`, added by both setup scripts with the host Ollama and several OSes.

### Fixed
- Go node: on a shared backend (the host Ollama) it advertised every loaded model, also the PC owner's own; `auto_load` then never loaded the configured model, and `Reconcile` could unload the owner's models. It now sees only `allowed_models` (or the catalog when empty).
- `setup.ps1 -HostOllama` / `setup.sh --host-ollama` with a multi-OS sandbox list: Compose refused the project ("depends on undefined service ollama").

### Tests
- Go `TestSharedBackendOtherModelsAreInvisible` (fails without the fix). PC runs: [65 of 65](../HistoryTest/runs/2026-11-12_084500Z_peer-node_03f85a6/RUN.md) after the fixes; the runs that found the faults: [host models advertised](../HistoryTest/runs/2026-11-12_074500Z_peer-node_1e01729/RUN.md), [multi-OS refused](../HistoryTest/runs/2026-11-12_082000Z_peer-node_f3c9086/RUN.md); [Go node unit tests](../HistoryTest/runs/2026-11-12_081657Z_node-go_03f85a6/RUN.md).

### Dependencies
- None added or changed.

## 2026-11-12 - Python node: sandbox runs with inputs by reference

### Added
- Python node (`p2pnode/sandbox.py`, `node.py`, `httpx.py`): `run_job` with `inputs` and `input_grant`. The node checks the list (at most 256 entries and 64 MiB, digests, file ids, whole-number sizes, grant shape) before any download. It downloads each file from `GET /v1/node/files/{file_id}` with the session token and `X-P2P-Grant`, reading at most the signed size plus one byte. It checks size and SHA-256 and sends the content to the runner as `input_data` next to the unchanged envelope. The capability record lists `node_features: ["inputs_v1"]`, so the Go gateway now routes runs with inputs to Python nodes too. Retries: up to five attempts on 429/503 (Retry-After of at most 30 s). A 403, 404, 409 or a mismatch is `aborted`; a 401 makes the node register again.

### Changed
- [features/sandbox-runner.md](features/sandbox-runner.md) (limitations), [configuration/deploy-compose.md](configuration/deploy-compose.md) (`NODE_LANG`, `SMOKE_SANDBOX_NO_INPUTS` no longer needed for `python`), [platform-roadmap.md](platform-roadmap.md) phase 3.

### Test evidence
- Cloud: `tests/test_sandbox.py` 27/27 against a mock gateway and a fake runner (good path, changed, longer, revoked and unknown files, 503 retry and give-up, eleven malformed lists, expired session); the full Python node suite passes. HistoryTest links in the PR.
- Not run yet: the sandbox smoke with `NODE_LANG=python` and inputs against a real runner (PC batch).

## 2026-11-12 - HistoryTest: Autopilot eval round 6 (six of ten)

### Added
- PC record [2026-11-12_005200Z_autopilot_19f7c12](../HistoryTest/runs/2026-11-12_005200Z_autopilot_19f7c12/RUN.md) (partial, 180 of 200 checks): six of ten tasks, same count as round 5 with a different set (inventory in, two_files out); no file left that does not parse; the model now calls `find_definition` and `workspace_diff`. Table in [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md) section 8.

## 2026-11-12 - macOS app of the Python node and Node Manager (scripts; not yet built on a Mac)

### Added
- `P2P-AI-Nodes/Python/packaging/macos/build.sh`: builds `dist/<version>/macos/P2P-AI-Node-macos-arm64-<version>.zip` (with `P2P-AI-Node.app`) and `dist/<version>/sbom/node-macos-arm64.cdx.json` on an Apple Silicon Mac. Its steps are a hash-pinned venv, tests, PyInstaller, the frozen smoke test, optional Developer ID signing with the hardened runtime (`P2P_MACOS_SIGN_IDENTITY`) and notarisation (`P2P_MACOS_NOTARY_PROFILE`), notices, SBOM, manifest and links list. [commands/build-node-macos.md](commands/build-node-macos.md).
- `packaging/macos/install.sh`: a per-user install to `~/Applications`, a data folder at `~/Library/Application Support/P2P-AI-Node` (0700), an optional LaunchAgent (`--autostart`), and `--uninstall` that keeps the data. It checks the package against its manifest and its links first. `packaging/macos/test_install.sh` tests it, with stand-ins for the macOS tools when run elsewhere. [features/node-macos-package.md](features/node-macos-package.md).
- `requirements-build.txt`: macOS-only `macholib` 1.16.4 and `pyobjc-core`, `pyobjc-framework-cocoa`, `pyobjc-framework-quartz` 13.0, with SHA-256 hashes.

### Changed
- `p2p-node.spec`: the macOS menu-bar backend and an app bundle (`P2P-AI-Node.app`, no Dock icon). `entry_manager.py`: an app started from Finder without arguments uses the per-user defaults and creates the data folder with mode 0700 (new tests in `tests/test_packaging_entry.py`).
- Docs: [files/windows-installer-files.md](files/windows-installer-files.md) (new entries, and python-xlib is shipped in the Linux package), [features/release-process.md](features/release-process.md), [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md).

### Test evidence
- Cloud, Linux: the hashes resolve for macOS arm64 (Python 3.12 and 3.13); `pip-audit` found nothing; `install.sh` passed its checks against a stand-in package (25/25); the Linux build with the changed recipe still passes (780 tests, smoke 9/9, install 25/25). HistoryTest links in the PR.
- Not run: anything on a Mac (build, signing, notarisation, Gatekeeper, the menu-bar icon, the LaunchAgent). Intel Macs are not supported, because cryptography 50.0.2 has no Intel macOS wheel.

## 2026-11-12 - Load and soak tests; full nodes fail over instead of being quarantined

Requested by Pheonix on 2026-11-12 (enterprise-release outline: "no load or soak test"). Guide: [commands/load-test.md](commands/load-test.md).

### Added
- `scripts/load_test.py`: concurrent chat clients against a test gateway; throughput, status mix and latency (p50, p95, p99) per time window; thresholds `--max-error-rate`, `--max-p95-ms`, `--min-ok-rps`; JSON report.
- `scripts/load-soak.sh`: starts the two-node test stack with fresh secrets, samples `docker stats` while the load runs, keeps the scheduler counters, stops the stack.
- `deploy/compose.load.yml`: test overlay; the gateway on loopback 18080 and, in capacity mode, raised limits ([configuration/compose-load.md](configuration/compose-load.md)).
- Go gateway metric `p2p_gateway_scheduler_busy_refusals_total`.

### Fixed
- Go gateway: a node that refuses a job because it is full (`resource_exhausted`, a full command queue, HTTP 429) is no longer counted as failing. The next node is tried, and when every node is full the answer is `503 no_capacity` with `Retry-After: 1`. Before, three refusals in a row quarantined the node for 30 s; under load both test nodes were quarantined again and again, and 90 % of requests failed ([features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.3).

### Tests
- Go: `TestSchedulerBusyIsNotAFault`, `TestNodeAttachBusyNodeNotQuarantined`, `TestNodeAttachBusyNodeFailsOver` (the two attach tests fail without the fix).
- PC runs: [before](../HistoryTest/runs/2026-11-12_064910Z_load_1e01729/RUN.md) (fail, error rate 0.90) and [after](../HistoryTest/runs/2026-11-12_065233Z_load_ef510fd/RUN.md) (pass, 0 errors, 0 quarantines); one-hour [soak](../HistoryTest/runs/2026-11-12_065700Z_load_2a44779/RUN.md) (pass, 5,400/5,400, no drift, no memory growth); Go unit tests [2026-11-12_064837Z_gateway_1e01729](../HistoryTest/runs/2026-11-12_064837Z_gateway_1e01729/RUN.md).

### Dependencies
- None added. Python standard library only.

## 2026-11-12 - SAST in CI (Bandit, gosec, Semgrep) with a reviewed baseline; two fixes

Requested by Pheonix on 2026-11-12 (enterprise-release outline: "SAST in the pipeline"). Guide: [commands/sast-gate.md](commands/sast-gate.md).

### Added
- CI job `sast`: Bandit 1.9.4, gosec v2.30.0 and Semgrep 1.184.0 (`p/default`); reports of every severity uploaded as `sast-reports`.
- `scripts/sast_gate.py` and `scripts/test_sast_gate.py`: a high-severity finding not in `.sast-baseline.json` fails the job.
- `.sast-baseline.json`: 58 reviewed high-severity findings with their reasons ([files/sast-baseline.md](files/sast-baseline.md)).

### Fixed
- Go node: workspace search read files through symlinks, so a link in a workspace could make a search look into a file outside it (gosec G122, CWE-59). It reads regular files only now.
- Gateway conformance runner: npm ran through `cmd.exe` on Windows (`shell=True`, Bandit B602). It is resolved with `shutil.which` and run without a shell.

### Tests
- Go `TestWorkspaceSearchSkipsSymlinks` (fails without the fix); 7 gate self-tests. PC runs: [scan](../HistoryTest/runs/2026-11-12_071540Z_security-scan_8a51738/RUN.md), [gate tests](../HistoryTest/runs/2026-11-12_071542Z_security-scan_8a51738/RUN.md), [Go node unit tests](../HistoryTest/runs/2026-11-12_071559Z_node-go_8a51738/RUN.md).

### Dependencies
- CI-only scanners, exact versions: bandit 1.9.4, gosec v2.30.0, semgrep 1.184.0 (latest stable on 2026-11-12 except semgrep, one release back). No runtime dependency added. Live CVE lookup of the three scanners: not done from the PC; run `pip-audit` on a venv with bandit and semgrep before the job is relied on.

## 2026-11-12 - Production readiness and the Master-TODO status refreshed

Requested by Pheonix on 2026-11-12 (enterprise-release outline: the status pages a buyer reads first were out of date).

### Changed
- [production-readiness.md](production-readiness.md): reviewed against main 1e01729e. CI is marked off since 2026-11-02; blockers fixed since then are removed (MFA, Argon2id, per-user web keys, metrics and structured logs in all four gateways, Rust node TLS options); the load test, soak, SAST and the Windows setup check are added; the known blockers list the secret rotation, the missing multi-machine and Linux-host runs, and formal compliance.
- [MASTER-TODO.md](MASTER-TODO.md): "Where we are" rewritten for 2026-11-12; the load and soak item is partly done.

### Dependencies
- None.

## 2026-11-12 - Self-training: a running eval stops at once on Windows (Python, Rust and C++ nodes)

Found by the PC batches st1 to st3, the first Windows runs of ADR-023 slice S2b (requested by Pheonix on 2026-11-11). Guide: [features/network-self-training.md](features/network-self-training.md) section 2.3g.

### Fixed
- Python node (`p2pnode/httpx.py`): `AbortableStream` reads the response in 100 ms steps and looks at the abort flag between them. On Windows a socket shutdown from another thread does not wake a blocked `recv()`, so a running eval waited for the backend's next byte (or the 600 s client limit) at its per-prompt deadline, on preemption and on shutdown. After an abort the iteration ends quietly, whatever the abort did to the read (Windows reports `WinError 10053`).
- Python node (`p2pnode/selftrain_eval.py`): eval time is measured with `time.perf_counter()`. On Windows before Python 3.13 `time.monotonic()` moves in 15.6 ms steps, so an eval shorter than that booked no time against `max_minutes_per_day`.
- Rust node (`src/abortable.rs`): the 100 ms read timeout is set on the handle that reads, below TLS. It was set through a `try_clone()`d handle, and on Windows the reads never woke on it.
- C++ node (`src/http.cpp`): plain-http eval streams use `InterruptibleClient`, an `httplib::ClientImpl` whose streams get cpp-httplib's read interrupt, so a wait for the backend looks at the abort flag every 100 ms.
- `scripts/selftrain_e2e.py`: the test node runs with `require_no_user_input: false` (in batch st2 the Go and Python nodes never turned idle while the PC was in use, most likely held in `user_input`), and a failing idle check prints the node's reasons.

### Tests
- Python `test_abortable_stream_abort_is_seen_without_a_wake` and `test_abortable_stream_silent_backend_hits_the_idle_limit`; C++ `self_training_stream_abort_is_seen_without_a_wake`. Both set the abort flag without waking the socket, the way Windows behaves.

### Dependencies
- None added or changed. cpp-httplib stays at the pinned 0.62.0; the new class overrides its `ClientImpl::process_socket` hook.

## 2026-11-12 - Agent runs: tool bundles (`bundle`)

Requested by Pheonix on 2026-11-11 (bundled toolkits with retained context, so small models can develop and test across environments). Guide: [features/tool-bundles.md](features/tool-bundles.md).

### Added
- Go gateway: a run may name `"bundle"` (`dev-core`, `dev-services`, `dev-multi-os`, `review`) instead of listing tools. The gateway adds the bundle's tools this key may use in this project, then the run's `tools`, at most 16 together; skipped tools are listed in the run view (`bundle.skipped`, reasons `off_on_gateway`, `exec_not_allowed`, `net_not_allowed`, `needs_editor`). Each bundle adds a short usage note to the run's system note. New route `GET /v1/agents/bundles`.
- Runs with `process_start` get a short note on long-running programs (read with `next_offset` and `wait_ms`, call `session_close` when done).

### Changed
- [features/agent-runs.md](features/agent-runs.md): the `bundle` field and the bundles route; the design page: step 4 checked on a real stack, step 7 bundles built.

### Dependencies
- None added or changed.

## 2026-11-12 - Linux package for the Python node and Node Manager

### Added
- `P2P-AI-Nodes/Python/packaging/linux/build.sh`: builds `dist/<version>/linux/P2P-AI-Node-linux-<arch>-<version>.tar.gz` and `dist/<version>/sbom/node-linux-<arch>.cdx.json`. The steps are a hash-pinned venv (the Windows `requirements-build.txt`), tests, PyInstaller with the shared `p2p-node.spec`, the frozen smoke test, notices and SBOM, `MANIFEST.sha256` and `LINKS.txt`, and a reproducible archive (`SOURCE_DATE_EPOCH`, `PYTHONHASHSEED=0`, sorted tar, `gzip -n`). [commands/build-node-linux.md](commands/build-node-linux.md).
- `P2P-AI-Nodes/Python/packaging/linux/install.sh` (inside the package): installs for the current user under `~/.local/share/p2p-ai-node/` with a menu entry, the `~/.local/bin/p2p-node-manager` command and an optional sign-in entry (`--autostart`), and opens the dashboard. It updates in place, and `--uninstall` keeps the node's data. It checks the package against its manifest first. [features/node-linux-package.md](features/node-linux-package.md).

### Changed
- [features/release-process.md](features/release-process.md), [files/windows-installer-files.md](files/windows-installer-files.md) (the files are now shared by both builds), [platform-roadmap.md](platform-roadmap.md) phase 6, [MASTER-TODO.md](MASTER-TODO.md).

### Test evidence
- Cloud container (amd64, Python 3.13, as a normal user): the build with tests and the frozen smoke test (9/9); install, update, tamper and uninstall checks (25/25); two builds of the same commit gave the same archive bytes; `pip-audit` found no known vulnerabilities. HistoryTest links in the PR.
- Not run yet: arm64, a real desktop (tray icon, menu entry), older distributions (glibc).

## 2026-11-12 - Gateway: experimental shell-session toolkit (long-running processes in the sandbox)

Requested by Pheonix on 2026-11-11 (Desktop Commander-like developer tools for models, kept inside the volunteer's sandbox). Guide: [features/shell-session-tools.md](features/shell-session-tools.md).

### Added
- Go gateway toolkit `shell-session` 0.1.0, off unless `GATEWAY_SHELL_SESSIONS=true` (also needs `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_EXEC`): `process_start`, `process_read`, `process_write`, `process_stop`, `process_list`, `session_close`. One process session per project and agent run (or per key for direct calls) in the sandbox runner of the node that holds the copy, opened by the first `process_start`; closed by `session_close`, when the run ends, at the runner's idle limit or wall clock. In agent runs `process_start` and `process_write` need an approval per call; the other four are read class. Offered only where the node lists `sessions_v1` (Go node, runner 0.4.0). Manifest `deploy/toolkits/shell-session.json`; setting in the wizard schema and the three compose files.
- `scripts/shell_session_stack_e2e.py`: the tools on a real gateway, Go node and runner container ([commands/shell-session-stack-e2e.md](commands/shell-session-stack-e2e.md)).
- Example arguments for the four tools with required arguments (small models).

### Changed
- The direct tool route checks every toolkit's gate itself: a call of a tool whose toolkit is switched off on this gateway gets `503 service_unavailable` (before, each tool runner checked; no tool was exposed).
- `node_workspace_sandbox.go`: the copy and node checks of the sandbox tools are shared with the session tools (`sandboxCopyLocked`, `sandboxPeerLocked`); a sandbox call refused because a session holds the runner names `session_close`.
- [features/sandbox-sessions.md](features/sandbox-sessions.md) and the design page: the gateway half is built.

## 2026-11-12 - Per-project switch for experience records (`share_experience`, ADR-023 S3b)

Requested by Pheonix on 2026-11-11 (idle nodes of the network learn from each other, opt-in per node); section 4.3 of the design promised project owners this switch. Guide: [features/network-self-training.md](features/network-self-training.md) section 4.3.

### Added
- Go gateway: `share_experience` on `GET`/`PUT /v1/projects/{id}/experimental` (boolean, default `true`, owner only). With `false` the project's Autopilot runs and passed missions add no experience record, so nothing of the project can be shared with other gateways (sharing reads only that store). Stored inverted (`no_experience`), so existing flag files read as on.
- Web app (`P2P-AI-Web/TypeScript`), Experimental section: the checkbox "Let the gateway learn from this project's runs", shown when the gateway reports the flag.
- `experience_project_test.go`: the switch's API and a real Autopilot mission through the test fakes, with the switch off (no record) and on (route and recipe, evidence from the passed checks).

### Changed
- [features/network-self-training.md](features/network-self-training.md) sections 2.1b, 4.3 and the slices table; [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md) API table.

### Limits
- Records that already exist carry no project id (that keeps them free of project data), so turning the switch off stops new ones only; old ones expire after 90 days without a new sighting.
- Go gateway only; the TypeScript decentralized gateway has no experience store.

### Dependencies
- None added or changed.

### Test evidence
- Cloud, commit `ddf22cc`: Go gateway vet and all tests with the race detector, 4 packages ([2026-11-12_022412Z_gateway_ddf22cc](../HistoryTest/runs/2026-11-12_022412Z_gateway_ddf22cc/RUN.md), pass); 7 of 7 deliberate faults caught ([2026-11-12_022245Z_gateway_ddf22cc](../HistoryTest/runs/2026-11-12_022245Z_gateway_ddf22cc/RUN.md), pass); web app type check and lint ([2026-11-12_022339Z_web_ddf22cc](../HistoryTest/runs/2026-11-12_022339Z_web_ddf22cc/RUN.md), pass) and unit tests, 116 of 116 ([2026-11-12_022343Z_web_ddf22cc](../HistoryTest/runs/2026-11-12_022343Z_web_ddf22cc/RUN.md), pass).

## 2026-11-12 - Rust and C++ nodes: hardware tools get a 5 s limit

Requested by Pheonix on 2026-11-11 (idle nodes of the network learn from each other, opt-in per node); the follow-up the Rust and C++ self-training entries below named. NODE-SPEC section 8 already asked for it. Node docs: [../P2P-AI-Nodes/docs/CHANGELOG.md](../P2P-AI-Nodes/docs/CHANGELOG.md).

### Fixed
- Rust node (`run_tool_within`, `src/models.rs`) and C++ node (`run_tool`, new `src/tool.cpp`): `nvidia-smi`, `rocm-smi`, the Windows WMI query and `vm_stat` run at most 5 s, then are killed and reaped, as in the Go, Python and TypeScript nodes. A stuck vendor tool can no longer hold the heartbeat thread or a self-training eval's idle probe. A failing or too slow tool counts as no output; at most 1 MiB of output is kept; stdin and stderr are the null device.
- C++ node: the tools run from an argument list (`posix_spawnp`, `CreateProcessW`), no longer through a shell (`popen`).

### Changed
- `P2P-AI-Nodes/spec/NODE-SPEC.md` section 8 and [features/network-self-training.md](features/network-self-training.md) section 2.3e say all five nodes meet the limit.

### Dependencies
- None added or changed (standard library and platform API only).

### Test evidence
- Cloud, commit `558627b`: Rust node, all 150 tests ([2026-11-12_015711Z_node-rust_558627b](../HistoryTest/runs/2026-11-12_015711Z_node-rust_558627b/RUN.md), pass); C++ node, all 129 tests ([2026-11-12_015723Z_node-cpp_558627b](../HistoryTest/runs/2026-11-12_015723Z_node-cpp_558627b/RUN.md), pass); 12 of 12 deliberate faults caught ([2026-11-12_015853Z_node_558627b](../HistoryTest/runs/2026-11-12_015853Z_node_558627b/RUN.md), pass); Windows type check of the Rust node ([2026-11-12_015813Z_node-rust_558627b](../HistoryTest/runs/2026-11-12_015813Z_node-rust_558627b/RUN.md), pass) and Windows cross build of the C++ node ([2026-11-12_015813Z_node-cpp_558627b](../HistoryTest/runs/2026-11-12_015813Z_node-cpp_558627b/RUN.md), pass).
- Not run yet: the Windows tests (Rust `tests/tools.rs`, C++ `tests/tool.cpp` Windows cases) on a Windows machine; queued for the next PC batch.

## 2026-11-12 - Sandbox runner: process sessions (`session_open`, `session_op`)

### Added
- `p2psandbox` 0.4.0, feature `sessions_v1`: process sessions. A gateway-signed `session_open` creates a workspace like a `run_job` (files, inputs by reference, a project-copy snapshot) and holds the runner; each signed `session_op` starts a process (argv, no shell), reads its merged output from a byte offset (with an optional wait), writes to its stdin, stops it (TERM, then KILL after 2 s), lists the processes or closes the session. Sessions close on `close`, after `idle_s` (10-600 s, default 300), at `wall_s`, or on a `cancel_run` naming them; every process is killed, the workspace deleted, the runner freed. New routes `POST /v1/sandbox/session/open` and `/v1/sandbox/session/op`; new setting `P2P_SANDBOX_MAX_SESSION_S` (0-3600, default 1800, `0` = off), also in `deploy/peer-node/compose.yml` and `.env.example` (docs/features/sandbox-sessions.md).
- Go node: forwards `session_open` and `session_op` unchanged to the runner (with inputs and the project-copy snapshot for an open) and lists `sessions_v1` in `sandbox.node_features`; `close` and `stop` pass in every mode (NODE-SPEC).
- `scripts/sandbox-session-e2e.sh` and `internal/sandbox/session_e2e_test.go` (`-tags e2e`): end-to-end check in a real, locked-down runner container (docs/commands/sandbox-session-e2e.md).

### Changed
- `spec.go`: job steps and session processes share one argv validator (`parseStep`); `runner.go` shares the command lookup (`resolveCommand`). Runner version 0.4.0.
- Node: run_job and session answers go through one bounded runner call (`sandboxCall`); the node now passes the codes `not_found`, `aborted` and `failed_precondition` from the runner.

## 2026-11-12 - The self-training end-to-end check runs on Windows

Requested by Pheonix on 2026-11-11 (idle nodes of the network learn from each other, opt-in per node); found while writing the PC batch for the Windows readings of the five nodes. Guide: [commands/selftrain-e2e.md](commands/selftrain-e2e.md).

### Fixed
- `scripts/selftrain_e2e.py` on Windows: the children's from-scratch environment now carries `SYSTEMROOT` (Winsock needs it; without it the mock Ollama, the gateway and the nodes cannot open a socket) and `USERPROFILE`, `APPDATA`, `LOCALAPPDATA`, `TEMP` and `TMP` pointed into the work folder; the built binaries get the `.exe` suffix; the score file's POSIX mode check prints `SKIP` there instead of failing, and the summary line counts skipped checks apart.

### Changed
- [commands/selftrain-e2e.md](commands/selftrain-e2e.md): a Windows section, the variables read, the `SKIP` output and two troubleshooting rows.

### Dependencies
- None added or changed.

### Test evidence
- Cloud (Linux), commit `71bdb34`: the Go node end to end with the changed script, 18 of 18 ([2026-11-12_014244Z_selftrain_71bdb34](../HistoryTest/runs/2026-11-12_014244Z_selftrain_71bdb34/RUN.md), pass). The Windows run is in the PC batch.

## 2026-11-12 - Volunteer nodes: web runner and egress proxy behind `setup.sh --web`

### Added
- `deploy/peer-node/compose.yml` profile `web`: the egress proxy and the web runner next to a volunteer's node, with the same container settings as the main stack's profile `web`. The runner sits on the internal network `web_internal` only; the proxy is the only container on `web_out` and connects only to public addresses on ports 80 and 443, so the volunteer's LAN, router and host stay out of reach. Neither publishes a port or mounts a folder of the machine; the node reads the runner's socket read-only and joins neither web network. New `.env` keys `P2P_NODE_WEB_SOCKET`, `P2P_EGRESS_MODE`, `P2P_EGRESS_ALLOW_HOSTS`, `P2P_EGRESS_BLOCK_HOSTS`, `P2P_EGRESS_RATE_PER_MIN`, `P2P_EGRESS_MAX_MB_PER_DAY`, `P2P_WEB_RUNNER_IMAGE`, `P2P_EGRESS_IMAGE` (docs/configuration/peer-node-compose.md).
- `setup.sh --web docs|open` and `setup.ps1 -Web docs|open`: writes the settings and the volunteer's limits, starts both containers and checks that they run. Go node only; with several OSes the first node only. With `--image` or `--no-build` it first checks that the two images are on the machine (docs/commands/peer-node-setup.md).
- `deploy/gateway/compose.yml` and its `.env.example` pass `GATEWAY_NET_TOOLS`, `GATEWAY_NET_ALLOWED_HOSTS` and `GATEWAY_NET_MAX_TEXT_BYTES` through, so a public gateway can offer `web_fetch` from its volunteers' nodes.
- `scripts/peer-node-tls-test.sh --web` (with `P2P_TLS_TEST_WEB_MODE` and the test-only `P2P_TLS_TEST_WEB_CA`): the volunteer path end to end over TLS, layout checks and `deploy/smoke_web.py`.

### Changed
- The web runner image is `p2p-ai/web-runner:dev` in `deploy/compose.yml` and `deploy/compose.egress.yml` (was `p2p-ai/web:dev`, which is also the web app's image: building one stack replaced the other's image).
- `setup.sh` and `setup.ps1` write one `COMPOSE_PROFILES` line for the sandbox and the web runner (`sandbox`, `web` or `sandbox,web`).

### Test evidence
- Cloud, commit `b82545b`: [2026-11-12_012419Z_peer-node_b82545b](../HistoryTest/runs/2026-11-12_012419Z_peer-node_b82545b/RUN.md) (setup unit tests, pass), [2026-11-12_012429Z_peer-node_b82545b](../HistoryTest/runs/2026-11-12_012429Z_peer-node_b82545b/RUN.md) (hardening check, pass), [2026-11-12_012444Z_peer-node_b82545b](../HistoryTest/runs/2026-11-12_012444Z_peer-node_b82545b/RUN.md) (TLS volunteer path with sandbox and web, mode docs, pass), [2026-11-12_012807Z_peer-node_b82545b](../HistoryTest/runs/2026-11-12_012807Z_peer-node_b82545b/RUN.md) (mode open, LAN address by name refused, pass). `setup.ps1 -Web` not run (no PowerShell in the cloud container).

## 2026-11-12 - Node containers can opt in to idle-time self-training (`P2P_NODE_SELF_TRAINING`)

Requested by Pheonix on 2026-11-11 (idle nodes of the network learn from each other, opt-in per node); the next item after the five node ports. Guide: [features/network-self-training.md](features/network-self-training.md) section 2.3f.

### Added
- `deploy/node-native-entrypoint.sh`: `P2P_NODE_SELF_TRAINING=1` writes the `self_training` block (`enabled`, `kinds: ["eval"]`) into the node's config, with the optional caps `P2P_NODE_SELF_TRAINING_IDLE_AFTER_S`, `_MAX_MINUTES_PER_DAY`, `_WINDOWS`, `_NEVER_ON_BATTERY` and `_ALLOW_GPU_WITH_LOADED_MODELS`. Off by default, the same in all five node images.
- `docker-compose.yml`, `deploy/compose.yml`, `deploy/peer-node/compose.yml`: the six variables are passed to the node service (default `0` and empty).
- `scripts/test_node_entrypoint.py`: the first tests of the entrypoint itself (8 tests); each block it writes is also checked by the Python node's validator.

### Changed
- [commands/node-entrypoint.md](commands/node-entrypoint.md), [configuration/docker-compose.md](configuration/docker-compose.md), [configuration/peer-node-compose.md](configuration/peer-node-compose.md): the new variables; the feature page no longer says containers cannot opt in.

### Limits
- In Compose the node cannot see the GPU, so with a model loaded it stays opted in but never idle unless `P2P_NODE_SELF_TRAINING_ALLOW_GPU_WITH_LOADED_MODELS=1`, which an operator should set only where nothing else uses that GPU.
- A container's local time is UTC unless the image is given a time zone, so `windows` are UTC there.
- Tested under dash only; busybox (the Alpine-based Go image) and a real container run are queued for the PC batch.

### Dependencies
- None added or changed.

### Test evidence
- Cloud, commit `b8dcffa`: the entrypoint tests, 8 of 8 ([2026-11-12_012743Z_deploy_b8dcffa](../HistoryTest/runs/2026-11-12_012743Z_deploy_b8dcffa/RUN.md), pass); nine deliberate faults in the new section, all caught ([2026-11-12_012745Z_deploy_b8dcffa](../HistoryTest/runs/2026-11-12_012745Z_deploy_b8dcffa/RUN.md), pass); the Compose hardening check on the three changed files ([2026-11-12_012802Z_deploy_b8dcffa](../HistoryTest/runs/2026-11-12_012802Z_deploy_b8dcffa/RUN.md), pass).
- Not run yet: busybox, a node container with the switch on against a real gateway (PC).

## 2026-11-12 - Idle-time self-training in the C++ node (ADR-023 slice S2b, part 4)

Requested by Pheonix on 2026-11-11 (idle nodes of the network learn from each other, opt-in per node). Fifth and last node language for the safe parts (level A: no weights are trained or exchanged); every node can now opt in. Guide: [features/network-self-training.md](features/network-self-training.md) section 2.3e.

### Added
- C++ node: the `self_training` block of `node.json` (same keys, defaults and ranges as the other nodes), the idle detector with `idle_ready` and `idle_blocked_by` in the heartbeat and on `/status`, the `self_training` summary in the capabilities message, the refusal gate for `eval_job` and `train_job`, and the `eval_job` worker (`src/selftrain.cpp`, `src/selftrain_eval.cpp`). Off by default.
- C++ node: `StreamAbort` (`src/http.cpp`), which ends a streamed request from another thread at once through cpp-httplib's thread-safe `Client::stop()`, with a stop flag checked before the request is sent and before every line; `Ollama::generate` uses it with a 5 s connect limit of its own, so real work stops an idle evaluation within about 100 ms.
- C++ node readings: power source on Linux (`/sys/class/power_supply`, a peripheral's battery ignored) and on Windows (`GetSystemPowerStatus`), time since the last input on Windows (`GetLastInputInfo`; the Windows build links `user32`), local time from the operating system (`localtime_r`, `GetLocalTime`; UTC if neither answers).
- `tests/selftrain.cpp` (15 tests: the 238 shared `self_training` cases of `P2P-AI-Nodes/spec/vectors.json` and a guard that every list of cases is there) and 19 tests in `tests/integration.cpp` (the node, and the stoppable stream against a local server); the mock gateway keeps the last heartbeat status and the mock Ollama can fail a generation or stream without end.
- `scripts/selftrain_e2e.py --node cpp` and `--cpp-bin`: the real Go gateway against the real C++ node ([commands/selftrain-e2e.md](commands/selftrain-e2e.md)). The script builds the node with CMake in its work folder, or runs a binary the caller built.
- `P2P-AI-Nodes/CPP/README.md`: building with the four dependencies offline after checking them against their pins.

### Changed
- `P2P-AI-Nodes/spec/NODE-SPEC.md` sections 3.2 and 10, `P2P-AI-Nodes/docs/FEATURES.md`: `eval_job` and `self_training` are implemented by all five nodes.
- C++ node: the shutdown drain also waits, within its grace, for a running idle eval; one that does not end in time is abandoned with the rest.

### Limits (stated so nobody assumes otherwise)
- On macOS the C++ node cannot read the power source or the last input, so with the default `never_on_battery: true` it is never idle there. On Linux the last input is unknown (as in the other nodes).
- The C++ node runs the GPU vendor tool without a time limit (unchanged from its heartbeat); a tool that hangs inside an eval's idle probe holds that eval, not real jobs, and shutdown gives up on it after its grace.
- The Windows calls are compiled for Windows in the cloud (MinGW-w64, no warning) but have not run on Windows yet (queued for the PC batch).
- Not built: the switch in the container entrypoint (a node in Docker cannot opt in yet).

### Dependencies
- None added or changed: nlohmann/json 3.11.3, cpp-httplib 0.62.0, zlib 1.3.1 and Monocypher 4.0.2 stay pinned by SHA-256 in `CMakeLists.txt`. The four pins were not changed and not re-scanned in this change (no CVE lookup was run for them today); the cloud build used local copies whose archives reproduce the pinned SHA-256 hashes.

### Test evidence
- Cloud, merge commit `11ae2e5`: the whole C++ suite, 118 passed, 0 failed ([2026-11-12_010344Z_node-cpp_11ae2e5](../HistoryTest/runs/2026-11-12_010344Z_node-cpp_11ae2e5/RUN.md), pass).
- Cloud, `11ae2e5`: end to end, real Go gateway and real C++ node, 18 of 18 checks ([2026-11-12_010435Z_selftrain_11ae2e5](../HistoryTest/runs/2026-11-12_010435Z_selftrain_11ae2e5/RUN.md), pass).
- Cloud, `11ae2e5`: cross-compiled for Windows with MinGW-w64, no warning ([2026-11-12_010435Z_node-cpp_11ae2e5](../HistoryTest/runs/2026-11-12_010435Z_node-cpp_11ae2e5/RUN.md), pass; nothing ran on Windows).
- Cloud, `11ae2e5`: 26 deliberate faults, all caught ([2026-11-12_010622Z_node-cpp_11ae2e5](../HistoryTest/runs/2026-11-12_010622Z_node-cpp_11ae2e5/RUN.md), pass). The first run on the uncommitted port caught 18 of 26 and showed that the shared-case tests checked nothing (a loop over part of a destroyed temporary); fixed before the commit ([2026-11-12_004442Z_node-cpp_a49cf8e](../HistoryTest/runs/2026-11-12_004442Z_node-cpp_a49cf8e/RUN.md), fail).
- Not run yet: the C++ node on Windows and macOS, the build that downloads the pinned dependencies, a real model, Docker (PC batch).

## 2026-11-12 - Autopilot: a test module that cannot load ranks worst; `tasks_retried`

### Fixed
- Go gateway: a failing tests check whose tests could not be imported or collected (syntax error, broken import) now has the worst score of that check, so rollback undoes the attempt. Before, it scored as one failing test and could look better than the failures it replaced; eval round 5 ended `inventory` and `config_merge` with files that do not parse. Tests `TestBrokenTestsRankWorst`.
- `deploy/smoke_autopilot.py`: the check "finished tasks are never lost" counts done tasks that best-of-N put back after a rollback (new mission field `tasks_retried`, test `TestRetryCountsUndoneTask`); round 5 flagged slugify, inventory and csv_line for this by-design drop.

### Test evidence
- Cloud, commit `0820222`: [2026-11-12_004627Z_autopilot_0820222](../HistoryTest/runs/2026-11-12_004627Z_autopilot_0820222/RUN.md) (pass).
- PC eval round 5 that found both faults, commit `c726091`: [2026-11-11_192300Z_autopilot_c726091](../HistoryTest/runs/2026-11-11_192300Z_autopilot_c726091/RUN.md) (partial, six of ten tasks, 177 of 200 checks).

## 2026-11-12 - `lookup_docs`: library documentation offline (toolkit `offline-docs` 0.1.0)

Requested by the Autopilot thread ("offline `lookup_docs`"), item 13 of [features/tool-capability-plan.md](features/tool-capability-plan.md). Page: [features/offline-docs.md](features/offline-docs.md).

### Added
- Go gateway: sandbox toolkit `offline-docs` 0.1.0 with the read tool `lookup_docs {language, name, cwd?, offset?}` (fixed program, class `read`, editor role and exec policy like `diagnostics`; manifest `deploy/toolkits/offline-docs.json`). Python: `pydoc` text and the signature of a name from the standard library, the builtins or a package installed in the image, never importing project code. Go: `go doc` for the standard library and the project's own packages, offline. The answer is `structured.docs` (`found`, `kind`, `signature`, `source`, `text` of at most 6000 characters, paging with `offset`, `error`).
- Example arguments of `lookup_docs` for small models (`agent_examples.go`).

### Changed
- [files/mcp-toolkits.md](files/mcp-toolkits.md), [features/tool-capability-plan.md](features/tool-capability-plan.md), [README.md](README.md): the new toolkit.

### Test evidence
- Cloud, commit `4b8493f`, Go 1.27.4: the new tests by name ([2026-11-12_005616Z_offline-docs_4b8493f](../HistoryTest/runs/2026-11-12_005616Z_offline-docs_4b8493f/RUN.md), pass, 7 tests, the programs run with the real `python3` and `go`); the whole Go gateway suite with the race detector ([2026-11-12_005639Z_gateway_4b8493f](../HistoryTest/runs/2026-11-12_005639Z_gateway_4b8493f/RUN.md), pass); `govulncheck` ([2026-11-12_005831Z_gateway_4b8493f](../HistoryTest/runs/2026-11-12_005831Z_gateway_4b8493f/RUN.md), no vulnerabilities found).
- Not run yet: the real sandbox images on a node, and the PC.

## 2026-11-12 - `workspace_diff`: what changed since a snapshot (`fs-workspace` 1.4.0)

Requested by the Autopilot thread (a small model should see what it changed before it runs the tests or rolls back), item 4 of [features/tool-capability-plan.md](features/tool-capability-plan.md). Page: [features/workspace-snapshots.md](features/workspace-snapshots.md).

### Added
- Go node toolkit `fs-workspace` 1.4.0: the read tool `workspace_diff {snapshot_id?, path?, max_files?, diff?}`. It compares the project copy with a snapshot (the newest by default) and lists each `added`, `modified` and `deleted` file, with a unified diff for text files (`--- a/path`, `+++ b/path`, `@@` hunks, 3 lines of context), the format `apply_patch` reads. New module `toolkits/fs-workspace/diff.mjs`: shortest line diffs (Myers) with bounded work. New pinned manifest digest `e1c293fe...a5a3`.
- Go gateway: `workspace_diff` in the tool table (host kind, read class, viewers may call it), registry version `fs-workspace` 1.4.0 (`deploy/toolkits/fs-workspace.json`).

### Changed
- Autopilot work runs are offered `workspace_diff` when the copy's node has it (after `find_definition`).
- [features/node-workspace-tools.md](features/node-workspace-tools.md), [files/mcp-toolkits.md](files/mcp-toolkits.md), [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md), [features/tool-capability-plan.md](features/tool-capability-plan.md), `P2P-AI-Nodes/spec/NODE-SPEC.md`, [README.md](README.md).

### Test evidence
- Cloud, commit `acf0818`: the toolkit tests ([2026-11-12_004104Z_fs-workspace_acf0818](../HistoryTest/runs/2026-11-12_004104Z_fs-workspace_acf0818/RUN.md), pass, 59 tests), the Go node suite ([2026-11-12_004116Z_node-go_acf0818](../HistoryTest/runs/2026-11-12_004116Z_node-go_acf0818/RUN.md), pass), the Go gateway suite with the race detector ([2026-11-12_004154Z_gateway_acf0818](../HistoryTest/runs/2026-11-12_004154Z_gateway_acf0818/RUN.md), pass), `govulncheck` for both ([2026-11-12_004342Z_security-scan_acf0818](../HistoryTest/runs/2026-11-12_004342Z_security-scan_acf0818/RUN.md), no vulnerabilities found); the gateway suite again on the merge with main `2722e75` ([2026-11-12_004437Z_gateway_b5dec7a](../HistoryTest/runs/2026-11-12_004437Z_gateway_b5dec7a/RUN.md), pass).
- Not run yet: a real stack and Windows (PC).

## 2026-11-12 - Autopilot: work runs are told to use `find_definition`

### Changed
- Go gateway: a work run that is offered `find_definition` gets a fixed hint in its task, before the copied DATA: look up where the failing function or class is defined, read that file and fix it there (round 4: the 7B model never opened `util.py` in `two_files`). Test `TestToolTip`. See [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md).

## 2026-11-12 - `find_definition` for small models (toolkit `code-nav` 0.1.0)

Requested by the Autopilot thread (the 7B model fixed the wrong file in the `two_files` eval) as part of Pheonix's request to make small Ollama models more tool capable. Page: [features/code-nav.md](features/code-nav.md).

### Added
- Go gateway: toolkit `code-nav` 0.1.0 with the read tool `find_definition {name, path?, max_results?}` (gateway kind, manifest `deploy/toolkits/code-nav.json`). It runs one `search_text` on the node copy and returns the lines that define the name as `{path, line, kind, text}`, code files before test files, with `mentions`, `case_differs` (a second search without letter case), a `hint` and `used_in` when nothing defines the name. It needs no context-pool index and sees the current files. Offered wherever the node offers `search_text`, in MCP sessions too.
- Example arguments of `find_definition` for small models (`agent_examples.go`).

### Changed
- Autopilot work runs are offered `find_definition` when the gateway has it (first of the extra tools, before `replace_in_file`).
- [files/mcp-toolkits.md](files/mcp-toolkits.md), [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md), [README.md](README.md): the new toolkit.

### Test evidence
- Cloud, commit `d6b9c3d`, Go 1.27.4: the new tests by name ([2026-11-12_001939Z_code-nav_d6b9c3d](../HistoryTest/runs/2026-11-12_001939Z_code-nav_d6b9c3d/RUN.md), pass, 8 tests); the whole Go gateway suite with the race detector ([2026-11-12_001950Z_gateway_d6b9c3d](../HistoryTest/runs/2026-11-12_001950Z_gateway_d6b9c3d/RUN.md), pass); `govulncheck` ([2026-11-12_002150Z_gateway_d6b9c3d](../HistoryTest/runs/2026-11-12_002150Z_gateway_d6b9c3d/RUN.md), no vulnerabilities found); the whole suite again on the merge with main `7fc104a` ([2026-11-12_002403Z_gateway_fc3377a](../HistoryTest/runs/2026-11-12_002403Z_gateway_fc3377a/RUN.md), pass).
- Not run yet: a real stack with a real node and model, and Windows (PC).

## 2026-11-12 - Peer-gateway archive: signed web app images

### Added
- `scripts/release.py`: the peer-gateway archive's `RELEASE-IMAGES.env` lists `P2P_WEB_IMAGE` and `P2P_INGRESS_IMAGE` (the web app and its TLS front for the `web` profile of `deploy/gateway/compose.yml`) when the release published them, pinned to their digests. `README-RELEASE.txt` lists every image line and, only when both web images are there, the step `docker compose --profile web up -d --no-build`.

### Changed
- Docs: [features/release-products.md](features/release-products.md), [configuration/gateway-compose.md](configuration/gateway-compose.md) (`P2P_WEB_IMAGE`, `P2P_INGRESS_IMAGE`), [platform-roadmap.md](platform-roadmap.md) phase 6.

### Test evidence
- Cloud: `scripts/test_release.py` (30 tests, one new); `docker compose --profile web config` in an archive-shaped folder without the web source resolves all three digest-pinned images. HistoryTest link in the PR.

## 2026-11-12 - Autopilot and Auto Improve: per-mission minute limit (`max_minutes`)

### Added
- Go gateway: `POST /v1/missions` takes `max_minutes` (1 to `max_hours`×60), a finer wall-clock limit checked before every step together with `max_hours`; the smaller wins and the mission stops with the reason `max_minutes`. Mission reads show `max_minutes`. Requests can only shorten a mission (CWE-770). Tests `TestWallClockSpent`, `TestMissionMinuteLimitStops` and new refusals in `TestMissionToggleAndAccess`.
- `deploy/smoke_autopilot.py`: sets `max_minutes` five minutes below `SMOKE_AP_TIMEOUT_S`, so long eval tasks end with a recorded reason. See [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md).

## 2026-11-12 - Idle-time self-training in the Rust node (ADR-023 slice S2b, part 3)

Requested by Pheonix on 2026-11-11 (idle nodes of the network learn from each other, opt-in per node). Fourth node language for the safe parts (level A: no weights are trained or exchanged). Guide: [features/network-self-training.md](features/network-self-training.md) section 2.3d.

### Added
- Rust node: the `self_training` block of `node.json` (same keys, defaults and ranges as the other nodes), the idle detector with `idle_ready` and `idle_blocked_by` in the heartbeat and on `/status`, the `self_training` summary in the capabilities message, the refusal gate for `eval_job` and `train_job`, and the `eval_job` worker (`src/selftrain.rs`, `src/selftrain_eval.rs`). Off by default.
- Rust node: `src/abortable.rs`, a small HTTP/1.1 client for the one streamed eval request that another thread can stop at once (it shuts the socket down, and every read also wakes every 100 ms to look at the stop flag); `Ollama::generate_stream` uses it, so real work stops an idle evaluation within about 100 ms.
- Rust node readings: power source on Linux (`/sys/class/power_supply`, a peripheral's battery ignored) and on Windows (`GetSystemPowerStatus`), time since the last input on Windows (`GetLastInputInfo`), local time from the operating system (`localtime_r`, `GetLocalTime`; UTC if neither answers).
- `tests/selftrain.rs` (26 tests, the 238 shared `self_training` cases of `P2P-AI-Nodes/spec/vectors.json` and the stoppable client), 18 node tests in `tests/integration.rs` and 2 in `src/abortable.rs`.
- `scripts/selftrain_e2e.py --node rust`: the real Go gateway against the real Rust node ([commands/selftrain-e2e.md](commands/selftrain-e2e.md)). The script builds the node with `cargo build --locked`.

### Changed
- `P2P-AI-Nodes/spec/NODE-SPEC.md` sections 3.2 and 10: `eval_job` and `self_training` are implemented by the Go, Python, TypeScript and Rust nodes.
- Rust node: `Node::drain` also waits, within the shutdown grace, for a background model load or a running idle eval; one that does not end in time is reported as abandoned instead of holding shutdown.

### Limits (stated so nobody assumes otherwise)
- On macOS the Rust node cannot read the power source or the last input, so with the default `never_on_battery: true` it is never idle there. On Linux the last input is unknown (as in the other nodes).
- The Rust node runs the GPU vendor tool without a time limit (unchanged from its heartbeat); a tool that hangs inside an eval's idle probe holds that eval, not real jobs, and shutdown gives up on it after its grace period. A time limit is a follow-up.
- The Windows calls are type-checked for Windows in the cloud but have not run on Windows yet (queued for the PC batch).
- Not built: the C++ node; the switch in the container entrypoint (a node in Docker cannot opt in yet).

### Dependencies
- None added or changed (the client uses `std`, `serde_json` and `rustls`, already in the crate). `cargo audit` on 2026-11-12 (cargo-audit 0.23.0, RustSec database with 1458 advisories): no advisory for the 139 locked crates ([HistoryTest/runs/2026-11-12_001200Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001200Z_node-rust_a7228ca/RUN.md)).

### Test evidence
- Rust node suite: [HistoryTest/runs/2026-11-12_001044Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001044Z_node-rust_a7228ca/RUN.md), `cargo test --locked`, cloud: 142 passed, 0 failed.
- End to end, real Go gateway with the real Rust node: [HistoryTest/runs/2026-11-12_000827Z_selftrain_a7228ca](../HistoryTest/runs/2026-11-12_000827Z_selftrain_a7228ca/RUN.md), `python3 scripts/selftrain_e2e.py --node rust`, cloud: 18 of 18 checks. Because the script changed, also with the Go node: [HistoryTest/runs/2026-11-12_001655Z_selftrain_a7228ca](../HistoryTest/runs/2026-11-12_001655Z_selftrain_a7228ca/RUN.md), 18 of 18 checks.
- Windows type check and clippy (code and tests, `x86_64-pc-windows-gnu`): [HistoryTest/runs/2026-11-12_001119Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001119Z_node-rust_a7228ca/RUN.md), cloud: pass, no warning in the new files. Nothing ran on Windows.
- Deliberate faults: [HistoryTest/runs/2026-11-12_001223Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001223Z_node-rust_a7228ca/RUN.md): 24 faults put into the self-training code one at a time; every one made at least one test fail (24 of 24). A first run before the last two tests were added ([HistoryTest/runs/2026-11-11_235914Z_node-rust_1fef64c](../HistoryTest/runs/2026-11-11_235914Z_node-rust_1fef64c/RUN.md), same product code, verdict partial) caught 22: the 100 ms look at the stop flag inside a read and the shutdown's wait for a running eval had no test; one test was added for each.
- `cargo audit`: [HistoryTest/runs/2026-11-12_001200Z_node-rust_a7228ca](../HistoryTest/runs/2026-11-12_001200Z_node-rust_a7228ca/RUN.md), cloud: no advisory for the 139 locked crates (RustSec database, 1458 advisories, fetched 2026-11-12).
- All runs on commit `a7228ca` (the branch with main merged in), cloud container. Not run: anything on Windows or macOS, anything in Docker, a real model. `gitleaks` is not installed in the cloud container.

## 2026-11-12 - Web fetch in the main stack: profile `web` and the real-stack check `web-e2e`

### Added
- `deploy/compose.yml`: profile `web` starts the egress proxy (`egress`) and the web runner (`web`) next to the node, on two new networks: `net-internal` (`internal: true`, the runner and the proxy) and `net-out` (the proxy only). The runner reads the gateway's real public key from `gateway_pub`. The node mounts the runner's socket volume `web_sock` read-only and takes `P2P_NODE_WEB_SOCKET`; it stays on `p2p` only. The node waits for `web` when the profile is on.
- `deploy/smoke_web.py` and service `web-e2e` (profile `webtest`, [commands/smoke-web.md](commands/smoke-web.md)): the whole chain through the gateway's API (switch per key role, availability, a page as untrusted text, links, `max_chars`, refusals by the gateway and by the proxy, chat completions), with an optional agent run whose request to a new host waits for an approval (`SMOKE_MODEL`). The script is copied into the dev image (`deploy/Dockerfile.node`).

### Changed
- [configuration/deploy-compose.md](configuration/deploy-compose.md): the new variables, services, networks and volume, an example run and troubleshooting; [features/web-fetch.md](features/web-fetch.md) section 4 shows the main-stack check.

### Test evidence
- Cloud, commit `f4ebe73`: images built from an empty cache ([2026-11-12_000014Z_web-fetch_f4ebe73](../HistoryTest/runs/2026-11-12_000014Z_web-fetch_f4ebe73/RUN.md), pass); the whole chain in proxy mode `docs` ([2026-11-12_000146Z_web-fetch_f4ebe73](../HistoryTest/runs/2026-11-12_000146Z_web-fetch_f4ebe73/RUN.md), pass, 22 of 22) and mode `open` with a name that resolves to a private address ([2026-11-12_000233Z_web-fetch_f4ebe73](../HistoryTest/runs/2026-11-12_000233Z_web-fetch_f4ebe73/RUN.md), pass, 22 of 22); the compose hardening check ([2026-11-12_000314Z_security-scan_f4ebe73](../HistoryTest/runs/2026-11-12_000314Z_security-scan_f4ebe73/RUN.md), pass, 112 of 112).
- Not run yet: the same on the PC (Windows, Docker Desktop, unmodified Dockerfiles, no CA override) and the agent-run part with a real model.

## 2026-11-12 - Peer-node archive: signed sandbox runner images; setup reads RELEASE-IMAGES.env

### Added
- `scripts/release.py`: the peer-node archive's `RELEASE-IMAGES.env` lists every published sandbox runner image (`P2P_SANDBOX_IMAGE_BASE`, `P2P_SANDBOX_IMAGE_DEV_CORE_DEBIAN12`, ... one line per preset), pinned to its digest; the archive README lists them all and says that setup picks them up.
- `deploy/peer-node/setup.sh` and `setup.ps1`: inside a release archive (`../../RELEASE-IMAGES.env`), `--image`, `--sandbox-image` and the image of every extra runner OS come from that file when not given. Only `name@sha256:<64 hex>` values are taken; anything else is ignored. Explicit options win.
- Extra runner OS: `.env` gets `P2P_SANDBOX_IMAGE_DIGEST_<OS>`; `compose.os.<os>.yml` passes it to its own runner, so each runner reports its own image digest instead of the main runner's.

### Changed
- `--sandbox` works with every `--lang` (all five nodes forward `run_job` since #327); the "needs the Go node" refusal is gone.
- Docs: [commands/peer-node-setup.md](commands/peer-node-setup.md) (new section "Release archive images"), [configuration/peer-node-compose.md](configuration/peer-node-compose.md), [features/release-products.md](features/release-products.md), [features/toolchain-manifests.md](features/toolchain-manifests.md), [platform-roadmap.md](platform-roadmap.md) phases 3, 4 and 6.

### Fixed
- `setup.sh` exited with status 1, silently and before writing `.env`, on every run without `--amd` since 2026-11-10 (#226): a `$( [ ... ] && printf ...)` inside an assignment under `set -e`. Its tests had been skipping instead of failing; they now assert.

### Test evidence
- Cloud: `scripts/test_setup_images.py` (10 tests, including six new release-file cases) and `scripts/test_release.py` (29 tests); HistoryTest links in the PR.
- Not run yet: `setup.ps1` on Windows PowerShell 5.1 (no PowerShell in the cloud).

## 2026-11-11 - Web fetch, gateway side: the `web_fetch` tool for clients and agent runs (EXPERIMENTAL, off by default)

Step 3, gateway half, of [features/node-net-compose-desktop-design.md](features/node-net-compose-desktop-design.md); requested by Pheonix (volunteer nodes that can read the web, public internet only, kept apart from the volunteer's LAN). Page: [features/web-fetch.md](features/web-fetch.md).

### Added
- Go gateway: toolkit `web` 0.1.0 with the tool `web_fetch {url, links?, max_chars?}` (kind and access class `net`, approval rule `new_host`), manifest `deploy/toolkits/web.json`. The gateway never fetches a page itself: it signs a `web_fetch` command for an approved node at the caller's trust level whose capabilities carry a valid `net` record (a web runner with `network: internal`), and returns the page as text marked `untrusted: true` with a notice, every field of the node's answer checked.
- Settings `GATEWAY_NET_TOOLS` (`off` default, `admin`, `all`), `GATEWAY_NET_ALLOWED_HOSTS` (public names or leading-dot domains, at most 256, no wildcard), `GATEWAY_NET_MAX_TEXT_BYTES` (4096 to 1048576, default 65536); in the wizard schema and passed through by `deploy/compose.yml`.
- Agent runs: the first request of a run to a host that is not in `GATEWAY_NET_ALLOWED_HOSTS` waits for the run owner's approval (`access: "net"`, the full address); approved hosts are listed in the run's `net_hosts` (at most 32, then `net_host_limit`); a run that read a page says `web_content: true`; a system note tells the model that page text is untrusted and that no secrets or file contents belong in an address. New refusal codes `net_not_allowed`, `net_unavailable`, `net_host_limit`.
- Example arguments of `web_fetch` for small models (`agent_examples.go`).

### Changed
- Autopilot Auto-approve never approves a `web_fetch` to a new host, and approves nothing more (no write, no command) for a run that holds web content. Not switchable.
- Chat completions with `p2p.tools` refuse every tool that can wait for an approval (write tools, `run_command`, `web_fetch`), not only write tools.
- `approval_timeout_s` is accepted for a run whose only approval-capable tool is `web_fetch`; its refusal message names the tools that can wait.
- The log line of a failed `web_fetch` names the fixed page error code (never the address).
- Toolkit registry: kind `net` and access class `net` ([files/mcp-toolkits.md](files/mcp-toolkits.md)).

### Test evidence
- Cloud, commit `ea8a0c2`: the new tests by name with the race detector ([2026-11-11_234759Z_web-fetch_ea8a0c2](../HistoryTest/runs/2026-11-11_234759Z_web-fetch_ea8a0c2/RUN.md), pass, 15 tests); the whole gateway module with `gofmt`, `go vet` and the race detector ([2026-11-11_234832Z_gateway_ea8a0c2](../HistoryTest/runs/2026-11-11_234832Z_gateway_ea8a0c2/RUN.md), pass); `govulncheck` on Go 1.27.4 ([2026-11-11_235018Z_gateway_ea8a0c2](../HistoryTest/runs/2026-11-11_235018Z_gateway_ea8a0c2/RUN.md), no vulnerabilities found).
- Node side on the PC (Windows, Docker Desktop), main `f31ced4`: [2026-11-11_192112Z_web-fetch_f31ced4](../HistoryTest/runs/2026-11-11_192112Z_web-fetch_f31ced4/RUN.md), pass.
- Not run yet: a real stack with the gateway, a node and its web runner (next step, needs the runner in `deploy/compose.yml`), and the gateway half on Windows.

## 2026-11-11 - Idle-time self-training in the TypeScript node (ADR-023 slice S2b, part 2)

Requested by Pheonix on 2026-11-11 (idle nodes of the network learn from each other, opt-in per node). Third node language for the safe parts (level A: no weights are trained or exchanged). Guide: [features/network-self-training.md](features/network-self-training.md) section 2.3c.

### Added
- TypeScript node: the `self_training` block of `node.json` (same keys, defaults and ranges as the Go and Python nodes), the idle detector with `idle_ready` and `idle_blocked_by` in the heartbeat and on `/status`, the `self_training` summary in the capabilities message, the refusal gate for `eval_job` and `train_job`, and the `eval_job` worker (`src/selftrain.ts`, `src/selftrain_eval.ts`). Off by default.
- TypeScript node: `Http.abortableLines` and `OllamaClient.generateStream`, a streamed backend request that can be destroyed from outside while it connects, while the backend is silent and between lines, so real work stops an idle evaluation within about 100 ms.
- `test/selftrain.test.ts` (39 tests): the 238 shared `self_training` cases of `P2P-AI-Nodes/spec/vectors.json` and the node against a mock gateway and a mock Ollama.
- `scripts/selftrain_e2e.py --node typescript`: the real Go gateway against the real TypeScript node ([commands/selftrain-e2e.md](commands/selftrain-e2e.md)). The script compiles the node into its work folder with the compiler `npm ci` installed and downloads nothing.

### Changed
- `P2P-AI-Nodes/spec/NODE-SPEC.md` sections 3.2 and 10: `eval_job` and `self_training` are implemented by the Go, Python and TypeScript nodes; the TypeScript node's power-source reading is Linux only.
- TypeScript node: `Node.drain()` is public (the tests call it) and waits for a running idle evaluation for at most the 5 s shutdown grace.

### Limits (stated so nobody assumes otherwise)
- On Windows and macOS the TypeScript node cannot read the power source or the last user input: Node.js has no call for either and the node starts no program to find out. The power source is then `unknown`, which counts as on battery, so with the default `never_on_battery: true` the node is never idle there. On a Windows laptop use the Go or Python node.
- Not built: the Rust and C++ nodes; the switch in the container entrypoint (a node in Docker cannot opt in yet).

### Dependencies
- None added or changed. `npm audit` in `P2P-AI-Nodes/TypeScript` on 2026-11-11: 0 vulnerabilities (the two development packages `typescript` and `@types/node`; the node has no runtime package).

### Test evidence
- TypeScript node suite: [HistoryTest/runs/2026-11-11_194614Z_node-typescript_2d18b56](../HistoryTest/runs/2026-11-11_194614Z_node-typescript_2d18b56/RUN.md), `npm test`, cloud: 261 tests, 257 passed, 4 skipped (one needs a real Ollama, three need Windows), 0 failed.
- End to end, real Go gateway with the real TypeScript node: [HistoryTest/runs/2026-11-11_194627Z_selftrain_2d18b56](../HistoryTest/runs/2026-11-11_194627Z_selftrain_2d18b56/RUN.md), `python3 scripts/selftrain_e2e.py --node typescript`, cloud: 18 of 18 checks.
- The same script with the Go node ([HistoryTest/runs/2026-11-11_194741Z_selftrain_2d18b56](../HistoryTest/runs/2026-11-11_194741Z_selftrain_2d18b56/RUN.md)) and with the Python node ([HistoryTest/runs/2026-11-11_194852Z_selftrain_2d18b56](../HistoryTest/runs/2026-11-11_194852Z_selftrain_2d18b56/RUN.md)), because the script changed: 18 of 18 checks each.
- After merging main (which had changed the node's discovery code): [HistoryTest/runs/2026-11-11_195128Z_node-typescript_c88a7ca](../HistoryTest/runs/2026-11-11_195128Z_node-typescript_c88a7ca/RUN.md), `npm test` on commit `c88a7ca`: 257 passed, 4 skipped, 0 failed.
- The first four runs are on commit `2d18b56`, cloud container. Also done, not archived: 18 deliberate faults put into the node one at a time; each made at least one test fail. Not run: anything on Windows or macOS, anything in Docker, a real model. `gitleaks` is not installed in the cloud container.

## 2026-11-11 - Security: Go 1.27.4 in every Go build image

Remediation of GO-2026-6859 / CVE-2026-97054 (an HTTP/1 server can crash through a race in `net/http` `MaxBytesReader`), found by `govulncheck` on the pinned Go 1.27.3. Details: [SECURITY-LOG.md](SECURITY-LOG.md).

### Changed
- The pinned Go build image of 17 Dockerfiles under `deploy/` and of `scripts/release.py` is now `golang:1.27.4-alpine@sha256:0a5f7fe7...` (was `golang:1.27-alpine@sha256:fa3d5968...`, Go 1.27.3). Every Go binary of the project is built with it: gateway, federation hub, Go node, sandbox runner (also inside the dev sandbox images), egress proxy, web runner, their probes and the ingress.
- The `gotool` stage of the three `dev-systems` sandbox images names its tag as `golang:1.27.4-bookworm`; its digest is unchanged and already held Go 1.27.4.
- Docs that named the old image: [features/sandbox-runner.md](features/sandbox-runner.md), [features/dev-images.md](features/dev-images.md), [features/web-fetch.md](features/web-fetch.md), [features/egress-proxy.md](features/egress-proxy.md), [features/ci-security-scanning.md](features/ci-security-scanning.md), [configuration/gateway-compose.md](configuration/gateway-compose.md).

### Test evidence
- Cloud, commit `c9b6587`: Go versions inside the old and new images ([2026-11-11_192543Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_192543Z_security-scan_c9b6587/RUN.md), pass); `govulncheck` on Go 1.27.4 for the gateway ([2026-11-11_192544Z_gateway_c9b6587](../HistoryTest/runs/2026-11-11_192544Z_gateway_c9b6587/RUN.md)) and the node module ([2026-11-11_192547Z_node-go_c9b6587](../HistoryTest/runs/2026-11-11_192547Z_node-go_c9b6587/RUN.md)): no vulnerabilities found; the Go stage of 15 Dockerfiles built from an empty cache and the gateway compiled inside the pinned image, every binary `go1.27.4` and clean in binary mode ([2026-11-11_193348Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_193348Z_security-scan_c9b6587/RUN.md), pass; first attempt [2026-11-11_193015Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_193015Z_security-scan_c9b6587/RUN.md) kept as fail, a defect of the test script); both Go test suites with the race detector on Go 1.27.4 ([2026-11-11_192632Z_gateway_c9b6587](../HistoryTest/runs/2026-11-11_192632Z_gateway_c9b6587/RUN.md), [2026-11-11_192916Z_node-go_c9b6587](../HistoryTest/runs/2026-11-11_192916Z_node-go_c9b6587/RUN.md), pass); pin rules and 40 unit tests ([2026-11-11_192542Z_security-scan_c9b6587](../HistoryTest/runs/2026-11-11_192542Z_security-scan_c9b6587/RUN.md), pass); egress check 23 of 23 ([2026-11-11_193250Z_egress_c9b6587](../HistoryTest/runs/2026-11-11_193250Z_egress_c9b6587/RUN.md)) and web runner check 26 of 26 ([2026-11-11_193256Z_web-fetch_c9b6587](../HistoryTest/runs/2026-11-11_193256Z_web-fetch_c9b6587/RUN.md)) on the rebuilt images.
- Not run yet: Docker builds of the two gateway images and the full sandbox images, and `trivy` on them (requested from the PC queue).

## 2026-11-11 - C++ node forwards sandbox jobs (run_job, cancel_run); every node language now can

### Added
- C++ node: `sandbox_socket` config key and `src/sandbox.cpp`, the same forwarding as the Python, TypeScript and Rust nodes: the runner's record as `sandbox` in capabilities (re-checked every 30 s), gateway-signed `run_job` and `cancel_run` envelopes passed unchanged, one job at a time, the mode and origin rules, bounded runner answers. Uses the pinned cpp-httplib over `AF_UNIX`, no new dependency. Unix hosts only: on Windows `sandbox_socket` is a config error. No `node_features` ([features/sandbox-runner.md](features/sandbox-runner.md)).

### Changed
- `deploy/node-native-entrypoint.sh` accepts `P2P_NODE_SANDBOX_SOCKET` for every `P2P_NODE_LANG` (it refused `cpp`).

## 2026-11-11 - Rust node forwards sandbox jobs (run_job, cancel_run)

### Added
- Rust node: `sandbox_socket` config key and `src/sandbox.rs`, the same forwarding as the Python and TypeScript nodes: the runner's record as `sandbox` in capabilities (re-checked every 30 s), gateway-signed `run_job` and `cancel_run` envelopes passed unchanged, one job at a time, the mode and origin rules, bounded runner answers. A small HTTP/1.0 client over `std::os::unix::net::UnixStream`, no new crate. Unix hosts only: on Windows `sandbox_socket` is a config error. No `node_features` ([features/sandbox-runner.md](features/sandbox-runner.md)).
- `deploy/node-native-entrypoint.sh` accepts `P2P_NODE_SANDBOX_SOCKET` for `P2P_NODE_LANG=rust`; only the C++ node is refused now.

## 2026-11-11 - Nodes: reputation in auto re-selection (all five nodes)

### Changed
- `discovery: "auto"` re-selection in the Python, Go, TypeScript, Rust and C++ nodes now remembers each gateway's probe outcome over the last 4 rounds and switches only to a gateway that answered in at least the last 2 and failed none of the last 4. A new gateway that is fast once, or a gateway that flaps, no longer pulls nodes away. First start still picks the fastest open gateway. Memory only, at most 256 gateways. See [features/node-discovery.md](features/node-discovery.md).

## 2026-11-11 - Idle-time self-training in the Python node, with test cases shared by every node (ADR-023 slice S2b, part 1)

### Added
- Python node: the `self_training` block of `node.json` (same keys, defaults and ranges as the Go node), the idle detector with `idle_ready` and `idle_blocked_by` in the heartbeat and on `/status`, the `self_training` summary in the capabilities message, the refusal gate for `eval_job` and `train_job`, and the `eval_job` worker (`P2P-AI-Nodes/Python/p2pnode/selftrain.py`, `selftrain_eval.py`). Off by default; nothing is trained, loaded or downloaded.
- `AbortableStream` in the Python node's HTTP helper: a streamed request that another thread can end at once, used so an idle evaluation yields to real work without waiting for the model's next token.
- `P2P-AI-Nodes/spec/vectors.json` section `self_training`: 238 cases (config blocks, time windows, idle readings and the reasons they give, the settling period and daily budget, `eval_job` bodies, the answer cap, why a running evaluation stops, probe intervals, Linux power-supply directories). The Go node (`selftrain_vectors_test.go`) and the Python node (`tests/test_selftrain.py`) both run them.
- `scripts/selftrain_e2e.py --node python`: the real Go gateway against the real Python node ([commands/selftrain-e2e.md](commands/selftrain-e2e.md)).
- Docs: [features/network-self-training.md](features/network-self-training.md) section 2.3b, three troubleshooting rows; NODE-SPEC sections 3.2 and 10 name the vectors and state the rules they pin.

### Fixed
- Go node: a time window written with a sign, such as `"+1:00-02:00"`, was read as 01:00. Each part of `HH:MM` must now be exactly two ASCII digits; anything else is a config error at start-up.
- Go node: on Linux, the battery of a wireless mouse or keyboard appears in `/sys/class/power_supply`. While it was discharging the node reported `on_battery` and never turned idle. A battery whose `scope` is `Device` is ignored now.

### Changed
- Go node: an invalid `eval_job` is always answered with `invalid_argument` and the message `invalid eval_job` (an invalid task used to say `invalid eval_job task`). The body checks moved into one function that the shared cases test directly.
- `P2P-AI-Nodes/spec/gen_vectors.py` writes identical `compression` strings on every Python build: the gzip header byte that names the writer's operating system is fixed. The committed values did not change.
- Node Manager: a new `node.json` written by the settings page no longer pins the default `self_training` block (the node fills it in, as for `tls` and `hardware`).

### Not built (stated so nobody assumes it)
- The TypeScript, Rust and C++ nodes. A switch for the block in the container entrypoint: a node started by `deploy/node-native-entrypoint.sh` cannot opt in yet. A field in the Node Manager settings page.

### Test evidence
- Python node suite: [HistoryTest/runs/2026-11-11_191837Z_node-python_38347ab](../HistoryTest/runs/2026-11-11_191837Z_node-python_38347ab/RUN.md), `python -m pytest -q tests`, cloud: 772 passed, 6 skipped, 0 failed (the shared `self_training` cases, the node against mock gateway and mock Ollama; the one Windows-only test is skipped on Linux).
- Go node suite with the race detector: [HistoryTest/runs/2026-11-11_192018Z_node-go_38347ab](../HistoryTest/runs/2026-11-11_192018Z_node-go_38347ab/RUN.md), `go test ./... -race -count=1`, cloud: pass (4 packages with tests, 0 failed).
- Go node type-check for Windows: [HistoryTest/runs/2026-11-11_192106Z_node-go_38347ab](../HistoryTest/runs/2026-11-11_192106Z_node-go_38347ab/RUN.md), `GOOS=windows go vet ./...`, cloud: pass (compiles code and tests for Windows; runs nothing on Windows).
- End to end, real Go gateway with the real Python node: [HistoryTest/runs/2026-11-11_192107Z_selftrain_38347ab](../HistoryTest/runs/2026-11-11_192107Z_selftrain_38347ab/RUN.md), `python3 scripts/selftrain_e2e.py --node python`, cloud: 18 of 18 checks.
- End to end, real Go gateway with the real Go node: [HistoryTest/runs/2026-11-11_192223Z_selftrain_38347ab](../HistoryTest/runs/2026-11-11_192223Z_selftrain_38347ab/RUN.md), `python3 scripts/selftrain_e2e.py`, cloud: 18 of 18 checks.
- All five runs are on commit `38347ab` (this change merged with main). Not run: anything on Windows, anything in Docker, a real model. `gitleaks` and `govulncheck` are not installed in the cloud container; no dependency was added or changed.

## 2026-11-11 - Autopilot plan: which files do the failing tests reach? (import reach)

### Added
- `missions_reach.go` (Go gateway): the plan prompt lists import chains from the failing test files ("test_app.py -> app.py -> util.py") for Python and relative JavaScript/TypeScript imports, so a small model can see that the code under test calls into a second file. Cause: eval round 4, `two_files`, where the model rewrote `app.py` 16 cycles in a row and never opened `util.py`. Same switch as the repository map (`GATEWAY_AUTOPILOT_REPO_MAP`, default true); no new setting. Docs: feature page, "Import reach".

### Verified
- Cloud only: `go vet`, `go test -race ./...` in `P2P-AI-Gateways/Go` and the new `TestImportReach` (chain, budget, no test file, hostile module names). Not run on a real model yet.

## 2026-11-11 - Fix: `diagnostics` was refused by every real sandbox runner (`quality` 0.1.1)

Found by the PC run on main `c61c989` ([HistoryTest/runs/2026-11-11_140902Z_toolkits_c61c989](../HistoryTest/runs/2026-11-11_140902Z_toolkits_c61c989/RUN.md)): `diagnostics` answered `400 invalid_argument` on a real stack.

### Fixed
- Go gateway, `quality` toolkit 0.1.1: the checker program of `diagnostics` is sent to the sandbox runner as one argument, and a runner accepts at most 4096 bytes per argument. The one program for all seven checkers was 6,019 bytes, so every real runner refused it. Each checker now has its own program built from fixed parts (2,179 to 3,155 bytes). The unit tests ran the program with a local `python3` and never passed it through a runner, which is why they did not see it. [features/quality-toolkit.md](features/quality-toolkit.md) section 6.
- The same fault made the lint gate of the edit tools and the check after a write in agent runs return no `diagnostics` on a real node; both use this tool and work again with 0.1.1.
- `diagnostics` findings use `/` in paths on every operating system (a Windows runner printed `src\bad.py`).
- Tests on Windows: `TestRunPythonWithRealInterpreter` gives Python the full environment on Windows (with `PATH` alone the launcher printed a notice instead of running the program) and writes its marker path with forward slashes; tests that need `python3` skip when the name is a store stub that runs nothing.

### Added
- Go gateway: before a sandbox tool's step is sent to a node it is checked against the runner's limits (1 to 64 arguments of at most 4096 bytes). A tool that builds a larger step now answers `500 internal` with a clear message and a log line that names the tool, instead of the node's `invalid_argument`.
- `TestDiagnosticsProgramsFitTheRunner` (gateway) fails when any checker program grows over the limit; `TestParseJobArgumentSizeLimit` (Go node, sandbox runner) pins the limit and both sides of the boundary.
- `deploy/smoke_toolkits.py`: with the sandbox profile, `diagnostics` must run with each of its seven checkers in the real runner ([commands/smoke-toolkits.md](commands/smoke-toolkits.md)).
- Test evidence sections in [features/quality-toolkit.md](features/quality-toolkit.md) and [features/compose-lab.md](features/compose-lab.md); the PC runs are linked in [features/edit-toolkit.md](features/edit-toolkit.md) and [features/egress-proxy.md](features/egress-proxy.md).

### Test evidence
- Cloud, commit `85c53d7`: [2026-11-11_191136Z_toolkits_85c53d7](../HistoryTest/runs/2026-11-11_191136Z_toolkits_85c53d7/RUN.md) (the gateway's steps for all seven checkers accepted and run by the node module's real runner code; an argument of 6,019 bytes refused, as on the PC: pass), [2026-11-11_191138Z_gateway_85c53d7](../HistoryTest/runs/2026-11-11_191138Z_gateway_85c53d7/RUN.md) (12 tests around the fix: pass), [2026-11-11_191146Z_node-go_85c53d7](../HistoryTest/runs/2026-11-11_191146Z_node-go_85c53d7/RUN.md) (Go node module: pass), [2026-11-11_191219Z_gateway_85c53d7](../HistoryTest/runs/2026-11-11_191219Z_gateway_85c53d7/RUN.md) (`compose_check` tests, 6: pass), [2026-11-11_191232Z_gateway_85c53d7](../HistoryTest/runs/2026-11-11_191232Z_gateway_85c53d7/RUN.md) (whole Go gateway suite with the race detector: pass).
- The fault and the two Windows test failures: [2026-11-11_140902Z_toolkits_c61c989](../HistoryTest/runs/2026-11-11_140902Z_toolkits_c61c989/RUN.md) and [2026-11-11_141037Z_security-scan_c61c989](../HistoryTest/runs/2026-11-11_141037Z_security-scan_c61c989/RUN.md) (test PC, both partial).
- Not run yet: `diagnostics` 0.1.1 in a sandbox image on a real stack and the Windows tests on Windows (requested from the PC queue).

## 2026-11-11 - Web fetch, node side: a web runner that can only reach the egress proxy

Requested by Pheonix on 2026-11-11 (volunteer nodes that can read the public internet, "separate from the volunteer's LAN network"). Step 3, node half, of [features/node-net-compose-desktop-design.md](features/node-net-compose-desktop-design.md). Experimental and off by default.

### Added
- Web runner `p2pweb` 0.1.0 (`P2P-AI-Nodes/Go/cmd/p2pweb`, `internal/webrunner`; image `deploy/Dockerfile.web`, 11.3 MB on `scratch`): fetches one public page with `GET` through the egress proxy and returns its text (headings, lists, tables and code kept as plain text), its title and, when asked, up to 40 links. It serves the node on a Unix socket (`GET /v1/web/info`, `POST /v1/web/fetch`) and has no network port. [features/web-fetch.md](features/web-fetch.md), [commands/p2pweb.md](commands/p2pweb.md).
- Go node: config key `web_socket` (`P2P_NODE_WEB_SOCKET` in `deploy/node-native-entrypoint.sh`, Go node only). With it the node forwards gateway-signed `web_fetch` commands unchanged to the runner, reports the runner's record as `net` in its capabilities, and applies its mode and origin rules. Without it every `web_fetch` is refused (`net_tools_disabled`). The node itself never fetches a page.
- Node command `web_fetch{request_id, url, links?, origin?}`, the `net` capabilities record and `web_socket` in `P2P-AI-Nodes/spec/NODE-SPEC.md` (sections 3, 3.2, 10).
- `deploy/compose.egress.yml`, profile `web`: services `web`, `web-keygen` and `web-check`, volumes `web_sock` (tmpfs), `web_keys`, `web_probe`. `p2pweb-probe` plays the gateway with a throw-away key and runs 26 checks over the socket. [configuration/compose-egress.md](configuration/compose-egress.md).
- Page to text without a new dependency: a one-pass scanner in the Go standard library that drops scripts, styles, hidden elements and invisible characters, with a fuzz target and a linear-time test.

### Not built (stated so nobody assumes it)
- The gateway half: no `web_fetch` tool for models, no `GATEWAY_NET_TOOLS` switch, no approval of new hosts, no routing by the `net` record. Nothing sends a `web_fetch` command yet except the test client.
- `deploy/compose.yml` and `deploy/peer-node/compose.yml` do not start the web runner.
- Browser, search and Context7 lookups (design step 6). Only the Go node forwards `web_fetch`.

### Test evidence
- Cloud, commit `2660b37`: [2026-11-11_184829Z_node-go_2660b37](../HistoryTest/runs/2026-11-11_184829Z_node-go_2660b37/RUN.md) (node module, vet for three operating systems and all tests with the race detector: pass), [2026-11-11_184913Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_184913Z_web-fetch_2660b37/RUN.md) (web runner and node forwarding, 26 tests: pass), [2026-11-11_184943Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_184943Z_web-fetch_2660b37/RUN.md) (fuzzing, 121,195 inputs: pass), [2026-11-11_185156Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185156Z_web-fetch_2660b37/RUN.md) and [2026-11-11_185218Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185218Z_web-fetch_2660b37/RUN.md) (real Docker, proxy modes `docs` and `open`: 26 of 26 checks each; the cloud's TLS-intercepting authority was trusted by a test-only override), [2026-11-11_185250Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185250Z_web-fetch_2660b37/RUN.md) (without the override the runner refuses the intercepted certificate: pass), [2026-11-11_185356Z_web-fetch_2660b37](../HistoryTest/runs/2026-11-11_185356Z_web-fetch_2660b37/RUN.md) (fail-closed start, 16 of 16), [2026-11-11_185359Z_node-entrypoint_2660b37](../HistoryTest/runs/2026-11-11_185359Z_node-entrypoint_2660b37/RUN.md) (entrypoint, 12 of 12).
- Vulnerability scan: [2026-11-11_185529Z_node-go_2660b37](../HistoryTest/runs/2026-11-11_185529Z_node-go_2660b37/RUN.md) (**fail**: GO-2026-6859 in the Go 1.27.3 standard library, not new with this change), [2026-11-11_185533Z_node-go_2660b37](../HistoryTest/runs/2026-11-11_185533Z_node-go_2660b37/RUN.md) (Go 1.27.4: nothing found). The pinned Go image is updated in a separate change.
- Not run yet: Docker Desktop for Windows (requested from the PC queue).

## 2026-11-11 - HistoryTest: Autopilot eval round 4 recorded (5 of 10, failures are logic now, not broken files)

### Added
- `HistoryTest/runs/2026-11-11_145500Z_autopilot_8c8bc8b`: all ten eval tasks on one build (qwen2.5-coder:7b, CPU, main 8c8bc8b with the write guard #311). calc, off_by_one, two_bugs, lru_cache and intervals passed; two_files (one hour limit at cycle 16), slugify, inventory, csv_line and config_merge failed. No failed task ended with a broken file any more: they fail on wrong logic (two_files keeps rewriting `app.py` and never fixes `util.py`; slugify strips nothing; inventory lists sold-out items; csv_line drops doubled quotes; config_merge changes its input). Same overall pass rate as rounds 2 and 3 (5 of 10), different failure mode.

### Changed
- `deploy/smoke_autopilot.py`: saves the agent runs of a mission that did not finish (they had no dossier, so their events were never kept) and prints `write_guard: cleaned=.. text_breaks_syntax=.. edit_breaks_syntax=..` per run, so the next round shows whether the write guard fired. Test script only.

## 2026-11-11 - TypeScript node forwards sandbox jobs (run_job, cancel_run)

### Added
- TypeScript node: `sandbox_socket` config key and `src/sandbox.ts`, the same forwarding as the Python node (#315): the runner's record as `sandbox` in capabilities (re-checked every 30 s), gateway-signed `run_job` and `cancel_run` envelopes passed unchanged, one job at a time, the mode and origin rules, bounded runner answers. No `node_features`: inputs by reference and workspace snapshots stay with the Go node ([features/sandbox-runner.md](features/sandbox-runner.md)).
- `deploy/node-native-entrypoint.sh` accepts `P2P_NODE_SANDBOX_SOCKET` for `P2P_NODE_LANG=typescript`.

## 2026-11-11 - Experience records shared between gateways through a federation hub (ADR-023 slice S3)

### Added
- Go gateway, member side: `GATEWAY_EXPERIENCE_SHARE` (default `false`) sends this gateway's own `route`, `recipe` and `antipattern` records to its federation hub (`POST /v1/member/experience`, 32 records every 10 minutes, round after round); `GATEWAY_EXPERIENCE_ACCEPT_TRUST` (default `none`; `trusted`, `public`) stores the records other members shared, which arrive as the new signed command `fed_experience`. Both need `GATEWAY_EXPERIENCE=true`.
- Go gateway, hub side: `GATEWAY_FEDERATION_HUB_EXPERIENCE` (default `false`) relays records between members that opted in. The hub checks every record, sets where it came from (a pseudonym of the member and the level the member was approved at) and keeps no record.
- A closed record shape on the wire, checked by the hub and again by the receiver: task type from the menu, an operating-system label in a fixed grammar (the sender cuts image names off), a model name, tool names from the checking gateway's own registry, four counts, an origin level. Facts (free text) are never shared.
- Foreign records are stored apart from the gateway's own (`experience/foreign.json`), with caps per origin and in total; counts sent again replace the old ones. `GET /v1/experimental/experience?origin=foreign` lists them; `DELETE /v1/experimental/experience/origin/{m-<12 hex>}` (admin) removes one origin's records.
- Counters `experience_shared`, `experience_received`, `experience_refused` in the member status and `experience_in`, `experience_out`, `experience_refused` per member on the hub; log events with counts only.
- Docs: [features/network-self-training.md](features/network-self-training.md) section 2.1b, [features/federation-member.md](features/federation-member.md) section 2.6, [features/federation-hub.md](features/federation-hub.md) section 2.5, [files/experience-store.md](files/experience-store.md), the three settings in [configuration/gateway-compose.md](configuration/gateway-compose.md) and [commands/federation-hub.md](commands/federation-hub.md).

### Changed
- A federation member now knows three command types instead of two. `fed_experience` is refused (`experience_off`) unless the operator set `GATEWAY_EXPERIENCE_ACCEPT_TRUST`; the threat rows in the federation pages say so.
- `GET /v1/experimental/experience` answers now name their `origin` (`local` by default) and the summary has `foreign_total`.

### Not built (stated so nobody assumes it)
- Nothing reads foreign records into a prompt or a routing decision. The per-project switch `share_experience`, the `offers_experience` advert flag, per-record signatures and the other three gateways (Python, TypeScript, Rust) are not part of this change.

### Test evidence
- [HistoryTest/runs/2026-11-11_144844Z_gateway_ca68b30](../HistoryTest/runs/2026-11-11_144844Z_gateway_ca68b30/RUN.md) (whole Go gateway suite with the race detector: pass, 4 packages, 0 failed, 1 skipped), [HistoryTest/runs/2026-11-11_145044Z_gateway_ca68b30](../HistoryTest/runs/2026-11-11_145044Z_gateway_ca68b30/RUN.md) (the 17 experience tests by name, 13 of them new: pass), [HistoryTest/runs/2026-11-11_145048Z_gateway_ca68b30](../HistoryTest/runs/2026-11-11_145048Z_gateway_ca68b30/RUN.md) (`GOOS=windows go vet ./...`: pass; it type-checks the code and tests for Windows and runs nothing there). After merging main: [HistoryTest/runs/2026-11-11_145225Z_gateway_68e1c91](../HistoryTest/runs/2026-11-11_145225Z_gateway_68e1c91/RUN.md) (whole suite again: pass). All on a cloud Linux container, hub and members as real gateway instances in one process. Not tested: two gateways and a hub in Docker over TLS, a Windows run, real Autopilot records (PC batch).

## 2026-11-11 - Smoke switch for nodes without inputs by reference

### Added
- `SMOKE_SANDBOX_NO_INPUTS` (`deploy/smoke.py`, `deploy/compose.yml`): with `1` the sandbox smoke expects a run with `inputs` to be refused with `503`, for a node that does not download inputs (the Python node), instead of running it ([configuration/deploy-compose.md](configuration/deploy-compose.md)).

## 2026-11-11 - Python node forwards sandbox jobs (run_job, cancel_run)

### Added
- Python node: `sandbox_socket` config key and `p2pnode/sandbox.py`. With a p2psandbox runner's socket the node sends the runner's record as `sandbox` in capabilities (re-sent when the runner appears or goes, checked every 30 s) and forwards gateway-signed `run_job` and `cancel_run` envelopes unchanged, one job at a time, with the same mode and origin rules as the Go node. It lists no `node_features`, so the gateway sends it no inputs by reference and no workspace snapshots ([features/sandbox-runner.md](features/sandbox-runner.md)).
- `deploy/node-native-entrypoint.sh` accepts `P2P_NODE_SANDBOX_SOCKET` for `P2P_NODE_LANG=python`.

## 2026-11-11 - Python, TypeScript and Rust gateways refuse requirements instead of ignoring them

### Changed
- The Python, TypeScript and Rust gateways keep no peer capability records, so they now answer a chat request (`/v1/chat/completions`, `/api/chat`, `/api/generate`) that carries a non-null `requirements` with `503` `no_capacity`, and `GET /v1/models?requirements=...` with an empty list. Before, `requirements` was ignored and the request went to any peer. A missing or null `requirements` is unchanged ([features/peer-capabilities.md](features/peer-capabilities.md)).

## 2026-11-11 - Model list filter by requirements (Go gateway)

### Added
- `GET /v1/models?requirements=<URL-encoded JSON>` in the Go gateway: the same object a chat request carries in `requirements` (languages, tools, os, distro, arch, mcp_toolkit, verification). The list holds only models that at least one peer meeting it can serve, and `providers`, `clusters` and `digests` count only those peers. A malformed value is a `400`. Without the parameter nothing changes ([features/peer-capabilities.md](features/peer-capabilities.md), roadmap section 3).

## 2026-11-11 - Sandbox images dev-data-ubuntu2604 and dev-data-ubi9

### Added
- `deploy/Dockerfile.sandbox.dev-data-ubuntu2604` and `deploy/Dockerfile.sandbox.dev-data-ubi9`: the matching `dev-core` image plus numpy, pandas and pyarrow from the dev-data hash lock.
- Release images `sandbox-dev-data-ubuntu2604` and `sandbox-dev-data-ubi9` (`scripts/release.py` `IMAGES` and `MANIFEST_IMAGES`); `setup.sh` / `setup.ps1` accept both for `--sandbox` (first and only entry).

### Fixed
- The probe's Python module check (`deploy/probe-platform.sh` and the Go gateway's `probeToolsScript`) runs `python3 -E -P` instead of `python3 -I`. On UBI 9, `-I` also hides `/usr/local` site-packages (Red Hat ties it to the no-user-site flag), so the dev-data modules were never listed and runs needing them got 503. `-E -P` still ignores `PYTHON*` variables and keeps the current directory off `sys.path`.

### Changed
- `deploy/requirements/sandbox-dev-data.txt` also lists the cp312 (UBI 9) and cp314 (Ubuntu 26.04) wheels; the versions are unchanged and the same on all three Pythons.

## 2026-11-11 - Write guard: `write_file` in agent runs fixes or refuses text that cannot parse

### Added
- Write guard (`agent_write_guard.go`, [features/edit-toolkit.md](features/edit-toolkit.md)): for `write_file` calls of agent runs in the Go gateway. Before the approval prompt is built, line breaks that arrived as the two characters backslash and n are written as real line breaks when the file type proves it and the fixed text is verified (Python, Go, JSON; C, C++, Java and shell only for a whole file on one line); a Python or Go file whose new text cannot parse is answered to the model with `text_breaks_syntax` (line and problem) and is not written, and the owner is not asked. After the write the result carries `text_fixed`, `syntax_error` (a `.json` file that is not valid JSON) and the lint gate's `diagnostics`.
- Python line check (`py_quick.go`): four problems that can be seen from the lines of a file without running anything (a backslash outside a string, unexpected indent, missing indented block, unindent to no open level). It never reports a file Python accepts; where it cannot know (tabs, form feeds, deep nesting) it reports nothing.
- Setting `GATEWAY_AGENT_WRITE_GUARD` (default `true`), in `deploy/compose.yml`, the setup wizard and [configuration/gateway-compose.md](configuration/gateway-compose.md).
- Event `tool.cleaned` carries `fix: "literal_newlines"` and `line_breaks` for such a fix; `tool.failed` has the new code `text_breaks_syntax` ([features/agent-runs.md](features/agent-runs.md)).

### Changed
- `replace_in_file` and `apply_patch` refuse an edit that gives a Python file one of the four line problems when the file had none before (`edit_breaks_syntax`, as for Go and JSON).

### Why
- Autopilot eval round 2 (`HistoryTest/runs/2026-11-11_085500Z_autopilot_be60b4a`): a 7B model lost two of five tasks to files it broke with `write_file` (line breaks escaped twice, a body not indented) and repeated the same write, because the first answer about it was a test log several steps later.

### Verified
- Cloud: `go vet ./...` and `go test ./... -race -count=1` in the Go gateway pass (`HistoryTest/runs/2026-11-11_142154Z_gateway_51bf421`, merged with main; before the merge `HistoryTest/runs/2026-11-11_141837Z_gateway_15d7b80`; one commit earlier `HistoryTest/runs/2026-11-11_141450Z_gateway_55c76ec`). The guard's own tests, with an agent run against a fake node: a refused file gets no approval and no write, the approval shows the fixed text, result fields and events are as documented (`HistoryTest/runs/2026-11-11_141659Z_gateway_55c76ec`).
- Python line check against a real Python 3.13: 9,761 files that Python compiles, none reported; 800 copies broken in the two ways of the eval, none missed, no false alarm (`HistoryTest/runs/2026-11-11_141700Z_gateway_55c76ec`).
- Not yet run with a real small model: the Autopilot thread repeats the eval on the test PC.

## 2026-11-11 - Idle evaluation jobs between the Go node and the Go gateway (ADR-023 slice S2c)

### Added
- Go gateway: `GATEWAY_SELF_TRAINING` (default `false`), `GATEWAY_SELF_TRAINING_SCORE_TRUST` (default `trusted`) and `GATEWAY_SELF_TRAINING_EVAL_HOURS` (default 24). When on, an attached node that opted in (`self_training` with kind `eval`) and reports `idle_ready` gets one signed `eval_job`: eight short questions with known answers, built per job from random numbers, for one model it has loaded. The gateway grades the answers itself and keeps pass counts per model digest, environment and node trust level (`selftrain/scores.json` under the workspace folder). `GET /v1/experimental/self-training` shows settings, counters and scores; `POST /v1/admin/self-training/pause` and `.../resume` are a persisted admin switch. No model is trained, and scores do not influence routing yet.
- Go node: the `eval_job` worker. It runs only after the `self_training` gate, only on a model that is already loaded, only while the node itself is `idle_ready` with minutes left for the day. It stops at once for an inference job, a sandbox job or a model load (`preempted`), when an idle condition turns false (`idle_lost`), when its model is unloaded (`model_unloaded`) and on shutdown. Answers are returned cut to 400 bytes; the time is booked against `max_minutes_per_day`; start and end are written to the node's log. New heartbeat blocker `idle_work`.
- `scripts/selftrain_e2e.py` ([commands/selftrain-e2e.md](commands/selftrain-e2e.md)): native end-to-end check with the real Go gateway and the real Go node (no Docker).
- `deploy/mock_ollama.py` (test only): `MOCK_OLLAMA_HOST` (`0.0.0.0` default, or `127.0.0.1` for native runs).
- NODE-SPEC section 3.2: the `eval_job` command; section 10: the `idle_work` token.

### Fixed
- Go node tests did not compile for Windows since #296: `selftrain_test.go` called `linuxOnBattery`, which exists only in non-Windows builds. The test moved to `idle_other_test.go` with the same build constraint. **Correction of the record:** #296 reported `GOOS=windows go vet` as passing; that run was made before the test file existed and did not cover it. The product code was not affected. Checked now in [HistoryTest/runs/2026-11-11_141255Z_node-go_200aa36](../HistoryTest/runs/2026-11-11_141255Z_node-go_200aa36/RUN.md).

### Test evidence
- [HistoryTest/runs/2026-11-11_140901Z_node-go_200aa36](../HistoryTest/runs/2026-11-11_140901Z_node-go_200aa36/RUN.md) (Go node suite, pass), [HistoryTest/runs/2026-11-11_140944Z_gateway_200aa36](../HistoryTest/runs/2026-11-11_140944Z_gateway_200aa36/RUN.md) (Go gateway suite, pass), [HistoryTest/runs/2026-11-11_141132Z_selftrain_200aa36](../HistoryTest/runs/2026-11-11_141132Z_selftrain_200aa36/RUN.md) (end to end, 18 of 18), [HistoryTest/runs/2026-11-11_141255Z_node-go_200aa36](../HistoryTest/runs/2026-11-11_141255Z_node-go_200aa36/RUN.md) (Windows compile check, pass). Both suites again on the merge of main into the branch: [HistoryTest/runs/2026-11-11_141410Z_node-go_ef1aecc](../HistoryTest/runs/2026-11-11_141410Z_node-go_ef1aecc/RUN.md), [HistoryTest/runs/2026-11-11_141441Z_gateway_ef1aecc](../HistoryTest/runs/2026-11-11_141441Z_gateway_ef1aecc/RUN.md) (pass). Not yet run: a real model, Windows, Docker (PC batch).

## 2026-11-11 - Autopilot smoke: a finished task re-marked noop is not a lost task

### Fixed
- `deploy/smoke_autopilot.py`: the check "finished tasks are never lost" compared `tasks_done` over time, but by design a done task whose run changed no file is re-marked `noop` (not progress) and leaves `tasks_done`. That made the check fail on four of five tasks in eval round 3, also on a passed mission. It now counts `noop` tasks with `tasks_done` and only reports a drop beyond that. Test script only; no gateway change. Round 3 results stay as recorded (the failed check there is this harness fault).

## 2026-11-11 - HistoryTest: Autopilot eval round 3 recorded (2 of 5 harder tasks passed)

### Added
- `HistoryTest/runs/2026-11-11_110300Z_autopilot_c59c66a`: eval round 3 on the PC (qwen2.5-coder:7b, CPU, main c59c66a) on the five harder tasks. inventory and intervals passed; lru_cache and config_merge stopped at max_cycles 6, csv_line hit the one hour task limit at cycle 14. Plans were clean, rollback worked (no unavailable or failed snapshots). With round 2 the 7B model solves about half of the tasks.

### Found
- The smoke check "tasks_done never went down" failed on four of five tasks with the same value every cycle, also on a passed mission: it looks like a test-script check that does not fit missions whose task list the model rewrites. Needs a look before the next round.
- csv_line ran 14 cycles and 8 candidates without a stop reason inside an hour: a wall-clock budget per mission would help.

## 2026-11-11 - Sandbox image dev-systems-ubi9

### Added
- `deploy/Dockerfile.sandbox.dev-systems-ubi9`: `dev-core-ubi9` plus `clang-21.1.8-2.el9` and `cmake-3.31.8-3.el9` (pinned UBI RPMs) and the same digest-pinned Go 1.27 and Rust 1.88 stages as the Debian variant.
- Release image `sandbox-dev-systems-ubi9` (`scripts/release.py` `IMAGES` and `MANIFEST_IMAGES`); `setup.sh` / `setup.ps1` accept `--sandbox dev-systems-ubi9` (first and only entry).

## 2026-11-11 - Egress proxy for a node's internet tools (`p2pegress` 0.1.0, experimental)

### Added
- `p2pegress` (`P2P-AI-Nodes/Go/internal/egress`, `cmd/p2pegress`): an HTTP proxy that is the only way out for a volunteer node's future web runner. It carries `CONNECT host:443` and plain `GET`/`HEAD` on port 80 to public addresses and refuses private, loopback, link-local, carrier-NAT, metadata and other special addresses after resolving the name, IP literals in every spelling, local-only names, other ports, request bodies on plain HTTP and URLs over 2048 bytes. It resolves a name once and connects to the address it judged (DNS rebinding). Modes `docs` (allow-list, [files/egress-docs-allowlist.md](files/egress-docs-allowlist.md)) and `open` (block list); limits per minute, per day, per connection. Step 2 of [features/node-net-compose-desktop-design.md](features/node-net-compose-desktop-design.md). Requested by Pheonix. See [features/egress-proxy.md](features/egress-proxy.md), [commands/p2pegress.md](commands/p2pegress.md).
- `p2pegress-probe` (`cmd/p2pegress-probe`), `deploy/Dockerfile.egress` (two `scratch` images) and `deploy/compose.egress.yml` ([configuration/compose-egress.md](configuration/compose-egress.md)): the proxy between an `internal: true` network and an ordinary one, and a check container that tries a direct connection, the LAN, the host, metadata addresses and other ports from the internal network.

### Changed
- The design page records the decision of 2026-11-11: tested compose stacks run on the volunteer's own Docker behind the node's broker.

### Verified
- Cloud: `go vet ./...` (linux and `GOOS=windows`) and `go test ./internal/egress -race -count=1` in the Go node (every refused address class, mixed DNS answers, rebinding, targets, modes, limits, redirects, log content). Real Docker run in the cloud (Linux, Docker 29): `docker compose -f deploy/compose.egress.yml up --build --exit-code-from egress-check` passed every check in mode `docs`, and in mode `open` with a public name that resolves to 192.168.1.1. Not yet run on Docker Desktop for Windows (PC batch). Nothing uses the proxy yet. HistoryTest runs `2026-11-11_134506Z_egress_622c3a8`, `2026-11-11_134530Z_node-go_622c3a8`, `2026-11-11_134613Z_egress_622c3a8`, `2026-11-11_134640Z_egress_622c3a8`.

## 2026-11-11 - HistoryTest: Autopilot eval round 2 recorded (3 of 5 passed)

### Added
- `HistoryTest/runs/2026-11-11_085500Z_autopilot_be60b4a`: eval round 2 on the PC (qwen2.5-coder:7b, CPU, main be60b4a with constrained plans, repo map, rollback and best-of-N). calc, off_by_one and two_bugs passed; two_files and slugify stopped at max_cycles after the model wrote broken files (literal `\n` text, bad indentation). Baseline was 5 of 5, single samples. Rollback and snapshots worked (rolled_back 5 and 4, no unavailable or failed snapshots); plans were clean; the event-log chain check passes now.

### Found
- Follow-up candidates: refuse or roll back at once a write that turns a compiling file into one that does not (the lint gate covers `replace_in_file` and `apply_patch`, this run used `write_file`), and normalise literal backslash-n in `write_file` content.

## 2026-11-11 - HistoryTest: first PC runs recorded, wider redaction rule

### Added
- Four Autopilot runs from the test PC in `HistoryTest/runs/`: the end-to-end run on 62b8d4f with its raw logs and the test project before and after (23 of 23), the eval baseline on c27a02c with its five task logs and four finished projects (95 of 100 checks, partial), and two runs known only from reports (e9 on fdca8cb, e10 on 6b51a91), labelled as reports without logs.
- `/mnt/project-files/history-in/<area>/<run>/` is the hand-over place for raw logs from the PC (project workspace, not in the repository).

### Fixed
- `scripts/history_test.py`: the redaction rule for `NAME=value` secrets now covers every name with a `_KEY` / `-KEY` part, `SIGNING_KEY`, `CREDENTIAL`, `_SEED` and `_SALT`. A compose configuration dump in the first imported PC log held `GATEWAY_SIGNING_KEY` of a throw-away test stack, which the first rule set would have stored. It was caught before the commit. Names that say public (`gateway_public_key_hex`, `PUBKEY_FILE`) are left alone. All 18 runs on main and this branch pass `verify` with the new rule, so no earlier record holds such a value.

### Found
- Eval task `two_files`: the model passed by rewriting `app.py` and left the bug in `util.py`; the smoke script saved only the file the task lists, so the finished project could not be rebuilt. Follow-up: save every file of the finished project and report fixes outside the expected files.

### Verified
- Cloud: `python3 -I scripts/test_history_test.py` (17 pass, run `HistoryTest/runs/` area `history-test`), `python3 scripts/history_test.py verify --base origin/main` (18 runs ok, including the runs other threads recorded). The unit tests of each rebuilt finished project were re-run in the cloud and pass.

## 2026-11-11 - Go gateway: experience store (ADR-023 slice S1); trainer backend requirements recorded

### Added
- Go gateway: `GATEWAY_EXPERIENCE` (default false) and `GATEWAY_EXPERIENCE_MAX_RECORDS` (5000). When on, the gateway keeps **experience records** of what its Autopilot runs taught, without project text: a `route` count per task type, model and environment; the completed tool sequence of a finished task as a `recipe`, of a failed task as an `antipattern`; a recipe earns a pass when the mission's acceptance checks pass; admins add `fact` records (cleaned, 400 bytes, credential shapes refused). Identity by SHA-256 of the canonical content, evidence merging, 90-day expiry, cap with lowest-evidence-first eviction, owner-only atomic state file that fails start-up when damaged. API `GET|POST /v1/experimental/experience`, `DELETE /v1/experimental/experience/{id}` (`experience.go`, `experience_api.go`; [features/network-self-training.md](features/network-self-training.md) section 2.1a). Nothing reads records into prompts yet.
- Design: section 2.4.1 of the same page records the maintainer's requirement that adapter training (level B, not built) run CPU-only, on a passed-through GPU, next to a host Ollama with a GPU, and inside Docker: one trainer sidecar image with `cpu`, `cuda`, `rocm` backends chosen by the node; ADR-023 decision 6 amended. The maintainer chose "safe parts only for now": level B stays design.

### Verified
- [HistoryTest/runs/2026-11-11_091545Z_gateway_c27fda6](../HistoryTest/runs/2026-11-11_091545Z_gateway_c27fda6/RUN.md): `go test ./... -race -count=1` in the Go gateway, cloud, pass (4 packages, 1 skipped). New tests: task-type menu, identity and merging, cap and expiry, tampered and damaged files, tool-sequence extraction, run and mission observation incl. a check that no title, path or id leaks into a record, the API (off, list, admin-only facts, cleaning, size and credential refusals, delete), config caps.

## 2026-11-11 - Coordinator uses peer reputation

### Changed
- The `peer_capacity` recommendation no longer suggests the fastest peer blindly: stale records and peers under 80% of their last 20 probes are skipped, peers first seen a day or more ago come before new ones, and the text gives the age and recent answer rate.

### Added
- Recommendation `peer_directories_down` (warning) when no peer directory answered and the peer list is the last known one.

## 2026-11-11 - HistoryTest: an archive of every test run (development record, not a product feature)

### Added
- `HistoryTest/` at the repository root: one folder per test run (`runs/<date>_<time>Z_<area>_<commit>/`) with `RUN.md` (what was tested and why, how, results, failures, verdict, how to reproduce), `manifest.json` (run facts, SHA-256 of every file, link to the run before), `command.txt`, `environment.md`, `results/`, `logs/`, `projects/input`, `projects/output`, `projects/diff.patch`, `artifacts/`, and `INDEX.csv` plus a table in [HistoryTest/README.md](../HistoryTest/README.md). It covers all testing of the project, by every thread and on every machine. Nothing in the product reads it.
- `scripts/history_test.py` (`run`, `add`, `note`, `invalidate`, `index`, `verify`), documented in [commands/history-test.md](commands/history-test.md): wraps a test command or imports logs from another machine, redacts secrets and personal details, never copies secret-looking files or model weights, and checks the records (checksums, chain, index, secret scan, append-only against a Git ref).
- `CLAUDE.md` Section 9 "Test History Archive" with workflow step 7, a "Test history" line in Security Notes, "Test evidence" in feature docs and a ground rule: no test is reported as passed without archived evidence.
- First records: the recorder's own tests, the Go gateway tests and the Autopilot eval tasks with each test project before and after its reference fix (see the table in `HistoryTest/README.md`).

### Changed
- Root `.dockerignore` excludes `HistoryTest` from image build contexts.

### Verified
- Cloud only: `python3 -I scripts/test_history_test.py` (17 pass); `python3 scripts/history_test.py verify` on the recorded runs. gitleaks is not installed in the cloud container, so only the built-in secret scan ran there.

## 2026-11-11 - Compose safeguards (`compose-lab` 0.1.0) and the design for internet tools on volunteer nodes

### Added
- `compose_check {path}` (`compose_policy.go`, `compose_tools.go`, Go gateway, new toolkit `compose-lab`): reads a Docker compose file of the project and answers with a verdict, one finding per setting a volunteer's node would refuse, and a safe version of the file. The rules are an allow-list ([files/compose-allowlist.md](files/compose-allowlist.md)): bind mounts in every spelling, the Docker socket, published ports, host and external networks, privileges, builds, `env_file` and file secrets are removed; every network becomes internal; `cap_drop: ALL`, `no-new-privileges`, limits and `restart: "no"` are always written; `${VAR}` is escaped. Read only: nothing is started. See [features/compose-lab.md](features/compose-lab.md).
- [features/node-net-compose-desktop-design.md](features/node-net-compose-desktop-design.md): design for internet tools on volunteer nodes that cannot reach the LAN (egress proxy, `web_fetch`, `web_search`, Context7, Playwright), compose testing behind the allow-list, and Desktop Commander style sessions and toolkit bundles per operating system. Requested by Pheonix.

### Changed
- New dependency of the Go gateway: `go.yaml.in/yaml/v3` v3.0.6 (YAML reader for `compose_check`).

### Verified
- Cloud only: `go vet ./...`, `go test ./... -race -count=1` in the Go gateway (a compose file with every known back door, a safe file, refused files, repeated keys, an alias bomb, the tool route with a viewer). OSV lookup for the new dependency on 2026-11-11: no known vulnerability. `govulncheck` was not run in the cloud (PC batch).

## 2026-11-11 - Go node: `self_training` config block and idle detector (ADR-023 slice S2a)

### Added
- Go node: the `self_training` block of `node.json` (NODE-SPEC section 10; `enabled` default false, `kinds`, `idle_after_s`, `windows`, `max_minutes_per_day`, `max_disk_gb`, `max_gpu_util_pct`, `allow_gpu_with_loaded_models`, `require_no_user_input`, `never_on_battery`, `preempt_s`; every range checked at start-up). When enabled, the node judges from its own readings whether it is idle (no jobs, sandbox or auto-load, CPU, RAM, GPU and temperature under the caps, inside the time windows, not on battery or unknown power, no recent user input on Windows, daily minute and disk budgets) and, after `idle_after_s` of quiet, reports `idle_ready: true` in its heartbeat with `idle_blocked_by` reasons otherwise; the capabilities message carries a `self_training` summary and `/status` the operator view (`selftrain.go`, `idle_other.go`, `idle_windows.go`). No idle work runs yet: the `eval_job` worker is slice S2c.
- Refusal gate: `eval_job` and `train_job` are refused with `permission_denied` / `self_training_disabled` before any handler unless the operator enabled the block and listed the kind.
- `node.example.json` shows the block with its defaults; [features/network-self-training.md](features/network-self-training.md) records what is built.

### Verified
- Cloud only: `go vet` (linux and `GOOS=windows`), `go test ./internal/node -race -count=1` in the Go node, incl. new tests for config ranges, midnight-wrapping windows, every blocking condition, the settling period and daily roll-over, Linux power-supply fixtures, capabilities, heartbeat fields and the refusal gate. Windows `GetSystemPowerStatus` / `GetLastInputInfo` readings need a PC run.

## 2026-11-11 - Sandbox image dev-systems-ubuntu2604

### Added
- `deploy/Dockerfile.sandbox.dev-systems-ubuntu2604`: `dev-core-ubuntu2604` plus Ubuntu's clang and cmake (dated snapshot) and the same digest-pinned Go 1.27 and Rust 1.88 stages as the Debian variant.
- Release image `sandbox-dev-systems-ubuntu2604` (`scripts/release.py` `IMAGES` and `MANIFEST_IMAGES`); `setup.sh` / `setup.ps1` accept `--sandbox dev-systems-ubuntu2604` (first and only entry).

### Fixed
- `scripts/release.py scan`: trivy runs with `--timeout 30m`. The default 5 minutes timed out on the Rust libraries of the dev-systems image (the gate failed with a timeout instead of a verdict).

## 2026-11-11 - Rust gateway: structured logs, access log and request ids

### Added
- `GATEWAY_LOG_FORMAT` (`text` default, `json`) and `GATEWAY_ACCESS_LOG` (`true` default; must be an explicit true or false value) in the Rust gateway (`src/logging.rs`, `src/config.rs`, `src/server.rs`). Every response carries `X-Request-Id`; one access line per request, written when the response body ends, with the same fields as the Go gateway (`request_id`, `client_request_id`, `method`, `route`, `path`, `status`, `duration_ms`, `client_ip`, `key_id`, `error_code`, `job_id`, `model`, `node`, `tier`, `node_attempts`). Successful `/health` and `/metrics` requests are not logged. HTTP nodes receive the gateway's id in `X-Request-Id`. With this all four gateways share the design in [features/gateway-structured-logs.md](features/gateway-structured-logs.md).

### Changed
- The Rust gateway's free-text messages (start-up, state file warnings, node trust changes) go through one function and are JSON objects under `GATEWAY_LOG_FORMAT=json`.
- `P2P-AI-Gateways/SPEC.md`: `LOG_FORMAT` and `ACCESS_LOG` are no longer marked Go only.

### Verified
- Cloud only: `cargo test --offline` in `P2P-AI-Gateways/Rust` (all suites pass, 3 new tests). No crate added; `cargo audit` was not run.

## 2026-11-11 - Proposal: idle-time network self-training (ADR-023)

### Added
- [features/network-self-training.md](features/network-self-training.md) and ADR-023 in [DECISIONS.md](DECISIONS.md): a design, nothing built, for opt-in self-training of the decentralized network while nodes are idle. Three levels in order: signed **experience records** (recipes, OS and language facts, routing outcomes, antipatterns) produced by the gateway from its event logs and shared between gateways without changing weights; **idle detection** on the node (`self_training` config block: windows, budgets, battery, user input, preemption) with **idle evaluation jobs** (scorecard and canaries per model digest and environment); **local LoRA/QLoRA adapters** on one operator's nodes behind an evaluation gate and a catalog entry (needs the maintainer's go-ahead). Cross-operator weight exchange is not proposed: the page lists the poisoning, verification, privacy and licence problems that would have to be solved first. Includes a survey of public methods (LoRA/QLoRA, distillation, self-play, RL with verifiable rewards, DiLoCo, federated adapters, robust aggregation, model merging, experience libraries, routing policies) with a fit assessment, threats T1 to T12 with controls, caps, slices S0 to S6 with the safe-now / needs-go-ahead split, and open questions with the recommended answer applied.

## 2026-11-11 - TypeScript gateway: structured logs, access log and request ids

### Added
- `GATEWAY_LOG_FORMAT` (`text` default, `json`) and `GATEWAY_ACCESS_LOG` (`true` default; must be an explicit true or false value) in the TypeScript gateway (`src/logging.ts`, `src/config.ts`). Every response carries `X-Request-Id` (`req-` plus 16 hex characters from `node:crypto`), and one access line per request records `request_id`, `client_request_id`, `method`, `route`, `path`, `status`, `duration_ms`, `client_ip`, `key_id`, `error_code`, `job_id`, `model`, `node`, `tier` and `node_attempts`. Successful `/health` and `/metrics` requests are not logged. HTTP nodes receive the gateway's id in `X-Request-Id`, never the client's. Same design as the Go gateway: [features/gateway-structured-logs.md](features/gateway-structured-logs.md).

### Verified
- Cloud only: `npm test` in `P2P-AI-Gateways/TypeScript` (63 tests pass, 4 new). No package added; `npm audit` was not run.

## 2026-11-11 - Peer view: recent reliability and "new" / "unreliable" hints

### Added
- Each peer in `GET /v1/admin/overview` has `reliability_recent`: the share of this gateway's last 20 probes the peer answered (null until 3). The lifetime figure alone hid a peer that went bad after a long good history. The window is kept in `DGW_PEER_STATE_FILE` (`recent`, a string of at most 20 `0`/`1`, validated on load; files written before it are still accepted).
- Web Admin: the peer line shows "N% of the last 20" and a small hint, **unreliable** (under 80% lately) or **new** (first seen under a day ago). Advice only; nothing routes on it.

## 2026-11-11 - `apply_patch` with dry run, and the lint gate (`edit` 0.3.0)

### Added
- `apply_patch {patch, dry_run?}` (`patch_tools.go`, Go gateway, `edit` toolkit): a unified diff over up to 10 files, applied whole or not at all. Every hunk is checked against the files first; a hunk is placed by its content, so wrong line numbers in `@@` headers do not matter, and a hunk that does not fit is answered with the file, the hunk and the first line that differs. New files (`--- /dev/null`) and deletions are supported; Go and JSON files keep the syntax guard. Writes are pinned to the SHA-256 that was read, and a refused write puts the earlier files back. `dry_run: true` only checks. See [features/edit-toolkit.md](features/edit-toolkit.md).
- Lint gate (`edit_lint.go`): after `replace_in_file` or `apply_patch` wrote a file, the `diagnostics` checker for its type (Python, JavaScript, shell, C, C++, Go) runs in the sandbox and the findings of that file come back in the edit's answer (`diagnostics`: errors first, at most 10). Setting `GATEWAY_EDIT_LINT` (default `true`); it runs only where `GATEWAY_EXEC` allows the key.
- Agent runs: a dry run of `apply_patch` waits for no approval; before the gateway asks the owner to approve an `apply_patch` call it runs the tool's own dry run, so a patch that does not fit is answered to the model at once and never reaches the owner.
- Autopilot's Auto-approve guard reads the paths inside a patch and its text: a patch that names a protected path, carries a credential pattern or cannot be read stays pending for a person.

### Changed
- `edit` 0.2.0 to 0.3.0 (`deploy/toolkits/edit.json`, now documented in `docs/features/edit-toolkit.md`). `replace_in_file` answers may carry `diagnostics`.
- `deploy/compose.yml` passes `GATEWAY_EDIT_LINT`; the setup wizard lists it.
- `deploy/compose.yml`: the `toolkits-e2e` service builds `p2p-ai/node:dev` itself (as `autopilot-e2e` does since #286), so `run --build` cannot test with a smoke script from another checkout.

### Verified
- Cloud only: `go vet ./...`, `go test ./... -race -count=1` in the Go gateway (route tests against a fake node for several files, create, delete, dry run, refused write with undo, path refusals; agent run with dry run, refused patch and approval; lint gate with and without `GATEWAY_EXEC`). Not yet run against real sandbox images (PC queue).

## 2026-11-11 - Autopilot eval suite: five harder tasks and a task checker

### Added
- `deploy/autopilot_evals.py`: tasks `inventory`, `lru_cache`, `csv_line`, `intervals`, `config_merge`, each with a reference `solution` that is never uploaded. Reason: the first real baseline (PC, `qwen2.5-coder:7b`, main c27a02c) solved all of the first five tasks in 1 to 4 cycles, so they no longer separate engine versions for 7B models. The first five tasks are unchanged, so earlier scores stay comparable.
- `scripts/check_autopilot_evals.py` ([docs](commands/check-autopilot-evals.md)): checks that a task's tests fail as shipped and pass with its solution. Result on this change: 5 checked, 0 not sound.

## 2026-11-11 - Peer reputation survives a restart (`DGW_PEER_STATE_FILE`)

### Added
- `DGW_PEER_STATE_FILE` (decentralized TypeScript gateway): first-seen times and probe counts of other gateways are kept in a small state file, so "first seen" and "answered" in the Admin page no longer reset on every restart. Off by default.

### Changed
- Peer observations are one bounded table (5000). Before, the first-seen table was emptied completely when it filled and the probe counters were never pruned; now the peers not seen for the longest time are dropped first.

## 2026-11-11 - Admin page: federation status; Experimental tab stops calling routes that are off

### Added
- `GET /v1/admin/overview` reports `federation` (state, hub id, last error, counts; no session token or key). Web Admin shows a **Federation** card with the state, the non-zero counts and the last problem as escaped text that wraps on a phone.

### Fixed
- Web Experimental tab called `/v1/missions` and `/v1/missions/stats` every 5 seconds even when Auto Improve is off, which logged two 503 errors per refresh in the browser console. It now reads `/v1/experimental` first and skips the mission routes when the feature is off. Playwright at 390 px: no overflow, no console errors.

## 2026-11-11 - Autopilot smoke: the test image is built with the run

### Fixed
- `deploy/compose.yml`: the `autopilot-e2e` service has its own `build`, and the documented command uses `run --rm --build`. On the PC the eval batch and the 3B run each failed one check ("event log: the hash chain verifies", values `None`) although every mission passed: with the bundled Ollama nothing rebuilt `p2p-ai/node:dev`, so a newer `smoke_autopilot.py` left by another checkout ran against an older gateway. Neither the endpoint nor the check was wrong.

## 2026-11-11 - Autopilot smoke: INFO line for rollback and best-of-N

### Added
- `deploy/smoke_autopilot.py` prints `INFO rollback: ...` with the number of `snapshot_saved`, `rolled_back`, `candidate`, `rollback_unavailable`, `snapshot_failed` and `rollback_failed` events of the mission (information only, not a check).

## 2026-11-11 - Autopilot runs may use diagnostics and run_python

### Changed
- Autopilot agent runs are offered `diagnostics` (toolkit `quality`, #275) and `run_python` (exec-sandbox 0.2.0, #284) when the gateway has them, so a run can lint or try code before the next verification. Both keep their approval rules (`run_python` is an exec tool and waits for approval, or for Auto-approve); the small-model shortlist still limits each step to 8 tools.

## 2026-11-11 - `run_python`: a scratch interpreter for models (`exec-sandbox` 0.2.0)

### Added
- `run_python {code, cwd?}` (`scratch_tools.go`, Go gateway): runs a Python 3 program of at most 4000 bytes on a snapshot of the project's node copy in the sandbox (`python3 -B -X utf8 -c CODE`, no network, nothing written is kept) and returns what it prints. One program can replace many tool calls of a small model (count, filter, compute, try a function of the project), and a single string is easier for it than `run_command`'s argv list. Same access as `run_command`: `GATEWAY_EXEC`, editor role, approval per call in agent runs (the approval shows the program), not offered in MCP sessions. Docs: [features/sandbox-workspace-tools.md](features/sandbox-workspace-tools.md).

### Changed
- `exec-sandbox` 0.1.0 to 0.2.0 (`deploy/toolkits/exec-sandbox.json`).

### Verified
- Cloud only: `go vet ./...`, `go test ./... -race -count=1` in the Go gateway, incl. a test that runs the built command with a real `python3` (project import works, shell characters stay text, no bytecode files left).

## 2026-11-11 - Agent runs know where their code runs; small-model events are recorded; plan, second round

### Added
- A run with a tool that executes on the sandbox (`run_command`, `run_tests`, `diagnostics`, git tools) gets one line in the gateway's system note: the environment its commands and tests run on (as the node reports it), whether any other operating-system environment exists, and not to claim the work was tested elsewhere (`agent_environment.go`, event `run.environment`). Mission runs already carried such a line and do not get a second one.
- `environments` tool: the answer adds `current`, `other_environments`, `single_environment` and a one-sentence `note`.
- [features/tool-capability-plan.md](features/tool-capability-plan.md), section 6: what the scorecard measurements say about small models with tools, techniques from research that fit, the capabilities to build next in order, and a design for a test matrix across operating systems.
- `deploy/compose.ollama.yml` and `deploy/peer-node/compose.yml`: the model pull job prints `ollama ps` after the warm-up, so its log shows which models are loaded.

### Fixed
- The events `run.small_model`, `tools.shortlisted`, `tool.cleaned` and `tool.repair` (added 2026-11-11) were emitted but never recorded: their types were missing from the event log's allow-list, so they did not appear in `GET /v1/agents/runs/{id}/events`. The behaviour they describe (examples, shortlist, argument clean-up, repair step) was not affected. They are listed now, and `TestAgentEventTypesCoverEveryEmit` fails when a type is emitted but not listed.

### Verified
- Cloud only: `go vet ./...`, `go test ./... -race -count=1` in the Go gateway.

## 2026-11-11 - Sandbox image dev-web-debian12 (platform roadmap phase 4, `dev-web` preset)

### Added
- `deploy/Dockerfile.sandbox.dev-web-debian12`: `dev-core-debian12` plus Debian's `chromium` and `fonts-liberation` (dated snapshot) and `playwright-core` 1.64.1 (tarball checked against a SHA-256, unpacked to `/usr/local/lib/node`).
- `deploy/probe-platform.sh`: the javascript toolchain lists `chromium` as a tool when it is installed.
- Release image `sandbox-dev-web-debian12` (`scripts/release.py` `IMAGES` and `MANIFEST_IMAGES`); `setup.sh` / `setup.ps1` accept `--sandbox dev-web-debian12` (first and only entry).
- `deploy/smoke.py`: `SMOKE_SANDBOX_DEV_WEB` (a run routed by `chromium` opens a local page with playwright-core, runs its script and takes a screenshot, offline).

## 2026-11-11 - Autopilot: best-of-N for small models

### Added
- `missions_best_of_n.go` (Go gateway): for models under 8B parameters a task that did not improve the check score gets up to N agent runs (`GATEWAY_AUTOPILOT_BEST_OF_N`, default 3, 1-4; wizard and `deploy/compose.yml`), each from the best state restored by rollback, at temperatures 0, 0.3, 0.6, 0.9. Event `candidate`, mission field `candidate`. Tests `TestBestOfNOnlyForSmallModels`, `TestAutopilotBestOfNRetriesTask`. Cloud unit tests only.

## 2026-11-11 - Autopilot: rollback to the best state

### Added
- `missions_rollback.go` (Go gateway): Autopilot keeps a snapshot of the project copy at its best check score and restores it when an attempt makes things worse, using the workspace snapshot tools from #279. New setting `GATEWAY_AUTOPILOT_ROLLBACK` (default true; wizard and `deploy/compose.yml`). Events `snapshot_saved`, `rolled_back`, `rollback_failed`, `snapshot_failed`, `rollback_unavailable`; mission fields `best_snapshot`, `best_checks`. The snapshot is dropped when the mission stops. Tests `TestAutopilotRollback`, `TestAutopilotRollbackDropsOnEnd`. Cloud unit tests only.

## 2026-11-11 - Workspace snapshots: `fs-workspace` 1.3.0

### Added
- Four tools in the Go node's `fs-workspace` toolkit (`toolkits/fs-workspace/snapshots.mjs`) and in the Go gateway's tool table: `workspace_snapshot {label?}`, `workspace_restore {snapshot_id}`, `workspace_snapshots {}` and `workspace_snapshot_drop {snapshot_id? | all?}`. A snapshot is a full copy of the files of a project's node copy, kept beside it on the node (`.snap-<workspace id>`); a restore makes the workspace equal to it (changed files restored, files created since deleted). The snapshot digest uses the copy's manifest formula. At most 4 per copy; a fifth is refused. Guide: [features/workspace-snapshots.md](features/workspace-snapshots.md).
- Access: save, restore and drop are write tools (editor role, approval per call in agent runs); listing is a read tool. Saving and dropping a snapshot do not count as changes of an agent run (`toolChangesFiles`).
- Go node: snapshot tools run only on project copies; the store is removed on `workspace_drop`, `workspace_prune` and after a `workspace_materialize` (NODE-SPEC section 3.4).

### Changed
- `fs-workspace` 1.2.0 to 1.3.0, new pinned manifest digest `5456fa78…`; `deploy/toolkits/fs-workspace.json`, the gateway's `toolkitVersions` and the example calls for small models follow. A read-only node now lists 8 tools (the 7 read tools and `workspace_snapshots`).

### Verified
- Cloud only: toolkit `node --test` (53 tests, incl. damaged and tampered snapshots, links, limits, and a run under the Node.js permission model), Go node `go vet` and `go test ./...`, Go gateway `go vet` and `go test ./... -race`. Not yet run on a real stack or on Windows.

## 2026-11-11 - Sandbox image dev-data-debian12 (platform roadmap phase 4, `dev-data` preset)

### Added
- `deploy/Dockerfile.sandbox.dev-data-debian12`: `dev-core-debian12` plus numpy 2.5.4, pandas 3.1.1 and pyarrow 26.0.1 from the new hash lock `deploy/requirements/sandbox-dev-data.txt` (`.in` alongside).
- `deploy/probe-platform.sh`: the python toolchain lists `numpy`, `pandas` and `pyarrow` as tools when they are installed, so runs can require them.
- Release image `sandbox-dev-data-debian12` (`scripts/release.py` `IMAGES` and `MANIFEST_IMAGES`); `setup.sh` / `setup.ps1` accept `--sandbox dev-data-debian12` (first and only entry).
- `deploy/smoke.py`: `SMOKE_SANDBOX_DEV_DATA` (a run routed by those tools writes and reads a Parquet file offline).
- Go gateway probe job (`probe.go` `probeToolsScript`): a claimed tool also counts when it is one of those three modules and `python3 -I` finds it, so the probe confirms them (`probed`) instead of dropping them.

## 2026-11-11 - Autopilot: repository map in the plan prompt

### Added
- `missions_repo_map.go` (Go gateway): the Autopilot planner sees what the files named in the failing output or the goal define (kind, name, line), not only file names. New setting `GATEWAY_AUTOPILOT_REPO_MAP` (default true; wizard and `deploy/compose.yml`). Bounded to 8 files, 12 names per file and 1200 bytes (models under 8B) or 3000 bytes. Test `TestRepoMap`. Cloud unit tests only.

## 2026-11-11 - Auto Improve: valid JSON, near-duplicates, "do not propose again"

### Added
- `missions_improve_quality.go` (Go gateway): the Auto Improve call carries the JSON Schema of its answer (`GATEWAY_AUTO_IMPROVE_FORMAT`, default true; wizard and `deploy/compose.yml`), with one plain retry on failure (event `proposal_format_fallback`). Titles that say the same in other words are no longer stored twice (shared words, 75% overlap, light stemming). Dismissed ideas are listed to the model as rejected and block their near-duplicates. Tests `TestImproveFormatFitsNodeBounds`, `TestSimilarTitles`, `TestDismissedIdeaDoesNotComeBack`, `TestImproveFormatFallbackEvent`. Cloud unit tests only.

### Changed
- The `cycle_done` event of an Auto Improve mission adds ", N already known" when duplicates were skipped. The prompt lists the newest 40 known titles (before: the oldest 40).

## 2026-11-11 - `quality` toolkit 0.1.0: diagnostics; scorecard results with the helpers

### Added
- `diagnostics {checker, cwd?, path?}` (`quality_tools.go`, sandbox toolkit `quality`): checks source files without running them, with the checkers already in the dev images (`python`, `json`, `javascript`, `shell`, `c`, `cpp`, `go`), and returns `structured.diagnostics` with findings as file, line, column, severity, message. Fixed program, read class, no approval. No image change, no new dependency. Page `docs/features/quality-toolkit.md`, manifest `deploy/toolkits/quality.json`.
- `docs/commands/toolcall-scorecard.md`: PC results with and without `--assist`: `qwen2.5:3b` 73.3% to 90.0%, `qwen2.5-coder:7b` 96.7% to 100%, `llama3.2:1b` 23.3% to 30.0%.

## 2026-11-11 - Autopilot: plans in forced-valid JSON

### Added
- `missions_plan_format.go` (Go gateway): the Autopilot planning call carries the JSON Schema of a plan through the `format` field of `run_inference` (added with the repair step below), so Go and Python nodes make Ollama answer with valid plan JSON only. New setting `GATEWAY_AUTOPILOT_PLAN_FORMAT` (default true; in the admin wizard and `deploy/compose.yml`). A failed constrained call is repeated once without the schema and recorded as `plan_format_fallback`. Tests `TestPlanFormatFitsNodeBounds`, `TestAskPlanSendsFormatAndFallsBack`, `TestAutopilotPlanFormatFallbackEvent`. Cloud unit tests only; no real-model run yet.
- `deploy/smoke_autopilot.py` prints an INFO line with the number of `bad_json`, `no_json` and `plan_format_fallback` events of the mission.

## 2026-11-11 - Agent runs: repair step with a forced schema; nodes forward `format`

### Added
- `agent_repair.go` (Go gateway): after one call to a tool of the run is refused for its arguments, the next model call is constrained to that tool's schema through Ollama's `format`, at temperature 0 (event `tool.repair`, at most 2 per run). The answer is JSON content, read as a call and checked like any other. Item 2 of `docs/features/tool-capability-plan.md` ("constrain late").
- `run_inference` has an optional `format` (NODE-SPEC section 4). The Go and Python nodes forward a JSON Schema object of at most 16 KiB and depth 8 to `/api/chat`; anything else is dropped. Other nodes ignore the field.

## 2026-11-11 - Autopilot: environment awareness

### Added
- Autopilot missions know which environment their checks run on (from the capability record of the node or its sandbox runner) and which other environments the network has. The agent run is told so, the mission view has `environment` and `other_environments`, the dossier has `verified_on` and `not_verified_on`, and the web panel shows "Tested on". Tests `TestEnvironmentNote`, `TestEnvText`, `TestMissionEnvironment`.

## 2026-11-11 - Scorecard: assist mode, first real scores, task set version 2

### Added
- `scripts/toolcall_scorecard.py --assist`: applies the gateway's shortlist (at most 8 tools per task by word match) and example calls, so the same model can be scored with and without the helpers. The tool copies in `deploy/toolcall-tasks.json` now carry the gateway's `example`, kept in sync by `TestScorecardToolsMatchGateway`.
- First real scores (PC, plain mode) in `docs/commands/toolcall-scorecard.md`: `qwen2.5:3b` 66.7%, `qwen2.5-coder:7b` 96.7%, `qwen2.5:14b` 93.3%.

### Verified
- Model picker on the Windows PC (main 3db09fa): both AMD cards are now found (RX 580 8 GB, RX 7900 XT 20 GB) through the `Control\Video` registry key; the display-adapter class key does not exist on that machine. Docker mode says they cannot be used and plans for CPU; `--host-ollama` plans with 20 GB.

### Changed
- Task set version 2: `select-06` also accepts `git_diff` (`expect.also`).
- `git_status` and `git_diff` descriptions say in plain words what they show (changed, staged, untracked, not committed yet). Before, the word-match shortlist dropped both git tools for "which files have I changed but not committed"; a new test checks the shortlist keeps the expected tool for all 30 tasks.

## 2026-11-11 - Model picker: Windows GPU detection reads a second registry place; --debug-detect

### Fixed
- `scripts/ollama_models.py` still printed `GPUs: none` on the Windows PC with two AMD cards. Detection now reads the display-adapter class key and `Control\Video`, accepts the adapter name from three values, prefers the 64-bit memory size and falls back to the 32-bit one, and keeps one entry per card. Tested with a fake registry only; the PC re-run decides whether it is fixed.

### Added
- `--debug-detect` prints what detection tried (key names, counts, error types; no machine identifiers).

## 2026-11-11 - git toolkit 0.2.0: git_show, git_blame, git_grep

### Added
- Three read-only sandbox tools (`git_read_tools.go`): `git_show` (one commit: message and diff or a summary; revisions limited to a hexadecimal hash, `HEAD` or `HEAD~N`), `git_blame` (who last changed each line, at most 400 lines per call) and `git_grep` (fixed-text search in tracked files, 50 matches per file). Same class as the other git tools: read, no approval, exec policy and role apply. Example calls for `git_blame` and `git_grep`.
- Security: revisions after `--end-of-options`, patterns after `-e`, literal pathspecs inside `cwd`, `--no-textconv` on all three (blame runs textconv filters by default; a test with the real git binary plants a textconv filter, an external diff, a pager and an fsmonitor program and checks none ran).

## 2026-11-10 - Sandbox image dev-systems-debian12 (platform roadmap phase 4, `dev-systems` preset)

### Added
- `deploy/Dockerfile.sandbox.dev-systems-debian12`: `dev-core-debian12` plus clang, cmake, the Go toolchain (`golang:1.27-bookworm@sha256:4fa7c968...`) and the Rust toolchain (`rust:1.88-bookworm@sha256:af306cfa...`, flattened into `/usr/local` so no `RUSTUP_HOME` is needed). Pins pass `scripts/check-dockerfile-pins.py`.
- Release image `sandbox-dev-systems-debian12` (`scripts/release.py` `IMAGES` and `MANIFEST_IMAGES`); `setup.sh` / `setup.ps1` accept `--sandbox dev-systems-debian12` (as the first and only entry; other entries must be `dev-core-*`).
- `deploy/smoke.py`: `SMOKE_SANDBOX_DEV_SYSTEMS` (clang + cmake build, a Go program and a Rust program, offline); the "no runner has this toolchain" check now asks for `java`, which no image has.

### Known gaps
- The image is written but not built yet: the cloud container cannot reach the registries, so the build, probe, trivy scan and smoke run on the PC next. `dev-web`, `dev-data` and the UBI/Ubuntu variants are still to do.

## 2026-11-11 - Bundled Ollama warms every pulled model; toolkits smoke check order

### Fixed
- `deploy/compose.ollama.yml` (`ollama-pull`) and `deploy/peer-node/compose.yml` (`model-init`) warmed only the first model of the list. A node advertises only loaded models, so with `P2P_MODEL=nomic-embed-text,llama3.2:1b,qwen2.5:14b` the gateway never saw the chat model (PC run on main 4966571: 24/25). Every pulled model is now warmed in order, each bounded by `P2P_WARMUP_TIMEOUT_S` and never fatal. If they do not all fit in memory, Ollama unloads the oldest: list the model you need most last.
- `deploy/smoke_toolkits.py`: the `context_tasks` check read the `context_deps` answer (one shared variable), which failed on the PC; each answer is now checked before the next call.

## 2026-11-11 - Orchestration toolkit 0.3.0: plan_step and time_now

### Added
- `plan_step` (a stateless scratchpad for a numbered plan, one call per step, at most 20 steps; never repeats the model's text) and `time_now` (the gateway's date and time in UTC and one optional IANA time zone; the zone name is pattern-checked, the zone database is embedded). Both are read tools of the `orchestration` gateway toolkit, behind `GATEWAY_ORCHESTRATION_TOOLS`. Written from scratch after the public "Sequential Thinking" and "Time" MCP reference servers; nothing third-party is bundled.
- `plan_step` has an example call for small models.

## 2026-11-11 - Tool-calling scorecard for Ollama models

### Added
- `scripts/toolcall_scorecard.py` with `deploy/toolcall-tasks.json`: 30 fixed tasks (10 pick the tool, 8 fill the arguments, 4 two-step chains, 8 where no tool fits) run against one model on one Ollama at temperature 0; prints a score per kind and in total, `--min-score` gates a batch, `--json` for machines. Standard library only; redirects refused, model output only compared, never run. Item 7 of `docs/features/tool-capability-plan.md`.
- `TestScorecardToolsMatchGateway` (Go) fails when the tool copies in the task file differ from the gateway's tool table; `UPDATE_SCORECARD_TOOLS=1` rewrites them.
- Docs: `docs/commands/toolcall-scorecard.md`, `docs/files/toolcall-tasks.md`. Tested with a fake Ollama only; real-model scores come from the next PC batch.

## 2026-11-11 - Agent runs: example calls and temperature 0 for small models

### Added
- `agent_examples.go` (Go gateway): one valid example call for each tool with required arguments. For a model below 8 billion parameters the example is added to the tool's description, and an `invalid_arguments` refusal carries it as `hint.example`. A test checks every example against the tool's schema and path rules.
- A small model whose request set no `temperature` runs at temperature 0 (event `run.small_model`). Items 5 and 6 of `docs/features/tool-capability-plan.md`.

## 2026-11-11 - Missions: tamper-evident event log

### Added
- Mission events are hash-chained (SHA-256 over the previous hash and the event). The events endpoint returns `head_sha256` and `chain_ok`, the dossier records `events_head_sha256`, and each mission end logs `events_head`. Events stored before this change carry no hash and are accepted at the start of a log only. `deploy/smoke_autopilot.py` checks the chain. Test `TestMissionEventChain`.

## 2026-11-11 - Agent runs: tool shortlist per step for small models

### Added
- `agent_shortlist.go` (Go gateway): a model below 8 billion parameters is offered at most `GATEWAY_AGENT_TOOL_SHORTLIST` tools per step (default 8, 0 = off, 0-32): tools already called, `suggest_tools`, in Autopilot runs `run_tests` and a write tool, then the best word matches for the task. Event `tools.shortlisted`. The run's tool policy is unchanged: a tool of the run that is not offered can still be called. Item 1 of `docs/features/tool-capability-plan.md`. The setting is in the wizard schema, `deploy/compose.yml` and `docs/configuration/gateway-compose.md`.

### Changed
- `suggest_tools` and the shortlist share one scorer (`toolWordScore`); its answers are the same.

## 2026-11-11 - Autopilot: guard in front of Auto-approve

### Added
- Auto-approve guard (`GATEWAY_AUTOPILOT_AUTO_APPROVE_GUARD`, default `true`): with Auto-approve the gateway no longer approves calls that touch protected paths (CI and automation files, version control internals, key and credential files, `.env`) or write credential-shaped content. Such a call waits for a person (`auto_approve_held` event, `auto_held` in the mission view and the web panel). Setting in compose and the wizard schema. Docs: `docs/files/autopilot-approve-guard.md`. Tests `TestAutoApproveGuardPaths`, `TestAutoApproveGuardSecrets`, `TestAutopilotAutoApproveHeld`.

### Changed
- Behaviour change for Auto-approve missions: before, every waiting call was approved. Set the guard to `false` on throw-away stacks to get that back (INSECURE - DEV ONLY).

## 2026-11-11 - Agent runs: argument clean-up and helpful refusals for model tool calls

### Added
- `agent_args.go` (Go gateway): before a model's tool call is checked, slips with one reading are repaired (`"100"` for an integer, `"true"` for a boolean, a one-element list for a string, `./src/` for `src`); event `tool.cleaned` names the fields. The call is then checked against the tool's schema, and a call that does not fit is answered with `invalid_arguments` plus `hint` (`field`, `allowed`, `signature`) instead of the toolkit's short error. Items 3 and 4 of `docs/features/tool-capability-plan.md`.

### Changed
- The size caps of read tools in runs are applied before the schema check (a too-large `length` is still lowered, not refused).

## 2026-11-11 - Autopilot eval suite

### Added
- `deploy/autopilot_evals.py`: 5 small projects with failing tests (`calc`, `off_by_one`, `two_files`, `slugify`, `two_bugs`) to score Autopilot per model and engine version (after SWE-bench). `deploy/smoke_autopilot.py` picks one with `SMOKE_FIXTURE`, can skip Auto Improve with `SMOKE_SKIP_IMPROVE=1`, and writes `eval-result.json`. Copied into the node dev image; compose passes both variables. Docs: `docs/files/autopilot-evals.md`.

## 2026-11-11 - Admin page: attach a node card, model advice button

### Added
- `GET /v1/admin/overview` reports `attach` (gateway id, public key, node port, TLS on or off) and `advice` (on or off, model). Public values only; tests check that no private key field appears.
- Web Admin: an **Attach a node** card with a `node.json` snippet and a "Copy id and key" button, and an **Explain with <model>** button for the open recommendations. Checked at 390 px with Playwright: no horizontal overflow on any tab. The two 503 console messages on the Experimental tab are `/v1/missions` answering "off" when `DGW_AUTO_IMPROVE` is not set (expected).

## 2026-11-11 - Autopilot: measured outcome per attempt; context condenser in runs

### Added
- Each Autopilot attempt shown to the planner and the next run ends with the measured result after it (failing checks and tests, and BETTER / no better / WORSE than the best so far). Test `TestOutcomeNote`.
- Autopilot agent runs fold their oldest tool results (all but the newest 3, to 300 bytes) when the messages pass 4x the prompt budget, instead of failing with `context_limit`; event `context.condensed`, counted by `deploy/smoke_autopilot.py`. Test `TestCondenseMsgs`.

## 2026-11-11 - Proposal: more public MCP tools, better tool use by small Ollama models

### Added
- `docs/features/tool-capability-plan.md`: a proposal only, no code. It reviews the public MCP servers (official reference set and the popular vendor ones) against our offline sandbox model, proposes an adapter for pinned third-party servers (digest pin, hash of `tools/list`), and ranks nine changes that help small models call tools (tool shortlist per step, schema-constrained repair after a bad call, helpful refusals, argument clean-up, examples, a tool-calling scorecard). Sources and what was not verified (licences) are listed in the page.

## 2026-11-11 - replace_in_file: syntax guard and edit context (edit toolkit 0.2.0)

### Added
- `replace_in_file` refuses a Go or JSON edit that breaks a file which parsed before (`edit_breaks_syntax` with the parser message; parse only, in the gateway) and answers with the numbered lines around the change (`context`). After SWE-agent's lint-checked edit command; helps small models fix a broken edit inside the same run. Tests `TestEditSyntaxGuard`, `TestEditContext`.

## 2026-11-10 - Advice endpoint: real-model run on the PC; shorter prompt

### Changed
- `decentralized/gateway/src/advice.ts`: the model gets the 12 most severe recommendations (it said how many exist) and is asked for a first action plus at most 4 more. On the PC with the local Ollama and `qwen2.5:3b` the first run rambled through about 40 items in 10 s; the shorter prompt gave a 4-line answer in 1 s. A failed model call now shows this gateway's own routing message (for example "upstream rejected request (410)" for a delisted model) instead of only "model_error".
- `scripts/advice-real-model.mjs` skips models under 100 MB (cloud stubs); `batch/run-ts-advice.cmd` defaults to `qwen2.5:3b`. Result: exit 0, status 200, recommendations still open. Not yet run with the bundled Ollama (the toolkit and release threads own that).

## 2026-11-10 - Bundled Ollama: no host port by default, optional loopback port 11500

### Added
- The bundled Ollama never published a host port (so no clash with an Ollama on 11434); that is now stated in the Compose header and the tutorial. `deploy/compose.ollama-port.yml` is an opt-in overlay publishing it on `127.0.0.1:11500` (`P2P_OLLAMA_HOST_PORT`) so the host's `ollama` CLI can reach it. The remaining clashes with a host Ollama are GPU memory and the model list, documented.

## 2026-11-10 - context_deps: what a project's manifests declare (context-pool 0.6.0)

### Added
- Tool `context_deps` lists the dependencies declared by `go.mod`, `package.json`, `requirements*.txt` and `Cargo.toml` with their versions or ranges (dev and indirect marked), from the pool index; nothing is looked up online. Parsed with bounded RE2/JSON at most 200 per file; the outline hides them like imports. Uploads now accept `.mod` so `go.mod` can be part of a project. Toolkit smoke checks it.

## 2026-11-10 - Autopilot: assist model call cap

### Added
- `GATEWAY_AUTOPILOT_ASSIST_MAX_CALLS` (default 40, 1-1000): plans and agent runs done by a mission's assist model count in `assist_calls`; at the cap the mission goes on with its own model (`assist_capped` event). Test `TestAutopilotAssistCap`.

## 2026-11-10 - Gateway peer view: works through a directory outage; reputation signals

### Added
- `decentralized/gateway/src/peers.ts`: when every directory fails, the peer list keeps the last good records (flagged `stale: true`) until each peer's own advert expires, instead of going empty. Nothing is added from a failed fetch, so blocking the directory can hide peers for at most one advert lifetime and never invents one.
- Per-peer `first_seen_unix` and `reliability` (share of this gateway's own probes answered correctly, `null` until 3 probes). Both are measured here and never come from an advert; age is a weak signal because a throw-away key is always young. The admin page shows them and a "directory unreachable, last known record" note.
- Tests: outage test in `tests/peers.test.ts` (gateway package 52, web 20 pass).

## 2026-11-10 - Bounded model warm-up; the model picker names GPUs Docker cannot use

### Changed
- The warm-up call at the end of `model-init` (peer node) and `ollama-pull` (dev stack) is bounded by `timeout` (`P2P_WARMUP_TIMEOUT_S`, default 600) and no longer fails the job: a slow CPU can no longer hang the first start.
- `scripts/ollama_models.py` prints `amd RX 7900 XT 20GB (not usable in Docker)` instead of hiding the GPU behind "GPUs: none" when Docker cannot use it.

## 2026-11-10 - Docs: Autopilot e2e on CPU

### Changed
- `docs/commands/smoke-autopilot.md`: running on CPU with the bundled Ollama (expect 1-3 hours for a 7b, set `SMOKE_AP_TIMEOUT_S`, bound the warm-up; an unbounded warm-up hung for an hour on the PC).

## 2026-11-10 - Autopilot e2e: proves the gateway auto-approved

### Fixed
- `deploy/smoke_autopilot.py`: with `SMOKE_AUTO_APPROVE=1` the harness also approved waiting changes and won the race against the gateway, so the e8 PC run showed no `auto_approved` events. The harness now leaves approvals to the gateway when the mission has `auto_approve` (fallback after 90 s) and checks the `auto_approved` counter and events. It prints the `tool.text_calls` and `run.nudged` counts per agent run (these are run events at `/v1/agents/runs/{id}/events`, saved as `agent-run-*-events.txt`, not gateway log lines).

## 2026-11-10 - Autopilot: progress means fewer failures; failing files listed first

### Changed
- Autopilot counts a check result as progress only when it has fewer failing checks or tests than the best so far. Changed or worse failures now count toward the stall limit and change of direction (`no_progress` event); a mission that bounced between two failure states never escalated before.
- Files named in the failing output or the goal go first in the planner's file list (up to 8) and are named in the run prompt as "read these first".

## 2026-11-10 - Autopilot runs test their change before finishing

### Added
- Finish guard for Autopilot agent runs: a run that would end without changing a file, or after a change without `run_tests`, gets one of two fixed reminders and goes on (at most 2 per run; event `run.nudged`). Ordinary agent runs are unchanged.

## 2026-11-10 - Fix go vet failure in the Nodes Go module (found on the PC)

### Fixed
- `P2P-AI-Nodes/Go/internal/node/discovery_test.go` used `t.Context()` (added in Go 1.24) while the module declares `go 1.22`. It is a real portability bug, not a vet quirk: with Go 1.22/1.23 the test does not compile, and Go 1.24+ reports it through vet's `stdversion` check, which made `go vet ./...` and `go test` fail on the PC. The test now builds its context with `context.WithCancel`. `go vet ./...` is clean for the Nodes and Gateway Go modules.

## 2026-11-10 - Web: REGISTER_PER_MIN; PC batch fixes

### Added
- `REGISTER_PER_MIN` (web app, default 10, clamped 1-1000): self-registrations per client address and minute; the browser e2e suite sets 200 because it registers more than 10 users in a minute (the PC run of main d5589f4 failed 2 of 19 tests with `rate_limited` for that reason). Documented in `docs/configuration/web-env.md`.

### Fixed
- `deploy/peer-node/setup.ps1` failed on a second run with `-Force` ("SeSecurityPrivilege" from `Set-Acl` on the existing `secrets` folder, found by the PC batch): `Set-OwnerOnly` now writes only the access list through `DirectoryInfo.SetAccessControl`; the folder is still owner-only and not inherited (CWE-732).
- `scripts/test_setup_images.py` skips the POSIX-shell tests where no `sh` exists (Windows).

### Verified on the PC (main d5589f4, Windows, no containers)
- `deploy/everything/setup.ps1` with stub docker: all 5 checks pass (release image lines copied, bad lines ignored, existing value kept, ingress image used, no build). `peer-node/setup.ps1` writes `P2P_SANDBOX_IMAGE_DIGEST` for a digest-pinned sandbox image (pass); the tag-only case exited 1 in the harness and is being re-checked.
- Windows Go gateway tests for manifest, probe, platform and run code pass; web `typecheck`, lint, unit tests and `next build` pass; browser e2e 17 of 19 pass (the 2 failures were the registration limit above).
- Not mine, seen in the same run: `go vet` of `P2P-AI-Nodes/Go` on the PC's Go fails on `internal/node/discovery_test.go` (`testing.B.Context` needs Go 1.24, module says 1.22).

## 2026-11-10 - Directory: per-source cap on advertised gateway ids; advice script for a real model

### Added
- `decentralized/directory`: `Store` limits how many distinct gateway ids one source address holds (`DIRECTORY_MAX_PER_SOURCE`, default 20, 0 = off). Over the limit the publish answers 429 `source_limit`; refreshing a held id, other sources and expired records are unaffected. Before, one source could fill all 5000 slots with throw-away keys and lock honest gateways out (CWE-770). Test added (6 directory tests pass).
- `decentralized/gateway/scripts/advice-real-model.mjs`: runs the advice endpoint against a real Ollama model (skips cloud and embedding models). A PC run on 2026-11-10 found Ollama stopped, so the real-model result is pending the bundled Ollama.

## 2026-11-10 - replace_in_file edit tool for small models

### Added
- Gateway toolkit `edit` with `replace_in_file` (`edit_tools.go`, manifest `deploy/toolkits/edit.json`): reads the file from the node copy, replaces one exact `old_text` (or all with `all: true`), writes back with `expected_sha256` of what it read. Write tool: editor role, approval per call in agent runs, also in MCP write sessions. Listed as available only where the copy's node offers read_file and write_file.
- Autopilot runs offer it and the prompt prefers it for small edits; each extra run tool is added only if offered. Agent runs count successful write calls (`writes`), which Autopilot uses to tell a run that changed files.

## 2026-11-10 - Test plan for node auto discovery on real hosts

### Added
- [testing/discovery-test-plan.md](testing/discovery-test-plan.md): directory, two gateways and an auto-mode node on public hosts; steps for attach, chat, re-selection (switch and no-flap) and outages; seven pass criteria. It also records why this cannot run on one machine: the address checks refuse loopback and private addresses on purpose.

## 2026-11-10 - Autopilot Auto-approve (experimental)

### Added
- Auto-approve for Autopilot: operator switch `GATEWAY_AUTOPILOT_AUTO_APPROVE` (default false) and a per-mission `auto_approve` choice (web form checkbox with a warning). The gateway approves every write and exec call of the mission's runs, logs each one (`auto_approved` events, gateway log, counter), and doubles the run's steps and tool calls within the run limits. Withdrawing the switch stops the mission.
- The Autopilot e2e turns it on (compose passes `GATEWAY_AUTOPILOT_AUTO_APPROVE` and `GATEWAY_AUTOPILOT_ASSIST_MODELS`; `smoke_autopilot.py` starts the mission with `auto_approve` when `SMOKE_AUTO_APPROVE=1`), since that stack has no web UI.

## 2026-11-10 - Decentralized gateway: federation test skips when openssl is missing

### Fixed
- `decentralized/gateway/tests/federation.test.ts`: the member-joins-a-hub test makes a throw-away certificate with `openssl`. On a PC without it the test failed after opening servers, and the whole test run then never exited. It is now skipped with the reason "openssl is not installed". On the Windows PC the other 50 tests and `scripts/interop-python-node.mjs` (real Python node, stub Ollama) pass; the run was `batch/run-ts-attach.cmd`, `run-ts-attach-files.cmd`, `run-ts-interop.cmd`.

## 2026-11-10 - Host Ollama (AMD GPU on Windows) behind the ollama-guard proxy

### Added
- Opt-in mode where the node in Docker uses the Ollama installed on the host: `deploy/ollama_guard.py` (allow-listing proxy: chat, generate, embed, show, tags, version, ps only; pull/push/create/delete/blobs/`/v1/*` refused; strict bodies, sampling-only options with caps, fixed upstream, two upstream headers, rate/concurrency/size limits), `deploy/Dockerfile.ollama-guard`, `deploy/compose.host-ollama.yml`, `deploy/peer-node/compose.host-ollama.yml`, `setup.sh --host-ollama`, `setup.ps1 -HostOllama`. `-Amd` on Windows now points to it. `scripts/ollama_models.py --host-ollama` plans for the host's GPU. Tests `scripts/test_ollama_guard.py` (7). Docs: `features/host-ollama.md`, `tutorials/host-ollama-amd.md`.

## 2026-11-10 - Agent runs read tool calls written as text; compose node file tools

### Fixed
- PC run e7 (qwen2.5-coder:7b): every agent run ended after one model call. The model wrote its tool call as JSON text, not as native `tool_calls`. Agent runs now read such calls (plain JSON, fenced, `<tool_call>` or `{"function":...}` shapes) for the run's allowed tools only and put them through the same checks, approvals and budgets (`agent_runs_texttools.go`, event `tool.text_calls`).
- `deploy/compose.yml` passes `P2P_NODE_MCP_NODE_PATH` to the node. Without it the node runs no workspace file tools, so `read_file` failed with `tools_unsupported` while sandbox `run_tests` worked. The Autopilot e2e sets it to `/usr/local/bin/node`.

## 2026-11-10 - Autopilot assist model (Ollama cloud), check reuse, write detection fix

### Added
- EXPERIMENTAL assist model for Autopilot (`assist_model` on start, operator allow-list `GATEWAY_AUTOPILOT_ASSIST_MODELS`, default empty = off): it writes every plan and takes over the agent runs after the first fail-safe retry. Meant for Ollama cloud models; a cloud model receives file names, failing output and the files it reads. The web app's Autopilot form has an optional "Assist model" picker and shows assist calls.
- Checks are not re-run when the last agent run wrote no file (`checks_reused`), saving sandbox time.

### Fixed
- Run write detection reads the run's written files (artifacts). Writes go to the node copy, so the project-version comparison from #225/#228 marked every run as `no_edit`/`noop`.

## 2026-11-10 - Model picker: Windows GPU detection and realistic CPU plans

### Fixed
- `scripts/ollama_models.py` found no GPU on Windows with AMD cards and planned 43 GB models for a 96 GB RAM CPU run. It now reads display adapters from the registry on Windows, leaves out GPUs the Docker Ollama cannot use (AMD on Windows/macOS, Intel) with a note, and caps the CPU plan at 16 GB of fast memory.

## 2026-11-10 - Model picker script and Ollama image with baked-in models

### Added
- `scripts/ollama_models.py` reads RAM, GPU vendor, VRAM and free disk, picks per role (embedding, fast, general, coder) the largest model that fits from `deploy/ollama-models.json`, prints the stack command with the right GPU file, and with `--pull` downloads them through the dev stack's `ollama-pull` job. Cloud entries only with `--allow-cloud`.
- `deploy/Dockerfile.ollama-dev`: the digest-pinned Ollama with `P2P_PRELOAD_MODELS` baked in at build time; `deploy/compose.ollama.yml` builds the `ollama` service from it.
- Tests `scripts/test_ollama_models.py`; docs `docs/commands/ollama-models.md`, `docs/files/ollama-models.md`.

## 2026-11-10 - os-linux toolkit implemented; toolkit smoke covers it with a real model

### Added
- Toolkit `os-linux` 0.1.0 is now `available`: `os_info`, `packages_list` (optional literal filter), `disk_usage`, `processes`, `toolchains`. Each runs one fixed read-only script in the sandbox runner (no network, no approval, filter allow-listed and passed as a positional parameter, CWE-78). Services and journal tools were dropped from the manifest: the sandbox images have no init system. `TestOSLinuxToolsRunForReal` runs every script for real.
- `deploy/smoke_toolkits.py` calls the OS tools when the sandbox profile is on, and with `SMOKE_MODEL` a tool-capable model must call `os_info` and `toolchains` in an agent run (the call must show in the run's tool record).

## 2026-11-10 - Clear log wording for failing results versus real tool errors

### Changed
- The gateway log no longer calls every non-zero exit a "tool error". A command or test that ran and failed logs `failing result (tests failed: 1 passed, 1 failed, exit 1)`; a command that could not start, was not found (exit 127), timed out or was killed logs `TOOL ERROR (reason)`. Autopilot's `checks` event names each failing check with its reason. The reasons are built from numbers and fixed codes only, never runner text (CWE-117). Found in the live 7b Autopilot run: the repeating sandbox `failed` lines were the seeded failing unit test, not a toolkit fault.

## 2026-11-10 - Autopilot smoke checks that finished tasks are never lost

### Added
- `deploy/smoke_autopilot.py` records the highest `tasks_done` seen and fails "finished tasks are never lost: tasks_done never went down" if it drops (the live 7b run bounced 7/64 to 9/64 for 17 cycles before #228 kept finished tasks on the board).

## 2026-11-10 - Autopilot: progress ledger, change of direction, chunking, small-model prompt budget

### Fixed
- Task counts bounced (7/64, 8/64) and finished work was redone: the board kept only the last 64 tasks, so old done tasks fell off and the planner never saw them. Now skipped, failed and no-change tasks are dropped first; finished tasks are never dropped (past 64 they are counted in `tasks_archived`, included in `tasks_done`/`tasks_total`). A task whose run changed no file is `noop`, not `done`. The planner and the run get an "already done, do not redo" list (last 20 titles).

### Added
- Automatic change of direction: when the same failures repeat (2 verifications), the mission cycles its strategy: very small tasks (one file, one failing test each), then a different approach, then diagnose first (write NOTES.md). Event `strategy`, mission field `strategy`. After a change, runs get a FOCUS line naming ONE failing test (chunking).
- Prompt budget by model size so a small model context does not fill up: models under 8B get 1500 bytes of failing output, 3 earlier attempts, an 8 KB run prompt and 30 listed files (larger: 3000, 6, 24 KB, 60).

## 2026-11-10 - NodeBridge image fix verified on the PC

### Changed
- Docs only: the NodeBridge image change (#192) was rebuilt without cache and scanned on the PC: no pip, 0 fixable HIGH/CRITICAL findings.

## 2026-11-10 - Real Ollama with NVIDIA and AMD GPU passthrough in the Docker stacks

### Added
- `deploy/compose.ollama.yml` replaces the test mock of `deploy/compose.yml` with the pinned real Ollama plus an `ollama-pull` job; `deploy/gpu/{nvidia,amd,p2p-nvidia,p2p-amd}.yml` give it the GPU in the root compose stack; `deploy/peer-node/compose.amd.yml` and `setup.sh --amd` add AMD (ROCm, Linux) to the production node. `setup.ps1 -Amd` explains that Windows cannot do it.
- Tutorial `docs/tutorials/gpu-ollama.md` and `docs/files/gpu-overrides.md`, with the warning that an Ollama running outside Docker can conflict (port, GPU memory, wrong models).

## 2026-11-10 - Autopilot notices runs that change no file

### Added
- PC run with qwen2.5-coder:7b: the escalations worked (3, to cycle 48) but the model never called write_file. After each agent run the mission compares the project version: a run that changed no file adds an `no_edit` event and a note to the attempts, and the next run's prompt starts with an instruction to read the failing code and call `write_file`. The system prompt also says a reply that only describes a change does nothing. Mission field `no_edit` (consecutive such runs).

## 2026-11-10 - Docs: a host-level Ollama can conflict with the Docker stacks

### Changed
- `docs/tutorials/docker-environments.md` troubleshooting: new section 12.1 on a host Ollama next to the Docker stack (port 11434 clash, node advertising whatever model is loaded on the host, shared GPU memory) and how to avoid it. Found during the real-model PC runs.

## 2026-11-10 - Autopilot fail-safe retry, size-based attempt budget, more tools

### Added
- When the same failures repeat for the whole attempt budget, an Autopilot mission now doubles its allowance (attempts, cycle cap, model calls, tool-call budget and time per run) instead of pausing, up to 3 times. Models up to 3B get 9 base attempts, up to 7B get 6, both with 3 doublings; larger or unknown models get 3 attempts and 1 doubling. `GATEWAY_AUTOPILOT_MODEL_SIZES` overrides sizes. Events `escalated`, mission fields `escalations` and `cycle_limit`, dossier field `escalations`.
- Agent runs started by Autopilot also offer `run_tests`, `run_command`, `git_status`, `git_diff`, `git_log` (exec tools wait for approval). Base run limits: 16 model calls, 24 tool calls.

### Changed
- `stalled` now means the budget of the last allowed escalation was used up (a large model: 6 attempts).

## 2026-11-10 - Toolkit smoke reads the approvals list correctly

### Fixed
- `deploy/smoke_toolkits.py` looked for `pending`/`approval` in `GET /v1/agents/runs/{id}/approvals`, but the route answers `{"object": "list", "data": [...]}`; so the real-model run never approved the waiting `task_add` (batch 4 run 5). It now reads `data`, checks "nothing on the board before the approval" once, says "WAITING" once, and prints the raw body once if an entry has no id.

## 2026-11-10 - /app/welcome fits a 390 px phone screen

### Fixed
- Getting started page: smaller side padding on phones, `min-w-0` and word-breaking on the step text column, the greeting and the admin steps, so long names or tokens cannot push it past the screen (reported 396 px at 390 px).

### Added
- Browser regression check "phone layout" in `tests/e2e/smoke.spec.ts` (390 px viewport): no page of the app is wider than the screen for an admin, and the welcome page is also checked for content poking out of the right edge, including with a 60-character unbroken display name. Note: the overflow did not reproduce in the simulated-engine suite before the fix, so this is a defensive fix plus a guard; the original 6 px report needs a recheck on the PC browser pass.

## 2026-11-10 - Agent runs log each model call; smoke prints evidence of a stuck run

### Added
- Gateway log lines per agent-run step: `agent runs: <run> step N: model call started (model, messages)`, a `still waiting for the model after Ns` line every 60 s, and `model call ended after Nms (<code>)`. Also `waiting for capacity (<code>)` and `gave up waiting` when a run waits for a slot or the rate limit. The lines hold ids, counts, model name and codes only. A hang is now visible in the gateway log (batch 4 re-run 3: a run stayed `running` with no log line).
- `deploy/smoke_toolkits.py` prints the run counters and tool outcomes when the run does not complete, and cancels it.

## 2026-11-10 - Toolkit smoke waits for the node's models

### Fixed
- `deploy/smoke_toolkits.py` polls `GET /v1/models` for `SMOKE_MODEL` for up to `SMOKE_MODEL_WAIT_S` (default 90 s) before failing: the node reports its models some seconds after the stack is up, and the batch 4 re-run failed the check at once.

## 2026-11-10 - Fixes from batched PC pass 4

### Fixed
- Access log: `ttft_ms` was missing for a stream when the time to the first token read 0 on Windows' coarse clock (`TestAccessLogInference` failed on the PC). The first-token time is now at least 1 ns, so the field is always logged for streams.
- `deploy/smoke_toolkits.py` checks that the gateway sees `SMOKE_MODEL` before the agent run and fails with that message (pass 4: the node served no model, so the run ended `no_capacity`).

### Checked
- govulncheck on the PC reported Go standard library findings fixed in go1.27.2/1.27.3. The images are pinned to `golang:1.27-alpine@sha256:fa3d5968...`, which Docker Hub shows as the digest of `golang:1.27.3-alpine` (2026-11-10), so images already build with the patched compiler; the findings come from the PC's host Go. Action for the PC: update the host Go to 1.27.3 or later and re-run govulncheck.

## 2026-11-10 - Admin allow-list and history file for the Python, Rust and TypeScript gateways; replica column

### Added
- `GATEWAY_ADMIN_ALLOW_CIDRS`, `GATEWAY_ADMIN_HISTORY_FILE`, `GATEWAY_ADMIN_HISTORY_DAYS` in Python, Rust and TypeScript, with the Go gateway's rules. Tests in all three.
- Go Activity tab: Replica column with Redis shared state.

## 2026-11-10 - Admin audit trail and usage history shared through Redis

### Added
- With `GATEWAY_REDIS_URL`, `GET /v1/admin/audit` and `GET /v1/admin/usage/history` cover every replica (`replica_only: false`, events carry `replica`). Bounded, expiring, with a local fallback. Test: `TestSharedAdminHistory`.

## 2026-11-10 - Audit trail and usage history in the Python, Rust and TypeScript gateways

### Added
- `GET /v1/admin/audit` and `GET /v1/admin/usage/history` with the Go gateway's JSON, and an Activity tab in the shared admin page. In memory only. Tests in all three.

## 2026-11-10 - Federation member events in the admin audit trail

### Added
- Hub events `member_joined`, `member_left`, `capacity_refused` appear in `GET /v1/admin/audit` (kind `federation`, `subject` = member id) and in the Activity tab.

## 2026-11-10 - Admin history and audit trail can persist across restarts

### Added
- `GATEWAY_ADMIN_HISTORY_FILE` (owner-only JSON, atomic writes) and `GATEWAY_ADMIN_HISTORY_DAYS` (audit retention, default 30). Test: `TestAdminHistoryPersists`.

## 2026-11-10 - Node discovery tests build under the module's Go 1.22 language level

### Fixed
- `discovery_test.go` called `t.Context()`, which needs Go 1.24, but the node module declares `go 1.22`; the PC pass 3 Windows run failed to compile the `internal/node` tests ("testing.(*B).Context requires go1.24 or later"). The tests now use `context.Background()`. No production code changed.

## 2026-11-10 - Admin Activity tab, audit trail, admin source allow-list, job list across replicas

### Added
- `GET /v1/admin/usage/history` and `GET /v1/admin/audit` with an Activity tab (hourly token chart, busiest keys, audit trail of admin changes and refused admin requests).
- `GATEWAY_ADMIN_ALLOW_CIDRS`: limit the admin API to listed client addresses.
- With Redis shared state, `GET /v1/admin/jobs` lists the newest jobs of every replica (`replica_only: false`).
- Tests: `TestAdminAuditAndUsageHistory`, `TestAuditRingsAreBounded`, `TestAdminSourceAllowList`, `TestSharedAdminJobList`.

## 2026-11-10 - Decentralized gateway: signed node attachment (NODE-SPEC section 3)

### Added
- `decentralized/gateway/src/node_attach.ts` (`DGW_NODE_ATTACH=on`, off by default): hello, auth, capabilities, heartbeat, events and command_result, with signed `run_inference` commands and a loopback proxy so attached nodes route like any other node. The advert names the node gateway id and key. Tests in `tests/node_attach.test.ts` (3, with a fake node); `scripts/interop-python-node.mjs` runs the real Python node against it with a stub Ollama (passed). The gateway package has 51 tests.

## 2026-11-10 - Shared admin page for the Python, Rust and TypeScript gateways

### Changed
- The three gateways serve one page (overview, cluster map, nodes and trust, API keys, model catalog) with a separate `/admin/app.css`, the Go gateway's strict page headers and the key in page memory only (it was `sessionStorage`). The old inline `<style>` was blocked by the old CSP.
- Tests: page headers and no-inline-code checks in all three; a Python test keeps the three asset copies equal.

## 2026-11-10 - Real-run smoke for the gateway toolkits

### Added
- `deploy/smoke_toolkits.py` and compose service `toolkits-e2e` (profile `toolkits`): drives a real gateway through the context-pool imports/tasks tools, the task board (roles, cleaning, bounds), `suggest_tools` and, with a model, an agent run whose task-board change waits for approval. Verified in the cloud against a locally built gateway: 18/18 checks (no model). Compose now passes `GATEWAY_CONTEXT_POOL` and `GATEWAY_ORCHESTRATION_TOOLS` to the gateway. See [commands/smoke-toolkits.md](commands/smoke-toolkits.md).

## 2026-11-10 - Python gateway: structured logs and request ids

### Added
- `GATEWAY_LOG_FORMAT` (`text` or `json`), `GATEWAY_ACCESS_LOG` (`true` default), an `X-Request-Id` header on every response and one access log line per request (not for successful `/health` and `/metrics`). The client's own `X-Request-Id` is logged as `client_request_id` only if it matches `[A-Za-z0-9._:-]{1,64}`. Tests: `tests/test_access_log.py`.

## 2026-11-10 - Admin GUI Data tab

### Added
- Data tab in the Go admin page: projects list with owner transfer, key data summary and purge (existing admin routes). Test: `TestAdminPageDataTab`.

## 2026-11-10 - `suggest_tools` in the orchestration toolkit (0.2.0)

### Added
- Read-only tool `suggest_tools`: ranks the tools available to the caller against a short task description (word match) so a model can pick the right toolkit. Leaves out switched-off toolkits and sandbox tools without the exec policy. See [features/toolkit-orchestration.md](features/toolkit-orchestration.md). Test: `TestOrchestrationSuggestTools`.

## 2026-11-10 - Secrets as files in the Python, TypeScript and Rust gateways

### Added
- `GATEWAY_ADMIN_KEY_FILE`, `GATEWAY_ENROLL_TOKEN_FILE`, `GATEWAY_SIGNING_KEY_FILE` and `GATEWAY_METRICS_TOKEN_FILE`, same rules as the Go gateway (one form only, regular non-empty file of at most 4 KiB, no content in errors). Tests: `tests/test_secret_files.py`, `tests/secret_files.test.ts`, `tests/secret_files.rs`.

## 2026-11-10 - Setup scripts use the release image list and pass the sandbox image digest

### Added
- `deploy/everything/setup.sh` and `setup.ps1`: when `RELEASE-IMAGES.env` is next to `docker-compose.yml` (a release archive), its `P2P_*_IMAGE` lines are copied into `deploy/.env` (only the exact form `P2P_<NAME>_IMAGE=<name>@sha256:<64 hex>`; a value already in `deploy/.env` is kept) and the ingress image is used for the certificate step, so nothing is built and no manual copy is needed.
- `deploy/peer-node/setup.sh` and `setup.ps1`: a `--sandbox-image` pinned by digest also writes `P2P_SANDBOX_IMAGE_DIGEST`.
- `scripts/test_setup_images.py` (4 tests, stub docker/python, 3 mutations caught).

### Known gaps
- `setup.ps1` was not run (no PowerShell in the cloud container); it is for the PC batch. The peer-node setup does not read `RELEASE-IMAGES.env` yet (its images are passed with `--image`).

## 2026-11-10 - Decentralized gateway: optional model-written advice on coordinator recommendations

### Added
- `decentralized/gateway/src/advice.ts` and `POST /v1/admin/recommendations/advice` (`DGW_ADVICE_MODEL`, off by default): a model on the gateway's own private nodes explains and ranks the open recommendations. Advice only: it cannot approve, dismiss or run anything. Tests in `tests/advice.test.ts` (3); the gateway package now has 48.
- All five nodes re-select the gateway while running in `discovery: auto` (Rust #185, C++ #188).

## 2026-11-10 - Check plan for setup.ps1 on the PC

### Added
- [testing/setup-ps1-pc-check-plan.md](testing/setup-ps1-pc-check-plan.md): ten steps with pass criteria for the Windows PC pass (refusals, single node, multi-OS `-Preset dev-all`, loopback-only runners, routing by `distro`), in PowerShell 5.1 and 7. Linked from [MASTER-TODO.md](MASTER-TODO.md) section 1 and the docs index. Documentation only; the plan has not been run.

## 2026-11-10 - Web app: phone layout for the app shell

### Changed
- `P2P-AI-Web/TypeScript/src/components/shell.tsx`: below the `md` breakpoint (768 px) the 240 px sidebar is hidden and a top bar with a Menu/Close button (`aria-expanded`, `aria-controls`) opens it full screen; choosing a page closes it. The desktop layout is unchanged and `nav[aria-label="Main"]` is kept for the tests. No new dependency, no data or security change.
- Browser check against a fake gateway at 390 px (menu closed, open, closed after navigation, no horizontal scroll) and 1280 px (sidebar as before): all passed. `tsc`, eslint and `next build` clean.

## 2026-11-10 - Web app: Results page with a download button for run outputs and exports (platform roadmap phase 3 follow-up)

### Added
- `P2P-AI-Web/TypeScript`: page `/app/results` (menu entry "Results") listing the signed-in user's gateway artifacts with a Download button, and the routes `GET /api/artifacts` and `GET /api/artifacts/{id}/download` (`src/lib/artifacts.ts`). The user's own per-user gateway key signs both calls; ids must be 32 lower-case hex digits; downloads leave with fixed headers (`application/octet-stream`, `attachment`, `nosniff`) and a cleaned file name; redirects are not followed; the list is reduced to known fields and 200 rows.
- Tests: `tests/unit/artifacts.test.ts` (12) and an access test in `tests/e2e/smoke.spec.ts`; eight mutations were each caught. A browser check against a fake gateway at 390 px and 1280 px width.
- `docs/features/web-results.md`.

### Changed
- `docs/features/artifacts-and-exports.md` and `sandbox-runner.md` no longer say the web app has no download button.

### Known gaps
- The page shows what the web app's key owns (not files of a different key). The app shell has no phone layout (the sidebar fills a 390 px screen) for every page. No check against a real gateway yet.

## 2026-11-10 - `release.py manifest`: write and sign the toolchain manifest (platform roadmap phase 2/4 follow-up)

### Added
- `scripts/release.py manifest --version V --prefix P [--key-dir] [--tlog] [--allow-dirty]` (after `publish`, before `sign`): runs `deploy/probe-platform.sh` inside each published sandbox image (no network, read-only root, no capabilities, small limits), keeps the OS family, distro, version and the toolchains, adds the published digest, writes `toolchain-manifest.json` (deterministic bytes) and signs it with cosign (`toolchain-manifest.sigstore.json`). It verifies its own signature with the public key alone.
- Every value of the probe's output is checked against the gateway's patterns; a strange value, a repeated toolchain or a repeated digest stops the step (nothing is dropped silently).
- Shared fixture `P2P-AI-Gateways/Go/internal/gateway/testdata/toolchain-manifest.release.json`: `scripts/test_release.py` checks it byte for byte against what `release.py` writes, and the Go gateway tests load it through the signed path.
- Tests: 8 in `scripts/test_release.py` (entry, hostile probe output, determinism, fixture, signing calls and mounts, refusals) and `TestReleaseManifestFixture`; seven mutations were each caught.
- Docs: `docs/commands/release.md`, `docs/features/release-process.md`, `docs/features/toolchain-manifests.md`.

### Not done
- A run with real Docker and a real cosign, and a gateway loading the output (batched PC pass).

## 2026-11-10 - Signed toolchain manifests: the level "manifest" (platform roadmap phase 2/4 follow-up, gateway side)

### Added
- Go gateway: `GATEWAY_TOOLCHAIN_MANIFEST_FILE`, `GATEWAY_TOOLCHAIN_MANIFEST_BUNDLE_FILE` and `GATEWAY_TOOLCHAIN_MANIFEST_KEY_FILE` (also in the admin wizard schema). The manifest lists, per official image digest, the OS, toolchains and tools it holds. It is read only after its cosign bundle verifies with the pinned release public key (ECDSA P-256, SHA-256); a manifest that does not verify, or a key without a manifest, stops start-up.
- A sandbox runner that passed its probe in full and reports an image digest the manifest lists, with claims that do not go beyond the entry, is raised from `probed` to `manifest`. `GET /v1/peers/capabilities` shows `sandbox.image_manifest` (`matched`, `mismatch` with reasons, `unlisted`, `no_digest`).
- `requirements.verification` (`self_reported`, `probed`, `manifest`): the lowest level a record must have (runs and chat; the node's own record is always `self_reported`).
- `deploy/probe-platform.sh` writes `image.digest` from `P2P_NODE_IMAGE_DIGEST` (exact `sha256:` + 64 hex only); the sandbox runner passes `P2P_SANDBOX_IMAGE_DIGEST` to it; the peer-node Compose sandbox service passes it through.
- `docs/features/toolchain-manifests.md`; config, command and SPEC pages updated.
- Tests (`toolchain_manifest_test.go`): good, tampered, wrong-key, foreign-bundle and P-384-signed manifests, key permissions, strict schema, the match matrix, requirement ranks, the whole flow with the probe (pending, passed, unlisted, mismatch, partial, no digest, no manifest) and fail-closed start-up. Ten mutations were each caught.

### Changed
- A run that asks for a minimum level waits for a pending probe like any other requirement.

### Not done
- `scripts/release.py manifest` (writes and signs the manifest), the digest from the setup scripts, and a check with a real cosign bundle on the PC (batched pass).

## 2026-11-10 - NodeBridge image: base package upgrade and pip removed

### Changed
- `deploy/Dockerfile.bridge` runs `apt-install-pinned.sh` (APT snapshot) and removes pip after the hash-locked install, like `deploy/Dockerfile.node.python`. Fixes the 7 fixable HIGH findings the 2026-11-10 image scan reported (zlib1g, and msgpack, urllib3 and setuptools inside pip's vendored copies).

## 2026-11-10 - Task board toolkit (`task-board` 0.1.0, ADR-019 T8)

### Added
- Gateway toolkit `task-board` (on with the context pool): `task_list` (read), `task_add`, `task_update` (write, editor role, approval per call in agent runs). Tasks live in `tasks.json` in the project's pool folder (200 tasks, 120-byte titles, 500-byte notes). Docs: [features/task-board.md](features/task-board.md). Tests: `TestTaskBoardRoute`, `TestTaskBoardInRuns`.

### Changed
- Gateway toolkits may now contain write tools (registry check allows it for `task-board` only); write tools of any kind keep the editor role and the approval path.

## 2026-11-10 - Multi-OS node setup: several node + runner pairs from one call

### Added
- `setup.sh --sandbox a,b,c` and `setup.ps1 -Sandbox a,b,c` (and the preset `dev-all`): one node + sandbox runner pair per operating system (Debian 12, UBI 9, Ubuntu 26.04) with one shared Ollama. Each pair is its own node (own identity volume, name `<name>-<os>`), so the gateway operator approves and routes each OS separately. The extra pairs come from the new `deploy/peer-node/compose.os.{debian12,ubi9,ubuntu2604}.yml` (Compose `extends` of `p2p-node` and `sandbox`, so every limit is the same).
- `setup.sh --no-build` / `setup.ps1 -NoBuild`: use the `p2p-ai/*` images already on the host (implied by `--image`).
- `scripts/peer-node-tls-test.sh --multi-os`: checks the six containers, loopback-only runners and three distinct attached nodes against the TLS gateway.
- Docs: [commands/peer-node-setup.md](commands/peer-node-setup.md) (multi-OS section), [configuration/peer-node-compose.md](configuration/peer-node-compose.md), [release-variants.md](release-variants.md), [commands/peer-node-tls-test.md](commands/peer-node-tls-test.md).

### Verification
- `setup.sh` option checks, `docker compose config` with all overrides, `compose-hardening-check.py` 140/0, `check-dockerfile-pins.py` 0 violations, shellcheck clean, and `peer-node-tls-test.sh --no-build --multi-os` ALL PASS with stand-in runner and mock images (cloud container). `setup.ps1` multi-OS was not run (no PowerShell there); the real dev-core images still need the PC Docker pass.

## 2026-11-10 - Admin GUI catch-up: Scheduler, Discovery and Tools tabs, release info

### Added
- Admin page tabs: Scheduler (node state and trust controls, placement explain, model catalog), Discovery (advertisement and directory status), Tools (tool-call counters). Overview shows node trust and state plus `gateway.build` (Go version, VCS revision) from `/v1/status`. Approving a node can set its trust level.
- Wizard groups: scheduler, trust, agents, experimental (display only).
- Tests: `TestAdminPageCatchUp`, `TestReadBuildInfo`.

### Changed
- `GET /v1/toolkits/stats` is covered by the deny-by-default admin guard.

## 2026-11-10 - Task markers in the context pool: context_tasks (context-pool 0.5.0, ADR-019 T7)

### Added
- New read-only tool `context_tasks`: lists TODO, FIXME, HACK and XXX markers found in comments of indexed files (path, line, text up to 120 bytes), optionally below a folder, at most 50 per file. This is the read-only task view chosen over a writable board (gateway tools stay read-only). Tests: `TestContextTasks`, `TestFindDefsImports`.

### Changed
- `context_outline` hides import and marker entries; `context_symbols` cleans names.

## 2026-11-10 - Run inputs from a project's files (platform roadmap phase 3 follow-up)

### Added
- `POST /v1/runs` (Go gateway): `inputs` entries may be `{project_id, path}` (optional `name`) next to `{name, file_id}`. The caller needs at least the viewer role in the project; a project the caller cannot read, an unknown project and an unknown path are the same 404. The record id comes from the project's current manifest and the size and SHA-256 from the stored record. The grant covers the project's records only (owner `project:<id>`), so the peer cannot read the caller's own uploads or any unlisted id. One run takes all inputs from the caller's own files or all from one project (a mix or two projects is 400). The answer adds `project_id` and `path` to each input.
- Tests: `TestParseRunRequestProjectInputs` (valid forms, 11 malformed entries, mixing, two projects, repeated names) and `TestRunsInputsFromProject` (owner and viewer run, signed ref, the node downloads the project file with the grant and gets 403 for the owner's own upload and any other id, a renamed input, outsider, unknown project and path and a project record id given as the caller's own file are 404, a refused request never reaches the node, a mixed request is 400).

### Changed
- `runInput` has `projectID` and `path`; `runRequest` has `inputOwner`, `inputProject` and `inputPaths`; the grant owner is `rr.inputOwner`.
- Docs: [features/sandbox-runner.md](features/sandbox-runner.md) ("Files of a project"), [MASTER-TODO.md](MASTER-TODO.md).

### Verification
- Cloud Linux container, 2026-11-10: `gofmt -l` clean, `go vet`, `go test -race ./internal/gateway` pass. Mutations: the grant owner set back to the caller's key and mixing allowed each fail the tests; the viewer-role check is defense in depth (the store already refuses non-members), so it has no separate test.

## 2026-11-10 - Import lookups in the context pool (context-pool 0.4.0, ADR-019 T6)

### Added
- New tool `context_imports` (read): the imports of one indexed file with line numbers. Who imports a module: `context_symbols` with `kind: "import"` and the module name. Imports are found by single-line patterns for Go (single and block form), Python, JS/TS (import, require), Rust (`use`), Java/Kotlin/Scala/C# and C/C++ (`#include`); they are kept apart from the 200-definition limit (at most 100 per file, `MaxImportsPerFile`).
- Tests: `TestFindDefsImports`, `TestContextImports`.

### Changed
- `context_outline` lists definitions only (imports are not shown there).
- Files already indexed show imports after they change or after a fresh index store; stored metadata of unchanged files is reused as it was.

## 2026-11-10 - Gateway secrets as files (`GATEWAY_<NAME>_FILE`)

### Added
- Go gateway: `GATEWAY_ADMIN_KEY_FILE`, `GATEWAY_ENROLL_TOKEN_FILE`, `GATEWAY_SIGNING_KEY_FILE`, `GATEWAY_METRICS_TOKEN_FILE` and `GATEWAY_REDIS_URL_FILE`, so Compose or Kubernetes secrets can replace environment values. Both forms set is an error; the file is a regular file, at most 4 KiB, not empty. Test: `TestSecretFilesSupplyAndReject`.

## 2026-11-10 - Per-run tool budget and read cache for agent runs (ADR-019 T5)

### Added
- Decentralized TypeScript gateway: context-pool compatible project routes (`GET .../context`, `POST .../context/build`, `chunk_id`, `snippet_line`, `max_results`, `path_prefix`, plus `POST .../context/chunk`).
- Go node `discovery: auto` re-selects the gateway while running (every 15 min, hysteresis 20 ms and 25 %), stopping cleanly before it switches (`ReselectAuto`). Python, TypeScript and Rust nodes: same (`reselect_auto`, `reselectAuto`).
- `max_tool_calls` (1 to 64) on agent runs and in the chat `p2p` object: a soft budget of calls that reach a tool. Past it, a call gets the tool error `tool_budget_exhausted` and never reaches a node, so the model can answer with what it has (the hard cap `tool_call_limit` is unchanged). The run shows `max_tool_calls`.
- A per-run read cache: an identical call (same tool, same arguments) of a read-only host or gateway tool is answered from the run's memory, with `cached: true` on its events, and does not count against the budget. Any write, exec or sandbox call empties the cache first. Errors are never cached.
- Test: `TestAgentRunCacheAndBudget`.

### Changed
- `TestAgentRunLimits` uses distinct arguments per call, since repeated identical reads are now cached.

## 2026-11-10 - Sandbox tools in agent runs with a per-call approval; structured test results (ADR-019 T4)

### Added
- Agent runs may name `run_command`, `run_tests`, `git_status`, `git_diff`, `git_log`. Start needs `GATEWAY_EXEC` for the key (403 `exec_not_allowed`) and the editor role; calls that run caller-chosen code wait for the run owner's approval like writes (approval shows `access: "exec"`); the fixed read-only git tools run at once. Re-checked at every call and after approval. MCP sessions still cannot call sandbox tools. `/v1/toolkits` reports `agent_runs` true for them only while `GATEWAY_EXEC` is on ([features/agent-runs.md](features/agent-runs.md#sandbox-tools-in-runs-t4-policy)).
- `run_tests` returns `structured.tests` (counts and failures) parsed from pytest, unittest, go, cargo and npm (jest, node:test) output; `parsed: false` when the summary is not recognized (`test_results.go`).
- Tests: `TestAgentRunSandboxToolsPolicy`, `TestAgentRunSandboxToolsNeedExecAndStayOutOfMCP`, `TestParseTestOutput`.

### Changed
- `TestDiscoveryPublishesAndHandlesHostileDirectories` looked for a bare `n1` in the signed advertisement, which a base64 signature contains in about 1 run in 60; it now looks for the quoted name.
- Agent-run tool calls now carry the run's key (`toolCall.key`), which the sandbox runner needs to check `GATEWAY_EXEC`. The planned `test-runner` manifest is dropped: its job is done inside `run_tests`.

## 2026-11-10 - Autopilot retries learn from earlier attempts

### Changed
- After the first real-model run (qwen2.5:14b: plumbing worked, the model did not fix the bug before `stalled`): Autopilot now keeps what each agent run reported, shows it to the planner and the next run, re-plans after a run that changed nothing, and calls a mission stalled after 3 such attempts instead of 2.

## 2026-11-10 - Real-run script waits for the node and refuses the mock model

### Fixed
- `deploy/smoke_autopilot.py`: waits until the node serves the model, checks the model is not the test-only mock (`SMOKE_REQUIRE_REAL`), and retries the project copy until the gateway accepts it (the first PC run failed with copy state `none` and ran against the mock).

## 2026-11-10 - Download Auto Improve proposals as Markdown

### Added
- Experimental page: a button downloads the proposals (only the accepted ones when any exist) as a Markdown file built in the browser (`src/lib/proposals-md.ts`); model text is escaped and sources are inline code, never links.

## 2026-11-10 - Prometheus metrics for missions

### Added
- `/metrics` (Go gateway): missions by kind and state, cycles, tokens, tool calls, proposals by state and the kill-switch flag, plus a `missions` route class. Fixed label sets only, no ids. See [features/gateway-metrics.md](features/gateway-metrics.md).

## 2026-11-10 - Accepted Auto Improve ideas steer Autopilot

### Changed
- Autopilot's planning prompt includes the titles of up to 10 proposals the project's owner or an editor accepted in Auto Improve (cleaned text, marked as data).

## 2026-11-10 - Autopilot scores test runs

### Changed
- Autopilot reads the parsed test result of `run_tests` (counts and failing test names): the planner sees which tests fail, partial progress no longer counts toward `stalled`, the mission view has `tests_failed` and the web page shows test counts per check.

## 2026-11-10 - Real end-to-end run for Autopilot and Auto Improve

### Added
- `deploy/smoke_autopilot.py` and the compose profile `autopilot` (service `autopilot-e2e`): a scripted run with a real node, model and approval flow. The compose gateway passes `GATEWAY_AGENT_RUNS`, `GATEWAY_AUTO_IMPROVE`, `GATEWAY_AUTOPILOT` (all default off) and the node's Ollama URL can be overridden (`P2P_NODE_OLLAMA_URL`). See [commands/smoke-autopilot.md](commands/smoke-autopilot.md).

## 2026-11-10 - Autopilot dashboard in the web app (slice X4b)

### Added
- Experimental page: Autopilot toggle, acceptance-check editor and start form, progress counters, task board, check results, approval of waiting changes (Approve/Reject bound to the arguments' SHA-256) and the completion dossier. Proxy routes `missions/{id}/dossier` and `runs/{id}/approvals`. The decentralized Experimental tab states that Autopilot is not offered there.

## 2026-11-10 - Autopilot missions in the Go gateway (slice X4)

### Added
- `GATEWAY_AUTOPILOT` (default off; needs agent runs, workspace tools and `GATEWAY_EXEC`): missions of kind `autopilot` with owner-written acceptance checks run in the sandbox, a model-planned task board, agent runs whose writes wait for approval, stall detection and a completion dossier (`GET /v1/missions/{id}/dossier`). See [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md) section 3b.

### Changed
- `PUT /v1/projects/{id}/experimental` merges the change into the stored flags instead of replacing them.
- Stopping, pausing or killing a mission cancels its agent run.

## 2026-11-10 - Auto Improve in the decentralized gateway and web app (slice X6)

### Added
- `decentralized/gateway`: `DGW_AUTO_IMPROVE` and `DGW_MISSION_*`, the same missions API as the Go gateway (toggles, missions, status log, stats, proposals, kill switch), 10 tests. `decentralized/web`: **Experimental** tab, 4 tests. See [features/decentralized-gateway.md](features/decentralized-gateway.md).

## 2026-11-10 - Experimental page in the web app (slice X5)

### Added
- `P2P-AI-Web/TypeScript`: page `/app/experimental` and the allow-listed proxy `/api/experimental/*` for Auto Improve toggles, missions, status log, stats and proposals (needs a gateway with `GATEWAY_AUTO_IMPROVE` and per-user gateway keys). See [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md) section 3a.

## 2026-11-10 - Experimental Auto Improve missions (slice X3, ADR-022)

### Added
- Go gateway: `GATEWAY_AUTO_IMPROVE` (off by default) and `GATEWAY_MISSION_*` caps; `/v1/experimental`, per-project owner toggle, `/v1/missions` (start, list, events, pause, resume, stop, stats), proposals with accept/dismiss/snooze, admin kill switch. Auto Improve only writes proposals; it has no tools. See [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md) section 3a.

## 2026-11-10 - Toolkit orchestration: environments, symbol lookup, tool statistics, OS tags (experimental)

### Added
- Gateway toolkit `orchestration` 0.1.0 with the read tool `environments`: the OS environments, images, languages and toolkits the network offers to the run, without node names; the run's system note points models to it ([features/toolkit-orchestration.md](features/toolkit-orchestration.md)).
- `context_symbols` (context-pool 0.3.0): find definitions by name across the project.
- `GET /v1/toolkits/stats` (admin): per-tool calls, errors, refusals, approvals and timings, plus the last 100 calls; one source for dashboards.
- Registry key `os` (optional) and planned manifests `os-linux`, `os-windows`, `test-runner` ([files/mcp-toolkits.md](files/mcp-toolkits.md)).
- Tests: `TestContextSymbolsAndToolStats`, `TestOrchestrationEnvironments`, `TestSymbolsRankingAndFilters`; the registry test validates `os`.

## 2026-11-10 - Design: experimental Autopilot and Auto Improve (ADR-022)

### Added
- `decentralized/gateway/scripts/interop-go-hub.mjs`: end-to-end check of the TypeScript federation member against the real Go federation hub.
- [features/autopilot-and-auto-improve.md](features/autopilot-and-auto-improve.md) and ADR-022: missions with owner-written acceptance checks, proposals-only Auto Improve, tool orchestrator and ledger, caps, toggles and dashboards for both web apps. Docs only; nothing is built.

## 2026-11-10 - npm 11.21.2 in the dev-core sandbox images

### Changed
- `deploy/Dockerfile.sandbox.dev-core-{debian12,ubi9,ubuntu2604}`: npm is kept (Pheonix: do not drop it), but the npm bundled with node 22 is replaced by npm 11.21.2 (hash-checked tarball), because the release scan found 10 fixable HIGH findings in the bundled packages. Node itself is unchanged.

## 2026-11-10 - Fix Windows build of the Go node tests

### Fixed
- `P2P-AI-Nodes/Go/internal/node`: `TestPublicNetworkOriginRefusedUnlessOptedIn` used the fake sandbox runner, which only exists in a `!windows` test file, so `go test` on Windows failed to compile (found in the second batched PC pass). The test moved next to the runner helpers. Checked with `GOOS=windows go vet ./internal/node/`.

## 2026-11-09 - Operator network gate and coordinator recommendations (phases 4c-2, 6a)

### Added
- Decentralized gateway: admin second factor (`DGW_ADMIN_TOTP_FILE`, `POST /v1/admin/totp/login`, `totp_setup` command) on every `/v1/admin/` route; web Admin page asks for the code.
- TypeScript main gateway: federation member (`DGW_FEDERATION*`, `GET /v1/admin/federation`, `POST /v1/admin/federation/leave`), same protocol as the Go member. Base gateway package exports `p2p-gateway/options`.
- `DGW_ADMIN_ALLOW`: operator routes of the main gateway reachable from loopback (default) or listed addresses only, in addition to the admin key.
- `GET /v1/admin/recommendations`, `POST .../{id}/approve|dismiss` and an Admin tab section: deterministic, explainable advice with steps; approval records a decision and changes nothing. See [features/decentralized-gateway.md](features/decentralized-gateway.md).

## 2026-11-09 - Web app and static serving (phase 5)

### Added
- `decentralized/web`: React 19 mobile-first app (sign-in, streamed chat with optional project, projects with files/memory/search, admin overview), 14 unit tests and a phone-width browser check script. See [features/decentralized-web.md](features/decentralized-web.md).
- `DGW_WEB_DIR` in the main gateway: serves the built app from memory with a strict CSP and security headers.

## 2026-11-09 - Admin overview across own nodes and discovered gateways (phase 4c-1)

### Added
- `GET /v1/admin/overview`, `POST /v1/admin/overview/refresh` and `DGW_PEER_DIRECTORIES` in the TypeScript main gateway: own nodes plus verified, probed peers from directories. See [features/decentralized-gateway.md](features/decentralized-gateway.md).

## 2026-11-09 - Chat with a project in the TypeScript main gateway

### Added
- `project` field on `POST /v1/chat/completions` (when `DGW_PROJECTS_DIR` is set): project instructions and memory excerpts are added as one system message. See [features/decentralized-gateway.md](features/decentralized-gateway.md).

## 2026-11-09 - Projects, files and persistent memory in the TypeScript main gateway (phase 4b)

### Added
- `DGW_PROJECTS_DIR` turns on `/v1/projects`: projects with owner/editor/viewer roles, file blobs by SHA-256, persistent memory notes and lexical context search, erased with the project or the owner's key. See [features/decentralized-gateway.md](features/decentralized-gateway.md).

## 2026-11-09 - Decentralized main gateway skeleton (phase 4a)

### Added
- `decentralized/gateway`: the TypeScript gateway plus discovery advertising, signed `/v1/probe` and `/v1/admin/decentralized` (`DGW_DISCOVERY_*`, off by default). See [features/decentralized-gateway.md](features/decentralized-gateway.md).
- `run.py --gateway dts` runs the conformance suite against it (129 passed); not in the default set.

### Changed
- The base TypeScript gateway and the protocol library now emit type declarations and an `exports` map so the new package can import them.

## 2026-11-09 - Gateway picks the open hub from discovery (phase 3d)

### Added
- `GATEWAY_PUBLIC_OFFER`, `_DIRECTORIES`, `_DENYLIST`, `_PROBES`, `_TOP`: the offering member finds an open hub from verified adverts, measures latency itself, joins one of the fastest at random and picks again after repeated failures. See [features/public-offer-auto.md](features/public-offer-auto.md).

## 2026-11-09 - Discovery suggest mode in the C++ node

### Added
- The same `discovery*` keys and `--discover` in the C++ node (`src/discovery.cpp`); discovery suggest mode is now in all five nodes. See [features/node-discovery.md](features/node-discovery.md).

## 2026-11-09 - Discovery suggest mode in the Rust node

### Added
- The same `discovery*` keys and `--discover` in the Rust node (`src/discovery.rs`). See [features/node-discovery.md](features/node-discovery.md).

## 2026-11-09 - Discovery suggest mode in the TypeScript node

### Added
- The same `discovery*` keys and `--discover` in the TypeScript node (`src/discovery.ts`, with a copy of the protocol library in `src/protocol`). See [features/node-discovery.md](features/node-discovery.md).

## 2026-11-09 - Discovery suggest mode in the Python node

### Added
- `discovery` (suggest), `discovery_directories`, `discovery_denylist`, `discovery_allow_regions`, `discovery_require_terms`, `discovery_probes` and `python -m p2pnode --discover` in the Python node, the same behaviour as the Go node (strict parsing, SSRF checks after DNS resolution, node-timed probes, shared protocol vectors). See [features/node-discovery.md](features/node-discovery.md).

## 2026-11-09 - serve_public_network in capabilities (Python, TypeScript, Rust, C++ nodes)

### Added
- The four other nodes now send `serve_public_network` in their `capabilities` message like the Go node, so the gateway can route public-network work to them once they opt in ([features/public-offer.md](features/public-offer.md)).

## 2026-11-09 - Phase 3c-2: offering member joins an open hub

### Added
- `GATEWAY_FEDERATION_OPEN`: the federation member joins an open hub without a token; its work runs only on nodes that opted in (`serve_public_network` in capabilities, Go node) and carries `origin: public_network`. See [features/public-offer.md](features/public-offer.md).

## 2026-11-09 - Phase 3c-1: advertisements carry the open hub

### Added
- Advertisement fields `hub_url` and `hub_public_key` (both "" or both set); `offers_public` is true when the gateway runs an open federation hub (`GATEWAY_DISCOVERY_HUB_URL`). Protocol library, shared vectors, Go gateway and Go node updated. See [features/public-consume.md](features/public-consume.md).

## 2026-11-09 - Phase 3b: open joining on the federation hub (public consume side)

### Added
- `GATEWAY_FEDERATION_HUB_OPEN` and `GATEWAY_FEDERATION_HUB_OPEN_MAX` (default 20): member gateways may join the hub without a token, auto-approved at public trust only, capped. See [features/public-consume.md](features/public-consume.md).

## 2026-11-09 - Phase 3a: open enrollment (Go gateway)

### Added
- `GATEWAY_NODE_OPEN_ENROLLMENT` and `GATEWAY_NODE_OPEN_MAX` (default 20): nodes may attach without the enrollment token, at public trust only, capped; `GATEWAY_DISCOVERY_ENROLLMENT=open` is now accepted and must match. See [features/open-enrollment.md](features/open-enrollment.md).

## 2026-11-09 - Discovery phase 2a/2b: node identity in advertisements, selection rule

### Added
- Advertisements carry `node_gateway_id` and `node_public_key` (what a node pins to attach); the Go gateway needs its node port on to advertise; the Go node lists both and has the hysteresis rule `selectGateway` (20 ms and 25 % gain to switch). Shared vectors regenerated. `auto` stays a config error until phase 3 gives a credential path. See [features/node-discovery.md](features/node-discovery.md).

## 2026-11-09 - serve_public_network in the C++ node

### Added
- `serve_public_network` (default false, strict boolean) in the C++ node, the same gate as the other four nodes ([features/node-discovery.md](features/node-discovery.md)). 70 tests pass (2 new integration tests, 1 new config test).

## 2026-11-09 - serve_public_network in the Python, TypeScript and Rust nodes

### Added
- `serve_public_network` (default false, strict boolean) in the Python, TypeScript and Rust nodes: commands with `origin: public_network` are refused with `origin_denied` before any handler, with an error event for inference; health checks and cancels stay allowed. Same behaviour as the Go node ([features/node-discovery.md](features/node-discovery.md)). C++ follows.

## 2026-11-09 - Go node discovery (suggest) and serve_public_network (phase 1d)

### Added
- Go node: `discovery: suggest` with `p2pnode --discover` (verified advertisements, node-measured latency, filters, ranked list) and `serve_public_network` (default false; refuses `origin: public_network` commands). NODE-SPEC 3.5 and 10. See [features/node-discovery.md](features/node-discovery.md). The other four nodes follow.

## 2026-11-09 - Go gateway discovery advertising (phase 1c)

### Added
- `GATEWAY_DISCOVERY_*` settings, a signed advertisement published to directories, `GET /v1/probe` and `GET /v1/admin/discovery` in the Go gateway; wizard group `discovery`. Off by default. A test checks the bytes against the TypeScript library's shared vectors. See [features/discovery-advertise.md](features/discovery-advertise.md).

## 2026-11-09 - Discovery directory service (phase 1b)

### Added
- `decentralized/directory`: HTTP service storing verified signed advertisements (`POST` and `GET /v1/adverts`), replay rule, record cap, rate limit; 5 tests. See [features/decentralized-directory.md](features/decentralized-directory.md). Off unless started; nothing calls it yet.

## 2026-11-09 - Decentralized protocol library (phase 1a)

### Added
- `decentralized/protocol`: signed gateway advertisement, signed latency probe, canonical JSON, endpoint validation, replace rule and shared vectors; 7 tests. See [features/decentralized-protocol.md](features/decentralized-protocol.md). Not used by any gateway or node yet.

## 2026-11-09 - Decentralized discovery and public frontend design

### Added
- [features/decentralized-network-design.md](features/decentralized-network-design.md) and ADR-021: opt-in discovery over signed advertisements, node-measured latency, public network access (offer and consume, node `serve_public_network` opt-out), the `decentralized/` project and a phased plan. Design only, all off by default.
- `decentralized/README.md` placeholder.

## 2026-11-09 - Tutorials: contributor setup, per-language dev, Docker layouts, signed release

### Added
- [tutorials/](tutorials/README.md): [contributor-setup.md](tutorials/contributor-setup.md) (toolchains per OS, network needs, first build, daily workflow), [language-dev-guide.md](tutorials/language-dev-guide.md) (install, build, test, run, lint and scan for every gateway, node, the C++ runtime and the web app, plus a native gateway-and-node run), [docker-environments.md](tutorials/docker-environments.md) (all nine Docker layouts and every test command) and [run-signed-release.md](tutorials/run-signed-release.md) (verify and run the signed products and executables as an end user).
- Pointers from `docs/README.md`, `BUILD.md`, `CONTRIBUTING.md` and `docs/tutorials-quickstart.md`.

### Notes
- Documentation only; no code or security change, so no SECURITY-LOG entry. The release guide says plainly that no signed release has been published yet.

## 2026-11-09 - Peer node setup presets

### Added
- `setup.sh --preset` and `setup.ps1 -Preset`: `minimal`, `dev`, `dev-debian12`, `dev-ubi9`, `dev-ubuntu2604`, `gpu` bundles of existing options. See [commands/peer-node-setup.md](commands/peer-node-setup.md).

## 2026-11-09 - Gateway presets and language gateway images

### Added
- `deploy/gateway/presets/*.env` (minimal, exec, workspace, context-pool, agents, all-dev) and [features/gateway-presets.md](features/gateway-presets.md).
- Release images `gateway-python`, `gateway-rust`, `gateway-typescript` in `release.py`.
- `deploy/gateway/compose.yml`: optional profile `web` (web app plus `web-tls`, HTTPS on port 3000 with the gateway certificate); `GATEWAY_PUBLIC_HOST` alias so the web app verifies the gateway certificate. The ingress accepts `INGRESS_GATEWAY_UPSTREAM=off` to serve only the web app.

## 2026-11-09 - Everything bundle with local HTTPS

### Added
- `release.py products` writes a third archive, `everything`: the root stack, `deploy/everything/` (setup scripts, HTTPS overlay) and signed image references. See [features/everything-bundle.md](features/everything-bundle.md).
- `ingress gencert` (deploy/ingress/gencert.go) creates a local CA and server certificate; the ingress serves HTTPS when `INGRESS_TLS_CERT` and `INGRESS_TLS_KEY` are set.

## 2026-11-09 - Windows test fixes (test-only)

### Fixed
- `TestStorePermissionsAndRemove`, `TestFederationHubMembersFile` and `TestFederationStartupChecks` skip their Unix file-mode checks on Windows (no mode bits there; an owner-only ACL protects the files). `TestSandboxGitArgvWithRealGit` writes the planted program path to `.git/config` with forward slashes, because git read a Windows backslash path as an escape ("bad config line"). Linux behaviour and the product code are unchanged.

## 2026-11-09 - dev-core sandbox image on Ubuntu 26.04

### Added
- `deploy/Dockerfile.sandbox.dev-core-ubuntu2604` (toolkit `dev-core-ubuntu2604`): the dev-core sandbox on Ubuntu 26.04 (git, build-essential, Ubuntu's Python with hash-locked pytest and pip purged, Node.js 22). Selectable with `SANDBOX_TOOLKIT`, `setup.sh --sandbox`, `setup.ps1 -Sandbox`; a release image (`sandbox-dev-core-ubuntu2604`); listed in the `exec-sandbox` and `git` toolkit manifests. See [features/dev-images.md](features/dev-images.md).

## 2026-11-09 - Docker pass for PR #102 recorded

### Changed
- [files/image-vulnerability-review.md](files/image-vulnerability-review.md): rescan of main `43973cb`, 0 fixable HIGH/CRITICAL in the 15 release and node images; PR #102's deferred Docker pass passed.

## 2026-11-09 - Release variants plan

### Added
- [release-variants.md](release-variants.md): the variants (language, sandbox OS single or multi, web) and opt-in presets of the peer node and peer gateway products, their build status and the order of work.

## 2026-11-09 - Release executables (`release.py binaries`)

### Added
- `scripts/release.py binaries`: cross-compiles the Go gateway, federation hub, node and sandbox runner into static executables for linux, windows and darwin (amd64 and arm64), one archive per target in `dist/<version>/binaries/`, so end users can run P2P-AI without Docker. Built from the release commit in the digest-pinned golang image (`TOOL_IMAGES["golang"]`, the same digest as the Go Dockerfiles); the archives are reproducible and are covered by the signed `SHA256SUMS`. See [commands/release.md](commands/release.md).

### Verification
- `python3 -I scripts/test_release.py` (new `Binaries` tests). Built linux/amd64 and windows/arm64 twice in the golang container: identical SHA-256; `p2pnode --version` runs.

## 2026-11-09 - Release signing public key

### Added
- `docs/files/release-signing-key.pub`: the maintainer's cosign public key (ECDSA P-256), for `release.py verify --public-key`. SHA-256 `b07992b19da05e9733ff8832ebb83045aa9c44d7cafd443aa1150fe0b0e1b001`.

## 2026-11-09 - Long randomized runs of the toolkit's document parser fuzz tests

### Added
- `fs-workspace` `test/fuzz.test.mjs`: `FUZZ_SCALE` (multiplies every iteration count) and `FUZZ_SEED` (shifts every seed) for long manual runs, for example `FUZZ_SCALE=200 FUZZ_SEED=7 node --test test/fuzz.test.mjs`. The defaults are unchanged. See [features/fuzz-testing.md](features/fuzz-testing.md).

### Verification
- Four runs (seeds 1 to 4, scales 100 to 300, about 2.5 million damaged docx, xlsx, pptx, ods, odt, HTML and PDF inputs in all): every failure is a documented code, no hang over 1 s, no control characters in output, no crash. Nothing found, nothing to fix.

## 2026-11-09 - Context pool: embeddings and hybrid search (slice 4)

### Added
- `POST …/context/build` accepts `embeddings` and `embed_model` (or `GATEWAY_CONTEXT_POOL_EMBED_MODEL`): chunks are embedded on HTTP nodes and kept as quantized vectors (`vectors.json`). Search fuses BM25 and cosine with reciprocal rank fusion (`retrieval: hybrid`) and falls back to lexical whenever dense search does not apply. `GET …/context` shows `embeddings` ([features/context-pool.md](features/context-pool.md), [files/context-pool-files.md](files/context-pool-files.md)).
- `contextpool/vectors.go`, `context_pool_embed.go`; `embedNodes` extracted from the embeddings route (no behaviour change there). Tests: `TestContextPoolEmbeddings`, `TestVecRoundTripAndValidation`, `TestVectorStoreAndHybridSearch`.

## 2026-11-09 - Inline tool use in chat completions (ADR-019 slice T3)

### Added
- `/v1/chat/completions` and `/api/chat` accept `p2p: {project_id, tools, max_steps, context}` and answer after a bounded read-only agent run ([features/agent-runs.md](features/agent-runs.md)). `chat_tools.go`; `startRunFromBody` is now shared with `POST /v1/agents/runs` (no behaviour change there).
- `TestChatInlineTools`.

## 2026-11-09 - PDF text extraction in the fs-workspace toolkit (1.2.0)

### Added
- Go node, `fs-workspace` toolkit 1.2.0 (`pdf.mjs`): `extract_text` and `search_text` (with `include_documents`) read the text of simple PDFs: unencrypted, Flate-compressed or plain page content streams, usual byte encodings. Fixed limits (20000 streams, 4 MiB per stream and 32 MiB in all inflated), single-pass scanning, nothing in the file runs or is fetched. A PDF with no readable text (scanned, CID fonts, object streams) and encrypted PDFs fail with a fixed code. See [features/text-extraction-and-search.md](features/text-extraction-and-search.md).
- Tests: PDF extraction, fail-closed cases (no text, encrypted, other filters, bombs, damage), and a mutation test of damaged PDFs (3500 inputs, fixed seed).

### Changed
- Toolkit version 1.1.0 to 1.2.0 in the node (`toolkits.go`, new pinned manifest digest `0e1ca3fd…`), the gateway table (`tool_registry.go`, the `extract_text` description) and `deploy/toolkits/fs-workspace.json`.

### Verification
- Toolkit `node --test test/*.test.mjs` 46 pass; Go node and gateway `go vet` and `go test` pass. Cloud only; no Windows-specific code.

## 2026-11-09 - Context pool: run option `context: {"pool": "auto"}` (slice 3)

### Added
- Agent run request field `context: {"pool": "auto"}`: before step 1 the gateway searches the project's context pool with the last user message and adds the hits as a `context_search` tool call and its untrusted result. New event `context.injected` (hit count only). Pool off gives 503, other values 400; no index or no hit adds nothing ([features/context-pool.md](features/context-pool.md), [features/agent-runs.md](features/agent-runs.md)).
- `TestContextPoolAutoRunOption`, `TestContextPoolAutoRefusedWhenOff`.

## 2026-11-09 - Federation: end-to-end tests for quota exhaustion and hub key rotation (platform roadmap phase 7)

### Added
- `federation_ops_test.go`, with a real hub and a real member gateway over TLS (the harness of `TestFederationHubEndToEnd`): `TestFederationHubQuotaExhaustion` (a member capped at one request: the request runs, the next heartbeat shows quota 0 and no routing entries, the next request is `503` and never reaches the member's node, the member's own status agrees) and `TestFederationHubKeyRotation` (the documented order: old key, both keys pinned with the old and then the new key signing, the new key alone, and a member left on the old key alone, which rejects the command, counts it as `rejected` and runs nothing).
- `realMemberWith` in `federation_hub_test.go`: the real-member helper takes a change to the member's configuration.

### Changed
- Docs: [features/federation-member.md](features/federation-member.md) (rotation order and test), [features/federation-hub.md](features/federation-hub.md) (quota test), [MASTER-TODO.md](MASTER-TODO.md): these two cases are covered by Go end-to-end tests and not by extra Compose phases.

### Verification
- Cloud Linux container, 2026-11-09: `gofmt -l` clean, `go vet`, `go test -race ./internal/gateway -run TestFederation` pass. Three mutations (a cap of 1,500,000 instead of 15, the stale member pinned to the new key, only the old key pinned while both should be) each fail the tests.

## 2026-11-09 - Admin GUI: Federation tab for hubs and members (platform roadmap phase 7, slice 7d)

### Added
- Go gateway admin page (`/admin`): a Federation tab. On a hub it shows the hub id, public key and member listener, member counts, every member (status, approved level, routing entries, connection, in-flight, free slots, remaining quota, request counters, software, last seen) with Approve/Update (level and label) and Revoke, and the enrollment tokens with Issue (shown once) and Revoke. On a member it shows the link state, hub, member id and public key, last error and heartbeat, counters, limits and usage, with "Leave the hub". With federation off it says so. It uses only the existing admin routes of 7a and 7b and polls every 5 s ([features/gateway-admin-gui.md](features/gateway-admin-gui.md)).
- `TestAdminPageFederationTab`: the tab and panel are in the page, the script names exactly the documented federation routes, and both status routes answer 404 with federation off.

### Changed
- `admin.js`: `api` is split into `call` (fetch) and `api`/`apiOptional` (a 404 means the feature is off), with no change for the other tabs.
- `admin.js`, found by the browser check below and shared by every tab: the confirmation of an action (approved, revoked, rebalanced, left) stayed on the status line for under a second because the refresh that follows replaced it with "connected"; it is now held for 5 seconds (`flash`). A refresh asked for while another load was running was dropped, so a table could stay stale up to 5 seconds after an action; it now runs once more after the load in flight.
- Docs: [features/gateway-admin-gui.md](features/gateway-admin-gui.md) (tab table, usage, troubleshooting), [features/federation-design.md](features/federation-design.md) (7d status), [features/federation-hub.md](features/federation-hub.md), [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md).

### Verification
- Cloud Linux container, 2026-11-09: `gofmt -l` clean, `go vet`, the admin GUI tests and `TestFederationHubEndToEnd` pass; `admin.js` parses (`node -e "new Function(...)"`). `TestAdminPageHeaders` still finds no inline code and none of the forbidden DOM sinks.
- Browser check, 2026-11-09 (Chromium through Playwright, a local-only script, not in the repository): a freshly built `federation-hub` and a member `gateway` on loopback with the repository's test TLS fixture; the hub page connects, shows the hub, issues a token (shown once, never in the table), lists the pending member, approves it as trusted with a label, revokes it and a spare token; the member page shows the link as connected and Leave ends it. 19 of 19 checks pass, with no console or page errors. A first run failed 2 checks (the status-line and stale-table behaviour above, and a too loose pattern in the script itself); both are fixed. Screenshots: `platform-stack/7d-gui/` in the project files.

## 2026-11-09 - Federation Compose test: a hub and two member gateways (platform roadmap phase 7, slice 7c)

### Added
- `deploy/compose.federation.yml`: a test-only overlay on `deploy/compose.yml` with a federation hub (`federation-hub` command, HTTPS only, no nodes of its own), member A (`compose.yml`'s gateway and node, nodes trusted) and member B (`gateway-b`, `node-b`, `mock-ollama-b`, nodes public), the one-shot services `fed-init` and `fed-setup`, and `smoke-fed` ([configuration/compose-federation.md](configuration/compose-federation.md)).
- `deploy/fed_init.py`: the run's throw-away CA (P-256, key kept in memory only, path length 0) and the hub's certificate for the one name `hub` (serverAuth, two days), written owner-only with `O_EXCL`.
- `deploy/smoke_federation.py`: phases `setup` (verified HTTPS only, admin routes need the key, token issue and owner-only token files, prints the hub key), `pending` (connected members get no work until approved), `routed` (one `trusted` entry for A, one `public` entry for B although approved trusted; model A at level trusted from A, also streamed; model B from B; model B at level trusted 503; tools never leave the hub; per-member counters), `revoke` and `restart` (approvals and the revocation survive a hub restart).
- `scripts/p2p.py docker-federation` (`--node-lang`, `--no-build`, `--keep`, `--report`, `--logs`): per-run project and eight secrets in an owner-only env file; reads the hub's public key from `fed-setup` only as exactly 64 hex ([commands/p2p-docker-federation.md](commands/p2p-docker-federation.md)). `scripts/test_p2p_runner.py` `DockerFederationTests`.
- `deploy/Dockerfile.gateway` also builds and ships the `federation-hub` binary; `deploy/Dockerfile.node` ships the two new test scripts.

### Changed
- `scripts/compose-hardening-check.py --placeholders` knows the federation secrets, so the static check renders the overlay.
- Hub messages and docs name the TLS settings `GATEWAY_TLS_CERT` and `GATEWAY_TLS_KEY` (the `GATEWAY_` prefix was missing in the 7b text).
- Docs: [features/federation-design.md](features/federation-design.md) (7c status), [features/federation-hub.md](features/federation-hub.md), [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md), the docs index.

### Verification
- Cloud Linux container, 2026-11-09 (Docker 29.9.2, images built offline from the repository's Dockerfiles with the pinned base digests, `--no-build`): Python nodes 13/13, 12/12, 13/13, 8/8, 6/6 (52 checks); Go nodes the same 52 checks, `compose-hardening-check.py --running` 49/0, key and token files 0600 on the volumes; phase `routed` rerun after `revoke` fails exactly the four checks that need member B. Static `compose-hardening-check.py ... --profile test-fed --placeholders` 140/0. `scripts/test_p2p_runner.py` 37 passed. Cleanup left no containers, volumes or env file.

## 2026-11-09 - Federation hub in the Go gateway (platform roadmap phase 7, slice 7b)

### Added
- Go gateway `federation_hub.go`: with `GATEWAY_FEDERATION_HUB=on` the gateway is a federation hub. Member gateways (slice 7a) join on an HTTPS-only member listener with an admin-issued enrollment token (stored as SHA-256, bound to the first member key that joins) and an Ed25519 challenge, and stay pending until an admin approves them as `trusted` or `public`. Approved members become routing entries per level (`fed-<id>-trusted`, `fed-<id>-public`) built from their capacity records by effective trust; hub users' plain chat requests reach them as signed `fed_infer` commands (allow-listed fields, a per-user HMAC pseudonym), and answers are rebuilt with token counts capped by the request. Documented in [features/federation-hub.md](features/federation-hub.md).
- Settings `GATEWAY_FEDERATION_HUB`, `_HUB_LISTEN`, `_HUB_KEY_FILE`, `_HUB_PUBKEY_FILE`, `_HUB_MEMBERS_FILE`, validated at start-up and listed in the admin config wizard. Members file format: [files/federation-hub-members.md](files/federation-hub-members.md).
- Admin routes `GET /v1/admin/federation/hub`, `GET /v1/admin/federation/members`, `POST /v1/admin/federation/members/approve`, `DELETE /v1/admin/federation/members/{member_id}`, `POST` and `GET /v1/admin/federation/tokens`, `DELETE /v1/admin/federation/tokens/{token_id}`.
- Command `federation-hub` (`P2P-AI-Gateways/Go/cmd/federation-hub`): the gateway with the hub on; refuses `GATEWAY_EXEC` other than `off` ([commands/federation-hub.md](commands/federation-hub.md)). This applies the design's open question O1 recommendation.
- `federation_hub_test.go`: real member gateways joined over TLS end to end (token, pending, approval, routing, streaming, audit log without prompts, leave), and a raw member sending hostile hellos, capacity records and results; effective trust, plain-chat-only routing, embeddings, cancel, `max_concurrent`, quarantine kept across record changes, revocation, the members file across restarts and when unsafe, and the TLS-only listener.

### Changed
- Go gateway routing: `plan` leaves member entries out of requests with tools, files, attachments or a workspace; the scheduler does no memory placement for member entries (the member's own scheduler does); embeddings and the model list's embedding flag never count members.
- [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) (settings and admin routes), [features/federation-design.md](features/federation-design.md) (status, route names), [features/federation-member.md](features/federation-member.md), [platform-roadmap.md](platform-roadmap.md) phase 7, [MASTER-TODO.md](MASTER-TODO.md) section 11 and the docs index.

### Verification
- Cloud Linux container, 2026-11-09: Go gateway `gofmt -l` clean, `go vet ./...` and `go test -race ./...` pass, with 12 new `TestFederationHub*` tests, `TestHubOnly` for the command and `TestConfigSchemaMatchesConfig`. Mutation checks: removing the approval checks, the effective-trust rule, the token revocation check, the UTF-8 and token-count checks, the digest rule, the plain-chat filter, the `max_concurrent` limit, the no-quota rule or the request id check each makes a test fail.

## 2026-11-09 - Federation member in the Go gateway (platform roadmap phase 7, slice 7a)

### Added
- Go gateway `federation_member.go`: with `GATEWAY_FEDERATION=on` the gateway joins a federation hub as a member. It opens an outbound HTTPS link (hello with the hub's enrollment token, Ed25519 challenge, heartbeats every 5 s), reports a capacity record (models, digests, node counts per trust level, free slots, quota left; never node ids or hardware), and runs only the hub's signed `fed_infer` and `fed_cancel` commands, as the internal key `federation` under its own caps. Documented in [features/federation-member.md](features/federation-member.md), which also defines the member protocol the hub (slice 7b) will speak.
- Settings `GATEWAY_FEDERATION`, `_URL`, `_HUB_KEYS`, `_TOKEN_FILE`, `_KEY_FILE`, `_CA_FILE`, `_TLS_PIN_SHA256`, `_CLIENT_CERT`, `_CLIENT_KEY`, `_MAX_CONCURRENT` (2), `_MONTHLY_TOKENS` (1000000), `_MIN_NODE_TRUST` (`trusted`) and `_MODELS`, validated at start-up and listed in the admin config wizard (group "federation").
- Admin routes `GET /v1/admin/federation` (link state, last capacity record, counters, usage) and `POST /v1/admin/federation/leave` (cancels running federated requests, drops the link at once and is remembered across restarts).
- `federation_member_test.go`: a fake hub over TLS; forged, altered, expired, future, replayed (also with a re-cased nonce), oversized and malformed envelopes; node-tagged signatures; unknown command types; hostile `fed_infer` bodies; more than 32 commands per heartbeat; effective trust with public nodes; quota, concurrency, per-user share and duplicates; cancel; leave and restart; session expiry, a changed hub id, a wrong token; the TLS pin, the private CA and redirects; the background loop.

### Changed
- Go gateway: `agentComplete` is now a wrapper of `completeOnce`, which can answer a full gateway at once instead of waiting (federated requests use that); `envelopeBytes` is built on `taggedEnvelopeBytes`, which the federation commands use with their own tag.
- [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) (settings and admin routes), [features/federation-design.md](features/federation-design.md) (status), [platform-roadmap.md](platform-roadmap.md) phase 7, [MASTER-TODO.md](MASTER-TODO.md) section 11 and the docs index.

### Verification
- Cloud Linux container, 2026-11-09: Go gateway `gofmt -l` clean, `go vet ./...` and `go test -race ./...` pass, with the 11 new `TestFederation*` tests and `TestConfigSchemaMatchesConfig` (every new setting is in the wizard schema).

## 2026-11-09 - Compose mock Ollama: streamed-pull attributes

### Fixed
- `deploy/mock_ollama.py` gets `pull_events`, `pull_delay` and `pull_size` (compose keeps the one-shot pull), so it matches the node suite mock again after the disk quota (#105). `scripts/test_mock_ollama.py` passes 9/9.

## 2026-11-09 - Federation v1 design (platform roadmap phase 7)

### Added
- [features/federation-design.md](features/federation-design.md): the design for the gateway of gateways. Members join a hub by choice and connect outbound with the node attachment protocol's shape and their own keys; the hub can send only `fed_infer` and `fed_cancel`, which a member runs as one capped internal key through its own scheduler, trust levels and catalog; effective trust is the lower of the member's and the node's; both sides audit-log every federated request; either side can end the link at once. Threat model, proposed settings, slices 7a to 7d and four open questions for the maintainer. Nothing is built yet.

### Changed
- [platform-roadmap.md](platform-roadmap.md) section 6 and phase 7, [MASTER-TODO.md](MASTER-TODO.md) section 11 and the docs index link the design.

## 2026-11-09 - Release archives for the peer-node and peer-gateway products (platform roadmap phase 6, part 1)

### Added
- `scripts/release.py products` (after `publish`, before `sign`): writes `dist/<version>/products/p2p-ai-peer-node-<version>.tar.gz` (`deploy/peer-node`, `LICENSE`, `NOTICE`) and `p2p-ai-peer-gateway-<version>.tar.gz` (`deploy/gateway`, `deploy/generate_env.py`, `LICENSE`, `NOTICE`), each from the release commit through `git archive`, plus `RELEASE-IMAGES.env` (every image of the product pinned to its published registry digest) and `README-RELEASE.txt` (verification steps and the start command with the digest filled in). Option `--products`. The archives are reproducible: sorted entries, owner 0:0, fixed modes, every date the commit time. `sign` lists them in `SHA256SUMS` with no change. Documented in [features/release-products.md](features/release-products.md) and [commands/release.md](commands/release.md).

### Changed
- [features/release-process.md](features/release-process.md) section 4.5: the `products` step; [platform-roadmap.md](platform-roadmap.md) phase 6 and [MASTER-TODO.md](MASTER-TODO.md) section 11 (phase 6 partly done); docs index.

### Verification
- `python3 -I scripts/test_release.py`: 16 passed (7 new: member-name allow-list, `published.txt` parsing, both archives built twice from the repository's HEAD with identical bytes and the expected members, modes, owner and dates, links, devices and secret files refused, each product gets only its own images). 10 mutations of the new code, all caught by the tests.

## 2026-11-09 - Sandbox workspace tools: commands, tests and git on a project's node copy (platform roadmap phase 5)

### Added
- Registry (ADR-019 slice T2, on the toolkit registry of #101): `deploy/toolkits/exec-sandbox.json` and `git.json` are `available` and match the gateway's tool table (`TestToolkitRegistryMatchesTable`); `toolkitVersions` carries `exec-sandbox` and `git` 0.1.0; `workspaceTool.ExecFixed` marks the git tools (access class `read` in the registry, the exec policy still applies); `toolAccessClass` and `toolApproval` report `exec` and `required` for `run_command` and `run_tests`. `TestToolkitsRoute` checks both sandbox toolkits and that models cannot call them yet; the older-toolkit and route tests no longer assume sandbox tools are absent.
- Go gateway: the `exec-sandbox` tools `run_command` (`argv` list, no shell) and `run_tests` (`pytest`, `unittest`, `go`, `npm`, `cargo`, `make`), and the read-only `git` tools `git_status`, `git_diff` and `git_log`, behind the workspace tool routes (`POST /v1/projects/{id}/workspace/tools/{tool}`). They have `access: exec`: the editor role and `GATEWAY_EXEC` for the key (`403 exec_not_allowed` otherwise). The gateway signs a `run_job` with one fixed step and `workspace: {workspace_id, max_files, max_bytes}` for the node that holds the project's ready copy, and answers with the step's evidence and the snapshot's record (`files`, `bytes`, `manifest_sha256`, `matches_copy_version`), marked `untrusted` and `self_reported`. Unknown arguments, a string `argv`, a `path` outside `cwd` and non-ASCII paths are 400; git runs with hooks, fsmonitor, external diff, textconv, pager and system/global config off.
- Go node: `run_job.workspace` sends a snapshot of the named copy to the runner as `workspace_files` (read under the copy's workspace lock, links and special files refused, each file re-opened and re-hashed, signed bounds and the runner's name rule checked first). Advertises `sandbox.node_features: [..., "workspace_v1"]`.
- p2psandbox 0.3.0: `workspace_files` for a signed `workspace` (count and bytes within the signed bounds and `P2P_SANDBOX_MAX_WORKSPACE_FILES` / `P2P_SANDBOX_MAX_WORKSPACE_BYTES`, defaults 4096 and 32 MiB, `0` = off; canonical paths; no repeats or file/folder collisions with `files` and `inputs`), `evidence.workspace`, `features: ["inputs_v1", "workspace_v1"]`, limits `max_workspace_files` and `max_workspace_bytes` in `GET /v1/sandbox/info`.
- `deploy/compose.yml`: `GATEWAY_WORKSPACE_SYNC` and `GATEWAY_WORKSPACE_TOOLS` passed to the gateway (default off), `SMOKE_WORKSPACE_TOOLS` to the smoke; `deploy/smoke.py` checks the sandbox workspace tools on a copied project (8 checks; 43/43 with the sandbox profile in Docker).
- Tests: gateway `node_workspace_sandbox_test.go` (end to end, hostile arguments, deny by default, peer answers, cancel when the client leaves, real `git` with planted fsmonitor/pager/external diff), node `sandbox_workspace_test.go`, runner `TestWorkspaceSnapshot` and `TestServerWorkspaceSnapshot`.

### Changed
- Go gateway: the sandbox tools run through the agent runs' `execWorkspaceTool` (#81) and carry a description and argument schema for models; agent runs still refuse them until approvals (E2). New `TestSandboxToolSchemas`: each schema lists exactly the arguments the tool accepts.
- Go gateway: sandbox tool calls follow the trust levels of PR #76 like host tool calls: each call checks the copy's node against the caller's level (the key's `min_trust`, raised by `X-P2P-Trust`) and answers `503 no_eligible_node` with no job sent when it is lower. New `TestSandboxToolsTrustLevels` (a raised header, a node an admin lowered, the listing), which fails when the check is removed.
- Go gateway: the workspace tool list shows `access: exec` for sandbox tools and `allowed` takes `GATEWAY_EXEC` into account; the sandbox kind now has a runner (a kind without one still answers 501). The F2 tests were fitted to the registered kind.
- Docs: new [features/sandbox-workspace-tools.md](features/sandbox-workspace-tools.md); updated [features/node-workspace-tools.md](features/node-workspace-tools.md), [features/sandbox-runner.md](features/sandbox-runner.md), [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md), [commands/p2psandbox.md](commands/p2psandbox.md), `P2P-AI-Nodes/spec/NODE-SPEC.md` (sections 3 and 3.2), `P2P-AI-Gateways/SPEC.md`, [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md), docs index.

## 2026-11-09 - Office upload check: two parser differentials closed, coverage-guided fuzz tests

### Fixed
- Go gateway uploads (`internal/uploads/documents.go`): a `.rels` part could hide an external OLE link from the check with a namespaced twin of an attribute (`x:Type="…/hyperlink" Type="…/oleObject"`): Go read the first `Type`, Office reads the unqualified one. `attrValue` now reads only unqualified attributes, and a repeated `Type`, `TargetMode`, `Extension`, `PartName` or `ContentType` refuses the file (`the document has ambiguous XML attributes`).
- Same file: two different content types for one extension or part (the second hid the first from the active-content check) refuse the file (`the document has conflicting content types`). Identical repeats are fine.

### Added
- `internal/uploads/documents_fuzz_test.go`: `FuzzCheckDocument` (whole archives) and `FuzzCheckDocumentParts` (fuzzed XML parts in a valid archive). Invariants: no hang, refusal only as `ErrType` with a fixed reason, and an accepted file has no external non-hyperlink relationship and no active content type when read again. The seed with the namespaced twin fails on the old code. Documented in [features/fuzz-testing.md](features/fuzz-testing.md). `TestDocumentsParserDifferentials` covers the cases.

### Verification
- `go test ./internal/uploads ./internal/gateway` pass. 40 s of coverage-guided fuzzing per target (about 250k and 500k inputs): no failure.

## 2026-11-09 - Run inputs by reference (platform roadmap phase 3 follow-up)

### Added
- `POST /v1/runs` accepts `inputs: [{name, file_id}]`: files the calling key already stored (uploads, earlier run archives) are used by the job without being sent again. The Go gateway resolves each id among the key's own records (404 for another key's or an unknown id, 409 for a quarantined, rejected or unscanned record), signs their size and SHA-256 from its records into `run_job.inputs` with a grant token `input_grant` for exactly those files and the chosen peer (`grantFiles`, revoked when the run ends), and lists them in the answer (`inputs: [{name, file_id, sha256, bytes}]`).
- Go node: downloads the inputs with the grant from the node listener's `GET /v1/node/files/{file_id}` (the workspace-sync download: size cap, SHA-256 check, retries), into a private temporary folder removed after the job, and sends them to the runner as `input_data` next to the unchanged envelope. It advertises `sandbox.node_features: ["inputs_v1"]`; failures are `invalid_argument` (bad list, before any download), `aborted` (an input changed or the grant was refused; the gateway answers 409) or `unavailable`.
- p2psandbox 0.2.0: `POST /v1/sandbox/run` takes `input_data` and checks each entry against the signed `inputs` (count, order, exact size, SHA-256) before writing them with the inline `files` (one count, byte budget and path namespace; paths must be canonical). `GET /v1/sandbox/info` lists `features: ["inputs_v1"]`.
- Gateway peer choice: a run with inputs goes only to a peer whose node and runner both list `inputs_v1` and whose runner's `max_files` and `max_files_bytes` cover it (`503 no sandbox peer accepts these inputs by reference`). Inputs follow the caller's trust level like inline files: the grant is made only for the chosen peer, which is never below that level (`503 no_eligible_node` otherwise, checked in `TestRunsInputsByReference`).
- `deploy/smoke.py` (with `SMOKE_SANDBOX=1`): uploads a file, runs `sha256sum` on it as an input, and checks that another key cannot use it (404).

### Changed
- Docs: [features/sandbox-runner.md](features/sandbox-runner.md) (new "Inputs by reference" section, request field, threats, limitations, troubleshooting), [commands/p2psandbox.md](commands/p2psandbox.md) (API), `P2P-AI-Nodes/spec/NODE-SPEC.md` (sections 3 and 3.2), `P2P-AI-Gateways/SPEC.md` (`POST /v1/runs`), [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md).

### Verification
- Gateway: `go vet ./...` and `go test -race ./...` pass. New `TestParseRunRequestInputs` (11 hostile input lists, a name reused from `files`, client size and digest never accepted), `TestRunsInputsByReference` (peers without the feature or budget are not chosen, the node downloads the input with the signed grant and not without it, signed refs come from the record, the grant is revoked after the run, another key's record is 404 without echoing the id, quarantined is 409, a node's `aborted` is 409 without peer text), `TestParseSandboxCaps` (feature on both sides, limits clamped). Four mutations of the new code (no revoke, no budget check, no quarantine check, `||` for `&&` on the features) each fail the tests.
- Node: `TestRunJobInputsAreDownloadedAndSupplied` (content in order, an empty file, unchanged envelope, nothing left in the temporary folder, no `input_data` without inputs), `TestRunJobInputsRefusedBeforeTheRunner` (9 cases: bad or missing grant, bad digest, id, size, too large, too many, content changed, grant refused; the runner never called; the node not left busy).
- Runner: `TestInputsByReference` (9 withheld or changed contents refused, 15 hostile lists, shared count; a real job reads the inputs and an inline file), `TestServerSuppliesInputs` (forged, missing, and unexpected content are 400).
- Cloud Linux container, Docker 29.9.2: `deploy/compose.yml --profile sandbox --profile test` with the Go node, `GATEWAY_EXEC=all`, `SMOKE_SANDBOX=1`: 35/35 (the two new inputs checks included); `compose-hardening-check.py --running` 28/28.

## 2026-11-09 - Nodes: model disk quota for pulls (`max_model_disk_gb`)

### Added
- Config `max_model_disk_gb` in all five nodes (NODE-SPEC 4.1, 28 shared `pull_quota` vectors). A `load_model` that pulls now streams `/api/pull`, refuses with `permission_denied` (`disk_quota_unset`) when no quota is set, stops the download with `resource_exhausted` (`disk_quota_exceeded`) when the layers would cross the quota, re-checks `/api/tags` afterwards and deletes an over-quota result. Guide: [features/node-model-disk-quota.md](features/node-model-disk-quota.md).
- Nodes log a warning at start when `allow_pull` is on and no quota is set.

### Changed
- Model pulls have no whole-request timeout; they fail after 30 minutes without data (was the 10 minute request timeout; a first 5 minute idle limit was cut off by Ollama's silent checksum phase on a real 40 GB model).
- C++ node: `Ollama` gets `pull_stream` and `remove`; `HttpClient` supports DELETE.
- Previously an `allow_pull` node had no disk bound at all, so with `allow_pull` set you must now set `max_model_disk_gb` or pulls are refused.

### Verification
- Cloud: Python 471 pass, TypeScript 201 pass, Rust all pass, Go pull tests pass, C++ 65/65 (new: vectors, size/config rules, end-to-end quota cases with a streamed fake Ollama including early stop and delete, a silent-checksum test).
- Partial apex check on the PC (private Ollama, real `llama3.3:70b` registry, apex threshold lowered to 20 GB): no-quota refusal and the 5 GB stop at the first layer report passed (no growth). The full 60 GB download hit the old 5 minute idle limit; the 30 minute limit fixes it. Q2/Q3/A1-A3 re-run is queued for the batched PC pass. The real 64 GB single-device apex test remains open (PC has 20 GB + 8 GB GPUs).

## 2026-11-09 - Agent runs keep the files they write as artifacts (slice E3)

### Added
- Go gateway, agent runs ([features/agent-runs.md](features/agent-runs.md#artifacts)): a run that may use `write_file` keeps what each approved `write_file` call wrote as an artifact of the run (`agent_runs_artifacts.go`). The gateway compares the node's answer with the bytes it sent (path, length, SHA-256) and stores them through the artifact registry: owned by the run's key, `job_id` = the run id, the node's peer id and the run's model as provenance, with the upload type allow-list (Office and OpenDocument whole-file check included), size cap, storage quota, malware scan and artifact retention. A rewrite of the same path replaces the artifact; at most 64 paths per run.
- `GET /v1/agents/runs/{id}/artifacts` (the run's key only): the kept files with their workspace path, step and call. `GET /v1/jobs/{run id}/files` lists the same files.
- Start field `keep_artifacts` (default `true` when `tools` has `write_file`; `false` turns it off). The run shows `keep_artifacts` and the `artifacts` count.
- Event `artifact.created` (`artifact_id`, `bytes`, `sha256`, `replaced`), and `artifact_id` or `artifact_skipped` (`content_mismatch`, `type_not_allowed`, `quota_exceeded`, `too_large`, `invalid_name`, `artifact_limit`, `store_failed`) on the call's `tool.completed` and in `GET …/tools`.
- Tests: `agent_runs_artifacts_test.go` (kept files and their provenance, replacement, listing access, events, the option, every skip reason, restart).

### Fixed
- Go node, `fs-workspace` toolkit (`paths.mjs`): on a case-insensitive file system (NTFS on Windows, APFS on macOS) a `write_file` to another spelling of an existing name, such as `readme.md` next to `README.md`, replaced that file instead of being refused, because the lookup found the existing file under the new spelling. A path component now exists only when its folder lists exactly that name (`hasExactName`), so the other spelling is treated as missing and refused as a clash, as on Linux; clashes now also cover names equal after Unicode normalization. Found by the Windows run of `tools.test.mjs` in the #97 PC run; a test for exact names and normalization clashes added (the toolkit has 44 tests).
- Go gateway uploads (`uploads_api.go`): the file handed to clamd was still open when an infected file's content was deleted, and Windows cannot delete an open file, so an infected upload stayed on disk (downloads were still refused with 409). The file is closed before the scan result is recorded. Found by the Windows run of `TestUploadQuarantineAndScan` in the #97 PC run.

### Changed
- Docs: [features/agent-runs.md](features/agent-runs.md) (the "Artifacts" section, routes, start field, events, storage, security table, limitations, troubleshooting), [features/artifacts-and-exports.md](features/artifacts-and-exports.md) (sandbox runs and agent runs produce artifacts; the stale "no job produces artifacts yet" removed), the design record (D9 as built, the E3 row) and [MASTER-TODO.md](MASTER-TODO.md) section 4 (agent runs done).

### Verification
- Go gateway: `go vet` (Linux and Windows) and `go test ./...` pass; the agent run and MCP tests also pass with `-race`.
- Mutation check of the artifact code: 29 mutants (the content comparison field by field, the cap before and after storing, replacement, deletion of a file that is not recorded, saving the record, the skip codes, provenance, listing access, the option, the events); the first pass left 4 alive (the cap in `addArtifact`, its off-by-one, a stored file left when the record is full, the record not saved), tests were added for them, and all 29 are killed.
- Cloud Docker check on `docker-compose.yml` with the Go gateway and Go node built from this branch and the scripted mock model: 22 checks passed. A run with `read_file` and `write_file` wrote four files through four approvals (text, base64, a rewrite of the first path, a `.sh`): the listing holds the two kept paths with run id, peer id, model, the real toolkit's SHA-256 and sizes and the right media types; the downloads return the same bytes; `GET /v1/jobs/{run}/files` lists the same two; `tool.completed` carries three `artifact_id`s and `type_not_allowed` for the `.sh`; no `content_mismatch` against the real Go node; `artifact.created` three times with `replaced` on the rewrite and no paths; the replaced first version is gone (404); `GET …/tools` shows each call's outcome; a viewer gets 404 and an admin 403 on the run's files, and a viewer cannot download them; `POST /v1/exports` packs the two files with `SHA256SUMS`; the node copy holds the rewritten text and the `.sh`; a run with `keep_artifacts: false` keeps nothing. No file text or workspace path in the gateway or node logs; the smoke passed 31/31..

## 2026-11-09 - Context pool summaries (ADR-020 slice 2a)

### Added
- Go gateway: `POST …/context/build` with `{"summaries": true, "model": ...}` builds a model summary of every indexed file and one of the project through the gateway's chat path (caller's key, model allow-list, slots, tokens; nodes at or above the caller's trust level only; no tools for the model; at most 200 calls). New tool `context_summary` (toolkit `context-pool` 0.2.0) serves them as fresh, stale or missing, marked untrusted. `GATEWAY_CONTEXT_POOL_SUMMARY_MODEL` sets a default model. Stored in `summaries.json` and deleted with the project ([features/context-pool.md](features/context-pool.md#summaries)).
- Tests: `TestContextPoolSummaries` (calls, prompt, freshness, staleness, trust, hostile requests), `TestContextPoolSummaryModelAllowList`; mutation checks of the trust, source and allow-list rules.

### Changed
- Build time limit 30 minutes (was 10) because summaries wait on models. Docs: SPEC, configuration pages, [files/mcp-toolkits.md](files/mcp-toolkits.md), [files/context-pool-files.md](files/context-pool-files.md), ADR-020 slices, MASTER-TODO.

### Verification
- `go vet ./...` and `go test ./... -race -count=1` in `P2P-AI-Gateways/Go` pass. Cloud only, no Docker.

## 2026-11-09 - Context pool, lexical part (ADR-020 slice 1)

### Added
- Go gateway: the context pool ([features/context-pool.md](features/context-pool.md), [files/context-pool-files.md](files/context-pool-files.md)), off unless `GATEWAY_CONTEXT_POOL` is set.
  - `internal/contextpool` (standard library only): line-aligned chunks of about 1,200 tokens, an identifier-splitting tokenizer, definitions by line patterns, an on-disk store keyed by file digest (folders 0700, files 0600, atomic writes, range-checked on load) and an in-memory BM25 index.
  - Routes under `/v1/projects/{id}/context`: state, `build` (editor, background, one per project, two per gateway, 10 minutes, cancellable), `build` cancel, `search` (viewer), and delete of the pool.
  - Toolkit `context-pool` 0.1.0 of the `gateway` kind: `context_search`, `context_outline`, `context_chunk`, in agent runs (with read caps), the tool route and MCP sessions. Offered only where the pool is on (`toolkitGates`).
  - Derived data is deleted with the project, with an operator purge of the owner key, and by `DELETE …/context`, also when the pool is off.
- `GATEWAY_CONTEXT_POOL` in the compose files, `.env.example`, the admin settings schema and the configuration pages.
- Tests: `contextpool_test.go` (tokenizer, chunker, definitions, build limits and refusals, store checks, cancellation, permissions, removal) and `context_pool_test.go` (off by default, roles, build and search, staleness, hostile arguments, tool route, runs, MCP, deletion, toolkit gate); mutation checks of the digest check, binary skip, id check, role check, stale and deleted handling, deletion hooks and the gate.

### Changed
- `GET /v1/toolkits`, the project's tool list, run creation, run calls and MCP sessions skip toolkits that a gateway has switched off.
- Docs: [files/mcp-toolkits.md](files/mcp-toolkits.md), [features/agent-runs.md](features/agent-runs.md), [features/remote-mcp-endpoint.md](features/remote-mcp-endpoint.md), `P2P-AI-Gateways/SPEC.md`, [DECISIONS.md](DECISIONS.md) (ADR-020 slices), [MASTER-TODO.md](MASTER-TODO.md), [README.md](README.md).

### Verification
- `go vet ./...` clean; `go test ./... -race -count=1` in `P2P-AI-Gateways/Go`: all packages pass. Cloud run, no Docker (gateway-only change, nothing Windows-specific; the POSIX mode test skips on Windows).

## 2026-11-09 - MCP toolkit registry and the gateway tool kind (ADR-019 slice T1)

### Added
- [files/mcp-toolkits.md](files/mcp-toolkits.md): `deploy/toolkits/<name>.json`, one manifest per toolkit (`fs-workspace` available; `context-pool`, `exec-sandbox`, `git` planned). `TestToolkitRegistryMatchesTable` fails when a manifest and the gateway's tool table disagree (tools, access classes, kind, version, pinned digest).
- Go gateway: `GET /v1/toolkits` lists the toolkits and tools a model may use, built from the compiled table.
- Go gateway: the `gateway` tool kind (`tool_registry.go`): read-only tools that run inside the gateway, registered with `registerGatewayToolkit` (refuses write tools, duplicates, missing handlers, bad names). They work through the tool route, agent runs and the remote MCP endpoint without a node; results stay marked untrusted. No tool of this kind exists yet; the context pool (ADR-020) is the first.
- Capability record: `mcp_toolkits` (at most 16 `{name, version}`); `requirements.mcp_toolkit` matches any entry; `mcp_toolkit` stays for older nodes. `deploy/probe-platform.sh` reads `P2P_NODE_MCP_TOOLKITS`.
- Tests: registry, route, gateway-kind end to end (tool route, run, MCP session, zero node calls), registration refusals, capability parsing with hostile lists, the probe script.

### Changed
- Agent runs and the remote MCP endpoint allow tools of the `host` and `gateway` kinds (`modelToolKindOK`); sandbox kinds stay refused. Docs: [features/peer-capabilities.md](features/peer-capabilities.md), [commands/probe-platform.md](commands/probe-platform.md), [features/agent-runs.md](features/agent-runs.md), [features/remote-mcp-endpoint.md](features/remote-mcp-endpoint.md), `P2P-AI-Gateways/SPEC.md`, [MASTER-TODO.md](MASTER-TODO.md).

### Verification
- `go vet ./...` clean; `go test ./... -race -count=1` in `P2P-AI-Gateways/Go`: both packages pass. Cloud run, no Docker (gateway-only change, nothing Windows-specific).

## 2026-11-09 - Design: prebundled developer MCP toolkits and the context pool (ADR-019, ADR-020)

### Added
- [DECISIONS.md](DECISIONS.md) ADR-019: every MCP toolkit has one manifest in `deploy/toolkits/` (name, version, kind `host` | `sandbox` | `gateway`, tools with their access class, which images bundle it); the gateway's tool table must equal the registry; models reach tools only through the gateway-mediated loop (agent runs, later an inline form in chat completions for read tools), never through a node-local loop; `mcp_toolkits` list in the capability record; `GET /v1/toolkits`. Slices T1 to T4 with owners.
- [DECISIONS.md](DECISIONS.md) ADR-020: a persistent, project-scoped context pool on the gateway (chunks keyed by file digest, lexical BM25 with optional dense retrieval, outline plus file, folder and project summary tiers built by bounded model calls at the caller's trust level), exposed as four read tools of the `gateway` kind and `/v1/projects/{id}/context` routes; derived data deleted with the project and with a key purge.

## 2026-11-09 - First latency baseline on real hardware, and a compose-smoke metrics fix

### Added
- [latency-roadmap.md](latency-roadmap.md): the stage 0 baseline taken on the maintainer's PC (Windows 11, Docker Desktop on WSL2, Ollama on the CPU) with `llama3.2:1b` and each of the five node languages, 20 streamed and 20 non-streamed requests per run: client time to first token p50 0.66 to 0.80 s and p95 0.80 to 0.86 s; streamed total p50 1.19 to 1.25 s; non-streamed total p50 1.02 to 1.06 s; gateway dispatch about 0.1 ms; node first chunk mean 0.69 to 0.75 s, of which prompt evaluation is about 0.05 s; generation mean about 21.5 tok/s. The five node languages are within noise of each other, and the poll wait of the attached node is most of the time to first token.
- Targets set from it: regression bounds for this hardware class (for example time to first token p50 ≤ 1.0 s, p95 ≤ 1.5 s; dispatch mean ≤ 1 ms) and stage 1 improvement targets (time to first token p50 ≤ 0.3 s by taking the poll wait out of the attached-node path). MASTER-TODO section 11 and [commands/latency-baseline.md](commands/latency-baseline.md) point to them.
- `scripts/test_compose_smoke.py`: the smoke's status-class helper matches the gateway's (`metrics.go` `statusClass`).

### Fixed
- `scripts/compose-smoke.py` ([commands/compose-smoke.md](commands/compose-smoke.md), check 5a): with `GATEWAY_METRICS_TOKEN` set, the `/metrics` check required the inference counter for `code="2xx"` in every phase. With `docker-p2p --latency-baseline` the token is set for the whole run, so the check also ran in the outage phases, where the chat fails closed with 5xx and, after the previous phase's gateway restart had cleared the in-memory counters, no 2xx line existed: every language's run on the PC failed that one check (183 passed, 1 failed, later phases skipped). The check now expects the smoke's own chat counted under its status class (`2xx`, or `5xx` with `--expect-unavailable`) and still checks that neither the user key nor its id appears.

### Verification
- PC run on `6555189`, 2026-11-09 05:31 to 06:02 UTC, `docker-p2p --latency-baseline 20` for go, python, typescript, rust and cpp: the baseline passed in all five (0 failed requests, samples in all six histograms); each run then failed the compose-smoke check above in its second outage phase. The re-run with the fix is recorded below when it has passed.
- `python3 -m pytest scripts/` passes with the new test; no new ruff findings.

## 2026-11-09 - Latency baseline tool (latency stage 0)

### Added
- `scripts/latency_baseline.py` ([commands/latency-baseline.md](commands/latency-baseline.md)): reads the gateway's `/metrics`, sends N streamed and N non-streamed fixed chat requests one at a time with a throwaway API key limited to the model, reads `/metrics` again and reports, for exactly those requests, count, mean, p50 and p95 of each of the six latency histograms per cluster (Prometheus `histogram_quantile` interpolation), plus the client's own time to first token and total times. It deletes the key in a `finally` block, prints a table and writes JSON with `--out`. Exit 1 when a request fails or the dispatch, time-to-first-token, node-first-chunk or generation-speed histogram stays empty.
- `scripts/p2p.py docker-p2p --latency-baseline N` (0 = off, the default; 1-200): turns on the run's `/metrics` with a new random token and runs the baseline after the web smoke, before the negative checks. With `--report` the numbers become the report fact `latency_baseline` ([commands/p2p-test-report.md](commands/p2p-test-report.md)).
- `scripts/test_latency_baseline.py` (7 tests: URL allow-list, strict parser, difference and quantiles, a live run against a fake gateway, the empty-histogram failure, missing secrets) and two `LatencyBaselineTests` in `scripts/test_p2p_runner.py`.

### Changed
- Docs: [latency-roadmap.md](latency-roadmap.md) (how to take the baseline; the heartbeat wait an attached node adds to the time to first token), MASTER-TODO section 11 (left: the first run on real hardware, then targets), [commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md), [commands.md](commands.md), [README.md](README.md), `scripts/README.md`.

### Verification
- `python3 -m pytest scripts/`: 97 passed. No new ruff findings.
- Real Go gateway and Go node binaries on loopback with `deploy/mock_ollama.py`: the smoke passed 32 of 32 and then the baseline (5 + 5 requests) passed, with samples in all six histograms. The output is in [commands/latency-baseline.md](commands/latency-baseline.md); with the mock the numbers mean nothing except that the node's 1 s poll interval dominates the time to first token. The metrics token was in no file of the run.
- The run on real hardware (`docker-p2p --latency-baseline 20` for each node language on the maintainer's PC) was taken on 2026-11-09; its numbers and the targets set from them are in [latency-roadmap.md](latency-roadmap.md) (entry above).

## 2026-11-09 - Nodes forward Ollama's timings to the gateway (latency stage 0)

### Added
- NODE-SPEC 3.3: the `completed` job event may carry `load_duration`, `prompt_eval_duration` and `eval_duration`, Ollama's model load, prompt evaluation and generation times in nanoseconds, copied from its final (`done`) chunk. A node sends a field only when Ollama reported it as a whole number in [0, 2^53−1], as an integer, and leaves anything else out. A job stopped by the output-token cap ends before the final chunk and sends none.
- All five nodes do this the same way: Go `addBackendTimings`, Python `backend_timings`, TypeScript `backendTimings`, Rust `backend_timings` and C++ `backend_timings`, each with a bounds test (whole numbers, 0, 2^53−1 and whole floats pass; negative, fractional, 2^53 and above, infinite, NaN, strings, booleans, null, objects and arrays are left out) and an end-to-end test against the language's mock Ollama (good timings arrive, bad ones are left out, a capped job sends none).
- Go gateway: `chatChunk` copies the three fields from an attached node's `completed` event into its final chunk (new `nodeTiming`: whole numbers in [0, 2^53−1] only, dropped rather than clamped). `observeNodeStats` then records them, so `p2p_gateway_node_load_seconds`, `p2p_gateway_node_prompt_eval_seconds` and `p2p_gateway_generation_tokens_per_second` fill for attached nodes too ([features/gateway-metrics.md](features/gateway-metrics.md)). Before this only the token count arrived and the three histograms stayed empty for attached nodes. Clients still get the same fixed answer fields as before; the timings are not passed on.
- `deploy/mock_ollama.py` reports fixed stand-in timings (2 ms load, 1 ms prompt evaluation, 4 ms generation), and the Python node test mock can add timings to its final `/api/generate` and `/api/chat` chunks, so stack runs exercise this path.

### Changed
- Go gateway `genStats`: a node-reported `eval_duration` that implies more than 100,000 tokens/s (the bound the metrics already use) is ignored, and the scheduler uses its own wall-clock time for that request instead ([features/gateway-scheduler.md](features/gateway-scheduler.md), `speed`). Attached nodes now report `eval_duration`, so this bound applies to them as to HTTP-registered nodes.
- Docs: [latency-roadmap.md](latency-roadmap.md) stage 0 and MASTER-TODO section 11 (only the baseline run is left), [features/gateway-metrics.md](features/gateway-metrics.md) sections 3 and 6, `P2P-AI-Nodes/docs/FEATURES.md` (Latency).

### Verification
- Go node `go test -race ./...`, Python node `pytest` (454 passed, 5 skipped; no new ruff findings), TypeScript node `npm test` (193 pass, 0 fail), Rust node `cargo test`, `cargo clippy --all-targets -- -D warnings` and `cargo fmt --check`, and the C++ node test binary (63 of 63, built with the pinned dependency versions) all pass.
- Go gateway: `go vet ./...` and `go test -race ./...` pass, with the new `TestNodeTimingBounds`, `TestGenStatsSpeedBound`, `TestChatChunkCarriesNodeTimings` and `TestNodeAttachRecordsBackendTimings` (an attached node's good timings fill the three histograms; negative, fractional, string, too large, beyond-timeout and too-fast values are not recorded; clients do not get the fields). Gateway conformance on Go: 129 of 129. `scripts/test_mock_ollama.py`: 9 passed.
- Real Go gateway and Go node binaries on loopback with `deploy/mock_ollama.py`: `deploy/smoke.py` 32 of 32, and the scrape showed 9 samples each in `p2p_gateway_node_load_seconds`, `p2p_gateway_node_prompt_eval_seconds` and `p2p_gateway_generation_tokens_per_second` (`cluster="edge"`), which stayed empty for attached nodes before. The metrics token was in no log.
- Seeded faults, one at a time and reverted: 24 mutants across the five nodes and the gateway (the forwarding call removed, each bound or type check removed, the `genStats` speed bound removed); 23 make a test fail. The one left (C++: the `v >= 0` check on a signed integer) is equivalent, because the unsigned cast after it already refuses negative values.

## 2026-11-09 - Base images: current digests, TypeScript images on Debian 13, Dependabot limited to digest and patch updates

### Changed
- Every pinned base image is on the current digest of its tag (Docker Hub tags API, 2026-11-09 08:30 UTC): `alpine:3.24` (12 references, including the CA bundle mounted into the Ubuntu apt steps), `golang:1.27-alpine` (two older digests unified), `rust:1.88-bookworm`, `python:3.13-slim` (two older digests unified), `node:26-alpine` (web image) and `node:22-bookworm-slim` (the Node stage of the two dev-core sandbox images). `ubuntu:26.04`, `python:3.13-slim-bookworm`, `node:22-alpine` and `redhat/ubi9-minimal` were already current. No tag line changed.
- `deploy/Dockerfile.gateway.typescript` and `deploy/Dockerfile.node.typescript` build and run on `node:22-trixie-slim` (Debian 13) instead of `node:22-bookworm-slim` (Debian 12), the move planned in [files/image-vulnerability-review.md](files/image-vulnerability-review.md): Debian 12's zlib1g carries CVE-2023-45853 (CRITICAL, will_not_fix) and util-linux and gzip findings that Debian 13 has fixed. The TypeScript gateway and node are `tsc` output with no runtime npm packages and no native modules, so only the OS layer changes.
- `.github/dependabot.yml`: the docker ecosystem ignores major and minor tag updates, so Dependabot's base-image PRs carry digest and patch updates only. A new toolchain or distribution line (Node 22 → 26, Rust 1.88 → 1.98 and Python 3.13 → 3.15, which PR #98 proposed in one grouped PR) is a deliberate change by the component owner, with that component's tests and an image scan. Documented in [features/ci-security-scanning.md](features/ci-security-scanning.md) and [features/release-process.md](features/release-process.md) 4.1 step 5.
- [files/os-package-pinning.md](files/os-package-pinning.md): the TypeScript rows and the Debian snapshot note name the trixie base.

### Verification
- Local, 2026-11-09: `scripts/check-dockerfile-pins.py` 19 Dockerfiles, 0 violations, and its 12 unit tests pass; the TypeScript gateway and node test suites pass on Node 22.23.4, the version in the images; each new digest was read from the Docker Hub tags API for its tag (the three tags that were already current confirm the API returns the same index digests the Dockerfiles pin).
- Not run yet, by decision: per-PR Docker runs on the maintainer's PC are paused to save usage (2026-11-09). This change is merged on the static and unit checks above and waits for the batched Docker pass after about 20 merges (`python3 scripts/p2p.py docker-p2p`, and the image harness: all 20 images built, apt settings restored, pip and npm absent, the five node stacks and the sandbox stack, the four gateways, trivy on 18 images). Its risk is a Dockerfile that builds differently on the new digests or on Debian 13 (the apt installer and the npm removal paths are the same as in the Python images that passed on 2026-11-09). The rescan results then go into [files/image-vulnerability-review.md](files/image-vulnerability-review.md), with a SECURITY-LOG entry.

## 2026-11-09 - Sandbox runner for peer nodes (platform roadmap phase 3 follow-up)

### Added
- `deploy/peer-node/compose.yml`: optional `sandbox` service (profile `sandbox`) with the same container settings as `deploy/compose.yml` (no network, UID 10002, read-only root, no capabilities, `no-new-privileges`, `pids_limit`, memory and CPU limits, tmpfs workspaces, the runner as PID 1). It mounts only the gateway's public key and the socket volume. New `.env` keys `COMPOSE_PROFILES`, `P2P_NODE_SANDBOX_SOCKET`, `SANDBOX_TOOLKIT`, `P2P_SANDBOX_IMAGE`, `P2P_SANDBOX_MEM_GB`, `P2P_SANDBOX_CPUS`, `P2P_SANDBOX_MAX_WALL_S` (in `.env.example`, commented out). Off unless the profile and the socket are both set.
- `deploy/gateway/compose.yml` passes `GATEWAY_EXEC` (default `off`) and `GATEWAY_RUN_PROBE` (default `on`), so a public gateway can offer runs ([configuration/gateway-compose.md](configuration/gateway-compose.md)).
- `scripts/peer-node-tls-test.sh --sandbox`: the peer node also runs the sandbox runner, and the smoke runs its sandbox checks over https ([commands/peer-node-tls-test.md](commands/peer-node-tls-test.md)).
- `setup.sh --sandbox base|dev-core-debian12|dev-core-ubi9` and `--sandbox-image REF` (`setup.ps1 -Sandbox`, `-SandboxImage`): write those keys, refuse any other value or a non-Go node (exit 2), and check after start that the runner is running.

### Changed
- Docs: [configuration/peer-node-compose.md](configuration/peer-node-compose.md) (overview, threats, keys, fixed settings, troubleshooting), [commands/peer-node-setup.md](commands/peer-node-setup.md) (options, security, example, verification), [features/sandbox-runner.md](features/sandbox-runner.md) ("Give a peer a sandbox", limitations), [platform-roadmap.md](platform-roadmap.md) phase 3, [MASTER-TODO.md](MASTER-TODO.md) section 11.

### Verification
- `docker compose config -q` for `deploy/peer-node/compose.yml` with and without the `sandbox` profile; `scripts/compose-hardening-check.py -f deploy/peer-node/compose.yml --profile sandbox --placeholders`: 42 passed, 0 failed (14 for `sandbox`).
- `scripts/peer-node-tls-test.sh --no-build --sandbox` (new option) in the cloud Linux container: the public TLS gateway (`deploy/gateway/compose.yml`, now passing `GATEWAY_EXEC` and `GATEWAY_RUN_PROBE`) and a peer node set up by `setup.sh --sandbox base`: **ALL PASS**, 16 checks (the runner is running and has only loopback) plus smoke 38/38 over https with approval on (a job through gateway → node → runner, no network, read-only root, sandbox user, step timeout, no leftover process, refused shell string, cancel after the client leaves, toolchain probe). The sandbox service alone also started healthy as UID 10002 with only `lo`, and `compose-hardening-check.py --running` passed 7/7 on it.
- `setup.sh --no-start --no-gateway-check -y` in a scratch copy: `--sandbox dev-core-debian12` writes the four keys and Compose then lists `sandbox`; without it they stay commented out; `--sandbox evil` and `--sandbox base --lang rust` exit 2. `setup.ps1` was not run (no PowerShell in the cloud container).

## 2026-11-09 - Text extraction and search in project files, and Office uploads (slice H2)

### Added
- Go node, `fs-workspace` toolkit 1.1.0 ([features/text-extraction-and-search.md](features/text-extraction-and-search.md)): three read tools and one search option, all in the node's toolkit process, Node.js built-ins only.
  - `find_files`: files whose path matches a pattern (`*`, `?`, `**`; no regular expressions), with their sizes; `max_results` up to 1000.
  - `file_info`: format, media type, kind, encoding, size, SHA-256 and line count, detected from the content (the extension only picks among text formats), and whether the file can be extracted.
  - `extract_text`: a page of the readable text of text, HTML, docx, xlsx, pptx, odt, ods and odp files, with the sheets or slides the page covers (at most 100 per page, `parts_total` for the whole file) and the SHA-256 of the bytes it came from. Word table rows are tab-separated lines; tracked changes read as accepted.
  - `search_text` with `include_documents: true`: also searches the text of up to 50 documents per call; hits carry the offset and the sheet or slide.
  - New files `extract.mjs` (detection, format handlers, an XML scanner without DTD support), `zip.mjs` (a bounded, read-only ZIP reader) and `glob.mjs`; the manifest digest is pinned in `toolkits.go`.
- Go gateway: the three tools in the workspace tool table (`node_workspace_tools.go`), so they work through `POST /v1/projects/{id}/workspace/tools/{tool}`, agent runs (with smaller caps: `extract_text` 12000 characters, `find_files` 200 results) and the remote MCP endpoint. A node that still runs toolkit 1.0.0 gets 409 `tool_unavailable` for them.
- Go gateway uploads: `.docx`, `.xlsx`, `.pptx`, `.odt`, `.ods` and `.odp` join the upload allow-list, behind a whole-file check (`internal/uploads/documents.go`) on every route that stores files: upload sessions, `POST /v1/files`, generated artifacts and node workspace deltas ([features/upload-sessions.md](features/upload-sessions.md#office-and-opendocument-files)).
- Tests (the toolkit has 43 in all): `test/extract.test.mjs` and `test/fuzz.test.mjs` (fixed-seed mutation fuzzing of every format, about 10 000 damaged documents per run, and a glob check against a reference matcher); `toolhost_documents_test.go` (Go node with the real toolkit); `node_workspace_tools_documents_test.go` and `node_workspace_tools_table_test.go` (the gateway's tool table must equal the toolkit's, checked by running it); `documents_test.go` (6 test functions for the upload check).

### Changed
- `uploads.Policy.Check`, which sees only the first bytes, refuses the six document types; the four storing routes call `CheckFile` or `CheckPath`, which add the whole-file check for them. Type refusals on upload sessions, `POST /v1/files` and deltas now log the fixed reason, quoted.
- Go gateway tests: the POSIX mode checks of run and project files are skipped on Windows, which has no such modes; a native Windows gateway's data folder needs an owner-only ACL (agent-runs and projects pages). Found by the Windows test run of #89.
- Docs: new [features/text-extraction-and-search.md](features/text-extraction-and-search.md); [features/upload-sessions.md](features/upload-sessions.md) (the document check, the allowed extensions, limits, troubleshooting); [features/node-workspace-tools.md](features/node-workspace-tools.md), [features/agent-runs.md](features/agent-runs.md), [features/remote-mcp-endpoint.md](features/remote-mcp-endpoint.md), [features/node-workspace-sync.md](features/node-workspace-sync.md), [features/projects-and-workspaces.md](features/projects-and-workspaces.md), [features/fuzz-testing.md](features/fuzz-testing.md), `P2P-AI-Nodes/spec/NODE-SPEC.md`, the design record (D4, D12, the H2 row), [MASTER-TODO.md](MASTER-TODO.md) section 4 and [README.md](README.md).

### Verification
- Toolkit: `node --test test/*.test.mjs` passes 43 tests, the fuzz tests included. Go node: `go vet` (Linux and Windows) and `go test ./...` pass, with the real toolkit in `toolhost_documents_test.go`. Go gateway: `go vet` (Linux and Windows) and `go test ./...` pass, and the document, workspace tool, MCP and agent run tests also pass with `-race`.
- Mutation check: 88 mutants of the toolkit, the gateway tool table and caps, and the upload check; all are killed. The first pass left 11 toolkit and 8 upload-check mutants alive. Tests were added for them (a cancellation in the middle of a parse, the 50-document cap, the parse gate, surrogate pairs, multi-disk and overlapping ZIPs, Word and ODF tracked changes, more than 10000 entries, each active content type), and two checks that could never fire were removed.
- Cloud Docker check on `docker-compose.yml`, with the Go gateway and Go node built from this branch and hardened as in the repo, and documents made by python-docx 1.2.0, openpyxl 3.1.5, python-pptx 1.0.2 and odfpy 1.4.1 (msoffcrypto-tool 5.4.2 for an encrypted copy). 68 checks passed:
  - Uploads: the five real documents got 201 with their Office and OpenDocument media types. Nine hostile files got 415: an XXE attempt, a 100 MiB bomb, a PDF named `.docx`, an encrypted `.docx`, a VBA project, a remote template, an OLE object, a `.docx` named `.xlsx`, and a `.docx` with HTML appended.
  - Through the tool route as a viewer: `find_files` (`*.docx`, a case-insensitive `**` pattern, `../*` refused), `file_info` for all nine files written to the copy, `extract_text` with each document's marker, its sheets or slides and the SHA-256, a Word table row with tabs, six pages that join to the whole text, and `encrypted`, `resource_exhausted`, `unsupported_format` and `invalid_format` for the hostile files.
  - `search_text` with documents: hits in all five, 9 scanned and 4 skipped, and a hit's offset opened the same text with `extract_text`.
  - On the MCP endpoint, a viewer session listed the 7 read tools, extracted `sheet.ods`, and got `isError` with `invalid_format` for the XXE file. An agent run used `extract_text` and completed with the text marked untrusted.
  - A delta with the hostile files still in the copy failed whole. After they were deleted, it committed the five documents as version 2.
  - No gateway or node log line held document text or `/etc/passwd` content, the toolkit never restarted, and the smoke passed 31/31.
- The check also found the remote MCP endpoint's `isError: false` for node tool errors, which was fixed in #89.

## 2026-11-09 - Cancel sandbox runs the gateway no longer waits for (platform roadmap phase 3 follow-up)

### Added
- NODE-SPEC command `cancel_run{job_id}`. The Go gateway sends it, signed, when it stops waiting for a run: the client closed the request (499), the wait timed out (504) or the peer went offline (502); also when a probe job times out or is dropped. When the `run_job` is still in the peer's queue it is withdrawn instead and never delivered.
- Go node: forwards `cancel_run` unchanged to the runner in every mode (`sandbox_client.go`); without a sandbox socket it answers `permission_denied` / `sandbox_disabled`. The answer is `{cancelled: bool}`; runner refusals keep a known code and a fixed message.
- p2psandbox: `POST /v1/sandbox/cancel` (body at most 64 KiB). It verifies the gateway's envelope like `/run` (signature, replay cache), accepts only `cancel_run` and stops the job with that id: every step's process group is killed, the remaining steps are skipped and the evidence says `cancelled`. A cancel for a job that is not running is remembered for 2 minutes (at most 64 ids), so a `run_job` that arrives after its cancel does not run.

### Changed
- Evidence and the `POST /v1/runs` answer can have `status: "cancelled"` (only after a gateway cancel).
- Docs: [features/sandbox-runner.md](features/sandbox-runner.md) (new "Cancel" section, threat table, the "No cancel" limitation replaced), [features/probe-jobs.md](features/probe-jobs.md) (retries), [commands/p2psandbox.md](commands/p2psandbox.md), `P2P-AI-Nodes/spec/NODE-SPEC.md` section 3.2, `P2P-AI-Gateways/SPEC.md`.

### Verification
- Runner: `go test -race ./internal/sandbox/` with new `TestServerCancel` (a signed cancel stops a `sleep 30` job within seconds with status `cancelled` and skips the next step; a cancel for another id, a foreign key, a `run_job` sent to `/cancel`, a bad id and a replayed cancel are refused or do nothing; a cancel that overtakes its job stops it before any step; the next job runs normally) and `TestEarlyCancelBounds`.
- Node: `go test -race ./...` with `TestCancelRunForwardsSignedEnvelope` (unchanged envelope, works in `DISABLED` mode), `TestCancelRunRefusedWithoutSandbox` and `TestCancelRunRunnerRefusalFailsClosed` (no runner text in the result).
- Gateway: `go test -race ./...` with `TestRunsCancelAbandonedJob` (the client leaves after 1 s: one `cancel_run` naming exactly that job id, the run slot is freed; a queued `run_job` is withdrawn and never reaches the node).

## 2026-11-09 - Toolchain probe jobs for sandbox runners (platform roadmap phase 4, part 2)

### Added
- Go gateway `probe.go`: when a routed peer's sandbox record (with a capability record v1) is new or changed, the gateway sends the runner one `run_job` of fixed commands: `uname -s -m`, a `command -v` check for each claimed tool, and the version command of each claimed toolchain (`python3 --version`, `node --version`, `go version`, `rustc --version`, `gcc`/`g++`/`clang --version`, `java -version`). It compares the output with the record and keeps the confirmed view (`"verification": "probed"`). States: `pending`, `passed`, `partial`, `failed` (with a reason code), `off` ([features/probe-jobs.md](features/probe-jobs.md)).
- `POST /v1/runs`: with probing on, `requirements` match only the confirmed view. A runner not probed yet, or whose probe failed, matches no requirements; a pending probe gives `503` "still being probed". Runs without requirements are not affected. With the trust levels of PR #76, "still being probed" is given only for runners at the caller's trust level; once probed, a runner below it gives `503 no_eligible_node` (new `TestProbeTrustLevels`, which fails when the level check on the pending state is removed).
- `GATEWAY_RUN_PROBE` (`on` default, `off`), in `deploy/compose.yml` and `P2P-AI-Gateways/.env.example`.
- `GET /v1/peers/capabilities`: a `sandbox` object per peer (runner version, its record and the probe state with the confirmed view), shown only to keys that may start runs.
- `deploy/smoke.py` (`check_probe`, with `SMOKE_SANDBOX=1`): the listing shows the probe `passed`, `os_confirmed` and labelled `probed`.
- Admin GUI config wizard: `GATEWAY_RUN_PROBE` (`on`, `off`).

### Fixed
- Go gateway: a node that re-authenticates while a run is in flight keeps that run's slot, so a second job is not sent to a runner that is still busy, and the run's result still gets the run result bound.

### Changed
- Docs: [features/sandbox-runner.md](features/sandbox-runner.md) (peer choice, errors, troubleshooting), [features/peer-capabilities.md](features/peer-capabilities.md), [features/dev-images.md](features/dev-images.md), [configuration/deploy-compose.md](configuration/deploy-compose.md), `P2P-AI-Gateways/SPEC.md`, [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md), [README.md](README.md).

### Verification
- Go gateway: `go vet ./...` and `go test -race ./...` pass. New `probe_test.go`: the fixed plan and its step limit, version reading (including the five-line and `version "` rules), honest, stale (upgraded node, removed pytest, other architecture) and hostile answers (shell text, unasked tools, failed, timed-out and unstarted steps, a short answer), end to end over the attachment protocol (pending, passed, partial, refused, foreign evidence, busy then retried, runner gone), no probe before approval, listing access by exec mode, the result size bound during a probe, and `GATEWAY_RUN_PROBE=off`.
- Docker in the cloud Linux container (2026-11-08, Docker 29.9.2, images built offline from the repository's Dockerfiles as for phase 3): `deploy/compose.yml` with the Go node and `--profile sandbox`: base runner 25/25 (probe passed, 1 toolchain), dev-core Debian 12 stand-in 31/31 (probe passed, all 4 toolchains and their tools confirmed).
- Again on 2026-11-09 after the merge onto main `d8e2be9` (PR #77, with #76 trust levels and #81), Go node on #81's `node:22-alpine` base: base runner 42/42 and dev-core Debian 12 stand-in 48/48 (probe passed in both), `deploy/compose.yml` without the sandbox 32/32 and 37/37 (node approval on) for the Go and the Python node, `compose-hardening-check.py --running` 28/28 and 21/21. Go gateway and node `go test -race ./...` pass, with `TestProbeTrustLevels`.
- Docker on the maintainer's PC (2026-11-09, commit `d46c64e`, Windows host with Docker Desktop, both Dockerfiles unmodified, so with the real apt snapshot and UBI RPM steps): `deploy/compose.yml` with the Go node and `--profile sandbox`, `SMOKE_SANDBOX=1`: base runner 42/42, dev-core Debian 12 48/48, dev-core UBI 9 48/48, the probe `passed` in all three; `scripts/p2p.py docker-p2p` with the Python and the Go node image 233 PASS / 0 FAIL each. No FAIL lines; no containers left afterwards.
- Again in the cloud container on 2026-11-09 after the merge onto main `2c8d08e` (PR #89): base runner 42/42, dev-core Debian 12 stand-in 48/48, `deploy/compose.yml` 32/32 and 37/37 (node approval on) with the Go and the Python node, `compose-hardening-check.py --running` 28/28 and 21/21; Go gateway and node `go test -race ./...` pass.

## 2026-11-09 - dev-core sandbox images for Debian 12 and UBI 9 (platform roadmap phase 4, part 1)

### Added
- `deploy/Dockerfile.sandbox.dev-core-debian12` and `deploy/Dockerfile.sandbox.dev-core-ubi9`: the sandbox runner with git, gcc/g++/make, Python (3.13 on Debian, 3.12 on UBI) with pytest, and Node.js 22 with npm, so jobs can build and test code with no network. Base images pinned by digest; Debian and UBI packages from their signed archives; Node.js is the binary from the pinned official image. Each image reports its toolchains and tag in its capability record, and the gateway routes runs by them. Documented in [features/dev-images.md](features/dev-images.md).
- `deploy/requirements/sandbox-dev-core.in` and `.txt`: pytest 9.2.0 and its four dependencies, exact versions with SHA-256 hashes ([files/deploy-requirements.md](files/deploy-requirements.md)).
- `deploy/compose.yml`: `SANDBOX_TOOLKIT` picks the runner image for the `sandbox` service (empty: base; `dev-core-debian12`; `dev-core-ubi9`).
- `deploy/smoke.py`: `SMOKE_SANDBOX_DEV_CORE=1` builds C and C++ through make and runs them, runs Node.js, pytest and git in one job, and checks that a run needing a toolchain no runner has gets 503.
- `scripts/release.py`: `sandbox`, `sandbox-dev-core-debian12` and `sandbox-dev-core-ubi9` are release images, so each gets SPDX and CycloneDX SBOMs, the trivy gate and a cosign signature ([commands/release.md](commands/release.md)).

### Changed
- OS packages are pinned (PR #66's rules): the Debian image installs `git` and `build-essential` through `deploy/apt-install-pinned.sh` from the archive snapshot `APT_SNAPSHOT=20261109T000000Z` (moved from `20261107T000000Z` after PR #83, whose script also upgrades the base image's own packages to that date); the UBI image installs each RPM at its exact name-version-release (`git-core-2.52.0-1.el9`, `gcc-11.5.0-14.el9`, `gcc-c++-11.5.0-14.el9`, `make-4.3-8.el9`, `python3.12-3.12.15-1.el9_8`, `python3.12-pip-23.2.1-5.el9`, looked up on 2026-11-09 with the pinned UBI 9.8 base). Both are listed in [files/os-package-pinning.md](files/os-package-pinning.md).
- CI `pip-audit` also checks `deploy/requirements/sandbox-dev-core.txt`.
- The Debian image uninstalls pip after the hash-locked pytest install, as `deploy/Dockerfile.sandbox` does since PR #83 (pip's vendored packages had fixable HIGH findings, and jobs have no network to use it). The UBI image keeps the pinned `python3.12-pip` RPM; the release scan (trivy gate) decides whether it must go too.
- `deploy/smoke.py`: `step()` returns an empty step instead of failing when a run has fewer steps.
- Docs: [configuration/deploy-compose.md](configuration/deploy-compose.md), [features/sandbox-runner.md](features/sandbox-runner.md), [platform-roadmap.md](platform-roadmap.md) phase 4, [MASTER-TODO.md](MASTER-TODO.md) section 11 and the docs index.

### Verification
- `scripts/check-dockerfile-pins.py`: 19 Dockerfiles, 0 violations (2026-11-09).
- `pip-audit --require-hashes` on the new lock: no known vulnerabilities (2026-11-08). `pip download --require-hashes` resolves it for Python 3.12 and 3.13. `scripts/test_release.py`: 9 passed.
- Docker in the cloud Linux container (2026-11-08): `deb.debian.org` and Red Hat's registry and RPM repositories are blocked there. Debian: the stack ran with a stand-in for the apt step (`python:3.13-bookworm`, the same Debian 12 and Python 3.13 with git and build-essential already installed) and the rest of the Dockerfile unchanged. `deploy/compose.yml` with `--profile sandbox --profile test`, `NODE_LANG=go`, `SANDBOX_TOOLKIT=dev-core-debian12`, `SMOKE_SANDBOX=1`, `SMOKE_SANDBOX_DEV_CORE=1`: smoke 30/30; `compose-hardening-check.py --running` passes. The runner's record lists Python 3.13.18 (pip, pytest), Node.js 22.23.4 (npm, npx), gcc and g++ 12.2.0 (make), Debian 12. UBI: everything but the RPM, Python and pip steps was built and started (`--check`: no network, RHEL 9.8, Node.js 22.23.4, tag `dev-core-ubi9`).
- Docker on the maintainer's PC (2026-11-09, commit `d46c64e`, Windows host with Docker Desktop, both Dockerfiles unmodified, so with the real apt snapshot and UBI RPM steps): `deploy/compose.yml` with the Go node and `--profile sandbox`, `SMOKE_SANDBOX=1`: base runner 42/42, dev-core Debian 12 48/48, dev-core UBI 9 48/48, the probe `passed` in all three; `scripts/p2p.py docker-p2p` with the Python and the Go node image 233 PASS / 0 FAIL each. No FAIL lines; no containers left afterwards.

## 2026-11-09 - Remote MCP endpoint for Hermes in the Go gateway (slice G)

### Added
- Go gateway: `POST` and `DELETE /v1/projects/{id}/mcp`, an MCP server (Streamable HTTP transport, protocol `2025-06-18` and `2025-03-26`) that offers a project's workspace tools to MCP clients such as Hermes ([features/remote-mcp-endpoint.md](features/remote-mcp-endpoint.md)). Off unless `GATEWAY_MCP_ENDPOINT` (needs `GATEWAY_WORKSPACE_TOOLS`).
  - `initialize` opens a session bound to the key, the project and the access value; the id comes back in `Mcp-Session-Id`. `ping`, `tools/list`, `tools/call` and `notifications/cancelled` work in the session; `DELETE` ends it.
  - Read sessions list `list_files`, `read_file`, `search_text`, `stat_file`. Sessions opened with `?access=write` by an editor also list `write_file`, `make_directory`, `move_path`, `delete_path`, annotated `destructiveHint`.
  - Calls run on the project's node copy through the same checks and runner as `POST /v1/projects/{id}/workspace/tools/{tool}`; a refused call is a tool result with `isError: true`, so the model can correct itself, and so is a call that ran on the node but failed there (for example `not_found`).
  - Limits: 8 sessions per key (the least recently used one ends), 256 per gateway, 30 min idle, 12 h lifetime, 4 calls in flight per session; every POST and DELETE counts against the key's rate limit.
- `GATEWAY_MCP_ENDPOINT` in the admin GUI's settings schema, the Compose pass-through of `docker-compose.yml` and `deploy/gateway/compose.yml` (default `false`), and a commented example in `deploy/gateway/.env.example`.
- Docs: [features/remote-mcp-endpoint.md](features/remote-mcp-endpoint.md) (new, with the Hermes `mcp_servers` setup); the compose configuration rows; `P2P-AI-Gateways/SPEC.md`; the design record (D11, the G row); [MASTER-TODO.md](MASTER-TODO.md) section 4; mentions in [features/node-workspace-tools.md](features/node-workspace-tools.md) and [features/gateway-trust-levels.md](features/gateway-trust-levels.md); [README.md](README.md) index.

### Verification
- `go vet` and `go test ./...` pass for the Go gateway; the MCP tests also pass with `-race`.
- 10 new test functions (`TestMCPEndpoint*`): the flow end to end; version negotiation (including the refused `server/discover` probe); every request check (methods, media types, batches, ids, unknown fields, `Origin`, the session header and the version header); access changes during a session (an editor downgraded to viewer, a member removed, a key deleted); the rate limit; the session caps and lifetimes on a fake clock; the store; cancellation; trust levels; gateway shutdown. An 11th, `TestMCPEndpointNodeToolError`, covers a tool that fails on the node: the first head answered it with `isError: false` (found by the text extraction Docker check, slice H2), which is fixed.
- Mutation check: 64 mutants of the new code; 63 fail the tests, and the last one (the session id pattern checked before the map lookup) does not change behaviour.
- Docker check on `docker-compose.yml` of this branch, in the cloud test container: the Go gateway and Go node built from it, hardened as in the repo, the node's tool host on the image's Node.js, and the official MCP Python SDK 1.30.0 and 2.3.0 (test clients only) in a hardened container on the control network. 49 checks passed:
  - Both SDKs negotiated `2025-06-18`. A viewer's session listed the 4 read tools, read `README.md` through the node's real tool host, and searched it; `../../etc/passwd` came back as `invalid_arguments`, and `write_file` was an unknown tool.
  - SDK 2.3.0's high-level client in its default `auto` mode probed `server/discover`, got 400 and fell back to the handshake.
  - An owner's write session listed 8 tools with the right annotations and wrote a file on the node copy; the delta committed both clients' files as version 2. A viewer's write session was refused.
  - Raw HTTP: an `Origin` header got 403, a batch 400, `GET` 405, an unknown session 404, a bad key 401, `access=admin` 400.
  - No gateway or node log line held the file text. The smoke passed 31/31 with the endpoint on, and a session opened before a gateway restart got 404 after it.

## 2026-11-09 - Agent runs: write tools behind approvals in the Go gateway (slice E2)

### Added
- Go gateway: agent runs may name the write tools of the `fs-workspace` toolkit (`write_file`, `make_directory`, `move_path`, `delete_path`) when the key is an editor or the owner of the project ([features/agent-runs.md](features/agent-runs.md#approvals)). Every write call the model proposes waits for a decision of the run's key:
  - `GET /v1/agents/runs/{id}/approvals` shows the pending call: tool, step, call, the exact `arguments`, `arguments_sha256`, `expires_at`.
  - `POST /v1/agents/runs/{id}/approvals` with `{approval_id, decision: "approve", arguments_sha256}` runs it; `"reject"` tells the model `approval_rejected`. Without a decision before `approval_timeout_s` (new start field, 10-3600, default 600) the model gets `approval_timeout`.
  - New event `tool.approval_required`; `tool.started` carries `approval: "approved"`; the run shows `pending_approval` and `approval_timeout_s`; `GET …/tools` shows `approval: "required"` for write tools and each call's `approval_id`.
  - New tool error codes for the model and in `tool.failed`: `approval_rejected`, `approval_timeout`, `forbidden_role`.
- The gateway's system note in runs with write tools says that writes wait for the user's approval.
- Docs: [features/agent-runs.md](features/agent-runs.md) (approvals section, routes, events, examples, limits, troubleshooting); the compose configuration rows; `P2P-AI-Gateways/SPEC.md`; the design record (D9 as built for E2); [MASTER-TODO.md](MASTER-TODO.md) section 4; mentions in [features/node-workspace-tools.md](features/node-workspace-tools.md) and [features/node-workspace-sync.md](features/node-workspace-sync.md).

### Changed
- Starting a run with a write tool no longer answers 400 `tool_not_allowed`; that code now means a tool of another kind (for example a future sandbox tool). A viewer naming a write tool gets 403 `forbidden`.

### Verification
- `go vet` and `go test ./...` pass for the Go gateway, and the agent run tests also pass with `-race -count=3`.
- 6 new test functions:
  - The approve flow end to end (nothing reaches the node before the decision; the node gets exactly the arguments shown).
  - Bad and hostile decisions: another key, a project member, an admin, a wrong or missing digest, an unknown field or id, a second decision.
  - Reject, expiry and a late decision; invalid arguments are refused without asking.
  - Role and access changes: a key downgraded to viewer before the proposal or while the call waits, and a key removed from the project.
  - Cancel, the deadline and a gateway stop while a call waits; the rate limit on decisions.
  - The store's single-decision rule, including the race with the timer.
- `TestAgentRunApprovalTrust`: a write approved while an admin lowered the copy's node below the run's trust level is refused with `no_eligible_node` before the node sees it.
- Mutation check: 43 mutants of the new code; all fail the tests.
- Docker check on `docker-compose.yml` of this branch, in the cloud test container: the Go gateway and Go node built from it, hardened as in the repo, the node's tool host, and a test-only scripted mock model.
  - A viewer naming `write_file` got 403.
  - An approved `write_file` waited for the owner. Before the decision, the viewer got 404 on the approval, a wrong digest got 409 `arguments_mismatch`, and a second approve got 409.
  - The file reached the node copy (the viewer read it). The delta committed it as version 2; the events were `tool.proposed`, `tool.approval_required`, `tool.started`, `tool.completed`.
  - A rejected write told the model `approval_rejected` and left no file.
  - No run file or log held the file text. The E1 checks and the smoke (31/31) passed again.

## 2026-11-09 - Python, TypeScript and Rust gateways: model catalog with pinned digests

### Added
- The reference gateways read `GATEWAY_MODEL_CATALOG_FILE`, the same file and rules as the Go gateway (`p2p_gateway/model_catalog.py`, `src/model_catalog.ts`, `src/model_catalog.rs`). A model outside the catalog answers 404 `model_not_found` on chat, completions, embeddings, the model lists, `/v1/models/{id}`, `/api/show` and `/api/pull`. A catalog model is routed only to a node that proves the pinned digest; in these gateways that is the local Ollama (`GATEWAY_OLLAMA_URL`, digests from `/api/tags`), because HTTP-registered nodes report names only and distributed workers get no signed execution plan here. `/api/pull` pulls only catalog models and always checks the pin. `GET /v1/admin/models/catalog` has the Go shape. An entry's `vram_gb` sizes the model unless `GATEWAY_MODEL_VRAM_GB` does. Guide: [features/model-catalog.md](features/model-catalog.md) section 2.1; file format: [files/model-catalog.md](files/model-catalog.md).

### Changed
- `GATEWAY_MODEL_AUTO_PROVISION=true` now stops the Python, TypeScript and Rust gateways at start-up (it needs attached nodes, which only the Go gateway has) instead of being ignored.
- `P2P-AI-Gateways/SPEC.md`: the catalog setting, the admin catalog route and `/api/pull` are marked as all four gateways.
- MASTER-TODO section 6, "model identity by SHA-256 digest": done.

### Verification
- On main `41cb8c7` (with #86's latency metrics and #94's conformance cases): Python: 72 tests pass (`python -m unittest discover -s . -t . -p "test_*.py"`, 14 new in `tests/test_model_catalog.py`). TypeScript: `npm test` 54 pass (9 new in `tests/model_catalog.test.ts`). Rust: `cargo test --locked` passes (10 new in `tests/model_catalog.rs`), `cargo clippy --all-targets` and `cargo fmt --check` are clean. The new tests cover the file checks (unknown keys, bad names, digests and hosts, caps, a group-writable file, a FIFO, a file above 1 MiB, error messages that do not echo the file), the tag swap, unlisted models on every route, HTTP and distributed nodes that cannot prove a digest, the pull pin, the admin route, the size precedence and the catalog being off without a file.
- The gateway conformance suite passes 129/129 (with #94's tiered cases) for each of Python, TypeScript and Rust with these changes (no catalog configured, so behaviour is unchanged).
- In the built images (cloud Docker 29.9.2, 2026-11-09, rebuilt on the final tree `445147e`): the three images were built from copies of `deploy/Dockerfile.gateway.python`, `.typescript` and `.rust` with the same base image digests (through `mirror.gcr.io`), the same build stages (the Rust gateway compiled with `rust:1.88`, as shipped) and the same runtime layout, user 10001 and pip/npm removal. Two differences, because the cloud container has no route to them: the `apt-install-pinned.sh` step (wget for the healthcheck, CA certificates) was skipped, as `snapshot.debian.org` and `snapshot.ubuntu.com` are unreachable, and the hash-pinned wheels, the npm lockfile packages and the vendored crates (`cargo vendor --locked`, built `--frozen`) came from build contexts instead of the registries. Then, with each gateway running as a container (read-only root, all capabilities dropped, no-new-privileges): the conformance suite 129/129 for each image, and 13 catalog checks for each image (39/39): the container starts with a 0644 catalog file mounted read-only and runs as uid 10001, the admin route lists the pin, the pinned model is listed and served, an unlisted model gets 404 `model_not_found` on chat and on the admin `/api/pull`, after a tag swap on the mock Ollama the model is no longer listed and chat gets 503, no admin key is in the log, and a group/other-writable file or `GATEWAY_MODEL_AUTO_PROVISION=true` stops start-up (exit 2).
- Mutation checks (each change made alone and reverted): Python 19 of 19, TypeScript 18 of 19 and Rust 19 of 19 mutants of the new code fail the tests. The first Rust run missed one: a length check weakened to "not empty" survived, because no test had a hex digest that was too short. All three ports now test `sha256:abcd` (dropped, so the node counts as reporting no digest), and the mutant is caught. The one TypeScript mutant that survives turns off fatal UTF-8 decoding, which no input can observe: a replacement character always fails a later name, digest or key check.

## 2026-11-09 - Go gateway: scheduler memory reservations and operator node states shared across replicas

### Added
- With `GATEWAY_REDIS_URL`, a request on a shared (HTTP-registered) node also reserves its GPU memory in Redis for the device it is placed on (`shared_sched.go`): the model's estimate, counted once per device however many requests on however many replicas use the model, plus the request's extra context memory. One Lua script on the Redis clock drops expired reservations, adds up the live ones and admits the request only if the total fits the device; otherwise the node is skipped and the next candidate is tried. Reservations are renewed every 10 s while the request runs, removed when it ends, and expire 30 s after a replica crashes. At most 1,024 per device. Guide: [features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.8 and [features/gateway-shared-state.md](features/gateway-shared-state.md).
- `POST /v1/admin/nodes/state` (draining, quarantined, ready) writes to Redis first (`<prefix>:nodeadmin`), and every replica applies the states on its 2-second refresh. A `ready` also lifts each replica's automatic quarantine of that node once.
- `/metrics`: `p2p_gateway_scheduler_shared_reservations_total{result="no_room"|"unavailable"}` (only with Redis).

### Changed
- `POST /v1/admin/nodes/state` answers 503 `shared_state_unavailable` when Redis cannot store the change; nothing changes on any replica then.
- During a Redis outage, or with a reservation in Redis that cannot be parsed, placement on shared nodes uses the replica's own ledger alone (still limited, per replica), like the shared rate limits; the log line `shared memory reservations unavailable` repeats at most every 30 s.
- Without `GATEWAY_REDIS_URL`, and for attached nodes and the replica's own local Ollama, nothing changes.
- The renewal warning names the kind of lease: `concurrency lease renewal failed` as before, and `memory reservation renewal failed` for the new reservations.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go`. New `shared_sched_test.go` (5 tests, two replicas on one miniredis): a second model through the other replica is refused while the same model through it shares the weights (6 GB held by two requests), memory comes back on release, `no_room` is counted and no node name is in the scrape; context memory adds up, devices are separate, reservations of a crashed replica expire, node IDs and model names never appear in Redis keys or members, the per-device cap holds; a corrupt reservation and a Redis outage fall back to the replica's ledger, which still refuses a second model; drain, quarantine and clear reach the other replica, a clear lifts the other replica's automatic quarantine once, tampered entries are skipped, and a change during an outage answers 503 and changes nothing; a local change is not undone by an older refresh.
- New `shared_sched_redis_test.go` (3 tests, skipped unless `P2P_TEST_REDIS_URL` is set) runs the same scripts on a real Redis 7.0.15: the two-replica scenario through HTTP, weights counted once and context added up to the exact milli-GB, the reservation and set lifetimes on the Redis clock, renewal (and no renewal of a released reservation), an expired reservation dropped, five malformed members refused without adding anything, the per-device cap, operator states crossing replicas, old `ready` marks and unparseable values pruned, and the operator-state cap. All pass, and the server holds no keys afterwards. Five script mutants (an off-by-one fit, malformed members ignored, no expiry, no pruning of old marks, no set lifetime) each fail these tests. How to run them: [features/gateway-shared-state.md](features/gateway-shared-state.md) section 4.
- Docker on the maintainer's PC, 2026-11-09 04:39 to 04:45 UTC, on `e542b41` (main `69b19d6` with #85): `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang python` (no Redis in that stack, so it shows nothing changed without `GATEWAY_REDIS_URL`): exit 0, 233 PASS / 0 FAIL (smoke 31/31 twice, compose smoke 21/21, provider-outage phases 8/8 and 19/19 twice, network isolation 14/14 and ingress 17/17 in all four phases); the run removed its own containers, volumes and networks. Main `b154596` (#86, latency metrics) and `f231cde` (#94, conformance cases) were merged in afterwards: `go vet`, `go test -race ./...`, the real-Redis tests (on `b154596`) and the Go conformance suite (129/129 with #94's tiered cases) pass on the merge.

## 2026-11-09 - Gateway conformance suite: `tiered` routing cases

### Added
- Two profiles in `P2P-AI-Gateways/conformance/cases.json`, 11 cases, 129 in all ([features/gateway-conformance.md](features/gateway-conformance.md)):
  - `tiered`: a draft edge node and a final mid node. The cases check the draft request (not streamed, `num_predict` 128, no tools, the last user message kept), the final request (the notes first as one `system` message with the untrusted-notes line, then the original messages and the client's tools, signed) and a streamed tiered answer.
  - `tiered-broken`: a broken draft node is skipped, the answer still comes, and with no notes the final node gets only the original messages.
- `mock_expect.absent` in the fixture format: dotted paths that must not exist in the request a mock received ([files/gateway-conformance-cases.md](files/gateway-conformance-cases.md)).

### Changed
- `P2P-AI-Gateways/SPEC.md` section 4 now writes down what all four gateways already do in `tiered` mode: the exact untrusted-notes line, one `[<cluster>]` line per tier, no draft text as `user` or `assistant` text, drafts not streamed, a failed tier adds nothing, and the client's tools only on the final node.

### Verification
- `python3 P2P-AI-Gateways/conformance/run.py`: Go, Python, TypeScript and Rust each pass 129 of 129. `python3 -m unittest P2P-AI-Gateways/conformance/test_run.py`: 10 pass (new checks for `absent` and for an `absent` that is not a list).
- Seeded faults, one at a time and reverted: the client's tools sent to the draft (Go), notes sent as user text (Python), a draft budget of 256 (TypeScript), a failed draft adding notes (Rust), streamed drafts (Go) and the final node losing the client's tools (Python) each make a tiered case fail (6 of 6). A control (draft temperature changed) makes none fail.

## 2026-11-09 - Python, TypeScript and Rust gateways: latency metrics, same as the Go gateway

### Added
- The six latency stage 0 histograms in the Python, TypeScript and Rust gateways, with the Go names, help text, buckets and bounds ([features/gateway-metrics.md](features/gateway-metrics.md), [latency-roadmap.md](latency-roadmap.md) stage 0, MASTER-TODO section 11): `p2p_gateway_inference_dispatch_seconds`, `p2p_gateway_time_to_first_token_seconds{cluster}`, `p2p_gateway_node_first_chunk_seconds{cluster}`, `p2p_gateway_node_load_seconds{cluster}`, `p2p_gateway_node_prompt_eval_seconds{cluster}` and `p2p_gateway_generation_tokens_per_second{cluster}`. One dashboard now works for every gateway language.
- These three gateways have no attached nodes, so all three node-reported histograms fill for every node there.

### Changed
- Python `metrics.py`, TypeScript `src/metrics.ts`, Rust `src/metrics.rs`: a latency histogram type with its own bounds, rendered after `p2p_gateway_auth_failures_total` as in Go. The request arrival time is kept per request (Python request key `p2p_t0`, TypeScript `Ctx.t0`, Rust request extension `Arrival`, set only by the gateway).
- Rust: label values (cluster names and the version) go through one escaping helper.

### Verification
- Python: `pytest` 57 passed, 1 skipped; new `test_latency` (mock node reporting timings, streamed and not, then out-of-range values) and `test_latency_bounds`. 7 of 7 mutation checks fail a test. No new ruff findings.
- TypeScript: `npm test` 45/45 and `tsc --noEmit` clean; two new tests of the same shape. 7 of 7 mutation checks fail a test.
- Rust: `cargo test` 50/50, `cargo clippy --all-targets -- -D warnings` and `cargo fmt --check` clean; new `metrics_latency_histograms_and_untrusted_node_timings` (end to end) and `latency_bounds_buckets_and_series_cap`. 10 of 10 mutation checks fail a test (time limit, speed cap, series cap, first token, first chunk, dispatch, rate buckets, non-streamed node stats, label escaping, NaN and infinity).
- Conformance suite on all four gateways (see the PR).

## 2026-11-09 - Go gateway: latency metrics (latency roadmap stage 0)

### Added
- Six histograms on `GET /metrics` ([features/gateway-metrics.md](features/gateway-metrics.md)), so latency can be measured before it is tuned ([latency-roadmap.md](latency-roadmap.md) stage 0, MASTER-TODO section 11, R-016):
  - `p2p_gateway_inference_dispatch_seconds`: arrival at the gateway to the final stage handed to a node (slots, planning, tiered drafts, attachments);
  - `p2p_gateway_time_to_first_token_seconds{cluster}`: streamed requests, arrival to the first token written to the client;
  - `p2p_gateway_node_first_chunk_seconds{cluster}`: streamed node attempts, request sent to the first chunk read back;
  - `p2p_gateway_node_load_seconds{cluster}`, `p2p_gateway_node_prompt_eval_seconds{cluster}` and `p2p_gateway_generation_tokens_per_second{cluster}`: what the node reports (Ollama `load_duration`, `prompt_eval_duration`, `eval_count / eval_duration`), range-checked.
- `ttft_ms` in the access log line of a streamed request.
- Example queries for each, including the per-hop remainder (first chunk minus load and prompt evaluation).

### Changed
- `metrics.go`: histograms take their own bucket bounds and share one renderer (`writeHistogram`); the request-duration output is unchanged.

### Verification
- `go vet ./...` and `go test -race -count=1 ./...` pass in `P2P-AI-Gateways/Go`. New `TestMetricsLatency` (non-streamed chat, streamed chat and streamed generate against a mock node that reports timings; then a node reporting negative, non-numeric, too long and too fast values, which are ignored) and `TestMetricsLatencyBounds` (invalid samples, the 128-series cap, token-rate buckets). `TestAccessLogInference` checks `ttft_ms` for streams only. The existing format check covers the new lines.
- Mutation checks: removing the non-streamed node stats, the upper time limit, the speed cap, the first-token hook, the dispatch observation or the first-chunk observation each fails a test (6 of 6). Removing the negative check in `nodeSeconds` alone is caught by the second check in `observeLatency`.
- PC Docker run of PR #86 (`docker-p2p --node-lang go`, 233 PASS / 0 FAIL, plus the runtime and sharded tests): see the C++ runtime move entry of 2026-11-08.

## 2026-11-09 - Go gateway: workspace tool calls fail closed on the trust level

### Changed
- `runHostTool` (`node_workspace_tools.go`) now requires the stricter of the level its caller passes and the min_trust
  of the calling key; a key that no longer exists counts as `private`. A caller that leaves the level unset, such as
  a future agent run, can no longer reach a node below the key's level ([features/gateway-trust-levels.md](features/gateway-trust-levels.md) item 6).

### Verification
- New test `TestTrustWorkspaceToolsFailClosed` (a call without a level on a lowered node, and a call for a deleted key,
  both refused with `no_eligible_node` before the node sees them). With the fallback removed the test fails.
  `go vet ./...` and `go test -race -count=1 ./...` pass in `P2P-AI-Gateways/Go`.

## 2026-11-09 - Go gateway scheduler: long-context requests reserve their KV-cache memory

### Added
- A request whose `options.num_ctx` is above `GATEWAY_DEFAULT_CONTEXT_TOKENS` (new, default 4096) now also reserves its extra context memory on the model's device while it runs: `GATEWAY_KV_CACHE_RATIO` (new, default 0.025, `0` = off) GB per 1,000 extra tokens per GB of model estimate. Planning leaves out nodes without room, and the reservation checks again right before sending. Concurrent long-context requests add up, and the memory is freed when each request ends ([features/gateway-scheduler.md](features/gateway-scheduler.md) section 2.7).
- `POST /v1/admin/scheduler/explain` takes an optional `context_tokens` (1-131072) and returns `context_gb`. `GET /v1/status` shows `context_gb` on resident models that running requests hold extra memory for.
- Both settings are in the admin GUI's config wizard, the root `docker-compose.yml`, `docs/configuration/docker-compose.md` and `P2P-AI-Gateways/SPEC.md`.

### Changed
- Requests without `num_ctx`, or with one at or below the default context, reserve exactly what they did before.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go`. New `kv_cache_test.go` (7 tests) covers:
  - the estimate: nothing at or below the default context or with the ratio off, then linear;
  - a long context refused for a new load and for a resident model, with the explain reason;
  - concurrent long-context requests filling a device exactly and the memory coming back on release;
  - placement on the device that has room;
  - HTTP: `num_ctx` 32k served on a 10 GB node and 128k refused with 503, and `context_tokens` validated on the explain route;
  - planning and the reservation each applying it on their own;
  - config ranges, including NaN.
- After main `dbcbeb7` (#76, trust levels) was merged in: `rankLocked`, `CandidatesKV` and `ExplainKV` take the request's required trust level as well, so the long-context path keeps the trust filter; `TestKVPlanAndAcquireUseContext` checks that an 8k-context request on a node below the request's level gets no node. `go test -race ./...` and the gateway conformance suite (Go, 118/118) pass on the merge.
- Mutation checks: removing any of 10 parts makes a test fail (10 of 10). The parts are the context memory in device usage, the resident check, the new-load check, the release, the reservation, the server's reservation and planning calls, and the ratio validation.
- Real binaries in the cloud build container, not Docker (first 2026-11-08 with this change on top of `e338169`, again 2026-11-09 on top of main `0f22627` and on the merge of main `dbcbeb7` with #76's trust levels, `b15cd21`). The Go gateway and Go node were set up as `deploy/compose.yml` with node approval on and the default settings. `deploy/smoke.py` passed 36/36 without and with a model catalog. On the approved 3 GB CPU node, requests without `num_ctx` and with 8192 are served, 131072 gets 503, and the explain route names the requested context. A short request still works afterwards.
- Main `02c3921` (#81), `d8e2be9` (#77), `52019f6` (#82) and `05f85ca` (#83, #87) were merged in. On `a22163e` (with `d8e2be9`) `go test -race ./...`, the Go conformance suite 118/118 and the real-binary run (smoke 36/36 without and with a catalog, 25/25 driver checks) passed again; on the final merge `f08562d` `go vet`, `go test -race ./...`, the Go conformance suite 118/118 and `scripts/check-dockerfile-pins.py` (17 Dockerfiles, 0 violations) pass.
- Docker on the maintainer's PC, 2026-11-09 04:17 to 04:23 UTC, on `a22163e`: `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang python` with default settings: exit 0, 233 PASS / 0 FAIL (smoke 31/31 before and after the outage phases, compose smoke 21/21, provider-outage phases 8/8 and 19/19 twice, network isolation 14/14 and ingress 17/17 in all four phases). The run removed its own containers, volumes and networks. The later main merges change only test tooling, images (#83, with its own PC run) and docs.

## 2026-11-09 - Docs: index and paths fixed after the merge of all open pull requests

Found by the audit of main while the threads' open pull requests were merged (2026-11-08 18:55 to 2026-11-09 04:20 UTC, #71 to #83; each merge redone with `git merge-tree` and compared; every line ever added to this changelog, SECURITY-LOG.md and MASTER-TODO.md checked to still be there). No code or log entry was lost in a merge; these are documents that went stale because several pull requests landed one after another.

### Fixed
- [README.md](README.md) (docs index): [CHANGELOG.md](CHANGELOG.md), [SECURITY-LOG.md](SECURITY-LOG.md), [GO_FILE_AGENT_HERMES_API.md](GO_FILE_AGENT_HERMES_API.md), [INTEGRATION_AUDIT_PREVIOUS_WORK.md](INTEGRATION_AUDIT_PREVIOUS_WORK.md) and [LICENSE_PROPOSAL.md](LICENSE_PROPOSAL.md) were not listed; they are now. The DECISIONS row said ADR-001 to ADR-017; ADR-018 exists (web app store). The project names line still named `web/`.
- Paths to the web app after its move to `P2P-AI-Web/TypeScript/` (#76): 24 references to `web/src/...`, `web/package.json`, `web/next.config.ts` and `web/Dockerfile` in 11 docs pages and a `.github/workflows/ci-cd.yml` comment now name the new folder. The line numbers in the R-033 evidence (`usage.ts:39-42`) were stale and are replaced by the function name. [universal-architecture.md](universal-architecture.md) names `P2P-AI-Web/TypeScript/` instead of `web/`.
- [production-readiness.md](production-readiness.md) and the root `STATUS.md` still called PR #37 open; it was merged on 2026-11-08 at 01:58 UTC. `STATUS.md`, the handoff log, also gets a 2026-11-09 entry: the pull requests merged in this round with their merge commits, and the audit results.

### Verification
- Relative link check over every tracked Markdown file: 0 broken links in 202 files. Every page under `docs/` except the `policies/` templates (indexed through [policies/README.md](policies/README.md)) is linked from the index.
- `git grep -nE '(^|[^A-Za-z0-9_./-])web/(src|package|Dockerfile|next\.config)' -- docs .github` finds nothing outside the changelog and security logs, which keep their history. Every new path exists in `P2P-AI-Web/TypeScript/`.
- Final audit of main `8f528fd` (after #83): `scripts/check-dockerfile-pins.py` 17 Dockerfiles, 0 violations; `scripts/compose-hardening-check.py --placeholders` 0 failed for every profile set; every Compose build and bind path exists (only `deploy/peer-node/gateway/`, which `setup.sh` creates, is absent in a fresh checkout); no merge markers. All component suites pass on `52019f6` (the same code; #83 changed only images and docs), except C++, which cannot fetch its dependencies in the cloud runner.

## 2026-11-09 - Fixable HIGH image findings fixed (snapshot upgrade, no pip or npm in the runtimes)

### Changed
- `deploy/apt-install-pinned.sh` runs `apt-get upgrade` from the same `APT_SNAPSHOT` date before it installs anything, so the base image's own packages get the archive's fixes up to that date and stay pinned and reproducible. Called with no packages, it only upgrades. Documented in [files/os-package-pinning.md](files/os-package-pinning.md).
- The snapshot moved to `20261109T000000Z` in every Dockerfile, a date with the fixed apt (CVE-2026-109518).
- `deploy/Dockerfile.node.python`, `deploy/Dockerfile.node.typescript` and `deploy/Dockerfile.sandbox` (which install no packages) call the script in upgrade-only mode; they declare `ARG APT_SNAPSHOT` like the others.
- `deploy/Dockerfile.gateway.python`, `deploy/Dockerfile.node.python` and `deploy/Dockerfile.sandbox` uninstall pip after the hash-locked install; `deploy/Dockerfile.gateway.typescript` and `deploy/Dockerfile.node.typescript` delete npm, npx, corepack and yarn from the runtime stage.
- [files/image-vulnerability-review.md](files/image-vulnerability-review.md): rescan results (no fixable HIGH or CRITICAL finding in any of the 15 images), the fixable table records each fix and the version after it, the sandbox image is in the unfixed entries, and the KEV catalog was read again.
- [features/release-process.md](features/release-process.md) section 4.1: new step 5, move the base image digests at each release (the snapshot does not update packages inside the Alpine and language base images).
- [commands/probe-platform.md](commands/probe-platform.md): the sandbox and Go node images also have no pip or npm, so their capability records have no `tools` field.
- [MASTER-TODO.md](MASTER-TODO.md) section 9: "Fix the fixable HIGH image findings before the first release" ticked.

### Verification
- Maintainer's PC (Windows, Docker Desktop), 2026-11-09 04:00 to 04:12 UTC, PR #83 head `ecdc148` on main `d8e2be9`, `APT_SNAPSHOT=20261109T000000Z`:
  - static: `check-dockerfile-pins.py` 17 Dockerfiles, 0 violations; its 12 unit tests pass (Python 3.12).
  - builds: all 17 images (15 release, node and sandbox images plus `gateway-dev` and `node-dev`) build.
  - apt: in all 11 apt-based images the snapshot settings are gone (`CONFIG-RESTORED`) and the package list is written; apt is 3.2.1ubuntu0.1 (Ubuntu), 3.0.4 (Debian 13) and 2.6.2 (Debian 12), zlib1g in the Debian 13 images is 1:1.3.dfsg+really1.3.1-1+deb13u1.
  - package managers: pip is gone and `import p2p_gateway` / `import p2pnode` work in the Python images; pip is gone in the sandbox and `venv`, `socket` and the runner are there; npm and npx are gone and `node --version` works in the TypeScript images and the Go node image.
  - run: Go, Rust, C++, Python and TypeScript nodes through `deploy/compose.yml` with the smoke test, 32/32 each; the Go node with `--profile sandbox`, `GATEWAY_EXEC=all` and `SMOKE_SANDBOX=1`, 41/41 (including the 8 sandbox checks); the Python, Rust, TypeScript and Go gateways answer `/health`; the C++ runtime image runs `test_runtime` and `smoke`; the `stage` and `tools` images pass their library and tool checks.
  - trivy 0.76.1 on 15 images: 0 fixable HIGH or CRITICAL findings (before: 2 per Ubuntu image, 9 per Python image, 12 per TypeScript image); the same 19 unfixed IDs; no CISA KEV match (catalog 2026.11.06, read again 04:20 UTC). Details in [files/image-vulnerability-review.md](files/image-vulnerability-review.md).
  - cleanup: no container, image or volume of the run left behind.
- Main `52019f6` (PR #82, test files and the test-tools image only) was merged in after the run; the merge touched no file this change tests.

## 2026-11-09 - Sandbox runner and `POST /v1/runs` (platform roadmap phase 3)

### Added
- `p2psandbox` (`P2P-AI-Nodes/Go/cmd/p2psandbox`, package `internal/sandbox`, Linux only): a runner that serves gateway-signed `run_job` commands on a Unix socket, one job at a time. It verifies each envelope itself (gateway id, TTL, clock skew, Ed25519 signature, its own replay cache), writes the job's files into a fresh workspace, runs each step as an `argv` array with no shell and a clean environment, and returns evidence for every step (argv, exit code, signal, duration, stdout and stderr with caps, `timed_out`) plus an optional ZIP of collected files with its SHA-256. It refuses to start as root, when it is not PID 1, or when its namespace has a network interface other than `lo`. After each job it kills every leftover process and checks that its socket was not replaced (exit 3 if it was). Documented in [commands/p2psandbox.md](commands/p2psandbox.md).
- `deploy/Dockerfile.sandbox` and a `sandbox` service (profile `sandbox`) in `deploy/compose.yml`: `network_mode: none`, read-only root, `cap_drop: ALL`, `no-new-privileges`, UID 10002 (not the node's 10001), `pids_limit`, memory and CPU limits, size-bounded tmpfs workspace. The socket directory is a tmpfs volume the node mounts read-only. Documented in [configuration/deploy-compose.md](configuration/deploy-compose.md) (new page for the whole file).
- Go node: `sandbox_socket` (`P2P_NODE_SANDBOX_SOCKET` in the entrypoint). With it set, the node applies its own origin policy to `run_job`, forwards the signed envelope unchanged to the runner, relays the evidence, and adds a `sandbox` record (runner version, `network`, limits, platform) to its capabilities. It re-checks the runner every 30 s and re-sends its capabilities when the runner comes or goes. Without it, `run_job` is refused. The other four node languages refuse `run_job`, and the entrypoint refuses the setting for them.
- Go gateway: `POST /v1/runs` (`GATEWAY_EXEC=off|admin|all`, default `off`, which answers 404). It validates the request against a strict schema (files, steps, env, collect, wall_s, stop_on_failure, requirements), picks an idle attached peer whose sandbox record says `network: "none"`, whose limits fit and whose `mode` serves the caller's origin, sends a signed `run_job`, re-validates the answer field by field, and stores the archive in the artifact registry under the caller's key (download at `/v1/artifacts/{id}/download`). New settings `GATEWAY_RUN_MAX_REQUEST_BYTES`, `GATEWAY_RUN_MAX_RESULT_BYTES`, `GATEWAY_RUN_MAX_CONCURRENT`; metrics class `runs`. Documented in [features/sandbox-runner.md](features/sandbox-runner.md) and `P2P-AI-Gateways/SPEC.md`.
- Run archives list every file as `{path, bytes, sha256}` (the file-reference shape workspace sync uses, so outputs can go into a workspace commit). The gateway opens the archive and checks every member against the list (no missing, extra, duplicate, non-regular or `..` members; sizes and digests must match; decompression bounded to 64 MiB).
- `deploy/smoke.py`: with `SMOKE_SANDBOX=1`, runs a job with a file and an archive, downloads the archive from the registry (or takes it inline when the registry refused it) and checks its contents, SHA-256 and file list, that the job has no network, cannot write the root filesystem and runs as `10002:10001`, that a timed-out step is killed and leaves no process behind, that a program the job writes can run from its workspace (the `/work` tmpfs is mounted with an explicit `exec`, since Docker's tmpfs default is `noexec`), and that a shell string is refused (400).

### Changed
- Admin GUI config wizard (`admin_ui.go` schema): lists `GATEWAY_EXEC`, `GATEWAY_RUN_MAX_REQUEST_BYTES`, `GATEWAY_RUN_MAX_RESULT_BYTES` and `GATEWAY_RUN_MAX_CONCURRENT` with their ranges.
- `P2P-AI-Nodes/spec/NODE-SPEC.md`: `run_job` in the command set (section 3.2), the `sandbox` capabilities record, and `sandbox_socket` in section 10.
- The gateway's slot handling is one function (`acquireSlots`) shared by inference and runs; `readBody` takes a limit. Runs read `wall_s` and `timeout_s` with the agent runs' `wholeIn` helper, so an explicit `null` is a 400 like any other non-number.
- `POST /v1/runs` follows the trust levels of PR #76: it takes `X-P2P-Trust` like chat, and a run goes only to a peer whose node meets the caller's level (the key's `min_trust`, raised by the header, never lowered). When only lower peers match, the answer is `503 no_eligible_node`. Documented in [features/gateway-trust-levels.md](features/gateway-trust-levels.md) item 7.
- CI: the Compose hardening check of `deploy/compose.yml` includes the `sandbox` profile ([commands/compose-hardening-check.md](commands/compose-hardening-check.md)).
- Docs: [platform-roadmap.md](platform-roadmap.md) phase 3, [MASTER-TODO.md](MASTER-TODO.md) section 11, [commands/node-entrypoint.md](commands/node-entrypoint.md), [features/gateway-metrics.md](features/gateway-metrics.md), [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md) (D10) and the docs index.

### Verification
- Go gateway: `go vet ./...` and `go test -race ./...` pass. New `runs_test.go`: configuration limits, 33 hostile requests (shell strings, `..` and absolute paths, reserved and `LD_*` variables, oversized lists, unknown keys), the sandbox record parser (a record with a network is dropped), peer answers re-validated (foreign job id, wrong step count, bad hash, oversized output, unknown fields dropped), and end to end over the real attachment protocol (inline fallback, registry storage and download, a foreign key gets 404, 413 without a run, requirements, foreign evidence 502, busy 503, `ADMIN_ONLY` peers, the three `GATEWAY_EXEC` modes).
- Go gateway, `TestRunsTrustLevels`: a trusted key on a trusted peer runs; the header raised to `private` gets `no_eligible_node`; `public` cannot lower the level; bad headers (`secret`, `PRIVATE`, a repeated value) get 400 without echoing the value; a private key gets `no_eligible_node`; after an admin lowers the peer to `public`, the trusted key gets `no_eligible_node` and a public key runs. The peer sees a `run_job` only for the runs that were allowed. 4 mutation checks (no filter, the level always `public`, a bad header accepted, `no_eligible_node` replaced by `no_capacity`) each fail the test.
- Go node: `go vet ./...` and `go test -race ./...` pass. `internal/sandbox`: hostile job specs, evidence and archives, the clean environment, process-group kill at a timeout, output caps, symlink escapes during collection, archive limits, envelope checks (replay, foreign key, foreign gateway id, tampered payload, other command types), one job at a time, the info record, the socket-replacement stop, and the network check. `internal/node`: forwarding and relaying, refusal without a runner, origin policy before forwarding, one job at a time, five runner failures that fail closed, an unreachable runner, the configuration check and the capabilities record following the runner.
- `deploy/node-native-entrypoint.sh` run by hand: `sandbox_socket` is written for the Go node; a bad path or another language exits 2. `docker compose -f deploy/compose.yml config` passes with and without the `sandbox` profile.
- Docker in the cloud Linux container (2026-11-08, Docker 29.9.2, cgroup v1): images built from the repository's Dockerfiles with the same pinned base-image digests pulled from `mirror.gcr.io`, and dependencies supplied offline (Go modules and the hash-pinned Python wheels copied in; the Go node image's `apk add` line left out, which the static binary does not need and which main has since removed (PR #66)). `deploy/compose.yml` with `--profile sandbox --profile test`, `NODE_LANG=go`, `GATEWAY_EXEC=all`, `SMOKE_SANDBOX=1`: smoke 41/41 on 2026-11-09 after main 0f22627 was merged in (the 32 base checks plus 9 sandbox checks; 24/24 on the first head, before main added its streaming checks). The workspace `exec` check is new: the first run of the phase 4 dev-core image showed that a compiled program could not run, because Docker mounts a tmpfs `noexec` unless `exec` is written out. Without the sandbox profile: 32/32 for the Go and the Python node, 37/37 for each with node approval on. The runner image exits 2 when started with a network. `scripts/compose-hardening-check.py --running`: every container passes, and the sandbox has seccomp filter mode and `no_new_privs` active. A run by hand stored its archive in the registry, listed both files with the right digests, and the download matched the SHA-256.
- `scripts/check-dockerfile-pins.py` (PR #66): `deploy/Dockerfile.sandbox` passes unchanged (digest-pinned bases, no OS packages installed).
- Docker on the maintainer's PC, 2026-11-09 03:30 to 03:43 UTC, on `987de8e` (the head with main `dbcbeb7` and the trust filter): `scripts/p2p.py docker-p2p --model llama3.2:1b` with the Python node 233 PASS / 0 FAIL and with the Go node 233 PASS / 0 FAIL (each: smoke 31/31 twice, compose smoke 21/21, outage phases 8/8 and 19/19 twice, network isolation 14/14 and ingress 17/17 in all four phases). An earlier run on `77023c1` passed for Python; its Go run could not download the model (a network problem on the PC). Main `02c3921` (#81, with its own PC run) was merged on top and checked in the cloud: Go tests, sandbox smoke 41/41, compose 32/32 and 37/37 for both nodes, with the Go node on #81's `node:22-alpine` base.

## 2026-11-09 - Agent runs follow trust levels (Go gateway)

### Changed
- Agent runs (`/v1/agents/runs`, [features/agent-runs.md](features/agent-runs.md#trust-levels)) keep the trust level of the request that started them: the key's `min_trust`, raised by `X-P2P-Trust` (an unknown or repeated header is a 400). The run shows it as `trust`. Every model call and every tool call of the run goes only to nodes at or above the stricter of that level and the key's current one. With no such node the run fails with `no_eligible_node`, and a tool call on a copy whose node is below the level is refused with `no_eligible_node` before the node sees it. Agent run jobs show the level like other jobs.
- [features/gateway-trust-levels.md](features/gateway-trust-levels.md): agent runs in "How it works", the threat table and the tests.

### Verification
- `TestAgentRunTrust` (the key's level kept and not lowered by a header, a bad header refused and not echoed, a raising header failing closed before the model or the node sees anything, a node lowered during a run refusing the next tool call and model call, calls flowing again after raising) and `TestAgentRunTrustLevel` (the stricter of the stored and current levels; an unknown stored level counts as private). `go test -race ./internal/gateway -run 'AgentRun|Trust'` passes. Mutation check: 8 of 8 mutants of the new code fail the tests.

## 2026-11-09 - Go gateway: model catalog (#75) merged into the trust-level branch; provisioning follows the request's level

### Changed
- Main `0f22627` (#75 model catalog, #65 Windows node installer, #84) merged into PR #76's branch. In the Go gateway, the catalog checks and the trust filter now apply together: `GET /v1/models` and `/api/tags` drop nodes below the key's level first, then nodes out of service or holding another digest; embeddings answer 404 for a model outside the catalog before the trust check; `POST /v1/admin/scheduler/explain` keeps its `trust` field; the new `GET /v1/admin/models/catalog` route is kept.
- Automatic provisioning (`GATEWAY_MODEL_AUTO_PROVISION`) asks only a node at or above the request's required level to load a missing catalog model (`provision(model, trust)`, `pickProvisionTarget(..., minTrust, ...)`). Before, a private request could start a download onto a trusted node that could never serve it. With no node at the level the request gets `503 no_capacity` and nothing is loaded ([features/model-catalog.md](features/model-catalog.md), [features/gateway-trust-levels.md](features/gateway-trust-levels.md)).

### Verification
- `go vet ./...` and `go test -race -count=1 ./...` pass in `P2P-AI-Gateways/Go` on the merged tree.
- New `TestTrustAutoProvision`: a private request gets `no_capacity` and sends no `load_model`; a trusted request provisions the trusted node and is then served; a private request afterwards gets `no_eligible_node`; one load in all. Removing the trust check in `pickProvisionTarget` makes it fail (mutation check).
- Conformance suite 118/118 on all four gateways; `check-dockerfile-pins.py` 16/0; `compose-hardening-check.py` 42/0; no broken relative links.
- Real binaries in the cloud container, not Docker, 2026-11-09 01:10 UTC, merged tree: the Go gateway and Go node built from it, `deploy/mock_ollama.py` on loopback, the node config as `deploy/node-native-entrypoint.sh` writes it (platform record from `deploy/probe-platform.sh`). `deploy/smoke.py`: 32/32 plain, 37/37 with `GATEWAY_NODE_REQUIRE_APPROVAL=true`, 32/32 with a catalog pinning the node's digest. With the catalog, live: a `min_trust: private` key gets 503 `no_eligible_node` and an empty `/v1/models`; a trusted key gets 200, and 503 with `X-P2P-Trust: private`; an unlisted model gets 404; `scheduler/explain` with `"trust":"private"` lists the node as excluded (`node trust trusted is below private`); `GET /v1/admin/models/catalog` is 200 for the admin and 403 for a user key. No generated secret appears in any log.
- Docker run on the maintainer's PC for all of PR #76 (web move, Go trust levels, conformance suite), 2026-11-09 00:50 to 01:03 UTC, on `60f67dd` (the head before this merge): `scripts/p2p.py docker-p2p --model llama3.2:1b` exit 0 with 233 PASS / 0 FAIL for both `--node-lang python` and `--node-lang go` (smoke 31/31, outage phases 8/8 and 19/19, network isolation 14/14 and ingress 17/17 per phase); approval-on compose with the Go node, 37/37; `docker compose build web` from `P2P-AI-Web/TypeScript`, exit 0. Projects and networks removed afterwards.

## 2026-11-08 - Go gateway: model lists, embeddings and admin pull follow the scheduler and the model catalog

### Changed
- `GET /v1/models`, `GET /v1/models/{id}`, `GET /api/tags`, `GET /api/ps` and `POST /api/show` now use the scheduler's node states ([features/gateway-scheduler.md](features/gateway-scheduler.md)). Offline, quarantined and drained nodes contribute no models. Busy nodes keep theirs, even at `GATEWAY_NODE_MAX_INFLIGHT`. The old "fewer than three failures" rule is replaced by the quarantine, so a node is listed again when its quarantine ends, the same moment routing uses it again.
- With `GATEWAY_MODEL_CATALOG_FILE`, the same lists show only catalog models that a node in service holds with the pinned digest. Embeddings answer 404 for models outside the catalog, like chat ([features/model-catalog.md](features/model-catalog.md), [features/gateway-api-routes.md](features/gateway-api-routes.md)).
- Admin `POST /api/pull` with a catalog: only catalog models (404 otherwise), and the pinned digest is always the one signed. A request without `digest` uses the pin, and a different `digest` gets 400.
- Admin `POST /api/pull` to attached peers marks each peer `provisioning` while it loads. A success counts as settling for automatic provisioning, and it clears an earlier refusal by that node for that digest.
- Automatic provisioning now sends `load_model` through the same helper as `/api/pull` (`nodeAttach.loadModel`). The duplicate helper was removed.
- `GET /v1/peers/capabilities` (from #49, merged into this branch with main `d7350fc`) follows the same rules: quarantined and drained peers are left out, under a catalog a peer lists only catalog models it holds with the pinned digest, and a model-limited key sees only its models. It used the old "fewer than three failures" rule, which no longer quarantines a node ([features/peer-capabilities.md](features/peer-capabilities.md)).

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go`. New `catalog_routes_test.go` (3 tests) covers:
  - lists that follow drain, clear, quarantine and the in-flight cap;
  - lists, `/api/show`, `/api/tags` and embeddings under a catalog, including an HTTP node that reports no digest and a swapped local digest;
  - pull under a catalog: unlisted model, a digest other than the pin, the pin used when none is given, `provisioning` during the load, settling afterwards, and the cleared refusal.
- `TestModelCatalogStaleNodeExpiry` now quarantines the node with three real failures.
- `TestModelListFollowsNodeState` and `TestModelListUnderCatalog` also check `GET /v1/peers/capabilities`; removing any of its three new filters (node state, catalog, key allow-list) makes them fail (3 of 3 mutation checks).
- Mutation checks: removing the catalog filter, the node-state filter, the embeddings catalog check, either pull catalog check, the provisioning mark or the settling note makes a test fail (8 of 8).
- Real binaries in the cloud build container, not Docker, 2026-11-08 (first on code `88a787f` with main `0793f93`, again on `7eacd7c` after main `d7350fc` was merged in). The Go gateway and the Go node were built from that commit; the mock Ollama of `deploy/mock_ollama.py` ran on loopback, and the node got a capability record from `deploy/probe-platform.sh` as the images do. Settings as in `deploy/compose.yml` with `GATEWAY_NODE_REQUIRE_APPROVAL=true`:
  - no catalog: `deploy/smoke.py` 23/23 on `88a787f`, 27/27 on `7eacd7c` (the smoke gained #49's capability checks);
  - a catalog pinning `mock-model:1b` to the digest the node serves, and a second model the node serves but the catalog leaves out: smoke 23/23 and 27/27, plus 11 checks. The second model is missing from `/v1/models` and `/api/tags` and gets 404 on `/v1/models/{id}`, `/api/show`, chat, embeddings and admin pull. A pull with a digest other than the pin gets 400. A pull without a digest signs the pin, the node loads it, and chat still works;
  - a pin the node does not hold (tag swap): the model is not listed, chat gets 503 `no_capacity`, and `POST /v1/admin/scheduler/explain` says the digest differs from the catalog;
  - none of the run's secrets appears in any process log.
- Docker run on the maintainer's PC, 2026-11-09 00:38 to 00:44 UTC, head `0a4ba3d` (main `3edd974` merged in), `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang python` with no catalog: exit 0, 233 PASS and 0 FAIL (smoke 31/31 before and after the outage phases, compose smoke 21/21, provider-outage phases 8/8 and 19/19 twice, network isolation 24/24 in each phase); the run removed its own containers, volumes and networks. After the run main `625e45a` (#65, Windows installer files and docs only) and `a92fcee` (#84, compose mock and docs only) were merged in; `go test -race ./...` and the real-binary run (smoke 36/36 without and with a catalog, 19/19 driver checks) passed again on the `625e45a` merge `0634b4f`.

## 2026-11-08 - Go gateway model catalog: identity by SHA-256 digest, allow-listed sources, signed provisioning

### Added
- `GATEWAY_MODEL_CATALOG_FILE`: the operator's model allow-list ([files/model-catalog.md](files/model-catalog.md), [features/model-catalog.md](features/model-catalog.md)). Each model is pinned to a sha256 digest, and registry hosts are allow-listed (default `registry.ollama.ai` only). With it, unlisted models answer `404 model_not_found`, and a listed model is routed only to nodes that report the pinned digest: attached nodes, or the local Ollama through `/api/tags`. Nodes holding other content under the same tag are excluded, with the reason in the explain route. The attached-node dispatch re-checks the digest before sending a job. An entry's `vram_gb` sizes the model for the scheduler.
- `GATEWAY_MODEL_AUTO_PROVISION` (default `false`): for a catalog model marked `auto_provision` that no node holds, the gateway sends one approved attached node, chosen by the scheduler, a signed `load_model{model:{name,digest}}`. The node shows as `provisioning` meanwhile, and the client gets `503 model_provisioning` with `Retry-After: 15`. Limits: one load per node, 8 in total, a 10-minute back-off after a refusal, and a settling window after success so a second download is not started.
- `GET /v1/admin/models/catalog` (admin): the catalog and the provisioning in progress.
- `/metrics` (Go gateway): `p2p_gateway_scheduler_nodes{state}`, `p2p_gateway_scheduler_device_memory_gb{kind=total|reserved}`, `p2p_gateway_scheduler_quarantines_total`, `p2p_gateway_scheduler_idle_unloads_total` and `p2p_gateway_model_provisioning`. The labels are a fixed set, with no node or model names ([features/gateway-metrics.md](features/gateway-metrics.md)).
- `ModelCatalog.PinnedDigest(name)`: a hook for other routes (for example admin `POST /api/pull`) to check the allow-list before signing a `load_model`.
- The root `docker-compose.yml` passes both variables through.
- The admin GUI config wizard (`configSchema` in `admin_ui.go`) lists both settings. Start-up still checks the file and that auto-provisioning has a catalog and `GATEWAY_NODE_LISTEN`.

### Changed
- `RefreshLocal` also records the local Ollama's model digests.

### Verification
- `go vet ./...` and `go test -race ./...` pass (run 3 times). New `models_catalog_test.go` (8 tests): 19 malformed or hostile catalogs refused (unknown field, short or MD5-length digest, URL, port, `..`, a source not in the list, an IP source, duplicates, ranges, trailing data, types), plus more than 1024 models; file checks (missing, directory, world-writable, oversized), and an invalid catalog stops the gateway; config dependencies; the local Ollama served only while its digest matches, with 404 for unlisted models; HTTP nodes excluded; attached nodes with the right and the wrong digest, and the dispatch re-check; auto-provisioning (one signed `load_model` with the pinned digest, then routed; no auto-provision flag or switch means no load; a refusal backs off); the admin route.
- Mutation checks: dropping the scheduler's digest check, the dispatch re-check, or the refusal back-off makes a test fail.
- `TestSchedulerMetrics`: the new metrics show states, memory and the quarantine count, and no node name appears in the scrape.
- Docker run on the maintainer's PC: done 2026-11-09 on `0a4ba3d` (233 PASS / 0 FAIL); see the entry above.

## 2026-11-09 - Windows installer for the node and Node Manager

### Added
- `P2P-AI-Nodes/Python/packaging/windows/`: the recipe for a per-user Windows installer
  (`P2P-AI-Node-Setup-<version>.exe`) and a portable zip of the Node Manager and the Python node (GUI-PLAN phase 3,
  R-066, Windows part of R-001). `requirements-build.txt` pins every build and bundled package to an exact version
  with the SHA-256 of every published file; `p2p-node.spec` (PyInstaller, one folder) builds the windowed
  `p2p-node-manager.exe` and the console `p2pnode.exe`; `installer.iss` (Inno Setup 6) installs into
  `%LOCALAPPDATA%\Programs\P2P-AI Node` without an administrator prompt, adds Start menu entries, an optional
  sign-in entry (off by default), an Ollama check, and keeps the data folder on uninstall; `collect_notices.py`
  writes `THIRD-PARTY-NOTICES.txt` and a CycloneDX 1.6 SBOM; `smoke_frozen.py` checks the frozen programs end to
  end against a mock gateway before anything is signed; `build.ps1` runs the tests, freezes, optionally
  Authenticode-signs, packages and writes SHA-256 checksums in the release layout (`dist\<version>\windows\`,
  `dist\<version>\sbom\node-windows.cdx.json`). Docs: [features/node-windows-installer.md](features/node-windows-installer.md)
  (including how to verify a download), [commands/build-node-windows.md](commands/build-node-windows.md),
  [files/windows-installer-files.md](files/windows-installer-files.md).
- Node Manager `--log-file`: the manager's log (sign-ins, refusals, start/stop, config changes) goes to a rotating
  file (5 x 1 MiB). With no console (the installed build) it defaults to `<config folder>\logs\manager.log`.

### Changed
- Node Manager on Windows: the node now runs with its own hidden console instead of no console, so the tools it
  runs for hardware detection (`nvidia-smi`, PowerShell) no longer flash windows. A frozen manager starts the
  `p2pnode.exe` next to it (found by its own path, never PATH). SIGTERM (and SIGBREAK on Windows) stop the node
  before the manager exits. When a second copy is started without a console it shows a message box ("already
  running") instead of exiting silently. The dashboard and sign-in lines are flushed at once.
- Node Manager Stop on Windows is graceful: CTRL_BREAK_EVENT to the node's own process group (attaching briefly to
  the node's hidden console when the manager has none) instead of TerminateProcess, so a node with the NODE-SPEC
  section 11 shutdown fails its jobs over at once; hard stop only if the request cannot be delivered, kill after
  10 s as before. The frozen-build smoke test checks that the graceful request was delivered.
- [features/release-process.md](features/release-process.md) section 4.5: build the Windows node installer at the
  release tag and copy it into `dist/<version>/` before `release.py sign`, so the signed `SHA256SUMS` covers it.
- [features/node-manager.md](features/node-manager.md), [commands/p2pmanager.md](commands/p2pmanager.md),
  [MASTER-TODO.md](MASTER-TODO.md), [gui-roadmap.md](gui-roadmap.md), REQUIREMENTS_TRACEABILITY R-066, the node
  project's GUI-PLAN, changelog and security log, and the Python node README.

### Verification
- 95 Node Manager tests pass (7 new: frozen and source node command, rotating owner-only log file, default log
  file without a console, graceful stop on POSIX, the Windows stop-request paths, the Windows start flags). The build requirements install in a fresh venv with `--require-hashes --only-binary
  :all:` and `pip-audit` reports no known vulnerabilities (2026-11-08). The PyInstaller recipe was built and run on
  Linux: `smoke_frozen.py` ALL PASS (the frozen manager started the frozen node, which registered with the mock
  gateway; sign-in, page, log and stop worked), and it fails as it should when a bundled package is removed.
- Windows PC run (2026-11-09, head fa60f16, Python 3.12.0, Inno Setup 6.7.3 per user):
  `build.ps1` exit 0; pytest 433 passed, 8 skipped; frozen smoke 9/9 PASS (node registered, graceful stop delivered,
  exit 0); installer, portable zip and SBOM built (unsigned). Silent per-user install exit 0 (programs, notices,
  licence, Start menu shortcut and data folder present, no autostart value); smoke test on the installed copy 9/9
  PASS; silent uninstall exit 0 (program folder, shortcut and uninstall entry removed, data folder kept, no node
  process left). The tray icon itself has not yet been looked at on a desktop.
- Fixed during the first Windows run: `build.ps1` passed the icon code as two arguments (inside `@(...)` the comma
  binds tighter than `+`); it is now built in a variable.

## 2026-11-08 - Restart and key-rotation Docker test

### Added
- `scripts/p2p.py docker-restart [--node-lang L] [--no-build] [--keep] [--report FILE] [--logs DIR]`, with `deploy/compose.restart.yml` and `deploy/smoke_restart.py`. See [commands/p2p-docker-restart.md](commands/p2p-docker-restart.md) and [configuration/compose-restart.md](configuration/compose-restart.md). The smoke runs once per phase and the runner changes the stack in between:
  - **Gateway restarted** with its volumes: the node attaches again under the same name (same identity, new session), the gateway's node key is unchanged, and a user key created before the restart still works.
  - **Gateway key rotated** (its node-signing seed deleted): the node, which still trusts the old key, refuses every job of the new gateway; requests get 5xx and nothing reaches its Ollama.
  - **Node restarted:** it reads the new gateway key, keeps its identity and serves again.
  - **Node key rotated** (its identity seed deleted): it is a new peer with another name, the old record goes offline and stays offline, and the new peer serves.
  - In every phase after the first, the mock Ollama's generation count must not have moved while the stack was changed, so no job is replayed across a restart.
- Suite F in [manual-test-procedure.md](manual-test-procedure.md); five runner tests in `scripts/test_p2p_runner.py`.

### Changed
- `deploy/Dockerfile.node` (test-tools image): copies `deploy/smoke_restart.py`.
- NEXT_TODO P0.2 restart and key-rotation items and MASTER-TODO section 2 "Restart and key-rotation tests": in progress ([~]) when added, done ([x]) after the PC run on all five node images (2026-11-09).

### Verification
- Docker in the cloud container, Python node, `--no-build`: all five phases passed (34 checks), and nothing was left behind.
- Natively (real Go gateway, mock and node as processes, same phases and steps): 34/34 with each of the five nodes (Python, Go, Rust, TypeScript, C++).
- Four mutants each fail the test, each in the phase meant to catch it: the gateway without `GATEWAY_STATE_FILE` (gateway restarted: the old user key gets 401), a gateway that makes a new node key at every start (gateway restarted), a Python node without the signature check (gateway key rotated: the jobs get 200 and reach Ollama), and a Python node that makes a new identity at every start (node restarted).
- PC run, 2026-11-09 03:46 to 03:58 UTC, on `5a4b6df` (`main` `02c3921`): 34/34 (all five phases) with each of the five node images in Docker, nothing left behind.

## 2026-11-08 - Negative Docker test: forged commands, rogue nodes and a stale node

### Added
- `scripts/p2p.py docker-negative [--node-lang L] [--no-build] [--keep] [--report FILE] [--logs DIR]`, with `deploy/compose.negative.yml`, `deploy/rogue_gateway.py` and `deploy/smoke_negative.py`. See [commands/p2p-docker-negative.md](commands/p2p-docker-negative.md) and [configuration/compose-negative.md](configuration/compose-negative.md).
  - **Node side:** the node under test attaches to a test-only rogue gateway that holds the key the node trusts. The node must stop at a hello from another gateway id and refuse 16 commands with the NODE-SPEC code: wrong key, changed payload, expired, from the future, lifetime over 300 s, another gateway id, short nonce, payload not base64, no `signature_hex` (`invalid_argument`), replay, the same replay with the nonce hex in upper case (`replay`, the PR #44 fix), a model it does not have, a malformed digest, a model it may not load, an unknown command type, a context over its limit. It must still serve two valid jobs, and only those may reach its Ollama.
  - **Gateway side:** the smoke acts as a rogue node. A hello without or with a wrong enrollment token, a peer id that is not the key's hash, an auth signed by another key, a replayed auth and a made-up session token are refused.
  - **Stale node:** a node that stops polling fails its job within the heartbeat timeout, is then shown offline, and the next request gets 503 at once. A model no node offers is refused.
- Suite E in [manual-test-procedure.md](manual-test-procedure.md); three runner tests in `scripts/test_p2p_runner.py`.

### Changed
- `scripts/p2p.py`: `docker-multi` and `docker-negative` share `isolated_project` and `isolated_teardown`, the per-run project, secrets, environment and cleanup.
- `deploy/Dockerfile.node` (test-tools image): copies the two new scripts and creates `/pub` owned by UID 10001 for the rogue's public key.

### Verification
- Natively (real Go gateway, rogue gateway, mock and node as processes): 35/35 with each of the five nodes (Python, Go, Rust, TypeScript, C++).
- Docker in the cloud container, Python node: 35/35, and nothing was left behind.
- After merging `main` `75aa79b` (PR #44) and adding the two cases above: Docker in the cloud container, Python node, 37/37, and the restart test 34/34, with nothing left behind; natively with the Python node 37/37. Two more mutants of the Python node fail it: a replay cache keyed on the received nonce text (the upper-case replay runs and reaches Ollama), and a missing `signature_hex` read as empty (the node then answers `bad_signature`).
- Nine mutants each fail the test: five in the Python node (no signature check, no replay cache, no expiry check, ignoring the hello's gateway id, no context limit) and four in the gateway (no enrollment token check, peer id not checked, reusable auth nonce, stale node held for the full job timeout).
- PC run, 2026-11-09 03:46 to 03:58 UTC, on `5a4b6df` (`main` `02c3921`): 37/37 with each of the five node images in Docker (Python, Go, Rust, TypeScript, C++), nothing left behind.

## 2026-11-09 - OS packages pinned to a dated archive snapshot; image vulnerability review

### Added
- [files/image-vulnerability-review.md](files/image-vulnerability-review.md): every HIGH and CRITICAL trivy finding in the 14 release and node images, with a decision for each. The 19 unfixed IDs (all in the four Debian-based images, none CISA KEV listed, EPSS at most 0.035) are accepted with the reason they are not reachable in these containers. The fixable ones (apt CVE-2026-109518 in every Debian/Ubuntu image, zlib1g in the Python images, pip's and npm's vendored packages) are listed with the planned fix; they already block a release through `release.py scan`.
- `deploy/apt-install-pinned.sh`: installs Debian and Ubuntu packages from `snapshot.debian.org` / `snapshot.ubuntu.com` at the `APT_SNAPSHOT` date, verifies them with the distribution keyring as usual, records every installed package in `/usr/share/p2p-ai/apt-packages.txt` and restores the base image's apt configuration. Documented in [files/os-package-pinning.md](files/os-package-pinning.md).
- `scripts/check-dockerfile-pins.py` and its 12 unit tests, run in the CI `security-scans` job: fails on an image without a digest (`FROM`, `COPY --from`, `RUN --mount from=`), apt outside the script, `apk add` without versions, pip without hashes, `npm install`, `curl | sh`, a missing snapshot date, and (for RPM bases such as Red Hat UBI) a `dnf`/`microdnf`/`yum` install without a full name-version-release or any `upgrade`. `--bump-snapshot` moves the date in every Dockerfile. Documented in [commands/check-dockerfile-pins.md](commands/check-dockerfile-pins.md).

### Changed
- The ten `apt-get` steps in `deploy/Dockerfile.gateway.{python,rust,typescript}`, `deploy/Dockerfile.node.{rust,cpp}` (build and runtime), `distributed-ai-model-network/Dockerfile` (builder and runtime) and `deploy/Dockerfile.stage` (build, stage and tools; the sharded test images) use the script with `ARG APT_SNAPSHOT=20261107T000000Z`. Ubuntu builds bind-mount the CA bundle of the digest-pinned `alpine:3.24` image for that step, because the Ubuntu snapshot service is HTTPS-only and the Ubuntu base has no CA certificates.
- `deploy/Dockerfile.node.go` no longer runs `apk add ca-certificates gcompat libgcc`: the node binary is static (`CGO_ENABLED=0`) and the Alpine base already has the CA bundle.
- [features/ci-security-scanning.md](features/ci-security-scanning.md): the limitation about unpinned OS packages now describes the snapshot and when to move it.
- [features/release-process.md](features/release-process.md): moving the snapshot date is step 4 of "Before testing", and the pin check and the two Compose files added since are in the G0 gates.
- [MASTER-TODO.md](MASTER-TODO.md) section 9: "Pin or otherwise control OS packages" and "Review unfixed HIGH/CRITICAL image findings" ticked.
- `scripts/test_check_dockerfile_pins.py`: the bump test reads and writes bytes, so it passes on Python 3.12 and on Windows (it used `Path.read_text(newline=)`, which needs Python 3.13).

### Removed
- The `p2p-ai-model-network/gateway/Dockerfile` exception in the checker (that Dockerfile was deleted with the legacy gateway).

### Verification
- Maintainer's PC (Windows, Docker Desktop), 2026-11-09 00:05 to 00:18 UTC, PR #66 head `6636130` on main `75aa79b`, `APT_SNAPSHOT=20261107T000000Z`:
  - static: `check-dockerfile-pins.py` 16 Dockerfiles, 0 violations; its 12 unit tests pass (Python 3.12).
  - builds: all 16 images (14 release and node images plus `gateway-dev` and `node-dev`) build. The apt and compile layers came from the BuildKit cache of a build of the same Dockerfiles at 23:28 UTC on 2026-11-08.
  - apt: in all 8 apt-based images the snapshot settings are gone (`CONFIG-RESTORED`), and `/usr/share/p2p-ai/apt-packages.txt` lists every package. The `gateway-rust` list has the same sha256 (`3e4dc5a9…`) as the two `--no-cache` probe builds earlier on 2026-11-08, so the same date gave the same versions.
  - run: Go, Rust and C++ nodes through `deploy/compose.yml` with the smoke test, 32/32 each; the Python, Rust, TypeScript and Go gateways answer `/health` through their own health-check tool; the C++ runtime image runs `test_runtime` and `smoke`; the `stage` and `tools` images resolve every shared library and have `openssl`, `python3` and the test binaries.
  - trivy 0.76.1 on 14 images: results in [files/image-vulnerability-review.md](files/image-vulnerability-review.md).
  - cleanup: no container, image, volume or network of the run left behind.

## 2026-11-09 - Compose mock Ollama answers /api/tags and /api/generate again

Found by the merge audit of main after the 2026-11-08 batch (two PRs that each passed on their own):
PR #44 taught the shared node-suite `OllamaHandler` three owner attributes (`sizes`, `chunk_delay`,
`hang`) after PR #52 rewrote the compose mock's owner class, which does not have them.

### Fixed
- `deploy/mock_ollama.py` (test only): `Mock` sets `sizes`, `chunk_delay` and `hang` with the defaults of
  the node suite's `MockOllama`. On main `3edd974`, `GET /api/tags` and a non-empty `POST /api/generate`
  raised `AttributeError` and dropped the connection, so anything in the `deploy/compose.yml` stack that
  reads `/api/tags` failed (for example the node's check on a signed `load_model`, so an admin `/api/pull`
  to the compose node answered `permission_denied`). `deploy/smoke.py` still passed because chat reads
  neither.

### Added
- `scripts/test_mock_ollama.py` (9 tests, no Docker): a drift check that parses `OllamaHandler` and
  `ComposeOllamaHandler` with `ast` and requires every attribute they read on their owner to exist on
  `Mock` (idea from the production-ready thread's version of the fix), a parity check against the node
  suite's `MockOllama`, and live calls to every route a node uses on a loopback port, including a 404 for
  an unknown route. Documented in [commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md).

### Verification
- `python3 -I scripts/test_mock_ollama.py`: 9 passed. With the old `deploy/mock_ollama.py`: 2 failures
  and 2 errors (the attribute checks list `chunk_delay`, `hang`, `sizes`). With the handler changed to read
  a new attribute: the drift check fails, naming it.
- Native run of the `deploy/compose.yml` topology on loopback (cloud Linux container, 2026-11-09): real Go
  gateway binary, `deploy/mock_ollama.py`, real Python node, `deploy/smoke.py` 32/32 with approval off and
  37/37 with approval on, no exception in the mock log. The same run on main `3edd974` also passes 32/32
  but the mock logs 22 `AttributeError`s on `/api/tags`.
- Cloud Docker with the fixed mock (production-ready thread, Python node image rebuilt with the fix):
  `p2p.py docker-negative` 37/37 and `docker-restart` 34/34, exit 0, nothing left behind.
- `python3 -m pytest -q` over `scripts/test_*.py`: all pass.

## 2026-11-08 - Durable agent runs with the read workspace tools in the Go gateway (slice E1)

### Added
- Go gateway: `/v1/agents/runs` ([features/agent-runs.md](features/agent-runs.md)), off unless `GATEWAY_AGENT_RUNS`. A model works on a project for several steps: the gateway calls the model, runs the workspace tools it asks for on the project's node copy, gives it the results and calls it again, until it answers without a tool call.
  - Routes: start (`POST /v1/agents/runs`, 202), list (the key's own runs), get (with the answer when completed), events (`…/events`, SSE with `Last-Event-ID` or `after` replay and a keep-alive every 15 s), cancel (`…/cancel`), tool calls and policy (`…/tools`).
  - States `queued`, `running`, `completed`, `failed` (with a code such as `max_steps`, `tool_call_limit`, `context_limit`, `deadline_exceeded`, `key_revoked`, `access_revoked`, `gateway_restarted`), `cancelled`.
  - Tools: only the read tools of the `fs-workspace` toolkit (`list_files`, `stat_file`, `read_file`, `search_text`), through the same runner as `POST /v1/projects/{id}/workspace/tools/{tool}`; write tools wait for approvals (slice E2).
  - Storage: `GATEWAY_WORKSPACE_DIR/agent-runs/` holds one record and one event log per run (owner-only); the prompt and tool results stay in memory. Finished runs are kept 7 days, at most 200 per key.
  - Limits: 2 active runs per key and 32 per gateway; 1-32 steps (default 8); a 10 s to 1 h deadline (default 10 min); 8 tool calls per step and 64 per run; 256 input messages and 256 KiB; a 2 MiB conversation within `GATEWAY_CONTEXT_BUDGET_TOKENS`; 48 KiB per tool result; a 64 KiB answer; 1024 events per run; 4 event streams per key and 64 per gateway.
- Compose pass-through of `GATEWAY_AGENT_RUNS` (default `false`) in `docker-compose.yml` and `deploy/gateway/compose.yml`, with a commented example in `deploy/gateway/.env.example`.
- The admin GUI's configuration wizard lists `GATEWAY_AGENT_RUNS`; `/metrics` counts the routes as the `agents` class.
- Docs: [features/agent-runs.md](features/agent-runs.md) (new); [configuration/docker-compose.md](configuration/docker-compose.md) and [configuration/gateway-compose.md](configuration/gateway-compose.md) rows; `P2P-AI-Gateways/SPEC.md` (configuration and route rows); the design record (D9 as built, slices E1 and E2); [MASTER-TODO.md](MASTER-TODO.md) section 4; mentions in [features/node-workspace-tools.md](features/node-workspace-tools.md), [features/projects-and-workspaces.md](features/projects-and-workspaces.md) and [features/node-workspace-sync.md](features/node-workspace-sync.md); docs index.

### Changed
- Go gateway: the workspace tool route and agent runs share one tool runner (`execWorkspaceTool`). The gateway's tool table now carries each tool's description and argument schema, which runs give the model.
- Go node tests: the tool host, workspace delta and workspace sync tests now run on Windows. The expected tool host environment includes `SystemRoot` there, the config test writes its path as JSON, the hostile-name delta cases skip names the file system cannot hold (they still fail the test on Linux), and the permission-bits check is skipped on Windows.

### Verification
- `go vet` and `go test ./...` pass for the Go gateway and the Go node; the agent run tests also pass with `-race -count=4`. `GOOS=windows go vet ./...` passes for both modules and the Go node tests build for Windows.
- 12 agent run test functions cover the end-to-end flow, every request check, the tool policy, every limit, cancellation, the deadline, gateway shutdown, access changes during a run (member removed, key deleted, quota used up, rate limit, busy project), the event stream and replay, restart handling and the stored-run cap.
- Mutation check: 112 mutants of the new code (limits, policy and access checks, storage, the stream, wiring); 109 fail the tests. The other 3 do not change behaviour (a context check that the next call repeats, and an id pattern check in front of a map lookup that already misses).
- Docker check on `docker-compose.yml` of this branch, in the cloud test container: the Go gateway and the Go node built from it (every service non-root, read-only root file system, all capabilities dropped, `no-new-privileges`), the node's tool host on the image's Node.js 22.23.4, and a test-only scripted mock model that proposes tool calls:
  - A run read `README.md` through the real tool host and answered from it in 2 steps with 1 tool call; the model saw the result marked `untrusted` after the gateway's system note. The event stream had the 9 expected events, and `Last-Event-ID: 3` replayed events 4-9 only. `GET …/tools` showed the policy and the call.
  - The project's viewer got 404 for the owner's run (read and cancel), and could start its own run with a read tool.
  - A `write_file` proposed by the model was refused (`policy_denied`) and no file was written; `../../etc/passwd` was refused (`invalid_arguments`); a model that never stopped calling tools failed with `max_steps` after 3 steps; a write tool at start got 400 `tool_not_allowed`.
  - Cancelling a run during a model call made the node close its Ollama stream (the mock counted the stream as aborted).
  - The run folder and files were `0700`/`0600`, owned by the gateway user; no record or event log held the prompt or the file text, and neither did the gateway or node logs.
  - The smoke passed 31/31 with agent runs on. A clean gateway restart failed an active run with `gateway_stopping`, and a `SIGKILL` and start failed one with `gateway_restarted`.
- `govulncheck` could not run (the vulnerability database at `vuln.go.dev` was not reachable from the cloud session); no module dependency was added.
- Maintainer's PC (Windows, Docker Desktop), 2026-11-09 03:14 to 03:21 UTC, PR #81 head `262d8e4` (main `dbcbeb7` merged in): the Windows node tests natively (`go test -count=1 -v -run "TestToolHostSupervision|TestMCPHostConfig|TestWorkspaceDelta|TestWorkspaceMaterializeReuseAndSwap" ./internal/node`) exit 0, all four pass. The Docker run is in the F3 entry below.

## 2026-11-08 - Go node image ships Node.js 22, so workspace tools work in the container (slice F3)

### Changed
- `deploy/Dockerfile.node.go`: the runtime stage is now the official `node:22-alpine` image (Node.js 22.23.4 on Alpine 3.24.4), pinned by digest, instead of `alpine:3.24`. npm, npx, corepack, yarn, the base image's entrypoint script and its unused `node` account are removed. The build installs no packages; the `gcompat` layer is gone because the node binary is static. The image grows from about 30 MB to about 250 MB. Workspace tools stay off until `P2P_NODE_MCP_NODE_PATH=/usr/local/bin/node`.
- The Go node's capability record (`P2P_NODE_PLATFORM=auto`) now lists the Node.js runtime (`javascript`, `node`, 22.23.4), without npm.

### Added
- Compose pass-through from `.env`, all off by default: `P2P_NODE_MCP_NODE_PATH` and `P2P_NODE_MCP_READ_ONLY` on the node in `docker-compose.yml` and `deploy/peer-node/compose.yml`; `GATEWAY_WORKSPACE_SYNC` and `GATEWAY_WORKSPACE_TOOLS` on the gateway in `docker-compose.yml` and `deploy/gateway/compose.yml`. Commented examples are in `deploy/peer-node/.env.example` and `deploy/gateway/.env.example`.
- Docs: [configuration/docker-compose.md](configuration/docker-compose.md), [configuration/peer-node-compose.md](configuration/peer-node-compose.md) and [configuration/gateway-compose.md](configuration/gateway-compose.md) rows; [features/node-workspace-tools.md](features/node-workspace-tools.md#in-a-container) (container setup, dependencies); [commands/node-entrypoint.md](commands/node-entrypoint.md); the design record (F3 as built); [MASTER-TODO.md](MASTER-TODO.md) section 4.

### Verification
- The image was built from `deploy/Dockerfile.node.go` itself, offline in the cloud test container, with only the two `FROM` lines pointed at the registry mirror (same digests). It runs as 10001, has Node.js v22.23.4, and has no npm, npx, corepack, yarn, `node_modules` or `node` account.
- Docker check on `docker-compose.yml` with this image, the Go gateway of main and a test-only mock Ollama (all containers non-root, read-only root file system, all capabilities dropped, `no-new-privileges`):
  - Defaults: the smoke (31 checks, with streaming, after merging main 2feddea) passed 31/31 through the Go node. Only `p2pnode` ran in the node container, and the log had no tool host line.
  - With the four settings set in `.env`, the tool host started on the image's Node.js (`fs-workspace 1.0.0 ready (Node.js v22.23.4, 8 tools ...)`), running as uid 10001 under `--permission`. A viewer read; a viewer's write got 403; an editor wrote; `../../etc/passwd` got 400. The delta committed the change as version 2, and the smoke passed 31/31 again.
  - With `P2P_NODE_MCP_READ_ONLY=1`, the list showed the four write tools as not available, an editor's write got 409 `tool_unavailable`, and reads worked.
  - After merging main 75aa79b (PR #44), all three runs were repeated with the same results (smoke 31/31 in both the default and the tool host run).
- `scripts/compose-hardening-check.py --placeholders` passed for `docker-compose.yml` (98/0), `deploy/peer-node/compose.yml` (28/0) and `deploy/gateway/compose.yml` (13/0); `scripts/test_compose_hardening_check.py` and `scripts/test_release.py` pass.
- CVE check, 2026-11-08: Node.js 22.23.4 is the newest 22.x release (a security release of 2026-10-20, per `nodejs.org/dist/index.json`). All 52 entries for 22.x in the Node.js security working group's core vulnerability index are patched in it. The Alpine packages were not checked live (the Alpine security database was not reachable from the cloud session); run `trivy image p2p-ai/node:go`.
- Maintainer's PC (Windows, Docker Desktop), 2026-11-09 03:14 to 03:21 UTC, PR #81 head `262d8e4` (main `dbcbeb7` merged in):
  - `python scripts/p2p.py docker-p2p --node-lang go --model llama3.2:1b`: exit 0, 233 PASS and 0 FAIL (smoke 31/31 twice, compose smoke 21/21, outage phases 8/8 and 19/19 twice, network isolation 14/14 and ingress 17/17 in all four phases).
  - Trivy 0.76.1 (pinned image) on the built `p2p-ai/node:go`, HIGH and CRITICAL: 0 findings in Alpine 3.24.4 (19 packages) and in the `p2pnode` Go binary.

## 2026-11-08 - Nodes: PR #44 run on the owner's Windows PC; three Rust tests made host-independent

### Fixed
- **Rust tests that failed only on Windows (test code only; the node is unchanged).**
  - `register_and_capabilities` probed the PC's GPU and got a different model list. The integration tests now set `P2P_NODE_GPU_PROBE=0` once, as the Go, C++ and TypeScript tests and CI already do.
  - `config_load_resolves_tls_paths_next_to_node_json` used `/abs/c.pem` as an absolute path. It has no drive letter, so it is not absolute on Windows; the test uses `C:\abs\c.pem` there.
  - `mutual_tls_requires_a_client_certificate` got `WSAECONNABORTED` (os error 10053) instead of the `certificate_required` alert. The test server closed with the client's request unread, so Windows sent a reset. It now shuts down its write side and drains at most 64 KiB before closing.

### Changed
- MASTER-TODO section 5: the Go, Rust, Python and TypeScript key file item is ticked. `docs/features/node-key-file.md`, `P2P-AI-Nodes/README.md` and the key file and Rust TLS entries in `docs/SECURITY-LOG.md` record the Windows run.

### Verification
- Owner's PC (Windows 11 build 26300, Docker Desktop 29.9.2 on WSL2), PR #44 head `3ed78e9`:
  - `p2p.py docker-p2p` with each node image: Python, Go, Rust, TypeScript and C++ all pass, 233 PASS and 0 FAIL each, cleanup ok, source not dirty.
  - Native Windows tests: Python 314 passed, 4 skipped; TypeScript 190 pass, 5 skipped, 0 fail; Go 84 pass, 1 skip. The Windows key file tests pass in all four languages.
  - Go: 4 tests fail on Windows (`TestToolHostSupervision`, `TestMCPHostConfig`, `TestWorkspaceDelta`, `TestWorkspaceMaterializeReuseAndSwap`). They fail the same way on main `2feddea` without this PR. They come from the workspace and MCP host work and are reported to that work stream.
- Rust on the PC at `e400e2a`, without `P2P_NODE_GPU_PROBE`: integration 26, keyfile 5, tls 10, unit 28, all pass. Before the fix, at `3ed78e9`, integration failed 1 (host GPU) and tls failed 2.
- Rust in the Linux sandbox at `e400e2a`: integration 26, keyfile 6, tls 10 (15 repeated runs, no flakes), unit 27; clippy `-D warnings` clean for Linux and `x86_64-pc-windows-gnu`; `cargo fmt --check` clean.

## 2026-11-08 - Nodes: signed command envelopes parsed the same way in all five nodes (NODE-SPEC 3.1)

### Fixed
- **Replay through re-cased hex (Go, TypeScript, Rust, C++).** The replay cache now keys on the decoded nonce, not on the `nonce_hex` text. Before, the same signed envelope with its nonce hex in upper case was accepted again. Python already keyed on bytes. Details: [features/node-command-envelopes.md](features/node-command-envelopes.md).
- **TTL difference overflow (Go, Rust, C++).** `expires - issued` is now computed without signed overflow. Before, `issued_at_unix = -2^63` made a debug Rust build panic, and in Go and C++ the wrapped difference passed the TTL check (the signature check still refused a forged envelope).
- **Go:** a missing or `null` envelope field is `invalid_argument`, as in the other nodes. Before, a missing `signature_hex` was `bad_signature` and a missing `gateway_id` was `untrusted_gateway`. Keys now match exactly, and CR/LF inside `payload_b64` is refused. A refused envelope that fails to decode keeps its `command_id` in the result.
- **Python and TypeScript:** times must be JSON integers. Before, `"1000"`, `true` and (Python) `1000.5` or (TypeScript) `null` were turned into times. Python refuses spaces inside hex and a non-string `gateway_id`. TypeScript refuses base64 without padding.
- **Python, TypeScript and C++:** `payload_b64` must be canonical base64 (zero padding bits). **C++:** a time above 2^63 - 1 is `invalid_argument` instead of wrapping.

### Added
- NODE-SPEC 3.1 lists the parsing rules: required fields under exact keys, strict types and encodings, the overflow-free TTL rule and the replay cache key.
- Shared vectors: a new `envelope_cases` key in `spec/vectors.json` with 42 cases, including three replay cases. It was patched in place and every other key is unchanged. `spec/gen_vectors.py` has the same block.
- Tests: the `envelope_cases` vectors in all five nodes. Go also has `TestEnvelopeFieldsRequired` and `TestMalformedEnvelopeRefusedWithItsCommandID`, and the Go mock gateway a `RawQueue` for malformed envelopes.
- `docs/features/node-command-envelopes.md`; rows in `docs/README.md` and `P2P-AI-Nodes/README.md`; a section in `P2P-AI-Nodes/docs/FEATURES.md`.

### Verification
- Before the fix, on the code of the previous commit, the 42 shared cases failed: Go 18, Python 10, TypeScript 10, C++ 6 and Rust 4 (two of them overflow panics). Python passed the three replay cases.
- After the fix:
  - Python `pytest`: 428 passed, 5 skipped.
  - TypeScript `npm test`: 193 tests, 189 pass, 4 skipped.
  - Go: `go test -race ./...` ok; `GOOS=windows go vet` and `GOOS=darwin go build` ok.
  - Rust `cargo test`: unit 26, keyfile 6, tls 10, integration 25. clippy `-D warnings` clean for Linux and `x86_64-pc-windows-gnu`; `cargo fmt --check` clean.
  - C++ `p2pnode_tests`: 53/53 without TLS, 59/59 with OpenSSL. g++ `-Werror` and MinGW `-fsyntax-only` clean for `crypto.cpp`.
- Mutation checks: Go tests fail when the missing-field check or the `command_id` echo is removed.

## 2026-11-08 - Nodes: owner-only identity key file in the Go, Rust, Python and TypeScript nodes (NODE-SPEC 2.1)

### Added
- NODE-SPEC section 2.1 "Identity key file": the C++ node's rules, now followed by all five nodes. Details: [features/node-key-file.md](features/node-key-file.md).
  - **Create:** POSIX `open(O_CREAT|O_EXCL|O_NOFOLLOW, 0600)` and fsync. Windows `CreateFileW(CREATE_NEW)` with the protected DACL `D:P(A;;FA;;;<user SID>)(A;;FA;;;SY)`, write-through and flush.
  - **Load:** one fd or handle for every check and the read. POSIX opens with `O_NOFOLLOW|O_NONBLOCK` and needs a regular file. Windows opens with `FILE_FLAG_OPEN_REPARSE_POINT` and refuses directories and reparse points.
  - **Unsafe permissions:** a group or other bit (POSIX), or an allow ACE for anyone but this user, SYSTEM or Administrators (Windows). The file is tightened with a warning to rotate the key when this account owns it, and refused otherwise.
  - **Content:** 64 hex characters, trailing whitespace ignored, at most 256 bytes. Any key file error stops the node with exit code 2.
- New modules: Python `p2pnode/keyfile.py` (`ctypes` on Windows), Go `internal/node/keyfile.go`, `keyfile_unix.go`, `keyfile_windows.go` (`syscall` and `advapi32`), Rust `src/keyfile.rs` (`libc` on Unix, `kernel32` and `advapi32` on Windows), TypeScript `src/keyfile.ts` (on Windows: fixed Windows PowerShell 5.1 scripts with .NET `FileSecurity`, since Node.js has no Win32 security API).
- Tests that mirror the C++ cases: strict parsing, 0600 under umask 022, tightening of a 0644 file, refusal of a file another user owns (root only), bad contents, a directory, a dangling symlink (the target is never created), a FIFO (never blocks) and a missing parent folder. Windows tests: owner-only ACL after creation, tightening after `icacls /grant *S-1-1-0:R`, and refusal of a directory, bad contents and a symlink. TypeScript also tests the ACL report parser and its fail-closed cases.

### Changed
- `Identity.load_or_create` (Python), `LoadOrCreateIdentity` (Go), `Identity::load_or_create` (Rust) and `Identity.loadOrCreate` (TypeScript) use the new modules and wipe the seed buffer after use. The Python and TypeScript CLIs print `config error:` and exit 2 on a key file error; Go and Rust print `init error:` and exit 2.
- Rust: `libc` 0.2.191 is now a direct dependency on Unix. It was already in `Cargo.lock` through `ring` and `getrandom`.
- MASTER-TODO section 5: the key file item notes that code and POSIX tests are done; it is ticked after the Windows tests pass on the PC. `P2P-AI-Nodes/README.md`, `P2P-AI-Nodes/docs/FEATURES.md`, `docs/production-readiness.md` and `docs/features/node-windows-hardening.md` describe the new rules.

### Verification
- Python `pytest`: 386 passed, 5 skipped (3 Windows-only, 2 that need real Ollama or Windows). The root-only test ran (the sandbox runs as root).
- TypeScript `npm test`: 151 tests, 147 pass, 4 skipped (3 Windows-only).
- Go: `go test -race ./...` ok; `GOOS=windows go vet` and `GOOS=windows go test -c ./internal/node` ok; `GOOS=darwin go build` ok; gofmt clean.
- Rust `cargo test`: unit 25, keyfile 6, tls 10, integration 25. clippy `-D warnings` clean for Linux and `x86_64-pc-windows-gnu`; `cargo fmt --check` clean. `cargo audit --no-fetch` (RustSec database 309392b, 2026-11-06, 1422 advisories): 0 vulnerabilities and 0 warnings in 139 crates.
- The Windows tests were built but not run in the Linux sandbox. They run on the owner's PC with PR #44's Windows run.

## 2026-11-08 - Nodes: graceful shutdown, cancellation, retry and reconnect (NODE-SPEC 11, all five languages)

### Added
- NODE-SPEC section 11 "Lifecycle". It is the same in the Python, TypeScript, Go, Rust and C++ nodes. Details: [features/node-lifecycle.md](features/node-lifecycle.md).
  - **Reconnect:** jittered backoff `b × (0.5 + r ÷ 2)`, with `b` from 1 s doubling to 60 s.
  - **Retry:** terminal job events (`completed`, `error`) and command results get at most 3 attempts, 0.5 s and then 1 s apart. A retry happens only after a network error, 429 or 5xx, and never during shutdown.
  - **Cancellation:** checked before the Ollama call and after every chunk.
  - **Shutdown:** on SIGINT or SIGTERM (Windows: Ctrl+C or Ctrl+Break), heartbeats stop, the status server closes and new jobs are refused with `unavailable`. Running jobs end with `error{unavailable, "node shutting down"}`. The node waits at most 5 s, then exits with code 0. A job stuck before Ollama's first chunk is abandoned, not joined.
- New module per language: `p2pnode/lifecycle.py`, `src/lifecycle.ts`, `internal/node/lifecycle.go`, `src/lifecycle.rs` (with the signal hook: C `signal()` on Unix, `SetConsoleCtrlHandler` on Windows), `src/lifecycle.cpp`.
- Shared vectors: a new `backoff` key in `spec/vectors.json` with 9 delay, 5 doubling and 16 retry status cases, plus the constants. It was patched in place and the other keys are unchanged. `spec/gen_vectors.py` has the same block.
- Tests in every language: the `backoff` vectors and `send_with_retry` (bounded, final on 4xx, no retry while stopping). Integration tests with a slow-streaming and a hanging mock Ollama, and a mock gateway that fails on purpose, cover four cases:
  - `cancel_job` ends a running job with `cancelled`.
  - Shutdown ends a running job with `unavailable`, sends no further heartbeat, closes the status server and refuses a late `run_inference`.
  - A job stuck in Ollama is abandoned after the grace period.
  - Terminal events and results are retried at most 3 times, and a 404 is final.

### Changed
- Executors keep a stop code per job (`cancelled` or `unavailable`) in place of a cancelled flag.
- The CLIs install SIGBREAK where the runtime has it (Python, C++; TypeScript also SIGHUP on Windows, for a closed console). When jobs had to be abandoned, they exit at once: Python `os._exit`, Rust `process::exit`, C++ `std::_Exit`.
- The Rust and C++ nodes also wait at most the grace period for a background `auto_load` before they join its thread.
- MASTER-TODO section 5 and `NEXT_TODO.md` P1.3: the lifecycle item is done. New MASTER-TODO item: a graceful stop from the Node Manager on Windows (today `TerminateProcess`). `P2P-AI-Nodes/README.md` has a lifecycle row and `P2P-AI-Nodes/docs/FEATURES.md` a Lifecycle section.

### Verification
- Python `pytest`: 379 passed, 2 skipped.
- TypeScript `npm test`: 141 tests, 140 pass, 1 skipped.
- Go: `go test -race ./...` ok; `GOOS=windows go vet` and `GOOS=darwin go build` ok; gofmt clean.
- Rust `cargo test`: unit 25, integration 25, tls 10. clippy `-D warnings` clean for Linux and `x86_64-pc-windows-gnu`.
- C++ `p2pnode_tests` (built by hand with g++): 52/52 without TLS and 58/58 with OpenSSL. g++ `-Werror` and MinGW `-fsyntax-only` are clean for the changed files.

## 2026-11-08 - Nodes: resource admission, refuse gateway overcommit (all five languages)

### Added
- NODE-SPEC section 4 "Resource admission" and section 8.2 "RAM use". Every node reads its own RAM use and free memory when a command is authorized: `/proc/meminfo` on Linux (strict line grammar, 64 KiB cap), `vm_stat` on macOS, `GlobalMemoryStatusEx` on Windows. Details: [features/node-resource-admission.md](features/node-resource-admission.md).
- `load_model` is refused with `overloaded` when GPU, CPU or RAM use or GPU temperature is above its limit, and with `insufficient_memory` when the model's size in the node's own Ollama `/api/tags` is bigger than free RAM (capped at `hardware.ram_gb`) plus the live free VRAM of CUDA and ROCm GPUs. Both checks apply only to a model that is not loaded yet. Both reach the gateway as `resource_exhausted`.
- Config `max_ram_util_pct` (number 1-100, default 95; 100 turns the RAM use check off) in all five nodes, `spec/node.example.json`, the Python Tkinter GUI and the Node Manager settings form (17 editable keys now). Docker: `P2P_NODE_MAX_RAM_UTIL_PCT` in `deploy/node-native-entrypoint.sh`; default 95 in `deploy/peer-node/compose.yml`, 100 in the development stacks (`docker-compose.yml`, `deploy/compose.yml`).
- Shared vectors (`spec/vectors.json`): 20 new `policy` cases (51 in all) and a new `meminfo` key (13 `/proc/meminfo`, 10 `vm_stat` and 9 reading cases). The vectors were patched in place, not regenerated; every other key is unchanged. `spec/gen_vectors.py` has the same cases.
- An integration test per language (`resource_admission_refuses_overcommit` and equivalents) against the mock Ollama: a model bigger than the node's memory is refused as `resource_exhausted`, a model that fits loads, and a node with a 1% RAM limit refuses a new load and a job but still accepts a repeated load of a model that is already loaded.

### Changed
- `run_inference` `overloaded` now also covers RAM use. Node integration tests set `max_ram_util_pct: 100`, as they already do for CPU, so a busy test machine does not trip the policy.
- `docs/features/node-output-token-cap.md`: corrected the `null` note (Go, Rust and C++ keep the default for a `null` value; Python and TypeScript refuse it).
- MASTER-TODO section 5 and `NEXT_TODO.md` P1.3: the local policy item is done. `P2P-AI-Nodes/README.md` feature table has a resource admission row.

### Verification
- Python `pytest` 342 passed / 2 skipped; TypeScript `npm test` 133 pass / 1 skip; Go `go test ./...` ok, `GOOS=windows go vet` and `GOOS=darwin go build` ok; Rust `cargo test` unit 23, integration 21, tls 10, clippy `-D warnings` clean for Linux and `x86_64-pc-windows-gnu`; C++ `p2pnode_tests` 46/46 without TLS and 52/52 with OpenSSL (built by hand with g++), MinGW `-fsyntax-only` clean for the changed files.

## 2026-11-08 - Rust node: gateway CA file, client certificate (mTLS) and pin

### Added
- Rust node `tls{ca_file, client_cert_file, client_key_file, pin_sha256}` (NODE-SPEC section 10), with the same meaning as in the Go, Python, TypeScript and C++ nodes. New module `P2P-AI-Nodes/Rust/src/tls.rs` builds a rustls client config: `ca_file` replaces the Mozilla roots, a client certificate enables mTLS (the key may sit in the certificate file), and the pin is checked after the WebPKI chain and host-name check. Details: [features/node-gateway-tls.md](features/node-gateway-tls.md).
- `P2P-AI-Nodes/Rust/tests/tls.rs`: 10 tests against a local rustls gateway with a CA and certificates generated per run (`rcgen`, dev only): private CA trusted, built-in roots and a wrong CA refused, host-name mismatch refused, pin match and mismatch, a correct pin on an untrusted chain refused, mTLS required (no certificate, rogue CA, separate and combined key files), bad files, config rules and path resolution.

### Changed
- The Rust config loader no longer rejects `tls.*`. It refuses non-string values, a malformed pin, a key without a certificate and TLS settings on an `http://` gateway; relative paths resolve next to `node.json`. Unreadable or empty PEM files and a key that does not match its certificate stop the node at start.
- Rust HTTP clients never follow redirects (`redirects(0)`; ureq followed up to 5 before), and a 3xx answer is an error instead of a response body. New integration test `http_client_never_follows_redirects` (gateway, stream and Ollama clients; the redirect target is never hit).
- `P2P-AI-Nodes/Rust/Cargo.toml`: `rustls` 0.23 (ring, std, tls12, logging, the features ureq already used) and `webpki-roots` 1 are direct dependencies now; `rcgen` 0.14 is a dev dependency.
- Docs: the node feature table in `P2P-AI-Nodes/README.md` (Rust mTLS/CA/pin and `/status` rows), `P2P-AI-Nodes/Rust/README.md`, MASTER-TODO section 5, `NEXT_TODO.md`, `STATUS.md` and `REQUIREMENTS_TRACEABILITY.md` (R-010, R-051). The TLS feature page now covers C++ and Rust, and its example `node.json` is valid JSON again.

### Verification
- Rust `cargo test`: unit 20, integration 20, tls 10, all pass. Mutation checks: allowing redirects or accepting a 3xx makes the redirect test fail. `cargo clippy --all-targets -- -D warnings` clean for Linux and `x86_64-pc-windows-gnu`. `cargo audit` 0.22.2 (RustSec database 2026-11-06, 1422 advisories): no findings in 139 crates.

## 2026-11-08 - Rust and C++ nodes: full `/status` with a GPU list

### Changed
- Rust node `GET /status` now returns every NODE-SPEC section 9 key (`peer_id`, `mode`, `registered`, `version`, `loaded`, `hardware`, `counters`, `active_jobs`) instead of only `peer_id`, `mode` and `version`. It serves the snapshot from the last heartbeat cycle, so a local client cannot make the node query Ollama on every request.
- C++ node `GET /status` now includes `hardware` (it was removed before sending).
- Rust and C++ report `hardware.gpus` as a list of `{vendor, model, vram_gb, backend}` instead of a count, like the Go, Python and TypeScript nodes. A `hardware.gpus[].model` override in `node.json` is now kept (it was dropped).
- NODE-SPEC section 9 lists the status keys and the GPU object shape.

### Fixed
- Rust status server: reads the request until the end of its headers (up to 1 KiB, 2 s timeout). It used to act on whatever arrived in the first TCP segment, so a request split over two segments could get a 404.

### Verification
- Rust `cargo test` unit 20, integration 19, clippy `-D warnings` clean (Linux and Windows targets); C++ `p2pnode_tests` 42/42 without TLS, 48/48 with OpenSSL.

## 2026-11-08 - Nodes: output-token cap (`max_output_tokens`) in all five languages

### Added
- Config key `max_output_tokens` (whole number 1-1048576, default 4096) in the Python, TypeScript, Go, Rust and C++ nodes, `spec/node.example.json` and the Python Tkinter GUI. NODE-SPEC section 7 "Output-token cap" and 17 shared vectors (`spec/vectors.json`, key `max_tokens`). Details: [features/node-output-token-cap.md](features/node-output-token-cap.md).

### Changed
- Every node now always sends `num_predict` to Ollama: `min(options.max_tokens, max_output_tokens)`, or `max_output_tokens` when the gateway sends none. Before, a missing or zero `max_tokens` meant no limit at all.
- `options.max_tokens` that is 0, negative, fractional, a string, a boolean, an array or an object, or an `options` value that is not an object, now fails the job with `invalid_argument` before Ollama is called.
- Each node stops reading the Ollama stream (and closes it) once the cap is reached, in case the backend ignores `num_predict`. The TypeScript HTTP stream now always destroys its response when the reader stops, and the Python Ollama stream is closed on cancel too.

### Fixed
- Rust node: `cargo clippy --all-targets -- -D warnings` is clean again on Rust 1.97 (four `map_or` calls, one `sort_by`, `base64_decode` now returns `base64::DecodeError` instead of `()`, one unused test import). It had stopped `scripts/lint-all.sh` before the C++, Python, web and protocol checks.

### Verification
- Python `pytest` 287 passed / 2 skipped, TypeScript `npm test` 78 pass / 0 fail, Go `go test ./...` ok, Rust `cargo test` ok (unit 20, integration 18), C++ `p2pnode_tests` 41/41 without TLS and 47/47 with OpenSSL (built by hand with g++).

## 2026-11-08 - Two-node Docker test: routing per model, failover, node stop and restart

### Added
- `scripts/p2p.py docker-multi [--node-lang L] [--no-build] [--keep] [--report FILE] [--logs DIR]`: two nodes attach to the Go gateway, each with its own mock Ollama. Node A serves model A; node B serves models A and B. The runner checks four phases and changes the stack in between: both nodes up; node B's Ollama stopped; node B stopped; node B started again. See [commands/p2p-docker-multi.md](commands/p2p-docker-multi.md).
- `deploy/compose.multi.yml`, the overlay that adds `mock-ollama-b`, `node-b` and `smoke-multi`, with no host port for the gateway ([configuration/compose-multi.md](configuration/compose-multi.md)).
- `deploy/smoke_multi.py`, the phase checks. A model must be answered only by a node that offers it, failover must use node A when node B's Ollama is down, model B must fail closed, a stopped node must leave routing, and node B must come back under the same name with no extra node record.
- `deploy/mock_ollama.py` (test only): per-model generation counts on `GET /mock/stats`, so the smoke can tell which node served a request; `MOCK_OLLAMA_PORT` for native runs of two mocks.
- `scripts/test_p2p_runner.py`: four tests of the runner (phase order, the peer suffix hand-over, cleanup after a bad `PEER_B` line, `--no-build` and no secret on a command line).
- Suite D in [manual-test-procedure.md](manual-test-procedure.md).

### Changed
- `deploy/mock_ollama.py` gives each model its own stand-in digest (the SHA-256 of its name) instead of one shared digest. The node picks a model by digest, so with one shared digest a node could run the wrong model for a signed job and a test would not see it.
- `deploy/Dockerfile.node` copies `deploy/smoke_multi.py` into the test-tools image.

### Verification
- Natively, with the Go gateway on `main` `35fa921` (the PR #47 scheduler), two Python nodes and two mocks: 26/26. The gateway log shows the failover (`node_attempts=2`).
- Four mutants each fail the test: no failover after a 5xx, a node that always counts as online, a scheduler that gives every node every model, and node B back with a new identity key. Five runner mutants each fail the runner tests.
- Docker in the cloud container, Python nodes, images built offline from the same Dockerfiles and pinned base digests: all four phases pass (9/9, 6/6, 6/6, 5/5), and cleanup left no containers, volumes or env file. Not yet run: the other node languages and the PC.

## 2026-11-08 - C++ runtime moved to `P2P-AI-Distributed/CPP`

### Changed
- The C++20 sharded-inference runtime (stage worker, head driver, mTLS transport, GGUF loader, fuzz targets, protocol
  spec and its docs) moved from the legacy folder `distributed-ai-model-network/` to `P2P-AI-Distributed/CPP/`, a new
  project folder in the `<Project>/<Language>/` layout ([MASTER-TODO.md](MASTER-TODO.md) section 13, R-063). The code
  is unchanged; all 94 files are renames, so `git log --follow` keeps each file's history.
- Every path to the old folder now points at the new one: `P2P-AI-Distributed/CPP/Dockerfile` (runtime test image) and
  `deploy/Dockerfile.stage` (stage worker and head image), the `p2p-runtime-tests` build in `docker-compose.yml`, the CI
  runtime job, Dependabot's Docker directory (base-image alerts keep covering the runtime image),
  `scripts/{build,lint,test}-all.{sh,ps1}`, the Go gateway's plan-vector test and the vector file's regeneration note
  (`protocol/examples/plan-v1.txt`; the vector data is unchanged), `.vscode/settings.json`, and the docs.
- New `P2P-AI-Distributed/README.md` project page. README, STATUS, DECISIONS, REQUIREMENTS_TRACEABILITY R-063,
  production-readiness and MASTER-TODO section 13 say the runtime has moved; only `p2p-ai-model-network/{protocol,cli,
  database}` is still in a legacy folder.
- History entries in this changelog and the security log, and the 2026-11 integration audit, keep the old path in their
  text; links in them point at the new folder so they still resolve.

### Verification
- `go test ./internal/gateway -run TestPlan` in `P2P-AI-Gateways/Go` passes: the test reads the shared plan vector from
  the new path and rebuilds the file byte for byte.
- `docker compose -f docker-compose.yml --profile test config` resolves the runtime test image to
  `P2P-AI-Distributed/CPP/Dockerfile`; `scripts/compose-hardening-check.py`: 42 passed, 0 failed; `bash -n` on the
  changed shell scripts; no broken relative Markdown links.
- Not run in the cloud: the C++ build itself, because CMake fetches zstd, lz4 and libsodium from GitHub archives, which
  the cloud proxy refuses (403). The CMake files did not change. The PC run builds both runtime images
  (`docker compose --profile test build p2p-runtime-tests`, then `run --rm p2p-runtime-tests`) and runs
  `scripts/p2p.py docker-sharded`.
- Docker run on the maintainer's PC for all of PR #86, 2026-11-09 04:25 to 04:36 UTC, on `6bda07b`: the runtime test image built from `P2P-AI-Distributed/CPP` and its tests exited 0 (ctest 19/19, 162 checks passed, 0 failed); `scripts/p2p.py docker-sharded` exit 0 (ctest 19/19, shard e2e 14/0, test_inference 61/0, test_sharded 115/0, model tests 2/0); `scripts/p2p.py docker-p2p --node-lang go --model llama3.2:1b` exit 0 with 233 PASS / 0 FAIL (smoke 31/31 twice, compose smoke 21/21, outage 8/8 and 19/19 twice, network isolation 14/14 and ingress 17/17 in all four phases). Projects and networks removed afterwards. The merges of main `05f85ca` (#87) and `69b19d6` (#85) after that head were checked in the cloud (Go race tests, conformance on Go, real-binary smoke 32/32, 37/37 with approval, 32/32 with a catalog).

## 2026-11-08 - Docker smoke test: streaming, /api/generate and dropped streams

### Added
- `deploy/smoke.py` checks streamed answers: OpenAI SSE for `/v1/chat/completions` (text, `finish_reason`, the `include_usage` chunk, `data: [DONE]` last) and `/v1/completions`, Ollama NDJSON for `/api/chat` and `/api/generate` (last object `done: true`), and `/api/generate` without streaming.
- `deploy/smoke.py` checks cancellation: it opens the per-key concurrency limit plus two streams one after another and drops each after its first text chunk. Each must get a slot within 8 s, the node's in-flight count must return to 0, and a normal request must then complete.
- `deploy/mock_ollama.py` (test only): a slow-stream mode for requests containing `[mock-slow-stream]` (about 20 s), and `GET /mock/stats` with the slow streams started and closed early. `deploy/compose.yml` passes `SMOKE_MOCK_OLLAMA_URL` to the smoke, which then also requires the node to have closed its Ollama request for every dropped stream.
- See [commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md).

### Verification
- The real Go gateway, mock Ollama and each node run natively in the cloud container: 28/28 with the Python, Go, Rust and TypeScript nodes, 33/33 with node approval on. Without `SMOKE_MOCK_OLLAMA_URL` the mock check is an INFO line (27/27).
- Four mutants each make the smoke fail: a gateway that never frees a key's slot, a gateway that sends no `cancel_job`, a Python node that ignores `cancel_job`, and a gateway that leaves out `data: [DONE]`.
- Docker in the cloud container (`c5efb5f`, images built offline from the same Dockerfiles with the same pinned base digests and hash-pinned wheels): `deploy/compose.yml` with the Python node, 28/28 with approval off and 33/33 with approval on; cleanup left no containers or volumes. The C++ node and the real-model Docker run on the PC have not run yet.

## 2026-11-08 - Distributed inference: node identity from a SPIFFE ID in the certificate

### Changed
- **Breaking for node certificates.** The stage-to-stage mTLS transport now takes a node's id from its certificate's one URI SAN, a SPIFFE ID `spiffe://<trust-domain>/peer/<node id>`, instead of the subject common name. Certificates with the id in the CN only are refused and must be reissued. `p2p_stage_worker` and `p2p_stage_head` take a new optional `--trust-domain`, and their `--peer-id` no longer allows `:`. See [commands/p2p-stage-worker.md](commands/p2p-stage-worker.md), [commands/p2p-stage-head.md](commands/p2p-stage-head.md) and the runtime's `features/mtls-transport.md` (certificate requirements and an OpenSSL example).
- `scripts/p2p.py docker-sharded`: node certificates carry `spiffe://p2p-ai-shard.test/peer/<id>` and both stages pin that trust domain.

### Verification
- `test_mtls` 284/0, `ctest` 19/19, `fuzz_text` with a new SPIFFE case (4.1M libFuzzer runs, no finding), 11 of 11 mutants caught. The Docker test with the real model has not run with this change yet.

## 2026-11-08 - Gateway fuzz test checks the generation option ranges

### Changed
- `FuzzParseChatRequest` (`P2P-AI-Gateways/Go/internal/gateway/fuzz_inputs_test.go`) now checks every accepted generation option against the ranges PR #45 introduced, written out in the test rather than calling `checkOptions`. It also checks that `capOutput` always leaves `num_predict` between 1 and the cap. OpenAI requests may now carry `seed` and `stop`, as #45 allows. Nine new seeds: two at the edges of the ranges, and seven bodies that are each just outside one bound. See [features/fuzz-testing.md](features/fuzz-testing.md).

### Verification
- `go vet` clean, and `go test` passes. A 60 s `-fuzz` run made 1.66M runs with no finding.
- Ten mutants each make the test fail: the temperature, `top_p`, `top_k`, `num_ctx` and seed bounds, `num_predict` 0, the stop count, the OpenAI stop limit, OpenAI `max_tokens` -1, and a cap that does not lower large values. With one combined out-of-range seed, eight of those mutants had survived.

## 2026-11-08 - Runtime threat model reviewed against the code

### Changed
- [distributed-ai-model-network/docs/THREAT-MODEL.md](../P2P-AI-Distributed/CPP/docs/THREAT-MODEL.md): corrected three overclaims (TLS 1.3 at the client edge, an HSM for the plan-signing key, tamper-evident logs), added the on-path and local-user actors and an operator-files boundary, and replaced the unchecked checklist with a dated status, evidence and the open gaps. New Accepted Risks table. [MASTER-TODO.md](MASTER-TODO.md) section 10 item ticked; the runtime TODO's signature, transport and digest entries refreshed.

## 2026-11-08 - Sharded inference test: memory and process caps

### Changed
- `deploy/sharded/compose.yml`: every service now has `mem_limit` and `pids_limit` (1g / 256 for `model-init`, `gateway` and `shard-init`; 4g / 512 for `tail`, `head-check` and `model-tests`). Documented in [configuration/sharded-compose.md](configuration/sharded-compose.md), with an out-of-memory row in [commands/p2p-docker-sharded.md](commands/p2p-docker-sharded.md).
- `scripts/compose-hardening-check.py --placeholders` also fills `SHARD_ADMIN_KEY`, and CI checks `deploy/sharded/compose.yml` with the `init` and `test` profiles ([commands/compose-hardening-check.md](commands/compose-hardening-check.md)).

### Verification
- Before: the hardening check failed 12 of 84 checks on this file (no memory or PIDs cap on any of the six services). After: 84 passed, 0 failed. `docker compose config --quiet` passes and `test_compose_hardening_check.py` passes. The caps have not yet run against the real model; the PC run of PR #52 does that.

## 2026-11-08 - Distributed inference: the head learns why the tail refused

### Added
- Signed Error frames in the head/tail stage protocol ([protocol-v0.2.md](../P2P-AI-Distributed/CPP/protocol/protocol-v0.2.md) section 7). Once the tail has verified the head's signed Open, it signs its refusal code for that session, sequence and plan. `p2p_stage_head` then prints the reason, for example `session failed [PlanReplay]`, instead of only "tail rejected session". Forged, replayed or unsigned Error frames still end the session but are reported as `InvalidTransition`. Documented in [commands/p2p-stage-head.md](commands/p2p-stage-head.md) and the runtime's `features/sharded-inference.md`.

### Changed
- `scripts/p2p.py docker-sharded` (`deploy/sharded/shard_e2e.py`): the replay step also checks that the head names `PlanReplay`.
- [MASTER-TODO.md](MASTER-TODO.md) section 10: error frames on the wire done; version negotiation, streaming and cancellation from the caller still open.

### Verification
- C++ runtime (GCC 14, `-Werror`, no llama.cpp): ctest 19/19; `test_sharded` 99/0 with new cases for signed refusals (replay, expiry, TTL, model, layer split, context cap), eight forged Error frames and the unsigned answer to an unauthenticated Open. 5 of 5 mutants of the new checks are caught.
- Not run here: the Docker test with the real model. It runs on the PC with PR #52.

## 2026-11-08 - Test reports and saved logs for the Docker tests

### Added
- `scripts/p2p.py docker-node|docker-p2p|docker-sharded --report FILE`: a JSON test report (schema `p2p-ai-test-report/1`). It records the commit, branch and whether the checkout was clean; the host OS and Python; the Docker client, Compose and engine versions with the backend (Docker Desktop WSL 2 or Hyper-V, or Docker Engine); the model with its weights SHA-256 (from Ollama for docker-p2p, the pinned file for docker-sharded); and every command with its exit code and duration. It also lists the sharded test's log checks, the first failed step and whether cleanup worked. The run's secrets and private paths are redacted. Documented in [commands/p2p-test-report.md](commands/p2p-test-report.md).
- `--logs DIR` on the same commands: every container log of the run is saved to `DIR/<project>.log` before cleanup deletes the containers. Secrets are redacted, the file is owner-only, and the size is capped at 64 MiB.
- `python scripts/p2p.py doctor` checks that the Docker daemon answers, and shows its version, CPUs, memory and backend, including WSL 2 / Hyper-V detection for Docker Desktop on Windows.
- `scripts/test_p2p_runner.py`: 20 unit tests (no Docker needed), added to the `scripts` row of the [manual test procedure](manual-test-procedure.md) and to the CI workflow.

### Changed
- [manual-test-procedure.md](manual-test-procedure.md): Suites A and C are run with `--report` and `--logs`, and the PR quotes the report's result, commit and model digest.
- [MASTER-TODO.md](MASTER-TODO.md) section 2: machine-readable test report done (JSON); runner options partly done (`--backend gpu` and `--no-pull` open).

### Verification
- `python3 -I scripts/test_p2p_runner.py`: 20/20. Mutation checks: removing the redaction of steps or of saved logs, the 0600 mode for an existing file, the symbolic-link check, the size caps, the strict `FROM` line match, the control-character filter or the WSL 2 detection, writing the report only on success, asking `docker info` for everything, or letting a pass without a written report exit 0, each makes a test fail (12 of 12).
- Against a real Docker Engine 29.9.2 daemon in the cloud container: a small Compose project printed a per-run secret. The saved log and the report showed `[redacted]`. The report had the commit, the engine facts (`backend` `docker-engine`) and both steps, with `cleanup_ok: true`.
- `ruff check --select E,F,W,B,S` on `scripts/p2p.py` and the new test: only S603 (each `subprocess` call takes an argument list from allow-listed values, the intended pattern) and E501 (line length, the file's existing style).
- Not run here: a full `docker-p2p` or `docker-sharded` with `--report`. The cloud container cannot reach Docker Hub without a mirror, the Ollama registry or Hugging Face. They run on the PC with PR #52's Docker run.

## 2026-11-08 - Fuzz tests for the Go gateway's untrusted JSON inputs

### Added
- `P2P-AI-Gateways/Go/internal/gateway/fuzz_inputs_test.go`: five native Go fuzz tests (`go test -fuzz`):
  - `FuzzParseChatRequest`: OpenAI and Ollama chat and generate bodies;
  - `FuzzPlanRequest`: `POST /v1/admin/plans`, with an independent reference decoder of `P2PGPU-PLAN-V1`;
  - `FuzzNodeAttachMessages`: every node-port endpoint, against a real attached node session;
  - `FuzzDecodeResult`: node job results, gzip and base64;
  - `FuzzDecodeSharedNode`: node records read back from Redis.

  Each test checks the parser's promises: fixed printable refusals, allow-listed options, no 500 on the node port, a session that survives every input, the 8 MiB result cap, the result digest, and the SSRF check on Redis records. The seed corpora run with every `go test`. Documented in [features/fuzz-testing.md](features/fuzz-testing.md).

### Changed
- [manual-test-procedure.md](manual-test-procedure.md): `go test` includes the gateway's fuzz seeds, and a PR that changes a gateway parser gets at least 60 s of `go test -fuzz` per affected test.
- [MASTER-TODO.md](MASTER-TODO.md) section 2, the docs index and the Go gateway README.

### Security
- Writing the tests showed that nothing caps how many tokens one request may generate:
  - an OpenAI `max_tokens` of any positive integer passes;
  - an Ollama `options.num_predict` of any value passes, including -1 (no limit in Ollama);
  - the nodes pass `max_tokens` to Ollama unchecked.

  Only the job timeout bounds it. Reported to the gateway-API work, which is adding `GATEWAY_MAX_OUTPUT_TOKENS` and option ranges in PR #45, and to the node-hardening work. See [SECURITY-LOG.md](SECURITY-LOG.md).

### Verification
- `gofmt` and `go vet` are clean. The seed corpora pass with `go test ./internal/gateway`.
- Each fuzz test ran for 60 s with 4 workers and found nothing (counts in [SECURITY-LOG.md](SECURITY-LOG.md)).

## 2026-11-08 - Fuzz targets for the C++ runtime's decoders; GGUF parser over-allocation fixed

### Added
- Six fuzz targets in `distributed-ai-model-network/runtime/fuzz/` cover every C++ decoder that reads bytes from a peer, a model file or an operator file:
  - `plan`: execution plans;
  - `frame`: wire frames;
  - `messages`: activation, handshake, policy and checkpoint bodies;
  - `gguf`: GGUF model files;
  - `decompress`: compressed payloads and the compress round trip;
  - `text` (POSIX, mTLS builds): `plan_b64` and trust files, the command lines of `p2p_stage_head` and `p2p_stage_worker`, and the output filters.

  Each target checks the decoder's promises, not only "no crash". Two ways to run them:
  - regression replays built with any compiler and run by ctest (`fuzz_*`, about 2 seconds), with a 16 MiB single-allocation guard;
  - libFuzzer binaries with AddressSanitizer and UBSan, built with `-DP2PGPU_FUZZ=ON` and Clang.

  Documented in [commands/runtime-fuzz-targets.md](commands/runtime-fuzz-targets.md) and the runtime's `docs/features/fuzzing.md`.
- `test_integration`: a GGUF header that claims 1 << 20 tensors on a small file must be refused before the tensor table is reserved.

### Fixed
- `GGUFFile::parse` reserved memory for the header's tensor count before comparing it with the file size. A 354-byte file with one flipped bit made it reserve 20 MiB, and the largest allowed count about 80 MiB. It now refuses a count the rest of the file cannot hold. Found by the fuzz replay's allocation guard. See [SECURITY-LOG.md](SECURITY-LOG.md).
- Clang builds of the runtime without llama.cpp failed `-Werror` on an unused constant in `gguf_inference.cpp`. GCC does not warn about it.

### Changed
- [manual-test-procedure.md](manual-test-procedure.md): the `cpp` row says ctest includes the fuzz replays. A new row says that a PR changing a C++ decoder gets at least 3 minutes of libFuzzer per changed target.
- [MASTER-TODO.md](MASTER-TODO.md) section 2: fuzzing is partly done. The C++ runtime is covered; the gateways' and nodes' JSON inputs are still open.
- The runtime's `BUILD.md` lists the fuzz targets and the `P2PGPU_FUZZ` option, and now gives the right `_FORTIFY_SOURCE` level (3, release builds; it said 2). The runtime's TODO, CHANGELOG, SECURITY-LOG and docs index are updated.
- [commands.md](commands.md) and the docs index list the fuzz targets.

### Verification
- GCC 14 with `-Werror`: full build passes, all six `fuzz_*` replays pass, and `test_integration` passes 255/0. The new GGUF check fails without the fix.
- Clang 18 with ASan, UBSan and libFuzzer, `-malloc_limit_mb=16`, 3 minutes per target, found nothing after the fix:

  | Target | Runs |
  |---|---|
  | plan | 21.4M |
  | frame | 83.0M |
  | messages | 51.5M |
  | gguf | 1.2M |
  | decompress | 8.4M |
  | text | 2.5M |

  The corpora libFuzzer built also pass the GCC replay binaries.
- A probe build showed that the seeds reach every invariant check in every target.

## 2026-11-08 - Head-side driver for two-stage sharded inference (`p2p_stage_head`) and a two-container Docker test

### Added
- `p2p_stage_head` (C++ runtime): the head-side driver of distributed inference (REQUIREMENTS R-007). It takes the plan the Go gateway signed (`plan_b64` from `POST /v1/admin/plans`, saved to a file) and checks it itself before it loads anything or opens a connection: the signer is pinned in the trust file and named with `--trusted-gateway`, the signature, lifetime and clock skew, the model digest equals `--model-sha256`, this node is stage 0 of exactly two stages on device 0, and the tail's key is pinned. It then loads only its stage-0 layers of the pinned GGUF file and the tokenizer, connects to the tail `p2p_stage_worker` over mutual TLS 1.3 (the tail's certificate CN must be the plan's stage-1 peer id), generates greedily and prints the text. The prompt comes from a file or stdin, never the command line. Documented in [commands/p2p-stage-head.md](commands/p2p-stage-head.md) and the "Head driver" section of the runtime's `docs/features/sharded-inference.md`.
- Library pieces in `runtime/include/p2pgpu/stage_head.hpp` (argument parsing, strict `plan_b64` decoding, plan file loading, head authorization, prompt reading, output filter, one session), so they are unit-tested without a model.
- `runtime/include/p2pgpu/cli_args.hpp`: the strict value parsers (numbers, ids, digests, IPv4 address and port), now shared by the worker and the head so both accept exactly the same formats.
- Two-container sharded inference test with the real model: `python scripts/p2p.py docker-sharded` ([commands/p2p-docker-sharded.md](commands/p2p-docker-sharded.md)), `deploy/sharded/compose.yml` and `deploy/Dockerfile.stage` ([configuration/sharded-compose.md](configuration/sharded-compose.md)), `deploy/sharded/shard_e2e.py`. The Go gateway signs the plans; the head and the tail run in separate containers on an internal network over mTLS with per-run certificates, seeds and trust files; the pinned Qwen2.5-0.5B-Instruct Q4_0 model is downloaded once and checked by SHA-256. It checks the generated text against single-process llama.cpp, replay refusal at the tail, the head's refusal of a tampered plan and of a plan for another model, a prompt on stdin, the runtime's own real-model tests, and the tail's and gateway's audit lines. Not run yet (see Verification).

### Changed
- `p2p_stage_worker` uses the shared parsers from `cli_args.hpp` instead of its own copies. No change in what it accepts.
- [manual-test-procedure.md](manual-test-procedure.md): how every PR is tested while GitHub Actions is off. It maps each CI job to the command to run in the development session, lists the Docker suites on the maintainer's PC per kind of change with today's expected counts, sets the rules for those runs (own test folder, the maintainer's checkout and running stack untouched, no GitHub actions, no secrets in reports), explains the bundle transfer with its SHA-256 and `git bundle verify` checks, and the one-at-a-time queue and where results are recorded.
- `scripts/p2p.py` has the new `docker-sharded` command; [../scripts/README.md](../scripts/README.md) and [../deploy/README.md](../deploy/README.md) list it.
- Docs: [commands/p2p-stage-worker.md](commands/p2p-stage-worker.md) and [features/gateway-plan-signing.md](features/gateway-plan-signing.md) (how a signed plan reaches the head), [commands.md](commands.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) (R-007), [production-readiness.md](production-readiness.md), [MASTER-TODO.md](MASTER-TODO.md) (head driver in progress: built and tested with mock stages, not yet run with a real model on two machines), the runtime's TODO, CHANGELOG and sharded-inference page, and the docs index.

### Verification
- C++ runtime (g++ 14, libsodium 1.0.20, OpenSSL, `P2PGPU_WERROR=ON`, `P2PGPU_WITH_LLAMA=OFF`): full build passes, `ctest` 13/13 (new: `stage_head_usage`, `stage_head_no_argv_prompt`). `test_mtls` 218/0 with five new cases: argument parsing (every required flag, ranges, ids, `--prompt` refused without echoing it), `plan_b64` decoding (line breaks accepted; bad characters, truncation, data or junk after the plan, oversized or empty input, the whole JSON answer instead of the value, a directory and a missing file refused), the head's plan authorization (the tail's stage, an unknown peer, an untrusted gateway, another model, expired, wrong key, tampered, wrong device, head equal to tail, tail key missing), prompt bounds (empty, oversized, a directory, a FIFO) and the output filter, and a full head session over loopback mTLS against `run_stage_worker` with mock stages, including a refused second use of the same plan and a refused plan that names another tail than the one whose certificate answers.
- Mutation checks on the head's checks: removing the stage-0 check, the tail-key check, the head-equals-tail check, the refusal of `--prompt`, the control-character filter, or the end-of-input check in the `plan_b64` decoder makes a test fail. The stage-0 and end-of-input mutants first survived; the tests now check the refusal reason and junk after a valid plan.
- The Docker test's setup step ran outside Docker against the real gateway binary on loopback addresses: CA, certificates, seeds, trust files and three plans signed by the gateway (3 `plan signed` audit lines). The certificates passed `openssl verify` for server and client use and a TLS 1.3 mutual handshake (`openssl s_server`/`s_client`), and a wrong IP was refused. With those files the head accepted `plan-1` and stopped only at the model load (this build has no llama.cpp), refused the tampered plan (`BadSignature`) and the plan for another model (`ModelNotAllowed`), and the worker accepted its files and flags. `docker compose config` passes.
- Not run: the Docker test itself, any real GGUF model (`P2PGPU_WITH_LLAMA=ON`) and a run between two machines. The cloud environment cannot download llama.cpp or the model.

## 2026-11-08 - Go gateway: run workspace tools on a project's node copy (slice F2)

### Added
- Go gateway: `GET /v1/projects/{id}/workspace/tools` (viewer) lists the workspace tools, whether the copy's node offers each one now and whether the caller's role allows it. `POST /v1/projects/{id}/workspace/tools/{tool}` runs one on the project's node copy with `{arguments?, timeout_ms?}` and answers `workspace.tool_result` marked `untrusted: true`. Viewers may run read tools, editors also write tools. Guide: [features/node-workspace-tools.md](features/node-workspace-tools.md#calling-tools-through-the-gateway).
- Go gateway: its own tool table (`node_workspace_tools.go`: name, toolkit, kind, read or write, path arguments) and a runner per tool kind. `host` sends the signed `workspace_tool` to the node holding the copy; `sandbox` is reserved for the sandbox runner (platform roadmap phase 3) and answers 501 until it registers a runner.
- Go gateway setting `GATEWAY_WORKSPACE_TOOLS` (default `false`; needs `GATEWAY_WORKSPACE_SYNC`, the gateway refuses to start otherwise), also in the admin config wizard's schema.

### Changed
- Go gateway: a new copy or a delta of a project answers 409 `tool_in_progress` while a tool call on it runs; `waitResult` gained a deadline and context variant.
- Docs: [features/node-workspace-tools.md](features/node-workspace-tools.md) (gateway section, configuration, examples, errors, limits), [features/projects-and-workspaces.md](features/projects-and-workspaces.md) and [features/node-workspace-sync.md](features/node-workspace-sync.md) route and error tables, `P2P-AI-Gateways/SPEC.md`, the design record (F2 as built; F3, the Go node image with Node.js, next), [MASTER-TODO.md](MASTER-TODO.md) section 4, docs index.

### Verification
- `go vet ./...` clean, `gofmt -l` empty and `go test -race ./...` passing in `P2P-AI-Gateways/Go` (gateway 26 s). Ten new tests in `node_workspace_tools_test.go`: end to end, request checks, states (copy, delta and call exclusion), node capabilities (no tool host, read-only node, a node that lies about a write tool or pads its list past 64 entries), node answers (failures, unknown codes, wrong workspace or tool, no untrusted mark, no content, no answer, node leaves), tool kinds, node restart, gateway-wide cap, revoked approval and a client that hangs up.
- Mutation check: 41 faults seeded in the new gateway code and its hooks in copy, delta and config (6 rewritten so they compile). 40 make a test fail; 1 is equivalent (the reason code of a call whose client already left, seen only in the log). The first pass found 5 gaps (gateway-wide cap, restarted node, stale copy and unapproved node in the list, padded tool list), closed by the new tests.
- Docker check, `docker-compose.yml` with the Go gateway from this branch and the Go node of slice F1 on Node.js 22 (both containers non-root, read-only root file system, all capabilities dropped, `no-new-privileges`): a viewer listed, read, stat-ed and searched; a viewer's write got 403; an editor wrote, made a folder, moved and deleted; `../../etc/passwd`, `/etc/passwd` and a reserved `.p2p-tmp-` name got 400 before reaching the node; a missing file came back as 200 `is_error`; the delta committed the tool changes as version 2 (2 added, 1 deleted); tools on the refreshed copy answered with `base_version` 2. Calls took 0.3 to 0.8 s with the check's 1-second heartbeat. No errors in either log. Re-run on the final commit with the same results.
- `govulncheck` was not run (no new dependencies; standard library only).

## 2026-11-08 - Go node: workspace tools in a supervised MCP host (slice F1)

### Added
- Go node: the `fs-workspace` MCP toolkit, eight file tools for coding agents confined to one workspace folder: `list_files`, `stat_file`, `read_file`, `search_text` (read-only) and `write_file`, `make_directory`, `move_path`, `delete_path`. Plain Node.js with no npm packages, embedded in the node binary (`P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/`). Guide: [features/node-workspace-tools.md](features/node-workspace-tools.md).
- Go node: a supervisor and MCP client (`toolhost.go`). It starts the toolkit under the Node.js 22.13+ permission model with a minimal environment and, on Linux, an empty network namespace when allowed. It checks the protocol version, server identity and a pinned SHA-256 of the tool manifest, bounds messages, calls and time, pings the toolkit, and restarts it on crash with backoff and a crash-loop limit.
- Go node: signed command `workspace_tool {workspace_id, tool, arguments, timeout_ms, origin}` (NODE-SPEC section 3.4). The feature `tools_v1` and the capability `workspace.tools` are advertised while the toolkit runs.
- Go node config block `mcp_host` (`enabled`, `node_path`, `read_only`, `call_timeout_s`, `max_concurrent`, `max_output_bytes`, `network_isolation`). It is off by default.
- Node image entrypoint: `P2P_NODE_MCP_NODE_PATH` and `P2P_NODE_MCP_READ_ONLY` (Go node only) write the `mcp_host` block ([commands/node-entrypoint.md](commands/node-entrypoint.md)).

### Changed
- Go node: `p2pnode` now shuts the node down on every exit path, including `--print-capabilities`, so the toolkit process and its folder never outlive it.
- Docs: NODE-SPEC section 3.4 and section 10, the design record (decision D10 as built, slices F1 done and F2 next), [MASTER-TODO.md](MASTER-TODO.md) section 4, docs index.

### Verification
- Go node (`P2P-AI-Nodes/Go`, Go 1.24.7, Node.js 22.23.4): `go vet ./...` clean; `go test -race -count=1 ./...` passes (run repeatedly). New tests in `toolhost_test.go`: the pinned manifest, Node.js binary checks, handshake checks (wrong digest, server, version, protocol, a comma in a path), supervision with a misbehaving fake toolkit (non-JSON lines, oversized results, crashes, a crash loop, timeouts, requests from the toolkit, non-text content, the content cap, cancellation, environment and file access, network), ping and replacement of a hung child, the `workspace_tool` command (paths, read-only mode, policy, tool advertisement while down, deadlines) and a tool write followed by `workspace_delta`.
- Toolkit: `node --test test/*.test.mjs` in `toolkits/fs-workspace`: 18 of 18 pass (paths, schemas, every tool, links, quotas, protocol, permission model, workspace metadata, output cap).
- Seeded-fault (mutation) checks: 63 faults in `toolhost.go`, `workspace_tool.go`, `toolkits.go`, `server.mjs`, `tools.mjs` and `paths.mjs`. 60 are caught by the tests. The other 3 are equivalent: a leading `.` in a workspace id is already refused by the id pattern (Go and JS), and a `.` or `..` segment is already refused by the trailing-dot rule. The first pass found 6 gaps, now covered: replacing a hung child was untested (and is now hardened: `Ready()` turns false as soon as the child exits), the not-executable and not-a-file refusals, `openSame` on links and folders, the `read_file` length maximum, a linked workspace refused only by a later check, and `tools/call` before `initialize`. It also showed that a failed JS assertion could hang the run; the server tests now kill their servers and have deadlines.
- Docker (cloud, Docker 29.9.2): `docker-compose.yml` with the Go gateway and the Go node on a Node.js 22 Alpine image pinned by digest, hardening unchanged (user 10001, read-only root, all capabilities dropped, no-new-privileges), with `P2P_NODE_MCP_NODE_PATH` set. The node starts the toolkit (8 tools) and attaches. The toolkit runs as uid 10001 with no effective capabilities, `NoNewPrivs` 1, the environment `LANG` and `TZ` only, and every permission flag. As documented, Docker's default seccomp profile does not allow the network namespace, so `auto` runs without it and logs that. The tool tests and the toolkit tests also pass inside the same image with the same hardening, `--network none` and a `noexec` `/tmp`.
- `govulncheck` was not run (no access to the vulnerability database from the cloud session); `go.mod` is unchanged (standard library only). Node.js is supplied by the operator; check nodejs.org security releases for the version you install. The toolkit has no npm packages (`package-lock.json` lists none).

## 2026-11-08 - TypeScript and Rust gateways: the same routes; pulls that cannot be checked fail closed

### Added
- TypeScript gateway (`src/api_routes.ts`, `src/options.ts`) and Rust gateway (`src/server/api_routes.rs`, `src/options.rs`): the live per-key catalog (`/v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, ETag), model allow-lists on keys (`models`), `/v1/completions`, `/v1/embeddings`, `/api/embed`, `/api/embeddings`, `/api/show` and admin `/api/pull` (local Ollama only), with the wire formats, controls and error codes of the Go and Python gateways. `GATEWAY_MAX_OUTPUT_TOKENS` (default 4096) caps every request's output, and generation options are type- and range-checked, as in Go and Python. All four gateways now have these routes ([features/gateway-api-routes.md](features/gateway-api-routes.md) section 2.9 lists the TypeScript and Rust differences).
- `/api/pull` result `digest_unverified` in all four gateways (see Changed).

### Changed
- All four gateways: when `/api/pull` asked for a digest and the local Ollama's model list cannot be read afterwards, the pull now fails with `digest_unverified` and the name stays out of routing for every digest until a later pull of it passes. Before, the answer was `unreachable` and the unchecked model was routed by the next refresh. The Go gateway also runs the local pull with a context the admin's disconnect does not cancel; the Rust gateway runs it in its own task.
- TypeScript and Rust gateways, with the trust levels from #69: the catalog counts only nodes at or above the key's `min_trust` (this replaces #69's simpler model list for `/v1/models` and `/api/tags`), and embeddings go only to nodes at or above the required level (`X-P2P-Trust` can raise it), answering 503 `no_eligible_node` with no fallback, as chat does. `POST /v1/admin/keys` takes `min_trust` and `models` together; `GET /v1/admin/keys` shows both.
- TypeScript gateway: the local Ollama refresh counts as a heartbeat (it recovers after transient errors), ignores error answers and keeps rejected models out of routing.
- Rust gateway: the HTTP client no longer follows redirects from nodes or the local Ollama (as the Go gateway); the local Ollama refresh is read through a 4 MiB limit; embedding slots and node in-flight counts are released by drop guards when a client disconnects; a state-file record with the id `admin-root` is ignored. Metrics route classes cover the new routes in both gateways.
- Docs: `P2P-AI-Gateways/README.md` parity matrix (all yes), `SPEC.md`, the TypeScript and Rust READMEs (route examples; the Rust key example used a wrong field name, `monthly_tokens`, now `monthly_token_cap`), [protocol-and-api.md](protocol-and-api.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-009 and R-020, [MASTER-TODO.md](MASTER-TODO.md) section 3.

### Verification
- TypeScript: `npm test` 43 tests pass (11 in `tests/api_routes.test.ts`, one of them for trust levels). Nine mutation checks each make a test fail (the inference allow-list check, the output cap, the rejected-model filter, the vector validation, the catalog's online/failure filter, the show field filter, the unverified-pull rejection, the catalog's trust filter, the embeddings trust level).
- Rust: `cargo test` passes (12 new tests in `tests/api_routes.rs`, 8 unit tests of which 5 are new, the 28 e2e tests), `cargo clippy --all-targets -- -D warnings` and `cargo fmt --check` clean. Thirteen mutation checks each make a test fail, including running the pull without its own task (the disconnect test: the digest check must still run and delete the model when the admin's client gives up) and dropping either trust filter.
- All four suites rerun after replaying the work onto `main` after #45 and #69.
- Go: `go vet` and `go test -race ./...` pass with the new unverified-pull case; removing the rejection makes it fail. Python: 47 tests pass (1 skipped); removing the rejection makes the new case fail.
- Docker run on the maintainer's PC (2026-11-08, 18:37 to 18:48 UTC, head 98a7341), `scripts/p2p.py docker-p2p --model llama3.2:1b` with the Python and Go node images: both exit 0, 215 PASS and 0 FAIL each, smoke 22/22, including the route checks (`/api/ps`, `/api/show`, completions through the node, embeddings). This covers the Go and Python gateway changes (`digest_unverified`); afterwards no containers were left and the volume and network lists were unchanged.
- Not yet run in Docker for the TypeScript and Rust gateways (the PC Docker runs use the Go gateway image).

## 2026-11-08 - Go gateway and Go node: bring a node copy's changes back as a new project version (slice D2b)

### Added
- `POST /v1/projects/{id}/workspace/sync/delta` (editor): the node that holds the project's ready copy gets a signed `workspace_delta` command, uploads every new or changed file to the new node-port route `POST /v1/node/files` under a per-collection grant, and reports deleted paths and the digest of its whole tree. The gateway checks the answer, waits for the malware scan, and commits the changes as the next version. `GET …/workspace/sync` shows the result under `delta` (`committed`, `unchanged`, `conflict`, `failed`). After a commit the copy is moved to the new version, built from the files the node already has. Guide: [features/node-workspace-sync.md](features/node-workspace-sync.md), section "Bringing changes back"; NODE-SPEC section 3.4 (`workspace_delta`, feature `delta_v1`).
- Version check per path: when the project moved on since the copy, the node's changes are applied on top only if none of the paths it touched changed on the gateway meanwhile; one path changed on both sides commits nothing (`conflict`, with the paths). Paths where the gateway already has the node's result are skipped.
- Go node: `workspace_delta` walks the copy without following links, compares it with the manifest it saved when it built the copy, and uploads the changes.

### Changed
- Go gateway: the copy start was moved into `startSync` and the result wait into `waitResult` (`node_workspace.go`), so a committed delta can refresh the copy; no change in behaviour for `POST …/workspace/sync`. A copy cannot start while a delta of the same project runs (409 `delta_in_progress`).
- Node error codes shown to users now also include `not_found` and `failed_precondition`.
- Go gateway: each copy's node-online poll interval is read once when node attachment starts, and copy goroutines are tracked with the upload workers, so `Close` waits for them (they end at once when the gateway stops). Found by the race detector in the new tests.
- Docs: [features/projects-and-workspaces.md](features/projects-and-workspaces.md) route table, `P2P-AI-Gateways/SPEC.md`, [MASTER-TODO.md](MASTER-TODO.md) section 4, the design record (decision D7 as built, slice D2b done), docs index.

### Verification
- `go vet ./...` and `go test -race -count=1 ./...` pass in `P2P-AI-Gateways/Go` (three full runs in a row) and in `P2P-AI-Nodes/Go`; the delta and sync tests also passed 8 repeated race runs (`-count=8`). New tests: `node_workspace_delta_test.go` (gateway: commit, merge, 17 answer checks, upload route, quota, roles, scan, late upload, change cap, project delete) and `workspace_delta_test.go` (node).
- Mutation checks: 52 seeded faults (36 gateway, 16 node), for example accepting a stale copy, a grant for any peer, no digest or quota check, a missing tree digest, no scan wait, following links, no case check. All 52 are caught by the tests.
- Local run of the two binaries on loopback: edits in the node's copy committed as version 2 (1 added, 1 modified, 1 deleted) and the copy moved to version 2 with both files reused; a path changed on both sides gave `conflict` with that path and nothing committed; a link in the copy gave `failed_precondition` with nothing uploaded.
- Docker check on `docker-compose.yml` (Go gateway and Go node as run there: user 10001, read-only root, all capabilities dropped, no-new-privileges; test images from the static binaries, no Ollama): an unchanged copy gave `unchanged`; changes made inside the node container were committed as version 2 and the copy refreshed by itself (0 fetched, 2 reused); a viewer got 403 `forbidden` and an outsider 404; the node upload route without a session gave 401 and the API port 404; a conflict and a link behaved as in the local run; deleting the project removed the node copy and left 2 records; no panics or internal errors in the logs.
- `govulncheck` was not run (no access to the vulnerability database from the cloud session); neither module's `go.mod` changed (standard library only). Run `govulncheck ./...` in both module folders.

## 2026-11-08 - Gateway API conformance suite: the same requests against all four gateways

### Added
- `P2P-AI-Gateways/conformance/`: `cases.json` (118 cases in four profiles: the gateway's own node, HTTP-registered public nodes, failover, lockout), `run.py` (builds each gateway, starts it on loopback with fresh secrets and a mock node, runs the cases, PASS/FAIL/SKIP per case and gateway, JSON report), `mock_node.py` (fixed Ollama answers; tool-call and broken-node modes; records what reached the node) and `test_run.py` (the runner's own tests). Standard library only. Covers health, auth and roles, lockout, metrics token, model lists with `ETag`/304, one model, loaded models, model metadata without modelfile or license, OpenAI and Ollama chat and generate with and without streaming, legacy text completions, embeddings in three forms, the output-token cap, jobs and who may read them, tool calls, validation, body limit, quotas, key listing, node registration, heartbeat and deregistration, the SSRF guard, request signing, failover, gzip to nodes, and trust levels end to end. Guide: [features/gateway-conformance.md](features/gateway-conformance.md); command: [commands/gateway-conformance.md](commands/gateway-conformance.md); fixture format: [files/gateway-conformance-cases.md](files/gateway-conformance-cases.md).
- `scripts/test-all.sh` and `.ps1` run the runner's tests and the suite after the gateways' own tests (so CI's `test-all` job will too).

### Fixed
- Python gateway: an unknown route answered 404 with error code `http_error` and aiohttp's text; it now answers code `not_found` like the other three gateways (found by the suite). New test `test_unknown_route_answers_not_found`.
- `BUILD.md` and `scripts/README.md` still listed the legacy worker, removed earlier on 2026-11-08.

### Changed
- [MASTER-TODO.md](MASTER-TODO.md) section 11: the language plan's shared conformance suite is done (node golden frames, signed-plan vector, gateway API fixtures). [language-roadmap.md](language-roadmap.md), `P2P-AI-Gateways/README.md` and the docs index point at it.

### Verification
- `python3 P2P-AI-Gateways/conformance/run.py`: Go, Python, TypeScript and Rust 118 passed, 0 failed, 0 skipped each (Go with the trust-levels change it is stacked on; about 12 s after the builds). Before the Python fix: Python 91 of the first 92.
- Five faults seeded into the real gateways, one at a time (Python: undeclared tool calls passed through; TypeScript: the trust header replacing the key's level; Rust: any key reading any job; Go: the static node not `private`; TypeScript: metrics open without the token). Each made the suite fail (2 to 13 cases); all reverted. Four more for the routes of PR #71 (Python: `/api/show` passing on modelfile and license; TypeScript and Go: the output-token cap removed; Rust: the catalog trust filter removed) made 1 to 5 cases fail; a no-op control made none fail.
- `python3 -m unittest P2P-AI-Gateways/conformance/test_run.py`: 10 tests pass (every kind of expectation fails on a wrong answer, broken fixture files are refused including misspelt `mock_expect`, `retry`, `mocks` and `format`, the node-request `json` check, completion streams, no secret in failure text). `ruff check` clean. Python gateway tests: 56 run, OK (1 skipped). The JSON report and kept logs of a full run contain none of the run's secrets.

## 2026-11-08 - Go gateway: trust levels (private, trusted, public)

### Added
- Trust levels in the Go reference gateway, the last of the four ([features/gateway-trust-levels.md](features/gateway-trust-levels.md), `P2P-AI-Gateways/SPEC.md` section 9). Every node has a level set only by the gateway (the static `GATEWAY_OLLAMA_URL` node `private`; enrolled and attached nodes `GATEWAY_NODE_TRUST`); every request needs the key's `min_trust` (default `GATEWAY_DEFAULT_MIN_TRUST`), raised for one request by `X-P2P-Trust`. Finals, tiered drafts, failover targets, the distributed cluster, embeddings, model lists (`/v1/models`, `/api/tags`), workspace copies and workspace tool calls use only nodes at or above the level; otherwise 503 `no_eligible_node` with `Retry-After: 2`, never a lower node.
- `POST /v1/admin/nodes/{id}/trust` (admin) sets one node's level; logged with the admin key id. With `GATEWAY_REDIS_URL` the level of an HTTP-registered node is written to the new `<prefix>:nodetrust` hash first, so every replica routes by it; a re-registration clears it.
- Node approvals take an optional `trust` (`POST /v1/admin/nodes/approve`), stored in the approvals file and applied each time the peer attaches.
- `POST /v1/admin/keys` takes `min_trust`; keys list it; `GET /v1/jobs/{id}` shows the required `trust`; `GET /v1/status` shows each node's `trust` and the two settings; `POST /v1/admin/scheduler/explain` takes an optional `trust` and lists lower nodes as excluded.
- Workspace tool calls (`POST /v1/projects/{id}/workspace/tools/{tool}`, slice F2) check the copy's node against the caller's level on every call: a caller who needs more than the member who made the copy, or a node an admin lowered since, gets 503 `no_eligible_node` and the node never sees the arguments; the tool list marks the tools unavailable for that caller. An unknown or repeated `X-P2P-Trust` is a 400.
- Settings `GATEWAY_NODE_TRUST` (`trusted` or `public`) and `GATEWAY_DEFAULT_MIN_TRUST` (`private`, `trusted` or `public`), both default `trusted`, in the config wizard schema and the "public network" preset (`NODE_TRUST=public`), passed through in `docker-compose.yml` and `deploy/gateway/compose.yml`, and listed in `deploy/gateway/.env.example`.

### Changed
- `Registry.Candidates`, `Registry.Explain` and `Registry.Distributed` take the required level as an argument, so no caller can forget the filter.
- `FuzzDecodeSharedNode` (from #52) also fuzzes the `P:nodetrust` override and checks that only an exact level name is ever in force and that an override wins over the record.
- Docs: [features/gateway-trust-levels.md](features/gateway-trust-levels.md), [public-network.md](public-network.md), [features/node-approval.md](features/node-approval.md), [configuration/docker-compose.md](configuration/docker-compose.md), [configuration/gateway-compose.md](configuration/gateway-compose.md), `P2P-AI-Gateways/SPEC.md`, the gateways' parity table and the Go README. [MASTER-TODO.md](MASTER-TODO.md) section 12 trust domains is done; the plan-signing rule (only peers at the level in a signed execution plan) moves to section 10 with the head-side driver.

### Verification
- `go vet ./...` and `go test -race -count=1 ./...` pass in `P2P-AI-Gateways/Go`. 17 new tests (`trust_test.go`, `go test -race ./internal/gateway/ -run TestTrust`): public nodes never serving a `trusted` key on the OpenAI and Ollama routes, the header raising but never lowering, a repeated or unknown header, admin-only changes, re-registration reset, the static node, tiered drafts and failover, the distributed cluster, model lists, embeddings, the state file, Redis shared mode (miniredis), approvals and the approvals file, workspace copies, and workspace tool calls (`TestTrustWorkspaceTools`: header raised, header not lowering, bad headers, a node lowered after the copy, the list, raised again).
- Mutation checks: 14 seeded faults: the routing filter removed (it serves finals, drafts, failover and the distributed cluster), the explain, model-list and embeddings filters removed, both workspace-copy checks removed, the header no longer raising, the Redis override ignored, Redis nodes not given their level, enrolled or attached nodes made `private`, `private` accepted for `GATEWAY_NODE_TRUST`, a key without a level read as `public`, and `no_capacity` answered instead of `no_eligible_node`. All 14 are caught.
- `docker compose config` on both Compose files and `scripts/compose-hardening-check.py`: 42 passed, 0 failed.
- `govulncheck` was not run (no access to the vulnerability database from the cloud session); `go.mod` did not change. Run `govulncheck ./...` in `P2P-AI-Gateways/Go`.

## 2026-11-08 - Peer capability records and requirements routing (platform roadmap phase 2)

### Added
- Capability record v1: every node (Go, Python, TypeScript, Rust, C++) reads an optional `platform_file` (JSON, at most 16384 bytes, `capabilities_version` 1) and sends it as `platform` in its capabilities message. A bad file is a config error (exit 2). Shared conformance vectors `platform_file` in `P2P-AI-Nodes/spec/vectors.json` (generated by `spec/gen_vectors.py`); every language's tests consume them. NODE-SPEC sections 3 and 10.
- `deploy/probe-platform.sh`: writes the record for the container it runs in (OS, architecture, and the versions of `python3`, `node`, `go`, `rustc`, `gcc`, `g++`, `clang`, `java` and their tools). Copied into all five node images; the entrypoint runs it when `P2P_NODE_PLATFORM=auto` (the default). `P2P_NODE_PLATFORM=off` sends none; an absolute path sends the operator's own file. Passed through in `docker-compose.yml`, `deploy/compose.yml` and `deploy/peer-node/compose.yml`. Documented in [commands/probe-platform.md](commands/probe-platform.md).
- Go gateway: validates the record field by field (`platform_caps.go`), stores it as `self_reported`, lists it at `GET /v1/peers/capabilities` (any API key; no peer ids or hardware), and routes chat requests with a `requirements` object (`languages` such as `python>=3.12`, `tools`, `os`, `distro`, `arch`, `mcp_toolkit`) only to peers that meet them. No match is a 503 that names the requirements; an unknown key is a 400. Documented in [features/peer-capabilities.md](features/peer-capabilities.md) and `P2P-AI-Gateways/SPEC.md`.
- `deploy/smoke.py`: checks the listing (one peer, record v1, `linux`, `self_reported`), a request with met requirements (200), unmet requirements (503) and an unknown requirements key (400). Skipped when the gateway has no listing (404).

### Changed
- Docs: [platform-roadmap.md](platform-roadmap.md) (section 3 and phase 2), [MASTER-TODO.md](MASTER-TODO.md) section 11, [commands/node-entrypoint.md](commands/node-entrypoint.md), [configuration/docker-compose.md](configuration/docker-compose.md), [configuration/peer-node-compose.md](configuration/peer-node-compose.md) and the docs index.

### Verification
- Go gateway: `go vet ./...` and `go test ./...` pass; new `platform_caps_test.go` (valid record; 10 hostile or malformed records dropped; requirement parsing with 5 refused inputs; 13 match/no-match cases; deny by default for a node without a record; end to end over the real attachment protocol: no record means 503, a record makes the request route on both APIs, unmet is 503, an unknown key 400, the listing needs a key and shows no peer id, a record with HTML in it is dropped whole and never reaches the listing; the probe script's output on the test host is accepted).
- Nodes: Go `go test ./...`; Python 75 passed, 1 skipped; TypeScript 71/71; Rust `cargo test` all pass; C++ 42/42 (`p2pnode_tests`, built locally against the same pinned library versions).
- `deploy/node-native-entrypoint.sh` run by hand with the Python node: `platform_file` written into `node.json`, which stays valid JSON; an unreadable or invalid `P2P_NODE_PLATFORM` exits 2. `docker compose config` passes for all three Compose files.
- Docker in the cloud Linux container, commit 08d17ea (2026-11-08, Docker 29.9.2): `deploy/compose.yml` with the mock Ollama for all five node images, approval off (smoke 15/15 each) and on (20/20 each), including the four capability checks. Images were built from the repository's Dockerfiles with the same pinned base-image digests pulled from `mirror.gcr.io` and with dependencies supplied offline (Go modules, hash-pinned wheels, the npm cache and vendored crates from the lockfiles; the C++ build used host-assembled FetchContent sources and the system zlib; `apk`/`apt` lines that only add CA certificates were left out or run through the session proxy). `deploy/probe-platform.sh` gives a valid v1 record in every image with no network and a read-only root. `scripts/compose-hardening-check.py --running` passes. The PR records which parts ran there.
- Docker in the cloud Linux container again on b85f9c1 (main 5d59aee merged in): `deploy/compose.yml` with the mock Ollama for all five node images, approval off 22/22 and on 27/27 each; `compose-hardening-check.py --running` passes.
- Docker on the maintainer's PC 2026-11-08 (b85f9c1, `docker-p2p --model llama3.2:1b`, Windows Docker Desktop): python, go, typescript, rust and cpp node images 215 PASS / 0 FAIL each (smoke 22/22). Every run removed its own Compose project.

## 2026-11-08 - Go gateway and Go node: nodes delete workspace copies the gateway no longer lists (slice D2a)

### Added
- Keep-list: each time a Go node starts a session, the gateway sends it a signed `workspace_prune` command listing the workspace copies it sent to that node. The node deletes every other copy that workspace sync made (`prj-<id>` folders, their manifests and leftovers), never other workspaces, and skips a copy that is being built. This removes copies of projects deleted while the node was away, copies of projects that moved to another node, and copies from before a gateway restart. Node capability feature `prune_v1`; NODE-SPEC section 3.4. Guide: [features/node-workspace-sync.md](features/node-workspace-sync.md), section "Keep-list".
- When a project's copy moves to another node, the gateway sends `workspace_drop` to the node that held it, if that node is still attached.
- Gateway helpers `grantFiles` and `revokeGrant` (`node_workspace.go`), so other signed commands that carry file references (planned: job inputs) use the same per-command fetch grants.

### Fixed
- Go gateway: `Close` now waits (up to 5 s) for the upload sweep and malware-scan workers, and a scan in progress is cancelled on shutdown without recording a result (the file stays pending and is scanned at the next start). Before, a worker could still write into the data directory after shutdown. Gateway tests now close each test gateway before its temporary directory is removed; this ends an intermittent `TempDir RemoveAll cleanup: directory not empty` failure (about 1 in 7 full runs), reported by the admin GUI thread.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go` (new `node_workspace_prune_test.go`: keep-list contents, once per session, only for `prune_v1` nodes, oversized list not sent, drop on move and none for a node that keeps the project, grant helpers incl. another peer, another owner, revoked and expired grants; new `gateway_close_test.go`) and in `P2P-AI-Nodes/Go` (new `workspace_prune_test.go`: removal in every form, kept copies, job and wrongly named folders untouched, busy copy skipped, eight malformed lists deleting nothing, policy gate). The full gateway suite passed 12 runs in a row.
- Mutation checks: 22 of 22 seeded faults make a test fail.
- Real binaries on loopback: two projects copied to a Go node, gateway restarted, the node reattached and logged `prune removed 2`, the job workspace stayed. Docker check on `docker-compose.yml` (Go gateway and Go node test images from this commit's binaries, hardened as in the repo): the D1 steps all pass again, and the keep-list is sent on each node session.

## 2026-11-08 - Web app moved to `P2P-AI-Web/TypeScript`

### Changed
- The web app moved from the legacy folder `p2p-ai-model-network/web/` to `P2P-AI-Web/TypeScript/`, following the
  `<Project>/<Language>/` convention ([MASTER-TODO.md](MASTER-TODO.md) section 13, R-063). The code is unchanged apart
  from one path in a comment in `src/lib/db.ts`; `git log --follow` keeps each file's history.
- Every path that pointed at the old folder now points at the new one: the root `docker-compose.yml` build context, the
  CI web job and its `npm audit` loop, Dependabot's npm directory (so dependency alerts keep covering the web app),
  `scripts/{build,lint,test}-all.{sh,ps1}`, `scripts/e2e-tiers.ps1`, `scripts/p2p.py`, `scripts/release.py`,
  `setup-p2p-network.sh`, and the docs that give the path as a location or a link. Older CHANGELOG and SECURITY-LOG
  entries and the 2026-11 integration audit keep the old path, because they describe the tree as it was then.
- New `P2P-AI-Web/README.md` (project page, like the gateway and node folders). `p2p-ai-model-network/README.md` and
  `BUILD.md` now list only what is still there (`protocol/`, `cli/`, `database/`). README, DECISIONS (ADR-012 update),
  REQUIREMENTS_TRACEABILITY (R-063), production-readiness and MASTER-TODO section 13 say the web app has moved and
  the C++ runtime has not; that move waits for PR #52, which changes 39 files in `distributed-ai-model-network/`.

### Verification
- In `P2P-AI-Web/TypeScript`: `npm run lint`, `npm run typecheck`, `npx vitest run` (6 files, 93 tests) and
  `npm run build` pass.
- `docker compose -f docker-compose.yml config` (placeholder secrets) resolves the web build context to
  `P2P-AI-Web/TypeScript`; `scripts/compose-hardening-check.py -f docker-compose.yml --placeholders` 42 passed, 0 failed;
  `pytest scripts/test_release.py scripts/test_compose_hardening_check.py scripts/test_p2p_network_check.py` 25 passed;
  `bash -n` on the changed shell scripts and `py_compile` on `p2p.py` and `release.py` pass. The PowerShell scripts were
  not run (no PowerShell here); their only change is the folder string.
- A relative-link check over every tracked Markdown file finds no broken links (none before the move either).

## 2026-11-08 - Go gateway scheduler: node states, per-GPU VRAM reservations, scored placement, idle unload

### Added
- Go gateway scheduler (`P2P-AI-Gateways/Go/internal/gateway/scheduler.go`), documented in [features/gateway-scheduler.md](features/gateway-scheduler.md):
  - Memory ledger per node and per GPU. Attached nodes are fitted per reported GPU (capped at the approved `max_vram_gb`); a model must fit on one GPU; capacity is never added up across GPUs or peers. Loaded models reported by attached nodes (with `vram_bytes`) are booked as residents.
  - Atomic reservations: memory is reserved under the registry lock right before a request is sent, and re-checked, so concurrent requests cannot over-allocate a GPU. Requests for a resident model share it; idle models are evicted least recently used first; a node's `max_loaded_models` is respected.
  - Node states `offline`, `quarantined`, `draining`, `provisioning`, `busy`, `ready`, shown in `GET /v1/status` together with per-device `total_gb` / `reserved_gb` / `free_gb`, resident models, measured tokens/s and failure rate.
  - Scoring inside a tier by model affinity, free memory, queue, measured speed (Ollama `eval_count` / `eval_duration`) and failure rate. `POST /v1/admin/scheduler/explain` shows every candidate's breakdown and every excluded node's reason; admin reads of `GET /v1/jobs/{id}` include `schedule` for the node that served the job.
  - `POST /v1/admin/nodes/state` (admin): drain, quarantine or clear a node by name; kept across re-registration.
  - Idle-TTL unload policy: `GATEWAY_MODEL_IDLE_TTL_SEC` (default 900, 0 = off). Attached nodes get a signed `unload_model` for idle models, except their last loaded one.
  - `GATEWAY_NODE_QUARANTINE_SEC` (default 30) and `GATEWAY_NODE_MAX_INFLIGHT` (default 0 = no cap). All three are range-checked at start-up and passed through by the root `docker-compose.yml`.

### Changed
- A node with 3 request failures in a row is now quarantined for `GATEWAY_NODE_QUARANTINE_SEC`; before, its next heartbeat put it straight back into routing. A success also resets the failure count now.
- Candidate order inside a tier is the scheduler score instead of "fewest requests in flight"; tier order (`climb`, `tiered`) is unchanged. In `tiered` mode the final-stage sort keeps the score order inside a tier.
- `Node.CanServe` now checks one device (not the node total) and `Registry.AddInflight` is kept for request types that do not reserve model memory, so callers outside the chat path keep working.
- When every candidate is full at the moment of sending (reservations taken by concurrent requests), the answer is `503 no_capacity` with `Retry-After` instead of sending the request anyway.
- Docs: `P2P-AI-Gateways/SPEC.md` (variables, endpoints, routing), [configuration/docker-compose.md](configuration/docker-compose.md), [MASTER-TODO.md](MASTER-TODO.md) section 6 (three items `[~]` until the Docker run), docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass. New `scheduler_test.go` (16 tests): 50 concurrent reservations for different models on one 10 GB GPU, only one succeeds; two 8 GB GPUs refuse a 13 GB model; sharing, LRU eviction and the loaded-model cap; quarantine (heartbeat does not lift it, expiry, admin clear); drain survives re-registration; `GATEWAY_NODE_MAX_INFLIGHT`; score order and explanation fields; idle TTL on HTTP and attached nodes (last model kept, unloading model not routed, failed unload recovers); speed EWMA; device clamping; config ranges; the admin routes (auth, validation, job explanation admin-only, status fields, 503 when nothing is routable); and an attached node with two GPUs that receives a correctly signed `unload_model` by digest.
- The admin GUI's config wizard (`configSchema` in `admin_ui.go`) lists the three new settings with the same ranges as `Config.Validate`; `TestConfigSchemaMatchesConfig` passes.
- Docker run on the maintainer's PC 2026-11-08 (`1613a25` on main `0980834`): `docker-p2p --model llama3.2:1b` with the python and go node images 207/0 each, `deploy/compose.yml` with the Go node and node approval on 23/23. No containers, volumes or networks were left behind.

## 2026-11-08 - Gateway admin GUI: cluster map, live jobs, node approvals, config wizard

### Added
- Go gateway `/admin` page rebuilt with six tabs: overview, cluster map (SVG of the tiers climbing to the apex and the distributed cluster, one dot per node by health and load), live jobs (refreshed every 2 s), node approvals (approve with limits, update, revoke; from PR #38), API keys, and a config wizard with home lab, small team and public presets that produces a `.env`. Documented in [features/gateway-admin-gui.md](features/gateway-admin-gui.md).
- Admin API: `GET /v1/admin/jobs`, `GET /v1/admin/config/schema`, `POST /v1/admin/config/validate` (runs the start-up rules on proposed settings without reading files or applying anything). Listed in `P2P-AI-Gateways/SPEC.md`.
- `admin_ui_test.go`: deny-by-default for known and unknown admin paths, page headers and no inline code, job list, schema-vs-config drift check, every preset validates, validator bad-input, no-echo and no-file-read cases.

### Changed
- Every `/v1/admin/*` path, `/v1/status` and `/api/pull` now needs an admin key before any route code runs (`adminGuard`); unknown admin paths answer 401/403 instead of 404 to non-admins.
- Admin page CSP is now `default-src 'none'` with explicit `'self'` sources; CSS moved to `/admin/app.css` (the old inline `<style>` was blocked by the old CSP). The admin key is kept in page memory instead of `sessionStorage` and is cleared after 15 minutes without input.
- `config.go`: `ConfigFromEnv` split into `parseEnv` and `Validate`, and `Validate` into `validateRules` (no I/O) plus the TLS file load; behaviour at start-up is unchanged.
- Docs: GUI-PLAN.md, [gui-roadmap.md](gui-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md) (item ticked, follow-ups listed), `P2P-AI-Gateways/Go/README.md`, the docs index.

### Verification
- `go vet ./...` and `go test ./...` in `P2P-AI-Gateways/Go` pass (6 new tests).
- The real gateway binary with three registered nodes and node approval on, driven by headless Chromium: all six tabs load with no console or CSP errors; the public preset with generated secrets passes the check; a negative rate is refused with its range; Disconnect clears the session.
- Docker on the maintainer's Windows 11 / Docker Desktop, commit `bac3a59` (on main `a88c23c`): `scripts/p2p.py docker-p2p --model llama3.2:1b` 207 PASS / 0 FAIL with the Python node and 207 PASS / 0 FAIL with the Go node; `deploy/compose.yml` with the Go node and approval on 23/23. Cleanup checked.
- Docker in a cloud container, same commit: `deploy/compose.yml` with the Python node, approval off 18/18 and approval on 23/23 (images built through the sandbox proxy with harness-only Dockerfile copies; the Go node image needs Alpine packages the sandbox cannot reach, so it ran on the PC).
- Rebased onto main `62ffe2e` before merging (#68, #72; the wizard schema gained `GATEWAY_WORKSPACE_SYNC`); Go tests pass again on the merged code.

## 2026-11-08 - Trust levels in the Python gateway

### Added
- `P2P-AI-Gateways/Python` now has the trust levels the TypeScript and Rust gateways got in PR #69 ([features/gateway-trust-levels.md](features/gateway-trust-levels.md)): `GATEWAY_NODE_TRUST`, `GATEWAY_DEFAULT_MIN_TRUST`, the private static node, `POST /v1/admin/nodes/{id}/trust`, key `min_trust` (state file too), the `X-P2P-Trust` header, the filter on every routing stage, 503 `no_eligible_node`, `trust` on jobs and in `GET /v1/status`. The live catalog (`/v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, `/api/show`) lists only models that nodes at or above the key's level serve, and embeddings follow the chat routing rule.
- `P2P-AI-Gateways/Python/tests/test_trust.py`: 8 tests.

### Fixed
- Python gateway: the maintenance loop iterated over the live node table while it waited on the local Ollama, so a node that registered at that moment raised `RuntimeError: dictionary changed size during iteration` and that pass skipped the rebalance and the key save. It now iterates over a snapshot.

### Changed
- [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md) section 9, [public-network.md](public-network.md), [MASTER-TODO.md](MASTER-TODO.md) section 12, the gateway README parity matrix, the Python README and `.env.example`: Python is listed as done; only the Go gateway remains.

## 2026-11-08 - Go gateway and Go node: copy a project workspace to a node (slice D1)

### Added
- Go gateway: `POST /v1/projects/{id}/workspace/sync` (editor) copies the project's current workspace version to an attached Go node; `GET` (viewer) shows the state of the last copy (`none`, `pending`, `ready`, `failed`, `stale`). The gateway sends a signed `workspace_materialize` command with every file's path, size and SHA-256 and a one-off fetch grant; the node downloads the files from the new node-port route `GET /v1/node/files/{file_id}` (session token plus `X-P2P-Grant`). Asking again for the same version on the same live node answers at once. Deleting a project, or the operator purge, sends `workspace_drop` to the node holding the copy. Off by default: `GATEWAY_WORKSPACE_SYNC=true` turns it on and needs `GATEWAY_NODE_LISTEN`. Guide: [features/node-workspace-sync.md](features/node-workspace-sync.md).
- Go node: `workspace_materialize` and `workspace_drop` commands, and the `workspace` capability (`features: ["sync_v1"]` plus its file-count and size limits). The node re-checks every path and size, reuses files it already holds with the same digest, verifies every byte, builds the tree in a hidden folder and swaps it in only when complete. Specified in `P2P-AI-Nodes/spec/NODE-SPEC.md` section 3.4.

### Changed
- Go node: every `workspace_*` and `archive_*` command now passes a policy decision (`WORKSPACE`: mode not `DISABLED`, trusted gateway, origin allowed by the node's mode) before it runs. Before, these commands skipped policy; a node in `PRIVATE` mode now refuses them unless the origin is `owner`.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go` (5 new tests in `node_workspace_test.go`: end to end with roles, ten refused fetches and a damaged record, failures and error codes, a node restart before and during a copy, settings) and in `P2P-AI-Nodes/Go` (3 new tests in `workspace_sync_test.go`: reuse and swap, 401/403/404/409/429/500 handling, a tampered and an oversized download, 25 refused commands plus limits and the busy lock, the policy gate).
- Mutation checks: 47 of 47 seeded faults in the new gateway and node code make a test fail.
- The real gateway and Go node binaries on loopback: a first copy (2 fetched), the same version answered at once, version 2 (1 fetched, 1 reused), node files equal to the uploads with mode 0600, a fetch without a session refused with 401, the node copy removed after the project was deleted; log lines carry ids and counts only.

## 2026-11-08 - Web app: project instructions on the APIs, Getting started page, public support page

### Added
- R-030: the OpenAI- and Ollama-compatible routes (`/api/v1/chat/completions`, `/api/chat`, `/api/generate`) accept an `X-P2P-Project` header or a `p2p_project` body field naming one of the caller's projects. Its instructions go first as a system message, its temperature and output length fill in what the request leaves out, and usage is recorded against the project. The Projects page shows each project's header line, and **Open chat** opens the chat with the project selected. [features/project-instructions.md](features/project-instructions.md).
- R-031: **Getting started** page (`/app/welcome`) with live progress from `GET /api/onboarding` (booleans only). New registrations land there; admins also get the operator checklist. [features/onboarding.md](features/onboarding.md).
- R-036: public **Support the network** page (`/support`): hardware per cluster, how to join in gateway and built-in mode, what runs on a contributor's machine and how it is protected, other ways to help, and the project's parts. Optional `SUPPORT_CONTACT` (Compose: `WEB_SUPPORT_CONTACT`). [features/support-page.md](features/support-page.md).
- Tests: `tests/unit/projects-onboarding.test.ts` (14: header and body field, defaults, usage attribution, BOLA, malformed ids, project delete, onboarding steps, contact-link schemes); e2e checks for the Getting started flow, the project header and preselect, and the public support page (no CSP violations, no live data).

### Changed
- The landing page shows the cluster catalog's names and minimum hardware instead of fixed text that disagreed with it (it said 24 GB for the apex cluster; the catalog says 64 GB), and its second button goes to `/support`.
- The web chat route uses the same `applyProject` helper as the APIs (same behaviour).
- Tool-call ids that the client leaves out are now made from `crypto.randomUUID()` instead of `Math.random()`.

### Fixed
- Deleting a project deleted its chats (`ON DELETE CASCADE` with foreign keys on), although the Projects page says they are kept. They now move to "Chats".

### Verification
- Node 26.13.0: `npm run lint` (0 errors), `npm run typecheck`, `npm test` 93/93, `npm run build`, Playwright 16/16 against the production build.
- Mutation checks, each caught by the new unit tests: owner check removed from the project lookup, chat detach removed from project delete, contact-link scheme allow-list widened, header/body mismatch check removed, blank-instructions check removed, request temperature no longer winning (6/6).

## 2026-11-08 - Go gateway: retention and data deletion

### Added
- Retention settings `GATEWAY_FILE_RETENTION_SEC` (uploads) and `GATEWAY_ARTIFACT_RETENTION_SEC` (job outputs registered without their own lifetime). Both default to 0, which keeps files until deleted as before; otherwise 3600 to 315360000 whole seconds, checked at start-up. Workspace files never expire on their own. Documented in [features/retention-and-data-deletion.md](features/retention-and-data-deletion.md).
- Operator routes (admin key): `GET /v1/admin/keys/{key_id}/data` (what a key holds on this replica), `DELETE /v1/admin/keys/{key_id}/data` (delete its upload sessions, files, artifacts, owned projects with every record, snapshot and session, and its memberships; works for deleted keys; reports `complete` and anything it could not remove), `GET /v1/admin/projects` (metadata of every project, `?owner=`, `?orphaned=1`, `?limit=`, `?offset=`) and `POST /v1/admin/projects/{id}/owner` (give a project to another existing user key).

### Changed
- `DELETE /v1/admin/keys/{id}` also returns `data_kept`, the data the revoked key still holds.
- Deleting a project removes its workspace records in one pass and one index write, and logs records it could not remove.

### Verification
- `go vet ./...` and `go test -race ./...` pass in `P2P-AI-Gateways/Go`, with 6 new tests in `admin_data_api_test.go` (admin-only access on all four routes, malformed ids, a full purge with a content file that cannot be removed and a retry, another key's project and a bystander's file surviving, the index reloaded from disk, a project file that cannot be removed, list filters, paging and order, six refused transfer targets, the project cap, quota moving with a transfer, retention settings and expiry of each record kind) and 1 in `internal/uploads` (purge of busy, open and completed sessions, another owner untouched, restart).
- Mutation checks: 38 of 38 seeded faults make a test fail.
- The real gateway binary on loopback with the examples from the feature page: a 60 s retention refused at start-up; an upload kept for 86400 s; summary, key delete with `data_kept`, orphan list, transfer (the admin key refused as target), the new owner reading the workspace file, purge (`complete: true`, the upload's content file and the staged session gone, the workspace copy kept), user keys refused with 403; the audit log lines carry ids and counts only.

## 2026-11-08 - Python gateway: the same routes; generation options bounded in Go and Python

### Added
- Python gateway (`P2P-AI-Gateways/Python/p2p_gateway/api_routes.py`): the live per-key catalog (`/v1/models`, `/v1/models/{id}`, `/api/tags`, `/api/ps`, ETag), model allow-lists on keys (`models`), `POST /v1/completions` (streaming and not), `/v1/embeddings`, `/api/embed`, `/api/embeddings`, `POST /api/show` and admin `POST /api/pull` (local Ollama only, as this gateway has no attached nodes). Same wire formats and error codes as the Go gateway. [features/gateway-api-routes.md](features/gateway-api-routes.md) section 2.8 lists the differences.
- Go and Python gateways: `GATEWAY_MAX_OUTPUT_TOKENS` (default 4096, 1 to 1000000) is the default and the cap for the tokens one request may generate. It is shown in `GET /v1/status` as `limits.max_output_tokens`.

### Changed
- Go and Python gateways: generation options are validated on every inference API (`options.go`, `options.py`): output tokens, temperature (0 to 2), top-p (0 to 1), top-k (0 to 1000), seed (integer), num_ctx (1 to 131072), stop (≤ 4 strings for OpenAI APIs, ≤ 16 for Ollama, ≤ 200 bytes each). Invalid values now get 400; before, some were ignored and others reached the node unchecked. `max_tokens`/`num_predict` that are absent, `-1`/`-2` or above the cap are set to the cap. OpenAI chat now also forwards `seed` and `stop`. Found by the gateway fuzz tests of the production-readiness work.
- Go and Python gateways: a local Ollama model that fails the `/api/pull` digest check is kept out of routing and the catalog before it is deleted, and stays out if the delete fails. That case now answers `digest_mismatch_not_removed` and logs a `SECURITY` line.

- Python gateway metrics: the new routes are counted under the existing `inference`, `models` and `admin` route classes, as in the Go gateway (no new labels).

### Fixed
- Python gateway: the gateway's own Ollama never recovered from three failed requests, because the `/api/tags` refresh did not clear its failure count. The refresh now counts as a heartbeat, as in the Go gateway.

### Verification
- Python: `python -m unittest discover -s . -t . -p "test_*.py"` in `P2P-AI-Gateways/Python`: 39 tests pass (1 skipped, the live-Ollama test), 11 of them new in `tests/test_api_routes.py`. Mutation checks: removing the inference allow-list check, the vector validation, the catalog's online/failure filter, the single-pull guard, the `/api/show` field filter or the digest check each makes a test fail.
- Python, local run (cloud session): the real gateway process with `deploy/mock_ollama.py` as its Ollama. Catalog, ETag 304, `/api/show`, streamed `/v1/completions` (text_completion events, finish reason, usage, `[DONE]`), allow-listed key (404 outside the list), `/api/pull` (user key 403, success, digest mismatch) behave as documented. This run found the local-Ollama recovery bug above. Non-streamed calls could not be checked this way because the mock always streams.
- Go: `go vet ./...` and `go test -race ./...` pass with 3 new tests in `options_test.go` and the extended `TestPullLocal` (failed delete). Mutation check: dropping the output cap makes a test fail.

## 2026-11-08 - Go gateway: live per-key model catalog, completions, embeddings, show, ps and admin pull

### Added
- Go gateway: `GET /v1/models`, `GET /api/tags` and the new `GET /api/ps` come from a live catalog: a model is listed only while an online, healthy node that routing would pick serves it, so a node that stops heartbeating drops out at its heartbeat timeout. Entries carry a `p2p` extension (`providers`, `clusters`, `digests`, `embeddings`), and answers have an `ETag` (`If-None-Match` → 304). New `GET /v1/models/{id}`.
- API keys can carry a model allow-list (`models` on `POST /v1/admin/keys`: names or `prefix*`, at most 64). The catalog, chat, generate, completions, embeddings and `/api/show` all apply it; a refused model answers 404 like an unknown one. `GET /v1/admin/keys` shows it.
- `POST /v1/completions` (legacy OpenAI text completion), streaming and not, through the normal routing, quota and metering path.
- `POST /v1/embeddings` (float or base64), `POST /api/embed` and `POST /api/embeddings`: HMAC-signed `/api/embed` calls to HTTP nodes with failover, validated vectors and metered prompt tokens.
- `POST /api/show`: metadata from the gateway's own Ollama (without `modelfile` and `license`), or a minimal answer from the catalog.
- `POST /api/pull` (admin): signed NODE-SPEC `load_model` to chosen attached peers, and/or a pull into the gateway's own Ollama with a digest check (a mismatching model is deleted). One pull at a time.
- [features/gateway-api-routes.md](features/gateway-api-routes.md).
- `deploy/smoke.py`: seven checks for the new routes while the node is routed (catalog, `/api/ps`, `/api/show`, completions through the node, embeddings 503 for attached-only models, user key refused on `/api/pull`, model-limited key). Documented in [commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md).

### Changed
- Chat and embeddings share one concurrency-slot helper (`acquireSlots`); behaviour unchanged.
- Metrics: the new routes are counted under the existing `inference`, `models` and `admin` route classes (no new labels).
- Docs: `P2P-AI-Gateways/SPEC.md` (auth and endpoint table), `P2P-AI-Gateways/README.md` parity matrix, [protocol-and-api.md](protocol-and-api.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-009 and R-020, [MASTER-TODO.md](MASTER-TODO.md) section 3, the docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass, with 13 new tests in `api_routes_test.go` (catalog filtering and allow-lists, allow-list validation and fail-closed loading, stale and failing nodes, ETag, attached-node digests, `/api/show` field filtering, completions non-stream, stream and refusals, embeddings formats, metering, failover and validation, attached-only 503, local and attached pull, digest mismatch, one pull at a time). Mutation checks: removing the inference allow-list check, the catalog's online/failure filter, the vector validation or the single-pull guard each makes a test fail.
- Local run (cloud session, 2026-11-08): the real gateway binary, the real Python node and `deploy/mock_ollama.py`. `deploy/smoke.py` 18/18 (the seven new checks included). `/api/pull` against the real node: an already installed model loads (digest taken from the catalog); with `allow_pull: false` a new model is refused (`permission_denied`); with `allow_pull: true` a wrong digest is refused (`invalid_argument`) and the right one is pulled and appears in `/v1/models` at once.
- Docker run on the maintainer's PC (2026-11-08, 12:22 to 12:33 UTC, head 61b1f59), `scripts/p2p.py docker-p2p --model llama3.2:1b` with the Python and Go node images: both exit 0, 179 checks passed and 0 failed each, including the seven new smoke checks (live catalog, `/api/ps`, `/api/show`, completions through the node, embeddings 503 for attached-only models, user key refused on `/api/pull`, model-limited key). Not yet run with a real embedding model.

## 2026-11-08 - Go gateway: projects, versioned workspaces and snapshots

### Added
- Projects (`/v1/projects`): an owner plus members with the role `editor` or `viewer`; a key that is not a member gets 404. Documented in [features/projects-and-workspaces.md](features/projects-and-workspaces.md).
- Versioned workspaces: `POST /v1/projects/{id}/workspace/commit` applies adds (`file_id`), copies or renames (`copy_from`) and deletes together, only on the current `base_version` (409 `version_conflict` otherwise). Files are copied into records owned by the project, which `/v1/files` cannot reach. List and read with `GET /v1/projects/{id}/workspace`, `.../workspace/files` and `.../workspace/files/{path}` (`?download=1` or `HEAD` for content, with Range and ETag).
- Snapshots (`POST`, `GET .../snapshots`, `DELETE .../snapshots/{id}`), restore (`POST .../restore`, version-checked) and project ZIP exports (`POST .../exports`, current version or a snapshot, workspace paths kept as entry names).
- Sessions inside a project (`POST`, `GET .../sessions`, `GET /v1/sessions/{id}`); records only until agent runs (slice E).
- Workspace path rules: relative allow-list grammar; Windows device names refused as Windows judges them (`nul.tar.gz`, `CON .txt`, `COM¹`); no two paths that collide on a case-insensitive file system; no Unicode letters that have a second equivalent spelling.
- Metrics and access-log route class `projects` for `/v1/projects*` and `/v1/sessions/*`.

### Changed
- The per-key upload quota also counts the workspace records of projects the key owns (also when an editor commits).
- ZIP export entry names and the `SHA256SUMS` name are now made unique with the same case folding as workspace paths (catches `ſ`/`s` and the Kelvin sign, which lower-casing missed), and a Windows device name is judged by the text before the first dot (`NUL.tar.gz` was not prefixed before). `COM0`, `LPT0` and `COM¹`-`COM³`, `LPT¹`-`LPT³` were added to the device list.
- Stored upload filenames replace letters that have a second equivalent spelling (for example the Angstrom sign) with `_`.
- Gateway tests use a temporary directory for attachments and workspaces; before, tests that did not set them wrote to the production default `/data/...`, which also fails for a developer who is not root.

### Verification
- `go vet ./...` and `go test -race ./...` (three runs) pass in `P2P-AI-Gateways/Go`, with 11 new tests in `projects_api_test.go`: roles and outsiders, member validation, 40 unsafe paths, case and Unicode collisions, file-versus-directory, stale versions, malformed commits, moves, quarantined sources, owner quota with rollback, snapshot reference counts and the snapshot cap, six kinds of tampered snapshot file, project exports, sessions, project delete, store reload and corrupt project files, portable-name unit cases.
- Mutation checks: 23 of 25 seeded faults make a test fail. The two that do not are redundant layers: the `..` segment check (the trailing-dot rule also catches it) and the early version check (repeated under the store lock). An earlier survivor, a failed update left half-applied in memory, led to a new assertion; a race between restore and snapshot delete was removed by reading the snapshot under the store lock.
- The real gateway binary on loopback with the example from the feature page, plus a viewer key: commit, snapshot, member added, rename with `copy_from`, a stale commit (409), a `nul.tar.gz` path (400), viewer download (bytes match), viewer commit (403), snapshot export (ZIP digest matched, `sha256sum -c SHA256SUMS` passed, entry `src/main.go`), restore, outsider (404); project files 0600 in 0700 directories; the gateway restarted on the saved project files.

## 2026-11-08 - Scripted backup and restore of the stack's volumes

### Added
- `scripts/backup.py` with `list`, `backup`, `verify` and `restore` ([commands/backup.md](commands/backup.md)). One `.tar.gz` per Docker volume (by default every volume of the Compose project except the Ollama model caches), plus `manifest.json` and `SHA256SUMS`, in a new owner-only directory. Restore verifies checksums, manifest and every archive member first, keeps numeric owners and modes (including the volume root), refuses volumes in use and non-empty volumes without `--force`, and creates missing volumes with Compose labels. The volumes are read and written by a short-lived, digest-pinned Python helper container with no network, a read-only root and only the capability each step needs; archives stream through it, so no host tool other than Python and Docker is needed (Windows included).
- `scripts/test_backup.py` (10 unit tests: pack/unpack round trip, `--clear`, eight hostile archive members rejected by the host check, the helper's own extraction filter refusing `..`, tampered archive, manifest path injection, bad names, locked-down helper command).

### Changed
- DEPLOYMENT.md production checklist item 8 and [production-readiness.md](production-readiness.md) point to the script.

### Verification
- Docker Desktop on the maintainer's Windows 11 PC, `deploy/compose.yml` (gateway + Python node + mock Ollama, project `p2p-ai-baktest`): smoke passed; backup refused while the stack ran; backup after `stop` (3 volumes); verify; `down --volumes`; restore into fresh volumes; every file's owner (10001), mode (0700 dirs, 0600 keys, root 0700) and SHA-256 identical before and after; restore refused on non-empty volumes; `--force` restore; stack up again and smoke passed with the same gateway public key; verify of a copy with one changed byte failed (checksum mismatch); backup directory ACL was owner-only. Unit tests 10/10 in the sandbox (Linux); on Windows 9/10 before the mode check was limited to POSIX hosts.

## 2026-11-08 - Signed releases: release.py and the manual release procedure

### Added
- `scripts/release.py` with `keygen`, `build`, `package`, `scan`, `publish`, `sign` and `verify` ([commands/release.md](commands/release.md)). A release is `dist/<version>/`: each image as a `docker save` tarball, an SPDX 2.3 and a CycloneDX SBOM per image (syft), the trivy report per image, the source archive (`git archive`), `images.txt`, and a cosign-signed `SHA256SUMS` over all of it. `publish` pushes the images, signs each registry digest and attaches the SPDX SBOM as a signed attestation. cosign v3.1.3, syft v1.55.0 and trivy 0.76.1 run as digest-pinned containers, so the host needs only Python, git and Docker (Windows included).
- `scripts/test_release.py` (9 unit tests: version, prefix and SHA256SUMS validation including traversal attempts, key directory inside the repository refused, weak passphrase refused, tool containers offline and hardened, passphrase never on a command line).
- [features/release-process.md](features/release-process.md): the manual test gates (static/unit, gitleaks, dependency audits, Docker gates for all five node languages, hardening `--running`) and the release steps, for while GitHub Actions minutes are used up.

### Verification
- Docker Desktop on the maintainer's Windows 11 PC, local unpushed tag `v0.0.0-rc.1`, images `gateway` and `ingress`: build refused without the tag; keygen; keygen refused to overwrite; build; package (2 tarballs, 4 SBOMs, source archive); scan (0 findings in both); sign; verify PASS on all 8 files; verify with a different key fails (invalid signature); verify after changing one byte of `images.txt` fails on that file; verify after restoring it passes. `scripts/test_release.py` 9/9 on the PC and in the sandbox.
- Not run: `publish` and `verify --images` (no registry account used in testing).

## 2026-11-08 - Resource limits and a hardening check for every Compose service

### Added
- `scripts/compose-hardening-check.py` and its unit tests: checks every service of a Compose file for `cap_drop: [ALL]`, `no-new-privileges`, no unconfined seccomp/AppArmor/SELinux option, not privileged, no host namespaces or Docker socket, a read-only root filesystem, memory and pids limits and loopback-only ports. `--running PROJECT` checks the running containers and reads `Seccomp: 2` and `NoNewPrivs: 1` from `/proc/1/status` in each. Documented in [commands/compose-hardening-check.md](commands/compose-hardening-check.md).
- `P2P_OLLAMA_MEM_GB` (default 8) in the root `docker-compose.yml` and `deploy/peer-node/compose.yml` (and `.env.example`).

### Changed
- Every service in `docker-compose.yml` (including the optional `postgres`), `deploy/compose.yml`, `deploy/peer-node/compose.yml` and `deploy/gateway/compose.yml` has `mem_limit`, `memswap_limit` and `pids_limit`, and a `cpus` limit where a fixed value is safe (table in [configuration/docker-compose.md](configuration/docker-compose.md); the public gateway in [configuration/gateway-compose.md](configuration/gateway-compose.md)). CI checks all of them, including the peer-node GPU and TLS-test overlays.
- The node services report `P2P_NODE_RAM_GB` = the Ollama limit by default in the real-Ollama stacks, and 4 in `deploy/compose.yml` (mock Ollama), because their own container is now limited to 512 MiB: reporting that limit made the gateway answer 503 `no_capacity` for a 1b model.
- The legacy `ollama` and `ollama-model-init` services, `p2p-runtime-tests` and `redis` got `cap_drop: [ALL]` and `no-new-privileges`; `ollama`, `ollama-model-init` and `redis` also a read-only root filesystem. `redis` runs as the image's `redis` user.

### Verification
- `docker compose config` and the checker on every file and profile: root file with all profiles 166/0, `deploy/compose.yml` 56/0, peer-node 42/0 (also with the GPU and TLS-test overlays), `deploy/gateway/compose.yml` 13/0 with `--allow-public-ports`. Unit tests 13/13.
- Docker on the maintainer's Windows 11 / Docker Desktop 29.9.2: `scripts/p2p.py docker-p2p --model llama3.2:1b` passed for all five node languages with `--running` on each live stack (`Seccomp: 2` and `NoNewPrivs: 1` in every container). `deploy/compose.yml` with `--running` and `smoke.py` passed for all five node languages with approval off and on (10/10). The first run of that stack failed with 503 `no_capacity` for every image because the node reported its 512 MiB limit as RAM, which is why the stack now sets `P2P_NODE_RAM_GB`.
- After the rebase onto `main` (b3722e8): static checks, the python deploy stack with approval off and on, and the optional `postgres` (healthy, `--running` 7/0, 512 MiB / 256 pids / 2 CPUs, seccomp active).

## 2026-11-08 - Legacy worker policy gate removed

### Removed
- `p2p-ai-model-network/worker/` (Go policy gate, 123 lines plus tests). Every rule it had is in `P2P-AI-Nodes/Go/internal/node/policy.go` and in the shared policy vectors (`P2P-AI-Nodes/spec/vectors.json`, 31 cases) that all five node languages test. The vectors cover each legacy test case (unknown op such as `EXEC_SHELL`, model by name, digest not allow-listed, model cap, not loaded, context too large or negative, overheating, untrusted gateway, disabled) plus the hard 2-model cap, CPU load and contribution modes. Nothing in the repository imported the module.

### Changed
- CI: the module is out of the Go matrix and the `govulncheck` loop. `scripts/test-all.sh` and `.ps1` have no "Worker Go" step.
- Docs: `BUILD.md`, `CONTRIBUTING.md`, [architecture.md](architecture.md) (the component row now points at the node policy), [production-readiness.md](production-readiness.md), [INTEGRATION_AUDIT_PREVIOUS_WORK.md](INTEGRATION_AUDIT_PREVIOUS_WORK.md), the legacy folder's BUILD, README, TODO and memory pages, and [MASTER-TODO.md](MASTER-TODO.md) section 13 (Project B leftovers ticked).

## 2026-11-08 - Trust levels in the TypeScript and Rust gateways

### Added
- Trust levels `private` > `trusted` > `public` ([features/gateway-trust-levels.md](features/gateway-trust-levels.md), design in [public-network.md](public-network.md) section 2), in `P2P-AI-Gateways/TypeScript` and `P2P-AI-Gateways/Rust`:
  - settings `GATEWAY_NODE_TRUST` (`trusted` or `public`, default `trusted`) and `GATEWAY_DEFAULT_MIN_TRUST` (default `trusted`);
  - the static `GATEWAY_OLLAMA_URL` node is `private`; enrolled nodes get `GATEWAY_NODE_TRUST`; a `trust` field sent by a node is ignored;
  - `POST /v1/admin/nodes/{id}/trust` (admin) sets one node's level and logs the change;
  - key field `min_trust` on `POST /v1/admin/keys`, shown in the key list and kept in the state file;
  - request header `X-P2P-Trust`, which can only raise the key's level;
  - every routing stage (climb order, tiered drafts, failover, distributed cluster) uses only nodes at or above the required level; otherwise 503 `no_eligible_node`, never a fallback;
  - `trust` on jobs and on nodes in `GET /v1/status`; model lists show only models the key may use.
- Tests: 8 TypeScript tests and 7 Rust tests named `trust`.

### Changed
- [P2P-AI-Gateways/SPEC.md](../P2P-AI-Gateways/SPEC.md): new section 9 (trust levels). The stale second `METRICS_TOKEN` row ("Go gateway only") is removed.
- [public-network.md](public-network.md) (status, sections 2.2, 2.5, 9 and 12), [MASTER-TODO.md](MASTER-TODO.md) section 12, the TypeScript and Rust gateway READMEs and [features/gateway-metrics.md](features/gateway-metrics.md) (error code list).

## 2026-11-08 - control.proto compiles, lints and has a breaking-change check

### Added
- `p2p-ai-model-network/protocol/buf.yaml`: STANDARD lint rules with two naming exceptions, and FILE breaking-change rules ([configuration/protocol-buf-yaml.md](configuration/protocol-buf-yaml.md)).
- `p2p-ai-model-network/protocol/package.json` and `package-lock.json`: the buf CLI 1.74.0, pinned exactly with integrity hashes, and the scripts `build`, `lint` and `breaking` ([commands/proto-lint.md](commands/proto-lint.md)).
- CI job `protocol`: `npm ci --ignore-scripts`, `npm run lint`, and `npm run breaking` on pull requests. `scripts/lint-all.sh` and `.ps1` run the lint too. Dependabot proposes buf updates monthly.

### Changed
- `control.proto`: the gRPC service is renamed from `Gateway` to `GatewayService` (buf rule SERVICE_SUFFIX). Nothing implements the service yet; message names, field numbers and JSON names are unchanged. Its status comment now says it compiles and lints. That rename is the only difference `buf breaking` reports against the old `main`.
- `p2p-ai-model-network/BUILD.md`, its README and TODO, [api-reference.md](api-reference.md) and [MASTER-TODO.md](MASTER-TODO.md) section 13 updated.

### Verification
- `npm run lint`: clean (exit 0). With the two exceptions removed, buf reports exactly those two rules plus nothing else (exit 100). `buf breaking` against `origin/main` reports only the service rename. `npm audit`: 0 vulnerabilities (2026-11-08).

## 2026-11-08 - Manual tests for peer-node setup recorded as pending

### Changed
- [MASTER-TODO.md](MASTER-TODO.md) section 1: the two-host TLS test (stages 2 and 3), the TLS test with Dockerfile-built images and the full Windows `setup.ps1` start are marked "pending, the maintainer runs it manually", each with a link to the steps and to where the result is recorded. [testing/two-host-tls-test-plan.md](testing/two-host-tls-test-plan.md) and [commands/peer-node-tls-test.md](commands/peer-node-tls-test.md) say the same.

## 2026-11-08 - Public network design and policy templates

### Added
- [public-network.md](public-network.md): design for letting strangers run nodes (MASTER-TODO section 12, roadmap M8). It covers trust levels `private`, `trusted` and `public`. A node's level is set only by the operator, and each key and request sets a minimum level. The level is checked on every stage, with no fallback, so sensitive prompts never reach public nodes. It also covers known-answer and duplicate checks for bad output, digest checks, reputation and quarantine, Sybil defences, a contribution ledger, and what is not promised. Not built yet; the gateway work is next.
- [policies/](policies/README.md): templates for an acceptable use policy, contributor terms (consent) and incident response. They have placeholders for contacts and retention periods and need review before an operator publishes them.

### Changed
- [security-model.md](security-model.md): the "known vulnerabilities" list described the October code (unsigned web session cookie, fail-open web rate limits, Go gateway without auth or TLS). All three are fixed, checked against the code. The prompt-privacy row now links the design.
- [MASTER-TODO.md](MASTER-TODO.md) section 12: four items marked partly done (designed or drafted), with links. [architecture.md](architecture.md) and the runtime's THREAT-MODEL link the design from their trust profile tables. Docs index updated.

## 2026-11-08 - One-command peer-node setup, public gateway Compose file, optional PostgreSQL

### Added
- `deploy/peer-node/setup.sh` (Linux, macOS) and `deploy/peer-node/setup.ps1` (Windows, PowerShell 5.1 and 7): one command turns the gateway operator's address, gateway id, public key and enrollment token into a running peer node. They check Docker, validate every value with the entrypoint's allow-lists, take the token only from a file, stdin or a hidden prompt (never an argument), check the key and id against the live gateway's `GET /v1/node/identity` over verified https (optional certificate pin), write `.env`, `gateway/` and `secrets/` with safe permissions, download the model and start the node. Options for a GPU (`--nvidia`, `--gpus`), private CA, published image and automation (`-y`, `--token-stdin`). Documented in [commands/peer-node-setup.md](commands/peer-node-setup.md).
- `deploy/peer-node/compose.gpu.yml`: optional override that gives Ollama the NVIDIA GPU (replaces the commented-out block in `compose.yml`).
- `deploy/gateway/compose.yml` and `.env.example`: the public gateway that peer nodes on other machines attach to. Go gateway only, TLS on the API and the node port (no `GATEWAY_ALLOW_INSECURE_HTTP`), node approval on by default with an approvals file, node port published, API on loopback by default, JSON logs and the access log on (`GATEWAY_LOG_FORMAT`, `GATEWAY_ACCESS_LOG` from #39), least-privilege container. Documented in [configuration/gateway-compose.md](configuration/gateway-compose.md).
- `scripts/peer-node-tls-test.sh` and `deploy/peer-node/compose.tls-test.yml` (test only): runs the public gateway file and an installer-built peer node as two separate Compose projects on one Linux host, over TLS with a test CA and pin, then `deploy/smoke.py` over https with approval on. Documented in [commands/peer-node-tls-test.md](commands/peer-node-tls-test.md).
- Optional PostgreSQL in the root `docker-compose.yml`, profile `postgres`, off by default: digest-pinned `postgres:18.6-alpine`, runs as UID 70 with no capabilities and a read-only root, password from a Compose secret file, SCRAM-SHA-256 for every login, alone on an internal `database` network with no host port. `python deploy/generate_env.py --postgres` creates the secret. Nothing connects to it yet.
- Docs: [DECISIONS.md](DECISIONS.md) ADR-017 (NodeBridge: retire from deployments, port, or keep), [features/gateway-replicas.md](features/gateway-replicas.md) (design for several gateway replicas with attached nodes), [testing/two-host-tls-test-plan.md](testing/two-host-tls-test-plan.md).

### Changed
- `docs/configuration/peer-node-compose.md`, DEPLOYMENT.md ("Run a peer node" now one command; new "Run a public gateway"), README.md, `deploy/README.md`, [configuration/docker-compose.md](configuration/docker-compose.md) (PostgreSQL profile), the NodeBridge README (links the ADR), the docs index and [MASTER-TODO.md](MASTER-TODO.md) section 1.
- `deploy/generate_env.py` takes `--postgres`.
- `.gitignore`: `deploy/gateway/tls/` and `/.secrets/`.

### Fixed
- The peer-node docs told suppliers to `chmod 600 secrets/enroll_token`. Compose bind-mounts that file into the node container, which runs as UID 10001, so on Linux the node could not read it and exited (`P2P_NODE_ENROLL_TOKEN_FILE is unreadable`). Reproduced with a Compose secret and a UID 10001 container. The folder is now 0700 and the file 0644 (the installers do this; Windows uses a user-only ACL). Docker Desktop was not affected, which is why the Windows runs passed.

### Verification
- `shellcheck` 0.11.0 clean for both new shell scripts.
- `scripts/peer-node-tls-test.sh --no-build` on Linux Docker Engine 29.9.2 (cloud test container): **ALL PASS**, 13 checks plus `deploy/smoke.py` 16/16 over https with approval on. The gateway and Go node binaries were built from this commit and copied onto the Dockerfiles' pinned `alpine:3.24` base with the real entrypoint, because image builds could not download packages there; a run with the Dockerfile-built images is still to do.
- The Go gateway with `GATEWAY_TLS_CERT`/`KEY` serves TLS 1.2 and 1.3 and refuses TLS 1.1 on both ports (`openssl s_client`).
- `setup.ps1` on the maintainer's Windows 11, Windows PowerShell 5.1 and PowerShell 7: 15/15 checks each against an https stand-in with a test CA (refusals, valid run, file encoding, ACL, `docker compose config` on the written `.env`). No containers were started in that run.
- PostgreSQL profile on Linux Docker Engine: healthy, `uid=70`, read-only root, `CapDrop [ALL]`, no published port; logins without a password or with a wrong one refused, with the secret accepted. `docker compose config -q` passes with and without the profile (the secret file is needed only when the profile runs).

## 2026-11-08 - Go gateway: artifact registry and ZIP exports

### Added
- Artifact routes: `GET /v1/artifacts` (optional `?job_id=`), `GET /v1/artifacts/{id}`, `GET/HEAD /v1/artifacts/{id}/download` (Range, ETag), `DELETE /v1/artifacts/{id}`, and `GET /v1/jobs/{job_id}/files`. Artifacts are store records with `source` `generated` (job output, with `job_id`, `peer_id`, `model_id`) or `export`. Documented in [features/artifacts-and-exports.md](features/artifacts-and-exports.md).
- `POST /v1/exports`: builds a ZIP from your own available files, with a `SHA256SUMS` manifest, unique entry names (case-insensitive), Windows device names prefixed, and every file re-hashed against its stored SHA-256. At most one export per key and two at a time per gateway.
- Gateway function `registerArtifact` for job outputs (type allow-list, size cap, quota, quarantine), for the node result path and the sandbox runner to call.
- File records can expire (`expires_at`); expired records are hidden at once and deleted by the minute sweep. Exports expire after `GATEWAY_EXPORT_TTL_SEC` (default 7 days). New `GATEWAY_EXPORT_MAX_FILES` (default 1000).
- File objects now include `source` (and `job_id`, `expires_at` when set).

### Verification
- `go vet ./...` and `go test -race ./...` pass, with 7 new tests in `artifacts_api_test.go` (ZIP contents and names, cross-key and non-artifact ids, refusals and limits, tampered stored file, quarantined input, capacity, registration and job listing, expiry and sweep, config). Mutation checks: removing the name de-duplication, the device-name prefix, the artifact-only check, the integrity check, the expiry check at read time or the export slot each makes a test fail (the slot mutation hangs the test).
- The real gateway binary on loopback with the example from the feature page: two uploads exported, ZIP digest matched the artifact's `sha256`, and `sha256sum -c SHA256SUMS` passed after unzipping.

## 2026-11-08 - Go gateway: resumable upload sessions, quarantine and Range downloads

### Added
- Go gateway upload sessions (`/v1/uploads`): create with name, size and SHA-256; upload fixed-size parts in any order with a SHA-256 header each (`PUT /v1/uploads/{id}/parts/{n}`); inspect (`GET`), complete (`POST .../complete`, idempotent) and abort (`DELETE`). Default limits: 1 GiB per file, 8 MiB parts, 24 h session lifetime, 10 GiB per key (stored plus pending), 20 GiB of pending uploads in total, 8 open sessions per key. New package `internal/uploads` (standard library only). Documented in [features/upload-sessions.md](features/upload-sessions.md).
- File-type allow-list for both upload routes: each allowed extension must match what content sniffing finds; HTML, SVG and XML are not accepted. `GATEWAY_UPLOAD_ALLOWED_EXTENSIONS` can narrow the list.
- Quarantine with optional ClamAV scanning (`GATEWAY_SCAN_CLAMD_ADDR`): files stay `quarantined` until clamd reports them clean; infected files become `rejected` and their bytes are deleted.
- File records report `state` and `scan_status`.
- Settings `GATEWAY_UPLOAD_DIR`, `GATEWAY_UPLOAD_MAX_FILE_BYTES`, `GATEWAY_UPLOAD_PART_BYTES`, `GATEWAY_UPLOAD_SESSION_TTL_SEC`, `GATEWAY_UPLOAD_OWNER_QUOTA_BYTES`, `GATEWAY_UPLOAD_STAGING_QUOTA_BYTES`, `GATEWAY_UPLOAD_MAX_OPEN_SESSIONS`, `GATEWAY_UPLOAD_ALLOWED_EXTENSIONS`, `GATEWAY_SCAN_CLAMD_ADDR`, all validated at start (also listed in `P2P-AI-Gateways/SPEC.md`).
- Design record for MASTER-TODO section 4 with the delivery order of the remaining slices (artifacts and ZIP export, projects and snapshots, signed workspace commands, agent runs, the Node.js MCP host, the remote MCP endpoint, extraction and retention): [features/files-workspaces-agents-mcp-design.md](features/files-workspaces-agents-mcp-design.md).

### Changed
- `GET /v1/files/{id}/content` now also answers `HEAD` and supports `Range`, `If-Range`, `If-None-Match` and `If-Modified-Since` (the ETag is the file's SHA-256), and sends `Content-Security-Policy: default-src 'none'; sandbox`.
- `POST /v1/files` checks the file type (415 when not allowed) and counts against the per-key upload quota.
- Metrics and access-log route class `files` for `/v1/files*` and `/v1/uploads*` (was `other`); [features/gateway-metrics.md](features/gateway-metrics.md) updated.
- A quarantined or rejected file is refused for download and in chat `attachments` with 409 `attachment_not_ready`.
- Docs: [GO_FILE_AGENT_HERMES_API.md](GO_FILE_AGENT_HERMES_API.md) section 16, [MASTER-TODO.md](MASTER-TODO.md) section 4, [features/file-attachments-and-agentic-workspaces.md](features/file-attachments-and-agentic-workspaces.md) and the docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass, including 11 new manager, policy and clamd tests and 6 new HTTP tests (cross-key access, wrong part sizes and digests, conflicting retries, disguised binaries and HTML, quotas, Range/HEAD/304/416, clean, infected and unreachable scanner, chat with a rejected file, config validation).
- The real gateway binary on loopback with the curl example from the feature page: a 3.3 MiB PDF in four 1 MiB parts, completed, then downloaded in two pieces with `Range` / `curl -C -`; the SHA-256 matched and the files were 0600 in 0700 directories.

## 2026-11-08 - Node Manager: tray icon, start/stop, settings, enrollment token, node log

### Added
- Node Manager (`P2P-AI-Nodes/Python/p2pmanager`) can now run the node, not only watch it:
  - **Start / Stop node** buttons. By default it runs the bundled Python node; `--node-exe PATH` runs a node of another language; `--no-node-control` keeps it view-only. `--start-node` starts the node with the manager.
  - **Node log**: the node's output (last 2000 lines) in the dashboard.
  - **Change settings**: a form for 16 safe settings (gateway URL, id and key, Ollama URL, mode, models, limits). It creates `node.json` on first run, keeps every other key, and is checked by the node's own validator before it is written.
  - **Gateway enrollment token**: pasted once, saved to an owner-only `enroll.token` next to the config, never shown again.
  - **Tray icon** (`--tray`): coloured status dot with Open dashboard, Start node, Stop node and Quit (Quit also stops the node it started). Optional packages pinned with hashes in `P2P-AI-Nodes/Python/requirements-gui.txt`.
  - `run-node` subcommand, so one packaged executable can be both manager and node (for the installer).
- [files/requirements-gui.md](files/requirements-gui.md): the tray dependency file, every entry, licences and update steps.
- `P2P-AI-Nodes/Python/tests/test_manager_control.py`: 49 tests.

### Changed
- [features/node-manager.md](features/node-manager.md) and [commands/p2pmanager.md](commands/p2pmanager.md) cover the new features, options and routes; `POST` is now accepted (only with the checks below), other write methods still get 405.
- [MASTER-TODO.md](MASTER-TODO.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-066, [gui-roadmap.md](gui-roadmap.md), `P2P-AI-Nodes/docs/GUI-PLAN.md`: tray app and control done; installers next.
- `.gitignore`: `enroll.token` and `*.token`, so a token the manager saves inside a checkout is never committed.

### Verification
- `python -m pytest tests` in `P2P-AI-Nodes/Python`: 162 passed, 1 skipped. `bandit -q -r p2pmanager`: no findings (two reviewed false positives marked `nosec` with the reason). `pyflakes`: clean.
- Browser run (Chromium via Playwright) with a real Python node, mock gateway and mock Ollama, starting from no `node.json`: an incomplete save was refused with the node's message; a complete save created the file; a short token was refused and the field cleared; a good token was saved (file 0600, not in the page); Start brought the node Online with its log visible; a save while running said to restart; Stop showed "Stopped (last exit code 0)"; 390 px width without horizontal scroll.
- Tray: start, stop, open link and Quit (which stopped the node) driven headless with pystray's Xorg backend under Xvfb. The icon itself was not drawn (no tray host there); to be checked on Windows with the installer.
- `pip-audit 2.10.1` (PyPI advisory data) on pystray 0.19.5, Pillow 13.0.0, six 1.17.0, python-xlib 0.33: no known vulnerabilities. `pip install --require-hashes -r requirements-gui.txt` succeeds in a fresh virtual environment.

## 2026-11-08 - Node Manager: local status dashboard for every node

### Added
- `P2P-AI-Nodes/Python/p2pmanager`: a read-only dashboard for a running node of any language. `python -m p2pmanager --config node.json` serves a page on `127.0.0.1:8095` showing whether the node runs and is registered, its peer id, mode, loaded models, hardware, job counters and the `node.json` settings (key and token files by path only). It reads only the node's loopback `/healthz` and `/status` (NODE-SPEC section 9). Standard library only. Documented in [features/node-manager.md](features/node-manager.md) and [commands/p2pmanager.md](commands/p2pmanager.md).
- `P2P-AI-Nodes/Python/tests/test_manager.py`: 39 tests, including non-loopback addresses, redirects, oversized and hostile status bodies, DNS rebinding, token reuse and expiry, path traversal, refused methods, and checks that key and token contents never appear in any response.

### Changed
- [gui-roadmap.md](gui-roadmap.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) R-066, [MASTER-TODO.md](MASTER-TODO.md) section 5, `P2P-AI-Nodes/docs/GUI-PLAN.md`, `P2P-AI-Nodes/README.md` and `P2P-AI-Nodes/Python/README.md`: the dashboard is done; the tray app, start/stop, config editor and installers are next.

### Verification
- `python -m pytest tests` in `P2P-AI-Nodes/Python`: 113 passed, 1 skipped (the real-Ollama test). `bandit -r p2pmanager` and `pyflakes`: no findings.
- Browser check per node language: Python, Go and TypeScript nodes show Online with every field; the Rust node shows "Running (registration not reported)" because its `/status` sends only peer id, mode and version (node gap, not fixed here). C++ not run (build downloads blocked in the cloud environment).
- Browser check (Chromium via Playwright): a real Python node against the mock gateway and mock Ollama, then the manager. The page showed Online, the peer id, hardware and config, no console errors, in light and dark mode and at 390 px width without horizontal scroll. A reused sign-in link got 403. After stopping the node the page showed "Node not running" within one poll and cleared the node fields.

## 2026-11-08 - Legacy gateway removed; one copy of the architecture decisions

### Removed
- `p2p-ai-model-network/gateway/` (legacy Go gateway: scheduler, cluster scheduler, compression config, Ollama facade, unpinned Dockerfile). It never compiled, was excluded from `test-all` and CI, and is replaced by `P2P-AI-Gateways/`. The code is in git history at `d3d57a6`. Its feature page `p2p-ai-model-network/docs/features/ollama-integration.md` is removed with it.
- `distributed-ai-model-network/docs/DECISIONS.md`, `p2p-ai-model-network/docs/DECISIONS.md` and `p2p-ai-model-network/docs/ROADMAP.md` (the ROADMAP was identical to the one kept in `distributed-ai-model-network/docs/`).

### Added
- [DECISIONS.md](DECISIONS.md): one list of architecture decisions for the whole repository. The two old copies agreed on ADR-001 to ADR-010 but gave ADR-011 to ADR-013 different meanings; a table at the top shows how they were merged. ADR-013 is updated with what exists today (Ed25519 verifier, mTLS transport, the stage worker's mandatory trust file). ADR-015 (compression is optional) was cited in `compression.hpp` but never written down; it is now. The old Project B ADR-013 is ADR-016.

### Changed
- Every doc, script and CI comment that pointed at the removed files: `README.md` (status line, ADR list, handoff order), `CONTRIBUTING.md`, `AI_INSTRUCTIONS.md`, `BUILD.md`, `DEPLOYMENT.md`, `NEXT_TODO.md`, `setup-p2p-network.sh` (its "start the gateway" hint now uses `P2P-AI-Gateways/Go`), `docker-compose.yml` and `.github/workflows/ci-cd.yml` (comments only), `scripts/test-all.sh` and `.ps1` (comments only), [architecture.md](architecture.md) (the Project B component table now lists the real gateway files), [features/compression.md](features/compression.md) (describes the gzip the gateways really do), [production-readiness.md](production-readiness.md) (also: all four gateways publish metrics now), [SECURITY.md](SECURITY.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) (R-063), [INTEGRATION_AUDIT_PREVIOUS_WORK.md](INTEGRATION_AUDIT_PREVIOUS_WORK.md), [features/ci-security-scanning.md](features/ci-security-scanning.md), `P2P-AI-Gateways/README.md`, and both legacy folders' README, docs index, TODO and memory pages. `p2p-ai-model-network/BUILD.md` is rewritten for what that folder still holds (web app, worker policy gate, draft `control.proto`, peer agent).
- [tutorials.md](tutorials.md): Tutorial 1 (first gateway and first request) now uses `P2P-AI-Gateways/Go`; Tutorial 3 is now "Add an API Route to the Gateways"; Tutorial 7 is now "Configure Tiers and Apex Routing" with the real `GATEWAY_*` settings. All three used the removed gateway.
- [MASTER-TODO.md](MASTER-TODO.md) section 13: legacy gateway removal and the single DECISIONS/ROADMAP copy ticked; the worker and `control.proto` leftovers marked partly done with the reason they stay; the folder move left open until the web app work has merged.

### Fixed
- `scripts/*.sh` and `setup-p2p-network.sh` are now executable in git (they were mode 644), so `scripts/test-all.sh` runs as written in `BUILD.md` instead of failing with "Permission denied". The CI jobs that call `scripts/ci-install-scanners.sh` directly (trivy, gitleaks) needed this too; CI has not run since the Actions minutes ran out, so that failure was never seen.

### Verification
- See [SECURITY-LOG.md](SECURITY-LOG.md), entry "Legacy gateway removed".

## 2026-11-08 - Prometheus metrics in the Python, TypeScript and Rust gateways

### Added
- `GET /metrics` in the Python, TypeScript and Rust gateways, the same as the Go gateway: same metric names, labels, buckets, token rules and 404 when `GATEWAY_METRICS_TOKEN` is empty. One dashboard now works for all four. `go_goroutines` stays Go only; `p2p_gateway_shared_state_enabled` is always 0 outside Go (no Redis). New files `p2p_gateway/metrics.py`, `src/metrics.ts`, `src/metrics.rs`; no new dependencies.

### Changed
- [features/gateway-metrics.md](features/gateway-metrics.md), `P2P-AI-Gateways/SPEC.md` (the `METRICS_TOKEN` row and a new `GET /metrics` endpoint row), `P2P-AI-Gateways/.env.example`, the Python, TypeScript and Rust READMEs, the docs index and [MASTER-TODO.md](MASTER-TODO.md) section 3.

### Fixed
- Rust gateway: `cargo clippy --all-targets -- -D warnings` is clean again with Rust 1.97 (10 style findings in older code, no behaviour change), so `scripts/lint-all.sh` no longer stops at the Rust step.

### Verification
- Python 35 passed / 1 skipped, TypeScript 24/24, Rust 21/21 e2e plus 3 unit tests, `cargo clippy -D warnings` clean, `cargo fmt --check` clean (cloud Linux container, 2026-11-08). Rust tests also pass with Rust 1.88, the Docker image's version. Details and mutation checks in [SECURITY-LOG.md](SECURITY-LOG.md).

## 2026-11-08 - To-do list split into work streams; four more out-of-date docs fixed

### Changed
- [MASTER-TODO.md](MASTER-TODO.md): new "Who is working on what" table that gives every section one work stream; platform phase 1 ticked (done in section 1); section 14 items for `BUILD.md`, `architecture.md`, `network-api.md`, the legacy security log and the traceability header ticked.
- `BUILD.md` rewritten for the current layout. It described the October 2026 "Project A / B" tree, a Go gateway that no longer compiles and a web app that was not yet in the repository.
- [architecture.md](architecture.md): the v0.1.0 "Included / Not included (TODO)" lists replaced with what `main` has today.
- [network-api.md](network-api.md): HTTP 429 described as implemented (rate, quota, concurrency and lockout limits, `Retry-After`), not "future".

### Fixed
- `p2p-ai-model-network/docs/SECURITY-LOG.md`: the zod 3 accepted risk (GHSA-mrhx-c7xc-m3w5) is recorded as closed; the web app already uses zod 4.6.7.

## 2026-11-08 - Web app: two-factor authentication, Argon2id passwords, node:sqlite decision

### Added
- Two-factor authentication for web accounts: TOTP authenticator apps (RFC 6238, `web/src/lib/totp.ts`) plus ten single-use recovery codes (`web/src/lib/mfa.ts`). With MFA on, `POST /api/auth/login` returns `{mfaRequired, challenge}` and no session, and `POST /api/auth/mfa/verify` completes sign-in. New routes `GET /api/auth/mfa` and `POST /api/auth/mfa/{setup,enable,disable,recovery-codes}`. Admins can reset another user's MFA (`PATCH /api/users/{id}` `{resetMfa: true}`). `MFA_REQUIRE_ADMIN=true` makes admin APIs refuse admins without MFA. `MFA_TOTP_ALGORITHM` (`SHA1` default, `SHA256`). New **Security** page, a sign-in code step, and a 2FA badge and **Reset 2FA** on *Users & caps*. Documented in [features/mfa.md](features/mfa.md).
- Argon2id password hashing (`crypto.argon2Sync`, Node >= 24.7) with the OWASP minimum parameters; scrypt (N=2^15, r=8, p=3) as the fallback on older Node; PBKDF2-HMAC-SHA256 (600 000 iterations) with `PASSWORD_HASH=pbkdf2` for FIPS systems. Old hashes are verified and upgraded at the next successful sign-in. Evaluation in [features/password-hashing.md](features/password-hashing.md).
- ADR-018 ([DECISIONS.md](DECISIONS.md)): keep `node:sqlite`, recorded as an accepted risk.
- Tables `user_mfa`, `mfa_recovery_codes`, `mfa_challenges` (created on start).
- Tests: `tests/unit/mfa.test.ts` (12 cases, RFC test vectors included), password-migration cases in `security.test.ts`, and a browser test that enrolls on the Security page and signs in with a recovery code.

### Changed
- CI `web` job runs on Node 26, the runtime image's major version. `scripts/test-all` keeps Node 22, which exercises the scrypt fallback.
- `GET /api/auth/me` includes `mfa: {enabled, required}`; `GET /api/users` includes `mfa`.
- `playwright.config.ts` gives the test server a random throwaway `WEB_DATA_KEY`.
- Docs: [configuration/web-env.md](configuration/web-env.md) (`MFA_REQUIRE_ADMIN`, `MFA_TOTP_ALGORITHM`, `PASSWORD_HASH`), the DEPLOYMENT.md production checklist (new item 7, MFA for admins), `WEB_PLATFORM.md`, [MASTER-TODO.md](MASTER-TODO.md) section 7 (two items ticked) and the docs index.

### Fixed
- (In #50) `secretbox.ts` read `WEB_DATA_KEY_FILE` through a dynamic path, which made Turbopack trace the whole project into the standalone output. The call is now marked `turbopackIgnore`, and the standalone output holds only `server.js`, `.next` and `node_modules` again.

### Verification
- `vitest` 79/79 on Node 26.13.0 (argon2id) and on Node 22.23 (scrypt fallback). `tsc`, `eslint` and `next build` pass. Playwright 15/15 against the production build on Node 26.
- Mutation checks (each made a test fail): no replay guard, no login challenge, a reusable challenge, reusable recovery codes, MFA changes allowed with an API key, no admin policy, no password re-check on disable, and other sessions not signed out on enable.

## 2026-11-08 - Web app: per-user gateway keys

### Added
- Per-user gateway keys (`web/src/lib/gateway-credentials.ts`): in gateway mode each web user chats with their own gateway key, issued through `POST /v1/admin/keys` (role `user`, the user's monthly cap) on their first chat, rotated when their cap changes, replaced once when the gateway rejects it, and deleted on the gateway when the user is disabled (queued by a database trigger and retried). `GATEWAY_PER_USER_KEYS` (`auto` default, `true`, `false`). Documented in [features/per-user-gateway-keys.md](features/per-user-gateway-keys.md).
- Encryption at rest for stored secrets (`web/src/lib/secretbox.ts`): AES-256-GCM with a random IV, bound to the row, with a key fingerprint. Key from `WEB_DATA_KEY` or `WEB_DATA_KEY_FILE`.
- Tables `gateway_credentials` and `gateway_key_revocations`, trigger `gateway_credentials_revoke` (created on start; existing databases get them automatically).
- `GET /api/users` shows each user's gateway key id (`gatewayKey`), never the secret.
- [configuration/web-env.md](configuration/web-env.md): every web app environment variable with its default, allowed values and security impact.
- Tests: `tests/unit/gateway-credentials.test.ts` (13 cases against an in-process fake gateway).

### Changed
- Root `docker-compose.yml` `web` passes `GATEWAY_PER_USER_KEYS` (`WEB_GATEWAY_PER_USER_KEYS`, default `auto`) and `WEB_DATA_KEY`. Without `WEB_DATA_KEY` nothing changes (shared key, as before), so `scripts/compose-smoke.py` and `scripts/p2p.py docker-p2p` behave as before.
- Job statistics after a gateway chat are read with the key that ran the job (the gateway shows a job only to its owner). Read-only calls use the admin key when no service key is set.
- DEPLOYMENT.md production checklist: new item 6 (per-user gateway keys), data-key backup note, web read-only root filesystem, monitoring of `/api/health/inference`.
- Docs: [configuration/docker-compose.md](configuration/docker-compose.md), `web/.env.example`, [MASTER-TODO.md](MASTER-TODO.md) section 7, docs index.

### Verification
- `npx vitest run` 64/64, `tsc --noEmit`, `eslint .`, `next build`, Playwright 14/14.
- Mutation checks: using the shared key in per-user mode, not deleting the row on disable, not rotating on a cap change, issuing `admin` keys, not dropping a rejected key, and removing the burst de-duplication each make a test fail.
- Against the real Go gateway binary (built from this tree) and the production web build: two users each got their own `web-user-<id>` key with role `user` and the 200000 default cap. The gateway authenticated each key (it answered 503 "no capacity", since no node was attached, rather than 401). Disabling one user removed its key from `GET /v1/admin/keys`, and the audit log showed `gateway_key_issued`, `gateway_key_revoked` and `gateway_key_deleted`. After a gateway restart with no state file, the next chat re-issued the key by itself.

## 2026-11-08 - Web app: nonce CSP, read-only container, separate inference health

### Added
- Web app per-request CSP nonces: `src/proxy.ts` (Next.js 16 proxy) gives every page request a fresh 128-bit nonce; `src/lib/csp.ts` builds the policies. Production pages allow only scripts and `<style>` blocks with that nonce (`'strict-dynamic'`), with no `'unsafe-inline'` or `'unsafe-eval'` for scripts. API routes and build assets get `default-src 'none'`. Documented in [features/content-security-policy.md](features/content-security-policy.md).
- `GET /api/health/inference`: inference readiness (gateway mode: gateway, nodes, models; built-in mode: peers, models, engine). Verdicts only, cached 10 s, rate-limited, 503 unless every check is `ok`. Documented in [features/health-endpoints.md](features/health-endpoints.md).
- Tests: `tests/unit/csp.test.ts` (nonce format and uniqueness, no unsafe script sources, header-injection guard); e2e checks for a fresh nonce per request, a spoofed request nonce being overwritten, no CSP violations on the login page, an injected `onerror` handler being blocked, and the inference health body.

### Changed
- Root layout calls `connection()`, so every page renders per request (needed for nonces).
- `next.config.ts` no longer sets the page CSP; it keeps the shared headers and sets the deny-all CSP for `/api/*` and `/_next/static/*`.
- `GET /api/health` is web liveness only (process + SQLite), returns `component: "web"`, and returns 503 instead of 500 when the database throws.
- Root `docker-compose.yml` `web`: `read_only: true`, tmpfs for `/tmp` (64 MiB) and `/app/.next/cache` (256 MiB), both `noexec,nosuid,nodev`; the health check probes `/api/health` instead of `/`.
- `scripts/compose-hardening-check.py`: `web` removed from `READ_WRITE_ALLOWLIST`; the check now requires its read-only root filesystem ([commands/compose-hardening-check.md](commands/compose-hardening-check.md)).
- Docs: [configuration/docker-compose.md](configuration/docker-compose.md) (web table, the read-only `TODO(security)` closed), [MASTER-TODO.md](MASTER-TODO.md) section 7 (three items ticked), `p2p-ai-model-network/docs/WEB_PLATFORM.md`, docs index.

### Verification
- `npx vitest run` 51/51, `npx tsc --noEmit`, `npx eslint .`, `npm run build` pass. `npx playwright test` 14/14 against the production build, including the browser UI tests (login, chat with stage progress, admin pages) under the new policy.
- A headless Chromium walk over `/`, `/login` and all nine `/app` pages, including one chat, logged no CSP violation; an injected `<img onerror>` did not run and logged one.
- Standalone image run with `--read-only`, the two tmpfs mounts, `--cap-drop ALL` and `no-new-privileges`: login, every page and a chat work, writes to `/app` fail with "Read-only file system", `/data` is writable. With an unreachable `GATEWAY_URL`, `/api/health` stays 200 and `/api/health/inference` returns 503 `gateway: fail`.

## 2026-11-08 - Signed execution plans and structured logs in the Go gateway; out-of-date docs rewritten

### Added
- Go gateway: signing of execution plans for the distributed (layer-sharded) runtime. `GATEWAY_PLAN_KEY_FILE` turns it on with a dedicated Ed25519 key (created owner-only, must differ from the node-command key). `POST /v1/admin/plans` validates the model digest, layer count, stages, peers and lifetime, adds a random plan id, session id and nonce, signs, verifies its own signature, and returns the plan as JSON and as the exact bytes a head sends (`plan_b64`, `plan_sha256`). `GET /v1/admin/plans/key` returns the public key and a ready trust-file line for `p2p_stage_worker`. Off by default. Documented in [features/gateway-plan-signing.md](features/gateway-plan-signing.md) and `P2P-AI-Gateways/SPEC.md`. This is the plan-signing design the head-side driver was waiting for (REQUIREMENTS R-007, R-050); the driver itself is still to do.
- Shared test vector `distributed-ai-model-network/protocol/examples/plan-v1.txt` (one fixed plan signed with a public test-only seed). The Go test rebuilds it byte for byte; the C++ `test_runtime` decodes, verifies and authorizes it with the real Ed25519 verifier.
- Go gateway: structured logs. `GATEWAY_LOG_FORMAT=json` makes every log line one JSON object. `GATEWAY_ACCESS_LOG` (default `true`) writes one line per request with a gateway-generated request id (returned as `X-Request-Id` and sent to HTTP nodes), route class, status, duration, client IP, API key id, error code, and for inference the job id, model, node, tier and attempts. A client's own `X-Request-Id` is kept separately as `client_request_id` when it passes an allow-list. Documented in [features/gateway-structured-logs.md](features/gateway-structured-logs.md).
- Root `docker-compose.yml` passes `GATEWAY_LOG_FORMAT`, `GATEWAY_ACCESS_LOG` and `GATEWAY_PLAN_KEY_FILE` to the gateway.

### Changed
- The gateway's seed-file loader (node key and plan key) now opens the file first and checks the open handle (regular file, at most 256 bytes, no group or other access) instead of reading and then checking the path.
- A gateway panic is logged with its request id through the gateway logger instead of `fmt.Println`.
- Rewritten because they described an older state of the code: [build-matrix.md](build-matrix.md) (commands checked against each component's README, the gateway's writable-folder requirement for native runs), [tutorials-quickstart.md](tutorials-quickstart.md), Tutorial 6 in [tutorials.md](tutorials.md) (joining as a compute supplier with the peer-node files), and [commands.md](commands.md) (a table of the commands that exist today; the rest is marked as a planned design).
- Docs: `P2P-AI-Gateways/SPEC.md` (new variables and endpoints, `X-Request-Id`), DEPLOYMENT.md (logs, monitoring), [configuration/docker-compose.md](configuration/docker-compose.md), [files/stage-worker-files.md](files/stage-worker-files.md), [commands/p2p-stage-worker.md](commands/p2p-stage-worker.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) (R-050), [production-readiness.md](production-readiness.md), [MASTER-TODO.md](MASTER-TODO.md) (sections 2, 8, 10 and 14), the runtime's own TODO, CHANGELOG and docs index, and the docs index.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass. New tests: `logging_test.go` (3: ids, fields, no secrets or prompts in the log, off switch and config) and `plan_sign_test.go` (4: the shared vector and a pinned hash, 32 malformed or hostile requests refused, the endpoints and their auth, the audit line, key persistence, key separation by path and by value, key file mode and size checks).
- Mutation checks: dropping the client-id allow-list, forwarding the client's id to nodes, losing the key id, the unique-peer check, the key-separation check, the layer-tiling check, or the digest's length prefix makes a test fail. Dropping only the request-level TTL bound does not, because the plan validation repeats it (defense in depth).
- C++ runtime (`distributed-ai-model-network`, g++ 14, libsodium 1.0.20, `P2PGPU_WERROR=ON`): full build passes, `ctest` 11/11. `test_runtime` 162/162 including the vector: both stages authorize, a second use is a replay, an expired plan, another key and an untrusted gateway id are refused, and all 2,248 single-bit flips of the 281-byte encoded plan are refused. A tampered vector file makes it fail. `test_runtime` now also shows the GCC `-Wfree-nonheap-object` false positive from `bytes.hpp` `put_u8` that the CMake file already documents and keeps non-fatal, because it now includes `stage_protocol.hpp`.
- The vector was re-encoded from its fields by an independent Python script and its signature verified with the `cryptography` package.
- The real gateway binary (`GATEWAY_PLAN_KEY_FILE` set, JSON logs): the key file was created 0600, `GET /v1/admin/plans/key` and `POST /v1/admin/plans` answered 200, a bad plan 400, and the audit line was written. The live plan from that run, fed to `test_runtime` through `P2PGPU_PLAN_VECTOR`, passed all of the C++ checks above (decode, Ed25519 verification, authorization for both stages, replay, 2,248 bit flips).
- The real gateway binary with `GATEWAY_LOG_FORMAT=json` and the Go node through the entrypoint: `deploy/smoke.py` 16/16 with approval on, and all 23 log lines were valid JSON, including the node attach and approval messages.
- `gitleaks dir` (8.30.1, the repository's pinned version and config) on the working tree: no finding in tracked or new files (the only findings were in git-ignored local `.env` files and `.next` build output). `docker compose config` passes for the root file.
- Docker on the maintainer's Windows 11 / Docker Desktop, commit `15c7d60`: `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang>` passed for all five node images, 193 PASS / 0 FAIL each (as for PR #38). `deploy/compose.yml` passed for all five images with approval off (11/11 each) and on (16/16 each). In the `p2p-ai/gateway:go` image with `GATEWAY_PLAN_KEY_FILE` and `GATEWAY_LOG_FORMAT=json`: 8 PASS / 0 FAIL (`GET /v1/admin/plans/key` 200 with `gateway_id`, `public_key_hex` and `trust_line`; a valid plan 200 with `plan_b64` and `plan_sha256`; a plan with a layer gap 400; no admin key 401; the key file mode 600; every log line valid JSON, one `plan signed` line, and the admin key in no log line).

## 2026-11-08 - Node approval in the Go gateway; node images report their real hardware

### Added
- Go gateway: operator approval of attached nodes. `GATEWAY_NODE_REQUIRE_APPROVAL=true` keeps a new node out of routing until an admin approves its peer id, and the approval sets the most VRAM, RAM and CPU cores the gateway believes for it; higher claims are cut down to the limits and logged. `GATEWAY_NODE_APPROVALS_FILE` keeps approvals across restarts (owner-only, atomic). New admin endpoints `GET /v1/admin/nodes/attached`, `POST /v1/admin/nodes/approve` and `DELETE /v1/admin/nodes/approved/{peer_id}`. Off by default. Documented in [features/node-approval.md](features/node-approval.md) and `P2P-AI-Gateways/SPEC.md`.
- Node image entrypoint: `P2P_NODE_CPU_CORES`, `P2P_NODE_RAM_GB` and `P2P_NODE_GPUS` (`none` or `vendor:model:vram_gb[,...]`). Without them it reports the container's cgroup v2 CPU and memory limits, and the node detects whatever is still missing. Passed through in `deploy/peer-node/compose.yml` and `.env.example`.
- `deploy/smoke.py`: checks that the attached node reports its CPU cores and RAM, and that approval is off unless configured. With `SMOKE_NODE_APPROVAL=true` (set from `GATEWAY_NODE_REQUIRE_APPROVAL` in `deploy/compose.yml`) it also checks that the unapproved node gets no work, approves it with small limits, checks that routing uses the limits instead of the claim, and revokes the approval.

### Changed
- `GET /v1/status` node entries also show `ram_gb` and `cpu_cores`, the values routing uses (after any approval cap).
- The entrypoint no longer writes a fixed `hardware` block (2 cores, 4 GB, no GPU) for every machine; it writes only the keys it knows.
- `deploy/Dockerfile.node.python` no longer switches GPU probing off; like the other images it probes, and `P2P_NODE_GPUS=none` switches probing off in all five.
- Root `docker-compose.yml` passes `GATEWAY_NODE_REQUIRE_APPROVAL` (default `false`) and `GATEWAY_NODE_APPROVALS_FILE` to the gateway; `deploy/compose.yml` passes the first.
- Docs: DEPLOYMENT.md production checklist (new item 5, approve nodes), [configuration/docker-compose.md](configuration/docker-compose.md), [configuration/peer-node-compose.md](configuration/peer-node-compose.md) (hardware keys, approval, limitations), [commands/node-entrypoint.md](commands/node-entrypoint.md), `deploy/README.md`, [production-readiness.md](production-readiness.md), [platform-roadmap.md](platform-roadmap.md), [MASTER-TODO.md](MASTER-TODO.md) (section 1 items ticked, PR #37 merged) and the docs index.

### Removed
- `deploy/Dockerfile.gateway.fixed` and `deploy/entrypoint.sh` from the "Push" commit (`3a6d2fd`). Nothing built or ran them, and the entrypoint changed file ownership as root.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass, with six new tests in `node_approval_test.go` (no work before approval, claims capped, dispatch refuses an unapproved node, admin API auth and validation, persistence and file checks, config). Mutation checks: removing the dispatch check, the hardware cap, the file-mode check, or both routing gates makes a test fail. Removing only one routing gate does not, because the other one covers it (defense in depth).
- The entrypoint's hardware section: 35 cases with fake cgroup files, operator values, GPU lists and injection attempts, each producing valid JSON or exit 2. `sh -n` passes. The five-language local run (real gateway, real node binaries, mock Ollama) passes again.
- `deploy/smoke.py` against the real gateway binary and the Go node through the entrypoint: 11/11 with approval off, 16/16 with approval on, and the approvals file was written 0600.
- `docker compose config -q` passes for the root file, `deploy/compose.yml` and `deploy/peer-node/compose.yml`.
- Docker on the maintainer's Windows 11 / Docker Desktop, commit `ca0e152`: `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang>` passed for all five node images, 193 PASS / 0 FAIL each (189 before, plus the two new smoke checks in both of its normal smoke runs). `deploy/compose.yml` passed for all five images with approval off (11/11 each) and with `GATEWAY_NODE_REQUIRE_APPROVAL=true` (16/16 each: no work before approval, 503, approval with limits, routing with the limits, chat, revoke).

## 2026-11-08 - Windows nodes: real CPU utilisation; owner-only C++ identity key

### Added
- NODE-SPEC section 8.1 and 8 shared vectors (`spec/vectors.json`, key `cpu_util_windows`). On Windows all five nodes now report real CPU utilisation from two `GetSystemTimes` samples at least 1 s apart (TypeScript: `os.cpus()`), so `max_cpu_util_pct` can refuse work on a busy Windows machine. Before, every node reported 0 on Windows. See [features/node-windows-hardening.md](features/node-windows-hardening.md).
- C++ node on Windows: the identity key file is created with a protected owner-only DACL (node account + SYSTEM) using `CREATE_NEW`. On load, reparse points are refused, and an unsafe DACL is tightened (if this account owns the file) or refused. The Windows build now links `advapi32`.
- Windows-only live tests: Go `TestWindowsCPUUtilLive`, Rust `windows_cpu_util_live`, C++ `windows_cpu_util_live` and three `windows_identity_key_file_*` tests; Python and TypeScript Windows branches covered by sampler and vector tests.

### Changed
- The C++ integration tests set `P2P_NODE_GPU_PROBE=0` themselves. `register_and_capabilities` failed on a Windows PC with a graphics card because the real GPU changed the recommended models.

### Verification
- Linux: Python 179 passed, 2 skipped; TypeScript 75/0; Go and Rust suites ok; C++ 38/38 (g++, no-TLS build).
- Windows 11 PC (the owner's), cross-built with MinGW-w64 and Go/Rust cross-compilers. C++ `p2pnode_tests.exe` 39/39, including the ACL tests and the full integration suite. Go `node_test.exe` PASS (all tests). TypeScript `node --test` 75 pass, 0 fail, 1 skipped (unit + integration). Live "every core busy" readings: Go 98.2 %, Rust 100 %, C++ 99.6 %, Python 30.4 %, TypeScript 23.9 %. All were 0 before.

## 2026-11-08 - `ollama_url` SSRF policy in all five nodes

### Added
- NODE-SPEC section 10.1 and 94 shared conformance vectors (`spec/vectors.json`, key `ollama_url`): a strict URL grammar checked at start, and a check of every resolved address at connect time. Metadata, link-local, unspecified, multicast and reserved addresses are always refused; loopback and private ranges are allowed; any other (public) address needs the new `ollama_allow_remote: true` **and** `https://`. Implemented in Python (`netpolicy.py`), TypeScript (`netpolicy.ts`), Go (`netpolicy.go`), Rust (`netpolicy.rs`) and C++ (`netpolicy.cpp`), each with vector tests and a DNS-rebinding test. See [features/node-ollama-url-policy.md](features/node-ollama-url-policy.md).
- Config key `ollama_allow_remote` (bool, default `false`) in all five nodes, `spec/node.example.json` and the Python GUI.

### Changed
- The Python and TypeScript nodes now validate `ollama_url` at all (before, any string was accepted).
- C++ `HttpClient` takes an optional address policy; with it, each request resolves the host, picks an allowed address and pins httplib to it with a fresh client (thread-safe).

### Verification
- Python `pytest` 170 passed (+ ~98 new parametrised cases), TypeScript `npm test` 73/0, Go `go test ./...` ok, Rust `cargo test` ok, C++ `p2pnode_tests` 37/37 without TLS and 43/43 with OpenSSL (built by hand with g++ and the pinned httplib 0.62.0 header, hash checked; CMake FetchContent cannot download in the cloud sandbox).

## 2026-11-07 - Compose without NodeBridge: nodes attach to the gateway, peer-node file

### Added
- [`deploy/peer-node/compose.yml`](../deploy/peer-node/compose.yml) and `.env.example`: what a compute supplier runs, only `ollama` and `p2p-node`, attached to a gateway on another machine. `https://` is required, the enrollment token is a Compose secret file, optional CA bundle and certificate pin, Ollama on an internal network only the node joins, and a one-shot `model-init` (profile `init`) for downloads. Documented in [configuration/peer-node-compose.md](configuration/peer-node-compose.md).
- `deploy/node-native-entrypoint.sh`: one entrypoint for all five node images. It turns `P2P_NODE_*` variables into the node config, checks each value against an allow-list, takes the token from a file (`P2P_NODE_ENROLL_TOKEN_FILE`) or, in development, from `P2P_NODE_ENROLL_TOKEN` (moved to an owner-only tmpfs file and removed from the environment), and supports `P2P_NODE_REQUIRE_HTTPS`, `P2P_NODE_TLS_CA_FILE` and `P2P_NODE_TLS_PIN_SHA256`. Documented in [commands/node-entrypoint.md](commands/node-entrypoint.md).
- `scripts/p2p.py docker-p2p --node-lang {python,go,rust,typescript,cpp}` (default `python`).
- `.gitattributes`: `*.sh` always checked out with LF, so Git for Windows' CRLF conversion cannot break the node images' shell entrypoint.
- DEPLOYMENT.md: "How a node joins a gateway, in plain words", a "Run a peer node" section, the node port health checks and node troubleshooting rows.

### Changed
- Root `docker-compose.yml`: the `bridge` and `bridge-keygen` services and their `p2p_bridge_key`, `p2p_bridge_pub` and `node_data` volumes are gone. The gateway listens on 8080 (API) and 8090 (nodes, not published), joins `provider_control`, keeps its node-signing key on `gateway_data` and writes the public key to the new `gateway_pub` volume. The new `p2p-node` service (profile `p2p-node`, image picked by `NODE_LANG`) mounts `gateway_pub` read-only at `/keys` and connects to `http://gateway:8090`. The development layout is now gateway, p2p-node, provider Ollama, web and the loopback ingress. PostgreSQL stays out because nothing reads it.
- `deploy/compose.yml` rewritten the same way (gateway, one node, mock Ollama, smoke) and its gateway build context fixed (`..`, not `.`).
- Gateway container back to least privilege in both Compose files: no added capabilities, read-only root filesystem, tmpfs `/tmp` (the "Push" commit had added `CHOWN`, `SETUID`, `SETGID` and `read_only: false`). `deploy/Dockerfile.gateway(.go)` create `/data` (0700) and `/pub` (0755) owned by the service user, and expose 8080 and 8090.
- All five `deploy/Dockerfile.node.<lang>` images use the shared entrypoint (`CMD ["run"]`; any other argument goes to the node, for example `--version`). `deploy/Dockerfile.node` is now only the test-tools image (mock Ollama and smoke).
- `scripts/p2p.py`: no bridge steps; builds the probe image before the network check; waits up to 180 s for the node and ingress.
- `scripts/p2p-network-check.py`: expects the bridge-less network sets; waits until the gateway's node port reports the node attached; node probes run in a throw-away sidecar in the node's network namespace (no capabilities, read-only, unprivileged), because the Go, Rust and C++ images have no Python; checks node to gateway:8090, node cannot reach web or resolve ingress, web and ingress cannot reach the node, and `/v1/node/identity` answers 404 through the API port.
- `deploy/smoke.py`: node name from `SMOKE_NODE_NAME` (allow-listed). CI `component-stack` and trivy image list updated.
- `docker-compose.direct.yml` sets `GATEWAY_ALLOW_PRIVATE_NODES=true` explicitly, because the base file now sets `false`.
- Docs: README, DEPLOYMENT.md, `deploy/README.md`, [configuration/docker-compose.md](configuration/docker-compose.md) (rewritten), [commands/p2p-docker-smoke.md](commands/p2p-docker-smoke.md), [commands/compose-smoke.md](commands/compose-smoke.md), [universal-architecture.md](universal-architecture.md), `scripts/README.md`, NEXT_TODO (diagram, 0.6, P0.1, P0.2, principles), [MASTER-TODO.md](MASTER-TODO.md) section 1, STATUS.md and the docs index. The NodeBridge README now says it is kept only for the Python, TypeScript and Rust gateways.

### Fixed
- `P2P-AI-Gateways/SPEC.md` linked to a `docs/ROADMAP.md` that does not exist.
- Go node image would not start: Alpine's musl regex refuses repeat bounds above 255, so the entrypoint's token pattern `[!-~]{16,512}` was a "bad regex" and every token was rejected (the node failed closed with exit 2). The pattern is now `[!-~]+` with the 16-512 length checked separately. Found by the Docker run on the maintainer's machine; the Debian and Ubuntu based images were not affected.

### Removed
- `deploy/node-config.json`, `deploy/generate_node_config.py` and `deploy/node_entrypoint.py` (the Python-only node config path, replaced by the shared entrypoint).
- The root `.env` is no longer tracked. Commit `3a6d2fd` had added it with development secrets; they should be rotated (see SECURITY-LOG, same date).

### Verification
- `docker compose config -q` passes for the root file with every profile combination and all five `NODE_LANG` values, the direct overlay, `deploy/compose.yml` (with and without `test`) and `deploy/peer-node/compose.yml` (with and without `init`).
- The entrypoint, with its container paths mapped to local files, in front of the real Go, Rust, TypeScript, C++ and Python node binaries and the real gateway binary with a mock Ollama: every language attached and answered a chat; the token was absent from the node's environment and config; `/tmp/enroll_token` was 0600; no token, a short token, and TLS settings with an `http://` URL each exited 2. `sh -n` passes.
- `py_compile` of the changed scripts, the network checker's unit tests (3 pass), and the CI workflow YAML parses.
- Docker on the maintainer's Windows 11 / Docker Desktop: `scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang <lang>` passed for all five node images, 189 checks and 0 failures each (python, rust, typescript, cpp on `2d30100`; go on `f8a9305`, after the musl fix below).
- `deploy/compose.yml` (gateway, one node, mock Ollama, smoke) on the same machine under its own project name, with the host port 8080 left out by a test-only override because the maintainer's own stack uses it: 9/9 smoke checks for each of the five node images.
- Not yet run: Linux Docker Engine, a peer node against a remote gateway over TLS.

## 2026-11-07 - Roadmap and to-do list rebuilt from a scan of every Markdown file

### Changed
- [MASTER-TODO.md](MASTER-TODO.md) rewritten as one list of every open goal, grouped into 14 areas, each with the document it came from. Built from all 122 tracked `.md` files (planning documents read in full; the rest searched for open boxes, `TODO`, `TODO(security)`, planned/future/missing/pending items and limitations sections). Adds goals that were only in feature pages, security logs or legacy folders (for example Redis Sentinel, backup pins, CSP nonces, web read-only root filesystem, SAN-based runtime identity, Sybil resistance) and a list of out-of-date documents.
- [platform-roadmap.md](platform-roadmap.md): new section 0 mapping every roadmap and plan document; the 2026-11-07 decision that the Go gateway accepts nodes itself (no bridge container; dev stack gateway, p2p-node, ollama, web; PostgreSQL optional); a plain-language description of how a node joins a gateway; phase 0 and 1 updated; tracks that run beside the phases; new open questions (attached nodes per replica, self-reported hardware, NodeBridge for the other gateways).
- [../NEXT_TODO.md](../NEXT_TODO.md): header brought to 2026-11-07; new section 0.6 for the connection layout; native NODE-SPEC enrollment and sprint item A7 marked partial with their evidence; A8 marked blocked by the Actions minutes.
- [../STATUS.md](../STATUS.md), [production-readiness.md](production-readiness.md), [REQUIREMENTS_TRACEABILITY.md](REQUIREMENTS_TRACEABILITY.md) (R-053 and header), README and the docs index updated with the 2026-11-07 results.

## 2026-11-07 - Nodes connect straight to the Go gateway (NodeBridge built in)

### Added
- Go gateway node attachment listener, `GATEWAY_NODE_LISTEN` (for example `0.0.0.0:8090`), in `P2P-AI-Gateways/Go/internal/gateway/node_attach.go`. It does in-process what the separate NodeBridge container did: NODE-SPEC hello/auth/capabilities/heartbeat/events/command_result, Ed25519-signed commands, and chat delivered to the node and streamed back in Ollama form, so routing, failover, metering and the OpenAI/Ollama routes treat an attached node like any other. A node that stops polling is failed over within the heartbeat timeout.
- `GATEWAY_NODE_KEY_FILE` (the gateway generates its own command-signing key, owner-only), `GATEWAY_NODE_PUBKEY_FILE` (publishes only the public key, for example to a volume nodes mount), `GATEWAY_NODE_ALLOWED_PEERS` (optional identity allow-list) and `GET /v1/node/identity` on the node listener. Documented in `P2P-AI-Gateways/SPEC.md`.
- Node config `enroll_token_file` in all five nodes: the gateway enrollment token is read from its own file and sent as a bearer token on `hello`. NODE-SPEC section 10.

### Changed
- `/v1/node/*` is no longer served on the API listener at all (404); `GATEWAY_NATIVE_NODES` and the half-finished native routes in `node_enroll.go` are removed, replaced by the node listener.

### Verification
- Go gateway `go vet`, `go test -race ./...`: 14 new tests in `node_attach_test.go` (token required and nothing registered without it, bad signature and nonce replay refused, allow-list, bounded pending table, key file 0600 and refused when readable by others, config rules, identity endpoint, a fake node end to end over chat, Ollama streaming and OpenAI routes, rejected job and unloaded model fail closed, offline and silent nodes fail fast). Mutation checks: removing the token check or the signature check fails the tests.
- Local end to end with real binaries: the gateway binary plus the real Go, Rust, TypeScript, C++ and Python node binaries against a mock Ollama. Every node attached with the token and answered `/api/chat` (JSON and streaming) and `/v1/chat/completions`; a node without the token was refused.
- Node suites: Go `go test -race`, Rust 17 + 12, TypeScript 69 pass, C++ 40/40, Python 74 passed (each with new `enroll_token_file` tests).

## 2026-11-07 - auto_load in every node language

### Added
- `auto_load` (default `false`) in the Go, Rust, TypeScript and C++ nodes, matching the Python node: when Ollama has no model loaded, for example after it restarts, the node loads the first allowed model that is already installed, on a background thread, one at a time. It never pulls and is skipped when `max_loaded_models` is 0. The Python node gained the same `max_loaded_models` guard. NODE-SPEC section 10, `P2P-AI-Nodes/docs/FEATURES.md` and `SECURITY.md` updated.
- Tests per language: recovery after an Ollama restart, off by default, never pulls a model that is not installed, no load without a model slot, non-boolean value rejected.

### Verification
- Go `go test -race ./...`; Rust `cargo test` (17 integration + 11 unit); TypeScript `npm test` (68 pass, 1 skipped); C++ `p2pnode_tests` 39/39; Python `pytest` 72 passed, 1 skipped.
- The C++ node was built here with dependency sources fetched through the Go module proxy (json 3.11.3, zlib 1.3.1, Monocypher 4.0.2 by commit) and httplib 0.61.0, because the pinned httplib 0.62.0 download is blocked on this runner. The Docker image still builds with the pinned, hash-checked 0.62.0.

## 2026-11-07 - Lock down native node enrollment in the Go gateway

### Security
- The native NODE-SPEC routes `/v1/node/hello`, `/auth`, `/capabilities`, `/heartbeat`, `/events` and `/command_result` (added in `584a8e3`) needed no enrollment token. Any client that could reach the gateway (ingress forwards every path) could register its own key, pass `auth` with its own signature, advertise a GPU and be routed other users' prompts. They are now **off by default** (404, like an unknown route) and only served with the new `GATEWAY_NATIVE_NODES=true`, which also requires `GATEWAY_ENROLL_TOKEN`; `hello` must present that token. Peer ids are validated and the pending-enrollment table is capped at 1024 entries, with unfinished hellos dropped after 2 minutes. See [SECURITY-LOG.md](SECURITY-LOG.md).
- `Config.Validate`: a valid TLS certificate pair ended the checks early, so with TLS on an empty `GATEWAY_WORKSPACE_DIR` or a tiny `GATEWAY_MAX_ATTACHMENT_BYTES` was accepted. The TLS check now runs after all the others.

### Added
- `GATEWAY_NATIVE_NODES` (Go gateway, default `false`), documented in `P2P-AI-Gateways/SPEC.md`.
- Tests in `P2P-AI-Gateways/Go/internal/gateway/node_enroll_test.go`: routes off by default, hello refused without or with a wrong token (and nothing registered), enrollment with the token, full table answers 503, config rejects native nodes without a token, TLS no longer skips later checks.

### Verification
- `go vet ./...` and `go test -race ./...` in `P2P-AI-Gateways/Go` pass. Mutation checks: removing the token check in `nodeHello` fails `TestNativeNodeHelloRequiresEnrollToken`; restoring the early TLS exit fails `TestValidateTLSDoesNotSkipLaterChecks`.

## 2026-11-07 - Repair main after the conflicted "Push" commit

### Fixed
- Commit `584a8e3` was pushed with unresolved stash-pop conflict markers in 9 files, so the Go gateway did not compile, `.github/workflows/ci-cd.yml` and `docker-compose.yml` did not parse, and `deploy/smoke.py` had a syntax error. All 9 files are resolved:
  - `P2P-AI-Gateways/Go/internal/gateway/config.go`: the `Config` struct keeps the fields of both sides (`P2POnly` from upstream; `GatewayID`, `MaxAttachmentBytes`, `AttachmentDir`, `WorkspaceDir` from the attachment/workspace work).
  - `docker-compose.yml`, `.github/workflows/ci-cd.yml`, `deploy/smoke.py`, `docs/configuration/docker-compose.md`, `docs/README.md`, `scripts/README.md`: the P2P-only (#36) side. The other side re-added direct gateway/web host ports (which clash with `ingress`), `GATEWAY_OLLAMA_URL: http://ollama:11434` (forbidden by `GATEWAY_P2P_ONLY`) and an ineffective node status port.
  - `STATUS.md`: upstream entries plus the handoff-order line.
  - `docs/features/file-attachments-and-agentic-workspaces.md`: both sides were the same text (one CRLF, one LF); the LF copy is kept.
- `docker compose --profile node` failed to load ("service node depends on undefined service ollama"). The `node` service now depends on `p2p-ollama` (shared by the `node` and `p2p-node` profiles), joins `provider_backend` to reach it, and `deploy/node-config.json` / `deploy/generate_node_config.py` default to `http://p2p-ollama:11434`.
- Legacy `ollama` / `ollama-model-init` services: restored `OLLAMA_KEEP_ALIVE: "-1"` and the pull-and-warm-up command from #36, which the conflicted commit had reverted.
- `docs/SECURITY-LOG.md` and `P2P-AI-Gateways/SPEC.md`: repaired double-encoded characters (`â€”` back to `—`, `â†”` to `↔`, `â‰¥` to `≥`).
- Go node workspace (`P2P-AI-Nodes/Go/internal/node/workspace.go`): backslash paths such as `..\secret` were accepted on Linux (the existing test `TestWorkspaceAcquireAndResolve` failed); ZIP directory entries (`dir/`) were written as empty files, so archives with folder entries failed to extract; the extracted-size cap now counts real decompressed bytes. New tests `TestWorkspaceRejectsPortableTraversal` and `TestWorkspaceExtractZipWithDirectoryEntries`.
- `gofmt` applied to `p2p_only_test.go`, `node.go`, `workspace.go`.
- `p2p-model-init` and `ollama-model-init` could never download a model: `ollama pull` is executed by the Ollama server, and the serving Ollama is on an internal network with no DNS or internet (first Docker run on the maintainer's PC: `lookup registry.ollama.ai ... server misbehaving`). Each init job now starts its own loopback-only Ollama on the shared model volume, pulls over `model_egress`, stops it, and warms the model up on the serving Ollama. The warm-up now reads stdin from `/dev/null`: `ollama run` also reads piped stdin and `docker compose run` keeps it open, so the warm-up hung forever (run 2).
- `deploy/smoke.py` required the gateway node to be named exactly `docker-live-node`, but NodeBridge registers peers as `<node_name>-<6 hex of peer id>`, so the check could never pass (Docker run 3). It now matches that exact pattern, which still rejects a static Ollama node or any other peer.
- Python node did not recover after its provider Ollama restarted: it stayed online but reported no loaded model, so every chat got `model not loaded on node` (503) (Docker run 4, recovery stage). New opt-in config `auto_load` (default `false`) loads the first allowed, already-installed model in a background thread when none is loaded; never pulls. The Docker node entrypoint turns it on. Tests: `test_auto_load_recovers_after_ollama_restart`, `test_auto_load_off_by_default`, `test_auto_load_config_must_be_bool`.

### Added
- [platform-roadmap.md](platform-roadmap.md): plan for language-aware peers, 4-container per-language dev stacks, peer-node / peer-gateway release packaging, bundled developer images, the gateway of gateways (with a scoped federation role instead of admin access) and pre-bundled MCP toolkits.

### Removed
- Local build/test captures committed by mistake (`comp-log.txt`, `cpp-build-log.txt`, `gpp-log.txt`, `test-all-output.txt`), which contained local user paths, plus a duplicate root `node-config.json` and tracked `__pycache__/*.pyc` files. `.gitignore` now covers the log captures and the root config.

### Verification
- `go vet ./...` and `go test -race ./...` pass for `P2P-AI-Gateways/Go` and `P2P-AI-Nodes/Go`; `gofmt -l` is empty.
- `docker compose config -q` passes for the default stack and the `node`, `p2p-node`, `p2p-node`+`p2p-test`, `cache`, `test` profiles, the direct overlay, and `deploy/compose.yml`.
- Python: `scripts` unittests (3) and `P2P-AI-Nodes/Python` pytest (68 passed, 1 skipped).
- TypeScript node `npm test` (66 pass), Rust node `cargo test` (25 pass), C++ runtime with GCC 14 (`ctest` 11/11).
- **Docker, real Ollama, on the maintainer's Windows 11 / Docker Desktop host:** `python scripts/p2p.py docker-p2p --model llama3.2:1b` exit 0, 201 PASS / 0 FAIL (2026-11-07, run 5). Covers model download, 17 network-isolation and 2 ingress checks (run 4 times), real chat gateway → NodeBridge → Python node → provider Ollama, the authenticated web smoke (21/21), both outage stages failing closed, and recovery after the provider Ollama restarts. Runs 1-4 found the init, warm-up, smoke-name and auto-load bugs fixed above.
- Not run here: the C++ node build (its CMake fetches GitHub release archives, which this runner cannot download) and the Python gateway tests (`aiohttp` not installed). Neither was changed by this repair; the C++ node is built inside `deploy/Dockerfile.node.cpp` on the Docker test run.

## 2026-11-04 - Planned peer capability and artifact workflow roadmap

Added roadmap documentation for:
- Peer programming-language and workspace capability reporting.
- Rich command execution evidence including exit codes and logs.
- Language-aware peer routing.
- Pre-bundled language-specific Docker image planning.
- Public aggregate gateway networking options.

Security impact: These are planning notes only and do not change runtime behavior. Future capability claims must be advisory-only; runtime authorization and artifact controls must remain server-side.

## 2026-11-04 - Planned peer capability and artifact workflow roadmap

Added planning notes for:
- Peer programming-language and workspace capability reporting.
- Rich command execution evidence, including exit codes and logs.
- Language-aware peer routing.
- Pre-bundled language-specific Docker images.
- Public aggregate gateway networking options.

### Security impact
Planned capabilities are documented as future work. They do not change active runtime behavior. Future capability claims must be treated as advisory-only and runtime authorization must remain server-side.

## 2026-11-04
### Changed
- Go gateway chat canonicalization now supports `attachments` and `workspace_id`, with owner-scoped attachment resolution during inference.
- Workspaces can be resolved or created from session/API-key identity during chat processing.

### Verification
- `go test ./internal/gateway/` passed.
- `TestChatWithAttachmentResolves` passed.

## 2026-11-04
### Added
- Go gateway workspace metadata API and store: create/resume, list, get, delete by owner and session.
- Gateway configuration: `GATEWAY_WORKSPACE_DIR`.

### Security
- Owner-scoped workspace access and short-lived expiring metadata records.

### Verification
- `go test ./internal/gateway/` passed.
- `TestWorkspaceLifecycle` passed.

## 2026-11-04
### Added
- Go gateway attachment store and `/v1/files` lifecycle API: direct upload, list, metadata read, content download, delete.
- Gateway configuration: `GATEWAY_ATTACHMENT_DIR` and `GATEWAY_MAX_ATTACHMENT_BYTES`.
- `internal/gateway/attachments.go`: durable indexed attachment store with ownership, path-safety, SHA-256, and atomic writes.
- Tests: `TestAttachmentLifecycle`, `TestAttachmentLimits`, `TestAttachmentFilenameSafety`.

### Security
- Owner-scoped reads/deletes, random storage names, sanitized filenames, bounded uploads, and attachment downloads with `nosniff`.

## 2026-11-04
### Added
- Go gateway `/v1/node/{hello,auth,capabilities,heartbeat,events,command_result}` enrollment surface for agent nodes.
- Go node capability reporting now includes currently pulled Ollama model names, so the scheduler can route to agent nodes.

### Changed
- Go gateway agent capability handling now records reported model names in the shared registry.
- Runtime parity changes were also applied to Python, TypeScript, Rust, and C++ node runtimes for `models` capability reporting.

### Verification
- `go test ./...` (Go node), `go test ./internal/gateway/` (Go gateway), `./scripts/test-all.ps1`, Go-only `e2e-matrix.ps1`, and Go-only `e2e-tiers.ps1 -Web` completed successfully.

# Changelog

## 2026-11-04
### Added
- docs/MASTER-TODO.md as the unified implementation and verification checklist.
- Linked MASTER-TODO.md in docs/README.md.

### Changed
- Runtime C++ TCP transport now sends in 1 MiB bounded chunks so deadline-based CWE-400 behavior remains enforced on Windows/WinLibs.

### Verification
- Docker Compose core stack passed and gateway /health reported nodes_online 1.
- test-all.ps1 passes through all component suites including Node C++ and Runtime C++ (8/8).

## 2026-11-02
### Changed
- Ollama host port mapping commented out in docker-compose.yml to prevent conflict with host Ollama instance; internal service communication unchanged.
- Clarified in documentation that example gateway URLs showing .example.com domains and port 8443 are for production TLS installations; for local testing without TLS, use http://127.0.0.1:8080.

## 2026-11-03
### Changed
- Ollama host port mapping commented out to prevent conflict with host Ollama instance; internal communication via service name unchanged.

## 2026-11-02
### Fixed
- C++ runtime tests: the runtime image (now Ubuntu 26.04 after #25) would not build, because its newer GCC rejected an unchecked buffer read in the two-stage test rig under `-Werror`. The mock stage now checks its input size. See distributed-ai-model-network/docs/CHANGELOG.md.
### Changed
- CI: every job now has a `timeout-minutes` limit (10 to 45 minutes, about three times its normal run time). Without one, a hung step holds a runner for GitHub's 360-minute default; on this private repository that uses up the monthly Actions minutes (Windows minutes count double).
- CI: the `compose-smoke` job's checkout pin now matches the `actions/checkout` v7.0.1 pin that Dependabot (#26) gave every other job.
- docs/features/ci-security-scanning.md: the dependency table lists the current base images (#25: node 26, python 3.13, ubuntu 26.04) and Action versions (#26).
### Added
- Go gateway: Prometheus metrics at `GET /metrics`. The metrics cover requests by route class and status class, request duration histograms (including streams), API error codes, authentication failures, in-flight requests, online and offline nodes, shared-state use and build info. The endpoint is off unless `GATEWAY_METRICS_TOKEN` is set, and only that token can read it. Labels come from fixed sets, so no request data appears in the output. Standard library only. The root compose file passes the token through, and the `compose-smoke` CI job checks the endpoint. See docs/features/gateway-metrics.md.
### Fixed
- Go gateway README: the key-creation example used `monthly_tokens` (ignored by the gateway). It now uses `monthly_token_cap`. The README also no longer claims "standard library only", since go-redis is used for shared state.
### Changed
- [production-readiness.md](production-readiness.md) brought up to date. It still said CI had never run on GitHub, Docker had never run and the Rust gateway had no TLS. Each row now gives the current evidence, and the known blockers are listed one per line.
### Added
- CI job `compose-smoke`: starts the root `docker-compose.yml` stack (pinned Ollama with `llama3.2:1b`, the Go gateway and the web app, built from the commit) and runs the new `scripts/compose-smoke.py`: 21 checks covering gateway and web authentication, chat through the gateway and through the web, the web session and CSRF checks, gateway API keys surviving a gateway restart, and key revocation. Secrets are random per run and masked. `build-images` now also waits for this job. See docs/commands/compose-smoke.md.
### Fixed
- Root compose stack: gateway API keys were lost whenever the gateway container restarted, because no `GATEWAY_STATE_FILE` was set and the root filesystem is read-only. The gateway now keeps its state on a new `gateway_data` volume (`/data/gateway-state.json`), and the gateway image creates `/data` owned by the service user.
- Go gateway: a failed state-file save was silent and dropped the pending changes. It is now logged once and retried on the next tick, and the file is written through a fresh owner-only temporary file that is flushed before the rename. A state file that exists but cannot be read or parsed now stops start-up instead of being ignored and then overwritten. A stored record can no longer replace the root admin key. A refused start no longer leaves the listening port bound.
- DEPLOYMENT.md: the key-creation example used `monthly_tokens`, which the gateway ignores, so the cap silently fell back to the default. It now uses `monthly_token_cap` and sends a JSON content type.
### Added
- Go gateway: per-key concurrency limits (`GATEWAY_MAX_CONCURRENT_PER_KEY`) are deployment-wide when `GATEWAY_REDIS_URL` is set. Each in-flight request of a non-admin key holds a lease in Redis, taken by one atomic Lua script and renewed every 10 seconds. A crashed replica's leases expire after 30 seconds. If Redis cannot answer, the request is refused with 503 `shared_state_unavailable`. The global limit stays per replica on purpose. 3 new tests, one of them with two gateways on one in-memory Redis. See docs/features/gateway-shared-state.md.
### Fixed
- Go gateway: concurrent requests could all pass the per-key and global concurrency checks before any of them was counted, because the counters were raised only after planning. The slot is now reserved in the same critical section as the check. Finished keys are also removed from the in-flight map instead of staying at 0 forever.
### Fixed
- C++ node: the identity key file was created world-readable under a typical umask. It is now created 0600 with `O_EXCL`, checked with `fstat` on every start (tightened if this user owns it, refused otherwise), and the seed and signing key are wiped after use. Details: P2P-AI-Nodes/docs/SECURITY-LOG.md.
### Removed
- Root `docker-compose.yml`: the PostgreSQL service, its `postgres_data` volume and the required `POSTGRES_PASSWORD`. Nothing used them: the web app stores its data in SQLite. The web service received the database password in an unused `DATABASE_URL`. `scripts/dev-stack` and CI no longer create or pass the password.
### Changed
- Root compose `web` service: the SQLite database is kept on a new `web_data` volume (`DB_PATH=/data/p2p.db`), so it survives container rebuilds. The service drops all Linux capabilities and sets `no-new-privileges`. Optional `WEB_GATEWAY_API_KEY`, `WEB_ADMIN_EMAIL` and `WEB_ADMIN_PASSWORD` are passed through for gateway mode and the first-admin bootstrap.
- `DEPLOYMENT.md` rewritten to match the code. The old guide promised default logins ("admin / any password") that do not exist, claimed all control-plane traffic used mTLS, and described PostgreSQL, the legacy gateway and web API routes that are gone. The web README, the quickstart tutorial and `scripts/README.md` were corrected the same way.
### Added
- [docs/configuration/docker-compose.md](configuration/docker-compose.md): every service, variable and security setting of the root compose file.
- C++ runtime: `p2p_stage_worker`, the first shipped binary that serves sharded inference over the network. It runs the tail stage behind the mTLS listener and only accepts gateway-signed plans for its pinned model. It has no plaintext mode and keeps a persistent replay ledger. `--print-public-key` helps set up peers' trust files. Docs: [commands/p2p-stage-worker.md](commands/p2p-stage-worker.md), [files/stage-worker-files.md](files/stage-worker-files.md).
### Fixed
- C++ runtime: the plan ledger only dropped expired entries at load time, so a long-running tail would have refused every plan after 4096 sessions. Expired entries are now dropped as new plans are added, and the file is rewritten atomically with owner-only permissions.
- Web image (`p2p-ai/web`, published to GHCR): the root `docker-compose.yml` built it from an inline recipe with an unpinned `node:22-alpine`, `npm install` that ignored `package-lock.json`, all dev dependencies and npm itself, so the new trivy image gate failed on 10 fixable HIGH findings inside npm's bundled packages. The compose service now builds `p2p-ai-model-network/web/Dockerfile`: digest-pinned base, `npm ci`, a Next.js standalone server (`NEXT_OUTPUT_STANDALONE=1` in the image build only; local `next start` and the e2e tests are unchanged), no npm, npx, corepack or yarn in the runtime stage, root-owned application files and a writable `/data` for SQLite only. A new `.dockerignore` keeps `.env*`, keys, local data and `node_modules` out of the build context. See docs/files/web-dockerignore.md.
### Added
- Go gateway: the node registry and job status are shared across replicas when `GATEWAY_REDIS_URL` is set. A node registered through one replica sends heartbeats through any other, every replica routes to it, and `GET /v1/jobs/{id}` answers on every replica (owner or admin only). Each replica keeps a local routing cache refreshed from Redis every 2 seconds. Register, heartbeat, remove and prune are atomic Lua scripts on the Redis clock, and records read back are validated again, including the SSRF endpoint check. Node operations that cannot reach Redis answer 503 (`shared_state_unavailable`), never 401. A node can no longer evict the replica's static `local-ollama` node by registering under its name. 5 new tests run two gateways on one in-memory Redis. See docs/features/gateway-shared-state.md.
- C++ runtime: the two-stage (head/tail) protocol runs over mTLS with plaintext disallowed, and the peer's certificate CN must equal the signed plan's peer id on both sides. `send()` on the mTLS and plain transports now has a deadline (default 10 s), so a peer that stops reading can no longer stall a worker forever. The plain transport also no longer risks SIGPIPE. `mtls_loopback` grew to 14 cases (49 checks). Details: distributed-ai-model-network/docs/features/mtls-transport.md and sharded-inference.md.
- CI supply-chain scanning. New `secret-scan` job: gitleaks 8.30.1 over the full git history, with redacted output. `trivy config` (Dockerfile and IaC misconfigurations, HIGH and above) runs in `security-scans`. `component-stack` now also builds the web image and runs `trivy image` on all five images (fixable HIGH and CRITICAL fail the job; full JSON reports are uploaded as the `trivy-image-reports` artifact). `build-images` scans the exact commit-SHA images before logging in to GHCR and pushing. `scripts/ci-install-scanners.sh` installs gitleaks and trivy from SHA-256-pinned release archives. `.github/dependabot.yml` proposes monthly grouped GitHub Actions updates. See docs/features/ci-security-scanning.md.
### Changed
- Images: every base image is pinned by digest (python 3.12-slim, golang 1.27-alpine, ubuntu 24.04, node 22-alpine). The gateway runtime moved from Alpine 3.21 (end of support) to Alpine 3.24. In the root `docker-compose.yml`, postgres, redis and ollama are pinned by digest, and ollama moved from `latest` to `0.40.13`. The node and NodeBridge images install hash-pinned runtime locks (`deploy/requirements/{node,bridge}.txt`, `--require-hashes --only-binary=:all:`) instead of `cryptography>=42` and the full dev `requirements.txt`, so pytest is no longer in the bridge image. CI `pip-audit` also audits the two locks, and Dependabot proposes base-image and lock updates. See docs/files/deploy-requirements.md.
- CI: every GitHub Action is pinned to a full commit SHA, with the version as a comment. Every checkout uses `persist-credentials: false`. govulncheck (v1.9.0), cargo-audit (0.22.2) and pip-audit (2.10.1) are installed at exact versions instead of `@latest` and unpinned.
- C++ node: cpp-httplib upgraded from 0.18.3 to 0.62.0, now fetched as the single `httplib.h` pinned by SHA-256. The pin check moved to httplib's session verifier, so the library's own chain and hostname checks run as well. Tests are unchanged and pass (34/34 with TLS, 28/28 without).
### Added
- Go gateway: optional Redis shared state (`GATEWAY_REDIS_URL`, `GATEWAY_REDIS_PREFIX`). Rate limits (atomic Lua token bucket on the Redis clock), monthly usage and API keys are shared by every replica. Quota checks and key lookups fail closed during a Redis outage, and rate limits fall back to the local limiter. Local state-file keys are imported once. 6 new tests run two gateways on one in-memory Redis. New dependency: go-redis v9.23.0, with miniredis v2.40.0 for tests only. go.mod now needs Go 1.26 (CI and the image use 1.27). The root `docker-compose.yml` passes `GATEWAY_REDIS_URL` through. See docs/features/gateway-shared-state.md.
- C++ node: https to the gateway with chain and hostname verification always on, plus `tls.ca_file`, a client certificate (mTLS) and `tls.pin_sha256`, matching the Go and Python nodes. CMake option `P2PNODE_TLS` is ON by default except on Windows. `tests/tls.cpp` adds 7 tests against a local TLS gateway (good path, untrusted CA, hostname mismatch, pin, client certificate, config rules). Before this, the C++ node rejected https and every `tls.*` key. See docs/features/node-gateway-tls.md.
- C++ runtime: `MtlsListener` (server side of mTLS) and the `mtls_loopback` ctest, with real TLS 1.3 handshakes over loopback covering the good path and every fail-closed case. The test found and this change fixes three runtime mTLS bugs: the CRL was never enforced, a client dropping mid-handshake killed the process (SIGPIPE), and `recv()` could hang past its deadline. Details: distributed-ai-model-network/docs/features/mtls-transport.md.
### Changed
- `LICENSE` now names the project, "P2P-AI (Distributed AI Inference Network)", and "Copyright 2026 Johnathan Edward Brown" in a header above the Apache-2.0 text and in the appendix notice, which had still shown the `[yyyy] [name of copyright owner]` placeholder. `NOTICE` uses the same project name.
### Added
- `LICENSE` (Apache License 2.0, verbatim from apache.org) and `NOTICE` (copyright 2026 Johnathan Edward Brown, plus third-party notes). Every `Cargo.toml` and `package.json` now declares `Apache-2.0`. The Rust gateway previously said `MIT` with no licence file, so that was corrected. README, STATUS, NEXT_TODO, production-readiness, traceability (R-017) and LICENSE_PROPOSAL are updated.
### Fixed
- `deploy/` compose smoke was flaky on CI: the Python node samples load as 1-minute loadavg / CPU count, which sits near 100% right after `up --build`, so the 95% overload policy refused the smoke chat job (bridge 503, gateway 502). `deploy/node_entrypoint.py` accepts `P2P_NODE_MAX_CPU_UTIL_PCT` (validated 1-100), and `deploy/compose.yml` sets it to 100 for this CPU/mock stack only.
- `distributed-ai-model-network/Dockerfile` (compose service `p2p-runtime-tests`, published by the `build-images` CI job) built with the `Makefile`, which passed headers as translation units and redefined `_FORTIFY_SOURCE` under `-Werror`, so the first `main` run of image publishing failed. The image now uses the same CMake + CTest recipe as the CI runtime job, on Ubuntu 24.04, and the build fails if any CTest fails.
- Runtime mTLS transport: `SSL_read`/`SSL_write` lengths are clamped to `INT_MAX` before the `size_t` -> `int` narrowing (the rest of the mTLS build and timeout fixes landed with #14).

## 2026-11-01 (containerized dev/integration stack + CI)
### Added
- `deploy/` compose stack (Go gateway + NodeBridge + Python node + test-only mock Ollama, CPU only), smoke test, secret generator; see `deploy/README.md`. CI job `component-stack`.
### Changed (2026-11-02)
- CI: `component-stack` (the `deploy/` stack smoke test) is now the integration gate: it runs after the language jobs pass, and `build-images` waits on it. The old root-compose `integration` job is gone. It built the legacy `p2p-ai-model-network/gateway`, which does not compile, and it had never actually run (it was always skipped behind red jobs). `test_integration.py` stays as a manual harness and is still syntax-checked.
- Root `docker-compose.yml` `gateway` now builds the supported Go gateway (`deploy/Dockerfile.gateway`), takes `GATEWAY_ADMIN_KEY`, `GATEWAY_ENROLL_TOKEN` and `GATEWAY_SIGNING_KEY` from the environment (required, no defaults), registers local Ollama via `GATEWAY_OLLAMA_URL`, health-checks `/health`, and runs with `cap_drop: ALL`, `no-new-privileges` and a read-only root filesystem.
- `scripts/dev-stack.{sh,ps1}` generate and persist the three gateway secrets the same way as the Postgres password.
- `deploy/Dockerfile.gateway` builds with Go 1.27 (was 1.24, out of support).

## 2026-11-01 (release gate)
### Fixed
- CI workflow was invalid YAML (python job missing `steps:`); every GitHub run failed at parse time.
- web: postcss 8.5.8 -> 8.5.32 (npm audit high).
### Added
- CI jobs: `test-all` (ubuntu + windows, runs scripts/test-all) and `security-scans` (npm audit, govulncheck, cargo audit, pip-audit, CycloneDX SBOM artifact). `.gitleaks.toml` (test key allowlist), `docs/LICENSE_PROPOSAL.md` (no licence chosen).

## 2026-11-01 (follow-up: live tiers, web wiring, vendor-neutral GPU)
### Added
- `scripts/e2e_tiers.py`, `scripts/e2e-tiers.ps1` (`-Web`): live 3-tier + 4th-cluster + compression + synthesis e2e (14/14 on Python and Go gateways) and Playwright 3/3 against the gateway-wired web.
- NodeBridge unit tests (15 pass); bridge forwards optional `accelerator {vendor,backend,name,driver}`.
- Vendor-neutral GPU detection in all node languages: nvidia-smi, rocm-smi, Windows WMI, Apple; `devices[].driver`, `backend` (cuda|rocm|vulkan|metal|directml|cpu); `P2P_NODE_GPU_PROBE=0`; mocked-output tests. Runtime `BackendKind` (CPU/CUDA/ROCm/Vulkan/Metal) + test.
### Changed
- Docs/headers reworded from NVIDIA/CUDA-only to "GPU (NVIDIA CUDA, AMD ROCm/HIP, Vulkan, etc.)"; NODE-SPEC §8, gateway SPEC, NEXT_TODO, STATUS, traceability, production-readiness.
- CI: NodeBridge pytest job; `P2P_NODE_GPU_PROBE=0`. test-all: NodeBridge step, e2e tiers/web with `-E2e`.
### Known gaps
- AMD verified by mocks only; no amd-smi/DXGI; WMI AdapterRAM ≤4 GiB; GPU backends not integrated in the runtime.

## 2026-11-01
### Added
- `P2P-AI-Gateways/NodeBridge`: protocol bridge between NODE-SPEC nodes and the gateway `/v1/nodes/*` + `/api/chat` contract.
- `scripts/e2e_check.py`, `scripts/e2e-matrix.ps1`: live gateway × node e2e (20/20 pass).
- Merged local nodes branch (`p2pnode` for Python/TS/Go/Rust/C++, nodes docs).
### Changed
- `scripts/test-all.{ps1,sh}` run the real per-component commands (CMake/ctest for C++); optional `-E2e`/`--e2e`.
- CI: Go matrix now Gateways/Go, Nodes/Go, worker (legacy gateway excluded); added TypeScript job, CMake/ctest steps, web `npm test`.
- STATUS, NEXT_TODO, production-readiness, traceability updated with evidence and gaps.
### Known issues
- Legacy `p2p-ai-model-network/gateway` does not compile; runtime `Makefile` needs OpenSSL headers.

## [Unreleased] - 2026-11-09

### Added
- Go node `discovery: "auto"`: picks the fastest verified open-enrollment gateway and attaches tokenless at public trust (`ResolveAuto`). Python, TypeScript, Rust and C++ nodes: same (`resolve_auto`, `resolveAuto`).

## [2026-11-02] - Fixed
- Added gateway_data volume mount to gateway service in docker-compose.yml to provide persistent /data directory.

## [2026-11-03] - Fixed
- Added CHOWN capability to gateway service to allow chown of /data volume.

## [2026-11-03] - Fixed
- Added SETUID and SETGID capabilities to gateway service to allow su-exec to drop privileges.

## [2026-11-03] - Fixed
- Corrected Authorization header in web frontend to include Bearer prefix for gateway requests.

## [2026-11-03] - Language

- Added GATEWAY_LANG variable to docker-compose.yml to enable selecting gateway language implementation (default go).

## [2026-11-03] - Language testing

- Tested Docker images for Go, NodeBridge, Python, Rust, TypeScript gateways.
- Go and TypeScript images built and passed health check.
- NodeBridge and Python images started but exited immediately (investigation needed).
- Rust image build failed (possible network/Cargo issue).

## [2026-11-03] - Language image selection
- Added `GATEWAY_LANG`/`NODE_LANG` selection to the root stack and per-language gateway/node Dockerfiles.
- Verified multi-language gateway health and native-node version output.
