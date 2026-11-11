# deploy/toolcall-tasks.json

The fixed task set of [`scripts/toolcall_scorecard.py`](../commands/toolcall-scorecard.md). Read only by that script and
by the Go test `TestScorecardToolsMatchGateway`. Added 2026-11-11, requested by the maintainer (Pheonix).

## Format

| Key | Type | Meaning |
|---|---|---|
| `version` | integer | Version of the task set. Raise it when tasks change, so scores stay comparable. |
| `about` | string | A note for readers. |
| `system` | string | The system message sent with every task. |
| `tools` | list | The tools offered to the model: `name`, `description`, `parameters` (JSON Schema) and, where the gateway has one, `example` (the example call shown to small models, used by `--assist`). Exact copies of the Go gateway's tool table and `agent_examples.go`. |
| `tasks` | list | 1 to 200 tasks, see below. |

A task:

| Key | Required | Meaning |
|---|---|---|
| `id` | yes | Unique id, `<kind>-<number>`. |
| `kind` | yes | `select`, `args`, `chain` or `decline`. |
| `prompt` | yes | The user message. |
| `expect.tool` | yes | The expected tool, or `null` for `decline`. |
| `expect.also` | no | Other tools that are an equally good answer (the arguments must still fit the schema). |
| `expect.args` | no | Checks per argument: `{"eq": value}` (paths are compared after dropping `./` and a trailing `/`) or `{"contains": text}` (case-insensitive). |
| `result` | `chain` | The canned result given to the model after its first call. |
| `then.tool` | `chain` | The expected second tool. |
| `allow` | no | Tools a `decline` task also accepts (used for `suggest_tools`). |

Example:

```json
{"id": "args-01", "kind": "args", "prompt": "Read the file src/app.py.",
 "expect": {"tool": "read_file", "args": {"path": {"eq": "src/app.py"}}}}
```

## Entries (version 2; all added 2026-11-11 with the script)

Version 2 (2026-11-11): `select-06` also accepts `git_diff`, after the first real runs (two of three models chose it for "which files have I changed but not committed"); the tools carry `example`. Scores of version 1 and 2 differ by at most that one task.

| Tasks | Why they are there |
|---|---|
| `select-01` to `select-10` | One plain request per common tool (`list_files`, `read_file`, `search_text`, `find_files`, `run_tests`, `git_status`, `git_diff`, `os_info`, `task_list`, `task_add`): can the model pick the right one out of 14. |
| `args-01` to `args-08` | The value named in the request must arrive in the right argument (a path, a query, an enum value, two texts for `replace_in_file`). |
| `chain-01` to `chain-04` | A two-step job: use the first result to make the second call. |
| `decline-01` to `decline-08` | Requests no tool can serve (arithmetic, small talk, email, weather). "Repair, Not Improvement" (arXiv 2608.13959) reports that constrained output can hurt exactly this decision, so it is scored on its own. |

Tools offered (14): `list_files`, `read_file`, `search_text`, `find_files`, `write_file`, `replace_in_file`, `run_tests`,
`git_status`, `git_diff`, `context_search`, `task_add`, `task_list`, `os_info`, `suggest_tools`.

## Changing it

- **Tools:** never edit `tools` by hand. After a change to the gateway's tool table run, in `P2P-AI-Gateways/Go`,
  `UPDATE_SCORECARD_TOOLS=1 go test ./internal/gateway -run TestScorecardToolsMatchGateway`; it rewrites the copies.
  Without the variable the same test fails when they differ.
- **Tasks:** add or change tasks, raise `version`, update the counts in `scripts/test_toolcall_scorecard.py` and the
  table above, and note the change in the changelog. A maintainer approves, because scores before and after a change
  are not comparable.

## Risks

- A task whose prompt names a real secret, host or person would be sent to whatever Ollama the operator points at: keep
  prompts generic. The canned results are made-up file names and output.
- A wrong expectation makes every model look worse; the fake-model test proves each task is passable.
