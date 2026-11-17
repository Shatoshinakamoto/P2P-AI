# 2026-11-16_235607Z_tandemforge_d188007 — TandemForge node behind a real p2preach relay to a NAT-style Go gateway (ADR-0006 phase 3)

- **Date (UTC) / duration:** 2026-11-16T23:56:07Z / 10.7 s
- **Requested by / task or thread:** TandemForge interop thread, phase 3
- **Commit / branch / PR:** d188007 / TandemForge claude/project-thread-c44h2m (test harness at 9ff43ce)
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

End to end on loopback as an ordinary user (p2preach refuses root): p2preach keygen gives the gateway's relay name; a P2P-AI Go gateway (TLS certificate naming the relay name, private CA, node approval on); p2preach relay (own private CA) and p2preach serve holding the gateway tunnel; TandemForge d188007 imports a join file with reach_relays, starts its node, which starts p2preach dial (built by scripts/build-p2preach.sh from P2P-AI 9ff43ce). Checks: attached only through the relay (the relay name never resolves), no work before approval, approval by peer id, chat answered by the node, relay log free of the token and the reply, node and agent stop, and a wrong pin never registers.

## How it was run

setpriv to uid/gid 65534 with a clean environment; system Python 3.13 with cryptography; mock Ollama from P2P-AI deploy/mock_ollama.py (tiny:1b); the test shortens the heartbeat to 1 s and lifts CPU/RAM admission limits for the busy cloud box; everything else is the shipped config. Script in artifacts/.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 15, failed 0, skipped not counted; exit code 0; duration 10.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Build the Go gateway and p2preach (scripts/build-p2preach.sh), then as an ordinary user: PYTHONPATH=<tandemforge>/packages/python/src python3 -P tf_reach_e2e.py <gateway> <p2preach> <P2P-AI checkout>

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/tf_reach_e2e.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_235607Z_tandemforge_d188007`
