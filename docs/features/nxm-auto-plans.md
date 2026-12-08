# Gateway plans that dispatch .nxm slices (NR-21, opt-in)

Status: built 2026-12-08, off by default (`GATEWAY_NXM_PLANS=on`, and plan signing configured with
`GATEWAY_PLAN_KEY_FILE`). Asked by the desktop redesign thread (nexus-engine side done) via the coordinator.

## 1. Overview

A big NEXUS model (`.nxm` / `.nexus`, also GGUF) can run split by layers over several machines: each machine runs a
stage worker (nexus-engine `p2pg_stage`, or the C++ stage worker) that serves only a `P2PGPU-PLAN-V1` plan signed by
a gateway it trusts ([gateway plan signing](gateway-plan-signing.md)). Before this, an admin had to write each stage
by hand. Now nodes advertise the slices their stage worker serves, and the gateway picks and signs the plan:

```
POST /v1/admin/plans/auto {model_sha256, name?, ttl_s?, max_stages?}
```

## 2. How it works

1. Each Go node lists its slices in its config (`nxm_slices`, `P2P-AI-Nodes/Go/internal/node/config.go`, documented here in section 4); the
   node sends them as capability `nxm_slices`: `[{model_sha256, layer_count, layer_begin, layer_end, device_index,
   format: nxm|nexus|gguf, stage_peer_id?}]`. `stage_peer_id` is the stage worker's `--peer-id` (default: the node's
   own peer id).
2. The admin route collects the slices of that digest from attached, routed nodes, skipping nodes an operator drained
   or quarantined (`POST /v1/admin/nodes/state`).
3. It tiles `[0, layer_count)` with the fewest stages (greedy interval cover: at each layer the slice that reaches
   furthest; ties by stage peer id; each peer at most once). A stage takes `[current layer, slice end)`, so slices
   may overlap.
4. It signs the plan with the same signer as `POST /v1/admin/plans` and answers the same fields (`plan`, `plan_b64`,
   `plan_sha256`, `gateway_id`, `gateway_public_key_hex`) plus `auto: true` and `head_peer_id`. The desktop or the
   operator hands `plan_b64` to the head worker.

Answers: 200 signed plan; 400 bad input; 404 off, plan signing off or node attachment off; 409 `no_slices` (no node
advertises the digest), `slices_conflict` (nodes disagree about `layer_count`), `slices_gap` (some layer has no node,
or more than `max_stages` would be needed), `single_node` (one node holds the whole model: run it there).

## 3. How it is secure

- Opt-in and admin-only (NIST CM-7, AC-3, AC-6); 404 when off.
- Slice claims are untrusted: they only decide which peers a plan names. Every worker still checks the gateway's
  signature, its own peer id and the model file's SHA-256 before loading (ADR-005), so a lying node only breaks its
  own stage. Claims are parsed with allow-lists (64-hex digest, at most 4096 layers, device 0..1023, closed format
  list, worker id syntax) and at most 16 per node; bad entries are skipped (CWE-20, CWE-400).
- Disagreeing layer counts are refused rather than guessed (fail closed).
- The plan reuses plan_sign.go: CSPRNG plan id, session id and nonce, short ttl (30 to 3600 s), self-verify before
  release and the optional journal (CWE-347, CWE-294). The audit log records admin key id, digest and peers
  (NIST AU-2, AU-12).
- Node side: slices are checked at start and a bad entry stops the start (NIST CM-6); only digests and numbers leave
  the machine, never file paths (CWE-200).

## 4. How to use it

Node config (each machine):

```json
{"nxm_slices": [{"model_sha256": "<sha256 of the model file>", "layer_count": 61, "layer_begin": 0,
  "layer_end": 31, "device_index": 0, "format": "nxm", "stage_peer_id": "pc-a"}]}
```

Gateway: `GATEWAY_PLAN_KEY_FILE=/path/plan.key GATEWAY_NXM_PLANS=on`. Then:

```bash
curl -sS -X POST "$GW/v1/admin/plans/auto" -H "Authorization: Bearer $ADMIN" -H 'content-type: application/json' \
  -d '{"model_sha256":"<64 hex>","name":"deepseek-v3:671b","ttl_s":600}'
```

## 5. Dependencies

Go standard library only (nothing new to CVE-check).

## 6. Limitations and known risks

- The gateway does not send the plan to the head worker itself yet; the caller hands it over.
- Choice uses slice coverage only, not measured speed or memory headroom (fit cards could weigh it later).
- One slice per model digest per node (the plan format gives each peer one stage).
- Real multi-machine runs need the PC pass (cloud cannot run two real machines).

## 7. Troubleshooting

| Symptom | Fix |
|---|---|
| 404 | set `GATEWAY_NXM_PLANS=on` and `GATEWAY_PLAN_KEY_FILE` |
| 409 `no_slices` | no attached, routed node sends that digest; check the node config and `GET /v1/admin/nodes/attached` |
| 409 `slices_gap` | some layers are not served, or a serving node is drained/quarantined |
| node does not start | an `nxm_slices` entry is invalid; the error names its index |

## 8. Test evidence

`P2P-AI-Gateways/Go/internal/gateway/nxm_plans_test.go`, `P2P-AI-Nodes/Go/internal/node/nxm_slices_test.go`; runs
[HistoryTest/runs/2026-12-08_201610Z_gateway_7fe9c03](../../HistoryTest/runs/2026-12-08_201610Z_gateway_7fe9c03) and [HistoryTest/runs/2026-12-08_201915Z_node_7fe9c03](../../HistoryTest/runs/2026-12-08_201915Z_node_7fe9c03) (both pass).
