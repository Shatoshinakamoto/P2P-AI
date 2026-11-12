# 2026-11-12_211555Z_compose-hardening_ce63d16 — Compose hardening check of deploy/peer-node with the new gateway relay (all profiles)

- **Date (UTC) / duration:** 2026-11-12T21:15:55Z / 0.2 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** ce63d16db784fc2d92e7f8f475bb916d2e4da94d (plus uncommitted changes) / claude/project-thread-zbymsc
- **Area / components under test:** compose-hardening (scan test)
- **Machine:** cloud container

## What was tested and why

The new gateway-relay service of deploy/peer-node/compose.yml must keep the hardening every Compose service promises (no capabilities, no-new-privileges, default seccomp, read-only root, memory and process limits, no host namespaces, loopback-only ports). Static check of the rendered file with the init, sandbox and web profiles.

## How it was run

python3 -I scripts/compose-hardening-check.py --placeholders -f deploy/peer-node/compose.yml --profile init --profile sandbox --profile web (docker compose config only, nothing started; the placeholders include the new P2P_RELAY_TARGETS).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.2 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `ce63d16db784` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_211555Z_compose-hardening_ce63d16`
