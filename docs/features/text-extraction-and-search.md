# Text extraction and search (fs-workspace 1.1.0)

Code: `P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace/` on the Go node: `extract.mjs` (file type detection, the
format handlers and the XML scanner), `zip.mjs` (a bounded, read-only ZIP reader), `glob.mjs` (file name patterns)
and `tools.mjs` (the tools `find_files`, `file_info`, `extract_text`, and `include_documents` in `search_text`);
`toolkits.go` embeds the three new files and pins the 1.1.0 manifest. Gateway side:
`P2P-AI-Gateways/Go/internal/gateway/node_workspace_tools.go` (tool table) and `agent_runs_exec.go` (size caps in
agent runs). Tests: `toolkits/fs-workspace/test/extract.test.mjs` and `fuzz.test.mjs` (`node --test`), `toolhost_documents_test.go`
(Go node, real toolkit), `node_workspace_tools_documents_test.go` and `node_workspace_tools_table_test.go` (Go
gateway). Design context: [files-workspaces-agents-mcp-design.md](files-workspaces-agents-mcp-design.md), decision
D12, slice H2. Spec: `docs/GO_FILE_AGENT_HERMES_API.md` section 8.

## 1. Overview

Agents and MCP clients working on a project often need more than `read_file` and a literal line search: they need to
find files by name, tell what a file really is, and read the text of Word, Excel, PowerPoint and OpenDocument
files, which are ZIP archives of XML that `read_file` can only return as base64.

Version 1.1.0 of the node's `fs-workspace` toolkit adds three read tools and one search option:

| Tool | What it does |
|---|---|
| `find_files` | Files whose path matches a pattern (`*.md`, `src/**/*_test.go`), with their sizes |
| `file_info` | The format, media type, kind, text encoding, size, SHA-256 and line count of one file, detected from its content, and whether `extract_text` can read it |
| `extract_text` | A page of the readable text of a text, HTML, docx, xlsx, pptx, odt, ods or odp file, with the sheets or slides the page covers and the SHA-256 of the bytes it came from |
| `search_text` with `include_documents: true` | Also searches the text of up to 50 Office and OpenDocument files per call; hits carry the character offset and the sheet or slide |

All four are read tools: viewers may call them, a node in read-only mode offers them, and agent runs use them without
approvals. Everything runs inside the toolkit process on the node that holds the project's copy, under the same
limits as the other tools ([node-workspace-tools.md](node-workspace-tools.md)). No document is parsed on the gateway.

Documents reach a project like any other file: the gateway's upload allow-list accepts `.docx`, `.xlsx`, `.pptx`,
`.odt`, `.ods` and `.odp` since this slice, after a whole-file check that refuses macros, ActiveX, OLE objects and
external content ([upload-sessions.md](upload-sessions.md#office-and-opendocument-files)). The same check applies
when a node's delta brings documents back from the copy.

## 2. How it works

```mermaid
flowchart LR
    C[Client, agent run or MCP client] -->|POST .../workspace/tools/extract_text| G[Go gateway]
    G -->|path checks, role, trust level| G
    G -->|signed workspace_tool| N[Go node]
    N -->|path checks, read-only rule| K[fs-workspace 1.1.0<br/>Node.js, permission model]
    K --> D[detect: magic bytes,<br/>ZIP parts, text encoding]
    D -->|docx xlsx pptx odt ods odp| Z[zip.mjs: central directory,<br/>bounded inflate, CRC-32]
    Z --> X[XML scanner: no DTD,<br/>5 entities, depth cap]
    D -->|text, HTML| T[strict decode,<br/>HTML to text]
    X --> O[text with part offsets,<br/>control characters removed]
    T --> O
    O -->|page: offset, max_chars| N
    N -->|untrusted: true| G
```

### Detection (`file_info`, and the first step of `extract_text`)

The format comes from the content, never from the name alone:

1. Magic bytes: PDF, OLE compound files (legacy `doc`, `xls`, `ppt`, and password-protected Office files, which
   hold an `EncryptedPackage` stream), RTF, PNG, JPEG, GIF, gzip, 7z, RAR, xz, bzip2, tar, ELF, PE (only when the
   PE header the `MZ` stub points to is there), WebAssembly and SQLite.
2. ZIP files are opened: a `mimetype` part names an OpenDocument type or EPUB; `[Content_Types].xml` with
   `word/document.xml`, `xl/workbook.xml` or `ppt/presentation.xml` makes docx, xlsx or pptx. Any other ZIP is a
   plain archive.
3. Everything else is text if it decodes strictly: UTF-8 (with or without a byte order mark) or UTF-16 with a byte
   order mark. A NUL byte or an invalid sequence makes it binary. The extension then picks the text format
   (markdown, HTML, CSV, JSON, Go, Python and so on).

`extension_matches` tells whether the name fits the content, so a model can notice a PDF named `report.docx`.

### Extraction (`extract_text`)

| Format | Text taken from | Parts |
|---|---|---|
| Text files | the whole file, decoded strictly; CRLF and CR become LF | none |
| HTML | text outside `script`, `style`, `template`, `noscript`, `iframe`, `object`, `svg` and `math`; block elements start a line, table cells are separated by tabs, `pre` keeps its spaces; entities decoded | none |
| docx | `word/document.xml`, then footnotes and endnotes; paragraphs are lines, tabs and breaks kept; a table row is one line with tab-separated cells; tracked changes read as accepted (deleted and moved-away runs skipped); field codes and fallback content skipped | `document`, `footnotes`, `endnotes` |
| xlsx | every sheet in workbook order (from `xl/workbook.xml` and its relationships), rows as lines, cells tab-separated at their column (shared strings, inline strings, booleans, numbers and cached formula values) | `sheet NAME` |
| pptx | every slide in presentation order, text frames as lines | `slide N` |
| odt, ods, odp | `content.xml`: paragraphs and headings, spaces and tabs, repeated cells (capped), sheets and slides | `sheet NAME`, `slide N` |

The text is cut at 4 194 304 characters (`truncated: true`). Offsets and lengths count UTF-16 code units, as
JavaScript strings do; a page never ends inside a surrogate pair. `parts` lists the parts that have text in the
returned page (at most 100, with `parts_truncated` when there are more) with their offsets in the whole text, and
`parts_total` counts all of them (at most 500). Part labels have control characters replaced by spaces and are cut
to 64 characters.

`sha256` is the hash of the exact bytes the text was extracted from, read once, so a citation can name the file
version without a gap between hashing and reading.

### Search in documents (`search_text` with `include_documents`)

Text files are searched as before. Files whose extension is docx, xlsx, pptx, odt, ods or odp are opened with the
extractor (at most 50 per call, each at most 16 MiB) and searched line by line in their extracted text. A document
hit is `{path, offset, preview, part}` instead of `{path, line, column, preview}`, so the model can open the same
place with `extract_text` and that offset. Documents that are encrypted, damaged or not really documents are counted
in `documents_skipped` and do not fail the search. The 5 s time budget and `max_results` cover both kinds.

### File patterns (`find_files`)

`*` matches any characters within one name, `?` one character, and `**` as a whole path segment any number of
folders. A pattern without `/` matches the file name in any folder (`*.md`); a pattern with `/` matches the whole path
below the searched folder (`src/**/*_test.go`). `case_sensitive` defaults to true. Results are workspace-relative
paths with their sizes; links are never followed.

### Versions

The gateway lists the new tools for every node, and `GET /v1/projects/{id}/workspace/tools` marks them
`available: false` on a copy whose node still runs toolkit 1.0.0; a call to one then gets 409 `tool_unavailable`
without reaching the node. The MCP endpoint lists them in every session, and such a call is a tool error
`tool_unavailable`. Update the node to get them.

## 3. How it is secure

Threat model: the file bytes are attacker-controlled (a project member, a model with write tools or an uploaded file
may have crafted them), and the extracted text goes to a model. The goals are that a crafted file cannot read
anything outside the workspace, exhaust the node, or smuggle control sequences, and that the model is told the text
is data.

| Threat | Control | Standard |
|---|---|---|
| Path traversal, links | Path arguments are checked three times: by the gateway, by the Go node and by the toolkit (`paths.mjs`), never through a link; `find_files` patterns only select among entries the walk already reached | CWE-22, CWE-59 |
| XML external entities, entity expansion | The XML scanner refuses any `<!DOCTYPE` or `<!ENTITY`, expands only the five predefined entities and valid character references (others become U+FFFD), checks that tags nest, and caps nesting at 256 | CWE-611, CWE-776, CWE-674 |
| Decompression bombs | Only stored and deflated entries; each part at most 8 MiB and 24 MiB per file, both checked before and while inflating (`maxOutputLength`); a ratio over 200 is refused for parts over 1 MiB; output must match the declared size and CRC-32 | CWE-409, CWE-400 |
| Malformed or ambiguous archives | One end record ending at the file end, one disk, no ZIP64, at most 10 000 entries, every record inside the file, local header name and method must match the central directory, duplicate names refuse the file | CWE-20, CWE-130, CWE-436 |
| Resource exhaustion | Files over 16 MiB (or the node's `max_file_bytes`) are not read; documents are parsed one at a time per toolkit process; 4 Mi characters, 1000 columns, 500 parts; the toolkit's heap is capped at 256 MB; search keeps its 5 s budget | CWE-400, CWE-770 |
| ReDoS | No regular expression is built from a pattern or a query; patterns use a two-pointer wildcard matcher, search uses `indexOf`; the regexes on file content are linear | CWE-1333 |
| Terminal escapes and odd characters | Control characters other than tab and newline are removed from text and replaced in labels | CWE-150 |
| Encrypted and unknown formats guessed as text | Fixed codes: `encrypted`, `unsupported_format`, `invalid_format`; nothing is decrypted or guessed | CWE-20 |
| Prompt injection from documents | Results are marked `untrusted: true`, and agent runs tell the model that tool output is data (OWASP LLM01); this mitigates but cannot prevent injection | OWASP LLM01 |
| Information leaks | Errors carry fixed messages, never entry names, file bytes or host paths; logs carry tool names and outcomes only | CWE-209, CWE-532 |
| Gateway table drift | `TestWorkspaceToolTableMatchesToolkit` compares the gateway's names, write flags, descriptions and schemas with `tools.mjs` | NIST SA-11 |
| Swapped toolkit | The 1.1.0 manifest is pinned by SHA-256 in `toolkits.go`; the files come from the node binary | NIST SI-7, CWE-494 |

The parsers are new code written for this slice, not a library: the toolkit has no npm dependencies, so there is no
third-party parser to patch, but the parsers have had no outside review yet (see section 6). These are engineering
controls, not a compliance claim.

## 4. How to use it

Nothing to configure beyond the workspace tools themselves ([node-workspace-tools.md](node-workspace-tools.md#4-how-to-use-it)):
a Go node with `mcp_host` on and this version, `GATEWAY_WORKSPACE_SYNC=true`, `GATEWAY_WORKSPACE_TOOLS=true` and a
ready copy of the project.

Find the spreadsheets of a project:

```bash
curl -sS -X POST "$GW/v1/projects/$PROJECT/workspace/tools/find_files" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"pattern": "**/*.xlsx"}}'
# {"object":"workspace.tool_result","tool":"find_files","is_error":false,"untrusted":true,
#  "structured":{"pattern":"**/*.xlsx","path":"","matches":[{"path":"finance/q3.xlsx","bytes":18211}],
#  "entries_scanned":42,"truncated":false}, ...}
```

Check what a file is:

```bash
curl -sS -X POST "$GW/v1/projects/$PROJECT/workspace/tools/file_info" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"path": "finance/q3.xlsx"}}'
# "structured":{"path":"finance/q3.xlsx","bytes":18211,"format":"xlsx","media_type":"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
#  "kind":"document","extractable":true,"extension_matches":true,"entries":9,"sha256":"…","modified":"…"}
```

Read the second page of its text:

```bash
curl -sS -X POST "$GW/v1/projects/$PROJECT/workspace/tools/extract_text" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"path": "finance/q3.xlsx", "offset": 20000, "max_chars": 20000}}'
# "structured":{"text":"…","offset":20000,"chars":20000,"total_chars":51234,"eof":false,"truncated":false,
#  "parts":[{"label":"sheet Revenue","offset":18800},{"label":"sheet Costs","offset":33010}],"parts_total":4, ...}
```

Search the text of documents too:

```bash
curl -sS -X POST "$GW/v1/projects/$PROJECT/workspace/tools/search_text" \
  -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"query": "net revenue", "case_sensitive": false, "include_documents": true}}'
# hits: {"path":"notes.md","line":3,"column":1,"preview":"…"} and
#       {"path":"finance/q3.xlsx","offset":19021,"preview":"Net revenue\t4200","part":"sheet Revenue"}
```

In an agent run, name the tools in `tools` (`["find_files", "file_info", "extract_text", "search_text"]`); the
gateway lowers `extract_text`'s `max_chars` to 12 000 and `find_files`'s `max_results` to 200 so one result fits the
run's 48 KiB result limit ([agent-runs.md](agent-runs.md)). MCP clients see the tools in `tools/list`
([remote-mcp-endpoint.md](remote-mcp-endpoint.md)).

Run the tests:

```bash
cd P2P-AI-Nodes/Go/internal/node/toolkits/fs-workspace && node --test test/*.test.mjs   # includes fuzz.test.mjs
cd P2P-AI-Nodes/Go && go test ./internal/node -run 'TestWorkspaceToolDocuments|TestFsWorkspaceManifestPinned'
cd P2P-AI-Gateways/Go && go test ./internal/gateway -run 'DocumentTools|OlderToolkit|AgentReadCaps|TableMatchesToolkit'
```

## 5. Dependencies

| Dependency | Version | Purpose | CVE check |
|---|---|---|---|
| Node.js built-ins `node:zlib` (`inflateRawSync` with `maxOutputLength`, `crc32`), `TextDecoder`, `node:crypto` | Node.js 22.13 or later (the image ships 22.23.4) | Inflating document parts, CRC-32, strict text decoding, SHA-256 | No new dependency. The runtime is the one F3 added; its image review is in [image-vulnerability-review.md](../files/image-vulnerability-review.md) (Trivy, 2026-11-09). A live advisory lookup for Node.js 22.23.4 was not possible from the cloud session (osv.dev unreachable). |
| Go standard library (`archive/zip` in tests only) | Go 1.27 | Building test documents | not applicable (test only) |

No npm package, no Go module and no system library was added.

## 6. Limitations and known risks

- Legacy Office (`doc`, `xls`, `ppt`), RTF, EPUB and images are detected but not extracted
  (`unsupported_format`); there is no OCR.
- PDF (toolkit 1.2.0, `pdf.mjs`): `extract_text` and `search_text` read the text of simple PDFs: unencrypted, with page content in
  Flate-compressed or plain streams and fonts that use the usual byte encodings. Text comes in file order (not always page order),
  without layout. Fonts with their own encodings (CID fonts, ToUnicode maps), text in object streams, other filters and scanned pages
  give no text, and the file fails with `unsupported_format` (the text of such a PDF can look garbled when only some of it is readable).
  Limits: 20000 streams, 4 MiB per stream and 32 MiB in all after inflating, zlib's own output cap, the usual 16 MiB file size and the
  output cap. Nothing in the file runs or is fetched. A page of a PDF has no `part` label.
- Encrypted documents fail with `encrypted`; the node never asks for or tries passwords.
- The parsers are new code without outside review. `test/fuzz.test.mjs` runs fixed-seed mutation tests (about
  10 000 damaged documents per run, [fuzz-testing.md](fuzz-testing.md)), but there is no coverage-guided fuzzing yet.
  `TODO(security)`: a coverage-guided fuzz target and an outside review before treating the parsers as hardened.
- xlsx: formulas give their cached value only; dates appear as serial numbers; merged cells, hidden sheets and
  comments are not treated specially. pptx: speaker notes are not read. docx: headers, footers and comments are not
  read.
- Search in documents is literal, like text search, and opens at most 50 documents per call; with more, narrow
  `path`. `documents_skipped` counts the rest.
- Offsets count UTF-16 code units, not bytes or Unicode characters.
- Extracted text can carry instructions written into a document; models must treat it as data (it is marked
  `untrusted`), and approvals still guard every write in agent runs.
- Nodes with toolkit 1.0.0 lack the new tools until they are updated; the gateway refuses such calls with
  `tool_unavailable`.
- A document that the node copy holds but the gateway's upload check refuses (macros, OLE objects, linked content, a
  hostile archive) can be read by `extract_text` there, but a delta that includes it fails whole with
  `file_type_not_allowed` until it is removed from the copy.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| 409 `tool_unavailable` for `extract_text` | The copy's node runs toolkit 1.0.0. Update the node; `GET …/workspace/tools` shows `available` per tool. |
| `unsupported_format` | The file is a legacy Office file, plain ZIP, image or binary, or a PDF with no text this node reads (scanned, own font encoding, object streams). `file_info` shows the detected `format`. |
| `encrypted` | The document is password-protected. Save an unprotected copy into the project. |
| `invalid_format` | The ZIP structure or an XML part is damaged, has duplicate names, a DTD, or nests too deeply. Re-save the file in its application. |
| `resource_exhausted` | The file is over 16 MiB (or `max_file_bytes`), a part inflates to more than 8 MiB, or the archive is compressed suspiciously well. Split the document. |
| `invalid_argument` for `find_files` | The pattern has `\`, a leading `/`, an empty, `.` or `..` segment, or `**` inside a name (`a**b`). |
| `result_too_large` in an agent run | The page is too big for the run's 48 KiB result limit (text with many `<`, `>` or `&`, which JSON escapes). Ask for a smaller `max_chars`. |
| `documents_skipped` above zero | Some documents were encrypted, damaged, too large, or over the 50-per-call limit. |
