# Autopilot eval suite (`deploy/autopilot_evals.py`)

**What it is.** A fixed set of small Python projects with failing unit tests, used to score Autopilot the way SWE-bench scores coding agents. Every engine change and every model is measured on the same tasks, instead of on one run. TEST ONLY: the projects are uploaded to a throw-away project on a test gateway.

**Who reads it.** `deploy/smoke_autopilot.py` (copied into the `p2p-ai/node:dev` image by `deploy/Dockerfile.node`) loads one task, chosen by `SMOKE_FIXTURE` (default `calc`). After the mission it writes `eval-result.json`: task, model, passed (the mission ended `checks_passed` and an independent re-run passes), state, reason, cycles, tokens, tool calls, escalations, auto-approved calls and seconds. The record holds no secrets and no file content. The PC batch script `run-autopilot-evals.cmd` runs every task in turn with `SMOKE_SKIP_IMPROVE=1`.

## Format

`EVALS` is a dict from task name to `{"goal": str, "change": [paths], "files": {path: bytes}, "solution": {path: bytes}}` (`solution` is optional). `goal` is the owner's goal text, `change` lists the files a correct fix edits (saved as `final-<path>` after the run), and `files` is the whole project. `solution` is a reference fix for the files in `change`; it is only read by `scripts/check_autopilot_evals.py` ([command page](../commands/check-autopilot-evals.md)) and is never uploaded to a gateway or shown to a model.

## Tasks

| Task | What it tests | Fix | Added | Requested by |
| --- | --- | --- | --- | --- |
| `calc` | One wrong operator in one function (the original e2e task) | `a - b` to `a + b` in `calc.py` | 2026-11-10 (moved here 2026-11-11) | Pheonix, real Autopilot test runs |
| `off_by_one` | Slicing off-by-one with an edge case (n = 0) | `items[len(items) - n:]` in `seq.py` | 2026-11-11 | Pheonix, enterprise-grade Autopilot (eval suite) |
| `two_files` | Localization: the test is on `app.py`, the bug is in `util.py` | `min(x, high)` in `util.py` | 2026-11-11 | same |
| `slugify` | A missing feature built from its tests | Implement `slugify` in `text.py` | 2026-11-11 | same |
| `two_bugs` | Two bugs in one file, so progress is partial first (fewer-failures scoring) | Fix `mean` and `median` in `stats.py` | 2026-11-11 | same |
| `inventory` | Three files, two bugs in two different files, one test file over both | Delete an item at 0 in `store.py`; sort in `report.py` | 2026-11-11 | Pheonix, enterprise-grade Autopilot; added because the 7B baseline solved the first five in 1 to 4 cycles |
| `lru_cache` | A class with state built from a stub; order of use matters | Implement `LRU` in `cache.py` | 2026-11-11 | same |
| `csv_line` | A small parser where the one-line fix does not work (needs a quoted/unquoted state) | Rewrite `split_line` in `parse.py` | 2026-11-11 | same |
| `intervals` | Three bugs in one short function (unsorted input, touching ranges, a range inside another) | Sort, `<=` and `max` in `ranges.py` | 2026-11-11 | same |
| `config_merge` | A regression trap: the quick fix for one test leaves the nested tests failing | Deep merge without changing the inputs in `config.py` | 2026-11-11 | same |

Each task was checked before it was added: its tests fail as shipped and pass with the reference fix in the table.

## Adding or changing a task

1. Add an entry with a short snake_case name. Keep it small (a few files, standard library only, `unittest`), since a 3B model on CPU must be able to finish it.
2. Add a `solution` and run `python3 scripts/check_autopilot_evals.py`: it checks that the tests fail as shipped and pass with the reference fix, and add a row to the table above with the date and who asked for it.
3. Changing an existing task breaks comparison with earlier scores, so add a new task instead and say so in the CHANGELOG.

Changes are approved by the project owner in the pull request.

## Risks

- A task that is too easy or too hard says nothing. Keep a spread, and watch for one that every model passes or fails.
- The tasks are public, so a model may have seen similar code. The suite compares engine versions and local models; it is not a capability claim.
- The fixtures are never executed by the harness itself. The tests run in the sandbox, so a mistake in a fixture cannot reach the host.

## Eval tiers (added 2026-11-15)

`TIERS` names which tasks a batch runs: `quick` (calc, two_files, inventory; about 45 minutes on CPU with `SMOKE_MAX_CYCLES=3` and `SMOKE_AP_TIMEOUT_S=1200`) and `standard` (all ten). Requested by the project owner to shorten PC runs while keeping the same model. Changing a tier changes what later rounds compare against, so note it in the HistoryTest record. `scripts/check_autopilot_evals.py` refuses a tier with unknown or repeated tasks. See [commands/smoke-autopilot.md](../commands/smoke-autopilot.md), "Eval tiers".
