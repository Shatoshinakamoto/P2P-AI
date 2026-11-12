# 2026-11-12_140906Z_volunteer-setup_3733dcb — setup.sh token check without a regex bound over 255

- **Date (UTC) / duration:** 2026-11-12T14:09:06Z / 0.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 3733dcb4870f519593015e5aadfa07eedb2ae285 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-setup (unit test)
- **Machine:** cloud container

## What was tested and why

The Git Bash fix for the enrollment token pattern (PC run rd20): token_ok length and character tests, a scan that keeps every shell regex repeat bound at 255 or below, and musl's regex engine on the old and new patterns

## How it was run

python3 -I scripts/test_shell_regex_bounds.py -v; then busybox grep -E in the Alpine node image with no network

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 3, failed 0, skipped 0 (tests); exit code 0; duration 0.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `3733dcb4870f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_140906Z_volunteer-setup_3733dcb`
