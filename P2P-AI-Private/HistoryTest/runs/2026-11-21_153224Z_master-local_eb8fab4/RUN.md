# 2026-11-21_153224Z_master-local_eb8fab4 — ADR-032 phase 3: master registry tests and the first local master run

- **Date (UTC) / duration:** 2026-11-21T15:32:24Z / 45.5 s
- **Requested by / task or thread:** thread: Plan master gateway and STUN opt-out
- **Commit / branch / PR:** eb8fab45afcc43df6ea5ebd49d89341db7091027 (plus uncommitted changes) / claude/project-thread-o1gemy
- **Area / components under test:** master-local (integration test)
- **Machine:** cloud container

## What was tested and why

The master registry (Stuns sign-up with a live STUN probe, master-signed lists) and the whole master layout on loopback: registry, P2P-AI-Stuns (p2preach stun-serve), the Go federation hub as open root hub, gateway A sharing on with nodes A1 (serve_master on) and A2 (off), gateway B opted out, gateway C dormant. Asked by the maintainer: test the master locally before the real domain.

## How it was run

npm audit and npm test in master/registry, then master/local/master_local.py against the P2P-AI checkout on branch claude/project-thread-o1gemy (commit 8d2e342, ADR-032 phase 2). Python nodes, mock Ollama, test CA made per run. Run as root in the cloud container, so p2preach gets its test-only root override.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

See logs: npm audit, registry tests 20/20, local run 18 passed 0 failed.

passed 38, failed 0, skipped 0; exit code 0; duration 45.5 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash master-local-tests.sh <P2P-AI-Private> <P2P-AI> (in artifacts/), or: master/scripts/sync_protocol.sh ../P2P-AI && (cd master/registry && npm ci && npm test) && python3 master/local/master_local.py

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/master-local-tests.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_153224Z_master-local_eb8fab4`
