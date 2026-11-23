# What else the P2P-AI network could do (brainstorm)

Status: **brainstorm 2026-11-23**, nothing decided or built. Written with the universal sandbox plan
([universal-sandbox-and-flows-design.md](universal-sandbox-and-flows-design.md), ADR-035) and the Nexus Engine plan
([nexus-engine-integration-design.md](nexus-engine-integration-design.md), ADR-033). Each idea names what already
exists, what is missing, a rough size (S, M, L, XL) and its main security question. The maintainer picks what moves
into a design.

## 1. What the network can already do

Volunteer Go nodes behind a Go gateway (relays and hole punching, no port forwarding), host Ollama first, split
models across GPUs and machines, projects with versioned workspaces and node copies, gateway-run agent runs with
approvals, sandboxed Linux and Windows toolkits (filesystem, shell sessions, web fetch and browse, headless
browser), a remote MCP endpoint, the context pool, universal accounts, federation hubs and a master gateway, request
tracing, credits and reputation, the desktop app, the IDE and TandemForge.

## 2. Ideas that build on the universal sandbox and flows (no Nexus needed)

| # | Idea | Builds on | Missing | Size | Security question |
|---|---|---|---|---|---|
| A1 | **Community CI**: a flow runs a project's tests on volunteers' Linux, Windows and macOS copies and reports per OS | flows, test matrix ([test-matrix.md](test-matrix.md)), credits | result signing, a PR status bridge the owner runs | M | results from untrusted volunteers: require two agreeing volunteers or a trusted one for "pass" |
| A2 | **Reproducible build check**: two independent volunteers build the same draft; matching digests become a signed attestation | A1, cosign keys | attestation format (in-toto/SLSA provenance) | M | collusion between volunteers; pick builders at random from different owners |
| A3 | **Cross-platform bug repro**: attach an issue, a `matrix-test` flow tries to reproduce it on each OS and reports where it fails | flows, browser | issue import | S | issue text is prompt-injection input |
| A4 | **Browser test grid**: Playwright suites on Linux and Windows copies with screenshots per OS | headless browser, flows | Windows browser image | M | browsing stays behind the egress allow-list |
| A5 | **Fuzzing farm**: idle volunteers run fuzz targets; corpora sync through the project; crashes come back minimized | sandbox runner, [fuzz-testing.md](fuzz-testing.md) | long-job scheduling, corpus merge | L | crash inputs may be dangerous files: store as untrusted artifacts |
| A6 | **Security sweep**: scheduled SAST, dependency and secret scans in universal on every promote | `security` toolkit | schedule triggers | S | scanner databases must be pinned and offline |
| A7 | **Dependency update bot**: a flow bumps lock files, runs tests on each OS, opens a draft for the owner | `pkg-cache`, flows | changelog reading | M | supply chain: hash-pinned installs only, owner approves promote |
| A8 | **Remote dev environments**: the IDE attaches to a project's universal copy like a cloud dev box, with port previews through the gateway | universal, IDE | authenticated preview tunnel | L | preview tunnel must never reach the volunteer's LAN (SSRF) |
| A9 | **Throw-away service containers** for tests (Postgres, Redis, a mock S3) on the run's own internal network | compose profiles | `services` key in flows | M | images by digest from an allow-list |
| A10 | **More targets**: Linux arm64 via qemu-user, WebAssembly/WASI, Android emulator (needs KVM) | sandbox images | images, KVM checks | M-L | emulators widen the kernel surface: keep them opt-in |
| A11 | **Scheduled and event flows**: nightly flows, or a webhook from the owner's forge starts a flow | flows | trigger records with signatures | M | webhook secrets stay on the gateway |
| A12 | **Run reports**: every run's event log, diffs per OS and test results as one shareable page | agent run events, artifacts | report export | S | redact secrets and paths before sharing |
| A13 | **Flow templates in the federation hub**: people publish and fork flows for common stacks | hub, flows | signing and review | M | a template may only narrow policy, like any flow file |
| A14 | **Multi-agent teams**: planner, coder, tester and reviewer roles on different models, each a flow stage | flows, model per stage | stage hand-off messages | M | each role gets only its stage's tools |

## 3. Ideas for the network as a whole (no Nexus needed)

| # | Idea | Builds on | Missing | Size | Security question |
|---|---|---|---|---|---|
| B1 | **Batch API**: map a prompt over thousands of documents across idle nodes, with priority and credits | scheduler, credits | batch records, result store | M | per-key quotas, output size caps |
| B2 | **Distributed embeddings and indexing** for the context pool and retrieval | [embedding-retrieval.md](embedding-retrieval.md), context pool | sharded index build jobs | M | embeddings can leak content: same trust rules as files |
| B3 | **Speculative decoding across machines**: a small draft model on one node, the big model on another | split sessions | draft/verify protocol | L | latency budget; both nodes must be trusted for the content |
| B4 | **Federated LoRA fine-tuning** on volunteers with the owner's data staying with trusted nodes | [network-self-training.md](network-self-training.md) | adapter merge, evaluation gate | XL | poisoning: evaluation gate and trusted nodes only |
| B5 | **Media models**: speech to text, text to speech, OCR, image generation on GPU volunteers | node backends | backend kinds and routes | M per kind | content rules for generated media; size caps |
| B6 | **Classroom / office mode**: a LAN-only cluster with one gateway, no internet, preset flows | volunteer setup, roles | a "LAN only" preset in the app | S | the gateway must not be reachable from outside |
| B7 | **Phone approvals**: approve writes and promotes from a phone (PWA on the website) | approvals, accounts | push notifications, signed approval links | M | approval links must be short-lived and bound to the account (phishing) |
| B8 | **Confidential nodes**: nodes in TEEs (AMD SEV-SNP, Intel TDX) for sensitive projects, with remote attestation | trust levels | attestation checks | XL | attestation verification and revocation |
| B9 | **Energy and cost-aware scheduling**: prefer nodes with spare, cheap or green power | scheduler, metrics | power hints from nodes | M | self-reported values can lie: weight by reputation |
| B10 | **Model cache sharing on a LAN**: nodes on one network share pulled model files by digest | host Ollama, `ollama-guard` | LAN peer cache | M | digests checked; no LAN reach from containers |
| B11 | **Offline docs and help model**: a small model with the project's own docs answers setup questions in the app | offline docs | bundling | S | answers are advice; actions still need clicks |

## 4. Ideas with Nexus Engine

| # | Idea | Builds on | Missing | Size | Security question |
|---|---|---|---|---|---|
| C1 | **Stage-grouped ToolCards**: Nexus compiles only the current stage's OS tools into compact cards, so four copy kinds do not cost four times the tokens | ADR-033 C2, flows | stage hint in the P2P-AI profile | S | tool names stay checked by the gateway |
| C2 | **Airlock for build and test logs**: long compiler output is summarized with exact error lines kept | Nexus Airlock | log-aware airlock rules | S | summaries must keep the original available for audit |
| C3 | **Task contracts and outcome checks** (Nexus "intent to outcome"): the flow's required targets become a contract, and Nexus checks the model's "done" claim against real test results | Nexus evidence mode, flows | contract format shared by both | M | the gateway's test results stay the authority, never the model's claim |
| C4 | **Per-project failure memory**: remember OS-specific failures ("PowerShell 5.1 has no `&&`") and add them to later runs | Nexus anti-degradation docs | owner-held memory store | M | memory is project data: same roles and deletion rules |
| C5 | **Ternary (1.58-bit) models on CPU volunteers** so machines without GPUs can serve small helper models (log triage, routing) | Nexus runtime | parity gate (ADR-033 N8) | L | experimental label until the gate passes |
| C6 | **Router model**: a small Nexus model picks the preset, the targets and the model per stage from the task text | C5, flows | evaluation set | M | its choice is a suggestion inside the owner's policy |
| C7 | **Code graph from universal's language servers** fed to Nexus relational reasoning (calls, types, owners of files) | `code` toolkit, [code-nav.md](code-nav.md) | graph export format | M | graph is project data |
| C8 | **Nexus swarm on P2P-AI split sessions** (ADR-033 N9) | split sessions | mapping | XL | signed plans as today |
| C9 | **Nexus Studio as a flow viewer**: show a P2P-AI run's stages, copies and drafts in Nexus Desktop | flow routes | read-only client | S | read-only token, project viewer role |
| C10 | **Distill flow traces into small models** (opt-in, owner's own runs only) to make cheap specialist coders | B4, run events | consent and data filters | XL | consent, licence of the code, secret scrubbing |

## 5. Suggested order

Quick wins after the universal sandbox lands: A3, A6, A12, C1, C2. Biggest value for users: A1 with A2 (community CI
with attestations), A8 (remote dev environments), A14 (agent teams). Long bets: B4, B8, C5, C10.

## 6. Security notes

Every idea keeps the existing rules: model output and tool output are untrusted, the gateway runs tool loops,
volunteer containers never reach the LAN, flows and templates can only narrow policy, and results from volunteers
are only trusted as far as their trust level and reputation allow. None of this is built; each idea needs its own
design with a threat model before any code.
