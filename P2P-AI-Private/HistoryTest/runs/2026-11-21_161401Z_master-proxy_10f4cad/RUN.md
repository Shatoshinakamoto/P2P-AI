# 2026-11-21_161401Z_master-proxy_10f4cad — Compose master: hub believes CF-Connecting-IP only from the tunnel's fixed address

- **Date (UTC) / duration:** 2026-11-21T16:14:01Z / 51.4 s
- **Requested by / task or thread:** thread: Plan master gateway and STUN opt-out
- **Commit / branch / PR:** 10f4cad1aed76e83b38520e7b48a09b45666c97c (plus uncommitted changes) / claude/project-thread-o1gemy
- **Area / components under test:** master-proxy (integration test)
- **Machine:** cloud container

## What was tested and why

The master compose now gives the tunnel containers fixed addresses and sets GATEWAY_TRUSTED_PROXIES to them with GATEWAY_CLIENT_IP_HEADER=cf-connecting-ip (public gateway change 519889a). Checks on the running hub that a request from the tunnel address is logged with the forwarded client, a spoofed header from another address on the same network is ignored, and the full local run against the containers still passes.

## How it was run

Fresh stack (down -v, up --build --wait) with compose.local.yml and the stuns profile; throwaway curlimages/curl:8.17.0 containers at [REDACTED:private-ip] (tunnel address) and [REDACTED:private-ip] send GET /v1/models with CF-Connecting-IP; the hub's access log is read. Then master_local.py --compose. P2P-AI checkout at 519889a.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

See logs.

passed 20, failed 0, skipped not counted; exit code 0; duration 51.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

deploy/master-init.sh --p2p-ai ../P2P-AI --local-test once, then bash master-proxy-tests.sh <P2P-AI-Private> <P2P-AI> (artifacts/)

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/master-proxy-tests.sh`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 2 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-21_161401Z_master-proxy_10f4cad`
