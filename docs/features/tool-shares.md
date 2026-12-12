# Tool shares: lend your own tools to a project's agent runs (N6, opt-in)

Status: gateway side built 2026-12-08, off by default (`GATEWAY_TOOL_SHARES=on`). The connector (the app that runs
the shared tools) is the desktop redesign's Phase 10 in nexus-engine / NEXUS Desktop; the IDE and VS Code extension
follow. Design: [nexus-engine integration design section 6.2](nexus-engine-integration-design.md) (Mode 2, phase N6).

## 1. Overview

A project member (the **sharer**) picks some tools of their own coding agent, for example MCP servers on their own
computer, and shares them into a project. Agent runs of that project's members can then call those tools. The tools
never leave the sharer's computer: the gateway only queues calls for the sharer's app, which runs them locally (after
asking the sharer where the sharer's own rules say so) and posts the result back.

This adds the run tool kind **`peer`**. A shared tool appears to the model as `peer_<share>__<server>__<tool>`
(display name `<share>.<server>.<tool>`; model tool names cannot hold dots).

## 2. How it works

```mermaid
sequenceDiagram
  participant A as Sharer's app (connector)
  participant G as Gateway
  participant R as Agent run (member B)
  A->>G: POST /v1/tool-shares {project_id, name, tools[], ttl_s}
  G-->>A: 201 {id: shr_..., tools[]}
  loop heartbeat
    A->>G: GET /v1/tool-shares/{id}/calls?wait_s=25
  end
  R->>G: POST /v1/agents/runs {..., tool_shares: [shr_...]}
  Note over R,G: model proposes peer_ann__notes__find
  G->>G: run owner approval (write / destructive / guardrail)
  G-->>A: poll answer: {id: shc_..., tool, level, arguments, arguments_sha256, run_id, caller_key_id, ask_owner}
  A->>A: sharer's rules / approval, run the tool locally
  A->>G: POST /v1/tool-shares/{id}/calls/{call_id} {result, is_error?, denied?}
  G-->>R: tool message {untrusted: true, source: "tool_share", result}
```

Routes (all need a key; 404 while `GATEWAY_TOOL_SHARES` is off):

| Method | Path | Who | What |
|---|---|---|---|
| `POST` | `/v1/tool-shares` | project editor or owner | Create a share `{project_id, name, tools:[{server, tool, level?, description?, parameters?}], ttl_s?}`; 201 |
| `GET` | `/v1/tool-shares` | key | Live shares this key owns or whose project it can access |
| `GET` | `/v1/tool-shares/{id}` | sharer or project member | One share (the sharer also sees `calls`, `last_poll_at`) |
| `DELETE` | `/v1/tool-shares/{id}` | sharer | Stop: waiting calls are answered `share_ended` |
| `GET` | `/v1/tool-shares/{id}/calls?wait_s=0..30` | sharer | Long poll for the next call (default 25 s); also the heartbeat |
| `POST` | `/v1/tool-shares/{id}/calls/{call_id}` | sharer | Answer `{result (text or JSON), is_error?, denied?}` |

Agent runs: `POST /v1/agents/runs` takes `tool_shares: ["shr_..."]` (1 to 4 shares of the run's own project). The run
record shows `tool_shares`; `GET /v1/agents/runs/{id}/tools` lists each shared tool with `access: "peer"`,
`peer_level` and `approval` (`sharer` for readonly tools, `required` for write and destructive ones).

Field rules: share `name` `^[a-z][a-z0-9_]{0,15}$`; `server` and `tool` `^[a-z][a-z0-9_]{0,23}$`; the whole model
name must fit 64 characters; `level` is `readonly` (default), `write` or `destructive`; `description` up to 1 KiB
(control characters dropped); `parameters` a JSON schema object up to 16 KiB; `ttl_s` 60 to 28800 (default 7200).

Refusal codes the model sees: `share_ended` (share stopped, expired, idle or its owner left the project),
`share_busy` (4 calls already queued), `share_timeout` (no answer in 5 minutes), `share_denied` (the sharer said no),
`approval_rejected` / `approval_timeout` (the run owner said no or did not answer).

## 3. How it is secure

Threats: a model (untrusted) trying to reach tools it was not given; a member of another project reaching a share; a
sharer's machine sending instructions back in a result; a stale share left open; resource exhaustion.

- **Opt-in** (`GATEWAY_TOOL_SHARES`, default off; NIST CM-7). Off answers 404 and runs refuse `tool_shares`.
- **Who may share**: editor role in the project (NIST AC-3). **Who may call**: keys with access to the share's
  project, checked at run start and again at every call; a share of another project is "unknown" (CWE-639). Ids of
  shares a key cannot see answer 404, never 403 (CWE-203).
- **Owner still a member**: a share ends at the next touch when its owner loses access to the project (CWE-613).
- **Two consents** for anything but read-only: write and destructive tools (and calls the run's guardrail flags) wait
  for the run owner's approval in the gateway first; the call record then carries `ask_owner: true` and the sharer's
  app applies the sharer's own rules (OWASP LLM06). The level is the sharer's word, never the tool's own annotation.
- **Untrusted results**: every result is wrapped as data (`untrusted: true`, `source: "tool_share"`, a note), and the
  run is marked `web_content`, so nothing more in that run is approved automatically (OWASP LLM01).
- **Bounded** (CWE-400, CWE-770, NIST SC-5): 2 shares per key, 256 per gateway, 32 tools per share, 4 queued calls per
  share, 64 KiB arguments, 48 KiB results, 5 minutes per call, a share ends 60 s after its last poll or at its ttl
  (max 8 h), 4 shares per run.
- **Strict input** (CWE-20, CWE-74): ids `shr_`/`shc_` + 16 hex, names from the patterns above, unknown fields
  refused, a path pattern decides every route.
- **Audit** (NIST AU-2, AU-3): share created/ended; per call the run id, caller key id, share id, tool, the first 16
  hex of the argument SHA-256, outcome and size. Never arguments or results (CWE-532).
- **Outbound only** for the sharer's app: it dials the gateway like a node and needs no open port.
- Guardrail (`GATEWAY_AGENT_GUARDRAIL=on`): shared tools count as `readonly`, `write` or `destructive` by their level.

## 4. How to use it

1. Operator: `GATEWAY_TOOL_SHARES=on` (and agent runs on, as usual).
2. Sharer's app (editor of project P):
   ```bash
   curl -sS -X POST "$GW/v1/tool-shares" -H "Authorization: Bearer $KEY" -H 'content-type: application/json' \
     -d '{"project_id":"'"$P"'","name":"ann","tools":[{"server":"notes","tool":"find","description":"Find notes"}]}'
   # then loop: GET $GW/v1/tool-shares/$SHR/calls?wait_s=25 and answer each call
   curl -sS -X POST "$GW/v1/tool-shares/$SHR/calls/$CALL" -H "Authorization: Bearer $KEY" \
     -H 'content-type: application/json' -d '{"result":"3 notes match"}'
   ```
3. A member's run: add `"tool_shares": ["shr_..."]` to `POST /v1/agents/runs`.
4. Stop: `DELETE /v1/tool-shares/$SHR` (or close the app; the share ends after 60 s without a poll).

## 5. Dependencies

Go standard library only. No new third-party packages (nothing to CVE-check).

## 6. Limitations and known risks

- Shares live in memory: a gateway restart ends them (the app creates a new one). Several gateway replicas do not
  share them; use one replica or sticky routing for the share routes.
- The sharer sees the run's arguments for each call (needed to run it); share only into projects you trust.
- The gateway cannot see what the sharer's tool really does; the level is the sharer's statement.
- Mode 3 (direct pairing without a gateway, phase N11) is not built.

## 7. Troubleshooting

| Symptom | Cause / fix |
|---|---|
| 404 on `/v1/tool-shares` | `GATEWAY_TOOL_SHARES` is off |
| 403 `forbidden` on create | the key is a viewer; sharing needs the editor role |
| 409 `share_exists` | the key already shares under that name in this project; stop it or pick another name |
| 429 `share_limit` | 2 shares per key (or 256 per gateway) |
| run start 404 `unknown_tool_share` | the share ended, is of another project, or the key cannot see it |
| model gets `share_ended` | the app stopped polling for 60 s, the ttl passed, or the sharer pressed Stop |

## 8. Test evidence

- `P2P-AI-Gateways/Go/internal/gateway/tool_share_test.go` (off switch, create rules, visibility, run calls with
  approvals and a denial, stopped and ended shares, idle end); run [HistoryTest/runs/2026-12-08_201610Z_gateway_7fe9c03](../../HistoryTest/runs/2026-12-08_201610Z_gateway_7fe9c03) (pass).
- PC check for the single PC pass: NEXUS Desktop Phase 10 sharing a real MCP tool into a project, and a second
  machine's run calling it (nexus-engine `docs/qa/single-pc-pass-2026-12.md`, NR section).
