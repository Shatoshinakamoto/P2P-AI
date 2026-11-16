# 2026-11-16_160252Z_reach_9f4b823 — p2preach natcheck on the Windows PC against public STUN servers

- **Date (UTC) / duration:** 2026-11-16T16:02:52Z / not recorded
- **Requested by / task or thread:** Design STUN auto-connect without port forwarding
- **Commit / branch / PR:** 9f4b823 / not recorded
- **Area / components under test:** reach (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

First real-network NAT check (the cloud container blocks UDP: its own natcheck reports no_udp). Shows which ladder path the maintainer's home network allows.

## How it was run

Windows amd64 build of p2preach at 9f4b823 (GOOS=windows CGO_ENABLED=0 -trimpath), copied to the PC, run from PowerShell twice: any port, then local port 47123; --use-public-stun (Google x2, Cloudflare).

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\reach (PC folder)` on 2026-11-16T16:02:52Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

IPv4: cone NAT (all three servers saw the same address:port; the router does not keep the local port: 47123 became another port) -> hole punching should work. IPv6: no translation (open); a stateful firewall may still drop unsolicited packets. RTT 28-37 ms. Exit 0 both runs.

passed 2, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Check out commit `9f4b823` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/pc-natcheck.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-16_160252Z_reach_9f4b823`
