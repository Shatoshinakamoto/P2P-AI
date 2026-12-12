# Partial-row closure and residual tracker, set F (2026-12-12)

Owner, 2026-12-12: get every idle thread to finish so it can be resolved, without skipping any PC test run that is required.
This page is the second pass over the rows that set B left `[~]` or 🟡: `docs/MASTER-TODO.md`, the `docs/production-readiness.md` checklist, `docs/features/tool-capability-plan.md` item 9, and the partial rows of `docs/universal-architecture.md`, `docs/security-model.md`, `docs/protocol-and-api.md` and `docs/SECURITY.md` (page A looked for `[~]` only and missed these table rows). Reasons from set B: [PARTIAL-ROW-CLOSURE-2026-12-12-B.md](PARTIAL-ROW-CLOSURE-2026-12-12-B.md), "Left partial".

**What "closed" means.** A row is closed (`[x]` or ✅) only where the work the row itself describes is built and evidenced (cited files checked to exist on 2026-12-12). Each closed row ends with `Closed 2026-12-12; remaining work: <ids>`. Every missing piece is its own unchecked item below with an id (`PRC-F-nn`), or points to an existing id of sets A to D, so a closed row never hides work. The public-launch rows of `production-readiness.md` were closed strictly: only where nothing cloud-buildable is left and the rest is PC, HW or OWNER.

Kinds: **PC** = needs the owner's Windows PC or a real live run (goes into the single PC pass, see [single-pc-pass-2026-12.md](../qa/single-pc-pass-2026-12.md)); **BUILD** = code not written yet; **HW** = hardware not owned; **OWNER** = owner decision, deployment or credential.

Code built in this pass: one (A7, `setup.sh` / entrypoint `P2P_NODE_CONCURRENCY_FROM_OLLAMA`, item PRC-F-00). Tests run: `python3 -I scripts/test_node_entrypoint.py` (35 OK), `python3 -I scripts/test_volunteer_hardware.py` (13 OK), `go test -run TestPickAssistByScore ./internal/gateway` (ok). Not archived in HistoryTest yet.

## Built in this pass

- [x] PRC-F-00 (BUILD) A7: `setup.sh` writes the node's `max_concurrent_jobs` from the same profile value as `OLLAMA_NUM_PARALLEL`.
  Built 2026-12-12: `deploy/node-native-entrypoint.sh` new `P2P_NODE_CONCURRENCY_FROM_OLLAMA` (0|1, Go node only, strict, writes `concurrency_from_ollama`), `deploy/volunteer/compose.yml` passes it and `OLLAMA_NUM_PARALLEL` to the node, `deploy/volunteer/setup.sh` writes `P2P_NODE_CONCURRENCY_FROM_OLLAMA=1` with the bundled Ollama and a profile value. Tests: class `ConcurrencyFromOllama` in `scripts/test_node_entrypoint.py`. Docs: `docs/commands/node-entrypoint.md`, `docs/configuration/volunteer-compose.md`. Not run on a live node (PC pass).
- [ ] PRC-F-00a (PC) Volunteer stack on the PC with `--hardware cpu`: node log shows `max_concurrent_jobs` 2 and the gateway reports it.

## docs/MASTER-TODO.md

- Line 86 (two-host TLS test) stays `[~]`: stages 2 and 3 are the row; tracked as PRC-A-12 and PRC-B-53.
- Line 102 (node identity seeds) closed: `deploy/node-config.json` is no longer in the tree; the entrypoint writes the config and the node creates its key in its own volume (`identity_key_file` `/data/node-<lang>.key`). Nothing remains.
- Line 222 (protocol version negotiation, streaming, network cancellation in the C++ runtime) stays `[~]`: none of the three is built.
- Line 290 (Agentic IDE) stays `[~]`: lives in P2P-AI-IDE; not verifiable here.

### `--backend gpu` (line 113)
`--backend gpu` was built meanwhile (page E, [features/docker-gpu-backend.md](../features/docker-gpu-backend.md)); its live run is PRC-E-01 (PC). No new item.

### Load, soak and chaos (line 114)
- [ ] PRC-F-03 (PC) Full 24 h soak on a stable host (two attempts ended in host crashes, runs invalid).
- [ ] PRC-F-04 (PC) A passing real-model load run (`load-soak.sh --real-model`); the busy-node-taken-for-gone fault was fixed by PR #592, the re-run is not recorded.
- [ ] PRC-F-05 (BUILD) The 4 to 8 s wait of direct-gateway volunteer nodes (Rust, C++, TypeScript, Python) after their Ollama container dies (the Go layouts have the DNS bound).

### Workspaces (lines 145, 146)
- [ ] PRC-F-06 (BUILD) Slice D2: failover of a running job to another node.
- [ ] PRC-F-07 (BUILD) Slice E2: session history.
- [ ] PRC-F-08 (BUILD) Slice E2: workspace changes during inference (comes with write tools in agent runs).

### Protocol in the C++ runtime (line 222, row stays open)
- [ ] PRC-F-09 (BUILD) Version negotiation in the stage Open (the gateway/node HTTP side is built, PRC-B-54).
- [ ] PRC-F-10 (BUILD) Streaming tokens to the caller over the network.
- [ ] PRC-F-11 (BUILD) Cancellation from the caller over the network.

### Agentic IDE (line 290, row stays open)
- [ ] PRC-F-12 (BUILD, P2P-AI-IDE) I6 extensions.
- [ ] PRC-F-13 (BUILD, P2P-AI-IDE) I7 TandemForge engine.
- [ ] PRC-F-14 (BUILD, P2P-AI-IDE) The VS Code extension side track.

### NEXUS Engine network runtime (line 296)
The row text was stale: E4 (Nexus stage worker) and E5 (gateway `engine`) were built 2026-12-07, E9a to E9c too ([features/nexus-network-runtime-plan.md](../features/nexus-network-runtime-plan.md)).
- [ ] PRC-F-15 (BUILD) E0b: advert fields `offers` and `tls_pin_sha256` in the IDE, TandemForge and Nexus parsers, shared vectors.
- [ ] PRC-F-16 (BUILD) E6: P2P-AI core crate and setup pages shared as packages; NEXUS Desktop "P2P-AI Network" pages (needs the X3 and X5 choices, OWNER).
- [ ] PRC-F-17 (BUILD) E7: NEXUS Desktop gateway and both roles, all 15 pages, sidecar binaries in the installers.
- [ ] PRC-F-18 (BUILD, PC) E8: dynamic re-slicing between sessions, more than two stages, two machines (S4).
- [ ] PRC-F-19 (BUILD) E9d: shared `.nxu` training (X4 choice, OWNER).
- [ ] PRC-F-20 (BUILD) E10: Nexus swarm protocol, gateway swarm grants, `nexus-swarm` engine, MoE expert slices across nodes.
- [ ] PRC-F-21 (BUILD) E11: NEXUS automatic peering and model sharing on its own network, opt-in.
- [ ] PRC-F-22 (OWNER) Upstream asks U1 to U3 in nexus-engine.

### Multi-Upstream Go nodes and Dev-Orchestrators (line 297)
- [ ] PRC-F-23 (BUILD, P2P-AI-IDE) M7: IDE Dev-Orchestrator (sidecar, slot board, sandbox pages).
- [ ] PRC-F-24 (BUILD, P2P-AI-IDE) IDE Routing pages.
- [ ] PRC-F-25 (BUILD, P2P-AI-IDE) M8 macOS sandbox in the IDE and M12 IDE Codex runner.
- [ ] PRC-F-26 (HW) `codex-macos` backend (needs a Mac).
- [ ] PRC-F-27 (PC) One full PC local-ci pass of the merged M-work.

### A7 (line 360) closed by PRC-F-00. Registry restructure (line 364)
- [ ] PRC-F-28 (BUILD) R-3: split the gateway package along trust lines (`registry`, `sched`, `attach`, `api`, `agent`, `federation`, `master`) (ADR-051).
- [ ] PRC-F-29 (BUILD) R-4: a node `jobstream` type owns the ADR-048 changes (ADR-051).

## docs/production-readiness.md

Closed (3): API, Supply chain, Containers. Left 🟡 (8): Build, Tests, AuthN/Z, Limits, Transport, Enrolment, Inference, Ops (Docs was already ✅). Their text was brought up to date (node limits, `/api/show`, version negotiation, tested runbooks, encrypted backups, structured logs are built since the page was written). Missing pieces: sets B items PRC-B-49 to PRC-B-55 and PRC-B-58, PRC-B-59, plus:
- [ ] PRC-F-30 (BUILD) Limits: carry the limits of HTTP-registered nodes across Redis replicas (PRC-B-52 note).
- [ ] PRC-F-31 (BUILD) Ops: OpenTelemetry tracing from the website and from federation members.
- [ ] PRC-F-32 (BUILD) Enrolment: C++ node sends `protocol_min/max` (the one-line change of PRC-B-54, not built).
- [ ] PRC-F-33 (BUILD) Transport: native TLS in the C++ node on Windows (today a TLS sidecar), or retire the node (ADR-034).
- Closed rows: API leaves PRC-B-07 (PC); Supply chain leaves PRC-B-58 (OWNER); Containers leaves PRC-B-59 (HW) and PRC-A-12 (PC).

## docs/features/tool-capability-plan.md

- Item 9 (escalation) closed: PRC-B-60 built `GATEWAY_AUTOPILOT_ASSIST_BY_SCORE` and `pickAssistByScore` (`go test -run TestPickAssistByScore ./internal/gateway` ok, 2026-12-12). Remaining: [ ] PRC-F-34 (PC) one Autopilot run against a real scorecard file (`--save-score`) with two allow-listed assist models.

## docs/universal-architecture.md (rows 1 to 3 of "The four original projects")

Closed: Supplier daemon, Gateway peer, Public API + frontend exist and run in the Docker stacks. Remaining: Supplier daemon PRC-B-54, PRC-B-55 (HW), PRC-A-12; Gateway peer PRC-B-01a, PC-RS-1 to PC-RS-3; Public API + frontend PRC-B-40 (OWNER).

## docs/security-model.md

- Arbitrary code on nodes: closed, the node policy denies every operation outside a closed set (`unknown_op`, `P2P-AI-Nodes/Go/internal/node/policy.go`); code runs only in the opt-in no-network sandbox runner on a signed `run_job`. Nothing remains.
- Flooding / abuse: closed (rate limits, caps, body limit, per-IP flood control built). Remaining: PRC-F-35 and PRC-F-36.
- Malicious node output: closed for public nodes (canary and duplicate checks, `output_checks.go`, [features/node-output-checks.md](../features/node-output-checks.md)). Remaining: PRC-F-37.

## docs/protocol-and-api.md

- Caps: closed for per-key monthly token caps (`MonthlyCap`, `DEFAULT_MONTHLY_TOKENS`). Remaining: PRC-F-35.
- Metering: closed for reported counts with an estimate fallback (`EstimateTokens`). Remaining: PRC-F-38.

## docs/SECURITY.md

- Memory safety: closed, the C++ build has `-fstack-protector-strong`, `_FORTIFY_SOURCE=3`, RELRO and `-Werror` for our code (`P2P-AI-Distributed/CPP/CMakeLists.txt`). Remaining: PRC-F-39.

Items for those rows:
- [ ] PRC-F-35 (BUILD) Monthly request caps and per-project caps in the Go gateway (token caps per key exist).
- [ ] PRC-F-36 (PC) A live flood and abuse run (OWASP ZAP or the load test with hostile clients) against the Docker stack.
- [ ] PRC-F-37 (BUILD) Prompt/response drift check and redundant sampling for shard stage output (the canary and duplicate checks cover public nodes only).
- [ ] PRC-F-38 (BUILD) Pre-check of a cap with a token estimate before dispatch (not found in the code on 2026-12-12); reconcile after completion exists.
- [ ] PRC-F-39 (BUILD) ASan and UBSan run of the C++ test suite, archived in `HistoryTest/`.
