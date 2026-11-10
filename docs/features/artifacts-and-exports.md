# Artifacts and ZIP exports (Go gateway)

Code: `P2P-AI-Gateways/Go/internal/gateway/artifacts_api.go` (routes, `registerArtifact`, ZIP builder),
`attachments.go` (job link, provenance, expiry, sweep). Design context:
[files-workspaces-agents-mcp-design.md](files-workspaces-agents-mcp-design.md), slice B. Builds on
[upload-sessions.md](upload-sessions.md).

## 1. Overview

An **artifact** is a file the platform made for you, as opposed to one you uploaded:

- a **generated** artifact is a job's output (a report, a patch, a ZIP of a workspace), registered by gateway code
  with the job id, node peer id and model that produced it. Today two kinds of jobs produce them: sandbox runs
  (`POST /v1/runs`, the verified output archive, [sandbox-runner.md](sandbox-runner.md)) and agent runs (each file a
  run writes with `write_file`, with the run id as `job_id`, [agent-runs.md](agent-runs.md#artifacts));
- an **export** is a ZIP you build from your own stored files with `POST /v1/exports`, with a checksum manifest.

Artifacts live in the same store as uploads (same ids, quotas, quarantine and hardened download), so the web app,
Hermes or any API client downloads them the same way and never sees node or host paths.

## 2. How it works

```mermaid
flowchart LR
  C[Client] -- POST /v1/exports {file_ids} --> G[Gateway]
  G -- owner + state check per id --> S[(Attachment store)]
  G -- re-hash each file, write ZIP + SHA256SUMS --> T[staging/export-*.tmp]
  T -- rename --> S
  J[Sandbox runs, agent runs] -- registerArtifact --> S
  C -- GET /v1/artifacts/{id}/download, Range --> G
```

### Routes (all need `Authorization: Bearer <api key>`)

| Method | Path | Success | Purpose |
|---|---|---|---|
| `GET` | `/v1/artifacts` (optional `?job_id=`) | 200 list | Your artifacts, newest first |
| `GET` | `/v1/artifacts/{id}` | 200 artifact | Metadata |
| `GET`, `HEAD` | `/v1/artifacts/{id}/download` | 200, 206, 304, 416 | Content with `Range`, `ETag` (SHA-256), same headers as `/v1/files/{id}/content` |
| `DELETE` | `/v1/artifacts/{id}` | 200 | Delete |
| `GET` | `/v1/jobs/{job_id}/files` | 200 list | Your artifacts of one job |
| `POST` | `/v1/exports` | 201 artifact | Build a ZIP. Body: `file_ids` (1 to `GATEWAY_EXPORT_MAX_FILES` ids of your files), `filename` (optional, `.zip` added) |

Artifact object: the file fields (`id`, `filename`, `bytes`, `sha256`, `mime_type`, `state`, `scan_status`,
`source` = `generated` or `export`, `created_at`, `expires_at` when set, `job_id` when set) plus `object: "artifact"`,
`download_url`, and for generated artifacts `peer_id` and `model_id`. Export responses also give `entries`.
Artifacts also appear in `GET /v1/files`; uploaded files do not appear under `/v1/artifacts`.

### Export ZIP layout

- One entry per selected file, at the top level, named by the file's stored (sanitized) name.
- Names that collide on a case-insensitive file system get ` (2)`, ` (3)`, ... before the extension. The comparison
  combines lower-casing with Unicode simple case folding, so `s.txt` and `ſ.txt` also count as the same name.
- Windows device names (`CON`, `NUL`, `COM0`-`COM9`, `COM¹`-`COM³`, `LPT0`-`LPT9`, `LPT¹`-`LPT³`, `PRN`, `AUX`) get a
  `_` prefix. Windows judges them by the text before the first dot, ignoring trailing spaces, so `NUL.tar.gz` is one.
- Letters with a second, equivalent Unicode spelling (such as the Angstrom sign) are replaced by `_`.
- Project exports (`POST /v1/projects/{id}/exports`) keep the workspace paths (`src/main.go`) as entry names; those
  paths already follow the rules in [projects-and-workspaces.md](projects-and-workspaces.md).
- `SHA256SUMS` lists `<sha256>  <entry name>` for every entry (the `sha256sum -c` format). A user file with that
  exact name is renamed.
- Entries are regular files (mode 0644). Text is deflated; PNG, JPEG, GIF, WebP, ZIP and PDF are stored.

Errors: 400 bad or duplicate ids, too many ids, bad filename; 404 an id that is not your available file;
409 `attachment_not_ready` (a selected file is quarantined or rejected) or `integrity_error` (a stored file no longer
matches its SHA-256); 413 selected files over `GATEWAY_UPLOAD_MAX_FILE_BYTES`; 429 `quota_exceeded` or `busy`
(an export of yours is running, or two exports are running gateway-wide).

### Registering a generated artifact (gateway code)

```go
rec, err := g.registerArtifact(ArtifactInfo{
    Owner: key.ID, JobID: job.ID, PeerID: peerID, ModelID: modelDigest,
    Filename: "report.md", TTL: 0, // 0 = GATEWAY_ARTIFACT_RETENTION_SEC, or kept until deleted when that is 0
}, reader)
```

It streams the reader into staging (capped at `GATEWAY_UPLOAD_MAX_FILE_BYTES`), checks the type allow-list against
the content, checks the owner's quota, stores the record with `source: generated` and queues a scan when a scanner is
configured. Errors wrap `uploads.ErrTooLarge`, `uploads.ErrQuota`, `uploads.ErrType` or `uploads.ErrInvalid`. The
caller must already have authenticated the job's result (for example a node's signed result) and use the job's owner.

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| Reading or exporting another key's files | Every id is resolved through the owner check; foreign, expired and non-artifact ids answer 404 | OWASP API1:2023, CWE-639 |
| Zip-slip or overwrite on extraction | Entry names are sanitized display names with no separators or `..`; unique ignoring case; Windows device names prefixed; no directories, symlinks or special modes | CWE-22, CWE-59 |
| Host files in an export | Entries come only from file records, never from a filesystem walk | CWE-552 |
| Exporting altered or corrupted data | Each entry is re-hashed while zipping and must match the stored SHA-256; the manifest lets the recipient check again | NIST SI-7 |
| Quarantined or malicious content | Only `available` files can be exported; exports and generated artifacts are scanned like uploads | NIST SI-3 |
| Disk, CPU exhaustion | Entry cap, total input cap, per-key quota, one export per key, two gateway-wide, exports expire (7 days default) and are swept | CWE-400, CWE-770, OWASP API4:2023 |
| Forged provenance | `job_id`, `peer_id`, `model_id` are set by gateway code, never by request bodies | NIST AU-10 (intent), SI-10 |
| Audit | Exports logged with key id, entry count and artifact id; integrity failures logged | NIST AU-2, AU-3 |

These are engineering controls, not a compliance claim.

## 4. How to use it

Settings (gateway environment; the upload settings in [upload-sessions.md](upload-sessions.md) also apply):

| Variable | Type | Default | Allowed | Required | Description and security impact |
|---|---|---|---|---|---|
| `GATEWAY_EXPORT_TTL_SEC` | number | `604800` (7 days) | 60 .. 2592000 | no | How long an export ZIP is kept. Exports are copies that count against the quota; keep this short. |
| `GATEWAY_EXPORT_MAX_FILES` | integer | `1000` | 1 .. 10000 | no | Most entries in one export. |

Example:

```bash
set -euo pipefail
GW=https://gateway.example.com; KEY_FILE=~/.p2p/api-key
A=$(curl -sS --fail-with-body -H "Authorization: Bearer $(cat "$KEY_FILE")" -F file=@notes.md "$GW/v1/files" | jq -r .id)
B=$(curl -sS --fail-with-body -H "Authorization: Bearer $(cat "$KEY_FILE")" -F file=@chart.png "$GW/v1/files" | jq -r .id)
X=$(curl -sS --fail-with-body -H "Authorization: Bearer $(cat "$KEY_FILE")" -H 'Content-Type: application/json' \
  -d "{\"file_ids\":[\"$A\",\"$B\"],\"filename\":\"handout\"}" "$GW/v1/exports")
curl -sS --fail-with-body -o handout.zip -H "Authorization: Bearer $(cat "$KEY_FILE")" "$GW$(jq -r .download_url <<<"$X")"
test "$(sha256sum handout.zip | cut -d' ' -f1)" = "$(jq -r .sha256 <<<"$X")"
TMP=$(mktemp -d); unzip -q handout.zip -d "$TMP" && (cd "$TMP" && sha256sum -c SHA256SUMS)
```

List a job's outputs: `curl -sS -H "Authorization: Bearer $(cat "$KEY_FILE")" "$GW/v1/jobs/<job id>/files" | jq '.data[] | {filename, download_url}'`.

## 5. Dependencies

Go standard library only (`archive/zip`, `crypto/sha256`). No new module. CVE status as in
[upload-sessions.md](upload-sessions.md) section 5.

## 6. Limitations and known risks

- Only sandbox runs and agent runs produce artifacts so far; chat completions do not (their output is the answer).
  `/v1/jobs/{id}/files` is empty for other jobs.
- Exports are built synchronously in the request (up to `GATEWAY_UPLOAD_MAX_FILE_BYTES` of input). Large exports take
  as long as reading and writing that many bytes; a client timeout does not cancel the build.
- No share links yet (`POST /v1/artifacts/{id}/share` in the spec): downloads always need the owner's key.
- The web app downloads artifacts of its per-user gateway key through the Results page
  ([web-results.md](web-results.md)); files made with another key you hold are not listed there.
- Generated artifacts never expire unless a TTL is given or `GATEWAY_ARTIFACT_RETENTION_SEC` is set ([retention-and-data-deletion.md](retention-and-data-deletion.md)).

## 7. Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| 404 on export | An id is not yours, was deleted, or expired | List your files with `GET /v1/files` |
| 409 `attachment_not_ready` | A selected file is quarantined or rejected | Wait for the scan (`GET /v1/files/{id}`), or leave it out |
| 409 `integrity_error` | A stored file's bytes changed on disk | Treat as an incident: check the gateway volume; delete and re-upload the file |
| 413 | Selected files together exceed the max file size | Export fewer files per ZIP |
| 429 `busy` | Another export of yours, or two exports in total, are running | Retry after `Retry-After` seconds |
| Unzipped name differs from the upload | Duplicate names (ignoring case) or a Windows device name | See "Export ZIP layout"; `SHA256SUMS` lists the final names |
