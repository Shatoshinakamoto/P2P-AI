# 2026-11-12_202602Z_gateway-windows-os-tools-docs_5da7e50 — Docs checks for part 3d after the PC results, on the tree merged with main

- **Date (UTC) / duration:** 2026-11-12T20:26:02Z / 0.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 5da7e5033510a54f9864f9c99af31fc75bd3c2c8 / PR #455
- **Area / components under test:** gateway-windows-os-tools-docs (other test)
- **Machine:** cloud container

## What was tested and why

The generated DOCUMENTATION.md is up to date, the API docs list every route, and every relative link and anchor resolves in the fourteen pages PR #455 touched, after adding the PC runs rd39 and rd40 and merging main.

## How it was run

bash docs_checks.sh: build_docs_bundle.py --check, check_api_docs.py, links.py.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `5da7e5033510` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/docs_checks.sh`: test project as it was given to the test
- `projects/input/links.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_202602Z_gateway-windows-os-tools-docs_5da7e50`
