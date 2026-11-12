# 2026-11-12_174130Z_docs-sandbox-windows_68355e0 — Windows sandbox runner docs, final: bundle, API docs, links and anchors

- **Date (UTC) / duration:** 2026-11-12T17:41:30Z / 0.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 68355e0f7f1bb12a4e9f4eacb1735d710bf02412 (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** docs-sandbox-windows (unit test)
- **Machine:** cloud container

## What was tested and why

Repeat of 2026-11-12_173957Z_docs-sandbox-windows_68355e0 after the evidence links in the docs were pointed at the final cloud run (174029Z) and the docs run itself.

## How it was run

bash docs_checks.sh, as before.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `68355e0f7f1b` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/docs_checks.sh`: test project as it was given to the test
- `projects/input/links.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_174130Z_docs-sandbox-windows_68355e0`
