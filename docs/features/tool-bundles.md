# Tool bundles for agent runs (`bundle`)

Added 2026-11-12 (`desktop-commander` later the same day). Go gateway. Step 7 of [node-net-compose-desktop-design.md](node-net-compose-desktop-design.md)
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
| `dev-multi-os` | 0.2.0 | Work in the operating-system environments the network offers | `environments`, `os_info`, `toolchains`, `packages_list`, `read_file`, `list_files`, `search_text`, `write_file`, `replace_in_file`, `run_command`, `test_matrix`, `run_python`, `diagnostics`, `git_status`, `git_diff`, `suggest_tools` (0.2.0, 2026-11-12: `test_matrix` replaces `run_tests`, which it runs on the copy too; [test-matrix.md](test-matrix.md)) |
| `desktop-commander` | 0.1.0 | Desktop Commander's terminal, process and file tools, in the sandbox (added 2026-11-12) | `read_file`, `list_files`, `stat_file`, `find_files`, `search_text`, `write_file`, `make_directory`, `move_path`, `replace_in_file`, `run_command`, `process_start`, `process_read`, `process_write`, `process_stop`, `process_list`, `session_close` |
| `review` | 0.1.0 | Read and review a project without changing it | `read_file`, `list_files`, `find_files`, `search_text`, `find_definition`, `context_search`, `context_outline`, `workspace_diff`, `git_status`, `git_diff`, `git_log`, `git_show`, `git_blame`, `diagnostics`, `lookup_docs` |
| `browser` | 0.1.0 | Search, read and click through websites, no logins, uploads or downloads (added 2026-12-07 for the chat's Browse mode, PRV-23m A10). Needs `GATEWAY_NET_TOOLS` for the key; every new site and any typed text waits for the run owner ([web-browse.md](web-browse.md)) | `web_search`, `web_fetch`, `web_browse` |

### 1.1 The `desktop-commander` bundle

Requested by Pheonix on 2026-11-12 (Desktop Commander in each environment of the all-in-one volunteer stack). The
[Desktop Commander](https://github.com/wonderwhy-er/DesktopCommanderMCP) MCP server (MIT) gives a model a terminal with
long-running processes, file editing and search on the computer it runs on. This bundle gives a model the same
capabilities from the network's own sandbox tools, so nothing runs on a volunteer's desktop and no third-party package
is added. Its note tells the model which of our tools stands for each Desktop Commander tool, for models that were
taught those names:

| Desktop Commander tool | Tool in this bundle |
|---|---|
| `start_process` | `process_start` |
| `read_process_output` | `process_read` |
| `interact_with_process` | `process_write` |
| `force_terminate`, `kill_process` | `process_stop` |
| `list_sessions` | `process_list` (and `session_close` to end the session) |
| `read_file`, `read_multiple_files` | `read_file` |
| `write_file` | `write_file` |
| `list_directory` | `list_files` |
| `create_directory` | `make_directory` |
| `move_file` | `move_path` |
| `get_file_info` | `stat_file` |
| `edit_block` | `replace_in_file` |
| `start_search` | `find_files` (file names), `search_text` (file contents) |
| one-shot command | `run_command` |

The Desktop Commander names are text in the note, not tool names: a run that lists `start_process` gets
`400 unknown_tool`. Desktop Commander's settings tools (`get_config`, `set_config_value`) and its host process list
(`list_processes`) have no counterpart, on purpose: a run cannot change the sandbox's limits, and the sandbox shows
only its own processes.

The upstream server itself is not bundled in this slice. Version 0.3.1 (published 2026-10-22) resolves to 650 npm
packages, three with install scripts (Desktop Commander, Puppeteer, fsevents), and `npm audit` reported 2 high and
4 moderate advisories on 2026-11-12 (section 5). Since 2026-11-14 it is an opt-in sandbox image
(`desktop-commander-debian12`) with four read-only `dc_*` tools: overrides that clear the moderate advisories,
install scripts off, a lockfile with integrity hashes and the server's tool list pinned
([desktop-commander-upstream.md](desktop-commander-upstream.md)). This bundle stays the default.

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
   | `not_on_windows` | the project's copy is on a Windows runner (`{"os": "windows"}`) and the tool runs Linux commands in the sandbox (every sandbox tool but `run_command`, the process tools and, since 2026-11-12, the five OS tools of `os-linux` 0.2.0, which have a Windows build) |
   | `windows_only` | the tool runs Windows commands and has no Linux build (`os-windows`: `services_status`, `event_log_tail`), and the project's copy is not on a Windows runner |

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
run tool), `GATEWAY_EXEC` (sandbox tools), `GATEWAY_SHELL_SESSIONS` (`dev-services` and `desktop-commander`
process tools),
`GATEWAY_CONTEXT_POOL` (`review` context tools), `GATEWAY_NET_TOOLS` (internet tools).

```bash
# Desktop Commander's tools in the sandbox: start a server, test it, stop it (process tools need
# GATEWAY_SHELL_SESSIONS=true and a GATEWAY_EXEC that covers the key; every process_start and
# process_write waits for the owner's approval)
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" "$GW/v1/agents/runs" -d '{
  "project_id": "'"$PID"'", "model": "qwen2.5-coder:7b", "bundle": "desktop-commander",
  "messages": [{"role": "user", "content": "Start app.py as a server and check that /health answers"}]}'
```

## 5. Dependencies

None added: Go standard library only. CVE check 2026-11-12: `govulncheck` on P2P-AI-Gateways/Go with Go 1.27.4
(section 8).

The upstream Desktop Commander server was checked and **not** added (2026-11-12, `npm audit --package-lock-only` on a
lockfile made with `--ignore-scripts`; [run](../../HistoryTest/runs/2026-11-12_125618Z_desktop-commander_ef683f8/RUN.md)):

| Package | Version | Licence | Result |
|---|---|---|---|
| `@wonderwhy-er/desktop-commander` | 0.3.1 (0.3.2 of 2026-11-10 is under two weeks old) | MIT | high, through `zod`, `glob` and `exceljs` |
| `zod` | in the 0.3.1 tree | MIT | high, [GHSA-mrhx-c7xc-m3w5](https://github.com/advisories/GHSA-mrhx-c7xc-m3w5) (memory exhaustion on oversized collections), fixed in 4.6.6 |
| `glob` | in the 0.3.1 tree | ISC | moderate, [GHSA-3g3m-2fjr-6pw4](https://github.com/advisories/GHSA-3g3m-2fjr-6pw4) |
| `minimatch` | in the 0.3.1 tree | ISC | moderate, [GHSA-g3hv-75wg-m249](https://github.com/advisories/GHSA-g3hv-75wg-m249) |
| `uuid` (through `exceljs`) | in the 0.3.1 tree | MIT | moderate, [GHSA-w5hq-g745-h8pq](https://github.com/advisories/GHSA-w5hq-g745-h8pq) |

## 6. Limitations and known risks

- Go gateway only; agent runs only (not MCP sessions, not Autopilot missions, which pick their own tools, and not the
  inline tool use of chat completions).
- The table is fixed in the gateway; operators cannot add bundles yet.
- `desktop-commander` processes see the project as it was at the first `process_start` of the run (the session works on
  a snapshot of the copy). After changing files, the model must call `session_close` and start the process again; the
  bundle's note says so. The bundle has 16 tools, so a run cannot add more to it.
- `desktop-commander` runs in the Linux sandbox and, since 2026-11-12, in the Windows VM of the "with Windows" release:
  copy the project with `{"os": "windows"}` ([node-workspace-sync.md](node-workspace-sync.md)); all 16 tools work there
  (the file tools run on the node, `run_command` and the process tools in the VM). Other bundles lose their Linux-only
  sandbox tools on a Windows copy (`not_on_windows`). `dev-multi-os` keeps `os_info`, `toolchains`,
  `packages_list` and `run_command` there (part 3d) and loses `run_tests`, `run_python`, `diagnostics` and the
  `git_*` tools.
- **Kept notes per environment** (what a run learned about an image, given to the next run there) are not built yet.
- The Windows environment is the optional Windows VM of the "with Windows" volunteer release
  ([volunteer-windows-vm.md](volunteer-windows-vm.md)); macOS has none (a macOS volunteer contributes through a
  Linux VM). Without the VM `dev-multi-os` covers the Linux images the network offers and tells the model to say so
  when only one exists.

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
- `desktop-commander` bundle (`TestToolBundleDesktopCommander*`: editor gets 16 tools and the name map, viewer only
  reads, sessions off leaves process tools out, Desktop Commander names refused), with the whole Go gateway module, cloud,
  commit `ef683f8`: [2026-11-12_125339Z_tool-bundles_ef683f8](../../HistoryTest/runs/2026-11-12_125339Z_tool-bundles_ef683f8/RUN.md) (pass).
- Upstream Desktop Commander 0.3.1 supply-chain check (650 packages, 2 high and 4 moderate advisories):
  [2026-11-12_125618Z_desktop-commander_ef683f8](../../HistoryTest/runs/2026-11-12_125618Z_desktop-commander_ef683f8/RUN.md).
- Bundles on a Windows copy (`not_on_windows`; `desktop-commander` keeps all 16 tools), cloud, on main:
  [2026-11-12_195338Z_gateway-windows-copies_d8058fb](../../HistoryTest/runs/2026-11-12_195338Z_gateway-windows-copies_d8058fb/RUN.md) (pass).
- A real-model agent run with a bundle (PC): pending.
