# 2026-11-21_181930Z_docker-p2p_feadb7c — Compose stack e2e: docker-p2p with e2e_check and a real browser through the P2P route (rerun after the stage-order fix)

- **Date (UTC) / duration:** 2026-11-21T18:19:30Z / 288.4 s
- **Requested by / task or thread:** Check roadmap status for all three projects
- **Commit / branch / PR:** feadb7cb2b03999b6b4720047ed91690c6486da1 (plus uncommitted changes) / not recorded
- **Area / components under test:** docker-p2p (e2e test)
- **Machine:** cloud container

## What was tested and why

Root docker-compose.yml stack (Go gateway, Go node, provider Ollama 0.40.13, web, ingress), llama3.2:1b: network isolation, smoke, scripts/e2e_check.py through the ingress, the Playwright Compose test (chat through the P2P route; the browser cannot reach Ollama), web smoke, outage and recovery checks

## How it was run

scripts/p2p.py docker-p2p --model llama3.2:1b --node-lang go --no-build --no-pull --models-dir <scratch>/ollama-models --e2e-check --browser --chromium /opt/pw-browsers/chromium. Images built in the cloud from the repo Dockerfiles with the proxy CA as a BuildKit secret and --network host (a scratch copy rewrites RUN lines to mount it; no CA in any layer). Model copied from a cloud Ollama 0.12.6 that pulled it.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 1; duration 288.4 s.

## Failures and analysis

Not analysed in this record; see the logs.

## Verdict: fail

The command ended with exit code 1.

## How to reproduce

Check out commit `feadb7cb2b03` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_181930Z_docker-p2p_feadb7c`
