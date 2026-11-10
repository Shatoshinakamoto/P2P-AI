# Task board toolkit (`task-board`)

## 1. Overview
A small shared task list per project that models and people keep up to date. Tools: `task_list` (read), `task_add` and `task_update` (write). It is on when the context pool is on (`GATEWAY_CONTEXT_POOL`). Chosen by Pheonix on 2026-11-10 (writable board with approval). It complements autopilot missions: the board is a plain list, missions are goals with acceptance checks.

## 2. How it works
Tasks live in `tasks.json` inside the project's pool folder (`internal/contextpool/tasks.go`), so they are deleted with the project and on key purge. A task has `id` (`t1`, `t2`, ...), `title` (120 bytes), `status` (`todo`, `doing`, `blocked`, `done`), `note` (500 bytes), `updated_at`. At most 200 tasks. Reads and changes are serialized under one lock per gateway.

| Tool | Arguments | Result |
|---|---|---|
| `task_list` | `status` (optional filter) | `tasks[{id, title, status, note, updated_at}]`, `total` |
| `task_add` | `title`, `note`, `status` (default `todo`) | `task` |
| `task_update` | `id`, and at least one of `status`, `title`, `note` (empty note clears it) | `task` |

## 3. How it is secure
- Writes need the editor role (tool route, MCP write session) and, in agent runs, the run owner's approval for every call, bound to the arguments by SHA-256 (AC-3, OWASP LLM06). Chat completions with `p2p.tools` stay read-only.
- Arguments are allow-listed by type, length and status word (CWE-20); stored text is cleaned of control and bidi characters (CWE-117).
- Bounded count and lengths (CWE-770); atomic 0600 file writes; size-capped reads.
- The board is returned as untrusted project content (OWASP LLM01): a task text never changes what a tool may do.

## 4. How to use it
```
curl -s -X POST $GW/v1/projects/$PID/workspace/tools/task_add -H "Authorization: Bearer $KEY" \
  -d '{"arguments":{"title":"Rotate signing key","status":"doing"}}'
curl -s -X POST $GW/v1/projects/$PID/workspace/tools/task_list -H "Authorization: Bearer $KEY" -d '{"arguments":{}}'
```
In an agent run, name the tools in `tools`; each add or update appears as a pending approval (`access: "write"`).

## 5. Dependencies
Standard library only. No CVE check needed.

## 6. Limitations and known risks
One board per project, no delete tool, no assignees or due dates. Two gateway replicas with separate disks keep separate boards.

## 7. Troubleshooting
`board_full`: 200 tasks; mark old ones done and reuse them. `invalid_argument`: see the argument limits above. 503 `service_unavailable`: the context pool is off.
