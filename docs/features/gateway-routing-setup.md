# Gateway routing setup: combos, pool picker, decision model and NEXUS inject relay (ADR-039 M9/M10)

Built 2026-12-07 on branch `claude/project-thread-bfm2wz`. Plan: [multi-upstream-dev-orchestrators-plan.md](multi-upstream-dev-orchestrators-plan.md)
Part G (phases M9 and M10). The IDE Routing pages are IDE work (M7/M12) and not part of this change.

## 1. Overview

An owner (typically of a Dev-Orchestrator, but any Go gateway works) can describe **combos**: named, ordered lists of
models with fallback, tier limits, budgets and tool-output compression. Clients ask for `model: "combo:<name>"`, or
`model: "combo:auto"` to let the gateway pick a combo. There are two setups in one file:

* `ollama`: combos served by nodes of the Ollama pool (9router-style combos).
* `nexus`: combos served by NEXUS nodes, plus the Nexus-only request field `nexus_inject` and the **mid-prompt
  injection relay** (a client adds a message while the answer is still streaming).

`combo:auto` uses the **pool picker**: rules (tools present, prompt size), `nexus-first`, or a small **local decision
model** (M10, choice O8: `pjev-2b` by default) that reads option-letter probabilities from a loopback Ollama and falls
back to the rules below a confidence line.

Without `GATEWAY_ROUTING_SETUP_FILE` nothing changes: `combo:` models answer `model_not_found` like any unknown model.

## 2. How it works

```mermaid
flowchart LR
  C[client: model combo:x or combo:auto] --> R{resolveCombos}
  R -->|auto| P[pool picker: rules / nexus-first / decision model]
  P --> CH[chain of combos]
  R --> CH
  CH --> M[for each model in the combo]
  M --> K{key may use model? budget left?}
  K -->|no| M
  K -->|yes| I[normal infer with routeFilter: pool + tiers]
  I -->|refused, 502/504/404, 503 no capacity before first byte| M
  I -->|first byte sent| D[answer + X-P2P-Combo headers]
```

* `routing_setup.go`: file format, validation (closed shape, 64 KiB), atomic swap, admin routes
  `GET|PUT /v1/admin/routing/setup` and `POST /v1/admin/routing/setup/check`.
* `routing_combos.go`: tiers (`own`, `slot`, `standby` from the node's enrollment and upstream state), pool filter,
  combo fallback, budgets, dry run `POST /v1/admin/routing/dry-run`.
* `routing_rtk.go`: RTK compression of `tool` and `system` messages (ANSI strip, repeated lines collapsed, earlier
  identical blocks replaced by a reference, the middle of long output cut). The answer carries `X-P2P-RTK-Saved`.
* `routing_decider.go`: decision model client (loopback only, no proxy, no redirects, `num_predict: 1`, temperature 0,
  `logprobs` with `top_logprobs: 20`); the answer letter must hold at least half of the probability mass and the
  normalised winner must reach `confidence` (default 0.9), else the rules decide.
* `routing_inject.go` (gateway) and `P2P-AI-Nodes/Go/internal/node/nexus_inject.go` (node): the injection relay.

**Fallback** happens only before the first byte reaches the client: on `model_not_found`, 502, 504 and 503 other than
`overloaded`. After the first token the answer is never switched to another model.

**Tiers only narrow**: a combo listing `tiers: ["own"]` never reaches slot or standby nodes; the pool filter runs after
the gateway's own trust, licence and model filters, so a combo can never widen who serves a request.

### Injection relay

1. A streamed request to a `nexus` combo with `"nexus_inject": true`, when the setup has `nexus.inject_relay` on, opens
   a relay session (128-bit CSPRNG id, bound to the key). The id comes back in `X-P2P-Nexus-Session` and the path in
   `X-P2P-Nexus-Inject-Url`, before the first byte.
2. The try goes only to attached nodes whose engine is `nexus-proxy` and that advertise `inject_relay_v1`. The node
   adds `nexus_inject: true` to its NEXUS proxy call, reads the proxy's `nexus_session` and `nexus_inject_mode`
   (`native` or `restart`), and sends an `inject_ready` event to the gateway.
3. `POST /v1/nexus/sessions/{id}/inject` with `{"content": "...", "as": "user|context|tool_result", "when":
   "now|after_answer", "extend_tokens": 0..8192}` from the **same key** makes the gateway send a signed `inject_job`
   command to that node; the node passes it to `POST /api/nexus/sessions/{sid}/inject` on its own proxy. Answer:
   `202 {"mode": ..., "queued": ..., "when": ...}`.
4. A `restart`-mode stream (an Ollama model behind the proxy: cancel and re-prompt) accepts injects only with
   `nexus.allow_restart`; otherwise `409 restart_not_allowed`. Before `inject_ready`: `409 not_ready`. The session
   ends with the answer or after 4 hours.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| A combo widens who may serve a request | Pool and tier filters run after every existing filter and can only remove nodes; an empty result is `503 no_capacity` (no provisioning) | NIST AC-4, CWE-863 |
| A key limited to some models reaches others through a combo | Every model of the combo is checked with the key's model scope; skipped if not allowed | CWE-639 |
| Combo abuse / runaway cost | Per-combo requests per minute and tokens per hour budgets (`429` when spent) | CWE-770, NIST SC-5 |
| Malformed or hostile setup file | Closed JSON shape (unknown fields refused), 64 KiB, allow-listed names (`^[a-z0-9][a-z0-9-]{0,31}$`) and model names, bounded counts; a broken file stops the gateway at start; PUT writes 0600 atomically | CWE-20, CWE-732 |
| Decision model used as an SSRF hop | URL must be http(s) on loopback with no path; no proxy, no redirects, bounded timeout and body | CWE-918 |
| Decision model output steering routing | Only option letters count; the answer must name a combo already in the setup; low confidence falls back to rules | CWE-20 |
| Guessing or stealing an inject session | 128-bit CSPRNG ids; unknown, ended, malformed and other keys' ids all get the same 404 | CWE-330, CWE-639, CWE-204 |
| Injecting into another upstream's job | The inject goes by signed command only to the node and job bound to the session; the node keys jobs by upstream | NIST AC-4, SC-8 |
| Oversized or endless injects | Content 1..32 KiB UTF-8, `extend_tokens` ≤ 8192, 64 injects per session, 1024 open sessions | CWE-400 |
| Prompt content in logs | Inject content and compressed tool output are never logged | CWE-532 |
| Unlabelled restart of the model's answer | Restart mode needs the owner's `allow_restart` | ASVS V1.1 |

## 4. How to use it

1. Write a setup file (see [configuration/gateway-routing-setup.md](../configuration/gateway-routing-setup.md)) and set
   `GATEWAY_ROUTING_SETUP_FILE` to its path, or start with the env set and an absent file and `PUT` the setup later.
2. Check a setup without saving it:
   `curl -sS -H "Authorization: Bearer $ADMIN_KEY" --data-binary @routing.json https://gw/v1/admin/routing/setup/check`
3. Save it: `curl -sS -X PUT -H "Authorization: Bearer $ADMIN_KEY" --data-binary @routing.json https://gw/v1/admin/routing/setup`
4. See what `combo:auto` would do for a request without running it:
   `curl -sS -H "Authorization: Bearer $ADMIN_KEY" -d '{"model":"combo:auto","messages":[{"role":"user","content":"hi"}]}' https://gw/v1/admin/routing/dry-run`
5. Use it: `{"model": "combo:coding", "messages": [...]}` on `/v1/chat/completions`.
6. Injection: stream a request to a nexus combo with `"nexus_inject": true`, read `X-P2P-Nexus-Session`, then POST to
   the inject URL with the same API key.

For the decision model, install it into the gateway machine's own Ollama (`ollama pull <model>` after the licence check
noted in the plan, choice O8) and set `picker.mode` to `decision`.

## 5. Dependencies

Go standard library only (gateway and node). The decision model is an optional, owner-installed Ollama model; the
`pjev-2b` model card states Apache-2.0 weights (checked 2026-12-07 on the model's Hugging Face card). No new Go modules.

## 6. Limitations and known risks

* Tier detection relies on the gateway's view of enrollment and upstream state; a node that lies about being standby
  can only lower its own use.
* RTK changes what the model sees in tool output (the middle of very long output is cut). It is per combo and off by
  default.
* The decision model costs one short local call per `combo:auto` request (bounded by `timeout_ms`).
* Only attached (outbound) NEXUS nodes can relay injects; directly addressed nodes do not.
* IDE Routing pages (M7/M12) are not built here.

## 7. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| `model_not_found` for `combo:x` | No setup file, or no combo named `x` in it |
| Gateway does not start, error names the routing setup | The file is broken; fix it or run `/check` from another gateway |
| `503 no_capacity` on a combo | No node of the combo's pool and tiers serves its models |
| `429` with code `combo_budget` | The combo's budget is spent; wait or raise it |
| `combo:auto` ignores the decision model | Dry run shows why (not installed, low confidence, timeout) |
| Inject answers `409 not_ready` | The node has not yet reported `inject_ready`; retry after the first token |
| Inject answers `409 restart_not_allowed` | The stream is in restart mode; set `nexus.allow_restart` if acceptable |
| No `X-P2P-Nexus-Session` header | Not streamed, not a nexus combo, `inject_relay` off, or `nexus_inject` missing |

## 8. Test evidence

* Gateway: `HistoryTest/runs/2026-12-07_072920Z_gateway_df0a588` (vet + whole gateway, pass).
* Go node: `HistoryTest/runs/2026-12-07_073135Z_node-go_df0a588` (vet + whole node, pass).
* After merging main (PRs 667, 668): `HistoryTest/runs/2026-12-07_073537Z_gateway_58e4b06`, `HistoryTest/runs/2026-12-07_073811Z_node-go_58e4b06` (both pass).
* After merging main with PRs 671-674: `HistoryTest/runs/2026-12-07_075532Z_gateway_320219c`, `HistoryTest/runs/2026-12-07_075811Z_node-go_320219c` (both pass).
