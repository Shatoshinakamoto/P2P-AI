# Round 4, Part A: TandemForge PR #174 (branch claude/project-thread-w0i40c), head e646b00

* Workspace `D:\p2p-ai-ci\tf-ws`, venv `tf-ws-venv` (Python 3.14.10). `git fetch origin claude/project-thread-w0i40c`,
  `git checkout --detach FETCH_HEAD`: HEAD `e646b000387d27f109fd1ae164975ca6777206b4` ("Windows check sandbox: make
  Python 3.13+ owner-only folders usable"), clean tree. `01-checkout.log`.
* Times (UTC) are at the top and bottom of every log.

| # | Log | Command (folder) | Exit | Result |
|---|---|---|---|---|
| A2 | 02-pytest-targeted.log | `python -m pytest tests/test_check_detect.py tests/test_check_sandbox.py tests/test_hostrun_windows.py -q -rs` (packages\python) | 0 | **77 passed, 6 skipped**, 0 failed (3 min 01 s). Skips: 5 Linux/macOS-only, 1 npm under Program Files (needs one admin icacls) |
| A2 | 02b-pytest-new-tests-verbose.log | same files, `-v -k "owner_only_folders or py_shim_compiles"` | 0 | `test_windows_python_owner_only_folders_work_in_the_sandbox` **PASSED**, `test_py_shim_compiles_and_chains_to_the_next_sitecustomize` **PASSED** |
| A3 | sandbox\03-acl-probe.log, sandbox\acl-probe.json | round-3 `acl-probe.py` (copy in sandbox\), scratch root `D:\p2p-ai-ci\acl-r4` | 0 | **i, ii, iii, iv all exit 0** (see below) |
| A3 | sandbox\03b-cleanup-findsid.log | `icacls <folder>\* /findsid <SID> /T /C /Q` on venv, tf-ws, scratch, Python314, user Temp | — | "No files with a matching SID was found" everywhere |
| A4 | 04-pytest-full.log | `python -m pytest -q -p no:randomly` (packages\python; flag accepted) | **1** | **957 passed, 2 failed, 91 skipped** (7 min 29 s) |
| A4 | 04b-pytest-mission-scope-alone.log | `pytest tests/test_mission_scope.py` alone | 1 | same 2 fail: deterministic, not order-dependent |
| A4 | 04c-…-at-140f4be.log | same file at 140f4be (temp worktree, its own src on PYTHONPATH) | 0 | 7 passed |
| A4 | 04d-…-at-948951d.log | same file at 948951d | 1 | same 2 fail: **introduced by 948951d** (round 3's "Find pytest checks in plain folders"), not by e646b00 |

## A3: acl-probe on e646b00 (self-test ok, Python 3.14.10)

| Case | Code | Round 3 (948951d) | Round 4 (e646b00) | ACL of created folder |
|---|---|---|---|---|
| i | `os.mkdir('a')` | writes | **writes** | inherited, container SID `(I)(OI)(CI)(M)` |
| ii | `os.mkdir('b', 0o700)` | PermissionError 13 | **writes** ("ok b") | now inherited, container SID `(I)(OI)(CI)(M)` |
| iii | `tempfile.mkdtemp(dir='.')` | PermissionError 13 | **writes** | now inherited, container SID `(I)(OI)(CI)(M)` |
| iv | pytest, one `tmp_path` test | ERROR at setup + 2 PytestCacheWarning | **1 passed in 0.02s, no PytestCacheWarning** (stderr only has the unrelated pytest-asyncio deprecation warning); `.pytest_cache` written in the project | inherited |

* The shim folder `tf-pyshim` is in each check's private temp folder, as designed.
* tmp_path still lives in the container's own `AC\Temp\pytest-of-unknown` (round-3 extra findings 1 and 2 are
  unchanged; it now works there because the shim drops 0o700).
* After `finish()` no project root has the container SID (`icacls_project_after_finish`).

### Cleanup (verified)
* Probe SID `S-1-15-2-3433132445-…-3104592992`, profile `TandemForge.HostRun.a9183f313b3a3a706817683a`.
* `icacls /findsid`: no matches in the venv, tf-ws, scratch, Python314 install, user Temp.
* `DeleteAppContainerProfile` returned 0 but the profile folder stayed (AC\INet*, AC\Temp\pytest-of-unknown\…);
  removed with Remove-Item; gone. Scratch `D:\p2p-ai-ci\acl-r4` deleted.
* Note: 16 more `TandemForge.HostRun.*` profiles were created by the A2/A4 pytest runs (59 in total now); nothing
  deletes them (round-3 finding 4 still open). Left as they are.

## A4 failures (full names)

1. `tests/test_mission_scope.py::test_detect_checks_from_build_files`:
   `detect_checks` returns `{"python-tests": "pytest", "npm-tests": "npm", "tests-python-tests": "pytest"}`; the test
   expects only the first two. The fixture repo has `pyproject.toml` with `[tool.pytest.ini_options]` **and** a
   `tests/` folder with `test_cli.py`, so the new plain-folder detection adds a second pytest check for `tests/`
   that duplicates the root one.
2. `tests/test_mission_scope.py::test_scope_route_returns_plan_checks_and_emits_progress`: same cause through the
   `/api/autopilot/scope` route: `suggested_checks` ids are `['python-tests', 'npm-tests', 'tests-python-tests']`.

Either the detector should skip a plain test folder that the root pytest config already covers, or the tests need
the new expectation; the first seems right (it would otherwise run the same tests twice). The temp worktree was
removed and `git worktree prune` run; tf-ws is clean at e646b00.