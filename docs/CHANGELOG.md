## 2026-11-17 - Busy nodes stay routed while a real model runs

Found by the first real-model load runs (`load-soak.sh --real-model qwen2.5-coder:7b` on the PC): only 9 of 103 (Python nodes, [run](../HistoryTest/runs/2026-11-17_124415Z_load_119d06e/RUN.md)) and 2 of 50 (Go nodes, [run](../HistoryTest/runs/2026-11-17_130730Z_load_119d06e/RUN.md)) requests were answered. A busy node's next heartbeat came about 20 s late; the gateway's 6 s silence rule (acknowledgement timeout plus hold) then failed a second job queued for it, took the node out of routing and so also failed the job it was streaming. Every earlier soak used the instant mock Ollama.

### Fixed
- Go gateway (`node_attach.go`, busy keep-alive): every authenticated node request (heartbeat, token event, command result) counts as contact, and the silence and acknowledgement rules count from the latest one; a node running a job it acknowledged gets `GATEWAY_HEARTBEAT_TIMEOUT_SEC` (default 30 s) instead of the 6 s rule. Idle nodes and real partitions keep the fast failover. No new setting.
- Go and Python nodes: Ollama `/api/tags` and `/api/ps` reads on the heartbeat loop and in the job policy check are bounded to 2 s; after a timeout the last good reading (at most 60 s old) is used and the backend is not asked again for 2 s. Other backend errors still fail at once. NODE-SPEC section 4 "Heartbeats while busy".

### Added
- `scripts/busy_heartbeat_e2e.py` ([commands/busy-heartbeat-e2e.md](commands/busy-heartbeat-e2e.md)): real gateway, two real nodes, real Ollama or the new busy-model mock (`MOCK_OLLAMA_BUSY_S` in `deploy/mock_ollama.py`: 8 s answers, status reads stall while one runs).

### Tests
- Busy-model mock BEFORE the fix (main bf6c7c3): Python nodes 0 of 12 answered ([run](../HistoryTest/runs/2026-11-17_141428Z_busy-heartbeat_bf6c7c3/RUN.md)), Go nodes 0 of 12 ([run](../HistoryTest/runs/2026-11-17_141553Z_busy-heartbeat_bf6c7c3/RUN.md)), with the PC's 502s and log lines (fail, as expected).
- AFTER the fix: Python 12 of 12 ([run](../HistoryTest/runs/2026-11-17_141510Z_busy-heartbeat_75bd1b3/RUN.md)), Go 12 of 12 ([run](../HistoryTest/runs/2026-11-17_141645Z_busy-heartbeat_75bd1b3/RUN.md)), no false departure, both nodes online at every sample.
- Real Ollama on the cloud machine (qwen2.5:0.5b on CPU, 2 clients, 10 requests, answers about 15-17 s each): Python nodes 10 of 10 ([run](../HistoryTest/runs/2026-11-17_151030Z_busy-heartbeat_75bd1b3/RUN.md)), Go nodes 10 of 10 ([run](../HistoryTest/runs/2026-11-17_151155Z_busy-heartbeat_75bd1b3/RUN.md)), no false departures, both nodes online at every sample. An earlier real-Ollama run is kept and marked invalid: the cloud Ollama runner wedged ([run](../HistoryTest/runs/2026-11-17_141735Z_busy-heartbeat_75bd1b3/RUN.md)). The PC re-run with `qwen2.5-coder:7b` is still to do.
- Gateway unit tests, all packages pass ([run](../HistoryTest/runs/2026-11-17_140835Z_gateway_75bd1b3/RUN.md)); Go node all pass ([run](../HistoryTest/runs/2026-11-17_141039Z_node-go_75bd1b3/RUN.md)); Python node 979 passed, 11 skipped ([run](../HistoryTest/runs/2026-11-17_141117Z_node-python_75bd1b3/RUN.md)); mock drift check 9 of 9 ([run](../HistoryTest/runs/2026-11-17_141424Z_mock-ollama_75bd1b3/RUN.md)).
- Still to do on the PC: re-run `load-soak.sh --real-model qwen2.5-coder:7b` for Python and Go nodes once the 24 h soak frees Docker.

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

## 2026-11-17 - Python node: direct QUIC path through both NATs (ADR-026 phase 2b, part 2)

Pheonix: D8 "both" (2026-11-16); the coordinator: "Go ahead with part 2" (2026-11-17).

### Added
- Licence review now covers the Python punch lockfile (`deploy/requirements/node-punch.txt`, area `node-python-punch`): 9 packages, 8 allowed and certifi (MPL-2.0, unmodified) conditional.
- Python node: `reach.punch` (default `true`), `reach.rendezvous` and `reach.stun`. After the first relayed connection the node punches a direct QUIC path to the gateway's agent with the Go agent's protocol and carries new connections over it; the relay stays the fallback. With no relay, rendezvous signaling and the direct path only ([feature](features/python-node-reach.md), NODE-SPEC section 10).
- `p2pnode/reach_quic.py` (aioquic, optional: `requirements-punch.txt`, lock `deploy/requirements/node-punch.txt`).
- Go test `TestPythonDialerInterop` (`P2P_PY_DIALER`): the Python dialer against the real Go relay and gateway agent.
- `scripts/punch_nat_e2e.py`: scenarios `python-cone`, `python-symmetric` and `python`, with `deploy/compose.punch-python.yml` and `deploy/Dockerfile.punch-python` ([config page](configuration/compose-punch-python.md)).

### Changed
- `scripts/punch_nat_e2e.py`: waits for the dialer's listening line before the first download (every scenario).

### Tests
- Cloud: Go interop, Go reach package with `-race`, Python reach tests 37 of 37, whole Python suite without aioquic 978 passed ([run](../HistoryTest/runs/2026-11-17_130817Z_reach_dc65c3c/RUN.md)).
- PC, two real NATs: all seven scenarios, 93 of 93 ([run](../HistoryTest/runs/2026-11-17_131246Z_reach_dc65c3c/RUN.md)); the first try failed on harness timing ([run](../HistoryTest/runs/2026-11-17_130756Z_reach_31c6d19/RUN.md)).

## 2026-11-17 - Account service runs on Windows; release test knows setup-only runners

## 2026-11-17 - Desktop app: Files and history page

### Added
- Files and history page (redesign R4, V5) for Node and Both: each project copy on this computer's node, and a day-grouped timeline of files added, changed, moved and deleted, folders, restores and copies from the gateway, with lines added and removed and a path filter. Reads the Go node's file history (NODE-SPEC 9.2).
- Core `file_history.rs` and the shell command `file_history` (52 commands in all). No planned pages are left in the app.

### Tests
- Cloud: core and shell, node unit tests 17 of 17, UI smoke 66 of 66 ([run](../HistoryTest/runs/2026-11-17_130550Z_desktop_ac6eb53/RUN.md)).

## 2026-11-17 - Federation hub carries universal accounts to members (ADR-030 phase A2b)

### Added
- Federation hub: `GATEWAY_FEDERATION_HUB_ACCOUNTS_HOME` and `GATEWAY_FEDERATION_HUB_ACCOUNTS_KEY` (or `_FILE`). The hub announces the account service beside it to approved members in a signed `fed_accounts` command, binds each member's `GATEWAY_ID` (`accounts_audience`), lists those ids at the service every 5 s, and passes revocations on through the heartbeat. A member needs only `GATEWAY_ACCOUNTS_ACCEPT=on` and its accounts key, with no `GATEWAY_ACCOUNTS_HOMES` ([feature](features/gateway-universal-accounts.md) section 9, [settings](configuration/gateway-compose.md)). Both settings are in the settings schema, so the desktop app's Gateway settings page shows them.
- Account service: `ACCOUNTS_HUB_KEY_FILE` turns on `PUT /v1/hub/audiences` and `GET /v1/hub/revocations` for the hub; `ACCOUNTS_AUDIENCES=hub` issues gateway tokens only for the gateways the hub lists ([command](commands/p2p-accounts.md), [feature](features/account-service.md)).
- Gateways refuse tokens issued at or before a revocation (account disabled, deleted, password changed). The hub applies its own at once.
- `scripts/hub_accounts_e2e.py` ([command](commands/hub-accounts-e2e.md)).

### Tests
- Full Go module with the new hub, member and account service tests: pass ([run](../HistoryTest/runs/2026-11-17_125700Z_gateway_d17b0e0/RUN.md)).
- Real account service, hub and member: 13 of 13; disable to refusal took 4.0 s ([run](../HistoryTest/runs/2026-11-17_125905Z_accounts_d17b0e0/RUN.md)). A2a script 14 of 14 ([run](../HistoryTest/runs/2026-11-17_125924Z_accounts_d17b0e0/RUN.md)); account service smoke 25 of 25 ([run](../HistoryTest/runs/2026-11-17_125927Z_accounts_d17b0e0/RUN.md)).
- `go vet` and `govulncheck` v1.9.0 with Go 1.27.4: no vulnerabilities ([run](../HistoryTest/runs/2026-11-17_125936Z_gateway_d17b0e0/RUN.md)).
- After merging main (request tracing): full module pass ([run](../HistoryTest/runs/2026-11-17_130249Z_gateway_4cfc1f1/RUN.md)), hub e2e 13 of 13 ([run](../HistoryTest/runs/2026-11-17_130439Z_accounts_4cfc1f1/RUN.md)).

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
- The account service (`p2p-accounts`) refused its own data folder on Windows, where Go reports every file as 0666 and every folder as 0777 (found by local-ci on the PC, `TestStoreFiles`). Its owner-only checks now read the access list (DACL) on Windows, and the folder and files it creates get a protected owner-only DACL ([data files](files/account-service-data.md)). POSIX behaviour is unchanged.
- `scripts/test_release.py` failed on main because `setup.sh --sandbox desktop-commander-debian12` has no release image. That runner is deliberately built on the volunteer's machine; `release.py` now names it in `SETUP_ONLY_SANDBOXES` and the test checks that it is not published.

### Tests
- Account service tests with the race detector, Windows vet and test build ([run](../HistoryTest/runs/2026-11-17_131158Z_accounts_2cf072d/RUN.md)); the Windows run itself is the PC's local-ci. Release tests 39 of 39 ([run](../HistoryTest/runs/2026-11-17_131202Z_release_2cf072d/RUN.md)).

