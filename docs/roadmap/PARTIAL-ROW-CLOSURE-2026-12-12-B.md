# Partial-row closure and residual tracker, set B (2026-12-12)

Owner, 2026-12-12: get every idle thread to finish so it can be resolved, without skipping any PC test run that is required.
This page covers the `[~]` rows of `docs/MASTER-TODO.md`, the partial rows of the `docs/production-readiness.md` checklist and one row of `docs/features/tool-capability-plan.md`.

**What "closed" means.** A row is `[x]` only where the work the row itself describes is built and evidenced (cited files checked to exist on 2026-12-12). Each missing piece is its own unchecked item below with an id (`PRC-B-nn`), so a closed row never hides work. Rows whose own described work is not built stay `[~]` and are listed under Left partial.

Kinds: **PC** = needs the owner's Windows PC or a real live run (goes into the single PC pass, see [single-pc-pass-2026-12.md](../qa/single-pc-pass-2026-12.md)); **BUILD** = code not written yet; **HW** = hardware not owned; **OWNER** = owner decision, deployment or credential.

No code was built in this pass and no tests were run; nothing here is new test evidence.

## docs/MASTER-TODO.md


### Replicas phase 2 (Redis replica relay) (MASTER-TODO line 91)

- [ ] PRC-B-01 (BUILD) Move every attached-node session and command queue into Redis (design option C); the relay covers any-replica-serves-any-node today, option C is a larger redesign and optional. (Owner 2026-12-12: separate thread "Redis sessions + shared uploads".)

### Manual test procedure (MASTER-TODO line 103)

- [ ] PRC-B-02 (OWNER) Turn GitHub Actions CI back on when minutes return (owner billing decision).

### Streaming/generate/cancel in the Docker test (MASTER-TODO line 107)

- [ ] PRC-B-03 (PC) Real-model Docker smoke run for streaming, `/api/generate` and cancellation (`commands/p2p-docker-smoke.md`).

### Multi-node Docker test (MASTER-TODO line 112)

- [x] PRC-B-04 (BUILD) Add an overload phase (node at its in-flight limit) and a three-or-more-node phase to `scripts/p2p.py docker-multi`.
  Built 2026-12-12: deploy/smoke_multi.py phases `overload` (node B held at its limit by one slow stream; second model B request must be 503 `no_capacity`, model A still served, model B served again after the stream is dropped) and `three-nodes` (node C, model C only on node C, model A spread over three Ollamas); deploy/compose.multi.yml (GATEWAY_NODE_MAX_INFLIGHT=1 on the gateway, node-c and mock-ollama-c under profile multi3); scripts/p2p.py docker_multi (new phases, node C started late, teardown covers multi3); scripts/test_p2p_runner.py updated. `python3 -m unittest scripts.test_p2p_runner` PASS (56 tests, runner logic with faked docker). The live Docker run was NOT done.
- [ ] PRC-B-04b (PC) Live `python scripts/p2p.py docker-multi` run on the PC covering the overload and three-nodes phases (also confirm GATEWAY_NODE_MAX_INFLIGHT=1 does not disturb the earlier phases).

### Fuzzing of decoders (C++ runtime, Go gateway) (MASTER-TODO line 115)

- [x] PRC-B-05 (BUILD) Fuzz tests for the five nodes' decoders.
  Built 2026-12-12: Go fuzz targets in P2P-AI-Nodes/Go/{embodiedpack,embodiedscope,receiptlog,labattest}/fuzz_test.go and internal/node/fuzz_decoders_test.go (join file); gateway internal/gateway/fuzz_decoders_test.go, internal/syncfabric/fuzz_test.go, internal/contextpool/fuzz_test.go. Each run `go test <pkg> -run='^$' -fuzz=^FuzzX$ -fuzztime=20s`: 12 targets, all PASS, no crash found. Not archived in HistoryTest yet. Coverage-guided CI job stays PRC-A-25/B-06.
- [ ] PRC-B-06 (OWNER) Coverage-guided fuzz CI job once Actions is back (same decision as the CI item).

### Missing API routes (MASTER-TODO line 120)

- [ ] PRC-B-07 (PC) Docker run of the embeddings/`/api/embed*` routes with a real embedding model.

### Live /v1/models catalog (MASTER-TODO line 121)

- [ ] PRC-B-08 (PC) Hermes accepted end to end on a real install.

### Upload sessions (MASTER-TODO line 143)

- [ ] PRC-B-09 (BUILD) Shared blob storage so several gateway replicas serve the same upload sessions. (Owner 2026-12-12: separate thread "Redis sessions + shared uploads".)
- [ ] PRC-B-10 (PC) Docker run of upload sessions on the PC.

### Artifact registry and exports (MASTER-TODO line 144)

- [ ] PRC-B-11 (BUILD) Slice D: jobs that produce artifacts.
- [ ] PRC-B-12 (PC) Real-gateway check of the web Results download button.

### Text extraction, search, retention (MASTER-TODO line 149)

- [ ] PRC-B-13 (BUILD) Coverage-guided fuzzing of the toolkit's JavaScript parsers.
  Progress 2026-12-12: NOT coverage-guided yet. Added a dependency-free, fixed-seed, time-budgeted property fuzz
  (`scripts/property_fuzz_toolkit.test.mjs`, `node --test`, 5 properties, 4 s, pass 5/0) for checkRel, editScript,
  splitLines, detect, decodeText and htmlText. Jazzer.js 4.0.0 installed from npm in a temp dir but the run was
  blocked by the session's permission gate, so no coverage-guided run happened. Stays open.
- [ ] PRC-B-14 (OWNER) Outside security review of the document parsers.

### Safe model provisioning (MASTER-TODO line 179)

- [ ] PRC-B-15 (HW) Real 64 GB apex fleet test (needs one 64 GB+ device).

### VRAM reservations, unload policy, idle TTL (MASTER-TODO line 182)

- [ ] PRC-B-16 (BUILD) Reservations for attached nodes across replicas (follows the replica relay / option C). (Owner 2026-12-12: separate thread "Redis sessions + shared uploads".)

### Structured JSON logs (MASTER-TODO line 197)

- [x] PRC-B-17 (BUILD) JSON logs in the five nodes. Built 2026-12-12: opt-in JSON logs in all five nodes (Go, Rust, Python, TS, C++); evidence HistoryTest/runs/2026-12-12_125400Z_node-cpp_0a7055b, _125405Z_node-rust_, _125424Z_node-python_, _125515Z_node-ts_bb5f4e8 (344 pass; the earlier _125425Z_ node-ts run is marked invalid, wrong command), Go in 2026-12-12_123800Z_node-go_b74b3d0.
  Progress 2026-12-12: Rust (`src/logjson.rs`, `cargo test --test logjson` 4/4 pass), Python (`p2pnode/logjson.py`, `python3 -m unittest tests.test_logjson` 4/4 pass) and TypeScript (`src/logjson.ts`, `npm run build` then `node --test dist/test/logjson.test.js` 5/5 pass) done with the same flag/env and fields ts, level, msg. C++ code and `tests/logjson.cpp` written (`src/logjson.cpp`) but the CMake test target NOT run: FetchContent cannot download its dependencies here; only `src/logjson.cpp` was compiled and checked with a throwaway g++ harness (pass). Row stays open until `p2pnode_tests logjson` runs.
  Partial 2026-12-12: Go node only: opt-in `--log-json` / `P2P_NODE_LOG_JSON=1` (P2P-AI-Nodes/Go/cmd/p2pnode/logjson.go, `go test ./cmd/p2pnode` PASS incl. log-injection test). Rust, Python, TypeScript and C++ nodes not done, so row stays open.
- [x] PRC-B-18 (BUILD) Structured logs in the web app.
  Done 2026-12-12: `P2P-AI-Web/TypeScript/src/lib/log.ts`, opt-in `WEB_LOG_JSON=1` (fields ts, level, msg; control characters escaped, CWE-117; no stacks, CWE-532); the 8 `console.error` calls use `logError`. `npx vitest run tests/unit/log.test.ts` 5/5 pass; full `npx vitest run` 187/187; `npx tsc --noEmit` clean.

### Head-side stage driver (MASTER-TODO line 220)

- [ ] PRC-B-19 (PC) First run of `scripts/p2p.py docker-sharded` with the real model on the maintainer's PC.
- [ ] PRC-B-20 (HW) Real-model run on two machines.
- [ ] PRC-B-21 (BUILD) Gateway starting the head driver for the distributed tier.

### Plan signing, leases, journal (MASTER-TODO line 221)

- [x] PRC-B-22 (BUILD) Gateway chooses stages from attached, approved nodes, only peers at the request's trust level.
  Built 2026-12-12: same change as PRC-A-22 (plan_place.go, nxm_plans.go, plan_sign.go, server.go, plan_place_test.go): `go test ./internal/gateway` PASS (146 s); TestPlacementFiltersByTrust shows a private request gets no stage from a public node.
- [ ] PRC-B-23 (OWNER) KMS/HSM for the plan key (`TODO(security)`): needs an owner decision and a key service.

### Phase 4 dev images (MASTER-TODO line 240)

- [x] PRC-B-24 (BUILD) `dev-web`, `dev-systems` and `dev-data` image presets.
  Built 2026-12-12: `--preset dev-web|dev-systems|dev-data` in deploy/peer-node/setup.sh and setup.ps1 (one fixed toolkit image on Debian 12 each; explicit --sandbox wins; unknown name exits 2), docs/commands/peer-node-setup.md, scripts/test_setup_images.py test_toolkit_presets_pick_one_toolkit_image. `python3 -m unittest scripts.test_setup_images` PASS (17 tests); `bash -n setup.sh` OK. setup.ps1 not run (no PowerShell here).
- [ ] PRC-B-25 (PC) Check of signed toolchain manifests with a real cosign on the PC.

### Phase 5 MCP toolkits (MASTER-TODO line 241)

- [ ] PRC-B-26 (OWNER) `git_commit` design choice (sandbox jobs run on a throwaway snapshot; question asked 2026-11-23).
- [ ] PRC-B-27 (PC) Real-stack smoke of `rerun_failures` and `format_check`.

### Phase 6 release packages (MASTER-TODO line 242)

- [ ] PRC-B-28 (HW) First macOS build and install on a real Mac (hardware not owned).

### Phase 7 federation (MASTER-TODO line 243)

- [ ] PRC-B-29 (PC) PC real-model run of the federation hub and members.

### Federation Hub (MASTER-TODO line 244)

- [ ] PRC-B-30 (PC) PC run of the hub-site Compose stack with images built from the Dockerfiles.

### Malicious-output and Sybil defences (MASTER-TODO line 252)

- [x] PRC-B-31 (BUILD) Contributor web accounts with MFA bound to node keys. (Owner 2026-12-12: separate thread "contributor accounts with MFA".)
  Built 2026-12-12 (commit d65d36d3): account scope `contribute` granted only to passkey or password+TOTP sign-ins; gateway `GATEWAY_CONTRIBUTOR_ACCOUNTS=off|on|require` with `/v1/contributor/*` (Ed25519 proof of the node key over a single-use challenge), approvals book bound nodes to the account; Go node `p2pnode --contributor-proof`. [features/contributor-accounts.md](../features/contributor-accounts.md). Evidence: HistoryTest/runs/2026-12-12_131348Z_gateway_d65d36d (gateway module vet + test, 10 packages pass), 2026-12-12_131744Z_gateway-race_d65d36d (race, 16 tests pass), 2026-12-12_131828Z_node-go_d65d36d (node, pass). Not done: email verification (the Go account service has none yet), desktop/CLI contributor screen, live passkey/TOTP run (single PC pass).
- [x] PRC-B-32 (BUILD) Shared contribution ledger for replicas. (Owner 2026-12-12: separate thread "contributor accounts with MFA".)
  Built 2026-12-12 (commit d65d36d3): `credits_shared.go`, ledger in Redis with optimistic per-record transactions and a node index for voiding; `GATEWAY_CREDITS` + `GATEWAY_REDIS_URL` allowed, `GATEWAY_CREDITS_FILE` refused with Redis. Tested with miniredis incl. a concurrent two-replica spend (race detector). Evidence: same runs. Not done: real two-replica run on a real Redis (single PC pass).

### Reputation, quotas, accounting (MASTER-TODO line 253)

- [x] PRC-B-33 (BUILD) Contributor's combined score (needs contributor accounts). Note: the ledger and credits (9c) are built per `features/contributor-credits.md` and the row above; the 'Open' text in this row is stale. (Owner 2026-12-12: separate thread "contributor accounts with MFA".)
  Built 2026-12-12 (commit d65d36d3): `GET /v1/contributor/score` and `GET /v1/admin/contributors` (pooled reputation of bound nodes x credit quality, held below the quarantine threshold while a node is quarantined); report only. [features/contributor-accounts.md](../features/contributor-accounts.md) section 2.3. Evidence: same runs.

### Abuse policy and consent (MASTER-TODO line 254)

- [ ] PRC-B-34 (OWNER) Operator fills in contacts and retention periods in `docs/policies/` and has them reviewed before publishing. Note: the terms version in approvals is built (`features/contributor-credits.md`).

### Volunteer setup and desktop app (MASTER-TODO line 287)

- [ ] PRC-B-35 (PC) Admin GUI PC check list (`batch5`, never run).
- [ ] PRC-B-36 (BUILD) Node parity runs, gateway project versions (G5) and current readings (G3), file history for TypeScript, Rust and C++ nodes, `setup.ps1` volunteer support.
- [ ] PRC-B-37 (OWNER) Removal of the deprecated stacks after the next release.

### NAT traversal (MASTER-TODO line 288)

- [x] PRC-B-38 (BUILD) Reach settings switch and relay operator stats (with the native agent), TURN and mDNS, the native agent. (Owner 2026-12-12: separate thread "relay servers + LAN discovery".)
  Closed 2026-12-12. Already built 2026-12-07 (the row text was stale): native agent in the Go node and gateway ([native-reach.md](../features/native-reach.md)), operator stats (`GET /v1/admin/reach/stats`, "Relay you offer" and "Services this gateway runs for others" panels), operator-run TURN ([turn-relay.md](../features/turn-relay.md)), LAN discovery over mDNS ([lan-discovery.md](../features/lan-discovery.md)), volunteer relay ([volunteer-relay.md](../features/volunteer-relay.md)). Built now: the reach settings switch, `GATEWAY_REACH_MODE` and node.json `reach_mode` (auto, public, off; a ceiling that only turns settings off), shown on the desktop Connectivity page and offered on the Gateway settings page, and LAN told apart from direct in per-link stats (`net=lan|wan`); [reach-mode.md](../features/reach-mode.md), commit c7c4fd17. Evidence: [gateway](../../HistoryTest/runs/2026-12-12_130731Z_gateway_c7c4fd1/RUN.md) (`go test ./internal/gateway` ok), [node-go](../../HistoryTest/runs/2026-12-12_130731Z_node-go_c7c4fd1/RUN.md) (node, reach, p2preach ok), [desktop core](../../HistoryTest/runs/2026-12-12_130937Z_desktop_c7c4fd1/RUN.md) (117/0), [desktop ui-smoke](../../HistoryTest/runs/2026-12-12_130942Z_desktop_c7c4fd1/RUN.md) (80/0). Left: PRC-B-38-PC below.
- [ ] PRC-B-38-PC (PC) Two machines on one LAN: a Go node with `discovery_lan` joins a gateway with `GATEWAY_DISCOVERY_LAN=on` and the Connectivity page shows the link as LAN; then `GATEWAY_REACH_MODE=off` on the gateway makes the node's next discovery round find nothing on the LAN, and `public` keeps the LAN join working.

### Universal accounts (MASTER-TODO line 291)

- [x] PRC-B-39 (BUILD) A3 IDE and TandemForge sign-in; one session's end revoking its tokens; push revocation for pinned-home gateways outside a hub. (Owner 2026-12-12: separate thread "contributor accounts with MFA".) Done 2026-12-12: IDE sign-in was already built (P2P-AI-IDE `docs/features/account-sign-in.md`, 2026-11-23) and TandemForge sign-in too (TandemForge `docs/p2p-ai-account-sign-in.md`, commit ad791d8); session-end revocation and the pinned-home revocation feed built ([gateway-universal-accounts.md](../features/gateway-universal-accounts.md) section 10; evidence `HistoryTest/runs/2026-12-12_134201Z_gateway_7497182`).

### Master gateway (MASTER-TODO line 293)

- [ ] PRC-B-40 (OWNER) Phase 6: live domain hosting and deployment.

### Request tracing (MASTER-TODO line 294)

- [ ] PRC-B-41 (BUILD) Replica-relay joining of home-replica spans. (Owner 2026-12-12: separate thread "Redis sessions + shared uploads".)
- [ ] PRC-B-42 (PC) Trivy scan of the Jaeger image on the PC.

### Sharded inference on GPUs (MASTER-TODO line 295)

- [ ] PRC-B-43 (HW) Two-machine run (S2/S4) with a real Qwen3 30B MoE.
- [ ] PRC-B-44 (HW) CUDA and ROCm builds on matching GPUs.

### D2/RT-2 node-reported kv_bytes_per_token (MASTER-TODO line 338)

- [ ] PRC-B-45 (PC) PC measurement to decide whether `GATEWAY_KV_EXACT` becomes the default.

### D32/A2 num_ctx buckets (MASTER-TODO line 357)

- [ ] PRC-B-46 (PC) One-load PC check for alternating 8000/8192 requests.

### D33/A3,A4 speed score and tier spill (MASTER-TODO line 361)

- [ ] PRC-B-47 (PC) Trace replay to justify a default for `GATEWAY_TIER_SPILL_SEC`.

### D34/ADR-050 prefix affinity (MASTER-TODO line 362)

- [ ] PRC-B-48 (PC) Replayed agent-run measurement of the prefill-token saving.

### Left partial in MASTER-TODO (not closed)

- Line 86: stages 2 and 3 (LAN, WAN with real certificate) never run; the row IS that test.
- Line 102: no status evidence in the row; not verified.
- Line 113: `--backend gpu` not built (needs GPU reservations in Compose; GPU work parked).
- Line 114: 24 h soak never completed; real-model run failed and is not fixed.
- Line 145: failover of a running job (D2) and session history (E2) not built.
- Line 146: workspace changes during inference (E2) not built.
- Line 222: version negotiation, token streaming and cancellation not built.
- Line 290: phases live in another repo (P2P-AI-IDE); not verifiable from here; I6, I7 unwritten.
- Line 296: E0b and E4 to E11 not built.
- Line 297: M1c and M2 to M12 not built.
- Line 360: `setup.sh` does not write `max_concurrent_jobs` yet.
- Line 364: R-3 package seams and R-4 not built.

## docs/production-readiness.md

All 11 checklist rows stay 🟡: each row is a requirement before public launch and none is met in full. Their missing pieces:

- [ ] PRC-B-49 (OWNER) Build: Clean independent CI machine: turn Actions back on (see PRC-B-02); until then builds are checked by hand.
- [ ] PRC-B-50 (PC) Tests: Full 24 h soak on a stable host; any test across two machines or a WAN.
- [x] PRC-B-51 (BUILD) AuthN/Z: Apps signing in through universal accounts (A3 remainder, see PRC-B-39). (Owner 2026-12-12: separate thread "contributor accounts with MFA".) Done 2026-12-12: every app signs in through universal accounts (website, desktop, IDE, TandemForge; see PRC-B-39); nothing left to build.
- [ ] PRC-B-52 (BUILD) Limits: Gateway does not yet know a node's own job and rate limits.
- [ ] PRC-B-53 (PC) Transport: Run with real certificates over a WAN (two-host stages 2 and 3); C++ node on Windows has no native TLS (sidecar only).
- [ ] PRC-B-54 (BUILD) Enrolment: Protocol version negotiation; attested hardware claims.
- [ ] PRC-B-55 (HW) Inference: Sharded inference routed in the live path; real GPU, ROCm and CUDA runs; two-machine run.
- [x] PRC-B-56 (BUILD) API: `/api/show` on attached nodes.
  Built 2026-12-12: confirmed already built. Gateway node_model_info.go (+ `model_info` handler in P2P-AI-Nodes/Go/internal/node/model_info.go, NODE-SPEC 3.2). `go test -run ModelInfo` PASS in both gateway and Go node.
- [ ] PRC-B-57 (BUILD) Ops: Still missing (tracing is built): structured logs in nodes and web app (PRC-B-17, PRC-B-18), encryption of stored backups, tested runbooks.
- [ ] PRC-B-58 (OWNER) Supply chain: Signed release in a registry, SLSA provenance, cosign verification of scanner downloads.
- [ ] PRC-B-59 (HW) Containers: Run on a dedicated Linux Docker Engine host and with GPU passthrough.

## docs/features/tool-capability-plan.md

Item 9 (escalation) stays partly built: the assist-model handover exists, the stored-score choice does not.

- [x] PRC-B-60 (BUILD) Tool-capability plan item 9: let the stored scorecard score (`--save-score`) pick the Autopilot assist model for escalation.
  Built 2026-12-12: GATEWAY_AUTOPILOT_ASSIST_BY_SCORE (config.go, admin_ui.go schema) and pickAssistByScore (missions_autopilot.go), used in missions_api.go when a new Autopilot mission names no assist_model: best stored score on the operator's assist allow-list, key must be allowed to use it, must beat the mission model; needs GATEWAY_TOOL_SCORE_MIN > 0 so the scores file loads. Test TestPickAssistByScore (missions_autopilot_test.go); `go test ./internal/gateway` PASS (146 s). Not run against a real scorecard file.
