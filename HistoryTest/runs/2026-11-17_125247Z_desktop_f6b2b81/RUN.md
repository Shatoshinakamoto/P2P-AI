# 2026-11-17_125247Z_desktop_f6b2b81 — Network page live: node link read from a .env setup.sh wrote on the PC

- **Date (UTC) / duration:** 2026-11-17T12:52:47Z / 0.1 s
- **Requested by / task or thread:** desktop admin port thread: Network tab
- **Commit / branch / PR:** f6b2b818a05e43da0396cb3ac1d6b642c8c11e18 / claude/project-thread-1y6zcp
- **Area / components under test:** desktop (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

Proves core network.rs reads what setup.sh really writes: the .env of the PC setup from main 9891896a (role both, website, web tools; dk22) gives a complete node link with nothing dropped. The node's joined state comes from the status probe already checked live on 2026-11-17 (run 2026-11-17_085719Z_desktop_4a3de49-2).

## How it was run

The .env was copied from the PC (D:\p2p-ai-ci\dk22\src\deploy\volunteer), the router address in the probe lists replaced with <router-redacted>, then: P2P_LIVE_ENV=projects/input/env-redacted P2P_LIVE_ROLE=both cargo test --test network_live -- --ignored --nocapture.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 0.1 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Copy a real setup's .env, then the cargo command above from P2P-AI-Desktop/core.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/env-redacted`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-17_125247Z_desktop_f6b2b81`
