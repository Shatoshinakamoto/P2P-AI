# 2026-11-12_114100Z_volunteer-stack_c01553e — V1 volunteer stack diagnostic with container logs on Windows (round rd14)

- **Date (UTC) / duration:** 2026-11-12T11:41:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** c01553e / not recorded
- **Area / components under test:** volunteer-stack (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-run of scripts/volunteer_stack_e2e.sh --replace --keep on Docker Desktop to capture why the containers restart, then teardown.

## How it was run

Git Bash, python3 shim, Docker Desktop 29.9.2; logs of gateway, sandbox, node and web read before docker compose down -v.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T11:46:52Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Same RESULT: fail (6 failed) as rd13. Root cause: the gateway restarts with 'cannot load TLS certificate/key pair: open /tls/tls.key: permission denied'. Sandbox, node and web restart because P2P_*_GATEWAY_PUBKEY_FILE is missing or unreadable, a consequence: the gateway, which writes the shared public key volume, never starts. Egress and the mock Ollama are healthy.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product fault on Windows: setup.sh's 'chmod 644 tls/server/tls.key' (line 352) has no effect on NTFS, so the bind-mounted key is unreadable by the non-root gateway user inside the container.

## Verdict: fail

cause found; not yet fixed

## How to reproduce

Check out commit `c01553e` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/h14/rd14-env.log`: log of the run
- `logs/h14/rd14-gateway.log`: log of the run
- `logs/h14/rd14-node.log`: log of the run
- `logs/h14/rd14-ps.log`: log of the run
- `logs/h14/rd14-sandbox.log`: log of the run
- `logs/h14/rd14-sha.txt`: log of the run
- `logs/h14/rd14-teardown.log`: log of the run
- `logs/h14/rd14-v1.log`: log of the run
- `logs/h14/rd14-web.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_114100Z_volunteer-stack_c01553e`
