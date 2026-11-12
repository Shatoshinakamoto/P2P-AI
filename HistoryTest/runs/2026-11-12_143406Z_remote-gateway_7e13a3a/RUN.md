# 2026-11-12_143406Z_remote-gateway_7e13a3a — remote_gateway_e2e.py with setup.sh --gateway-on-lan (PC Docker)

- **Date (UTC) / duration:** 2026-11-12T14:34:06Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 7e13a3a / not recorded
- **Area / components under test:** remote-gateway (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Remote-mode node stack against a gateway on the LAN address, after the Git Bash regex fix (#406).

## How it was run

python scripts\remote_gateway_e2e.py --replace

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `/mnt/project-files/history-in/toolkits/rd22-7e13a3a` on 2026-11-12T14:34:06Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

19/19 passed, rc=0: setup.sh refusals, relay isolation, attach, approval, chat, restart. Relay allowed only the gateway node port.

passed 19, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

python scripts/remote_gateway_e2e.py --replace

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/rd22-composels-after.log`: log of the run
- `logs/rd22-composels-before.log`: log of the run
- `logs/rd22-env.log`: log of the run
- `logs/rd22-hash.txt`: log of the run
- `logs/rd22-remote.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/rd22-summary.json`: result file
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_143406Z_remote-gateway_7e13a3a`
