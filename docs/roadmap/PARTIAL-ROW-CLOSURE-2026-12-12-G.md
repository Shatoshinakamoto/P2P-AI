# Partial-row closure and residual tracker, part G (2026-12-12)

Method and meaning of "closed": see the engine repo's partial-row closure page. A row is marked done only when the
work the row itself describes is built and evidenced; every missing piece is its own unchecked item here
(counted by the census as an open checkbox). Kinds: **PC** = owner's Windows PC or a real live run; **BUILD** = code
not written; **HW** = hardware the project lacks; **OWNER** = owner decision. Ids are stable.

Files covered: `docs/REQUIREMENTS_TRACEABILITY.md`, `docs/roadmap/OWNER-GOALS-2026-12-05.md`,
`docs/restructure/NEXUS-NODES-RESTRUCTURE.md`, `docs/brainstorm/01-runtime-math-and-throughput.md`,
`docs/brainstorm/04-nexus-integration-and-engine-routing.md`. This is the second look at the rows page C left partial,
after the head driver and signed-plan routing (PRC-C-07), node limits, protocol negotiation, JSON logs, fuzzing, the
C++ cluster runtime (PRC-D-02 to PRC-D-04) and the shared sync boards (NR-11) were built. No code was written in this
pass; closures rest on the code, tests and pages already cited in those pages. Ids of other repos are cited as written
there (nexus-engine `docs/roadmap/PARTIAL-ROW-CLOSURE-2026-12-12.md` = "engine PRC-nn"; P2P-AI-Private `docs/ROADMAP.md`
= "Private PRV-nn").

## REQUIREMENTS_TRACEABILITY.md (rows closed: R-001, R-007, R-011, R-015, R-017, R-018, R-040, R-053, R-063, R-066)

- [ ] PRC-G-01 (BUILD) R-001, R-066: macOS and Linux node and Node Manager packages, following the Windows installer recipe (`P2P-AI-Nodes/Python/packaging/windows/`).
- [ ] PRC-G-02 (BUILD) R-001: a node that finds the assigned model missing pulls it itself (digest-checked), instead of requiring Ollama to hold it already.
- [ ] PRC-G-03 (BUILD) R-066: launch-test or delete the Tkinter prototype `P2P-AI-Nodes/Python/gui/worker_gui.py` (never launched).
- [ ] PRC-G-04 (BUILD) R-007: bridge the sharded stage path (head driver, `p2p_stage_worker`) into the gateway's live chat route; today the live path is Ollama and the head driver is an opt-in side route (`GATEWAY_HEAD_DRIVER`).
- [ ] PRC-G-05 (BUILD) R-011: split one prompt's attached files into chunks (context-pool chunker) across several models of a tier ladder and merge the results; tested with fake nodes.
- [ ] PRC-G-06 (BUILD) R-015: ETA in the `: p2p` SSE status comment, estimated from the measured tokens/s and prompt size ([gateway-metrics](../features/gateway-metrics.md)).
- [ ] PRC-G-07 (PC) R-015: check ETA error against real runs on the owner's PC and record the result.
- [ ] PRC-G-08 (BUILD) R-012 and brainstorm/01 "Jidoka": call a prompt check against the original prompt in the Go gateway's tier synthesis and stop or retry when it fails (the C++ ladder does this since PRC-D-04; the gateway does not).
- [ ] PRC-G-09 (OWNER) R-017: choose CLA or DCO for contributions.
- [ ] PRC-G-10 (BUILD) R-017: after PRC-G-09, add the sign-off check to CI and `CONTRIBUTING.md`.
- [ ] PRC-G-11 (BUILD) R-017: the `buffers` 0.1.1 npm package in `deploy/desktop-commander-image` has no licence found ([dependency-licences](../files/dependency-licences.md)); replace it or record the licence from upstream.
- [ ] PRC-G-12 (BUILD) R-018, R-040: zstd (and lz4) in the Go gateway and Go node, negotiated per peer; carries the open row R-042 (designed in [compression](../features/compression.md)).
- [ ] PRC-G-13 (PC) R-053: two-host run where gateway and node announce different `protocol_min/max` ranges and the negotiated version is recorded (NODE-SPEC 1.1).
- [ ] PRC-G-14 (OWNER) R-053: the original prompt named gRPC; decide to drop it (write an ADR) or build it.
- [ ] PRC-G-15 (BUILD) R-063: `STATUS.md` still lists `p2p-ai-model-network/worker` and `/gateway` as live rows (lines about go vet/test); update to say the folder was removed (frozen copy: `docs/history/p2p-ai-model-network/`).
- [ ] PRC-G-16 (BUILD) R-067: offer a native backend (the C++ ggml stage build, or nexus-engine's runtime) as a node engine, reported in capabilities, next to Ollama.
- [ ] PRC-G-17 (HW) R-067: Metal on a Mac (with PRC-A-20); ROCm and CUDA stage builds stay PRC-D-05.

Left partial: R-012 (PRC-G-08) and R-067 (PRC-G-16, PRC-G-17, PRC-D-05): the gateway check and the native engine are not built.
R-007 also keeps PRC-C-11b and PRC-D-01. R-018 and R-040: the files path now exists (chat `attachments` are passed compressed and
hash-protected, [file-attachments-and-agentic-workspaces](../features/file-attachments-and-agentic-workspaces.md) section 1).

## OWNER-GOALS-2026-12-05.md (goals closed: G-03, G-05, G-06, G-11, G-14, G-16, G-24, G-25, G-27)

Closed because the goal's work in this repository is done and the rest has an id in another roadmap:
G-03 (engine UNX-RUN-09, UNX-RUN-21, UNX-QA-12, PRC-39, PRC-42), G-05 (engine OGEC-8, OGEC-10, OGEC-11, OGEC-12 and the
NXLLM-ROADMAP exit gates), G-06 (engine NFL-2b, NFL-3, NFL-7, NFL-8, PRC-12, PRC-16), G-11 (Private PRV-10a, PRV-11,
PRV-12b, PRV-12c; AUD-P2P-06), G-27 (AUD-P2P-03, AUD-P2P-07, AUD-P2P-09, AUD-P2P-10 in the
[audit](../security/audit-2026-12-05.md); NR-13).

- [ ] PRC-G-18 (PC) G-14: two real gateways plus a federation hub exchanging inventory digests and shared boards (`GATEWAY_FABRIC_INVENTORY_SYNC=on`, `GATEWAY_FABRIC_BOARDS=shared`), recorded.
- [ ] PRC-G-19 (PC) G-16, NEXUS-NODES-RESTRUCTURE row 11: drive a real gateway from the studio in P2P-AI-Private with each `X-P2P-Route` variant and record the answers (joins Private PRV-12c).
- [ ] PRC-G-20 (PC) G-24: Codex Windows sandbox steps C2 and C4 on the owner's PC ([codex-windows-sandbox](../features/codex-windows-sandbox.md)); bundled installers are NR-12.
- [ ] PRC-G-21 (PC) G-25: licence checkbox, gate and licence pools end to end against a real gateway and NEXUS node (LIC-6, LIC-7, LIC-10, LIC-11 are built, [licence-routing](../features/licence-routing.md) section 9).
- [ ] PRC-G-22 (PC) G-01: D1 experiment, two concurrent chats on one loaded model against two loads (brainstorm 01 section 10); runtime side is engine PRC-45 and PRC-47.
- [ ] PRC-G-23 (PC) G-01: D2 experiment from the same queue, recorded in HistoryTest.
- [ ] PRC-G-24 (BUILD) G-02: D6 eta probe in the Auto benchmark; engine PRC-50 (desktop Auto switch) and PRC-40 (pick-equals-best, PC) are the engine side.
- [ ] PRC-G-25 (PC) G-04: D9 evaluation, a small model on a project larger than one context with test, debug and repair afterwards; engine PRC-02 (BUILD) is the 40-module acceptance.
- [ ] PRC-G-26 (BUILD) G-08, NEXUS-NODES-RESTRUCTURE row 13: `scripts/p2p.py dev up` (NX-5), one command that starts the Windows and Linux dev stack with one shared project store.
- [ ] PRC-G-27 (PC) G-08: run PRC-G-26 on Windows 11 Docker Desktop and Linux Docker Engine.
- [ ] PRC-G-28 (BUILD) G-17: editable goal, task and roadmap boards in the desktop (the Task boards panel is read-only); the Develop tab itself is G-20 (engine thread).
- [ ] PRC-G-29 (BUILD) G-26: EV-1 offline replay harness for evolved scheduler weights on a recorded trace; EV-2 to EV-4 follow it.

Left partial: G-01, G-02, G-04, G-08, G-17, G-26: the goal itself is not delivered (experiments, Auto probe, dev command, editable boards, replay harness).

## NEXUS-NODES-RESTRUCTURE.md (row 11 closed, row 12 set to Deferred, row 13 left partial)

- [ ] PRC-G-30 (OWNER) Row 12: decide when the IDE counts as finished and the private fork starts (same decision as G-12 and Private PRV-12 series).

## brainstorm/04 (row left partial)

- [ ] PRC-G-31 (PC) `nexus-native`: run `scripts/p2p-runtime-parity-gate.py` per model on the owner's PC after the 2026-11-21 failures (77 of 156 checks failed) are fixed in nexus-engine; the gateway reads parity from the signed descriptor.
- [ ] PRC-G-32 (BUILD) `nexus-native`: the engine-side fixes for the failed parity checks (tracked in the NXLLM roadmap of nexus-engine; no id in the closure page yet, add one there).
