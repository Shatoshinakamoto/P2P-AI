# 2026-11-15_072445Z_volunteer_fc67f4e — Volunteer setup roles both, node, gateway (stubs)

- **Date (UTC) / duration:** 2026-11-15T07:24:45Z / 0.6 s
- **Requested by / task or thread:** Restructure around one volunteer Docker setup and desktop app
- **Commit / branch / PR:** fc67f4e6810852a79b0fcc4c9dc953c294f55310 / claude/project-thread-ewve7w
- **Area / components under test:** volunteer (unit test)
- **Machine:** cloud container

## What was tested and why

Restructure step 2: setup.sh --role. Checks the .env each role writes (profiles, P2P_NODE_SCALE, node port bind, approval, approvals file, GATEWAY_EXEC), that the gateway role does no Ollama detection and puts --public-host in the certificate names, and every refusal (node-only options with --role gateway, missing --public-host, --role node without --gateway-url, --gateway-url with another role, unknown role) writes nothing. A hand mutation (always run the node) was caught by test_gateway_only before the switch from a profile to P2P_NODE_SCALE.

## How it was run

python3 -I scripts/test_volunteer_roles.py: the real setup.sh in a temporary copy, --no-start --no-build --no-probe, stub docker (fakes gencert's files), curl and nvidia-smi. No daemon.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 10, failed 0, skipped 0; exit code 0; duration 0.6 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

python3 -I scripts/test_volunteer_roles.py

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-15_072445Z_volunteer_fc67f4e`
