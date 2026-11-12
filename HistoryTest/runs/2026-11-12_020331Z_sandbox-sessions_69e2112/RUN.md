# 2026-11-12_020331Z_sandbox-sessions_69e2112 — Process sessions in a real, locked-down runner container

- **Date (UTC) / duration:** 2026-11-12T02:03:31Z / 29.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 69e2112188f833f8baa7094bd886f8b857f8ac41 / claude/project-thread-zbymsc
- **Area / components under test:** sandbox-sessions (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/sandbox-session-e2e.sh: builds deploy/Dockerfile.sandbox from this commit, starts p2psandbox 0.4.0 as PID 1 with --network none, read-only root, no capabilities, non-root, tmpfs workspace; a second locked-down container drives it over the socket with throw-away signed envelopes: info, HTTP server and client over loopback in one session, no network, python3 -i through stdin, nothing left after close (incl. a setsid process) and workspace gone, idle close frees the runner.

## How it was run

scripts/sandbox-session-e2e.sh (Docker Engine in the cloud container, Go 1.27.4, openssl)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 1, failed 0, skipped 0 (tests); exit code 0; duration 29.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `69e2112188f8` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_020331Z_sandbox-sessions_69e2112`
