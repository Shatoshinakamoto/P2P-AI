# The `code-nav` toolkit: `find_definition` for small models

Status: **available since 2026-11-12** (toolkit `code-nav` 0.1.0, Go gateway, gateway kind, read only). Requested by
the Autopilot thread on 2026-11-11: in the `two_files` eval the 7B model fixed the wrong file, because it never found
the file that defines the function the test calls. Part of Pheonix's request of 2026-11-11 to make small Ollama models
more tool capable ([tool-capability-plan.md](tool-capability-plan.md)). Code: `code_nav_tools.go` in
`P2P-AI-Gateways/Go/internal/gateway/`; manifest `deploy/toolkits/code-nav.json`.

## 1. Overview

`find_definition {name, path?, max_results?}` answers "which file and line define this name?" in one call. A model
that sees `slugify` in a failing test asks for `slugify` and gets back `app/util.py`, line 6, kind `function`, with
the line's text. Then it reads that file and edits it, instead of guessing.

The context pool's `context_symbols` answers a similar question, but it needs `GATEWAY_CONTEXT_POOL`, a built index,
and its index can be older than the files the model is changing. `find_definition` needs none of that: it looks at
the node copy's current files. Its name says what it does, which matters for a small model choosing among tools.

The answer:

| Field | Meaning |
|---|---|
| `name`, `searched_for` | The name asked for, and the part that was searched (after the last `.` or `::`: `utils.slugify` searches `slugify`) |
| `definitions` | `[{path, line, kind, text}]`, code files first, test files last, then by path and line |
| `count`, `truncated` | How many definitions were found; `truncated` when `max_results` cut the list or more lines matched than one search reads |
| `mentions`, `files_scanned` | How many matching lines are not definitions; how many files the node searched |
| `case_differs` | Set when nothing matched with the exact letter case and the definitions shown differ only in case |
| `hint` | A short next step when the answer is empty, partial or cut |
| `used_in` | Up to 5 `{path, line}` where the name is used, when no definition was found (a library name, for example) |

`kind` is one of `function`, `method`, `class`, `type`, `variable`, `module`, `impl`, so a Python `def`, a Go
`func` and a Rust `fn` all read `function`.

## 2. How it works

```mermaid
flowchart LR
  M[model or client] -- "find_definition {name}" --> G[gateway]
  G -- "search_text {query: name, case_sensitive: true, max_results: 200}" --> N[(node copy)]
  N -- "hits: path, line, preview" --> G
  G --> P["line patterns per file type (contextpool.FindDefs + extra forms)"]
  P --> R["definitions, mentions, hint"]
```

1. The gateway checks the arguments and runs one `search_text` on the node copy for the name, as literal text with
   letter case, reading at most 200 matching lines.
2. Each matching line is tested against the definition patterns of its file type: the context pool's outline
   patterns (functions, classes, types, Rust items, C-family types) plus forms the outline leaves out:

   | Files | Extra forms |
   |---|---|
   | `.go` | `var` and `const` at the top level; `type X` of any kind |
   | `.py` | module-level assignments (`MAX_LEN = 40`, `NAME: str = "x"`) |
   | `.js`, `.jsx`, `.mjs`, `.cjs`, `.ts`, `.tsx` | `const`, `let`, `var` (also `export const f = () => ...`); class methods (`  addItem(item) {`) |
   | `.rs` | `const`, `static`, `type` |
   | `.java`, `.cs`, `.kt`, `.scala` | methods after one or more modifiers (`public static int add(`) |
   | `.rb` | `def` (also `self.` and names ending in `?` or `!`), `class`, `module` |
   | `.sh`, `.bash`, `.ps1`, `.psm1` | shell functions (`build() {`, `function build`), PowerShell `function` |

   Imports, to-do comments, manifest dependencies and Markdown headings never count as definitions. Lines of a
   manifest such as `package.json` are only mentions.
3. When no line defines the name with the exact letter case, a second search without letter case runs (a model may
   write `Parse_Args` for `parse_args`), and the answer says `case_differs`.
4. Definitions in test files (`test_x.py`, `x_test.go`, `x.test.ts`, `x.spec.js`, files below `tests/`, `test/` or
   `__tests__/`) are listed after the others, because the model usually wants the code under test.

It is a line-pattern guide, not a parser. Exact answers per language (language servers) are phase 2 of the tool
capability plan.

## 3. How it is secure

Threat model: the caller may be a manipulated model; the node's answer and the file text are untrusted. The assets
are the project's files and the node.

| Threat | Control | Standard |
|---|---|---|
| The tool is used to change or run something | read class: it runs `search_text` only; offered to viewers; no approval needed | NIST AC-3, AC-6 |
| A crafted name widens the search or attacks the patterns | the name must be one identifier (at most 4 qualified parts of 64 characters, no spaces, brackets or pattern syntax), refused before any node call; the search is literal text | CWE-20, CWE-625 |
| Slow patterns | fixed RE2 expressions (linear time) on one line of at most 200 characters | CWE-1333, CWE-400 |
| A folder outside the workspace | `path` is checked like every path argument, by the route and again by the node | CWE-22 |
| A hostile node answer | each hit needs a canonical workspace path, a positive whole line number and a preview of at most 4096 bytes, or it is dropped; the returned text has control characters removed and is capped at 200 characters | CWE-20, CWE-117, CWE-150 |
| Unbounded work or output | at most two node calls, 200 lines read, 50 definitions and 5 mention samples returned | CWE-400, CWE-770 |
| Error details leak | failures are tool errors with fixed codes (`invalid_argument`, `search_failed`) and the gateway's own message, never the node's | CWE-209 |
| Prompt injection through file text | the result is marked `untrusted: true` like every tool result; the agent-run system note says tool results are data | OWASP LLM01 |

This lists the controls applied; it is not a compliance claim.

## 4. How to use it

Offered wherever the node offers `search_text` (`GATEWAY_WORKSPACE_TOOLS=true` and a copy on a node with its tool
host). It needs no setting of its own. In MCP sessions it is listed with the other read tools.

```sh
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  "$GATEWAY/v1/projects/$PROJECT/workspace/tools/find_definition" \
  -d '{"arguments": {"name": "slugify"}}'
```

Only one folder, and at most 5 definitions:

```sh
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  "$GATEWAY/v1/projects/$PROJECT/workspace/tools/find_definition" \
  -d '{"arguments": {"name": "Calculator.add", "path": "src", "max_results": 5}}'
```

In an agent run, name `find_definition` in `tools`. Autopilot work runs get it automatically when the gateway offers
it (next to `replace_in_file`, `run_tests` and the other extras). Small models see the example
`{"name": "parse_args"}` in the tool's description.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| `internal/contextpool` (this repository) | same commit | The outline's definition patterns (`FindDefs`, `Ext`, `IsManifest`) | not third-party |
| Go standard library (`regexp`, `sort`, `strconv`, `strings`) | Go 1.27.4 (`deploy/Dockerfile.gateway`, and the cloud test runs) | RE2 patterns, sorting | `govulncheck` with the whole gateway (section 8) |

No new third-party dependency.

## 6. Limitations and known risks

- Line patterns, not a parser: a definition split over lines, written by a macro, generated, or in a language not
  listed falls back to `mentions` and `used_in`. The hint says so.
- One search reads at most 200 matching lines. For a very common name, narrow it with `path`; the answer says
  `truncated`.
- Names with the same spelling in different modules all come back; the model picks by path.
- Searches the node copy as committed to the node: files written in the current run are included (writes go to the
  copy), files only in the project store but not yet copied are not.
- The `.py` variable form also matches a top-level reassignment. It is listed as a definition.
- Cloud-tested only (route tests against a fake node). The first real-stack and Windows runs are queued for the PC.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `invalid_argument`, "name must be one identifier" | The name has spaces, brackets or more than four parts. Pass only the name, for example `parse_args`. |
| `count: 0` with `used_in` | The name is used but not defined in the project (a library, or a form the patterns miss). Read the files in `used_in`. |
| `count: 0`, hint "does not appear" | Wrong spelling, or the name is not in any text file of the copy. |
| `case_differs: true` | The project spells it differently; use the spelling shown. |
| `search_failed` | The folder in `path` does not exist on the copy. Check it with `list_files`. |
| 409 `tool_unavailable` | The copy's node does not offer `search_text`. |

## 8. Test evidence

| Run | What | Result |
|---|---|---|
| [2026-11-12_001939Z_code-nav_d6b9c3d](../../HistoryTest/runs/2026-11-12_001939Z_code-nav_d6b9c3d/RUN.md) | Cloud, commit `d6b9c3d`, Go 1.27.4: `find_definition` through the tool route against a fake node (definitions in Python, Go, JavaScript, Ruby and shell files; test files last; qualified names; the case fallback; names only used; bad names and arguments refused before any node call; a folder outside the workspace; hostile node hits dropped; control characters removed; a failed search; read class), the gate, the test-file rule, and the tests whose tool lists changed | pass, 8 tests |
| [2026-11-12_001950Z_gateway_d6b9c3d](../../HistoryTest/runs/2026-11-12_001950Z_gateway_d6b9c3d/RUN.md) | Cloud: `go vet` and the whole Go gateway suite with the race detector | pass, 4 packages |
| [2026-11-12_002150Z_gateway_d6b9c3d](../../HistoryTest/runs/2026-11-12_002150Z_gateway_d6b9c3d/RUN.md) | Cloud: `govulncheck ./...` on Go 1.27.4 | pass, no vulnerabilities found |
| [2026-11-12_002403Z_gateway_fc3377a](../../HistoryTest/runs/2026-11-12_002403Z_gateway_fc3377a/RUN.md) | Cloud: the whole Go gateway suite with the race detector again, on the merge with main `7fc104a` (Autopilot `max_minutes`, which also changes the gateway) | pass, 4 packages |

Not yet shown: `find_definition` on a real stack with a real node and model, and on Windows (queued for the PC).
