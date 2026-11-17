# 2026-11-17_130756Z_reach_31c6d19 — Two-NAT punch test with the Python node's dialer (python-cone, python-symmetric), first try

- **Date (UTC) / duration:** 2026-11-17T13:07:56Z / not recorded
- **Requested by / task or thread:** NAT traversal thread, phase 2b part 2
- **Commit / branch / PR:** 31c6d192 / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The Python node's own dialer (reach.py + reach_quic.py, aioquic 1.8.0) as agent-b behind NAT B against the real Go relay and gateway agent behind NAT A (deploy/compose.punch-python.yml).

## How it was run

Windows PC, Docker Desktop: python scripts/punch_nat_e2e.py --scenario python --out D:/p2p-ai-ci/punch-py-1

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

13 passed, 9 failed. The punch itself behaved as designed: python-cone 'reach dial kind=punch outcome=ok' and the gateway agent 'reach quic kind=conn outcome=ok'; python-symmetric 'outcome=failed err=TimeoutError' with the relay still carrying the download.

passed 13, failed 9, skipped not counted.

## Failures and analysis

Harness timing: the first download ran before the Python dialer's loopback listener was up (the interpreter starts about 1 s after the container; the Go agent listens at once), so wget failed in 0.2 s and every later check saw one connection fewer than expected (the second download was the first relayed one, so the QUIC checks looked one step too early). Also an asyncio 'Future exception was never retrieved' line from abandoned handshakes. Fixed in dc65c3cb: the script waits for the dialer's listening line before the first download; abandoned handshake errors are consumed.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `31c6d192` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/agent-a.log`: log of the run
- `logs/agent-b.log`: log of the run
- `logs/punch-py-1.log`: log of the run
- `logs/relay.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_130756Z_reach_31c6d19`
