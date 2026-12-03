# 04 · NEXUS integration: two kinds of volunteer, engine-aware load balancing, format conversion, dev environment

<!--
  Purpose: let volunteers offer NEXUS (ternary + Mamba hybrid middleware, infinite context, low-token MCP/vision)
  models distinctly from plain Ollama ("bruteforce") models; route heavy work to NEXUS and light work to Ollama,
  including on a volunteer that runs both; convert models to the NEXUS format as network jobs; port existing
  functionality into the multi-OS Docker dev environment with one project store. Extends ADR-033, ADR-038, ADR-039.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): node capability adverts (signed by the node, self-reported), node <-> local
  NEXUS (bearer token from a file, loopback, profile p2p-ai), conversion job outputs (digest-checked), the dev
  environment's shared volume (owner-only).
  Status: brainstorm 2026-12-03, proposed ADR-041. Labels per row.
-->

## 1. Engine classes (names used in this notebook)

| Class | What it is | Memory | Parity with Ollama | State |
|---|---|---|---|---|
| **ollama** ("bruteforce") | Plain Ollama / llama.cpp, dense quantized weights | One copy per model | Is the reference | existing |
| **nexus-proxy** | NEXUS Track 1 on `:11435` in front of the **same** Ollama: ToolCards, Airlock, packer, MPI restart mode | **No extra weights** (the same Ollama holds them) | Same tokens as Ollama | existing (ADR-038 E1/E2 built) |
| **nexus-native** | NEXUS runtime on `:11436`: its own forward pass, ternary kernels, Mamba/Jamba hybrids, Gated DeltaNet, cube slices, native MPI | Own copy in VRAM; CPU RAM shared with Ollama through mmap of the same GGUF blob ([01](01-runtime-math-and-throughput.md) RT-3) | **Not yet**: 77 of 156 real-model checks failed on 2026-11-21; no model has passed the gate | prototype |
| **nexus-swarm** | Many small slices over peers (E10) | Slices only | Per model | planned |

"NEXUS models" in the request means two different things. The routing has to keep them apart:

1. **The same model, served through NEXUS** (proxy, or native once parity passes). Its answers are equivalent, so
   the model can be routed as the same name.
2. **A different model that only NEXUS can run**: a natively trained ternary model, a distilled Mamba hybrid, or a
   `.nxm` composite. It must be advertised as its own model with its own quality numbers. It must never be routed
   as if it were the original ([01](01-runtime-math-and-throughput.md) RT-3 item 5).

## 2. NX-1 Advertising: distinct, honest, machine-readable

**Existing.** The node sends `model_engine` and `nexus_version` in its capabilities (E1). The gateway keeps
`Node.ModelEngine` (`core.go`). Tool runs prefer `nexus-proxy` nodes within a tier (`preferNexusInCluster`,
`agent_runs_exec.go`), and clients can ask for an engine with `p2p.model_engine`.

**Proposed** (backward compatible; old gateways ignore the new field):

```json
"engines": [
  {"kind": "ollama",       "models": ["qwen2.5:7b@sha256:…"], "slots": 4},
  {"kind": "nexus-proxy",  "front_of": "ollama", "features": ["toolcards", "airlock", "inject-restart"]},
  {"kind": "nexus-native", "models": ["nexus/qwen2.5-7b-ternary@sha256:…"], "slots": 8,
   "features": ["inject-native", "mpx", "sweep", "infinite-context"], "parity": {"qwen2.5:7b": "pending"}}
]
```

* **Model naming.**
  * Case 1 models keep their name, for example `qwen2.5:7b`.
  * Case 2 models use the `nexus/` namespace plus a UMD id ([02](02-auto-benchmark-and-recommendation.md)
    section 6), for example `nexus/qwen2.5-7b-ternary`.
  * The `/v1/models` list shows both, with an `engine` field, so clients choose knowingly.
* **Parity is per model and per engine.** The gateway reads it from the signed descriptor, not from the node's
  advert, so a node cannot claim parity it never had. ADR-038 already says `backend: auto` uses native only for
  models that passed the gate.
* **The Explain view** (admin) shows the engine per candidate. `Explain` already returns a map per node, so this is
  one more field.

## 3. NX-2 Heavy to NEXUS, light to Ollama: the request classifier

Each request gets a **heaviness score** from features the gateway already sees:

```
h = 0.35 · log2(1 + prompt_tokens / 2048)        long prompts and documents
  + 0.25 · min(1, tools / 8)                      tool-bearing runs (ToolCards saves 47-52 % measured)
  + 0.20 · [agent run or mission]                 many steps: prefix reuse and native MPI pay off
  + 0.10 · [needs steering: inject or MPX]        only NEXUS does native injection
  + 0.10 · [context > the model's native window]  sweep or hybrid (infinite context) needed
```

* **Routing rule.** If `h ≥ 0.45`, prefer `nexus-*` lanes. If `h ≤ 0.30`, prefer `ollama` lanes. In between, keep
  the current lane of the run (prefix affinity), or use the plain score.
* **The band between 0.30 and 0.45 is hysteresis.** It stops a run from bouncing between engines from step to step
  ([01](01-runtime-math-and-throughput.md) RT-5).
* **The weights are a starting point.** EV-1 (Brainstormed.md section 10) tunes them on recorded traces.
* **Mechanics.**
  * Add an **engine-affinity** term to `scoreLocked`:

    ```
    engine = wEngine × (lane matches the class ? 1 : 0)        wEngine = 15
    ```

  * It is added like `reputation`, after trust filtering, so it can only reorder nodes that are already eligible.
    This is the same rule `preferNexusInCluster` follows (NIST AC-4).
  * Today's tool-run preference becomes the special case `tools > 0`.
* **Why not always NEXUS.**
  * Native NEXUS has not passed parity.
  * The proxy adds a hop: small, but not zero.
  * For a one-line chat answer, the ToolCards and Airlock savings are zero.

## 4. NX-3 One volunteer, both engines, one memory budget

A volunteer with a 24 GB card can run Ollama and NEXUS together. The scheduler must never assume two full budgets.

* **Today.** `Node.Devices[]` and the resident list are per node. `fitLocked` checks one device per model, and
  `SetLoaded` reads the node's loaded list.
* **Proposed.** Each node keeps **one ledger per device**, and each resident model carries `engine`.
  * A nexus-proxy request is accounted to the Ollama resident it fronts, so it adds no memory.
  * A nexus-native resident adds its own VRAM.
* **Slot split.** When both engines host models on one device, the node chooses slots to maximise the expected
  served value:

  ```
  maximise  v_nexus · s_nexus · T_nexus(s_nexus) + v_ollama · s_ollama · T_ollama(s_ollama)
  s.t.      kv_nexus · s_nexus + kv_ollama · s_ollama ≤ free_memory,  s ≤ ADR-039 class caps
  ```

  * `v` is the demand share of each class, which the gateway reports in the heartbeat answer.
  * Two integer variables bounded by 40 can be solved by enumeration in microseconds.
  * Hybrid (Mamba) models have far smaller `kv`: 16 KiB against 128 KiB per token in the calculations.md example.
    So the optimiser naturally gives NEXUS more slots for long-context work.
* **The ADR-039 caps** (big Nexus 10 / Ollama 5, and so on) stay the upper bounds. The optimiser chooses below them.

## 5. NX-4 Converting models to the NEXUS format as a network job

The request was "convert all model formats to the nexus format". NEXUS already has the tools:

* `nexus-ollama` reads GGUF from Ollama blobs;
* big-model slicing plans, loads and fuses 671B-class models in a fixed RAM budget;
* `.nxm` v2.1 composites can link components without copying them.

The network adds scheduling and trust:

```mermaid
flowchart LR
  R[Request: convert model digest D<br/>to format F] --> Q{Already converted?<br/>UMD has derived_from D, format F}
  Q -- yes --> U[Reuse: fetch by digest]
  Q -- no --> J[Signed job type convert<br/>to a consenting node with spare memory]
  J --> O[Output digest + conversion log]
  O --> V[Second node re-converts or<br/>runs the parity vectors]
  V -- same digest / parity pass --> P[Publish signed UMD entry]
  V -- mismatch --> X[Reject; strike to the converter]
```

* **Convert once per digest, network-wide.** Conversion is deterministic, so the output digest of `(D, F, tool
  version)` is a cache key. Federation hubs share the UMD index, so nobody converts the same model twice.
* **Verification.**
  * The cheapest check is a second conversion whose digest must match (deterministic tools only).
  * Otherwise, the NEXUS parity vectors: 32 greedy tokens equal to Ollama on fixed prompts (ADR-038).
* **Licence gate.** Conversion and redistribution check the descriptor's licence flag. NEXUS already keeps an
  `unx-license-flag-table`.
* **Job type.** `convert` joins the existing typed node jobs, with `offers.convert: true` in the node's advert. The
  converter has no network access and no tool access inside its sandbox (NEXUS `sandboxed_converter.rs`).

## 6. NX-5 Porting into the multi-OS Docker dev environment with one project store

**Goal.** One development stack that runs the same way on Windows (Docker Desktop with WSL2) and on Linux, where
every component sees **one project store**:

* the gateway's workspace and context pool;
* the tools node's sandbox copies;
* the NEXUS store and conversion cache;
* the IDE's checkout.

**Proposed shape.** A `dev` profile in `deploy/volunteer`. ADR-025 keeps one Compose folder.

| Component | Today | In the dev profile |
|---|---|---|
| Gateway workspace (`GATEWAY_WORKSPACE_DIR`) | Container volume | Named volume `p2p-projects`, mounted at `/data/projects` |
| Tools node sandbox copies | Own volume, filled by workspace sync | Same volume, sub-folder per node; sync stays content-addressed, so the copy can be a reflink or hard link instead of a download |
| Context pool index | Under the workspace | Same volume (`context-pool/<project>`) |
| NEXUS store (SQLite) and conversion cache | NEXUS's own config dir | `p2p-projects/nexus/` (owner-only, 0700) |
| Ollama models | Host Ollama (preferred, ADR-025) or the bundled one | Unchanged: model blobs stay where Ollama keeps them |
| IDE checkout | The developer's folder | Bind mount on Linux; on Windows a WSL2 path |

**Windows note.** Bind mounts from an NTFS folder into Linux containers cross the WSL2 file-sharing boundary and
are slow for many small files. The project store therefore lives in a **named volume** inside the WSL2 VM. The
Windows IDE reaches it through `\\wsl$`, or the dev profile syncs a Windows folder into the volume.

**What to port** (from `docs/restructure/README.md` and `release-variants.md`): gateway with toolkits; tools node
with the universal sandbox; nexus-proxy with profile `p2p-ai`; workspace sync; context pool; agent runs; missions
(off by default). One command, `python3 scripts/p2p.py dev up` (`scripts/p2p.py` already exists as the operator CLI; `dev` is a new subcommand), plus the
desktop app's "Developer" toggle.

## 7. NX-6 Load balancing at network scale

* **Today.** `rankLocked` scores every node and sorts them, which is O(n log n) per request. That is fine for
  hundreds of nodes per gateway.
* **At federation scale** (thousands of nodes across hubs), use **power of two choices**: sample two eligible
  candidates and take the better score.
  * Under random placement, the maximum queue grows like `ln n / ln ln n`.
  * Power of two choices (Mitzenmacher, Azar et al.) reduces that to `ln ln n / ln 2`, and each request costs
    O(1).
  * Use it for hub-to-member placement in the federation, and keep the full ranking inside one gateway.
* **Soft routing** (Boltzmann, [01](01-runtime-math-and-throughput.md) RT-5) keeps measurements fresh for nodes
  that would otherwise never be second.

## 8. Security

| Threat | Control | Reference |
|---|---|---|
| A node advertises a NEXUS model as the original to attract traffic | Names in the `nexus/` namespace unless the signed UMD says parity passed; the gateway checks the descriptor, not the advert | CWE-345, NIST SI-7 |
| Double counting memory on a dual-engine node | One ledger per device; proxy requests accounted to the fronted resident | CWE-400 |
| Conversion output tampered | Deterministic re-conversion or parity vectors on a second node; digest pinning; strike on mismatch | CWE-494, NIST SI-7 |
| The dev volume leaks between projects | Per-project sub-folders; workspace tools resolve paths inside the project only (CWE-22 checks already in place) | CWE-22, CWE-639 |
| NEXUS control APIs reachable from the network | Profile `p2p-ai` hides them (404); token file; loopback (ADR-033 N7) | NIST AC-6 |

## 9. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | NX-2 classifier on a replayed mixed trace (chat + agent runs) | ≥ 30 % fewer prompt tokens network-wide; chat p50 latency not worse than +5 % | Trust filter first |
| 2 | NX-3 dual-engine slot optimiser on the PC | Higher served tokens per hour than fixed caps; no out-of-memory | ADR-039 caps as upper bounds |
| 3 | NX-4 convert qwen2.5:0.5b twice on two nodes | Equal output digests; UMD entry published; second request reuses it | Licence flag |
| 4 | NX-5 dev profile on Windows and Linux | Same smoke tests pass on both; one project visible to gateway, tools node and NEXUS | Owner-only volume |
