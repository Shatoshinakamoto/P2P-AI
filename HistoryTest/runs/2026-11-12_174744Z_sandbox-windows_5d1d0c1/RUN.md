# 2026-11-12_174744Z_sandbox-windows_5d1d0c1 — Windows sandbox runner: firewall check also refuses outbound allow rules; cloud checks

- **Date (UTC) / duration:** 2026-11-12T17:47:44Z / 36.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 5d1d0c113ec0b683a4ba013e324343738d60a50c (plus uncommitted changes) / PR #441
- **Area / components under test:** sandbox-windows (unit test)
- **Machine:** cloud container

## What was tested and why

After a self-review: Windows Firewall ships enabled outbound allow rules by program (a browser's, for example), and a job could start such a program to get out even with outbound blocked by default. CheckNoNetwork now also refuses any enabled outbound allow rule in the local store or group policy except the DHCP client's (CoreNet-DHCP-Out). This run repeats the cloud checks (Windows amd64/arm64 vet, build and test compile; Linux suites) and runs the new firewall parser test on Linux from a scratch copy of checkFirewall.

## How it was run

bash cloud_checks.sh (GOTOOLCHAIN=go1.27.4) with the new fw_extract.py step.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 36.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5d1d0c113ec0` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_checks.sh`: test project as it was given to the test
- `projects/input/fw_extract.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_174744Z_sandbox-windows_5d1d0c1`
