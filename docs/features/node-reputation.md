# Node reputation, slow start and quarantine (public nodes)

Rank 9a of the roadmap, built 2026-11-23 in the Go gateway. Design: [public-network.md](../public-network.md) section 4.
Code: `P2P-AI-Gateways/Go/internal/gateway/reputation.go`, wired into `scheduler.go`.

## 1. Overview

On a public network strangers' nodes do the work. Trust levels ([gateway-trust-levels.md](gateway-trust-levels.md))
keep sensitive prompts away from them, but a public node can still be flaky or answer badly. With
`GATEWAY_REPUTATION=on` the gateway keeps a record of every **public-level** node:

* A new node starts with a low score (0.2), so it ranks below nodes with a record and gets little traffic until it
  builds one (**slow start**). New fake identities therefore win little (design section 5).
* A node whose record falls below a threshold is **quarantined**: no work until an admin clears it.
* Old behaviour fades: the record halves every 7 days by default.

Trusted and private nodes are never scored, reordered or quarantined by reputation: those levels are an admin's
choice, and reputation never raises a level.

## 2. How it works

```mermaid
flowchart LR
  R[request ends<br/>Registry.Release] -->|completed| G[good += 1]
  R -->|fault| B[bad += 3]
  C[gateway checks<br/>Strike, rank 9b] -->|mismatch| B2[bad += weight]
  C -->|digest or protocol| Q
  G --> S{score = good+1 / good+bad+5}
  B --> S
  B2 --> S
  S -->|good+bad >= 10 and score < threshold| Q[quarantined<br/>admin override]
  Q -->|POST /v1/admin/nodes/state ready| P[record starts again at 0.2]
```

* **Score** = (good + 1) / (good + bad + 5), in (0, 1). Good and bad decay with the half-life.
* **Placement**: the scheduler adds `30 x score` (component `reputation` in `POST /v1/admin/scheduler/explain`) for
  public nodes and the full 30 for others, so it orders public nodes only.
* **Quarantine** needs enough record (good + bad >= 10 after decay), so a new node is not quarantined for its first
  failure. It uses the same override as an admin's quarantine, so with Redis it reaches every replica. The node's own
  record also keeps the flag, so a quarantine survives a restart (with the state file) and holds when Redis is down.
* **Strike** (`Registry.Strike`) is the entry point for the output checks of rank 9b (known-answer canaries and
  duplicate checks) and for immediate quarantines such as a model digest mismatch.
* **Status**: `GET /v1/status` (admin key) shows per public node `reputation: {score, good, bad, strikes, new,
  last_reason, quarantined}`. Metric: `p2p_gateway_reputation_quarantines_total`.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A flaky or bad public node keeps getting prompts | quarantine below the threshold, cleared only by an admin; a heartbeat or time does not lift it | NIST SI-4, SI-17 |
| Many fresh identities take a share of traffic | slow start at 0.2; the record is kept by node name across re-registration | design 5; NIST IA-2 (cost, not proof) |
| A node games its record | only the gateway's own view of a request and its own checks count; nothing the node sends is read | CWE-807 |
| Record table grows without bound | at most 4096 records, the oldest that is not a quarantine gives way; file read capped at 4 MiB | CWE-400, CWE-770 |
| A damaged state file resets everyone | an unreadable or invalid file stops start-up; written atomically and owner-only | CWE-636, CWE-367, CWE-732 |
| Contributors see each other's scores | scores only in the admin-only status | CWE-359 |
| Log injection through reasons | a strike reason must match `^[a-z][a-z0-9_]{0,39}$`; weights must be in (0, 100] | CWE-117, CWE-20 |

This does not prove correct inference (design 3.4); it raises the cost of misbehaving.

## 4. How to use it

```bash
export GATEWAY_NODE_TRUST=public           # strangers' nodes are public
export GATEWAY_REPUTATION=on
export GATEWAY_REPUTATION_FILE=/data/reputation.json   # optional, owner-only
# See a node's record (admin key):
curl -H "Authorization: Bearer $ADMIN_KEY" https://gateway.example/v1/status
# Clear a quarantined node (its record starts again from 0.2):
curl -H "Authorization: Bearer $ADMIN_KEY" -d '{"node":"<name>","state":"ready"}' \
  https://gateway.example/v1/admin/nodes/state
```

| Setting | Type | Default | Allowed | Effect and security |
|---|---|---|---|---|
| `GATEWAY_REPUTATION` | bool | `false` | true/false words | Turns reputation on for public nodes. Recommended for gateways that take strangers' nodes. |
| `GATEWAY_REPUTATION_HALF_LIFE_DAYS` | number | `7` | 0.01 to 365 | How fast old behaviour fades. Shorter forgives sooner. |
| `GATEWAY_REPUTATION_QUARANTINE` | number | `0.25` | 0.01 to 0.9 | Score below which a node with enough record is quarantined. Higher is stricter. |
| `GATEWAY_REPUTATION_FILE` | path | empty | a writable path | Keeps records and quarantines across restarts. Empty = memory only. |

## 5. Dependencies

None new: Go standard library only.

## 6. Limitations and known risks

* Each replica keeps its own tallies; only the quarantine is shared through Redis.
* A contributor's combined score across their nodes waits for contributor accounts (design section 5, ADR-030).
* Reputation is off by default, so a home or small setup is never quarantined by it.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| A public node gets almost no traffic | slow start (score 0.2) | expected; it rises as the node completes requests |
| Node `quarantined` with `reputation.last_reason: low_score` | its record fell below the threshold | look at the node, then `POST /v1/admin/nodes/state` with `ready` |
| Start-up fails with `reputation (GATEWAY_REPUTATION_FILE)` | the file is damaged or not version 1 | fix or move the file; it is never silently replaced |

## 8. Test evidence

* Cloud sanity: `go test ./internal/gateway/ -run Reputation` (`reputation_test.go`).
* PC, Windows: [HistoryTest/runs/2026-11-23_075205Z_reach-gateway_d22563d](../../HistoryTest/runs/2026-11-23_075205Z_reach-gateway_d22563d/RUN.md): the reputation tests 7 of 7 and the whole gateway package passed (the run is partial only
  because of an unrelated reach unit test).
