# 2026-11-12_155802Z_compose-test_68c442f — Python checks after the compose-test change, merged with main

- **Date (UTC) / duration:** 2026-11-12T15:58:02Z / 12.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 68c442f47e48d60c89800d0e59f7a2eb6e9a4d06 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-test (unit test)
- **Machine:** cloud container

## What was tested and why

After merging main: scripts/test_shell_regex_bounds.py (setup.sh's new socket-group pattern keeps every repeat bound at 255 or below, for Git Bash), test_compose_hardening_check.py (the compose files with the new GATEWAY_COMPOSE_TESTS lines), test_build_docs_bundle.py, test_check_api_docs.py, test_history_test.py; then the docs bundle is current, every API route is documented, and both Go modules build with the gateway's compose-test tests passing.

## How it was run

python3 scripts/<file> for each of the five files, then build_docs_bundle.py --check, check_api_docs.py, go build ./... in both Go modules and go test -run 'Compose|Toolkit|Registry|AgentToolExamples' ./internal/gateway/, stopping at the first failure.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 60, failed 0, skipped 0 (tests); exit code 0; duration 12.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `68c442f47e48` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_155802Z_compose-test_68c442f`
