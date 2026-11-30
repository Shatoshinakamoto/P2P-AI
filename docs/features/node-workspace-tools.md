# Node workspace tools (Go and Python nodes, MCP host)

Code: `P2P-AI-Nodes/Go/internal/node/toolhost.go` (the supervisor and MCP client), `toolhost_linux.go` and
`toolhost_windows.go` (the AppContainer launcher, added 2026-11-17) and `toolhost_other.go` (process attributes,
network namespace), `toolkits.go` (the built-in toolkit and its pinned
manifest), `workspace_tool.go` (the signed `workspace_tool` command), `config.go` (`mcp_host`), `node.go` (start,
stop) and `workspace_sync.go` (dispatch, capabilities); the toolkit itself in
`P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/` (`server.mjs`, `tools.mjs`, `paths.mjs`, and since 1.1.0 `extract.mjs`, `zip.mjs`,
`glob.mjs`); the container
option in `deploy/node-native-entrypoint.sh`. Tests: `toolhost_test.go` (Go) and
`toolkits/fs-workspace/test/*.test.mjs` (`node --test`). Gateway side (slice F2):
`P2P-AI-Gateways/Go/internal/gateway/node_workspace_tools.go` (routes, tool table, runners), tests in
`node_workspace_tools_test.go`. Spec: NODE-SPEC section 3.4 (`workspace_tool`), gateway routes in
`P2P-AI-Gateways/SPEC.md`. Design context: [files-workspaces-agents-mcp-design.md](files-workspaces-agents-mcp-design.md),
decision D10, slices F1 and F2.

## 1. Overview

Coding agents need file tools: list a folder, read part of a file, search, write a file, move or delete. This slice
gives the Go node a fixed set of such tools that work inside one workspace folder on the node (a project copy made
by [workspace sync](node-workspace-sync.md), or a job workspace), and nowhere else.

The tools are an [MCP](https://modelcontextprotocol.io) server, the `fs-workspace` toolkit, written in plain
Node.js with no npm packages. The Go node embeds it in its own binary, starts it as a separate process under strict
limits, talks MCP to it over a private pipe, and restarts it when it fails. The gateway reaches a tool through one new
signed command, `workspace_tool`; nothing on the network can talk to the toolkit directly.

Changes made by the write tools stay in the node's copy until they are brought back as a new project version with
[`POST …/workspace/sync/delta`](node-workspace-sync.md#bringing-changes-back).

Project members call the tools through the Go gateway (slice F2, [section 2](#calling-tools-through-the-gateway)):
`GET /v1/projects/{id}/workspace/tools` lists them and `POST /v1/projects/{id}/workspace/tools/{tool}` runs one on
the project's node copy. Viewers may run the read tools, editors also the write tools. The Go node image ships
Node.js (slice F3, [in a container](#in-a-container)). Agent runs use the read tools through the same runner (slice
E1, [agent-runs.md](agent-runs.md)). Agent runs can use the write tools
too, each call behind an approval of the run's key (slice E2, [agent-runs.md](agent-runs.md#approvals)). MCP clients such
as Hermes use the same tools through the gateway's remote MCP endpoint (slice G,
[remote-mcp-endpoint.md](remote-mcp-endpoint.md)).

## 2. How it works

```mermaid
sequenceDiagram
    participant G as Gateway
    participant N as Go node
    participant K as fs-workspace (Node.js, separate process)
    Note over N,K: at node start: extract the embedded toolkit, start it,<br/>initialize, tools/list, compare the manifest with the pinned SHA-256
    G->>N: signed workspace_tool {workspace_id, tool, arguments}
    N->>N: policy WORKSPACE, tool in manifest, read-only rule,<br/>path arguments, size cap, workspace folder, workspace lock
    N->>K: tools/call {name, arguments, _meta: {p2p-ai/workspace_id}}
    K->>K: schema check, path checks without links, limits
    K-->>N: CallToolResult {structuredContent, isError}
    N-->>G: command_result {is_error, untrusted: true, structured}
```

### Start and supervision

When `mcp_host.enabled` is true the node, before it registers:

1. checks `mcp_host.node_path`: an absolute path to a regular, executable file, never a `PATH` lookup;
2. runs `node --version` with a minimal environment and refuses anything older than 22.13 (the first 22.x with the
   stable permission model);
3. writes the embedded toolkit files into a fresh folder from `os.MkdirTemp` (mode 0700, files 0400);
4. starts the toolkit and runs the MCP handshake (`initialize`, `notifications/initialized`, `tools/list`). The
   protocol version must be 2025-06-18 or 2025-03-26, the server must call itself `p2p-fs-workspace` 1.1.0, and the
   SHA-256 of its tool list must equal the digest pinned in `toolkits.go`.

Any failure stops the node from starting (`init error`, exit code 2), so a broken setup is visible instead of tools
quietly missing.

The toolkit is started as:

```text
<node_path> --permission
  --allow-fs-read=<toolkit folder> --allow-fs-read=<workspace_root> --allow-fs-write=<workspace_root>
  --disallow-code-generation-from-strings --disable-proto=throw --max-old-space-size=256
  <toolkit folder>/server.mjs --root <workspace_root> --max-file-bytes N --max-workspace-bytes N
  --max-entries N --max-output-bytes N [--read-only]
```

with the environment `LANG=C.UTF-8 TZ=UTC` and nothing else (on Windows also `SystemRoot`). On Linux the process
also gets `Pdeathsig` (it dies with the node) and, with `network_isolation` `auto` or `required`, new user and network
namespaces: it sees only a loopback interface that is down.

On Windows (added 2026-11-17), `network_isolation` `auto` or `required` starts the child in an AppContainer with no
capabilities (`toolhost_windows.go`), so it can open no connection at all, loopback included:

- The node creates the per-user AppContainer profile `P2PAI.Node.Toolkit` once and grants its SID read and execute
  on the toolkit folder and modify on `workspace_root` (inheritable ACEs). node.exe is granted read and execute only
  when it is not already readable by all app packages; a failure there is ignored, because a Node.js installed under
  `C:\Program Files` is already readable and its ACL cannot be changed without administrator rights.
- `CreateProcess` gets `SECURITY_CAPABILITIES` (the SID, zero capabilities) and a handle list with only the three
  pipes. The child starts suspended, joins a job object (`KILL_ON_JOB_CLOSE`, one active process, so it cannot start
  other programs) and is then resumed.
- The environment adds `APPDATA`, `LOCALAPPDATA`, `TEMP`, `TMP` and `USERPROFILE` (Windows refuses an AppContainer
  start without them, error 203), and node.exe gets `--preserve-symlinks --preserve-symlinks-main`. Without these
  flags, Node's module loader lstat()s every folder from `C:\` down, which an AppContainer may not read (EPERM).
- Verified on a Windows 11 PC (Node.js 24.21.0): [Linux and Windows vet](../../HistoryTest/runs/2026-11-17_201651Z_node-go_787ab81/RUN.md), Windows PC rounds [1](../../HistoryTest/runs/2026-11-17_195600Z_node-go_ed5ecfe/RUN.md) (fail), [2](../../HistoryTest/runs/2026-11-17_200500Z_node-go_c45565d/RUN.md) (fail), [3](../../HistoryTest/runs/2026-11-17_201348Z_node-go_93d41c3/RUN.md) (partial) and [4](../../HistoryTest/runs/2026-11-17_201658Z_node-go_787ab81/RUN.md) (pass).
- With `auto`, an AppContainer start that fails, or a child that never answers `initialize`, is logged and the toolkit
  runs without the AppContainer. A toolkit that answers and is refused (wrong server, version, MCP version or
  manifest) is refused at once and never gets a second run outside the AppContainer. With `required`, the node
  refuses to start the toolkit.

While it runs, the supervisor pings it every 30 seconds; a ping not answered within 5 seconds counts as a hang. When
it exits or stops answering, calls in flight fail with `unavailable`, the node stops advertising `tools_v1` at once,
and it is restarted after 1 s, doubling up to 60 s (back to 1 s after a run longer than a minute). Five
restarts within ten minutes stop the supervisor; tools then stay off until the node restarts. Three calls in a row
that time out also restart it. Calls wait for one of `max_concurrent` slots until their deadline.

### The `workspace_tool` command

`workspace_tool {workspace_id, tool, arguments, timeout_ms?, origin}` (NODE-SPEC section 3.4). The node checks, in
this order, and answers `ok: false` with the code shown when a check fails:

| Check | Code |
|---|---|
| Policy op `WORKSPACE`: node enabled, mode not `DISABLED`, trusted gateway, origin allowed by the mode | `permission_denied` |
| The toolkit is configured and running | `unavailable` |
| `workspace_id` matches `[A-Za-z0-9][A-Za-z0-9._-]{0,79}` and does not start with `.` | `invalid_argument` |
| `tool` is in the pinned manifest | `invalid_argument` |
| Not a write tool on a read-only node | `permission_denied` |
| `arguments` is an object and encodes to at most 4 MiB | `invalid_argument`, `resource_exhausted` |
| Every path argument is a canonical portable path (the `workspace_materialize` rules), `""` only where the tool means the workspace itself, never the reserved prefix `.p2p-tmp-` | `invalid_argument` |
| The workspace folder exists and is not a link (`lstat`) | `not_found` |
| No copy, delta, drop or other tool call of the same workspace is running | `unavailable` |

The deadline is `timeout_ms` (at least 1 s) and never more than `call_timeout_s`. When it passes, the node sends
`notifications/cancelled` and answers `deadline_exceeded`; the toolkit stops the call at its next check.

A tool that ran but failed (for example "no such file") is `ok: true, is_error: true`, as in MCP. The result data is
`{workspace_id, tool, is_error, untrusted: true, structured}` (or `text` for a toolkit without structured results).
`untrusted` tells the gateway and the model that the content is data written by whoever controls the workspace,
never instructions.

### The fs-workspace tools (version 1.1.0)

All paths are relative to the workspace folder, use `/`, and follow the same rules as workspace sync (no `..`, no
absolute paths, no `\` or `:`, no control characters or `<>"|?*`, no Windows device names, no trailing dot or space,
at most 255 bytes per name and 4096 per path). Links are listed but never followed, read through or written through.
Names are exact on every file system: a path exists only when its folder lists exactly that spelling, so on Windows
(NTFS) and macOS (APFS), where the file system itself ignores letter case, `readme.md` is not `README.md` and a write
to one never replaces the other; a name that differs from an existing one only in letter case or Unicode
normalization is refused with `already_exists`, as on Linux (fixed 2026-11-09, found by the Windows run of the
toolkit tests).

| Tool | Changes the workspace | Arguments | Result |
|---|---|---|---|
| `list_files` | no | `path` (`""` = root), `recursive`, `max_entries` 1-1000 (200) | `{path, entries:[{path, type: file\|dir\|link\|other, bytes?}], truncated}` |
| `stat_file` | no | `path` | `{path, type, modified, bytes?, sha256?}` |
| `read_file` | no | `path`, `offset` (0), `length` 1-262144 (65536), `encoding` `utf8`\|`base64` | `{path, offset, size, bytes_read, eof, text\|base64}`; a UTF-8 character cut by the range end is left for the next page |
| `search_text` | no | `query` 1-256 characters (literal text, no regular expressions), `path`, `case_sensitive` (true), `max_results` 1-200 (50), `include_documents` (false) | `{query, hits:[{path, line, column, preview}], files_scanned, truncated}`; skips links, files over 1 MiB and binary files; stops after 5 s. With `include_documents`, also up to 50 docx, xlsx, pptx, odt, ods or odp files: their hits are `{path, offset, preview, part}`, plus `documents_scanned` and `documents_skipped` |
| `find_files` | no | `pattern` 1-256 characters (`*`, `?`, `**` as a whole segment; no `/` = any folder), `path`, `case_sensitive` (true), `max_results` 1-1000 (200) | `{pattern, path, matches:[{path, bytes}], entries_scanned, truncated}` |
| `file_info` | no | `path` | `{path, bytes, modified, format, media_type, kind, extractable, extension_matches, sha256?, encoding?, encrypted?, entries?, lines?, too_large_to_extract?}`, detected from the content |
| `extract_text` | no | `path`, `offset` (0), `max_chars` 1-262144 (65536) | `{path, sha256, format, media_type, offset, text, chars, total_chars, eof, truncated, parts:[{label, offset}], parts_total}` for text, HTML, docx, xlsx, pptx, odt, ods and odp |
| `write_file` | yes | `path`, `text` or `base64` (at most 1 MiB), `create_parents`, `expected_sha256`, `must_not_exist` | `{path, bytes, sha256, created}` |
| `make_directory` | yes | `path`, `parents` | `{path, created}` |
| `move_path` | yes | `from`, `to` (its folder must exist), `overwrite` (files only) | `{from, to, type}` |
| `delete_path` | yes | `path`, `recursive` | `{path, type, removed}`; a link is removed, never its target |
| `workspace_snapshot` | no (keeps a snapshot beside the copy; refused on a read-only node) | `label` (at most 80 characters) | `{snapshot_id, manifest_sha256, files, bytes, skipped, kept, max}` |
| `workspace_restore` | yes | `snapshot_id` (16 hex) | `{snapshot_id, manifest_sha256, restored, removed, unchanged}` |
| `workspace_snapshots` | no | none | `{snapshots:[{snapshot_id, created_at, label, files, bytes, manifest_sha256}], max}` |
| `workspace_snapshot_drop` | no (deletes snapshots; refused on a read-only node) | `snapshot_id` or `all: true` | `{dropped, kept}` |
| `workspace_diff` (1.4.0) | no | `snapshot_id` (default: the newest), `path`, `max_files` 1-200 (50), `diff` (true) | `{snapshot_id, label, created_at, path, added, modified, deleted, unchanged, files:[{path, change, size_before?, size_after?, lines_added?, lines_removed?, diff?, diff_omitted?, diff_truncated?}], truncated, diff_chars}` |

The four snapshot tools (version 1.3.0) and `workspace_diff` (1.4.0) run only on project copies and are described in
[workspace-snapshots.md](workspace-snapshots.md).

Tool errors use these codes in `structured.error.code`: `invalid_argument`, `not_found`, `already_exists`,
`failed_precondition`, `resource_exhausted`, `permission_denied`, `cancelled`, `internal`, and for the 1.1.0 tools
`unsupported_format`, `encrypted` and `invalid_format`. Version 1.1.0 (slice H2) added `find_files`, `file_info`,
`extract_text` and `include_documents`; how they detect formats, parse documents and stay bounded is in
[text-extraction-and-search.md](text-extraction-and-search.md).

### Calling tools through the gateway

Slice F2. A project copied to a node with [`POST …/workspace/sync`](node-workspace-sync.md) can be read and changed
in place:

```mermaid
sequenceDiagram
    participant C as Client (key)
    participant G as Go gateway
    participant N as Go node
    C->>G: POST /v1/projects/{id}/workspace/tools/read_file {arguments, timeout_ms?}
    G->>G: tool in the gateway's table, role (viewer: read tools, editor: write tools),<br/>fields, argument size, path arguments, deadline
    G->>G: ready copy, no copy/delta/other call of the project running,<br/>node online, approved, offers tools_v1 and this tool
    G-->>N: signed workspace_tool (delivered with the node's next heartbeat)
    N->>G: command_result {workspace_id, tool, is_error, untrusted, structured|text}
    G->>G: answer names this workspace and tool, marked untrusted
    G-->>C: 200 {object: workspace.tool_result, ..., untrusted: true}
```

| Method | Path | Role | Body | Success |
|---|---|---|---|---|
| `GET` | `/v1/projects/{id}/workspace/tools` | viewer | | 200 `{object: list, project_id, copy, peer_id?, base_version?, data: [{name, toolkit, kind, access: read\|write\|exec, available, allowed}]}` |
| `POST` | `/v1/projects/{id}/workspace/tools/{tool}` | viewer for `access: read`, editor for `access: write` and `exec` (`exec` also needs `GATEWAY_EXEC` for the key) | `arguments` (object, optional, at most 2 MiB encoded), `timeout_ms` (whole number 1000-300000, default 30000) | 200 `{object: workspace.tool_result, project_id, tool, toolkit, peer_id, base_version, is_error, untrusted: true, structured \| text}` |

`available` is true when the copy's node offers the tool now and is at or above the caller's trust level (the key's
`min_trust`, [gateway-trust-levels.md](gateway-trust-levels.md)); `allowed` when the caller's role permits it.
`base_version` is the project version the copy was made from; changes made by write tools are on top of it until
`POST …/workspace/sync/delta` brings them back as the next version. The node lowers `timeout_ms` to its own
`call_timeout_s`.

Which tools exist and whether each one writes comes from the **gateway's own table** (`builtinWorkspaceTools`),
not from the node: a node cannot make a write tool look like a read tool for viewers, and names it lists that the
gateway does not know are ignored. Each tool has a **kind** that picks its runner: `host` tools run in the node's
MCP host (this page); `sandbox` tools (`exec-sandbox`: `run_command`, `run_tests`; `git`: `git_status`, `git_diff`,
`git_log`) run in the copy's node's sandbox runner on a snapshot of the copy, with `access: exec`
([sandbox-workspace-tools.md](sandbox-workspace-tools.md)). `net` tools (`web`: `web_fetch`) need no copy: a node's web
runner fetches one public page, with `access: net` ([web-fetch.md](web-fetch.md), which also lists its own errors).
A kind without a registered runner answers 501.

Errors (fixed codes, never node text):

| Status | Code | When |
|---|---|---|
| 400 | `invalid_request` | Unknown body field, `arguments` not an object, a bad path argument, a bad `timeout_ms`, an unknown or repeated `X-P2P-Trust` header |
| 403 | `forbidden`, `exec_not_allowed`, `net_not_allowed` | A viewer runs a write or exec tool; `GATEWAY_EXEC` does not let this key run code (sandbox tools); `GATEWAY_NET_TOOLS` does not let this key use the internet tools |
| 404 | `not_found`, `unknown_tool` | No such project for this key; a tool the gateway does not know |
| 409 | `no_copy`, `sync_in_progress`, `delta_in_progress`, `tool_in_progress`, `copy_stale` | No ready copy; a copy, a delta or another call of this project is running (`Retry-After` on `tool_in_progress`); the node left or restarted |
| 409 | `tools_unsupported`, `tool_unavailable` | The copy's node runs no tool host or is no longer approved, or does not offer this tool (for example a write tool on a read-only node) |
| 413 | `too_large` | `arguments` over 2 MiB encoded |
| 501 | `not_implemented` | A tool kind without a runner |
| 503 | `service_unavailable`, `busy`, `unavailable` | Tools off; 32 calls already running or the node's queue full; the node's tool host is down (`Retry-After`) |
| 503 | `no_eligible_node` | The copy's node is below the caller's level (the key's `min_trust`, raised by `X-P2P-Trust`), for example after an admin lowered it; copy the project again with a key at the level (`Retry-After: 2`) |
| 504 | `timeout`, `deadline_exceeded` | No answer within the deadline plus the heartbeat allowance; the tool ran out of time on the node |
| 400, 403, 409, 422, 502 | `invalid_argument`, `permission_denied`, `not_found`, `failed_precondition`, `resource_exhausted`, `internal`, `node_error` | The node refused or failed the call (a result over the node's `max_output_bytes` is `resource_exhausted`); `node_error` also for an answer that is malformed, names another workspace or tool, or is not marked untrusted |

While a call runs, a new copy (`POST …/workspace/sync` with a new version) and a delta answer 409
`tool_in_progress`; while a copy or a delta runs, a call answers 409 `sync_in_progress` or `delta_in_progress`.

### OS-named tools (ADR-035 U1 with ADR-033 N5, 2026-11-30)

A project can hold a Linux (default) copy and a Windows copy at the same time. Each tool that works on a copy can
then be called by an **OS-named** name that also picks the copy: `<os>.<toolkit>.<tool>`.

| Name | Goes to |
|---|---|
| `linux.filesystem.read_file` | the default (Linux) copy, never the Windows one |
| `windows.filesystem.read_file` | the Windows copy, never the Linux one |
| `windows.exec.run_command` | the Windows copy's sandbox runner |
| `gateway.context-pool.context_search` | tools that use no copy (gateway toolkits, internet tools) |

- Toolkit part: the registry name, except `fs-workspace` → `filesystem`, `exec-sandbox` → `exec`, `os-linux` and
  `os-windows` → `os`, `shell-session` → `shell`. Shown to people as `linux:filesystem`; the wire name uses dots
  because many MCP clients refuse `:`.
- **Strict routing:** a prefixed call runs only on that copy. If it is not ready the answer is `copy_os_unavailable`
  (409); the gateway never falls back to the other OS. A prefixed name plus `"os"` in the body is 400.
- **Plain names still work** with one copy. With both copies, a plain copy tool without `"os"` is
  `os_prefix_required` (409) and the message lists the OS-named choices, so a model corrects itself. `"os":
  "windows"` on a plain name still picks the Windows copy.
- `GET .../workspace/tools?names=os` lists each copy tool once per ready copy (with `os` and the plain `tool`) and
  the other tools once with the `gateway.` prefix, plus `copies` (`os`, `peer_id`, `base_version`, `online`).
- Names are matched against a fixed grammar and the gateway's own tool table: an unknown prefix (`macos.`,
  `universal.`), a registry name instead of the alias, or a prefix that does not fit the tool is `unknown_tool`
  (404). `universal.<toolkit>.<tool>` names the universal sandbox copy (U2, node-workspace-sync.md); `macos.` comes with
  macOS copies (U8).
- Not yet: agent runs and MCP exec sessions still offer plain names (they use the default copy, as before); they
  move to OS-named tools with the flow engine.

### File history of project copies (Go node 2026-11-17, Python node 2026-11-21)

After each successful write tool on a project copy (`prj-<32 hex>`), the node appends one line to
`.hist-<copy id>.jsonl` beside the copy under `workspace_root`: `created` / `changed` (`write_file`; an identical
write records nothing), `mkdir`, `moved` (with `from`), `deleted`, `restored` (`workspace_restore`, with a file count),
and `synced` after each `workspace_materialize` (version and file count). Each line holds the time, path, sizes and,
for text files up to 1 MiB, lines added and removed; never contents (NODE-SPEC 9.2). The loopback status server serves
it: `GET /changes` lists the copies with a history, `GET /changes?workspace=<id>&limit=N` the entries, newest first.
The desktop app's Files and history page reads it. The file is owner-only, never written through a link, cut to its
newest half above 1 MiB, survives restarts and goes with the copy (`workspace_drop`, `workspace_prune`). Tests:
`internal/node/file_history_test.go` ([run](../../HistoryTest/runs/2026-11-17_130005Z_node-go_b21c1a0/RUN.md)).

The Python node keeps the same file in the same format (`p2pnode/file_history.py`, hooked into `run_workspace_tool`,
`materialize`, `drop` and `prune`), so a desktop app reads either node the same way. Both check the shared vectors
`file_history` in `spec/vectors.json` (`file_history_vectors_test.go`, `tests/test_file_history.py`); the Python tests
also drive the real toolkit and the `/changes` route end to end ([Python run](../../HistoryTest/runs/2026-11-21_164700Z_node-python_c9fdcb1/RUN.md), [Go run](../../HistoryTest/runs/2026-11-21_165008Z_node-go_c9fdcb1/RUN.md)).

```text
$ docker compose exec -T p2p-node wget -q -O - 'http://127.0.0.1:8081/changes?workspace=prj-0123...&limit=2'
{"object":"list","workspace":"prj-0123...","data":[
 {"time":1794900000,"kind":"changed","path":"src/main.go","bytes_before":30,"bytes_after":58,"added":1,"removed":1,"lines":true,"source":"tool","tool":"write_file"},
 {"time":1794899990,"kind":"synced","bytes_before":0,"bytes_after":0,"added":0,"removed":0,"lines":false,"files":12,"version":3,"source":"sync"}]}
```

### Python node (TandemForge's embedded node, 2026-11-17)

The Python node (`P2P-AI-Nodes/Python`, the node TandemForge embeds) runs the same toolkit the same way, so a gateway
cannot tell the two apart. Code: `p2pnode/toolhost.py` (supervisor, MCP client, `workspace_tool`), `p2pnode/toolkit.py`
(file pins, manifest pin, tool table) and the toolkit files in `p2pnode/toolkits/fs_workspace/`, a byte-for-byte copy
of the Go node's `toolkits/fs-workspace/`. Tests: `tests/test_toolhost.py`.

- **Same configuration.** The `mcp_host` block of `node.json` has the Go node's keys, defaults and ranges (table in
  section 4). It needs `workspace_root`; a bad value is a config error and a toolkit that cannot start stops the node
  with exit code 2, as on the Go node.
- **Same checks before the call** (`run_workspace_tool`): the tool table, read-only rule, snapshot tools on `prj-`
  copies only, path arguments (`workspace.valid_path` plus the `.p2p-tmp-` prefix), 4 MiB of arguments, `lstat` of
  the workspace folder, the copy's lock (busy answers `unavailable`), and the deadline rule. The node's policy
  (mode and origin) runs first, as for every workspace command. Results are flat, with `untrusted: true`.
- **Same child.** The same Node.js flags, minimal environment, handshake, manifest digest, message size cap, refused
  child requests, sanitized stderr, ping, restart backoff and crash-loop limit. On Linux the child gets an empty
  network namespace (`network_isolation` auto/required, through `os.unshare` before exec) and dies with the node;
  on Windows it has no console window (the Python node has no AppContainer launcher yet).
- **Pinned files.** Python has no `go:embed`, so `toolkit.py` pins the SHA-256 of every toolkit file. The node hashes
  the files before each start and writes the checked bytes, not the files on disk, into a fresh 0700 folder with
  0400 files. A changed file keeps the tools off. The manifest digest is computed with Go's JSON encoding, so the
  same pinned digest serves both nodes.
- **Advertised while running.** `tools_v1` and the `tools` description are in `capabilities.workspace` only while the
  toolkit runs; the node re-sends its capabilities at the next heartbeat when that changes.
- **TandemForge** turns the tools on only when its owner enabled project copies and a Node.js 22.13+ binary is found
  (`toolhost.find_node()` resolves it once to an absolute path); otherwise the tools stay off.

## 3. How it is secure

Threat model (STRIDE): the arguments come from a model that may be steered by prompt injection; the workspace
content comes from the project's users; the toolkit process could have a bug. The node's identity key, enrollment
token, other workspaces and the contributor's machine must stay out of reach, and the node must stay up.

| Threat | Control | Standard |
|---|---|---|
| Path traversal, absolute paths, Windows device and stream names | Canonical portable paths only, checked by the Go node and again by the toolkit; the workspace comes from request metadata set by the node, never from arguments | CWE-22, CWE-41, CWE-67, OWASP ASVS V12.3 |
| Links and swapped files (escape through a link, TOCTOU) | Every component checked with `lstat`; files opened with `O_NOFOLLOW` where available and compared by device and inode; writes go to an exclusively created temporary file in the same folder, then `rename` | CWE-59, CWE-367 |
| Reading secrets or other data on the node | Node.js permission model: reads only in the toolkit folder and `workspace_root`, writes only in `workspace_root` (the identity key and token live elsewhere); no child processes, workers, native add-ons or WASI | CWE-200, CWE-250, NIST AC-6 |
| Code injection | No `eval` or `Function` (`--disallow-code-generation-from-strings`), `__proto__` throws (`--disable-proto=throw`), no dynamic imports, no npm packages | CWE-94, CWE-1321 |
| Secrets in the environment | The child gets a fixed two-variable environment; nothing is inherited (no `NODE_OPTIONS`, proxies or tokens) | CWE-526 |
| Network use | On Linux an empty network namespace when allowed (`network_isolation`); on Windows (Go node) an AppContainer with no capabilities, which also limits files to the two granted folders and forbids child processes (job object); the toolkit's code makes no network calls | NIST SC-7, AC-6, CWE-250 |
| Tampered or swapped toolkit | Code embedded in the node binary, written 0400 into a fresh 0700 folder; protocol, name, version and the SHA-256 of the tool manifest pinned | NIST SI-7, CWE-494, SLSA |
| Unwanted changes | Write tools refused on a read-only node (by the node and by the toolkit); `expected_sha256` and `must_not_exist` for optimistic checks; case-only name clashes refused | NIST AC-3, CWE-362 |
| A write to another spelling of an existing name replacing it on a case-insensitive file system (Windows, macOS) | Every path component counts as present only when its folder lists exactly that name (`hasExactName`), so another spelling is "missing" and then refused as a clash, as on Linux; clashes also cover Unicode normalization | CWE-178, CWE-176 |
| Disk, memory and time exhaustion | Per-write 1 MiB and `max_file_bytes`, workspace `max_workspace_bytes` and `max_entries`, read 256 KiB, list and search caps, 5 s search budget, recursive delete counted first, V8 heap 256 MB, message and result caps, concurrency cap, deadlines | CWE-400, CWE-770 |
| ReDoS | Search is literal text only | CWE-1333 |
| A toolkit that misbehaves | Oversized lines, non-text content, too many content blocks and requests from the toolkit (sampling, roots, elicitation) are refused; a stuck write, an unanswered ping, a crash or three timeouts restart it; a crash loop turns tools off; the node itself never stops | CWE-703, CWE-754 |
| Prompt injection through file content | Results are marked `untrusted: true` and carried as data | OWASP LLM01 |
| Information leaks in errors and logs | Fixed error codes and messages, workspace-relative paths only; logs hold tool name, workspace id, outcome and duration; the toolkit's stderr is stripped of control characters, cut to 200 bytes and limited to 20 lines a minute | CWE-209, CWE-117, CWE-532 |
| Gateway: a caller acting beyond their project role | Role checked on every call; read or write decided by the gateway's table, never by the node; outsiders get 404; off unless `GATEWAY_WORKSPACE_TOOLS` | NIST AC-3, AC-6, CWE-862, CWE-863 |
| Gateway: arguments reaching a node below the caller's level | Checked on every call against the copy's node: the caller's `min_trust`, raised (never lowered) by `X-P2P-Trust`; a node an admin lowered after the copy gets no more calls; never a fallback | NIST AC-4, CWE-807 |
| Gateway: hostile arguments | Allow-list of body fields, 2 MiB argument cap, every path argument checked with the project path rules (`validWorkspacePath`) and the reserved prefix before anything is sent; deadline 1-300 s | CWE-20, CWE-22, CWE-400 |
| Gateway: interleaving with a copy or a delta | One call per project; calls, copies and deltas of a project exclude each other | CWE-362 |
| Gateway: exhaustion | 32 calls per gateway, key rate limits on every call, the wait bounded by the deadline plus the heartbeat allowance | CWE-400, CWE-770 |
| Gateway: a lying or broken node | The answer must name the workspace and tool sent and carry `untrusted: true`; only an object or a string is passed on; node error text is never shown | CWE-20, CWE-209 |

These are engineering controls. Following them does not by itself make a deployment compliant with any standard;
that needs an assessment.

## 4. How to use it

### Node configuration (`node.json`, Go node)

Tools are off by default. Turn them on with a Node.js 22.13+ binary:

```json
{
  "workspace_root": "/var/lib/p2pnode/workspaces",
  "mcp_host": {
    "enabled": true,
    "node_path": "/usr/local/bin/node",
    "read_only": false,
    "call_timeout_s": 30,
    "max_concurrent": 4,
    "max_output_bytes": 1048576,
    "network_isolation": "auto"
  }
}
```

| Key | Type | Default | Allowed | Description and security impact |
|---|---|---|---|---|
| `enabled` | bool | `false` | | Starts the toolkit with the node. Off: no tools, nothing advertised, `workspace_tool` answers `unavailable`. |
| `node_path` | string | `""` | absolute path | The Node.js binary. Required when enabled; never looked up on `PATH` (CWE-427). Use a runtime from your OS vendor or the official release, kept patched. |
| `read_only` | bool | `false` | | `true` allows only the read tools (`list_files`, `stat_file`, `read_file`, `search_text`, `find_files`, `file_info`, `extract_text`). Recommended where agents should only read. |
| `call_timeout_s` | int | 30 | 1-300 | Longest call. |
| `max_concurrent` | int | 4 | 1-16 | Calls running at once. |
| `max_output_bytes` | int | 1048576 | 65536-8388608 | Largest result message; a larger one fails the call and restarts the toolkit. |
| `network_isolation` | string | `auto` | `auto`, `required`, `off` | `auto`: an empty network namespace on Linux when the kernel allows it, an AppContainer on Windows (Go node), else none (logged). `required`: refuse to start without one (Linux and Windows). `off`: never. Secure choice: `required` on bare-metal Linux and on Windows. |

The workspace limits (`max_file_bytes` 32 MiB, `max_workspace_bytes` 512 MiB, 5000 files) are the node's built-in
`WorkspaceLimits`, shared with workspace sync.

`workspace_root` and the temporary folder must not contain `,` or `*`, which Node.js permission flags would read as
a list separator or wildcard; the node refuses to start otherwise.

### In a container

The Go node image (`deploy/Dockerfile.node.go`) is built on the official Node.js 22 Alpine image, pinned by digest,
so it carries Node.js 22.23.4 at `/usr/local/bin/node`. npm, npx, corepack and yarn are removed from it: the toolkit
uses only Node.js built-ins, and nothing in the container can install packages. The tools stay off until an
operator sets `P2P_NODE_MCP_NODE_PATH`; `deploy/node-native-entrypoint.sh` then writes the block
([commands/node-entrypoint.md](../commands/node-entrypoint.md)). The Compose files pass both variables through, so
`.env` is enough:

```sh
# .env next to docker-compose.yml or deploy/peer-node/compose.yml
P2P_NODE_MCP_NODE_PATH=/usr/local/bin/node
P2P_NODE_MCP_READ_ONLY=1     # optional: read-only tools only
```

On the gateway side, `GATEWAY_WORKSPACE_SYNC=true` and `GATEWAY_WORKSPACE_TOOLS=true` in the `.env` of
`docker-compose.yml` or `deploy/gateway/compose.yml` turn the routes on (both are passed through, off by default).

In Docker the default seccomp profile forbids new namespaces, so `auto` runs without network isolation there and
logs it; the container's own network is the boundary.

### Gateway configuration (Go gateway)

| Variable | Type | Default | Allowed | Required | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_WORKSPACE_TOOLS` | boolean | `false` | `1`, `true`, `yes`, `on` (any case) turn it on | no | Lets project members run workspace tools on the project's node copy (viewers read tools, editors write tools). Needs `GATEWAY_WORKSPACE_SYNC`; the gateway refuses to start otherwise. Keep it off unless the nodes holding copies are trusted with model-driven file changes; with nodes of other people, also set `GATEWAY_NODE_REQUIRE_APPROVAL`. |

```sh
GATEWAY_NODE_LISTEN=0.0.0.0:8090 GATEWAY_WORKSPACE_SYNC=true GATEWAY_WORKSPACE_TOOLS=true ./gateway
```

### Calling a tool

```sh
GW=https://gateway.example.org; KEY=…; P=<project id>
curl -sS -H "Authorization: Bearer $KEY" -X POST "$GW/v1/projects/$P/workspace/sync"     # copy it to a node first
curl -sS -H "Authorization: Bearer $KEY" "$GW/v1/projects/$P/workspace/tools"           # what can run here
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"path": "README.md"}}' "$GW/v1/projects/$P/workspace/tools/read_file"
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"path": "docs/notes.md", "text": "notes\n", "create_parents": true}, "timeout_ms": 10000}' \
  "$GW/v1/projects/$P/workspace/tools/write_file"                                       # editor
curl -sS -H "Authorization: Bearer $KEY" -X POST "$GW/v1/projects/$P/workspace/sync/delta"   # keep the changes
```

```json
{"object": "workspace.tool_result", "project_id": "…", "tool": "read_file", "toolkit": "fs-workspace",
 "peer_id": "…", "base_version": 1, "is_error": false, "untrusted": true,
 "structured": {"path": "README.md", "offset": 0, "size": 30, "bytes_read": 30, "eof": true, "text": "# Demo\n…"}}
```

Treat `structured` and `text` as data from the workspace, never as instructions to a model or as policy.

### Checking that it runs

The node logs, at start:

```text
workspace tools: fs-workspace 1.4.0 ready (Node.js v22.23.4, 16 tools, read-only false, network isolated true)
```

and its capabilities carry `"workspace": {"features": [..., "tools_v1"], "tools": {"toolkit": "fs-workspace",
"version": "1.3.0", "manifest_sha256": "5456fa78…", "read_only": false, "network_isolated": true, "tools": [...]}}`.

### Example command and result

```json
{"type": "workspace_tool", "workspace_tool": {"workspace_id": "prj-0123…", "tool": "read_file",
 "arguments": {"path": "src/main.go", "length": 4096}, "origin": "public"}}
```

```json
{"command_id": "…", "ok": true, "workspace_id": "prj-0123…", "tool": "read_file", "is_error": false,
 "untrusted": true, "structured": {"path": "src/main.go", "offset": 0, "size": 29, "bytes_read": 29, "eof": true,
 "text": "package main\n\nfunc main() {}\n"}}
```

### Running the tests

```sh
cd P2P-AI-Nodes/Go && go test -race ./...                       # needs node 22.13+ on PATH, else these tests skip
cd P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace && npm test   # or: node --test test/*.test.mjs
cd P2P-AI-Nodes/Python && python -m pytest -q tests/test_toolhost.py  # real-toolkit tests skip without node 22.13+
python3 scripts/python_node_delta_e2e.py --tools                  # Python node + real Go gateway (docs/commands)
```

### Changing the toolkit

Any change to a tool's name, description or schema changes the manifest digest, and `TestFsWorkspaceManifestPinned`
fails. Bump the toolkit version (in `tools.mjs`, `package.json`, `package-lock.json` and `toolkits.go`), review the change,
and pin the new digest that the test prints. Handler-only changes keep the digest. Then bring the gateway's copy of the
table (`builtinWorkspaceTools`) in line: `TestWorkspaceToolTableMatchesToolkit` in the Go gateway compares its names,
write flags, descriptions and schemas with `tools.mjs`. Copy the changed files to the Python node's
`p2pnode/toolkits/fs_workspace/` and update the pins in `p2pnode/toolkit.py` (`FILES`, `MANIFEST_SHA256`, `VERSION`,
`TOOLS`); `test_toolkit_files_match_their_pins_and_the_go_copy` fails until both copies and the pins agree.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go standard library | the module's Go toolchain | supervisor, MCP client | no new module dependency; run `govulncheck ./...` |
| Node.js | 22.13 or later (tested with 22.23.4) | runs the toolkit | In the Go node image: 22.23.4 from `node:22-alpine`, pinned by digest in `deploy/Dockerfile.node.go`. On 2026-11-08 it was the newest 22.x release, and all 52 core advisories for 22.x in the Node.js security working group index were patched in it (live check). Elsewhere: provided by the operator; follow nodejs.org security releases and your OS vendor's errata, and keep it patched. |
| npm packages | none | | `package-lock.json` lists no packages, so there is nothing to download, audit or verify at run time |

The Alpine packages of the Go node image were not checked live (the Alpine security database was not reachable from the cloud session); run `trivy image p2p-ai/node:go`.

## 6. Limitations and known risks

- Node.js 22's permission model does not cover the network. Without a network namespace or an AppContainer (macOS,
  the Python node on Windows, or a container with the default seccomp profile) the toolkit could open connections if
  its code were changed or exploited; its code opens none. Mitigation: `network_isolation: required` on Linux and
  Windows hosts; the container network elsewhere. TODO(security): a sandbox profile on macOS.
- Windows AppContainer: an administrator can exempt app containers from the loopback block
  (`CheckNetIsolation LoopbackExempt`); the node does not do this, and an exemption for `P2PAI.Node.Toolkit` would
  let the toolkit reach local services. The ACEs granted to the profile's SID stay on the toolkit and workspace
  folders after the node stops (they name only that SID).
- The toolkit runs as the node's own user. The permission model keeps it out of the node's key and token files, but
  a flaw in Node.js's permission model would not. A separate user needs root or a second container (planned with the
  image work).
- The workspace size check counts the tree before each write; another process writing into the same workspace at the
  same moment (outside the node's lock) could push it over the limit.
- `openSame` and the atomic write close the link races the node can see; a local user who can write into the
  workspace root can still race intermediate folders. The workspace root should be owned by the node's user, mode
  0700.
- Go node: tools are advertised at registration; a toolkit that stops later is still listed until the node
  re-registers (calls then answer `unavailable`). The Python node re-sends its capabilities at the next heartbeat.
- Python node: the network namespace needs a kernel that allows unprivileged user namespaces (the same as the Go
  node); the set-up runs between fork and exec in a threaded process and uses system calls only. The PyInstaller
  build of the Python node ships the toolkit files, but Node.js itself is not bundled.
- Python node: when the node process is killed hard (Task Manager, `TerminateProcess`, `SIGKILL`) its tool host
  cannot clean up, so the extracted toolkit folder (`p2p-toolkit-*`, public toolkit code only, files 0400) stays in
  the temporary folder; the child itself exits when its stdin closes. Checked on Windows 2026-11-17: no toolkit
  process was left. Delete old `p2p-toolkit-*` folders while no node runs.
- Search is literal only (no regular expressions) and stops after 5 s or `max_entries` files.
- There are no approvals for write tools yet (slice E2): an editor's key (or a model holding it) can change the copy
  directly through these routes. In agent runs every write call waits for an approval ([agent-runs.md](agent-runs.md#approvals)). Nothing reaches the project until an editor runs the delta.
- Gateway: commands reach a node with its next heartbeat (`heartbeat_interval_s`, 5 s by default), so a tool call
  takes up to that long more than the tool itself (0.3-0.8 s per call with the 1 s heartbeat of the Docker check).
- Gateway: viewers read the node copy, which includes editors' uncommitted tool changes.
- Gateway: which tools a node offers is read from its registration; a toolkit that stops later answers
  `unavailable` (503) until it is back.

* File history: Go and Python nodes only (the two with project copies), project copies only; changes made by a sandbox job or a process session
  are not in it, and line counts are multiset counts (a moved line is not counted as a change).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Node exits at start: `mcp_host.node_path must be an absolute path` | Set an absolute path, or set `enabled` to false. |
| `mcp_host needs Node.js 22.13 or later (found v20.…)` | Install a newer Node.js and point `node_path` at it. |
| `the toolkit's tool manifest does not match its pinned digest` | The binary and toolkit do not match (a modified build). Rebuild the node from a clean checkout. |
| `workspace_root and the temporary folder must not contain ',' or '*'` | Move `workspace_root`, or set `TMPDIR` to a folder without those characters. |
| Log `network isolation unavailable here; running the toolkit without it` | Normal in Docker. Use `required` only on hosts that allow user namespaces. |
| `network_isolation "required" is only supported on Linux and Windows` | Use `auto` or `off` on macOS. |
| Windows log `cannot start the toolkit in an AppContainer: <step>: error N` | Error 5 on `workspace root`: the node's user cannot change that folder's ACL; give it a folder it owns. Error 203: an old build without the folder variables; update the node. |
| Windows toolkit log `EPERM: operation not permitted, lstat 'C:\'` | An old build without `--preserve-symlinks-main`; update the node. |
| Calls answer `unavailable` "the workspace is busy" | A copy, delta or another call of that workspace is running; retry. |
| Calls answer `deadline_exceeded` | The tool took longer than `timeout_ms` or `call_timeout_s`; narrow the search or raise the timeout. |
| Python node: `a toolkit file does not match its pinned digest` | The files under `p2pnode/toolkits/fs_workspace/` were changed; reinstall the node or restore them from the release. |
| Log `the toolkit failed 5 times in 10m0s; workspace tools stay off` | Look at the `workspace tools: toolkit:` lines before it, fix the cause, restart the node. |
| JS tests fail with `ERR_ACCESS_DENIED` on another machine | The tests must run from a folder without `,` or `*` in its path. |
| Gateway answers 503 `service_unavailable` on `…/workspace/tools` | Set `GATEWAY_WORKSPACE_TOOLS=true` (and `GATEWAY_WORKSPACE_SYNC=true`). |
| Gateway exits: `GATEWAY_WORKSPACE_TOOLS needs GATEWAY_WORKSPACE_SYNC` | Turn sync on too, or tools off. |
| 409 `no_copy` or `copy_stale` | Copy the project to a node first (`POST …/workspace/sync`), again after the node restarted. |
| 409 `tools_unsupported` | The node holding the copy has no `mcp_host` (or it failed at start; check its log for `workspace tools:` lines), or an operator removed its approval (`GET /v1/admin/nodes/attached`). |
| 409 `tool_unavailable` for a write tool | The node runs `read_only`; use another node or turn `read_only` off there. |
| 409 `tool_in_progress` | One call per project at a time; retry after `Retry-After`. |
| 504 `timeout` | The node did not answer within `timeout_ms` plus its heartbeat allowance; check that it is online and its tool host is up. |
