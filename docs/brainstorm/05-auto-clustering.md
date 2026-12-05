# 05 · Automatic gateway clustering by engine and size

<!--
  Purpose: let a gateway operator say "clusters of N Ollama volunteers", "clusters of N NEXUS volunteers" or
  "clusters of N volunteers in total", and have the gateway create, fill, merge and name clusters by itself as
  volunteers connect and leave. Keeps today's VRAM tier ladder as the routing rungs.
  Part of the Brainstormed.md notebook.
  Trust boundaries touched (when built): node registration and attach (node-reported engine and memory, untrusted
  but bounded), the cluster records the gateway keeps (gateway-owned), federation hubs that see cluster names.
  Status: brainstorm 2026-12-03, proposed ADR-042. Nothing here is built.
-->

## 1. What a cluster is today

* `GATEWAY_CLUSTERS` (default `edge:0,mid:16,apex:64`, at most 16 entries, `config.go`) defines **VRAM tiers**.
* When a node registers, `Registry.assign` puts it in the highest tier whose `MinGB` is at or below the node's
  VRAM. A `cpu` node goes to the first tier, and a `distributed` node goes to its own cluster.
* `rankLocked` orders candidates by tier first (smallest capable first), then by score. `plan()` in tiered mode
  sends a pre-stage to one node per lower tier and the final answer to the top tier.

So today a cluster is a **capability rung**, and every node of a rung is in the same cluster. There is no notion of
engine, of size, or of creating new clusters.

## 2. The proposal: tier × pool × shard

A cluster becomes the triple **(tier, pool, shard)**:

* **tier**: unchanged rungs (`edge`, `mid`, `apex`, `distributed`). The ladder ([08](08-private-frontend-and-routing-studio.md))
  climbs these.
* **pool**: the engine class: `ollama`, `nexus` (proxy or native), or `mixed` (a node offering both, counted once
  because memory is shared, [04](04-nexus-integration-and-engine-routing.md) NX-3).
* **shard**: a number, so a pool can grow without limit: `mid-nexus-1`, `mid-nexus-2`, and so on.

**Settings** (all optional; the default `off` keeps today's behaviour exactly):

```
GATEWAY_AUTO_CLUSTERS        off | engine | total        (default off)
GATEWAY_CLUSTER_SIZE_OLLAMA  N   (engine mode: shard size for the ollama pool,  1..256, default 8)
GATEWAY_CLUSTER_SIZE_NEXUS   N   (engine mode: shard size for the nexus pool,   1..256, default 8)
GATEWAY_CLUSTER_SIZE_MIXED   N   (engine mode: shard size for dual-engine nodes, 1..256, default = NEXUS size)
GATEWAY_CLUSTER_SIZE_TOTAL   N   (total mode: shard size whatever the engine,    1..256, default 8)
GATEWAY_CLUSTER_MERGE_BELOW  fraction of N under which two shards merge (0.1..0.9, default 0.5)
GATEWAY_CLUSTER_MERGE_AFTER  seconds a shard must stay under the threshold before merging (default 900)
```

## 3. The algorithm

**On attach** (or register):

1. Find the node's tier with today's `assign`, then its pool from the signed capability `engines`
   ([04](04-nexus-integration-and-engine-routing.md)). In `total` mode the pool is `any`.
2. Among shards of `(tier, pool)` with fewer than N members, pick the one with the **fewest members**. Ties go to
   the lowest shard number. Filling the smallest shard first keeps shards even.
3. If there is none, create shard `max + 1`. Shard numbers only grow (monotonic), so names in logs, metrics and
   federation adverts stay stable.
4. Trust is part of the key. Public-trust nodes and private or trusted nodes are never mixed in one shard
   (`(tier, pool, trust class, shard)`). An auto-created shard therefore never lowers a request's trust floor.

**On leave** (offline beyond the existing node TTL):

* The node is removed from its shard.
* A shard below `MERGE_BELOW × N` for `MERGE_AFTER` seconds is merged into the smallest sibling that has room. Its
  members are moved and the empty shard is retired.
* The time requirement is hysteresis: a node blinking on and off cannot make shards flap.

**Rebalance** (rare, every 15 min). If the largest and smallest shards of a pool differ by more than 2 members, the
gateway moves the newest member of the largest shard. It never moves a node that has in-flight jobs (`Inflight > 0`).

**Complexity.** O(shards of the pool) per attach. With 256 nodes per gateway and N = 8, that is at most 32 shards.

## 4. What changes in routing (and what does not)

* `rankLocked` still sorts by tier first. Inside a tier, the engine term from
  [04](04-nexus-integration-and-engine-routing.md) NX-2 prefers the pool that matches the request class.
* **Shard stickiness.** A run stays in its shard for all its steps (prefix KV and workspace copies are there).
  Fibonacci hashing of the run id to a shard ([01](01-runtime-math-and-throughput.md) RT-4) gives an even spread
  for new runs.
* **The tiered and climb modes are unchanged.** They see tiers as before, and shards are invisible to them.

## 5. Why shards at all, when the scheduler can rank every node?

1. **Bounded fan-out for synchronisation.**
   * Plan boards, workspace copies and model inventories sync inside a shard first, then shard to gateway
     ([07](07-tool-only-nodes-and-sync.md)).
   * Gossip in a group of N converges in O(log N) rounds, and anti-entropy compares Merkle roots per shard.
2. **Blast radius.** A shard can be drained, quarantined or upgraded as a unit, and a faulty build hits one shard,
   not the whole tier.
3. **Federation units.** A hub can ask a member gateway for "one `mid-nexus` shard" instead of individual nodes.
4. **Model replica placement.**
   * Each popular model should be resident on at least one node per shard, so any shard can answer without a cold
     load. A cold load of a 32B model takes about 55 s (split-sessions run).
   * Choosing which nodes hold which model is a set-cover problem; greedy covering is within ln(n) of optimal.
5. **Voting.** Spot-check redundancy (2-of-3, [01](01-runtime-math-and-throughput.md) RT-7) runs inside one shard
   of one engine class, where `result_sha256` comparisons are meaningful.

## 6. Sizing N with numbers

From Little's law and Erlang C (calculations.md section 9):

| Demand per shard | Mean answer | Load | Slots for P(wait) ≤ 5 % | Nodes at 2 slots |
|---:|---:|---:|---:|---:|
| 10 req/min | 12 s | 2.0 E | 6 | 3 |
| 30 req/min | 12 s | 6.0 E | 11 | 6 |
| 60 req/min | 20 s | 20 E | 29 | 15 |

**Rule of thumb** for the default:

```
N = max(3, ceil(slots_needed / slots_per_node))
```

* The `3` is the smallest group where a 2-of-3 vote and one-node maintenance both work.
* A gateway serving 30 requests per minute of 12 s answers on 2-slot nodes wants shards of about 6.
* With RT-1's dynamic slots (8 per node), the same demand needs 2 nodes, so N = 3.

**Auto-N (proposed, later).**
* The gateway recomputes `slots_needed` per pool every hour from its own request log, and *proposes* a new N in
  the admin UI. It does not apply the change itself (ADR-022 spirit).
* Shard size then follows demand, not a guess.

## 7. Federation and the master

* **Adverts.** Shard names appear in the federation member's advert as `(tier, pool, shard, free slots)`, so a hub
  can place a whole job on one shard of a member.
* **Hub view.** The master gateway ([06](06-repo-split-private-master.md)) sees the shards of opted-in gateways.
  Under the `observe` scope it can show a world map of shards. Under `propose` it can suggest a different N. It
  never moves nodes itself.

## 8. Security

| Threat | Control | Reference |
|---|---|---|
| A node lies about its engine to join a shard | The engine comes from the signed capability, and the gateway's engine checks (handshake `GET /nexus/p2p/profile`) confirm it on attach; mismatch = no NEXUS work | CWE-345 |
| Mixing trust levels through auto-creation | Trust class is part of the shard key | NIST AC-4 |
| Flapping as a denial of service (attach/leave loops) | Merge hysteresis; per-key enrolment limits (open-enrollment caps) | CWE-400, NIST SC-5 |
| Unbounded shard creation | Shard count per pool capped (default 64); creation refused with a clear admin event | CWE-770 |

## 9. Experiments

| # | Experiment | Success evidence | Guardrail |
|---|---|---|---|
| 1 | Simulated attach/leave trace (500 events) through the shard algorithm (unit test) | Shard sizes stay within ±2; no shard below 0.5 N for more than `MERGE_AFTER`; names stable | Off by default |
| 2 | 12 Docker nodes (6 ollama, 6 nexus-proxy mock) with `engine` mode, N = 3 | 2 ollama shards + 2 nexus shards; tool runs land in nexus shards; chat in ollama shards | Same trust |
| 3 | Kill a shard's nodes one by one | Merge after the hysteresis time; in-flight jobs finish | No moves with `Inflight > 0` |
