# 2026-11-30_120816Z_universal-image_592323a — Universal image rebuilt with the gitleaks version fix

- **Date (UTC) / duration:** 2026-11-30T12:08:16Z / not recorded
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 592323a4 / PR 639
- **Area / components under test:** universal-image (build test)
- **Machine:** user PC (Windows)

## What was tested and why

Rebuild of deploy/Dockerfile.sandbox.universal-lite-debian12 from the PR 639 branch, and the same smoke run as the first build.

## How it was run

build.ps1 (projects/input), hidden: git clone --depth 1 of the branch, docker build, docker run --network none --read-only --cap-drop ALL --security-opt no-new-privileges.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Build exit 0; image sha256:04ab22a58df8c6ce1aa2b6e631c2f583d1d368a566bddb1e83f1e34f1576beae, 4.42 GB. gitleaks version now prints v8.30.1; every other tool, the git settings and the probe output are as in the first build.

passed 1, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

Confirms the fix found by the first PC build.

## How to reproduce

Check out commit `592323a4` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/build.log`: log of the run
- `logs/smoke.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/build.ps1`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-30_120816Z_universal-image_592323a`
