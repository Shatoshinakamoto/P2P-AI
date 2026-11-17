# 2026-11-17_131246Z_reach_dc65c3c — Two-NAT punch test, all seven scenarios incl. the Python node's dialer (python-cone, python-symmetric)

- **Date (UTC) / duration:** 2026-11-17T13:12:46Z / not recorded
- **Requested by / task or thread:** NAT traversal thread, phase 2b part 2
- **Commit / branch / PR:** dc65c3cb / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Interop through two real NATs of the Python node's own dialer (reach.py + reach_quic.py, aioquic 1.8.0) with the Go relay and gateway agent, plus the five Go scenarios again because the harness changed (it now waits for the dialer's listening line).

## How it was run

Windows PC, Docker Desktop: python scripts/punch_nat_e2e.py --scenario all --out D:/p2p-ai-ci/punch-py-2 (logs flattened as <scenario>--<file> for the archive).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

93 passed, 0 failed. python-cone: relay first, punch ok, the second 4 MiB download over QUIC, the gateway agent served the QUIC stream. python-symmetric: the punch failed cleanly (timeout) and the relay carried the second download. cone, symmetric, rendezvous, rendezvous-dir and portmap unchanged.

passed 93, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `dc65c3cb` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/cone--agent-a.log`: log of the run
- `logs/cone--agent-b.log`: log of the run
- `logs/cone--relay.log`: log of the run
- `logs/portmap--agent-a.log`: log of the run
- `logs/portmap--agent-b.log`: log of the run
- `logs/portmap--relay.log`: log of the run
- `logs/portmap--router-a-nat.txt`: log of the run
- `logs/punch-py-2.log`: log of the run
- `logs/python-cone--agent-a.log`: log of the run
- `logs/python-cone--agent-b.log`: log of the run
- `logs/python-cone--relay.log`: log of the run
- `logs/python-cone--router-b-nat.txt`: log of the run
- `logs/python-symmetric--agent-a.log`: log of the run
- `logs/python-symmetric--agent-b.log`: log of the run
- `logs/python-symmetric--relay.log`: log of the run
- `logs/python-symmetric--router-b-nat.txt`: log of the run
- `logs/rendezvous--agent-a.log`: log of the run
- `logs/rendezvous--agent-b.log`: log of the run
- `logs/rendezvous--rendezvous.log`: log of the run
- `logs/rendezvous-dir--agent-a.log`: log of the run
- `logs/rendezvous-dir--agent-b.log`: log of the run
- `logs/rendezvous-dir--directory.log`: log of the run
- `logs/symmetric--agent-a.log`: log of the run
- `logs/symmetric--agent-b.log`: log of the run
- `logs/symmetric--relay.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 3 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_131246Z_reach_dc65c3c`
