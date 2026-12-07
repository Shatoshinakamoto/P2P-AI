# Coordinator queues: shared PC and GPU turns across machines (CWF-11)

Status: **built 2026-12-07**, opt-in (`GATEWAY_COORD_QUEUES=on`, default off). Plan: nexus-engine
`docs/roadmap/COORDINATOR-WORKFLOWS-PLAN.md` (CWF-11). Desktop side: nexus-engine `docs/features/coordinator-workflows.md`.

## 1. Overview

The project owner runs many Claude threads that share one Windows PC for long runs. The rule is: one heavy run at a
time, the coordinator decides the order, waiting threads keep working and are *told* when it is their turn, never
polling and never giving up. NEXUS has this on one desktop (`coord.rs` resource queues). This feature puts the same
queue on a P2P-AI gateway, so threads, agent loops and foreman tools nodes on **different machines** can share one
scarce thing: the owner's PC, a GPU, a licence seat.

## 2. How it works

```mermaid
sequenceDiagram
  participant A as admin key
  participant G as gateway (coord_queues.go)
  participant X as client X (holds the PC)
  participant Y as client Y (waits)
  A->>G: POST /v1/admin/coord/resources {name:"Owner PC", capacity:1, lease_s:3600, order:"fair"}
  X->>G: POST /v1/coord/resources/{id}/join {units:1} -> state held
  Y->>G: POST /v1/coord/resources/{id}/join {units:1} -> state waiting, position 1
  Y->>G: GET /v1/coord/tickets/{ticket}/wait?timeout_s=50 (parked on a channel)
  X->>G: DELETE /v1/coord/tickets/{ticket} (release)
  G-->>Y: state held (same instant; measured 1 ms in the test)
  Y->>G: POST /v1/foreman/grants {..., coord_ticket} -> run grant capped at the lease
```

- **Resources** have a capacity in units (1..64), a lease (60..86400 s, default 3600) and an order: `fifo` (join
  order) or `fair` (least total held time per key first, then join order).
- **Tickets**: `waiting`, `held`, then `released`, `expired` (lease not renewed) or `removed` (resource deleted).
  Every request sweeps expired leases first and grants the next waiters.
- **Backfill**: a waiter that fits may jump a head that does not, at most 3 times in a row (no starvation).
- **Wake, not poll**: `GET .../wait` parks on a per-ticket channel that is closed on every state change, so the
  waiter answers the moment it gets its turn. At most 50 s per call (under the server's 60 s write timeout); call
  again on `waiting`.
- **Foreman link (NR-10)**: `POST /v1/foreman/grants` accepts `coord_ticket`. The ticket must be the key's own and
  held; the grant's expiry is capped at the lease; releasing, losing or removing the ticket revokes the grant and
  sends `run_grant_revoke` to the tools node.

Routes (file `P2P-AI-Gateways/Go/internal/gateway/coord_queues.go`):

| Method and path | Key | What |
|---|---|---|
| `GET /v1/admin/coord/resources` | full admin | resources with holder and waiting ticket ids |
| `POST /v1/admin/coord/resources` | full admin | create `{name, capacity?, lease_s?, order?}` -> 201 |
| `DELETE /v1/admin/coord/resources/{cr_id}` | full admin | remove; every ticket ends `removed`, waiters wake |
| `GET /v1/coord/resources` | user or admin | resources, counts only |
| `POST /v1/coord/resources/{cr_id}/join` | user or admin | `{units?, note?}` -> 201 ticket |
| `GET /v1/coord/tickets/{ct_id}` | owner (admin sees all) | ticket view (position while waiting) |
| `GET /v1/coord/tickets/{ct_id}/wait?timeout_s=0..50` | owner | long poll until granted or ended |
| `POST /v1/coord/tickets/{ct_id}/renew` | owner | extend a held lease |
| `DELETE /v1/coord/tickets/{ct_id}` | owner | release (held) or leave (waiting) |

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A user creates or removes shared resources | admin routes pass `adminGuard` and a second full-admin check | NIST AC-3, AC-6, CWE-862 |
| One key releases or reads another key's turn | tickets are owner-only; foreign ids answer 404 like missing ones; ids from crypto/rand | CWE-639, CWE-330 |
| A foreman run outlives or skips its turn | grant needs a HELD own ticket, expiry capped at the lease, revoked with the ticket | NIST AC-3, CWE-285 |
| Hostile bodies, log injection | strict field allow-lists, whole numbers in range, printable name/note only | CWE-20, CWE-117 |
| Memory or connection exhaustion | 64 resources, 1024 live tickets, 16 per key, 8 grants per ticket, ended tickets pruned after 10 min, waits <= 50 s and end with the client | CWE-400, CWE-770 |
| Leaking who waits | the public list shows counts only; logs carry ids and counts, never notes | CWE-200, CWE-532 |
| A crash leaves stale turns | in memory only: a restart empties every queue (fail closed) | CWE-636 |

## 4. How to use it

```bash
export GATEWAY_COORD_QUEUES=on            # gateway environment, then restart
export GATEWAY_COORD_QUEUES_FILE=/var/lib/p2p-gateway/coord.json   # optional (CWF-16): keep queues across restarts
# admin: one resource for the owner's PC, fair order, 1 h leases
curl -s -H "Authorization: Bearer $ADMIN_KEY" -d '{"name":"Owner PC","capacity":1,"order":"fair"}' \
  https://gateway.example/v1/admin/coord/resources
# a thread joins and waits for its turn
T=$(curl -s -H "Authorization: Bearer $USER_KEY" -d '{"note":"DEV-11 click-through"}' \
  https://gateway.example/v1/coord/resources/cr_0123456789ab/join | jq -r .id)
curl -s -H "Authorization: Bearer $USER_KEY" "https://gateway.example/v1/coord/tickets/$T/wait?timeout_s=50"
# done: release, the next waiter gets the PC at once
curl -s -X DELETE -H "Authorization: Bearer $USER_KEY" https://gateway.example/v1/coord/tickets/$T
```

Advanced: pass `"coord_ticket": "$T"` in `POST /v1/foreman/grants` so the tools node's loop only runs during the turn.

## 5. Dependencies

Go standard library only (`sync`, `context`, `net/http`, `sort`, `regexp`). No new modules; nothing to CVE-check.

## 6. Limitations and known risks

- In memory by default; a restart drops every queue and turn (clients see 404 and join again). Set
  `GATEWAY_COORD_QUEUES_FILE` (CWF-16) to keep resources and live tickets: holders keep their turn until their
  lease time, waiters keep their place. Foreman grants are not kept (nodes ask again). A crash in the instant
  between an answer and its save can lose that one change.
- One gateway's queue. Members of a federation do not share queues yet (would ride NR-11 boards).
- Renewing a lease does not extend a foreman grant already capped at the old lease; issue a new grant.
- Fair order counts held time since the resource was created on this gateway; across restarts only with the file.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| 404 on every `/v1/coord/...` route | `GATEWAY_COORD_QUEUES` is off; set `on` and restart |
| 403 creating a resource | needs the full admin key (scoped admin roles are refused) |
| 409 on a foreman grant with `coord_ticket` | the ticket is still `waiting`; call `.../wait` first |
| 429 on join | the key has 16 open tickets or the gateway 1024; release some |
| 503 on every `/v1/coord/...` route | `GATEWAY_COORD_QUEUES_FILE` could not be read (not JSON, wrong format, a value out of range, a link, over 4 MiB); the log line says which. Fix or move the file and restart; it is never overwritten while broken |
| ticket gone after a restart | no `GATEWAY_COORD_QUEUES_FILE`, the ticket had ended, or its key was deleted |
| ticket became `expired` | the lease ran out; renew within `lease_s` while you hold it |

## 8. Test evidence

`P2P-AI-Gateways/Go/internal/gateway/coord_queues_test.go` (7 tests) and the full gateway suite: `HistoryTest/runs/2026-12-07_063440Z_coord-queues_b2cb323`
(go vet, 7 coord tests and the full package pass; the waiter woke 1 ms after the release).

CWF-16 queue file: `coord_queues_file_test.go` (restart keeps holder and waiter, the waiter still wakes on release,
file 0600 without key secrets, deleted key's ticket dropped, expired lease ends on load, six bad files and a link
answer 503 and stay untouched, relative path refused) plus the full Go suite:
`HistoryTest/runs/2026-12-07_075618Z_gateway-coord-file_aa6f947` (10 coord tests pass, all packages ok).
