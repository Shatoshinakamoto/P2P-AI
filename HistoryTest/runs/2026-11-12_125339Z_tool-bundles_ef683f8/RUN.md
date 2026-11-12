# 2026-11-12_125339Z_tool-bundles_ef683f8 — desktop-commander bundle: Go gateway vet and tests

- **Date (UTC) / duration:** 2026-11-12T12:53:39Z / 108.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ef683f85425dd8ba69681ce6363ec586bfd4b485 / claude/project-thread-zbymsc
- **Area / components under test:** tool-bundles (unit test)
- **Machine:** cloud container

## What was tested and why

The new desktop-commander tool bundle (16 sandbox and workspace tools, Desktop Commander name map): table check, editor and viewer runs, sessions-off policy, Desktop Commander names refused as tools; plus the whole gateway module so nothing else broke.

## How it was run

run_gateway_suite.sh: go vet (linux and windows), the TestToolBundle* tests verbosely, then go test ./... with Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 6, failed 0, skipped 0 (tests); exit code 0; duration 108.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ef683f85425d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/run_gateway_suite.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_125339Z_tool-bundles_ef683f8`
