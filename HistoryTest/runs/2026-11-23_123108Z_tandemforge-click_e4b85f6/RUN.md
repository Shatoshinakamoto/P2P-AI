# 2026-11-23_123108Z_tandemforge-click_e4b85f6 — TandemForge desktop click-through on main (e4b85f6, includes PR #172)

- **Date (UTC) / duration:** 2026-11-23T12:31:08Z / 1140.0 s
- **Requested by / task or thread:** ide-tf-finish-thread
- **Commit / branch / PR:** e4b85f6 / TandemForge main (test harness at e4b85f6)
- **Area / components under test:** tandemforge-click (manual test)
- **Machine:** user PC (Windows)

## What was tested and why

Hands-on click-through of the TandemForge desktop app after PR #172 (A3 sign-in, Windows mission-check sandbox).

## How it was run

Release exe built from tf-ws with a local api.ts fix (main does not build); backend server.py on 127.0.0.1:8766 with a scratch database; WebView2 CDP + Playwright; qwen2.5-coder:7b on host Ollama; a check trial with a pytest check in the OS sandbox. Screenshots stay on the PC (names and SHA-256 in artifacts/click-out-binaries.txt).

The run was made elsewhere; its raw logs were copied in afterwards.

Commands: see `command.txt`. Environment: see `environment.md`.

## Results

Main as is: tsc 21 errors. With the local fix: 17 pages open without errors, accounts panel shown, sandbox line shown, one master-gateway switch, chat answers, check trial passes in the OS sandbox (8.3 s).

passed 9, failed 3, skipped not counted; duration 1140.0 s.

## Failures and analysis

1) Main does not build: PR #172's squash dropped its api.ts changes (fixed in TF PR #174). 2) pytest cache 'Access is denied' inside the sandbox (Python 3.13+ owner-only folders; fixed in TF PR #174 e646b00). 3) 'Find checks' found nothing for a plain test_*.py folder (fixed in #174). 4) A debug exe cannot reach the backend (documented). 5) docs/desktop-build.md flags out of date (fixed). 6) One harmless ConnectionResetError traceback in the backend log.

## Verdict: fail

No reason recorded.

## How to reproduce

Check out commit `e4b85f6` and run the commands in `command.txt` in an environment like the one in `environment.md`.

## Files in this snapshot

- `RUN.md`: this description
- `artifacts/click-out-binaries.txt`: other evidence
- `artifacts/commands.txt`: other evidence
- `artifacts/times.txt`: other evidence
- `command.txt`: the exact commands that were run
- `environment.md`: machine, OS, tools, models and settings of the run
- `logs/tf/app-stderr.log`: log of the run
- `logs/tf/backend.log`: log of the run
- `logs/tf/build-localfix.log`: log of the run
- `logs/tf/build-release-localfix.log`: log of the run
- `logs/tf/build.log`: log of the run
- `logs/tf/console-debug-exe.log`: log of the run
- `logs/tf/console.log`: log of the run
- `logs/tf/local-fix-api-ts.diff`: log of the run
- `logs/tf/npm-ci.log`: log of the run
- `logs/tf/pr172-api-ts-missing.patch`: log of the run
- `logs/tf/steps.md`: log of the run
- `logs/tf/tandemforge.log`: log of the run
- `manifest.json`: run facts and the SHA-256 of every file in this folder
- `results/summary.txt`: verdict, counts, exit code and duration
- Secrets or personal details were blanked in 1 file(s) before storing.

Check this folder: `python3 scripts/history_test.py verify 2026-11-23_123108Z_tandemforge-click_e4b85f6`
