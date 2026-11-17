# TandemForge as a P2P-AI node (design, phase 0)

<!--
  Purpose: the design for letting TandemForge (a separate desktop coding app by the same maintainer) join P2P-AI
  gateways, the gateway of gateways and the STUN / relay connectivity of ADR-026 as a node, while it runs on the user's
  own operating system instead of in the volunteer Docker setup. Decision record: ADR-028 in ../DECISIONS.md.
  Nothing here is built yet; this page fixes the protocol additions and the rules every later phase must keep.
  Trust boundaries: gateway -> TandemForge node (signed envelopes, unchanged); node -> job runner (local socket);
  job runner -> the user's operating system (the new part: no container in between when the host runner is used).
  Controls specified: deny-by-default execution (NIST CM-7), command allow/deny lists and file-system scopes
  (CWE-22, CWE-59, CWE-78), OS sandbox adapters (NIST AC-6, SC-7, SC-39), an `isolation` field the gateway must check
  before it sends code (NIST AC-4), and an accepted, opt-in risk for public code on list-only hosts (SECURITY-LOG).
-->

**Status:** design, 2026-11-16. Asked by Pheonix on 2026-11-16 ("tandemforge would be able to do all the things our
volunteers do"). Pheonix answered the eight design questions the same day (ADR-028, section 8). Phase 0 (this page, the
NODE-SPEC field and the ADRs in both repositories) is merged; phase 1 (a gateway as a TandemForge model provider) and
phase 2 (TandemForge as an inference-only node) and phase 3 (discovery and gateways behind NAT) are built. Phase 4
(the host runner with its execution policy and the Linux OS sandbox, and the gateway rules of section 2.2) is built,
2026-11-17.
TandemForge side: `docs/p2p-ai-interop.md` and `docs/decisions/ADR-0006-p2p-ai-networks.md` in the TandemForge
repository.

## 1. Overview

TandemForge is a local-first coding agent (Rust + Tauri shell, Python backend). It should be able to attach to a
P2P-AI gateway exactly as a volunteer node does: share its local models, and, if the user allows it, run jobs and
workspace tools. Unlike a volunteer it has no container around it, so the work is in keeping the same promises on a
bare Windows, macOS or Linux machine.

## 2. How it works

```mermaid
flowchart LR
  subgraph PC[User's computer: TandemForge]
    N[Node service<br/>embedded p2pnode] --> M[Local models<br/>Ollama / LM Studio]
    N --> R{Runner socket<br/>re-verifies the signature}
    R --> C[Container runner<br/>p2psandbox, isolation=container]
    R --> H[Host runner + OS sandbox<br/>isolation=host-os]
    R --> L[Host runner, lists only<br/>isolation=policy-only, INSECURE]
    P[Execution policy<br/>allow/deny, scopes, off by default] --> H
    P --> L
  end
  N -- dials out: HTTPS, or p2preach --> G[Member gateway<br/>trust, approval, isolation gate]
  N -- discovery --> D[Directory]
  G -- federation --> HUB[Gateway of gateways]
```

1. **Protocol.** TandemForge embeds the Python node (`P2P-AI-Nodes/Python/p2pnode`, only dependency `cryptography`):
   hello, Ed25519 auth, capabilities, heartbeat, events, command results, envelope checks and node policy as in
   NODE-SPEC sections 3 and 4. A native Rust node inside TandemForge follows later as a sixth implementation, held to
   the same vectors (decision D1).
2. **Identity.** Its own owner-only key file (NODE-SPEC 2.1), separate from TandemForge's Cluster Rooms key (D5).
3. **Inference** (`run_inference`, `embed`, `model_info`, `load_model`, `unload_model`) is the default and only thing
   shared after joining (D2).
4. **Code** (`run_job`, sessions, `workspace_tool`) is an opt-in. The node forwards the signed envelope unchanged to a
   runner, as every node does today. The runner is the stock `p2psandbox` container when Docker or rootless Podman is
   present, with a setting to choose the host runner instead (D7). Without a container the host runner starts each step
   inside an OS sandbox adapter. If no adapter works, the user may turn on a list-only mode (D3).
5. **Connectivity.** Nodes always dial out. Discovery and auto-connect use the existing directories and
   `selectGateway`; NAT traversal uses the `p2preach` agent of ADR-026 shipped next to the app first, then a native
   Python dial side (ADR-026 phase 2b, D8). The direct `https://` URL of a port-forwarded gateway stays the fallback.
6. **Gateway of gateways.** TandemForge attaches to a member gateway, never to a hub; the hub sees it only as capacity in
   that member's record. Rooms are designed so they can later join as federation members (D6, build decided after
   phase 4).

### 2.1 The `isolation` field (NODE-SPEC section 3, `sandbox` record)

A runner adds `isolation` to its `GET /v1/sandbox/info` record:

| Value | Meaning | Who reports it |
|---|---|---|
| `container` | Steps run in a container with no network, read-only root, no capabilities, non-root, cgroup limits | `p2psandbox`; a record without the field means `container`, so every runner today keeps working |
| `host-os` | Steps run on the host inside an OS sandbox whose start-up self-test passed (file scope, no network, resource limits) | TandemForge host runner |
| `policy-only` | Steps run on the host with only the command lists and path checks; no OS sandbox | TandemForge host runner in list-only mode (INSECURE) |

Any other value makes the record invalid and the gateway sends no code to the peer (fail closed). A runner reports
`network: "none"` only when its adapter actually blocks the network; `policy-only` runners report `network: "host"`.

### 2.2 Gateway rules (built 2026-11-17)

| Setting | Default | Effect |
|---|---|---|
| `GATEWAY_ACCEPT_HOST_RUNNERS` | `false` | Without it, `run_job`, sessions and write tools go only to peers whose `isolation` is `container` |
| `GATEWAY_ACCEPT_POLICY_ONLY_RUNNERS` | `false` | Without it, no code goes to a `policy-only` peer. It is needed on top of the first switch because such a peer reports `network: "host"`, which the existing `network: "none"` rule refuses |
| `GATEWAY_PUBLIC_HOST_CODE` | `false` | Without it, code with `origin: public_network` never goes to a `host-os` or `policy-only` peer |

`GET /v1/peers/capabilities` shows each peer's `isolation`. Where the rules are applied (Go gateway):
`parseSandboxCaps` reads the field and refuses an unknown value or a `policy-only` record that does not say
`network: "host"`; when a node sends its capabilities, a record whose isolation is not accepted is dropped, so no code
path (runs, probes, workspace tools, process sessions, test matrix) can pick that peer; `hostCodeAllowed` sits next to
every origin check for code. Tests: `P2P-AI-Gateways/Go/internal/gateway/host_runner_test.go`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A job reads or changes the user's files | Execution off by default; per-job scratch folder; user-configured scopes (read or read-write); an always-on protected list (`~/.ssh`, `~/.gnupg`, cloud credentials, browser profiles, keychains, `.env`, both apps' keys and databases); path checks without links plus OS enforcement (Landlock, AppContainer ACLs, Seatbelt) | CWE-22, CWE-59, CWE-367, NIST AC-3, AC-6 |
| An allowed interpreter runs anything | Allow list by canonical absolute path (no `PATH` lookup), optional SHA-256 pin; deny list wins and ships a floor (shells, privilege tools, network tools, inline-code flags); Landlock execute rules on Linux limit child processes too | CWE-78, CWE-184 |
| A job reaches the network or the LAN | Empty network namespace, no AppContainer network capability, Seatbelt `deny network*`; gateways send code only per section 2.2 | CWE-918, NIST SC-7 |
| A forged or replayed command | Envelopes verified by the node and again by the runner; nonce cache; closed command set | CWE-345, CWE-294 |
| A gateway over-trusts a host peer | `isolation` field, two switches off by default, shown in approvals | NIST AC-4 |
| A job exhausts the computer | cgroup v2 or rlimits, Windows Job Objects, one job at a time, node limits | CWE-400, CWE-770 |
| Network identity linked to a friend's room | Separate key files per role | CWE-732, NIST SP 800-57 |
| **Accepted risk:** public code on a `policy-only` host | Pheonix's decision of 2026-11-16 (D4 with D3). Safeguards: both switches off by default, a separate confirmation in TandemForge that names the risk, a red INSECURE banner while it is on, `policy-only` shown to gateways, every job audit-logged (argv, exit code, time), deny floor and protected list still applied | SECURITY-LOG 2026-11-16 |

Following these controls does not by itself make TandemForge or P2P-AI compliant with any framework; that needs an
assessment.

## 4. How to use it

Phases 1 to 3 are usable; setup steps are in TandemForge's `docs/p2p-ai-interop.md`. Phases:

| Phase | Repository | What |
|---|---|---|
| 0 | both | This page, NODE-SPEC `isolation`, ADR-028, TandemForge ADR-0006 |
| 1 | TandemForge | **Built 2026-11-16.** A P2P-AI gateway as a model provider (OpenAI-compatible API), under TandemForge's egress consent (`TANDEMFORGE_P2PAI_EGRESS=allow`); TandemForge `docs/p2p-ai-interop.md` |
| 2 | TandemForge | **Built 2026-11-16.** Inference-only node: `p2pnode` copied unchanged into `tandemforge/_vendor/p2pnode` (hash-checked against `UPSTREAM.json`), own key `node-identity.key`, `p2p-join/1` import, approval by peer id, no runner socket; TandemForge `docs/p2p-ai-interop.md` |
| 3 | TandemForge | **Built 2026-11-16.** Relay join files through `p2preach dial` and the Python node's new `gateway_dial` (TLS end to end); discovery `suggest` and `auto` (open gateways without a relay only); the standalone desktop build ships `p2preach` from a pinned commit. Native Python dial side: built into the Python node on 2026-11-17: the relay path (`reach.relays`) and the direct QUIC path (`reach.punch`, needs aioquic), [python-node-reach.md](python-node-reach.md); TandemForge no longer needs to ship `p2preach` once it syncs `p2pnode` |
| 4 | both | **Built 2026-11-17 (Linux).** TandemForge `tandemforge.hostrun`: execution policy (allow list by canonical path with optional SHA-256 pins, deny list and deny floor, inline-code flags, folder scopes, protected list), a per-step trampoline with user, network, IPC and PID namespaces, Landlock (reads, writes, execute per file, TCP, signal and abstract-socket scoping), seccomp and rlimits, a start-up self-test, the `p2psandbox` socket API with its own envelope check, an audit log; a `p2psandbox` container is used when one answers. Gateway: section 2.2. **Windows and macOS adapters written 2026-11-17** (Windows: AppContainer, Job Object, no child processes; macOS: deny-by-default Seatbelt profile; each with a self-test). **Windows checked on Windows 11 the same day**: self-test 11 of 11 after two start fixes; macOS not yet run on a Mac |
| 5 | TandemForge | Workspace tools and sessions under the runner. **5a process sessions built 2026-11-17** (TandemForge runner `sessions_v1`, Python node forwarding); **5b project copies built 2026-11-17** (opt-in with a size cap: TandemForge runner `workspace_v1`, Python node `sync_v1`/`prune_v1`); the node's workspace tools (`tools_v1`) **ported 2026-11-17** (fs-workspace under Node.js 22.13+, on only when Node.js is found) |
| 6 | both | Rooms as federation members, native Rust node (D1, D6) |

## 5. Dependencies

None added in phase 0. Later candidates (each pinned and checked with `pip-audit`, `cargo audit` or `osv-scanner` in the
PR that adds it): bubblewrap or direct namespace calls, Landlock bindings, the `windows` crate for AppContainer and Job
Objects, `aioquic` for the native Python dial side.

## 6. Limitations and known risks

* A host sandbox is weaker than a container. On Windows and macOS, execute control for child processes is coarser than
  Landlock.
* Some Linux distributions restrict unprivileged user namespaces; the adapter then falls back to Landlock and seccomp.
* `sandbox-exec` on macOS is deprecated but still shipped.
* `policy-only` hosts can be escaped by any allowed interpreter; that is the accepted risk above.
* The TypeScript gateway has no `run_job` support; TandemForge peers get inference only there.
* Gateways send chat jobs with origin `public` (or `public_network`), never `owner` or `trusted`, so a node in mode
  `PRIVATE` or `TRUSTED` gets no chat work (`peerServesOrigin` in the Go gateway). TandemForge therefore offers only
  `PUBLIC` and `ADMIN_ONLY`; found while building phase 2.
* Gateways behind NAT are joined only from a join file: a discovery advert carries no certificate pin, and a public CA
  cannot issue a certificate for a `.invalid` relay name.
* The host runner's OS sandbox is tested on Linux (x86_64 and aarch64) and its Windows adapter on Windows 11 (self-test
  and unit tests; a full job through a gateway has not run on Windows yet). The macOS adapter is written but has not
  run on a Mac; its self-test fails closed, so until it passes there only `policy-only` is offered. On Linux without Landlock, only `policy-only` (INSECURE) can be chosen. On macOS the memory limit is best
  effort (no `RLIMIT_AS`). On Windows a job cannot start other programs
  at all, and only `.exe` commands can be allowed.
* Jobs on a host runner cannot read `/proc` and see only the system folders, their own folder and the user's scopes;
  an allowed interpreter that lives in the user's home (a virtual environment) needs a read scope for it.
* Without user namespaces (some distributions block them for unprivileged users), the host runner uses Landlock and
  seccomp alone: `socket` is refused for every family, processes left behind are killed through a subreaper, and the
  self-test needs Landlock ABI 6 so a job cannot signal the user's other processes.
* Project copies (phase 5b) are off until the TandemForge user turns them on, and kept only while code execution is
  on; the Go gateway's `shell-session` tools open sessions only on the node holding the project's copy, so sessions
  reach a TandemForge peer only with copies on. Since 2026-11-17 the Python node brings a copy's changes back
  (`delta_v1`), and runs the gateway's workspace tools (`tools_v1`) with the same pinned fs-workspace toolkit as the
  Go node, under Node.js 22.13+. Without Node.js the tools stay off and missions that need them go to Go nodes.
* The design's earlier note (nat-traversal-design.md section 9) that `p2preach dial` is a CONNECT proxy is not right:
  it is a plain forwarder, so the Python node got `gateway_dial` instead (NODE-SPEC section 10).

## 7. Troubleshooting

See the troubleshooting tables in TandemForge's `docs/p2p-ai-interop.md` (phase 1 and phase 2 sections).

## 8. Decisions

Answered by Pheonix on 2026-11-16 in the project thread "Plan TandemForge interop with P2P-AI networks":

| # | Question | Answer |
|---|---|---|
| D1 | How TandemForge speaks the node protocol | Both: embed `p2pnode` now, native Rust node later |
| D2 | What is shared by default after joining | Inference only |
| D3 | No OS sandbox available | List-only mode allowed, with an INSECURE warning (`policy-only`) |
| D4 | Public-network code on a TandemForge host | Allowed when the user and the gateway both opt in; also on `policy-only` hosts (card answer) |
| D5 | One identity or two | Two separate keys |
| D6 | Two-way scope | Design rooms as federation members now; decide the build after phase 4 |
| D7 | Container engine present | Use the container by default; the user can choose the host runner |
| D8 | Connectivity | Ship `p2preach` first, then a native Python dial side |

## 9. Test evidence

* Phase 1 (TandemForge commit `f5b9b8e`): TandemForge's Python suite, 493 passed and 1 skipped, including 22 new provider
  tests ([run](../../HistoryTest/runs/2026-11-16_225523Z_tandemforge_f5b9b8e/RUN.md)); end to end against a real Go
  gateway with the mock Ollama, 7 of 7 checks ([run](../../HistoryTest/runs/2026-11-16_225631Z_tandemforge_f5b9b8e/RUN.md)).
* Phase 2 (TandemForge commit `db3d82b`): TandemForge's Python suite, 535 passed and 1 skipped, including 42 new node
  tests ([run](../../HistoryTest/runs/2026-11-16_231002Z_tandemforge_db3d82b/RUN.md)); end to end against a real Go
  gateway with TLS from a private CA, a pin and node approval on, 12 of 12 checks: attached, no work before approval,
  approved by peer id, chat answered by the TandemForge node ([run](../../HistoryTest/runs/2026-11-16_231117Z_tandemforge_db3d82b/RUN.md)).
* Phase 3 (TandemForge commit `d188007`, P2P-AI `9ff43ce`): P2P-AI's Python node suite with `gateway_dial`, 869 passed and
  7 skipped ([run](../../HistoryTest/runs/2026-11-16_234940Z_node-python_d26ae89/RUN.md)); TandemForge's suite, 554 passed
  and 1 skipped ([run](../../HistoryTest/runs/2026-11-16_235457Z_tandemforge_d188007/RUN.md)); end to end as an ordinary
  user through a real `p2preach relay` and `serve` to a Go gateway with TLS, a pin and approval on, 13 of 13 checks,
  including a wrong pin that never registers ([run](../../HistoryTest/runs/2026-11-16_235607Z_tandemforge_d188007/RUN.md)).

* Node page and private `/dev/shm` (TandemForge commit `2341627`): suite 719 passed, 5 skipped ([run](../../HistoryTest/runs/2026-11-17_020145Z_tandemforge_2341627/RUN.md)); hostrun tests as an ordinary user 168 passed, 1 skipped ([run](../../HistoryTest/runs/2026-11-17_020309Z_tandemforge_2341627/RUN.md)); node page UI flow 10 of 10 ([run](../../HistoryTest/runs/2026-11-17_020432Z_tandemforge_2341627/RUN.md)); Bandit and Semgrep with triage notes.
* Process sessions (TandemForge commit `06bc376`, P2P-AI `e2874b5`): end to end, mock gateway, embedded node and runner in host-os as an ordinary user, 16 of 16 ([run](../../HistoryTest/runs/2026-11-17_033807Z_tandemforge_58d14a6/RUN.md)); suite 797 passed, 6 skipped ([run](../../HistoryTest/runs/2026-11-17_033932Z_tandemforge_06bc376/RUN.md)); as an ordinary user 247 passed, 1 skipped ([run](../../HistoryTest/runs/2026-11-17_034053Z_tandemforge_06bc376/RUN.md)); Python node suite 873 passed, 7 skipped ([run](../../HistoryTest/runs/2026-11-17_033218Z_node-python_7f7e526/RUN.md)).
* Phase 5b (TandemForge commit `686cee9`, P2P-AI `d16876d`): suite 838 passed, 6 skipped ([run](../../HistoryTest/runs/2026-11-17_044136Z_tandemforge_686cee9/RUN.md)); end to end as an ordinary user, the mock gateway, the embedded node and the host runner in `host-os`, a copy made, a job and a session on its snapshot, a digest mismatch, the total cap, drop and a missing copy, 17 of 17 checks ([run](../../HistoryTest/runs/2026-11-17_044132Z_tandemforge_686cee9/RUN.md)); Bandit and Semgrep with triage notes ([run](../../HistoryTest/runs/2026-11-17_044308Z_tandemforge_686cee9/RUN.md), [run](../../HistoryTest/runs/2026-11-17_044309Z_tandemforge_686cee9/RUN.md)); desktop type check ([run](../../HistoryTest/runs/2026-11-17_044313Z_tandemforge_686cee9/RUN.md)). The Python node's part: [run](../../HistoryTest/runs/2026-11-17_042949Z_node-python_9465a2d/RUN.md).
* macOS adapter (TandemForge commit `1378d00`): suite 788 passed, 5 skipped ([run](../../HistoryTest/runs/2026-11-17_031855Z_tandemforge_1378d00/RUN.md)); hostrun tests including 22 macOS-profile tests as an ordinary user, 237 passed, 1 skipped ([run](../../HistoryTest/runs/2026-11-17_032001Z_tandemforge_1378d00/RUN.md)); Bandit and Semgrep with triage notes. Linux only; no Mac run yet.
* Windows adapter (TandemForge commit `f940b5a`): suite 766 passed, 5 skipped ([run](../../HistoryTest/runs/2026-11-17_030911Z_tandemforge_f940b5a/RUN.md)); hostrun tests including 47 Windows-helper tests as an ordinary user, 215 passed, 1 skipped ([run](../../HistoryTest/runs/2026-11-17_031025Z_tandemforge_f940b5a/RUN.md)); Bandit and Semgrep with triage notes. On Windows 11 (TandemForge `cc3073a`, then `c8e6cf2`): the first run failed, the probe could not start ([run](../../HistoryTest/runs/2026-11-17_035729Z_tandemforge-windows_cc3073a/RUN.md)); after the fixes the self-test passed 11 of 11 and the Windows and policy tests passed, 182 passed, 5 skipped ([run](../../HistoryTest/runs/2026-11-17_041235Z_tandemforge-windows_c8e6cf2/RUN.md)).
* Phase 4 (TandemForge commit `908285c`, P2P-AI `078432e`): the Go gateway suite, every package ok, with the new host
  runner tests ([run](../../HistoryTest/runs/2026-11-17_005428Z_gateway_078432e/RUN.md)); TandemForge's suite as root,
  719 passed and 5 skipped ([run](../../HistoryTest/runs/2026-11-17_005613Z_tandemforge_908285c/RUN.md)); the host runner
  tests as an ordinary user, 168 passed and 1 skipped, including the OS sandbox escape tests with and without namespaces
  ([run](../../HistoryTest/runs/2026-11-17_005733Z_tandemforge_908285c/RUN.md)); end to end as an ordinary user, a real
  gateway refusing a `host-os` peer without `GATEWAY_ACCEPT_HOST_RUNNERS` and running a job on it with the switch, 21 of
  21 checks ([run](../../HistoryTest/runs/2026-11-17_005803Z_tandemforge_908285c/RUN.md)).

Client side C2 (TandemForge keeps several gateway connections; TandemForge commit `1df3340`, PR #153): suite 873
passed and 6 skipped ([run](../../HistoryTest/runs/2026-11-17_054042Z_tandemforge_1df3340/RUN.md)); Bandit, nothing at medium or higher
([run](../../HistoryTest/runs/2026-11-17_054204Z_tandemforge_1df3340/RUN.md)); Semgrep, one triaged false positive in an unchanged line
([run](../../HistoryTest/runs/2026-11-17_054204Z_tandemforge_1df3340-2/RUN.md)); type check, i18n and lint ([run](../../HistoryTest/runs/2026-11-17_054208Z_tandemforge_1df3340/RUN.md));
browser check of the Gateways page ([run](../../HistoryTest/runs/2026-11-17_054254Z_tandemforge_1df3340/RUN.md)). See also
[discovery-client-access.md](discovery-client-access.md).

Client side C3 (routing work to gateway connections; TandemForge commit `3f41b98`, PR #154): [suite, 885 passed, 6 skipped](../../HistoryTest/runs/2026-11-17_055556Z_tandemforge_3f41b98/RUN.md), [Bandit, one triaged finding in an unchanged line](../../HistoryTest/runs/2026-11-17_055719Z_tandemforge_3f41b98/RUN.md), [Semgrep, 0 findings](../../HistoryTest/runs/2026-11-17_055720Z_tandemforge_3f41b98/RUN.md), [type check, i18n, lint](../../HistoryTest/runs/2026-11-17_055726Z_tandemforge_3f41b98/RUN.md).

Client side C3 follow-up (saved usage counters; TandemForge commit `a8ff0d3`, PR #155): [suite at 8415fcf, fail, analysed](../../HistoryTest/runs/2026-11-17_060858Z_tandemforge_8415fcf/RUN.md), [suite at a8ff0d3, 889 passed, 6 skipped](../../HistoryTest/runs/2026-11-17_061113Z_tandemforge_a8ff0d3/RUN.md), [Bandit, no issues](../../HistoryTest/runs/2026-11-17_061235Z_tandemforge_a8ff0d3/RUN.md), [Semgrep, 0 findings](../../HistoryTest/runs/2026-11-17_061235Z_tandemforge_a8ff0d3-2/RUN.md), [type check, i18n, lint](../../HistoryTest/runs/2026-11-17_061024Z_tandemforge_8415fcf/RUN.md).

Client side C4a (missions on a gateway, backend; TandemForge commit `7367a1f`, PR #157): [suite, 899 passed, 6 skipped](../../HistoryTest/runs/2026-11-17_063308Z_tandemforge_7367a1f/RUN.md), [Bandit, no issues](../../HistoryTest/runs/2026-11-17_063434Z_tandemforge_7367a1f/RUN.md), [Semgrep, 0 findings](../../HistoryTest/runs/2026-11-17_063434Z_tandemforge_7367a1f-2/RUN.md).

Client side C4b (mission view; TandemForge commit `9cea02c`, PR #158): [suite at 4b2fab9, fail, analysed](../../HistoryTest/runs/2026-11-17_064115Z_tandemforge_4b2fab9/RUN.md), [suite at 9cea02c, 904 passed, 6 skipped](../../HistoryTest/runs/2026-11-17_064320Z_tandemforge_9cea02c/RUN.md), [Bandit, one triaged finding in an unchanged line](../../HistoryTest/runs/2026-11-17_064238Z_tandemforge_4b2fab9/RUN.md), [Semgrep, 0 findings](../../HistoryTest/runs/2026-11-17_064238Z_tandemforge_4b2fab9-2/RUN.md), [type check, i18n, lint](../../HistoryTest/runs/2026-11-17_064242Z_tandemforge_4b2fab9/RUN.md).

Client side C4c (real gateway, Go node and sandbox runner; TandemForge commit `86330e2`): [real stack, 14 passed, 0 failed](../../HistoryTest/runs/2026-11-17_065559Z_tandemforge_86330e2/RUN.md) ([command](../commands/tandemforge-gateway-mission-e2e.md)), [suite, 906 passed, 6 skipped](../../HistoryTest/runs/2026-11-17_065625Z_tandemforge_86330e2/RUN.md), [Bandit, no issues](../../HistoryTest/runs/2026-11-17_065827Z_tandemforge_86330e2/RUN.md), [Semgrep, 0 findings](../../HistoryTest/runs/2026-11-17_065828Z_tandemforge_86330e2/RUN.md), [Bandit on the script, one triaged false positive](../../HistoryTest/runs/2026-11-17_065831Z_tandemforge_cb5d6b7/RUN.md).

Client side C4 follow-up (Stop button and a browser click-through; TandemForge commits `73a7764`, `2a94c32`): [browser + real stack at 73a7764, fail: a Stop before the gateway run existed was not recorded, fixed in 2a94c32](../../HistoryTest/runs/2026-11-17_082158Z_tandemforge_73a7764/RUN.md), [browser + real stack at 2a94c32, 36 passed, 0 failed, with screenshots](../../HistoryTest/runs/2026-11-17_082444Z_tandemforge_2a94c32/RUN.md), [again after the key moved out of argv, 36 passed](../../HistoryTest/runs/2026-11-17_082847Z_tandemforge_2a94c32/RUN.md), [suite, 911 passed, 6 skipped](../../HistoryTest/runs/2026-11-17_082521Z_tandemforge_2a94c32/RUN.md), [Bandit and Semgrep, triaged; Semgrep found the key in argv](../../HistoryTest/runs/2026-11-17_082735Z_tandemforge_2a94c32/RUN.md), [Semgrep after the fix, one accepted false positive](../../HistoryTest/runs/2026-11-17_082913Z_tandemforge_2a94c32/RUN.md), [type check, i18n, build](../../HistoryTest/runs/2026-11-17_082927Z_tandemforge_2a94c32/RUN.md).

Python node `delta_v1` and the workspace result-shape fix (P2P-AI commit `24eb9fd`): [real Go gateway, 14 passed](../../HistoryTest/runs/2026-11-17_084353Z_node-python_24eb9fd/RUN.md) ([command](../commands/python-node-delta-e2e.md)), [Python node suite, 923 passed, 9 skipped](../../HistoryTest/runs/2026-11-17_084400Z_node-python_24eb9fd/RUN.md), [Bandit and Semgrep, triaged](../../HistoryTest/runs/2026-11-17_084638Z_node-python_24eb9fd/RUN.md). TandemForge synced its embedded node to `7d7ef72` (TandemForge commit `5234ad3`): [suite, 911 passed, 6 skipped, vendored-node hash check passed](../../HistoryTest/runs/2026-11-17_085129Z_tandemforge_5234ad3/RUN.md).

Phase 0 was design only. Link check of this page, NODE-SPEC, DECISIONS.md, CHANGELOG, SECURITY-LOG and the index, 2026-11-16,
1683 links, 0 broken: [run](../../HistoryTest/runs/2026-11-16_161518Z_docs_6b21756/RUN.md).
