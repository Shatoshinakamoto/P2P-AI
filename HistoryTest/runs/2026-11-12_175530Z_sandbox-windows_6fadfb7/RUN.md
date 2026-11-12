# 2026-11-12_175530Z_sandbox-windows_6fadfb7 — Windows runner: protected from termination, clean start, settings and log files; cloud checks

- **Date (UTC) / duration:** 2026-11-12T17:55:30Z / 35.7 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 6fadfb775446723a83317de52849a59946bc4561 (plus uncommitted changes) / PR #441
- **Area / components under test:** sandbox-windows (unit test)
- **Machine:** cloud container

## What was tested and why

After the first PC run (all Windows tests pass; a low-integrity job could end the runner and the helper): the runner takes PROCESS_TERMINATE out of its own DACL and, before serving, ends what an earlier run left (KillAll) and removes leftover workspaces. New --env-file (settings from a P2P_SANDBOX_*-only file, tested on Linux too) and P2P_SANDBOX_LOG_FILE. This run repeats the cloud checks: Windows amd64/arm64 vet, build and test compile (new tests TestJobCannotEndAProtectedRunner, TestCleanStartRemovesLeftoverWorkspaces, TestOpenLogFile), the firewall parser test on Linux, and the Linux suites including the new envfile tests.

## How it was run

bash cloud_checks.sh (GOTOOLCHAIN=go1.27.4).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 35.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `6fadfb775446` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_checks.sh`: test project as it was given to the test
- `projects/input/fw_extract.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_175530Z_sandbox-windows_6fadfb7`
