# 2026-12-07_081410Z_codexbox-linux_a98ce5c — codex-linux end to end as non-root after lock updates (release helper)

- **Date (UTC) / duration:** 2026-12-07T08:14:10Z / 0.5 s
- **Requested by / task or thread:** ADR-039 M11 thread
- **Commit / branch / PR:** a98ce5c168eefbfdeea98f2642f03b3cf340580b / claude/project-thread-bfm2wz
- **Area / components under test:** codexbox-linux (e2e test)
- **Machine:** cloud container

## What was tested and why

Same as the earlier e2e run, with the updated Cargo.lock: probe 9 checks with opt-in, refusal without, Go sandbox tests with the real helper

## How it was run

Ubuntu 24.04, bubblewrap 0.9.0-1ubuntu0.3 (opt-in used), helper in root-owned /opt/cbx, user nbtest

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 4, failed 0, skipped 0 (tests); exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a98ce5c168ee` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_081410Z_codexbox-linux_a98ce5c`
