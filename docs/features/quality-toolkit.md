# The `quality` toolkit: code diagnostics and format checks without running the code

Status: **available since 2026-11-11** (toolkit `quality` 0.2.0 since 2026-11-23, adding `format_check`; Go gateway, sandbox kind). Requested by Pheonix
(more tool capability for small models) and by the Autopilot thread ("diagnostics"). Proposed in
[tool-capability-plan.md](tool-capability-plan.md).

## 1. Overview

`diagnostics` checks a project's source files and returns a list of findings: file, line, column, severity, message.
A small model fixes `src/calc.py line 12: expected ':'` much more reliably than it reads 200 lines of test output, and a
check that takes a second can run after every edit, before the slower tests.

It uses only what the sandbox dev images carry today, so there is no image change and no new dependency.

| `checker` | Files | What runs | Finds |
|---|---|---|---|
| `python` | `.py` | Python's own `compile()` on each file | syntax errors, syntax warnings |
| `json` | `.json` | Python's `json` parser | parse errors |
| `javascript` | `.js`, `.mjs`, `.cjs` | `node --check` | syntax errors |
| `shell` | `.sh` | `sh -n` | syntax errors |
| `c` | `.c` | `gcc -fsyntax-only -Wall -Wextra` | compiler errors and warnings |
| `cpp` | `.cc`, `.cpp`, `.cxx` | `g++ -fsyntax-only -Wall -Wextra` | compiler errors and warnings |
| `go` | `.go` | `gofmt -l` and `go vet ./...` (when the image has Go) | formatting, vet findings, compile errors |

Since 2026-11-11 the edit tools call it on their own: after `replace_in_file` or `apply_patch` wrote a file, the
checker for its type runs and the findings come back in the edit's answer (the lint gate,
[edit-toolkit.md](edit-toolkit.md)).

### `format_check` (0.2.0, 2026-11-23, ADR-019 T4 "lang-tools")

`format_check {checker, cwd?, path?}` lists the lines a code formatter would change, as the same findings. It only
checks: no file is changed (the sandbox copy is thrown away anyway, and a fix must come through the workspace edit
tools so the person sees it). A model runs it before it finishes, so a project's CI does not fail on formatting.

| `checker` | Files | What runs | Finds |
|---|---|---|---|
| `go` | `.go` | `gofmt -d` | one finding per changed block, at its first changed line; parse errors as errors |
| `rust` | `.rs` | `rustfmt --check --edition 2021` (reads the project's `rustfmt.toml`) | one finding per changed block; "rustfmt could not parse this file" as an error |
| `c`, `cpp` | `.c`, `.h` / `.cc`, `.cpp`, `.cxx`, `.hpp`, `.hh` | `clang-format --dry-run --style=file --fallback-style=none` | one finding per line to change; **only with the project's own `.clang-format`** (none: one note, nothing checked, so a project is never judged by a style it did not choose) |
| `whitespace` | every text file (binary files skipped) | the program itself | trailing spaces or tabs (not in `.md`, `.diff`, `.patch`), tabs and spaces mixed in an indent, mixed CRLF and LF line endings, no newline at the end; at most 20 findings per file plus a count of the rest |

The answer is `structured.format`, the same shape as `structured.diagnostics`. Every finding is a `warning`, except a
file the formatter could not parse (`error`). Python and JavaScript formatters (`black`, `prettier`) are not in the
sandbox images, so they are not offered (section 6).

## 2. How it works

```mermaid
flowchart LR
  M[model or client] -- "diagnostics {checker, cwd?, path?}" --> G[gateway: allow-list, path rules]
  G -- "python3 -I -c PROGRAM_OF_THAT_CHECKER checker path" --> S[sandbox runner: snapshot of the copy, no network]
  S -- "path:line:col: severity: message ... SUMMARY" --> G
  G -- "structured.diagnostics.findings[]" --> M
```

The gateway builds one fixed command (`quality_tools.go`, `buildDiagnostics`). The program walks the files of the chosen
kind, runs the checker and prints one line per finding plus a summary line.

The program is sent as one argument of the sandbox step, and a sandbox runner accepts at most 4096 bytes per
argument ([sandbox-runner.md](sandbox-runner.md)). So each checker has its own program, put together from fixed
parts (`diagProgram`): the shared start, the helpers that checker needs, its own part and the summary line. They are
2,179 to 3,155 bytes. Since 0.1.1 paths in findings use `/` on every operating system. `parseDiagnostics` turns that into
`structured.diagnostics`: `checker`, `files_checked`, `findings`, `errors`, `warnings`, `truncated`, and
`checker_missing` when the image lacks the program (so "no Go in this image" is not shown as "no findings").
Without a summary line (the script did not finish) there is no `diagnostics` object.

Findings are data, not a failure: the call's `is_error` stays false when the checker found problems.

`format_check` works the same way (`format_tools.go`, `buildFormatCheck`, `formatProgram`): the same shared start and
helpers, its own parts, the same summary line and parser. Its programs are 2,923 to 3,113 bytes
(`TestFormatProgramsFitTheRunner`).

## 3. How it is secure

| Threat | Control | Reference |
|---|---|---|
| The caller picks the program or its flags | `checker` is one of seven names (`format_check`: five); the program and flags are fixed in the gateway; the tool is `ExecFixed` (read class, no approval, exec policy and role still apply) | CWE-78, CWE-88, NIST AC-3 |
| Reading outside the project | `cwd` and `path` are clean workspace paths, `path` inside `cwd`, passed as separate arguments; links are not followed | CWE-22, CWE-59 |
| A checker that runs project code | none does: they parse or type-check. Python files are compiled, never imported; the script itself runs in isolated mode (`python3 -I`). Rust is left out on purpose because `cargo check` runs build scripts | CWE-94, NIST CM-7 |
| Downloads | the sandbox has no network; Go also runs with `GOPROXY=off`, `GOTOOLCHAIN=local`, `GOFLAGS` cleared | NIST SC-7 |
| A file named like an option (`-w.go` would make `gofmt` rewrite files) | since 2026-11-23 the shared file walk passes a name that starts with `-` as `./-w.go`, for both tools | CWE-88 |
| `format_check` changing files | `gofmt -d`, `rustfmt --check`, `clang-format --dry-run` only print; a test checks that no program holds a write flag or opens a file for writing, and that the files are unchanged after a real run | NIST SI-7 |
| Huge projects or output | 2000 files, 1 MiB per file, 200 findings, 300 bytes per message, 20 s per external checker call, plus the runner's limits; vendored and build folders are skipped | CWE-400, CWE-770 |
| Findings used as instructions | file names and messages are project text: cut to one line, returned inside a result marked `untrusted` | OWASP LLM01 |

A test runs the real script on a project holding a file that would leave a marker if it were imported or run, a broken
file under `node_modules` and a link out of the project: no marker, neither is checked.

## 4. How to use it

Needs `GATEWAY_WORKSPACE_TOOLS`, `GATEWAY_EXEC` (`admin` or `all`), a ready copy of the project on a node with a
sandbox runner, and the editor role (as for every sandbox tool).

```
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"checker": "python", "path": "src"}}' \
  "$GW/v1/projects/$PID/workspace/tools/diagnostics"
```

```json
{"tool": "diagnostics", "is_error": false, "untrusted": true,
 "structured": {"exit_code": 0, "diagnostics": {"checker": "python", "files_checked": 3, "errors": 1, "warnings": 0, "truncated": false,
   "findings": [{"file": "src/bad.py", "line": 1, "column": 14, "severity": "error", "message": "expected ':'"}]}}}
```

In an agent run: `"tools": ["read_file", "replace_in_file", "diagnostics", "run_tests"]`. Small models see the example
`{"checker": "python", "path": "src"}`.

`format_check` the same way, with its own name:

```
curl -sS -H "Authorization: Bearer $KEY" -H 'Content-Type: application/json' \
  -d '{"arguments": {"checker": "go", "path": "cmd"}}' \
  "$GW/v1/projects/$PID/workspace/tools/format_check"
```

```json
{"tool": "format_check", "is_error": false, "untrusted": true,
 "structured": {"exit_code": 0, "format": {"checker": "go", "files_checked": 12, "errors": 0, "warnings": 1, "truncated": false,
   "findings": [{"file": "cmd/main.go", "line": 14, "column": 0, "severity": "warning", "message": "not formatted with gofmt: gofmt would change this block"}]}}}
```

The `review` bundle (0.2.0) includes it. The example small models see is `{"checker": "go", "path": "cmd"}`.

## 5. Dependencies

None new. `python3` (in every sandbox image) runs the script with its standard library; `node`, `sh`, `gcc`, `g++`,
`go` and `gofmt` are used when the image has them; `format_check` uses `gofmt`, `rustfmt` and `clang-format` the same
way (`dev-systems-ubi9` has the Rust toolchain and clang; `dev-core` has `gofmt` only where Go is installed). Their versions and CVE status are those of the sandbox images
([dev-images.md](dev-images.md), `docs/files/image-vulnerability-review.md`).

## 6. Limitations and known risks

- Syntax level for Python, JavaScript and shell: no unused names, no types. `ruff`, `eslint`, `tsc`, `mypy`,
  `staticcheck` would add that but must be added to the images first (pinned, scanned); planned.
- C and C++ files are checked one at a time without the project's include paths, so a missing header shows as an error.
- `go vet` needs the module's dependencies in the copy (vendored or in the module cache of the image).
- **0.1.0 did not work on a real node.** Its one program for all checkers was 6,019 bytes and every sandbox runner
  refused it (`invalid_argument`, shown as `400`). The unit tests ran the program with a local `python3` and never
  passed it through a runner, so they did not see it; the PC run of 2026-11-11 did. Fixed in 0.1.1. The lint gate of
  the edit tools and the checks after a write in agent runs use this tool, so with 0.1.0 their `diagnostics` field
  was always missing on a real node.
- `format_check` offers no Python or JavaScript formatter: `black`, `ruff format` and `prettier` are not in the
  images. TODO: add them (pinned, scanned) in an image update, then a `python` and `javascript` checker.
- `format_check` for C and C++ needs `clang-format`, which only some images have (`checker_missing` says so), and the
  project's own `.clang-format`.
- `rustfmt` follows `mod` declarations, so a file can be reported through its parent too; findings are deduplicated
  per file and line.
- A new checker, or a longer one, must stay under 4096 bytes: `TestDiagnosticsProgramsFitTheRunner` fails otherwise.
- Tested in the cloud with the real `python3`, `node`, `sh`, `gcc` and `go` and through the node module's real runner
  code; not yet run inside the sandbox images on a real stack (section 8).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `checker_missing: "go"` (or `node`, `gcc`) | the image has no such program; use a dev image that has it |
| `files_checked: 0` | no file of that kind under `cwd`/`path`, or all are in skipped folders (`node_modules`, `vendor`, `build`, ...) |
| no `diagnostics` object in the result | the script did not finish (timeout); narrow `path` |
| `400` / `invalid_argument` from the node for every `diagnostics` call | gateway with toolkit `quality` 0.1.0 (see section 6); update the gateway |
| `500` / `internal`, "this tool's command does not fit a sandbox runner" | a gateway bug: a tool built a step over the runner's limits. Report it; the gateway log names the tool |
| `invalid_arguments` with `field: checker` | use one of `c`, `cpp`, `go`, `javascript`, `json`, `python`, `shell` (`format_check`: `c`, `cpp`, `go`, `rust`, `whitespace`) |
| `format_check` `c`: "no .clang-format file" | the project has no C/C++ style; add a `.clang-format` (for example `BasedOnStyle: LLVM`) to check against it |
| `format_check` `checker_missing: "rustfmt"` (or `clang-format`, `gofmt`) | the image has no such program; use a dev image that has it (`dev-systems-ubi9`) |

## 8. Test evidence

| Run | What | Result |
|---|---|---|
| [2026-11-11_140902Z_toolkits_c61c989](../../HistoryTest/runs/2026-11-11_140902Z_toolkits_c61c989/RUN.md) | Test PC, real stack, main `c61c989`, toolkit 0.1.0: `diagnostics` on a real sandbox runner | **fail for this tool** (run verdict partial): `400 invalid_argument`. This run found the fault of section 6 |
| [2026-11-11_141037Z_security-scan_c61c989](../../HistoryTest/runs/2026-11-11_141037Z_security-scan_c61c989/RUN.md) | Test PC, Windows: the gateway tests with a Windows `python3` | partial: `TestDiagnosticsScriptWithRealTools` failed on `src\bad.py` (path separator), fixed in 0.1.1 |
| [2026-11-11_191136Z_toolkits_85c53d7](../../HistoryTest/runs/2026-11-11_191136Z_toolkits_85c53d7/RUN.md) | Cloud, commit `85c53d7`, toolkit 0.1.1: the steps the gateway builds for all seven checkers, given to the node module's real runner code (`ParseJob` with default limits, `Runner.Run`) on a project with one broken file per language; and an argument of 6,019 bytes | pass: all seven accepted and run, six report the broken file, `go` reports the missing program (not on the runner's PATH there); 6,019 bytes refused as on the PC |
| [2026-11-11_191138Z_gateway_85c53d7](../../HistoryTest/runs/2026-11-11_191138Z_gateway_85c53d7/RUN.md) | Cloud: the size test of every checker program, the step check, builder, parser, the programs with the real `python3`, `node`, `sh`, `gcc`, `go`, `run_python`, the lint gate | pass, 12 tests |
| [2026-11-11_191146Z_node-go_85c53d7](../../HistoryTest/runs/2026-11-11_191146Z_node-go_85c53d7/RUN.md) | Cloud: Go node module, vet for three operating systems, all tests with the race detector, the pinned argument limit of the runner | pass |
| [2026-11-11_191232Z_gateway_85c53d7](../../HistoryTest/runs/2026-11-11_191232Z_gateway_85c53d7/RUN.md) | Cloud: whole Go gateway suite with the race detector, vet for Linux and Windows | pass |
| [2026-11-23_032941Z_gateway_856530f](../../HistoryTest/runs/2026-11-23_032941Z_gateway_856530f/RUN.md) | Cloud: whole Go gateway suite with the race detector after `format_check` (0.2.0) and `rerun_failures` | **fail**, 1 test: `TestToolBundleRuns` still counted 14 tools in the `review` bundle, which gained `format_check`; the test was updated |
| [2026-11-23_033343Z_gateway_06b9c7f](../../HistoryTest/runs/2026-11-23_033343Z_gateway_06b9c7f/RUN.md) | Cloud: re-run of that test with the new tool tests (real `python3`, `pytest`, `gofmt`, `rustfmt`, `clang-format`), registry and bundle tests, race detector | pass, 32 tests |
| [2026-11-23_033522Z_toolkits_06b9c7f](../../HistoryTest/runs/2026-11-23_033522Z_toolkits_06b9c7f/RUN.md) | Cloud: the steps the gateway builds for the five `format_check` checkers and `rerun_failures` (pytest, unittest), given to the node module's real runner code | pass: all seven accepted and run; `c`, `cpp`, `whitespace` report the badly formatted file, `go` and `rust` report the missing program (not on the runner's fixed PATH there) |

Not yet shown: `diagnostics` 0.1.1 inside a sandbox image on a real stack, and the two Windows tests on Windows.
`deploy/smoke_toolkits.py` now runs every checker of both tools through the real runner; the PC run is requested.
Not yet shown either: `format_check` and `rerun_failures` on a real stack (same smoke script).
