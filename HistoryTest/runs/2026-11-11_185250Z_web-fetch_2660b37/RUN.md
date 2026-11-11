# 2026-11-11_185250Z_web-fetch_2660b37 — Web runner refuses an intercepted TLS certificate (negative check, no CA override)

- **Date (UTC) / duration:** 2026-11-11T18:52:50Z / 9.4 s
- **Requested by / task or thread:** Prebundle dev MCP tools and context pooling
- **Commit / branch / PR:** 2660b37081e1b1ba7d92c10477e882fdc40cfbf4 / claude/project-thread-zbymsc
- **Area / components under test:** web-fetch (e2e test)
- **Machine:** cloud container

## What was tested and why

This cloud environment re-terminates outbound TLS with its own certificate authority, which the web runner image does not trust. That makes it a ready negative test: without the test override, the runner must refuse every https page (unreachable) instead of accepting a certificate it cannot verify, and nothing may arrive as text. The 23 checks that need no page (address rules, signatures, replay, no network) must still hold.

## How it was run

intercepted-tls.sh (kept in projects/input) runs docker compose -f deploy/compose.egress.yml --profile web up --build --abort-on-container-exit --exit-code-from web-check egress web web-check with no override, proxy mode docs, and asserts: compose exit code 1, 23 ok checks, 3 failed checks (the three page checks), the runner's log shows outcome=unreachable for the documentation host and no outcome=ok. The run's exit code 0 means the runner refused as expected. Docker 29.9.2, Compose v5.6.1.

The recorder ran the command itself and saved its full output.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

passed not counted, failed not counted, skipped not counted; exit code 0; duration 9.4 s.

## Failures and analysis

None recorded.

## Verdict: pass

The command ended with exit code 0.

## How to reproduce

Only meaningful behind a TLS-intercepting proxy: sh intercepted-tls.sh from the repository root.

## Files in this snapshot

- `NOTES.md`: dated notes and corrections added to this run
- `RUN.md`: this description
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/output.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `projects/input/intercepted-tls.sh`: test project as it was given to the test
- `results/summary.txt`: verdict, counts, exit code and duration

Check this folder: `python3 scripts/history_test.py verify 2026-11-11_185250Z_web-fetch_2660b37`
