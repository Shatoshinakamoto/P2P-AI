# 2026-11-14_124828Z_desktop-commander-docs_cab6afc — Desktop Commander docs checks

- **Date (UTC) / duration:** 2026-11-14T12:48:28Z / 0.6 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** cab6afc77e99b58f6cc3040db6c3657e25202fe5 / claude/project-thread-zbymsc
- **Area / components under test:** desktop-commander-docs (other test)
- **Machine:** cloud container

## What was tested and why

The generated docs bundle is current and every gateway route is documented after the Desktop Commander upstream pages, changelog and security log entries

## How it was run

python3 -I scripts/build_docs_bundle.py --check and python3 -I scripts/check_api_docs.py in the repo root

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `cab6afc77e99` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-14_124828Z_desktop-commander-docs_cab6afc`
