# 2026-11-17_082444Z_tandemforge_2a94c32 — Gateway panel clicked through in Chromium on a real Go gateway, node and sandbox, with Stop (after the Stop fix)

- **Date (UTC) / duration:** 2026-11-17T08:24:44Z / 28.7 s
- **Requested by / task or thread:** not recorded
- **Commit / branch / PR:** 2a94c32 / claude/project-thread-c44h2m (test harness at 44499a8b)
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

TandemForge's built UI, served by its own backend with a per-launch token, driven in Chromium: panel on 'this computer only', then 'my gateways': preview, left-out list, Load models, Run, review text, Stop with the run cancelled on the gateway; plus the 14 client checks on the same stack.

## How it was run

scripts/tandemforge_gateway_mission_e2e.py --ui --shots (Go gateway, Go node, p2p-ai/sandbox:dev runner, scripted test-only model; TandemForge 2a94c32 with apps/desktop built by vite)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 28.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2a94c32` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/ui-shots/01-local-only.png`: other evidence
- `artifacts/ui-shots/02-ready.png`: other evidence
- `artifacts/ui-shots/03-done.png`: other evidence
- `artifacts/ui-shots/04-running.png`: other evidence
- `artifacts/ui-shots/05-stopped.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_082444Z_tandemforge_2a94c32`
