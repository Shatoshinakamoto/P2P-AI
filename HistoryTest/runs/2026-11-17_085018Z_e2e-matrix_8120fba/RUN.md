# 2026-11-17_085018Z_e2e-matrix_8120fba — Node matrix attached straight to the Go node port (mock Ollama)

- **Date (UTC) / duration:** 2026-11-17T08:50:18Z / 7.4 s
- **Requested by / task or thread:** decide-gateway-language-parity
- **Commit / branch / PR:** 8120fbab81b26f63890169fe4b3c392fd273b502 / claude/project-thread-et91s1
- **Area / components under test:** e2e-matrix (e2e test)
- **Machine:** cloud container

## What was tested and why

scripts/e2e-matrix.py no longer starts NodeBridge: each node enrolls on the Go gateway's GATEWAY_NODE_LISTEN with an owner-only token file. Check Python, Go and TypeScript nodes attach, are the one online node, and pass scripts/e2e_check.py.

## How it was run

deploy/mock_ollama.py on 127.0.0.1:11499 serving granite4:3b (test-only mock, PYTHONPATH=P2P-AI-Nodes/Python), then e2e-matrix.py --nodes python,go,ts. Rust and C++ nodes not run here (long native builds); they use the same node port code path in Docker runs.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 51, failed 3, skipped 0; exit code 1; duration 7.4 s.

## Failures and analysis

Per node 17 of 18 checks pass. The one failure, 'tool result round-trip yields final answer', is the mock: it answers every request that has tools with another tool call (content null), so no final text comes back. A real model answers. Before this run e2e_check.py crashed on that null; it now counts it as a failed check. Not caused by the gateway or the node port.

## Verdict: partial

The command ended with exit code 1.

## How to reproduce

MOCK_OLLAMA_MODELS=granite4:3b MOCK_OLLAMA_PORT=11499 MOCK_OLLAMA_HOST=127.0.0.1 PYTHONPATH=P2P-AI-Nodes/Python python3 deploy/mock_ollama.py & python3 scripts/e2e-matrix.py --nodes python,go,ts --ollama-url http://127.0.0.1:11499 (needs the cryptography package for the Python node). With real Ollama: python3 scripts/e2e-matrix.py --nodes all

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_085018Z_e2e-matrix_8120fba`
