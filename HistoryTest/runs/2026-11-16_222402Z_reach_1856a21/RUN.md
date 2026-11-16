# 2026-11-16_222402Z_reach_1856a21 — Volunteer gateway set up with setup.sh --relay, reached through a relay by its relay name (ADR-026)

- **Date (UTC) / duration:** 2026-11-16T22:24:02Z / not recorded
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 1856a21 / claude/project-thread-vldxj2
- **Area / components under test:** reach (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

The real setup.sh --role gateway --relay on Windows (Git Bash, Docker Desktop): key made by p2preach keygen in its own volume (UID 10008, mode 0600), relay name written to .env and the gateway certificate, overlay compose.reach-gateway.yml started with the real gateway. A client then reached the gateway's node port through egress and a test relay, with TLS verified against the gateway's own CA for the relay name.

## How it was run

run.ps1 (artifacts): builds the reach and egress images, starts a throwaway test relay on a test network, runs setup.sh --no-start, starts gateway and reach-agent with a test-only overlay (compose.zz-test.yml: trust the test relay's CA, join the test network), runs curl.exe through an egress container, collects logs and removes everything.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

setup exit 0; COMPOSE_FILE gains compose.reach-gateway.yml; P2P_REACH_NAME and the key volume name have the right shape; key owner 10008 mode 600; gateway and agent running; relay registration ok; one dial ok (746 bytes up, 1757 down); TLS host name validated against the gateway certificate's relay name; the gateway answered (404 for /healthz on the node port, as expected). An earlier attempt in the same session failed only because the script joined a Windows path into COMPOSE_FILE with ':' as separator; fixed in the script.

passed 6, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Put a throwaway relay certificate for relay.test in a folder, adjust the paths in run.ps1 and compose.zz-test.yml, run run.ps1 in Windows PowerShell with Docker Desktop and Git for Windows.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/compose.zz-test.yml`: other evidence
- `artifacts/run.ps1`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/out.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_222402Z_reach_1856a21`
