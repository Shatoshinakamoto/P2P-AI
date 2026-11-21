# 2026-11-21_162357Z_tandemforge_4aa08fd — TandemForge Python suite before the roadmap audit

- **Date (UTC) / duration:** 2026-11-21T16:23:57Z / not recorded
- **Requested by / task or thread:** thread: Finish TandemForge and IDE roadmaps
- **Commit / branch / PR:** 4aa08fd / TandemForge claude/project-thread-8u4b8a
- **Area / components under test:** tandemforge (unit test)
- **Machine:** cloud container

## What was tested and why

Full TandemForge Python test suite on main code (6779575; the branch only changes docs), to back the roadmap audit, which cites these tests (test_storage, test_autonomy, test_patch, test_model_router, test_p2pai_routing, test_api_lockdown) as evidence.

## How it was run

python3.13 venv; pip install -r packages/python/requirements.txt -e packages/python pytest; cd packages/python; python -m pytest -q -x --ignore=tests/test_live_mission.py -p no:cacheprovider (live mission test needs a real model)

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

917 passed, 5 skipped (platform-specific host-runner tests), 126 s

passed 917, failed 0, skipped 5.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Same commands on TandemForge 4aa08fd

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tf-pytest.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_162357Z_tandemforge_4aa08fd`
