# The `edit` toolkit: small edits, patches over several files, the lint gate and the write guard

Status: **available** (toolkit `edit` 0.3.1, Go gateway, gateway kind). `replace_in_file` since 2026-11-10 (built for
Autopilot), `apply_patch` and the lint gate since 2026-11-11 (requested by Pheonix: more tool capability for small
models; asked for by the Autopilot thread; items 2 and 3 of section 6 in
[tool-capability-plan.md](tool-capability-plan.md)). The write guard for `write_file` in agent runs and the Python
line check since 2026-11-11 (asked for by the Autopilot thread after eval round 2). Code: `edit_tools.go`,
`patch_tools.go`, `edit_lint.go`, `agent_write_guard.go`, `py_quick.go` in `P2P-AI-Gateways/Go/internal/gateway/`.

## 1. Overview

Models change files badly when they have to send the whole file again: they drop lines or stop early. The `edit`
toolkit gives them two smaller ways to change text files of a project's copy on its node.

| Tool | What it does | Access |
|---|---|---|
| `replace_in_file {path, old_text, new_text, all?}` | Replaces one exact piece of text (or every occurrence with `all`). | write |
| `apply_patch {patch, dry_run?}` | Applies a unified diff (the format of `git diff`) over up to 10 files. Every hunk is checked first; nothing is written unless all of them fit. `dry_run: true` only checks. | write (a dry run needs no approval) |

After either tool wrote a file, the **lint gate** runs the read-only checker for that file type and puts its findings
into the edit's own answer, so the model hears about a syntax error in the same step, not from a test log three steps
later.

The **write guard** does the same for `write_file` calls that a model makes in an agent run, and it acts earlier where
it can: line breaks that arrived as the two characters backslash and n are written as real line breaks, and a Python
or Go file that cannot parse is answered to the model instead of written.

## 2. How it works

```mermaid
flowchart TD
  M[model or client] -- "apply_patch {patch}" --> P[gateway: parse the diff, check every path]
  P -- "read_file per file" --> N[(node copy)]
  P --> A{every hunk fits? Go and JSON still parse?}
  A -- no --> E[answer: file, hunk, what the file has there. Nothing written]
  A -- "yes, dry_run" --> D[answer: what would change. Nothing written]
  A -- yes --> W["write_file per file, pinned to the SHA-256 that was read"]
  W -- "a write is refused" --> U[put the earlier files back, answer write_failed]
  W --> L["lint gate: diagnostics {checker, path} in the sandbox"]
  L --> R[answer: files, added, removed, diagnostics]
```

### `replace_in_file`

Reads the file (`read_file`), requires `old_text` to appear exactly once (or `all: true`), refuses an edit that breaks
the syntax of a Go or JSON file that parsed before, or that gives a Python file one of the four line problems of the
Python line check below (`edit_breaks_syntax`, checked in the gateway, nothing is run), and
writes the result with `write_file` pinned to the SHA-256 of what it read. The answer carries the numbered lines
around the change (`context`).

### `apply_patch`

The patch is a unified diff:

```diff
--- a/src/calc.py
+++ b/src/calc.py
@@ -1,2 +1,2 @@
 def add(a, b):
-    return a - b
+    return a + b
--- /dev/null
+++ b/docs/notes.md
@@ -0,0 +1 @@
+add() subtracted before this change.
```

- A file starts with `--- old` and `+++ new`. The `a/` and `b/` prefixes of git are dropped when both sides carry
  them. `/dev/null` as the old side creates the file (it must not exist); as the new side it deletes the file (the
  hunks must remove every line; use `delete_path` for a large file).
- Hunk lines start with a space (unchanged), `-` (removed) or `+` (added). An empty line inside a hunk counts as an
  empty unchanged line. `diff --git`, `index`, file mode lines and Markdown code fences are skipped.
- **A hunk is placed by its content, not by its numbers.** Small models get the numbers of `@@ -a,b +c,d @@` wrong, so
  the block of unchanged and removed lines must appear in the file, in order. Exact text is tried first, then text that
  differs only in trailing white space. When the block fits in several places, the header's line number picks the
  nearest; without a number the hunk is refused as ambiguous. A bare `@@`, or no `@@` at all, is accepted.
- Unchanged lines keep the file's own text, CRLF files stay CRLF, and the last line keeps its ending unless the patch
  carries `\ No newline at end of file`.
- Hunks of one file must be in the order of the file. Each file may appear once.
- Go, JSON and Python files get the same syntax check as `replace_in_file`.

When a hunk does not fit, the answer names it and shows where it stops fitting, for example
`hunk 1 of calc.py: it does not match the file. Its first 1 lines fit at line 5, but then the hunk has "return a * b"
where the file has "return a - b"`. Nothing is written.

Answers:

| Case | `structured` |
|---|---|
| applied | `{"applied": true, "files": [{"path", "action": "modify"\|"create"\|"delete", "hunks", "added", "removed"}], "added", "removed", "diagnostics"?}` |
| dry run | `{"dry_run": true, "would_apply": true, "files": [...], "note"}` |
| refused | `{"error": {"code", "message"}}` with `is_error: true` |

Error codes: `invalid_argument`, `invalid_patch` (not a diff, rename, binary, invalid or repeated path, too many files
or hunks), `read_failed`, `file_exists`, `file_too_large`, `hunk_failed`, `edit_breaks_syntax`, `no_changes`,
`write_failed` (then `partly_applied` lists files that could not be put back, if any).

### In agent runs

- A call of `replace_in_file` or `apply_patch` waits for the approval of the run's owner, who sees the exact
  arguments ([agent-runs.md](agent-runs.md), approvals).
- `apply_patch` with `dry_run: true` writes nothing and waits for no approval.
- **Check first, ask second:** before the gateway asks for the approval of an `apply_patch` call, it runs the tool's
  own dry run. A patch that does not fit is answered to the model at once, so the owner is never asked to approve a
  change that cannot be applied.
- Only an applied patch counts as a change of the run (Autopilot reads that number).

### The lint gate

For each written file with a known type, the gateway runs `diagnostics {checker, path}`
([quality-toolkit.md](quality-toolkit.md)) in the sandbox runner next to the node, on a snapshot of the copy, and
keeps the findings of that file: errors first, at most 10.

| Extension | Checker |
|---|---|
| `.py` | `python` |
| `.js`, `.mjs`, `.cjs` | `javascript` |
| `.sh` | `shell` |
| `.c` | `c` |
| `.cc`, `.cpp`, `.cxx` | `cpp` |
| `.go` | `go` |

The edit's answer then has `"diagnostics": {"checked": [paths], "errors", "warnings", "findings": [{file, line,
column, severity, message}], "note"?, "not_checked"?}`. The field is absent when the gate did not run (see section 6).
The gate reports and does not undo the edit: the finding may have been in the file before, and an edit in two steps
must stay possible. JSON has no checker here because a JSON edit that breaks the file is refused before the write.

### The write guard

Why: in the Autopilot evals of 2026-11-11 a 7B model wrote Python files that could not parse and never recovered,
because the only answer it got was a test log several steps later
([run 2026-11-11_085500Z_autopilot_be60b4a](../../HistoryTest/runs/2026-11-11_085500Z_autopilot_be60b4a/RUN.md)). It
broke files in two ways: line breaks arrived as the two characters backslash and n (escaped twice in the JSON of the
call), so `def f():\n    return 1` was one line of text; and a body was not indented.

The guard covers `write_file` calls of agent runs only. A client that calls the tool route or the MCP endpoint
itself gets the node's `write_file` unchanged: it is a program that means what it sends.

```mermaid
flowchart TD
  M[model] -- "write_file {path, text}" --> C[argument checks of the run]
  C --> F{"backslash-n outside a string, and the fixed text is verified?"}
  F -- yes --> X["write them as line breaks; event tool.cleaned {fix: literal_newlines}"]
  F -- no --> S
  X --> S{"Python or Go, and the text cannot parse?"}
  S -- yes --> R["answer text_breaks_syntax: line and problem. No approval asked, nothing written"]
  S -- no --> A[approval: the owner sees the text that will be written]
  A --> W[write_file on the node]
  W --> L["after the write: text_fixed, syntax_error for invalid JSON, lint gate diagnostics"]
  L --> O[answer to the model]
```

Step by step:

1. **Fix, before approval.** Only when the text as sent is broken for certain and the fixed text is verified:

   | File type | The text as sent | The fixed text must |
   |---|---|---|
   | `.py`, `.pyi` | has a backslash outside a string that no line break follows, or is one comment line with code after a `\n` | pass the Python line check and hold no tab |
   | `.go` | does not parse | parse (`go/parser`) |
   | `.json` | is not valid JSON | be valid JSON |
   | `.c`, `.h`, `.cc`, `.cpp`, `.cxx`, `.hpp`, `.hh`, `.java` | is a whole file on one line with at least two `\n` outside strings | have no backslash left outside a string |
   | `.sh`, `.bash` | the same, and starts with `#!` | have no `\n` left outside a string and keep its `#!` line |

   Two readings are tried. First: only the sequences outside strings and comments become line breaks, and `\t`
   there becomes a tab (four spaces in Python); those inside strings are the program's own and stay. Second, for a
   text on one line: the whole text is read as the body of a JSON string, which also undoes `\"` and `\\`. The first
   reading that verifies is taken. Otherwise the text stays as the model wrote it. JavaScript and TypeScript are
   never fixed (a regular expression literal may hold a backslash outside a string), and neither is prose, YAML or
   any other type.
2. **Refuse, before approval.** A Python file with one of the four problems of the Python line check, or a Go file
   that `go/parser` rejects, is not written. The model gets `text_breaks_syntax` with the line and the problem, the
   owner is not asked. JSON is not refused, because files such as `tsconfig.json` hold comments on purpose.
3. **Report, after the write.** The result's `structured` gains `text_fixed` (a sentence with the number of line
   breaks, when step 1 acted), `syntax_error` (a `.json` file that is not valid JSON) and `diagnostics` (the lint
   gate's findings for the file, same shape and same conditions as above).

Paths with a `testdata` or `fixtures` folder are left alone in steps 1 and 2, because broken files are kept there on
purpose. Text above 1 MiB and calls with base64 content pass unchanged.

What the model and the owner see:

| Case | Where | Content |
|---|---|---|
| fixed | event `tool.cleaned` | `{"fields": ["text"], "fix": "literal_newlines", "line_breaks": N}` |
| fixed | approval | the fixed text (the arguments that will run) |
| fixed | result `structured.text_fixed` | "N line breaks arrived as the two characters backslash and n and were written as real line breaks. Inside the JSON of a tool call a line break is written \n, with ONE backslash." |
| refused | tool message (the event `tool.failed` carries only the code) | `{"tool": "write_file", "is_error": true, "untrusted": true, "error": {"code": "text_breaks_syntax", "message": "the file was NOT written because its new text cannot parse: line 4: expected an indented block after the line that ends with ':'. Fix the text and call write_file again with the whole file."}}` |
| invalid JSON | result `structured.syntax_error` | "The file was written, but it is not valid JSON. Write it again with the fix, unless it is meant to hold comments." |
| lint findings | result `structured.diagnostics` | as for the lint gate |

### The Python line check

`pyQuickCheck` (`py_quick.go`) reads Python text the way Python's tokenizer does (strings with one, two or three
quotes, f-strings with strings nested in their fields, comments, open brackets, backslash line continuations) and
reports four problems that can be seen from the lines alone:

| Message | Meaning |
|---|---|
| `unexpected character after a backslash outside a string` | a backslash outside a string or comment that no line break follows |
| `unexpected indent` | a line indented deeper than the line before, which did not end with `:` |
| `expected an indented block after the line that ends with ':'` | no deeper line follows a line that ends with `:` |
| `unindent does not match any outer indentation level` | a line indented less, to a depth no open block has |

It is not a Python parser: a file that passes can still be invalid, and the lint gate finds the rest. Its rule is the
other direction: **it never reports a file that Python accepts.** Where it lacks the knowledge (tabs in indentation,
form feeds, strings nested more than 6 deep) it reports nothing. It executes nothing and needs no sandbox, so it also
works where `GATEWAY_EXEC` is off. The same check makes `replace_in_file` and `apply_patch` refuse an edit that gives
a Python file one of these problems when the file had none before (`edit_breaks_syntax`).

## 3. How it is secure

Threat model: the arguments are written by a model, which may be steered by text in the project (prompt injection).
The assets are the project's files on the node and the owner's attention at approval time.

| Control | Where | Standard |
|---|---|---|
| Write tools: editor role on the tool route and in MCP sessions; in agent runs the owner approves the exact call | tool table (`Write: true`), `agent_runs_exec.go` | NIST AC-3, AC-6; OWASP LLM06 |
| A dry run skips the approval only when `dry_run` is the JSON value `true`; the handler uses the same test and returns before its first write (test: a dry run sends no write to the node) | `patchDryRun` | NIST AC-3 |
| Every path inside a patch passes the same rule as a path argument (relative, no `..`, no reserved prefix), and the node checks it again | `parsePatch`, `validToolPath`, node `checkRel` | CWE-22 |
| Bounded input: patch of at most 64 KB, 10 files, 100 hunks; files of at most 256 KB | `patch_tools.go` | CWE-400, CWE-770 |
| Each write is pinned to the content the hunks were checked against; a new file must not exist | `write_file` `expected_sha256`, `must_not_exist` | CWE-367 |
| No shell and no `patch` program: the diff is parsed and applied in the gateway process | `patch_tools.go` | CWE-78 |
| Autopilot's Auto-approve guard reads the paths inside a patch: a patch that names a protected path, carries a credential pattern or cannot be read stays pending for a person | `missions_approve_guard.go` | OWASP LLM06; NIST AC-6, CM-5; CWE-798 |
| The lint gate does only what the caller could do with `diagnostics`: it needs `GATEWAY_EXEC` for the caller's key and runs a fixed read-only program that executes no project code; bounded to 3 checker runs per edit with a deadline | `edit_lint.go` | NIST AC-3, CM-7; CWE-400 |
| Write guard, approval integrity: the fix is made before the approval prompt is built. The owner approves, the Auto-approve guard reads and the node writes the same arguments (test: the pending approval shows the fixed text) | `agentToolCall`, `agentWriteGuard` | OWASP LLM06; NIST AC-3 |
| Write guard never guesses: a fix is written only when the result is verified (Python line check, `go/parser`, `encoding/json`, or no backslash left outside a string); file types where a backslash outside a string can be meant are never touched | `writeTextFix`, `writeFixVerified` | NIST SI-10; CWE-20 |
| Write guard adds no permission: role, exec policy, approval and the node's own checks all still run, on the arguments the guard returns. A refusal happens before any of them and writes nothing | `agentToolCall` | NIST AC-3, AC-6 |
| Refusals and notes of the guard are fixed sentences with numbers; no text of the file is echoed. A Go parser message is cut to 300 characters and cleaned | `writeSyntaxProblem`, `agentWriteAfter` | OWASP LLM01 |
| The Python line check is one pass with no regular expressions; nesting of strings inside f-string fields is followed 6 deep and not judged beyond; text above 1 MiB is not judged | `py_quick.go` | CWE-400, CWE-674, CWE-1333 |
| The guard can be switched off (`GATEWAY_AGENT_WRITE_GUARD=false`) | `config.go` | NIST CM-7 |
| Results (file lines in an error, checker findings) are project text: cut short and marked untrusted | `patchEcho`, `parseDiagnostics` | OWASP LLM01 |
| Log lines carry key, project, tool, outcome and duration, never arguments or results | `execWorkspaceTool` | NIST AU-3; CWE-532 |

This follows the project's standards; it is not a compliance claim. Formal compliance needs an assessment.

## 4. How to use it

The toolkit is offered wherever the node file tools are (`GATEWAY_WORKSPACE_TOOLS=true`, a copy on a node that offers
`read_file` and `write_file`; `apply_patch` also needs `delete_path`). The lint gate also needs `GATEWAY_EXEC` for the
caller's key and a sandbox runner on the node.

Check a patch, then apply it (tool route):

```sh
curl -sS -H "Authorization: Bearer $KEY" -H "Content-Type: application/json" \
  "$GATEWAY/v1/projects/$PROJECT/workspace/tools/apply_patch" \
  -d '{"arguments": {"dry_run": true, "patch": "--- a/calc.py\n+++ b/calc.py\n@@ -1,2 +1,2 @@\n def add(a, b):\n-    return a - b\n+    return a + b\n"}}'
```

Leave `dry_run` out to apply it. In an agent run, name the tools in `tools`:
`{"project_id": "...", "model": "qwen2.5-coder:7b", "tools": ["read_file", "apply_patch", "replace_in_file", "run_tests"], ...}`.

Settings ([configuration/gateway-compose.md](../configuration/gateway-compose.md)): `GATEWAY_EDIT_LINT` (default
`true`) switches the lint gate, `GATEWAY_AGENT_WRITE_GUARD` (default `true`) switches the write guard.

The write guard needs nothing else: it acts on every `write_file` call of an agent run. To see it, start a run whose
model writes a Python file and watch the events:

```sh
curl -sS -N -H "Authorization: Bearer $KEY" "$GATEWAY/v1/agent/runs/$RUN/events"
# event: tool.cleaned   data: {... "payload": {"fields": ["text"], "fix": "literal_newlines", "line_breaks": 2}}
# event: tool.failed    data: {... "payload": {"code": "text_breaks_syntax"}}
```

## 5. Dependencies

None new. Go standard library only (`go/parser`, `encoding/json`, `regexp`). The lint gate uses the checkers the
sandbox images already carry (see [quality-toolkit.md](quality-toolkit.md)). No third-party package was added, so
there is nothing to check for CVEs in this change. The write guard and the Python line check use the standard library
only as well. The test that compares the line check with a real Python needs `python3` on the test machine (it is
skipped without one); the gateway itself never runs Python for this.

## 6. Limitations and known risks

- Text files only (UTF-8, at most 256 KB). No renames (use `move_path`, then patch), no mode changes, no binary patches.
- "Whole or not at all" is done by checking everything first and putting files back when a write is refused. The node
  has no transaction over several files: if the node stops between two writes, some files are written. The answer
  (`partly_applied`) names files that could not be put back. Take a snapshot first
  ([workspace-snapshots.md](workspace-snapshots.md)) when that matters.
- Deleting through a patch is not pinned to a hash (`delete_path` has no such precondition): a file changed between
  the check and the delete is deleted anyway.
- A removed line `-- x` followed by an added line `++ y` reads like a file header (`--- x`, `+++ y`). Such a patch is
  refused as an invalid path or a rename; use `replace_in_file` for it.
- The lint gate needs the sandbox. Without `GATEWAY_EXEC` for the key, without a runner, when the runner is busy or
  when the image lacks the checker, the answer has no `diagnostics` field. No field does not mean "no errors".
- The gate lists findings of the file as it is now, not only new ones, and costs one sandbox run per checked file (at
  most 3 per edit).
- Cloud-tested only so far (unit and route tests against a fake node, see the changelog); the run on real sandbox
  images is in the PC queue.
- The write guard covers `write_file` in agent runs of the Go gateway. The other gateways and direct tool calls do not
  have it.
- The Python line check sees four problems. A missing bracket, a misspelled keyword or a wrong name pass it; the lint
  gate reports those after the write, where the sandbox is available.
- A file with a `.py` or `.go` name that is not meant to parse (a template with placeholders, a deliberately broken
  example) is refused outside `testdata` and `fixtures` folders. Put it in such a folder, give it another extension,
  or switch the guard off.
- The fix for C, C++, Java and shell files has no parser behind it: it acts only on a whole file sent as one line and
  only when no backslash is left outside a string afterwards. A file of those types with real line breaks and a stray
  backslash-n is written as sent, and the lint gate reports it.
- The fix turns `\t` outside a string into four spaces in Python (a tab elsewhere). A model that meant a different
  indentation width gets a file that parses but looks uneven.
- Measured on Python's own files, not yet on a small model: the eval run that showed the fault is repeated by the
  Autopilot thread on the test PC (section 8).

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `hunk_failed` | The unchanged or removed lines differ from the file. Read the file again and copy them exactly; the message shows the first line that differs. |
| `hunk_failed`, "fit in N places" | Add more unchanged lines around the change, or correct line numbers in the `@@` header. |
| `invalid_patch`, "no file header found" | The text is not a unified diff: it must start with `--- a/path` and `+++ b/path`. |
| `file_exists` | The patch creates a file that exists. Write it against the existing file (`--- a/path`). |
| `edit_breaks_syntax` | The result would no longer parse (Go, JSON) or would have one of the four Python line problems. Fix the patch; nothing was written. |
| `text_breaks_syntax` from `write_file` in an agent run | The write guard refused text that cannot parse (Python, Go). The message names the line. If the file is not meant to parse, see section 6. |
| `write_file` wrote other text than the model sent | The write guard turned backslash-n into line breaks: the result has `text_fixed`, the run has a `tool.cleaned` event with `fix`. The approval showed the text that was written. |
| A file full of `\n` was written as one line | The guard only fixes what it can verify (see the table in "The write guard"); for other file types the text is written as sent. |
| `write_failed` | A file changed between the check and the write. Read the files again and retry. |
| 409 `tool_unavailable` | The copy's node does not offer `read_file`, `write_file` or `delete_path` (read-only node, older node). |
| No `diagnostics` in the answer | The gate did not run: see section 6. Call `diagnostics` directly to see why. |
| Auto-approve leaves a patch pending | The guard held it: protected path, credential pattern, or unreadable patch. A person decides. |

## 8. Test evidence

| What | Run folder | Result |
|---|---|---|
| The fault this guard answers: eval round 2, 7B model, two tasks lost to files that could not parse | [2026-11-11_085500Z_autopilot_be60b4a](../../HistoryTest/runs/2026-11-11_085500Z_autopilot_be60b4a/RUN.md) | 3 of 5 (before this change) |
| Go gateway, whole suite with the write guard (`go vet ./...`, `go test ./... -race -count=1`), cloud | [2026-11-11_142154Z_gateway_51bf421](../../HistoryTest/runs/2026-11-11_142154Z_gateway_51bf421/RUN.md) (merged with main; before the merge: [2026-11-11_141837Z_gateway_15d7b80](../../HistoryTest/runs/2026-11-11_141837Z_gateway_15d7b80/RUN.md); first run one commit earlier: [2026-11-11_141450Z_gateway_55c76ec](../../HistoryTest/runs/2026-11-11_141450Z_gateway_55c76ec/RUN.md)) | pass (4 packages) |
| The write guard's own tests, verbose: fixes and texts left alone per file type, refusals, an agent run against a fake node (no approval and no write for a refused file, the approval shows the fixed text, result fields, events, lint findings, the switch), cloud | [2026-11-11_141659Z_gateway_55c76ec](../../HistoryTest/runs/2026-11-11_141659Z_gateway_55c76ec/RUN.md) | pass (6 tests) |
| Python line check compared with a real Python 3.13: 9,761 files that Python compiles, 0 reported; 800 broken copies (394 backslash, 394 missing block, 12 still valid), 0 missed, 0 false alarms, cloud | [2026-11-11_141700Z_gateway_55c76ec](../../HistoryTest/runs/2026-11-11_141700Z_gateway_55c76ec/RUN.md) | pass |
| Real model on the test PC (qwen2.5-coder:7b, all ten eval tasks, main `8c8bc8b`, Autopilot thread) | [2026-11-11_145500Z_autopilot_8c8bc8b](../../HistoryTest/runs/2026-11-11_145500Z_autopilot_8c8bc8b/RUN.md) | partial: 5 of 10 tasks passed. No failed task ended with a file that could not parse (in round 2 two of five did); the failures are logic errors. The run did not record how often the guard fired; the smoke prints those counts since #320 |
| Real stack on the test PC (qwen2.5:3b, main `c61c989`): `apply_patch`, the lint gate, snapshots | [2026-11-11_140902Z_toolkits_c61c989](../../HistoryTest/runs/2026-11-11_140902Z_toolkits_c61c989/RUN.md) | partial, and **not a result for these tools**: the harness did not turn on the node's workspace tools (`P2P_NODE_MCP_NODE_PATH`), so they answered `409 tools_unsupported`. The same run found that `diagnostics` 0.1.0 is refused by a real runner ([quality-toolkit.md](quality-toolkit.md) section 6), which also means the lint gate returned no `diagnostics` on a real node until `quality` 0.1.1 |

Not yet tested on a real stack: `apply_patch`, the lint gate and the write guard's `diagnostics` after a write. The
PC run is repeated with the harness fixed and `quality` 0.1.1.
