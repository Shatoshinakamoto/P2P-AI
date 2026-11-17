# 2026-11-17_020432Z_tandemforge_2341627 — P2P-AI node page UI flow (Playwright, real backend, fresh node folder)

- **Date (UTC) / duration:** 2026-11-17T02:04:32Z / 3.3 s
- **Requested by / task or thread:** claude
- **Commit / branch / PR:** 2341627 / tandemforge:claude/project-thread-c44h2m
- **Area / components under test:** tandemforge (e2e test)
- **Machine:** cloud container

## What was tested and why

Node page: consent gating, policy editor saves allow/deny/scope, protected folder refused, self-test result shown, no page errors

## How it was run

TandemForge backend (root, fresh TANDEMFORGE_P2PAI_NODE_DIR) serving the built UI on 127.0.0.1:8000; Playwright Chromium script ui_flow.cjs (in artifacts)

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 3.3 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `2341627` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/dashboard-banner.png`: other evidence
- `artifacts/node-exec.png`: other evidence
- `artifacts/node-insecure.png`: other evidence
- `artifacts/ui_flow.cjs`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_020432Z_tandemforge_2341627`
