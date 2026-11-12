# Tool bundles for agent runs (`bundle`)

Added 2026-11-12. Go gateway. Step 7 of [node-net-compose-desktop-design.md](node-net-compose-desktop-design.md)
(bundles; kept notes per environment come later).

## 1. Overview

An agent run lists the tools a model may use, at most 16. Picking those 16 out of almost 60 tools is hard for a
person and easy to get wrong for a client: a run that edits code but has no test tool, or a server run without
`session_close`. A **bundle** is a fixed, named set of tools for one kind of work, with a short usage note for the
model. A run names `"bundle": "dev-core"` instead of listing the tools.

| Bundle | Version | For | Tools |
|---|---|---|---|
| `dev-core` | 0.1.0 | Edit, run and test code in the sandbox | `read_file`, `list_files`, `search_text`, `find_definition`, `write_file`, `replace_in_file`, `apply_patch`, `run_tests`, `run_python`, `run_command`, `diagnostics`, `lookup_docs`, `git_status`, `git_diff`, `workspace_snapshot`, `workspace_restore` |
| `dev-services` | 0.1.0 | Run servers, REPLs and watch builds, and test them | `read_file`, `list_files`, `search_text`, `write_file`, `replace_in_file`, `run_command`, `run_tests`, `diagnostics`, `process_start`, `process_read`, `process_write`, `process_stop`, `process_list`, `session_close` |
| `dev-multi-os` | 0.1.0 | Work in the operating-system environments the network offers | `environments`, `os_info`, `toolchains`, `packages_list`, `read_file`, `list_files`, `search_text`, `write_file`, `replace_in_file`, `run_command`, `run_tests`, `run_python`, `diagnostics`, `git_status`, `git_diff`, `suggest_tools` |
| `review` | 0.1.0 | Read and review a project without changing it | `read_file`, `list_files`, `find_files`, `search_text`, `find_definition`, `context_search`, `context_outline`, `workspace_diff`, `git_status`, `git_diff`, `git_log`, `git_show`, `git_blame`, `diagnostics`, `lookup_docs` |

## 2. How it works

1. `POST /v1/agents/runs` with `"bundle": "<name>"` (and optionally `tools`).
2. The gateway looks the name up in its table (`tool_bundles.go`) and checks each of the bundle's tools for this key
   and this project with the same rules as a tool named in `tools`. A tool the key cannot use is **left out**, with
   one of these reasons:

   | Reason | Meaning |
   |---|---|
   | `off_on_gateway` | its toolkit is switched off here (for example `GATEWAY_SHELL_SESSIONS`, `GATEWAY_CONTEXT_POOL`) |
   | `exec_not_allowed` | it runs in the sandbox and `GATEWAY_EXEC` does not cover the key |
   | `net_not_allowed` | it reads the internet and `GATEWAY_NET_TOOLS` does not cover the key |
   | `needs_editor` | it writes or runs code and the key is only a viewer of the project |
   | `not_for_runs` | its kind has no run policy (none of the bundled tools today) |

3. The run gets the bundle's usable tools first, then the tools of `tools` that the bundle does not name; together at
   most 16. If no tool of the bundle is usable, the run is refused (`403 bundle_unavailable`).
4. The bundle's note is added to the run's system note. A run with `process_start` (bundle or not) also gets a short
   note on how long-running programs work (read with `next_offset` and `wait_ms`, close the session when done).
5. The run view shows `bundle: {name, version, skipped: [{tool, reason}]}`; the run's `tools` list is the expanded
   list, so `GET /v1/agents/runs/{id}/tools` shows the policy of each tool as before.

`GET /v1/agents/bundles` lists every bundle with `tools`, `available` (what this key could use on this gateway) and
`skipped`. The project role is checked when a run starts, so tools that need the editor role show as available there.

## 3. How it is secure

| Threat | Control | Standard |
|---|---|---|
| A bundle gives a key a tool it could not name itself | every tool passes the gateway's gate, the run-kind rule, `GATEWAY_EXEC`, `GATEWAY_NET_TOOLS` and the editor role; then the same checks as any run tool; every call is still checked and approved as before | NIST AC-3, AC-6, CM-7; OWASP LLM06 |
| A crafted bundle name | allow-list `[a-z0-9-]{1,32}` against a fixed table; unknown names get a fixed 400 that does not echo long input | CWE-20, CWE-117 |
| The note steers the model wrongly | notes are fixed gateway text; they guide, they do not grant; the tool policy is the control | OWASP LLM01 |
| A client cannot tell why a tool is missing | the run view and the listing name each skipped tool with a fixed reason code | NIST AU-3 |

Formal compliance needs an assessment; these are the controls applied.

## 4. How to use it

```bash
# Which bundles can this key use here?
curl -sS -H "Authorization: Bearer $KEY" "$GW/v1/agents/bundles"

# A run with the dev-core bundle and one more tool
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" "$GW/v1/agents/runs" -d '{
  "project_id": "'"$PID"'", "model": "qwen2.5-coder:7b", "bundle": "dev-core", "tools": ["stat_file"],
  "messages": [{"role": "user", "content": "Fix the failing test in tests/test_calc.py"}]}'
```

Settings that decide what a bundle can offer: `GATEWAY_WORKSPACE_TOOLS` and `GATEWAY_AGENT_RUNS` (needed for any
run tool), `GATEWAY_EXEC` (sandbox tools), `GATEWAY_SHELL_SESSIONS` (`dev-services` process tools),
`GATEWAY_CONTEXT_POOL` (`review` context tools), `GATEWAY_NET_TOOLS` (internet tools).

## 5. Dependencies

None added: Go standard library only. CVE check 2026-11-12: `govulncheck` on P2P-AI-Gateways/Go with Go 1.27.4
(section 8).

## 6. Limitations and known risks

- Go gateway only; agent runs only (not MCP sessions, not Autopilot missions, which pick their own tools, and not the
  inline tool use of chat completions).
- The table is fixed in the gateway; operators cannot add bundles yet.
- **Kept notes per environment** (what a run learned about an image, given to the next run there) are not built yet.
- Windows and macOS environments do not exist yet (Linux runner only), so `dev-multi-os` covers the Linux images the
  network offers and tells the model to say so when only one exists.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `400 unknown_bundle` | the name is not in the table | `GET /v1/agents/bundles` lists the names |
| `400` "the bundle and tools together name more than 16 tools" | `tools` adds too many | name fewer extra tools |
| `403 bundle_unavailable` | no tool of the bundle is usable for this key here | see `skipped` in the listing; turn on the switch or use another bundle |
| A tool is missing from the run | it was skipped | the run's `bundle.skipped` names the reason |

## 8. Test evidence

- Whole Go gateway module (`go vet`, `GOOS=windows go vet`, `go test ./... -race`, incl. `TestToolBundle*`), cloud,
  commit `29debf4`: [2026-11-12_024144Z_tool-bundles_29debf4](../../HistoryTest/runs/2026-11-12_024144Z_tool-bundles_29debf4/RUN.md) (pass).
- `govulncheck` (Go 1.27.4), no vulnerabilities found:
  [2026-11-12_024314Z_tool-bundles_29debf4](../../HistoryTest/runs/2026-11-12_024314Z_tool-bundles_29debf4/RUN.md).
- A real-model agent run with a bundle (PC): pending.
