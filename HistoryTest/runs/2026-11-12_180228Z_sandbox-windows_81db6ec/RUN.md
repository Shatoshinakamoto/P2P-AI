# 2026-11-12_180228Z_sandbox-windows_81db6ec — Windows runner tests after PC run rd33: skip the protection test when elevated, close the log file

- **Date (UTC) / duration:** 2026-11-12T18:02:28Z / 34.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 81db6ec2dc1137ddb263f77af0b1ea9e91adebee (plus uncommitted changes) / PR #441
- **Area / components under test:** sandbox-windows (unit test)
- **Machine:** cloud container

## What was tested and why

PC run rd33 (733ca156): every Windows test passes except two test defects. TestJobCannotEndAProtectedRunner fails in an elevated session, because the elevated token's Administrators group matches the DACL's Administrators entry; the runner refuses to run elevated, so the test now skips when elevated (it passed with a non-admin token). TestOpenLogFile left the log file open, so Windows could not remove the temp folder; it now closes it. This run repeats the cloud checks: Windows amd64/arm64 vet, build and test compile, the firewall parser test on Linux, the Linux suites.

## How it was run

bash cloud_checks.sh (GOTOOLCHAIN=go1.27.4).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 34.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `81db6ec2dc11` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_checks.sh`: test project as it was given to the test
- `projects/input/fw_extract.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_180228Z_sandbox-windows_81db6ec`
