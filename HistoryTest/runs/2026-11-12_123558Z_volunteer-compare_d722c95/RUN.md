# 2026-11-12_123558Z_volunteer-compare_d722c95 — Layout A three times in a row, with container logs, to find why its chats are refused with 503 no_capacity

- **Date (UTC) / duration:** 2026-11-12T12:35:58Z / 128.5 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** d722c951098439f54de1fd69cae48e158ac7c99b / claude/project-thread-zbymsc
- **Area / components under test:** volunteer-compare (e2e test)
- **Machine:** cloud container

## What was tested and why

Run 2026-11-12_122953Z_volunteer-compare_e9d5929 (and 113228Z before it) saw layout A's node refuse every chat with 503 no_capacity while code jobs worked. This repeats layout A (deploy/peer-node + deploy/gateway) three times with the harness that now keeps each layout's container logs, to catch the failure with the node's own log.

## How it was run

scripts/volunteer_compare.sh --replace --layouts A,A,A --seq 20 --duration 10 with the images built for e9d59296 (no Go change since). Mock Ollama. The reports of the last round overwrite the earlier ones; logs/A1-*, A2-*, A3-* and shared-gateway-* keep all three.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 128.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `d722c9510984` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/cmpA_out/A.json`: result file
- `results/cmpA_out/compare.md`: result file
- `results/cmpA_out/isolation.json`: result file
- `results/cmpA_out/logs/A1-ollama.log`: result file
- `results/cmpA_out/logs/A1-p2p-node.log`: result file
- `results/cmpA_out/logs/A1-sandbox.log`: result file
- `results/cmpA_out/logs/A2-ollama.log`: result file
- `results/cmpA_out/logs/A2-p2p-node.log`: result file
- `results/cmpA_out/logs/A2-sandbox.log`: result file
- `results/cmpA_out/logs/A3-ollama.log`: result file
- `results/cmpA_out/logs/A3-p2p-node.log`: result file
- `results/cmpA_out/logs/A3-sandbox.log`: result file
- `results/cmpA_out/logs/shared-gateway-gateway.log`: result file
- `results/cmpA_out/resources.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_123558Z_volunteer-compare_d722c95`
