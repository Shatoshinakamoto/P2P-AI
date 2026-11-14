# 2026-11-14_185915Z_scripts_20c981a — Compose mock Ollama parity test after the fix (9/9)

- **Date (UTC) / duration:** 2026-11-14T18:59:15Z / 4.3 s
- **Requested by / task or thread:** Close enterprise-release gaps with PC Docker tests
- **Commit / branch / PR:** 20c981a42d581768c0e906c8c2d0e0c81da8bb4b (plus uncommitted changes) / local/chaos-runs
- **Area / components under test:** scripts (unit test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/test_mock_ollama.py after deploy/mock_ollama.py gained the attributes the shared handler reads since 9f407067 and 599a867b (active, active_lock, closing, embed_reply, embed_status, show_reply, show_status). On main 20c981a4 the same test fails (9 errors, 2 failures).

## How it was run

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 9, failed 0, skipped 0 (tests); exit code 0; duration 4.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `20c981a42d58` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_185915Z_scripts_20c981a`
