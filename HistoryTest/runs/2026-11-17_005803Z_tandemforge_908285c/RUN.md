# 2026-11-17_005803Z_tandemforge_908285c — Host runner end to end through a real P2P-AI gateway (ADR-0006 phase 4)

- **Date (UTC) / duration:** 2026-11-17T00:58:03Z / 7.2 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 908285c / not recorded
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

TandemForge at 908285c with the embedded P2P-AI node and the host runner (host-os) against the Go gateway built from P2P-AI 078432e, TLS with a private CA and pin, node approval on, GATEWAY_EXEC=admin. Gateway A without GATEWAY_ACCEPT_HOST_RUNNERS must send no job (503, and logs why); gateway B with it runs a POST /v1/runs job on TandemForge: the job prints, cannot read the user's SSH key or reach the network, a shell step is refused by the policy, the output archive comes back, the audit log records the job; start without the code confirmation is refused.

## How it was run

e2e_as_nobody.sh copies the gateway binary, the venv, TandemForge and tf_hostrun_e2e.py to /tmp/tfn and runs the script under setpriv as uid 65534

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 7.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `908285c` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/e2e_as_nobody.sh`: other evidence
- `artifacts/tf_hostrun_e2e.py`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_005803Z_tandemforge_908285c`
