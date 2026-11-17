# 2026-11-17_090736Z_desktop_dc53265 — Connectivity NAT check live with Docker and the real reach image (PC)

- **Date (UTC) / duration:** 2026-11-17T09:07:36Z / not recorded
- **Requested by / task or thread:** NAT traversal thread, phase 5
- **Commit / branch / PR:** dc532651caea80dd3e19352bf94ed21d5f765e5a / claude/project-thread-vldxj2
- **Area / components under test:** desktop (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Proves the exact docker run options the app uses for the NAT check (--pull never, non-root 10008, read-only, no capabilities, memory and pid limits) work with the real p2p-ai/reach:dev image, and that the app parses natcheck --json output from it.

## How it was run

Windows PC, Docker Desktop. A throw-away STUN responder (p2preach stun-serve, read-only, no capabilities) on a throw-away Docker network; the app's natcheck_args plus TEST ONLY --network, --allow-private-stun, --ip 4. Nothing leaves the computer; no address printed.

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1 of 1 passed in 4.3 s: the responder answered, nat=open (one server on the same network).

passed 1, failed 0, skipped not counted.

## Failures and analysis

None recorded.

## Verdict: pass

No reason recorded.

## How to reproduce

Build p2p-ai/reach:dev (scripts/punch_nat_e2e.py does it), then run the command above with Docker running.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/natcheck_live.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_090736Z_desktop_dc53265`
