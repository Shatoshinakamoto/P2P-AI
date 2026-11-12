# 2026-11-12_095633Z_sandbox-sessions_ba2cf02 — sandbox-session-e2e.sh after the openssl path fix (Linux)

- **Date (UTC) / duration:** 2026-11-12T09:56:33Z / 15.3 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ba2cf023656651dff3f905671b0ad42788de8653 / claude/project-thread-zbymsc
- **Area / components under test:** sandbox-sessions (e2e test)
- **Machine:** cloud container

## What was tested and why

The session end-to-end test still passes on Linux after openssl paths go through hostpath, DER forms are written to files and key lengths are checked. The Git Bash case (PC round rd9 item K) needs a PC re-run.

## How it was run

bash scripts/sandbox-session-e2e.sh --no-build against the existing p2p-ai/sandbox:dev image, Go 1.27.4.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 15.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ba2cf0236566` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_095633Z_sandbox-sessions_ba2cf02`
