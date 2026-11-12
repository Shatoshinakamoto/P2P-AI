# 2026-11-12_183033Z_sandbox-windows_310b9f0 — Windows runner after merging main (go line 1.27.0)

- **Date (UTC) / duration:** 2026-11-12T18:30:33Z / 43.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 310b9f0c42ece0ec0a1f837506f8de7992bad7db (plus uncommitted changes) / PR #441
- **Area / components under test:** sandbox-windows (unit test)
- **Machine:** cloud container

## What was tested and why

PR #441 merged with main at 0be84aa4, which raised the Go node module's go line from 1.22 to 1.27.0 (Go 1.27 GODEBUG defaults, among them winsymlink and winreadlinkvolume on Windows). Windows code vetted for amd64 and arm64, p2psandbox.exe built, Windows test binaries compiled for sandbox, p2psandbox, composebroker and webrunner; Linux vet and tests of sandbox, p2psandbox, node, composebroker and webrunner; the go line and no DefaultGODEBUG overrides in the built program.

## How it was run

bash cloud_checks.sh with GOTOOLCHAIN=go1.27.4 in P2P-AI-Nodes/Go. The Windows tests themselves ran on the PC before the merge (runs 2026-11-12_182635Z_sandbox-windows_310b9f0 and -2); runner.go already treats ModeIrregular (a junction under winsymlink=1) like a symlink.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 43.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `310b9f0c42ec` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/cloud_checks.sh`: test project as it was given to the test
- `projects/input/fw_extract.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_183033Z_sandbox-windows_310b9f0`
