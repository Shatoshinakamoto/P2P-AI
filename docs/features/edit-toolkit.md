# The `edit` toolkit: small edits, patches over several files, and the lint gate

Status: **available** (toolkit `edit` 0.3.0, Go gateway, gateway kind). `replace_in_file` since 2026-11-10 (built for
Autopilot), `apply_patch` and the lint gate since 2026-11-11 (requested by Pheonix: more tool capability for small
models; asked for by the Autopilot thread; items 2 and 3 of section 6 in
[tool-capability-plan.md](tool-capability-plan.md)). Code: `edit_tools.go`, `patch_tools.go`, `edit_lint.go` in
`P2P-AI-Gateways/Go/internal/gateway/`.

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
the syntax of a Go or JSON file that parsed before (`edit_breaks_syntax`, checked in the gateway, nothing is run), and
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
- Go and JSON files get the same syntax check as `replace_in_file`.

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

Setting: `GATEWAY_EDIT_LINT` (default `true`) switches the lint gate
([configuration/gateway-compose.md](../configuration/gateway-compose.md)).

## 5. Dependencies

None new. Go standard library only (`go/parser`, `encoding/json`, `regexp`). The lint gate uses the checkers the
sandbox images already carry (see [quality-toolkit.md](quality-toolkit.md)). No third-party package was added, so
there is nothing to check for CVEs in this change.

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

## 7. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `hunk_failed` | The unchanged or removed lines differ from the file. Read the file again and copy them exactly; the message shows the first line that differs. |
| `hunk_failed`, "fit in N places" | Add more unchanged lines around the change, or correct line numbers in the `@@` header. |
| `invalid_patch`, "no file header found" | The text is not a unified diff: it must start with `--- a/path` and `+++ b/path`. |
| `file_exists` | The patch creates a file that exists. Write it against the existing file (`--- a/path`). |
| `edit_breaks_syntax` | The result would no longer parse (Go, JSON). Fix the patch; nothing was written. |
| `write_failed` | A file changed between the check and the write. Read the files again and retry. |
| 409 `tool_unavailable` | The copy's node does not offer `read_file`, `write_file` or `delete_path` (read-only node, older node). |
| No `diagnostics` in the answer | The gate did not run: see section 6. Call `diagnostics` directly to see why. |
| Auto-approve leaves a patch pending | The guard held it: protected path, credential pattern, or unreadable patch. A person decides. |
