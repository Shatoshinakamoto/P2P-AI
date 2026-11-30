# 2026-11-30_082140Z_local-ci-test-all_69adafd — PC local-ci test-all on PR 637 head 69adafdd

- **Date (UTC) / duration:** 2026-11-30T08:21:40Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 69adafdd / PR 637
- **Area / components under test:** local-ci-test-all (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

The PC's local-ci test-all check (scripts/test-all.ps1) on the PR head.

## How it was run

local_ci.py on the owner's PC (scheduled task, every 15 minutes); log copied from its runs folder.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Gateway Go module failed: TestDocsProgramsWithRealTools (go doc of ./store.Open timed out after its 20 s limit; the test took 57.65 s) and TestDiagnosticsScriptWithRealTools (go vet reported no findings after 34.91 s, where the test expects one; most likely it ran out of time too). Every other package passed.

passed 0, failed 2, skipped not counted.

## Failures and analysis

Two tests that run the real go tool on a fresh module. Neither the tests nor the code they cover changed in this PR. The PC was heavily loaded: the previous checkout's git clean timed out after 900 s. A rerun of only these two tests on the same worktree passed in 3.9 s and 2.5 s (the next run in this area).

## Verdict: fail

Record of truth for PR 637 (tests run only on the PC).

## How to reproduce

Check out commit `69adafdd` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/test-all.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_082140Z_local-ci-test-all_69adafd`
