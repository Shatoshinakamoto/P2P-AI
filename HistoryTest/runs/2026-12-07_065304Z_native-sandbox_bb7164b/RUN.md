# 2026-12-07_065304Z_native-sandbox_bb7164b — Follow-up batch on main after PR 663: gateway flow+gateway, node p2psandbox, desktop core+shell, release scripts, setup 

- **Date (UTC) / duration:** 2026-12-07T06:53:04Z / 176.9 s
- **Requested by / task or thread:** native sandbox follow-ups
- **Commit / branch / PR:** bb7164ba68febc2cd7ec11f489ef0c18f85930b6 / claude/project-thread-tzb64y
- **Area / components under test:** native-sandbox (unit test)
- **Machine:** cloud container

## What was tested and why

linux.backends and installer-shipped native programs re-applied on main 3a8cd7cb (after PRs 661, 662, 663). Cloud evidence for merging (Pheonix 2026-12-07: merge on cloud evidence; full PC run later).

## How it was run

sh /tmp/fu-tests.sh (go test internal/flow internal/gateway, cmd/p2psandbox; cargo test core; cargo check/fmt shell; test_native_bin.py; test_release_app.py; setup_bundle check)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 21, failed 0, skipped 0 (tests); exit code 0; duration 176.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `bb7164ba68fe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_065304Z_native-sandbox_bb7164b`
