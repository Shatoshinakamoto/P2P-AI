# Autopilot eval suite (`deploy/autopilot_evals.py`)

**What it is.** A fixed set of small Python projects with failing unit tests, used to score Autopilot the way SWE-bench scores coding agents. Every engine change and every model is measured on the same tasks, instead of on one run. TEST ONLY: the projects are uploaded to a throw-away project on a test gateway.

**Who reads it.** `deploy/smoke_autopilot.py` (copied into the `p2p-ai/node:dev` image by `deploy/Dockerfile.node`) loads one task, chosen by `SMOKE_FIXTURE` (default `calc`). After the mission it writes `eval-result.json`: task, model, passed (the mission ended `checks_passed` and an independent re-run passes), state, reason, cycles, tokens, tool calls, escalations, auto-approved calls and seconds. The record holds no secrets and no file content. The PC batch script `run-autopilot-evals.cmd` runs every task in turn with `SMOKE_SKIP_IMPROVE=1`.

## Format

`EVALS` is a dict from task name to `{"goal": str, "change": [paths], "files": {path: bytes}}`. `goal` is the owner's goal text, `change` lists the files a correct fix edits (saved as `final-<path>` after the run), and `files` is the whole project.

## Tasks

| Task | What it tests | Fix | Added | Requested by |
| --- | --- | --- | --- | --- |
| `calc` | One wrong operator in one function (the original e2e task) | `a - b` to `a + b` in `calc.py` | 2026-11-10 (moved here 2026-11-11) | Pheonix, real Autopilot test runs |
| `off_by_one` | Slicing off-by-one with an edge case (n = 0) | `items[len(items) - n:]` in `seq.py` | 2026-11-11 | Pheonix, enterprise-grade Autopilot (eval suite) |
| `two_files` | Localization: the test is on `app.py`, the bug is in `util.py` | `min(x, high)` in `util.py` | 2026-11-11 | same |
| `slugify` | A missing feature built from its tests | Implement `slugify` in `text.py` | 2026-11-11 | same |
| `two_bugs` | Two bugs in one file, so progress is partial first (fewer-failures scoring) | Fix `mean` and `median` in `stats.py` | 2026-11-11 | same |

Each task was checked before it was added: its tests fail as shipped and pass with the reference fix in the table.

## Adding or changing a task

1. Add an entry with a short snake_case name. Keep it small (a few files, standard library only, `unittest`), since a 3B model on CPU must be able to finish it.
2. Check that the tests fail as shipped and pass with a reference fix, and add a row to the table above with the date and who asked for it.
3. Changing an existing task breaks comparison with earlier scores, so add a new task instead and say so in the CHANGELOG.

Changes are approved by the project owner in the pull request.

## Risks

- A task that is too easy or too hard says nothing. Keep a spread, and watch for one that every model passes or fails.
- The tasks are public, so a model may have seen similar code. The suite compares engine versions and local models; it is not a capability claim.
- The fixtures are never executed by the harness itself. The tests run in the sandbox, so a mistake in a fixture cannot reach the host.
