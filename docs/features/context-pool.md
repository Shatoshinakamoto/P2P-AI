# Context pool

A persistent, per-project index on the Go gateway so a model (or a person) can find and read the right parts of a project
that is far larger than one context window. Design: [ADR-020](../DECISIONS.md). Slice 1 is lexical search, the outline and exact chunk
reading; slice 2 adds model-built summaries (`context_summary`); slice 3 adds the `context: {"pool": "auto"}` run
option; slice 4 adds chunk embeddings and hybrid (BM25 + vector) search.

## 1. Overview

A model sees at most a few tens of thousands of tokens at a time, and every run starts from nothing. A project of
hundreds of files cannot be read in one run, and what one run found out is lost for the next. The pool keeps, for each
project, a searchable record of its text files that every run and every member shares:

- **Search** (`context_search`, `POST …/context/search`): a question or keywords in, the best chunks out (path, line
  range, score, a short snippet). Identifiers are matched by their parts (`validateBearerToken` is found by "bearer
  token"); a file named like the question gets a bonus.
- **Outline** (`context_outline`): the project, a folder or a file as a tree with sizes and, for a file, its
  definitions (functions, types, classes, headings) with line numbers. No model is involved.
- **Chunk** (`context_chunk`): the exact text of one chunk from a search.

A model that wants more than a snippet reads the chunk, or the whole file with `read_file`. The pool is off unless
`GATEWAY_CONTEXT_POOL` is set.

## 2. How it works

```mermaid
flowchart LR
  E[editor: POST /context/build] --> B[background build]
  B -->|each text file, once per digest| S[(context-pool/&lt;project&gt;/)]
  S --> I[in-memory BM25 index]
  V[viewer or model: search / outline / chunk] --> I
  I -->|byte range| F[(the project's own stored file)]
```

- **Build.** One background build per project (at most two on the gateway), cancellable, with a 10 minute limit. For
  every file of the project's current version: skip it if it is too large, a known binary type or not text; read the
  stored file (only attachment records in state `available`), check that its SHA-256 equals the manifest's digest, check
  that it is valid UTF-8 without NUL bytes; cut it into line-aligned chunks of about 1,200 tokens (4,800 bytes; split at
  a blank line when one lies in the second half; three segments of overlap; lines over 2,048 bytes are cut on character
  boundaries); count the terms of each chunk; find definitions with simple line patterns. The result is stored once per
  file digest, so an unchanged file, or the same content at another path, is never processed again.
  A file refused for its content (`not_text`, `too_complex`) keeps that verdict while its path and digest stay the
  same, so a rebuild does not read it again; files refused for the budget (`pool_full`) are tried again.
- **Search.** The index is loaded from disk on first use (the four most recently used projects stay in memory) and
  scored with Okapi BM25 (k1 1.2, b 0.75). At most three chunks per file appear in one answer. The snippet and the
  chunk text are read back from the project's own stored file by byte range, after its digest is checked again. No file
  text is copied into the pool.
- **Staleness.** The index records the project version it was built from. When the project has changed, answers say
  `stale: true`; a hit for a file that was deleted is dropped; a hit for a file that was edited is returned without
  snippet and marked `changed`; `context_chunk` refuses it with code `changed`. A new build brings everything current
  and deletes the derived data of old versions.
- **Tools.** `context_search`, `context_outline` and `context_chunk` are read tools of the `gateway` kind
  ([ADR-019](../DECISIONS.md), [files/mcp-toolkits.md](../files/mcp-toolkits.md)): they run inside the gateway, need no
  node, and work through `POST /v1/projects/{id}/workspace/tools/{tool}`, agent runs and the remote MCP endpoint. They
  are listed in `GET /v1/toolkits` and offered to models only where the pool is on. Like every tool route, these need
  `GATEWAY_WORKSPACE_TOOLS`; the `/context` routes do not.

### Summaries

`POST …/context/build` with `{"summaries": true, "model": "<model>"}` (or `GATEWAY_CONTEXT_POOL_SUMMARY_MODEL` instead of `model`)
indexes the project, then asks the model for a 2 to 5 sentence summary of every indexed file that has no valid one, and for one
project summary built from the file summaries (the folder tier of ADR-020 is not built). At most 200 model calls per build; a file
is summarized from its first 12 KiB; answers are cut to 2 KiB. The calls go through the gateway's own chat path: they use the
caller's key (model allow-list, rate-limit slots, token use) and go only to nodes at or above the caller's trust level (header
`X-P2P-Trust` can raise it), with no fallback. The model gets no tools and a prompt that file text is untrusted data.
`context_summary` (`path` empty for the project) answers `state` `fresh`, `stale` (the file or the set of files changed since) or
`missing` (none built, or built at a lower level than the caller requires), with `text`, `model`, `built_at`; always untrusted.
Summaries are stored in `summaries.json` next to the index and deleted with the project.

### Embeddings and hybrid search

`POST …/context/build` with `{"embeddings": true, "embed_model": "<model>"}` (or `GATEWAY_CONTEXT_POOL_EMBED_MODEL`) first indexes, then embeds
every chunk that has no vector yet (at most 5,000 per build, 16 per request, 3,000 bytes of a chunk, at most 20,000 vectors per project
in the standard [size preset](#size-presets)),
through the gateway's embeddings path: HTTP nodes (the gateway's local Ollama and registered HTTP nodes) and attached nodes that list `embed_v1` (all five nodes since 2026-11-12), at or above the building
key's trust level, billed to that key. The pool stores only quantized vectors (8 bits per dimension, `vectors.json`), never chunk text.
A search then embeds the query with the same model and fuses the cosine ranking with BM25 by reciprocal rank fusion; `retrieval` in the
answer is `hybrid`. It stays `lexical` when there are no vectors, when the stored level is not met by the caller's required level, when
the caller's key may not use the model, or when the query cannot be embedded (the search never fails for that). A different model or
trust level on the next build starts the vectors again. `GET …/context` shows `embeddings: {model, dims, chunks, trust, at}`.
On NEXUS nodes (ADR-038 E9b, 2026-12-07): name a native model, for example `"embed_model": "nexus/<name>"`, and the
vectors are built by Go nodes whose native lane serves that container (confirmed by the gateway's parity pass list);
see [nexus-native-lane.md](nexus-native-lane.md).

### Size presets

`GATEWAY_CONTEXT_POOL_SIZE` picks one of two fixed presets (`internal/contextpool/sizes.go`). There are no free numbers, so every
combination is reviewed and tested. Owner decision 2026-11-15: raise the limits only for unified-memory machines; the volunteer setup's
"Hardware profile" sets `large` only for `unified-64` and `unified-128` ([gpu-speedups.md](gpu-speedups.md#5-hardware-profiles-draft)).

| Limit | `standard` (default) | `large` |
| --- | --- | --- |
| Files indexed per build | 5,000 | 50,000 |
| Bytes per file | 1 MiB | 1 MiB |
| Text per project | 64 MiB | 512 MiB |
| Chunks per project | 20,000 | 120,000 |
| Stored `index.json` read cap | 32 MiB | 256 MiB |
| Vectors per project | 20,000 | 120,000 |
| Stored `vectors.json` read cap | 96 MiB | 768 MiB |
| Chunks embedded per build | 5,000 | 120,000 |
| Build wall time | 30 min | 3 h |
| Projects whose index stays in memory | 4 | 1 |
| Files per project (project store) | 10,000 | 50,000 |

`large` sizing: 500 MB of code is about 110,000 chunks of 4.8 KB. Vectors for 120,000 chunks at 4,096 dimensions take about 670 MB on
disk and 2 GB in memory (768 dimensions, the default `embeddinggemma`, about a fifth of that); the lexical index can take a few GB, so
only one project stays cached. At the measured 4.8 MB/min (HistoryTest `2026-11-15_140747Z_perf_d2491a3`) a first 500 MB embedding
build takes about 1.7 h; later builds embed only changed files. `large` needs `GATEWAY_CONTEXT_POOL=true`, or the gateway refuses to
start; an unknown value also stops it.

### Routes

| Route | Role | Meaning |
|---|---|---|
| `GET /v1/projects/{id}/context` | viewer | State: `enabled`, `retrieval` (`lexical`), `project_version`, `index` (`null` or `project_version`, `built_at`, `stale`, `files`, `indexed`, `skipped`, `chunks`, `bytes`, `skipped_reasons`), `build` (`null` or `state` running/completed/failed/cancelled, `started_at`, `finished_at`, `files_done`, `files_total`, `error_code`) |
| `POST /v1/projects/{id}/context/build` | editor | Start a build; body `{}` or empty, or `{summaries, model, embeddings, embed_model}` (400 `model_required` without a model); 202 with the build; 409 `build_running`; 429 `busy` |
| `DELETE /v1/projects/{id}/context/build` | editor | Cancel the running build; 409 `no_build` |
| `POST /v1/projects/{id}/context/search` | viewer | Body `{query, max_results?, path_prefix?}`; 409 `index_missing` before the first build |
| `DELETE /v1/projects/{id}/context` | editor | Delete the pool of the project (the project stays) |

### Tools

| Tool | Arguments | Answer |
|---|---|---|
| `context_search` | `query` (1-512 bytes), `max_results` (1-20, default 8; 8 at most in agent runs), `path_prefix` (a folder or file) | `hits[{chunk_id, path, start_line, end_line, score, snippet, snippet_line}]`, `retrieval`, `stale` |
| `context_symbols` | `name`, `kind`, `exact`, `path_prefix`, `max_results` (1-50, default 20) | `symbols[{path, line, kind, name}]`: definitions found by line patterns, exact matches first; entries of changed files are dropped |
| `context_imports` | `path` (a file) | `imports[{line, kind: "import", name}]` of the file; single-line forms only (a guide). Who imports a module: `context_symbols` with `kind: "import"` |
| `context_deps` | `path_prefix`, `max_results` (1-50, default 20) | `dependencies[{path, line, name, declared}]` declared by `go.mod`, `package.json`, `requirements*.txt` and `Cargo.toml` (dev/indirect marked in `declared`). Read from the manifest text only: nothing is resolved or looked up online. Files indexed before toolkit 0.6.0 show them after their content changes or after the pool is rebuilt from scratch |
| `context_tasks` | `path_prefix`, `max_results` (1-50, default 20) | `tasks[{path, line, text}]`: TODO, FIXME, HACK, XXX markers in comments (line patterns, a guide) |
| `context_outline` | `path` (empty = project), `max_entries` (1-200, default 100; 100 at most in agent runs) | `kind` project/folder/file, `entries` (folders with counts, files with size, lines, chunks), for a file `definitions[{line, kind, name}]` |
| `context_summary` | `path` (empty = project) | `state` fresh/stale/missing, `text`, `model`, `trust`, `built_at` |
| `context_chunk` | `chunk_id` (`<sha256>:<n>` from a search), `path` (optional: which file when several have identical content) | `path`, `start_line`, `end_line`, `text` |

A tool error (the tool ran but could not answer) has a fixed code: `index_missing`, `index_damaged`, `changed`,
`not_found`, `invalid_argument`.

## 3. How it is secure

**Threat model (STRIDE).** Assets: project files and what is derived from them. Attackers: a project member or a model
that writes hostile files; an API client with hostile queries; another project's member; a gateway disk reader.

| Threat | Control | Reference |
|---|---|---|
| Reading another project's data (information disclosure) | The index folder is named by the project id and used only after the project store granted the caller a role; file paths and digests come only from the caller's own project manifest; an outsider gets the same 404 as for a missing project | NIST AC-3, OWASP API1, CWE-639 |
| A viewer builds, cancels or deletes (elevation) | Viewers read; builds, cancel and delete need the editor role, checked on every call | NIST AC-3, AC-6 |
| Path traversal through ids or prefixes | Project ids are 32 hex, digests 64 hex, checked before any path is built; prefixes and paths must be canonical workspace paths | CWE-22 |
| A poisoned or mismatched entry (tampering) | A file is indexed only if its bytes hash to the manifest digest; a chunk or snippet is served only after the bytes hash to the digest again; stored entries are range-checked on load (offsets inside the file) | CWE-345, CWE-20 |
| Quarantined or infected files indexed | Only attachment records in state `available` are read | NIST SI-3, CWE-636 |
| Resource exhaustion (denial of service) | Limits: 5,000 files, 1 MiB per file, 64 MiB of text, 20,000 chunks per project; 200,000 line segments per file; 4,000 distinct terms per chunk; one build per project, two per gateway, 10 minutes, cancellable; queries of at most 512 bytes and 32 terms; linear-time tokenizer and RE2 patterns | CWE-400, CWE-770, CWE-1333, NIST SC-5 |
| Old content served as current | Stale and changed markers; deleted files dropped; old entries pruned after each build | NIST SI-12 |
| Prompt injection through file text | Everything the pool returns is project content: marked `untrusted: true`, passed through the same tool-result wrapping as other tools; snippets and chunks are plain text with control characters and bidirectional overrides removed; pool tools are read-only, writes still need an approval | OWASP LLM01, LLM06, CWE-150 |
| Data left behind | The pool folder is deleted with the project, with an operator purge of the owner key, and by `DELETE …/context`, even when the pool is switched off at that moment | NIST SI-12 |
| Disclosure of derived data from disk | Folders 0700, files 0600, written atomically; the files hold term counts and positions, no file text. They do reveal which words a file contains: they have the sensitivity of the files and are protected by the same volume and backups | CWE-732, NIST SC-28 |
| Information in logs and errors | Logs hold key, project, counts and durations; errors have fixed codes and messages | NIST AU-3, CWE-532, CWE-209 |

**Standards satisfied** (by design; formal compliance needs an assessment): NIST SP 800-53 AC-3, AC-6, SC-5, SI-10, SI-12;
OWASP ASVS V4, V5, V12; OWASP API Security API1, API4; OWASP LLM01, LLM06; CWE-20, CWE-22, CWE-345, CWE-400, CWE-639.

## 4. How to use it

1. Switch it on: `GATEWAY_CONTEXT_POOL=true` (compose files pass it through; [configuration](../configuration/gateway-compose.md)).
   For tools in runs and MCP also `GATEWAY_WORKSPACE_TOOLS=true`.
2. Build, as an editor:
   ```
   curl -sS -X POST -H "Authorization: Bearer $KEY" "$GW/v1/projects/$PID/context/build"
   curl -sS -H "Authorization: Bearer $KEY" "$GW/v1/projects/$PID/context"      # until build.state is "completed"
   ```
3. Search, as any member:
   ```
   curl -sS -X POST -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
     -d '{"query":"where is the bearer token validated","max_results":5}' "$GW/v1/projects/$PID/context/search"
   ```
4. In an agent run, name the tools: `"tools": ["context_search", "context_outline", "context_chunk", "read_file"]`. The model
   searches, reads chunks and opens files. MCP clients see the same tools in `tools/list` (read sessions too).
5. Or let the gateway do the first search: add `"context": {"pool": "auto"}` to the run request. Before step 1 the gateway
   searches with the last user message (cut to 512 bytes, five hits) and adds the result as a `context_search` tool call and
   its untrusted result, so the model starts with the likely files. The run needs the pool on (otherwise 503
   `context_pool_off`); with no index or no hit nothing is added and the run goes on. The event `context.injected`
   carries the number of hits only. Hits are never put in a system message (OWASP LLM01); the key's viewer role is re-checked.
6. After the project changes, build again (it only reprocesses changed files).

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Go standard library | the toolchain in `go.mod` | everything (no module added) | `govulncheck` is not reachable from the cloud session (2026-11-09); run `govulncheck ./...` in `P2P-AI-Gateways/Go` |

## 6. Limitations and known risks

- **Summaries are model output.** They can be wrong or carry injected text; they are marked untrusted and name their model, level and time. They cost model calls, billed to the editor who builds them.
- **Lexical unless embedded.** BM25 finds words, not meaning; build with embeddings for hybrid search. Attached nodes serve
  embeddings only when they list `embed_v1` (all five nodes since 2026-11-12); otherwise an HTTP node or the gateway's local Ollama must serve the embedding model.
  Embeddings are model-made and approximate; vectors only change ranking, and every hit is still checked against the file's digest.
- **Text files only.** Office documents and PDFs are not parsed on the gateway; use `extract_text` on a node copy.
- **Limits.** Files over 1 MiB, binary files and projects over the caps are indexed in part; `skipped_reasons` in the state
  says why (`too_large`, `not_text`, `pool_full`, `not_available`, `digest_mismatch`, `too_complex`, `unreadable`,
  `reserved_name`).
- **`large` needs memory.** It is meant for 64 GB+ unified-memory machines; on a small machine a 500 MB build can use several GB
  of RAM and disk. Keep `standard` there. Changing the preset does not rewrite stored data: a project above the `standard` caps
  must be rebuilt after switching back (its stored files then fail their read caps and are treated as damaged).
- **Per replica.** The pool lives under the replica's workspace folder like the project files; replicas do not share it.
- **Derived data reveals words.** Treat the pool folder like the project files (volume encryption, backups).
- **Identical content at two paths** shares one chunk id; `context_chunk` returns the first path and lists others in
  `same_content_paths`.
- **Prompt injection** in file text can reach a model through hits and chunks; they are marked untrusted and every write still
  needs an approval.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| 503 `service_unavailable` on `/context` | `GATEWAY_CONTEXT_POOL` is off |
| Tool unknown in a run or MCP | The pool is off, or `GATEWAY_WORKSPACE_TOOLS` is off for the tool route and runs |
| 409 `index_missing` | No build has finished; `POST …/context/build` as an editor |
| 403 on build | Viewers cannot build; ask an editor |
| 409 `build_running` / 429 `busy` | Wait, or cancel with `DELETE …/context/build`; two builds at most run on a gateway |
| `stale: true` | The project changed after the build; build again |
| Hit with `changed: true`, tool error `changed` | The file was edited since the build; build again |
| 400 `model_required` | `summaries: true` without `model` and no `GATEWAY_CONTEXT_POOL_SUMMARY_MODEL`, or `embeddings: true` without `embed_model` and no `GATEWAY_CONTEXT_POOL_EMBED_MODEL` |
| `retrieval` stays `lexical` after an embeddings build | The caller's required trust level is stricter than the vectors' level, the key may not use the embedding model, or no HTTP node serves it; check `GET …/context` `embeddings` and `GET /v1/models` |
| `context_summary` state `missing` | No summaries built yet, or built at a trust level lower than your request needs; build again at the stricter level |
| `index_damaged` | A stored entry failed its checks; build again (or `DELETE …/context` first) |
| A file is missing from results | See `skipped_reasons` in the state; the outline of that path shows `state` and `reason` |

## 8. Test evidence
* Large real corpus (Go standard library and the cargo registry sources, 43 390 files, `large` sizes), test
  `TestLargeRepoBuild` (`large_repo_test.go`, runs only with `CONTEXTPOOL_LARGE_REPO` set): first build 47 s, index.json
  8 MiB, load 8 s, searches 17-122 ms. The first run found that a no-change rebuild read 3 418 refused files again
  ([run](../../HistoryTest/runs/2026-11-17_091512Z_contextpool_bee8953/RUN.md)); after the fix only `pool_full` files
  are re-tried ([run](../../HistoryTest/runs/2026-11-17_124409Z_contextpool_1f024b5/RUN.md)).
