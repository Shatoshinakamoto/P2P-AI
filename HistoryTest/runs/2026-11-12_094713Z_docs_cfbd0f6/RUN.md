# 2026-11-12_094713Z_docs_cfbd0f6 — API docs coverage check: every route in docs/api

- **Date (UTC) / duration:** 2026-11-12T09:47:13Z / 0.2 s
- **Requested by / task or thread:** Clean up project docs and layout
- **Commit / branch / PR:** cfbd0f693e034ae7066f55fc187cddc1cf0df014 / claude/project-thread-rlz1bm
- **Area / components under test:** docs (scan test)
- **Machine:** cloud container

## What was tested and why

Runs scripts/check_api_docs.py --list on the whole repository: every route the Go, Python, TypeScript and Rust gateways, NodeBridge, web app, decentralized gateway and directory, nodes, runners, egress proxy and deploy helpers serve must be named on its docs/api page.

## How it was run

python3 -I scripts/check_api_docs.py --list on the cloud container, at the commit that added docs/api.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

git checkout <commit>; python3 -I scripts/check_api_docs.py --list

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_094713Z_docs_cfbd0f6`
