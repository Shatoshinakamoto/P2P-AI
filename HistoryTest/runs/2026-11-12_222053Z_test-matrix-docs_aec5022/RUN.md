# 2026-11-12_222053Z_test-matrix-docs_aec5022 — test_matrix docs checks

- **Date (UTC) / duration:** 2026-11-12T22:20:53Z / 0.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** aec502290bbee7377919fd141fd135514482d95f / claude/project-thread-zbymsc
- **Area / components under test:** test-matrix-docs (other test)
- **Machine:** cloud container

## What was tested and why

The generated docs bundle is current and every gateway route is documented after the test_matrix docs pages, changelog and security log entries

## How it was run

python3 -I scripts/build_docs_bundle.py --check and python3 -I scripts/check_api_docs.py in the repo root

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `aec502290bbe` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_222053Z_test-matrix-docs_aec5022`
