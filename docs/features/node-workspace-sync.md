# Node workspace sync (Go gateway and Go node)

Code: `P2P-AI-Gateways/Go/internal/gateway/node_workspace.go` (sync routes, fetch grants, the node file route),
`node_workspace_prune.go` (the keep-list), `projects_api.go` and `admin_data_api.go` (drop the node copy when a
project is deleted), `config.go` (`GATEWAY_WORKSPACE_SYNC`); `P2P-AI-Nodes/Go/internal/node/workspace_sync.go`
(`workspace_materialize`, `workspace_drop`, the `WORKSPACE` policy gate), `workspace_prune.go` (`workspace_prune`),
`node.go` (dispatch and capabilities). Tests: `node_workspace_test.go` and `node_workspace_prune_test.go` in the
gateway, `workspace_sync_test.go` and `workspace_prune_test.go` in the node. Design context:
[files-workspaces-agents-mcp-design.md](files-workspaces-agents-mcp-design.md), decisions D7 and D8, slices D1 and D2a.
Builds on [projects-and-workspaces.md](projects-and-workspaces.md) and [node-approval.md](node-approval.md). Wire
format: [NODE-SPEC section 3.4](../../P2P-AI-Nodes/spec/NODE-SPEC.md).

## 1. Overview

A project's workspace (slice C) lives on the gateway. Agent runs and tools (slices E and F) will work on files on the
node that runs the job, so the node needs an exact copy of a given workspace version. This feature makes that copy:

- An editor asks the gateway to copy the project's current version to a node.
- The gateway picks an eligible Go node and sends it a signed `workspace_materialize` command listing every file
  with its path, size and SHA-256.
- The node downloads what it does not already have, checks every byte against the signed list, and swaps the
  complete tree in. A file it already holds with the same digest is reused, so a second copy of a slightly changed
  project moves only the changed files.
- Deleting the project tells the node to delete its copy (`workspace_drop`). A node that was away when that
  happened, or whose project moved to another node, deletes the copy when it next attaches (the keep-list).

It is **off by default** (`GATEWAY_WORKSPACE_SYNC`), because it sends project files to a contributor's machine.
Nothing uses the copy yet. Slice D2 brings changes made on the node back as a new version, and slice E runs agents on
the copy.

## 2. How it works

```mermaid
sequenceDiagram
  participant C as Client (editor key)
  participant G as Gateway (API port)
  participant L as Gateway (node port)
  participant N as Go node
  C->>G: POST /v1/projects/{id}/workspace/sync
  G->>G: pick node, make grant (random, 15 min), keep only its hash
  G-->>C: 202 {state: pending, peer_id, version}
  N->>L: POST /v1/node/heartbeat (session)
  L-->>N: signed workspace_materialize {files[path, sha256, bytes, file_id], manifest_sha256, grant}
  loop each file not already held with the same digest
    N->>L: GET /v1/node/files/{file_id} (session + X-P2P-Grant)
    L-->>N: bytes (checked against the granted size and digest first)
  end
  N->>N: verify sizes and SHA-256, build hidden folder, swap in
  N->>L: POST /v1/node/command_result {workspace_id, version, files, bytes, manifest_sha256}
  L->>L: compare with what was sent, end the grant
  C->>G: GET /v1/projects/{id}/workspace/sync
  G-->>C: 200 {state: ready, files_fetched, files_reused}
```

### Choosing a node

A node is eligible when all of these hold:

- it is attached on the node port and has sent capabilities;
- it is approved, when node approval is on (`GATEWAY_NODE_REQUIRE_APPROVAL`);
- its last heartbeat is within `GATEWAY_HEARTBEAT_TIMEOUT_SEC`;
- it advertises `"workspace": {"features": ["sync_v1", ...], ...}` (today only the Go node does);
- the project fits the limits it advertises: file count (`max_files`), total size (`max_bytes`) and largest file
  (`max_file_bytes`).

The node that holds the previous copy is preferred, so unchanged files are reused. Otherwise the gateway takes the
eligible node with the fewest running jobs (ties by peer id). When the copy moves to another node, the gateway also
sends `workspace_drop` to the node that held it, if that node is still attached.

### Keep-list

Each time a node starts a session and sends its capabilities, a node that advertises `prune_v1` gets one signed
`workspace_prune {keep: [...]}` command. `keep` lists every copy this gateway has sent to that node, in any state.
The node deletes every other copy that workspace sync made: folders named `prj-<32 hex>`, their `.meta-…json` files
and hidden `.sync-`/`.old-` leftovers. It never touches other folders under `workspace_root`, such as job
workspaces, and it skips a copy that is being built or dropped at that moment.

This covers what `workspace_drop` cannot reach: a node that was offline when its project was deleted, a node that
held a copy before the project moved, and copies from before a gateway restart (the gateway's copy state is in
memory, so after a restart the list is empty and nodes delete their copies; the next `POST` copies again). The
keep-list is computed under the same lock that starts copies, so a copy being started is always on it. A list longer
than 10000 ids is not sent. A gateway with `GATEWAY_WORKSPACE_SYNC` off sends an empty list, so turning the feature
off removes the copies from nodes as they reattach.

### Gateway routes (API port, `Authorization: Bearer <api key>`)

| Method | Path | Role | Success | Errors |
|---|---|---|---|---|
| `POST` | `/v1/projects/{id}/workspace/sync` | editor | 202 copy started (`state: pending`); 200 when the current version is already on a live node (nothing is sent) | 403 viewer, 404 no access, 409 `sync_in_progress`, 413 `too_large` (over 10000 files), 503 `service_unavailable` (feature off), `no_capacity` (no eligible node), `busy` (16 copies running, or the node's command queue is full) |
| `GET` | `/v1/projects/{id}/workspace/sync` | viewer | 200 state of the last copy | 404 no access, 503 feature off |

The 200 answer to `POST` needs the same version and manifest, a node that is still online and approved, and the
same node session the copy was made on. A node that authenticated again may have restarted with an empty folder, so
its copy is sent again (unchanged files are reused).

State object:

| Field | Type | Meaning |
|---|---|---|
| `object` | string | `workspace.sync` |
| `project_id` | string | The project |
| `state` | string | `none` (never copied), `pending`, `ready`, `failed`, or `stale` (was ready, but the node left or restarted since) |
| `peer_id` | string | Node that holds or receives the copy |
| `workspace_id` | string | Folder name on the node, `prj-<project id>` |
| `version` | integer | Workspace version copied |
| `file_count`, `bytes` | integer | Size of that version |
| `started_at`, `finished_at` | integer | Unix seconds (`finished_at` once not pending) |
| `files_fetched`, `files_reused` | integer | Downloaded and reused files (once not pending) |
| `error` | string | Why it failed or is stale (table below) |

| `error` | Meaning |
|---|---|
| `invalid_argument`, `resource_exhausted`, `permission_denied`, `data_loss`, `unavailable`, `aborted`, `internal` | The node refused or failed (codes in section 7) |
| `node_error` | The node answered with a code outside that list (its text is never shown) |
| `manifest_mismatch` | The node reported a different workspace, version, count, size or manifest digest |
| `node_offline` | The node stopped sending heartbeats |
| `node_restarted` | The node authenticated again (a restart loses a running copy) |
| `timeout` | No answer within 15 minutes |
| `gateway_stopping` | The gateway shut down during the copy |

### Node port route (`GATEWAY_NODE_LISTEN`)

`GET /v1/node/files/{file_id}` with `Authorization: Bearer <session token>` and `X-P2P-Grant: <grant>`.

| Answer | When |
|---|---|
| 200, `application/octet-stream`, `Content-Length`, `X-Content-SHA256`, `Cache-Control: no-store`, `X-Content-Type-Options: nosniff` | The grant belongs to this node, has not ended and lists this file id |
| 401 | No or unknown session token |
| 403 `forbidden` | Another node's grant, an ended grant, a file id the grant does not list, or more than `3 × files + 16` fetches on one grant |
| 404 `not_found` | Malformed file id or grant, or the file is gone |
| 409 `conflict` | The stored record no longer has the granted size and digest |
| 429 | The per-IP rate limit (`GATEWAY_IP_RATE_RPS`, `GATEWAY_IP_RATE_BURST`), with `Retry-After` |

The write deadline grows with the file size (60 s plus 1 s per 64 KiB), so large files on slow links finish.

### On the node

1. The command passes the usual envelope checks (NODE-SPEC section 3.1), then the `WORKSPACE` policy (mode not `DISABLED`,
   trusted gateway, origin allowed by the node's mode).
2. The file list is checked again: canonical relative paths, no control characters, no Windows device names or
   trailing dots or spaces, no duplicate paths even ignoring case, no file used as a directory, digests and ids in
   the right format, sizes within the node's limits, and totals that match `total_bytes` and `manifest_sha256`.
3. The node builds the tree in a new hidden folder `.sync-<workspace id>-<random>` under `workspace_root`. A file the
   current copy holds with the same size and digest is copied locally; any other file is downloaded. A download that
   gets 429 or 503 is tried up to 5 times in all, waiting as `Retry-After` says (at most 30 s each).
4. Every file is written with `O_EXCL` and mode 0600, at most the declared size plus one byte is read, and the
   SHA-256 must match the signed one.
5. Only a complete tree is swapped in (old tree moved to `.old-…`, new tree renamed into place, old tree deleted).
   On any error the old copy stays as it was and the hidden folder is removed. The node also writes
   `.meta-<workspace id>.json` (version, manifest, file list) for slice D2.
6. One materialize or drop runs per workspace at a time; a second one answers `aborted`.
7. `workspace_prune` checks every `keep` entry (`prj-` and 32 lower-case hex, at most 10000) before it deletes
   anything; one malformed entry refuses the whole command with `invalid_argument` and deletes nothing. It answers
   `{removed, kept, busy}`.

## 3. How it is secure

Threat model (STRIDE) and controls:

| Threat | Control | Standard |
|---|---|---|
| Information disclosure: project files reach a machine the operator did not choose | Off by default; only approved (when approval is on), online nodes that advertise the feature; editors only can start a copy | CISA Secure by Design defaults, NIST AC-3, AC-6, OWASP API1/API5 |
| Elevation: one node reads files of another project or another node's copy | A grant is random (256 bits), names one peer, one project's records and the exact file ids of one command, ends with the copy or after 15 minutes, and only its SHA-256 is stored | CWE-639, CWE-613, NIST AC-6, IA-5 |
| Spoofing: something other than the node uses a grant | The fetch also needs the node's live session token | CWE-306, NIST IA-2 |
| Tampering in transit or at rest | Sizes and digests travel in the Ed25519-signed command; the node checks every byte; the gateway checks the stored record before sending and compares the node's manifest digest after | NIST SI-7, CWE-345, CWE-354 |
| Tampering on the node: path tricks in names | Paths re-validated on the node (defense in depth); tree built in a folder no command can address; `O_EXCL` 0600 files | CWE-22, CWE-41, CWE-59, CWE-67, CWE-178, CWE-732 |
| Denial of service | Per-node limits checked on both sides; reads capped at the declared size plus one byte; at most 10000 files per command, 16 copies per gateway, one per project; fetches per grant capped; per-IP rate limit | CWE-400, CWE-770, NIST SC-5 |
| Repudiation | Starts, results and refused fetches are logged with key id, project id, peer id and counts, never file names or contents | NIST AU-2, AU-3, CWE-532 |
| Information disclosure through errors | Node error text is dropped; users see only codes from a fixed list | CWE-209 |
| Information left behind: copies of deleted or moved projects on nodes that were away | Keep-list on every new node session; drop sent to the old node when a project moves; only names workspace sync creates are deleted, a malformed list deletes nothing | NIST SI-12, CWE-459 |
| Stale state: a copy reported as present after the node lost it | A copy is tied to the node session; a restart makes it `stale` and the next request copies again | NIST SI-7 |
| Workspace commands bypassing policy | Every `workspace_*` and `archive_*` command now goes through the `WORKSPACE` policy decision (before this change they skipped it) | NIST AC-3 |

Following these controls does not by itself make a deployment compliant with any standard; that needs an assessment.

## 4. How to use it

### Gateway configuration

| Key | Type | Default | Allowed | Required | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_WORKSPACE_SYNC` | boolean | `false` | `1`, `true`, `yes`, `on` turn it on (any case); anything else is off | no | Lets editors copy project files to attached Go nodes. Needs `GATEWAY_NODE_LISTEN`; the gateway refuses to start otherwise. Keep it off unless the nodes are trusted with the files; turn on `GATEWAY_NODE_REQUIRE_APPROVAL` when nodes belong to other people. |

Related settings: `GATEWAY_NODE_LISTEN`, `GATEWAY_NODE_REQUIRE_APPROVAL` ([node-approval.md](node-approval.md)),
`GATEWAY_HEARTBEAT_TIMEOUT_SEC` (default 30), `GATEWAY_IP_RATE_RPS` and `GATEWAY_IP_RATE_BURST` (default 20 and 40),
`GATEWAY_WORKSPACE_DIR` ([projects-and-workspaces.md](projects-and-workspaces.md)). The Compose files do not set
`GATEWAY_WORKSPACE_SYNC`; add it to the gateway's `environment` to use it there.

### Node configuration

The Go node needs nothing new. `workspace_root` in `node.json` (string, absolute path, default
`<temp dir>/p2pnode-workspaces`, created with mode 0700) is where copies go. In the Docker images the default is on
the `/tmp` tmpfs, so copies disappear when the container restarts; the gateway then reports `stale` and copies again.
Node limits are the built-in workspace limits: 5000 files, 512 MiB per workspace, 32 MiB per file.

### Copy a project to a node

```bash
# Placeholders: $GW is the gateway API URL, $KEY an editor's API key, $P a project id.
curl -sS -H "Authorization: Bearer $KEY" -X POST "$GW/v1/projects/$P/workspace/sync"
# 202 {"object":"workspace.sync","state":"pending","peer_id":"…","workspace_id":"prj-…","version":3,…}

# Poll until it is not pending.
curl -sS -H "Authorization: Bearer $KEY" "$GW/v1/projects/$P/workspace/sync"
# 200 {"state":"ready","version":3,"file_count":2,"bytes":36,"files_fetched":2,"files_reused":0,…}

# Asking again for the same version answers at once and sends nothing.
curl -sS -H "Authorization: Bearer $KEY" -X POST "$GW/v1/projects/$P/workspace/sync"
# 200 {"state":"ready",…}
```

After a new commit, the same `POST` copies the new version; unchanged files are reused (`files_reused`). Deleting the
project (`DELETE /v1/projects/{id}`, or the operator purge in
[retention-and-data-deletion.md](retention-and-data-deletion.md)) sends `workspace_drop` to the node that holds the
copy. A node that was offline then deletes it when it next attaches.

### Local check with the real binaries

The gateway with `GATEWAY_NODE_LISTEN=127.0.0.1:18190`, `GATEWAY_WORKSPACE_SYNC=true`, `GATEWAY_ENROLL_TOKEN`,
`GATEWAY_NODE_KEY_FILE` and `GATEWAY_NODE_PUBKEY_FILE`, and a Go node whose `node.json` has `gateway_url`
`http://127.0.0.1:18190`, `gateway_public_key_hex` from the pubkey file, `enroll_token_file` and `workspace_root`.
Then the commands above; the node's copy is at `<workspace_root>/prj-<project id>/` with files in mode 0600. To see
the keep-list, copy two projects, restart the gateway with the same `GATEWAY_STATE_FILE` and node key file, and watch
the node log `workspace sync: prune removed 2 copy(ies)` once it reattaches.

## 5. Dependencies

Go standard library only, in both the gateway and the node (`crypto/sha256`, `net/http`, `os`, `regexp`). No module
was added; both `go.mod` files are unchanged. CVE status: no new third-party code. The Go toolchain itself should be
checked with `govulncheck ./...` in `P2P-AI-Gateways/Go` and `P2P-AI-Nodes/Go`; that check could not run in the cloud
session (vuln.go.dev is not reachable there) and was not performed for this change.

## 6. Limitations and known risks

- **Go node only.** The Python, Rust, TypeScript and C++ nodes do not advertise `sync_v1`, so they are never chosen.
- **Copies on nodes that stay attached.** A node that stays attached but stops being eligible (for example its
  approval is revoked) keeps its copy until the project moves to another node or it starts a new session. A node
  operator can delete `prj-*` folders and `.meta-*.json` files under `workspace_root` at any time; the gateway copies
  again when needed.
- **State is in gateway memory.** A gateway restart forgets copy state, so reattaching nodes delete their copies
  (keep-list) and the next `POST` downloads every file again. With several replicas, each replica knows only the
  copies it started; a node that moves to another replica deletes copies the first one made.
- **Node changes are not brought back yet.** The copy is meant to be read. A `workspace_write` to the same folder
  while a copy runs is lost when the new tree is swapped in. Slice D2b adds deltas with version checks.
- **Rate limit.** File fetches share the per-IP rate limit (20 requests per second by default) with heartbeats, so a
  workspace of thousands of small files takes minutes. The node retries on 429.
- **The node operator can read the files.** That is inherent in running work on someone else's machine: enable this
  only for nodes you trust with the data, and use node approval.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| 503 `service_unavailable` | `GATEWAY_WORKSPACE_SYNC` is off | Set it to `true` (needs `GATEWAY_NODE_LISTEN`) |
| Gateway exits: `GATEWAY_WORKSPACE_SYNC needs GATEWAY_NODE_LISTEN` | Sync on without the node port | Set `GATEWAY_NODE_LISTEN`, or turn sync off |
| 503 `no_capacity` | No attached, approved, online Go node whose limits fit | Check `GET /v1/admin/nodes/attached`; approve the node; split very large projects |
| 409 `sync_in_progress` | A copy of this project is running | Poll `GET …/workspace/sync` |
| `failed`, `data_loss` | A downloaded file did not match its digest | Retry; if it repeats, check the gateway's `GATEWAY_ATTACHMENT_DIR` disk |
| `failed`, `aborted` | The project changed during the copy (409/404 on a fetch), or another copy of the same workspace was running on the node | Retry |
| `failed`, `permission_denied` | The node's policy refused (`DISABLED` mode, untrusted gateway, or an origin its mode does not allow), or the gateway refused a fetch | Check the node's `mode` and `gateway_id` |
| `failed`, `resource_exhausted` | The project is larger than the node allows | Use a node with larger limits |
| `failed`, `unavailable` | The node could not reach the gateway's node port, or its session expired | Check connectivity; retry |
| `stale`, `node_restarted` | The node restarted after the copy | `POST` again |
| Node log `workspace sync: prune removed N copy(ies)` after a gateway restart | Expected: the restarted gateway lists no copies | `POST` again for the projects you need on the node |
| Gateway log `keep-list for peer … not sent` | More than 10000 copies on one node | Delete unused projects; the node keeps all copies until then |
| Node log `workspace sync: workspace … copied but its manifest was not saved` | Disk full or read-only `workspace_root` | Free space; the copy itself is in place |
