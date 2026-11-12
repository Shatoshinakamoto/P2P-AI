# The `offline-docs` toolkit: `lookup_docs` for small models

Status: **available since 2026-11-12** (toolkit `offline-docs` 0.1.0, Go gateway, sandbox kind, read class).
Requested by the Autopilot thread on 2026-11-11 ("offline `lookup_docs`"), item 13 of
[tool-capability-plan.md](tool-capability-plan.md), as part of Pheonix's request to make small Ollama models more
tool capable. Code: `docs_tools.go` in `P2P-AI-Gateways/Go/internal/gateway/`; manifest
`deploy/toolkits/offline-docs.json`.

## 1. Overview

Small models guess library calls (`json.loads(text, strict)`, `sort.Slice(list, less)`) and then spend a test run
finding out they were wrong. The interpreters in the sandbox images carry their own documentation, so a model can
check first, without the internet:

`lookup_docs {language, name, cwd?, offset?}`

| `language` | `name` examples | Source |
|---|---|---|
| `python` | `json.loads`, `str.split`, `collections.OrderedDict.move_to_end`, `pathlib.Path`, `len` | `pydoc` text of the standard library, the builtins and packages installed in the image. Never project modules |
| `go` | `encoding/json.Marshal`, `json.Marshal`, `net/http.Client.Do`, `./internal/store.Open` (with `cwd` at the module) | `go doc`: the Go standard library and the project's own packages, offline |

The answer has `structured.docs`:

| Field | Meaning |
|---|---|
| `found` | `true` when the name was documented |
| `kind` | `module`, `class`, `function`, `value` (Python); `package`, `function`, `type`, `value` (Go) |
| `signature` | Python only, for example `loads(s, *, cls=None, ...)` |
| `source` | `builtin`, `stdlib`, `installed` (Python), `go` |
| `text` | at most 6000 characters of the help text, from `offset` |
| `total_chars`, `offset`, `truncated` | for reading a long page in parts: call again with `offset` = the previous `offset` + 6000 |
| `error` | when not found: `not_found`, `project_module` (a name of the project, not documented here), `import_failed`, `missing` (no `go` in the image), `timeout` |

The result also carries the run's `stdout`, `stderr` and `exit_code`, like every sandbox tool.

## 2. How it works

```mermaid
flowchart LR
  M[model or client] -- "lookup_docs {language, name}" --> G[gateway: allow-list, name pattern, role, exec policy]
  G -- "run_job: python3 -I -c <fixed program> language name offset" --> R[node's sandbox runner, no network]
  R -- "LOOKUP {json}" --> G
  G --> D["structured.docs (known fields only)"]
```

1. The gateway checks the language (allow-list) and the name (one pattern per language) and builds ONE fixed step:
   `python3 -I -c <program> <language> <name> <offset>`. The program is a constant of the gateway chosen by the
   language, at most 4096 bytes (the runner's limit per argument).
2. Python: the program removes the workspace (the current folder) from the import path, looks up the top-level
   module without importing it, refuses a module that lives in the workspace, and only then imports it (standard
   library or a package of the image) and renders `pydoc` text. Builtins (`len`, `str.split`) need no import.
3. Go: the program runs `go doc -- <name>` with `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOTELEMETRY=off` and `GOFLAGS`
   cleared, for at most 20 s. `go doc` reads source files only; it builds and runs nothing.
4. The program prints one line, `LOOKUP {json}`. The gateway keeps only the known fields, checks each (enumerations,
   whole numbers, sizes) and puts them in `structured.docs`. Without that line there is no `docs` field, so a broken
   run is never reported as "not found".

## 3. How it is secure

Threat model: the caller may be a manipulated model; the project's files are untrusted; the installed packages and
interpreters are part of the reviewed sandbox image.

| Threat | Control | Standard |
|---|---|---|
| The tool runs code chosen by the caller | one fixed program per language, a constant of the gateway; the caller's values are separate arguments, never part of the program or a shell line | CWE-78, CWE-94, NIST CM-7 |
| A name read as an option (`-u`, `--all`) or naming a path outside the workspace | Python names are dotted identifiers; Go names start with a letter, digit, `_` or `./`, hold no `..` or `//`, and follow `--` | CWE-88, CWE-22 |
| Looking up a project module runs the project's code (a `json.py` in the project) | the workspace is removed from the import path, a module found in the workspace is refused before import, `-I` drops `PYTHON*` variables and the user site | CWE-94, CWE-427 |
| `go doc` downloads or builds | `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS` cleared; the sandbox has no network | NIST SC-7, CM-7 |
| Slow or huge answers | 6000 characters per call, 20 s for `go doc`, the runner's own time, memory and output limits; the parser reads at most a 64 KiB line | CWE-400, CWE-770 |
| A misbehaving runner or a hostile docstring | only known fields and values are kept, sizes bounded; the result is marked `untrusted` and the agent-run system note says tool results are data | CWE-20, OWASP LLM01 |
| Who may run it | a sandbox tool: editor role and the exec policy (`GATEWAY_EXEC`), like `diagnostics`; read class, so no approval per call in agent runs | NIST AC-3, AC-6 |

This lists the controls applied; it is not a compliance claim.

## 4. How to use it

Needs a node with a sandbox runner and the dev images (`dev-core-*`), `GATEWAY_WORKSPACE_TOOLS=true` and
`GATEWAY_EXEC` allowing the caller's key. No setting of its own.

```sh
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  "$GATEWAY/v1/projects/$PROJECT/workspace/tools/lookup_docs" \
  -d '{"arguments": {"language": "python", "name": "json.loads"}}'
```

A project's Go package, with the module in `svc/`:

```sh
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  "$GATEWAY/v1/projects/$PROJECT/workspace/tools/lookup_docs" \
  -d '{"arguments": {"language": "go", "name": "./internal/store.Open", "cwd": "svc"}}'
```

The second part of a long page: add `"offset": 6000`.

In an agent run, name `lookup_docs` in `tools`. Small models see the example `{"language": "python", "name":
"json.loads"}` in the tool's description.

## 5. Dependencies

| Name | Version | Purpose | CVE check |
|---|---|---|---|
| Python 3 (`pydoc`, `inspect`, `importlib`) in the sandbox images | the image's own `python3` (the program needs 3.9 or later) | renders the Python text | part of the image scans (`trivy`), no new package |
| Go toolchain in the sandbox images (`go doc`) | the image's own, when present | renders the Go text | part of the image scans, no new package |
| Go standard library (`encoding/json`, `regexp`, `strings`) | Go 1.27.4 | gateway side | `govulncheck` with the whole gateway (section 8) |

No new third-party dependency.

## 6. Limitations and known risks

- Python: only the standard library, the builtins and packages installed in the image. A project's own Python code is
  not documented (read it with `read_file` or `find_definition`). Importing an installed package runs its import
  code inside the sandbox; the image's packages are trusted as part of the image.
- Go: the standard library and the project's packages; third-party modules only if they are already in the image's
  module cache (nothing is downloaded).
- No JavaScript, Rust or C documentation yet: their tools have no offline reference command in the images.
- `kind` for Go is read from the first line of `go doc` output; unusual output gives `value`.
- Cloud-tested only: the programs ran with the real `python3` and `go` of the cloud machine, the route against a fake
  runner. A run on the real sandbox images and on the PC is queued.

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| 400 "name must be a dotted Python name" or "a Go package or symbol" | Pass only the name, for example `json.loads` or `encoding/json.Marshal`, no call, spaces or flags |
| `error: not_found` | Wrong spelling, or the package is not installed in the image |
| `error: project_module` | The name is a module of the project: read its source instead |
| `error: missing` | The image has no `go` |
| 403 | Sandbox tools need the editor role, and `GATEWAY_EXEC` must allow the key |
| 409 `tool_unavailable` | The copy's node has no sandbox runner |
| `truncated: true` | Read the rest with `offset` |

## 8. Test evidence

| Run | What | Result |
|---|---|---|
| [2026-11-12_005616Z_offline-docs_4b8493f](../../HistoryTest/runs/2026-11-12_005616Z_offline-docs_4b8493f/RUN.md) | Cloud, commit `4b8493f`, Go 1.27.4, python3 3.13: the step and every refused argument, program size and syntax, the parser with hostile output, the programs with the real `python3` and `go` (a project `json.py` and package that must never be imported, a project Go package, paging, missing names), the route against a fake runner, and the example and registry tests | pass, 7 tests |
| [2026-11-12_005639Z_gateway_4b8493f](../../HistoryTest/runs/2026-11-12_005639Z_gateway_4b8493f/RUN.md) | Cloud: `go vet` and the whole Go gateway suite with the race detector | pass, 4 packages |
| [2026-11-12_005831Z_gateway_4b8493f](../../HistoryTest/runs/2026-11-12_005831Z_gateway_4b8493f/RUN.md) | Cloud: `govulncheck ./...` | pass, no vulnerabilities found |

Not yet shown: `lookup_docs` in the real sandbox images (`dev-core-*`) on a node, and on the PC.
