# 2026-11-12_205212Z_gateway-agent-run-os-docs_8b866b4 — Docs checks for the agent run os field

- **Date (UTC) / duration:** 2026-11-12T20:52:12Z / 0.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 8b866b4f0329fe31dc3689caab4c22c0eba3848f / claude/project-thread-zbymsc
- **Area / components under test:** gateway-agent-run-os-docs (other test)
- **Machine:** cloud container

## What was tested and why

The generated DOCUMENTATION.md is up to date, the API docs list every route, and every relative link and anchor resolves in the six pages the change touched.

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

Check out commit `8b866b4f0329` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/docs_checks.sh`: test project as it was given to the test
- `projects/input/links.py`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_205212Z_gateway-agent-run-os-docs_8b866b4`
