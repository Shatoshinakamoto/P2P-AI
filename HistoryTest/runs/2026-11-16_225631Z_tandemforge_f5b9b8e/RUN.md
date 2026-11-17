# 2026-11-16_225631Z_tandemforge_f5b9b8e — TandemForge chats through a real P2P-AI Go gateway (phase 1 e2e)

- **Date (UTC) / duration:** 2026-11-16T22:56:31Z / 0.4 s
- **Requested by / task or thread:** thread: Plan TandemForge interop with P2P-AI networks
- **Commit / branch / PR:** f5b9b8e / TandemForge claude/project-thread-c44h2m (test harness at 589fdb6)
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

TandemForge's p2pai provider against a real Go gateway built from P2P-AI main with the test-only mock Ollama behind it: egress refusal, health and model list with an owner-only key file, a chat answer, auto-pick, wrong key refused without echo, status hides the key

## How it was run

Go gateway (P2P-AI-Gateways/Go/cmd/gateway at the harness commit) on 127.0.0.1:18080 with GATEWAY_OLLAMA_URL to deploy/mock_ollama.py (MOCK_OLLAMA_MODELS=tiny:1b) on 127.0.0.1:11555; a user key created through POST /v1/admin/keys; the script (artifact) drives tandemforge.model_router and P2PAIProvider. Plain http is allowed only because the gateway is on loopback

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 7, failed 0, skipped not counted; exit code 0; duration 0.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Start the gateway and the mock as described, then: python -I tf_p2pai_e2e.py <admin key file> with TandemForge f5b9b8e installed

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `artifacts/tf_p2pai_e2e.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_225631Z_tandemforge_f5b9b8e`
