# Node workspace tools (Go node, MCP host)

Code: `P2P-AI-Nodes/Go/internal/node/toolhost.go` (the supervisor and MCP client), `toolhost_linux.go` and
`toolhost_other.go` (process attributes, network namespace), `toolkits.go` (the built-in toolkit and its pinned
manifest), `workspace_tool.go` (the signed `workspace_tool` command), `config.go` (`mcp_host`), `node.go` (start,
stop) and `workspace_sync.go` (dispatch, capabilities); the toolkit itself in
`P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/` (`server.mjs`, `tools.mjs`, `paths.mjs`); the container
option in `deploy/node-native-entrypoint.sh`. Tests: `toolhost_test.go` (Go) and
`toolkits/fs-workspace/test/*.test.mjs` (`node --test`). Spec: NODE-SPEC section 3.4 (`workspace_tool`). Design
context: [files-workspaces-agents-mcp-design.md](files-workspaces-agents-mcp-design.md), decision D10, slice F1.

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

What this slice does not do yet: the gateway route that sends `workspace_tool` (slice F2), and the remote MCP
endpoint for Hermes and other clients (slice G). Until F2 the command is used only by tests and by the gateway code
that follows.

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
   protocol version must be 2025-06-18 or 2025-03-26, the server must call itself `p2p-fs-workspace` 1.0.0, and the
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

### The fs-workspace tools (version 1.0.0)

All paths are relative to the workspace folder, use `/`, and follow the same rules as workspace sync (no `..`, no
absolute paths, no `\` or `:`, no control characters or `<>"|?*`, no Windows device names, no trailing dot or space,
at most 255 bytes per name and 4096 per path). Links are listed but never followed, read through or written through.

| Tool | Changes the workspace | Arguments | Result |
|---|---|---|---|
| `list_files` | no | `path` (`""` = root), `recursive`, `max_entries` 1-1000 (200) | `{path, entries:[{path, type: file\|dir\|link\|other, bytes?}], truncated}` |
| `stat_file` | no | `path` | `{path, type, modified, bytes?, sha256?}` |
| `read_file` | no | `path`, `offset` (0), `length` 1-262144 (65536), `encoding` `utf8`\|`base64` | `{path, offset, size, bytes_read, eof, text\|base64}`; a UTF-8 character cut by the range end is left for the next page |
| `search_text` | no | `query` 1-256 characters (literal text, no regular expressions), `path`, `case_sensitive` (true), `max_results` 1-200 (50) | `{query, hits:[{path, line, column, preview}], files_scanned, truncated}`; skips links, files over 1 MiB and binary files; stops after 5 s |
| `write_file` | yes | `path`, `text` or `base64` (at most 1 MiB), `create_parents`, `expected_sha256`, `must_not_exist` | `{path, bytes, sha256, created}` |
| `make_directory` | yes | `path`, `parents` | `{path, created}` |
| `move_path` | yes | `from`, `to` (its folder must exist), `overwrite` (files only) | `{from, to, type}` |
| `delete_path` | yes | `path`, `recursive` | `{path, type, removed}`; a link is removed, never its target |

Tool errors use these codes in `structured.error.code`: `invalid_argument`, `not_found`, `already_exists`,
`failed_precondition`, `resource_exhausted`, `permission_denied`, `cancelled`, `internal`.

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
| Network use | On Linux an empty network namespace when allowed (`network_isolation`); the toolkit's code makes no network calls | NIST SC-7 |
| Tampered or swapped toolkit | Code embedded in the node binary, written 0400 into a fresh 0700 folder; protocol, name, version and the SHA-256 of the tool manifest pinned | NIST SI-7, CWE-494, SLSA |
| Unwanted changes | Write tools refused on a read-only node (by the node and by the toolkit); `expected_sha256` and `must_not_exist` for optimistic checks; case-only name clashes refused | NIST AC-3, CWE-362 |
| Disk, memory and time exhaustion | Per-write 1 MiB and `max_file_bytes`, workspace `max_workspace_bytes` and `max_entries`, read 256 KiB, list and search caps, 5 s search budget, recursive delete counted first, V8 heap 256 MB, message and result caps, concurrency cap, deadlines | CWE-400, CWE-770 |
| ReDoS | Search is literal text only | CWE-1333 |
| A toolkit that misbehaves | Oversized lines, non-text content, too many content blocks and requests from the toolkit (sampling, roots, elicitation) are refused; a stuck write, an unanswered ping, a crash or three timeouts restart it; a crash loop turns tools off; the node itself never stops | CWE-703, CWE-754 |
| Prompt injection through file content | Results are marked `untrusted: true` and carried as data | OWASP LLM01 |
| Information leaks in errors and logs | Fixed error codes and messages, workspace-relative paths only; logs hold tool name, workspace id, outcome and duration; the toolkit's stderr is stripped of control characters, cut to 200 bytes and limited to 20 lines a minute | CWE-209, CWE-117, CWE-532 |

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
| `read_only` | bool | `false` | | `true` allows only `list_files`, `stat_file`, `read_file` and `search_text`. Recommended where agents should only read. |
| `call_timeout_s` | int | 30 | 1-300 | Longest call. |
| `max_concurrent` | int | 4 | 1-16 | Calls running at once. |
| `max_output_bytes` | int | 1048576 | 65536-8388608 | Largest result message; a larger one fails the call and restarts the toolkit. |
| `network_isolation` | string | `auto` | `auto`, `required`, `off` | `auto`: an empty network namespace on Linux when the kernel allows it, else none (logged). `required`: refuse to start without one (Linux only). `off`: never. Secure choice: `required` on bare-metal Linux. |

The workspace limits (`max_file_bytes` 32 MiB, `max_workspace_bytes` 512 MiB, 5000 files) are the node's built-in
`WorkspaceLimits`, shared with workspace sync.

`workspace_root` and the temporary folder must not contain `,` or `*`, which Node.js permission flags would read as
a list separator or wildcard; the node refuses to start otherwise.

### In a container

`deploy/node-native-entrypoint.sh` writes the block when the Go node image has a Node.js binary and
`P2P_NODE_MCP_NODE_PATH` names it ([commands/node-entrypoint.md](../commands/node-entrypoint.md)):

```yaml
  p2p-node:
    environment:
      P2P_NODE_MCP_NODE_PATH: /usr/local/bin/node   # needs a Go node image that contains Node.js 22.13+
      P2P_NODE_MCP_READ_ONLY: "1"                    # optional: read-only tools only
```

The repository's Go node image does not contain Node.js yet (planned with slice F2). In Docker the default seccomp
profile forbids new namespaces, so `auto` runs without network isolation there and logs it; the container's own
network is the boundary.

### Checking that it runs

The node logs, at start:

```text
workspace tools: fs-workspace 1.0.0 ready (Node.js v22.23.4, 8 tools, read-only false, network isolated true)
```

and its capabilities carry `"workspace": {"features": [..., "tools_v1"], "tools": {"toolkit": "fs-workspace",
"version": "1.0.0", "manifest_sha256": "06abd008…", "read_only": false, "network_isolated": true, "tools": [...]}}`.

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
```

### Changing the toolkit

Any change to a tool's name, description or schema changes the manifest digest, and `TestFsWorkspaceManifestPinned`
fails. Bump the toolkit version (in `tools.mjs`, `package.json` and `toolkits.go`), review the change, and pin the new
digest that the test prints. Handler-only changes keep the digest.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go standard library | the module's Go toolchain | supervisor, MCP client | no new module dependency; run `govulncheck ./...` |
| Node.js | 22.13 or later (tested with 22.23.4) | runs the toolkit | provided by the operator; check with the vendor's advisories (nodejs.org security releases, your OS vendor's errata) and keep it patched |
| npm packages | none | | `package-lock.json` lists no packages, so there is nothing to download, audit or verify at run time |

A live CVE lookup for the Node.js runtime was not performed from the cloud session where this was written.

## 6. Limitations and known risks

- Node.js 22's permission model does not cover the network. Without a network namespace (any non-Linux node, or a
  container with the default seccomp profile) the toolkit could open connections if its code were changed or
  exploited; its code opens none. Mitigation: `network_isolation: required` on Linux hosts; the container network
  elsewhere. TODO(security): restricted token or AppContainer on Windows.
- The toolkit runs as the node's own user. The permission model keeps it out of the node's key and token files, but
  a flaw in Node.js's permission model would not. A separate user needs root or a second container (planned with the
  image work).
- The workspace size check counts the tree before each write; another process writing into the same workspace at the
  same moment (outside the node's lock) could push it over the limit.
- `openSame` and the atomic write close the link races the node can see; a local user who can write into the
  workspace root can still race intermediate folders. The workspace root should be owned by the node's user, mode
  0700.
- Tools are advertised at registration; a toolkit that stops later is still listed until the node re-registers (calls
  then answer `unavailable`).
- Search is literal only (no regular expressions) and stops after 5 s or `max_entries` files.
- No gateway route sends `workspace_tool` yet (slice F2), and there are no approvals for write tools yet (slice E).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| Node exits at start: `mcp_host.node_path must be an absolute path` | Set an absolute path, or set `enabled` to false. |
| `mcp_host needs Node.js 22.13 or later (found v20.…)` | Install a newer Node.js and point `node_path` at it. |
| `the toolkit's tool manifest does not match its pinned digest` | The binary and toolkit do not match (a modified build). Rebuild the node from a clean checkout. |
| `workspace_root and the temporary folder must not contain ',' or '*'` | Move `workspace_root`, or set `TMPDIR` to a folder without those characters. |
| Log `network isolation unavailable here; running the toolkit without it` | Normal in Docker. Use `required` only on hosts that allow user namespaces. |
| `network_isolation "required" is only supported on Linux` | Use `auto` or `off` on Windows and macOS. |
| Calls answer `unavailable` "the workspace is busy" | A copy, delta or another call of that workspace is running; retry. |
| Calls answer `deadline_exceeded` | The tool took longer than `timeout_ms` or `call_timeout_s`; narrow the search or raise the timeout. |
| Log `the toolkit failed 5 times in 10m0s; workspace tools stay off` | Look at the `workspace tools: toolkit:` lines before it, fix the cause, restart the node. |
| JS tests fail with `ERR_ACCESS_DENIED` on another machine | The tests must run from a folder without `,` or `*` in its path. |
