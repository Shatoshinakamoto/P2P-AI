# 2026-11-12_022908Z_shell-session_a43135a — shell-session tools on a real gateway, Go node and sandbox runner

- **Date (UTC) / duration:** 2026-11-12T02:29:08Z / 20.1 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** a43135abae228366c3f73ced965529ef5ce20661 / claude/project-thread-zbymsc
- **Area / components under test:** shell-session (e2e test)
- **Machine:** cloud container

## What was tested and why

The six shell-session tools called as a client does on a native Go gateway and Go node with the real runner container (no network, read-only, non-root, PID 1): listing, hostile arguments refused, web server and client over loopback, no internet, REPL via process_write, runner held then freed, stop/list/close.

## How it was run

python3 scripts/shell_session_stack_e2e.py (builds deploy/Dockerfile.sandbox, gateway and node from this checkout; Go 1.27.4, Docker, Node.js 22, cloud Linux)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 20.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `a43135abae22` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_022908Z_shell-session_a43135a`
