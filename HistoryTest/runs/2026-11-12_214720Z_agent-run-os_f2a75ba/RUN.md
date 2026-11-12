# 2026-11-12_214720Z_agent-run-os_f2a75ba — macOS runs as a labelled Linux baseline: targeted tests

- **Date (UTC) / duration:** 2026-11-12T21:47:20Z / 11.8 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** f2a75ba67a7efb9aab4942c498a9b2879f681ba8 / claude/project-thread-zbymsc
- **Area / components under test:** agent-run-os (unit test)
- **Machine:** cloud container

## What was tested and why

The agent run os field now accepts macos. These tests check the allow-list (macos accepted on a Linux copy, refused on a Windows copy, macOS and darwin refused), the system note line with and without tools, the run.os_baseline event, the os_baseline object in the run view, that linux runs get none of it, and that every emitted event type is allow-listed.

## How it was run

GOTOOLCHAIN=go1.27.4 go test ./internal/gateway -run on the five os and environment tests, verbose, count 1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 5, failed 0, skipped 0 (tests); exit code 0; duration 11.8 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `f2a75ba67a7e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_214720Z_agent-run-os_f2a75ba`
