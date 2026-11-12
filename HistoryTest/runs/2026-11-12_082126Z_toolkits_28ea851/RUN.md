# 2026-11-12_082126Z_toolkits_28ea851 — Real-model checks: find_definition, workspace_diff, lookup_docs, tool bundle dev-core (qwen2.5-coder:7b)

- **Date (UTC) / duration:** 2026-11-12T08:21:26Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 28ea85157b3dca7be5e69382a9260a705c06dfe0 / not recorded
- **Area / components under test:** toolkits (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Call find_definition, workspace_diff and lookup_docs on a real stack, list /v1/agents/bundles, and start an agent run with bundle dev-core.

## How it was run

Windows PC, bundled stack on main 28ea851 with host Ollama qwen2.5-coder:7b, P2P_NODE_MCP_NODE_PATH set, one compose project.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T09:51:46Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

16/17 checks. find_definition found calc.py line 5; workspace_diff showed the change; lookup_docs python found; /v1/agents/bundles lists the four bundles; the run view shows bundle dev-core with no skipped tools.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

The bundle run ended no_capacity, so run_tests was not really exercised: the 'model called run_tests' check is too weak (it matches the tool list) and the check did not wait for the model to be visible. lookup_docs go returned found=false error 'missing' (no Go in the dev-core-debian12 image); my check also accepted that and must be fixed. cargo test for the Rust node on Windows did not run (log path bug in my script).

## Verdict: partial

Tool answers verified; the agent run part is not verified and the lookup_docs go check was wrong.

## How to reproduce

Check out commit `28ea85157b3d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tk/rd9-extra.log`: log of the run
- `logs/tk/rd9-genenv.log`: log of the run
- `logs/tk/rd9-pull.log`: log of the run
- `logs/tk/rd9-stack.log`: log of the run
- `logs/tk/rd9-up.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_082126Z_toolkits_28ea851`
