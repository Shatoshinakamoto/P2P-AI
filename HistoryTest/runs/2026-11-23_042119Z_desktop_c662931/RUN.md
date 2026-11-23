# 2026-11-23_042119Z_desktop_c662931 — PC desktop account sign-in live test against the real p2p-accounts: pass (7 steps)

- **Date (UTC) / duration:** 2026-11-23T04:21:19Z / not recorded
- **Requested by / task or thread:** roadmap rank 4 thread (desktop A3)
- **Commit / branch / PR:** c662931f / claude/project-thread-2jylpu (PR 626)
- **Area / components under test:** desktop (integration test)
- **Machine:** user PC (Windows)

## What was tested and why

The live test of the desktop Account page's native sign-in flow on Windows, after the housekeeping thread's PC run at e1e2512 failed with 'the account service did not start'.

## How it was run

D:\p2p-ai-ci\run-acl1.cmd: shallow clone at c662931f, P2P_LIVE_ACCOUNTS=1 cargo test --locked --test account_live -- --ignored --nocapture in P2P-AI-Desktop/core (the test builds cmd/p2p-accounts with Go 1.27.3 and runs it on 127.0.0.1).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

1 test, 7 steps PASS in 9.3 s.

passed 7, failed 0, skipped not counted.

## Failures and analysis

None in this run. The earlier failure was in the test harness on Windows: the service was built as 'p2p-accounts' without .exe and started with an empty environment (no SystemRoot, which Winsock needs). Fixed in c662931f, which also writes the service's log and prints it if the service does not start.

## Verdict: pass

No reason recorded.

## How to reproduce

run D:\p2p-ai-ci\run-acl1.cmd on the PC

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/acl1.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_042119Z_desktop_c662931`
