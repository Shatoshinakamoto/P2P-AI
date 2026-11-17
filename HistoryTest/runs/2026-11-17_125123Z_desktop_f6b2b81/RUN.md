# 2026-11-17_125123Z_desktop_f6b2b81 — Network page: core network.rs, node_link command, page and UI smoke

- **Date (UTC) / duration:** 2026-11-17T12:51:23Z / 72.7 s
- **Requested by / task or thread:** desktop admin port thread: Network tab
- **Commit / branch / PR:** f6b2b818a05e43da0396cb3ac1d6b642c8c11e18 / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (unit test)
- **Machine:** cloud container

## What was tested and why

The new Network page (redesign R6): core network.rs (the node's gateway link from .env with shape allow-lists), the node_link command, Network.tsx (node link panel and gateway map) and its two smoke checks, plus every other desktop check.

## How it was run

bash net-tests.sh: core and shell fmt, clippy -D warnings and tests; tsc; node unit tests; vite build; Playwright UI smoke with mocked IPC (light and dark).

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 17, failed 0, skipped 0 (packages); exit code 0; duration 72.7 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

From the repository root: bash projects/input/net-tests.sh.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/network-map-dark.png`: other evidence
- `artifacts/network-node-light.png`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/net-tests.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125123Z_desktop_f6b2b81`
