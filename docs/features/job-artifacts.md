# Job outputs as artifacts (slice D)

Code: `P2P-AI-Gateways/Go/internal/gateway/job_artifacts.go`; tests `job_artifacts_test.go`.
Builds on [artifacts-and-exports.md](artifacts-and-exports.md) (registry, downloads, ZIP exports).

## 1. Overview
Sandbox runs, labs, agent runs and media jobs already register their output through `registerArtifact`.
`registerJobOutputs` is the shared helper for any job with several outputs: it registers each one, then returns
the fragment (`Map()`: `artifacts`, `artifacts_skipped`) that the job record embeds. Each kept item has `id`,
`filename`, `bytes`, `sha256`, `download_url`.

## 2. How it works
job result (verified by gateway) -> `registerJobOutputs(owner, jobID, projectID, peer, model, outs)` ->
per output: name check, count/total caps -> `registerArtifact` (type allow-list, per-file cap, quota, SHA-256,
quarantine/scan) -> job record fragment. Listing: `GET /v1/jobs/{id}/files`.

## 3. How it is secure
| Threat | Control | Standard |
|---|---|---|
| Path traversal / aliasing names (`../x`, `a\b`, `C:x`, NUL) | Names must already be one plain file name; others are skipped as `invalid_name`, not trimmed | CWE-22, CWE-73 |
| Oversize output / flood | Per-file cap (`GATEWAY_UPLOAD_MAX_FILE_BYTES`), 64 outputs and 256 MiB per job, owner quota | CWE-770, CWE-400 |
| Hostile content types | Same extension allow-list and content sniffing as uploads; quarantine and scan | CWE-434, NIST SI-3 |
| Cross-tenant access | Artifacts belong to the job's key; other keys get 404 / empty lists. With a project id the key must be editor or owner or the call is refused | OWASP API1, CWE-639, NIST AC-3 |
| Integrity | SHA-256 computed while writing, shown in the record, used as ETag | NIST SI-7 |
| Information leak | Skip reasons are fixed codes (`invalid_name`, `too_large`, `type_not_allowed`, `quota_exceeded`, `artifact_limit`) | CWE-209 |

## 4. How to use it
Gateway code only (no new route): `res, err := g.registerJobOutputs(keyID, jobID, projectID, peerID, modelID, outs)`;
put `res.Map()` into the job record. Clients read `GET /v1/jobs/{id}/files` or `GET /v1/artifacts/{id}/download`.

## 5. Dependencies
Go standard library only; no new modules.

## 6. Limitations
No new job type was wired in this change: existing jobs keep their own paths. Retention follows
`GATEWAY_ARTIFACT_RETENTION_SEC`. A project id grants no project-wide visibility: artifacts stay owner-only.

## 7. Troubleshooting
`artifacts_skipped` code `type_not_allowed`: the extension is not in the upload allow-list. `invalid_name`: the
producer sent a path instead of a file name.

## 8. Test evidence
`go test ./internal/gateway -run JobOutputs`; run folder in the roadmap B page.
