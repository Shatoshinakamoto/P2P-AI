# 2026-11-12_005831Z_gateway_4b8493f — govulncheck on the Go gateway (lookup_docs)

- **Date (UTC) / duration:** 2026-11-12T00:58:31Z / 2.9 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 4b8493f6f2185e188797511b2af116514eaa5d09 / claude/project-thread-zbymsc
- **Area / components under test:** gateway (scan test)
- **Machine:** cloud container

## What was tested and why

Known vulnerabilities in the Go gateway's code paths and modules after adding lookup_docs; no dependency was added.

## How it was run

govulncheck ./... with Go 1.27.4

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 2.9 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `4b8493f6f218` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_005831Z_gateway_4b8493f`
