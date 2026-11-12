# 2026-11-12_125618Z_desktop-commander_ef683f8 — Upstream Desktop Commander 0.3.1: npm supply-chain check

- **Date (UTC) / duration:** 2026-11-12T12:56:18Z / 1.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ef683f85425dd8ba69681ce6363ec586bfd4b485 / claude/project-thread-zbymsc
- **Area / components under test:** desktop-commander (scan test)
- **Machine:** cloud container

## What was tested and why

Whether the upstream Desktop Commander MCP server (npm @wonderwhy-er/desktop-commander 0.3.1, MIT) can be bundled in the sandbox image: registry metadata and integrity, how many packages its lockfile pulls, which run install scripts, and npm audit advisories. Decides the Desktop Commander slice (bundle our own tools first).

## How it was run

run_dc_audit.sh on a lockfile made with npm install --package-lock-only --ignore-scripts (nothing installed, no package script run): npm view, a lockfile count, npm audit --package-lock-only --json. npm audit exits 1 when advisories exist; the script records that and exits 0.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 1.6 s.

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
- `projects/input/lock/package-lock.json`: test project as it was given to the test
- `projects/input/lock/package.json`: test project as it was given to the test
- `projects/input/run_dc_audit.sh`: test project as it was given to the test
- `results/dca_out/lockfile_summary.txt`: result file
- `results/dca_out/metadata.json`: result file
- `results/dca_out/npm_audit.json`: result file
- `results/dca_out/npm_audit_summary.txt`: result file
- `results/dca_out/publish_times.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_125618Z_desktop-commander_ef683f8`
