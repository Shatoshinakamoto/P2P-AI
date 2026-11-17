# Toolkit orchestration (experimental additions to the toolkit registry)

Helpers that let models and dashboards see and plan tool use: the `orchestration` toolkit (`environments`), symbol lookup in
the context pool (`context_symbols`), tool-call statistics (`GET /v1/toolkits/stats`), an `os` tag in the toolkit registry, and
planned OS-specific toolkits. Background: [ADR-019](../DECISIONS.md), [files/mcp-toolkits.md](../files/mcp-toolkits.md),
[context-pool.md](context-pool.md).

## 1. Overview

A dev image can bundle more than one operating-system environment (the sandbox images are Debian, Ubuntu and UBI today; a
optional Windows VM of the "with Windows" volunteer release has a Windows runner, see
[volunteer-windows-vm.md](volunteer-windows-vm.md)). A model that does not know which environments exist cannot choose where work should run, and an
operator has no single place to see which tools are used, fail or are refused. This page covers four small pieces:

| Piece | What it gives |
|---|---|
| `environments` tool (toolkit `orchestration` 0.1.0, gateway kind, read) | The OS environments the network offers right now: OS family, distribution, version, architecture, image, languages, bundled toolkits and how many nodes have each |
| `context_symbols` tool (toolkit `context-pool` 0.3.0) | Find definitions (functions, types, classes) by name across the whole project, from the pool's definition lists |
| `GET /v1/toolkits/stats` (admin) | Per tool: calls, ok, tool errors, refusals, approvals, time; plus the last 100 calls (time, tool, outcome, ms, source) |
| Registry `os` tag and planned toolkits | Each manifest may list the OS environments it is meant for; `os-linux` and `os-windows` were recorded as `planned` (`os-linux` is built, and has Windows builds since 0.2.0, 2026-11-12; `os-windows` 0.1.0 is built since 2026-11-12); structured test results shipped inside `run_tests` |

## 2. How it works

- `environments` reads the capability records the nodes report ([peer-capabilities](peer-capabilities.md)), keeps nodes that are in
  service and whose trust level meets the run's required level, groups nodes with an identical environment, and returns
  `{id, os, image, languages, toolkits, nodes}`. When a run has the tool, the system note adds one sentence telling the model to
  call it before choosing where work should run. Since 2026-11-11 the answer also carries `current` (the environment
  where this project's commands and tests run: the sandbox runner next to the node that holds the copy),
  `other_environments`, `single_environment` (true when there is no other) and a one-sentence `note`, so a model knows
  when it cannot test on another system. A run that can run code gets the same facts in its system note without
  calling the tool ([agent-runs.md](agent-runs.md), "Where the code runs").
- `context_symbols` takes `name` (substring, case-insensitive; `exact` for equality), optional `kind`, `path_prefix` and
  `max_results` (1-50, default 20) and returns `{path, line, kind, name}`; exact matches first, then prefix, then substring.
  Entries of files that changed since the build are dropped, so a stale line number is never served as current.
- Every tool call, whether through the project tool route, an agent run or an MCP session, passes `execWorkspaceTool`, which
  updates the counters (`tool_stats.go`). Approvals are counted where a write call waits for its decision.
- The `os` key of a manifest lists values from `linux, windows, darwin, freebsd, debian, ubuntu, rhel, alpine` (at most 8);
  absent means any. It documents which sandbox environments ship the toolkit; a test validates it.

### Stats document

```json
{"object":"toolkit.stats","since":1762730000,"totals":{"calls":12,"tool_errors":1,"refused":0},
 "tools":[{"tool":"context_search","toolkit":"context-pool","kind":"gateway","calls":9,"ok":9,"tool_errors":0,"refused":0,
           "approvals":{"approved":0,"rejected":0,"expired":0},"total_ms":41,"avg_ms":4,"max_ms":11,"last_at":1762730500}],
 "recent":[{"at":1762730500,"tool":"context_search","outcome":"ok","ms":3,"source":"agent_run"}]}
```

`outcome` is `ok`, `tool_error` (the tool ran and failed) or `refused` (the gateway refused or the runner failed). `source` is
`api`, `agent_run` or `mcp`. The counters are in memory and restart with the gateway; a dashboard keeps its own history.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Node names, peer ids or endpoints leak to a model | `environments` shows only the environment and a node count | CWE-200 |
| A model is told about environments the run may not use | Only nodes whose trust level meets the run's level are counted | NIST AC-4, SC-24 |
| Self-reported data is believed | Answer carries `verification: self_reported` and `untrusted: true`; it never widens what a tool may do | OWASP LLM01 |
| Statistics leak project data | Counters and timings only: no arguments, results, paths, project or key ids; admin key required | CWE-532, NIST AC-6 |
| Unbounded memory | Tool names come from the compiled table; the recent list is a ring of 100; environments, toolkits and languages are capped | CWE-400, CWE-770 |
| Stale line numbers | `context_symbols` drops entries whose file digest changed | NIST SI-12 |
| Hostile arguments | Types, lengths and ranges are allow-listed; the path prefix is a canonical workspace path | CWE-20, CWE-22 |

## 4. How to use it

The `orchestration` toolkit is experimental and off by default: set `GATEWAY_ORCHESTRATION_TOOLS=true` (needs
`GATEWAY_WORKSPACE_TOOLS` for runs and MCP). `context_symbols` needs `GATEWAY_CONTEXT_POOL`; the statistics route is always on.

```
# what environments exist (as a tool in an agent run)
curl -sS -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' "$GW/v1/agents/runs" \
  -d '{"project_id":"'"$PID"'","model":"llama3.2:1b","tools":["environments","context_symbols","context_search"],"messages":[{"role":"user","content":"Where is Authenticate defined?"}]}'
# statistics for a dashboard
curl -sS -H "Authorization: Bearer $ADMIN" "$GW/v1/toolkits/stats"
```

## 5. Dependencies

Go standard library only; no new third-party code. CVE check: nothing added; `govulncheck` is left to the batched PC pass
(the cloud cannot reach the vulnerability database).

## 6. Limitations and known risks

- `environments` reports what nodes say about themselves; a node can lie. Routing still enforces trust levels.
- Agent runs can call sandbox-kind tools since 2026-11-10 (approval policy in [agent-runs.md](agent-runs.md#sandbox-tools-in-runs-t4-policy)); the planned OS toolkits still need runners. MCP sessions can call them only when opened with `?access=exec` under `GATEWAY_MCP_EXEC`, with the same per-call approval ([remote-mcp-endpoint.md](remote-mcp-endpoint.md#exec-sessions-sandbox-tools-with-approvals)).
- `os-linux` is implemented (`os_linux_tools.go`: `os_info`, `packages_list`, `disk_usage`, `processes`, `toolchains`, fixed read-only scripts in the sandbox runner). Version 0.2.0 (2026-11-12) adds a fixed Windows PowerShell build of each for a project copy on the Windows VM's runner (`os_windows_tools.go`). `os-windows` 0.1.0 (2026-11-12) adds the Windows-only `services_status` and `event_log_tail` (`os_windows_tools.go`), which run only on a Windows copy.
- Statistics are per gateway process and reset on restart.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| 400 `unknown_tool` for `environments` | `GATEWAY_ORCHESTRATION_TOOLS` is not true on this gateway |
| `environments` returns an empty list | No node in service reports a capability record at the run's trust level; see `GET /v1/peers/capabilities` |
| `context_symbols` returns nothing | The pool is off or not built, or the name is not in the line-pattern definition lists (Go, Python, JS/TS, Rust); try `context_search` |
| `GET /v1/toolkits/stats` answers 401/403 | It needs an admin key |

## `suggest_tools` (orchestration 0.2.0)

`suggest_tools {task}` (task up to 500 bytes) ranks the tools the caller could use against a short task description by word match (name words count 3, description words 1) and returns up to 5 with toolkit, access class, approval rule and the matched words. It runs nothing. Toolkits switched off on the gateway, sandbox tools without the exec policy for the key, and kinds that agent runs cannot use are left out, so it never points at a tool the caller could not call (AC-3). The task text is not echoed; the answer is marked untrusted. It is a hint, not a planner. On with `GATEWAY_ORCHESTRATION_TOOLS`. Test: `TestOrchestrationSuggestTools`.

## `plan_step` and `time_now` (orchestration 0.3.0)

Two small read tools, proposed in [tool-capability-plan.md](tool-capability-plan.md) after the public MCP reference
servers "Sequential Thinking" and "Time" and written here from scratch (`orchestration_plan_tools.go`). Both need
`GATEWAY_ORCHESTRATION_TOOLS=true`, the viewer role, and no approval.

**`plan_step {step, total, thought, done?}`** is a scratchpad for a numbered plan, one call per step (`step` and
`total` 1 to 20, `thought` up to 1000 bytes). Small models follow a plan they wrote down better than one they only
"thought". It keeps no state: the plan lives in the run's own messages. The answer is
`{"object": "orchestration.plan_step", "step": 1, "total": 3, "remaining": 2, "next": "Now carry out this step with one tool call. ..."}`;
on the last step (or `done: true`) `next` asks for the final answer.

**`time_now {timezone?}`** returns the gateway's clock: `utc` (RFC 3339), `date`, `weekday`, `unix`, and with an IANA
`timezone` such as `Europe/Berlin` a `local` object (`time`, `date`, `weekday`, `utc_offset_minutes`). A model has no
clock, so dates in changelogs or file names are otherwise guessed.

How they are secure:

| Threat | Control |
|---|---|
| A tool result used to smuggle instructions (OWASP LLM01) | `plan_step` never repeats the model's text; its `next` sentence is fixed gateway text |
| Path traversal through the zone name (CWE-22; the standard library resolves zone names as paths in the zone database) | the name must match a strict pattern (letters, digits, `_ + -`, at most three `/`-separated parts, no dots or backslashes) before it is looked up |
| Dependence on host files | the IANA database is embedded (`time/tzdata`, standard library, about 450 KiB), so minimal images behave the same |
| Planning loops, oversized input (CWE-770) | at most 20 steps, 1000 bytes per step; each call counts against the run's tool-call limits |
| Data exposure (CWE-200) | neither tool reads the project, a node or the network; the clock is already in every HTTP `Date` header |

Use in a run: `"tools": ["plan_step", "time_now", "read_file", ...]`. Direct call:
`POST /v1/projects/{id}/workspace/tools/time_now` with `{"arguments": {"timezone": "Asia/Tokyo"}}`.

Limits: `plan_step` cannot force a model to follow its plan, and a model can still skip it. `time_now` is the gateway's
clock; if that clock is wrong, so is the answer. Troubleshooting: `invalid_argument` "unknown time zone" means the name
is well formed but not an IANA zone; "step is larger than total" means the model should raise `total` or finish.
