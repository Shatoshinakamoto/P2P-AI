# 2026-11-15_073312Z_volunteer_3069a4a — Volunteer setup on Windows Docker Desktop picks the host Ollama and serves a chat

- **Date (UTC) / duration:** 2026-11-15T07:33:12Z / 150.0 s
- **Requested by / task or thread:** restructure thread
- **Commit / branch / PR:** 3069a4af / PR #493
- **Area / components under test:** volunteer (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Restructure step 1 on a real machine: deploy/volunteer/setup.sh with the default --ollama auto must find the host's own Ollama, run without the bundled Ollama container, pass the isolation probes and serve a chat through its own gateway.

## How it was run

PC: Windows, Docker Desktop 29.9.2, host Ollama 0.40.16 on 127.0.0.1:11434 with llama3.2:1b. Source: git archive of 3069a4af extracted to D:/p2p-ai-ci/rs1. Git Bash: bash deploy/volunteer/setup.sh --models llama3.2:1b (scripts/rs1-a.sh), then scripts/volunteer_stack_check.py --dir . --model llama3.2:1b, /api/ps on the host Ollama, docker compose down (scripts/rs1-a2.sh).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup exit 0 in 61 s (images cached). It printed that an Ollama 0.40.16 answers on this host and used it through ollama-guard. COMPOSE_PROFILES=gateway,host-ollama,linux; no ollama service. Isolation probes: every probe isolated (gw_internal 20 of 20). Stack check 4 of 4: node attached and advertises the model, API key made, chat came back in 2615 ms, throwaway key deleted. The host Ollama listed llama3.2:1b as loaded. docker compose down exit 0; bench-ollama-models volume still present.

passed 4, failed 0, skipped not counted; duration 150.0 s.

## Failures and analysis

None in the product. The script's last docker compose ps line failed because COMPOSE_FILE is relative to deploy/volunteer and the script ran it from the repo root; a script mistake, rerun from the right folder in rs1-a2.sh.

## Verdict: pass

No reason recorded.

## How to reproduce

On Windows with Docker Desktop and a host Ollama serving llama3.2:1b: in Git Bash, cd deploy/volunteer && bash setup.sh --models llama3.2:1b && python -I ../../scripts/volunteer_stack_check.py --dir . --model llama3.2:1b && docker compose down

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/rs1-a.sh`: other evidence
- `artifacts/rs1-a2.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rs1-a.log`: log of the run
- `logs/rs1-a2.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_073312Z_volunteer_3069a4a`
