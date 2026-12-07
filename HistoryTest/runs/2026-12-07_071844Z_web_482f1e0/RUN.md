# 2026-12-07_071844Z_web_482f1e0 — Web app typecheck, lint, unit suite incl. passkeys (webauthn.ts, passkeys.ts)

- **Date (UTC) / duration:** 2026-12-07T07:18:44Z / 26.4 s
- **Requested by / task or thread:** W6 security leftovers thread
- **Commit / branch / PR:** 482f1e079ab5d5211205a989054c8a8e142ca33c / claude/project-thread-2g6zsr
- **Area / components under test:** web (unit test)
- **Machine:** cloud container

## What was tested and why

New passkey second factor: verifier tests with a software authenticator (ES256, Ed25519, RS256-3072; RSA-2048 refused; phishing origin, other RP ID, framed page, missing UV, wrong challenge, forged signature, clone counter, hostile CBOR) and route tests (first factor gives recovery codes, single-use challenges, API key refused, sign-in once, replay and cross-user refused, removal needs password + code, off without WEB_WEBAUTHN_ORIGIN). Plus the whole existing web suite (MFA/TOTP regression).

## How it was run

npx tsc --noEmit, npx eslint ., npx vitest run in P2P-AI-Web/TypeScript (Node 22.23.5, npm ci from the lockfile), cloud Linux.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed 182, failed 0, skipped not counted; exit code 0; duration 26.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Check out commit `482f1e079ab5` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071844Z_web_482f1e0`
