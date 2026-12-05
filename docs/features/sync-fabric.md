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

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Forged or altered delta | Ed25519 signature over writer, topic, sequence and payload hash with domain `P2P-AI-SYNC-V1` | CWE-345, CWE-347, NIST SI-7, SC-8 |
| Replay or reordering | Per-writer sequence must increase; CRDT merges are idempotent anyway | CWE-294 |
| Outsider writes | Fixed membership map in `Verifier` | NIST AC-3 |
| Clock pushed far into the future to win every write | `Clock.Observe` refuses remote wall times beyond the allowed drift | CWE-20 |
| Floods and huge states | Caps: 1 MiB payload, 4,096 elements, 64 tags per element, 65,536 tombstones, 32 fields per task, 8 KiB values | CWE-400, CWE-770 |
| Injection through ids | Task ids and field names match `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` | CWE-20, CWE-117 |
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

* Not wired yet. Next: L1 inventory sync gateway <-> federation hub with `Digest`, and L3 shared boards between two
  Dev-Orchestrators (NR-11 follow-ups).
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
key, non-member, replay and size checks. Archived run: see [CHANGELOG](../CHANGELOG.md) entry "Sync fabric building blocks".
