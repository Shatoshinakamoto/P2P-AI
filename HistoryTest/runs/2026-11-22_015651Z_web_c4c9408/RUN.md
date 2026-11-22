# 2026-11-22_015651Z_web_c4c9408 — Website account sign-in e2e against real account service + gateway

- **Date (UTC) / duration:** 2026-11-22T01:56:51Z / 70.4 s
- **Requested by / task or thread:** P2P-AI rank 4 A3 web sign-in
- **Commit / branch / PR:** c4c94084f6029491f03d5a241dee67cecf563d78 / claude/project-thread-2jylpu
- **Area / components under test:** web (e2e test)
- **Machine:** cloud container

## What was tested and why

Real end-to-end of ADR-030 A3 web: website start -> account service sign-in page (CSRF, PKCE) -> callback -> chat through the Go gateway with the account's own token; refusals (OTP not changed, replay, other state, local user e-mail takeover), sign-out revokes at the home, a session ended at the home ends the web session.

## How it was run

Builds cmd/p2p-accounts, cmd/gateway and the Next.js website; all on 127.0.0.1 with plain HTTP (DEV ONLY); random per-run secrets.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 70.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `c4c94084f602` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-22_015651Z_web_c4c9408`
