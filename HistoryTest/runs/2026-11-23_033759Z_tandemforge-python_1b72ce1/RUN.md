# 2026-11-23_033759Z_tandemforge-python_1b72ce1 — TandemForge Python tests after the serve_master opt-out and the master origin rule

- **Date (UTC) / duration:** 2026-11-23T03:37:59Z / 121.0 s
- **Requested by / task or thread:** Master gateway plan, phase 5 follow-up
- **Commit / branch / PR:** 1b72ce1 / TandemForge claude/project-thread-o1gemy
- **Area / components under test:** tandemforge-python (unit test)
- **Machine:** cloud container

## What was tested and why

Whole backend test suite after syncing the vendored p2pnode with P2P-AI, adding the serve_master node setting and treating origin master as strangers' code in the host runner (new test_master_code_is_a_strangers_code and serve_master setting tests).

## How it was run

Fresh venv with requirements.txt and the package installed editable; HOME set to an empty temp folder. Paths in the log are redacted to <tf>, <home>, <tmp>.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 999, failed 0, skipped 10; duration 121.0 s.

## Failures and analysis

None recorded.

## Verdict: pass

999 passed, 0 failed, 10 skipped; exit code 0.

## How to reproduce

Check out commit `1b72ce1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pytest.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_033759Z_tandemforge-python_1b72ce1`
