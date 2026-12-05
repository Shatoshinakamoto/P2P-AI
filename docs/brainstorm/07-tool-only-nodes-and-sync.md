# 07 · Tool-only nodes that orchestrate model-only nodes, and one sync fabric for every level

<!--
  Purpose: make nodes that have no model (sandbox and tools only) first-class orchestrators that drive model-only
  nodes through the gateway; give clusters, dev orchestrators, gateways and federations one built-in way to keep
  state in step (plans, workspaces, inventories, model artifacts). Builds on ADR-037 (node roles), ADR-039
  (Dev-Orchestrators), ADR-024 (federation) and node workspace sync.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): tools node <-> gateway (signed node link, existing), signed sync deltas
  between gateways and hubs (new), CRDT plan documents edited by people and agents (untrusted text).
  Status: brainstorm 2026-12-03, proposed ADR-044. Labels per row.
-->

## 1. What exists (checked 2026-12-03)

| Piece | State |
|---|---|
| Node roles `models`, `tools`, `both`; `GATEWAY_TOOL_HOST=gateway|tools-node|any`; built-in tools node inside the gateway (`GATEWAY_SANDBOX=local`); `offers.sandbox` in signed adverts | **built** (ADR-037 P3a–P3c) |
| "The model host never holds caller rights and tool calls never go below the run's trust level" | **rule** (ADR-037 security notes) |
| Workspace sync: signed `workspace_materialize` with per-file SHA-256, reuse of identical files, version-checked delta back, keep-list pruning | **built** (`node-workspace-sync.md`) |
| Dev-Orchestrator role (`GATEWAY_ROLE=dev-orchestrator`), 4–8 upstreams per node | accepted, not built (ADR-039) |
| Federation hub and member, nested hubs, placement by pooled power | **built** (ADR-024) |
| NEXUS swarm manifests, `HaveMap`, rarest-first ordering | built in NEXUS (SWM-4) |

## 2. TN-1 Tool-only nodes as orchestrators ("foremen")

Today the gateway runs agent loops (`agent_runs_exec.go`) and sends tool calls to a tools host. The proposal moves
the **loop itself** to a tools node when the operator wants it.

```mermaid
sequenceDiagram
  participant U as user / planner
  participant G as gateway (control plane)
  participant T as tools node (no model): orchestrator + sandbox
  participant M1 as model node A (no tools)
  participant M2 as model node B (no tools)
  U->>G: start run (project, goal, routing profile)
  G->>T: signed run grant (project version, budget, trust level, routing profile)
  loop each step
    T->>G: model call (messages, tools schema) under the grant
    G->>M1: signed job (scheduler picks; ladder rules)
    M1-->>G: answer (tool calls as text)
    G-->>T: answer
    T->>T: run tool calls in its own sandbox; tests; verify
  end
  par search width 2
    T->>G: candidate B call
    G->>M2: signed job
  end
  T->>G: workspace delta + run summary
  G->>U: result, evidence, artifacts
```

* **The gateway stays the only router.** The tools node never talks to model nodes directly. Model nodes keep their
  one signed link to the gateway (ADR-001), and the scheduler, trust filters and quotas apply to every model call.
* **The grant is scoped to the run:**
  * the project version the copy must match (workspace sync);
  * a token and time budget, a maximum tree width and depth (ERA search, [03](03-mid-prompt-and-long-horizon-agents.md));
  * the minimum trust level for model calls;
  * the routing profile (08).

  The grant expires with the run.
* **Why bother when the gateway can run the loop?**
  * **Scale.** One gateway CPU runs many loops, but test runs and builds are heavy. Tools nodes add sandbox
    capacity without adding model memory.
  * **Placement.** Heavy compilers and test suites go where CPU and disk are, and models go where GPUs are. A
    volunteer with a strong CPU and no GPU becomes useful.
  * **Isolation.** A runaway test suite hurts a tools node, not the control plane.
* **Pairing hint.** The gateway prefers model nodes in the **same shard** as the tools node
  ([05](05-auto-clustering.md)), for lower round-trip times on the gateway-relayed path and for warm prefix KV.

## 3. TN-2 One sync fabric, four layers

Different state needs different consistency. The fabric is one Go package in the gateway (`syncfabric`, proposed)
with four layers.

| Layer | What syncs | Model | Why this model |
|---|---|---|---|
| **L1 Inventory** | Node lists, shard layout, model residency, free slots, UMD descriptors | Signed state digests; **Merkle anti-entropy** between gateway ↔ hub ↔ master | Only differences move: O(d log n) for d changed items among n, instead of O(n) |
| **L2 Workspaces** | Project files | **Content-addressed** (existing) + version check + three-way merge proposal on conflict | Already built; extend to gateway ↔ gateway for federated projects |
| **L3 Plans and boards** | Goals, tasks, statuses, assignments, notes | **CRDTs**: LWW registers for fields, OR-Set for task membership, RGA/sequence CRDT for task text | People and agents edit offline and concurrently; merges are commutative, associative and idempotent, so order and duplicates do not matter |
| **L4 Artifacts** | Model files, conversion outputs, large build caches | **Swarm by digest** (NEXUS SWM manifests: slices, `HaveMap`, rarest first) | Many peers, large files; integrity by SHA-256 per slice |

**Ordering and causality.**
* Each delta carries a **hybrid logical clock (HLC)** timestamp: physical time plus a counter.
* The HLC stays close to wall-clock time, which is useful for people. It still respects causality, so "B saw A"
  means `HLC(B) > HLC(A)` even with clock skew.
* LWW registers use `(HLC, writer id)` as a total order, so ties cannot cause disagreement.

**Convergence arithmetic.**
* With push-pull gossip at fanout 3, a delta reaches all of n gateways in about `log₃ n + ln n` rounds. For
  n = 1,000 that is about 13 rounds; at one round every 5 s, about a minute.
* Inside one shard of N = 8, it takes 2 to 3 rounds.
* Merkle anti-entropy every 60 s catches anything gossip missed.

**Where each level uses it:**

| Level | L1 | L2 | L3 | L4 |
|---|---|---|---|---|
| Cluster shard | node ↔ gateway (heartbeats already carry it) | tools nodes' copies | the shard's run boards | model slices between shard peers |
| Dev-Orchestrator (ADR-039) | its upstreams' inventories | its projects | its task boards | — |
| Gateway ↔ gateway (federation) | members ↔ hub | federated projects (opt-in) | shared roadmaps (opt-in) | conversion cache (NX-4) |
| Master | opted-in gateways (`observe`) | — | the master's own boards | release artifacts |

## 4. TN-3 Synchronised dev orchestration

* A Dev-Orchestrator (ADR-039) holds **projects and boards**. Its tools nodes run loops, and its upstream model
  nodes answer.
* With the fabric, two Dev-Orchestrators can share a board (L3) and a project (L2). Their tools nodes then work on
  disjoint tasks: the OR-Set assignment is the lock, and a task is claimed by adding `(task, me)`.
* Conflicts are resolved by the version check and a merge proposal, never by overwriting.
* **Claim protocol.**
  * A task's assignee is an LWW register. Two simultaneous claims resolve to the higher `(HLC, id)`, and the loser
    sees this within one gossip round and backs off.
  * The window in which both may work is about one round (5 s), which only wastes a little work. It is not a
    safety problem, because commits are version-checked.

## 5. Security

| Threat | Control | Reference |
|---|---|---|
| A forged delta changes a board or inventory | Every delta is signed by its writer (node, gateway or user key); verifiers check the key against the shard/federation membership | CWE-345, CWE-347 |
| Replay or duplication | CRDT merge is idempotent; HLC + writer id + sequence numbers; replays are harmless no-ops | CWE-294 |
| Delta flood (DoS) | Size caps per delta and per writer per minute; gossip fanout fixed | CWE-400, CWE-770 |
| A tools node escalates through the grant | Grant scoped to project version, budget, trust floor and expiry; model calls still go through the scheduler's trust filter | NIST AC-4, AC-6 |
| Board text carries prompt injection into agents | Board text is untrusted data in prompts (framed as notes), like today's "Untrusted notes" | OWASP LLM01 |
| Private project data crosses into a federation | L2/L3 federation sync is opt-in per project; default local only | NIST AC-4, CWE-359 |

## 6. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | TN-1 loop on a tools node vs on the gateway (same project, same models) | Same pass rate; gateway CPU −50 % under 8 concurrent runs | Grant scope; sandbox only |
| 2 | L3 CRDT board with two writers editing offline, then merging | Both converge to the same state in every interleaving of a 1,000-operation fuzz | Property test |
| 3 | L1 Merkle anti-entropy between two gateways with 1 % differing entries | Bytes transferred ∝ differences; convergence in one exchange | Signed digests |
