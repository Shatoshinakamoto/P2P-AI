# Retention and data deletion (Go gateway)

Code: `P2P-AI-Gateways/Go/internal/gateway/admin_data_api.go` (operator routes), `config.go` (retention settings),
`uploads_api.go`, `attachments_api.go` and `artifacts_api.go` (expiry on new records), `attachments.go`
(`OwnerStats`, `DeleteOwners`), `projects.go` (`All`, `Transfer`, `PurgeOwner`), `internal/uploads/manager.go`
(`OwnerUsage`, `PurgeOwner`). Design context: [files-workspaces-agents-mcp-design.md](files-workspaces-agents-mcp-design.md),
slice H (gateway part). Builds on [upload-sessions.md](upload-sessions.md),
[artifacts-and-exports.md](artifacts-and-exports.md) and [projects-and-workspaces.md](projects-and-workspaces.md).

## 1. Overview

Two gaps are closed here:

- **Files were kept forever.** Uploads and job outputs stayed until someone deleted them. Two settings now give them
  a lifetime, after which the gateway deletes them. Both are off by default, so nothing changes until an operator
  chooses a period.
- **Deleting an API key left its data behind.** `DELETE /v1/admin/keys/{id}` revokes the key, but its files, upload
  sessions and projects stayed on disk, and nobody could manage or delete them any more. Operators can now see what a
  key holds, delete all of it, find projects whose owner key is gone, and give a project to another key.

Use them for data minimization, for erasure requests ("delete everything of this user"), and to hand a project over
before an owner key is retired.

## 2. How it works

```mermaid
flowchart LR
  subgraph Retention
    U[POST /v1/files, upload session complete] -- expires_at = now + FILE_RETENTION_SEC --> S[(Attachment store)]
    J[registerArtifact, no own TTL] -- expires_at = now + ARTIFACT_RETENTION_SEC --> S
    W[Workspace commit] -- copy, no expiry --> S
    T[Sweep, every minute] -- delete expired record and content --> S
  end
  subgraph Operator
    A[Admin key] -- GET/DELETE /v1/admin/keys/id/data --> G[Gateway]
    A -- GET /v1/admin/projects, POST .../owner --> G
    G --> UP[(Upload sessions)]
    G --> PS[(Project store)]
    G --> S
  end
```

### Retention

| Record | Lifetime |
|---|---|
| File uploaded with `POST /v1/files` or an upload session | `GATEWAY_FILE_RETENTION_SEC` from the moment it is stored |
| Job output registered by the gateway | Its own lifetime if the caller gave one, otherwise `GATEWAY_ARTIFACT_RETENTION_SEC` |
| ZIP export | `GATEWAY_EXPORT_TTL_SEC` ([artifacts-and-exports.md](artifacts-and-exports.md)), unchanged |
| Workspace file of a project | No expiry. It lives as long as the project, or the snapshot that lists it |
| Upload session | `GATEWAY_UPLOAD_SESSION_TTL_SEC` ([upload-sessions.md](upload-sessions.md)), unchanged |

An expired record is hidden at once (404 on every route, left out of listings) and the sweep, which runs once a
minute, deletes the record and its content file. A file placed into a workspace is a separate record (a hard link or
copy), so the workspace keeps working after the upload it came from expires. `GET /v1/files/{id}` shows
`expires_at` (Unix seconds) when a record has one.

### Operator routes (all need the admin key)

| Method | Path | Success | Purpose |
|---|---|---|---|
| `GET` | `/v1/admin/keys/{key_id}/data` | 200 `key.data` | What a key holds on this replica: file count and bytes, upload sessions and reserved bytes, the projects it owns (name, file, member and snapshot counts, bytes), how many projects it is a member of, its quota use, and whether the key still exists |
| `DELETE` | `/v1/admin/keys/{key_id}/data` | 200 `key.data.purged` | Delete all of that: upload sessions with their staged parts, its own files, artifacts and exports, the projects it owns with every workspace record, snapshot and session, and its memberships in other projects. Works for deleted keys |
| `GET` | `/v1/admin/projects` | 200 list | Every project, newest first, metadata only. `?owner=<key id>`, `?orphaned=1` (owner key no longer exists), `?limit=` (1 to 1000, default 200), `?offset=` |
| `POST` | `/v1/admin/projects/{id}/owner` | 200 project | Body `{"owner_key_id": "k..."}`. Makes an existing user key the owner. The previous owner loses access; the new owner stops being a member. The response adds `previous_owner_key_id` |

`{key_id}` is a user key id (`k` and 10 hex digits) or `admin-root`; `{id}` is a 32-hex project id. Anything else
under these paths answers 404 before any lookup. `DELETE /v1/admin/keys/{id}` now also returns `data_kept`, the same
summary as `GET .../data`, so the operator sees what is left after revoking a key.

The purge response:

| Field | Meaning |
|---|---|
| `complete` | `true` only if everything was removed. `false` if a record could not be removed, an upload session was busy, or the project store failed |
| `files_deleted`, `bytes_freed` | Records removed, the key's own and those of its deleted projects, and their bytes |
| `upload_sessions_aborted`, `upload_sessions_busy` | Sessions removed; sessions left because a part was being written or the file was being assembled at that moment |
| `projects_deleted`, `memberships_removed` | Projects removed; other projects the key was removed from |
| `records_not_removed` | Records whose content file could not be deleted. They stay listed so a repeated purge retries them |
| `project_store_error` | A project file could not be removed or saved; the project stays and a repeated purge retries it |

A purge is safe to repeat. When `complete` is `false`, fix the cause (see section 7) and send the same `DELETE` again.

## 3. How it is secure

Threats (STRIDE): a user key reading another key's data summary or purging data (elevation of privilege), an operator
mistake that deletes the wrong data or hands a project to a key that should not own one (tampering), a purge that
reports success while data is still on disk (repudiation, failed erasure), log entries that leak file names, and a
retention setting that deletes files far sooner than intended.

| Threat | Control | Reference |
|---|---|---|
| A user key on operator routes | Every route calls the admin check first; a user key gets 403, no key 401 | NIST AC-3, AC-6, OWASP API5:2023 |
| Malformed or crafted ids (`../`, `project:<id>`, upper case) | Key ids and project ids are matched against fixed patterns before any lookup; no match is 404 | CWE-22, NIST SI-10 |
| A project given to the admin key, a pseudo-owner or a deleted key | The new owner must match the user-key pattern and exist in the key store | NIST AC-6, CWE-269 |
| A transfer pushing a key past its project cap | The cap (100 projects) is checked under the store lock; 409 `limit_reached` | CWE-770 |
| "Deleted" data still on disk | Content files are removed, not only index entries; a record whose file cannot be removed stays listed and is counted in `records_not_removed`; `complete` is `false` unless everything went | NIST MP-6 (intent, for logical deletion), SI-12, CWE-636 |
| Memory and disk disagreeing after a failed save | Membership removals and transfers are undone in memory when the project file cannot be written | CWE-636 |
| Data of other keys removed by a purge | Only records owned by the key or by projects it owns are matched; a file the key placed into someone else's project belongs to that project and stays | CWE-639 |
| Leaking content through admin views | Listings and summaries return counts, sizes, ids and project names only, never file names, manifests or content; the list is bounded by `limit` | CWE-200, CWE-400 |
| Audit | Every purge and transfer is logged with key ids, project ids and counts, never file names or contents | NIST AU-2, AU-3, CWE-532 |
| A typo deleting files minutes after upload | Retention is 0 (off) or 3600 to 315360000 whole seconds; anything else stops the gateway at start-up | NIST SI-10, CM-6 |
| Workspaces losing files to retention | Workspace copies never get an expiry; they go with their project | Availability |

These are engineering controls, not a compliance claim. Whether the deletion is enough for a given legal erasure
duty, and which retention periods to set, is the operator's decision (see the templates in
[../policies/README.md](../policies/README.md)).

## 4. How to use it

### Configuration (gateway environment)

| Variable | Type | Default | Allowed | Required | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_FILE_RETENTION_SEC` | integer seconds | `0` (keep until deleted) | `0`, or `3600` .. `315360000` (1 hour to 10 years) | no | Lifetime of each uploaded file from the moment it is stored. Shorter is better for data minimization; pick it from your published retention policy. Applies to files stored after the setting is set. |
| `GATEWAY_ARTIFACT_RETENTION_SEC` | integer seconds | `0` (keep until deleted) | same | no | Lifetime of a job output registered without its own lifetime. |

Both are read at start-up; restart the gateway to change them. Neither is a secret.

Example for a deployment that keeps uploads for 30 days and job outputs for 90 days:

```bash
GATEWAY_FILE_RETENTION_SEC=2592000
GATEWAY_ARTIFACT_RETENTION_SEC=7776000
```

### Handle an erasure request or retire a key

```bash
GW=https://gateway.example.internal       # placeholder
ADMIN_KEY_FILE=/run/secrets/gateway_admin  # read the admin key from a file, never type it on a command line
admin=(-H "Authorization: Bearer $(cat "$ADMIN_KEY_FILE")"); json=(-H 'Content-Type: application/json')
KEY_ID=k0123456789                         # the key to retire

# 1. See what the key holds.
curl -sS --fail-with-body "${admin[@]}" "$GW/v1/admin/keys/$KEY_ID/data" | jq .

# 2. Revoke it first, so it cannot add data while you work. The response shows what is left (data_kept).
curl -sS --fail-with-body "${admin[@]}" -X DELETE "$GW/v1/admin/keys/$KEY_ID" | jq .data_kept

# 3. Optional: keep a project by giving it to another existing key.
curl -sS --fail-with-body "${admin[@]}" "$GW/v1/admin/projects?owner=$KEY_ID" | jq '.data[] | {id, name, member_count}'
curl -sS --fail-with-body "${admin[@]}" "${json[@]}" -d '{"owner_key_id":"k9876543210"}' \
  "$GW/v1/admin/projects/<project id>/owner" | jq '{id, name, owner_key_id, previous_owner_key_id}'

# 4. Delete the rest and check that it is complete.
curl -sS --fail-with-body "${admin[@]}" -X DELETE "$GW/v1/admin/keys/$KEY_ID/data" | jq '{complete, files_deleted, projects_deleted}'
```

### Find and clean up orphaned projects

```bash
curl -sS --fail-with-body "${admin[@]}" "$GW/v1/admin/projects?orphaned=1&limit=100" | jq '.data[] | {id, name, owner_key_id, bytes}'
# Then either transfer each one (step 3 above) or purge its old owner (step 4).
```

With several gateway replicas, run the purge on each replica: files and projects are stored per replica (the
responses say `"scope": "this replica"`).

## 5. Dependencies

Go standard library only; `go.mod` is unchanged. A live `govulncheck` could not run from the cloud session
(vuln.go.dev is blocked there); run `govulncheck ./...` in `P2P-AI-Gateways/Go` before a release.

## 6. Limitations and known risks

- **New records only.** Retention applies to files stored after it is set; older files keep their previous lifetime
  (usually none). To apply a new policy to old files, purge or delete them.
- **Per replica.** Each replica has its own files and projects. Run the summary and the purge on every replica.
- **Logical deletion.** Content files are unlinked, not overwritten. On copy-on-write or SSD storage the blocks may
  stay readable until reused. Use encrypted volumes (NIST SC-28) so that destroying the volume key is the media
  sanitization step (NIST SP 800-88 cryptographic erase). Backups made with `scripts/backup.py` still hold the data
  until they age out.
- **Busy upload sessions** (a part being written, or the file being assembled during the purge) are left and reported
  in `upload_sessions_busy`; they expire with the session lifetime, or repeat the purge a minute later.
- **Purging a live key.** If the key still exists it can upload while the purge runs. Revoke the key first, as in the
  example.
- **Files placed into another key's project** belong to that project and are not purged with the key. Remove them
  through that project if they must go too.
- **No user-facing self-service.** A key cannot delete all of its own data in one call; it can delete its files and
  projects one by one through the normal routes.

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| Gateway exits with `GATEWAY_FILE_RETENTION_SEC must be 0 (keep) or 3600..315360000 whole seconds` | Value below an hour, above ten years, negative or fractional | Use whole seconds in the range, or `0` |
| 403 `admin key required` | A user key was used | Use the admin key |
| 404 on `/v1/admin/keys/.../data` | The id is not `k` plus 10 lower-case hex digits or `admin-root` | Copy the id from `GET /v1/admin/keys` |
| 400 `owner_key_id must be an existing user key id` | The target is the admin key, a deleted key, or misspelled | Create or pick an existing user key |
| 409 `limit_reached` on a transfer | The target already owns 100 projects | Delete or transfer some of its projects first |
| Purge says `complete: false`, `records_not_removed` > 0 | A content file could not be deleted (permissions, read-only volume, something else holding the path) | Check the gateway log, fix the volume, repeat the purge |
| Purge says `project_store_error: true` | A project file could not be removed or saved | Check the gateway log and the workspace volume, repeat the purge |
| Purge says `upload_sessions_busy` > 0 | An upload was in progress | Repeat the purge after a minute |
| A file is gone sooner than expected | Retention is set | Check `expires_at` on `GET /v1/files/{id}` and the two settings |
