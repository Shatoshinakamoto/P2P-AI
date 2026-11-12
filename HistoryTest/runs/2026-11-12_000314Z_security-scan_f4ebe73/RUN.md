# 2026-11-12_000314Z_security-scan_f4ebe73 — Compose hardening check of the main stack with the web, webtest, sandbox and test profiles

- **Date (UTC) / duration:** 2026-11-12T00:03:14Z / 0.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** f4ebe736da875df98a68c05a876f972831bad84d / claude/project-thread-zbymsc
- **Area / components under test:** security-scan (scan test)
- **Machine:** cloud container

## What was tested and why

Every service of deploy/compose.yml, including the new egress, web and web-e2e: capabilities dropped, no-new-privileges, default seccomp, not privileged, no host namespaces, no docker.sock, read-only root, memory and process limits, loopback-only published ports.

## How it was run

python3 -I scripts/compose-hardening-check.py -f deploy/compose.yml --profile web --profile webtest --profile sandbox --profile test --placeholders (static mode, docker compose config).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f4ebe736da87` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_000314Z_security-scan_f4ebe73`
