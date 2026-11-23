# Round 5 — TandemForge rerun (Windows PC)

- Date: 2026-11-23 (UTC)
- Workspace: `D:\p2p-ai-ci\tf-ws`, detached at `3810b7669aec4d4f643785fbfe0e06fc2661d477`
  ("Find checks: no second pytest check for a folder a check above covers")
- Python: venv `D:\p2p-ai-ci\tf-ws-venv` (Python 3.14.10), run as `tf-ws-venv\Scripts\python.exe`
- Rules kept: no admin, no windows opened (all commands ran in the background shell), no commit or push,
  scratch data only, nothing left running. The git working tree is clean after the runs.
- Every log is LF, UTF-8 without BOM, with the Windows account name replaced by `<user>`
  (0 matches remained when checked).

## Steps

| # | Log | Folder | Command | UTC start | UTC end | Exit | Result |
|---|-----|--------|---------|-----------|---------|------|--------|
| 1 | `01-checkout.log` | `tf-ws` | `git fetch origin claude/project-thread-w0i40c` + `git checkout --detach FETCH_HEAD` | 2026-11-23T13:58:17Z | 2026-11-23T13:58:18Z | 0 | HEAD = 3810b76 |
| 2 | `02-pytest-targeted.log` | `tf-ws\packages\python` | `python -m pytest tests/test_check_detect.py tests/test_mission_scope.py -q -rs` | 2026-11-23T13:58:27Z | 2026-11-23T13:58:29Z | 0 | 15 passed, 0 skipped, 0 failed |
| 3 | `03-pytest-full.log` | `tf-ws\packages\python` | `python -m pytest -q -p no:randomly` | 2026-11-23T13:58:40Z | 2026-11-23T14:05:55Z | 0 | 960 passed, 91 skipped, 0 failed (431.18 s) |

Step 1 was run twice. The first run sent git's stderr to the console instead of the log, so it was
rerun with `2>&1` on each git command. The log holds the second run. Both runs reached 3810b76.

## Compared with round 4

| | Round 4 | Round 5 |
|---|---|---|
| Commit | e646b00 | 3810b76 |
| Full suite | 2 failed, 957 passed, 91 skipped | 0 failed, 960 passed, 91 skipped |
| `test_mission_scope.py::test_detect_checks_from_build_files` | FAILED | passed |
| `test_mission_scope.py::test_scope_route_returns_plan_checks_and_emits_progress` | FAILED | passed |

Failures in round 5: none.

Warnings (11) are FastAPI `on_event` deprecation warnings from `server.py`, the same as in round 4.
