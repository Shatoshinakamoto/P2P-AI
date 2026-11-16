# 2026-11-16_231117Z_tandemforge_db3d82b — TandemForge inference-only node against a real Go gateway with TLS, pin and approval (ADR-0006 phase 2)

- **Date (UTC) / duration:** 2026-11-16T23:11:17Z / 1.2 s
- **Requested by / task or thread:** TandemForge interop thread, phase 2
- **Commit / branch / PR:** db3d82b / TandemForge claude/project-thread-c44h2m (test harness at 1940ab2)
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

End to end: a P2P-AI Go gateway (built from P2P-AI 1940ab2) with TLS on both listeners from a fresh private CA, node approval on; TandemForge db3d82b imports a p2p-join/1 file, starts the embedded p2pnode, the gateway sees it attached but gives it no work before approval, the operator approves its peer id, a chat through the gateway is answered by the TandemForge node, status holds no secret, the node key is 0600, the node stops.

## How it was run

Mock Ollama (deploy/mock_ollama.py, model tiny:1b) on 127.0.0.1:11555; e2e script in artifacts/; the test shortens the heartbeat to 1 s and lifts the CPU/RAM admission limits for the busy cloud box, everything else is the shipped config. All on loopback, proxy variables removed.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 12, failed 0, skipped not counted; exit code 0; duration 1.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Start mock_ollama on 11555, build the Go gateway, then PYTHONPATH=<tandemforge>/packages/python/src python -I tf_node_e2e.py <gateway binary>

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/tf_node_e2e.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_231117Z_tandemforge_db3d82b`
