# 2026-11-12_183507Z_windows-vm-scripts_b9a622e — Windows VM runner scripts: committed state of part 2b

- **Date (UTC) / duration:** 2026-11-12T18:35:07Z / 7.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** b9a622e3c5d169429285c4b4bfb1997a0d6bf3e3 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** windows-vm-scripts (unit test)
- **Machine:** cloud container

## What was tested and why

The checks of run 2026-11-12_182120Z_windows-vm-scripts_310b9f0 on the committed scripts (comment-only edits since): both parse and are ASCII; config.ps1 -NoSystem cases; the runner's env-file parser accepts the runner.env.

## How it was run

bash ps_checks.sh (PowerShell 7.4 container pinned by digest, no network; then envfile.go with Go 1.27.4).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 7.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `b9a622e3c5d1` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/envcheck/main_test_driver.go`: test project as it was given to the test
- `projects/input/ps_checks.ps1`: test project as it was given to the test
- `projects/input/ps_checks.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_183507Z_windows-vm-scripts_b9a622e`
