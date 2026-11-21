# 2026-11-21_161120Z_gateway_119c002 — Go gateway: client address behind trusted proxies (GATEWAY_TRUSTED_PROXIES)

- **Date (UTC) / duration:** 2026-11-21T16:11:20Z / 118.1 s
- **Requested by / task or thread:** thread: Plan master gateway and STUN opt-out
- **Commit / branch / PR:** 119c002571a6404dbb0578cd6e8c461962704f77 (plus uncommitted changes) / 604
- **Area / components under test:** gateway (unit test)
- **Machine:** cloud container

## What was tested and why

New GATEWAY_TRUSTED_PROXIES / GATEWAY_CLIENT_IP_HEADER: the per-IP limits and logs use a forwarded client address only from named proxies (the master hub behind a Cloudflare Tunnel, ADR-032). Spoofing from untrusted peers, right-to-left X-Forwarded-For, malformed and oversized headers, strict settings; then the full gateway suite for regressions.

## How it was run

go test in P2P-AI-Gateways/Go on the working tree (on top of 119c002). The live check behind the Compose master is archived in P2P-AI-Private's HistoryTest.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

See logs.

passed 5, failed 0, skipped 0; exit code 0; duration 118.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

bash gw-proxy-tests.sh <P2P-AI> (artifacts/)

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/gw-proxy-tests.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_161120Z_gateway_119c002`
