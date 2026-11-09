# Context pool files (`GATEWAY_WORKSPACE_DIR/context-pool/`)

What the context pool ([features/context-pool.md](../features/context-pool.md)) writes to disk. Nothing here is
configuration: it is derived data, safe to delete (a new build recreates it), and removed automatically with the project.

## Layout

| Path | Written by | Read by | Content |
|---|---|---|---|
| `context-pool/` | gateway start-up (0700) | gateway | one folder per project |
| `context-pool/<project id>/index.json` | the end of every build (0600, atomic) | search, outline, state | `{version:1, project_id, project_version, built_at, files:{path:{sha256, bytes, lines, chunks, defs, state, reason}}, totals}` |
| `context-pool/<project id>/summaries.json` | a build with summaries (0600, atomic) | `context_summary`, later builds | `{version:1, entries:{"file:<sha256>"\|"project": {text, model, trust, at, source}}}`; `source` is the file digest, or a digest over every indexed (path, digest) for the project |
| `context-pool/<project id>/vectors.json` | a build with embeddings (0600, atomic) | hybrid search | `{version:1, model, dims, trust, at, entries:{"<sha256>:<chunk n>": base64(float32 scale + dims signed bytes)}}`: unit vectors quantized to 8 bits, at most 20,000 entries, 96 MiB on read; damaged = dense search off until a new build |
| `context-pool/<project id>/files/<sha256>.json` | a build, once per file digest (0600, atomic) | search, outline, chunk | `{v:1, sha256, bytes, lines, chunks:[{n, s, e, o, l, t, tf}], defs:[{l, k, n}]}` |

## Entries

| Field | Meaning | Check on load |
|---|---|---|
| `<project id>` | 32 lower-case hex characters, the project's id | pattern before any path is built |
| `<sha256>` | the file's SHA-256, 64 lower-case hex characters; equal to the manifest digest of the file the entry was built from | pattern; `sha256` inside equals the name |
| `chunks[].n` | chunk number, 0-based, consecutive | must equal the position |
| `chunks[].s`, `e` | first and last line (1-based) | `1 <= s <= e` |
| `chunks[].o`, `l` | byte offset and length in the file | `o >= 0`, `l > 0`, `o + l <= bytes` |
| `chunks[].t`, `tf` | number of terms, and the count of each distinct term (at most 4,000) | `t >= 0`, size bound |
| `defs[]` | definitions found by line patterns: line, kind, name (at most 200) | count bound |
| `files[path].state` | `indexed` or `skipped` | one of the two |
| `files[path].reason` | for `skipped`: `too_large`, `not_text`, `not_available`, `digest_mismatch`, `pool_full`, `too_complex`, `unreadable`, `reserved_name` | informational |

Limits on read: an entry over 16 MiB or an index over 32 MiB is refused as damaged. A damaged or foreign file
(`project_id` not equal to its folder) is `ErrCorrupt`: the gateway answers `index_damaged` and a new build replaces it.

## Who may change what

- **Adding or changing entries by hand is not supported.** Delete a project's folder (or `DELETE /v1/projects/{id}/context`) and
  build again.
- **Format changes** bump `version`; an index of another version is refused and rebuilt. Review by the gateway maintainers
  (NIST CM-3).
- **Operators**: keep the folder inside the workspace volume; it holds words from project files, so it has the same
  sensitivity as the files. The folders are 0700 and the files 0600; do not widen them. On a native Windows gateway the data
  folder needs an owner-only ACL, as for the other workspace data.

## Risks of misconfiguration

- A world-readable pool folder discloses which words each project's files contain.
- Restoring an old backup of the folder is harmless for correctness (entries are keyed by digest and checked against the
  files) but may bring back derived data of files deleted since; a new build prunes it.
