# 2026-12-01_010418Z_p3b-pc-stack_b568d43 — Built-in gateway sandbox on the PC, pass 2 (harness bug)

- **Date (UTC) / duration:** 2026-12-01T01:04:18Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** b568d431 / PR 643
- **Area / components under test:** p3b-pc-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Same stack restarted (compose up -d); attach, /v1/runs, project copy and workspace tool

## How it was run

Fresh shallow clone of claude/project-thread-1nk409 on the PC (Docker 29.9.2); setup.sh --role gateway --public-host localhost --gateway-id p3check --gateway-sandbox local --tool-host gateway --dev-tools (builds p2p-ai/gateway:go, node:go, sandbox:dev); a throwaway harness check.py (PC only, stdlib Python) against https://127.0.0.1:8080 with the stack's CA; docker compose down -v afterwards.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

6/10: attach, no models, /v1/runs as uid 10002, key, project commit and key delete passed; sync answered 400 because the harness sent os=linux.

passed 6, failed 4, skipped not counted.

## Failures and analysis

Harness bug: POST workspace/sync takes no os for the default Linux copy (the gateway's 400 message says so); the three copy/tool checks failed only because of that.

## Verdict: invalid

harness sent an invalid sync request; copy and tool checks never ran

## How to reproduce

On a Docker machine: cd deploy/volunteer && ./setup.sh --role gateway --public-host localhost --gateway-id p3check --gateway-sandbox local --tool-host gateway --dev-tools; then with the admin key: GET /v1/admin/nodes/attached (node p3check-sandbox-*), POST /v1/runs [id -u], POST /v1/projects + /v1/files + workspace/commit, POST workspace/sync (no os), GET workspace/sync until ready, POST workspace/tools/linux.exec.run_command [cat a.txt] and [id -u]; docker compose down -v.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pass2-check.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_010418Z_p3b-pc-stack_b568d43`
