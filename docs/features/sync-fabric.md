# Sync fabric building blocks (`internal/syncfabric`)

<!--
  Purpose: feature page for NR-11 (docs/restructure/NEXUS-NODES-RESTRUCTURE.md): the pure algorithms behind the
  four-layer sync fabric of docs/brainstorm/07 TN-2/TN-3. Package: P2P-AI-Gateways/Go/internal/syncfabric.
-->

## 1. Overview

Shards, Dev-Orchestrators, gateways, federation hubs and the master gateway need to agree on node inventories (layer
L1) and on plans and task boards (layer L3) without one central lock, while machines go offline and messages arrive
late, twice or out of order. `internal/syncfabric` provides the building blocks for that. **It is not wired to any
transport yet**: nothing in the gateway imports it, so it changes no behaviour (next step in section 6).

## 2. How it works

| Piece | File | What it does |
|---|---|---|
| Hybrid logical clock | `hlc.go` | Timestamps `(wall ms, counter, node)`: close to wall time, causally ordered, totally ordered by the node id tie-break |
| LWW register, OR-Set | `crdt.go` | State-based CRDTs whose merges are commutative, associative and idempotent |
| Task board | `board.go` | Task membership = OR-Set (add wins over an unseen remove); each field = LWW register; a claim = LWW `assignee` |
| Merkle digest | `merkle.go` | 256 bucket hashes + root; replicas compare roots, then buckets, and send only differing buckets |
| Signed envelope | `envelope.go` | Ed25519 over a domain-separated, length-prefixed message (writer, topic, sequence, SHA-256 of payload); per-writer sequence check |

```mermaid
sequenceDiagram
  participant A as replica A
  participant B as replica B
  A->>B: Envelope(Seal(state or delta), seq n)
  B->>B: Verifier.Accept: member? signature? seq > last? size?
  B->>B: Board.Merge / ORSet.Merge (join)
  A->>B: Digest root (anti-entropy, every 60 s)
  B-->>A: differing bucket list -> exchange those keys only
```

Claim race (brainstorm/07 TN-3): two tools nodes claim the same task at once; every replica keeps the claim with the
larger `(wall, counter, node)`, so the loser learns within one exchange. Commits stay version-checked, so the short
overlap wastes a little work and is never a safety problem.

### Wired: L1 inventory digests on the federation link (NR-11 step 1)

`federation_inventory.go`, opt-in on both sides with `GATEWAY_FABRIC_INVENTORY_SYNC=on`:

1. A hub with the setting on adds `inventory_v1` to its hello features.
2. A member with the setting on, joined to such a hub, adds `inventory_root` to each capacity record: the `Digest`
   root over `model/<name>` and `shard/<tier>/<pool>/<class>` entries, each valued by SHA-256 of the entry's canonical
   JSON.
3. The hub recomputes the root from the data and refuses a mismatch (400). When it accepts, its answer echoes
   `inventory_root`.
4. While the member's root equals the echoed one, it sends `"models_unchanged": true` and no `models` / `shards`; the
   hub fills them from the inventory it validated earlier in the same session. A hub that has no inventory with that
   root answers 409 `inventory_resync`, and the member resends the full record in the same heartbeat.

Counters: hub `GET /v1/admin/federation/members` → `inventory_sync` (`root`, `full_records`, `unchanged_records`);
member `GET /v1/admin/federation` → `inventory_sync` (`acked`, `full_records`, `unchanged_records`, `resyncs`). The
root alone is exchanged (not the 256 bucket hashes) because a member's record is capped at 256 models: one full resend
on change is cheaper than a bucket round trip.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Forged or altered delta | Ed25519 signature over writer, topic, sequence and payload hash with domain `P2P-AI-SYNC-V1` | CWE-345, CWE-347, NIST SI-7, SC-8 |
| Replay or reordering | Per-writer sequence must increase; CRDT merges are idempotent anyway | CWE-294 |
| Outsider writes | Fixed membership map in `Verifier` | NIST AC-3 |
| Clock pushed far into the future to win every write | `Clock.Observe` refuses remote wall times beyond the allowed drift | CWE-20 |
| Floods and huge states | Caps: 1 MiB payload, 4,096 elements, 64 tags per element, 65,536 tombstones, 32 fields per task, 8 KiB values | CWE-400, CWE-770 |
| Injection through ids | Task ids and field names match `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` | CWE-20, CWE-117 |
| A member reuses or forges an inventory through the digest path | The hub never trusts the sent root: it recomputes it from the data, reuses only data it validated itself in the same session, and refuses unknown roots (409) and malformed fields (400) before its strict record parser | CWE-345, CWE-20, NIST SI-7 |
| Prompt injection from board text | Board text is untrusted data; callers must frame it as notes in prompts | OWASP LLM01 |

Standards: NIST SP 800-218 PW.5/PW.8; SP 800-53 AC-3, SC-8, SI-7. Ed25519 is FIPS 186-5 approved; in a FIPS-mode
build use the platform's validated module.

## 4. How to use it

```go
clk, _ := syncfabric.NewClock("gw-a", func() int64 { return time.Now().UnixMilli() }, 60_000)
b := syncfabric.NewBoard()
ts := clk.Now()
b.AddTask("build-docs", fmt.Sprintf("gw-a@%d.%d", ts.Wall, ts.Logical))
b.Claim("build-docs", "tools-node-3", clk.Now())
payload, _ := json.Marshal(b)
env := &syncfabric.Envelope{Writer: "gw-a", Seq: nextSeq(), Topic: "board/demo", Payload: payload}
_ = syncfabric.Seal(env, privateKey)
// receiver: if verifier.Accept(env) == nil { other.Merge(decoded) }
```

## 5. Dependencies

Go standard library only (`crypto/ed25519`, `crypto/sha256`). No new module.

## 6. Limitations and next steps

* Wired so far: L1 inventory digests gateway <-> federation hub (root only). Next: L3 shared boards between two
  Dev-Orchestrators, and bucket-level anti-entropy for larger inventories (gateway <-> master).
* The inventory digest needs no envelope signature: the federation link is already authenticated (Ed25519
  challenge, session token, TLS 1.2+).
* State-based merges send whole states; delta-state encoding comes with the transport.
* Tombstones are never collected; a later version needs causal-stability garbage collection.
* When a cap is reached, which extra entries are dropped can depend on arrival order; caps are far above expected use.

## 7. Troubleshooting

| Error | Meaning |
|---|---|
| `ErrClockSkew` | The sender's clock is more than the allowed drift ahead; fix NTP on that machine |
| `ErrReplay` | Same or older sequence number from that writer; the writer must persist its counter |
| `ErrUnknownWriter` / `ErrBadSignature` | Not a member, or the key or content does not match |

## 8. Test evidence

`syncfabric_test.go`: HLC ordering and skew refusal; 10 seeds × 1,000 random operations on three replicas merged in
three random orders with duplicates and stale snapshots (all equal); idempotence; claim race; add-wins; caps and bad
ids; Merkle diff equals exactly the changed buckets (5,000 keys, 1 % changed); envelope tamper, topic swap, wrong
key, non-member, replay and size checks. Archived run: `HistoryTest/runs/2026-12-05_142901Z_gateway_7a50405` (pass).

`federation_inventory_test.go` (NR-11 step 1): canonical root (Go values = decoded JSON; a changed count or dropped
shard changes it; duplicate keys refused), 1 full + 2 digest-only beats end to end with the hub keeping the models,
hub-loss resync in one heartbeat, off on either side sends nothing, and 7 hostile records (forged root, digest-only
before any full record, stale root, bad types). Archived run: `HistoryTest/runs/2026-12-05_195324Z_gateway_35ec616` (full gateway suite and `go vet`, pass).
