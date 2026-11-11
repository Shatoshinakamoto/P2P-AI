# Workspace snapshots: save the whole copy, put it back when a change fails

Status: **available since 2026-11-11** (toolkit `fs-workspace` 1.3.0 in the Go node; Go gateway tool table). Requested
by Pheonix (more tool capability so small models get further) and by the Autopilot thread (rollback of a failed
attempt, and trying a change several times to keep the best result). Proposed in
[tool-capability-plan.md](tool-capability-plan.md).

## 1. Overview

A model that edits files makes mistakes, and a small model makes more of them. Until now the only way back was to undo
each edit by hand, which a small model does badly. A snapshot is a full copy of the files of a project's node copy,
saved in one call and restored in one call:

| Tool | Access | Arguments | Result |
|---|---|---|---|
| `workspace_snapshot` | write | `label?` (at most 80 characters) | `{snapshot_id, manifest_sha256, files, bytes, skipped, kept, max}` |
| `workspace_restore` | write | `snapshot_id` (16 hex characters) | `{snapshot_id, manifest_sha256, restored, removed, unchanged}` |
| `workspace_snapshots` | read | none | `{snapshots: [{snapshot_id, created_at, label, files, bytes, manifest_sha256}], max}`, oldest first |
| `workspace_snapshot_drop` | write | exactly one of `snapshot_id` and `all: true` | `{dropped: [ids], kept}` |

A restore makes the workspace equal to the snapshot: files that differ are replaced, files and folders created since
are deleted, deleted files come back, and empty folders are kept. Files that did not change are not touched.

`manifest_sha256` uses the same formula as the manifest of a copy ([node-workspace-sync.md](node-workspace-sync.md)):
SHA-256 over path, SHA-256 and size of every file in path order. A snapshot taken right after a sync therefore has the
copy's own digest, and two snapshots with the same digest hold the same files.

## 2. How it works

```mermaid
flowchart LR
  M[model, client or Autopilot] -- "workspace_snapshot / workspace_restore" --> G[gateway: role, approval, tool table]
  G -- "signed workspace_tool" --> N[Go node: only project copies, workspace lock]
  N -- "MCP tools/call" --> T[fs-workspace toolkit, Node.js permission model]
  T -- "copy files, no links" --> S[(".snap-prj-ID" beside the copy)]
  S -- "verify every file, then apply" --> W[("prj-ID" the copy)]
```

- The tools are part of the node's built-in `fs-workspace` toolkit ([node-workspace-tools.md](node-workspace-tools.md)),
  in `toolkits/fs-workspace/snapshots.mjs`. The gateway lists them in its tool table like every other host tool, so they
  work on the direct tool route, in MCP sessions and in agent runs.
- Snapshots are kept on the node in the snapshot store of the copy, a folder beside it under the workspace root:
  `.snap-<workspace id>/<snapshot id>/` with `info.json`, `manifest.json` and `files/`. They are never inside the
  workspace, so they are not listed, searched, sent to the sandbox, or collected as changes of the project.
- A snapshot is written into `.new-<id>` and renamed when complete, so a snapshot is either whole or absent. A
  restore first checks the whole snapshot (manifest digest and the SHA-256 of every stored file) and only then changes
  the workspace; each restored file is written to a temporary file and renamed.
- The node removes the store of a copy when the copy is dropped, when it is pruned, and when a new version of the
  project replaces the tree (after a commit of the collected changes, or a fresh copy). From then on the project's own
  version history is the way back ([projects-and-workspaces.md](projects-and-workspaces.md)).
- Gateway code (Autopilot) calls the tools through `execWorkspaceTool` with a `toolCall`, as for any host tool. A node
  whose toolkit is older answers through the gateway with `409 tool_unavailable`, which is the signal to carry on
  without rollback.

## 3. How it is secure

Threat model: the arguments are written by a model (untrusted). The snapshot store is the node's own data, but a
damaged disk or a local attacker could change it. Other members of the project share the copy.

| Threat | Control | Standard |
|---|---|---|
| A snapshot id or label used to reach another folder | The store path comes from the node, never from an argument. The id must match `^[0-9a-f]{16}$` and be a listed snapshot; the label is stored as data only, with control characters replaced | CWE-22, CWE-20 |
| A tampered manifest that names `../x` or an absolute path | Every stored path passes the toolkit's path check again before use; a bad manifest is `failed_precondition` and nothing changes | CWE-22 |
| A damaged or altered snapshot applied to the workspace | The manifest digest and the SHA-256 of every stored file are verified before the first change | NIST SP 800-53 SI-7, CWE-354 |
| Links in the workspace used to copy or overwrite files outside it | The walk uses `lstat`, files are opened with `O_NOFOLLOW` and compared with what `lstat` saw, links are not copied; a restore removes a link itself, never its target | CWE-59, CWE-367 |
| Filling the node's disk | At most 4 snapshots per copy, each within the copy's own file and byte limits; a fifth is refused (an older one is never dropped silently); bounded walk depth, entry count and manifest size | CWE-400, CWE-770, NIST SC-5 |
| A viewer removing an editor's rollback points, or a model restoring on its own | Saving, restoring and dropping are write tools: editor role, and in agent runs each call waits for the approval of the run's owner. Listing is a read tool | NIST AC-3, AC-6, OWASP LLM06 |
| Snapshots left behind after a project is deleted or moved | Kept only for project copies (`prj-<id>`); removed on drop, prune and refresh. A read-only node keeps none | NIST SI-12, CWE-459 |
| Half-written files after a crash or a cancelled call | A snapshot becomes visible by one rename; restored files are written to a temporary file, flushed and renamed | CWE-362 |
| Host paths or OS messages in results | Results carry workspace-relative data; errors are fixed codes and messages | CWE-209 |
| The toolkit process reaching beyond the workspace root | Unchanged: Node.js permission model (reads and writes only below the workspace root, no child processes), no network namespace | CWE-250, NIST AC-6 |

A restore brings back files that were each written through an approved call or by a sync; it adds no new content. It
still counts as a write, because it deletes what was created since.

## 4. How to use it

Requirements: a Go node with `mcp_host.enabled` (toolkit 1.3.0 or later) holding the copy, and a gateway with
`GATEWAY_WORKSPACE_SYNC` and `GATEWAY_WORKSPACE_TOOLS` on. No new setting.

```bash
# Save a snapshot (editor role).
curl -sS -X POST "$GATEWAY/v1/projects/$PID/workspace/tools/workspace_snapshot" \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"arguments": {"label": "before-refactor"}}'
# {"structured": {"snapshot_id": "3f9c0a1b2d4e5f60", "manifest_sha256": "…", "files": 42, "bytes": 181234,
#                 "skipped": 0, "kept": 1, "max": 4}, "untrusted": true, …}

# List, restore, drop.
curl -sS -X POST "$GATEWAY/v1/projects/$PID/workspace/tools/workspace_snapshots" -H "Authorization: Bearer $KEY" -d '{}'
curl -sS -X POST "$GATEWAY/v1/projects/$PID/workspace/tools/workspace_restore" \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  -d '{"arguments": {"snapshot_id": "3f9c0a1b2d4e5f60"}}'
curl -sS -X POST "$GATEWAY/v1/projects/$PID/workspace/tools/workspace_snapshot_drop" \
  -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" -d '{"arguments": {"all": true}}'
```

In an agent run, allow the tools like any other (`"tools": ["read_file", "replace_in_file", "workspace_snapshot",
"workspace_restore"]`). A model's call to save, restore or drop waits for approval
([agent-runs.md](agent-runs.md)); saving and dropping a snapshot are not counted as changes of the run.

From gateway code:

```go
res, e := g.execWorkspaceTool(&toolCall{ctx: ctx, pr: pr, keyID: key.ID, key: key, need: need,
    tool: workspaceTools["workspace_snapshot"], args: Map{"label": "mission best"}, timeout: time.Minute}, "autopilot")
// e.code == "tool_unavailable": the copy's node has no snapshot tools; continue without rollback.
```

## 5. Dependencies

None added. The toolkit uses Node.js built-ins only (`node:crypto`, `node:fs`, `node:path`); the Go node and the
gateway use the Go standard library. Node.js 22.13 or later on the node, as before. No CVE check applies to this
change (no third-party package was added or updated).

## 6. Limitations & known risks

- **Disk use.** Up to 4 full copies of a workspace per project copy, on top of the copy itself (512 MiB by default, so
  at most about 2 GiB more per project). Drop snapshots you no longer need; they also go away with the next commit.
- **A restore that is cancelled or fails half-way** (deadline, full disk) leaves the workspace between the two
  states. Every file is whole, and running the same restore again completes it.
- **Not a version history.** Snapshots are removed when a new version of the project replaces the copy. Use the
  project's versions for anything you want to keep.
- **Links and special files are not part of a snapshot** (`skipped` counts them), and a restore removes them. Sync and
  the file tools never create links, so this only matters for a workspace changed by other means.
- **One node.** A snapshot lives on the node that holds the copy. If the copy moves to another node, the snapshots do
  not move with it.
- **A pending approval is not checked.** A restore does not look for write calls of other runs that still wait for
  approval; a write approved after a restore applies to the restored tree. Autopilot runs one step at a time, so it is
  not affected.
- **Go node only.** The other node implementations have no tool host.
- Tested in the cloud only (toolkit tests under the Node.js permission model, Go node and gateway tests). A run on a
  real stack and on Windows is requested from the PC batch.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `409 tool_unavailable` | The node that holds the copy runs a toolkit older than 1.3.0 or runs its tools read-only. Update the node, or carry on without snapshots |
| `resource_exhausted`: "already has 4 snapshots" | Drop one with `workspace_snapshot_drop`, then save again |
| `resource_exhausted`: "more files than this node snapshots" or "larger than this node snapshots" | The workspace exceeds the node's `max_entries` or `max_workspace_bytes`; these are the limits of the copy itself |
| `not_found`: "no such snapshot" | Wrong id, or the snapshot was removed by a commit, a fresh copy, a drop or a prune. List with `workspace_snapshots` |
| `failed_precondition`: "the snapshot is damaged and was not applied" | A stored file or the manifest no longer matches. The workspace was not changed. Drop the snapshot |
| `failed_precondition`: "snapshots are kept for project copies only" | The tool was called on a job workspace, not on a project copy |
| A listed snapshot shows `damaged: true` | Its `info.json` cannot be read. It still uses a slot; drop it |
| `skipped` is not 0 | The workspace holds links, special files or names that are not portable; they are not in the snapshot |
