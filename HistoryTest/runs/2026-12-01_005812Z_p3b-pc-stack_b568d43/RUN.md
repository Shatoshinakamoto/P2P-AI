# 2026-12-01_005812Z_p3b-pc-stack_b568d43 — Built-in gateway sandbox on the PC, pass 1 (harness bug)

- **Date (UTC) / duration:** 2026-12-01T00:58:12Z / not recorded
- **Requested by / task or thread:** Claude
- **Commit / branch / PR:** b568d431 / PR 643
- **Area / components under test:** p3b-pc-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Live stack with GATEWAY_SANDBOX=local: image build, start, built-in node attach

## How it was run

Fresh shallow clone of claude/project-thread-1nk409 on the PC (Docker 29.9.2); setup.sh --role gateway --public-host localhost --gateway-id p3check --gateway-sandbox local --tool-host gateway --dev-tools (builds p2p-ai/gateway:go, node:go, sandbox:dev); a throwaway harness check.py (PC only, stdlib Python) against https://127.0.0.1:8080 with the stack's CA; docker compose down -v afterwards.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup.sh exit 0 in 69 s (images built, both isolation probes isolated); gateway logged 'built-in sandbox node started', the node authenticated and was routed as p3check-sandbox-0d1771 and its run probe passed. The harness reported FAIL for the attach check.

passed 0, failed 1, skipped not counted.

## Failures and analysis

Harness bug: it looked for a node name ending in '-sandbox' but the gateway lists the routed name with a peer-id suffix (p3check-sandbox-0d1771). The product behaved correctly (see the gateway log).

## Verdict: invalid

harness looked for the wrong node name; result says nothing about the product

## How to reproduce

On a Docker machine: cd deploy/volunteer && ./setup.sh --role gateway --public-host localhost --gateway-id p3check --gateway-sandbox local --tool-host gateway --dev-tools; then with the admin key: GET /v1/admin/nodes/attached (node p3check-sandbox-*), POST /v1/runs [id -u], POST /v1/projects + /v1/files + workspace/commit, POST workspace/sync (no os), GET workspace/sync until ready, POST workspace/tools/linux.exec.run_command [cat a.txt] and [id -u]; docker compose down -v.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/images.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pass1-check.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-01_005812Z_p3b-pc-stack_b568d43`
