# 2026-11-22_015300Z_web_c4c9408 — Website account sign-in e2e, first attempt (harness issues)

- **Date (UTC) / duration:** 2026-11-22T01:53:00Z / not recorded
- **Requested by / task or thread:** P2P-AI rank 4 A3 web sign-in
- **Commit / branch / PR:** c4c94084f6029491f03d5a241dee67cecf563d78 / claude/project-thread-2jylpu
- **Area / components under test:** web (e2e test)
- **Machine:** cloud container

## What was tested and why

First run of scripts/web_accounts_e2e.py against the real account service, gateway and built website.

## How it was run

Only a written report of this run is available here: the raw logs are not in this folder.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

19 passed, 3 failed. Website builds and the whole sign-in, refusals, sign-out and revocation passed.

passed 19, failed 3, skipped not counted.

## Failures and analysis

1) chat answer text empty: the shared FakeModel sends one final chunk, the website streams; tokens were counted so the request did reach the node. 2+3) after the home ended the session the home answered 429 (its 20 credential calls a minute per IP; the whole run is from 127.0.0.1), so the website correctly said busy and kept the sign-in. Both are test-harness issues; fixed by a streaming fake model and a 61 s wait before the last block. Output reconstructed from the session transcript, not a captured log.

## Verdict: fail

No reason recorded.

## How to reproduce

python3 scripts/web_accounts_e2e.py at commit c4c9408 minus the StreamingFakeModel and sleep

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_015300Z_web_c4c9408`
