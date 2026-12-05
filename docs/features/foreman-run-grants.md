# Foreman run grants for tools nodes (NR-10)

Status: **part 1 built 2026-12-05** (gateway side, opt-in `GATEWAY_FOREMAN=on`). Part 2, the Go node's own agent
loop under a grant, is next. Plan: [restructure NR-10](../restructure/NEXUS-NODES-RESTRUCTURE.md); design:
[brainstorm/07 TN-1](../brainstorm/07-tool-only-nodes-and-sync.md).

## 1. Overview

Today the gateway runs every agent loop and sends tool calls to a tools node. A *foreman* tools node runs the loop
itself, next to its sandbox, so heavy builds and test suites load a CPU volunteer instead of the control plane. It
still makes every model call **through the gateway**, under a scoped *run grant*, so the scheduler, trust levels,
licence rules, quotas and run routes (NR-5/NR-6) apply to every call, and model nodes keep their single signed link
to the gateway (ADR-001).

## 2. How it works

```mermaid
sequenceDiagram
  participant U as user key
  participant G as gateway
  participant T as tools node (role tools)
  participant M as model node
  U->>G: POST /v1/foreman/grants {model, max_calls, max_tokens, width, ttl_s, trust?}
  G->>T: signed command run_grant {grant_id, model, budgets, expires_at}
  loop each step of the node's loop
    T->>G: POST /v1/node/model_call {grant_id, messages, tools?, options?}
    G->>M: signed run_inference (normal routing)
    M-->>G: answer
    G-->>T: {message, done_reason, usage, job_id}
  end
  U->>G: GET or DELETE /v1/foreman/grants/{id}
  G->>T: run_grant_revoke (on DELETE)
```

* **Choice of node:** an approved, online node with `role: tools` whose trust level meets the grant's floor; the
  least busy wins.
* **Budgets:** `max_calls` (1..2000, default 100), `max_tokens` (1000..20,000,000, default 1,000,000; prompt plus
  completion), `width` (concurrent calls, 1..8, default 1), `ttl_s` (60..21600, default 1800). A malformed call is
  refused before anything is counted; a call that never reached a model node gives its call back.
* **Accounting:** usage is charged to the grant owner's key, and the owner's rate limit and monthly quota apply to
  every call.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Another node uses a grant | A grant is bound to the session peer it was issued to; other nodes get 404 | CWE-639, NIST AC-3 |
| The node picks another model, reads the owner's files | Model fixed by the grant; `model`, `workspace_id`, `session_id` and file ids refused | CWE-639, CWE-200, CWE-862 |
| Malformed or oversized messages | Same validators as `/api/chat` (`parseOllama`: messages, tools, allow-listed options), body limit | CWE-20, CWE-770 |
| Runaway loop | Calls, tokens, width and expiry checked on every call; owner can revoke at once (410 afterwards) | NIST AC-6, CWE-770 |
| Trust bypass | Grant floor is the stricter of the request and the owner key's level; node choice and every model call use it | NIST AC-4 |
| Deleted or over-quota owner | Owner key looked up per call; missing key ends the grant (410); `enforce` applies rate and quota | CWE-636 |
| State exhaustion | At most 256 live grants, 8 per key; ended grants pruned | CWE-770 |
| Leaks in logs | Grant ids and counts only; prompts and answers are never logged | CWE-532 |

Standards: NIST SP 800-218 PW.1/PW.5; SP 800-53 AC-3, AC-4, AC-6; OWASP API1/API4. Not a formal compliance assessment.

## 4. How to use it

1. Set `GATEWAY_FOREMAN=on` and restart the gateway ([nexus-fabric settings](../configuration/nexus-fabric.md)).
2. Attach a tools node (`role: tools`, ADR-037) and approve it.
3. Create a grant:
   `curl -s -H "Authorization: Bearer $KEY" -d '{"model":"qwen2.5-coder:7b","max_calls":50,"width":2}' $GW/v1/foreman/grants`
4. The node receives `run_grant` and calls `POST /v1/node/model_call` on the node listener with its session token.
   Until part 2 ships, no shipped node acts on `run_grant` (older nodes ignore unknown commands).
5. Watch usage with `GET /v1/foreman/grants/{id}`; stop with `DELETE`.

## 5. Dependencies

Go standard library only. No new module.

## 6. Limitations and known risks

* Grants live in memory: a gateway restart ends them (fail closed). Shared (Redis) mode keeps them per replica.
* No project binding yet: a grant does not pin a project version (TN-1 lists it). Planned with part 2.
* The node's own loop (part 2) and model-node pairing by the tools node's shard are next.

## 7. Troubleshooting

| Error | Meaning |
|---|---|
| 404 on `/v1/foreman/grants` | `GATEWAY_FOREMAN` is off or the node listener is not configured |
| 503 `no_capacity` | No approved tools node at the grant's trust level is online |
| 410 `grant_ended` | Revoked, expired, or the owner key was deleted |
| 429 `budget_exhausted` / `concurrency_limit` | Calls or tokens spent / `width` calls already running |

## 8. Test evidence

`foreman_test.go`: grant command to the tools node, routed model call, another node refused, six hostile bodies,
budget exhaustion, usage view, other user's key refused, seven bad create requests, trust floor with no eligible node,
revoke (410 and `run_grant_revoke`), off by default. Archived run: `HistoryTest/runs/2026-12-05_200400Z_gateway_717cc2f` (full gateway suite and `go vet`, pass).
