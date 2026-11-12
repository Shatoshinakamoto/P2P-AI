# 2026-11-12_081803Z_security-scan_28ea851 — govulncheck with go1.27.4 on the Windows host (gateway and node)

- **Date (UTC) / duration:** 2026-11-12T08:18:03Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** 28ea85157b3dca7be5e69382a9260a705c06dfe0 / not recorded
- **Area / components under test:** security-scan (scan test)
- **Machine:** user PC (Windows)

## What was tested and why

Re-check PR #328 after the Go pin: govulncheck for the gateway and the node with GOTOOLCHAIN=go1.27.4.

## How it was run

Windows PC, host Go 1.27.3 with the toolchain override.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T09:51:45Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Both report no vulnerabilities (go1.27.4 windows/amd64).

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

None.

## Verdict: pass

Clean.

## How to reproduce

Check out commit `28ea85157b3d` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/sec/rd9-cargo.log`: log of the run
- `logs/sec/rd9-clone.log`: log of the run
- `logs/sec/rd9-done.txt`: log of the run
- `logs/sec/rd9-env.log`: log of the run
- `logs/sec/rd9-govuln-gw.log`: log of the run
- `logs/sec/rd9-govuln-node.log`: log of the run
- `logs/sec/rd9-hash.txt`: log of the run
- `logs/sec/rd9-sha.txt`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_081803Z_security-scan_28ea851`
