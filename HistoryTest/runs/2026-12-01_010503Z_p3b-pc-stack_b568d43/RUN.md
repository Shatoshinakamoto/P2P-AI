# 2026-12-01_010503Z_p3b-pc-stack_b568d43 — Built-in gateway sandbox on the PC, pass 3: 10/10

- **Date (UTC) / duration:** 2026-12-01T01:05:03Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** b568d431 / PR 643
- **Area / components under test:** p3b-pc-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Same stack restarted; the gateway's in-process tools node attaches, runs /v1/runs jobs, holds a project copy and runs linux.exec.run_command

## How it was run

Fresh shallow clone of claude/project-thread-1nk409 on the PC (Docker 29.9.2); setup.sh --role gateway --public-host localhost --gateway-id p3check --gateway-sandbox local --tool-host gateway --dev-tools (builds p2p-ai/gateway:go, node:go, sandbox:dev); a throwaway harness check.py (PC only, stdlib Python) against https://127.0.0.1:8080 with the stack's CA; docker compose down -v afterwards.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

10/10: built-in node p3check-sandbox-94403a attached and routed with no models; /v1/runs id -u = 10002 (after 2 no_capacity answers until the run probe passed ~30 s after start); project copy ready on the built-in node (runner_os linux, 1 file); linux.exec.run_command read a.txt and ran as non-root; throwaway project and key deleted. Gateway log excerpt has some JSON fields trimmed for length.

passed 10, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

On a Docker machine: cd deploy/volunteer && ./setup.sh --role gateway --public-host localhost --gateway-id p3check --gateway-sandbox local --tool-host gateway --dev-tools; then with the admin key: GET /v1/admin/nodes/attached (node p3check-sandbox-*), POST /v1/runs [id -u], POST /v1/projects + /v1/files + workspace/commit, POST workspace/sync (no os), GET workspace/sync until ready, POST workspace/tools/linux.exec.run_command [cat a.txt] and [id -u]; docker compose down -v.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/images.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pass3-check.log`: log of the run
- `logs/pass3-gateway-excerpt.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/pass3-results.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_010503Z_p3b-pc-stack_b568d43`
