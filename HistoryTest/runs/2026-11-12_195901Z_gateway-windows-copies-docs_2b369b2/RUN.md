# 2026-11-12_195901Z_gateway-windows-copies-docs_2b369b2 — Docs: Windows project copies and Desktop Commander in Windows (part 3c)

- **Date (UTC) / duration:** 2026-11-12T19:59:01Z / 0.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2b369b218e0de70b19299d6b5b42c76e2eced064 / claude/project-thread-zbymsc
- **Area / components under test:** gateway-windows-copies-docs (other test)
- **Machine:** cloud container

## What was tested and why

The docs of part 3c: the generated DOCUMENTATION.md is up to date, the API docs list every gateway route, and every relative link and anchor resolves in the pages this change touched (probe-jobs, sandbox-runner, volunteer-windows-vm, api/gateway, docs README, CHANGELOG, SECURITY-LOG, node-workspace-sync, tool-bundles, gateway CHANGELOG).

## How it was run

docs_checks.sh: build_docs_bundle.py --check, check_api_docs.py, links.py over the touched pages.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2b369b218e0d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/docs_checks.sh`: test project as it was given to the test
- `projects/input/links.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_195901Z_gateway-windows-copies-docs_2b369b2`
