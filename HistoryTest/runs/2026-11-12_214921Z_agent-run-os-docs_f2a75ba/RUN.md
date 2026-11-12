# 2026-11-12_214921Z_agent-run-os-docs_f2a75ba — macOS baseline docs: bundle and API docs checks

- **Date (UTC) / duration:** 2026-11-12T21:49:21Z / 0.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** f2a75ba67a7efb9aab4942c498a9b2879f681ba8 / claude/project-thread-zbymsc
- **Area / components under test:** agent-run-os-docs (other test)
- **Machine:** cloud container

## What was tested and why

The docs changed for the macos run value (agent-runs.md, api/gateway.md, volunteer pages, CHANGELOG, SECURITY-LOG). Checks that DOCUMENTATION.md is regenerated and every API route is documented.

## How it was run

python3 -I scripts/build_docs_bundle.py --check and python3 -I scripts/check_api_docs.py.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.6 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_214921Z_agent-run-os-docs_f2a75ba`
