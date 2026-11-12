# 2026-11-12_135200Z_remote-gateway_e850aa3 — Volunteer stack remote mode e2e on Windows (round rd20)

- **Date (UTC) / duration:** 2026-11-12T13:52:00Z / not recorded
- **Requested by / task or thread:** Make P2P-AI production ready
- **Commit / branch / PR:** e850aa3 / not recorded
- **Area / components under test:** remote-gateway (e2e test)
- **Machine:** user PC (Windows)

## What was tested and why

scripts/remote_gateway_e2e.py --replace: the all-in-one stack in remote mode (--gateway-url, --gateway-on-lan, gateway relay) against a throw-away Go gateway on the PC's LAN address.

## How it was run

Git Bash by full path, Windows Python, Go, Docker Desktop; the script was taken from the toolkit thread's pc-scripts folder (sha256 bb75d8eb...) and merged to main later as #404.

The run was made elsewhere; its raw logs were copied in afterwards.

Collected from `D:\p2p-ai-ci\logs` on 2026-11-12T14:07:55Z.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

The throw-away gateway started. The three refusal checks passed (private address without --gateway-on-lan, loopback, plain http: exit 2, nothing written). setup.sh with --gateway-on-lan then failed at once, exit 2: 'line 64: [[: invalid regular expression ^[!-~]{16,512}$: invalid repetition count(s)'. Nothing after that ran. rc=1.

passed not counted, failed not counted, skipped not counted.

## Failures and analysis

Product fault on Windows: Git Bash's regex engine caps a repetition count at 255, so the enrollment-token check in setup.sh (line 64, {16,512}) is invalid there. Reported to the toolkit thread.

## Verdict: fail

setup stopped at the token check; the relay itself was not tested

## How to reproduce

Check out commit `e850aa3` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/h20/rd20-composels-after.log`: log of the run
- `logs/h20/rd20-composels-before.log`: log of the run
- `logs/h20/rd20-env.log`: log of the run
- `logs/h20/rd20-remote.log`: log of the run
- `logs/h20/rd20-sha.txt`: log of the run
- `logs/h20/summary.json`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-12_135200Z_remote-gateway_e850aa3`
