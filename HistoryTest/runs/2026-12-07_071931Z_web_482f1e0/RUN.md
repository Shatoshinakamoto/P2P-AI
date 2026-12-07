# 2026-12-07_071931Z_web_482f1e0 — Web app Playwright browser suite incl. passkey sign-in with a Chromium virtual authenticator (re-run)

- **Date (UTC) / duration:** 2026-12-07T07:19:31Z / 25.7 s
- **Requested by / task or thread:** W6 security leftovers thread
- **Commit / branch / PR:** 482f1e079ab5d5211205a989054c8a8e142ca33c / claude/project-thread-2g6zsr
- **Area / components under test:** web (e2e test)
- **Machine:** cloud container

## What was tested and why

Re-run of 2026-12-07_071911Z_web_482f1e0 (invalid: browser path not exported). Production build of the web app in a real Chromium: the whole browser suite, plus tests/e2e/passkeys.spec.ts (register, add a passkey on the Security page, sign out, password + passkey sign-in through the real WebAuthn API with a CTAP2 virtual authenticator, no CSP violations). The smoke test's Projects step was fixed to an exact label match (it failed on main since the licence panel added 'Licence profile name').

## How it was run

npx next build, then PW_CHROMIUM_PATH=<preinstalled Chromium 1243> npx playwright test --trace off (webServer: next start on 127.0.0.1:3111, WEB_WEBAUTHN_ORIGIN=http://localhost:3111, simulated engine). The browser path is exported inside the command.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 25.7 s.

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

Check this folder: `python3 scripts/history_test.py verify 2026-12-07_071931Z_web_482f1e0`
