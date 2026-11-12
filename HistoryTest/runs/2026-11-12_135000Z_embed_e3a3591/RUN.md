# 2026-11-12_135000Z_embed_e3a3591 — embed_e2e.py with the Go node on Windows (round rd19)

- **Date (UTC) / duration:** 2026-11-12T13:50:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** e3a3591 / not recorded
- **Area / components under test:** embed (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Embeddings on attached nodes (#398): NODE-SPEC embed command and embed_v1 feature, Go node and Go gateway.

## How it was run

python scripts/embed_e2e.py --node go; loopback processes on Windows 11 with the mock Ollama, no Docker.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T13:53:18Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

9/9 checks passed: node attached with embed_v1, /v1/embeddings (200, token count), /api/embed, /api/embeddings, a model no node serves refused (503), no input text in any log.

passed 9, failed 0, skipped not counted.

## Failures and analysis

none

## Verdict: pass

all checks passed

## How to reproduce

Check out commit `e3a3591` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/embed/rd19-embed-go.log`: log of the run
- `logs/embed/rd19-env.log`: log of the run
- `logs/embed/rd19-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_135000Z_embed_e3a3591`
