# 2026-11-11_141048Z_egress_c61c989 — Egress proxy compose checks (docs mode, open mode) and Go tests

- **Date (UTC) / duration:** 2026-11-11T14:10:48Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c61c989ec16fb479313ee568923d0ae4ec47e16b / not recorded
- **Area / components under test:** egress (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Run the egress proxy probe in docker compose in docs mode and in open mode with a private-address probe, and the internal/egress Go tests on Windows.

## How it was run

Windows PC, docker compose -f deploy/compose.egress.yml up --build --abort-on-container-exit --exit-code-from egress-check, then open mode with P2P_EGRESS_MODE=open.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-11T14:54:11Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Docs mode rc=0 and open mode rc=0, all probe checks passed (host not listed, port not allowed, private_address via nip.io refused, allowed host tunnelled). Go egress tests ok.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

All probes and tests passed.

## How to reproduce

Check out commit `c61c989ec16f` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/eg/tkpc-egress-docs.log`: log of the run
- `logs/eg/tkpc-egress-go.log`: log of the run
- `logs/eg/tkpc-egress-open.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_141048Z_egress_c61c989`
